package usage

import (
	"math"
	"sort"
	"strings"
	"time"

	"mote/backend/internal/feature/aihub/model"
)

const (
	agSeriesBuckets  = 32
	agHeatmapBuckets = 371
)

func isAGAuxiliaryRequest(ev model.AGUsageEvent) bool {
	return ev.Kind == "compaction" || ev.Role == "compaction" || ev.Kind == "checkpoint" || ev.Role == "checkpoint"
}

func agRetryErrorList(ev model.AGUsageEvent) []string {
	if len(ev.RetryErrors) == 0 {
		return nil
	}
	var out []string
	for _, msg := range ev.RetryErrors {
		trimmed := strings.TrimSpace(msg)
		if trimmed != "" && trimmed != ev.Error {
			out = append(out, trimmed)
		}
	}
	return out
}

// annotateAGCacheAnomalies 检测同会话同模型 3 分钟内的缓存清空、命中率骤降或连续未命中。
func annotateAGCacheAnomalies(events []model.AGUsageEvent) map[string]model.AGCacheAnomaly {
	out := make(map[string]model.AGCacheAnomaly)
	if len(events) == 0 {
		return out
	}
	ordered := make([]model.AGUsageEvent, 0, len(events))
	cachedModels := make(map[string]struct{})
	for _, ev := range events {
		if ev.ConversationID == "" || ev.TimestampMs <= 0 || ev.Status == "error" {
			continue
		}
		ordered = append(ordered, ev)
		if ev.CacheReadTokens > 0 {
			cachedModels[agModelIdentity(ev.Model)] = struct{}{}
		}
	}
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].TimestampMs != ordered[j].TimestampMs {
			return ordered[i].TimestampMs < ordered[j].TimestampMs
		}
		return ordered[i].ID < ordered[j].ID
	})

	type prevState struct {
		tsMs      int64
		cache     int64
		hit       float64
		totalIn   int64
		anomalous bool
	}
	lastByKey := make(map[string]prevState)
	for _, ev := range ordered {
		if ev.Kind == "compaction" || ev.Role == "compaction" {
			prefix := ev.ConversationID + "::"
			for k := range lastByKey {
				if strings.HasPrefix(k, prefix) {
					delete(lastByKey, k)
				}
			}
			continue
		}
		if ev.Kind == "checkpoint" || ev.Role == "checkpoint" {
			continue
		}
		modelID := agModelIdentity(ev.Model)
		key := ev.ConversationID + "::" + modelID
		totalIn := ev.InputTokens + ev.CacheReadTokens
		if totalIn <= 0 {
			continue
		}
		curHit := math.Round((float64(ev.CacheReadTokens)/float64(totalIn)*100.0)*10) / 10
		anomalous := false
		if prev, ok := lastByKey[key]; ok && totalIn >= 4000 && float64(totalIn) >= float64(prev.totalIn)*0.6 {
			gapMs := ev.TimestampMs - prev.tsMs
			if gapMs >= 0 && gapMs <= 180_000 {
				if prev.cache >= 4000 && prev.hit >= 50 {
					if ev.CacheReadTokens == 0 {
						out[ev.ID] = model.AGCacheAnomaly{Kind: "cleared", GapMs: gapMs, PrevHit: prev.hit, CurHit: 0, PrevCache: prev.cache, CurCache: 0, PrevTotalIn: prev.totalIn}
						anomalous = true
					} else if prev.hit-curHit >= 40 && curHit < 20 && float64(ev.CacheReadTokens) < float64(prev.cache)*0.5 {
						out[ev.ID] = model.AGCacheAnomaly{Kind: "dropped", GapMs: gapMs, PrevHit: prev.hit, CurHit: curHit, PrevCache: prev.cache, CurCache: ev.CacheReadTokens, PrevTotalIn: prev.totalIn}
						anomalous = true
					}
				} else if ev.CacheReadTokens == 0 {
					if _, hasCached := cachedModels[modelID]; hasCached && (prev.anomalous || prev.totalIn >= 16000) {
						out[ev.ID] = model.AGCacheAnomaly{Kind: "missed", GapMs: gapMs, PrevHit: prev.hit, CurHit: 0, PrevCache: prev.cache, CurCache: 0, PrevTotalIn: prev.totalIn}
						anomalous = true
					}
				}
			}
		}
		if totalIn >= 2000 {
			lastByKey[key] = prevState{tsMs: ev.TimestampMs, cache: ev.CacheReadTokens, hit: curHit, totalIn: totalIn, anomalous: anomalous}
		}
	}
	return out
}

