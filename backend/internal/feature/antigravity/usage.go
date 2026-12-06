package antigravity

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/usage"
)

const (
	agFiveHoursMs = 5 * 60 * 60 * 1000
	agSevenDaysMs = 7 * 24 * 60 * 60 * 1000
)

func (p *Plugin) UsageCapabilities() spi.UsageCapabilities {
	return spi.UsageCapabilities{
		Platform: PlatformID, Mode: "token_full", SourceKind: "local", SourceLabel: "Antigravity 会话库 (.db)",
		HasCacheMetrics: true, HasLatencyMetrics: true, HasErrorEvents: true, HasBucketPrediction: true,
		HasPricingTable: true, HasSmartRefresh: true, CanManualSync: true,
		DataSourceHint: "只读快照解析 ~/.gemini/antigravity/conversations/*.db（含 WAL）中的全量 Token、延迟与配额桶推算",
	}
}

func (p *Plugin) PricingRates() []spi.PricingRate {
	custom := []spi.PricingRate{
		{Model: "gemini-4-carbon", Input: 2.0, Cache: 0.1, Output: 10.0, Until: "2026-12-01", NextInput: 4.0, NextCache: 0.2, NextOutput: 20.0, Source: "google-official", VerifiedAt: "2026-11-19"},
		{Model: "gemini-4-neon", Input: 3.0, Cache: 0.15, Output: 15.0, Source: "google-official", VerifiedAt: "2026-11-19"},
		{Model: "gemini-4-hydrogen", Input: 1.5, Cache: 0.075, Output: 7.5, Source: "google-official", VerifiedAt: "2026-11-19"},
		{Model: "claude-opus-5-5", Input: 4.0, Cache: 0.2, Output: 20.0, CacheWrite: 5.0, CacheWriteTTL: "5m", Source: "google-partner", VerifiedAt: "2026-11-19"},
		{Model: "claude-sonnet-5-5", Input: 2.0, Cache: 0.1, Output: 10.0, CacheWrite: 2.5, CacheWriteTTL: "5m", Source: "google-partner", VerifiedAt: "2026-11-19"},
	}
	return usage.MergePricingRates(custom, usage.DefaultStandardLLMRates())
}

func (p *Plugin) UsageAccountKey(acc spi.StoredAccount) string {
	return strings.ToLower(strings.TrimSpace(acc.Identity))
}

func (p *Plugin) ScanOrFetchEvents(ctx context.Context, req spi.UsageScanReq) (spi.UsageScanResult, error) {
	if p.scanner == nil {
		return spi.UsageScanResult{SyncStatus: "ok"}, nil
	}
	events, found := p.scanner.Scan(ctx, req.BypassThrottle, req.ForceReparseAll)
	activeKey := ""
	if p.svc.Store != nil {
		if activeID := p.svc.Store.GetActiveAccountID(ctx); activeID != "" {
			if a, ok, _ := p.svc.Store.GetAccount(ctx, activeID); ok {
				activeKey = p.UsageAccountKey(a)
			}
		}
	}
	for i := range events {
		if events[i].AccountEmail == "" {
			if p.svc.Events != nil {
				events[i].AccountEmail = p.svc.Events.LookupUsageTimeline(PlatformID, events[i].TimestampMs)
			}
			if events[i].AccountEmail == "" {
				events[i].AccountEmail = activeKey
			}
		}
	}
	return spi.UsageScanResult{Events: events, FoundLocal: found, SyncStatus: "ok"}, nil
}

func priorTierBudgetUsd(tier, period string) float64 {
	norm := normalizeSubscriptionTier(tier)
	isWeekly := strings.EqualFold(period, "weekly")
	switch norm {
	case "ULTRA LITE":
		if isWeekly {
			return 600
		}
		return 150
	case "ULTRA":
		if isWeekly {
			return 2400
		}
		return 600
	case "PRO":
		if isWeekly {
			return 120
		}
		return 30
	default:
		if isWeekly {
			return 30
		}
		return 8
	}
}

func bucketPoolKey(group, key string) string {
	c := strings.ToLower(group + " " + key)
	if strings.Contains(c, "claude") || strings.Contains(c, "gpt") || strings.Contains(c, "3p") {
		return "claude"
	}
	if strings.Contains(c, "gemini") || strings.Contains(c, "carbon") {
		return "gemini"
	}
	return ""
}

