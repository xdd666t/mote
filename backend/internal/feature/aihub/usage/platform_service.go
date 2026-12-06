package usage

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"mote/backend/internal/feature/aihub/model"
)

func (e *Engine) ensurePlatformTimelineBootstrapped(platformID string) {
	if e == nil {
		return
	}
	st := e.host.ReadStateSnapshot()
	history := st.SwitchHistory
	activeIDs := st.ActiveAccountIDs
	codexAccs := st.CodexAccounts
	qoderAccs := st.QoderAccounts
	wbAccs := st.WorkBuddyAccounts

	switch platformID {
	case model.PlatformCodex:
		idToKey := make(map[string]string, len(codexAccs))
		activeKey := ""
		for _, a := range codexAccs {
			k := codexAccountUsageKey(a)
			idToKey[a.ID] = k
			if a.ID == activeIDs[model.PlatformCodex] {
				activeKey = k
			}
		}
		e.Timelines.BootstrapScope(model.PlatformCodex, history, activeKey, len(codexAccs), func(h model.SwitchHistoryEntry) (string, bool) {
			if !strings.EqualFold(h.Platform, model.PlatformCodex) {
				return "", false
			}
			if k := idToKey[h.AccountID]; k != "" {
				return k, true
			}
			return h.AccountLabel, strings.TrimSpace(h.AccountLabel) != ""
		})
	case model.PlatformQoder:
		for _, ch := range []string{model.QoderChannelCN, model.QoderChannelGlobal} {
			idToKey := make(map[string]string)
			activeKey := ""
			count := 0
			for _, a := range qoderAccs {
				if model.NormalizeQoderChannel(a.Channel) != ch {
					continue
				}
				count++
				k := qoderAccountUsageKey(a)
				idToKey[a.ID] = k
				if a.ID == activeIDs[model.PlatformQoder] || activeKey == "" {
					activeKey = k
				}
			}
			e.Timelines.BootstrapScope(ch, history, activeKey, count, func(h model.SwitchHistoryEntry) (string, bool) {
				if !strings.EqualFold(h.Platform, model.PlatformQoder) {
					return "", false
				}
				if k := idToKey[h.AccountID]; k != "" {
					return k, true
				}
				return "", false
			})
		}
	case model.PlatformWorkBuddy:
		idToKey := make(map[string]string, len(wbAccs))
		activeKey := ""
		for _, a := range wbAccs {
			k := workBuddyAccountUsageKey(a)
			idToKey[a.ID] = k
			if a.ID == activeIDs[model.PlatformWorkBuddy] {
				activeKey = k
			}
		}
		e.Timelines.BootstrapScope(model.PlatformWorkBuddy, history, activeKey, len(wbAccs), func(h model.SwitchHistoryEntry) (string, bool) {
			if !strings.EqualFold(h.Platform, model.PlatformWorkBuddy) {
				return "", false
			}
			if k := idToKey[h.AccountID]; k != "" {
				return k, true
			}
			return h.AccountLabel, strings.TrimSpace(h.AccountLabel) != ""
		})
	}
}

func (e *Engine) ScanAttributedPlatformEvents(platformID string, force bool, pricingMode string) (events []model.AGUsageEvent, rates []model.AGPricingRate, foundLocal bool) {
	return e.ScanAttributedPlatformEventsCtx(context.Background(), platformID, force, pricingMode)
}

func (e *Engine) ScanAttributedPlatformEventsCtx(ctx context.Context, platformID string, force bool, pricingMode string) (events []model.AGUsageEvent, rates []model.AGPricingRate, foundLocal bool) {
	return e.ScanAttributedPlatformEventsIncrementalCtx(ctx, platformID, force, force, pricingMode)
}

