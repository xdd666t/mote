package tray

import (
	"fmt"
	"math"
	"strings"
	"time"

	"mote/backend/internal/core/contract"

	"mote/backend/internal/feature/aihub/model"
)

// BuildTaskbarQuotaSnapshotFromHub 纯函数式构造 7 平台对称双行任务栏额度摘要。
func BuildTaskbarQuotaSnapshotFromHub(snap model.HubSnapshot, nowMs int64) contract.TaskbarAIQuotaSnapshot {
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	privacy := snap.Settings.PrivacyMode
	out := make([]contract.TaskbarAIPlatformQuota, 0, 7)

	if item, ok := buildCodexTaskbarQuota(&snap, privacy, nowMs); ok {
		out = append(out, item)
	}
	if item, ok := buildAGTaskbarQuota(&snap, privacy, nowMs); ok {
		out = append(out, item)
	}
	if item, ok := buildWBTaskbarQuota(&snap, privacy); ok {
		out = append(out, item)
	}
	if item, ok := buildTraeTaskbarQuota(&snap, privacy, nowMs); ok {
		out = append(out, item)
	}
	if item, ok := buildQoderTaskbarQuota(&snap, privacy, nowMs); ok {
		out = append(out, item)
	}
	if item, ok := buildKiroTaskbarQuota(&snap, privacy); ok {
		out = append(out, item)
	}
	if item, ok := buildCursorTaskbarQuota(&snap, privacy); ok {
		out = append(out, item)
	}
	for i := range out {
		decorateTaskbarPlatformVisual(&out[i])
	}

	return contract.TaskbarAIQuotaSnapshot{
		Platforms: out,
		UpdatedAt: nowMs,
	}
}

func decorateTaskbarPlatformVisual(q *contract.TaskbarAIPlatformQuota) {
	if q == nil {
		return
	}
	for _, d := range model.KnownPlatformDescriptors() {
		if d.ID == q.Platform {
			if q.MicroCode == "" {
				q.MicroCode = d.MicroCode
			}
			if q.BrandColorLight == "" {
				q.BrandColorLight = d.BrandColorLight
			}
			if q.BrandColorDark == "" {
				q.BrandColorDark = d.BrandColorDark
			}
			if q.GlyphKind == "" {
				q.GlyphKind = d.GlyphKind
			}
			return
		}
	}
}

func buildCodexTaskbarQuota(snap *model.HubSnapshot, privacy bool, nowMs int64) (contract.TaskbarAIPlatformQuota, bool) {
	if len(snap.CodexAccounts) == 0 {
		return contract.TaskbarAIPlatformQuota{}, false
	}
	cur := findActiveCodex(snap)
	if cur == nil {
		cur = &snap.CodexAccounts[0]
	}
	lbl := compactAccountShortName(firstNonEmpty(cur.DisplayName, cur.Email), privacy)
	plan := strings.ToUpper(strings.TrimSpace(cur.PlanType))
	item := contract.TaskbarAIPlatformQuota{
		Platform:       model.PlatformCodex,
		ShortName:      "Codex",
		AccountID:      cur.ID,
		AccountLabel:   lbl,
		PlanBadge:      plan,
		PrimaryLabel:   "5h",
		PrimaryPct:     -1,
		PrimaryText:    "--",
		SecondaryLabel: "7d",
		SecondaryPct:   -1,
		SecondaryText:  "--",
		AccountCount:   len(snap.CodexAccounts),
	}
	if cur.AuthMode == "apikey" {
		item.PlanBadge = "API"
		item.PrimaryLabel = "API"
		item.PrimaryText = "Key"
		item.SecondaryLabel = ""
		item.SecondaryText = lbl
		return item, true
	}
	if eff, ok := getEffectiveCodexQuota(cur.Quota, nowMs); ok {
		if eff.HasHourly {
			item.PrimaryLabel = "5h"
			item.PrimaryPct = eff.HourlyPct
			item.PrimaryText = fmt.Sprintf("%d%%", eff.HourlyPct)
			if eff.HourlyPct < 20 {
				item.HasAlert = true
			}
		}
		if eff.HasWeekly {
			item.SecondaryLabel = "7d"
			item.SecondaryPct = eff.WeeklyPct
			item.SecondaryText = fmt.Sprintf("%d%%", eff.WeeklyPct)
			if eff.WeeklyPct < 20 {
				item.HasAlert = true
			}
		} else if cur.Quota != nil && cur.Quota.HourlyResetAt > nowMs {
			item.SecondaryLabel = "RST"
			item.SecondaryText = formatShortResetDuration(cur.Quota.HourlyResetAt - nowMs)
		}
		if !eff.HasHourly && eff.HasWeekly {
			item.PrimaryLabel = "7d"
			item.PrimaryPct = eff.WeeklyPct
			item.PrimaryText = fmt.Sprintf("%d%%", eff.WeeklyPct)
			item.SecondaryLabel = ""
			item.SecondaryText = firstNonEmpty(plan, lbl)
		}
	}
	return item, true
}

