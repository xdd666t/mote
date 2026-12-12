package antigravity

import (
	"context"
	"maps"
	"slices"
	"sync"

	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/usage"
)

type agProjWatermark struct {
	indexEpoch  uint64
	accountKey  string
	anchorAt    int64
	quota       string
	pricingMode string
	budgetMode  string
	floorClamp  int
	crossReset  bool
}

type agProjCacheEntry struct {
	wm         agProjWatermark
	checkedAt  int64
	validUntil int64
}

// 只保留投影实际读取的分桶，释放全平台排序副本。
type agLiveIndex struct {
	revision     uint64
	manual       map[string]string
	fallback     string
	timeline     []agTimelineCheck
	byAccount    map[string][]spi.UsageEvent
	unattributed []spi.UsageEvent
}

type agLiveQuotaCache struct {
	mu        sync.Mutex
	index     *agLiveIndex
	rates     []spi.PricingRate
	matcher   *usage.RateMatcher
	epoch     uint64
	projMarks map[string]agProjCacheEntry
}

// 时间线服务提供查询快照，没有版本号。只复核实际依赖时间线的记录，
// 实例绑定和手工归属优先，不能因为切号而覆盖这些记录。
func (c *agLiveIndex) sameAttribution(a agAttribution) bool {
	if c.fallback != a.fallback || !maps.Equal(c.manual, a.manual) {
		return false
	}
	for _, row := range c.timeline {
		if a.atTime(row.timestamp) != row.key {
			return false
		}
	}
	return true
}

func (c *agLiveQuotaCache) invalidateProjections() {
	c.epoch++
	clear(c.projMarks)
}

func (p *Plugin) invalidateCalibration() {
	p.liveCache.mu.Lock()
	p.liveCache.invalidateProjections()
	p.liveCache.mu.Unlock()
}

func (p *Plugin) getLiveQuotaIndex(ctx context.Context) (*agLiveIndex, *usage.RateMatcher, uint64) {
	s := p.scanner
	s.refresh(ctx, false, false, p.boundInstanceScanDirs(ctx))
	c := &p.liveCache
	// 并发投影只构建一次。同一把锁内发布索引、计价器和对应的投影版本。
	c.mu.Lock()
	defer c.mu.Unlock()
	a := p.attribution(ctx)
	same := c.index != nil && c.index.sameAttribution(a)
	s.mu.Lock()
	revision := s.revision
	rebuild := !same || c.index.revision != revision
	var events []spi.UsageEvent
	if rebuild {
		events = slices.Clone(s.cached)
	}
	s.mu.Unlock()
	if rebuild {
		checks := a.apply(events, true)
		idx := usage.BuildEventIndex(events)
		c.index = &agLiveIndex{
			revision: revision, manual: a.manual, fallback: a.fallback, timeline: checks,
			byAccount: idx.ByAccountDESC, unattributed: idx.UnattributedDESC,
		}
		c.invalidateProjections()
	}
	rates := p.PricingRates()
	if c.matcher == nil || !slices.Equal(c.rates, rates) {
		c.rates = rates
		c.matcher = usage.NewRateMatcher(rates)
		c.invalidateProjections()
	}
	return c.index, c.matcher, c.epoch
}

func (p *Plugin) shouldSkipLiveProjection(accID string, wm agProjWatermark, nowMs int64) bool {
	p.liveCache.mu.Lock()
	defer p.liveCache.mu.Unlock()
	ent, ok := p.liveCache.projMarks[accID]
	if !ok || ent.wm != wm {
		return false
	}
	return nowMs >= ent.checkedAt && (ent.validUntil == 0 || nowMs < ent.validUntil)
}

func (p *Plugin) recordLiveProjection(accID string, wm agProjWatermark, nowMs, validUntil int64) {
	p.liveCache.mu.Lock()
	defer p.liveCache.mu.Unlock()
	if wm.indexEpoch != p.liveCache.epoch || p.liveCache.projMarks[accID].checkedAt > nowMs {
		return
	}
	if p.liveCache.projMarks == nil {
		p.liveCache.projMarks = make(map[string]agProjCacheEntry, 16)
	}
	p.liveCache.projMarks[accID] = agProjCacheEntry{wm: wm, checkedAt: nowMs, validUntil: validUntil}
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