func eventPoolKey(model string) string {
	l := strings.ToLower(strings.TrimSpace(model))
	if strings.Contains(l, "claude") || strings.Contains(l, "gpt") {
		return "claude"
	}
	if strings.Contains(l, "gemini") || strings.Contains(l, "orchestrator") {
		return "gemini"
	}
	return ""
}

func bucketFraction(b QuotaBucket) float64 {
	if b.RemainingFraction != nil {
		return math.Max(0, math.Min(1, *b.RemainingFraction))
	}
	return float64(hostenv.ClampQuotaInt(b.Percentage)) / 100.0
}

func (p *Plugin) BuildAccountUsageSummary(_ context.Context, acc spi.StoredAccount, events []spi.UsageEvent, rates []spi.PricingRate, pricingMode string, nowMs int64) spi.AccountUsageSummary {
	key := p.UsageAccountKey(acc)
	q := decodeQuota(acc)
	tier := "FREE"
	if q != nil && q.SubscriptionTier != "" {
		tier = q.SubscriptionTier
	}
	sum := spi.AccountUsageSummary{
		AccountID: acc.ID, AccountKey: key, Email: acc.Identity, Tier: tier,
		WindowStatus: "active", WindowStartMs: nowMs - agSevenDaysMs, MetricMode: "usd_budget", SyncStatus: "ok",
	}
	var filtered []spi.UsageEvent
	for _, ev := range events {
		if strings.EqualFold(ev.AccountEmail, key) && ev.TimestampMs >= sum.WindowStartMs {
			filtered = append(filtered, ev)
			sum.RequestCount++
			if ev.Status == "error" {
				sum.ErrorCount++
			} else {
				sum.SuccessCount++
			}
			sum.InputTokens += ev.InputTokens
			sum.CacheReadTokens += ev.CacheReadTokens
			sum.OutputTokens += ev.OutputTokens
			sum.TotalTokens += ev.InputTokens + ev.CacheReadTokens + ev.OutputTokens
			if c, ok := usage.EstimateEventCost(ev, rates, pricingMode); ok {
				sum.CostUsd += c
			}
		}
	}
	sum.CacheSavingsUsd = usage.EstimateCacheSavings(filtered, rates, pricingMode)
	if totIn := sum.InputTokens + sum.CacheReadTokens; totIn > 0 {
		v := math.Round((float64(sum.CacheReadTokens)/float64(totIn)*100.0)*10) / 10
		sum.CacheHitPercent = &v
	}

	if q != nil && p.calibrator != nil {
		for _, b := range q.Buckets {
			pool := bucketPoolKey(b.Group, b.Key)
			if pool == "" {
				continue
			}
			winMs := int64(agFiveHoursMs)
			if b.Period == "weekly" {
				winMs = agSevenDaysMs
			}
			cycStart := nowMs - winMs
			if b.ResetAt > nowMs {
				cycStart = b.ResetAt - winMs
			}
			obsCost, obsTok, obsReqs, unp := p.measurePoolWindow(filtered, pool, cycStart, nowMs, rates, pricingMode)
			est := p.calibrator.EstimateOnly(usage.QuotaBucketInput{
				HistoryID: key + "::" + b.Key, BucketKey: b.Key, PoolKey: pool, Period: b.Period, Label: b.Label,
				RemainingFraction: bucketFraction(b), ResetTimeMs: b.ResetAt, WindowMs: winMs, PriorBudgetUsd: priorTierBudgetUsd(tier, b.Period),
			}, obsCost, obsTok, obsReqs, unp, nowMs)
			est.Live = b.Live
			sum.Buckets = append(sum.Buckets, est)
			if b.Period == "weekly" && est.PredictedTotalUsd > sum.PredictedWeeklyUsd {
				sum.PredictedWeeklyUsd, sum.RemainingWeeklyUsd = est.PredictedTotalUsd, est.RemainingUsd
				sum.PredictionSource, sum.PredictionConfidence = est.Source, est.Confidence
			} else if b.Period == "5h" && est.PredictedTotalUsd > sum.Predicted5hUsd {
				sum.Predicted5hUsd = est.PredictedTotalUsd
			}
		}
	}
	return sum
}

