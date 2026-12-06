package aihub

import (
	"math"
	"strings"
)

func (r *Runtime) buildQoderSummaries(accounts []storedQoderAccount, events []AGUsageEvent, rates []AGPricingRate, pricingMode string, nowMs int64) map[string]PlatformAccountUsageSummary {
	out := make(map[string]PlatformAccountUsageSummary, len(accounts))
	for _, acc := range accounts {
		key := qoderAccountUsageKey(acc)
		q := acc.Quota
		tier := nonEmptyOr(acc.PlanType, "FREE")
		var resetAt int64
		remFrac := 1.0
		if q != nil {
			tier = nonEmptyOr(q.PlanTag, tier)
			resetAt = q.ExpiresAt
			if q.HasUsage {
				remFrac = clampFloat(float64(q.RemainingPercent)/100.0, 0, 1)
			}
		}
		win := resolveResetWindow(resetAt, platformMonthMs, nowMs, q != nil && q.RemainingPercent >= 100, acc.LastRefreshedAt)
		st := aggregateEventsForAccount(PlatformQoder, events, key, win.startMs, nowMs, rates, pricingMode)
		in := genericQuotaBucketInput{
			HistoryID: "qoder::" + normalizeQoderChannel(acc.Channel) + "::" + key,
			BucketKey: "qoder:cycle", PoolKey: "qoder", Period: "monthly",
			Label: "Qoder · 周期套餐折算", RemainingFraction: remFrac, ResetTimeMs: resetAt,
			WindowMs: platformMonthMs, PriorBudgetUsd: qoderPriorBudgetUsd(tier),
		}
		est := r.platformUsage.calibrator.EstimateOnly(in, st.costSum, st.totalTok, st.reqCount, st.unpricedCnt, nowMs)
		summary := PlatformAccountUsageSummary{
			AccountID:            acc.ID,
			AccountKey:           key,
			Email:                nonEmptyOr(acc.Email, acc.DisplayName),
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
			PredictedWeeklyUsd:   est.PredictedTotalUsd,
			RemainingWeeklyUsd:   est.RemainingUsd,
			PredictionSource:     est.Source,
			PredictionConfidence: est.Confidence,
			Buckets:              []AGBucketEstimate{est},
			MetricMode:           "usd_budget",
			PeriodLabel:          "周期",
			SyncStatus:           "ready",
		}
		if q != nil && q.UserQuota.Present && q.UserQuota.Total > 0 {
			u, tot := q.UserQuota.Used, q.UserQuota.Total
			summary.CreditsUsed, summary.CreditsTotal = &u, &tot
		}
		out[acc.ID] = summary
	}
	return out
}

