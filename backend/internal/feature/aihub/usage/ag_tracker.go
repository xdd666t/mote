package usage

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/core/persistence"

	"mote/backend/internal/feature/aihub/model"
)

const (
	agFiveHoursMs        = 5 * 60 * 60 * 1000
	agSevenDaysMs        = 7 * 24 * 60 * 60 * 1000
	agMaxCheckpoints     = 16
	agMaxQuotaSamples    = 96
	agResetTimeJitterMs  = 60 * 1000
	agCycleOverlapMs     = 15 * 60 * 1000
)

// agPriorTierBudgetUsd 返回基于本机实测标定的各套餐先验容量（5h / Weekly，单位 USD）。
func agPriorTierBudgetUsd(tier, period string) float64 {
	norm := normalizeAGSubscriptionTier(tier)
	isWeekly := strings.EqualFold(period, "weekly")
	switch norm {
	case "ULTRA LITE":
		if isWeekly {
			return 600.0
		}
		return 150.0
	case "ULTRA":
		if isWeekly {
			return 2400.0
		}
		return 600.0
	case "PRO":
		if isWeekly {
			return 120.0
		}
		return 30.0
	default: // FREE 或未知
		if isWeekly {
			return 30.0
		}
		return 8.0
	}
}

func agBucketPoolKey(group, key string) string {
	combined := strings.ToLower(group + " " + key)
	if strings.Contains(combined, "claude") || strings.Contains(combined, "gpt") || strings.Contains(combined, "3p") {
		return "claude"
	}
	if strings.Contains(combined, "gemini") || strings.Contains(combined, "carbon") {
		return "gemini"
	}
	return ""
}

func agRequestPoolKey(model string) string {
	lower := strings.ToLower(strings.TrimSpace(model))
	if strings.Contains(lower, "claude") || strings.Contains(lower, "gpt") {
		return "claude"
	}
	if strings.Contains(lower, "gemini") || strings.Contains(lower, "orchestrator") {
		return "gemini"
	}
	return ""
}

func agBucketFraction(b model.AntigravityQuotaBucket) float64 {
	if b.RemainingFraction != nil {
		f := *b.RemainingFraction
		if f < 0 {
			return 0
		}
		if f > 1 {
			return 1
		}
		return f
	}
	if b.Percentage <= 0 {
		return 0
	}
	if b.Percentage >= 100 {
		return 1
	}
	return float64(b.Percentage) / 100.0
}

func agBilledAtMs(ev model.AGUsageEvent) int64 {
	if ev.TimestampMs <= 0 {
		return 0
	}
	if ev.DurationMs != nil && *ev.DurationMs > 0 {
		return ev.TimestampMs + int64(*ev.DurationMs)
	}
	return ev.TimestampMs
}

type agQuotaCheckpoint struct {
	AtMs             int64   `json:"atMs"`
	Fraction         float64 `json:"fraction"`
	ObservedCost     float64 `json:"observedCost"`
	ObservedTokens   int64   `json:"observedTokens"`
	ObservedRequests int     `json:"observedRequests"`
	UnpricedRequests int     `json:"unpricedRequests"`
	PricingMode      string  `json:"pricingMode"`
	ZeroRequestDrop  bool    `json:"zeroRequestDrop,omitempty"`
}

type agQuotaSampleRecord struct {
	ID                string              `json:"id"` // email::bucketKey
	ResetTimeMs       int64               `json:"resetTimeMs"`
	Active            bool                `json:"active"`
	LastAt            int64               `json:"lastAt"`
	Checkpoints       []agQuotaCheckpoint `json:"checkpoints"`
	PendingCheckpoint *agQuotaCheckpoint  `json:"pendingCheckpoint,omitempty"`
	HasRemoteGap      bool                `json:"hasRemoteGap,omitempty"`
	RemoteGapLocked   bool                `json:"remoteGapLocked,omitempty"`
}

type agCalibratedMemory struct {
	BudgetUsd  float64 `json:"budgetUsd"`
	UpdatedAt  int64   `json:"updatedAt"`
	Confidence string  `json:"confidence"`
}

type agTrackerDisk struct {
	Samples  []agQuotaSampleRecord         `json:"samples"`
	Memories map[string]agCalibratedMemory `json:"memories"` // key: email::bucketKey
}

func hasAGUnmeasuredDrop(prev, cur agQuotaCheckpoint) bool {
	if cur.ObservedRequests != prev.ObservedRequests || cur.ObservedTokens < prev.ObservedTokens {
		return false
	}
	drop := prev.Fraction - cur.Fraction
	return (drop > 0.005 && (cur.ObservedRequests == 0 || cur.ZeroRequestDrop)) ||
		(drop >= 0.02 && cur.AtMs-prev.AtMs >= 60_000)
}

type agQuotaTracker struct {
	mu       sync.RWMutex
	path     string
	samples  []agQuotaSampleRecord
	memories map[string]agCalibratedMemory
}

func newAGQuotaTracker(cacheDir string) *agQuotaTracker {
	p := ""
	if cacheDir != "" {
		p = filepath.Join(cacheDir, "quota_calibration_v1.json")
	}
	t := &agQuotaTracker{
		path:     p,
		memories: make(map[string]agCalibratedMemory),
	}
	t.loadFromDisk()
	return t
}

