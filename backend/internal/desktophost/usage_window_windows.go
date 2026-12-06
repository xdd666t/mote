//go:build windows

package desktophost

import "unsafe"

func applyUsageWindowCorners(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	pref := uint32(popDWMWCP_ROUND)
	_, _, _ = procPopDwmSetAttr.Call(hwnd, popDWMWA_CORNER_PREF, uintptr(unsafe.Pointer(&pref)), unsafe.Sizeof(pref))
}
