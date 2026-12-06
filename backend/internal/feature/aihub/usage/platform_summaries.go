package usage

import (
	"math"
	"strings"

	"mote/backend/internal/feature/aihub/model"
)

const (
	platformMonthMs = int64(30 * 24 * 60 * 60 * 1000)
)

func codexAccountUsageKey(acc model.StoredCodexAccount) string {
	return normalizePlatformAccountKey(model.NonEmptyOr(acc.Email, model.NonEmptyOr(acc.DisplayName, acc.ID)))
}

func qoderAccountUsageKey(acc model.StoredQoderAccount) string {
	return normalizePlatformAccountKey(model.NonEmptyOr(acc.Email, model.NonEmptyOr(acc.DisplayName, model.NonEmptyOr(acc.UserID, acc.ID))))
}

func workBuddyAccountUsageKey(acc model.StoredWorkBuddyAccount) string {
	return normalizePlatformAccountKey(model.NonEmptyOr(acc.Email, model.NonEmptyOr(acc.UID, model.NonEmptyOr(acc.Nickname, acc.ID))))
}

func kiroAccountUsageKey(acc model.StoredKiroAccount) string {
	return normalizePlatformAccountKey(model.NonEmptyOr(acc.Email, model.NonEmptyOr(acc.UserID, acc.ID)))
}

func codexPriorBudgetUsd(planType, period string) float64 {
	p := strings.ToUpper(strings.TrimSpace(planType))
	isWeekly := strings.EqualFold(period, "weekly")
	switch {
	case strings.Contains(p, "PRO"):
		if isWeekly {
			return 1200.0
		}
		return 300.0
	case strings.Contains(p, "TEAM") || strings.Contains(p, "BUSINESS") || strings.Contains(p, "ENTERPRISE"):
		if isWeekly {
			return 240.0
		}
		return 60.0
	case strings.Contains(p, "PLUS") || strings.Contains(p, "GO") || strings.Contains(p, "EDU"):
		if isWeekly {
			return 120.0
		}
		return 30.0
	default:
		if isWeekly {
			return 25.0
		}
		return 8.0
	}
}

func qoderPriorBudgetUsd(planTag string) float64 {
	p := strings.ToUpper(strings.TrimSpace(planTag))
	switch {
	case strings.Contains(p, "ULTRA") || strings.Contains(p, "MAX"):
		return 150.0
	case strings.Contains(p, "PRO"):
		return 60.0
	case strings.Contains(p, "ENTERPRISE") || strings.Contains(p, "TEAM"):
		return 120.0
	default:
		return 15.0
	}
}

func traePriorBudgetUsd(planLabel string) float64 {
	p := strings.ToUpper(strings.TrimSpace(planLabel))
	switch {
	case strings.Contains(p, "ULTRA"):
		return 120.0
	case strings.Contains(p, "PRO") || strings.Contains(p, "SOLO"):
		return 40.0
	case strings.Contains(p, "LITE"):
		return 20.0
	default:
		return 10.0
	}
}

func workBuddyPriorBudgetUsd(planBadge string) float64 {
	p := strings.ToUpper(strings.TrimSpace(planBadge))
	switch {
	case strings.Contains(p, "ENTERPRISE") || strings.Contains(p, "FLAGSHIP"):
		return 120.0
	case strings.Contains(p, "PRO"):
		return 45.0
	default:
		return 15.0
	}
}

type windowAggregateStats struct {
	reqCount    int
	okCount     int
	errCount    int
	totalTok    int64
	inTok       int64
	cacheTok    int64
	outTok      int64
	costSum     float64
	unpricedCnt int
	hitPct      *float64
	savingsUsd  float64
}

func (s windowAggregateStats) CostSum() float64 { return s.costSum }
func (s windowAggregateStats) TotalTok() int64  { return s.totalTok }
func (s windowAggregateStats) ReqCount() int    { return s.reqCount }
func (s windowAggregateStats) UnpricedCnt() int { return s.unpricedCnt }