func (e *Engine) ScanAttributedPlatformEventsIncrementalCtx(ctx context.Context, platformID string, bypassThrottle, forceReparseAll bool, pricingMode string) (events []model.AGUsageEvent, rates []model.AGPricingRate, foundLocal bool) {
	agRates := defaultAGPricingRates()
	if e != nil {
		agRates = e.AGPricing.ratesCopy()
	}
	rates = platformPricingRatesFor(platformID, agRates)
	if e == nil {
		return nil, rates, false
	}

	var raw []model.AGUsageEvent
	switch platformID {
	case model.PlatformCodex:
		e.ensurePlatformTimelineBootstrapped(model.PlatformCodex)
		st := e.host.ReadStateSnapshot()
		wslEnabled := st.Settings.CodexSyncWSL
		wslDir := strings.TrimSpace(st.Settings.CodexWSLConfigDir)
		roots := []string{e.host.CodexHomeDir()}
		if wslEnabled && wslDir != "" {
			roots = append(roots, wslDir)
		}
		if forceReparseAll {
			raw, _ = e.Codex.ScanCtx(ctx, roots, true)
		} else {
			raw, _ = e.Codex.ScanIncrementalCtx(ctx, roots, bypassThrottle)
		}
		foundLocal = len(raw) > 0
		for i := range raw {
			if raw[i].AccountEmail == "" {
				raw[i].AccountEmail = e.Timelines.KeyAt(model.PlatformCodex, raw[i].TimestampMs)
			}
		}
	case model.PlatformQoder:
		e.ensurePlatformTimelineBootstrapped(model.PlatformQoder)
		raw, _ = e.Qoder.Scan(e.qoderUsageSources(), forceReparseAll)
		foundLocal = len(raw) > 0
		for i := range raw {
			if raw[i].AccountEmail == "" {
				ch := model.NormalizeQoderChannel(raw[i].Kind)
				raw[i].AccountEmail = e.Timelines.KeyAt(ch, raw[i].TimestampMs)
			}
		}
	case model.PlatformWorkBuddy:
		e.ensurePlatformTimelineBootstrapped(model.PlatformWorkBuddy)
		jDirs, lDirs := e.workBuddyUsageDirs()
		raw, _, foundLocal = e.WorkBuddy.Scan(jDirs, lDirs, forceReparseAll)
		for i := range raw {
			if raw[i].AccountEmail == "" {
				raw[i].AccountEmail = e.Timelines.KeyAt(model.PlatformWorkBuddy, raw[i].TimestampMs)
			}
		}
	case model.PlatformTrae:
		raw = e.Trae.CachedEvents()
		foundLocal = len(raw) > 0
	case model.PlatformCursor:
		raw = e.Cursor.CachedEvents()
		foundLocal = len(raw) > 0
	}

	out := make([]model.AGUsageEvent, len(raw))
	for i, ev := range raw {
		ev.AccountEmail = normalizePlatformAccountKey(ev.AccountEmail)
		if ev.CostUsd == nil {
			if c, ok := estimatePlatformEventCost(platformID, ev, rates, pricingMode); ok {
				val := c
				ev.CostUsd = &val
			}
		}
		out[i] = ev
	}
	return out, rates, foundLocal
}