func buildAGTaskbarQuota(snap *model.HubSnapshot, privacy bool, nowMs int64) (contract.TaskbarAIPlatformQuota, bool) {
	if len(snap.AntigravityAccounts) == 0 {
		return contract.TaskbarAIPlatformQuota{}, false
	}
	cur := findActiveAG(snap)
	if cur == nil {
		cur = &snap.AntigravityAccounts[0]
	}
	lbl := compactAccountShortName(firstNonEmpty(cur.Email, cur.DisplayName), privacy)
	item := contract.TaskbarAIPlatformQuota{
		Platform:       model.PlatformAntigravity,
		ShortName:      "AG",
		AccountID:      cur.ID,
		AccountLabel:   lbl,
		PrimaryLabel:   "5h",
		PrimaryPct:     -1,
		PrimaryText:    "--",
		SecondaryLabel: "7d",
		SecondaryPct:   -1,
		SecondaryText:  "--",
		AccountCount:   len(snap.AntigravityAccounts),
	}
	if cur.Quota != nil {
		item.PlanBadge = strings.ToUpper(strings.TrimSpace(cur.Quota.SubscriptionTier))
		if len(cur.Quota.Buckets) > 0 {
			eff := getEffectiveAGQuota(cur.Quota.Buckets, nowMs)
			min5h, has5h := 100, false
			minWk, hasWk := 100, false
			for _, b := range eff.Buckets {
				keyLow := strings.ToLower(b.Bucket.Key + " " + b.Bucket.Label)
				switch {
				case strings.Contains(keyLow, "5h"):
					has5h = true
					if b.Percentage < min5h {
						min5h = b.Percentage
					}
				case strings.Contains(keyLow, "weekly") || strings.Contains(keyLow, "7d"):
					hasWk = true
					if b.Percentage < minWk {
						minWk = b.Percentage
					}
				}
			}
			if has5h || hasWk {
				if has5h {
					item.PrimaryLabel = "5h"
					item.PrimaryPct = min5h
					item.PrimaryText = fmt.Sprintf("%d%%", min5h)
					if min5h < 20 {
						item.HasAlert = true
					}
				}
				if hasWk {
					item.SecondaryLabel = "7d"
					item.SecondaryPct = minWk
					item.SecondaryText = fmt.Sprintf("%d%%", minWk)
					if minWk < 20 {
						item.HasAlert = true
					}
				}
				if !has5h && hasWk {
					item.PrimaryLabel = "7d"
					item.PrimaryPct = minWk
					item.PrimaryText = fmt.Sprintf("%d%%", minWk)
					item.SecondaryLabel = ""
					item.SecondaryText = firstNonEmpty(item.PlanBadge, lbl)
				}
			} else if eff.MinPercentage >= 0 {
				// 兼容无 5h/Weekly 区分的旧模型桶：取前两个桶分列展示
				item.PrimaryLabel = shortBucketTag(eff.Buckets[0].Bucket)
				item.PrimaryPct = eff.Buckets[0].Percentage
				item.PrimaryText = fmt.Sprintf("%d%%", eff.Buckets[0].Percentage)
				if len(eff.Buckets) >= 2 {
					item.SecondaryLabel = shortBucketTag(eff.Buckets[1].Bucket)
					item.SecondaryPct = eff.Buckets[1].Percentage
					item.SecondaryText = fmt.Sprintf("%d%%", eff.Buckets[1].Percentage)
				} else {
					item.SecondaryLabel = ""
					item.SecondaryText = firstNonEmpty(item.PlanBadge, lbl)
				}
				item.HasAlert = eff.MinPercentage < 20
			}
		}
	}
	return item, true
}

