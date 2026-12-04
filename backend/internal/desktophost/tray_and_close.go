package desktophost

import (
	"strings"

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

func ShouldStartSilently(flagSilent, noWindow, openedAtLogin bool, args []string) bool {
	if flagSilent || noWindow || openedAtLogin {
		return true
	}
	for _, a := range args {
		low := strings.ToLower(strings.TrimSpace(a))
		if low == "--silent" || low == "--startup" || low == "--minimized" || low == "--background" {
			return true
		}
	}
	return false
}

type TrayCallbacks struct {
	OnShowWindow  func()
	OnToggleProxy func()
	OnExitApp     func()
}

func SetupSystemTray(cb TrayCallbacks) (*mygo.Tray, error) {
	if !foundation.IsDesktopNativeReady() {
		return nil, nil
	}
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{
			ID:    "mote_show_window",
			Label: "打开 Mote 主窗口",
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				if cb.OnShowWindow != nil {
					go cb.OnShowWindow()
				}
			},
		},
		{
			ID:    "mote_toggle_proxy",
			Label: "启停本地 AI 代理网关",
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				if cb.OnToggleProxy != nil {
					go cb.OnToggleProxy()
				}
			},
		},
		mygo.Separator(),
		{
			ID:    "mote_exit_app",
			Label: "彻底退出 Mote",
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				if cb.OnExitApp != nil {
					go cb.OnExitApp()
				}
			},
		},
	})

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