// GetPlatformUsageSummaries 返回指定平台所有账号卡片底部的统一用量摘要。
func (e *Engine) GetPlatformUsageSummaries(platformID string, forceScan bool) model.PlatformUsageSummariesResponse {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	if plat == "" || plat == model.PlatformAntigravity {
		ag := e.GetAntigravityUsageSummaries(forceScan)
		wrapped := make(map[string]model.PlatformAccountUsageSummary, len(ag.Summaries))
		for id, s := range ag.Summaries {
			wrapped[id] = model.PlatformAccountUsageSummary{
				AccountID: s.AccountID, AccountKey: normalizeAGEmail(s.Email), Email: s.Email, Tier: s.Tier,
				WindowStatus: s.WindowStatus, WindowStartMs: s.WindowStartMs, WindowResetMs: s.WindowResetMs,
				RequestCount: s.RequestCount, SuccessCount: s.SuccessCount, ErrorCount: s.ErrorCount,
				TotalTokens: s.TotalTokens, InputTokens: s.InputTokens, CacheReadTokens: s.CacheReadTokens, OutputTokens: s.OutputTokens,
				CacheHitPercent: s.CacheHitPercent, CostUsd: s.CostUsd, CacheSavingsUsd: s.CacheSavingsUsd,
				PredictedWeeklyUsd: s.PredictedWeeklyUsd, RemainingWeeklyUsd: s.RemainingWeeklyUsd, Predicted5hUsd: s.Predicted5hUsd,
				PredictionSource: s.PredictionSource, PredictionConfidence: s.PredictionConfidence, Buckets: s.Buckets,
				MetricMode: "usd_budget", PeriodLabel: "周额", SyncStatus: "ready",
			}
		}
		sr := ag.SmartRefresh
		return model.PlatformUsageSummariesResponse{
			Platform: model.PlatformAntigravity, UpdatedAtMs: ag.UpdatedAtMs, Currency: ag.Currency, FxRate: ag.FxRate,
			PricingMode: ag.PricingMode, Capabilities: model.PlatformUsageCapabilitiesFor(model.PlatformAntigravity),
			Summaries: wrapped, SmartRefresh: &sr,
		}
	}

	nowMs := time.Now().UnixMilli()
	cfg, _, _, _ := e.resolveCurrentAGUsageConfig()
	fxRate := 1.0
	if e != nil {
		fxRate = e.AGPricing.fxRateFor(cfg.DisplayCurrency)
	}
	caps := model.PlatformUsageCapabilitiesFor(plat)
	events, rates, foundLocal := e.ScanAttributedPlatformEvents(plat, forceScan, cfg.PricingMode)

	st := e.host.ReadStateSnapshot()
	codexAccs := st.CodexAccounts
	traeAccs := st.TraeAccounts
	qoderAccs := st.QoderAccounts
	cursorAccs := st.CursorAccounts
	wbAccs := st.WorkBuddyAccounts
	kiroAccs := st.KiroAccounts

	var summaries map[string]model.PlatformAccountUsageSummary
	switch plat {
	case model.PlatformCodex:
		summaries = e.buildCodexSummaries(codexAccs, events, rates, cfg.PricingMode, nowMs)
	case model.PlatformTrae:
		summaries = e.buildTraeSummaries(traeAccs, events, rates, cfg.PricingMode, nowMs)
	case model.PlatformQoder:
		summaries = e.buildQoderSummaries(qoderAccs, events, rates, cfg.PricingMode, nowMs)
	case model.PlatformCursor:
		summaries = e.buildCursorSummaries(cursorAccs, events, rates, cfg.PricingMode, nowMs)
	case model.PlatformWorkBuddy:
		summaries = e.buildWorkBuddySummaries(wbAccs, events, foundLocal, rates, cfg.PricingMode, nowMs)
	case model.PlatformKiro:
		summaries = e.buildKiroSummaries(kiroAccs, nowMs)
	default:
		summaries = map[string]model.PlatformAccountUsageSummary{}
	}

	return model.PlatformUsageSummariesResponse{
		Platform: plat, UpdatedAtMs: nowMs, Currency: cfg.DisplayCurrency, FxRate: fxRate,
		PricingMode: cfg.PricingMode, Capabilities: caps, Summaries: summaries,
	}
}

