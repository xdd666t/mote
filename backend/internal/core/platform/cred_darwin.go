//go:build darwin

package platform

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const securityBinary = "/usr/bin/security"

var (
	macosSafeStorageMu    sync.Mutex
	macosSafeStorageCache = make(map[string]cachedKeychainSecret)
)

type cachedKeychainSecret struct {
	value     string
	found     bool
	expiresAt time.Time
}

func runSecurityCmd(timeout time.Duration, args ...string) (string, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, securityBinary, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func isKeychainNotFound(stderr string) bool {
	low := strings.ToLower(stderr)
	return strings.Contains(low, "could not be found") || strings.Contains(low, "secitemnotfound")
}

func isInternetCredentialTarget(target string) bool {
	low := strings.ToLower(strings.TrimSpace(target))
	return strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "http://")
}

func parseKeychainAccountAttr(meta string) string {
	for _, line := range strings.Split(meta, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, `"acct"<blob>=`) {
			continue
		}
		val := strings.TrimSpace(strings.TrimPrefix(trimmed, `"acct"<blob>=`))
		if strings.HasPrefix(val, "0x") {
			fields := strings.Fields(val)
			if len(fields) > 0 {
				hexPart := strings.TrimPrefix(fields[0], "0x")
				if b, err := hex.DecodeString(hexPart); err == nil {
					return strings.TrimSpace(string(b))
				}
			}
		}
		if len(val) >= 2 && val[0] == '"' && val[len(val)-1] == '"' {
			return val[1 : len(val)-1]
		}
		return strings.Trim(val, `"`)
	}
	return ""
}

func decodeSecurityPassword(raw string) []byte {
	trimmed := strings.TrimRight(raw, "\r\n")
	if strings.HasPrefix(trimmed, "0x") && len(trimmed) > 2 {
		if b, err := hex.DecodeString(trimmed[2:]); err == nil {
			return b
		}
	}
	return []byte(trimmed)
}

func ReadGenericCredential(target string) ([]byte, bool, error) {
	_, secret, found, err := ReadGenericCredentialWithUser(target)
	return secret, found, err
}

func ReadGenericCredentialWithUser(target string) (string, []byte, bool, error) {
	clean := strings.TrimSpace(target)
	if clean == "" {
		return "", nil, false, nil
	}
	findCmd := "find-generic-password"
	if isInternetCredentialTarget(clean) {
		findCmd = "find-internet-password"
	}

	metaOut, metaErr, err := runSecurityCmd(10*time.Second, findCmd, "-s", clean)
	if err != nil {
		if isKeychainNotFound(metaErr) {
			return "", nil, false, nil
		}
		return "", nil, false, fmt.Errorf("读取 macOS Keychain 元数据失败 (%s): %s", clean, strings.TrimSpace(metaErr))
	}
	userName := parseKeychainAccountAttr(metaOut + "\n" + metaErr)

	passOut, passErr, err := runSecurityCmd(10*time.Second, findCmd, "-s", clean, "-w")
	if err != nil {
		if isKeychainNotFound(passErr) {
			return "", nil, false, nil
		}
		return "", nil, false, fmt.Errorf("读取 macOS Keychain 凭据失败 (%s): %s", clean, strings.TrimSpace(passErr))
	}
	return userName, decodeSecurityPassword(passOut), true, nil
}

func WriteGenericCredential(target, userName string, secret []byte) error {
	clean := strings.TrimSpace(target)
	if clean == "" {
		return errors.New("Keychain 目标名称不能为空")
	}
	acct := strings.TrimSpace(userName)
	if acct == "" {
		acct = "default"
	}
	addCmd := "add-generic-password"
	if isInternetCredentialTarget(clean) {
		addCmd = "add-internet-password"
	}
	// 使用 -U 原地更新保留原有访问控制，避免每次切号反复弹出 Keychain 授权确认
	_, stderr, err := runSecurityCmd(15*time.Second, addCmd, "-U", "-s", clean, "-a", acct, "-w", string(secret))
	if err != nil {
		return fmt.Errorf("写入 macOS Keychain 失败 (%s): %s", clean, strings.TrimSpace(stderr))
	}
	return nil
}

func DeleteGenericCredential(target string) error {
	clean := strings.TrimSpace(target)
	if clean == "" {
		return nil
	}
	delCmd := "delete-generic-password"
	if isInternetCredentialTarget(clean) {
		delCmd = "delete-internet-password"
	}
	_, stderr, err := runSecurityCmd(10*time.Second, delCmd, "-s", clean)
	if err != nil && !isKeychainNotFound(stderr) {
		return fmt.Errorf("删除 macOS Keychain 凭据失败 (%s): %s", clean, strings.TrimSpace(stderr))
	}
	return nil
}

