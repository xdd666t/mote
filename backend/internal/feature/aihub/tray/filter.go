package tray

import (
	"encoding/json"
	"math"
	"sort"
	"strings"
	"time"

	"mote/backend/internal/feature/aihub/model"
)

// TrayBuildOptions 控制托盘摘要与快捷子菜单构建时的筛选上下文与时间基准。
type TrayBuildOptions struct {
	TabFilters map[string]string
	NowMs      int64
}

type trayConfigPreset struct {
	ID           string `json:"id"`
	CurrentFirst *bool  `json:"currentFirst,omitempty"`
}

type trayTabFilterState struct {
	SortBy         string
	SearchQuery    string
	GroupFilters   []string
	TierFilters    []string
	HealthFilters  []string
	TagFilters     []string
	ActivePresetID string
	Presets        []trayConfigPreset
}

func (f trayTabFilterState) hasActiveFilter() bool {
	return strings.TrimSpace(f.SearchQuery) != "" ||
		len(f.GroupFilters) > 0 ||
		len(f.TierFilters) > 0 ||
		len(f.HealthFilters) > 0 ||
		len(f.TagFilters) > 0
}

func (f trayTabFilterState) currentFirst() bool {
	if f.ActivePresetID != "" {
		for _, p := range f.Presets {
			if p.ID == f.ActivePresetID && p.CurrentFirst != nil {
				return *p.CurrentFirst
			}
		}
	}
	return true
}

