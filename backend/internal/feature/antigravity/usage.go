package antigravity

import (
	"context"
	"math"
	"strings"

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
			_, rFrac := remoteBucketAnchor(b)
			est := p.calibrator.EstimateOnly(usage.QuotaBucketInput{
				HistoryID: key + "::" + b.Key, BucketKey: b.Key, PoolKey: pool, Period: b.Period, Label: b.Label,
				RemainingFraction: rFrac, ResetTimeMs: b.ResetAt, WindowMs: winMs, PriorBudgetUsd: priorTierBudgetUsd(tier, b.Period),
			}, obsCost, obsTok, obsReqs, unp, nowMs)
			est.Live = b.Live
			if b.Live != nil && b.Live.Projected {
				est.RemainingFraction = bucketFraction(b)
				est.RemainingUsd = math.Round(est.PredictedTotalUsd*est.RemainingFraction*100) / 100
			}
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
