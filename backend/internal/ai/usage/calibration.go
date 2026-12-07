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
	maxTimelineEntries = 500
	maxQuotaSamples    = 160
	maxCheckpoints     = 48
)

// --- 多账号切号归因时间线 ---

type TimelineEntry struct {
	AccountKey string `json:"accountKey"`
	SinceMs    int64  `json:"sinceMs"`
}

type timelineDisk struct {
	Version int                        `json:"version"`
	Scopes  map[string][]TimelineEntry `json:"scopes"`
}

// TimelineStore 按任意作用域维护多账号切换时间线，用于为本地日志回溯归因账号。
type TimelineStore struct {
	mu           sync.RWMutex
	path         string
	scopes       map[string][]TimelineEntry
	bootstrapped map[string]bool
}

func NewTimelineStore(cacheDir string) *TimelineStore {
	p := ""
	if strings.TrimSpace(cacheDir) != "" {
		p = filepath.Join(cacheDir, "ai_usage_timelines_v1.json")
	}
	t := &TimelineStore{path: p, scopes: make(map[string][]TimelineEntry), bootstrapped: make(map[string]bool)}
	t.load()
	return t
}

func (t *TimelineStore) load() {
	if t.path == "" {
		return
	}
	raw, err := os.ReadFile(t.path)
	if err != nil {
		return
	}
	var disk timelineDisk
	if json.Unmarshal(raw, &disk) == nil && disk.Scopes != nil {
		for k, v := range disk.Scopes {
			t.scopes[k] = collapseTimeline(v)
		}
	}
}

func (t *TimelineStore) saveLocked() {
	if t.path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(t.path), 0o700)
	if b, err := json.Marshal(timelineDisk{Version: 1, Scopes: t.scopes}); err == nil {
		_ = persistence.AtomicWriteFile(t.path, b, 0o600)
	}
}

func collapseTimeline(entries []TimelineEntry) []TimelineEntry {
	if len(entries) == 0 {
		return nil
	}
	cp := append([]TimelineEntry(nil), entries...)
	sort.Slice(cp, func(i, j int) bool { return cp[i].SinceMs < cp[j].SinceMs })
	out := make([]TimelineEntry, 0, len(cp))
	for _, e := range cp {
		k := strings.ToLower(strings.TrimSpace(e.AccountKey))
		if k == "" {
			continue
		}
		e.AccountKey = k
		if len(out) > 0 && out[len(out)-1].AccountKey == k {
			continue
		}
		out = append(out, e)
	}
	if len(out) > maxTimelineEntries {
		out = out[len(out)-maxTimelineEntries:]
	}
	return out
}

