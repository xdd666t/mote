//go:build linux

package platform

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

func runSecretTool(timeout time.Duration, stdin []byte, args ...string) (string, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "secret-tool", args...)
	if len(stdin) > 0 {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func hasLinuxSessionBus() bool {
	if strings.TrimSpace(os.Getenv("DBUS_SESSION_BUS_ADDRESS")) != "" {
		return true
	}
	uid := os.Getuid()
	if uid >= 0 {
		if _, err := os.Stat(fmt.Sprintf("/run/user/%d/bus", uid)); err == nil {
			return true
		}
	}
	return false
}

func SupportsDPAPI() bool { return false }

func SupportsOSKeyring() bool {
	if !hasLinuxSessionBus() {
		return false
	}
	_, err := exec.LookPath("secret-tool")
	return err == nil
}

func OSKeyringMode() string {
	if SupportsOSKeyring() {
		return "linux-libsecret"
	}
	return ""
}

func parseSecretToolSearchUser(out string) string {
	for _, line := range strings.Split(out, "\n") {
		trimmed := strings.TrimSpace(line)
		for _, pref := range []string{"attribute.username =", "attribute.account =", "attribute.user ="} {
			if strings.HasPrefix(trimmed, pref) {
				if val := strings.TrimSpace(strings.TrimPrefix(trimmed, pref)); val != "" {
					return val
				}
			}
		}
	}
	return ""
}

func ReadGenericCredential(target string) ([]byte, bool, error) {
	_, secret, found, err := ReadGenericCredentialWithUser(target)
	return secret, found, err
}

func ReadGenericCredentialWithUser(target string) (string, []byte, bool, error) {
	clean := strings.TrimSpace(target)
	if clean == "" || !SupportsOSKeyring() {
		return "", nil, false, nil
	}
	for _, attr := range []string{"service", "application", "target"} {
		out, _, err := runSecretTool(8*time.Second, nil, "lookup", attr, clean)
		if err == nil && len(out) > 0 {
			userName := ""
			if searchOut, _, sErr := runSecretTool(6*time.Second, nil, "search", attr, clean); sErr == nil {
				userName = parseSecretToolSearchUser(searchOut)
			}
			return userName, []byte(strings.TrimRight(out, "\r\n")), true, nil
		}
	}
	return "", nil, false, nil
}

func WriteGenericCredential(target, userName string, secret []byte) error {
	clean := strings.TrimSpace(target)
	if clean == "" {
		return errors.New("Secret Service 目标名称不能为空")
	}
	if !SupportsOSKeyring() {
		return errors.New("当前 Linux 环境未检测到 secret-tool 或桌面会话 D-Bus")
	}
	acct := strings.TrimSpace(userName)
	if acct == "" {
		acct = "default"
	}
	_, stderr, err := runSecretTool(12*time.Second, secret, "store", "--label="+clean, "service", clean, "username", acct)
	if err != nil {
		return fmt.Errorf("写入 Linux Secret Service 失败 (%s): %s", clean, strings.TrimSpace(stderr))
	}
	return nil
}

func DeleteGenericCredential(target string) error {
	clean := strings.TrimSpace(target)
	if clean == "" || !SupportsOSKeyring() {
		return nil
	}
	_, _, _ = runSecretTool(8*time.Second, nil, "clear", "service", clean)
	return nil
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

func lookupLinuxSafeStorageV11Key(dataRoot string) ([]byte, bool) {
	if !SupportsOSKeyring() {
		return nil, false
	}
	candidates := append(extractSafeStorageAppNames(dataRoot), "code", "Code", "chromium", "chrome")
	seen := make(map[string]struct{}, len(candidates))
	for _, app := range candidates {
		if app == "" {
			continue
		}
		if _, dup := seen[app]; dup {
			continue
		}
		seen[app] = struct{}{}
		out, _, err := runSecretTool(6*time.Second, nil, "lookup", "application", app)
		if err == nil {
			pass := strings.TrimRight(out, "\r\n")
			if pass != "" {
				if key, kErr := DeriveSafeStorageCBCKey(pass, 1); kErr == nil {
					return key, true
				}
			}
		}
	}
	return nil, false
}

// DecryptElectronSafeStorage 支持 Linux Electron v11（Secret Service）与 v10（peanuts / 空串回退）AES-128-CBC 解密。
func DecryptElectronSafeStorage(dataRoot string, encrypted []byte) ([]byte, error) {
	switch {
	case bytes.HasPrefix(encrypted, safeStorageV11Pref):
		if key, ok := lookupLinuxSafeStorageV11Key(dataRoot); ok {
			plain, err := DecryptSafeStorageCBC(safeStorageV11Pref, key, encrypted)
			clear(key)
			if err == nil {
				return plain, nil
			}
		}
		if emptyKey, err := DeriveSafeStorageCBCKey("", 1); err == nil {
			plain, decErr := DecryptSafeStorageCBC(safeStorageV11Pref, emptyKey, encrypted)
			clear(emptyKey)
			if decErr == nil {
				return plain, nil
			}
		}
		return nil, errors.New("无法从 Linux Secret Service 解密 Electron v11 SafeStorage 密文")

	case bytes.HasPrefix(encrypted, safeStorageV10Pref):
		for _, fallbackPass := range []string{"peanuts", ""} {
			if key, err := DeriveSafeStorageCBCKey(fallbackPass, 1); err == nil {
				plain, decErr := DecryptSafeStorageCBC(safeStorageV10Pref, key, encrypted)
				clear(key)
				if decErr == nil {
					return plain, nil
				}
			}
		}
		return nil, errors.New("Linux Electron v10 SafeStorage 解密失败")

	default:
		return nil, errors.New("不是有效的 Linux Electron v10/v11 加密数据")
	}
}

// EncryptElectronSafeStorage 在 Linux 优先使用 Secret Service 加密为 v11；无 keyring 时回退标准 Chromium v10 peanuts 加密。
func EncryptElectronSafeStorage(dataRoot string, plain []byte) ([]byte, error) {
	if key, ok := lookupLinuxSafeStorageV11Key(dataRoot); ok {
		defer clear(key)
		return EncryptSafeStorageCBC(safeStorageV11Pref, key, plain)
	}
	fallbackKey, err := DeriveSafeStorageCBCKey("peanuts", 1)
	if err != nil {
		return nil, err
	}
	defer clear(fallbackKey)
	return EncryptSafeStorageCBC(safeStorageV10Pref, fallbackKey, plain)
}