func aggregateEventsForAccount(
	platformID string,
	events []model.AGUsageEvent,
	acctKey string,
	startMs, endMs int64,
	rates []model.AGPricingRate,
	pricingMode string,
) windowAggregateStats {
	var st windowAggregateStats
	var matched []model.AGUsageEvent
	for _, ev := range events {
		if normalizePlatformAccountKey(ev.AccountEmail) != acctKey {
			continue
		}
		if ev.TimestampMs <= 0 || ev.TimestampMs < startMs || ev.TimestampMs > endMs {
			continue
		}
		matched = append(matched, ev)
		st.reqCount++
		switch ev.Status {
		case "success":
			st.okCount++
		case "error":
			st.errCount++
		}
		st.inTok += ev.InputTokens
		st.cacheTok += ev.CacheReadTokens
		st.outTok += ev.OutputTokens
		st.totalTok += ev.InputTokens + ev.CacheReadTokens + ev.OutputTokens
		if c, ok := estimatePlatformEventCost(platformID, ev, rates, pricingMode); ok {
			st.costSum += c
		} else if ev.Status != "error" {
			st.unpricedCnt++
		}
	}
	if totalIn := st.inTok + st.cacheTok; totalIn > 0 {
		v := math.Round((float64(st.cacheTok)/float64(totalIn)*100.0)*10) / 10
		st.hitPct = &v
	}
	st.savingsUsd = math.Round(estimatePlatformCacheSavings(platformID, matched, rates, pricingMode)*100) / 100
	st.costSum = math.Round(st.costSum*10000) / 10000
	return st
}

func resolveCodexCycleWindow(q *model.CodexQuota, nowMs int64) agResolvedWindow {
	res := agResolvedWindow{
		startMs: nowMs - agSevenDaysMs,
		endMs:   nowMs,
		status:  "fallback",
	}
	if q == nil {
		return res
	}
	winMs := int64(agSevenDaysMs)
	if q.WeeklyWindowMinutes > 0 {
		winMs = q.WeeklyWindowMinutes * 60 * 1000
	}
	if q.WeeklyPresent && q.WeeklyResetAt > 0 {
		if q.WeeklyResetAt > nowMs {
			res.status = "active"
			res.startMs = q.WeeklyResetAt - winMs
			res.resetMs = q.WeeklyResetAt
		} else {
			res.status = "expired"
			res.startMs = maxInt64(q.WeeklyResetAt, nowMs-winMs)
		}
		return res
	}
	if q.WeeklyPresent && q.WeeklyPercentage >= 100 {
		res.status = "unstarted"
		if q.UpdatedAt > 0 && q.UpdatedAt <= nowMs {
			res.startMs = q.UpdatedAt
		}
	}
	return res
}

func resolveResetWindow(resetAt, spanMs, nowMs int64, isFull bool, updatedAt int64) agResolvedWindow {
	if spanMs <= 0 {
		spanMs = platformMonthMs
	}
	res := agResolvedWindow{
		startMs: nowMs - spanMs,
		endMs:   nowMs,
		status:  "fallback",
	}
	if resetAt > nowMs {
		res.status = "active"
		res.startMs = resetAt - spanMs
		res.resetMs = resetAt
		return res
	}
	if resetAt > 0 && resetAt <= nowMs {
		res.status = "expired"
		res.startMs = maxInt64(resetAt, nowMs-spanMs)
		return res
	}
	if isFull && updatedAt > 0 && updatedAt <= nowMs {
		res.status = "unstarted"
		res.startMs = updatedAt
	}
	return res
}

