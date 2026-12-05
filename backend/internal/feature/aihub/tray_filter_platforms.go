package aihub

import (
	"math"
	"strings"
)

func wbQuotaScore(a WorkBuddyAccountRecord) float64 {
	if a.Quota == nil {
		return -1
	}
	if a.Quota.Unlimited {
		return 9999999
	}
	if a.Quota.HasTotalLeft {
		return a.Quota.TotalLeft
	}
	return -1
}

func wbEarliestExpiry(a WorkBuddyAccountRecord) int64 {
	if a.Quota != nil && a.Quota.NextExpiryAt > 0 {
		return a.Quota.NextExpiryAt
	}
	return math.MaxInt64
}

func filterAndSortWBAccounts(list []WorkBuddyAccountRecord, f trayTabFilterState, activeID string) []WorkBuddyAccountRecord {
	kw := strings.ToLower(strings.TrimSpace(f.SearchQuery))
	out := make([]WorkBuddyAccountRecord, 0, len(list))
	for _, a := range list {
		if !matchFilterGroups(a.GroupID, f.GroupFilters) || !matchFilterTags(a.Tags, f.TagFilters) {
			continue
		}
		rawTier := a.PlanType
		if a.Quota != nil && a.Quota.PlanBadge != "" {
			rawTier = a.Quota.PlanBadge
		}
		if rawTier == "" {
			rawTier = "FREE"
		}
		if !matchFilterTiers(normalizeAccountTier(rawTier), f.TierFilters) {
			continue
		}
		if len(f.HealthFilters) > 0 {
			needsReauth := a.RequiresReauth
			abnormal := needsReauth || strings.TrimSpace(a.QuotaError) != ""
			expiring := a.Quota != nil && a.Quota.Expiring24h > 0
			low := a.Quota != nil && !a.Quota.Unlimited && (!a.Quota.DosageNormal || (a.Quota.HasTotalLeft && a.Quota.TotalLeft <= 10))
			if !matchHealthFlags(f.HealthFilters, needsReauth, abnormal, low, expiring) {
				continue
			}
		}
		if kw != "" {
			planLabel := ""
			if a.Quota != nil {
				planLabel = a.Quota.PlanLabel
			}
			hay := strings.ToLower(strings.Join([]string{a.Nickname, a.Email, a.UID, a.EnterpriseName, planLabel, a.Notes, strings.Join(a.Tags, " ")}, " "))
			if !strings.Contains(hay, kw) {
				continue
			}
		}
		out = append(out, a)
	}
	pinID := ""
	if f.currentFirst() {
		pinID = activeID
	}
	return sortFilteredRecords(
		out, f.SortBy, pinID,
		func(a WorkBuddyAccountRecord) string { return a.ID },
		func(a WorkBuddyAccountRecord) int { return a.Priority },
		wbQuotaScore,
		wbEarliestExpiry,
		func(a WorkBuddyAccountRecord) int64 { return maxInt64(a.LastSwitchedAt, a.LastUsedAt) },
	)
}

func formatTraeVariantTrayLabel(variant string) string {
	switch variant {
	case TraeVariantCN:
		return "CN"
	case TraeVariantSoloCN:
		return "SOLO CN"
	case TraeVariantSolo:
		return "SOLO"
	default:
		return "Global"
	}
}

func formatQoderChannelTrayLabel(channel string) string {
	if channel == QoderChannelCN {
		return "国内版"
	}
	return "国际版"
}

