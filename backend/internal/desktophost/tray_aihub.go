package desktophost

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/feature/aihub"
)

const (
	trayCoalesceWindow = 150 * time.Millisecond
	trayMaxAccounts    = 8
)

// TrayController 负责 150ms 合并防抖刷新系统托盘菜单与悬停实时额度摘要。
type TrayController struct {
	mu      sync.Mutex
	tray    *mygo.Tray
	cb      TrayCallbacks
	pending *aihub.HubSnapshot
	timer   *time.Timer
	closed  bool
}

func NewTrayController(tray *mygo.Tray, cb TrayCallbacks) *TrayController {
	return &TrayController{tray: tray, cb: cb}
}

func (c *TrayController) ScheduleUpdate(snap aihub.HubSnapshot) {
	if c == nil {
		return
	}
	cp := snap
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
	snap := c.pending
	c.pending = nil
	c.timer = nil
	tray := c.tray
	cb := c.cb
	c.mu.Unlock()

	items := BuildTrayMenuItems(snap, cb)
	tray.SetMenu(mygo.NewMenu(items))
	tray.SetToolTip(BuildTrayTooltip(snap))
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

// BuildTrayTooltip 汇总三平台当前激活账号的核心剩余额度，悬停托盘 1 秒可读。
func BuildTrayTooltip(snap *aihub.HubSnapshot) string {
	if snap == nil {
		return "Mote - 本地全能硬核工具箱"
	}
	var parts []string
	if cur := findActiveCodex(snap); cur != nil && cur.Quota != nil && (cur.Quota.HourlyPresent || cur.Quota.WeeklyPresent) {
		parts = append(parts, fmt.Sprintf("Codex %d%%/%d%%", cur.Quota.HourlyPercentage, cur.Quota.WeeklyPercentage))
	}
	if cur := findActiveAG(snap); cur != nil && cur.Quota != nil && len(cur.Quota.Buckets) > 0 {
		parts = append(parts, fmt.Sprintf("AG %d%%", agMinBucketPct(cur.Quota.Buckets)))
	}
	if cur := findActiveWB(snap); cur != nil && cur.Quota != nil && cur.Quota.HasTotalLeft {
		if cur.Quota.Unlimited {
			parts = append(parts, "WB 无限")
		} else {
			parts = append(parts, fmt.Sprintf("WB %.0f分", math.Round(cur.Quota.TotalLeft)))
		}
	}
	if len(parts) == 0 {
		return "Mote - 本地全能硬核工具箱"
	}
	return "Mote · " + strings.Join(parts, " | ")
}

// BuildTrayMenuItems 构建包含三平台当前余量、智能推荐一键切与快速切号列表的系统托盘菜单。
func BuildTrayMenuItems(snap *aihub.HubSnapshot, cb TrayCallbacks) []*mygo.MenuItem {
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

	if snap != nil {
		var platMenus []*mygo.MenuItem
		if m := buildCodexTraySubmenu(snap, cb); m != nil {
			platMenus = append(platMenus, m)
		}
		if m := buildAGTraySubmenu(snap, cb); m != nil {
			platMenus = append(platMenus, m)
		}
		if m := buildWBTraySubmenu(snap, cb); m != nil {
			platMenus = append(platMenus, m)
		}
		if len(platMenus) > 0 {
			items = append(items, mygo.Separator())
			items = append(items, platMenus...)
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

func buildCodexTraySubmenu(snap *aihub.HubSnapshot, cb TrayCallbacks) *mygo.MenuItem {
	if len(snap.CodexAccounts) == 0 {
		return nil
	}
	activeID := snap.ActiveAccountIDs[aihub.PlatformCodex]
	cur := findActiveCodex(snap)
	header := fmt.Sprintf("Codex (%d)", len(snap.CodexAccounts))
	if cur != nil {
		label := shortTrayLabel(firstNonEmpty(cur.DisplayName, cur.Email), snap.Settings.PrivacyMode)
		if cur.Quota != nil && (cur.Quota.HourlyPresent || cur.Quota.WeeklyPresent) {
			header = fmt.Sprintf("Codex · %s (5h %d%% / 7d %d%%)", label, cur.Quota.HourlyPercentage, cur.Quota.WeeklyPercentage)
		} else {
			header = fmt.Sprintf("Codex · %s", label)
		}
	}
	var sub []*mygo.MenuItem
	if rec := pickRecommendedCodex(snap.CodexAccounts, activeID); rec != nil {
		recID := rec.ID
		recLabel := shortTrayLabel(firstNonEmpty(rec.DisplayName, rec.Email), snap.Settings.PrivacyMode)
		sub = append(sub, &mygo.MenuItem{
			ID:    "tray_codex_rec_" + recID,
			Label: fmt.Sprintf("一键切到推荐号: %s (%d%%/%d%%)", recLabel, rec.Quota.HourlyPercentage, rec.Quota.WeeklyPercentage),
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				if cb.OnQuickSwitchAccount != nil {
					go cb.OnQuickSwitchAccount(aihub.PlatformCodex, recID)
				}
			},
		})
	}
	sub = append(sub, &mygo.MenuItem{
		ID:    "tray_codex_refresh",
		Label: "刷新 Codex 配额",
		Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			if cb.OnRefreshPlatform != nil {
				go cb.OnRefreshPlatform(aihub.PlatformCodex)
			}
		},
	}, mygo.Separator())

	limit := minInt(len(snap.CodexAccounts), trayMaxAccounts)
	for i := 0; i < limit; i++ {
		acc := snap.CodexAccounts[i]
		accID := acc.ID
		lbl := shortTrayLabel(firstNonEmpty(acc.DisplayName, acc.Email), snap.Settings.PrivacyMode)
		if acc.Quota != nil && (acc.Quota.HourlyPresent || acc.Quota.WeeklyPresent) {
			lbl = fmt.Sprintf("%s  [%d%% / %d%%]", lbl, acc.Quota.HourlyPercentage, acc.Quota.WeeklyPercentage)
		}
		sub = append(sub, &mygo.MenuItem{
			ID:      "tray_codex_" + accID,
			Label:   lbl,
			Checked: accID == activeID,
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				if cb.OnQuickSwitchAccount != nil {
					go cb.OnQuickSwitchAccount(aihub.PlatformCodex, accID)
				}
			},
		})
	}
	return &mygo.MenuItem{ID: "tray_group_codex", Label: header, Submenu: sub}
}

func buildAGTraySubmenu(snap *aihub.HubSnapshot, cb TrayCallbacks) *mygo.MenuItem {
	if len(snap.AntigravityAccounts) == 0 {
		return nil
	}
	activeID := snap.ActiveAccountIDs[aihub.PlatformAntigravity]
	cur := findActiveAG(snap)
	header := fmt.Sprintf("Antigravity (%d)", len(snap.AntigravityAccounts))
	if cur != nil {
		label := shortTrayLabel(firstNonEmpty(cur.Email, cur.DisplayName), snap.Settings.PrivacyMode)
		if cur.Quota != nil && len(cur.Quota.Buckets) > 0 {
			header = fmt.Sprintf("Antigravity · %s (%d%%)", label, agMinBucketPct(cur.Quota.Buckets))
		} else {
			header = fmt.Sprintf("Antigravity · %s", label)
		}
	}
	var sub []*mygo.MenuItem
	if rec := pickRecommendedAG(snap.AntigravityAccounts, activeID); rec != nil {
		recID := rec.ID
		recLabel := shortTrayLabel(firstNonEmpty(rec.Email, rec.DisplayName), snap.Settings.PrivacyMode)
		sub = append(sub, &mygo.MenuItem{
			ID:    "tray_ag_rec_" + recID,
			Label: fmt.Sprintf("一键切到推荐号: %s (%d%%)", recLabel, agMinBucketPct(rec.Quota.Buckets)),
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				if cb.OnQuickSwitchAccount != nil {
					go cb.OnQuickSwitchAccount(aihub.PlatformAntigravity, recID)
				}
			},
		})
	}
	sub = append(sub, &mygo.MenuItem{
		ID:    "tray_ag_refresh",
		Label: "刷新 Antigravity 配额",
		Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			if cb.OnRefreshPlatform != nil {
				go cb.OnRefreshPlatform(aihub.PlatformAntigravity)
			}
		},
	}, mygo.Separator())

	limit := minInt(len(snap.AntigravityAccounts), trayMaxAccounts)
	for i := 0; i < limit; i++ {
		acc := snap.AntigravityAccounts[i]
		accID := acc.ID
		lbl := shortTrayLabel(firstNonEmpty(acc.Email, acc.DisplayName), snap.Settings.PrivacyMode)
		if acc.Quota != nil && len(acc.Quota.Buckets) > 0 {
			lbl = fmt.Sprintf("%s  [%d%%]", lbl, agMinBucketPct(acc.Quota.Buckets))
		}
		sub = append(sub, &mygo.MenuItem{
			ID:      "tray_ag_" + accID,
			Label:   lbl,
			Checked: accID == activeID,
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				if cb.OnQuickSwitchAccount != nil {
					go cb.OnQuickSwitchAccount(aihub.PlatformAntigravity, accID)
				}
			},
		})
	}
	return &mygo.MenuItem{ID: "tray_group_ag", Label: header, Submenu: sub}
}