// GetPlatformUsageDashboard 返回多平台统计浮窗「概览 / 额度与价格」全量聚合快照。
func (e *Engine) GetPlatformUsageDashboard(q model.PlatformUsageDashboardQuery) model.PlatformUsageDashboardResult {
	plat := strings.ToLower(strings.TrimSpace(q.Platform))
	acctParam := model.NonEmptyOr(strings.TrimSpace(q.AccountKey), strings.TrimSpace(q.AccountEmail))
	if plat == "" || plat == model.PlatformAntigravity {
		ag := e.GetAntigravityUsageDashboard(model.AGUsageDashboardQuery{
			Preset: q.Preset, AccountEmail: acctParam, ModelFilter: q.ModelFilter, ForceScan: q.ForceScan,
		})
		sr := ag.SmartRefresh
		return model.PlatformUsageDashboardResult{
			Platform: model.PlatformAntigravity, Capabilities: model.PlatformUsageCapabilitiesFor(model.PlatformAntigravity),
			UpdatedAtMs: ag.UpdatedAtMs, Preset: ag.Preset, RangeStartMs: ag.RangeStartMs, RangeEndMs: ag.RangeEndMs,
			RangeResetMs: ag.RangeResetMs, RangeStatus: ag.RangeStatus, ActiveAccountEmail: ag.ActiveAccountEmail,
			SelectedAccount: ag.SelectedAccount, AvailableAccounts: ag.AvailableAccounts, HasUnattributed: ag.HasUnattributed,
			TotalRequests: ag.TotalRequests, SuccessCount: ag.SuccessCount, ErrorCount: ag.ErrorCount, RecordedCount: ag.RecordedCount,
			RetryErrorCount: ag.RetryErrorCount, TotalTokens: ag.TotalTokens, InputTokens: ag.InputTokens,
			CacheReadTokens: ag.CacheReadTokens, OutputTokens: ag.OutputTokens, ThinkingTokens: ag.ThinkingTokens,
			CacheHitPercent: ag.CacheHitPercent, CostUsd: ag.CostUsd, PricedCount: ag.PricedCount, AvgCostUsd: ag.AvgCostUsd,
			CacheSavingsUsd: ag.CacheSavingsUsd, Currency: ag.Currency, FxRate: ag.FxRate, PricingMode: ag.PricingMode,
			Series: ag.Series, Heatmap: ag.Heatmap, Models: ag.Models, BucketEstimates: ag.BucketEstimates,
			SmartRefresh: &sr, SyncStatus: "ready",
		}
	}

	nowMs := time.Now().UnixMilli()
	cfg, _, _, _ := e.resolveCurrentAGUsageConfig()
	fxRate := 1.0
	if e != nil {
		fxRate = e.AGPricing.fxRateFor(cfg.DisplayCurrency)
	}
	preset := model.NonEmptyOr(strings.TrimSpace(q.Preset), "weeklyQuota")
	caps := model.PlatformUsageCapabilitiesFor(plat)
	sumResp := e.GetPlatformUsageSummaries(plat, q.ForceScan)

	// 汇总账号列表与选中账号
	availSet := make(map[string]struct{})
	var availAccounts []string
	keyToSummary := make(map[string]model.PlatformAccountUsageSummary)
	activeKey := ""
	activeID := e.host.ReadStateSnapshot().ActiveAccountIDs[plat]
	for _, s := range sumResp.Summaries {
		k := normalizePlatformAccountKey(s.AccountKey)
		if k != "" {
			if _, dup := availSet[k]; !dup {
				availSet[k] = struct{}{}
				availAccounts = append(availAccounts, k)
			}
			keyToSummary[k] = s
			if s.AccountID == activeID {
				activeKey = k
			}
		}
	}
	sort.Strings(availAccounts)

	// Kiro 走专属 Credits 快照聚合分支
	if plat == model.PlatformKiro {
		return e.buildKiroDashboard(preset, acctParam, activeKey, availAccounts, keyToSummary, cfg, fxRate, nowMs)
	}

	events, rates, _ := e.ScanAttributedPlatformEvents(plat, false, cfg.PricingMode)
	hasUnattr := false
	for _, ev := range events {
		k := normalizePlatformAccountKey(ev.AccountEmail)
		if k == "" {
			hasUnattr = true
		} else if _, dup := availSet[k]; !dup {
			availSet[k] = struct{}{}
			availAccounts = append(availAccounts, k)
		}
	}

	selectedAccount := normalizePlatformAccountKey(acctParam)
	if selectedAccount == "" {
		if activeKey != "" {
			selectedAccount = activeKey
		} else {
			selectedAccount = "all"
		}
	}
	if selectedAccount != "all" && selectedAccount != "__unattributed__" {
		if _, ok := availSet[selectedAccount]; !ok {
			selectedAccount = "all"
		}
	}

	scoped := make([]model.AGUsageEvent, 0, len(events))
	var oldestMs int64
	for _, ev := range events {
		ek := normalizePlatformAccountKey(ev.AccountEmail)
		if selectedAccount == "__unattributed__" {
			if ek != "" {
				continue
			}
		} else if selectedAccount != "all" && ek != selectedAccount {
			continue
		}
		scoped = append(scoped, ev)
		if ev.TimestampMs > 0 && (oldestMs == 0 || ev.TimestampMs < oldestMs) {
			oldestMs = ev.TimestampMs
		}
	}

	windowKey := selectedAccount
	if windowKey == "all" {
		windowKey = activeKey
	}
	targetSummary, hasTarget := keyToSummary[windowKey]
	var win agResolvedWindow
	if preset == "weeklyQuota" && hasTarget && targetSummary.WindowStartMs > 0 {
		win = agResolvedWindow{
			startMs: targetSummary.WindowStartMs,
			endMs:   nowMs,
			resetMs: targetSummary.WindowResetMs,
			status:  model.NonEmptyOr(targetSummary.WindowStatus, "fallback"),
		}
	} else {
		win = resolveAGDateRange(preset, nowMs, oldestMs, nil)
	}

	modelFilter := strings.TrimSpace(q.ModelFilter)
	selected := make([]model.AGUsageEvent, 0, len(scoped))
	for _, ev := range scoped {
		if ev.TimestampMs <= 0 || ev.TimestampMs < win.startMs || ev.TimestampMs > win.endMs {
			continue
		}
		if modelFilter != "" && platformModelIdentity(plat, ev.Model) != modelFilter {
			continue
		}
		selected = append(selected, ev)
	}

	totalTok, inTok, cacheTok, outTok, thinkTok, costSum, pricedCnt, okCnt, errCnt, recCnt, retryErrCnt, series, heatmap, models :=
		computePlatformDashboardMetrics(plat, selected, win, rates, cfg.PricingMode)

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
		z := 0.0
		costPtr = &z
	}
	savings := math.Round(estimatePlatformCacheSavings(plat, selected, rates, cfg.PricingMode)*100) / 100

	syncStatus, syncHint := "ready", ""
	var buckets []model.AGBucketEstimate
	var creditsUsed, creditsTotal *float64
	if hasTarget {
		buckets = targetSummary.Buckets
		syncStatus = targetSummary.SyncStatus
		syncHint = targetSummary.SyncHint
		creditsUsed = targetSummary.CreditsUsed
		creditsTotal = targetSummary.CreditsTotal
	}
	return model.PlatformUsageDashboardResult{
		Platform: plat, Capabilities: caps, UpdatedAtMs: nowMs, Preset: preset,
		RangeStartMs: win.startMs, RangeEndMs: win.endMs, RangeResetMs: win.resetMs, RangeStatus: win.status,
		ActiveAccountEmail: activeKey, SelectedAccount: selectedAccount, AvailableAccounts: availAccounts, HasUnattributed: hasUnattr,
		TotalRequests: len(selected), SuccessCount: okCnt, ErrorCount: errCnt, RecordedCount: recCnt, RetryErrorCount: retryErrCnt,
		TotalTokens: totalTok, InputTokens: inTok, CacheReadTokens: cacheTok, OutputTokens: outTok, ThinkingTokens: thinkTok,
		CacheHitPercent: hitPct, CostUsd: costPtr, PricedCount: pricedCnt, AvgCostUsd: avgCostPtr, CacheSavingsUsd: savings,
		Currency: cfg.DisplayCurrency, FxRate: fxRate, PricingMode: cfg.PricingMode,
		Series: series, Heatmap: heatmap, Models: models, BucketEstimates: buckets,
		SyncStatus: syncStatus, SyncHint: syncHint, CreditsUsed: creditsUsed, CreditsTotal: creditsTotal,
	}
}