func (r *Runtime) buildCursorSummaries(accounts []storedCursorAccount, events []AGUsageEvent, rates []AGPricingRate, pricingMode string, nowMs int64) map[string]PlatformAccountUsageSummary {
	out := make(map[string]PlatformAccountUsageSummary, len(accounts))
	for _, acc := range accounts {
		key := cursorAccountUsageKey(acc)
		q := acc.Quota
		tier := nonEmptyOr(acc.MembershipType, "FREE")
		spanMs := platformMonthMs
		periodLabel := "月额"
		var resetAt int64
		if q != nil {
			tier = nonEmptyOr(q.PlanBadge, tier)
			resetAt = q.AllowanceResetAt
			if q.AllowancePeriod == "weekly" {
				spanMs = agSevenDaysMs
				periodLabel = "周额"
			}
		}
		win := resolveResetWindow(resetAt, spanMs, nowMs, q != nil && q.RemainingPercent >= 100, acc.LastRefreshedAt)
		st := aggregateEventsForAccount(PlatformCursor, events, key, win.startMs, nowMs, rates, pricingMode)
		syncStatus, syncHint := r.platformUsage.cursor.AccountStatus(acc.ID)

		var officialSpent, officialLimit *float64
		predBudget := 20.0
		predSource, predConf := "prior", "prior"
		remFrac := 1.0
		if q != nil {
			if q.HasUsage {
				remFrac = clampFloat(float64(q.RemainingPercent)/100.0, 0, 1)
			}
			if q.PlanLimitCents != nil && *q.PlanLimitCents > 0 {
				lim := float64(*q.PlanLimitCents) / 100.0
				officialLimit = &lim
				predBudget = lim
				predSource, predConf = "official", "official"
			}
			if q.PlanUsedCents != nil {
				sp := float64(*q.PlanUsedCents) / 100.0
				officialSpent = &sp
			}
		}
		costDisplay := st.costSum
		if officialSpent != nil && (costDisplay == 0 || *officialSpent > 0) {
			costDisplay = *officialSpent
		}
		remUsd := math.Max(0, predBudget-costDisplay)
		if officialSpent == nil {
			remUsd = math.Round(predBudget*remFrac*100) / 100
		}
		bucketPeriod := "monthly"
		if q != nil && q.AllowancePeriod != "" {
			bucketPeriod = q.AllowancePeriod
		}
		bucket := AGBucketEstimate{
			BucketKey: "cursor:allowance", PoolKey: "cursor",
			Period:            bucketPeriod,
			Label:             "Cursor · " + periodLabel + "配额",
			RemainingFraction: remFrac, CycleStartMs: win.startMs, ResetTimeMs: win.resetMs,
			PredictedTotalUsd: predBudget, RemainingUsd: remUsd,
			ObservedCostUsd: costDisplay, ObservedTokens: st.totalTok, ObservedRequests: st.reqCount,
			Confidence: predConf, Source: predSource,
		}
		out[acc.ID] = PlatformAccountUsageSummary{
			AccountID:            acc.ID,
			AccountKey:           key,
			Email:                nonEmptyOr(acc.Email, acc.Name),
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
			CostUsd:              costDisplay,
			CacheSavingsUsd:      st.savingsUsd,
			PredictedWeeklyUsd:   predBudget,
			RemainingWeeklyUsd:   remUsd,
			PredictionSource:     predSource,
			PredictionConfidence: predConf,
			Buckets:              []AGBucketEstimate{bucket},
			MetricMode:           "usd_budget",
			PeriodLabel:          periodLabel,
			OfficialCostUsd:      officialSpent,
			OfficialLimitUsd:     officialLimit,
			SyncStatus:           syncStatus,
			SyncHint:             syncHint,
		}
	}
	return out
}

