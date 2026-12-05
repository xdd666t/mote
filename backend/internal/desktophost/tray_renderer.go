package desktophost

import (
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"mote/backend/internal/core/contract"
	"mote/backend/internal/core/foundation"
)

const trayCoalesceWindow = 150 * time.Millisecond

// TrayController 负责 150ms 合并防抖刷新系统托盘菜单与悬停摘要（纯契约渲染，零业务工坊耦合）。
type TrayController struct {
	mu      sync.Mutex
	tray    *mygo.Tray
	cb      TrayCallbacks
	pending *contract.TrayContribution
	timer   *time.Timer
	closed  bool
}

func NewTrayController(tray *mygo.Tray, cb TrayCallbacks) *TrayController {
	return &TrayController{tray: tray, cb: cb}
}

func (c *TrayController) ScheduleUpdate(contrib contract.TrayContribution) {
	if c == nil {
		return
	}
	cp := contrib
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.tray == nil {
		return
	}
	c.pending = &cp
	if c.timer == nil {
		c.timer = time.AfterFunc(trayCoalesceWindow, c.flush)
	}
}

func (c *TrayController) flush() {
	c.mu.Lock()
	if c.closed || c.tray == nil || c.pending == nil {
		c.timer = nil
		c.mu.Unlock()
		return
	}
	contrib := c.pending
	c.pending = nil
	c.timer = nil
	tray := c.tray
	cb := c.cb
	c.mu.Unlock()

	items := BuildTrayMenuItems(contrib, cb)
	tray.SetMenu(mygo.NewMenu(items))
	tray.SetToolTip(BuildTrayTooltip(contrib))
}

func (c *TrayController) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.closed = true
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	c.mu.Unlock()
}

// ShowDesktopNotification 弹出系统原生桌面通知（仅在原生桌面壳就绪时触发）。
func ShowDesktopNotification(title, body string, onClick func()) {
	if !foundation.IsDesktopNativeReady() || strings.TrimSpace(title) == "" {
		return
	}
	n := mygo.NewNotification(mygo.NotificationOptions{
		Title: title,
		Body:  body,
	})
	if onClick != nil {
		n.OnClick(func() { go onClick() })
	}
	_ = n.Show()
}

// BuildTrayTooltip 将业务工坊贡献的悬停摘要片段拼接为系统托盘提示文案。
func BuildTrayTooltip(contrib *contract.TrayContribution) string {
	if contrib == nil || len(contrib.TooltipFragments) == 0 {
		return "Mote - 本地全能硬核工具箱"
	}
	parts := make([]string, 0, len(contrib.TooltipFragments))
	for _, frag := range contrib.TooltipFragments {
		if trimmed := strings.TrimSpace(frag); trimmed != "" {
			parts = append(parts, trimmed)
		}
	}
	if len(parts) == 0 {
		return "Mote - 本地全能硬核工具箱"
	}
	return "Mote · " + strings.Join(parts, " | ")
}

// BuildTrayMenuItems 将通用宿主入口与业务工坊贡献的菜单节点合成为 MyGo 原生托盘菜单。
func BuildTrayMenuItems(contrib *contract.TrayContribution, cb TrayCallbacks) []*mygo.MenuItem {
	items := []*mygo.MenuItem{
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
			ID:    "mote_toggle_floating",
			Label: "显示 / 隐藏悬浮额度卡",
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				if cb.OnToggleFloatingCard != nil {
					go cb.OnToggleFloatingCard()
				}
			},
		},
	}

	if contrib != nil && len(contrib.Items) > 0 {
		featureItems := renderTrayMenuSpecs(contrib.Items, cb)
		if len(featureItems) > 0 {
			items = append(items, mygo.Separator())
			items = append(items, featureItems...)
		}
	}

	items = append(items,
		mygo.Separator(),
		&mygo.MenuItem{
			ID:    "mote_check_update",
			Label: "检查更新…",
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				if cb.OnCheckUpdate != nil {
					go cb.OnCheckUpdate()
				}
			},
		},
		&mygo.MenuItem{
			ID:    "mote_exit_app",
			Label: "彻底退出 Mote",
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				if cb.OnExitApp != nil {
					go cb.OnExitApp()
				}
			},
		},
	)
	return items
}

func renderTrayMenuSpecs(specs []contract.TrayMenuItemSpec, cb TrayCallbacks) []*mygo.MenuItem {
	out := make([]*mygo.MenuItem, 0, len(specs))
	for _, sp := range specs {
		if sp.Separator {
			out = append(out, mygo.Separator())
			continue
		}
		item := &mygo.MenuItem{
			ID:      sp.ID,
			Label:   sp.Label,
			Checked: sp.Checked,
		}
		if len(sp.Submenu) > 0 {
			item.Submenu = renderTrayMenuSpecs(sp.Submenu, cb)
		}
		if sp.ActionID != "" {
			actionID := sp.ActionID
			item.Click = func(_ *mygo.MenuItem, _ *mygo.Window) {
				if cb.OnFeatureAction != nil {
					go cb.OnFeatureAction(actionID)
				}
			}
		}
		out = append(out, item)
	}
	return out
}
