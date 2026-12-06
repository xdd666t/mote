package automation

import (
	"math"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/core/logging"
	"mote/backend/internal/feature/aihub/usage"
	"mote/backend/internal/feature/aihub/model"
)

// LiveQuotaWindowMeta 别名引用 model.LiveQuotaWindowMeta。
type liveReconcileRecord struct {
	AtMs               int64
	CorrectionDeltaPct float64
	Kind               string
}

type liveWindowProjection struct {
	SourceAnchorAtMs  int64
	SourceAnchorPct   int
	SourceResetAtMs   int64
	ProjectedPct      int
	ProjectedFraction float64
	Meta              model.LiveQuotaWindowMeta
	ComputedAtMs      int64
}

type liveQuotaManager struct {
	mu           sync.RWMutex
	reconciles   map[string]liveReconcileRecord  // platform::accountID::bucketKey -> last reconcile
	agWindows    map[string]liveWindowProjection // antigravity::accountID::bucketKey -> cached live projection
	codexWindows map[string]liveWindowProjection // codex::accountID::bucketKey -> cached live projection
	logMu        sync.Mutex
	logPath      string
	logger       *logging.Logger
}

func newLiveQuotaManager() *liveQuotaManager {
	return &liveQuotaManager{
		reconciles:   make(map[string]liveReconcileRecord),
		agWindows:    make(map[string]liveWindowProjection),
		codexWindows: make(map[string]liveWindowProjection),
	}
}

func liveWindowKey(platformID, accountID, bucketKey string) string {
	return platformID + "::" + accountID + "::" + bucketKey
}

func resolveAGQuotaAnchorAtMs(acc model.StoredAntigravityAccount) int64 {
	if acc.Quota != nil && acc.Quota.UpdatedAt > 0 {
		return acc.Quota.UpdatedAt
	}
	return acc.LastRefreshedAt
}

func resolveCodexQuotaAnchorAtMs(acc model.StoredCodexAccount) int64 {
	if acc.Quota != nil && acc.Quota.UpdatedAt > 0 {
		return acc.Quota.UpdatedAt
	}
	return acc.LastRefreshedAt
}

func normalizeAGBucketPeriod(b model.AntigravityQuotaBucket) string {
	period := strings.ToLower(strings.TrimSpace(b.Period))
	if period == "weekly" || period == "5h" {
		return period
	}
	if strings.Contains(strings.ToLower(b.Key), "weekly") {
		return "weekly"
	}
	return "5h"
}

