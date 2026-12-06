package usage

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"mote/backend/internal/feature/aihub/model"
)

func (e *Engine) ensureAGUsageBootstrapped() {
	if e == nil {
		return
	}
	st := e.host.ReadStateSnapshot()
	history := st.SwitchHistory
	activeID := st.ActiveAccountIDs[model.PlatformAntigravity]
	agCount := len(st.AntigravityAccounts)
	activeEmail := ""
	for _, a := range st.AntigravityAccounts {
		if a.ID == activeID {
			activeEmail = a.Email
			break
		}
	}
	e.AGTimeline.Bootstrap(history, activeEmail, agCount)
}

func (e *Engine) resolveCurrentAGUsageConfig() (model.AntigravitySmartRefreshSettings, []model.StoredAntigravityAccount, string, string) {
	st := e.host.ReadStateSnapshot()
	cfg := st.Settings.AntigravitySmartRefresh
	model.NormalizeAntigravitySmartRefreshSettings(&cfg)
	accounts := st.AntigravityAccounts
	activeID := st.ActiveAccountIDs[model.PlatformAntigravity]

	activeEmail := ""
	for _, a := range accounts {
		if a.ID == activeID {
			activeEmail = normalizeAGEmail(a.Email)
			break
		}
	}
	return cfg, accounts, activeID, activeEmail
}

func (e *Engine) ScanAttributedAGEvents(force bool, pricingMode string) ([]model.AGUsageEvent, []model.AGPricingRate, bool) {
	return e.ScanAttributedAGEventsCtx(context.Background(), force, pricingMode)
}

func (e *Engine) ScanAttributedAGEventsCtx(ctx context.Context, force bool, pricingMode string) ([]model.AGUsageEvent, []model.AGPricingRate, bool) {
	return e.ScanAttributedAGEventsIncrementalCtx(ctx, force, force, pricingMode)
}