func (p *Plugin) measurePoolWindow(events []spi.UsageEvent, pool string, startMs, endMs int64, rates []spi.PricingRate, mode string) (cost float64, tok int64, reqs, unp int) {
	for _, ev := range events {
		if ev.TimestampMs <= startMs || ev.TimestampMs > endMs || eventPoolKey(ev.Model) != pool {
			continue
		}
		if c, ok := usage.EstimateEventCost(ev, rates, mode); ok {
			cost += c
		} else {
			unp++
		}
		tok += ev.InputTokens + ev.CacheReadTokens + ev.OutputTokens
		reqs++
	}
	return
}

func (p *Plugin) OnQuotaUpdated(ctx context.Context, acc spi.StoredAccount, _ json.RawMessage, _ int64) {
	q := decodeQuota(acc)
	if q == nil || p.calibrator == nil || p.scanner == nil {
		return
	}
	nowMs := time.Now().UnixMilli()
	res, _ := p.ScanOrFetchEvents(ctx, spi.UsageScanReq{BypassThrottle: false})
	key := p.UsageAccountKey(acc)
	rates := p.PricingRates()
	var mine []spi.UsageEvent
	for _, ev := range res.Events {
		if strings.EqualFold(ev.AccountEmail, key) {
			mine = append(mine, ev)
		}
	}
	for _, b := range q.Buckets {
		pool := bucketPoolKey(b.Group, b.Key)
		if pool == "" {
			continue
		}
		winMs := int64(agFiveHoursMs)
		if b.Period == "weekly" {
			winMs = agSevenDaysMs
		}
		cycStart := nowMs - winMs
		if b.ResetAt > nowMs {
			cycStart = b.ResetAt - winMs
		}
		obsCost, obsTok, obsReqs, unp := p.measurePoolWindow(mine, pool, cycStart, nowMs, rates, "promo")
		p.calibrator.ObserveAndEstimate(usage.QuotaBucketInput{
			HistoryID: key + "::" + b.Key, BucketKey: b.Key, PoolKey: pool, Period: b.Period, Label: b.Label,
			RemainingFraction: bucketFraction(b), ResetTimeMs: b.ResetAt, WindowMs: winMs, PriorBudgetUsd: priorTierBudgetUsd(q.SubscriptionTier, b.Period),
		}, obsCost, obsTok, obsReqs, unp, nowMs)
	}
}

func (p *Plugin) CreditsLedger(_ context.Context, _ string) []spi.CreditsDeltaEntry { return nil }

func (p *Plugin) SmartRefreshTelemetry() *spi.SmartRefreshStatus {
	if p.scanner == nil {
		return nil
	}
	p.scanner.smartMu.Lock()
	cp := p.scanner.smartStatus
	p.scanner.smartMu.Unlock()
	return &cp
}

func (p *Plugin) ProjectLiveQuota(ctx context.Context, acc spi.StoredAccount, nowMs int64) (json.RawMessage, bool) {
	q := decodeQuota(acc)
	if q == nil || len(q.Buckets) == 0 || q.UpdatedAt <= 0 || p.scanner == nil {
		return nil, false
	}
	res, _ := p.ScanOrFetchEvents(ctx, spi.UsageScanReq{})
	key := p.UsageAccountKey(acc)
	rates := p.PricingRates()
	var mine []spi.UsageEvent
	for _, ev := range res.Events {
		if strings.EqualFold(ev.AccountEmail, key) && ev.TimestampMs > q.UpdatedAt {
			mine = append(mine, ev)
		}
	}
	if len(mine) == 0 {
		return nil, false
	}
	changed := false
	for i := range q.Buckets {
		b := &q.Buckets[i]
		pool := bucketPoolKey(b.Group, b.Key)
		if pool == "" {
			continue
		}
		deltaCost, _, deltaReqs, unp := p.measurePoolWindow(mine, pool, q.UpdatedAt, nowMs, rates, "promo")
		if deltaReqs == 0 || deltaCost <= 0 {
			continue
		}
		budget := priorTierBudgetUsd(q.SubscriptionTier, b.Period)
		dropPct := (deltaCost / budget) * 100.0
		anchorFrac := bucketFraction(*b)
		projPct := max(0, int(math.Round(anchorFrac*100.0-dropPct)))
		if projPct != b.Percentage || b.Live == nil {
			b.Percentage = projPct
			b.Live = &spi.LiveQuotaWindowMeta{
				Projected: true, AnchorPercentage: int(math.Round(anchorFrac * 100)), AnchorFraction: anchorFrac,
				AnchorAtMs: q.UpdatedAt, EstimatedDropPct: math.Round(dropPct*10) / 10,
				DeltaCostUsd: math.Round(deltaCost*10000) / 10000, DeltaRequests: deltaReqs,
				BudgetUsd: budget, BudgetSource: "prior", BudgetConfidence: "prior", UnpricedRequests: unp,
			}
			changed = true
		}
	}
	if !changed {
		return nil, false
	}
	return hostenv.MustMarshalJSON(q), true
}

