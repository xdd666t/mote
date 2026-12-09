//go:build windows

package platform

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	credTypeGeneric         = 1
	credPersistLocalMachine = 2
	credMaxBlobSize         = 5 * 512
	winErrNotFound          = 1168
	winErrNotEnoughMemory   = 8
	cryptProtectUIForbidden = 0x01
)

var (
	advapi32DLL        = syscall.NewLazyDLL("advapi32.dll")
	procCredReadW      = advapi32DLL.NewProc("CredReadW")
	procCredWriteW     = advapi32DLL.NewProc("CredWriteW")
	procCredDeleteW    = advapi32DLL.NewProc("CredDeleteW")
	procCredFree       = advapi32DLL.NewProc("CredFree")
	crypt32DLL         = syscall.NewLazyDLL("crypt32.dll")
	procCryptProtect   = crypt32DLL.NewProc("CryptProtectData")
	procCryptUnprotect = crypt32DLL.NewProc("CryptUnprotectData")
	kernel32CredDLL    = syscall.NewLazyDLL("kernel32.dll")
	procLocalFree      = kernel32CredDLL.NewProc("LocalFree")
)

type winCredentialW struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        syscall.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

type cryptoDataBlob struct {
	cbData uint32
	pbData *byte
}

// ReadCredential 按结构化定位符读取 Windows Credential Manager 通用凭据。
func ReadCredential(spec CredentialSpec) ([]byte, bool, error) {
	_, secret, found, err := ReadCredentialWithUser(spec)
	return secret, found, err
}

// ReadCredentialWithUser 读取 Windows Credential Manager 通用凭据的 UserName 与密钥字节。
func ReadCredentialWithUser(spec CredentialSpec) (string, []byte, bool, error) {
	target := spec.EffectiveWindowsTarget()
	if target == "" {
		return "", nil, false, nil
	}
	targetPtr, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return "", nil, false, err
	}
	var credPtr *winCredentialW
	r1, _, callErr := procCredReadW.Call(
		uintptr(unsafe.Pointer(targetPtr)),
		credTypeGeneric,
		0,
		uintptr(unsafe.Pointer(&credPtr)),
	)
	if r1 == 0 {
		var errno syscall.Errno
		if errors.As(callErr, &errno) && errno == winErrNotFound {
			return "", nil, false, nil
		}
		return "", nil, false, fmt.Errorf("读取 Windows 系统凭据失败 (%s): %w", target, callErr)
	}
	if credPtr == nil {
		return "", nil, false, nil
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(credPtr)))

	userName := ""
	if credPtr.UserName != nil {
		userName = utf16PtrToString(credPtr.UserName)
	}
	if credPtr.CredentialBlob == nil || credPtr.CredentialBlobSize == 0 {
		return userName, nil, true, nil
	}
	src := unsafe.Slice(credPtr.CredentialBlob, credPtr.CredentialBlobSize)
	out := make([]byte, len(src))
	copy(out, src)
	return userName, out, true, nil
}

func utf16PtrToString(p *uint16) string {
	if p == nil {
		return ""
	}
	n := 0
	for n < 4096 {
		v := *(*uint16)(unsafe.Add(unsafe.Pointer(p), uintptr(n)*2))
		if v == 0 {
			break
		}
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice(p, n))
}

// WriteCredential 写入或覆盖 Windows Credential Manager 通用凭据。
func WriteCredential(spec CredentialSpec, secret []byte) error {
	target := spec.EffectiveWindowsTarget()
	userName := spec.EffectiveAccount()
	if target == "" {
		return errors.New("Windows 系统凭据目标名称不能为空")
	}
	if len(secret) > credMaxBlobSize {
		return fmt.Errorf("Windows 系统凭据内容超过上限 (%d > %d)", len(secret), credMaxBlobSize)
	}
	targetPtr, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	userPtr, err := syscall.UTF16PtrFromString(userName)
	if err != nil {
		return err
	}
	var blobPtr *byte
	if len(secret) > 0 {
		blobPtr = &secret[0]
	}
	cred := winCredentialW{
		Type:               credTypeGeneric,
		TargetName:         targetPtr,
		CredentialBlobSize: uint32(len(secret)),
		CredentialBlob:     blobPtr,
		Persist:            credPersistLocalMachine,
		UserName:           userPtr,
	}
	r1, _, callErr := procCredWriteW.Call(uintptr(unsafe.Pointer(&cred)), 0)
	if r1 == 0 {
		var errno syscall.Errno
		if errors.As(callErr, &errno) && errno == winErrNotEnoughMemory {
			return fmt.Errorf("Windows 系统凭据库容量不足")
		}
		return fmt.Errorf("写入 Windows 系统凭据失败 (%s): %w", target, callErr)
	}
	return nil
}

