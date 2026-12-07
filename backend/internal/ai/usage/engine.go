package usage

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/store"
)

const scanCacheTTL = 15 * time.Second

// HostPort 隔离用量引擎与外层微内核运行时（完全零平台硬编码）。
type HostPort interface {
	Plugin(platformID string) (spi.PlatformPlugin, bool)
	BroadcastUsageUpdated(platformID string)
}

type platformScanCache struct {
	updatedAt  time.Time
	events     []spi.UsageEvent
	syncStatus string
	syncHint   string
}

// Engine 是全平台统一的用量统计分析引擎：汇总、仪表盘、明细下钻、定价、汇率与时间线归因全部委托给 spi.UsageCapable。
type Engine struct {
	repo       *store.Repository
	env        *hostenv.Env
	host       HostPort
	FX         *FXStore
	Timeline   *TimelineStore
	Calibrator *QuotaCalibrator

	cacheMu sync.Mutex
	caches  map[string]*platformScanCache
}

func NewEngine(repo *store.Repository, env *hostenv.Env, host HostPort) *Engine {
	cacheDir := ""
	if env != nil && env.AppPaths.DataDir != "" {
		cacheDir = filepath.Join(env.AppPaths.DataDir, "ai_usage")
	}
	return &Engine{
		repo:       repo,
		env:        env,
		host:       host,
		FX:         NewFXStore(cacheDir),
		Timeline:   NewTimelineStore(cacheDir),
		Calibrator: NewQuotaCalibrator(cacheDir),
		caches:     make(map[string]*platformScanCache),
	}
}

func (e *Engine) resolvePlugin(platformID string) (spi.PlatformPlugin, spi.UsageCapable, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	if e == nil || e.host == nil {
		return nil, nil, errors.New("用量引擎尚未初始化")
	}
	plug, ok := e.host.Plugin(plat)
	if !ok {
		return nil, nil, errors.New("未知的 AI 平台: " + plat)
	}
	uc, ok := plug.(spi.UsageCapable)
	if !ok {
		return nil, nil, errors.New("该平台未提供用量统计能力: " + plat)
	}
	return plug, uc, nil
}

func (e *Engine) scanEvents(ctx context.Context, platformID string, uc spi.UsageCapable, forceScan, forceReparse bool, pricingMode string) (*platformScanCache, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	e.cacheMu.Lock()
	cached := e.caches[plat]
	if !forceScan && !forceReparse && cached != nil && time.Since(cached.updatedAt) < scanCacheTTL {
		e.cacheMu.Unlock()
		return cached, nil
	}
	e.cacheMu.Unlock()

	res, err := uc.ScanOrFetchEvents(ctx, spi.UsageScanReq{
		BypassThrottle:  forceScan,
		ForceReparseAll: forceReparse,
		PricingMode:     pricingMode,
	})
	if err != nil {
		return nil, err
	}
	entry := &platformScanCache{
		updatedAt:  time.Now(),
		events:     res.Events,
		syncStatus: res.SyncStatus,
		syncHint:   res.SyncHint,
	}
	e.cacheMu.Lock()
	e.caches[plat] = entry
	e.cacheMu.Unlock()
	return entry, nil
}

func (e *Engine) effectiveRates(uc spi.UsageCapable) []spi.PricingRate {
	return MergePricingRates(uc.PricingRates(), DefaultStandardLLMRates())
}