func filterAndSortTraeAccounts(list []TraeAccountRecord, f trayTabFilterState, activeID string) []TraeAccountRecord {
	kw := strings.ToLower(strings.TrimSpace(f.SearchQuery))
	out := make([]TraeAccountRecord, 0, len(list))
	for _, a := range list {
		if !matchFilterGroups(a.GroupID, f.GroupFilters) || !matchFilterTags(a.Tags, f.TagFilters) {
			continue
		}
		rawTier := a.PlanType
		if a.Quota != nil && a.Quota.PlanLabel != "" {
			rawTier = a.Quota.PlanLabel
		}
		if rawTier == "" {
			rawTier = "FREE"
		}
		if !matchFilterTiers(normalizeAccountTier(rawTier), f.TierFilters) {
			continue
		}
		if len(f.HealthFilters) > 0 {
			needsReauth := a.RequiresReauth
			abnormal := needsReauth || strings.TrimSpace(a.QuotaError) != ""
			score := traeQuotaScore(a)
			low := (a.Quota != nil && a.Quota.UsageExhausted) || (score >= 0 && score <= 20)
			if !matchHealthFlags(f.HealthFilters, needsReauth, abnormal, low, false) {
				continue
			}
		}
		if kw != "" {
			planLabel := ""
			if a.Quota != nil {
				planLabel = a.Quota.PlanLabel
			}
			hay := strings.ToLower(strings.Join([]string{a.Nickname, a.Email, a.UserID, a.Variant, planLabel, a.PlanType, a.Notes, strings.Join(a.Tags, " ")}, " "))
			if !strings.Contains(hay, kw) {
				continue
			}
		}
		out = append(out, a)
	}
	pinID := ""
	if f.currentFirst() {
		pinID = activeID
	}
	return sortFilteredRecords(
		out, f.SortBy, pinID,
		func(a TraeAccountRecord) string { return a.ID },
		func(a TraeAccountRecord) int { return a.Priority },
		traeQuotaScore,
		func(a TraeAccountRecord) int64 {
			if a.Quota != nil && a.Quota.ResetAt > 0 {
				return a.Quota.ResetAt
			}
			if a.Quota != nil && a.Quota.NextBillingAt > 0 {
				return a.Quota.NextBillingAt
			}
			if a.PlanResetAt > 0 {
				return a.PlanResetAt
			}
			return math.MaxInt64
		},
		func(a TraeAccountRecord) int64 { return maxInt64(a.LastSwitchedAt, a.LastUsedAt) },
	)
}

func traeQuotaScore(a TraeAccountRecord) float64 {
	if a.Quota == nil {
		return -1
	}
	if a.Quota.CreditsUnlimited {
		return 100
	}
	if a.Quota.HasUsage {
		return float64(a.Quota.RemainingPercent)
	}
	return -1
}

func filterAndSortQoderAccounts(list []QoderAccountRecord, f trayTabFilterState, activeID string) []QoderAccountRecord {
	kw := strings.ToLower(strings.TrimSpace(f.SearchQuery))
	out := make([]QoderAccountRecord, 0, len(list))
	for _, a := range list {
		if !matchFilterGroups(a.GroupID, f.GroupFilters) || !matchFilterTags(a.Tags, f.TagFilters) {
			continue
		}
		rawTier := a.PlanType
		if a.Quota != nil && a.Quota.PlanTag != "" {
			rawTier = a.Quota.PlanTag
		}
		if rawTier == "" {
			rawTier = "FREE"
		}
		if !matchFilterTiers(normalizeAccountTier(rawTier), f.TierFilters) {
			continue
		}
		if len(f.HealthFilters) > 0 {
			needsReauth := a.RequiresReauth
			abnormal := needsReauth || strings.TrimSpace(a.QuotaError) != ""
			score := qoderQuotaScore(a)
			low := score >= 0 && score <= 20
			if !matchHealthFlags(f.HealthFilters, needsReauth, abnormal, low, false) {
				continue
			}
		}
		if kw != "" {
			planTag := ""
			if a.Quota != nil {
				planTag = a.Quota.PlanTag
			}
			hay := strings.ToLower(strings.Join([]string{a.DisplayName, a.Email, a.UserID, a.Channel, planTag, a.PlanType, a.Notes, strings.Join(a.Tags, " ")}, " "))
			if !strings.Contains(hay, kw) {
				continue
			}
		}
		out = append(out, a)
	}
	pinID := ""
	if f.currentFirst() {
		pinID = activeID
	}
	return sortFilteredRecords(
		out, f.SortBy, pinID,
		func(a QoderAccountRecord) string { return a.ID },
		func(a QoderAccountRecord) int { return a.Priority },
		qoderQuotaScore,
		func(a QoderAccountRecord) int64 {
			if a.Quota != nil && a.Quota.ExpiresAt > 0 {
				return a.Quota.ExpiresAt
			}
			return math.MaxInt64
		},
		func(a QoderAccountRecord) int64 { return maxInt64(a.LastSwitchedAt, a.LastUsedAt) },
	)
}

func qoderQuotaScore(a QoderAccountRecord) float64 {
	if a.Quota == nil || !a.Quota.HasUsage {
		return -1
	}
	return float64(a.Quota.RemainingPercent)
}