// DeleteCredential 删除 Windows Credential Manager 通用凭据（不存在时静默成功）。
func DeleteCredential(spec CredentialSpec) error {
	target := spec.EffectiveWindowsTarget()
	if target == "" {
		return nil
	}
	targetPtr, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	r1, _, callErr := procCredDeleteW.Call(uintptr(unsafe.Pointer(targetPtr)), credTypeGeneric, 0)
	if r1 == 0 {
		var errno syscall.Errno
		if errors.As(callErr, &errno) && errno == winErrNotFound {
			return nil
		}
		return fmt.Errorf("删除 Windows 系统凭据失败 (%s): %w", target, callErr)
	}
	return nil
}

// SupportsDPAPI 报告当前运行平台是否支持 Windows DPAPI 当前用户上下文加密。
func SupportsDPAPI() bool {
	return true
}

func SupportsOSKeyring() bool { return false }

func OSKeyringMode() string { return "windows-dpapi" }

// DPAPIProtect 使用当前 Windows 登录用户上下文（CurrentUser + UIForbidden）加密敏感数据块。
func DPAPIProtect(plain []byte) ([]byte, error) {
	return DPAPIProtectWithEntropy(plain, nil, "")
}

// DPAPIProtectWithEntropy 使用当前 Windows 登录用户上下文及可选附加熵加密敏感数据块。
func DPAPIProtectWithEntropy(plain, entropy []byte, description string) ([]byte, error) {
	if len(plain) == 0 {
		return nil, errors.New("DPAPI 明文为空")
	}
	in := cryptoDataBlob{
		cbData: uint32(len(plain)),
		pbData: &plain[0],
	}
	var descPtr *uint16
	var descArg uintptr
	if description != "" {
		var err error
		descPtr, err = syscall.UTF16PtrFromString(description)
		if err != nil {
			return nil, fmt.Errorf("编码 DPAPI 描述信息失败: %w", err)
		}
		descArg = uintptr(unsafe.Pointer(descPtr))
	}
	var entropyBlob cryptoDataBlob
	var entropyArg uintptr
	if len(entropy) > 0 {
		entropyBlob = cryptoDataBlob{
			cbData: uint32(len(entropy)),
			pbData: &entropy[0],
		}
		entropyArg = uintptr(unsafe.Pointer(&entropyBlob))
	}
	var out cryptoDataBlob
	r1, _, callErr := procCryptProtect.Call(
		uintptr(unsafe.Pointer(&in)),
		descArg,
		entropyArg,
		0,
		0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&out)),
	)
	runtime.KeepAlive(plain)
	runtime.KeepAlive(entropy)
	runtime.KeepAlive(descPtr)
	runtime.KeepAlive(&in)
	runtime.KeepAlive(&entropyBlob)
	if r1 == 0 {
		return nil, fmt.Errorf("Windows DPAPI 加密失败: %w", callErr)
	}
	if out.pbData == nil || out.cbData == 0 {
		if out.pbData != nil {
			_, _, _ = procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
		}
		return nil, errors.New("Windows DPAPI 加密返回空密文")
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))

	src := unsafe.Slice(out.pbData, out.cbData)
	res := make([]byte, len(src))
	copy(res, src)
	return res, nil
}

// DPAPIUnprotect 使用当前 Windows 登录用户上下文解密 DPAPI 数据块。
func DPAPIUnprotect(blob []byte) ([]byte, error) {
	return DPAPIUnprotectWithEntropy(blob, nil)
}