func buildWBTraySubmenu(snap *aihub.HubSnapshot, cb TrayCallbacks) *mygo.MenuItem {
	if len(snap.WorkBuddyAccounts) == 0 {
		return nil
	}
	activeID := snap.ActiveAccountIDs[aihub.PlatformWorkBuddy]
	cur := findActiveWB(snap)
	header := fmt.Sprintf("WorkBuddy (%d)", len(snap.WorkBuddyAccounts))
	if cur != nil {
		label := shortTrayLabel(firstNonEmpty(cur.Nickname, firstNonEmpty(cur.Email, cur.UID)), snap.Settings.PrivacyMode)
		if cur.Quota != nil && cur.Quota.HasTotalLeft {
			header = fmt.Sprintf("WorkBuddy · %s (%.0f分)", label, math.Round(cur.Quota.TotalLeft))
		} else {
			header = fmt.Sprintf("WorkBuddy · %s", label)
		}
	}
	var sub []*mygo.MenuItem
	sub = append(sub, &mygo.MenuItem{
		ID:    "tray_wb_refresh",
		Label: "刷新 WorkBuddy 积分",
		Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			if cb.OnRefreshPlatform != nil {
				go cb.OnRefreshPlatform(aihub.PlatformWorkBuddy)
			}
		},
	}, mygo.Separator())

	limit := minInt(len(snap.WorkBuddyAccounts), trayMaxAccounts)
	for i := 0; i < limit; i++ {
		acc := snap.WorkBuddyAccounts[i]
		accID := acc.ID
		lbl := shortTrayLabel(firstNonEmpty(acc.Nickname, firstNonEmpty(acc.Email, acc.UID)), snap.Settings.PrivacyMode)
		if acc.Quota != nil && acc.Quota.HasTotalLeft {
			lbl = fmt.Sprintf("%s  [%.0f分]", lbl, math.Round(acc.Quota.TotalLeft))
		}
		sub = append(sub, &mygo.MenuItem{
			ID:      "tray_wb_" + accID,
			Label:   lbl,
			Checked: accID == activeID,
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				if cb.OnQuickSwitchAccount != nil {
					go cb.OnQuickSwitchAccount(aihub.PlatformWorkBuddy, accID)
				}
			},
		})
	}
	return &mygo.MenuItem{ID: "tray_group_wb", Label: header, Submenu: sub}
}

