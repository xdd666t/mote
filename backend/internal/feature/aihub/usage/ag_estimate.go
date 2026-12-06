package usage

import (
	"math"
	"sort"
	"strings"
	"time"

	"mote/backend/internal/feature/aihub/model"
)

func (t *agQuotaTracker) computeBucketEstimateLocked(
	historyID, tier string,
	b model.AntigravityQuotaBucket,
	poolKey, period string,
	frac float64,
	cycleStartMs, resetMs, nowMs int64,
	currentCp agQuotaCheckpoint,
	checkpoints []agQuotaCheckpoint,
	remoteGapLocked bool,
	allowWriteMemory bool,
) (model.AGBucketEstimate, bool, bool) {
	delta := 1.0 - frac
	evicted := len(checkpoints) - agMaxCheckpoints
	if evicted < 0 {
		evicted = 0
	}
	hasRemoteGap := remoteGapLocked
	var estUsd float64
	hasEst := false
	effDelta := delta
	effReqs := currentCp.ObservedRequests
	effCost := currentCp.ObservedCost

	if delta > 0 {
		points := append([]agQuotaCheckpoint(nil), checkpoints...)
		if len(points) == 0 || points[len(points)-1].AtMs < nowMs || points[len(points)-1].Fraction != frac || points[len(points)-1].ObservedRequests != currentCp.ObservedRequests {
			points = append(points, currentCp)
		}
		if points[0].Fraction < 0.995 && points[0].ObservedRequests == 0 {
			hasRemoteGap = true
			if evicted > 0 {
				remoteGapLocked = true
			}
		}
		historyRegressed := false
		for i := 1; i < len(points); i++ {
			prev, cur := points[i-1], points[i]
			if i > evicted && (cur.ObservedRequests < prev.ObservedRequests || cur.ObservedTokens < prev.ObservedTokens) {
				historyRegressed = true
			}
			if hasAGUnmeasuredDrop(prev, cur) {
				hasRemoteGap = true
				if i <= evicted {
					remoteGapLocked = true
				}
			}
		}
		if evicted > 0 && evicted < len(points) {
			points = points[evicted:]
		}

		var segDelta, segCost float64
		var segTokens int64
		segReqs := 0
		segComplete := true
		if historyRegressed && !hasRemoteGap && len(points) > 0 && points[0].ObservedRequests > 0 {
			segDelta = 1.0 - points[0].Fraction
			segCost = points[0].ObservedCost
			segTokens = points[0].ObservedTokens
			segReqs = points[0].ObservedRequests
			segComplete = points[0].UnpricedRequests == 0
		}
		if len(points) > 0 {
			runStart := points[0]
			for i := 1; i <= len(points); i++ {
				runEnd := points[i-1]
				if i < len(points) {
					next := points[i]
					if next.ObservedRequests >= runEnd.ObservedRequests && next.ObservedTokens >= runEnd.ObservedTokens &&
						(next.ObservedRequests > runEnd.ObservedRequests || next.Fraction >= runEnd.Fraction) {
						continue
					}
				}
				dFrac := runStart.Fraction - runEnd.Fraction
				dCost := runEnd.ObservedCost - runStart.ObservedCost
				dTok := runEnd.ObservedTokens - runStart.ObservedTokens
				dReqs := runEnd.ObservedRequests - runStart.ObservedRequests
				if dFrac > 0 && dReqs > 0 && dTok > 0 {
					segDelta += dFrac
					segCost += dCost
					segTokens += dTok
					segReqs += dReqs
					if (runEnd.UnpricedRequests-runStart.UnpricedRequests) != 0 || dCost < 0 {
						segComplete = false
					}
				}
				if i < len(points) {
					runStart = points[i]
				}
			}
		}

		if segDelta >= 0.01 && segReqs >= 3 && segTokens > 0 && segComplete && segCost > 0 {
			estUsd = segCost / segDelta
			hasEst = true
			effDelta, effReqs, effCost = segDelta, segReqs, segCost
		} else if !hasRemoteGap && !historyRegressed && delta >= 0.01 && currentCp.ObservedRequests >= 3 && currentCp.ObservedTokens > 0 && currentCp.UnpricedRequests == 0 && currentCp.ObservedCost > 0 {
			estUsd = currentCp.ObservedCost / delta
			hasEst = true
		}
	}

	prior := agPriorTierBudgetUsd(tier, period)
	confidence := "prior"
	source := "prior"
	predicted := prior

	if hasEst {
		clamped := math.Max(prior*0.35, math.Min(prior*3.0, estUsd))
		predicted = clamped
		source = "calibrated"
		switch {
		case effDelta >= 0.10 && effReqs >= 15:
			confidence = "high"
		case effDelta >= 0.05 && effReqs >= 8:
			confidence = "medium"
		default:
			confidence = "low"
		}
		if allowWriteMemory && (confidence == "high" || confidence == "medium") {
			mem := t.memories[historyID]
			nextBudget := clamped
			if mem.BudgetUsd > 0 {
				nextBudget = 0.7*clamped + 0.3*mem.BudgetUsd
			}
			t.memories[historyID] = agCalibratedMemory{BudgetUsd: nextBudget, UpdatedAt: nowMs, Confidence: confidence}
		}
	} else if mem, ok := t.memories[historyID]; ok && mem.BudgetUsd > 0 {
		predicted = math.Max(prior*0.4, math.Min(prior*2.5, mem.BudgetUsd))
		source = "ewma"
		confidence = "medium"
	}

	var expectedPace *float64
	if period == "weekly" && resetMs > nowMs {
		remRatio := float64(resetMs-nowMs) / float64(agSevenDaysMs)
		if remRatio < 0 {
			remRatio = 0
		}
		if remRatio > 1 {
			remRatio = 1
		}
		v := math.Round(remRatio*1000) / 10
		expectedPace = &v
	}

	return model.AGBucketEstimate{
		BucketKey:         b.Key,
		PoolKey:           poolKey,
		Period:            period,
		Label:             b.Label,
		RemainingFraction: frac,
		CycleStartMs:      cycleStartMs,
		ResetTimeMs:       resetMs,
		PredictedTotalUsd: math.Round(predicted*100) / 100,
		RemainingUsd:      math.Round(predicted*frac*100) / 100,
		ObservedCostUsd:   math.Round(effCost*10000) / 10000,
		ObservedTokens:    currentCp.ObservedTokens,
		ObservedRequests:  effReqs,
		Confidence:        confidence,
		Source:            source,
		HasRemoteGap:      hasRemoteGap,
		ExpectedPacePct:   expectedPace,
	}, hasRemoteGap, remoteGapLocked
}