// GetSummaries 返回指定平台所有账号的紧凑用量摘要（供卡片底部用量条消费）。
func (e *Engine) GetSummaries(ctx context.Context, platformID string, forceScan bool) (spi.UsageSummariesResponse, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	_, uc, err := e.resolvePlugin(plat)
	if err != nil {
		return spi.UsageSummariesResponse{}, err
	}
	gs := e.repo.GetGlobalSettings(ctx)
	rates := e.effectiveRates(uc)
	scan, err := e.scanEvents(ctx, plat, uc, forceScan, false, gs.PricingMode)
	if err != nil {
		return spi.UsageSummariesResponse{}, err
	}
	accs, _ := e.repo.ListAccounts(ctx, plat)
	nowMs := time.Now().UnixMilli()
	summaries := make(map[string]spi.AccountUsageSummary, len(accs))
	for _, a := range accs {
		s := uc.BuildAccountUsageSummary(ctx, a, scan.events, rates, gs.PricingMode, nowMs)
		if s.AccountID == "" {
			s.AccountID = a.ID
		}
		if s.AccountKey == "" {
			s.AccountKey = uc.UsageAccountKey(a)
		}
		if s.SyncStatus == "" {
			s.SyncStatus = scan.syncStatus
			s.SyncHint = scan.syncHint
		}
		summaries[a.ID] = s
	}
	return spi.UsageSummariesResponse{
		Platform:     plat,
		UpdatedAtMs:  nowMs,
		Currency:     gs.DisplayCurrency,
		FxRate:       e.FX.RateFor(gs.DisplayCurrency),
		PricingMode:  gs.PricingMode,
		Capabilities: uc.UsageCapabilities(),
		Summaries:    summaries,
		SmartRefresh: uc.SmartRefreshTelemetry(),
	}, nil
}

