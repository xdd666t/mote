package persistence

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"mote/backend/internal/core/platform"
)

const (
	vaultPrefix             = "enc:v1:"
	vaultDPAPIKeyPrefix     = "dpapi:v1:"
	vaultKeyLen             = 32
	vaultPBKDF2Iters        = 210_000
	vaultSaltLen            = 16
	vaultDPAPIDescription   = "Mote SecretVault Master Key"
	vaultProtectionDPAPI    = "windows-dpapi"
	vaultProtectionFileOnly = "file-0600"
)

var vaultDPAPIEntropy = []byte("mote:secret-vault:v1")

// SecretVault 使用本机 256-bit 随机主密钥对敏感 API Key / OAuth Token 进行 AES-256-GCM 静态加密。
// 在 Windows 上，主密钥文件 vault.key 通过 Windows DPAPI（CurrentUser + 应用独立熵）加密保护。
type SecretVault struct {
	key            []byte
	protectionMode string
}

// ProtectionMode 返回当前主密钥落盘保护模式（Windows 为 "windows-dpapi"，其他平台为 "file-0600"）。
func (v *SecretVault) ProtectionMode() string {
	if v == nil {
		return ""
	}
	return v.protectionMode
}

// IsDPAPIProtected 报告当前主密钥是否由 Windows DPAPI 当前用户上下文保护。
func (v *SecretVault) IsDPAPIProtected() bool {
	return v != nil && v.protectionMode == vaultProtectionDPAPI
}

// OpenSecretVault 在数据目录中加载或初始化本机加密主密钥（Windows 下强制使用 DPAPI 封装，存量明文自动无损升级，绝不静默覆盖损坏密钥）。
func OpenSecretVault(dataDir string) (*SecretVault, error) {
	keyPath := filepath.Join(dataDir, "vault.key")
	raw, err := os.ReadFile(keyPath)
	if err == nil {
		return loadOrMigrateVaultKey(keyPath, raw)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("读取本机密钥文件失败: %w", err)
	}

	key := make([]byte, vaultKeyLen)
	if _, randErr := io.ReadFull(rand.Reader, key); randErr != nil {
		return nil, fmt.Errorf("生成本机随机主密钥失败: %w", randErr)
	}
	if platform.SupportsDPAPI() {
		if writeErr := writeVaultKeyDPAPI(keyPath, key); writeErr != nil {
			clear(key)
			return nil, fmt.Errorf("使用 Windows DPAPI 持久化主密钥失败: %w", writeErr)
		}
		return &SecretVault{key: key, protectionMode: vaultProtectionDPAPI}, nil
	}
	encoded := base64.StdEncoding.EncodeToString(key) + "\n"
	if writeErr := AtomicWriteFile(keyPath, []byte(encoded), 0o600); writeErr != nil {
		clear(key)
		return nil, fmt.Errorf("持久化本机主密钥失败: %w", writeErr)
	}
	return &SecretVault{key: key, protectionMode: vaultProtectionFileOnly}, nil
}

func loadOrMigrateVaultKey(keyPath string, raw []byte) (*SecretVault, error) {
	text := strings.TrimSpace(string(raw))
	if strings.HasPrefix(text, vaultDPAPIKeyPrefix) {
		if !platform.SupportsDPAPI() {
			return nil, errors.New("vault.key 使用 Windows DPAPI 保护，当前非 Windows 平台无法解密")
		}
		blob, decErr := base64.StdEncoding.DecodeString(strings.TrimPrefix(text, vaultDPAPIKeyPrefix))
		if decErr != nil || len(blob) == 0 {
			return nil, errors.New("解析 DPAPI vault.key 失败（已拒绝覆盖以防既有凭据永久丢失）")
		}
		key, unprotErr := platform.DPAPIUnprotectWithEntropy(blob, vaultDPAPIEntropy)
		if unprotErr != nil {
			return nil, fmt.Errorf("Windows DPAPI 解密 vault.key 失败（可能属于其他 Windows 用户或机器，已拒绝覆盖以防凭据丢失）: %w", unprotErr)
		}
		if len(key) != vaultKeyLen {
			clear(key)
			return nil, fmt.Errorf("vault.key 解密后的主密钥长度异常: %d", len(key))
		}
		return &SecretVault{key: key, protectionMode: vaultProtectionDPAPI}, nil
	}

	decoded, decErr := base64.StdEncoding.DecodeString(text)
	if decErr != nil || len(decoded) != vaultKeyLen {
		return nil, errors.New("vault.key 格式无效或已损坏（已拒绝自动覆盖以防既有凭据永久无法解密）")
	}
	if platform.SupportsDPAPI() {
		if migErr := writeVaultKeyDPAPI(keyPath, decoded); migErr != nil {
			clear(decoded)
			return nil, fmt.Errorf("升级旧版 vault.key 至 Windows DPAPI 失败: %w", migErr)
		}
		return &SecretVault{key: decoded, protectionMode: vaultProtectionDPAPI}, nil
	}
	return &SecretVault{key: decoded, protectionMode: vaultProtectionFileOnly}, nil
}

