package aihub

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// agUsageService 聚合 Antigravity 本地会话增量解析、账号归属、定价汇率与额度预测校准。
type agUsageService struct {
	scanner  *agUsageDBScanner
	timeline *agAccountTimeline
	pricing  *agPricingStore
	tracker  *agQuotaTracker
	smart    *agSmartRefreshController
}

func newAGUsageService(pathsDataDir, homeDir string, isolatedHost bool) *agUsageService {
	cacheDir := ""
	if strings.TrimSpace(pathsDataDir) != "" {
		cacheDir = filepath.Join(pathsDataDir, "aihub_usage")
	}
	return &agUsageService{
		scanner:  newAGUsageDBScanner(homeDir, cacheDir, isolatedHost),
		timeline: newAGAccountTimeline(cacheDir, homeDir, isolatedHost),
		pricing:  newAGPricingStore(cacheDir),
		tracker:  newAGQuotaTracker(cacheDir),
		smart:    newAGSmartRefreshController(),
	}
}

func (r *Runtime) ensureAGUsageBootstrapped() {
	if r.agUsage == nil {
		return
	}
	r.mu.RLock()
	history := append([]SwitchHistoryEntry(nil), r.state.SwitchHistory...)
	activeID := r.state.ActiveAccountIDs[PlatformAntigravity]
	agCount := len(r.state.AntigravityAccounts)
	activeEmail := ""
	for _, a := range r.state.AntigravityAccounts {
		if a.ID == activeID {
			activeEmail = a.Email
			break
		}
	}
	r.mu.RUnlock()
	r.agUsage.timeline.Bootstrap(history, activeEmail, agCount)
}

func (r *Runtime) resolveCurrentAGUsageConfig() (AntigravitySmartRefreshSettings, []storedAntigravityAccount, string, string) {
	r.mu.RLock()
	cfg := r.state.Settings.AntigravitySmartRefresh
	normalizeAntigravitySmartRefreshSettings(&cfg)
	accounts := append([]storedAntigravityAccount(nil), r.state.AntigravityAccounts...)
	activeID := r.state.ActiveAccountIDs[PlatformAntigravity]
	r.mu.RUnlock()

	activeEmail := ""
	for _, a := range accounts {
		if a.ID == activeID {
			activeEmail = normalizeAGEmail(a.Email)
			break
		}
	}
	return cfg, accounts, activeID, activeEmail
}

func (r *Runtime) scanAttributedAGEvents(force bool, pricingMode string) ([]AGUsageEvent, []AGPricingRate, bool) {
	return r.scanAttributedAGEventsCtx(context.Background(), force, pricingMode)
}

func (r *Runtime) scanAttributedAGEventsCtx(ctx context.Context, force bool, pricingMode string) ([]AGUsageEvent, []AGPricingRate, bool) {
	r.ensureAGUsageBootstrapped()
	raw, changed := r.agUsage.scanner.ScanCtx(ctx, force)
	rates := r.agUsage.pricing.ratesCopy()
	out := make([]AGUsageEvent, len(raw))
	for i, ev := range raw {
		if ev.AccountEmail == "" {
			ev.AccountEmail = r.agUsage.timeline.EmailAt(ev.TimestampMs)
		} else {
			ev.AccountEmail = normalizeAGEmail(ev.AccountEmail)
		}
		if c, ok := estimateAGEventCost(ev, rates, pricingMode); ok {
			val := c
			ev.CostUsd = &val
		}
		out[i] = ev
	}
	return out, rates, changed
}

func collectAvailableAGAccounts(accounts []storedAntigravityAccount, timelineEmails []string, events []AGUsageEvent, activeEmail string) ([]string, bool) {
	seen := make(map[string]struct{})
	var out []string
	add := func(raw string) {
		e := normalizeAGEmail(raw)
		if e == "" || strings.HasSuffix(e, "@pending.local") {
			return
		}
		if _, dup := seen[e]; !dup {
			seen[e] = struct{}{}
			out = append(out, e)
		}
	}
	add(activeEmail)
	for _, e := range timelineEmails {
		add(e)
	}
	for _, a := range accounts {
		add(a.Email)
	}
	hasUnattributed := false
	for _, ev := range events {
		if normalizeAGEmail(ev.AccountEmail) == "" {
			hasUnattributed = true
		} else {
			add(ev.AccountEmail)
		}
	}
	return out, hasUnattributed
}

