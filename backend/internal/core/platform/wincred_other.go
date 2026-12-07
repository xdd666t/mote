//go:build !windows

package platform

import "errors"

func ReadGenericCredential(_ string) ([]byte, bool, error) {
	return nil, false, nil
}

func ReadGenericCredentialWithUser(_ string) (string, []byte, bool, error) {
	return "", nil, false, nil
}

func WriteGenericCredential(_, _ string, _ []byte) error {
	return errors.New("当前平台不支持 Windows Credential Manager")
}

func DeleteGenericCredential(_ string) error {
	return nil
}

func SupportsDPAPI() bool {
	return false
}

func DPAPIProtect(_ []byte) ([]byte, error) {
	return nil, errors.New("当前平台不支持 Windows DPAPI")
}

func DPAPIProtectWithEntropy(_, _ []byte, _ string) ([]byte, error) {
	return nil, errors.New("当前平台不支持 Windows DPAPI")
}

func DPAPIUnprotect(_ []byte) ([]byte, error) {
	return nil, errors.New("当前平台不支持 Windows DPAPI")
}

func DPAPIUnprotectWithEntropy(_, _ []byte) ([]byte, error) {
	return nil, errors.New("当前平台不支持 Windows DPAPI")
}

func DecryptElectronSafeStorage(_ string, _ []byte) ([]byte, error) {
	return nil, errors.New("当前平台不支持 Windows Electron SafeStorage 解密")
}

func EncryptElectronSafeStorage(_ string, _ []byte) ([]byte, error) {
	return nil, errors.New("当前平台不支持 Windows Electron SafeStorage 加密")
}