func (t *TimelineStore) Record(scope, accountKey string, tsMs int64, totalAccounts int) {
	normScope := strings.ToLower(strings.TrimSpace(scope))
	normKey := strings.ToLower(strings.TrimSpace(accountKey))
	if normScope == "" || normKey == "" {
		return
	}
	if tsMs <= 0 {
		tsMs = time.Now().UnixMilli()
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	entries := t.scopes[normScope]
	if len(entries) == 0 {
		since := int64(0)
		if totalAccounts > 1 {
			since = tsMs
		}
		t.scopes[normScope] = []TimelineEntry{{AccountKey: normKey, SinceMs: since}}
		t.saveLocked()
		return
	}
	last := entries[len(entries)-1]
	if last.AccountKey == normKey {
		return
	}
	since := tsMs
	if since <= last.SinceMs {
		since = last.SinceMs + 1
	}
	entries = append(entries, TimelineEntry{AccountKey: normKey, SinceMs: since})
	if len(entries) > maxTimelineEntries {
		entries = entries[len(entries)-maxTimelineEntries:]
	}
	t.scopes[normScope] = entries
	t.saveLocked()
}

// BootstrapScope 冷启动时按作用域从历史切号记录幂等回填时间线。
func (t *TimelineStore) BootstrapScope(scope string, history []TimelineEntry, activeKey string, knownCount int) {
	normScope := strings.ToLower(strings.TrimSpace(scope))
	if normScope == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.bootstrapped[normScope] {
		return
	}
	t.bootstrapped[normScope] = true
	merged := make([]TimelineEntry, 0, len(t.scopes[normScope])+len(history))
	merged = append(merged, t.scopes[normScope]...)
	for _, h := range history {
		if h.SinceMs > 0 && strings.TrimSpace(h.AccountKey) != "" {
			merged = append(merged, h)
		}
	}
	next := collapseTimeline(merged)
	if len(next) == 0 {
		if act := strings.ToLower(strings.TrimSpace(activeKey)); act != "" {
			since := int64(0)
			if knownCount > 1 {
				since = time.Now().UnixMilli()
			}
			next = []TimelineEntry{{AccountKey: act, SinceMs: since}}
		}
	}
	prev := t.scopes[normScope]
	changed := len(next) != len(prev)
	if !changed {
		for i := range next {
			if next[i] != prev[i] {
				changed = true
				break
			}
		}
	}
	if changed {
		t.scopes[normScope] = next
		t.saveLocked()
	}
}

func (t *TimelineStore) KeyAt(scope string, tsMs int64) string {
	if tsMs <= 0 {
		return ""
	}
	normScope := strings.ToLower(strings.TrimSpace(scope))
	t.mu.RLock()
	defer t.mu.RUnlock()
	entries := t.scopes[normScope]
	for i := len(entries) - 1; i >= 0; i-- {
		if tsMs >= entries[i].SinceMs {
			return entries[i].AccountKey
		}
	}
	return ""
}

// --- 平台无关 EWMA 预算校准器 ---

type QuotaBucketInput struct {
	HistoryID         string
	BucketKey         string
	PoolKey           string
	Period            string
	Label             string
	RemainingFraction float64
	ResetTimeMs       int64
	WindowMs          int64
	PriorBudgetUsd    float64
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
}

type calibratedMemory struct {
	BudgetUsd  float64 `json:"budgetUsd"`
	UpdatedAt  int64   `json:"updatedAt"`
	Confidence string  `json:"confidence"`
}

type calibratorDisk struct {
	Samples  []quotaSample               `json:"samples"`
	Memories map[string]calibratedMemory `json:"memories"`
}

// QuotaCalibrator 提供跨平台可复用的分段防 RemoteGap 配额校准与 EWMA 预算记忆。
type QuotaCalibrator struct {
	mu       sync.RWMutex
	path     string
	samples  []quotaSample
	memories map[string]calibratedMemory
}

func NewQuotaCalibrator(cacheDir string) *QuotaCalibrator {
	p := ""
	if strings.TrimSpace(cacheDir) != "" {
		p = filepath.Join(cacheDir, "ai_quota_calibration_v1.json")
	}
	c := &QuotaCalibrator{path: p, memories: make(map[string]calibratedMemory)}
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
	}
}

func (c *QuotaCalibrator) saveLocked() {
	if c.path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(c.path), 0o700)
	if b, err := json.Marshal(calibratorDisk{Samples: c.samples, Memories: c.memories}); err == nil {
		_ = persistence.AtomicWriteFile(c.path, b, 0o600)
	}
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
	if idx < 0 {
		c.samples = append(c.samples, quotaSample{
			HistoryID: in.HistoryID, CycleStartMs: cycleStart, ResetTimeMs: in.ResetTimeMs,
		})
		if len(c.samples) > maxQuotaSamples {
			c.samples = c.samples[len(c.samples)-maxQuotaSamples:]
		}
		idx = len(c.samples) - 1
	}
	s := &c.samples[idx]
	est, hasGap, _ := computeBucketEstimate(in, s.CycleStartMs, nowMs, cp, s.Checkpoints, s.RemoteGapLocked, c.memories, !suppressMemoryWrite)
	s.RemoteGapLocked = s.RemoteGapLocked || hasGap
	if len(s.Checkpoints) == 0 || s.Checkpoints[len(s.Checkpoints)-1].Fraction != cp.Fraction || s.Checkpoints[len(s.Checkpoints)-1].ObservedRequests != cp.ObservedRequests {
		s.Checkpoints = append(s.Checkpoints, cp)
		if len(s.Checkpoints) > maxCheckpoints {
			s.Checkpoints = s.Checkpoints[len(s.Checkpoints)-maxCheckpoints:]
		}
	}
	c.saveLocked()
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
			c.mu.RUnlock()
			if ok && mem.BudgetUsd > 0 {
				clamped := math.Max(prior*0.3, math.Min(prior*3.0, mem.BudgetUsd))
				return round2(clamped), "ewma", spi.NonEmptyOr(mem.Confidence, "medium")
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
	est, _, _ := computeBucketEstimate(in, cycleStart, nowMs, cp, cps, locked, c.memories, false)
	return est
}

