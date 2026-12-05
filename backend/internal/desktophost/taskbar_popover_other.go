//go:build !windows

package desktophost

import "mote/backend/internal/core/contract"

func positionTaskbarPopoverNative(_ uintptr, _ contract.TaskbarAnchorRect, _, _ int) {}

func isPopoverWindowFocused(_ uintptr) bool { return true }
