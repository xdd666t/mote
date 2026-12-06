package usage

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"mote/backend/internal/core/persistence"

	"mote/backend/internal/feature/aihub/model"
)

const (
	platformMaxQuotaSamples  = 160
	kiroMaxLedgerEntries     = 600
	kiroLedgerRetentionMs    = 90 * 24 * 60 * 60 * 1000
	kiroLedgerMinRecordGapMs = 60 * 1000
)

type genericQuotaBucketInput struct {
	HistoryID         string
	BucketKey         string
	PoolKey           string
	Period            string // "5h" | "weekly" | "monthly" | "cycle"
	Label             string
	RemainingFraction float64
	ResetTimeMs       int64
	WindowMs          int64
	PriorBudgetUsd    float64
}

// platformQuotaCalibrator 为 Codex / Qoder / Trae / WorkBuddy 提供统一的分段防 RemoteGap 配额校准与跨周期 EWMA 记忆。
type platformQuotaCalibrator struct {
	mu       sync.RWMutex
	path     string
	samples  []agQuotaSampleRecord
	memories map[string]agCalibratedMemory
}

func newPlatformQuotaCalibrator(cacheDir string) *platformQuotaCalibrator {
	p := ""
	if cacheDir != "" {
		p = filepath.Join(cacheDir, "platform_calibration_v1.json")
	}
	c := &platformQuotaCalibrator{
		path:     p,
		memories: make(map[string]agCalibratedMemory),
	}
	c.loadFromDisk()
	return c
}

func (c *platformQuotaCalibrator) loadFromDisk() {
	if c.path == "" {
		return
	}
	raw, err := readFileLimited(c.path, 4*1024*1024)
	if err != nil {
		return
	}
	var disk agTrackerDisk
	if json.Unmarshal(raw, &disk) == nil {
		c.samples = disk.Samples
		if disk.Memories != nil {
			c.memories = disk.Memories
		}
	}
}

func (c *platformQuotaCalibrator) saveLocked() {
	if c.path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(c.path), 0o700)
	if b, err := json.Marshal(agTrackerDisk{Samples: c.samples, Memories: c.memories}); err == nil {
		_ = persistence.AtomicWriteFile(c.path, b, 0o600)
	}
}