func (e *Engine) buildCodexSummaries(accounts []model.StoredCodexAccount, events []model.AGUsageEvent, rates []model.AGPricingRate, pricingMode string, nowMs int64) map[string]model.PlatformAccountUsageSummary {
	out := make(map[string]model.PlatformAccountUsageSummary, len(accounts))
	for _, acc := range accounts {
		key := codexAccountUsageKey(acc)
		tier := model.NonEmptyOr(strings.ToUpper(strings.TrimSpace(acc.PlanType)), "FREE")
		if acc.AuthMode == "apikey" {
			tier = "API_KEY"
			win := agResolvedWindow{startMs: nowMs - agSevenDaysMs, endMs: nowMs, status: "fallback"}
			st := aggregateEventsForAccount(model.PlatformCodex, events, key, win.startMs, nowMs, rates, pricingMode)
			out[acc.ID] = model.PlatformAccountUsageSummary{
				AccountID:            acc.ID,
				AccountKey:           key,
				Email:                acc.Email,
				Tier:                 tier,
				WindowStatus:         win.status,
				WindowStartMs:        win.startMs,
				RequestCount:         st.reqCount,
				SuccessCount:         st.okCount,
				ErrorCount:           st.errCount,
				TotalTokens:          st.totalTok,
				InputTokens:          st.inTok,
				CacheReadTokens:      st.cacheTok,
				OutputTokens:         st.outTok,
				CacheHitPercent:      st.hitPct,
				CostUsd:              st.costSum,
				CacheSavingsUsd:      st.savingsUsd,
				MetricMode:           "usd_spent_only",
				PeriodLabel:          "近7天",
				PredictionSource:     "prior",
				PredictionConfidence: "prior",
				SyncStatus:           "ready",
			}
			continue
		}

		win := resolveCodexCycleWindow(acc.Quota, nowMs)
		st := aggregateEventsForAccount(model.PlatformCodex, events, key, win.startMs, nowMs, rates, pricingMode)
		buckets := e.EstimateCodexBuckets(acc, events, rates, pricingMode, nowMs, false)
		e.host.InjectLiveBucketEstimates(model.PlatformCodex, acc.ID, resolveCodexQuotaAnchorAtMs(acc), buckets)

		predW := codexPriorBudgetUsd(tier, "weekly")
		remW := predW
		pred5h := codexPriorBudgetUsd(tier, "5h")
		predSrc, predConf := "prior", "prior"
		for _, b := range buckets {
			if b.Period == "weekly" {
				predW, remW, predSrc, predConf = b.PredictedTotalUsd, b.RemainingUsd, b.Source, b.Confidence
			} else if b.Period == "5h" {
				pred5h = b.PredictedTotalUsd
			}
		}
		out[acc.ID] = model.PlatformAccountUsageSummary{
			AccountID:            acc.ID,
			AccountKey:           key,
			Email:                acc.Email,
			Tier:                 tier,
			WindowStatus:         win.status,
			WindowStartMs:        win.startMs,
			WindowResetMs:        win.resetMs,
			RequestCount:         st.reqCount,
			SuccessCount:         st.okCount,
			ErrorCount:           st.errCount,
			TotalTokens:          st.totalTok,
			InputTokens:          st.inTok,
			CacheReadTokens:      st.cacheTok,
			OutputTokens:         st.outTok,
			CacheHitPercent:      st.hitPct,
			CostUsd:              st.costSum,
			CacheSavingsUsd:      st.savingsUsd,
			PredictedWeeklyUsd:   predW,
			RemainingWeeklyUsd:   remW,
			Predicted5hUsd:       pred5h,
			PredictionSource:     predSrc,
			PredictionConfidence: predConf,
			Buckets:              buckets,
			MetricMode:           "usd_budget",
			PeriodLabel:          "周额",
			SyncStatus:           "ready",
		}
	}
	return out
}

func (e *Engine) EstimateCodexBuckets(acc model.StoredCodexAccount, events []model.AGUsageEvent, rates []model.AGPricingRate, pricingMode string, nowMs int64, write bool) []model.AGBucketEstimate {
	return e.EstimateCodexBucketsWithGuard(acc, events, rates, pricingMode, nowMs, write, false, false)
}