// projectWindowQuota 无状态纯函数：以远端权威锚点（或跨过 ResetAt 后的虚拟 100% 起点）为基础，
// 扣除锚点后本机新增消费，执行单调防抖取整与可配置安全封底（远端基准本就为 0% 时保持 0%）。
func projectWindowQuota(
	anchorFrac float64,
	anchorPct int,
	anchorAtMs, resetAtMs, nowMs int64,
	deltaCost float64,
	deltaReqs, unpricedReqs int,
	budgetUsd float64,
	budgetSrc, budgetConf string,
	lastRec *liveReconcileRecord,
	floorClampPct int,
	crossResetVirtualAnchor bool,
) (int, float64, model.LiveQuotaWindowMeta) {
	anchorFrac = clampFloat(anchorFrac, 0, 1)
	anchorPct = clampQuotaInt(anchorPct)
	if floorClampPct < 0 {
		floorClampPct = 0
	} else if floorClampPct > 10 {
		floorClampPct = 10
	}
	anchorFromReset := crossResetVirtualAnchor && resetAtMs > 0 && nowMs >= resetAtMs && anchorAtMs < resetAtMs

	effAnchorFrac := anchorFrac
	effAnchorPct := anchorPct
	effAnchorAtMs := anchorAtMs
	if anchorFromReset {
		effAnchorFrac = 1.0
		effAnchorPct = 100
		effAnchorAtMs = resetAtMs
	}

	meta := model.LiveQuotaWindowMeta{
		Projected:        false,
		AnchorPercentage: effAnchorPct,
		AnchorFraction:   math.Round(effAnchorFrac*10000) / 10000,
		AnchorAtMs:       effAnchorAtMs,
		AnchorFromReset:  anchorFromReset,
		DeltaCostUsd:     math.Round(math.Max(0, deltaCost)*10000) / 10000,
		DeltaRequests:    deltaReqs,
		BudgetUsd:        math.Round(math.Max(0, budgetUsd)*100) / 100,
		BudgetSource:     model.NonEmptyOr(budgetSrc, "prior"),
		BudgetConfidence: model.NonEmptyOr(budgetConf, "prior"),
		UnpricedRequests: unpricedReqs,
	}
	if lastRec != nil && lastRec.AtMs > 0 {
		meta.LastReconciledAtMs = lastRec.AtMs
		meta.LastCorrectionDeltaPct = lastRec.CorrectionDeltaPct
		meta.LastReconcileKind = lastRec.Kind
	}

	if deltaCost <= 0 || budgetUsd <= 0 {
		return effAnchorPct, effAnchorFrac, meta
	}

	estDropPct := (deltaCost / budgetUsd) * 100.0
	meta.EstimatedDropPct = math.Round(estDropPct*100) / 100

	if effAnchorPct <= 0 {
		return 0, 0, meta
	}

	floorPct := floorClampPct
	floorFrac := float64(floorPct) / 100.0
	rawFrac := effAnchorFrac - (estDropPct / 100.0)
	projFrac := rawFrac
	floorClamped := false
	if floorPct > 0 {
		if projFrac <= floorFrac {
			projFrac = floorFrac
			floorClamped = true
		}
	} else if projFrac < 0 {
		projFrac = 0
	}
	if projFrac > effAnchorFrac {
		projFrac = effAnchorFrac
	}

	projPct := int(math.Floor(effAnchorFrac*100.0 - estDropPct + 0.5))
	if floorPct > 0 {
		if projPct <= floorPct {
			projPct = floorPct
			floorClamped = true
		}
	} else if projPct < 0 {
		projPct = 0
	}
	if projPct > effAnchorPct {
		projPct = effAnchorPct
	}

	meta.Projected = true
	meta.FloorClamped = floorClamped
	return projPct, math.Round(projFrac*10000) / 10000, meta
}

// classifyReconcileOutcome 对比远端刷新前的实时推算值与远端返回真实值，
// 利用跨端消耗只会使真实跌幅异常偏大的物理不对称性识别纯跨端断层与并发双端大跳水，阻断污染校准记忆。
func classifyReconcileOutcome(
	prevAnchorFrac, prevProjectedFrac, nextFrac float64,
	prevResetAt, nextResetAt int64,
	deltaReqs int,
) (kind string, correctionDeltaPct float64, suppressMemoryWrite bool) {
	prevAnchorFrac = clampFloat(prevAnchorFrac, 0, 1)
	prevProjectedFrac = clampFloat(prevProjectedFrac, 0, 1)
	nextFrac = clampFloat(nextFrac, 0, 1)
	correctionDeltaPct = math.Round((nextFrac-prevProjectedFrac)*10000) / 100

	if (prevResetAt > 0 && nextResetAt > prevResetAt+usage.AGResetTimeJitterMs) || (nextFrac-prevAnchorFrac >= 0.05) {
		return "reset_aligned", correctionDeltaPct, false
	}

	realDrop := prevAnchorFrac - nextFrac
	if deltaReqs == 0 && realDrop >= 0.005 {
		return "remote_gap", correctionDeltaPct, true
	}

	estDrop := math.Max(0, prevAnchorFrac-prevProjectedFrac)
	if deltaReqs > 0 && realDrop >= 0.05 && realDrop > math.Max(estDrop*2.5, estDrop+0.08) {
		return "suspected_remote_gap", correctionDeltaPct, true
	}

	return "aligned", correctionDeltaPct, false
}

func (m *liveQuotaManager) lastReconcile(key string) *liveReconcileRecord {
	m.mu.RLock()
	rec, ok := m.reconciles[key]
	m.mu.RUnlock()
	if !ok {
		return nil
	}
	cp := rec
	return &cp
}

func (m *liveQuotaManager) setReconcile(key string, rec liveReconcileRecord) {
	m.mu.Lock()
	m.reconciles[key] = rec
	m.mu.Unlock()
}

