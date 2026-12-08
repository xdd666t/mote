package usage

import (
	"math"
	"sort"
	"strings"
	"time"

	"mote/backend/internal/ai/spi"
)

const (
	seriesBuckets  = 32
	heatmapBuckets = 371
)

// DateWindow 描述一次用量统计分析的时间起止窗口。
type DateWindow struct {
	StartMs int64
	EndMs   int64
	ResetMs int64
	Status  string // range | active | fallback
}

// DashboardMetrics 汇总仪表盘核心指标、时间序列、热力图与分模型统计。
type DashboardMetrics struct {
	TotalTokens     int64
	InputTokens     int64
	CacheReadTokens int64
	OutputTokens    int64
	ThinkingTokens  int64
	CostSum         float64
	CacheSavingsUsd float64
	PricedCount     int
	SuccessCount    int
	ErrorCount      int
	RecordedCount   int
	RetryErrorCount int
	Series          []spi.SeriesPoint
	Heatmap         []spi.HeatmapCell
	Models          []spi.ModelStat
}

func isAuxiliaryRequest(ev spi.UsageEvent) bool {
	return ev.Kind == "compaction" || ev.Role == "compaction" || ev.Kind == "checkpoint" || ev.Role == "checkpoint"
}

func retryErrorList(ev spi.UsageEvent) []string {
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

// AnnotateCacheAnomalies 检测同会话同模型 3 分钟内的缓存清空、命中率骤降或连续未命中。
func AnnotateCacheAnomalies(events []spi.UsageEvent) map[string]spi.CacheAnomaly {
	out := make(map[string]spi.CacheAnomaly)
	if len(events) == 0 {
		return out
	}
	ordered := make([]spi.UsageEvent, 0, len(events))
	cachedModels := make(map[string]struct{})
	for _, ev := range events {
		if ev.ConversationID == "" || ev.TimestampMs <= 0 || ev.Status == "error" {
			continue
		}
		ordered = append(ordered, ev)
		if ev.CacheReadTokens > 0 {
			cachedModels[NormalizeModelID(ev.Model)] = struct{}{}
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
	lastByConv := make(map[string]map[string]prevState)
	for _, ev := range ordered {
		if ev.Kind == "compaction" || ev.Role == "compaction" {
			delete(lastByConv, ev.ConversationID)
			continue
		}
		if ev.Kind == "checkpoint" || ev.Role == "checkpoint" {
			continue
		}
		modelID := NormalizeModelID(ev.Model)
		totalIn := ev.InputTokens + ev.CacheReadTokens
		if totalIn <= 0 {
			continue
		}
		curHit := math.Round((float64(ev.CacheReadTokens)/float64(totalIn)*100.0)*10) / 10
		anomalous := false
		convModels := lastByConv[ev.ConversationID]
		if prev, ok := convModels[modelID]; ok && totalIn >= 4000 && float64(totalIn) >= float64(prev.totalIn)*0.6 {
			gapMs := ev.TimestampMs - prev.tsMs
			if gapMs >= 0 && gapMs <= 180_000 {
				if prev.cache >= 4000 && prev.hit >= 50 {
					if ev.CacheReadTokens == 0 {
						out[ev.ID] = spi.CacheAnomaly{
							Kind: "cleared", GapMs: gapMs, PrevHit: prev.hit, CurHit: 0,
							PrevCache: prev.cache, CurCache: 0, PrevTotalIn: prev.totalIn,
						}
						anomalous = true
					} else if prev.hit-curHit >= 40 && curHit < 20 && float64(ev.CacheReadTokens) < float64(prev.cache)*0.5 {
						out[ev.ID] = spi.CacheAnomaly{
							Kind: "dropped", GapMs: gapMs, PrevHit: prev.hit, CurHit: curHit,
							PrevCache: prev.cache, CurCache: ev.CacheReadTokens, PrevTotalIn: prev.totalIn,
						}
						anomalous = true
					}
				} else if ev.CacheReadTokens == 0 {
					if _, hasCached := cachedModels[modelID]; hasCached && (prev.anomalous || prev.totalIn >= 16000) {
						out[ev.ID] = spi.CacheAnomaly{
							Kind: "missed", GapMs: gapMs, PrevHit: prev.hit, CurHit: 0,
							PrevCache: prev.cache, CurCache: 0, PrevTotalIn: prev.totalIn,
						}
						anomalous = true
					}
				}
			}
		}
		if totalIn >= 2000 {
			if convModels == nil {
				convModels = make(map[string]prevState, 2)
				lastByConv[ev.ConversationID] = convModels
			}
			convModels[modelID] = prevState{tsMs: ev.TimestampMs, cache: ev.CacheReadTokens, hit: curHit, totalIn: totalIn, anomalous: anomalous}
		}
	}
	return out
}

// ResolveDateRange 将日期预设（today / 24h / yesterday / week / weeklyQuota / 30d / all）解析为标准时间窗。
func ResolveDateRange(preset string, nowMs, oldestMs int64) DateWindow {
	p := strings.TrimSpace(preset)
	nowTime := time.UnixMilli(nowMs)
	dayStart := time.Date(nowTime.Year(), nowTime.Month(), nowTime.Day(), 0, 0, 0, 0, nowTime.Location())
	w := DateWindow{EndMs: nowMs, Status: "range"}
	switch p {
	case "today":
		w.StartMs = dayStart.UnixMilli()
	case "24h":
		w.StartMs = nowMs - 24*60*60*1000
	case "yesterday":
		w.EndMs = dayStart.UnixMilli()
		w.StartMs = dayStart.AddDate(0, 0, -1).UnixMilli()
	case "week":
		offset := (int(dayStart.Weekday()) + 6) % 7
		w.StartMs = dayStart.AddDate(0, 0, -offset).UnixMilli()
	case "weeklyQuota", "7d", "":
		w.StartMs = nowMs - 7*24*60*60*1000
		w.Status = "active"
	case "30d":
		w.StartMs = dayStart.AddDate(0, 0, -29).UnixMilli()
	case "all":
		if oldestMs > 0 && oldestMs < nowMs {
			w.StartMs = oldestMs
		} else {
			w.StartMs = dayStart.AddDate(0, 0, -29).UnixMilli()
		}
	default:
		w.StartMs = dayStart.AddDate(0, 0, -6).UnixMilli()
	}
	return w
}

// ComputeDashboardMetrics 计算 32 柱趋势、371 格热力图、TTFT/TPS 百分位与分模型健康度聚合。
func ComputeDashboardMetrics(selected []spi.UsageEvent, win DateWindow, rates []spi.PricingRate, pricingMode string) DashboardMetrics {
	return ComputeDashboardMetricsWith(selected, win, rates, pricingMode, nil)
}

// ComputeDashboardMetricsWith 支持注入平台专属模型计费键映射函数（如编排器别名计费）。
func ComputeDashboardMetricsWith(selected []spi.UsageEvent, win DateWindow, rates []spi.PricingRate, pricingMode string, keyResolver func(spi.UsageEvent) string) DashboardMetrics {
	m := DashboardMetrics{
		Series:  make([]spi.SeriesPoint, seriesBuckets),
		Heatmap: make([]spi.HeatmapCell, heatmapBuckets),
	}
	spanMs := win.EndMs - win.StartMs
	if spanMs < 60_000 {
		spanMs = 60_000
	}
	heatStep := float64(spanMs) / float64(heatmapBuckets)
	for i := 0; i < heatmapBuckets; i++ {
		m.Heatmap[i].StartMs = win.StartMs + int64(float64(i)*heatStep)
		m.Heatmap[i].EndMs = win.StartMs + int64(float64(i+1)*heatStep)
	}

	type modelAccum struct {
		stat      spi.ModelStat
		costSum   float64
		ttfts     []float64
		streamOut int64
		streamDur float64
		wholeOut  int64
		wholeDur  float64
		tpsList   []float64
	}
	byModel := make(map[string]*modelAccum)
	matcher := NewRateMatcher(rates)

	for _, ev := range selected {
		mid := spi.NonEmptyOr(NormalizeModelID(ev.Model), "unknown")
		acc, ok := byModel[mid]
		if !ok {
			acc = &modelAccum{
				stat: spi.ModelStat{
					ID:            mid,
					HealthBuckets: make([]spi.HealthBucket, seriesBuckets),
				},
			}
			byModel[mid] = acc
		}
		tok := ev.InputTokens + ev.CacheReadTokens + ev.OutputTokens
		m.TotalTokens += tok
		m.InputTokens += ev.InputTokens
		m.CacheReadTokens += ev.CacheReadTokens
		m.OutputTokens += ev.OutputTokens
		m.ThinkingTokens += ev.ThinkingTokens

		acc.stat.Requests++
		acc.stat.Tokens += tok
		acc.stat.InputTokens += ev.InputTokens
		acc.stat.CacheReadTokens += ev.CacheReadTokens
		acc.stat.OutputTokens += ev.OutputTokens
		acc.stat.ThinkingTokens += ev.ThinkingTokens

		sIdx := int(math.Floor(float64(ev.TimestampMs-win.StartMs) / float64(spanMs) * float64(seriesBuckets)))
		if sIdx < 0 {
			sIdx = 0
		} else if sIdx >= seriesBuckets {
			sIdx = seriesBuckets - 1
		}
		hb := &acc.stat.HealthBuckets[sIdx]
		switch ev.Status {
		case "success":
			m.SuccessCount++
			acc.stat.Success++
			hb.Good++
		case "error":
			m.ErrorCount++
			acc.stat.Errors++
			hb.Errors++
		default:
			m.RecordedCount++
			acc.stat.Recorded++
			hb.Recorded++
		}
		reCnt := len(retryErrorList(ev))
		if reCnt == 0 && ev.Status != "error" && ev.Retries > 0 {
			reCnt = ev.Retries
		}
		m.RetryErrorCount += reCnt
		acc.stat.RetryErrorCount += reCnt
		hb.RetryErrorCount += reCnt

		var evCost float64
		override := ""
		if keyResolver != nil {
			override = keyResolver(ev)
		}
		rate, hasRate := matcher.Resolve(ev, override, pricingMode)
		if ev.CostUsd != nil && !math.IsNaN(*ev.CostUsd) && !math.IsInf(*ev.CostUsd, 0) && *ev.CostUsd > 0 {
			evCost = *ev.CostUsd
			m.CostSum += evCost
			m.PricedCount++
			acc.costSum += evCost
			acc.stat.Priced++
		} else if hasRate {
			c := (float64(ev.InputTokens)*rate.Input + float64(ev.CacheReadTokens)*rate.Cache + float64(ev.OutputTokens)*rate.Output) / 1e6
			if !math.IsNaN(c) && !math.IsInf(c, 0) && c >= 0 {
				evCost = c
				m.CostSum += evCost
				m.PricedCount++
				acc.costSum += evCost
				acc.stat.Priced++
			}
		}
		if hasRate && ev.CacheReadTokens > 0 {
			if delta := rate.Input - rate.Cache; delta > 0 {
				m.CacheSavingsUsd += float64(ev.CacheReadTokens) * delta / 1e6
			}
		}

		m.Series[sIdx].Requests++
		m.Series[sIdx].Tokens += tok
		m.Series[sIdx].CostUsd += evCost

		hIdx := int(math.Floor(float64(ev.TimestampMs-win.StartMs) / heatStep))
		if hIdx < 0 {
			hIdx = 0
		} else if hIdx >= heatmapBuckets {
			hIdx = heatmapBuckets - 1
		}
		m.Heatmap[hIdx].Requests++
		m.Heatmap[hIdx].Tokens += tok
		m.Heatmap[hIdx].CostUsd += evCost

		if !isAuxiliaryRequest(ev) {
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

	m.Models = make([]spi.ModelStat, 0, len(byModel))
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
			p50 := percentile(acc.ttfts, 0.5)
			p90 := percentile(acc.ttfts, 0.9)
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
				q1 := percentile(acc.tpsList, 0.25)
				q3 := percentile(acc.tpsList, 0.75)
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
		m.Models = append(m.Models, st)
	}
	sort.Slice(m.Models, func(i, j int) bool {
		if m.Models[i].Tokens != m.Models[j].Tokens {
			return m.Models[i].Tokens > m.Models[j].Tokens
		}
		return m.Models[i].ID < m.Models[j].ID
	})
	return m
}

func percentile(sorted []float64, p float64) float64 {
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