// GetDashboard 构建单平台用量总览仪表盘（趋势、热力图、模型性能、缓存异常、配额桶与积分流水）。
func (e *Engine) GetDashboard(ctx context.Context, q spi.UsageDashboardQuery) (spi.UsageDashboardResult, error) {
	plat := strings.ToLower(strings.TrimSpace(q.Platform))
	plug, uc, err := e.resolvePlugin(plat)
	if err != nil {
		return spi.UsageDashboardResult{}, err
	}
	gs := e.repo.GetGlobalSettings(ctx)
	rates := e.effectiveRates(uc)
	scan, err := e.scanEvents(ctx, plat, uc, q.ForceScan, false, gs.PricingMode)
	if err != nil {
		return spi.UsageDashboardResult{}, err
	}
	accs, _ := e.repo.ListAccounts(ctx, plat)
	activeID := e.repo.GetActiveAccountID(ctx, plat)
	nowMs := time.Now().UnixMilli()

	activeKey := ""
	availSet := make(map[string]struct{})
	var accByKey = make(map[string]spi.StoredAccount)
	for _, a := range accs {
		k := strings.ToLower(strings.TrimSpace(uc.UsageAccountKey(a)))
		if k != "" {
			availSet[k] = struct{}{}
			accByKey[k] = a
		}
		if a.ID == activeID {
			activeKey = k
		}
	}
	hasUnattributed := false
	var oldestMs int64
	for _, ev := range scan.events {
		if ev.TimestampMs > 0 && (oldestMs == 0 || ev.TimestampMs < oldestMs) {
			oldestMs = ev.TimestampMs
		}
		k := strings.ToLower(strings.TrimSpace(ev.AccountEmail))
		if k == "" {
			hasUnattributed = true
		} else {
			availSet[k] = struct{}{}
		}
	}
	availAccounts := make([]string, 0, len(availSet))
	for k := range availSet {
		availAccounts = append(availAccounts, k)
	}
	sort.Strings(availAccounts)

	selectedAcc := strings.ToLower(strings.TrimSpace(q.AccountKey))
	if selectedAcc == "" {
		selectedAcc = "all"
	}
	win := ResolveDateRange(q.Preset, nowMs, oldestMs)
	presetNorm := strings.TrimSpace(q.Preset)
	if presetNorm == "" || presetNorm == "weeklyQuota" {
		cycleKey := selectedAcc
		if cycleKey == "all" {
			cycleKey = activeKey
		}
		resolved := false
		if cc, ok := plug.(spi.UsageCycleCapable); ok {
			if targetAcc, exists := accByKey[cycleKey]; exists {
				if sMs, eMs, rMs, okCycle := cc.ResolveActiveQuotaCycle(ctx, targetAcc, nowMs); okCycle && sMs > 0 && eMs > sMs {
					win.StartMs = sMs
					win.EndMs = eMs
					win.ResetMs = rMs
					win.Status = "active"
					resolved = true
				}
			}
		}
		if !resolved && win.ResetMs == 0 {
			win.Status = "fallback"
		}
	}
	modelFilter := strings.ToLower(strings.TrimSpace(q.ModelFilter))

	selected := make([]spi.UsageEvent, 0, len(scan.events))
	for _, ev := range scan.events {
		if ev.TimestampMs < win.StartMs || ev.TimestampMs > win.EndMs {
			continue
		}
		if selectedAcc != "all" {
			ek := strings.ToLower(strings.TrimSpace(ev.AccountEmail))
			if isUnattributedSentinel(selectedAcc) {
				if ek != "" {
					continue
				}
			} else if ek != selectedAcc {
				continue
			}
		}
		if modelFilter != "" && NormalizeModelID(ev.Model) != modelFilter {
			continue
		}
		selected = append(selected, ev)
	}

	var keyResolver func(spi.UsageEvent) string
	if mr, ok := plug.(spi.PricingModelResolver); ok {
		keyResolver = mr.ResolvePricingModelKey
	}
	metrics := ComputeDashboardMetricsWith(selected, win, rates, gs.PricingMode, keyResolver)
	res := spi.UsageDashboardResult{
		Platform:          plat,
		Capabilities:      uc.UsageCapabilities(),
		UpdatedAtMs:       nowMs,
		Preset:            spi.NonEmptyOr(q.Preset, "weeklyQuota"),
		RangeStartMs:      win.StartMs,
		RangeEndMs:        win.EndMs,
		RangeResetMs:      win.ResetMs,
		RangeStatus:       win.Status,
		ActiveAccountKey:  activeKey,
		SelectedAccount:   selectedAcc,
		AvailableAccounts: availAccounts,
		HasUnattributed:   hasUnattributed,
		TotalRequests:     len(selected),
		SuccessCount:      metrics.SuccessCount,
		ErrorCount:        metrics.ErrorCount,
		RecordedCount:     metrics.RecordedCount,
		RetryErrorCount:   metrics.RetryErrorCount,
		TotalTokens:       metrics.TotalTokens,
		InputTokens:       metrics.InputTokens,
		CacheReadTokens:   metrics.CacheReadTokens,
		OutputTokens:      metrics.OutputTokens,
		ThinkingTokens:    metrics.ThinkingTokens,
		PricedCount:       metrics.PricedCount,
		CacheSavingsUsd:   math.Round(EstimateCacheSavingsWithKey(selected, rates, gs.PricingMode, keyResolver)*10000) / 10000,
		Currency:          gs.DisplayCurrency,
		FxRate:            e.FX.RateFor(gs.DisplayCurrency),
		PricingMode:       gs.PricingMode,
		Series:            metrics.Series,
		Heatmap:           metrics.Heatmap,
		Models:            metrics.Models,
		SmartRefresh:      uc.SmartRefreshTelemetry(),
		SyncStatus:        scan.syncStatus,
		SyncHint:          scan.syncHint,
		CreditsLedger:     uc.CreditsLedger(ctx, selectedAcc),
	}
	if inTotal := metrics.InputTokens + metrics.CacheReadTokens; inTotal > 0 {
		v := math.Round((float64(metrics.CacheReadTokens)/float64(inTotal)*100.0)*10) / 10
		res.CacheHitPercent = &v
	}
	if metrics.PricedCount > 0 {
		c := math.Round(metrics.CostSum*10000) / 10000
		res.CostUsd = &c
		avg := math.Round((metrics.CostSum/float64(metrics.PricedCount))*10000) / 10000
		res.AvgCostUsd = &avg
	}
	// 附加目标账号的配额桶预算估算与积分统计
	targetAccKey := selectedAcc
	if targetAccKey == "all" {
		targetAccKey = activeKey
	}
	if targetAcc, ok := accByKey[targetAccKey]; ok {
		sum := uc.BuildAccountUsageSummary(ctx, targetAcc, scan.events, rates, gs.PricingMode, nowMs)
		res.BucketEstimates = sum.Buckets
		res.CreditsUsed = sum.CreditsUsed
		res.CreditsTotal = sum.CreditsTotal
		res.DailyBurnCredits = sum.DailyBurnCredits
		res.EstDaysLeft = sum.EstDaysLeft
	}
	return res, nil
}