func parseTrayTabFilter(scope, raw string) trayTabFilterState {
	out := trayTabFilterState{SortBy: "manual"}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return out
	}
	var doc struct {
		SortBy         string             `json:"sortBy"`
		SearchQuery    string             `json:"searchQuery"`
		GroupFilters   []string           `json:"groupFilters"`
		GroupFilter    string             `json:"groupFilter"`
		TierFilters    []string           `json:"tierFilters"`
		TierFilter     string             `json:"tierFilter"`
		HealthFilters  []string           `json:"healthFilters"`
		HealthFilter   string             `json:"healthFilter"`
		TagFilters     []string           `json:"tagFilters"`
		TagFilter      string             `json:"tagFilter"`
		ActivePresetID string             `json:"activePresetId"`
		Presets        []trayConfigPreset `json:"presets"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return out
	}
	switch doc.SortBy {
	case "manual", "quota_desc", "quota_asc", "reset_asc", "recent":
		out.SortBy = doc.SortBy
	}
	out.SearchQuery = doc.SearchQuery
	out.GroupFilters = normalizeFilterStringList(doc.GroupFilters, doc.GroupFilter)
	out.TierFilters = normalizeFilterStringList(doc.TierFilters, doc.TierFilter)
	out.HealthFilters = normalizeHealthFilterList(scope, doc.HealthFilters, doc.HealthFilter)
	out.TagFilters = normalizeFilterStringList(doc.TagFilters, doc.TagFilter)
	out.ActivePresetID = strings.TrimSpace(doc.ActivePresetID)
	out.Presets = doc.Presets
	return out
}

func normalizeFilterStringList(arr []string, legacy string) []string {
	var raw []string
	if len(arr) > 0 {
		raw = arr
	} else if t := strings.TrimSpace(legacy); t != "" {
		raw = []string{t}
	}
	if len(raw) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		t := strings.TrimSpace(s)
		if t == "" {
			continue
		}
		if _, dup := seen[t]; dup {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	return out
}

func normalizeHealthFilterList(scope string, arr []string, legacy string) []string {
	var candidates []string
	if len(arr) > 0 {
		candidates = arr
	} else if t := strings.TrimSpace(legacy); t != "" && t != "all" {
		candidates = []string{t}
	}
	if len(candidates) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(candidates))
	out := make([]string, 0, len(candidates))
	for _, h := range candidates {
		switch h {
		case "healthy", "low", "abnormal", "reauth":
		case "expiring":
			if scope != "all" && scope != model.PlatformWorkBuddy {
				continue
			}
		default:
			continue
		}
		if _, dup := seen[h]; dup {
			continue
		}
		seen[h] = struct{}{}
		out = append(out, h)
	}
	return out
}

func matchFilterGroups(groupID string, filters []string) bool {
	if len(filters) == 0 {
		return true
	}
	for _, g := range filters {
		if g == "__ungrouped__" {
			if groupID == "" {
				return true
			}
		} else if groupID == g {
			return true
		}
	}
	return false
}

func matchFilterTags(tags []string, filters []string) bool {
	if len(filters) == 0 {
		return true
	}
	if len(tags) == 0 {
		return false
	}
	lowerSet := make(map[string]struct{}, len(tags))
	for _, t := range tags {
		lowerSet[strings.ToLower(t)] = struct{}{}
	}
	for _, tf := range filters {
		if _, ok := lowerSet[strings.ToLower(tf)]; ok {
			return true
		}
	}
	return false
}

func matchFilterTiers(tier string, filters []string) bool {
	if len(filters) == 0 {
		return true
	}
	for _, tf := range filters {
		if tf == tier {
			return true
		}
	}
	return false
}

func matchHealthFlags(filters []string, needsReauth, abnormal, low, expiring bool) bool {
	for _, h := range filters {
		switch h {
		case "reauth":
			if needsReauth {
				return true
			}
		case "abnormal":
			if abnormal {
				return true
			}
		case "low":
			if low {
				return true
			}
		case "expiring":
			if expiring {
				return true
			}
		case "healthy":
			if !abnormal {
				return true
			}
		}
	}
	return false
}

func normalizeAccountTier(raw string) string {
	u := strings.ToUpper(raw)
	if u == "" {
		return "FREE"
	}
	if strings.Contains(u, "API") {
		return "API_KEY"
	}
	if strings.Contains(u, "ULTRA") && strings.Contains(u, "LITE") {
		return "ULTRA_LITE"
	}
	if strings.Contains(u, "ULTRA") || strings.Contains(u, "FLAGSHIP") {
		return "ULTRA"
	}
	if strings.Contains(u, "ENTERPRISE") || strings.Contains(u, "TEAM") {
		return "ENTERPRISE"
	}
	if strings.Contains(u, "PRO") || strings.Contains(u, "PLUS") {
		return "PRO"
	}
	if strings.Contains(u, "TRIAL") {
		return "TRIAL"
	}
	if strings.Contains(u, "FREE") {
		return "FREE"
	}
	return u
}

func accountTierRank(raw string) int {
	switch normalizeAccountTier(raw) {
	case "ULTRA":
		return 5
	case "ENTERPRISE":
		return 4
	case "PRO":
		return 3
	case "TRIAL":
		return 2
	case "API_KEY":
		return 1
	default:
		return 0
	}
}

func resolveEffectiveWindow(rawPct int, resetAt, nowMs int64) (int, bool) {
	return resolveEffectiveWindowWithLive(rawPct, resetAt, nowMs, nil)
}

func resolveEffectiveWindowWithLive(rawPct int, resetAt, nowMs int64, live *model.LiveQuotaWindowMeta) (int, bool) {
	clamped := rawPct
	if clamped < 0 {
		clamped = 0
	} else if clamped > 100 {
		clamped = 100
	}
	if resetAt > 0 && nowMs > 0 && resetAt <= nowMs {
		// 若后端已基于重置点开启新周期虚拟满血锚点并产生本地实时扣减，保留扣减结果而非强行拽回 100%
		if live != nil && live.AnchorFromReset && live.Projected {
			return clamped, true
		}
		if clamped < 100 {
			return 100, true
		}
		return clamped, true
	}
	return clamped, false
}

type effectiveCodexResult struct {
	HasHourly     bool
	HourlyPct     int
	HasWeekly     bool
	WeeklyPct     int
	MinPercentage int
	AnyExpired    bool
}

func getEffectiveCodexQuota(q *model.CodexQuota, nowMs int64) (effectiveCodexResult, bool) {
	if q == nil || (!q.HourlyPresent && !q.WeeklyPresent) {
		return effectiveCodexResult{}, false
	}
	res := effectiveCodexResult{MinPercentage: -1}
	if q.HourlyPresent {
		pct, exp := resolveEffectiveWindowWithLive(q.HourlyPercentage, q.HourlyResetAt, nowMs, q.HourlyLive)
		res.HasHourly = true
		res.HourlyPct = pct
		res.AnyExpired = res.AnyExpired || exp
		res.MinPercentage = pct
	}
	if q.WeeklyPresent {
		pct, exp := resolveEffectiveWindowWithLive(q.WeeklyPercentage, q.WeeklyResetAt, nowMs, q.WeeklyLive)
		res.HasWeekly = true
		res.WeeklyPct = pct
		res.AnyExpired = res.AnyExpired || exp
		if res.MinPercentage < 0 || pct < res.MinPercentage {
			res.MinPercentage = pct
		}
	}
	return res, true
}

type effectiveAGBucket struct {
	Bucket     model.AntigravityQuotaBucket
	Percentage int
	Expired    bool
}

type effectiveAGResult struct {
	Buckets       []effectiveAGBucket
	MinPercentage int
	AnyExpired    bool
}

func getEffectiveAGQuota(buckets []model.AntigravityQuotaBucket, nowMs int64) effectiveAGResult {
	if len(buckets) == 0 {
		return effectiveAGResult{MinPercentage: -1}
	}
	out := make([]effectiveAGBucket, len(buckets))
	minPct := 100
	anyExpired := false
	for i, b := range buckets {
		pct, exp := resolveEffectiveWindowWithLive(b.Percentage, b.ResetAt, nowMs, b.Live)
		out[i] = effectiveAGBucket{Bucket: b, Percentage: pct, Expired: exp}
		if pct < minPct {
			minPct = pct
		}
		if exp {
			anyExpired = true
		}
	}
	return effectiveAGResult{
		Buckets:       out,
		MinPercentage: minPct,
		AnyExpired:    anyExpired,
	}
}

func sortFilteredRecords[T any](
	items []T,
	sortBy string,
	pinFirstID string,
	idFn func(T) string,
	priorityFn func(T) int,
	scoreFn func(T) float64,
	resetFn func(T) int64,
	recentFn func(T) int64,
) []T {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if pinFirstID != "" {
			aPin := idFn(a) == pinFirstID
			bPin := idFn(b) == pinFirstID
			if aPin != bPin {
				return aPin
			}
		}
		switch sortBy {
		case "quota_desc":
			return scoreFn(a) > scoreFn(b)
		case "quota_asc":
			return scoreFn(a) < scoreFn(b)
		case "reset_asc":
			return resetFn(a) < resetFn(b)
		case "recent":
			return recentFn(a) > recentFn(b)
		default:
			return priorityFn(a) < priorityFn(b)
		}
	})
	return items
}

func codexQuotaScore(a model.CodexAccountRecord, nowMs int64) float64 {
	if a.AuthMode == "apikey" {
		return 100
	}
	if eff, ok := getEffectiveCodexQuota(a.Quota, nowMs); ok {
		return float64(eff.MinPercentage)
	}
	return -1
}

func codexEarliestReset(a model.CodexAccountRecord) int64 {
	if a.Quota == nil {
		return math.MaxInt64
	}
	best := int64(math.MaxInt64)
	if a.Quota.HourlyResetAt > 0 && a.Quota.HourlyResetAt < best {
		best = a.Quota.HourlyResetAt
	}
	if a.Quota.WeeklyResetAt > 0 && a.Quota.WeeklyResetAt < best {
		best = a.Quota.WeeklyResetAt
	}
	return best
}

func filterAndSortCodexAccounts(list []model.CodexAccountRecord, f trayTabFilterState, activeID string, nowMs int64) []model.CodexAccountRecord {
	kw := strings.ToLower(strings.TrimSpace(f.SearchQuery))
	out := make([]model.CodexAccountRecord, 0, len(list))
	for _, a := range list {
		if !matchFilterGroups(a.GroupID, f.GroupFilters) || !matchFilterTags(a.Tags, f.TagFilters) {
			continue
		}
		rawTier := a.PlanType
		if a.AuthMode == "apikey" {
			rawTier = "API_KEY"
		} else if rawTier == "" {
			rawTier = "FREE"
		}
		if !matchFilterTiers(normalizeAccountTier(rawTier), f.TierFilters) {
			continue
		}
		if len(f.HealthFilters) > 0 {
			needsReauth := a.RequiresReauth || a.Disabled || a.DeviceRestricted
			abnormal := needsReauth || strings.TrimSpace(a.QuotaError) != ""
			score := codexQuotaScore(a, nowMs)
			low := score >= 0 && score <= 20
			if !matchHealthFlags(f.HealthFilters, needsReauth, abnormal, low, false) {
				continue
			}
		}
		if kw != "" {
			hay := strings.ToLower(strings.Join([]string{a.Email, a.DisplayName, a.AccountName, a.PlanType, a.Notes, strings.Join(a.Tags, " ")}, " "))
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
		func(a model.CodexAccountRecord) string { return a.ID },
		func(a model.CodexAccountRecord) int { return a.Priority },
		func(a model.CodexAccountRecord) float64 { return codexQuotaScore(a, nowMs) },
		codexEarliestReset,
		func(a model.CodexAccountRecord) int64 { return maxInt64(a.LastSwitchedAt, a.LastUsedAt) },
	)
}

func agQuotaScore(a model.AntigravityAccountRecord, nowMs int64) float64 {
	if a.Quota == nil || len(a.Quota.Buckets) == 0 {
		return -1
	}
	return float64(getEffectiveAGQuota(a.Quota.Buckets, nowMs).MinPercentage)
}

func agEarliestReset(a model.AntigravityAccountRecord) int64 {
	if a.Quota == nil {
		return math.MaxInt64
	}
	best := int64(math.MaxInt64)
	for _, b := range a.Quota.Buckets {
		if b.ResetAt > 0 && b.ResetAt < best {
			best = b.ResetAt
		}
	}
	return best
}

func filterAndSortAGAccounts(list []model.AntigravityAccountRecord, f trayTabFilterState, activeID string, nowMs int64) []model.AntigravityAccountRecord {
	kw := strings.ToLower(strings.TrimSpace(f.SearchQuery))
	out := make([]model.AntigravityAccountRecord, 0, len(list))
	for _, a := range list {
		if !matchFilterGroups(a.GroupID, f.GroupFilters) || !matchFilterTags(a.Tags, f.TagFilters) {
			continue
		}
		subTier := "FREE"
		if a.Quota != nil && a.Quota.SubscriptionTier != "" {
			subTier = a.Quota.SubscriptionTier
		}
		if !matchFilterTiers(normalizeAccountTier(subTier), f.TierFilters) {
			continue
		}
		if len(f.HealthFilters) > 0 {
			isForbidden := a.Quota != nil && a.Quota.IsForbidden
			needsReauth := a.RequiresReauth || a.Disabled || isForbidden || a.PendingOAuth
			abnormal := needsReauth ||
				strings.TrimSpace(a.QuotaError) != "" ||
				strings.TrimSpace(a.ErrorReason) != "" ||
				strings.TrimSpace(a.ValidationURL) != "" ||
				a.QuotaErrorCode >= 400
			score := agQuotaScore(a, nowMs)
			low := score >= 0 && score <= 20
			if !matchHealthFlags(f.HealthFilters, needsReauth, abnormal, low, false) {
				continue
			}
		}
		if kw != "" {
			tierStr := ""
			if a.Quota != nil {
				tierStr = a.Quota.SubscriptionTier
			}
			hay := strings.ToLower(strings.Join([]string{a.Email, a.DisplayName, a.ProjectID, tierStr, a.Notes, strings.Join(a.Tags, " ")}, " "))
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
		func(a model.AntigravityAccountRecord) string { return a.ID },
		func(a model.AntigravityAccountRecord) int { return a.Priority },
		func(a model.AntigravityAccountRecord) float64 { return agQuotaScore(a, nowMs) },
		agEarliestReset,
		func(a model.AntigravityAccountRecord) int64 { return maxInt64(a.LastSwitchedAt, a.LastUsedAt) },
	)
}

func resolveTrayNowMs(nowMs int64) int64 {
	if nowMs > 0 {
		return nowMs
	}
	return time.Now().UnixMilli()
}