func (r *Runtime) buildWorkBuddySummaries(accounts []storedWorkBuddyAccount, events []AGUsageEvent, foundJSONL bool, rates []AGPricingRate, pricingMode string, nowMs int64) map[string]PlatformAccountUsageSummary {
	out := make(map[string]PlatformAccountUsageSummary, len(accounts))
	for _, acc := range accounts {
		key := workBuddyAccountUsageKey(acc)
		q := acc.Quota
		tier := "FREE"
		var usedCr, totCr float64
		var resetAt int64
		if q != nil {
			tier = nonEmptyOr(q.PlanBadge, tier)
			resetAt = q.NextExpiryAt
			for _, g := range q.Groups {
				if !g.Unlimited {
					usedCr += g.Used
					totCr += g.Total
				}
			}
		}
		remFrac := 1.0
		if totCr > 0 {
			remFrac = clampFloat((totCr-usedCr)/totCr, 0, 1)
		}
		win := resolveResetWindow(resetAt, platformMonthMs, nowMs, remFrac >= 0.999, acc.LastRefreshedAt)
		st := aggregateEventsForAccount(PlatformWorkBuddy, events, key, win.startMs, nowMs, rates, pricingMode)
		in := genericQuotaBucketInput{
			HistoryID: "workbuddy::" + key + "::cycle", BucketKey: "workbuddy:cycle", PoolKey: "workbuddy", Period: "monthly",
			Label: "WorkBuddy · 积分包折算", RemainingFraction: remFrac, ResetTimeMs: resetAt,
			WindowMs: platformMonthMs, PriorBudgetUsd: workBuddyPriorBudgetUsd(tier),
		}
		est := r.platformUsage.calibrator.EstimateOnly(in, st.costSum, st.totalTok, st.reqCount, st.unpricedCnt, nowMs)
		syncStatus, syncHint := "ready", ""
		if !foundJSONL && st.totalTok == 0 {
			syncStatus = "no_local_logs"
			syncHint = "未在本机检测到含 usage 的 WorkBuddy JSONL 会话日志，当前展示积分包已耗汇总"
		}
		summary := PlatformAccountUsageSummary{
			AccountID:            acc.ID,
			AccountKey:           key,
			Email:                nonEmptyOr(acc.Nickname, nonEmptyOr(acc.Email, acc.UID)),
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
			PredictedWeeklyUsd:   est.PredictedTotalUsd,
			RemainingWeeklyUsd:   est.RemainingUsd,
			PredictionSource:     est.Source,
			PredictionConfidence: est.Confidence,
			Buckets:              []AGBucketEstimate{est},
			MetricMode:           "usd_budget",
			PeriodLabel:          "周期",
			SyncStatus:           syncStatus,
			SyncHint:             syncHint,
		}
		if totCr > 0 {
			u, tot := math.Round(usedCr*100)/100, math.Round(totCr*100)/100
			summary.CreditsUsed, summary.CreditsTotal = &u, &tot
		}
		out[acc.ID] = summary
	}
	return out
}

func (r *Runtime) buildKiroSummaries(accounts []storedKiroAccount, nowMs int64) map[string]PlatformAccountUsageSummary {
	out := make(map[string]PlatformAccountUsageSummary, len(accounts))
	for _, acc := range accounts {
		key := kiroAccountUsageKey(acc)
		q := acc.Quota
		tier := "FREE"
		var usedCr, totCr *float64
		var resetAt int64
		if q != nil {
			tier = nonEmptyOr(q.PlanName, nonEmptyOr(q.PlanTier, tier))
			resetAt = q.UsageResetAt
			if q.HasCredits {
				u := math.Round(q.CreditsUsed*100) / 100
				tot := math.Round(q.CreditsTotal*100) / 100
				usedCr, totCr = &u, &tot
			}
		}
		win := resolveResetWindow(resetAt, platformMonthMs, nowMs, q != nil && q.RemainingPercent >= 100, acc.LastRefreshedAt)
		entries := r.platformUsage.kiroLedger.Query(acc.ID, win.startMs, nowMs)
		dailyBurn, estDays, hasBurn := r.platformUsage.kiroLedger.BurnStats(acc.ID, q, nowMs)
		var burnPtr, daysPtr *float64
		if hasBurn {
			burnPtr = &dailyBurn
			if estDays > 0 {
				daysPtr = &estDays
			}
		}
		out[acc.ID] = PlatformAccountUsageSummary{
			AccountID:        acc.ID,
			AccountKey:       key,
			Email:            nonEmptyOr(acc.Email, acc.UserID),
			Tier:             strings.ToUpper(tier),
			WindowStatus:     win.status,
			WindowStartMs:    win.startMs,
			WindowResetMs:    win.resetMs,
			RequestCount:     len(entries),
			MetricMode:       "credits_ledger",
			PeriodLabel:      "积分",
			CreditsUsed:      usedCr,
			CreditsTotal:     totCr,
			DailyBurnCredits: burnPtr,
			EstDaysLeft:      daysPtr,
			SyncStatus:       "ready",
			SyncHint:         "Kiro 官方未暴露单次 Token 与缓存明细，基于刷新快照追踪 Credits 燃尽趋势",
		}
	}
	return out
}
