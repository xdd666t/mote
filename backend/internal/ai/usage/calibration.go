package usage

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/persistence"
)

const (
	maxQuotaSamples = 160
	maxCheckpoints  = 48
)

// --- 平台无关 EWMA 预算校准器 ---

type QuotaBucketInput struct {
	HistoryID           string
	TierPoolKey         string
	BucketKey           string
	PoolKey             string
	Period              string
	Label               string
	RemainingFraction   float64
	ResetTimeMs         int64
	WindowMs            int64
	PriorBudgetUsd      float64
	HistoryTruncated    bool
	CrossCheckBudgetUsd float64
	CrossCheckSource    string
}

type quotaCheckpoint struct {
	AtMs             int64   `json:"atMs"`
	Fraction         float64 `json:"fraction"`
	ObservedCost     float64 `json:"observedCost"`
	ObservedTokens   int64   `json:"observedTokens"`
	ObservedRequests int     `json:"observedRequests"`
	UnpricedRequests int     `json:"unpricedRequests"`
}

type quotaSample struct {
	HistoryID       string            `json:"historyId"`
	CycleStartMs    int64             `json:"cycleStartMs"`
	ResetTimeMs     int64             `json:"resetTimeMs"`
	RemoteGapLocked bool              `json:"remoteGapLocked,omitempty"`
	Checkpoints     []quotaCheckpoint `json:"checkpoints,omitempty"`
	GapSegments     []GapSegment      `json:"gapSegments,omitempty"`
}

type calibratedMemory struct {
	BudgetUsd    float64 `json:"budgetUsd"`
	UpdatedAt    int64   `json:"updatedAt"`
	Confidence   string  `json:"confidence"`
	SampleWeight float64 `json:"sampleWeight,omitempty"`
}

type calibratedRatio struct {
	Ratio        float64 `json:"ratio"`
	UpdatedAt    int64   `json:"updatedAt"`
	SampleWeight float64 `json:"sampleWeight,omitempty"`
}

type calibratorDisk struct {
	Version      int                         `json:"version,omitempty"`
	Samples      []quotaSample               `json:"samples"`
	Memories     map[string]calibratedMemory `json:"memories"`
	TierMemories map[string]calibratedMemory `json:"tierMemories,omitempty"`
	PairRatios   map[string]calibratedRatio  `json:"pairRatios,omitempty"`
}

// QuotaCalibrator 提供跨平台可复用的分段防 RemoteGap 配额校准、同套餐群体共享与 EWMA 预算记忆。
type QuotaCalibrator struct {
	mu           sync.RWMutex
	writeMu      sync.Mutex
	path         string
	samples      []quotaSample
	memories     map[string]calibratedMemory
	tierMemories map[string]calibratedMemory
	pairRatios   map[string]calibratedRatio
	dirty        bool
	flushTimer   *time.Timer
}

func NewQuotaCalibrator(cacheDir string) *QuotaCalibrator {
	p := ""
	if strings.TrimSpace(cacheDir) != "" {
		p = filepath.Join(cacheDir, "ai_quota_calibration_v1.json")
	}
	c := &QuotaCalibrator{
		path:         p,
		memories:     make(map[string]calibratedMemory),
		tierMemories: make(map[string]calibratedMemory),
		pairRatios:   make(map[string]calibratedRatio),
	}
	c.load()
	return c
}

func (c *QuotaCalibrator) load() {
	if c.path == "" {
		return
	}
	raw, err := os.ReadFile(c.path)
	if err != nil {
		return
	}
	var d calibratorDisk
	if json.Unmarshal(raw, &d) == nil {
		c.samples = d.Samples
		if d.Memories != nil {
			c.memories = d.Memories
		}
		if d.TierMemories != nil {
			c.tierMemories = d.TierMemories
		}
		if d.PairRatios != nil {
			c.pairRatios = d.PairRatios
		}
		c.compactSamplesLocked(0)
	}
}

