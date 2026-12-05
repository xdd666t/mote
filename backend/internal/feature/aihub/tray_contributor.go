package aihub

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"mote/backend/internal/core/contract"
)

const (
	trayMaxAccounts         = 8
	trayActionSwitchPrefix  = "aihub:switch:"
	trayActionRefreshPrefix = "aihub:refresh:"
)

var _ contract.TrayContributor = (*Runtime)(nil)

// TrayContribution 返回当前三平台实时余量摘要与快捷切号子菜单（纯数据契约，零 GUI 依赖）。
func (r *Runtime) TrayContribution() contract.TrayContribution {
	return BuildTrayContribution(r.Snapshot())
}

// HandleTrayAction 处理由系统托盘触发的 AIHub 快捷切号与配额刷新动作。
func (r *Runtime) HandleTrayAction(ctx context.Context, actionID string) (bool, *contract.DesktopNotification, error) {
	if strings.HasPrefix(actionID, trayActionSwitchPrefix) {
		rest := strings.TrimPrefix(actionID, trayActionSwitchPrefix)
		parts := strings.SplitN(rest, ":", 2)
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
			return true, nil, fmt.Errorf("无效的托盘切号指令: %s", actionID)
		}
		platform, accountID := parts[0], parts[1]
		switchCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		res, err := r.SwitchAccountWithOptions(switchCtx, SwitchAccountOptions{
			Platform:  platform,
			AccountID: accountID,
			Trigger:   "tray",
		})
		if err != nil {
			return true, &contract.DesktopNotification{
				Title: "托盘切号失败",
				Body:  err.Error(),
			}, err
		}
		return true, &contract.DesktopNotification{
			Title: "已切换 " + platform + " 账号",
			Body:  res.AccountLabel,
		}, nil
	}

	if strings.HasPrefix(actionID, trayActionRefreshPrefix) {
		platform := strings.TrimSpace(strings.TrimPrefix(actionID, trayActionRefreshPrefix))
		if platform == "" {
			return true, nil, fmt.Errorf("无效的托盘刷新指令: %s", actionID)
		}
		refreshCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		_, err := r.RefreshAll(refreshCtx, platform, true)
		return true, nil, err
	}

	return false, nil, nil
}

// BuildTrayContribution 从 AIHub 快照纯函数式构建托盘悬停摘要片段与三平台快捷子菜单。
func BuildTrayContribution(snap HubSnapshot) contract.TrayContribution {
	var fragments []string
	if cur := findActiveCodex(&snap); cur != nil && cur.Quota != nil && (cur.Quota.HourlyPresent || cur.Quota.WeeklyPresent) {
		fragments = append(fragments, fmt.Sprintf("Codex %d%%/%d%%", cur.Quota.HourlyPercentage, cur.Quota.WeeklyPercentage))
	}
	if cur := findActiveAG(&snap); cur != nil && cur.Quota != nil && len(cur.Quota.Buckets) > 0 {
		fragments = append(fragments, fmt.Sprintf("AG %d%%", agMinBucketPct(cur.Quota.Buckets)))
	}
	if cur := findActiveWB(&snap); cur != nil && cur.Quota != nil && cur.Quota.HasTotalLeft {
		if cur.Quota.Unlimited {
			fragments = append(fragments, "WB 无限")
		} else {
			fragments = append(fragments, fmt.Sprintf("WB %.0f分", math.Round(cur.Quota.TotalLeft)))
		}
	}

	var items []contract.TrayMenuItemSpec
	if m, ok := buildCodexTraySubmenu(&snap); ok {
		items = append(items, m)
	}
	if m, ok := buildAGTraySubmenu(&snap); ok {
		items = append(items, m)
	}
	if m, ok := buildWBTraySubmenu(&snap); ok {
		items = append(items, m)
	}
	return contract.TrayContribution{
		TooltipFragments: fragments,
		Items:            items,
	}
}

func buildCodexTraySubmenu(snap *HubSnapshot) (contract.TrayMenuItemSpec, bool) {
	if len(snap.CodexAccounts) == 0 {
		return contract.TrayMenuItemSpec{}, false
	}
	activeID := snap.ActiveAccountIDs[PlatformCodex]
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
	var sub []contract.TrayMenuItemSpec
	if rec := pickRecommendedCodex(snap.CodexAccounts, activeID); rec != nil {
		recLabel := shortTrayLabel(firstNonEmpty(rec.DisplayName, rec.Email), snap.Settings.PrivacyMode)
		sub = append(sub, contract.TrayMenuItemSpec{
			ID:       "tray_codex_rec_" + rec.ID,
			Label:    fmt.Sprintf("一键切到推荐号: %s (%d%%/%d%%)", recLabel, rec.Quota.HourlyPercentage, rec.Quota.WeeklyPercentage),
			ActionID: trayActionSwitchPrefix + PlatformCodex + ":" + rec.ID,
		})
	}
	sub = append(sub,
		contract.TrayMenuItemSpec{
			ID:       "tray_codex_refresh",
			Label:    "刷新 Codex 配额",
			ActionID: trayActionRefreshPrefix + PlatformCodex,
		},
		contract.TrayMenuItemSpec{Separator: true},
	)

	limit := minInt(len(snap.CodexAccounts), trayMaxAccounts)
	for i := 0; i < limit; i++ {
		acc := snap.CodexAccounts[i]
		lbl := shortTrayLabel(firstNonEmpty(acc.DisplayName, acc.Email), snap.Settings.PrivacyMode)
		if acc.Quota != nil && (acc.Quota.HourlyPresent || acc.Quota.WeeklyPresent) {
			lbl = fmt.Sprintf("%s  [%d%% / %d%%]", lbl, acc.Quota.HourlyPercentage, acc.Quota.WeeklyPercentage)
		}
		sub = append(sub, contract.TrayMenuItemSpec{
			ID:       "tray_codex_" + acc.ID,
			Label:    lbl,
			Checked:  acc.ID == activeID,
			ActionID: trayActionSwitchPrefix + PlatformCodex + ":" + acc.ID,
		})
	}
	return contract.TrayMenuItemSpec{ID: "tray_group_codex", Label: header, Submenu: sub}, true
}

