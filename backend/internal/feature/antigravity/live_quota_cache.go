package antigravity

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

type agProjWatermark struct {
	indexEpoch  uint64
	evSig       usage.EventSignature
	anchorAt    int64
	quotaHash   uint64
	pricingMode string
	budgetMode  string
	floorClamp  int
	crossReset  bool
}

type agProjCacheEntry struct {
	wm          agProjWatermark
	nextResetAt int64
}

type agLiveQuotaCache struct {
	mu           sync.Mutex
	epoch        atomic.Uint64
	lastRawSig   usage.EventSignature
	lastAttrHash uint64
	lastBuiltAt  time.Time
	index        *usage.EventIndex
	matcher      *usage.RateMatcher
	matcherCount int
	projMarks    map[string]agProjCacheEntry
}

func (c *agLiveQuotaCache) bumpEpoch() {
	c.epoch.Add(1)
}

func hashRawBytes(b []byte) uint64 {
	h := fnv.New64a()
	_, _ = h.Write(b)
	return h.Sum64()
}

func (p *Plugin) getLiveQuotaIndex(ctx context.Context, pricingMode string) (*usage.EventIndex, *usage.RateMatcher) {
	if p.scanner == nil {
		return usage.BuildEventIndex(nil), usage.NewRateMatcher(p.PricingRates())
	}
	rawEvents, _ := p.scanner.ScanWithBoundDirs(ctx, false, false, p.boundInstanceScanDirs(ctx))
	rawSig := usage.ComputeEventsSignature(rawEvents)

	singleFallback := ""
	if p.svc.Store != nil {
		if accs, err := p.svc.Store.ListAccounts(ctx); err == nil && len(accs) == 1 {
			singleFallback = p.UsageAccountKey(accs[0])
		}
	}
	var manualMap map[string]string
	var lookupTimeline func(int64) string
	if p.svc.Events != nil {
		manualMap = p.svc.Events.ListManualAttributions(PlatformID)
		lookupTimeline = p.svc.Events.LookupUsageTimelineBatch(PlatformID)
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(singleFallback))
	_, _ = h.Write([]byte{byte(len(manualMap)), byte(len(manualMap) >> 8)})
	for k, v := range manualMap {
		_, _ = h.Write([]byte(k))
		_, _ = h.Write([]byte(v))
	}
	attrHash := h.Sum64()

	p.liveCache.mu.Lock()
	if p.liveCache.index != nil &&
		p.liveCache.lastRawSig == rawSig &&
		p.liveCache.lastAttrHash == attrHash &&
		time.Since(p.liveCache.lastBuiltAt) < 10*time.Second {
		idx, m := p.liveCache.index, p.liveCache.matcher
		p.liveCache.mu.Unlock()
		return idx, m
	}
	p.liveCache.mu.Unlock()

	attributed := rawEvents
	needAttr := false
	for i := range rawEvents {
		if rawEvents[i].AccountEmail == "" {
			needAttr = true
			break
		}
	}
	if needAttr && (len(manualMap) > 0 || lookupTimeline != nil || singleFallback != "") {
		attributed = append([]spi.UsageEvent(nil), rawEvents...)
		for i := range attributed {
			if attributed[i].AccountEmail != "" {
				continue
			}
			if len(manualMap) > 0 {
				if manual := manualMap[attributed[i].ConversationID]; manual != "" {
					attributed[i].AccountEmail = manual
				}
			}
			if attributed[i].AccountEmail == "" && lookupTimeline != nil {
				attributed[i].AccountEmail = lookupTimeline(attributed[i].TimestampMs)
			}
			if attributed[i].AccountEmail == "" && singleFallback != "" {
				attributed[i].AccountEmail = singleFallback
			}
		}
	}

	idx := usage.BuildEventIndex(attributed)
	rates := p.PricingRates()
	p.liveCache.mu.Lock()
	matcher := p.liveCache.matcher
	if matcher == nil || p.liveCache.matcherCount != len(rates) {
		matcher = usage.NewRateMatcher(rates)
		p.liveCache.matcher = matcher
		p.liveCache.matcherCount = len(rates)
	}
	p.liveCache.lastRawSig = rawSig
	p.liveCache.lastAttrHash = attrHash
	p.liveCache.lastBuiltAt = time.Now()
	p.liveCache.index = idx
	p.liveCache.mu.Unlock()
	return idx, matcher
}

func (p *Plugin) shouldSkipLiveProjection(accID string, wm agProjWatermark, nowMs int64) bool {
	p.liveCache.mu.Lock()
	defer p.liveCache.mu.Unlock()
	ent, ok := p.liveCache.projMarks[accID]
	if !ok || ent.wm != wm {
		return false
	}
	return ent.nextResetAt == 0 || nowMs < ent.nextResetAt
}

func (p *Plugin) recordLiveProjection(accID string, wm agProjWatermark, nextResetAt int64) {
	p.liveCache.mu.Lock()
	if p.liveCache.projMarks == nil {
		p.liveCache.projMarks = make(map[string]agProjCacheEntry, 16)
	}
	p.liveCache.projMarks[accID] = agProjCacheEntry{wm: wm, nextResetAt: nextResetAt}
	p.liveCache.mu.Unlock()
}

func (p *Plugin) measurePoolWindowDESC(descEvents []spi.UsageEvent, pool string, startMs, endMs int64, matcher *usage.RateMatcher, mode string) (float64, int64, int, int) {
	return usage.SumEventsWindowDESC(
		descEvents,
		func(ev spi.UsageEvent) bool { return eventPoolKey(ev.Model) == pool },
		resolveAGPricingKey,
		startMs,
		endMs,
		matcher,
		mode,
	)
}

func normalizeAGAccountKey(key string) string {
	return strings.ToLower(strings.TrimSpace(key))
}