func (m *liveQuotaManager) getAGWindow(accountID, bucketKey string) (liveWindowProjection, bool) {
	m.mu.RLock()
	v, ok := m.agWindows[liveWindowKey(model.PlatformAntigravity, accountID, bucketKey)]
	m.mu.RUnlock()
	return v, ok
}

func (m *liveQuotaManager) getCodexWindow(accountID, bucketKey string) (liveWindowProjection, bool) {
	m.mu.RLock()
	v, ok := m.codexWindows[liveWindowKey(model.PlatformCodex, accountID, bucketKey)]
	m.mu.RUnlock()
	return v, ok
}

func liveWindowMeaningfullyChanged(prev liveWindowProjection, hadPrev bool, next liveWindowProjection) bool {
	if !hadPrev {
		return next.Meta.Projected || next.Meta.AnchorFromReset
	}
	if prev.ProjectedPct != next.ProjectedPct ||
		prev.Meta.Projected != next.Meta.Projected ||
		prev.Meta.AnchorFromReset != next.Meta.AnchorFromReset ||
		prev.Meta.FloorClamped != next.Meta.FloorClamped ||
		prev.Meta.DeltaRequests != next.Meta.DeltaRequests {
		return true
	}
	return math.Abs(prev.Meta.DeltaCostUsd-next.Meta.DeltaCostUsd) >= 0.05
}

// ReconcileAG 在 Antigravity 拿到新一轮远端权威快照时，计算与前序实时推算的偏差并输出需阻断 EWMA 写入的跨端异常桶集合。
func (m *liveQuotaManager) ReconcileAG(
	acc model.StoredAntigravityAccount,
	prevQuota *model.AntigravityQuota,
	prevAnchorAtMs int64,
	events []model.AGUsageEvent,
	rates []model.AGPricingRate,
	pricingMode string,
	tracker *usage.AGQuotaTracker,
	nowMs int64,
	strat model.QuotaRefreshStrategySettings,
) map[string]bool {
	suppress := make(map[string]bool)
	if m == nil || acc.Quota == nil || prevQuota == nil || len(acc.Quota.Buckets) == 0 {
		return suppress
	}
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	prevByKey := make(map[string]model.AntigravityQuotaBucket, len(prevQuota.Buckets))
	for _, b := range prevQuota.Buckets {
		prevByKey[b.Key] = b
	}
	email := usage.NormalizeAGEmail(acc.Email)
	tier := model.NonEmptyOr(acc.Quota.SubscriptionTier, prevQuota.SubscriptionTier)
	if prevAnchorAtMs <= 0 {
		if prevQuota.UpdatedAt > 0 {
			prevAnchorAtMs = prevQuota.UpdatedAt
		} else {
			prevAnchorAtMs = nowMs
		}
	}

	for _, nextB := range acc.Quota.Buckets {
		prevB, ok := prevByKey[nextB.Key]
		if !ok {
			continue
		}
		poolKey := usage.AGBucketPoolKey(nextB.Group, nextB.Key)
		if poolKey == "" {
			continue
		}
		period := normalizeAGBucketPeriod(nextB)
		prevAnchorFrac := usage.AGBucketFraction(prevB)
		prevAnchorPct := clampQuotaInt(prevB.Percentage)
		effAnchorAt := prevAnchorAtMs
		if strat.CrossResetVirtualAnchor && prevB.ResetAt > 0 && nowMs >= prevB.ResetAt && prevAnchorAtMs < prevB.ResetAt {
			effAnchorAt = prevB.ResetAt
		}
		deltaCost, deltaReqs, unpriced := sumAGPoolDelta(events, email, poolKey, effAnchorAt, nowMs, rates, pricingMode)

		// 优先使用刷新前已缓存的同锚点投影，若无则用同一纯函数即时还原刷新前推算值
		wKey := liveWindowKey(model.PlatformAntigravity, acc.ID, nextB.Key)
		prevProjFrac := prevAnchorFrac
		usedBudgetUsd := 0.0
		usedBudgetSrc := "prior"
		if cached, ok := m.getAGWindow(acc.ID, nextB.Key); ok && cached.SourceAnchorAtMs == prevAnchorAtMs && cached.SourceAnchorPct == prevAnchorPct {
			prevProjFrac = cached.ProjectedFraction
			usedBudgetUsd = cached.Meta.BudgetUsd
			usedBudgetSrc = cached.Meta.BudgetSource
		} else if deltaCost > 0 && tracker != nil {
			b5, bW := tracker.BudgetForPoolWithMode(email, tier, poolKey, strat.BudgetSourceMode)
			bud := b5
			if period == "weekly" {
				bud = bW
			}
			usedBudgetUsd = bud
			usedBudgetSrc = "ewma"
			_, prevProjFrac, _ = projectWindowQuota(prevAnchorFrac, prevAnchorPct, prevAnchorAtMs, prevB.ResetAt, nowMs, deltaCost, deltaReqs, unpriced, bud, "ewma", "medium", nil, strat.FloorClampPct, strat.CrossResetVirtualAnchor)
		}

		nextFrac := usage.AGBucketFraction(nextB)
		kind, corrPct, blockMem := classifyReconcileOutcome(prevAnchorFrac, prevProjFrac, nextFrac, prevB.ResetAt, nextB.ResetAt, deltaReqs)
		m.setReconcile(wKey, liveReconcileRecord{
			AtMs:               nowMs,
			CorrectionDeltaPct: corrPct,
			Kind:               kind,
		})
		suppressed := strat.RemoteGapAntiPollution && blockMem
		if suppressed {
			suppress[nextB.Key] = true
		}
		m.logReconcile(strat.LocalCalcDebugLog, model.PlatformAntigravity, acc.ID, email, tier, nextB.Key, pricingMode, strat.BudgetSourceMode,
			prevAnchorPct, prevAnchorFrac, prevAnchorAtMs, nextB.ResetAt, nowMs, prevProjFrac, nextFrac, clampQuotaInt(nextB.Percentage),
			deltaCost, deltaReqs, unpriced, usedBudgetUsd, usedBudgetSrc, kind, corrPct, suppressed)
	}
	return suppress
}