type agResolvedWindow struct {
	startMs int64
	endMs   int64
	resetMs int64
	status  string // "active" | "unstarted" | "expired" | "fallback"
	pools   map[string]agPoolWindow
}

type agPoolWindow struct {
	startMs int64
	resetMs int64
	state   string
}

func resolveAGWeeklyWindow(acc *model.StoredAntigravityAccount, nowMs int64) agResolvedWindow {
	rollingStart := nowMs - agSevenDaysMs
	res := agResolvedWindow{
		startMs: rollingStart,
		endMs:   nowMs,
		status:  "fallback",
		pools:   make(map[string]agPoolWindow),
	}
	if acc == nil || acc.Quota == nil || len(acc.Quota.Buckets) == 0 {
		return res
	}
	var activeStart, activeReset, expiredStart, unstartedStart int64
	hasActive, hasExpired, hasUnstarted, allUnstarted := false, false, false, true
	for _, b := range acc.Quota.Buckets {
		period := strings.ToLower(strings.TrimSpace(b.Period))
		if period != "weekly" && !strings.Contains(strings.ToLower(b.Key), "weekly") {
			continue
		}
		poolKey := agBucketPoolKey(b.Group, b.Key)
		if poolKey == "" {
			continue
		}
		frac := agBucketFraction(b)
		pw := agPoolWindow{startMs: rollingStart, resetMs: b.ResetAt, state: "unknown"}
		if b.ResetAt > 0 {
			if b.ResetAt > nowMs {
				pw.state = "active"
				pw.startMs = b.ResetAt - agSevenDaysMs
				allUnstarted = false
				if !hasActive || pw.startMs < activeStart {
					activeStart = pw.startMs
				}
				if !hasActive || b.ResetAt < activeReset {
					activeReset = b.ResetAt
				}
				hasActive = true
			} else {
				pw.state = "expired"
				pw.startMs = b.ResetAt
				if pw.startMs < rollingStart {
					pw.startMs = rollingStart
				}
				allUnstarted = false
				if !hasExpired || pw.startMs < expiredStart {
					expiredStart = pw.startMs
				}
				hasExpired = true
			}
		} else if frac >= 1.0 {
			pw.state = "unstarted"
			if acc.LastRefreshedAt > 0 && acc.LastRefreshedAt <= nowMs {
				pw.startMs = acc.LastRefreshedAt
			} else {
				pw.startMs = nowMs
			}
			if !hasUnstarted || pw.startMs < unstartedStart {
				unstartedStart = pw.startMs
			}
			hasUnstarted = true
		} else {
			allUnstarted = false
		}
		res.pools[poolKey] = pw
	}

	switch {
	case hasActive:
		res.status = "active"
		res.startMs = activeStart
		if hasExpired && expiredStart < res.startMs {
			res.startMs = expiredStart
		}
		res.resetMs = activeReset
	case hasExpired:
		res.status = "expired"
		res.startMs = expiredStart
	case hasUnstarted && allUnstarted:
		res.status = "unstarted"
		res.startMs = unstartedStart
	}
	return res
}

func (w agResolvedWindow) matchesEvent(ev model.AGUsageEvent) bool {
	if ev.TimestampMs <= 0 || ev.TimestampMs > w.endMs {
		return false
	}
	billed := agBilledAtMs(ev)
	if billed < w.startMs || billed > w.endMs {
		return false
	}
	if len(w.pools) > 0 {
		if pool, ok := w.pools[agRequestPoolKey(ev.Model)]; ok {
			if pool.state == "active" || pool.state == "expired" {
				return billed >= pool.startMs
			}
			if pool.state == "unstarted" {
				return billed >= pool.startMs
			}
		}
	}
	return true
}

