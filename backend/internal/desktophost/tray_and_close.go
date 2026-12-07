package desktophost

import (
	"strings"
	"time"

	"github.com/egoist/mygo"

	"mote/backend/internal/core/foundation"
)

const (
	CloseActionUnloadToTray = "unload_to_tray"
	CloseActionExitAll      = "exit_all"
)

func DecideWindowCloseAction(closeToTray bool, hasActiveBackgroundWork bool) string {
	if hasActiveBackgroundWork || closeToTray {
		return CloseActionUnloadToTray
	}
	return CloseActionExitAll
}

func HasSilentLaunchArg(args []string) bool {
	for _, a := range args {
		low := strings.ToLower(strings.TrimSpace(a))
		if low == "--silent" || low == "--startup" || low == "--minimized" || low == "--background" {
			return true
		}
	}
	return false
}

func ShouldStartSilently(flagSilent, noWindow, openedAtLogin, startMinimizedToTray bool, args []string) bool {
	if flagSilent || noWindow || HasSilentLaunchArg(args) {
		return true
	}
	if openedAtLogin {
		return startMinimizedToTray
	}
	return false
}

type TrayCallbacks struct {
	OnShowWindow    func()
	OnFeatureAction func(actionID string)
	OnCheckUpdate   func()
	OnExitApp       func()
}

func SetupSystemTray(cb TrayCallbacks) (*mygo.Tray, error) {
	if !foundation.IsDesktopNativeReady() {
		return nil, nil
	}
	menu := mygo.NewMenu(BuildTrayMenuItems(nil, cb))

	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "mote_tray",
		Icon:    foundation.BuildAppIconPNG(64),
		Title:   "Mote",
		ToolTip: "Mote - 本地全能硬核工具箱",
		Menu:    menu,
	})
	if err != nil {
		return nil, err
	}
	tray.OnClick(func() {
		if cb.OnShowWindow != nil {
			go cb.OnShowWindow()
		}
	})
	return tray, nil
}

// StartSystemTrayWithRetry 同步挂载托盘；若处于 Windows 登录早期通知区尚未就绪或首次挂载失败，则在后台有界重试补挂。
func StartSystemTrayWithRetry(ctrl *TrayController, cb TrayCallbacks, earlyBoot bool) {
	if ctrl == nil || !foundation.IsDesktopNativeReady() {
		return
	}
	if !earlyBoot || IsShellTrayReady() {
		if tray, err := SetupSystemTray(cb); err == nil && tray != nil {
			ctrl.AttachTray(tray)
			return
		}
	}
	ctrl.StartAttachRetry(func() (*mygo.Tray, error) {
		if !IsShellTrayReady() {
			return nil, nil
		}
		return SetupSystemTray(cb)
	}, []time.Duration{
		250 * time.Millisecond,
		500 * time.Millisecond,
		1 * time.Second,
		2 * time.Second,
		4 * time.Second,
		5 * time.Second,
	})
}
