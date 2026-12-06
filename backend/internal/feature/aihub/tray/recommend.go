package tray

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"mote/backend/internal/feature/aihub/model"
)

type trayRecommended[T any] struct {
	Account T
	Reason  string
	Score   float64
}

func pickRecommendedCodex(list []model.CodexAccountRecord, activeID string, nowMs int64) *trayRecommended[model.CodexAccountRecord] {
	type item struct {
		acc    model.CodexAccountRecord
		score  int
		weekly int
		tier   int
		reason string
	}
	var ranked []item
	for _, a := range list {
		if a.ID == activeID || a.Disabled || a.RequiresReauth {
			continue
		}
		if a.AuthMode == "apikey" {
			ranked = append(ranked, item{
				acc: a, score: 75, weekly: 75, tier: accountTierRank("API_KEY"), reason: "API Key 备用直连",
			})
			continue
		}
		eff, ok := getEffectiveCodexQuota(a.Quota, nowMs)
		score, weekly := 0, 0
		reason := "待拉取最新配额"
		if ok {
			score = eff.MinPercentage
			if eff.HasWeekly {
				weekly = eff.WeeklyPct
			} else {
				weekly = score
			}
			var parts []string
			if eff.HasHourly {
				parts = append(parts, fmt.Sprintf("5h %d%%", eff.HourlyPct))
			}
			if eff.HasWeekly {
				parts = append(parts, fmt.Sprintf("7d %d%%", eff.WeeklyPct))
			}
			if len(parts) > 0 {
				reason = strings.Join(parts, " · ")
				if eff.AnyExpired {
					reason += "（窗口已刷新）"
				}
			}
		}
		ranked = append(ranked, item{acc: a, score: score, weekly: weekly, tier: accountTierRank(a.PlanType), reason: reason})
	}
	if len(ranked) == 0 {
		return nil
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		a, b := ranked[i], ranked[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if a.weekly != b.weekly {
			return a.weekly > b.weekly
		}
		if a.tier != b.tier {
			return a.tier > b.tier
		}
		return a.acc.Priority < b.acc.Priority
	})
	return &trayRecommended[model.CodexAccountRecord]{Account: ranked[0].acc, Reason: ranked[0].reason, Score: float64(ranked[0].score)}
}

func formatAGEffectiveSummary(eff effectiveAGResult) string {
	if len(eff.Buckets) == 0 {
		return ""
	}
	limit := minInt(len(eff.Buckets), 2)
	parts := make([]string, 0, limit)
	for i := 0; i < limit; i++ {
		b := eff.Buckets[i]
		lbl := strings.TrimSpace(b.Bucket.Label)
		if lbl != "" {
			parts = append(parts, fmt.Sprintf("%s %d%%", lbl, b.Percentage))
		} else {
			parts = append(parts, fmt.Sprintf("%d%%", b.Percentage))
		}
	}
	return strings.Join(parts, " · ")
}

func pickRecommendedAG(list []model.AntigravityAccountRecord, activeID string, nowMs int64) *trayRecommended[model.AntigravityAccountRecord] {
	type item struct {
		acc       model.AntigravityAccountRecord
		score     int
		claudeMin int
		tier      int
		reason    string
	}
	var ranked []item
	for _, a := range list {
		if a.ID == activeID || a.Disabled || a.RequiresReauth || a.PendingOAuth || (a.Quota != nil && a.Quota.IsForbidden) {
			continue
		}
		var buckets []model.AntigravityQuotaBucket
		subTier := "FREE"
		if a.Quota != nil {
			buckets = a.Quota.Buckets
			if strings.TrimSpace(a.Quota.SubscriptionTier) != "" {
				subTier = a.Quota.SubscriptionTier
			}
		}
		eff := getEffectiveAGQuota(buckets, nowMs)
		score := 0
		if eff.MinPercentage >= 0 {
			score = eff.MinPercentage
		}
		claudeMin := score
		hasClaude := false
		for _, eb := range eff.Buckets {
			if strings.Contains(strings.ToLower(eb.Bucket.Group), "claude") {
				if !hasClaude || eb.Percentage < claudeMin {
					claudeMin = eb.Percentage
					hasClaude = true
				}
			}
		}
		reason := formatAGEffectiveSummary(eff)
		if reason != "" {
			if eff.AnyExpired {
				reason += "（已重置）"
			}
		} else {
			reason = strings.ToUpper(subTier) + " 待刷新"
		}
		ranked = append(ranked, item{acc: a, score: score, claudeMin: claudeMin, tier: accountTierRank(subTier), reason: reason})
	}
	if len(ranked) == 0 {
		return nil
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		a, b := ranked[i], ranked[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if a.claudeMin != b.claudeMin {
			return a.claudeMin > b.claudeMin
		}
		if a.tier != b.tier {
			return a.tier > b.tier
		}
		return a.acc.Priority < b.acc.Priority
	})
	return &trayRecommended[model.AntigravityAccountRecord]{Account: ranked[0].acc, Reason: ranked[0].reason, Score: float64(ranked[0].score)}
}