func (e *Engine) buildKiroDashboard(
	preset, acctParam, activeKey string,
	availAccounts []string,
	keyToSummary map[string]model.PlatformAccountUsageSummary,
	cfg model.AntigravitySmartRefreshSettings,
	fxRate float64,
	nowMs int64,
) model.PlatformUsageDashboardResult {
	selectedAccount := normalizePlatformAccountKey(acctParam)
	if selectedAccount == "" {
		selectedAccount = model.NonEmptyOr(activeKey, "all")
	}
	targetSummary, hasTarget := keyToSummary[selectedAccount]
	var win agResolvedWindow
	if preset == "weeklyQuota" && hasTarget && targetSummary.WindowStartMs > 0 {
		win = agResolvedWindow{startMs: targetSummary.WindowStartMs, endMs: nowMs, resetMs: targetSummary.WindowResetMs, status: targetSummary.WindowStatus}
	} else {
		win = resolveAGDateRange(preset, nowMs, 0, nil)
	}
	acctID := "all"
	if hasTarget {
		acctID = targetSummary.AccountID
	}
	ledger := e.KiroLedger.Query(acctID, win.startMs, win.endMs)
	series := make([]model.AGSeriesPoint, agSeriesBuckets)
	heatmap := make([]model.AGHeatmapCell, agHeatmapBuckets)
	spanMs := maxInt64(win.endMs-win.startMs, 60_000)
	heatStep := float64(spanMs) / float64(agHeatmapBuckets)
	for i := 0; i < agHeatmapBuckets; i++ {
		heatmap[i].StartMs = win.startMs + int64(float64(i)*heatStep)
		heatmap[i].EndMs = win.startMs + int64(float64(i+1)*heatStep)
	}
	for _, e := range ledger {
		sIdx := int(clampFloat(math.Floor(float64(e.TimestampMs-win.startMs)/float64(spanMs)*float64(agSeriesBuckets)), 0, agSeriesBuckets-1))
		series[sIdx].Requests++
		series[sIdx].CostUsd += e.DeltaCredits
		hIdx := int(clampFloat(math.Floor(float64(e.TimestampMs-win.startMs)/heatStep), 0, agHeatmapBuckets-1))
		heatmap[hIdx].Requests++
		heatmap[hIdx].CostUsd += e.DeltaCredits
	}
	var crUsed, crTotal, dailyBurn, estDays *float64
	if hasTarget {
		crUsed, crTotal, dailyBurn, estDays = targetSummary.CreditsUsed, targetSummary.CreditsTotal, targetSummary.DailyBurnCredits, targetSummary.EstDaysLeft
	}
	return model.PlatformUsageDashboardResult{
		Platform: model.PlatformKiro, Capabilities: model.PlatformUsageCapabilitiesFor(model.PlatformKiro), UpdatedAtMs: nowMs, Preset: preset,
		RangeStartMs: win.startMs, RangeEndMs: win.endMs, RangeResetMs: win.resetMs, RangeStatus: win.status,
		ActiveAccountEmail: activeKey, SelectedAccount: selectedAccount, AvailableAccounts: availAccounts,
		TotalRequests: len(ledger), SuccessCount: len(ledger), Currency: cfg.DisplayCurrency, FxRate: fxRate, PricingMode: cfg.PricingMode,
		Series: series, Heatmap: heatmap, Models: []model.AGModelStat{}, SyncStatus: "ready",
		CreditsUsed: crUsed, CreditsTotal: crTotal, DailyBurnCredits: dailyBurn, EstDaysLeft: estDays, CreditsLedger: ledger,
	}
}