func filterAndSortKiroAccounts(list []KiroAccountRecord, f trayTabFilterState, activeID string) []KiroAccountRecord {
	kw := strings.ToLower(strings.TrimSpace(f.SearchQuery))
	out := make([]KiroAccountRecord, 0, len(list))
	for _, a := range list {
		if !matchFilterGroups(a.GroupID, f.GroupFilters) || !matchFilterTags(a.Tags, f.TagFilters) {
			continue
		}
		rawTier := "FREE"
		if a.Quota != nil {
			rawTier = firstNonEmpty(a.Quota.PlanName, firstNonEmpty(a.Quota.PlanTier, "FREE"))
		}
		if !matchFilterTiers(normalizeAccountTier(rawTier), f.TierFilters) {
			continue
		}
		if len(f.HealthFilters) > 0 {
			needsReauth := a.RequiresReauth || a.IsBanned
			abnormal := needsReauth || strings.TrimSpace(a.QuotaError) != ""
			score := kiroQuotaScore(a)
			low := !a.IsBanned && score >= 0 && score <= 20
			if !matchHealthFlags(f.HealthFilters, needsReauth, abnormal, low, false) {
				continue
			}
		}
		if kw != "" {
			planName := ""
			if a.Quota != nil {
				planName = a.Quota.PlanName
			}
			hay := strings.ToLower(strings.Join([]string{a.Email, a.UserID, a.LoginProvider, a.AuthMethod, planName, a.Notes, strings.Join(a.Tags, " ")}, " "))
			if !strings.Contains(hay, kw) {
				continue
			}
		}
		out = append(out, a)
	}
	pinID := ""
	if f.currentFirst() {
		pinID = activeID
	}
	return sortFilteredRecords(
		out, f.SortBy, pinID,
		func(a KiroAccountRecord) string { return a.ID },
		func(a KiroAccountRecord) int { return a.Priority },
		kiroQuotaScore,
		func(a KiroAccountRecord) int64 {
			if a.Quota != nil && a.Quota.UsageResetAt > 0 {
				return a.Quota.UsageResetAt
			}
			return math.MaxInt64
		},
		func(a KiroAccountRecord) int64 { return maxInt64(a.LastSwitchedAt, a.LastUsedAt) },
	)
}

func kiroQuotaScore(a KiroAccountRecord) float64 {
	if a.IsBanned {
		return -2
	}
	if a.Quota == nil || !a.Quota.HasCredits {
		return -1
	}
	return float64(a.Quota.RemainingPercent)
}

func filterAndSortCursorAccounts(list []CursorAccountRecord, f trayTabFilterState, activeID string) []CursorAccountRecord {
	kw := strings.ToLower(strings.TrimSpace(f.SearchQuery))
	out := make([]CursorAccountRecord, 0, len(list))
	for _, a := range list {
		if !matchFilterGroups(a.GroupID, f.GroupFilters) || !matchFilterTags(a.Tags, f.TagFilters) {
			continue
		}
		rawTier := a.MembershipType
		if a.Quota != nil && a.Quota.PlanBadge != "" {
			rawTier = a.Quota.PlanBadge
		}
		if rawTier == "" {
			rawTier = "FREE"
		}
		if !matchFilterTiers(normalizeAccountTier(rawTier), f.TierFilters) {
			continue
		}
		if len(f.HealthFilters) > 0 {
			needsReauth := a.RequiresReauth || a.IsBanned
			abnormal := needsReauth || strings.TrimSpace(a.QuotaError) != ""
			score := cursorQuotaScore(a)
			low := !a.IsBanned && score >= 0 && score <= 20
			if !matchHealthFlags(f.HealthFilters, needsReauth, abnormal, low, false) {
				continue
			}
		}
		if kw != "" {
			planLabel := ""
			if a.Quota != nil {
				planLabel = a.Quota.PlanLabel
			}
			hay := strings.ToLower(strings.Join([]string{a.Email, a.Name, a.MembershipType, planLabel, a.Notes, strings.Join(a.Tags, " ")}, " "))
			if !strings.Contains(hay, kw) {
				continue
			}
		}
		out = append(out, a)
	}
	pinID := ""
	if f.currentFirst() {
		pinID = activeID
	}
	return sortFilteredRecords(
		out, f.SortBy, pinID,
		func(a CursorAccountRecord) string { return a.ID },
		func(a CursorAccountRecord) int { return a.Priority },
		cursorQuotaScore,
		func(a CursorAccountRecord) int64 {
			if a.Quota != nil && a.Quota.AllowanceResetAt > 0 {
				return a.Quota.AllowanceResetAt
			}
			return math.MaxInt64
		},
		func(a CursorAccountRecord) int64 { return maxInt64(a.LastSwitchedAt, a.LastUsedAt) },
	)
}

func cursorQuotaScore(a CursorAccountRecord) float64 {
	if a.IsBanned {
		return -2
	}
	if a.Quota == nil {
		return -1
	}
	if a.Quota.IsUnlimited {
		return 100
	}
	if a.Quota.HasUsage {
		return float64(a.Quota.RemainingPercent)
	}
	return -1
}