func writeVaultKeyDPAPI(keyPath string, key []byte) error {
	protected, err := platform.DPAPIProtectWithEntropy(key, vaultDPAPIEntropy, vaultDPAPIDescription)
	if err != nil {
		return err
	}
	encoded := vaultDPAPIKeyPrefix + base64.StdEncoding.EncodeToString(protected) + "\n"
	return AtomicWriteFile(keyPath, []byte(encoded), 0o600)
}

// Seal 使用随机 Nonce 对明文执行 AES-256-GCM 认证加密。
func (v *SecretVault) Seal(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	if strings.HasPrefix(plaintext, vaultPrefix) {
		return plaintext, nil
	}
	block, err := aes.NewCipher(v.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return vaultPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// Open 解密 AES-256-GCM 密文；非加密前缀原样返回以兼容只读读取。
func (v *SecretVault) Open(ciphertext string) (string, error) {
	if ciphertext == "" {
		return "", nil
	}
	if !strings.HasPrefix(ciphertext, vaultPrefix) {
		return ciphertext, nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(ciphertext, vaultPrefix))
	if err != nil {
		return "", fmt.Errorf("解析凭据密文失败: %w", err)
	}
	block, err := aes.NewCipher(v.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("凭据密文长度无效")
	}
	nonce := raw[:gcm.NonceSize()]
	body := raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, body, nil)
	if err != nil {
		return "", fmt.Errorf("解密凭据失败: %w", err)
	}
	return string(plain), nil
}

// GzipCompress 使用最高压缩率（BestCompression）对字节切片执行 gzip 压缩。
func GzipCompress(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	gw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err = gw.Write(data); err != nil {
		_ = gw.Close()
		return nil, err
	}
	if err = gw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// GzipDecompress 执行带上限保护（防 Gzip-Bomb）的 gzip 解压；maxBytes <= 0 时默认上限 64 MB。
func GzipDecompress(data []byte, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = 64 * 1024 * 1024
	}
	gr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer func() { _ = gr.Close() }()
	out, err := io.ReadAll(io.LimitReader(gr, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(out)) > maxBytes {
		return nil, errors.New("解压内容超出安全大小上限")
	}
	return out, nil
}

// EncryptBytesWithPassphrase 使用 PBKDF2-SHA256 + AES-256-GCM 加密原始字节，返回原始二进制 salt/nonce/ciphertext（零 Base64 膨胀）。
func EncryptBytesWithPassphrase(passphrase string, plaintext []byte) (salt, nonce, ciphertext []byte, iterations int, err error) {
	if strings.TrimSpace(passphrase) == "" {
		return nil, nil, nil, 0, errors.New("加密主密码不能为空")
	}
	salt = make([]byte, vaultSaltLen)
	if _, err = io.ReadFull(rand.Reader, salt); err != nil {
		return nil, nil, nil, 0, err
	}
	derivedKey, err := pbkdf2.Key(sha256.New, passphrase, salt, vaultPBKDF2Iters, vaultKeyLen)
	if err != nil {
		return nil, nil, nil, 0, err
	}
	block, err := aes.NewCipher(derivedKey)
	if err != nil {
		return nil, nil, nil, 0, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, nil, 0, err
	}
	nonce = make([]byte, gcm.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, nil, nil, 0, err
	}
	sealed := gcm.Seal(nil, nonce, plaintext, nil)
	return salt, nonce, sealed, vaultPBKDF2Iters, nil
}

// DecryptBytesWithPassphrase 使用 PBKDF2-SHA256 + AES-256-GCM 解密原始二进制密文。
func DecryptBytesWithPassphrase(passphrase string, salt, nonce, ciphertext []byte, iterations int) ([]byte, error) {
	if iterations <= 0 {
		iterations = vaultPBKDF2Iters
	}
	derivedKey, err := pbkdf2.Key(sha256.New, passphrase, salt, iterations, vaultKeyLen)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(derivedKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, errors.New("密文 Nonce 长度无效")
	}
	return gcm.Open(nil, nonce, ciphertext, nil)
}

// EncryptWithPassphrase 使用 PBKDF2-SHA256 + AES-256-GCM 加密导出快照，返回 Base64 编码的 salt/nonce/ciphertext 供 JSON 信封与离线 HTML 解密器使用。
func EncryptWithPassphrase(passphrase string, plaintext []byte) (saltB64, nonceB64, cipherB64 string, iterations int, err error) {
	salt, nonce, sealed, iters, err := EncryptBytesWithPassphrase(passphrase, plaintext)
	if err != nil {
		return "", "", "", 0, err
	}
	return base64.StdEncoding.EncodeToString(salt),
		base64.StdEncoding.EncodeToString(nonce),
		base64.StdEncoding.EncodeToString(sealed),
		iters,
		nil
}

// DecryptWithPassphrase 使用 PBKDF2-SHA256 + AES-256-GCM 解密 Base64 编码快照。
func DecryptWithPassphrase(passphrase, saltB64, nonceB64, cipherB64 string, iterations int) ([]byte, error) {
	salt, err := base64.StdEncoding.DecodeString(saltB64)
	if err != nil {
		return nil, err
	}
	nonce, err := base64.StdEncoding.DecodeString(nonceB64)
	if err != nil {
		return nil, err
	}
	ciphertext, err := base64.StdEncoding.DecodeString(cipherB64)
	if err != nil {
		return nil, err
	}
	return DecryptBytesWithPassphrase(passphrase, salt, nonce, ciphertext, iterations)
}
