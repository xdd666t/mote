//go:build windows

package desktophost

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows/registry"

	"mote/backend/internal/core/foundation"
)

const (
	winStartupRunKey      = `Software\Microsoft\Windows\CurrentVersion\Run`
	winStartupApprovedKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
	winStartupAppID       = "io.github.xdd666t.mote"
	winStartupLoginArg    = "--mygo-opened-at-login"
)

func inspectOpenAtLoginNative() foundation.StartupStatus {
	curExe := resolveCurrentExecutablePath()
	candidates := startupRegistryValueNames()

	for _, name := range candidates {
		cmd, ok := readHKCUStringValue(winStartupRunKey, name)
		if !ok || strings.TrimSpace(cmd) == "" {
			continue
		}
		regPath := extractExePathFromRunCommand(cmd)
		if isStartupBlockedInApproved(name) {
			return foundation.StartupStatus{
				State:          foundation.StartupStateBlockedBySystem,
				Enabled:        false,
				RegisteredPath: regPath,
				CurrentExePath: curExe,
				Detail:         "开机自启已被 Windows 任务管理器或系统启动设置禁用",
			}
		}
		expected := buildExpectedRunCommand(curExe)
		if expected == "" || !strings.EqualFold(strings.TrimSpace(cmd), expected) {
			return foundation.StartupStatus{
				State:          foundation.StartupStateStalePath,
				Enabled:        false,
				RegisteredPath: regPath,
				CurrentExePath: curExe,
				Detail:         "系统自启项指向旧安装路径，点击修复即可同步到当前程序",
			}
		}
		return foundation.StartupStatus{
			State:          foundation.StartupStateEnabled,
			Enabled:        true,
			RegisteredPath: regPath,
			CurrentExePath: curExe,
			Detail:         "已生效，系统登录后自动启动当前程序",
		}
	}

	return foundation.StartupStatus{
		State:          foundation.StartupStateDisabled,
		Enabled:        false,
		CurrentExePath: curExe,
		Detail:         "未启用开机自启",
	}
}

func startupRegistryValueNames() []string {
	primary := winStartupAppID
	if !mygo.App.IsPackaged() {
		if appName := strings.TrimSpace(mygo.App.Name()); appName != "" {
			return []string{appName, winStartupAppID}
		}
	}
	names := []string{primary}
	if appName := strings.TrimSpace(mygo.App.Name()); appName != "" && !strings.EqualFold(appName, primary) {
		names = append(names, appName)
	}
	return names
}

func resolveCurrentExecutablePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if realPath, err := filepath.EvalSymlinks(exe); err == nil {
		exe = realPath
	}
	return filepath.Clean(exe)
}

func buildExpectedRunCommand(exe string) string {
	clean := strings.TrimSpace(exe)
	if clean == "" {
		return ""
	}
	return `"` + clean + `" ` + winStartupLoginArg
}

func extractExePathFromRunCommand(cmd string) string {
	trimmed := strings.TrimSpace(cmd)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, `"`) {
		rest := trimmed[1:]
		if end := strings.Index(rest, `"`); end > 0 {
			return filepath.Clean(strings.TrimSpace(rest[:end]))
		}
	}
	if idx := strings.Index(trimmed, " "); idx > 0 {
		return filepath.Clean(strings.TrimSpace(trimmed[:idx]))
	}
	return filepath.Clean(trimmed)
}

func readHKCUStringValue(subkey, name string) (string, bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, subkey, registry.QUERY_VALUE)
	if err != nil {
		return "", false
	}
	defer k.Close()
	val, _, err := k.GetStringValue(name)
	if err != nil {
		return "", false
	}
	return val, true
}

func isStartupBlockedInApproved(name string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, winStartupApprovedKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	raw, _, err := k.GetBinaryValue(name)
	if err != nil || len(raw) == 0 {
		return false
	}
	// Windows StartupApproved 首字节奇数表示在任务管理器中被禁用（0x03/0x07 等），偶数（0x02）表示启用。
	return raw[0]&1 == 1
}
