package tray

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/store"
	"mote/backend/internal/core/contract"
)

const (
	trayMaxAccounts     = 8
	ActionSwitchPrefix  = "ai:switch:"
	ActionRefreshPrefix = "ai:refresh:"
	TabFilterTracePfx   = "ai.tab_filter_"
)

// ActionHandler 抽象系统托盘对微内核运行时快照、切号与刷新的回调端口（完全零平台硬编码）。
type ActionHandler interface {
	BuildOverview(ctx context.Context) spi.OverviewSnapshot
	SwitchAccountFromTray(ctx context.Context, platformID, accountID string) error
	RefreshFromTray(ctx context.Context, scope string) error
}

// Service 实现 contract.TrayContributor、contract.TraceAwareTrayContributor 与任务栏额度快照构建。
type Service struct {
	repo    *store.Repository
	handler ActionHandler
}

var (
	_ contract.TrayContributor           = (*Service)(nil)
	_ contract.TraceAwareTrayContributor = (*Service)(nil)
)

func NewService(repo *store.Repository, handler ActionHandler) *Service {
	return &Service{repo: repo, handler: handler}
}

func (s *Service) TrayRefreshTracePrefixes() []string {
	return []string{TabFilterTracePfx}
}

func (s *Service) TrayContribution() contract.TrayContribution {
	if s == nil || s.handler == nil {
		return contract.TrayContribution{}
	}
	var ov spi.OverviewSnapshot
	if fast, ok := s.handler.(interface {
		BuildOverviewFast(ctx context.Context) spi.OverviewSnapshot
	}); ok {
		ov = fast.BuildOverviewFast(context.Background())
	} else {
		ov = s.handler.BuildOverview(context.Background())
	}
	filters := make(map[string]string, len(ov.Platforms))
	if s.repo != nil {
		for _, card := range ov.Platforms {
			if raw := s.repo.ReadTrace(TabFilterTracePfx + card.Descriptor.ID); raw != "" {
				filters[card.Descriptor.ID] = raw
			}
		}
	}
	return BuildTrayContribution(ov, filters)
}

func (s *Service) HandleTrayAction(ctx context.Context, actionID string) (bool, error) {
	if s == nil || s.handler == nil {
		return false, nil
	}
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
		return true, s.handler.RefreshFromTray(refCtx, scope)
	}
	return false, nil
}

// BuildTaskbarQuotaSnapshot 纯函数式消费 OverviewSnapshot + AccountProjection 构建任务栏微仪表数据，零平台分支。
func BuildTaskbarQuotaSnapshot(ov spi.OverviewSnapshot) contract.TaskbarAIQuotaSnapshot {
	nowMs := ov.UpdatedAtMs
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	privacy := ov.GlobalSettings.PrivacyMode
	out := make([]contract.TaskbarAIPlatformQuota, 0, len(ov.Platforms))

	for _, card := range ov.Platforms {
		if len(card.Accounts) == 0 {
			continue
		}
		active := card.Summary.ActiveAccount
		if active == nil {
			for i := range card.Accounts {
				if card.Accounts[i].ID == card.ActiveAccountID {
					active = &card.Accounts[i]
					break
				}
			}
		}
		if active == nil {
			active = &card.Accounts[0]
		}
		d := card.Descriptor
		lbl := compactShortName(spi.NonEmptyOr(active.Title, active.Subtitle), privacy)
		plan := strings.ToUpper(strings.TrimSpace(active.PlanLabel))
		item := contract.TaskbarAIPlatformQuota{
			Platform:        d.ID,
			ShortName:       spi.NonEmptyOr(d.ShortName, d.DisplayName),
			MicroCode:       d.MicroCode,
			BrandColorLight: d.BrandColorLight,
			BrandColorDark:  d.BrandColorDark,
			GlyphKind:       d.GlyphKind,
			GlyphLayers:     d.GlyphLayers,
			GlyphScale:      d.GlyphScale,
			AccountID:       active.ID,
			AccountLabel:    lbl,
			PlanBadge:       plan,
			PrimaryLabel:    spi.NonEmptyOr(d.MicroCode, "AI"),
			PrimaryPct:      -1,
			PrimaryText:     spi.NonEmptyOr(active.PrimaryMetric, "--"),
			SecondaryLabel:  "",
			SecondaryPct:    -1,
			SecondaryText:   spi.NonEmptyOr(active.SecondaryMetric, spi.NonEmptyOr(plan, lbl)),
			Unlimited:       active.Unlimited,
			AccountCount:    len(card.Accounts),
			HasAlert:        active.Health == "low" || active.Health == "abnormal" || active.Health == "reauth" || active.ExpiringSoon,
		}
		if active.RemainingPct != nil {
			item.PrimaryPct = *active.RemainingPct
			if *active.RemainingPct < 20 {
				item.HasAlert = true
			}
		}
		if len(active.QuotaChips) > 0 {
			c0 := active.QuotaChips[0]
			item.PrimaryLabel = compactChipLabel(c0.Label, item.PrimaryLabel)
			item.PrimaryPct = c0.Percentage
			item.PrimaryText = chipDisplayValue(c0)
			if c0.Percentage >= 0 && c0.Percentage < 20 {
				item.HasAlert = true
			}
			if len(active.QuotaChips) > 1 {
				c1 := active.QuotaChips[1]
				item.SecondaryLabel = compactChipLabel(c1.Label, "")
				item.SecondaryPct = c1.Percentage
				item.SecondaryText = chipDisplayValue(c1)
				if c1.Percentage >= 0 && c1.Percentage < 20 {
					item.HasAlert = true
				}
			} else if c0.ResetHint != "" {
				item.SecondaryLabel = "RST"
				item.SecondaryText = c0.ResetHint
			}
		}
		out = append(out, item)
	}
	return contract.TaskbarAIQuotaSnapshot{
		Platforms: out,
		UpdatedAt: nowMs,
	}
}