func pickRecommendedWB(list []model.WorkBuddyAccountRecord, activeID string) *trayRecommended[model.WorkBuddyAccountRecord] {
	type item struct {
		acc    model.WorkBuddyAccountRecord
		score  float64
		tier   int
		reason string
	}
	var ranked []item
	for _, a := range list {
		if a.ID == activeID || a.RequiresReauth {
			continue
		}
		q := a.Quota
		unlimited := q != nil && q.Unlimited
		normal := q == nil || q.DosageNormal
		left := -1.0
		if unlimited {
			left = 9999999
		} else if q != nil && q.HasTotalLeft {
			left = q.TotalLeft
		}
		score := left
		if !normal {
			score = -100
		}
		reason := "待刷新积分"
		if unlimited {
			reason = "无限制套餐"
		} else if q != nil && q.HasTotalLeft {
			reason = "剩余 " + formatTrayCredits(q.TotalLeft) + " 积分"
			if q.Expiring24h > 0 {
				reason += " · 24h到期 " + formatTrayCredits(q.Expiring24h)
			}
		}
		rawTier := a.PlanType
		if q != nil && q.PlanBadge != "" {
			rawTier = q.PlanBadge
		}
		ranked = append(ranked, item{acc: a, score: score, tier: accountTierRank(rawTier), reason: reason})
	}
	if len(ranked) == 0 {
		return nil
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		a, b := ranked[i], ranked[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if a.tier != b.tier {
			return a.tier > b.tier
		}
		return a.acc.Priority < b.acc.Priority
	})
	return &trayRecommended[model.WorkBuddyAccountRecord]{Account: ranked[0].acc, Reason: ranked[0].reason, Score: ranked[0].score}
}

func pickRecommendedTrae(list []model.TraeAccountRecord, activeID string) *trayRecommended[model.TraeAccountRecord] {
	type item struct {
		acc    model.TraeAccountRecord
		score  int
		tier   int
		reason string
	}
	var ranked []item
	for _, a := range list {
		if a.ID == activeID || a.RequiresReauth {
			continue
		}
		score := 0
		vLabel := formatTraeVariantTrayLabel(a.Variant)
		reason := vLabel + " · 待刷新"
		rawTier := a.PlanType
		if a.Quota != nil {
			if a.Quota.PlanLabel != "" {
				rawTier = a.Quota.PlanLabel
			}
			if a.Quota.CreditsUnlimited {
				score = 100
				reason = vLabel + " · 无限积分"
			} else if a.Quota.HasUsage {
				score = a.Quota.RemainingPercent
				reason = fmt.Sprintf("%s · 剩余 %d%%", vLabel, a.Quota.RemainingPercent)
			}
		}
		ranked = append(ranked, item{acc: a, score: score, tier: accountTierRank(rawTier), reason: reason})
	}
	if len(ranked) == 0 {
		return nil
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		if ranked[i].tier != ranked[j].tier {
			return ranked[i].tier > ranked[j].tier
		}
		return ranked[i].acc.Priority < ranked[j].acc.Priority
	})
	return &trayRecommended[model.TraeAccountRecord]{Account: ranked[0].acc, Reason: ranked[0].reason, Score: float64(ranked[0].score)}
}

func pickRecommendedQoder(list []model.QoderAccountRecord, activeID string) *trayRecommended[model.QoderAccountRecord] {
	type item struct {
		acc    model.QoderAccountRecord
		score  int
		tier   int
		reason string
	}
	var ranked []item
	for _, a := range list {
		if a.ID == activeID || a.RequiresReauth {
			continue
		}
		score := 0
		chLabel := formatQoderChannelTrayLabel(a.Channel)
		reason := chLabel + " · 待刷新"
		rawTier := a.PlanType
		if a.Quota != nil {
			if a.Quota.PlanTag != "" {
				rawTier = a.Quota.PlanTag
			}
			if a.Quota.HasUsage {
				score = a.Quota.RemainingPercent
				reason = fmt.Sprintf("%s · 剩余 %d%%", chLabel, a.Quota.RemainingPercent)
			}
		}
		ranked = append(ranked, item{acc: a, score: score, tier: accountTierRank(rawTier), reason: reason})
	}
	if len(ranked) == 0 {
		return nil
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		if ranked[i].tier != ranked[j].tier {
			return ranked[i].tier > ranked[j].tier
		}
		return ranked[i].acc.Priority < ranked[j].acc.Priority
	})
	return &trayRecommended[model.QoderAccountRecord]{Account: ranked[0].acc, Reason: ranked[0].reason, Score: float64(ranked[0].score)}
}