func shortBucketTag(b model.AntigravityQuotaBucket) string {
	raw := strings.ToLower(strings.TrimSpace(b.Label + " " + b.Key))
	switch {
	case strings.Contains(raw, "gemini"):
		return "G"
	case strings.Contains(raw, "claude"):
		return "C"
	default:
		r := []rune(strings.TrimSpace(firstNonEmpty(b.Label, b.Key)))
		if len(r) == 0 {
			return "AI"
		}
		return strings.ToUpper(string(r[:1]))
	}
}

func buildWBTaskbarQuota(snap *model.HubSnapshot, privacy bool) (contract.TaskbarAIPlatformQuota, bool) {
	if len(snap.WorkBuddyAccounts) == 0 {
		return contract.TaskbarAIPlatformQuota{}, false
	}
	cur := findActiveWB(snap)
	if cur == nil {
		cur = &snap.WorkBuddyAccounts[0]
	}
	lbl := compactAccountShortName(firstNonEmpty(cur.Nickname, firstNonEmpty(cur.Email, cur.UID)), privacy)
	item := contract.TaskbarAIPlatformQuota{
		Platform:       model.PlatformWorkBuddy,
		ShortName:      "WB",
		AccountID:      cur.ID,
		AccountLabel:   lbl,
		PrimaryLabel:   "PT",
		PrimaryPct:     -1,
		PrimaryText:    "--",
		SecondaryLabel: "WB",
		SecondaryPct:   -1,
		SecondaryText:  lbl,
		AccountCount:   len(snap.WorkBuddyAccounts),
	}
	if cur.Quota != nil {
		item.PlanBadge = strings.ToUpper(strings.TrimSpace(cur.Quota.PlanLabel))
		if cur.Quota.Unlimited {
			item.Unlimited = true
			item.PrimaryLabel = "WB"
			item.PrimaryPct = 100
			item.PrimaryText = "MAX"
			item.SecondaryLabel = ""
			item.SecondaryText = firstNonEmpty(item.PlanBadge, "PRO")
		} else if cur.Quota.HasTotalLeft {
			item.PrimaryLabel = "PT"
			item.PrimaryText = formatCompactCreditsCount(cur.Quota.TotalLeft)
			if cur.Quota.TotalLeft <= 0 {
				item.PrimaryPct = 0
				item.HasAlert = true
			} else if cur.Quota.TotalLeft < 200 {
				item.PrimaryPct = int(math.Round(math.Min(100, cur.Quota.TotalLeft/2)))
				item.HasAlert = cur.Quota.TotalLeft < 50
			} else {
				item.PrimaryPct = 85
			}
			if cur.Quota.Expiring24h > 0 {
				item.SecondaryLabel = "24h"
				item.SecondaryText = formatCompactCreditsCount(cur.Quota.Expiring24h)
			} else {
				item.SecondaryLabel = ""
				item.SecondaryText = firstNonEmpty(item.PlanBadge, lbl)
			}
		}
	}
	return item, true
}