// EstimateBuckets 只读估算某账号当前所有配额桶的预测总额与剩余估值（不写盘）。
func (t *agQuotaTracker) EstimateBuckets(
	acc model.StoredAntigravityAccount,
	events []model.AGUsageEvent,
	rates []model.AGPricingRate,
	pricingMode string,
	nowMs int64,
) []model.AGBucketEstimate {
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	email := normalizeAGEmail(acc.Email)
	tier := ""
	var buckets []model.AntigravityQuotaBucket
	if acc.Quota != nil {
		tier = acc.Quota.SubscriptionTier
		buckets = acc.Quota.Buckets
	}
	t.mu.RLock()
	defer t.mu.RUnlock()

	if len(buckets) == 0 {
		priorW := agPriorTierBudgetUsd(tier, "weekly")
		prior5h := agPriorTierBudgetUsd(tier, "5h")
		return []model.AGBucketEstimate{
			{BucketKey: "gemini:5h", PoolKey: "gemini", Period: "5h", Label: "Gemini · 5h", RemainingFraction: 1, CycleStartMs: nowMs - agFiveHoursMs, PredictedTotalUsd: prior5h, RemainingUsd: prior5h, Confidence: "prior", Source: "prior"},
			{BucketKey: "gemini:weekly", PoolKey: "gemini", Period: "weekly", Label: "Gemini · Weekly", RemainingFraction: 1, CycleStartMs: nowMs - agSevenDaysMs, PredictedTotalUsd: priorW, RemainingUsd: priorW, Confidence: "prior", Source: "prior"},
		}
	}

	out := make([]model.AGBucketEstimate, 0, len(buckets))
	for _, b := range buckets {
		poolKey := agBucketPoolKey(b.Group, b.Key)
		if poolKey == "" {
			continue
		}
		period := strings.ToLower(strings.TrimSpace(b.Period))
		if period != "weekly" && period != "5h" {
			if strings.Contains(strings.ToLower(b.Key), "weekly") {
				period = "weekly"
			} else {
				period = "5h"
			}
		}
		windowMs := int64(agFiveHoursMs)
		if period == "weekly" {
			windowMs = agSevenDaysMs
		}
		frac := agBucketFraction(b)
		resetMs := b.ResetAt
		if resetMs > 0 && resetMs <= nowMs {
			frac = 1.0
		}
		cycleStartMs := nowMs - windowMs
		if resetMs > nowMs {
			cycleStartMs = resetMs - windowMs
		}
		historyID := email + "::" + b.Key

		var obsCost float64
		var obsTokens int64
		obsReqs, unpriced := 0, 0
		for _, ev := range events {
			if agRequestPoolKey(ev.Model) != poolKey {
				continue
			}
			if normalizeAGEmail(ev.AccountEmail) != email {
				continue
			}
			billed := agBilledAtMs(ev)
			if billed <= cycleStartMs || billed > nowMs {
				continue
			}
			if c, ok := estimateAGEventCost(ev, rates, pricingMode); ok {
				obsCost += c
			} else {
				unpriced++
			}
			obsTokens += ev.InputTokens + ev.CacheReadTokens + ev.OutputTokens
			obsReqs++
		}
		currentCp := agQuotaCheckpoint{
			AtMs: nowMs, Fraction: frac, ObservedCost: obsCost,
			ObservedTokens: obsTokens, ObservedRequests: obsReqs,
			UnpricedRequests: unpriced, PricingMode: pricingMode,
		}
		var cps []agQuotaCheckpoint
		remoteLocked := false
		for i := range t.samples {
			if t.samples[i].ID == historyID && resetMs > 0 && absInt64(t.samples[i].ResetTimeMs-resetMs) <= agResetTimeJitterMs {
				cps = t.samples[i].Checkpoints
				remoteLocked = t.samples[i].RemoteGapLocked
				break
			}
		}
		est, _, _ := t.computeBucketEstimateLocked(
			historyID, tier, b, poolKey, period,
			frac, cycleStartMs, resetMs, nowMs,
			currentCp, cps, remoteLocked, false,
		)
		out = append(out, est)
	}
	sort.Slice(out, func(i, j int) bool {
		return agBucketOrder(out[i].BucketKey) < agBucketOrder(out[j].BucketKey)
	})
	return out
}

