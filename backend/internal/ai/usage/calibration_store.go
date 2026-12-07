package usage

import (
	"math"
	"sort"
	"strings"
)

func isIdleCheckpoint(cp quotaCheckpoint) bool {
	return cp.Fraction >= 0.999 && cp.ObservedRequests == 0 && cp.ObservedCost <= 0
}

func isIdleSample(s quotaSample) bool {
	if s.RemoteGapLocked {
		return false
	}
	if len(s.Checkpoints) == 0 {
		return true
	}
	return len(s.Checkpoints) == 1 && isIdleCheckpoint(s.Checkpoints[0])
}

func sampleLastActivityMs(s quotaSample) int64 {
	if n := len(s.Checkpoints); n > 0 && s.Checkpoints[n-1].AtMs > 0 {
		return s.Checkpoints[n-1].AtMs
	}
	return s.CycleStartMs
}

func sampleEvictionTier(s quotaSample, nowMs int64) int {
	if isIdleSample(s) {
		return 0
	}
	if nowMs > 0 && s.ResetTimeMs > 0 && s.ResetTimeMs < nowMs-30*60*1000 {
		return 1
	}
	return 2
}

// compactSamplesLocked 合并重复的 100% 空闲占位样本，并按「空闲优先 -> 已过期 -> 活跃最久未更新」淘汰，
// 防止空闲账号每次刷新滑动 ResetTimeMs 刷爆环形缓冲区、把活跃 5h 检查点挤出。
func (c *QuotaCalibrator) compactSamplesLocked(nowMs int64) {
	if len(c.samples) == 0 {
		return
	}
	latestIdleIdx := make(map[string]int)
	for i, s := range c.samples {
		if !isIdleSample(s) {
			continue
		}
		if prev, ok := latestIdleIdx[s.HistoryID]; !ok || sampleLastActivityMs(s) >= sampleLastActivityMs(c.samples[prev]) {
			latestIdleIdx[s.HistoryID] = i
		}
	}
	deduped := make([]quotaSample, 0, len(c.samples))
	for i, s := range c.samples {
		if isIdleSample(s) && latestIdleIdx[s.HistoryID] != i {
			continue
		}
		deduped = append(deduped, s)
	}
	c.samples = deduped
	c.trimSamplesLocked(maxQuotaSamples, nowMs)
}

func (c *QuotaCalibrator) trimSamplesLocked(limit int, nowMs int64) {
	if limit <= 0 || len(c.samples) <= limit {
		return
	}
	type rankedSample struct {
		idx  int
		tier int
		act  int64
	}
	ranked := make([]rankedSample, len(c.samples))
	for i, s := range c.samples {
		ranked[i] = rankedSample{
			idx:  i,
			tier: sampleEvictionTier(s, nowMs),
			act:  sampleLastActivityMs(s),
		}
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].tier != ranked[j].tier {
			return ranked[i].tier < ranked[j].tier
		}
		if ranked[i].act != ranked[j].act {
			return ranked[i].act < ranked[j].act
		}
		return ranked[i].idx < ranked[j].idx
	})
	dropCount := len(c.samples) - limit
	dropSet := make(map[int]struct{}, dropCount)
	for i := 0; i < dropCount; i++ {
		dropSet[ranked[i].idx] = struct{}{}
	}
	kept := make([]quotaSample, 0, limit)
	for i, s := range c.samples {
		if _, drop := dropSet[i]; !drop {
			kept = append(kept, s)
		}
	}
	c.samples = kept
}

// RecordWindowPairRatio 记录同一消费区间内短窗（如 5h）与长窗（如 7d）的同步跌幅比例 R = dFracShort / dFracLong，
// 独立于 Token 单价，用于双窗预算交叉校验与跨周期推导。
func (c *QuotaCalibrator) RecordWindowPairRatio(pairKey string, dFracShort, dFracLong float64, nowMs int64) {
	pk := strings.TrimSpace(pairKey)
	if c == nil || pk == "" || dFracShort < 0.01 || dFracLong < 0.002 {
		return
	}
	rawRatio := dFracShort / dFracLong
	if math.IsNaN(rawRatio) || math.IsInf(rawRatio, 0) || rawRatio < 1.2 || rawRatio > 20.0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pairRatios == nil {
		c.pairRatios = make(map[string]calibratedRatio)
	}
	prev := c.pairRatios[pk]
	nextRatio := rawRatio
	nextW := dFracShort
	if prev.Ratio > 0 {
		alpha := 0.35
		nextRatio = alpha*rawRatio + (1.0-alpha)*prev.Ratio
		nextW = math.Min(5.0, prev.SampleWeight+dFracShort)
	}
	c.pairRatios[pk] = calibratedRatio{
		Ratio:        round4(nextRatio),
		UpdatedAt:    nowMs,
		SampleWeight: round4(nextW),
	}
	c.saveLocked()
}

// ResolveCrossWindowBudget 结合伴随窗口的实测记忆与同步跌幅比例，推导出目标窗口的交叉校验参考预算。
func (c *QuotaCalibrator) ResolveCrossWindowBudget(companionHistoryID, companionTierPoolKey, pairKey string, isShortTarget bool) (float64, string, bool) {
	if c == nil || strings.TrimSpace(pairKey) == "" {
		return 0, "", false
	}
	c.mu.RLock()
	ratioRec, okR := c.pairRatios[strings.TrimSpace(pairKey)]
	compMem, okM := c.memories[companionHistoryID]
	compTier := calibratedMemory{}
	okT := false
	if !okM && strings.TrimSpace(companionTierPoolKey) != "" {
		compTier, okT = c.tierMemories[strings.TrimSpace(companionTierPoolKey)]
	}
	c.mu.RUnlock()

	if !okR || ratioRec.Ratio < 1.2 || ratioRec.Ratio > 20.0 {
		return 0, "", false
	}
	compBud := 0.0
	if okM && compMem.BudgetUsd > 0 {
		compBud = compMem.BudgetUsd
	} else if okT && compTier.BudgetUsd > 0 {
		compBud = compTier.BudgetUsd
	}
	if compBud <= 0 {
		return 0, "", false
	}
	if isShortTarget {
		return round2(compBud / ratioRec.Ratio), "long_to_short_ratio", true
	}
	return round2(compBud * ratioRec.Ratio), "short_to_long_ratio", true
}
