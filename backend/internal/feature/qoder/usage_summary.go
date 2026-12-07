package qoder

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"time"

	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/usage"
)

func qoderPriorBudgetUsd(planTag string) float64 {
	p := strings.ToUpper(strings.TrimSpace(planTag))
	switch {
	case strings.Contains(p, "ULTRA") || strings.Contains(p, "MAX"):
		return 150.0
	case strings.Contains(p, "ENTERPRISE") || strings.Contains(p, "TEAM"):
		return 120.0
	case strings.Contains(p, "PRO"):
		return 60.0
	default:
		return 15.0
	}
}

func (p *Plugin) BuildAccountUsageSummary(_ context.Context, acc spi.StoredAccount, events []spi.UsageEvent, rates []spi.PricingRate, pricingMode string, nowMs int64) spi.AccountUsageSummary {
	key := p.UsageAccountKey(acc)
	pl := decodePayload(acc)
	q := decodeQuota(acc)
	tier := spi.NonEmptyOr(pl.PlanType, "FREE")
	var resetAt int64
	remFrac := 1.0
	if q != nil {
		tier = spi.NonEmptyOr(q.PlanTag, tier)
		resetAt = q.ExpiresAt
		if q.HasUsage {
			remFrac = math.Max(0, math.Min(1, float64(q.RemainingPercent)/100.0))
		}
	}
	win := usage.ResolveResetWindow(resetAt, usage.DefaultMonthSpanMs, nowMs, q != nil && q.RemainingPercent >= 100, acc.LastRefreshedAt)
	st := usage.AggregateEventsForAccount(events, key, win.StartMs, nowMs, rates, pricingMode, nil)
	sum := spi.AccountUsageSummary{
		AccountID: acc.ID, AccountKey: key, Email: spi.NonEmptyOr(acc.Identity, pl.DisplayName),
		Tier: strings.ToUpper(tier), WindowStatus: win.Status, WindowStartMs: win.StartMs, WindowResetMs: win.ResetMs,
		RequestCount: st.RequestCount, SuccessCount: st.SuccessCount, ErrorCount: st.ErrorCount,
		TotalTokens: st.TotalTokens, InputTokens: st.InputTokens, CacheReadTokens: st.CacheReadTokens, OutputTokens: st.OutputTokens,
		CacheHitPercent: st.CacheHitPercent, CostUsd: st.CostUsd, CacheSavingsUsd: st.CacheSavingsUsd,
		MetricMode: "usd_budget", PeriodLabel: "周期", SyncStatus: "ready",
		PredictionSource: "prior", PredictionConfidence: "prior",
	}
	if p.calibrator != nil {
		est := p.calibrator.EstimateOnly(usage.QuotaBucketInput{
			HistoryID: "qoder::" + NormalizeChannel(pl.Channel) + "::" + key,
			BucketKey: "qoder:cycle", PoolKey: "qoder", Period: "monthly",
			Label: "Qoder · 周期套餐折算", RemainingFraction: remFrac, ResetTimeMs: resetAt,
			WindowMs: usage.DefaultMonthSpanMs, PriorBudgetUsd: qoderPriorBudgetUsd(tier),
		}, st.CostUsd, st.TotalTokens, st.RequestCount, st.UnpricedCount, nowMs)
		sum.PredictedWeeklyUsd, sum.RemainingWeeklyUsd = est.PredictedTotalUsd, est.RemainingUsd
		sum.PredictionSource, sum.PredictionConfidence = est.Source, est.Confidence
		sum.Buckets = []spi.BucketEstimate{est}
	}
	if q != nil && q.UserQuota.Present && q.UserQuota.Total > 0 {
		u, t := q.UserQuota.Used, q.UserQuota.Total
		sum.CreditsUsed, sum.CreditsTotal = &u, &t
	}
	return sum
}

func (p *Plugin) OnQuotaUpdated(ctx context.Context, acc spi.StoredAccount, _ json.RawMessage, _ int64) {
	if p.calibrator == nil || p.scanner == nil {
		return
	}
	q := decodeQuota(acc)
	if q == nil || !q.HasUsage {
		return
	}
	nowMs := time.Now().UnixMilli()
	pl := decodePayload(acc)
	res, _ := p.ScanOrFetchEvents(ctx, spi.UsageScanReq{})
	key := p.UsageAccountKey(acc)
	win := usage.ResolveResetWindow(q.ExpiresAt, usage.DefaultMonthSpanMs, nowMs, q.RemainingPercent >= 100, acc.LastRefreshedAt)
	pricingMode := "standard"
	if p.svc.Store != nil {
		pricingMode = spi.NonEmptyOr(p.svc.Store.GetGlobalSettings(ctx).PricingMode, "standard")
	}
	st := usage.AggregateEventsForAccount(res.Events, key, win.StartMs, nowMs, p.PricingRates(), pricingMode, nil)
	tier := spi.NonEmptyOr(q.PlanTag, spi.NonEmptyOr(pl.PlanType, "FREE"))
	p.calibrator.ObserveAndEstimate(usage.QuotaBucketInput{
		HistoryID: "qoder::" + NormalizeChannel(pl.Channel) + "::" + key,
		BucketKey: "qoder:cycle", PoolKey: "qoder", Period: "monthly",
		Label: "Qoder · 周期套餐折算", RemainingFraction: math.Max(0, math.Min(1, float64(q.RemainingPercent)/100.0)),
		ResetTimeMs: q.ExpiresAt, WindowMs: usage.DefaultMonthSpanMs, PriorBudgetUsd: qoderPriorBudgetUsd(tier),
	}, st.CostUsd, st.TotalTokens, st.RequestCount, st.UnpricedCount, nowMs)
}

func (p *Plugin) CreditsLedger(_ context.Context, _ string) []spi.CreditsDeltaEntry { return nil }
func (p *Plugin) SmartRefreshTelemetry() *spi.SmartRefreshStatus                    { return nil }