func buildAGTraySubmenu(snap *HubSnapshot) (contract.TrayMenuItemSpec, bool) {
	if len(snap.AntigravityAccounts) == 0 {
		return contract.TrayMenuItemSpec{}, false
	}
	activeID := snap.ActiveAccountIDs[PlatformAntigravity]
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
	var sub []contract.TrayMenuItemSpec
	if rec := pickRecommendedAG(snap.AntigravityAccounts, activeID); rec != nil {
		recLabel := shortTrayLabel(firstNonEmpty(rec.Email, rec.DisplayName), snap.Settings.PrivacyMode)
		sub = append(sub, contract.TrayMenuItemSpec{
			ID:       "tray_ag_rec_" + rec.ID,
			Label:    fmt.Sprintf("一键切到推荐号: %s (%d%%)", recLabel, agMinBucketPct(rec.Quota.Buckets)),
			ActionID: trayActionSwitchPrefix + PlatformAntigravity + ":" + rec.ID,
		})
	}
	sub = append(sub,
		contract.TrayMenuItemSpec{
			ID:       "tray_ag_refresh",
			Label:    "刷新 Antigravity 配额",
			ActionID: trayActionRefreshPrefix + PlatformAntigravity,
		},
		contract.TrayMenuItemSpec{Separator: true},
	)

	limit := minInt(len(snap.AntigravityAccounts), trayMaxAccounts)
	for i := 0; i < limit; i++ {
		acc := snap.AntigravityAccounts[i]
		lbl := shortTrayLabel(firstNonEmpty(acc.Email, acc.DisplayName), snap.Settings.PrivacyMode)
		if acc.Quota != nil && len(acc.Quota.Buckets) > 0 {
			lbl = fmt.Sprintf("%s  [%d%%]", lbl, agMinBucketPct(acc.Quota.Buckets))
		}
		sub = append(sub, contract.TrayMenuItemSpec{
			ID:       "tray_ag_" + acc.ID,
			Label:    lbl,
			Checked:  acc.ID == activeID,
			ActionID: trayActionSwitchPrefix + PlatformAntigravity + ":" + acc.ID,
		})
	}
	return contract.TrayMenuItemSpec{ID: "tray_group_ag", Label: header, Submenu: sub}, true
}

func buildWBTraySubmenu(snap *HubSnapshot) (contract.TrayMenuItemSpec, bool) {
	if len(snap.WorkBuddyAccounts) == 0 {
		return contract.TrayMenuItemSpec{}, false
	}
	activeID := snap.ActiveAccountIDs[PlatformWorkBuddy]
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
	sub := []contract.TrayMenuItemSpec{
		{
			ID:       "tray_wb_refresh",
			Label:    "刷新 WorkBuddy 积分",
			ActionID: trayActionRefreshPrefix + PlatformWorkBuddy,
		},
		{Separator: true},
	}

	limit := minInt(len(snap.WorkBuddyAccounts), trayMaxAccounts)
	for i := 0; i < limit; i++ {
		acc := snap.WorkBuddyAccounts[i]
		lbl := shortTrayLabel(firstNonEmpty(acc.Nickname, firstNonEmpty(acc.Email, acc.UID)), snap.Settings.PrivacyMode)
		if acc.Quota != nil && acc.Quota.HasTotalLeft {
			lbl = fmt.Sprintf("%s  [%.0f分]", lbl, math.Round(acc.Quota.TotalLeft))
		}
		sub = append(sub, contract.TrayMenuItemSpec{
			ID:       "tray_wb_" + acc.ID,
			Label:    lbl,
			Checked:  acc.ID == activeID,
			ActionID: trayActionSwitchPrefix + PlatformWorkBuddy + ":" + acc.ID,
		})
	}
	return contract.TrayMenuItemSpec{ID: "tray_group_wb", Label: header, Submenu: sub}, true
}

func findActiveCodex(snap *HubSnapshot) *CodexAccountRecord {
	id := snap.ActiveAccountIDs[PlatformCodex]
	for i := range snap.CodexAccounts {
		if snap.CodexAccounts[i].ID == id {
			return &snap.CodexAccounts[i]
		}
	}
	return nil
}

func findActiveAG(snap *HubSnapshot) *AntigravityAccountRecord {
	id := snap.ActiveAccountIDs[PlatformAntigravity]
	for i := range snap.AntigravityAccounts {
		if snap.AntigravityAccounts[i].ID == id {
			return &snap.AntigravityAccounts[i]
		}
	}
	return nil
}

func findActiveWB(snap *HubSnapshot) *WorkBuddyAccountRecord {
	id := snap.ActiveAccountIDs[PlatformWorkBuddy]
	for i := range snap.WorkBuddyAccounts {
		if snap.WorkBuddyAccounts[i].ID == id {
			return &snap.WorkBuddyAccounts[i]
		}
	}
	return nil
}

func pickRecommendedCodex(list []CodexAccountRecord, activeID string) *CodexAccountRecord {
	var best *CodexAccountRecord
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

func pickRecommendedAG(list []AntigravityAccountRecord, activeID string) *AntigravityAccountRecord {
	var best *AntigravityAccountRecord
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

func agMinBucketPct(buckets []AntigravityQuotaBucket) int {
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