func buildTraeTaskbarQuota(snap *model.HubSnapshot, privacy bool, nowMs int64) (contract.TaskbarAIPlatformQuota, bool) {
	if len(snap.TraeAccounts) == 0 {
		return contract.TaskbarAIPlatformQuota{}, false
	}
	activeID := snap.ActiveAccountIDs[model.PlatformTrae]
	cur := &snap.TraeAccounts[0]
	for i := range snap.TraeAccounts {
		if snap.TraeAccounts[i].ID == activeID {
			cur = &snap.TraeAccounts[i]
			break
		}
	}
	lbl := compactAccountShortName(firstNonEmpty(cur.Nickname, firstNonEmpty(cur.Email, cur.UserID)), privacy)
	plan := strings.ToUpper(strings.TrimSpace(cur.PlanType))
	item := contract.TaskbarAIPlatformQuota{
		Platform:       model.PlatformTrae,
		ShortName:      "Trae",
		AccountID:      cur.ID,
		AccountLabel:   lbl,
		PlanBadge:      plan,
		PrimaryLabel:   "TR",
		PrimaryPct:     -1,
		PrimaryText:    "--",
		SecondaryLabel: "",
		SecondaryPct:   -1,
		SecondaryText:  firstNonEmpty(plan, lbl),
		AccountCount:   len(snap.TraeAccounts),
	}
	if cur.Quota != nil {
		if cur.Quota.CreditsUnlimited {
			item.Unlimited = true
			item.PrimaryLabel = "TR"
			item.PrimaryPct = 100
			item.PrimaryText = "MAX"
		} else if cur.Quota.HasUsage {
			item.PrimaryPct = clampQuotaInt(cur.Quota.RemainingPercent)
			item.PrimaryText = fmt.Sprintf("%d%%", item.PrimaryPct)
			item.HasAlert = item.PrimaryPct < 20
			resetAt := cur.Quota.ResetAt
			if resetAt <= nowMs {
				resetAt = cur.Quota.NextBillingAt
			}
			if resetAt > nowMs {
				item.SecondaryLabel = "RST"
				item.SecondaryText = formatShortResetDuration(resetAt - nowMs)
			}
		}
	}
	return item, true
}

func buildQoderTaskbarQuota(snap *model.HubSnapshot, privacy bool, nowMs int64) (contract.TaskbarAIPlatformQuota, bool) {
	if len(snap.QoderAccounts) == 0 {
		return contract.TaskbarAIPlatformQuota{}, false
	}
	activeID := snap.ActiveAccountIDs[model.PlatformQoder]
	cur := &snap.QoderAccounts[0]
	for i := range snap.QoderAccounts {
		if snap.QoderAccounts[i].ID == activeID {
			cur = &snap.QoderAccounts[i]
			break
		}
	}
	lbl := compactAccountShortName(firstNonEmpty(cur.DisplayName, firstNonEmpty(cur.Email, cur.UserID)), privacy)
	plan := strings.ToUpper(strings.TrimSpace(cur.PlanType))
	item := contract.TaskbarAIPlatformQuota{
		Platform:       model.PlatformQoder,
		ShortName:      "Qoder",
		AccountID:      cur.ID,
		AccountLabel:   lbl,
		PlanBadge:      plan,
		PrimaryLabel:   "QD",
		PrimaryPct:     -1,
		PrimaryText:    "--",
		SecondaryLabel: "",
		SecondaryPct:   -1,
		SecondaryText:  firstNonEmpty(plan, lbl),
		AccountCount:   len(snap.QoderAccounts),
	}
	if cur.Quota != nil && cur.Quota.HasUsage {
		item.PrimaryPct = clampQuotaInt(cur.Quota.RemainingPercent)
		item.PrimaryText = fmt.Sprintf("%d%%", item.PrimaryPct)
		item.HasAlert = item.PrimaryPct < 20
		if cur.Quota.ExpiresAt > nowMs {
			item.SecondaryLabel = "EXP"
			item.SecondaryText = formatShortResetDuration(cur.Quota.ExpiresAt - nowMs)
		}
	}
	return item, true
}