const calibratorFlushDelay = 150 * time.Millisecond

func (c *QuotaCalibrator) scheduleSaveLocked() {
	if c.path == "" {
		return
	}
	c.dirty = true
	if c.flushTimer == nil {
		c.flushTimer = time.AfterFunc(calibratorFlushDelay, func() {
			c.Flush()
		})
	}
}

// Flush 立即将内存中待合并的校准记忆原子落盘（供优雅退出或备份导入使用）。
func (c *QuotaCalibrator) Flush() {
	if c == nil || c.path == "" {
		return
	}
	c.mu.Lock()
	if c.flushTimer != nil {
		c.flushTimer.Stop()
		c.flushTimer = nil
	}
	if !c.dirty {
		c.mu.Unlock()
		return
	}
	b, err := json.Marshal(calibratorDisk{
		Version:      3,
		Samples:      c.samples,
		Memories:     c.memories,
		TierMemories: c.tierMemories,
		PairRatios:   c.pairRatios,
	})
	c.dirty = false
	c.mu.Unlock()
	if err != nil {
		return
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = os.MkdirAll(filepath.Dir(c.path), 0o700)
	_ = persistence.AtomicWriteFile(c.path, b, 0o600)
}

func (c *QuotaCalibrator) saveLocked() {
	if c.path == "" {
		return
	}
	c.dirty = false
	if c.flushTimer != nil {
		c.flushTimer.Stop()
		c.flushTimer = nil
	}
	b, err := json.Marshal(calibratorDisk{
		Version:      3,
		Samples:      c.samples,
		Memories:     c.memories,
		TierMemories: c.tierMemories,
		PairRatios:   c.pairRatios,
	})
	if err != nil {
		return
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = os.MkdirAll(filepath.Dir(c.path), 0o700)
	_ = persistence.AtomicWriteFile(c.path, b, 0o600)
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// ObserveAndEstimate 记录桶配额快照并估算本周期总美元预算，写回 EWMA 记忆。
func (c *QuotaCalibrator) ObserveAndEstimate(in QuotaBucketInput, obsCost float64, obsTokens int64, obsReqs, unpriced int, nowMs int64) spi.BucketEstimate {
	return c.ObserveAndEstimateWithOpts(in, obsCost, obsTokens, obsReqs, unpriced, nowMs, false)
}

// ObserveAndEstimateWithOpts 记录桶配额快照，支持在检测到跨端消费断层时阻断写入 EWMA 记忆。
func (c *QuotaCalibrator) ObserveAndEstimateWithOpts(in QuotaBucketInput, obsCost float64, obsTokens int64, obsReqs, unpriced int, nowMs int64, suppressMemoryWrite bool) spi.BucketEstimate {
	cycleStart := nowMs - in.WindowMs
	if in.ResetTimeMs > 0 && in.WindowMs > 0 {
		cycleStart = in.ResetTimeMs - in.WindowMs
	}
	cp := quotaCheckpoint{
		AtMs: nowMs, Fraction: clamp01(in.RemainingFraction),
		ObservedCost: obsCost, ObservedTokens: obsTokens,
		ObservedRequests: obsReqs, UnpricedRequests: unpriced,
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	idx := -1
	for i := range c.samples {
		if c.samples[i].HistoryID == in.HistoryID && absInt64(c.samples[i].ResetTimeMs-in.ResetTimeMs) <= 10*60*1000 {
			idx = i
			break
		}
	}
	if idx < 0 && isIdleCheckpoint(cp) {
		for i := range c.samples {
			if c.samples[i].HistoryID == in.HistoryID && isIdleSample(c.samples[i]) {
				idx = i
				c.samples[i].CycleStartMs = cycleStart
				c.samples[i].ResetTimeMs = in.ResetTimeMs
				break
			}
		}
	}
	if idx < 0 {
		if len(c.samples) >= maxQuotaSamples {
			c.trimSamplesLocked(maxQuotaSamples-1, nowMs)
		}
		c.samples = append(c.samples, quotaSample{
			HistoryID: in.HistoryID, CycleStartMs: cycleStart, ResetTimeMs: in.ResetTimeMs,
		})
		idx = len(c.samples) - 1
	}
	s := &c.samples[idx]
	est, hasGap, gapSegs := computeBucketEstimateV2(in, s.CycleStartMs, nowMs, cp, s.Checkpoints, s.RemoteGapLocked, c.memories, c.tierMemories, !suppressMemoryWrite)
	s.RemoteGapLocked = s.RemoteGapLocked || hasGap
	if len(gapSegs) > 0 {
		s.GapSegments = gapSegs
	}
	if isIdleSample(*s) && isIdleCheckpoint(cp) {
		s.CycleStartMs = cycleStart
		s.ResetTimeMs = in.ResetTimeMs
		s.Checkpoints = []quotaCheckpoint{cp}
	} else if len(s.Checkpoints) == 0 || s.Checkpoints[len(s.Checkpoints)-1].Fraction != cp.Fraction || s.Checkpoints[len(s.Checkpoints)-1].ObservedRequests != cp.ObservedRequests {
		s.Checkpoints = append(s.Checkpoints, cp)
		if len(s.Checkpoints) > maxCheckpoints {
			s.Checkpoints = s.Checkpoints[len(s.Checkpoints)-maxCheckpoints:]
		}
	}
	c.scheduleSaveLocked()
	return est
}

// ReevaluateCycleCheckpoints 在历史扫描或手动归并后回算当前周期的全部检查点，
// 自动解除重装前空扫描导致的 RemoteGapLocked 误锁，并立即产出/更新账号与套餐池周额校准记忆。
func (c *QuotaCalibrator) ReevaluateCycleCheckpoints(
	in QuotaBucketInput,
	measureFn func(startMs, endMs int64) (cost float64, tokens int64, reqs, unpriced int),
	nowMs int64,
) spi.BucketEstimate {
	cycleStart := nowMs - in.WindowMs
	if in.ResetTimeMs > 0 && in.WindowMs > 0 {
		cycleStart = in.ResetTimeMs - in.WindowMs
	}
	curCost, curTok, curReqs, curUnp := measureFn(cycleStart, nowMs)
	curCP := quotaCheckpoint{
		AtMs: nowMs, Fraction: clamp01(in.RemainingFraction),
		ObservedCost: curCost, ObservedTokens: curTok,
		ObservedRequests: curReqs, UnpricedRequests: curUnp,
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	idx := -1
	for i := range c.samples {
		if c.samples[i].HistoryID == in.HistoryID && absInt64(c.samples[i].ResetTimeMs-in.ResetTimeMs) <= 10*60*1000 {
			idx = i
			break
		}
	}
	if idx < 0 && isIdleCheckpoint(curCP) {
		for i := range c.samples {
			if c.samples[i].HistoryID == in.HistoryID && isIdleSample(c.samples[i]) {
				idx = i
				c.samples[i].CycleStartMs = cycleStart
				c.samples[i].ResetTimeMs = in.ResetTimeMs
				break
			}
		}
	}
	if idx < 0 {
		if len(c.samples) >= maxQuotaSamples {
			c.trimSamplesLocked(maxQuotaSamples-1, nowMs)
		}
		c.samples = append(c.samples, quotaSample{
			HistoryID: in.HistoryID, CycleStartMs: cycleStart, ResetTimeMs: in.ResetTimeMs,
		})
		idx = len(c.samples) - 1
	}
	s := &c.samples[idx]
	if s.CycleStartMs <= 0 {
		s.CycleStartMs = cycleStart
	}
	for i := range s.Checkpoints {
		at := s.Checkpoints[i].AtMs
		if at <= s.CycleStartMs {
			continue
		}
		cc, ct, cr, cu := measureFn(s.CycleStartMs, at)
		s.Checkpoints[i].ObservedCost = cc
		s.Checkpoints[i].ObservedTokens = ct
		s.Checkpoints[i].ObservedRequests = cr
		s.Checkpoints[i].UnpricedRequests = cu
	}
	// 基于回算后的真实历史重新判定 RemoteGapLocked，彻底清除扫描前的误锁。
	s.RemoteGapLocked = false
	est, hasGap, gapSegs := computeBucketEstimateV2(in, s.CycleStartMs, nowMs, curCP, s.Checkpoints, false, c.memories, c.tierMemories, true)
	s.RemoteGapLocked = hasGap
	s.GapSegments = gapSegs
	if len(s.Checkpoints) == 0 || s.Checkpoints[len(s.Checkpoints)-1].Fraction != curCP.Fraction || s.Checkpoints[len(s.Checkpoints)-1].ObservedRequests != curCP.ObservedRequests {
		s.Checkpoints = append(s.Checkpoints, curCP)
		if len(s.Checkpoints) > maxCheckpoints {
			s.Checkpoints = s.Checkpoints[len(s.Checkpoints)-maxCheckpoints:]
		}
	}
	c.scheduleSaveLocked()
	return est
}

// ResolveBudgetForMode 按用户选择的预算口径（auto | ewma_prior | prior_only）返回外推参考预算与置信度。
func (c *QuotaCalibrator) ResolveBudgetForMode(in QuotaBucketInput, obsCost float64, obsTokens int64, obsReqs, unpriced int, nowMs int64, budgetSourceMode string) (budgetUsd float64, source, confidence string) {
	prior := in.PriorBudgetUsd
	if prior <= 0 {
		prior = 50.0
	}
	mode := strings.ToLower(strings.TrimSpace(budgetSourceMode))
	if mode == "prior_only" {
		return round2(prior), "prior", "prior"
	}
	if mode == "ewma_prior" {
		if c != nil {
			c.mu.RLock()
			mem, ok := c.memories[in.HistoryID]
			tmem, tok := calibratedMemory{}, false
			if !ok && strings.TrimSpace(in.TierPoolKey) != "" {
				tmem, tok = c.tierMemories[strings.TrimSpace(in.TierPoolKey)]
			}
			c.mu.RUnlock()
			if ok && mem.BudgetUsd > 0 {
				clamped := math.Max(prior*sanityMinFactor, math.Min(prior*sanityMaxFactor, mem.BudgetUsd))
				return round2(clamped), "ewma", spi.NonEmptyOr(mem.Confidence, "medium")
			}
			if in.CrossCheckBudgetUsd > 0 {
				clamped := math.Max(prior*sanityMinFactor, math.Min(prior*sanityMaxFactor, in.CrossCheckBudgetUsd))
				return round2(clamped), "cross_window", "medium"
			}
			if tok && tmem.BudgetUsd > 0 {
				clamped := math.Max(prior*sanityMinFactor, math.Min(prior*sanityMaxFactor, tmem.BudgetUsd))
				return round2(clamped), "tier_pool", "medium"
			}
		}
		return round2(prior), "prior", "prior"
	}
	if c == nil {
		return round2(prior), "prior", "prior"
	}
	est := c.EstimateOnly(in, obsCost, obsTokens, obsReqs, unpriced, nowMs)
	if est.PredictedTotalUsd > 0 {
		return est.PredictedTotalUsd, spi.NonEmptyOr(est.Source, "prior"), spi.NonEmptyOr(est.Confidence, "prior")
	}
	return round2(prior), "prior", "prior"
}

// EstimateOnly 只读估算，不写盘、不修改检查点或记忆。
func (c *QuotaCalibrator) EstimateOnly(in QuotaBucketInput, obsCost float64, obsTokens int64, obsReqs, unpriced int, nowMs int64) spi.BucketEstimate {
	cycleStart := nowMs - in.WindowMs
	if in.ResetTimeMs > 0 && in.WindowMs > 0 {
		cycleStart = in.ResetTimeMs - in.WindowMs
	}
	cp := quotaCheckpoint{
		AtMs: nowMs, Fraction: clamp01(in.RemainingFraction),
		ObservedCost: obsCost, ObservedTokens: obsTokens,
		ObservedRequests: obsReqs, UnpricedRequests: unpriced,
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	var cps []quotaCheckpoint
	locked := false
	for _, s := range c.samples {
		if s.HistoryID == in.HistoryID && absInt64(s.ResetTimeMs-in.ResetTimeMs) <= 10*60*1000 {
			cps = s.Checkpoints
			locked = s.RemoteGapLocked
			cycleStart = s.CycleStartMs
			break
		}
	}
	est, _, _ := computeBucketEstimateV2(in, cycleStart, nowMs, cp, cps, locked, c.memories, c.tierMemories, false)
	return est
}

// WindowGapCost 返回指定历史桶在 [startMs, endMs] 区间内已记录的跨端断层分段估算费用。
func (c *QuotaCalibrator) WindowGapCost(historyID string, predictedBudget float64, startMs, endMs int64) float64 {
	if c == nil || predictedBudget <= 0 || endMs <= startMs {
		return 0
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	var total float64
	for _, s := range c.samples {
		if s.HistoryID != historyID || len(s.GapSegments) == 0 {
			continue
		}
		total += EstimateWindowGapCost(s.GapSegments, predictedBudget, startMs, endMs)
	}
	return round2(total)
}

// ExportPortableMemories 导出可跨机/备份同步的纯数值账号 EWMA 与同套餐群体校准记忆。
func (c *QuotaCalibrator) ExportPortableMemories(platform string) []spi.PortableCalibrationMemory {
	if c == nil {
		return nil
	}
	plat := strings.ToLower(strings.TrimSpace(platform))
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]spi.PortableCalibrationMemory, 0, len(c.memories)+len(c.tierMemories))
	for k, m := range c.memories {
		if m.BudgetUsd <= 0 {
			continue
		}
		out = append(out, spi.PortableCalibrationMemory{
			Platform: plat, Key: k, Kind: "account",
			BudgetUsd: round2(m.BudgetUsd), Confidence: m.Confidence,
			SampleWeight: m.SampleWeight, UpdatedAt: m.UpdatedAt,
		})
	}
	for k, m := range c.tierMemories {
		if m.BudgetUsd <= 0 {
			continue
		}
		out = append(out, spi.PortableCalibrationMemory{
			Platform: plat, Key: k, Kind: "tier_pool",
			BudgetUsd: round2(m.BudgetUsd), Confidence: m.Confidence,
			SampleWeight: m.SampleWeight, UpdatedAt: m.UpdatedAt,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Key < out[j].Key
	})
	return out
}

// ImportPortableMemories 将备份或云端同步的校准记忆合入本机校准器。
func (c *QuotaCalibrator) ImportPortableMemories(items []spi.PortableCalibrationMemory, mode string) int {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if mode == "replace" {
		c.memories = make(map[string]calibratedMemory)
		c.tierMemories = make(map[string]calibratedMemory)
	}
	applied := 0
	for _, it := range items {
		k := strings.TrimSpace(it.Key)
		if k == "" || it.BudgetUsd <= 0 {
			continue
		}
		dst := c.memories
		if it.Kind == "tier_pool" {
			dst = c.tierMemories
		}
		if mode != "replace" {
			if cur, exists := dst[k]; exists && cur.UpdatedAt > it.UpdatedAt {
				continue
			}
		}
		dst[k] = calibratedMemory{
			BudgetUsd:    round2(it.BudgetUsd),
			UpdatedAt:    it.UpdatedAt,
			Confidence:   spi.NonEmptyOr(it.Confidence, "medium"),
			SampleWeight: it.SampleWeight,
		}
		applied++
	}
	if applied > 0 || mode == "replace" {
		c.saveLocked()
	}
	return applied
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
