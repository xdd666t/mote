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

var trayFilterPlatforms = []string{
	PlatformCodex,
	PlatformAntigravity,
	PlatformWorkBuddy,
	PlatformTrae,
	PlatformQoder,
	PlatformKiro,
	PlatformCursor,
}

var _ contract.TrayContributor = (*Runtime)(nil)

// TrayContribution 返回当前各平台实时余量摘要与按筛选范围收敛的快捷切号子菜单（纯数据契约，零 GUI 依赖）。
func (r *Runtime) TrayContribution() contract.TrayContribution {
	var filters map[string]string
	if r.store != nil {
		filters = make(map[string]string, len(trayFilterPlatforms))
		for _, p := range trayFilterPlatforms {
			if raw := r.store.ReadTrace("aihub.tab_filter_" + p); raw != "" {
				filters[p] = raw
			}
		}
	}
	return BuildTrayContributionWithOptions(r.Snapshot(), TrayBuildOptions{
		TabFilters: filters,
		NowMs:      time.Now().UnixMilli(),
	})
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

// BuildTrayContribution 从 AIHub 快照纯函数式构建托盘悬停摘要片段与各平台快捷子菜单。
func BuildTrayContribution(snap HubSnapshot) contract.TrayContribution {
	return BuildTrayContributionWithOptions(snap, TrayBuildOptions{})
}

// BuildTrayContributionWithOptions 结合 OperationTrace 中的平台筛选与排序条件构建托盘菜单，
// 保证推荐逻辑、有效配额预测与可见账号范围与总览页完全一致。
func BuildTrayContributionWithOptions(snap HubSnapshot, opts TrayBuildOptions) contract.TrayContribution {
	nowMs := resolveTrayNowMs(opts.NowMs)
	parsedFilters := make(map[string]trayTabFilterState, len(trayFilterPlatforms))
	for _, p := range trayFilterPlatforms {
		parsedFilters[p] = parseTrayTabFilter(p, opts.TabFilters[p])
	}

	var fragments []string
	if cur := findActiveCodex(&snap); cur != nil {
		if eff, ok := getEffectiveCodexQuota(cur.Quota, nowMs); ok {
			switch {
			case eff.HasHourly && eff.HasWeekly:
				fragments = append(fragments, fmt.Sprintf("Codex %d%%/%d%%", eff.HourlyPct, eff.WeeklyPct))
			case eff.HasHourly:
				fragments = append(fragments, fmt.Sprintf("Codex 5h %d%%", eff.HourlyPct))
			case eff.HasWeekly:
				fragments = append(fragments, fmt.Sprintf("Codex 7d %d%%", eff.WeeklyPct))
			}
		}
	}
	if cur := findActiveAG(&snap); cur != nil && cur.Quota != nil && len(cur.Quota.Buckets) > 0 {
		eff := getEffectiveAGQuota(cur.Quota.Buckets, nowMs)
		if eff.MinPercentage >= 0 {
			fragments = append(fragments, fmt.Sprintf("AG %d%%", eff.MinPercentage))
		}
	}
	if cur := findActiveWB(&snap); cur != nil && cur.Quota != nil && (cur.Quota.Unlimited || cur.Quota.HasTotalLeft) {
		if cur.Quota.Unlimited {
			fragments = append(fragments, "WB 无限")
		} else {
			fragments = append(fragments, fmt.Sprintf("WB %.0f分", math.Round(cur.Quota.TotalLeft)))
		}
	}

	var items []contract.TrayMenuItemSpec
	if m, ok := buildCodexTraySubmenu(&snap, parsedFilters[PlatformCodex], nowMs); ok {
		items = append(items, m)
	}
	if m, ok := buildAGTraySubmenu(&snap, parsedFilters[PlatformAntigravity], nowMs); ok {
		items = append(items, m)
	}
	if m, ok := buildWBTraySubmenu(&snap, parsedFilters[PlatformWorkBuddy]); ok {
		items = append(items, m)
	}
	fragments, items = appendNewPlatformTrayContributions(&snap, parsedFilters, nowMs, fragments, items)
	return contract.TrayContribution{
		TooltipFragments: fragments,
		Items:            items,
	}
}

func buildCodexTraySubmenu(snap *HubSnapshot, filter trayTabFilterState, nowMs int64) (contract.TrayMenuItemSpec, bool) {
	if len(snap.CodexAccounts) == 0 {
		return contract.TrayMenuItemSpec{}, false
	}
	activeID := snap.ActiveAccountIDs[PlatformCodex]
	cur := findActiveCodex(snap)
	filterScoped := filter.hasActiveFilter()
	visible := filterAndSortCodexAccounts(snap.CodexAccounts, filter, activeID, nowMs)

	header := formatPlatformHeaderCount("Codex", len(visible), len(snap.CodexAccounts), filterScoped)
	if cur != nil {
		label := shortTrayLabel(firstNonEmpty(cur.DisplayName, cur.Email), snap.Settings.PrivacyMode)
		if cur.AuthMode == "apikey" {
			header = fmt.Sprintf("Codex · %s (API Key)", label)
		} else if eff, ok := getEffectiveCodexQuota(cur.Quota, nowMs); ok {
			header = fmt.Sprintf("Codex · %s (%s)", label, formatCodexEffectiveInline(eff))
		} else {
			header = fmt.Sprintf("Codex · %s", label)
		}
	}

	var sub []contract.TrayMenuItemSpec
	if rec := pickRecommendedCodex(visible, activeID, nowMs); rec != nil {
		recLabel := shortTrayLabel(firstNonEmpty(rec.Account.DisplayName, rec.Account.Email), snap.Settings.PrivacyMode)
		sub = append(sub, contract.TrayMenuItemSpec{
			ID:       "tray_codex_rec_" + rec.Account.ID,
			Label:    formatRecommendedLabel(recLabel, rec.Reason, filterScoped),
			ActionID: trayActionSwitchPrefix + PlatformCodex + ":" + rec.Account.ID,
		})
	}
	sub = append(sub, contract.TrayMenuItemSpec{
		ID:       "tray_codex_refresh",
		Label:    "刷新 Codex 配额",
		ActionID: trayActionRefreshPrefix + PlatformCodex,
	})

	if len(visible) > 0 {
		sub = append(sub, contract.TrayMenuItemSpec{Separator: true})
		limit := minInt(len(visible), trayMaxAccounts)
		for i := 0; i < limit; i++ {
			acc := visible[i]
			lbl := shortTrayLabel(firstNonEmpty(acc.DisplayName, acc.Email), snap.Settings.PrivacyMode)
			if acc.AuthMode == "apikey" {
				lbl = fmt.Sprintf("%s  [API Key]", lbl)
			} else if eff, ok := getEffectiveCodexQuota(acc.Quota, nowMs); ok {
				lbl = fmt.Sprintf("%s  [%s]", lbl, formatCodexEffectiveInline(eff))
			}
			sub = append(sub, contract.TrayMenuItemSpec{
				ID:       "tray_codex_" + acc.ID,
				Label:    lbl,
				Checked:  acc.ID == activeID,
				ActionID: trayActionSwitchPrefix + PlatformCodex + ":" + acc.ID,
			})
		}
	}
	return contract.TrayMenuItemSpec{ID: "tray_group_codex", Label: header, Submenu: sub}, true
}

func buildAGTraySubmenu(snap *HubSnapshot, filter trayTabFilterState, nowMs int64) (contract.TrayMenuItemSpec, bool) {
	if len(snap.AntigravityAccounts) == 0 {
		return contract.TrayMenuItemSpec{}, false
	}
	activeID := snap.ActiveAccountIDs[PlatformAntigravity]
	cur := findActiveAG(snap)
	filterScoped := filter.hasActiveFilter()
	visible := filterAndSortAGAccounts(snap.AntigravityAccounts, filter, activeID, nowMs)

	header := formatPlatformHeaderCount("Antigravity", len(visible), len(snap.AntigravityAccounts), filterScoped)
	if cur != nil {
		label := shortTrayLabel(firstNonEmpty(cur.Email, cur.DisplayName), snap.Settings.PrivacyMode)
		if cur.Quota != nil && len(cur.Quota.Buckets) > 0 {
			eff := getEffectiveAGQuota(cur.Quota.Buckets, nowMs)
			header = fmt.Sprintf("Antigravity · %s (%d%%)", label, eff.MinPercentage)
		} else {
			header = fmt.Sprintf("Antigravity · %s", label)
		}
	}

	var sub []contract.TrayMenuItemSpec
	if rec := pickRecommendedAG(visible, activeID, nowMs); rec != nil {
		recLabel := shortTrayLabel(firstNonEmpty(rec.Account.Email, rec.Account.DisplayName), snap.Settings.PrivacyMode)
		sub = append(sub, contract.TrayMenuItemSpec{
			ID:       "tray_ag_rec_" + rec.Account.ID,
			Label:    formatRecommendedLabel(recLabel, rec.Reason, filterScoped),
			ActionID: trayActionSwitchPrefix + PlatformAntigravity + ":" + rec.Account.ID,
		})
	}
	sub = append(sub, contract.TrayMenuItemSpec{
		ID:       "tray_ag_refresh",
		Label:    "刷新 Antigravity 配额",
		ActionID: trayActionRefreshPrefix + PlatformAntigravity,
	})

	if len(visible) > 0 {
		sub = append(sub, contract.TrayMenuItemSpec{Separator: true})
		limit := minInt(len(visible), trayMaxAccounts)
		for i := 0; i < limit; i++ {
			acc := visible[i]
			lbl := shortTrayLabel(firstNonEmpty(acc.Email, acc.DisplayName), snap.Settings.PrivacyMode)
			if acc.Quota != nil && len(acc.Quota.Buckets) > 0 {
				eff := getEffectiveAGQuota(acc.Quota.Buckets, nowMs)
				summary := formatAGEffectiveSummary(eff)
				if eff.AnyExpired {
					summary += "（已重置）"
				}
				if summary != "" {
					lbl = fmt.Sprintf("%s  [%s]", lbl, summary)
				}
			}
			sub = append(sub, contract.TrayMenuItemSpec{
				ID:       "tray_ag_" + acc.ID,
				Label:    lbl,
				Checked:  acc.ID == activeID,
				ActionID: trayActionSwitchPrefix + PlatformAntigravity + ":" + acc.ID,
			})
		}
	}
	return contract.TrayMenuItemSpec{ID: "tray_group_ag", Label: header, Submenu: sub}, true
}

func buildWBTraySubmenu(snap *HubSnapshot, filter trayTabFilterState) (contract.TrayMenuItemSpec, bool) {
	if len(snap.WorkBuddyAccounts) == 0 {
		return contract.TrayMenuItemSpec{}, false
	}
	activeID := snap.ActiveAccountIDs[PlatformWorkBuddy]
	cur := findActiveWB(snap)
	filterScoped := filter.hasActiveFilter()
	visible := filterAndSortWBAccounts(snap.WorkBuddyAccounts, filter, activeID)

	header := formatPlatformHeaderCount("WorkBuddy", len(visible), len(snap.WorkBuddyAccounts), filterScoped)
	if cur != nil {
		label := shortTrayLabel(firstNonEmpty(cur.Nickname, firstNonEmpty(cur.Email, cur.UID)), snap.Settings.PrivacyMode)
		if cur.Quota != nil && cur.Quota.Unlimited {
			header = fmt.Sprintf("WorkBuddy · %s (无限制)", label)
		} else if cur.Quota != nil && cur.Quota.HasTotalLeft {
			header = fmt.Sprintf("WorkBuddy · %s (%s 积分)", label, formatTrayCredits(cur.Quota.TotalLeft))
		} else {
			header = fmt.Sprintf("WorkBuddy · %s", label)
		}
	}

	var sub []contract.TrayMenuItemSpec
	if rec := pickRecommendedWB(visible, activeID); rec != nil {
		recLabel := shortTrayLabel(firstNonEmpty(rec.Account.Nickname, firstNonEmpty(rec.Account.Email, rec.Account.UID)), snap.Settings.PrivacyMode)
		sub = append(sub, contract.TrayMenuItemSpec{
			ID:       "tray_wb_rec_" + rec.Account.ID,
			Label:    formatRecommendedLabel(recLabel, rec.Reason, filterScoped),
			ActionID: trayActionSwitchPrefix + PlatformWorkBuddy + ":" + rec.Account.ID,
		})
	}
	sub = append(sub, contract.TrayMenuItemSpec{
		ID:       "tray_wb_refresh",
		Label:    "刷新 WorkBuddy 积分",
		ActionID: trayActionRefreshPrefix + PlatformWorkBuddy,
	})

	if len(visible) > 0 {
		sub = append(sub, contract.TrayMenuItemSpec{Separator: true})
		limit := minInt(len(visible), trayMaxAccounts)
		for i := 0; i < limit; i++ {
			acc := visible[i]
			lbl := shortTrayLabel(firstNonEmpty(acc.Nickname, firstNonEmpty(acc.Email, acc.UID)), snap.Settings.PrivacyMode)
			if acc.Quota != nil && acc.Quota.Unlimited {
				lbl = fmt.Sprintf("%s  [无限制]", lbl)
			} else if acc.Quota != nil && acc.Quota.HasTotalLeft {
				badge := fmt.Sprintf("%s 积分", formatTrayCredits(acc.Quota.TotalLeft))
				if acc.Quota.Expiring24h > 0 {
					badge += fmt.Sprintf(" · 24h到期 %s", formatTrayCredits(acc.Quota.Expiring24h))
				}
				lbl = fmt.Sprintf("%s  [%s]", lbl, badge)
			}
			sub = append(sub, contract.TrayMenuItemSpec{
				ID:       "tray_wb_" + acc.ID,
				Label:    lbl,
				Checked:  acc.ID == activeID,
				ActionID: trayActionSwitchPrefix + PlatformWorkBuddy + ":" + acc.ID,
			})
		}
	}
	return contract.TrayMenuItemSpec{ID: "tray_group_wb", Label: header, Submenu: sub}, true
}

func formatPlatformHeaderCount(name string, visibleCount, totalCount int, filterScoped bool) string {
	if filterScoped {
		return fmt.Sprintf("%s (%d/%d)", name, visibleCount, totalCount)
	}
	return fmt.Sprintf("%s (%d)", name, totalCount)
}

func formatCodexEffectiveInline(eff effectiveCodexResult) string {
	var parts []string
	if eff.HasHourly {
		parts = append(parts, fmt.Sprintf("5h %d%%", eff.HourlyPct))
	}
	if eff.HasWeekly {
		parts = append(parts, fmt.Sprintf("7d %d%%", eff.WeeklyPct))
	}
	return strings.Join(parts, " · ")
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

func shortTrayLabel(raw string, privacy bool) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "--"
	}
	if privacy {
		if at := strings.IndexByte(s, '@'); at > 1 {
			local := []rune(s[:at])
			prefixLen := minInt(2, len(local))
			return string(local[:prefixLen]) + "***@" + s[at+1:]
		}
		runes := []rune(s)
		if len(runes) > 4 {
			return string(runes[:2]) + "***" + string(runes[len(runes)-2:])
		}
		return "****"
	}
	runes := []rune(s)
	if len(runes) > 26 {
		return string(runes[:23]) + "..."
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
