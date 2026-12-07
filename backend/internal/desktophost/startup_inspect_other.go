//go:build !windows

package desktophost

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo"

	"mote/backend/internal/core/foundation"
)

func inspectOpenAtLoginNative() foundation.StartupStatus {
	curExe := ""
	if exe, err := os.Executable(); err == nil {
		if realPath, err := filepath.EvalSymlinks(exe); err == nil {
			exe = realPath
		}
		curExe = filepath.Clean(exe)
	}
	if mygo.App.OpenAtLogin() {
		return foundation.StartupStatus{
			State:          foundation.StartupStateEnabled,
			Enabled:        true,
			RegisteredPath: curExe,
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