func computeBucketEstimate(
	in QuotaBucketInput, cycleStartMs, nowMs int64, cur quotaCheckpoint,
	history []quotaCheckpoint, remoteGapLocked bool,
	memories map[string]calibratedMemory, allowWrite bool,
) (spi.BucketEstimate, bool, bool) {
	frac := clamp01(in.RemainingFraction)
	delta := 1.0 - frac
	hasRemoteGap := remoteGapLocked
	hasEst := false
	var estUsd float64
	effDelta, effReqs, effCost := delta, cur.ObservedRequests, cur.ObservedCost

	if delta > 0 {
		pts := append([]quotaCheckpoint(nil), history...)
		pts = append(pts, cur)
		if pts[0].Fraction < 0.995 && pts[0].ObservedRequests == 0 {
			hasRemoteGap = true
		}
		var segDelta, segCost float64
		var segTok int64
		segReqs := 0
		segComplete := true
		for i := 1; i < len(pts); i++ {
			prev, next := pts[i-1], pts[i]
			dFrac := prev.Fraction - next.Fraction
			dReqs := next.ObservedRequests - prev.ObservedRequests
			dTok := next.ObservedTokens - prev.ObservedTokens
			dCost := next.ObservedCost - prev.ObservedCost
			if dFrac >= 0.02 && dReqs == 0 && dTok == 0 {
				hasRemoteGap = true
				continue
			}
			if dFrac > 0 && dReqs > 0 && dTok > 0 {
				segDelta += dFrac
				segCost += dCost
				segTok += dTok
				segReqs += dReqs
				if next.UnpricedRequests-prev.UnpricedRequests != 0 || dCost < 0 {
					segComplete = false
				}
			}
		}
		if segDelta >= 0.01 && segReqs >= 3 && segTok > 0 && segComplete && segCost > 0 {
			estUsd = segCost / segDelta
			hasEst = true
			effDelta, effReqs, effCost = segDelta, segReqs, segCost
		} else if !hasRemoteGap && delta >= 0.01 && cur.ObservedRequests >= 3 && cur.ObservedTokens > 0 && cur.UnpricedRequests == 0 && cur.ObservedCost > 0 {
			estUsd = cur.ObservedCost / delta
			hasEst = true
		}
	}

	prior := in.PriorBudgetUsd
	if prior <= 0 {
		prior = 50.0
	}
	confidence, source, predicted := "prior", "prior", prior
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
		if allowWrite && (confidence == "high" || confidence == "medium") {
			mem := memories[in.HistoryID]
			nextBudget := clamped
			if mem.BudgetUsd > 0 {
				nextBudget = 0.7*clamped + 0.3*mem.BudgetUsd
			}
			memories[in.HistoryID] = calibratedMemory{BudgetUsd: nextBudget, UpdatedAt: nowMs, Confidence: confidence}
		}
	} else if mem, ok := memories[in.HistoryID]; ok && mem.BudgetUsd > 0 {
		predicted = math.Max(prior*0.3, math.Min(prior*3.0, mem.BudgetUsd))
		source = "ewma"
		confidence = "medium"
	}

	var expectedPace *float64
	if in.WindowMs > 0 && in.ResetTimeMs > nowMs {
		remRatio := clamp01(float64(in.ResetTimeMs-nowMs) / float64(in.WindowMs))
		v := math.Round(remRatio*1000) / 10
		expectedPace = &v
	}
	return spi.BucketEstimate{
		BucketKey: in.BucketKey, PoolKey: in.PoolKey, Period: in.Period, Label: in.Label,
		RemainingFraction: frac, CycleStartMs: cycleStartMs, ResetTimeMs: in.ResetTimeMs,
		PredictedTotalUsd: math.Round(predicted*100) / 100,
		RemainingUsd:      math.Round(predicted*frac*100) / 100,
		ObservedCostUsd:   math.Round(effCost*10000) / 10000,
		ObservedTokens:    cur.ObservedTokens, ObservedRequests: effReqs,
		Confidence: confidence, Source: source, HasRemoteGap: hasRemoteGap, ExpectedPacePct: expectedPace,
	}, hasRemoteGap, remoteGapLocked
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