// BudgetForPool 返回某账号某池的 5h 与 Weekly 估算容量（优先校准/EWMA，兜底套餐先验）。
func (t *agQuotaTracker) BudgetForPool(email, tier, poolKey string) (budget5h, budgetWeekly float64) {
	return t.BudgetForPoolWithMode(email, tier, poolKey, "auto")
}

// BudgetForPoolWithMode 按指定预算来源口径（auto / ewma_prior / prior_only）返回某账号某池的 5h 与 Weekly 容量。
func (t *agQuotaTracker) BudgetForPoolWithMode(email, tier, poolKey, budgetMode string) (budget5h, budgetWeekly float64) {
	norm := normalizeAGEmail(email)
	prior5h := agPriorTierBudgetUsd(tier, "5h")
	priorW := agPriorTierBudgetUsd(tier, "weekly")
	budget5h, budgetWeekly = prior5h, priorW
	if norm == "" || strings.EqualFold(strings.TrimSpace(budgetMode), "prior_only") {
		return
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	if mem, ok := t.memories[norm+"::"+poolKey+":5h"]; ok && mem.BudgetUsd > 0 {
		budget5h = math.Max(prior5h*0.4, math.Min(prior5h*2.5, mem.BudgetUsd))
	}
	if mem, ok := t.memories[norm+"::"+poolKey+":weekly"]; ok && mem.BudgetUsd > 0 {
		budgetWeekly = math.Max(priorW*0.4, math.Min(priorW*2.5, mem.BudgetUsd))
	}
	return
}

// ResolveBucketBudget 按「本周期实测校准（低置信度阻尼融合）→ 跨周期 EWMA → 套餐先验」或指定模式解析单桶 100% 容量预算。
func (t *agQuotaTracker) ResolveBucketBudget(
	email, tier string,
	b model.AntigravityQuotaBucket,
	poolKey, period string,
	cycleStartMs, resetMs, nowMs int64,
	obsCost float64,
	obsTokens int64,
	obsReqs, unpriced int,
	pricingMode string,
	budgetMode string,
) (budgetUsd float64, source, confidence string) {
	norm := normalizeAGEmail(email)
	prior := agPriorTierBudgetUsd(tier, period)
	mode := strings.ToLower(strings.TrimSpace(budgetMode))
	if norm == "" || mode == "prior_only" {
		return prior, "prior", "prior"
	}
	historyID := norm + "::" + b.Key
	t.mu.RLock()
	defer t.mu.RUnlock()
	if mode != "ewma_prior" {
		frac := agBucketFraction(b)
		if resetMs > 0 && resetMs <= nowMs {
			frac = 1.0
		}
		currentCp := agQuotaCheckpoint{
			AtMs: nowMs, Fraction: frac, ObservedCost: obsCost,
			ObservedTokens: obsTokens, ObservedRequests: obsReqs,
			UnpricedRequests: unpriced, PricingMode: pricingMode,
		}
		var cps []agQuotaCheckpoint
		remoteLocked := false
		for i := range t.samples {
			if t.samples[i].ID == historyID && resetMs > 0 && absInt64(t.samples[i].ResetTimeMs-resetMs) <= agResetTimeJitterMs {
				cps = t.samples[i].Checkpoints
				remoteLocked = t.samples[i].RemoteGapLocked
				break
			}
		}
		est, _, _ := t.computeBucketEstimateLocked(
			historyID, tier, b, poolKey, period,
			frac, cycleStartMs, resetMs, nowMs,
			currentCp, cps, remoteLocked, false,
		)
		if est.Source == "calibrated" && est.PredictedTotalUsd > 0 {
			if est.Confidence == "high" || est.Confidence == "medium" {
				return est.PredictedTotalUsd, "calibrated", est.Confidence
			}
			// low 置信度小样本：与 EWMA 或先验按 50/50 阻尼融合，防初期抖动
			baseline := prior
			if mem, ok := t.memories[historyID]; ok && mem.BudgetUsd > 0 {
				baseline = math.Max(prior*0.4, math.Min(prior*2.5, mem.BudgetUsd))
			}
			blended := math.Round(((0.5*est.PredictedTotalUsd)+(0.5*baseline))*100) / 100
			return blended, "calibrated", "low"
		}
	}
	if mem, ok := t.memories[historyID]; ok && mem.BudgetUsd > 0 {
		clamped := math.Round(math.Max(prior*0.4, math.Min(prior*2.5, mem.BudgetUsd))*100) / 100
		return clamped, "ewma", model.NonEmptyOr(mem.Confidence, "medium")
	}
	return prior, "prior", "prior"
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
