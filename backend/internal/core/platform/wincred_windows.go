//go:build windows

package platform

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

const (
	credTypeGeneric         = 1
	credPersistLocalMachine = 2
	credMaxBlobSize         = 5 * 512
	winErrNotFound          = 1168
	winErrNotEnoughMemory   = 8
)

var (
	advapi32DLL          = syscall.NewLazyDLL("advapi32.dll")
	procCredReadW        = advapi32DLL.NewProc("CredReadW")
	procCredWriteW       = advapi32DLL.NewProc("CredWriteW")
	procCredDeleteW      = advapi32DLL.NewProc("CredDeleteW")
	procCredFree         = advapi32DLL.NewProc("CredFree")
	crypt32DLL           = syscall.NewLazyDLL("crypt32.dll")
	procCryptUnprotect   = crypt32DLL.NewProc("CryptUnprotectData")
	kernel32CredDLL      = syscall.NewLazyDLL("kernel32.dll")
	procLocalFree        = kernel32CredDLL.NewProc("LocalFree")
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

// ReadGenericCredential 读取 Windows Credential Manager 通用凭据。
func ReadGenericCredential(target string) ([]byte, bool, error) {
	targetPtr, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return nil, false, err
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
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("读取 Windows 系统凭据失败 (%s): %w", target, callErr)
	}
	if credPtr == nil {
		return nil, false, nil
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(credPtr)))

	if credPtr.CredentialBlob == nil || credPtr.CredentialBlobSize == 0 {
		return nil, false, nil
	}
	src := unsafe.Slice(credPtr.CredentialBlob, credPtr.CredentialBlobSize)
	out := make([]byte, len(src))
	copy(out, src)
	return out, true, nil
}

// WriteGenericCredential 写入或覆盖 Windows Credential Manager 通用凭据。
func WriteGenericCredential(target, userName string, secret []byte) error {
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

// DeleteGenericCredential 删除 Windows Credential Manager 通用凭据（不存在时静默成功）。
func DeleteGenericCredential(target string) error {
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

// DPAPIUnprotect 使用当前 Windows 登录用户上下文解密 DPAPI 数据块。
func DPAPIUnprotect(blob []byte) ([]byte, error) {
	if len(blob) == 0 {
		return nil, errors.New("DPAPI 密文为空")
	}
	in := cryptoDataBlob{
		cbData: uint32(len(blob)),
		pbData: &blob[0],
	}
	var out cryptoDataBlob
	r1, _, callErr := procCryptUnprotect.Call(
		uintptr(unsafe.Pointer(&in)),
		0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(&out)),
	)
	if r1 == 0 {
		return nil, fmt.Errorf("Windows DPAPI 解密失败: %w", callErr)
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))

	if out.pbData == nil || out.cbData == 0 {
		return []byte{}, nil
	}
	src := unsafe.Slice(out.pbData, out.cbData)
	res := make([]byte, len(src))
	copy(res, src)
	return res, nil
}

// DecryptElectronSafeStorage 解密 Windows Electron/Chromium Local State + v10 AES-256-GCM SecretStorage 密文。
func DecryptElectronSafeStorage(dataRoot string, encrypted []byte) ([]byte, error) {
	if len(encrypted) < 31 || string(encrypted[:3]) != "v10" {
		return nil, errors.New("不是有效的 Windows Electron v10 加密数据")
	}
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
	defer clear(aesKey)
	if len(aesKey) != 32 {
		return nil, fmt.Errorf("解密后的 AES 密钥长度异常: %d", len(aesKey))
	}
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