func resolveAGDateRange(preset string, nowMs int64, oldestMs int64, targetAcc *model.StoredAntigravityAccount) agResolvedWindow {
	p := strings.TrimSpace(preset)
	if p == "" || p == "weeklyQuota" {
		return resolveAGWeeklyWindow(targetAcc, nowMs)
	}
	nowTime := time.UnixMilli(nowMs)
	dayStart := time.Date(nowTime.Year(), nowTime.Month(), nowTime.Day(), 0, 0, 0, 0, nowTime.Location())
	w := agResolvedWindow{endMs: nowMs, status: "range"}
	switch p {
	case "today":
		w.startMs = dayStart.UnixMilli()
	case "24h":
		w.startMs = nowMs - 24*60*60*1000
	case "yesterday":
		w.endMs = dayStart.UnixMilli()
		w.startMs = dayStart.AddDate(0, 0, -1).UnixMilli()
	case "week":
		offset := (int(dayStart.Weekday()) + 6) % 7
		w.startMs = dayStart.AddDate(0, 0, -offset).UnixMilli()
	case "30d":
		w.startMs = dayStart.AddDate(0, 0, -29).UnixMilli()
	case "all":
		if oldestMs > 0 && oldestMs < nowMs {
			w.startMs = oldestMs
		} else {
			w.startMs = dayStart.AddDate(0, 0, -29).UnixMilli()
		}
	default:
		w.startMs = dayStart.UnixMilli()
	}
	return w
}

