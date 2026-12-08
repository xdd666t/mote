package codex

import (
	"context"
	"hash/fnv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/usage"
)

type codexProjWatermark struct {
	indexEpoch  uint64
	evSig       usage.EventSignature
	anchorAt    int64
	quotaHash   uint64
	pricingMode string
	budgetMode  string
	floorClamp  int
	crossReset  bool
}

type codexProjCacheEntry struct {
	wm          codexProjWatermark
	nextResetAt int64
}

type codexLiveQuotaCache struct {
	mu           sync.Mutex
	epoch        atomic.Uint64
	lastRawSig   usage.EventSignature
	lastBuiltAt  time.Time
	index        *usage.EventIndex
	matcher      *usage.RateMatcher
	matcherCount int
	projMarks    map[string]codexProjCacheEntry
}

func hashCodexBytes(b []byte) uint64 {
	h := fnv.New64a()
	_, _ = h.Write(b)
	return h.Sum64()
}

func (p *Plugin) getLiveQuotaIndex(ctx context.Context, pricingMode string) (*usage.EventIndex, *usage.RateMatcher, error) {
	res, err := p.ScanOrFetchEvents(ctx, spi.UsageScanReq{PricingMode: pricingMode})
	if err != nil {
		return nil, nil, err
	}
	sig := usage.ComputeEventsSignature(res.Events)
	p.liveCache.mu.Lock()
	if p.liveCache.index != nil && p.liveCache.lastRawSig == sig && time.Since(p.liveCache.lastBuiltAt) < 10*time.Second {
		idx, m := p.liveCache.index, p.liveCache.matcher
		p.liveCache.mu.Unlock()
		return idx, m, nil
	}
	p.liveCache.mu.Unlock()

	idx := usage.BuildEventIndex(res.Events)
	rates := usage.MergePricingRates(p.PricingRates(), usage.DefaultStandardLLMRates())
	p.liveCache.mu.Lock()
	matcher := p.liveCache.matcher
	if matcher == nil || p.liveCache.matcherCount != len(rates) {
		matcher = usage.NewRateMatcher(rates)
		p.liveCache.matcher = matcher
		p.liveCache.matcherCount = len(rates)
	}
	p.liveCache.lastRawSig = sig
	p.liveCache.lastBuiltAt = time.Now()
	p.liveCache.index = idx
	p.liveCache.mu.Unlock()
	return idx, matcher, nil
}

func (p *Plugin) shouldSkipLiveProjection(accID string, wm codexProjWatermark, nowMs int64) bool {
	p.liveCache.mu.Lock()
	defer p.liveCache.mu.Unlock()
	ent, ok := p.liveCache.projMarks[accID]
	if !ok || ent.wm != wm {
		return false
	}
	return ent.nextResetAt == 0 || nowMs < ent.nextResetAt
}

func (p *Plugin) recordLiveProjection(accID string, wm codexProjWatermark, nextResetAt int64) {
	p.liveCache.mu.Lock()
	if p.liveCache.projMarks == nil {
		p.liveCache.projMarks = make(map[string]codexProjCacheEntry, 16)
	}
	p.liveCache.projMarks[accID] = codexProjCacheEntry{wm: wm, nextResetAt: nextResetAt}
	p.liveCache.mu.Unlock()
}

func normalizeCodexAccountKey(key string) string {
	return strings.ToLower(strings.TrimSpace(key))
}
