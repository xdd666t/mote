//go:build !windows

package desktophost

func bringWindowToFront(_ uintptr, _ bool) {}