func (e *Engine) EstimateCodexBucketsWithGuard(acc model.StoredCodexAccount, events []model.AGUsageEvent, rates []model.AGPricingRate, pricingMode string, nowMs int64, write, suppress5h, suppressWeekly bool) []model.AGBucketEstimate {
	if acc.AuthMode == "apikey" || e == nil {
		return nil
	}
	key := codexAccountUsageKey(acc)
	tier := model.NonEmptyOr(acc.PlanType, "FREE")
	var out []model.AGBucketEstimate
	if acc.Quota == nil {
		p5 := codexPriorBudgetUsd(tier, "5h")
		pW := codexPriorBudgetUsd(tier, "weekly")
		return []model.AGBucketEstimate{
			{BucketKey: "codex:5h", PoolKey: "codex", Period: "5h", Label: "Codex · 5h", RemainingFraction: 1, CycleStartMs: nowMs - agFiveHoursMs, PredictedTotalUsd: p5, RemainingUsd: p5, Confidence: "prior", Source: "prior"},
			{BucketKey: "codex:weekly", PoolKey: "codex", Period: "weekly", Label: "Codex · Weekly", RemainingFraction: 1, CycleStartMs: nowMs - agSevenDaysMs, PredictedTotalUsd: pW, RemainingUsd: pW, Confidence: "prior", Source: "prior"},
		}
	}
	addBucket := func(bKey, period, label string, pct int, resetAt, winMins int64, defaultWinMs int64, suppressMem bool) {
		winMs := defaultWinMs
		if winMins > 0 {
			winMs = winMins * 60 * 1000
		}
		cycleStart := nowMs - winMs
		if resetAt > nowMs {
			cycleStart = resetAt - winMs
		}
		st := aggregateEventsForAccount(model.PlatformCodex, events, key, cycleStart, nowMs, rates, pricingMode)
		in := genericQuotaBucketInput{
			HistoryID:         "codex::" + key + "::" + bKey,
			BucketKey:         bKey,
			PoolKey:           "codex",
			Period:            period,
			Label:             label,
			RemainingFraction: clampFloat(float64(pct)/100.0, 0, 1),
			ResetTimeMs:       resetAt,
			WindowMs:          winMs,
			PriorBudgetUsd:    codexPriorBudgetUsd(tier, period),
		}
		if write {
			out = append(out, e.Calibrator.ObserveAndEstimateWithGuard(in, st.costSum, st.totalTok, st.reqCount, st.unpricedCnt, nowMs, suppressMem))
		} else {
			out = append(out, e.Calibrator.EstimateOnly(in, st.costSum, st.totalTok, st.reqCount, st.unpricedCnt, nowMs))
		}
	}
	if acc.Quota.HourlyPresent {
		addBucket("codex:5h", "5h", "Codex · 5h 主窗口", acc.Quota.HourlyPercentage, acc.Quota.HourlyResetAt, acc.Quota.HourlyWindowMinutes, agFiveHoursMs, suppress5h)
	}
	if acc.Quota.WeeklyPresent {
		addBucket("codex:weekly", "weekly", "Codex · 7d 周窗口", acc.Quota.WeeklyPercentage, acc.Quota.WeeklyResetAt, acc.Quota.WeeklyWindowMinutes, agSevenDaysMs, suppressWeekly)
	}
	return out
}

