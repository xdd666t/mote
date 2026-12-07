//go:build !windows

package desktophost

// IsShellTrayReady 在非 Windows 平台默认就绪。
func IsShellTrayReady() bool {
	return true
}