func findActiveCodex(snap *aihub.HubSnapshot) *aihub.CodexAccountRecord {
	id := snap.ActiveAccountIDs[aihub.PlatformCodex]
	for i := range snap.CodexAccounts {
		if snap.CodexAccounts[i].ID == id {
			return &snap.CodexAccounts[i]
		}
	}
	return nil
}

func findActiveAG(snap *aihub.HubSnapshot) *aihub.AntigravityAccountRecord {
	id := snap.ActiveAccountIDs[aihub.PlatformAntigravity]
	for i := range snap.AntigravityAccounts {
		if snap.AntigravityAccounts[i].ID == id {
			return &snap.AntigravityAccounts[i]
		}
	}
	return nil
}

func findActiveWB(snap *aihub.HubSnapshot) *aihub.WorkBuddyAccountRecord {
	id := snap.ActiveAccountIDs[aihub.PlatformWorkBuddy]
	for i := range snap.WorkBuddyAccounts {
		if snap.WorkBuddyAccounts[i].ID == id {
			return &snap.WorkBuddyAccounts[i]
		}
	}
	return nil
}

func pickRecommendedCodex(list []aihub.CodexAccountRecord, activeID string) *aihub.CodexAccountRecord {
	var best *aihub.CodexAccountRecord
	bestScore := -1
	for i := range list {
		a := &list[i]
		if a.ID == activeID || a.AuthMode == "apikey" || a.Disabled || a.RequiresReauth || a.Quota == nil {
			continue
		}
		sc := (a.Quota.HourlyPercentage + a.Quota.WeeklyPercentage) / 2
		if sc > bestScore {
			bestScore = sc
			best = a
		}
	}
	return best
}

func pickRecommendedAG(list []aihub.AntigravityAccountRecord, activeID string) *aihub.AntigravityAccountRecord {
	var best *aihub.AntigravityAccountRecord
	bestScore := -1
	for i := range list {
		a := &list[i]
		if a.ID == activeID || a.Disabled || a.RequiresReauth || a.PendingOAuth || a.Quota == nil || a.Quota.IsForbidden || len(a.Quota.Buckets) == 0 {
			continue
		}
		sc := agMinBucketPct(a.Quota.Buckets)
		if sc > bestScore {
			bestScore = sc
			best = a
		}
	}
	return best
}

func agMinBucketPct(buckets []aihub.AntigravityQuotaBucket) int {
	minPct := 100
	for _, b := range buckets {
		if b.Percentage < minPct {
			minPct = b.Percentage
		}
	}
	return minPct
}

func shortTrayLabel(raw string, privacy bool) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "--"
	}
	if privacy {
		if at := strings.IndexByte(s, '@'); at > 1 {
			return s[:minInt(2, at)] + "***@" + s[at+1:]
		}
		if len(s) > 4 {
			return s[:2] + "***" + s[len(s)-2:]
		}
		return "****"
	}
	if len(s) > 26 {
		return s[:23] + "..."
	}
	return s
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return strings.TrimSpace(b)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