func (e *Engine) buildTraeSummaries(accounts []model.StoredTraeAccount, events []model.AGUsageEvent, rates []model.AGPricingRate, pricingMode string, nowMs int64) map[string]model.PlatformAccountUsageSummary {
	out := make(map[string]model.PlatformAccountUsageSummary, len(accounts))
	for _, acc := range accounts {
		key := traeAccountUsageKey(acc)
		q := acc.Quota
		tier := model.NonEmptyOr(acc.PlanType, "FREE")
		var resetAt int64
		if q != nil {
			tier = model.NonEmptyOr(q.PlanLabel, tier)
			resetAt = q.ResetAt
			if resetAt == 0 {
				resetAt = q.NextBillingAt
			}
		}
		if resetAt == 0 {
			resetAt = acc.PlanResetAt
		}
		win := resolveResetWindow(resetAt, platformMonthMs, nowMs, q != nil && q.RemainingPercent >= 100, acc.LastRefreshedAt)
		st := aggregateEventsForAccount(model.PlatformTrae, events, key, win.startMs, nowMs, rates, pricingMode)
		syncStatus, syncHint := e.Trae.AccountStatus(acc.ID)

		summary := model.PlatformAccountUsageSummary{
			AccountID:            acc.ID,
			AccountKey:           key,
			Email:                model.NonEmptyOr(acc.Email, acc.Nickname),
			Tier:                 strings.ToUpper(tier),
			WindowStatus:         win.status,
			WindowStartMs:        win.startMs,
			WindowResetMs:        win.resetMs,
			RequestCount:         st.reqCount,
			SuccessCount:         st.okCount,
			ErrorCount:           st.errCount,
			TotalTokens:          st.totalTok,
			InputTokens:          st.inTok,
			CacheReadTokens:      st.cacheTok,
			OutputTokens:         st.outTok,
			CacheHitPercent:      st.hitPct,
			CostUsd:              st.costSum,
			CacheSavingsUsd:      st.savingsUsd,
			MetricMode:           "usd_budget",
			PeriodLabel:          "周期",
			SyncStatus:           syncStatus,
			SyncHint:             syncHint,
			PredictionSource:     "prior",
			PredictionConfidence: "prior",
		}
		if q != nil && q.UsageModel == "usd" && q.TotalUSD > 0 {
			spent := q.SpentUSD
			limit := q.TotalUSD
			summary.OfficialCostUsd = &spent
			summary.OfficialLimitUsd = &limit
			if summary.CostUsd == 0 && spent > 0 {
				summary.CostUsd = spent
			}
			summary.PredictedWeeklyUsd = limit
			summary.RemainingWeeklyUsd = math.Max(0, limit-spent)
			summary.PredictionSource = "official"
			summary.PredictionConfidence = "official"
			summary.PeriodLabel = "月额"
			summary.Buckets = []model.AGBucketEstimate{{
				BucketKey: "trae:usd", PoolKey: "trae", Period: "monthly", Label: "Trae · 月度 USD 配额",
				RemainingFraction: clampFloat(float64(q.RemainingPercent)/100.0, 0, 1),
				CycleStartMs: win.startMs, ResetTimeMs: win.resetMs,
				PredictedTotalUsd: limit, RemainingUsd: math.Max(0, limit-spent),
				ObservedCostUsd: summary.CostUsd, ObservedTokens: st.totalTok, ObservedRequests: st.reqCount,
				Confidence: "official", Source: "official",
			}}
		} else {
			remFrac := 1.0
			if q != nil && q.HasUsage {
				remFrac = clampFloat(float64(q.RemainingPercent)/100.0, 0, 1)
				if q.CreditsLimit > 0 {
					u, tot := q.CreditsUsed, q.CreditsLimit
					summary.CreditsUsed, summary.CreditsTotal = &u, &tot
				}
			}
			in := genericQuotaBucketInput{
				HistoryID: "trae::" + key + "::cycle", BucketKey: "trae:cycle", PoolKey: "trae", Period: "monthly",
				Label: "Trae · 周期配额折算", RemainingFraction: remFrac, ResetTimeMs: resetAt,
				WindowMs: platformMonthMs, PriorBudgetUsd: traePriorBudgetUsd(tier),
			}
			est := e.Calibrator.EstimateOnly(in, st.costSum, st.totalTok, st.reqCount, st.unpricedCnt, nowMs)
			summary.PredictedWeeklyUsd = est.PredictedTotalUsd
			summary.RemainingWeeklyUsd = est.RemainingUsd
			summary.PredictionSource = est.Source
			summary.PredictionConfidence = est.Confidence
			summary.Buckets = []model.AGBucketEstimate{est}
		}
		out[acc.ID] = summary
	}
	return out
}
