package antigravity

import (
	"context"
	"math"
	"net/http"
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
	return usage.MergePricingRates(p.pricing.Rates(), usage.DefaultStandardLLMRates())
}

func (p *Plugin) RefreshPricing(ctx context.Context, client *http.Client) ([]spi.PricingRate, error) {
	if p.pricing == nil {
		return p.PricingRates(), nil
	}
	rates, err := p.pricing.Refresh(ctx, client)
	return usage.MergePricingRates(rates, usage.DefaultStandardLLMRates()), err
}

func (p *Plugin) PricingMeta() (checkedAt, source, status string) {
	return p.pricing.Meta()
}

func (p *Plugin) ResolvePricingModelKey(ev spi.UsageEvent) string {
	return resolveAGPricingKey(ev)
}

func (p *Plugin) UsageAccountKey(acc spi.StoredAccount) string {
	return strings.ToLower(strings.TrimSpace(acc.Identity))
}

func (p *Plugin) ScanOrFetchEvents(ctx context.Context, req spi.UsageScanReq) (spi.UsageScanResult, error) {
	if p.scanner == nil {
		return spi.UsageScanResult{SyncStatus: "ok"}, nil
	}
	events, found := p.scanner.ScanWithBoundDirs(ctx, req.BypassThrottle, req.ForceReparseAll, p.boundInstanceScanDirs(ctx))
	singleFallback := ""
	if p.svc.Store != nil {
		if accs, err := p.svc.Store.ListAccounts(ctx); err == nil && len(accs) == 1 {
			singleFallback = p.UsageAccountKey(accs[0])
		}
	}
	for i := range events {
		if events[i].AccountEmail == "" {
			if p.svc.Events != nil {
				if manual := p.svc.Events.LookupManualAttribution(PlatformID, events[i].ConversationID); manual != "" {
					events[i].AccountEmail = manual
				} else {
					events[i].AccountEmail = p.svc.Events.LookupUsageTimeline(PlatformID, events[i].TimestampMs)
				}
			}
			if events[i].AccountEmail == "" && singleFallback != "" {
				events[i].AccountEmail = singleFallback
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
	var weeklyResetAt int64
	isFull := false
	if q != nil {
		if q.SubscriptionTier != "" {
			tier = q.SubscriptionTier
		}
		isFull = true
		for _, b := range q.Buckets {
			if strings.EqualFold(b.Period, "weekly") || strings.Contains(strings.ToLower(b.Key), "weekly") {
				if b.ResetAt > 0 && (weeklyResetAt == 0 || b.ResetAt < weeklyResetAt) {
					weeklyResetAt = b.ResetAt
				}
				if bucketFraction(b) < 1.0 {
					isFull = false
				}
			}
		}
	}
	win := usage.ResolveResetWindow(weeklyResetAt, agSevenDaysMs, nowMs, isFull, acc.LastRefreshedAt)
	st := usage.AggregateEventsForAccount(events, key, win.StartMs, nowMs, rates, pricingMode, resolveAGPricingKey)
	sum := spi.AccountUsageSummary{
		AccountID: acc.ID, AccountKey: key, Email: acc.Identity, Tier: tier,
		WindowStatus: win.Status, WindowStartMs: win.StartMs, WindowResetMs: win.ResetMs,
		RequestCount: st.RequestCount, SuccessCount: st.SuccessCount, ErrorCount: st.ErrorCount,
		TotalTokens: st.TotalTokens, InputTokens: st.InputTokens, CacheReadTokens: st.CacheReadTokens, OutputTokens: st.OutputTokens,
		CacheHitPercent: st.CacheHitPercent, CostUsd: st.CostUsd, ObservedCostUsd: st.CostUsd, EstimatedTotalCostUsd: st.CostUsd,
		CacheSavingsUsd: st.CacheSavingsUsd,
		MetricMode: "usd_budget", PeriodLabel: "周额", SyncStatus: "ready",
	}
	var filtered []spi.UsageEvent
	for _, ev := range events {
		if strings.EqualFold(ev.AccountEmail, key) && ev.TimestampMs >= win.StartMs {
			filtered = append(filtered, ev)
		}
	}

	if q != nil && p.calibrator != nil {
		var weeklyGapTotal float64
		weeklyHasGap := false
		for _, b := range q.Buckets {
			pool := bucketPoolKey(b.Group, b.Key)
			if pool == "" {
				continue
			}
			period := normalizeBucketPeriod(b)
			winMs := int64(agFiveHoursMs)
			if period == "weekly" {
				winMs = agSevenDaysMs
			}
			cycStart := nowMs - winMs
			if b.ResetAt > nowMs {
				cycStart = b.ResetAt - winMs
			}
			obsCost, obsTok, obsReqs, unp := p.measurePoolWindow(filtered, pool, cycStart, nowMs, rates, pricingMode)
			_, rFrac := remoteBucketAnchor(b)
			est := p.calibrator.EstimateOnly(usage.QuotaBucketInput{
				HistoryID: key + "::" + b.Key, TierPoolKey: agTierPoolKey(tier, period, pool),
				BucketKey: b.Key, PoolKey: pool, Period: period, Label: b.Label,
				RemainingFraction: rFrac, ResetTimeMs: b.ResetAt, WindowMs: winMs, PriorBudgetUsd: priorTierBudgetUsd(tier, period),
			}, obsCost, obsTok, obsReqs, unp, nowMs)
			est.Live = b.Live
			if b.Live != nil && b.Live.Projected {
				est.RemainingFraction = bucketFraction(b)
				est.RemainingUsd = math.Round(est.PredictedTotalUsd*est.RemainingFraction*100) / 100
			}
			sum.Buckets = append(sum.Buckets, est)
			if period == "weekly" {
				if est.EstimatedGapCostUsd > 0 {
					weeklyGapTotal += est.EstimatedGapCostUsd
				}
				if est.HasRemoteGap || est.EstimatedGapCostUsd > 0 {
					weeklyHasGap = true
				}
				if est.PredictedTotalUsd > sum.PredictedWeeklyUsd {
					sum.PredictedWeeklyUsd, sum.RemainingWeeklyUsd = est.PredictedTotalUsd, est.RemainingUsd
					sum.PredictionSource, sum.PredictionConfidence = est.Source, est.Confidence
				}
			} else if period == "5h" && est.PredictedTotalUsd > sum.Predicted5hUsd {
				sum.Predicted5hUsd = est.PredictedTotalUsd
			}
		}
		if weeklyGapTotal > 0 {
			sum.EstimatedGapCostUsd = math.Round(weeklyGapTotal*100) / 100
			sum.EstimatedTotalCostUsd = math.Round((st.CostUsd+weeklyGapTotal)*100) / 100
			if sum.EstimatedTotalCostUsd > 0 {
				sum.GapRatioPct = math.Round((weeklyGapTotal/sum.EstimatedTotalCostUsd*100)*10) / 10
			}
		}
		sum.HasRemoteGap = weeklyHasGap
	}
	return sum
}

func (p *Plugin) measurePoolWindow(events []spi.UsageEvent, pool string, startMs, endMs int64, rates []spi.PricingRate, mode string) (cost float64, tok int64, reqs, unp int) {
	for _, ev := range events {
		if ev.TimestampMs <= startMs || ev.TimestampMs > endMs || eventPoolKey(ev.Model) != pool {
			continue
		}
		if c, ok := usage.EstimateEventCostWithKey(ev, resolveAGPricingKey(ev), rates, mode); ok {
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