// GetAntigravityUsageSummaries 返回全部 Antigravity 账号卡片底部的「本轮周用量与预测周额度」轻量摘要。
func (r *Runtime) GetAntigravityUsageSummaries(forceScan bool) AGUsageSummariesResponse {
	nowMs := time.Now().UnixMilli()
	cfg, accounts, activeID, activeEmail := r.resolveCurrentAGUsageConfig()
	if r.agUsage == nil {
		return AGUsageSummariesResponse{
			UpdatedAtMs: nowMs,
			Currency:    cfg.DisplayCurrency,
			FxRate:      1.0,
			PricingMode: cfg.PricingMode,
			Summaries:   map[string]AGAccountUsageSummary{},
		}
	}
	events, rates, _ := r.scanAttributedAGEvents(forceScan, cfg.PricingMode)
	summaries := make(map[string]AGAccountUsageSummary, len(accounts))

	for i := range accounts {
		acc := accounts[i]
		email := normalizeAGEmail(acc.Email)
		tier := "FREE"
		if acc.Quota != nil && strings.TrimSpace(acc.Quota.SubscriptionTier) != "" {
			tier = normalizeAGSubscriptionTier(acc.Quota.SubscriptionTier)
		}
		win := resolveAGWeeklyWindow(&acc, nowMs)
		buckets := r.agUsage.tracker.EstimateBuckets(acc, events, rates, cfg.PricingMode, nowMs)
		r.injectLiveBucketEstimates(PlatformAntigravity, acc.ID, resolveAGQuotaAnchorAtMs(acc), buckets)

		var reqCount, okCount, errCount int
		var totalTok, inTok, cacheTok, outTok int64
		var costSum float64
		var matchedEvents []AGUsageEvent
		for _, ev := range events {
			if normalizeAGEmail(ev.AccountEmail) != email {
				continue
			}
			if !win.matchesEvent(ev) {
				continue
			}
			matchedEvents = append(matchedEvents, ev)
			reqCount++
			switch ev.Status {
			case "success":
				okCount++
			case "error":
				errCount++
			}
			inTok += ev.InputTokens
			cacheTok += ev.CacheReadTokens
			outTok += ev.OutputTokens
			totalTok += ev.InputTokens + ev.CacheReadTokens + ev.OutputTokens
			if ev.CostUsd != nil {
				costSum += *ev.CostUsd
			}
		}

		var hitPct *float64
		if totalIn := inTok + cacheTok; totalIn > 0 {
			v := math.Round((float64(cacheTok)/float64(totalIn)*100.0)*10) / 10
			hitPct = &v
		}
		savings := estimateAGCacheSavings(matchedEvents, rates, cfg.PricingMode)

		// 选取主周额度预测（优先 Gemini Weekly，若本轮仅 Claude 有消耗则优先 Claude Weekly）
		predWeekly := agPriorTierBudgetUsd(tier, "weekly")
		remWeekly := predWeekly
		pred5h := agPriorTierBudgetUsd(tier, "5h")
		predSource := "prior"
		predConf := "prior"

		var primaryWeekly, fallbackWeekly, primary5h *AGBucketEstimate
		for j := range buckets {
			b := &buckets[j]
			if b.Period == "weekly" {
				if b.PoolKey == "gemini" {
					primaryWeekly = b
				} else if fallbackWeekly == nil {
					fallbackWeekly = b
				}
			} else if b.Period == "5h" && b.PoolKey == "gemini" {
				primary5h = b
			}
		}
		chosenWeekly := primaryWeekly
		if chosenWeekly == nil || (chosenWeekly.ObservedRequests == 0 && fallbackWeekly != nil && fallbackWeekly.ObservedRequests > 0) {
			if fallbackWeekly != nil {
				chosenWeekly = fallbackWeekly
			}
		}
		if chosenWeekly != nil {
			predWeekly = chosenWeekly.PredictedTotalUsd
			remWeekly = chosenWeekly.RemainingUsd
			predSource = chosenWeekly.Source
			predConf = chosenWeekly.Confidence
		}
		if primary5h != nil {
			pred5h = primary5h.PredictedTotalUsd
		}

		summaries[acc.ID] = AGAccountUsageSummary{
			AccountID:            acc.ID,
			Email:                acc.Email,
			Tier:                 tier,
			WindowStatus:         win.status,
			WindowStartMs:        win.startMs,
			WindowResetMs:        win.resetMs,
			RequestCount:         reqCount,
			SuccessCount:         okCount,
			ErrorCount:           errCount,
			TotalTokens:          totalTok,
			InputTokens:          inTok,
			CacheReadTokens:      cacheTok,
			OutputTokens:         outTok,
			CacheHitPercent:      hitPct,
			CostUsd:              math.Round(costSum*10000) / 10000,
			CacheSavingsUsd:      math.Round(savings*100) / 100,
			PredictedWeeklyUsd:   predWeekly,
			RemainingWeeklyUsd:   remWeekly,
			Predicted5hUsd:       pred5h,
			PredictionSource:     predSource,
			PredictionConfidence: predConf,
			Buckets:              buckets,
		}
	}

	smartStatus := r.agUsage.smart.Status(cfg, activeID, activeEmail, nowMs)
	activeTier := ""
	if activeID != "" {
		if s, ok := summaries[activeID]; ok {
			activeTier = s.Tier
		}
	}
	hydrateSmartRefreshDefaults(&smartStatus, cfg, activeTier, r.agUsage.tracker)
	return AGUsageSummariesResponse{
		UpdatedAtMs:  nowMs,
		Currency:     cfg.DisplayCurrency,
		FxRate:       r.agUsage.pricing.fxRateFor(cfg.DisplayCurrency),
		PricingMode:  cfg.PricingMode,
		Summaries:    summaries,
		SmartRefresh: smartStatus,
	}
}