type tabFilterState struct {
	Query     string `json:"query"`
	Tier      string `json:"tier"`
	Health    string `json:"health"`
	Partition string `json:"partition"`
	Sort      string `json:"sort"`
}

func (f tabFilterState) active() bool {
	return f.Query != "" ||
		(f.Tier != "" && f.Tier != "all") ||
		(f.Health != "" && f.Health != "all") ||
		(f.Partition != "" && f.Partition != "all")
}

func parseTabFilter(raw string) tabFilterState {
	var f tabFilterState
	if strings.TrimSpace(raw) == "" {
		return f
	}
	_ = json.Unmarshal([]byte(raw), &f)
	f.Query = strings.ToLower(strings.TrimSpace(f.Query))
	f.Tier = strings.ToLower(strings.TrimSpace(f.Tier))
	f.Health = strings.ToLower(strings.TrimSpace(f.Health))
	f.Partition = strings.ToLower(strings.TrimSpace(f.Partition))
	f.Sort = strings.ToLower(strings.TrimSpace(f.Sort))
	return f
}

// BuildTrayContribution 基于 OverviewSnapshot + AccountProjection 纯函数生成托盘悬停摘要与各平台子菜单（零平台硬编码）。
func BuildTrayContribution(ov spi.OverviewSnapshot, tabFilters map[string]string) contract.TrayContribution {
	privacy := ov.GlobalSettings.PrivacyMode
	var fragments []string
	var items []contract.TrayMenuItemSpec

	for _, card := range ov.Platforms {
		if len(card.Accounts) == 0 {
			continue
		}
		d := card.Descriptor
		short := spi.NonEmptyOr(d.ShortName, d.DisplayName)
		if act := card.Summary.ActiveAccount; act != nil && act.PrimaryMetric != "" {
			fragments = append(fragments, fmt.Sprintf("%s %s", short, act.PrimaryMetric))
		}

		flt := parseTabFilter(tabFilters[d.ID])
		visible := filterAndSortProjections(card.Accounts, flt, card.ActiveAccountID)
		scoped := flt.active()

		header := formatHeaderCount(d.DisplayName, len(visible), len(card.Accounts), scoped)
		if act := card.Summary.ActiveAccount; act != nil {
			lbl := compactShortName(spi.NonEmptyOr(act.Title, act.Subtitle), privacy)
			if act.PrimaryMetric != "" {
				header = fmt.Sprintf("%s · %s (%s)", d.DisplayName, lbl, act.PrimaryMetric)
			} else {
				header = fmt.Sprintf("%s · %s", d.DisplayName, lbl)
			}
		}

		var sub []contract.TrayMenuItemSpec
		if rec := pickRecommendedProjection(visible, card.ActiveAccountID); rec != nil {
			recLbl := compactShortName(spi.NonEmptyOr(rec.Title, rec.Subtitle), privacy)
			prefix := "推荐切换"
			if scoped {
				prefix = "推荐切换(筛选)"
			}
			label := fmt.Sprintf("★ %s: %s", prefix, recLbl)
			if rec.RecommendReason != "" {
				label += " · " + rec.RecommendReason
			} else if rec.PrimaryMetric != "" {
				label += " · " + rec.PrimaryMetric
			}
			sub = append(sub, contract.TrayMenuItemSpec{
				ID:       "tray_rec_" + d.ID + "_" + rec.ID,
				Label:    label,
				ActionID: ActionSwitchPrefix + d.ID + ":" + rec.ID,
			})
		}
		sub = append(sub, contract.TrayMenuItemSpec{
			ID:       "tray_refresh_" + d.ID,
			Label:    "刷新 " + d.DisplayName + " 配额",
			ActionID: ActionRefreshPrefix + d.ID,
		})

		if len(visible) > 0 {
			sub = append(sub, contract.TrayMenuItemSpec{Separator: true})
			limit := len(visible)
			if limit > trayMaxAccounts {
				limit = trayMaxAccounts
			}
			for i := 0; i < limit; i++ {
				acc := visible[i]
				lbl := compactShortName(spi.NonEmptyOr(acc.Title, acc.Subtitle), privacy)
				if acc.PrimaryMetric != "" {
					lbl = fmt.Sprintf("%s  [%s]", lbl, acc.PrimaryMetric)
				}
				sub = append(sub, contract.TrayMenuItemSpec{
					ID:       "tray_" + d.ID + "_" + acc.ID,
					Label:    lbl,
					Checked:  acc.ID == card.ActiveAccountID,
					ActionID: ActionSwitchPrefix + d.ID + ":" + acc.ID,
				})
			}
		}

		items = append(items, contract.TrayMenuItemSpec{
			ID:      "tray_group_" + d.ID,
			Label:   header,
			Submenu: sub,
		})
	}
	return contract.TrayContribution{
		TooltipFragments: fragments,
		Items:            items,
	}
}

