package aihub

import (
	"context"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// platformUsageService 统一管理 Antigravity 之外六大平台的用量扫描、云端账单拉取、时间线归属、校准与 Kiro 积分快照。
type platformUsageService struct {
	timelines  *platformAccountTimelines
	calibrator *platformQuotaCalibrator
	kiroLedger *kiroCreditsLedger
	codex      *codexUsageScanner
	qoder      *qoderUsageScanner
	workbuddy  *workbuddyUsageScanner
	trae       *traeUsageFetcher
	cursor     *cursorUsageFetcher
}

func newPlatformUsageService(pathsDataDir string) *platformUsageService {
	cacheDir := ""
	if strings.TrimSpace(pathsDataDir) != "" {
		cacheDir = filepath.Join(pathsDataDir, "aihub_usage")
	}
	return &platformUsageService{
		timelines:  newPlatformAccountTimelines(cacheDir),
		calibrator: newPlatformQuotaCalibrator(cacheDir),
		kiroLedger: newKiroCreditsLedger(cacheDir),
		codex:      newCodexUsageScanner(cacheDir),
		qoder:      newQoderUsageScanner(cacheDir),
		workbuddy:  newWorkBuddyUsageScanner(cacheDir),
		trae:       newTraeUsageFetcher(cacheDir),
		cursor:     newCursorUsageFetcher(cacheDir),
	}
}

func (r *Runtime) ensurePlatformTimelineBootstrapped(platformID string) {
	if r.platformUsage == nil {
		return
	}
	r.mu.RLock()
	history := append([]SwitchHistoryEntry(nil), r.state.SwitchHistory...)
	activeIDs := make(map[string]string, len(r.state.ActiveAccountIDs))
	for k, v := range r.state.ActiveAccountIDs {
		activeIDs[k] = v
	}
	codexAccs := append([]storedCodexAccount(nil), r.state.CodexAccounts...)
	qoderAccs := append([]storedQoderAccount(nil), r.state.QoderAccounts...)
	wbAccs := append([]storedWorkBuddyAccount(nil), r.state.WorkBuddyAccounts...)
	r.mu.RUnlock()

	switch platformID {
	case PlatformCodex:
		idToKey := make(map[string]string, len(codexAccs))
		activeKey := ""
		for _, a := range codexAccs {
			k := codexAccountUsageKey(a)
			idToKey[a.ID] = k
			if a.ID == activeIDs[PlatformCodex] {
				activeKey = k
			}
		}
		r.platformUsage.timelines.BootstrapScope(PlatformCodex, history, activeKey, len(codexAccs), func(h SwitchHistoryEntry) (string, bool) {
			if !strings.EqualFold(h.Platform, PlatformCodex) {
				return "", false
			}
			if k := idToKey[h.AccountID]; k != "" {
				return k, true
			}
			return h.AccountLabel, strings.TrimSpace(h.AccountLabel) != ""
		})
	case PlatformQoder:
		for _, ch := range allQoderChannels {
			idToKey := make(map[string]string)
			activeKey := ""
			count := 0
			for _, a := range qoderAccs {
				if normalizeQoderChannel(a.Channel) != ch {
					continue
				}
				count++
				k := qoderAccountUsageKey(a)
				idToKey[a.ID] = k
				if a.ID == activeIDs[PlatformQoder] || activeKey == "" {
					activeKey = k
				}
			}
			r.platformUsage.timelines.BootstrapScope(ch, history, activeKey, count, func(h SwitchHistoryEntry) (string, bool) {
				if !strings.EqualFold(h.Platform, PlatformQoder) {
					return "", false
				}
				if k := idToKey[h.AccountID]; k != "" {
					return k, true
				}
				return "", false
			})
		}
	case PlatformWorkBuddy:
		idToKey := make(map[string]string, len(wbAccs))
		activeKey := ""
		for _, a := range wbAccs {
			k := workBuddyAccountUsageKey(a)
			idToKey[a.ID] = k
			if a.ID == activeIDs[PlatformWorkBuddy] {
				activeKey = k
			}
		}
		r.platformUsage.timelines.BootstrapScope(PlatformWorkBuddy, history, activeKey, len(wbAccs), func(h SwitchHistoryEntry) (string, bool) {
			if !strings.EqualFold(h.Platform, PlatformWorkBuddy) {
				return "", false
			}
			if k := idToKey[h.AccountID]; k != "" {
				return k, true
			}
			return h.AccountLabel, strings.TrimSpace(h.AccountLabel) != ""
		})
	}
}

func (r *Runtime) scanAttributedPlatformEvents(platformID string, force bool, pricingMode string) (events []AGUsageEvent, rates []AGPricingRate, foundLocal bool) {
	return r.scanAttributedPlatformEventsCtx(context.Background(), platformID, force, pricingMode)
}

func (r *Runtime) scanAttributedPlatformEventsCtx(ctx context.Context, platformID string, force bool, pricingMode string) (events []AGUsageEvent, rates []AGPricingRate, foundLocal bool) {
	agRates := defaultAGPricingRates()
	if r.agUsage != nil {
		agRates = r.agUsage.pricing.ratesCopy()
	}
	rates = platformPricingRatesFor(platformID, agRates)
	if r.platformUsage == nil {
		return nil, rates, false
	}

	var raw []AGUsageEvent
	switch platformID {
	case PlatformCodex:
		r.ensurePlatformTimelineBootstrapped(PlatformCodex)
		r.mu.RLock()
		wslEnabled := r.state.Settings.CodexSyncWSL
		wslDir := strings.TrimSpace(r.state.Settings.CodexWSLConfigDir)
		r.mu.RUnlock()
		roots := []string{r.codexHomeDir()}
		if wslEnabled && wslDir != "" {
			roots = append(roots, wslDir)
		}
		raw, _ = r.platformUsage.codex.ScanCtx(ctx, roots, force)
		foundLocal = len(raw) > 0
		for i := range raw {
			if raw[i].AccountEmail == "" {
				raw[i].AccountEmail = r.platformUsage.timelines.KeyAt(PlatformCodex, raw[i].TimestampMs)
			}
		}
	case PlatformQoder:
		r.ensurePlatformTimelineBootstrapped(PlatformQoder)
		raw, _ = r.platformUsage.qoder.Scan(r.qoderUsageSources(), force)
		foundLocal = len(raw) > 0
		for i := range raw {
			if raw[i].AccountEmail == "" {
				ch := normalizeQoderChannel(raw[i].Kind)
				raw[i].AccountEmail = r.platformUsage.timelines.KeyAt(ch, raw[i].TimestampMs)
			}
		}
	case PlatformWorkBuddy:
		r.ensurePlatformTimelineBootstrapped(PlatformWorkBuddy)
		jDirs, lDirs := r.workBuddyUsageDirs()
		raw, _, foundLocal = r.platformUsage.workbuddy.Scan(jDirs, lDirs, force)
		for i := range raw {
			if raw[i].AccountEmail == "" {
				raw[i].AccountEmail = r.platformUsage.timelines.KeyAt(PlatformWorkBuddy, raw[i].TimestampMs)
			}
		}
	case PlatformTrae:
		raw = r.platformUsage.trae.CachedEvents()
		foundLocal = len(raw) > 0
	case PlatformCursor:
		raw = r.platformUsage.cursor.CachedEvents()
		foundLocal = len(raw) > 0
	}

	out := make([]AGUsageEvent, len(raw))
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
func (r *Runtime) GetPlatformUsageSummaries(platformID string, forceScan bool) PlatformUsageSummariesResponse {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	if plat == "" || plat == PlatformAntigravity {
		ag := r.GetAntigravityUsageSummaries(forceScan)
		wrapped := make(map[string]PlatformAccountUsageSummary, len(ag.Summaries))
		for id, s := range ag.Summaries {
			wrapped[id] = PlatformAccountUsageSummary{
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
		return PlatformUsageSummariesResponse{
			Platform: PlatformAntigravity, UpdatedAtMs: ag.UpdatedAtMs, Currency: ag.Currency, FxRate: ag.FxRate,
			PricingMode: ag.PricingMode, Capabilities: platformUsageCapabilities(PlatformAntigravity),
			Summaries: wrapped, SmartRefresh: &sr,
		}
	}

	nowMs := time.Now().UnixMilli()
	cfg, _, _, _ := r.resolveCurrentAGUsageConfig()
	fxRate := 1.0
	if r.agUsage != nil {
		fxRate = r.agUsage.pricing.fxRateFor(cfg.DisplayCurrency)
	}
	caps := platformUsageCapabilities(plat)
	events, rates, foundLocal := r.scanAttributedPlatformEvents(plat, forceScan, cfg.PricingMode)

	r.mu.RLock()
	codexAccs := append([]storedCodexAccount(nil), r.state.CodexAccounts...)
	traeAccs := append([]storedTraeAccount(nil), r.state.TraeAccounts...)
	qoderAccs := append([]storedQoderAccount(nil), r.state.QoderAccounts...)
	cursorAccs := append([]storedCursorAccount(nil), r.state.CursorAccounts...)
	wbAccs := append([]storedWorkBuddyAccount(nil), r.state.WorkBuddyAccounts...)
	kiroAccs := append([]storedKiroAccount(nil), r.state.KiroAccounts...)
	r.mu.RUnlock()

	var summaries map[string]PlatformAccountUsageSummary
	switch plat {
	case PlatformCodex:
		summaries = r.buildCodexSummaries(codexAccs, events, rates, cfg.PricingMode, nowMs)
	case PlatformTrae:
		summaries = r.buildTraeSummaries(traeAccs, events, rates, cfg.PricingMode, nowMs)
	case PlatformQoder:
		summaries = r.buildQoderSummaries(qoderAccs, events, rates, cfg.PricingMode, nowMs)
	case PlatformCursor:
		summaries = r.buildCursorSummaries(cursorAccs, events, rates, cfg.PricingMode, nowMs)
	case PlatformWorkBuddy:
		summaries = r.buildWorkBuddySummaries(wbAccs, events, foundLocal, rates, cfg.PricingMode, nowMs)
	case PlatformKiro:
		summaries = r.buildKiroSummaries(kiroAccs, nowMs)
	default:
		summaries = map[string]PlatformAccountUsageSummary{}
	}

	return PlatformUsageSummariesResponse{
		Platform: plat, UpdatedAtMs: nowMs, Currency: cfg.DisplayCurrency, FxRate: fxRate,
		PricingMode: cfg.PricingMode, Capabilities: caps, Summaries: summaries,
	}
}

// GetPlatformUsageDashboard 返回多平台统计浮窗「概览 / 额度与价格」全量聚合快照。
func (r *Runtime) GetPlatformUsageDashboard(q PlatformUsageDashboardQuery) PlatformUsageDashboardResult {
	plat := strings.ToLower(strings.TrimSpace(q.Platform))
	acctParam := nonEmptyOr(strings.TrimSpace(q.AccountKey), strings.TrimSpace(q.AccountEmail))
	if plat == "" || plat == PlatformAntigravity {
		ag := r.GetAntigravityUsageDashboard(AGUsageDashboardQuery{
			Preset: q.Preset, AccountEmail: acctParam, ModelFilter: q.ModelFilter, ForceScan: q.ForceScan,
		})
		sr := ag.SmartRefresh
		return PlatformUsageDashboardResult{
			Platform: PlatformAntigravity, Capabilities: platformUsageCapabilities(PlatformAntigravity),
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
	cfg, _, _, _ := r.resolveCurrentAGUsageConfig()
	fxRate := 1.0
	if r.agUsage != nil {
		fxRate = r.agUsage.pricing.fxRateFor(cfg.DisplayCurrency)
	}
	preset := nonEmptyOr(strings.TrimSpace(q.Preset), "weeklyQuota")
	caps := platformUsageCapabilities(plat)
	sumResp := r.GetPlatformUsageSummaries(plat, q.ForceScan)

	// 汇总账号列表与选中账号
	availSet := make(map[string]struct{})
	var availAccounts []string
	keyToSummary := make(map[string]PlatformAccountUsageSummary)
	activeKey := ""
	r.mu.RLock()
	activeID := r.state.ActiveAccountIDs[plat]
	r.mu.RUnlock()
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
	if plat == PlatformKiro {
		return r.buildKiroDashboard(preset, acctParam, activeKey, availAccounts, keyToSummary, cfg, fxRate, nowMs)
	}

	events, rates, _ := r.scanAttributedPlatformEvents(plat, false, cfg.PricingMode)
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

	scoped := make([]AGUsageEvent, 0, len(events))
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
			status:  nonEmptyOr(targetSummary.WindowStatus, "fallback"),
		}
	} else {
		win = resolveAGDateRange(preset, nowMs, oldestMs, nil)
	}

	modelFilter := strings.TrimSpace(q.ModelFilter)
	selected := make([]AGUsageEvent, 0, len(scoped))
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
	var buckets []AGBucketEstimate
	var creditsUsed, creditsTotal *float64
	if hasTarget {
		buckets = targetSummary.Buckets
		syncStatus = targetSummary.SyncStatus
		syncHint = targetSummary.SyncHint
		creditsUsed = targetSummary.CreditsUsed
		creditsTotal = targetSummary.CreditsTotal
	}
	return PlatformUsageDashboardResult{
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

func (r *Runtime) buildKiroDashboard(
	preset, acctParam, activeKey string,
	availAccounts []string,
	keyToSummary map[string]PlatformAccountUsageSummary,
	cfg AntigravitySmartRefreshSettings,
	fxRate float64,
	nowMs int64,
) PlatformUsageDashboardResult {
	selectedAccount := normalizePlatformAccountKey(acctParam)
	if selectedAccount == "" {
		selectedAccount = nonEmptyOr(activeKey, "all")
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
	ledger := r.platformUsage.kiroLedger.Query(acctID, win.startMs, win.endMs)
	series := make([]AGSeriesPoint, agSeriesBuckets)
	heatmap := make([]AGHeatmapCell, agHeatmapBuckets)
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
	return PlatformUsageDashboardResult{
		Platform: PlatformKiro, Capabilities: platformUsageCapabilities(PlatformKiro), UpdatedAtMs: nowMs, Preset: preset,
		RangeStartMs: win.startMs, RangeEndMs: win.endMs, RangeResetMs: win.resetMs, RangeStatus: win.status,
		ActiveAccountEmail: activeKey, SelectedAccount: selectedAccount, AvailableAccounts: availAccounts,
		TotalRequests: len(ledger), SuccessCount: len(ledger), Currency: cfg.DisplayCurrency, FxRate: fxRate, PricingMode: cfg.PricingMode,
		Series: series, Heatmap: heatmap, Models: []AGModelStat{}, SyncStatus: "ready",
		CreditsUsed: crUsed, CreditsTotal: crTotal, DailyBurnCredits: dailyBurn, EstDaysLeft: estDays, CreditsLedger: ledger,
	}
}