// GetEvents 分页查询带缓存异常标注的请求事件明细。
func (e *Engine) GetEvents(ctx context.Context, q spi.UsageEventsQuery) (spi.UsageEventsPage, error) {
	plat := strings.ToLower(strings.TrimSpace(q.Platform))
	plug, uc, err := e.resolvePlugin(plat)
	if err != nil {
		return spi.UsageEventsPage{}, err
	}
	gs := e.repo.GetGlobalSettings(ctx)
	rates := e.effectiveRates(uc)
	scan, err := e.scanEvents(ctx, plat, uc, q.ForceScan, false, gs.PricingMode)
	if err != nil {
		return spi.UsageEventsPage{}, err
	}
	var anomalies map[string]spi.CacheAnomaly
	if !q.ErrorsOnly {
		anomalies = AnnotateCacheAnomalies(scan.events)
	}

	accSet := make(map[string]struct{})
	modelSet := make(map[string]struct{})
	hasUnattr := false
	for _, ev := range scan.events {
		if k := strings.ToLower(strings.TrimSpace(ev.AccountEmail)); k == "" {
			hasUnattr = true
		} else {
			accSet[k] = struct{}{}
		}
		if m := NormalizeModelID(ev.Model); m != "" {
			modelSet[m] = struct{}{}
		}
	}

	needle := strings.ToLower(strings.TrimSpace(q.Query))
	accFilter := strings.ToLower(strings.TrimSpace(q.AccountKey))
	modelFilter := strings.ToLower(strings.TrimSpace(q.Model))
	modelGroupFilter := strings.ToLower(strings.TrimSpace(q.ModelGroup))
	statusFilter := strings.ToLower(strings.TrimSpace(q.Status))
	mgCapable, _ := plug.(spi.UsageModelGroupCapable)
	var keyResolver func(spi.UsageEvent) string
	if mr, ok := plug.(spi.PricingModelResolver); ok {
		keyResolver = mr.ResolvePricingModelKey
	}

	matchCommonFilters := func(ev spi.UsageEvent) bool {
		if accFilter != "" && accFilter != "all" {
			ek := strings.ToLower(strings.TrimSpace(ev.AccountEmail))
			if isUnattributedSentinel(accFilter) {
				if ek != "" {
					return false
				}
			} else if ek != accFilter {
				return false
			}
		}
		if modelFilter != "" && modelFilter != "all" && NormalizeModelID(ev.Model) != modelFilter {
			return false
		}
		if modelGroupFilter != "" && modelGroupFilter != "all" {
			matched := false
			if mgCapable != nil {
				matched = strings.EqualFold(strings.TrimSpace(mgCapable.ResolveEventModelGroup(ev.Model)), modelGroupFilter)
			}
			if !matched {
				matched = strings.Contains(strings.ToLower(NormalizeModelID(ev.Model)), modelGroupFilter)
			}
			if !matched {
				return false
			}
		}
		if needle != "" {
			hay := strings.ToLower(ev.Model + " " + ev.ProjectName + " " + ev.AccountEmail + " " + ev.Error + " " + ev.ConversationID)
			if !strings.Contains(hay, needle) {
				return false
			}
		}
		return true
	}

	filtered := make([]spi.UsageEvent, 0, len(scan.events))
	for _, ev := range scan.events {
		if !q.ErrorsOnly {
			if an, ok := anomalies[ev.ID]; ok {
				anCopy := an
				ev.CacheAnomaly = &anCopy
			}
		}
		if ev.CostUsd == nil {
			override := ""
			if keyResolver != nil {
				override = keyResolver(ev)
			}
			if c, ok := EstimateEventCostWithKey(ev, override, rates, gs.PricingMode); ok {
				ev.CostUsd = &c
			}
		}
		if q.ErrorsOnly {
			if ev.Status == "error" || strings.TrimSpace(ev.Error) != "" {
				if matchCommonFilters(ev) {
					filtered = append(filtered, ev)
				}
			}
			for _, reEv := range ExpandRetryErrorEvents(ev) {
				if matchCommonFilters(reEv) {
					filtered = append(filtered, reEv)
				}
			}
			continue
		}
		if statusFilter != "" && statusFilter != "all" {
			if statusFilter == "cache-drop" {
				if ev.CacheAnomaly == nil {
					continue
				}
			} else if strings.ToLower(ev.Status) != statusFilter {
				continue
			}
		}
		if !matchCommonFilters(ev) {
			continue
		}
		filtered = append(filtered, ev)
	}
	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].TimestampMs != filtered[j].TimestampMs {
			return filtered[i].TimestampMs > filtered[j].TimestampMs
		}
		return filtered[i].ID > filtered[j].ID
	})

	limit := q.Limit
	if limit <= 0 {
		limit = 50
	} else if limit > 200 {
		limit = 200
	}
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}
	end := offset + limit
	if offset > len(filtered) {
		offset = len(filtered)
	}
	if end > len(filtered) {
		end = len(filtered)
	}

	availAccs := mapKeysSorted(accSet)
	availModels := mapKeysSorted(modelSet)

	return spi.UsageEventsPage{
		Platform:          plat,
		Capabilities:      uc.UsageCapabilities(),
		UpdatedAtMs:       time.Now().UnixMilli(),
		Total:             len(filtered),
		Offset:            offset,
		Limit:             limit,
		HasMore:           end < len(filtered),
		Currency:          gs.DisplayCurrency,
		FxRate:            e.FX.RateFor(gs.DisplayCurrency),
		PricingMode:       gs.PricingMode,
		AvailableAccounts: availAccs,
		AvailableModels:   availModels,
		HasUnattributed:   hasUnattr,
		AnomalyCount:      len(anomalies),
		SyncStatus:        scan.syncStatus,
		SyncHint:          scan.syncHint,
		Items:             filtered[offset:end],
	}, nil
}

