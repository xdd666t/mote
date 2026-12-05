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
)

const (
	vaultPrefix         = "enc:v1:"
	vaultKeyLen         = 32
	vaultPBKDF2Iters    = 210_000
	vaultSaltLen        = 16
)

// SecretVault 使用本机 256-bit 随机主密钥对敏感 API Key / OAuth Token 进行 AES-256-GCM 静态加密。
type SecretVault struct {
	key []byte
}

// OpenSecretVault 在数据目录中加载或初始化本机加密主密钥（严禁明文回退或弱混淆）。
func OpenSecretVault(dataDir string) (*SecretVault, error) {
	keyPath := filepath.Join(dataDir, "vault.key")
	raw, err := os.ReadFile(keyPath)
	if err == nil {
		decoded, decErr := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
		if decErr == nil && len(decoded) == vaultKeyLen {
			return &SecretVault{key: decoded}, nil
		}
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("读取本机密钥文件失败: %w", err)
	}

	key := make([]byte, vaultKeyLen)
	if _, randErr := io.ReadFull(rand.Reader, key); randErr != nil {
		return nil, fmt.Errorf("生成本机随机主密钥失败: %w", randErr)
	}
	encoded := base64.StdEncoding.EncodeToString(key) + "\n"
	if writeErr := AtomicWriteFile(keyPath, []byte(encoded), 0o600); writeErr != nil {
		return nil, fmt.Errorf("持久化本机主密钥失败: %w", writeErr)
	}
	return &SecretVault{key: key}, nil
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