func (t *agQuotaTracker) loadFromDisk() {
	if t.path == "" {
		return
	}
	raw, err := readFileLimited(t.path, 4*1024*1024)
	if err != nil {
		return
	}
	var disk agTrackerDisk
	if json.Unmarshal(raw, &disk) == nil {
		t.samples = disk.Samples
		if disk.Memories != nil {
			t.memories = disk.Memories
		}
	}
}

func (t *agQuotaTracker) saveLocked() {
	if t.path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(t.path), 0o700)
	if b, err := json.Marshal(agTrackerDisk{Samples: t.samples, Memories: t.memories}); err == nil {
		_ = persistence.AtomicWriteFile(t.path, b, 0o600)
	}
}

// Observe 记录某账号一次真实额度刷新结果，更新检查点并执行分段防 RemoteGap 校准与跨周期 EWMA 记忆。
func (t *agQuotaTracker) Observe(
	acc model.StoredAntigravityAccount,
	events []model.AGUsageEvent,
	rates []model.AGPricingRate,
	pricingMode string,
	nowMs int64,
) []model.AGBucketEstimate {
	return t.ObserveWithGuard(acc, events, rates, pricingMode, nowMs, nil)
}

// ObserveWithGuard 在 Observe 基础上支持对疑似并发跨端消耗桶阻断 EWMA 记忆写入，防止异常陡降拉崩本机预算基准。
func (t *agQuotaTracker) ObserveWithGuard(
	acc model.StoredAntigravityAccount,
	events []model.AGUsageEvent,
	rates []model.AGPricingRate,
	pricingMode string,
	nowMs int64,
	suppressMemoryBuckets map[string]bool,
) []model.AGBucketEstimate {
	if acc.Quota == nil || len(acc.Quota.Buckets) == 0 {
		return nil
	}
	email := normalizeAGEmail(acc.Email)
	if email == "" {
		return nil
	}
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	estimates := make([]model.AGBucketEstimate, 0, len(acc.Quota.Buckets))
	dirty := false

	for _, b := range acc.Quota.Buckets {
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
			// 重置时间已过：视为已满血待启动
			frac = 1.0
		}
		cycleStartMs := nowMs - windowMs
		if resetMs > nowMs {
			cycleStartMs = resetMs - windowMs
		}
		historyID := email + "::" + b.Key

		// 若同一桶在本周期起始前已有上轮活跃记录，裁剪重叠部分避免跨轮污染
		if resetMs > nowMs && frac < 1.0 {
			var bestPrev *agQuotaSampleRecord
			for i := range t.samples {
				s := &t.samples[i]
				if s.ID == historyID && s.Active &&
					s.ResetTimeMs > cycleStartMs+agCycleOverlapMs &&
					s.ResetTimeMs < resetMs-agResetTimeJitterMs &&
					s.LastAt > cycleStartMs && s.LastAt < s.ResetTimeMs && s.LastAt <= nowMs {
					if bestPrev == nil || s.ResetTimeMs > bestPrev.ResetTimeMs {
						bestPrev = s
					}
				}
			}
			if bestPrev != nil {
				cycleStartMs = bestPrev.LastAt
			}
		}

		type cycleEntry struct {
			billedAt int64
			cost     float64
			priced   bool
			tokens   int64
		}
		var cycleEntries []cycleEntry
		var obsCost float64
		var obsTokens int64
		obsReqs, unpriced := 0, 0
		for _, ev := range events {
			if agRequestPoolKey(ev.Model) != poolKey {
				continue
			}
			if evEmail := normalizeAGEmail(ev.AccountEmail); evEmail != email {
				continue
			}
			billedAt := agBilledAtMs(ev)
			if billedAt <= cycleStartMs || billedAt > nowMs {
				continue
			}
			c, ok := estimateAGEventCost(ev, rates, pricingMode)
			tok := ev.InputTokens + ev.CacheReadTokens + ev.OutputTokens
			cycleEntries = append(cycleEntries, cycleEntry{billedAt: billedAt, cost: c, priced: ok, tokens: tok})
			if ok {
				obsCost += c
			} else {
				unpriced++
			}
			obsTokens += tok
			obsReqs++
		}

		measureUntil := func(limitMs int64) (float64, int64, int, int) {
			var c float64
			var tok int64
			reqs, unp := 0, 0
			for _, e := range cycleEntries {
				if e.billedAt <= limitMs {
					if e.priced {
						c += e.cost
					} else {
						unp++
					}
					tok += e.tokens
					reqs++
				}
			}
			return c, tok, reqs, unp
		}

		currentCp := agQuotaCheckpoint{
			AtMs:             nowMs,
			Fraction:         frac,
			ObservedCost:     obsCost,
			ObservedTokens:   obsTokens,
			ObservedRequests: obsReqs,
			UnpricedRequests: unpriced,
			PricingMode:      pricingMode,
		}

		var checkpoints []agQuotaCheckpoint
		var pendingCp *agQuotaCheckpoint
		remoteGapLocked := false
		currentIdx := -1
		if resetMs > nowMs && frac < 1.0 {
			for i := range t.samples {
				if t.samples[i].ID == historyID && absInt64(t.samples[i].ResetTimeMs-resetMs) <= agResetTimeJitterMs {
					currentIdx = i
					break
				}
			}
			var existing *agQuotaSampleRecord
			if currentIdx >= 0 {
				existing = &t.samples[currentIdx]
			}
			var compatible []agQuotaCheckpoint
			if existing != nil {
				for _, cp := range existing.Checkpoints {
					if cp.PricingMode == pricingMode || (cp.PricingMode == "" && pricingMode == "standard") {
						compatible = append(compatible, cp)
					}
				}
				if existing.RemoteGapLocked || (existing.HasRemoteGap && len(compatible) < len(existing.Checkpoints)) {
					remoteGapLocked = true
				}
			}
			recoverCp := func(cp agQuotaCheckpoint) agQuotaCheckpoint {
				rc, rt, rr, ru := measureUntil(cp.AtMs)
				if rt >= cp.ObservedTokens && (rr > cp.ObservedRequests || (rr == cp.ObservedRequests && (math.Abs(rc-cp.ObservedCost) > 1e-9 || ru != cp.UnpricedRequests))) {
					cp.ObservedCost, cp.ObservedTokens, cp.ObservedRequests, cp.UnpricedRequests = rc, rt, rr, ru
				}
				return cp
			}
			for _, cp := range compatible {
				checkpoints = append(checkpoints, recoverCp(cp))
			}
			var lastCp *agQuotaCheckpoint
			if len(checkpoints) > 0 {
				lastCp = &checkpoints[len(checkpoints)-1]
			}
			var prevPending *agQuotaCheckpoint
			if existing != nil && existing.PendingCheckpoint != nil && lastCp != nil &&
				existing.PendingCheckpoint.AtMs > lastCp.AtMs && existing.PendingCheckpoint.AtMs < nowMs {
				rec := recoverCp(*existing.PendingCheckpoint)
				prevPending = &rec
			}
			pendingGap := prevPending != nil && hasAGUnmeasuredDrop(*prevPending, currentCp)
			switch {
			case lastCp == nil:
				checkpoints = append(checkpoints, currentCp)
			case pendingGap || hasAGUnmeasuredDrop(*lastCp, currentCp):
				if pendingGap {
					checkpoints = append(checkpoints, *prevPending)
				}
				mark := currentCp
				if obsReqs == 0 {
					mark.ZeroRequestDrop = true
				}
				checkpoints = append(checkpoints, mark)
			case obsReqs > 0 && obsReqs >= lastCp.ObservedRequests && obsTokens >= lastCp.ObservedTokens &&
				(lastCp.Fraction-frac >= 0.005 || (frac < lastCp.Fraction && obsReqs > lastCp.ObservedRequests)):
				checkpoints = append(checkpoints, currentCp)
			case obsReqs > 0 && obsReqs >= lastCp.ObservedRequests && obsTokens >= lastCp.ObservedTokens:
				if prevPending != nil && prevPending.Fraction == frac && prevPending.ObservedRequests == obsReqs && prevPending.ObservedTokens == obsTokens {
					pendingCp = prevPending
				} else {
					cp := currentCp
					pendingCp = &cp
				}
			}
		}

		suppressed := suppressMemoryBuckets != nil && suppressMemoryBuckets[b.Key]
		est, hasRemoteGap, nextLocked := t.computeBucketEstimateLocked(
			historyID, acc.Quota.SubscriptionTier, b, poolKey, period,
			frac, cycleStartMs, resetMs, nowMs,
			currentCp, checkpoints, remoteGapLocked || suppressed, !suppressed,
		)
		if suppressed {
			hasRemoteGap = true
			est.HasRemoteGap = true
		}
		estimates = append(estimates, est)

		if resetMs > nowMs && frac < 1.0 {
			evicted := len(checkpoints) - agMaxCheckpoints
			activeCps := checkpoints
			if evicted > 0 {
				activeCps = checkpoints[evicted:]
			}
			rec := agQuotaSampleRecord{
				ID:                historyID,
				ResetTimeMs:       resetMs,
				Active:            true,
				LastAt:            nowMs,
				Checkpoints:       activeCps,
				PendingCheckpoint: pendingCp,
				HasRemoteGap:      hasRemoteGap,
				RemoteGapLocked:   nextLocked,
			}
			if currentIdx >= 0 {
				t.samples[currentIdx] = rec
			} else {
				t.samples = append(t.samples, rec)
			}
			dirty = true
		}
	}

	if dirty {
		cutoff := nowMs - agSevenDaysMs
		kept := t.samples[:0]
		for _, s := range t.samples {
			if s.ResetTimeMs > cutoff {
				kept = append(kept, s)
			}
		}
		if len(kept) > agMaxQuotaSamples {
			kept = kept[len(kept)-agMaxQuotaSamples:]
		}
		t.samples = kept
		t.saveLocked()
	}
	return estimates
}