func pickRecommendedKiro(list []model.KiroAccountRecord, activeID string) *trayRecommended[model.KiroAccountRecord] {
	type item struct {
		acc    model.KiroAccountRecord
		score  int
		tier   int
		reason string
	}
	var ranked []item
	for _, a := range list {
		if a.ID == activeID || a.RequiresReauth || a.IsBanned {
			continue
		}
		score := 0
		reason := "待刷新 Credits"
		rawTier := ""
		if a.Quota != nil {
			rawTier = firstNonEmpty(a.Quota.PlanName, a.Quota.PlanTier)
			if a.Quota.HasCredits {
				score = a.Quota.RemainingPercent
				reason = fmt.Sprintf("剩余 %s Credits (%d%%)", formatTrayCredits(a.Quota.CreditsRemaining), a.Quota.RemainingPercent)
			}
		}
		ranked = append(ranked, item{acc: a, score: score, tier: accountTierRank(rawTier), reason: reason})
	}
	if len(ranked) == 0 {
		return nil
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		if ranked[i].tier != ranked[j].tier {
			return ranked[i].tier > ranked[j].tier
		}
		return ranked[i].acc.Priority < ranked[j].acc.Priority
	})
	return &trayRecommended[model.KiroAccountRecord]{Account: ranked[0].acc, Reason: ranked[0].reason, Score: float64(ranked[0].score)}
}

func pickRecommendedCursor(list []model.CursorAccountRecord, activeID string) *trayRecommended[model.CursorAccountRecord] {
	type item struct {
		acc    model.CursorAccountRecord
		score  int
		tier   int
		reason string
	}
	var ranked []item
	for _, a := range list {
		if a.ID == activeID || a.RequiresReauth || a.IsBanned {
			continue
		}
		score := 0
		walletHint := ""
		rawTier := a.MembershipType
		if a.Quota != nil {
			if a.Quota.PlanBadge != "" {
				rawTier = a.Quota.PlanBadge
			}
			if a.Quota.Credits != nil && a.Quota.Credits.BalanceCents != nil {
				walletHint = " · 钱包 " + formatTrayCentsUSD(*a.Quota.Credits.BalanceCents)
			}
		}
		reason := "待刷新" + walletHint
		if a.Quota != nil {
			if a.Quota.IsUnlimited {
				score = 100
				reason = "无限制" + walletHint
			} else if a.Quota.HasUsage {
				score = a.Quota.RemainingPercent
				reason = fmt.Sprintf("剩余 %d%%%s", a.Quota.RemainingPercent, walletHint)
			}
		}
		ranked = append(ranked, item{acc: a, score: score, tier: accountTierRank(rawTier), reason: reason})
	}
	if len(ranked) == 0 {
		return nil
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		if ranked[i].tier != ranked[j].tier {
			return ranked[i].tier > ranked[j].tier
		}
		return ranked[i].acc.Priority < ranked[j].acc.Priority
	})
	return &trayRecommended[model.CursorAccountRecord]{Account: ranked[0].acc, Reason: ranked[0].reason, Score: float64(ranked[0].score)}
}

func formatTrayCredits(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "--"
	}
	rounded := math.Round(v*100) / 100
	neg := rounded < 0
	if neg {
		rounded = -rounded
	}
	intPart := int64(math.Floor(rounded))
	frac := rounded - float64(intPart)
	intStr := formatIntWithCommas(intPart)
	if neg {
		intStr = "-" + intStr
	}
	if frac < 0.005 {
		return intStr
	}
	fracStr := strings.TrimRight(fmt.Sprintf("%.2f", frac)[1:], "0")
	return intStr + fracStr
}

func formatIntWithCommas(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
		if len(s) > rem {
			b.WriteByte(',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		if i > rem {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

func formatTrayCentsUSD(cents int64) string {
	return fmt.Sprintf("$%.2f", float64(cents)/100.0)
}

func formatRecommendedLabel(recLabel, reason string, filterScoped bool) string {
	prefix := "一键切到推荐号"
	if filterScoped {
		prefix += " [按筛选范围]"
	}
	if strings.TrimSpace(reason) != "" {
		return fmt.Sprintf("%s: %s (%s)", prefix, recLabel, reason)
	}
	return fmt.Sprintf("%s: %s", prefix, recLabel)
}