func computeGenericBucketEstimate(
	in genericQuotaBucketInput,
	cycleStartMs, nowMs int64,
	currentCp agQuotaCheckpoint,
	checkpoints []agQuotaCheckpoint,
	remoteGapLocked bool,
	memories map[string]agCalibratedMemory,
	allowWriteMemory bool,
) (model.AGBucketEstimate, bool, bool) {
	frac := clampFloat(in.RemainingFraction, 0, 1)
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

	prior := in.PriorBudgetUsd
	if prior <= 0 {
		prior = 50.0
	}
	confidence := "prior"
	source := "prior"
	predicted := prior
	if hasEst {
		clamped := math.Max(prior*0.25, math.Min(prior*4.0, estUsd))
		predicted = clamped
		source = "calibrated"
		switch {
		case effDelta >= 0.10 && effReqs >= 12:
			confidence = "high"
		case effDelta >= 0.05 && effReqs >= 6:
			confidence = "medium"
		default:
			confidence = "low"
		}
		if allowWriteMemory && (confidence == "high" || confidence == "medium") {
			mem := memories[in.HistoryID]
			nextBudget := clamped
			if mem.BudgetUsd > 0 {
				nextBudget = 0.7*clamped + 0.3*mem.BudgetUsd
			}
			memories[in.HistoryID] = agCalibratedMemory{BudgetUsd: nextBudget, UpdatedAt: nowMs, Confidence: confidence}
		}
	} else if mem, ok := memories[in.HistoryID]; ok && mem.BudgetUsd > 0 {
		predicted = math.Max(prior*0.3, math.Min(prior*3.0, mem.BudgetUsd))
		source = "ewma"
		confidence = "medium"
	}

	var expectedPace *float64
	if in.WindowMs > 0 && in.ResetTimeMs > nowMs {
		remRatio := clampFloat(float64(in.ResetTimeMs-nowMs)/float64(in.WindowMs), 0, 1)
		v := math.Round(remRatio*1000) / 10
		expectedPace = &v
	}

	return model.AGBucketEstimate{
		BucketKey:         in.BucketKey,
		PoolKey:           in.PoolKey,
		Period:            in.Period,
		Label:             in.Label,
		RemainingFraction: frac,
		CycleStartMs:      cycleStartMs,
		ResetTimeMs:       in.ResetTimeMs,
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

// ObserveAndEstimate 记录一个配额桶的实时观测并更新检查点与记忆（写盘）。
func (c *platformQuotaCalibrator) ObserveAndEstimate(
	in genericQuotaBucketInput,
	obsCost float64,
	obsTokens int64,
	obsReqs, unpriced int,
	nowMs int64,
) model.AGBucketEstimate {
	return c.ObserveAndEstimateWithGuard(in, obsCost, obsTokens, obsReqs, unpriced, nowMs, false)
}

// ObserveAndEstimateWithGuard 在 ObserveAndEstimate 基础上支持对疑似并发跨端消耗阻断 EWMA 记忆写入。
func (c *platformQuotaCalibrator) ObserveAndEstimateWithGuard(
	in genericQuotaBucketInput,
	obsCost float64,
	obsTokens int64,
	obsReqs, unpriced int,
	nowMs int64,
	suppressMemoryWrite bool,
) model.AGBucketEstimate {
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	frac := clampFloat(in.RemainingFraction, 0, 1)
	if in.ResetTimeMs > 0 && in.ResetTimeMs <= nowMs {
		frac = 1.0
	}
	winMs := in.WindowMs
	if winMs <= 0 {
		winMs = agSevenDaysMs
	}
	cycleStartMs := nowMs - winMs
	if in.ResetTimeMs > nowMs {
		cycleStartMs = in.ResetTimeMs - winMs
	}
	currentCp := agQuotaCheckpoint{
		AtMs:             nowMs,
		Fraction:         frac,
		ObservedCost:     obsCost,
		ObservedTokens:   obsTokens,
		ObservedRequests: obsReqs,
		UnpricedRequests: unpriced,
		PricingMode:      "standard",
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	var cps []agQuotaCheckpoint
	remoteLocked := false
	currentIdx := -1
	if in.ResetTimeMs > nowMs && frac < 1.0 {
		for i := range c.samples {
			if c.samples[i].ID == in.HistoryID && absInt64(c.samples[i].ResetTimeMs-in.ResetTimeMs) <= agResetTimeJitterMs {
				currentIdx = i
				cps = append([]agQuotaCheckpoint(nil), c.samples[i].Checkpoints...)
				remoteLocked = c.samples[i].RemoteGapLocked
				break
			}
		}
		var lastCp *agQuotaCheckpoint
		if len(cps) > 0 {
			lastCp = &cps[len(cps)-1]
		}
		if lastCp == nil || hasAGUnmeasuredDrop(*lastCp, currentCp) || (obsReqs > 0 && obsReqs >= lastCp.ObservedRequests && obsTokens >= lastCp.ObservedTokens && (lastCp.Fraction-frac >= 0.005 || (frac < lastCp.Fraction && obsReqs > lastCp.ObservedRequests))) {
			mark := currentCp
			if obsReqs == 0 && lastCp != nil && hasAGUnmeasuredDrop(*lastCp, currentCp) {
				mark.ZeroRequestDrop = true
			}
			cps = append(cps, mark)
		}
	}

	est, hasGap, nextLocked := computeGenericBucketEstimate(in, cycleStartMs, nowMs, currentCp, cps, remoteLocked || suppressMemoryWrite, c.memories, !suppressMemoryWrite)
	if suppressMemoryWrite {
		hasGap = true
		est.HasRemoteGap = true
	}
	if in.ResetTimeMs > nowMs && frac < 1.0 {
		if len(cps) > agMaxCheckpoints {
			cps = cps[len(cps)-agMaxCheckpoints:]
		}
		rec := agQuotaSampleRecord{
			ID:              in.HistoryID,
			ResetTimeMs:     in.ResetTimeMs,
			Active:          true,
			LastAt:          nowMs,
			Checkpoints:     cps,
			HasRemoteGap:    hasGap,
			RemoteGapLocked: nextLocked,
		}
		if currentIdx >= 0 {
			c.samples[currentIdx] = rec
		} else {
			c.samples = append(c.samples, rec)
		}
		if len(c.samples) > platformMaxQuotaSamples {
			c.samples = c.samples[len(c.samples)-platformMaxQuotaSamples:]
		}
		c.saveLocked()
	}
	return est
}

// EstimateOnly 只读估算配额桶预测值（不写盘）。
func (c *platformQuotaCalibrator) EstimateOnly(
	in genericQuotaBucketInput,
	obsCost float64,
	obsTokens int64,
	obsReqs, unpriced int,
	nowMs int64,
) model.AGBucketEstimate {
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	frac := clampFloat(in.RemainingFraction, 0, 1)
	if in.ResetTimeMs > 0 && in.ResetTimeMs <= nowMs {
		frac = 1.0
	}
	winMs := in.WindowMs
	if winMs <= 0 {
		winMs = agSevenDaysMs
	}
	cycleStartMs := nowMs - winMs
	if in.ResetTimeMs > nowMs {
		cycleStartMs = in.ResetTimeMs - winMs
	}
	currentCp := agQuotaCheckpoint{
		AtMs:             nowMs,
		Fraction:         frac,
		ObservedCost:     obsCost,
		ObservedTokens:   obsTokens,
		ObservedRequests: obsReqs,
		UnpricedRequests: unpriced,
		PricingMode:      "standard",
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	var cps []agQuotaCheckpoint
	remoteLocked := false
	for i := range c.samples {
		if c.samples[i].ID == in.HistoryID && in.ResetTimeMs > 0 && absInt64(c.samples[i].ResetTimeMs-in.ResetTimeMs) <= agResetTimeJitterMs {
			cps = c.samples[i].Checkpoints
			remoteLocked = c.samples[i].RemoteGapLocked
			break
		}
	}
	est, _, _ := computeGenericBucketEstimate(in, cycleStartMs, nowMs, currentCp, cps, remoteLocked, c.memories, false)
	return est
}

// ResolveBucketBudget 按「本周期实测校准（低置信度阻尼融合）→ 跨周期 EWMA → 套餐先验」或指定口径解析单桶 100% 容量预算。
func (c *platformQuotaCalibrator) ResolveBucketBudget(
	in genericQuotaBucketInput,
	obsCost float64,
	obsTokens int64,
	obsReqs, unpriced int,
	nowMs int64,
	budgetMode string,
) (budgetUsd float64, source, confidence string) {
	prior := in.PriorBudgetUsd
	if prior <= 0 {
		prior = 50.0
	}
	if budgetMode == "prior_only" {
		return prior, "prior", "prior"
	}
	c.mu.RLock()
	mem, hasMem := c.memories[in.HistoryID]
	c.mu.RUnlock()
	if budgetMode != "ewma_prior" {
		est := c.EstimateOnly(in, obsCost, obsTokens, obsReqs, unpriced, nowMs)
		if est.Source == "calibrated" && est.PredictedTotalUsd > 0 {
			if est.Confidence == "high" || est.Confidence == "medium" {
				return est.PredictedTotalUsd, "calibrated", est.Confidence
			}
			baseline := prior
			if hasMem && mem.BudgetUsd > 0 {
				baseline = math.Max(prior*0.3, math.Min(prior*3.0, mem.BudgetUsd))
			}
			return math.Round(((0.5*est.PredictedTotalUsd)+(0.5*baseline))*100) / 100, "calibrated", "low"
		}
	}
	if hasMem && mem.BudgetUsd > 0 {
		return math.Round(math.Max(prior*0.3, math.Min(prior*3.0, mem.BudgetUsd))*100) / 100, "ewma", model.NonEmptyOr(mem.Confidence, "medium")
	}
	return prior, "prior", "prior"
}

// kiroCreditsLedger 持久化记录 Kiro 每次刷新的 Prompt Credits 快照与消耗增量。
type kiroCreditsLedger struct {
	mu      sync.RWMutex
	path    string
	entries []model.KiroCreditsDeltaEntry
}

func newKiroCreditsLedger(cacheDir string) *kiroCreditsLedger {
	p := ""
	if cacheDir != "" {
		p = filepath.Join(cacheDir, "kiro_credits_ledger_v1.json")
	}
	l := &kiroCreditsLedger{path: p}
	l.loadFromDisk()
	return l
}

func (l *kiroCreditsLedger) loadFromDisk() {
	if l.path == "" {
		return
	}
	raw, err := readFileLimited(l.path, 2*1024*1024)
	if err != nil {
		return
	}
	var list []model.KiroCreditsDeltaEntry
	if json.Unmarshal(raw, &list) == nil {
		l.entries = list
	}
}

func (l *kiroCreditsLedger) saveLocked() {
	if l.path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(l.path), 0o700)
	if b, err := json.Marshal(l.entries); err == nil {
		_ = persistence.AtomicWriteFile(l.path, b, 0o600)
	}
}

func (l *kiroCreditsLedger) Observe(accountID, accountLabel string, q *model.KiroQuota, nowMs int64) {
	if accountID == "" || q == nil || !q.HasCredits {
		return
	}
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	var last *model.KiroCreditsDeltaEntry
	for i := len(l.entries) - 1; i >= 0; i-- {
		if l.entries[i].AccountID == accountID {
			last = &l.entries[i]
			break
		}
	}
	usedTotal := q.CreditsUsed + q.BonusUsed
	delta := 0.0
	if last != nil {
		prevTotal := last.CreditsUsed + last.BonusUsed
		sameCycle := q.UsageResetAt == 0 || last.ResetAtMs == 0 || absInt64(q.UsageResetAt-last.ResetAtMs) <= 24*3600*1000
		if sameCycle && usedTotal >= prevTotal {
			delta = math.Round((usedTotal-prevTotal)*100) / 100
		} else if !sameCycle && usedTotal > 0 {
			delta = math.Round(usedTotal*100) / 100
		}
		if delta == 0 && nowMs-last.TimestampMs < kiroLedgerMinRecordGapMs {
			return
		}
	} else if usedTotal > 0 {
		delta = math.Round(usedTotal*100) / 100
	}

	entry := model.KiroCreditsDeltaEntry{
		ID:               fmt.Sprintf("kiro:%s:%d", accountID, nowMs),
		AccountID:        accountID,
		AccountLabel:     accountLabel,
		TimestampMs:      nowMs,
		CreditsUsed:      math.Round(q.CreditsUsed*100) / 100,
		DeltaCredits:     delta,
		CreditsTotal:     math.Round(q.CreditsTotal*100) / 100,
		BonusUsed:        math.Round(q.BonusUsed*100) / 100,
		RemainingPercent: q.RemainingPercent,
		ResetAtMs:        q.UsageResetAt,
	}
	l.entries = append(l.entries, entry)
	cutoff := nowMs - kiroLedgerRetentionMs
	kept := l.entries[:0]
	for _, e := range l.entries {
		if e.TimestampMs >= cutoff {
			kept = append(kept, e)
		}
	}
	if len(kept) > kiroMaxLedgerEntries {
		kept = kept[len(kept)-kiroMaxLedgerEntries:]
	}
	l.entries = kept
	l.saveLocked()
}

func (l *kiroCreditsLedger) Query(accountID string, startMs, endMs int64) []model.KiroCreditsDeltaEntry {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := make([]model.KiroCreditsDeltaEntry, 0, len(l.entries))
	for _, e := range l.entries {
		if accountID != "" && accountID != "all" && e.AccountID != accountID {
			continue
		}
		if startMs > 0 && e.TimestampMs < startMs {
			continue
		}
		if endMs > 0 && e.TimestampMs > endMs {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].TimestampMs > out[j].TimestampMs
	})
	return out
}

func (l *kiroCreditsLedger) BurnStats(accountID string, q *model.KiroQuota, nowMs int64) (dailyBurn, estDaysLeft float64, hasBurn bool) {
	if q == nil || !q.HasCredits {
		return 0, 0, false
	}
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	entries := l.Query(accountID, nowMs-agSevenDaysMs, nowMs)
	if len(entries) >= 2 {
		oldest := entries[len(entries)-1]
		newest := entries[0]
		spanDays := float64(newest.TimestampMs-oldest.TimestampMs) / float64(24*time.Hour.Milliseconds())
		var sumDelta float64
		for _, e := range entries {
			if e.DeltaCredits > 0 {
				sumDelta += e.DeltaCredits
			}
		}
		if spanDays >= 0.05 && sumDelta > 0 {
			effDays := math.Max(spanDays, 1.0)
			dailyBurn = math.Round((sumDelta/effDays)*10) / 10
			hasBurn = true
		}
	}
	// 若快照跨度尚不足，用本月周期已过天数推算日均
	if !hasBurn && q.CreditsUsed > 0 && q.UsageResetAt > nowMs {
		const monthMs = int64(30 * 24 * 60 * 60 * 1000)
		elapsedDays := float64(nowMs-(q.UsageResetAt-monthMs)) / float64(24*time.Hour.Milliseconds())
		if elapsedDays >= 0.2 {
			effDays := math.Max(elapsedDays, 1.0)
			dailyBurn = math.Round((q.CreditsUsed/effDays)*10) / 10
			hasBurn = true
		}
	}
	if hasBurn && dailyBurn > 0 {
		rem := q.CreditsRemaining + q.BonusRemaining
		estDaysLeft = math.Round((rem/dailyBurn)*10) / 10
	}
	return dailyBurn, estDaysLeft, hasBurn
}
