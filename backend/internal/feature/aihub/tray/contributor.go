package tray

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"mote/backend/internal/core/contract"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/store"
)

const (
	trayMaxAccounts         = 8
	ActionSwitchPrefix      = "aihub:switch:"
	ActionRefreshPrefix     = "aihub:refresh:"
	trayActionSwitchPrefix  = ActionSwitchPrefix
	trayActionRefreshPrefix = ActionRefreshPrefix
)

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

var trayFilterPlatforms = []string{
	model.PlatformCodex,
	model.PlatformAntigravity,
	model.PlatformWorkBuddy,
	model.PlatformTrae,
	model.PlatformQoder,
	model.PlatformKiro,
	model.PlatformCursor,
}

// ActionHandler 抽象系统托盘触发切号/刷新的回调端口，使 aihub/tray 零反向依赖根门面。
type ActionHandler interface {
	Snapshot() model.HubSnapshot
	SwitchAccountFromTray(ctx context.Context, platform, accountID string) error
	RefreshAllFromTray(ctx context.Context, scope string) error
}

// Service 聚合托盘贡献生成与动作分派，实现 contract.TrayContributor 与 contract.TraceAwareTrayContributor。
type Service struct {
	repo    *store.Repository
	handler ActionHandler
}

func NewService(repo *store.Repository, handler ActionHandler) *Service {
	return &Service{repo: repo, handler: handler}
}

func (s *Service) TrayRefreshTracePrefixes() []string {
	return []string{"aihub.tab_filter_"}
}

func (s *Service) TrayContribution() contract.TrayContribution {
	descs := model.KnownPlatformDescriptors()
	var filters map[string]string
	if s.repo != nil {
		filters = make(map[string]string, len(descs))
		for _, d := range descs {
			if raw := s.repo.ReadTrace("aihub.tab_filter_" + d.ID); raw != "" {
				filters[d.ID] = raw
			}
		}
	}
	return BuildTrayContributionWithOptions(s.handler.Snapshot(), TrayBuildOptions{
		TabFilters: filters,
		NowMs:      time.Now().UnixMilli(),
	})
}

func (s *Service) HandleTrayAction(ctx context.Context, actionID string) (bool, error) {
	if strings.HasPrefix(actionID, ActionSwitchPrefix) {
		rest := strings.TrimPrefix(actionID, ActionSwitchPrefix)
		parts := strings.SplitN(rest, ":", 2)
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
			return true, fmt.Errorf("无效的托盘切号指令: %s", actionID)
		}
		switchCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		return true, s.handler.SwitchAccountFromTray(switchCtx, parts[0], parts[1])
	}
	if strings.HasPrefix(actionID, ActionRefreshPrefix) {
		scope := strings.TrimSpace(strings.TrimPrefix(actionID, ActionRefreshPrefix))
		if scope == "" {
			scope = "all"
		}
		refCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		return true, s.handler.RefreshAllFromTray(refCtx, scope)
	}
	return false, nil
}

// BuildTrayContribution 从 AIHub 快照纯函数式构建托盘悬停摘要片段与各平台快捷子菜单。
func BuildTrayContribution(snap model.HubSnapshot) contract.TrayContribution {
	return BuildTrayContributionWithOptions(snap, TrayBuildOptions{})
}

// BuildTrayContributionWithOptions 结合 OperationTrace 中的平台筛选与排序条件构建托盘菜单，
// 保证推荐逻辑、有效配额预测与可见账号范围与总览页完全一致。
func BuildTrayContributionWithOptions(snap model.HubSnapshot, opts TrayBuildOptions) contract.TrayContribution {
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
	if m, ok := buildCodexTraySubmenu(&snap, parsedFilters[model.PlatformCodex], nowMs); ok {
		items = append(items, m)
	}
	if m, ok := buildAGTraySubmenu(&snap, parsedFilters[model.PlatformAntigravity], nowMs); ok {
		items = append(items, m)
	}
	if m, ok := buildWBTraySubmenu(&snap, parsedFilters[model.PlatformWorkBuddy]); ok {
		items = append(items, m)
	}
	fragments, items = appendNewPlatformTrayContributions(&snap, parsedFilters, nowMs, fragments, items)
	return contract.TrayContribution{
		TooltipFragments: fragments,
		Items:            items,
	}
}