func (p *Plugin) EvaluateSmartRefresh(ctx context.Context, acc spi.StoredAccount, nowMs int64) (bool, string) {
	cfg := p.loadSettings(ctx).SmartRefresh
	if !cfg.Enabled || p.scanner == nil {
		return false, ""
	}
	q := decodeQuota(acc)
	if q == nil || len(q.Buckets) == 0 {
		return false, ""
	}
	p.scanner.smartMu.Lock()
	defer p.scanner.smartMu.Unlock()
	cutoff := nowMs - 3600*1000
	kept := p.scanner.smartHistory[:0]
	for _, ts := range p.scanner.smartHistory {
		if ts > cutoff {
			kept = append(kept, ts)
		}
	}
	p.scanner.smartHistory = kept
	base5h, baseWeekly := TierSmartRefreshThresholds(cfg, q.SubscriptionTier)
	cooldownSec := max(MinSmartRefreshCooldownSec, cfg.MinCooldownSeconds)
	st := &p.scanner.smartStatus
	st.Enabled, st.Profile, st.ActiveAccountID, st.ActiveEmail, st.Tier = true, cfg.Profile, acc.ID, acc.Identity, q.SubscriptionTier
	st.Threshold5hPct, st.ThresholdWeeklyPct = base5h, baseWeekly
	st.HourlyRefreshesUsed, st.HourlyRefreshesMax, st.LastCheckAtMs = len(kept), cfg.MaxHourlyRefreshes, nowMs

	if len(kept) >= cfg.MaxHourlyRefreshes {
		st.LastSkipReason = "hourly_cap"
		return false, ""
	}
	if st.LastTriggeredAtMs > 0 && nowMs-st.LastTriggeredAtMs < int64(cooldownSec)*1000 {
		st.CooldownRemainingS = int((int64(cooldownSec)*1000 - (nowMs - st.LastTriggeredAtMs)) / 1000)
		st.LastSkipReason = "cooldown"
		return false, ""
	}
	st.CooldownRemainingS = 0
	for _, b := range q.Buckets {
		if b.Live == nil {
			continue
		}
		th5h, thW := base5h, baseWeekly
		if cfg.LowQuotaAccelerate && bucketFraction(b) <= 0.20 {
			th5h = math.Max(2.0, th5h*0.5)
			thW = math.Max(1.0, thW*0.5)
		}
		if b.Period == "5h" && b.Live.EstimatedDropPct >= th5h {
			st.Threshold5hPct, st.EstDrop5hPct, st.LastTriggeredAtMs, st.LastTriggerReason, st.LastSkipReason = th5h, b.Live.EstimatedDropPct, nowMs, "5h_drop_threshold", ""
			p.scanner.smartHistory = append(p.scanner.smartHistory, nowMs)
			return true, "5h_drop_threshold"
		}
		if b.Period == "weekly" && b.Live.EstimatedDropPct >= thW {
			st.ThresholdWeeklyPct, st.EstDropWeeklyPct, st.LastTriggeredAtMs, st.LastTriggerReason, st.LastSkipReason = thW, b.Live.EstimatedDropPct, nowMs, "weekly_drop_threshold", ""
			p.scanner.smartHistory = append(p.scanner.smartHistory, nowMs)
			return true, "weekly_drop_threshold"
		}
	}
	return false, ""
}