// ReconcileCodex 在 Codex 拿到新一轮远端权威快照时，计算 5h / 7d 窗口校准偏差并返回需阻断 EWMA 写入的窗口标记。
func (m *liveQuotaManager) ReconcileCodex(
	acc model.StoredCodexAccount,
	prevQuota *model.CodexQuota,
	prevAnchorAtMs int64,
	events []model.AGUsageEvent,
	rates []model.AGPricingRate,
	pricingMode string,
	cal *usage.PlatformQuotaCalibrator,
	nowMs int64,
	strat model.QuotaRefreshStrategySettings,
) (suppress5h, suppressWeekly bool) {
	if m == nil || acc.Quota == nil || prevQuota == nil || acc.AuthMode == "apikey" {
		return false, false
	}
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	if prevAnchorAtMs <= 0 {
		if prevQuota.UpdatedAt > 0 {
			prevAnchorAtMs = prevQuota.UpdatedAt
		} else {
			prevAnchorAtMs = nowMs
		}
	}
	acctKey := usage.CodexAccountUsageKey(acc)
	tier := model.NonEmptyOr(acc.PlanType, "FREE")

	reconcileOne := func(bucketKey, period string, prevPct, nextPct int, prevReset, nextReset int64) bool {
		prevAnchorFrac := clampFloat(float64(prevPct)/100.0, 0, 1)
		nextFrac := clampFloat(float64(nextPct)/100.0, 0, 1)
		effAnchorAt := prevAnchorAtMs
		if strat.CrossResetVirtualAnchor && prevReset > 0 && nowMs >= prevReset && prevAnchorAtMs < prevReset {
			effAnchorAt = prevReset
		}
		deltaCost, deltaReqs, unpriced := sumPlatformAccountDelta(model.PlatformCodex, events, acctKey, effAnchorAt, nowMs, rates, pricingMode)

		wKey := liveWindowKey(model.PlatformCodex, acc.ID, bucketKey)
		prevProjFrac := prevAnchorFrac
		usedBudgetUsd := 0.0
		usedBudgetSrc := "prior"
		if cached, ok := m.getCodexWindow(acc.ID, bucketKey); ok && cached.SourceAnchorAtMs == prevAnchorAtMs && cached.SourceAnchorPct == clampQuotaInt(prevPct) {
			prevProjFrac = cached.ProjectedFraction
			usedBudgetUsd = cached.Meta.BudgetUsd
			usedBudgetSrc = cached.Meta.BudgetSource
		} else if deltaCost > 0 {
			bud := usage.CodexPriorBudgetUsd(tier, period)
			if cal != nil {
				bud, usedBudgetSrc, _ = cal.ResolveBucketBudget(usage.GenericQuotaBucketInput{
					HistoryID: "codex::" + acctKey + "::" + bucketKey, BucketKey: bucketKey, PoolKey: "codex",
					Period: period, RemainingFraction: prevAnchorFrac, ResetTimeMs: prevReset, PriorBudgetUsd: bud,
				}, 0, 0, 0, 0, nowMs, strat.BudgetSourceMode)
			}
			usedBudgetUsd = bud
			_, prevProjFrac, _ = projectWindowQuota(prevAnchorFrac, prevPct, prevAnchorAtMs, prevReset, nowMs, deltaCost, deltaReqs, unpriced, bud, usedBudgetSrc, "medium", nil, strat.FloorClampPct, strat.CrossResetVirtualAnchor)
		}

		kind, corrPct, blockMem := classifyReconcileOutcome(prevAnchorFrac, prevProjFrac, nextFrac, prevReset, nextReset, deltaReqs)
		m.setReconcile(wKey, liveReconcileRecord{
			AtMs:               nowMs,
			CorrectionDeltaPct: corrPct,
			Kind:               kind,
		})
		suppressed := strat.RemoteGapAntiPollution && blockMem
		m.logReconcile(strat.LocalCalcDebugLog, model.PlatformCodex, acc.ID, acctKey, tier, bucketKey, pricingMode, strat.BudgetSourceMode,
			clampQuotaInt(prevPct), prevAnchorFrac, prevAnchorAtMs, nextReset, nowMs, prevProjFrac, nextFrac, clampQuotaInt(nextPct),
			deltaCost, deltaReqs, unpriced, usedBudgetUsd, usedBudgetSrc, kind, corrPct, suppressed)
		return suppressed
	}

	if prevQuota.HourlyPresent && acc.Quota.HourlyPresent {
		suppress5h = reconcileOne("codex:5h", "5h", prevQuota.HourlyPercentage, acc.Quota.HourlyPercentage, prevQuota.HourlyResetAt, acc.Quota.HourlyResetAt)
	}
	if prevQuota.WeeklyPresent && acc.Quota.WeeklyPresent {
		suppressWeekly = reconcileOne("codex:weekly", "weekly", prevQuota.WeeklyPercentage, acc.Quota.WeeklyPercentage, prevQuota.WeeklyResetAt, acc.Quota.WeeklyResetAt)
	}
	return suppress5h, suppressWeekly
}

