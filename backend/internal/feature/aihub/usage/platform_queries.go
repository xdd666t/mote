package usage

import (
	"context"
	"sort"
	"strings"
	"time"


	"mote/backend/internal/feature/aihub/model"
)

// GetPlatformUsageEvents 返回多平台「请求事件 / 错误事件」多维过滤分页结果。
func (e *Engine) GetPlatformUsageEvents(q model.PlatformUsageEventsQuery) model.PlatformUsageEventsPage {
	plat := strings.ToLower(strings.TrimSpace(q.Platform))
	acctParam := model.NonEmptyOr(strings.TrimSpace(q.AccountKey), strings.TrimSpace(q.AccountEmail))
	if plat == "" || plat == model.PlatformAntigravity {
		ag := e.GetAntigravityUsageEvents(model.AGUsageEventsQuery{
			ErrorsOnly: q.ErrorsOnly, Query: q.Query, AccountEmail: acctParam, Model: q.Model,
			ModelGroup: q.ModelGroup, Status: q.Status, Offset: q.Offset, Limit: q.Limit, ForceScan: q.ForceScan,
		})
		return model.PlatformUsageEventsPage{
			Platform: model.PlatformAntigravity, Capabilities: model.PlatformUsageCapabilitiesFor(model.PlatformAntigravity),
			UpdatedAtMs: ag.UpdatedAtMs, Total: ag.Total, Offset: ag.Offset, Limit: ag.Limit, HasMore: ag.HasMore,
			Currency: ag.Currency, FxRate: ag.FxRate, PricingMode: ag.PricingMode, AvailableAccounts: ag.AvailableAccounts,
			AvailableModels: ag.AvailableModels, HasUnattributed: ag.HasUnattributed, AnomalyCount: ag.AnomalyCount,
			SyncStatus: "ready", Items: ag.Items,
		}
	}

	nowMs := time.Now().UnixMilli()
	cfg, _, _, _ := e.resolveCurrentAGUsageConfig()
	fxRate := 1.0
	if e != nil {
		fxRate = e.AGPricing.fxRateFor(cfg.DisplayCurrency)
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset := maxInt(0, q.Offset)
	caps := model.PlatformUsageCapabilitiesFor(plat)

	events, _, _ := e.ScanAttributedPlatformEvents(plat, q.ForceScan, cfg.PricingMode)
	var source []model.AGUsageEvent
	if q.ErrorsOnly {
		for _, ev := range events {
			if ev.Status == "error" || strings.TrimSpace(ev.Error) != "" {
				source = append(source, ev)
			}
		}
	} else {
		source = events
	}

	anomalies := map[string]model.AGCacheAnomaly{}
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

	filtered := make([]model.AGUsageEvent, 0, minInt(len(source), 256))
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
	items := make([]model.AGUsageEvent, end-offset)
	copy(items, filtered[offset:end])

	return model.PlatformUsageEventsPage{
		Platform: plat, Capabilities: caps, UpdatedAtMs: nowMs, Total: total, Offset: offset, Limit: limit,
		HasMore: end < total, Currency: cfg.DisplayCurrency, FxRate: fxRate, PricingMode: cfg.PricingMode,
		AvailableAccounts: availAccounts, AvailableModels: availModels, HasUnattributed: hasUnattr,
		AnomalyCount: len(anomalies), SyncStatus: "ready", Items: items,
	}
}

func (e *Engine) GetPlatformUsagePricing(platformID string) model.PlatformPricingState {
	plat := model.NonEmptyOr(strings.ToLower(strings.TrimSpace(platformID)), model.PlatformAntigravity)
	ag := e.GetAntigravityUsagePricing()
	return model.PlatformPricingState{
		Platform: plat, Rates: platformPricingRatesFor(plat, ag.Rates), CheckedAt: ag.CheckedAt,
		Source: ag.Source, Status: ag.Status, Currency: ag.Currency, PricingMode: ag.PricingMode,
		FxRates: ag.FxRates, FxUpdatedAt: ag.FxUpdatedAt, FxSource: ag.FxSource,
	}
}

func (e *Engine) RefreshPlatformUsagePricing(ctx context.Context, platformID string) (model.PlatformPricingState, error) {
	plat := model.NonEmptyOr(strings.ToLower(strings.TrimSpace(platformID)), model.PlatformAntigravity)
	ag, err := e.RefreshAntigravityUsagePricing(ctx)
	return model.PlatformPricingState{
		Platform: plat, Rates: platformPricingRatesFor(plat, ag.Rates), CheckedAt: ag.CheckedAt,
		Source: ag.Source, Status: ag.Status, Currency: ag.Currency, PricingMode: ag.PricingMode,
		FxRates: ag.FxRates, FxUpdatedAt: ag.FxUpdatedAt, FxSource: ag.FxSource,
	}, err
}

// TriggerPlatformUsageScan 手动触发本地重扫或云端账单增量同步（云端受账号级并发与超时保护）。
func (e *Engine) TriggerPlatformUsageScan(ctx context.Context, platformID, accountID string) model.PlatformUsageSummariesResponse {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	if plat == "" || plat == model.PlatformAntigravity {
		res := e.GetPlatformUsageSummaries(model.PlatformAntigravity, true)
		e.BroadcastUsageUpdatedFor(model.PlatformAntigravity)
		return res
	}
	if e != nil {
		switch plat {
		case model.PlatformTrae:
			accs := e.host.ReadStateSnapshot().TraeAccounts
			for _, a := range accs {
				if accountID != "" && a.ID != accountID {
					continue
				}
				_ = e.Trae.SyncAccount(ctx, e, a, true)
			}
		case model.PlatformCursor:
			accs := e.host.ReadStateSnapshot().CursorAccounts
			for _, a := range accs {
				if accountID != "" && a.ID != accountID {
					continue
				}
				_ = e.Cursor.SyncAccount(ctx, e, a, true)
			}
		}
	}
	res := e.GetPlatformUsageSummaries(plat, true)
	e.BroadcastUsageUpdatedFor(plat)
	return res
}

// NotifyUsageWindowTarget 向已打开的独立用量统计窗口广播最新切换的目标平台、账号与标签页。
func computePlatformDashboardMetrics(platformID string, selected []model.AGUsageEvent, win agResolvedWindow, rates []model.AGPricingRate, pricingMode string) (
	totalTokens, inputTok, cacheTok, outputTok, thinkTok int64,
	costSum float64, pricedCount, successCnt, errCnt, recCnt, retryErrCnt int,
	series []model.AGSeriesPoint, heatmap []model.AGHeatmapCell, models []model.AGModelStat,
) {
	if platformID == model.PlatformAntigravity {
		return computeAGDashboardMetrics(selected, win, rates, pricingMode)
	}
	normalized := make([]model.AGUsageEvent, len(selected))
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

func (e *Engine) OnCodexQuotaUpdated(acc model.StoredCodexAccount, prevQuota *model.CodexQuota, prevAnchorAtMs int64) {
	if e == nil || acc.AuthMode == "apikey" || acc.Quota == nil {
		return
	}
	nowMs := time.Now().UnixMilli()
	cfg, _, _, _ := e.resolveCurrentAGUsageConfig()
	events, rates, _ := e.ScanAttributedPlatformEvents(model.PlatformCodex, false, cfg.PricingMode)
	st := e.host.ReadStateSnapshot()
	strat := st.Settings.QuotaRefreshStrategy
	model.NormalizeQuotaRefreshStrategySettings(&strat)
	sup5h, supW := e.host.ReconcileCodexLiveQuota(acc, prevQuota, prevAnchorAtMs, events, rates, cfg.PricingMode, nowMs, strat)
	e.EstimateCodexBucketsWithGuard(acc, events, rates, cfg.PricingMode, nowMs, true, sup5h, supW)
	if e.host.IsLiveQuotaProjectionEnabled() && strat.LocalProjectCodex {
		e.host.RecomputeCodexLiveProjections([]model.StoredCodexAccount{acc}, events, rates, cfg.PricingMode, nowMs)
	}
}

func (e *Engine) OnQoderQuotaUpdated(acc model.StoredQoderAccount) {
	if e == nil || acc.Quota == nil || !acc.Quota.HasUsage {
		return
	}
	nowMs := time.Now().UnixMilli()
	cfg, _, _, _ := e.resolveCurrentAGUsageConfig()
	events, rates, _ := e.ScanAttributedPlatformEvents(model.PlatformQoder, false, cfg.PricingMode)
	key := qoderAccountUsageKey(acc)
	win := resolveResetWindow(acc.Quota.ExpiresAt, platformMonthMs, nowMs, acc.Quota.RemainingPercent >= 100, acc.LastRefreshedAt)
	st := aggregateEventsForAccount(model.PlatformQoder, events, key, win.startMs, nowMs, rates, cfg.PricingMode)
	e.Calibrator.ObserveAndEstimate(genericQuotaBucketInput{
		HistoryID: "qoder::" + model.NormalizeQoderChannel(acc.Channel) + "::" + key,
		BucketKey: "qoder:cycle", PoolKey: "qoder", Period: "monthly", Label: "Qoder · 周期套餐折算",
		RemainingFraction: clampFloat(float64(acc.Quota.RemainingPercent)/100.0, 0, 1),
		ResetTimeMs: acc.Quota.ExpiresAt, WindowMs: platformMonthMs,
		PriorBudgetUsd: qoderPriorBudgetUsd(model.NonEmptyOr(acc.Quota.PlanTag, acc.PlanType)),
	}, st.costSum, st.totalTok, st.reqCount, st.unpricedCnt, nowMs)
}

func (e *Engine) OnWorkBuddyQuotaUpdated(acc model.StoredWorkBuddyAccount) {
	if e == nil || acc.Quota == nil {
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
	cfg, _, _, _ := e.resolveCurrentAGUsageConfig()
	events, rates, _ := e.ScanAttributedPlatformEvents(model.PlatformWorkBuddy, false, cfg.PricingMode)
	key := workBuddyAccountUsageKey(acc)
	win := resolveResetWindow(acc.Quota.NextExpiryAt, platformMonthMs, nowMs, usedCr <= 0, acc.LastRefreshedAt)
	st := aggregateEventsForAccount(model.PlatformWorkBuddy, events, key, win.startMs, nowMs, rates, cfg.PricingMode)
	e.Calibrator.ObserveAndEstimate(genericQuotaBucketInput{
		HistoryID: "workbuddy::" + key + "::cycle", BucketKey: "workbuddy:cycle", PoolKey: "workbuddy", Period: "monthly",
		Label: "WorkBuddy · 积分包折算", RemainingFraction: clampFloat((totCr-usedCr)/totCr, 0, 1),
		ResetTimeMs: acc.Quota.NextExpiryAt, WindowMs: platformMonthMs,
		PriorBudgetUsd: workBuddyPriorBudgetUsd(acc.Quota.PlanBadge),
	}, st.costSum, st.totalTok, st.reqCount, st.unpricedCnt, nowMs)
}

func (e *Engine) OnTraeQuotaUpdated(ctx context.Context, acc model.StoredTraeAccount) {
	if e == nil {
		return
	}
	_ = e.Trae.SyncAccount(ctx, e, acc, false)
	if acc.Quota != nil && acc.Quota.HasUsage && acc.Quota.UsageModel != "usd" {
		nowMs := time.Now().UnixMilli()
		cfg, _, _, _ := e.resolveCurrentAGUsageConfig()
		events, rates, _ := e.ScanAttributedPlatformEvents(model.PlatformTrae, false, cfg.PricingMode)
		key := traeAccountUsageKey(acc)
		resetAt := acc.Quota.ResetAt
		if resetAt == 0 {
			resetAt = acc.Quota.NextBillingAt
		}
		win := resolveResetWindow(resetAt, platformMonthMs, nowMs, acc.Quota.RemainingPercent >= 100, acc.LastRefreshedAt)
		st := aggregateEventsForAccount(model.PlatformTrae, events, key, win.startMs, nowMs, rates, cfg.PricingMode)
		e.Calibrator.ObserveAndEstimate(genericQuotaBucketInput{
			HistoryID: "trae::" + key + "::cycle", BucketKey: "trae:cycle", PoolKey: "trae", Period: "monthly",
			Label: "Trae · 周期配额折算", RemainingFraction: clampFloat(float64(acc.Quota.RemainingPercent)/100.0, 0, 1),
			ResetTimeMs: resetAt, WindowMs: platformMonthMs,
			PriorBudgetUsd: traePriorBudgetUsd(model.NonEmptyOr(acc.Quota.PlanLabel, acc.PlanType)),
		}, st.costSum, st.totalTok, st.reqCount, st.unpricedCnt, nowMs)
	}
}

func (e *Engine) OnCursorQuotaUpdated(ctx context.Context, acc model.StoredCursorAccount) {
	if e == nil {
		return
	}
	_ = e.Cursor.SyncAccount(ctx, e, acc, false)
}

func (e *Engine) OnKiroQuotaUpdated(acc model.StoredKiroAccount) {
	if e == nil || acc.Quota == nil {
		return
	}
	e.KiroLedger.Observe(acc.ID, model.NonEmptyOr(acc.Email, acc.UserID), acc.Quota, time.Now().UnixMilli())
}