// GetAntigravityUsageDashboard 返回图二「概览」与「额度与价格」页签聚合数据。
func (r *Runtime) GetAntigravityUsageDashboard(q AGUsageDashboardQuery) AGUsageDashboardResult {
	nowMs := time.Now().UnixMilli()
	cfg, accounts, activeID, activeEmail := r.resolveCurrentAGUsageConfig()
	preset := strings.TrimSpace(q.Preset)
	if preset == "" {
		preset = "weeklyQuota"
	}
	if r.agUsage == nil {
		return AGUsageDashboardResult{UpdatedAtMs: nowMs, Preset: preset, Currency: cfg.DisplayCurrency, FxRate: 1.0, PricingMode: cfg.PricingMode}
	}

	events, rates, _ := r.scanAttributedAGEvents(q.ForceScan, cfg.PricingMode)
	availAccounts, hasUnattr := collectAvailableAGAccounts(accounts, r.agUsage.timeline.Accounts(), events, activeEmail)

	selectedAccount := normalizeAGEmail(q.AccountEmail)
	if selectedAccount == "" {
		if activeEmail != "" {
			selectedAccount = activeEmail
		} else {
			selectedAccount = "all"
		}
	}
	if selectedAccount != "all" && selectedAccount != "__unattributed__" {
		found := false
		for _, e := range availAccounts {
			if e == selectedAccount {
				found = true
				break
			}
		}
		if !found {
			selectedAccount = "all"
		}
	}

	// 按账号过滤
	scoped := make([]AGUsageEvent, 0, len(events))
	var oldestMs int64
	for _, ev := range events {
		evEmail := normalizeAGEmail(ev.AccountEmail)
		if selectedAccount == "__unattributed__" {
			if evEmail != "" {
				continue
			}
		} else if selectedAccount != "all" {
			if evEmail != selectedAccount {
				continue
			}
		}
		scoped = append(scoped, ev)
		if ev.TimestampMs > 0 && (oldestMs == 0 || ev.TimestampMs < oldestMs) {
			oldestMs = ev.TimestampMs
		}
	}

	// 找到目标账号记录用于对齐本轮周限额窗口与预测桶
	var targetAcc *storedAntigravityAccount
	windowEmail := selectedAccount
	if windowEmail == "all" {
		windowEmail = activeEmail
	}
	for i := range accounts {
		if normalizeAGEmail(accounts[i].Email) == windowEmail {
			targetAcc = &accounts[i]
			break
		}
	}

	win := resolveAGDateRange(preset, nowMs, oldestMs, targetAcc)
	modelFilter := strings.TrimSpace(q.ModelFilter)
	selected := make([]AGUsageEvent, 0, len(scoped))
	for _, ev := range scoped {
		if !win.matchesEvent(ev) {
			continue
		}
		if modelFilter != "" && agModelIdentity(ev.Model) != modelFilter {
			continue
		}
		selected = append(selected, ev)
	}

	totalTok, inTok, cacheTok, outTok, thinkTok, costSum, pricedCnt, okCnt, errCnt, recCnt, retryErrCnt, series, heatmap, models :=
		computeAGDashboardMetrics(selected, win, rates, cfg.PricingMode)

	var hitPct *float64
	if totalIn := inTok + cacheTok; totalIn > 0 {
		v := math.Round((float64(cacheTok)/float64(totalIn)*100.0)*10) / 10
		hitPct = &v
	}
	var costPtr, avgCostPtr *float64
	if pricedCnt > 0 {
		c := math.Round(costSum*10000) / 10000
		costPtr = &c
		avg := math.Round((costSum/float64(pricedCnt))*10000) / 10000
		avgCostPtr = &avg
	} else if len(selected) == 0 {
		zero := 0.0
		costPtr = &zero
	}
	savings := math.Round(estimateAGCacheSavings(selected, rates, cfg.PricingMode)*100) / 100

	var bucketEsts []AGBucketEstimate
	if targetAcc != nil {
		bucketEsts = r.agUsage.tracker.EstimateBuckets(*targetAcc, events, rates, cfg.PricingMode, nowMs)
		r.injectLiveBucketEstimates(PlatformAntigravity, targetAcc.ID, resolveAGQuotaAnchorAtMs(*targetAcc), bucketEsts)
	}

	smartStatus := r.agUsage.smart.Status(cfg, activeID, activeEmail, nowMs)
	activeTier := ""
	for _, a := range accounts {
		if a.ID == activeID && a.Quota != nil && strings.TrimSpace(a.Quota.SubscriptionTier) != "" {
			activeTier = normalizeAGSubscriptionTier(a.Quota.SubscriptionTier)
			break
		}
	}
	hydrateSmartRefreshDefaults(&smartStatus, cfg, activeTier, r.agUsage.tracker)
	return AGUsageDashboardResult{
		UpdatedAtMs:        nowMs,
		Preset:             preset,
		RangeStartMs:       win.startMs,
		RangeEndMs:         win.endMs,
		RangeResetMs:       win.resetMs,
		RangeStatus:        win.status,
		ActiveAccountEmail: activeEmail,
		SelectedAccount:    selectedAccount,
		AvailableAccounts:  availAccounts,
		HasUnattributed:    hasUnattr,
		TotalRequests:      len(selected),
		SuccessCount:       okCnt,
		ErrorCount:         errCnt,
		RecordedCount:      recCnt,
		RetryErrorCount:    retryErrCnt,
		TotalTokens:        totalTok,
		InputTokens:        inTok,
		CacheReadTokens:    cacheTok,
		OutputTokens:       outTok,
		ThinkingTokens:     thinkTok,
		CacheHitPercent:    hitPct,
		CostUsd:            costPtr,
		PricedCount:        pricedCnt,
		AvgCostUsd:         avgCostPtr,
		CacheSavingsUsd:    savings,
		Currency:           cfg.DisplayCurrency,
		FxRate:             r.agUsage.pricing.fxRateFor(cfg.DisplayCurrency),
		PricingMode:        cfg.PricingMode,
		Series:             series,
		Heatmap:            heatmap,
		Models:             models,
		BucketEstimates:    bucketEsts,
		SmartRefresh:       smartStatus,
	}
}