func sumAGPoolDelta(events []model.AGUsageEvent, normEmail, poolKey string, afterMs, nowMs int64, rates []model.AGPricingRate, pricingMode string) (cost float64, reqs, unpriced int) {
	if normEmail == "" || poolKey == "" {
		return 0, 0, 0
	}
	for _, ev := range events {
		if usage.NormalizeAGEmail(ev.AccountEmail) != normEmail {
			continue
		}
		if usage.AGRequestPoolKey(ev.Model) != poolKey {
			continue
		}
		billed := usage.AGBilledAtMs(ev)
		if billed <= afterMs || (nowMs > 0 && billed > nowMs) {
			continue
		}
		if ev.InputTokens+ev.CacheReadTokens+ev.OutputTokens <= 0 {
			continue
		}
		if ev.CostUsd != nil && *ev.CostUsd > 0 {
			cost += *ev.CostUsd
		} else if c, ok := usage.EstimateAGEventCost(ev, rates, pricingMode); ok && c > 0 {
			cost += c
		} else if ev.Status != "error" {
			unpriced++
		}
		reqs++
	}
	return cost, reqs, unpriced
}

func sumPlatformAccountDelta(platformID string, events []model.AGUsageEvent, acctKey string, afterMs, nowMs int64, rates []model.AGPricingRate, pricingMode string) (cost float64, reqs, unpriced int) {
	if acctKey == "" {
		return 0, 0, 0
	}
	for _, ev := range events {
		if usage.NormalizePlatformAccountKey(ev.AccountEmail) != acctKey {
			continue
		}
		if ev.TimestampMs <= afterMs || (nowMs > 0 && ev.TimestampMs > nowMs) {
			continue
		}
		if ev.InputTokens+ev.CacheReadTokens+ev.OutputTokens <= 0 {
			continue
		}
		if ev.CostUsd != nil && *ev.CostUsd > 0 {
			cost += *ev.CostUsd
		} else if c, ok := usage.EstimatePlatformEventCost(platformID, ev, rates, pricingMode); ok && c > 0 {
			cost += c
		} else if ev.Status != "error" {
			unpriced++
		}
		reqs++
	}
	return cost, reqs, unpriced
}

