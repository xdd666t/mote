//go:build windows

package desktophost

import (
	"runtime"
	"syscall"
)

var (
	fgUser32   = syscall.NewLazyDLL("user32.dll")
	fgKernel32 = syscall.NewLazyDLL("kernel32.dll")

	procFgIsIconic                 = fgUser32.NewProc("IsIconic")
	procFgShowWindow               = fgUser32.NewProc("ShowWindow")
	procFgSetWindowPos             = fgUser32.NewProc("SetWindowPos")
	procFgBringWindowToTop         = fgUser32.NewProc("BringWindowToTop")
	procFgGetForegroundWindow      = fgUser32.NewProc("GetForegroundWindow")
	procFgSetForegroundWindow      = fgUser32.NewProc("SetForegroundWindow")
	procFgGetWindowThreadProcessId = fgUser32.NewProc("GetWindowThreadProcessId")
	procFgAttachThreadInput        = fgUser32.NewProc("AttachThreadInput")
	procFgGetCurrentThreadId       = fgKernel32.NewProc("GetCurrentThreadId")
)

const (
	fgSWRestore      = 9
	fgHWNDTopmost    = ^uintptr(0) // -1
	fgSWPNoSize      = 0x0001
	fgSWPNoMove      = 0x0002
	fgSWPShowWindow  = 0x0040
)

// bringWindowToFront 确保窗口在 Windows 下解除最小化、应用 TOPMOST 层级，并尽可能突破后台进程前台激活锁聚焦到最前。
func bringWindowToFront(hwnd uintptr, alwaysOnTop bool) {
	if hwnd == 0 {
		return
	}
	if iconic, _, _ := procFgIsIconic.Call(hwnd); iconic != 0 {
		_, _, _ = procFgShowWindow.Call(hwnd, fgSWRestore)
	}
	if alwaysOnTop {
		_, _, _ = procFgSetWindowPos.Call(hwnd, fgHWNDTopmost, 0, 0, 0, 0, fgSWPNoMove|fgSWPNoSize|fgSWPShowWindow)
	}
	_, _, _ = procFgBringWindowToTop.Call(hwnd)
	_, _, _ = procFgSetForegroundWindow.Call(hwnd)

	fg, _, _ := procFgGetForegroundWindow.Call()
	if fg == hwnd {
		return
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	curTid, _, _ := procFgGetCurrentThreadId.Call()
	var fgTid, winTid uintptr
	if fg != 0 {
		fgTid, _, _ = procFgGetWindowThreadProcessId.Call(fg, 0)
	}
	winTid, _, _ = procFgGetWindowThreadProcessId.Call(hwnd, 0)

	attachedFg := false
	if fgTid != 0 && fgTid != curTid {
		if r, _, _ := procFgAttachThreadInput.Call(curTid, fgTid, 1); r != 0 {
			attachedFg = true
			defer func() {
				_, _, _ = procFgAttachThreadInput.Call(curTid, fgTid, 0)
			}()
		}
	}
	if winTid != 0 && winTid != curTid && winTid != fgTid {
		if r, _, _ := procFgAttachThreadInput.Call(curTid, winTid, 1); r != 0 {
			defer func() {
				_, _, _ = procFgAttachThreadInput.Call(curTid, winTid, 0)
			}()
		}
	}

	if alwaysOnTop {
		_, _, _ = procFgSetWindowPos.Call(hwnd, fgHWNDTopmost, 0, 0, 0, 0, fgSWPNoMove|fgSWPNoSize|fgSWPShowWindow)
	}
	if attachedFg || winTid != 0 {
		_, _, _ = procFgBringWindowToTop.Call(hwnd)
		_, _, _ = procFgSetForegroundWindow.Call(hwnd)
	}
}