// GetAntigravityUsageEvents 返回图三「请求事件 / 错误事件」多维过滤分页结果。
func (r *Runtime) GetAntigravityUsageEvents(q AGUsageEventsQuery) AGUsageEventsPage {
	nowMs := time.Now().UnixMilli()
	cfg, accounts, _, activeEmail := r.resolveCurrentAGUsageConfig()
	limit := q.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}
	if r.agUsage == nil {
		return AGUsageEventsPage{UpdatedAtMs: nowMs, Offset: offset, Limit: limit, Currency: cfg.DisplayCurrency, FxRate: 1.0, PricingMode: cfg.PricingMode, Items: []AGUsageEvent{}}
	}

	events, _, _ := r.scanAttributedAGEvents(q.ForceScan, cfg.PricingMode)
	availAccounts, hasUnattr := collectAvailableAGAccounts(accounts, r.agUsage.timeline.Accounts(), events, activeEmail)

	var source []AGUsageEvent
	if q.ErrorsOnly {
		for _, ev := range events {
			if strings.TrimSpace(ev.Error) != "" {
				source = append(source, ev)
			}
			for idx, reMsg := range agRetryErrorList(ev) {
				cp := ev
				cp.ID = fmt.Sprintf("%s:retry:%d", ev.ID, idx)
				cp.Status = "error"
				cp.Error = reMsg
				source = append(source, cp)
			}
		}
	} else {
		source = events
	}

	anomalies := map[string]AGCacheAnomaly{}
	if !q.ErrorsOnly {
		anomalies = annotateAGCacheAnomalies(source)
	}

	modelSet := make(map[string]struct{})
	for _, ev := range source {
		if m := strings.TrimSpace(ev.Model); m != "" {
			modelSet[m] = struct{}{}
		}
	}
	availModels := make([]string, 0, len(modelSet))
	for m := range modelSet {
		availModels = append(availModels, m)
	}
	sort.Strings(availModels)

	acctFilter := normalizeAGEmail(q.AccountEmail)
	modelFilter := strings.TrimSpace(q.Model)
	modelGroup := strings.TrimSpace(q.ModelGroup)
	statusFilter := strings.ToLower(strings.TrimSpace(q.Status))
	kw := strings.ToLower(strings.TrimSpace(q.Query))

	filtered := make([]AGUsageEvent, 0, minInt(len(source), 256))
	for _, ev := range source {
		evEmail := normalizeAGEmail(ev.AccountEmail)
		if acctFilter != "" && acctFilter != "all" {
			if acctFilter == "__unattributed__" {
				if evEmail != "" {
					continue
				}
			} else if evEmail != acctFilter {
				continue
			}
		}
		if modelGroup != "" {
			if agModelIdentity(ev.Model) != modelGroup {
				continue
			}
		} else if modelFilter != "" && modelFilter != "all" {
			if ev.Model != modelFilter {
				continue
			}
		}
		anom, hasAnom := anomalies[ev.ID]
		if !q.ErrorsOnly && statusFilter != "" && statusFilter != "all" {
			if statusFilter == "cache-drop" {
				if !hasAnom {
					continue
				}
			} else if ev.Status != statusFilter {
				continue
			}
		}
		if kw != "" {
			haystack := strings.ToLower(ev.Model + " " + ev.ID + " " + ev.Error + " " + evEmail + " " + ev.ProjectName + " " + ev.Kind)
			if !strings.Contains(haystack, kw) {
				continue
			}
		}
		if hasAnom {
			cp := anom
			ev.CacheAnomaly = &cp
		}
		filtered = append(filtered, ev)
	}

	total := len(filtered)
	end := offset + limit
	if offset > total {
		offset = total
	}
	if end > total {
		end = total
	}
	items := make([]AGUsageEvent, end-offset)
	copy(items, filtered[offset:end])

	return AGUsageEventsPage{
		UpdatedAtMs:       nowMs,
		Total:             total,
		Offset:            offset,
		Limit:             limit,
		HasMore:           end < total,
		Currency:          cfg.DisplayCurrency,
		FxRate:            r.agUsage.pricing.fxRateFor(cfg.DisplayCurrency),
		PricingMode:       cfg.PricingMode,
		AvailableAccounts: availAccounts,
		AvailableModels:   availModels,
		HasUnattributed:   hasUnattr,
		AnomalyCount:      len(anomalies),
		Items:             items,
	}
}

func (r *Runtime) GetAntigravityUsagePricing() AGPricingState {
	cfg, _, _, _ := r.resolveCurrentAGUsageConfig()
	if r.agUsage == nil {
		return AGPricingState{Currency: cfg.DisplayCurrency, PricingMode: cfg.PricingMode}
	}
	return r.agUsage.pricing.snapshot(cfg.DisplayCurrency, cfg.PricingMode)
}

func (r *Runtime) RefreshAntigravityUsagePricing(ctx context.Context) (AGPricingState, error) {
	cfg, _, _, _ := r.resolveCurrentAGUsageConfig()
	if r.agUsage == nil {
		return AGPricingState{Currency: cfg.DisplayCurrency, PricingMode: cfg.PricingMode}, nil
	}
	err := r.agUsage.pricing.refresh(ctx, r.httpClient, r.isolatedHost)
	return r.agUsage.pricing.snapshot(cfg.DisplayCurrency, cfg.PricingMode), err
}