// applyLiveProjectionsToPublic 仅在构造公开快照视图时叠加内存实时外推投影，不修改任何持久化存储。
func (m *liveQuotaManager) applyLiveProjectionsToPublic(
	enabled, agEnabled, codexEnabled bool,
	agPublic []model.AntigravityAccountRecord,
	codexPublic []model.CodexAccountRecord,
) {
	if m == nil || !enabled || (!agEnabled && !codexEnabled) {
		return
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	if agEnabled {
		for i := range agPublic {
			q := agPublic[i].Quota
			if q == nil || len(q.Buckets) == 0 || q.IsForbidden {
				continue
			}
			anchorAt := q.UpdatedAt
			if anchorAt <= 0 {
				anchorAt = agPublic[i].LastRefreshedAt
			}
			for j := range q.Buckets {
				b := &q.Buckets[j]
				proj, ok := m.agWindows[liveWindowKey(model.PlatformAntigravity, agPublic[i].ID, b.Key)]
				if !ok {
					continue
				}
				// 防陈旧覆写：仅当投影依据的权威锚点与当前账号一致时才应用
				if proj.SourceAnchorAtMs != anchorAt || proj.SourceAnchorPct != clampQuotaInt(b.Percentage) || proj.SourceResetAtMs != b.ResetAt {
					continue
				}
				metaCopy := proj.Meta
				b.Live = &metaCopy
				if proj.Meta.Projected {
					b.Percentage = proj.ProjectedPct
					f := proj.ProjectedFraction
					b.RemainingFraction = &f
					// Exhausted 严格保留远端权威语义（远端未耗尽时不因估算误标 exhausted）
					b.Exhausted = proj.Meta.AnchorPercentage <= 0
				}
			}
		}
	}

	if codexEnabled {
		for i := range codexPublic {
			if codexPublic[i].AuthMode == "apikey" || codexPublic[i].Quota == nil {
				continue
			}
			q := codexPublic[i].Quota
			anchorAt := q.UpdatedAt
			if anchorAt <= 0 {
				anchorAt = codexPublic[i].LastRefreshedAt
			}
			if q.HourlyPresent {
				if proj, ok := m.codexWindows[liveWindowKey(model.PlatformCodex, codexPublic[i].ID, "codex:5h")]; ok &&
					proj.SourceAnchorAtMs == anchorAt && proj.SourceAnchorPct == clampQuotaInt(q.HourlyPercentage) && proj.SourceResetAtMs == q.HourlyResetAt {
					metaCopy := proj.Meta
					q.HourlyLive = &metaCopy
					if proj.Meta.Projected {
						q.HourlyPercentage = proj.ProjectedPct
					}
				}
			}
			if q.WeeklyPresent {
				if proj, ok := m.codexWindows[liveWindowKey(model.PlatformCodex, codexPublic[i].ID, "codex:weekly")]; ok &&
					proj.SourceAnchorAtMs == anchorAt && proj.SourceAnchorPct == clampQuotaInt(q.WeeklyPercentage) && proj.SourceResetAtMs == q.WeeklyResetAt {
					metaCopy := proj.Meta
					q.WeeklyLive = &metaCopy
					if proj.Meta.Projected {
						q.WeeklyPercentage = proj.ProjectedPct
					}
				}
			}
		}
	}
}
