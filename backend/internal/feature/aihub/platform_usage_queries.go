package aihub

import (
	"context"
	"sort"
	"strings"
	"time"

	"mote/backend/internal/core/contract"
)

// GetPlatformUsageEvents 返回多平台「请求事件 / 错误事件」多维过滤分页结果。
func (r *Runtime) GetPlatformUsageEvents(q PlatformUsageEventsQuery) PlatformUsageEventsPage {
	plat := strings.ToLower(strings.TrimSpace(q.Platform))
	acctParam := nonEmptyOr(strings.TrimSpace(q.AccountKey), strings.TrimSpace(q.AccountEmail))
	if plat == "" || plat == PlatformAntigravity {
		ag := r.GetAntigravityUsageEvents(AGUsageEventsQuery{
			ErrorsOnly: q.ErrorsOnly, Query: q.Query, AccountEmail: acctParam, Model: q.Model,
			ModelGroup: q.ModelGroup, Status: q.Status, Offset: q.Offset, Limit: q.Limit, ForceScan: q.ForceScan,
		})
		return PlatformUsageEventsPage{
			Platform: PlatformAntigravity, Capabilities: platformUsageCapabilities(PlatformAntigravity),
			UpdatedAtMs: ag.UpdatedAtMs, Total: ag.Total, Offset: ag.Offset, Limit: ag.Limit, HasMore: ag.HasMore,
			Currency: ag.Currency, FxRate: ag.FxRate, PricingMode: ag.PricingMode, AvailableAccounts: ag.AvailableAccounts,
			AvailableModels: ag.AvailableModels, HasUnattributed: ag.HasUnattributed, AnomalyCount: ag.AnomalyCount,
			SyncStatus: "ready", Items: ag.Items,
		}
	}

	nowMs := time.Now().UnixMilli()
	cfg, _, _, _ := r.resolveCurrentAGUsageConfig()
	fxRate := 1.0
	if r.agUsage != nil {
		fxRate = r.agUsage.pricing.fxRateFor(cfg.DisplayCurrency)
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset := maxInt(0, q.Offset)
	caps := platformUsageCapabilities(plat)

	events, _, _ := r.scanAttributedPlatformEvents(plat, q.ForceScan, cfg.PricingMode)
	var source []AGUsageEvent
	if q.ErrorsOnly {
		for _, ev := range events {
			if ev.Status == "error" || strings.TrimSpace(ev.Error) != "" {
				source = append(source, ev)
			}
		}
	} else {
		source = events
	}

	anomalies := map[string]AGCacheAnomaly{}
	if !q.ErrorsOnly && caps.HasCacheMetrics && caps.Mode == "token_full" {
		anomalies = annotateAGCacheAnomalies(source)
	}

	acctSet := make(map[string]struct{})
	modelSet := make(map[string]struct{})
	hasUnattr := false
	for _, ev := range source {
		ek := normalizePlatformAccountKey(ev.AccountEmail)
		if ek == "" {
			hasUnattr = true
		} else {
			acctSet[ek] = struct{}{}
		}
		if m := strings.TrimSpace(ev.Model); m != "" {
			modelSet[m] = struct{}{}
		}
	}
	availAccounts := make([]string, 0, len(acctSet))
	for a := range acctSet {
		availAccounts = append(availAccounts, a)
	}
	sort.Strings(availAccounts)
	availModels := make([]string, 0, len(modelSet))
	for m := range modelSet {
		availModels = append(availModels, m)
	}
	sort.Strings(availModels)

	acctFilter := normalizePlatformAccountKey(acctParam)
	modelFilter := strings.TrimSpace(q.Model)
	modelGroup := strings.TrimSpace(q.ModelGroup)
	statusFilter := strings.ToLower(strings.TrimSpace(q.Status))
	kw := strings.ToLower(strings.TrimSpace(q.Query))

	filtered := make([]AGUsageEvent, 0, minInt(len(source), 256))
	for _, ev := range source {
		ek := normalizePlatformAccountKey(ev.AccountEmail)
		if acctFilter != "" && acctFilter != "all" {
			if acctFilter == "__unattributed__" {
				if ek != "" {
					continue
				}
			} else if ek != acctFilter {
				continue
			}
		}
		if modelGroup != "" {
			if platformModelIdentity(plat, ev.Model) != modelGroup {
				continue
			}
		} else if modelFilter != "" && modelFilter != "all" && ev.Model != modelFilter {
			continue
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
			hay := strings.ToLower(ev.Model + " " + ev.ID + " " + ev.Error + " " + ek + " " + ev.ProjectName + " " + ev.Kind)
			if !strings.Contains(hay, kw) {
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
	if offset > total {
		offset = total
	}
	end := minInt(offset+limit, total)
	items := make([]AGUsageEvent, end-offset)
	copy(items, filtered[offset:end])

	return PlatformUsageEventsPage{
		Platform: plat, Capabilities: caps, UpdatedAtMs: nowMs, Total: total, Offset: offset, Limit: limit,
		HasMore: end < total, Currency: cfg.DisplayCurrency, FxRate: fxRate, PricingMode: cfg.PricingMode,
		AvailableAccounts: availAccounts, AvailableModels: availModels, HasUnattributed: hasUnattr,
		AnomalyCount: len(anomalies), SyncStatus: "ready", Items: items,
	}
}

func (r *Runtime) GetPlatformUsagePricing(platformID string) PlatformPricingState {
	plat := nonEmptyOr(strings.ToLower(strings.TrimSpace(platformID)), PlatformAntigravity)
	ag := r.GetAntigravityUsagePricing()
	return PlatformPricingState{
		Platform: plat, Rates: platformPricingRatesFor(plat, ag.Rates), CheckedAt: ag.CheckedAt,
		Source: ag.Source, Status: ag.Status, Currency: ag.Currency, PricingMode: ag.PricingMode,
		FxRates: ag.FxRates, FxUpdatedAt: ag.FxUpdatedAt, FxSource: ag.FxSource,
	}
}

func (r *Runtime) RefreshPlatformUsagePricing(ctx context.Context, platformID string) (PlatformPricingState, error) {
	plat := nonEmptyOr(strings.ToLower(strings.TrimSpace(platformID)), PlatformAntigravity)
	ag, err := r.RefreshAntigravityUsagePricing(ctx)
	return PlatformPricingState{
		Platform: plat, Rates: platformPricingRatesFor(plat, ag.Rates), CheckedAt: ag.CheckedAt,
		Source: ag.Source, Status: ag.Status, Currency: ag.Currency, PricingMode: ag.PricingMode,
		FxRates: ag.FxRates, FxUpdatedAt: ag.FxUpdatedAt, FxSource: ag.FxSource,
	}, err
}

// TriggerPlatformUsageScan 手动触发本地重扫或云端账单增量同步（云端受账号级并发与超时保护）。
func (r *Runtime) TriggerPlatformUsageScan(ctx context.Context, platformID, accountID string) PlatformUsageSummariesResponse {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	if plat == "" || plat == PlatformAntigravity {
		res := r.GetPlatformUsageSummaries(PlatformAntigravity, true)
		r.broadcastUsageUpdatedFor(PlatformAntigravity)
		return res
	}
	if r.platformUsage != nil {
		switch plat {
		case PlatformTrae:
			r.mu.RLock()
			accs := append([]storedTraeAccount(nil), r.state.TraeAccounts...)
			r.mu.RUnlock()
			for _, a := range accs {
				if accountID != "" && a.ID != accountID {
					continue
				}
				_ = r.platformUsage.trae.SyncAccount(ctx, r, a, true)
			}
		case PlatformCursor:
			r.mu.RLock()
			accs := append([]storedCursorAccount(nil), r.state.CursorAccounts...)
			r.mu.RUnlock()
			for _, a := range accs {
				if accountID != "" && a.ID != accountID {
					continue
				}
				_ = r.platformUsage.cursor.SyncAccount(ctx, r, a, true)
			}
		}
	}
	res := r.GetPlatformUsageSummaries(plat, true)
	r.broadcastUsageUpdatedFor(plat)
	return res
}

func (r *Runtime) broadcastUsageUpdatedFor(platformID string) {
	if r.onBroadcast != nil {
		r.onBroadcast("aihub.usageUpdated", map[string]any{
			"platform":    platformID,
			"updatedAtMs": time.Now().UnixMilli(),
		})
	}
}

// NotifyUsageWindowTarget 向已打开的独立用量统计窗口广播最新切换的目标平台、账号与标签页。
func (r *Runtime) NotifyUsageWindowTarget(target contract.PlatformUsageWindowTarget) {
	if r.onBroadcast != nil {
		r.onBroadcast("aihub.usageWindowTarget", target)
	}
}

func computePlatformDashboardMetrics(platformID string, selected []AGUsageEvent, win agResolvedWindow, rates []AGPricingRate, pricingMode string) (
	totalTokens, inputTok, cacheTok, outputTok, thinkTok int64,
	costSum float64, pricedCount, successCnt, errCnt, recCnt, retryErrCnt int,
	series []AGSeriesPoint, heatmap []AGHeatmapCell, models []AGModelStat,
) {
	if platformID == PlatformAntigravity {
		return computeAGDashboardMetrics(selected, win, rates, pricingMode)
	}
	normalized := make([]AGUsageEvent, len(selected))
	for i, ev := range selected {
		ev.Model = platformModelIdentity(platformID, ev.Model)
		if ev.CostUsd == nil {
			if c, ok := estimatePlatformEventCost(platformID, ev, rates, pricingMode); ok {
				v := c
				ev.CostUsd = &v
			}
		}
		normalized[i] = ev
	}
	return computeAGDashboardMetrics(normalized, win, rates, pricingMode)
}

func (r *Runtime) onCodexQuotaUpdated(acc storedCodexAccount, prevQuota *CodexQuota, prevAnchorAtMs int64) {
	if r.platformUsage == nil || acc.AuthMode == "apikey" || acc.Quota == nil {
		return
	}
	nowMs := time.Now().UnixMilli()
	cfg, _, _, _ := r.resolveCurrentAGUsageConfig()
	events, rates, _ := r.scanAttributedPlatformEvents(PlatformCodex, false, cfg.PricingMode)
	strat := r.currentRefreshStrategy()
	sup5h, supW := r.liveQuota.ReconcileCodex(acc, prevQuota, prevAnchorAtMs, events, rates, cfg.PricingMode, r.platformUsage.calibrator, nowMs, strat)
	r.estimateCodexBucketsWithGuard(acc, events, rates, cfg.PricingMode, nowMs, true, sup5h, supW)
	if r.isLiveQuotaProjectionEnabled() && strat.LocalProjectCodex {
		r.recomputeCodexLiveProjections([]storedCodexAccount{acc}, events, rates, cfg.PricingMode, nowMs)
	}
}

func (r *Runtime) onQoderQuotaUpdated(acc storedQoderAccount) {
	if r.platformUsage == nil || acc.Quota == nil || !acc.Quota.HasUsage {
		return
	}
	nowMs := time.Now().UnixMilli()
	cfg, _, _, _ := r.resolveCurrentAGUsageConfig()
	events, rates, _ := r.scanAttributedPlatformEvents(PlatformQoder, false, cfg.PricingMode)
	key := qoderAccountUsageKey(acc)
	win := resolveResetWindow(acc.Quota.ExpiresAt, platformMonthMs, nowMs, acc.Quota.RemainingPercent >= 100, acc.LastRefreshedAt)
	st := aggregateEventsForAccount(PlatformQoder, events, key, win.startMs, nowMs, rates, cfg.PricingMode)
	r.platformUsage.calibrator.ObserveAndEstimate(genericQuotaBucketInput{
		HistoryID: "qoder::" + normalizeQoderChannel(acc.Channel) + "::" + key,
		BucketKey: "qoder:cycle", PoolKey: "qoder", Period: "monthly", Label: "Qoder · 周期套餐折算",
		RemainingFraction: clampFloat(float64(acc.Quota.RemainingPercent)/100.0, 0, 1),
		ResetTimeMs: acc.Quota.ExpiresAt, WindowMs: platformMonthMs,
		PriorBudgetUsd: qoderPriorBudgetUsd(nonEmptyOr(acc.Quota.PlanTag, acc.PlanType)),
	}, st.costSum, st.totalTok, st.reqCount, st.unpricedCnt, nowMs)
}

func (r *Runtime) onWorkBuddyQuotaUpdated(acc storedWorkBuddyAccount) {
	if r.platformUsage == nil || acc.Quota == nil {
		return
	}
	var usedCr, totCr float64
	for _, g := range acc.Quota.Groups {
		if !g.Unlimited {
			usedCr += g.Used
			totCr += g.Total
		}
	}
	if totCr <= 0 {
		return
	}
	nowMs := time.Now().UnixMilli()
	cfg, _, _, _ := r.resolveCurrentAGUsageConfig()
	events, rates, _ := r.scanAttributedPlatformEvents(PlatformWorkBuddy, false, cfg.PricingMode)
	key := workBuddyAccountUsageKey(acc)
	win := resolveResetWindow(acc.Quota.NextExpiryAt, platformMonthMs, nowMs, usedCr <= 0, acc.LastRefreshedAt)
	st := aggregateEventsForAccount(PlatformWorkBuddy, events, key, win.startMs, nowMs, rates, cfg.PricingMode)
	r.platformUsage.calibrator.ObserveAndEstimate(genericQuotaBucketInput{
		HistoryID: "workbuddy::" + key + "::cycle", BucketKey: "workbuddy:cycle", PoolKey: "workbuddy", Period: "monthly",
		Label: "WorkBuddy · 积分包折算", RemainingFraction: clampFloat((totCr-usedCr)/totCr, 0, 1),
		ResetTimeMs: acc.Quota.NextExpiryAt, WindowMs: platformMonthMs,
		PriorBudgetUsd: workBuddyPriorBudgetUsd(acc.Quota.PlanBadge),
	}, st.costSum, st.totalTok, st.reqCount, st.unpricedCnt, nowMs)
}

func (r *Runtime) onTraeQuotaUpdated(ctx context.Context, acc storedTraeAccount) {
	if r.platformUsage == nil {
		return
	}
	_ = r.platformUsage.trae.SyncAccount(ctx, r, acc, false)
	if acc.Quota != nil && acc.Quota.HasUsage && acc.Quota.UsageModel != "usd" {
		nowMs := time.Now().UnixMilli()
		cfg, _, _, _ := r.resolveCurrentAGUsageConfig()
		events, rates, _ := r.scanAttributedPlatformEvents(PlatformTrae, false, cfg.PricingMode)
		key := traeAccountUsageKey(acc)
		resetAt := acc.Quota.ResetAt
		if resetAt == 0 {
			resetAt = acc.Quota.NextBillingAt
		}
		win := resolveResetWindow(resetAt, platformMonthMs, nowMs, acc.Quota.RemainingPercent >= 100, acc.LastRefreshedAt)
		st := aggregateEventsForAccount(PlatformTrae, events, key, win.startMs, nowMs, rates, cfg.PricingMode)
		r.platformUsage.calibrator.ObserveAndEstimate(genericQuotaBucketInput{
			HistoryID: "trae::" + key + "::cycle", BucketKey: "trae:cycle", PoolKey: "trae", Period: "monthly",
			Label: "Trae · 周期配额折算", RemainingFraction: clampFloat(float64(acc.Quota.RemainingPercent)/100.0, 0, 1),
			ResetTimeMs: resetAt, WindowMs: platformMonthMs,
			PriorBudgetUsd: traePriorBudgetUsd(nonEmptyOr(acc.Quota.PlanLabel, acc.PlanType)),
		}, st.costSum, st.totalTok, st.reqCount, st.unpricedCnt, nowMs)
	}
}

func (r *Runtime) onCursorQuotaUpdated(ctx context.Context, acc storedCursorAccount) {
	if r.platformUsage == nil {
		return
	}
	_ = r.platformUsage.cursor.SyncAccount(ctx, r, acc, false)
}

func (r *Runtime) onKiroQuotaUpdated(acc storedKiroAccount) {
	if r.platformUsage == nil || acc.Quota == nil {
		return
	}
	r.platformUsage.kiroLedger.Observe(acc.ID, nonEmptyOr(acc.Email, acc.UserID), acc.Quota, time.Now().UnixMilli())
}