func filterAndSortProjections(all []spi.AccountProjection, flt tabFilterState, activeID string) []spi.AccountProjection {
	out := make([]spi.AccountProjection, 0, len(all))
	for _, a := range all {
		if flt.Query != "" {
			hay := strings.ToLower(a.SearchHaystack + " " + a.Title + " " + a.Subtitle + " " + a.PlanLabel)
			if !strings.Contains(hay, flt.Query) {
				continue
			}
		}
		if flt.Tier != "" && flt.Tier != "all" && strings.ToLower(a.TierKey) != flt.Tier {
			continue
		}
		if flt.Health != "" && flt.Health != "all" && strings.ToLower(a.Health) != flt.Health {
			continue
		}
		if flt.Partition != "" && flt.Partition != "all" && strings.ToLower(a.PartitionKey) != flt.Partition {
			continue
		}
		out = append(out, a)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if flt.Sort == "quota" || flt.Sort == "score" {
			if out[i].Score != out[j].Score {
				return out[i].Score > out[j].Score
			}
		}
		if (out[i].ID == activeID) != (out[j].ID == activeID) {
			return out[i].ID == activeID
		}
		return out[i].Score > out[j].Score
	})
	return out
}

func pickRecommendedProjection(visible []spi.AccountProjection, activeID string) *spi.AccountProjection {
	var best *spi.AccountProjection
	for i := range visible {
		a := &visible[i]
		if a.ID == activeID || !a.CanSwitch {
			continue
		}
		if a.Health == "reauth" || a.Health == "abnormal" {
			continue
		}
		if best == nil || a.Score > best.Score {
			best = a
		}
	}
	return best
}

func formatHeaderCount(name string, vis, total int, scoped bool) string {
	if scoped {
		return fmt.Sprintf("%s (%d/%d)", name, vis, total)
	}
	return fmt.Sprintf("%s (%d)", name, total)
}

func compactShortName(raw string, privacy bool) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "未命名"
	}
	if privacy {
		return maskEmailOrName(s)
	}
	if idx := strings.IndexByte(s, '@'); idx > 0 {
		s = s[:idx]
	}
	r := []rune(s)
	if len(r) > 16 {
		return string(r[:15]) + "…"
	}
	return s
}

func maskEmailOrName(s string) string {
	if idx := strings.IndexByte(s, '@'); idx > 1 {
		r := []rune(s[:idx])
		if len(r) <= 2 {
			return string(r[:1]) + "***"
		}
		return string(r[:2]) + "***"
	}
	r := []rune(s)
	if len(r) <= 2 {
		return string(r[:1]) + "**"
	}
	return string(r[:2]) + "***"
}

func compactChipLabel(label, fallback string) string {
	s := strings.TrimSpace(label)
	if s == "" {
		return fallback
	}
	r := []rune(s)
	if len(r) > 4 {
		return string(r[:4])
	}
	return s
}

func chipDisplayValue(c spi.QuotaChip) string {
	if strings.TrimSpace(c.ValueText) != "" {
		return strings.TrimSpace(c.ValueText)
	}
	if c.Percentage >= 0 {
		return fmt.Sprintf("%d%%", c.Percentage)
	}
	return "--"
}