// DPAPIUnprotectWithEntropy 使用当前 Windows 登录用户上下文及可选附加熵解密 DPAPI 数据块。
func DPAPIUnprotectWithEntropy(blob, entropy []byte) ([]byte, error) {
	if len(blob) == 0 {
		return nil, errors.New("DPAPI 密文为空")
	}
	in := cryptoDataBlob{
		cbData: uint32(len(blob)),
		pbData: &blob[0],
	}
	var entropyBlob cryptoDataBlob
	var entropyArg uintptr
	if len(entropy) > 0 {
		entropyBlob = cryptoDataBlob{
			cbData: uint32(len(entropy)),
			pbData: &entropy[0],
		}
		entropyArg = uintptr(unsafe.Pointer(&entropyBlob))
	}
	var out cryptoDataBlob
	r1, _, callErr := procCryptUnprotect.Call(
		uintptr(unsafe.Pointer(&in)),
		0,
		entropyArg,
		0,
		0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&out)),
	)
	runtime.KeepAlive(blob)
	runtime.KeepAlive(entropy)
	runtime.KeepAlive(&in)
	runtime.KeepAlive(&entropyBlob)
	if r1 == 0 {
		return nil, fmt.Errorf("Windows DPAPI 解密失败: %w", callErr)
	}
	if out.pbData == nil || out.cbData == 0 {
		if out.pbData != nil {
			_, _, _ = procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
		}
		return []byte{}, nil
	}
	src := unsafe.Slice(out.pbData, out.cbData)
	res := make([]byte, len(src))
	copy(res, src)
	clear(src)
	_, _, _ = procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	return res, nil
}

func loadElectronAESKey(dataRoot string) ([]byte, error) {
	localStatePath := filepath.Join(dataRoot, "Local State")
	raw, err := os.ReadFile(localStatePath)
	if err != nil {
		return nil, fmt.Errorf("读取 Local State 失败: %w", err)
	}
	var doc struct {
		OSCrypt struct {
			EncryptedKey string `json:"encrypted_key"`
		} `json:"os_crypt"`
	}
	if err = json.Unmarshal(raw, &doc); err != nil || doc.OSCrypt.EncryptedKey == "" {
		return nil, errors.New("Local State 中缺少 os_crypt.encrypted_key")
	}
	keyBlob, err := base64.StdEncoding.DecodeString(doc.OSCrypt.EncryptedKey)
	if err != nil || len(keyBlob) < 6 || string(keyBlob[:5]) != "DPAPI" {
		return nil, errors.New("Local State 密钥前缀不是 DPAPI")
	}
	aesKey, err := DPAPIUnprotect(keyBlob[5:])
	if err != nil {
		return nil, err
	}
	if len(aesKey) != 32 {
		clear(aesKey)
		return nil, fmt.Errorf("解密后的 AES 密钥长度异常: %d", len(aesKey))
	}
	return aesKey, nil
}

// DecryptElectronSafeStorage 解密 Windows Electron/Chromium Local State + v10 AES-256-GCM SecretStorage 密文。
func DecryptElectronSafeStorage(dataRoot string, encrypted []byte) ([]byte, error) {
	if len(encrypted) < 31 || string(encrypted[:3]) != "v10" {
		return nil, errors.New("不是有效的 Windows Electron v10 加密数据")
	}
	aesKey, err := loadElectronAESKey(dataRoot)
	if err != nil {
		return nil, err
	}
	defer clear(aesKey)
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := encrypted[3:15]
	ciphertext := encrypted[15:]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("Electron AES-GCM 解密失败: %w", err)
	}
	return plain, nil
}

// DecryptElectronSafeStorageForApp 在 Windows 侧直接读取目标目录 Local State DPAPI 密钥（忽略 appHints）。
func DecryptElectronSafeStorageForApp(dataRoot string, _ []string, encrypted []byte) ([]byte, error) {
	return DecryptElectronSafeStorage(dataRoot, encrypted)
}

// EncryptElectronSafeStorageForApp 在 Windows 侧直接读取目标目录 Local State DPAPI 密钥（忽略 appHints）。
func EncryptElectronSafeStorageForApp(dataRoot string, _ []string, plain []byte) ([]byte, error) {
	return EncryptElectronSafeStorage(dataRoot, plain)
}

// EncryptElectronSafeStorage 使用目标客户端 Local State 的 DPAPI AES-256-GCM 密钥加密为 Windows Electron v10 密文。
func EncryptElectronSafeStorage(dataRoot string, plain []byte) ([]byte, error) {
	aesKey, err := loadElectronAESKey(dataRoot)
	if err != nil {
		return nil, err
	}
	defer clear(aesKey)
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, 12)
	if _, err = rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("生成 Electron AES-GCM 随机数失败: %w", err)
	}
	ciphertext := gcm.Seal(nil, nonce, plain, nil)
	out := make([]byte, 0, 3+len(nonce)+len(ciphertext))
	out = append(out, 'v', '1', '0')
	out = append(out, nonce...)
	out = append(out, ciphertext...)
	return out, nil
}
