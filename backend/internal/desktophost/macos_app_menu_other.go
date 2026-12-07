//go:build !darwin

package desktophost

// ConfigureMacOSAppMenu 在非 macOS 平台上为空实现。
func ConfigureMacOSAppMenu() {}

// ApplyMacOSDockVisibility 在非 macOS 平台上为空实现。
func ApplyMacOSDockVisibility(_ bool) {}