func buildKiroTaskbarQuota(snap *model.HubSnapshot, privacy bool) (contract.TaskbarAIPlatformQuota, bool) {
	if len(snap.KiroAccounts) == 0 {
		return contract.TaskbarAIPlatformQuota{}, false
	}
	activeID := snap.ActiveAccountIDs[model.PlatformKiro]
	cur := &snap.KiroAccounts[0]
	for i := range snap.KiroAccounts {
		if snap.KiroAccounts[i].ID == activeID {
			cur = &snap.KiroAccounts[i]
			break
		}
	}
	lbl := compactAccountShortName(firstNonEmpty(cur.Email, cur.UserID), privacy)
	item := contract.TaskbarAIPlatformQuota{
		Platform:       model.PlatformKiro,
		ShortName:      "Kiro",
		AccountID:      cur.ID,
		AccountLabel:   lbl,
		PrimaryLabel:   "KR",
		PrimaryPct:     -1,
		PrimaryText:    "--",
		SecondaryLabel: "",
		SecondaryPct:   -1,
		SecondaryText:  lbl,
		AccountCount:   len(snap.KiroAccounts),
	}
	if cur.Quota != nil && cur.Quota.HasCredits {
		item.PrimaryPct = clampQuotaInt(cur.Quota.RemainingPercent)
		item.PrimaryText = fmt.Sprintf("%d%%", item.PrimaryPct)
		item.HasAlert = item.PrimaryPct < 20
	}
	return item, true
}

func buildCursorTaskbarQuota(snap *model.HubSnapshot, privacy bool) (contract.TaskbarAIPlatformQuota, bool) {
	if len(snap.CursorAccounts) == 0 {
		return contract.TaskbarAIPlatformQuota{}, false
	}
	activeID := snap.ActiveAccountIDs[model.PlatformCursor]
	cur := &snap.CursorAccounts[0]
	for i := range snap.CursorAccounts {
		if snap.CursorAccounts[i].ID == activeID {
			cur = &snap.CursorAccounts[i]
			break
		}
	}
	lbl := compactAccountShortName(firstNonEmpty(cur.Email, firstNonEmpty(cur.Name, cur.AuthID)), privacy)
	item := contract.TaskbarAIPlatformQuota{
		Platform:       model.PlatformCursor,
		ShortName:      "Cursor",
		AccountID:      cur.ID,
		AccountLabel:   lbl,
		PrimaryLabel:   "CR",
		PrimaryPct:     -1,
		PrimaryText:    "--",
		SecondaryLabel: "",
		SecondaryPct:   -1,
		SecondaryText:  lbl,
		AccountCount:   len(snap.CursorAccounts),
	}
	if cur.Quota != nil {
		if cur.Quota.IsUnlimited {
			item.Unlimited = true
			item.PrimaryLabel = "CR"
			item.PrimaryPct = 100
			item.PrimaryText = "MAX"
		} else if cur.Quota.HasUsage {
			item.PrimaryPct = clampQuotaInt(cur.Quota.RemainingPercent)
			item.PrimaryText = fmt.Sprintf("%d%%", item.PrimaryPct)
			item.HasAlert = item.PrimaryPct < 20
		}
	}
	return item, true
}

func compactAccountShortName(raw string, privacy bool) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "--"
	}
	if at := strings.IndexByte(s, '@'); at > 0 {
		s = s[:at]
	}
	runes := []rune(s)
	if privacy {
		if len(runes) <= 2 {
			return "***"
		}
		return string(runes[:2]) + "***"
	}
	if len(runes) > 7 {
		return string(runes[:6]) + "…"
	}
	return s
}

func formatCompactCreditsCount(v float64) string {
	if v >= 10000 {
		return fmt.Sprintf("%.1fw", v/10000)
	}
	if v >= 1000 {
		return fmt.Sprintf("%.1fk", v/1000)
	}
	return fmt.Sprintf("%.0f", math.Round(v))
}

func formatShortResetDuration(diffMs int64) string {
	if diffMs <= 0 {
		return "0m"
	}
	mins := diffMs / 60000
	if mins < 60 {
		if mins < 1 {
			mins = 1
		}
		return fmt.Sprintf("%dm", mins)
	}
	hours := mins / 60
	if hours < 48 {
		return fmt.Sprintf("%dh", hours)
	}
	return fmt.Sprintf("%dd", hours/24)
}

func clampQuotaInt(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}