func buildCodexTraySubmenu(snap *model.HubSnapshot, filter trayTabFilterState, nowMs int64) (contract.TrayMenuItemSpec, bool) {
	if len(snap.CodexAccounts) == 0 {
		return contract.TrayMenuItemSpec{}, false
	}
	activeID := snap.ActiveAccountIDs[model.PlatformCodex]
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
			ActionID: trayActionSwitchPrefix + model.PlatformCodex + ":" + rec.Account.ID,
		})
	}
	sub = append(sub, contract.TrayMenuItemSpec{
		ID:       "tray_codex_refresh",
		Label:    "刷新 Codex 配额",
		ActionID: trayActionRefreshPrefix + model.PlatformCodex,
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
				ActionID: trayActionSwitchPrefix + model.PlatformCodex + ":" + acc.ID,
			})
		}
	}
	return contract.TrayMenuItemSpec{ID: "tray_group_codex", Label: header, Submenu: sub}, true
}

func buildAGTraySubmenu(snap *model.HubSnapshot, filter trayTabFilterState, nowMs int64) (contract.TrayMenuItemSpec, bool) {
	if len(snap.AntigravityAccounts) == 0 {
		return contract.TrayMenuItemSpec{}, false
	}
	activeID := snap.ActiveAccountIDs[model.PlatformAntigravity]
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
			ActionID: trayActionSwitchPrefix + model.PlatformAntigravity + ":" + rec.Account.ID,
		})
	}
	sub = append(sub, contract.TrayMenuItemSpec{
		ID:       "tray_ag_refresh",
		Label:    "刷新 Antigravity 配额",
		ActionID: trayActionRefreshPrefix + model.PlatformAntigravity,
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
				ActionID: trayActionSwitchPrefix + model.PlatformAntigravity + ":" + acc.ID,
			})
		}
	}
	return contract.TrayMenuItemSpec{ID: "tray_group_ag", Label: header, Submenu: sub}, true
}

func buildWBTraySubmenu(snap *model.HubSnapshot, filter trayTabFilterState) (contract.TrayMenuItemSpec, bool) {
	if len(snap.WorkBuddyAccounts) == 0 {
		return contract.TrayMenuItemSpec{}, false
	}
	activeID := snap.ActiveAccountIDs[model.PlatformWorkBuddy]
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
			ActionID: trayActionSwitchPrefix + model.PlatformWorkBuddy + ":" + rec.Account.ID,
		})
	}
	sub = append(sub, contract.TrayMenuItemSpec{
		ID:       "tray_wb_refresh",
		Label:    "刷新 WorkBuddy 积分",
		ActionID: trayActionRefreshPrefix + model.PlatformWorkBuddy,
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
				ActionID: trayActionSwitchPrefix + model.PlatformWorkBuddy + ":" + acc.ID,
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

func findActiveCodex(snap *model.HubSnapshot) *model.CodexAccountRecord {
	id := snap.ActiveAccountIDs[model.PlatformCodex]
	for i := range snap.CodexAccounts {
		if snap.CodexAccounts[i].ID == id {
			return &snap.CodexAccounts[i]
		}
	}
	return nil
}

func findActiveAG(snap *model.HubSnapshot) *model.AntigravityAccountRecord {
	id := snap.ActiveAccountIDs[model.PlatformAntigravity]
	for i := range snap.AntigravityAccounts {
		if snap.AntigravityAccounts[i].ID == id {
			return &snap.AntigravityAccounts[i]
		}
	}
	return nil
}

func findActiveWB(snap *model.HubSnapshot) *model.WorkBuddyAccountRecord {
	id := snap.ActiveAccountIDs[model.PlatformWorkBuddy]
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
