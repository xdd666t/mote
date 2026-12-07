//go:build windows

package desktophost

import (
	"syscall"
	"unsafe"
)

var (
	trayReadyUser32     = syscall.NewLazyDLL("user32.dll")
	procTrayFindWindow  = trayReadyUser32.NewProc("FindWindowW")
	procTrayFindChild   = trayReadyUser32.NewProc("FindWindowExW")
)

// IsShellTrayReady 检测 Windows 任务栏与系统托盘通知区是否已完成初始化，避免登录早期 NIM_ADD 静默丢失图标。
func IsShellTrayReady() bool {
	tbCls, err := syscall.UTF16PtrFromString("Shell_TrayWnd")
	if err != nil {
		return true
	}
	tbHwnd, _, _ := procTrayFindWindow.Call(uintptr(unsafe.Pointer(tbCls)), 0)
	if tbHwnd == 0 {
		return false
	}
	notifyCls, err := syscall.UTF16PtrFromString("TrayNotifyWnd")
	if err != nil {
		return true
	}
	notifyHwnd, _, _ := procTrayFindChild.Call(tbHwnd, 0, uintptr(unsafe.Pointer(notifyCls)), 0)
	return notifyHwnd != 0
}