func (e *Engine) ScanAttributedAGEventsIncrementalCtx(ctx context.Context, bypassThrottle, forceReparseAll bool, pricingMode string) ([]model.AGUsageEvent, []model.AGPricingRate, bool) {
	e.ensureAGUsageBootstrapped()
	var raw []model.AGUsageEvent
	var changed bool
	if forceReparseAll {
		raw, changed = e.AGScanner.ScanCtx(ctx, true)
	} else {
		raw, changed = e.AGScanner.ScanIncrementalCtx(ctx, bypassThrottle)
	}
	rates := e.AGPricing.ratesCopy()
	out := make([]model.AGUsageEvent, len(raw))
	for i, ev := range raw {
		if ev.AccountEmail == "" {
			ev.AccountEmail = e.AGTimeline.EmailAt(ev.TimestampMs)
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

func collectAvailableAGAccounts(accounts []model.StoredAntigravityAccount, timelineEmails []string, events []model.AGUsageEvent, activeEmail string) ([]string, bool) {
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
func (e *Engine) GetAntigravityUsageSummaries(forceScan bool) model.AGUsageSummariesResponse {
	nowMs := time.Now().UnixMilli()
	cfg, accounts, activeID, activeEmail := e.resolveCurrentAGUsageConfig()
	if e == nil {
		return model.AGUsageSummariesResponse{
			UpdatedAtMs: nowMs,
			Currency:    cfg.DisplayCurrency,
			FxRate:      1.0,
			PricingMode: cfg.PricingMode,
			Summaries:   map[string]model.AGAccountUsageSummary{},
		}
	}
	events, rates, _ := e.ScanAttributedAGEvents(forceScan, cfg.PricingMode)
	summaries := make(map[string]model.AGAccountUsageSummary, len(accounts))

	for i := range accounts {
		acc := accounts[i]
		email := normalizeAGEmail(acc.Email)
		tier := "FREE"
		if acc.Quota != nil && strings.TrimSpace(acc.Quota.SubscriptionTier) != "" {
			tier = normalizeAGSubscriptionTier(acc.Quota.SubscriptionTier)
		}
		win := resolveAGWeeklyWindow(&acc, nowMs)
		buckets := e.AGTracker.EstimateBuckets(acc, events, rates, cfg.PricingMode, nowMs)
		e.host.InjectLiveBucketEstimates(model.PlatformAntigravity, acc.ID, resolveAGQuotaAnchorAtMs(acc), buckets)

		var reqCount, okCount, errCount int
		var totalTok, inTok, cacheTok, outTok int64
		var costSum float64
		var matchedEvents []model.AGUsageEvent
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

		var primaryWeekly, fallbackWeekly, primary5h *model.AGBucketEstimate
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

		summaries[acc.ID] = model.AGAccountUsageSummary{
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

	smartStatus := e.host.GetAGSmartRefreshStatus(cfg, activeID, activeEmail, nowMs)
	activeTier := ""
	if activeID != "" {
		if s, ok := summaries[activeID]; ok {
			activeTier = s.Tier
		}
	}
	hydrateSmartRefreshDefaults(&smartStatus, cfg, activeTier, e.AGTracker)
	return model.AGUsageSummariesResponse{
		UpdatedAtMs:  nowMs,
		Currency:     cfg.DisplayCurrency,
		FxRate:       e.AGPricing.fxRateFor(cfg.DisplayCurrency),
		PricingMode:  cfg.PricingMode,
		Summaries:    summaries,
		SmartRefresh: smartStatus,
	}
}

// GetAntigravityUsageDashboard 返回图二「概览」与「额度与价格」页签聚合数据。
func (e *Engine) GetAntigravityUsageDashboard(q model.AGUsageDashboardQuery) model.AGUsageDashboardResult {
	nowMs := time.Now().UnixMilli()
	cfg, accounts, activeID, activeEmail := e.resolveCurrentAGUsageConfig()
	preset := strings.TrimSpace(q.Preset)
	if preset == "" {
		preset = "weeklyQuota"
	}
	if e == nil {
		return model.AGUsageDashboardResult{UpdatedAtMs: nowMs, Preset: preset, Currency: cfg.DisplayCurrency, FxRate: 1.0, PricingMode: cfg.PricingMode}
	}

	events, rates, _ := e.ScanAttributedAGEvents(q.ForceScan, cfg.PricingMode)
	availAccounts, hasUnattr := collectAvailableAGAccounts(accounts, e.AGTimeline.Accounts(), events, activeEmail)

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
	scoped := make([]model.AGUsageEvent, 0, len(events))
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
	var targetAcc *model.StoredAntigravityAccount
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
	selected := make([]model.AGUsageEvent, 0, len(scoped))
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

	var bucketEsts []model.AGBucketEstimate
	if targetAcc != nil {
		bucketEsts = e.AGTracker.EstimateBuckets(*targetAcc, events, rates, cfg.PricingMode, nowMs)
		e.host.InjectLiveBucketEstimates(model.PlatformAntigravity, targetAcc.ID, resolveAGQuotaAnchorAtMs(*targetAcc), bucketEsts)
	}

	smartStatus := e.host.GetAGSmartRefreshStatus(cfg, activeID, activeEmail, nowMs)
	activeTier := ""
	for _, a := range accounts {
		if a.ID == activeID && a.Quota != nil && strings.TrimSpace(a.Quota.SubscriptionTier) != "" {
			activeTier = normalizeAGSubscriptionTier(a.Quota.SubscriptionTier)
			break
		}
	}
	hydrateSmartRefreshDefaults(&smartStatus, cfg, activeTier, e.AGTracker)
	return model.AGUsageDashboardResult{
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
		FxRate:             e.AGPricing.fxRateFor(cfg.DisplayCurrency),
		PricingMode:        cfg.PricingMode,
		Series:             series,
		Heatmap:            heatmap,
		Models:             models,
		BucketEstimates:    bucketEsts,
		SmartRefresh:       smartStatus,
	}
}

// GetAntigravityUsageEvents 返回图三「请求事件 / 错误事件」多维过滤分页结果。
func (e *Engine) GetAntigravityUsageEvents(q model.AGUsageEventsQuery) model.AGUsageEventsPage {
	nowMs := time.Now().UnixMilli()
	cfg, accounts, _, activeEmail := e.resolveCurrentAGUsageConfig()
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
	if e == nil {
		return model.AGUsageEventsPage{UpdatedAtMs: nowMs, Offset: offset, Limit: limit, Currency: cfg.DisplayCurrency, FxRate: 1.0, PricingMode: cfg.PricingMode, Items: []model.AGUsageEvent{}}
	}

	events, _, _ := e.ScanAttributedAGEvents(q.ForceScan, cfg.PricingMode)
	availAccounts, hasUnattr := collectAvailableAGAccounts(accounts, e.AGTimeline.Accounts(), events, activeEmail)

	var source []model.AGUsageEvent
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

	anomalies := map[string]model.AGCacheAnomaly{}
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

	filtered := make([]model.AGUsageEvent, 0, minInt(len(source), 256))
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
	items := make([]model.AGUsageEvent, end-offset)
	copy(items, filtered[offset:end])

	return model.AGUsageEventsPage{
		UpdatedAtMs:       nowMs,
		Total:             total,
		Offset:            offset,
		Limit:             limit,
		HasMore:           end < total,
		Currency:          cfg.DisplayCurrency,
		FxRate:            e.AGPricing.fxRateFor(cfg.DisplayCurrency),
		PricingMode:       cfg.PricingMode,
		AvailableAccounts: availAccounts,
		AvailableModels:   availModels,
		HasUnattributed:   hasUnattr,
		AnomalyCount:      len(anomalies),
		Items:             items,
	}
}

func (e *Engine) GetAntigravityUsagePricing() model.AGPricingState {
	cfg, _, _, _ := e.resolveCurrentAGUsageConfig()
	if e == nil {
		return model.AGPricingState{Currency: cfg.DisplayCurrency, PricingMode: cfg.PricingMode}
	}
	return e.AGPricing.snapshot(cfg.DisplayCurrency, cfg.PricingMode)
}

func (e *Engine) RefreshAntigravityUsagePricing(ctx context.Context) (model.AGPricingState, error) {
	cfg, _, _, _ := e.resolveCurrentAGUsageConfig()
	if e == nil {
		return model.AGPricingState{Currency: cfg.DisplayCurrency, PricingMode: cfg.PricingMode}, nil
	}
	err := e.AGPricing.refresh(ctx, e.env.HTTPClient, e.env.IsolatedHost)
	return e.AGPricing.snapshot(cfg.DisplayCurrency, cfg.PricingMode), err
}