func (e *Engine) GetPricing(ctx context.Context, platformID string) (spi.PricingState, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	plug, uc, err := e.resolvePlugin(plat)
	if err != nil {
		return spi.PricingState{}, err
	}
	gs := e.repo.GetGlobalSettings(ctx)
	fxRates, fxUpd, fxSrc := e.FX.Snapshot()
	checkedAt, source, status := standardPricingDate, "plugin+standard", "ok"
	if pr, ok := plug.(spi.PricingRefreshCapable); ok {
		ca, src, st := pr.PricingMeta()
		checkedAt = spi.NonEmptyOr(ca, checkedAt)
		source = spi.NonEmptyOr(src, source)
		status = spi.NonEmptyOr(st, status)
	}
	return spi.PricingState{
		Platform:    plat,
		Rates:       e.effectiveRates(uc),
		CheckedAt:   checkedAt,
		Source:      source,
		Status:      status,
		Currency:    gs.DisplayCurrency,
		PricingMode: gs.PricingMode,
		FxRates:     fxRates,
		FxUpdatedAt: fxUpd,
		FxSource:    fxSrc,
	}, nil
}

func (e *Engine) RefreshPricing(ctx context.Context, platformID string) (spi.PricingState, error) {
	var httpClient *http.Client
	if e.env != nil {
		httpClient = e.env.Client
	}
	if plug, _, err := e.resolvePlugin(platformID); err == nil {
		if pr, ok := plug.(spi.PricingRefreshCapable); ok && (e.env == nil || !e.env.Isolated) {
			_, _ = pr.RefreshPricing(ctx, httpClient)
		}
	}
	if e.env == nil || !e.env.Isolated {
		_ = e.FX.Refresh(ctx, httpClient)
	}
	return e.GetPricing(ctx, platformID)
}

func isUnattributedSentinel(raw string) bool {
	return raw == "unattributed" || raw == "__unattributed__"
}

func (e *Engine) TriggerScan(ctx context.Context, platformID string, forceReparse bool) error {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	_, uc, err := e.resolvePlugin(plat)
	if err != nil {
		return err
	}
	gs := e.repo.GetGlobalSettings(ctx)
	if _, err = e.scanEvents(ctx, plat, uc, true, forceReparse, gs.PricingMode); err != nil {
		return err
	}
	if e.host != nil {
		e.host.BroadcastUsageUpdated(plat)
	}
	return nil
}

func (e *Engine) OnQuotaUpdated(ctx context.Context, platformID string, acc spi.StoredAccount, prevQuota json.RawMessage, prevAnchorMs int64) {
	_, uc, err := e.resolvePlugin(platformID)
	if err != nil {
		return
	}
	uc.OnQuotaUpdated(ctx, acc, prevQuota, prevAnchorMs)
}

func mapKeysSorted(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