func computeAGDashboardMetrics(selected []model.AGUsageEvent, win agResolvedWindow, rates []model.AGPricingRate, pricingMode string) (
	totalTokens, inputTok, cacheTok, outputTok, thinkTok int64,
	costSum float64, pricedCount, successCnt, errCnt, recCnt, retryErrCnt int,
	series []model.AGSeriesPoint, heatmap []model.AGHeatmapCell, models []model.AGModelStat,
) {
	series = make([]model.AGSeriesPoint, agSeriesBuckets)
	heatmap = make([]model.AGHeatmapCell, agHeatmapBuckets)

	spanMs := win.endMs - win.startMs
	if spanMs < 60_000 {
		spanMs = 60_000
	}
	heatStep := float64(spanMs) / float64(agHeatmapBuckets)
	for i := 0; i < agHeatmapBuckets; i++ {
		heatmap[i].StartMs = win.startMs + int64(float64(i)*heatStep)
		heatmap[i].EndMs = win.startMs + int64(float64(i+1)*heatStep)
	}

	type modelAccum struct {
		stat      model.AGModelStat
		costSum   float64
		ttfts     []float64
		streamOut int64
		streamDur float64
		wholeOut  int64
		wholeDur  float64
		tpsList   []float64
	}
	byModel := make(map[string]*modelAccum)

	for _, ev := range selected {
		mid := agModelIdentity(ev.Model)
		acc, ok := byModel[mid]
		if !ok {
			acc = &modelAccum{
				stat: model.AGModelStat{
					ID:            mid,
					HealthBuckets: make([]model.AGHealthBucket, agSeriesBuckets),
				},
			}
			byModel[mid] = acc
		}
		tok := ev.InputTokens + ev.CacheReadTokens + ev.OutputTokens
		totalTokens += tok
		inputTok += ev.InputTokens
		cacheTok += ev.CacheReadTokens
		outputTok += ev.OutputTokens
		thinkTok += ev.ThinkingTokens

		acc.stat.Requests++
		acc.stat.Tokens += tok
		acc.stat.InputTokens += ev.InputTokens
		acc.stat.CacheReadTokens += ev.CacheReadTokens
		acc.stat.OutputTokens += ev.OutputTokens
		acc.stat.ThinkingTokens += ev.ThinkingTokens

		sIdx := int(math.Floor(float64(ev.TimestampMs-win.startMs) / float64(spanMs) * float64(agSeriesBuckets)))
		if sIdx < 0 {
			sIdx = 0
		} else if sIdx >= agSeriesBuckets {
			sIdx = agSeriesBuckets - 1
		}
		hb := &acc.stat.HealthBuckets[sIdx]
		switch ev.Status {
		case "success":
			successCnt++
			acc.stat.Success++
			hb.Good++
		case "error":
			errCnt++
			acc.stat.Errors++
			hb.Errors++
		default:
			recCnt++
			acc.stat.Recorded++
			hb.Recorded++
		}
		reCnt := len(agRetryErrorList(ev))
		if reCnt == 0 && ev.Status != "error" && ev.Retries > 0 {
			reCnt = ev.Retries
		}
		retryErrCnt += reCnt
		acc.stat.RetryErrorCount += reCnt
		hb.RetryErrorCount += reCnt

		var evCost float64
		if ev.CostUsd != nil {
			evCost = *ev.CostUsd
			costSum += evCost
			pricedCount++
			acc.costSum += evCost
			acc.stat.Priced++
		} else if c, ok := estimateAGEventCost(ev, rates, pricingMode); ok {
			evCost = c
			costSum += evCost
			pricedCount++
			acc.costSum += evCost
			acc.stat.Priced++
		}

		series[sIdx].Requests++
		series[sIdx].Tokens += tok
		series[sIdx].CostUsd += evCost

		hIdx := int(math.Floor(float64(ev.TimestampMs-win.startMs) / heatStep))
		if hIdx < 0 {
			hIdx = 0
		} else if hIdx >= agHeatmapBuckets {
			hIdx = agHeatmapBuckets - 1
		}
		heatmap[hIdx].Requests++
		heatmap[hIdx].Tokens += tok
		heatmap[hIdx].CostUsd += evCost

		if !isAGAuxiliaryRequest(ev) {
			if ev.TTFTMs != nil && *ev.TTFTMs > 0 {
				acc.ttfts = append(acc.ttfts, *ev.TTFTMs)
			}
			if ev.OutputTokens > 0 {
				if ev.TPSMode == "stream" && ev.TPSDurationMs != nil && *ev.TPSDurationMs > 0 {
					acc.streamOut += ev.OutputTokens
					acc.streamDur += *ev.TPSDurationMs
				} else if ev.DurationMs != nil && *ev.DurationMs > 0 {
					acc.wholeOut += ev.OutputTokens
					acc.wholeDur += *ev.DurationMs
				}
				if ev.TPS != nil && *ev.TPS > 0 {
					acc.tpsList = append(acc.tpsList, *ev.TPS)
				}
			}
		}
	}

	models = make([]model.AGModelStat, 0, len(byModel))
	for _, acc := range byModel {
		st := acc.stat
		if inTotal := st.InputTokens + st.CacheReadTokens; inTotal > 0 {
			v := math.Round((float64(st.CacheReadTokens)/float64(inTotal)*100.0)*10) / 10
			st.CacheHitPercent = &v
		}
		if st.Priced > 0 {
			c := acc.costSum
			st.CostUsd = &c
		}
		if len(acc.ttfts) > 0 {
			sort.Float64s(acc.ttfts)
			var sum float64
			for _, v := range acc.ttfts {
				sum += v
			}
			avg := math.Round(sum / float64(len(acc.ttfts)))
			p50 := agPercentile(acc.ttfts, 0.5)
			p90 := agPercentile(acc.ttfts, 0.9)
			st.AvgTTFTMs, st.P50TTFTMs, st.P90TTFTMs = &avg, &p50, &p90
		}
		if acc.streamDur > 0 {
			v := math.Round((float64(acc.streamOut)*1000.0/acc.streamDur)*10) / 10
			st.AvgTPS = &v
		} else if acc.wholeDur > 0 {
			v := math.Round((float64(acc.wholeOut)*1000.0/acc.wholeDur)*10) / 10
			st.AvgTPS = &v
		}
		if len(acc.tpsList) > 0 {
			sort.Float64s(acc.tpsList)
			peak := acc.tpsList[len(acc.tpsList)-1]
			if len(acc.tpsList) >= 5 {
				q1 := agPercentile(acc.tpsList, 0.25)
				q3 := agPercentile(acc.tpsList, 0.75)
				fence := math.Max(q3+1.5*(q3-q1), q3*1.25)
				for i := len(acc.tpsList) - 1; i >= 0; i-- {
					if acc.tpsList[i] <= fence {
						peak = acc.tpsList[i]
						break
					}
				}
			}
			v := math.Round(peak*10) / 10
			st.PeakTPS = &v
		}
		models = append(models, st)
	}
	sort.Slice(models, func(i, j int) bool {
		if models[i].Tokens != models[j].Tokens {
			return models[i].Tokens > models[j].Tokens
		}
		return models[i].ID < models[j].ID
	})
	return
}

func agPercentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	pos := float64(len(sorted)-1) * p
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	if lo == hi {
		return math.Round(sorted[lo])
	}
	return math.Round(sorted[lo] + (sorted[hi]-sorted[lo])*(pos-float64(lo)))
}