func SupportsDPAPI() bool { return false }

func SupportsOSKeyring() bool {
	_, err := exec.LookPath(securityBinary)
	return err == nil
}

func OSKeyringMode() string {
	if SupportsOSKeyring() {
		return "macos-keychain"
	}
	return ""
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

func macosSafeStorageServiceCandidates(dataRoot string) []string {
	apps := extractSafeStorageAppNames(dataRoot)
	var out []string
	seen := make(map[string]struct{})
	add := func(s string) {
		if s == "" {
			return
		}
		if _, ok := seen[s]; ok {
			return
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	for _, app := range apps {
		add(app + " Safe Storage")
		add(app + " IDE Safe Storage")
		add(app + " App Safe Storage")
	}
	add("Code Safe Storage")
	add("Chrome Safe Storage")
	return out
}

func lookupMacOSSafeStoragePassword(service string) (string, bool) {
	now := time.Now()
	macosSafeStorageMu.Lock()
	if c, ok := macosSafeStorageCache[service]; ok && now.Before(c.expiresAt) {
		macosSafeStorageMu.Unlock()
		return c.value, c.found
	}
	macosSafeStorageMu.Unlock()

	passOut, _, err := runSecurityCmd(8*time.Second, "find-generic-password", "-s", service, "-w")
	found := err == nil && strings.TrimSpace(passOut) != ""
	val := strings.TrimRight(passOut, "\r\n")

	ttl := 45 * time.Second
	if !found {
		ttl = 20 * time.Second
	}
	macosSafeStorageMu.Lock()
	macosSafeStorageCache[service] = cachedKeychainSecret{
		value:     val,
		found:     found,
		expiresAt: now.Add(ttl),
	}
	macosSafeStorageMu.Unlock()
	return val, found
}

// DecryptElectronSafeStorage 使用 macOS Keychain Safe Storage + PBKDF2-SHA1(1003) + AES-128-CBC 解密 Electron SecretStorage。
func DecryptElectronSafeStorage(dataRoot string, encrypted []byte) ([]byte, error) {
	var prefix []byte
	switch {
	case bytes.HasPrefix(encrypted, safeStorageV10Pref):
		prefix = safeStorageV10Pref
	case bytes.HasPrefix(encrypted, safeStorageV11Pref):
		prefix = safeStorageV11Pref
	default:
		return nil, errors.New("不是有效的 macOS Electron v10/v11 加密数据")
	}

	var lastErr error
	for _, svc := range macosSafeStorageServiceCandidates(dataRoot) {
		pass, ok := lookupMacOSSafeStoragePassword(svc)
		if !ok {
			continue
		}
		if key, err := DeriveSafeStorageCBCKey(pass, 1003); err == nil {
			plain, decErr := DecryptSafeStorageCBC(prefix, key, encrypted)
			clear(key)
			if decErr == nil {
				return plain, nil
			}
			lastErr = decErr
		}
		if bytes.Equal(prefix, safeStorageV11Pref) {
			if key, err := DeriveSafeStorageCBCKey(pass, 1); err == nil {
				plain, decErr := DecryptSafeStorageCBC(prefix, key, encrypted)
				clear(key)
				if decErr == nil {
					return plain, nil
				}
				lastErr = decErr
			}
		}
	}
	if lastErr != nil {
		return nil, fmt.Errorf("macOS Electron SafeStorage 解密失败: %w", lastErr)
	}
	return nil, errors.New("未在 macOS Keychain 中找到对应的 Electron Safe Storage 密钥")
}

// EncryptElectronSafeStorage 使用 macOS Keychain Safe Storage + PBKDF2-SHA1(1003) 加密为 Electron v10 AES-128-CBC 密文。
func EncryptElectronSafeStorage(dataRoot string, plain []byte) ([]byte, error) {
	for _, svc := range macosSafeStorageServiceCandidates(dataRoot) {
		pass, ok := lookupMacOSSafeStoragePassword(svc)
		if !ok {
			continue
		}
		key, err := DeriveSafeStorageCBCKey(pass, 1003)
		if err != nil {
			continue
		}
		sealed, encErr := EncryptSafeStorageCBC(safeStorageV10Pref, key, plain)
		clear(key)
		if encErr == nil {
			return sealed, nil
		}
	}
	return nil, errors.New("未在 macOS Keychain 中找到对应的 Electron Safe Storage 密钥，无法加密写入")
}
