package usage

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"mote/backend/internal/ai/spi"
)

const (
	gapDeadbandMinUsd    = 0.50
	gapDeadbandRatio     = 0.015
	coarseShrinkageK     = 0.06
	fineShrinkageK       = 0.03
	strongEvidenceShrink = 0.25
	asymmetricLowFactor  = 0.35
	wholeCycleLowFactor  = 0.55
	outlierHighFactor    = 3.5
	medianTrimFactor     = 2.2
	sanityMinFactor      = 0.10
	sanityMaxFactor      = 12.0
)

// GapSegment 记录两个远端检查点之间确认发生的跨端/断层配额跌幅区间。
type GapSegment struct {
	StartMs   int64   `json:"startMs"`
	EndMs     int64   `json:"endMs"`
	DeltaFrac float64 `json:"deltaFrac"`
	Kind      string  `json:"kind"` // remote_gap | suspected_remote_gap
}

// PresetShortLabel 返回账号卡片底部用量条的前置时段短标签。
func PresetShortLabel(preset string) string {
	switch strings.TrimSpace(preset) {
	case "today":
		return "今日"
	case "24h":
		return "24h"
	case "yesterday":
		return "昨日"
	case "week":
		return "本周"
	case "30d":
		return "30天"
	case "all":
		return "累计"
	default:
		return "本轮"
	}
}

type cleanCalibSeg struct {
	dFrac   float64
	dCost   float64
	dTok    int64
	dReqs   int
	implied float64
}

func weightedMedianImplied(segs []cleanCalibSeg) float64 {
	if len(segs) == 0 {
		return 0
	}
	cp := append([]cleanCalibSeg(nil), segs...)
	sort.Slice(cp, func(i, j int) bool { return cp[i].implied < cp[j].implied })
	totalW := 0.0
	for _, s := range cp {
		totalW += s.dFrac
	}
	if totalW <= 0 {
		return cp[len(cp)/2].implied
	}
	acc := 0.0
	half := totalW * 0.5
	for _, s := range cp {
		acc += s.dFrac
		if acc >= half {
			return s.implied
		}
	}
	return cp[len(cp)-1].implied
}

func hasFinePrecision(pts []quotaCheckpoint) bool {
	for _, p := range pts {
		scaled := p.Fraction * 100.0
		if math.Abs(scaled-math.Round(scaled)) > 0.01 {
			return true
		}
	}
	return false
}

func resolveRefBudget(in QuotaBucketInput, prior float64, memories, tierMemories map[string]calibratedMemory) float64 {
	lo, hi := prior*sanityMinFactor, prior*sanityMaxFactor
	if mem, ok := memories[in.HistoryID]; ok && mem.BudgetUsd > 0 {
		return math.Max(lo, math.Min(hi, mem.BudgetUsd))
	}
	if in.CrossCheckBudgetUsd > 0 {
		return math.Max(lo, math.Min(hi, in.CrossCheckBudgetUsd))
	}
	if tk := strings.TrimSpace(in.TierPoolKey); tk != "" {
		if tmem, ok := tierMemories[tk]; ok && tmem.BudgetUsd > 0 {
			return math.Max(lo, math.Min(hi, tmem.BudgetUsd))
		}
	}
	return prior
}

// computeBucketEstimateV2 执行防双端断层污染的稳健分段校准、四级层次化基准选择与断层费用补算。
func computeBucketEstimateV2(
	in QuotaBucketInput, cycleStartMs, nowMs int64, cur quotaCheckpoint,
	history []quotaCheckpoint, remoteGapLocked bool,
	memories, tierMemories map[string]calibratedMemory, allowWrite bool,
) (spi.BucketEstimate, bool, []GapSegment) {
	prior := in.PriorBudgetUsd
	if prior <= 0 {
		prior = 50.0
	}
	refBudget := resolveRefBudget(in, prior, memories, tierMemories)

	frac := clamp01(in.RemainingFraction)
	delta := 1.0 - frac
	hasRemoteGap := remoteGapLocked
	hasEst := false
	var estUsd float64
	var gapSegs []GapSegment

	effDelta, effReqs := delta, cur.ObservedRequests
	cleanSegCount := 0
	cleanDelta := 0.0
	cleanCost := 0.0
	cleanReqs := 0
	usedWholeFallback := false
	hasFullStart := false

	if delta > 0 {
		pts := append([]quotaCheckpoint(nil), history...)
		pts = append(pts, cur)
		// 若历史中出现重置跳升，仅保留最近一次重置后的检查点序列。
		startIdx := 0
		for i := 1; i < len(pts); i++ {
			if pts[i].Fraction-pts[i-1].Fraction >= 0.05 {
				startIdx = i
			}
		}
		pts = pts[startIdx:]
		hasFullStart = len(pts) > 0 && pts[0].Fraction >= 0.995

		if pts[0].Fraction < 0.995 && pts[0].ObservedRequests == 0 {
			hasRemoteGap = true
		}

		kappa := coarseShrinkageK
		if hasFinePrecision(pts) {
			kappa = fineShrinkageK
		}

		var cleanSegs []cleanCalibSeg
		for i := 1; i < len(pts); i++ {
			prev, next := pts[i-1], pts[i]
			dFrac := prev.Fraction - next.Fraction
			if dFrac < 0.005 {
				continue
			}
			dReqs := next.ObservedRequests - prev.ObservedRequests
			dTok := next.ObservedTokens - prev.ObservedTokens
			dCost := next.ObservedCost - prev.ObservedCost

			// 1. 纯跨端断层：远端掉额但本机零增量消费
			if dReqs <= 0 || dTok <= 0 || dCost <= 0 {
				hasRemoteGap = true
				gapSegs = append(gapSegs, GapSegment{
					StartMs: prev.AtMs, EndMs: next.AtMs, DeltaFrac: round4(dFrac), Kind: "remote_gap",
				})
				continue
			}
			// 存在未计价模型时跳过校准拟合
			if next.UnpricedRequests-prev.UnpricedRequests != 0 {
				continue
			}

			implied := dCost / dFrac
			// 2. 物理不对称性过滤：并发双端消耗只会导致本机观测费用异常偏低（implied 远低于参考周额）
			if dFrac >= 0.03 && implied < refBudget*asymmetricLowFactor {
				hasRemoteGap = true
				estLocalFrac := math.Min(dFrac, dCost/math.Max(1, refBudget))
				if remGap := dFrac - estLocalFrac; remGap > 0.005 {
					gapSegs = append(gapSegs, GapSegment{
						StartMs: prev.AtMs, EndMs: next.AtMs, DeltaFrac: round4(remGap), Kind: "suspected_remote_gap",
					})
				}
				continue
			}
			// 3. 极端上界毛刺过滤：小跌幅毛刺按严格倍数拦截，大跌幅且请求充分的真实大额套餐放宽至 sanityMaxFactor。
			highLimit := outlierHighFactor
			if dFrac >= 0.03 && dReqs >= 3 {
				highLimit = sanityMaxFactor
			}
			if implied > refBudget*highLimit {
				continue
			}
			cleanSegs = append(cleanSegs, cleanCalibSeg{
				dFrac: dFrac, dCost: dCost, dTok: dTok, dReqs: dReqs, implied: implied,
			})
		}

		// 对多段干净样本执行加权中位数离群剔除
		if len(cleanSegs) >= 3 {
			med := weightedMedianImplied(cleanSegs)
			if med > 0 {
				var trimmed []cleanCalibSeg
				for _, s := range cleanSegs {
					if s.implied >= med/medianTrimFactor && s.implied <= med*medianTrimFactor {
						trimmed = append(trimmed, s)
					}
				}
				if len(trimmed) > 0 {
					cleanSegs = trimmed
				}
			}
		}

		var segDelta, segCost float64
		segReqs := 0
		for _, s := range cleanSegs {
			segDelta += s.dFrac
			segCost += s.dCost
			segReqs += s.dReqs
		}
		cleanSegCount = len(cleanSegs)
		cleanDelta = segDelta

		if segDelta >= 0.01 && segReqs >= 3 && segCost > 0 {
			rawEst := segCost / segDelta
			// 样本足够充分时显著淡化先验收缩，让真实官方限额快速主导估算而非被先验长期拉住。
			effKappa := kappa
			if (len(cleanSegs) >= 2 && segDelta >= 0.08 && segReqs >= 10) || (segDelta >= 0.15 && segReqs >= 15) {
				effKappa = kappa * strongEvidenceShrink
			}
			w := segDelta / (segDelta + effKappa)
			estUsd = w*rawEst + (1.0-w)*refBudget
			hasEst = true
			effDelta, effReqs = segDelta, segReqs
			cleanCost = segCost
			cleanReqs = segReqs
		} else if !hasRemoteGap && !in.HistoryTruncated && delta >= 0.01 && cur.ObservedRequests >= 3 && cur.ObservedTokens > 0 && cur.UnpricedRequests == 0 && cur.ObservedCost > 0 {
			rawWhole := cur.ObservedCost / delta
			lowFactor := asymmetricLowFactor
			if !hasFullStart {
				lowFactor = wholeCycleLowFactor
			}
			wholeHigh := outlierHighFactor
			if delta >= 0.05 && cur.ObservedRequests >= 6 {
				wholeHigh = sanityMaxFactor
			}
			if delta >= 0.03 && rawWhole < refBudget*lowFactor {
				// 本机记录仅能解释远端跌幅的一部分：判定存在真实断层，阻断污染校准。
				hasRemoteGap = true
			} else if rawWhole <= refBudget*wholeHigh {
				w := delta / (delta + kappa)
				estUsd = w*rawWhole + (1.0-w)*refBudget
				hasEst = true
				usedWholeFallback = true
				cleanDelta = delta
				cleanSegCount = 1
				cleanCost = cur.ObservedCost
				cleanReqs = cur.ObservedRequests
			}
		}
	}

	confidence, source, predicted := "prior", "prior", prior
	tierPoolSource := false
	ratioHintSrc := ""
	loSanity, hiSanity := prior*sanityMinFactor, prior*sanityMaxFactor
	if hasEst {
		clamped := math.Max(loSanity, math.Min(hiSanity, estUsd))
		predicted = clamped
		source = "calibrated"
		switch {
		case usedWholeFallback && !hasFullStart:
			// 未观测到 100% 周期起点的单点全周期反推，仅作临时低置信估算、不覆盖持久 EWMA 记忆。
			confidence = "low"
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
			nextWeight := effDelta
			if mem.BudgetUsd > 0 {
				oldW := mem.SampleWeight
				if oldW <= 0 {
					oldW = 0.12
				}
				alpha := math.Max(0.25, math.Min(0.75, effDelta/(effDelta+oldW*0.6)))
				nextBudget = alpha*clamped + (1.0-alpha)*mem.BudgetUsd
				nextWeight = math.Min(1.0, oldW*0.7+effDelta)
			}
			memories[in.HistoryID] = calibratedMemory{
				BudgetUsd:    round2(nextBudget),
				UpdatedAt:    nowMs,
				Confidence:   confidence,
				SampleWeight: round4(nextWeight),
			}
			if tk := strings.TrimSpace(in.TierPoolKey); tk != "" && tierMemories != nil {
				tmem := tierMemories[tk]
				nextTierBud := clamped
				nextTierW := effDelta
				if tmem.BudgetUsd > 0 {
					alpha := 0.35
					if confidence == "high" {
						alpha = 0.45
					}
					nextTierBud = alpha*clamped + (1.0-alpha)*tmem.BudgetUsd
					nextTierW = math.Min(5.0, tmem.SampleWeight+effDelta)
				}
				tierMemories[tk] = calibratedMemory{
					BudgetUsd:    round2(nextTierBud),
					UpdatedAt:    nowMs,
					Confidence:   confidence,
					SampleWeight: round4(nextTierW),
				}
			}
		}
	} else if mem, ok := memories[in.HistoryID]; ok && mem.BudgetUsd > 0 {
		predicted = math.Max(loSanity, math.Min(hiSanity, mem.BudgetUsd))
		source = "ewma"
		confidence = spi.NonEmptyOr(mem.Confidence, "medium")
	} else if in.CrossCheckBudgetUsd > 0 {
		predicted = math.Max(loSanity, math.Min(hiSanity, in.CrossCheckBudgetUsd))
		source = "cross_window"
		confidence = "medium"
		ratioHintSrc = spi.NonEmptyOr(in.CrossCheckSource, "pair_ratio")
	} else if tk := strings.TrimSpace(in.TierPoolKey); tk != "" {
		if tmem, ok := tierMemories[tk]; ok && tmem.BudgetUsd > 0 {
			predicted = math.Max(loSanity, math.Min(hiSanity, tmem.BudgetUsd))
			source = "tier_pool"
			confidence = "medium"
			tierPoolSource = true
		}
	}

	// 断层消费估算：将官方确认已消耗额度与本机已观测费用做差值补算（带防量化噪声死区）。
	predictedRounded := round2(predicted)
	impliedUsedUsd := predictedRounded * delta
	deadband := math.Max(gapDeadbandMinUsd, predictedRounded*gapDeadbandRatio)
	var estGapUsd, gapFrac float64
	estTotalUsd := round2(cur.ObservedCost)
	if delta >= 0.01 && impliedUsedUsd-cur.ObservedCost > deadband {
		estGapUsd = round2(impliedUsedUsd - cur.ObservedCost)
		estTotalUsd = round2(cur.ObservedCost + estGapUsd)
		if predictedRounded > 0 {
			gapFrac = round4(clamp01(estGapUsd / predictedRounded))
		}
		hasRemoteGap = true
	}

	var expectedPace *float64
	if in.WindowMs > 0 && in.ResetTimeMs > nowMs {
		remRatio := clamp01(float64(in.ResetTimeMs-nowMs) / float64(in.WindowMs))
		v := math.Round(remRatio*1000) / 10
		expectedPace = &v
	}
	return spi.BucketEstimate{
		BucketKey:             in.BucketKey,
		PoolKey:               in.PoolKey,
		Period:                in.Period,
		Label:                 in.Label,
		RemainingFraction:     frac,
		CycleStartMs:          cycleStartMs,
		ResetTimeMs:           in.ResetTimeMs,
		PredictedTotalUsd:     predictedRounded,
		RemainingUsd:          round2(predictedRounded * frac),
		ObservedCostUsd:       round4(cur.ObservedCost),
		EstimatedGapCostUsd:   estGapUsd,
		EstimatedTotalCostUsd: estTotalUsd,
		GapFraction:           gapFrac,
		ObservedTokens:        cur.ObservedTokens,
		ObservedRequests:      cur.ObservedRequests,
		CleanDeltaFraction:    round4(cleanDelta),
		CleanSegmentCount:     cleanSegCount,
		CleanObservedCostUsd:  round2(cleanCost),
		CleanRequests:         cleanReqs,
		RatioHintSource:       ratioHintSrc,
		Confidence:            confidence,
		Source:                source,
		TierPoolSource:        tierPoolSource,
		HasRemoteGap:          hasRemoteGap,
		ExpectedPacePct:       expectedPace,
	}, hasRemoteGap, gapSegs
}

// EstimateWindowGapCost 计算落在 [startMs, endMs] 内的已观测断层分段估算费用。
func EstimateWindowGapCost(segs []GapSegment, predictedBudget float64, startMs, endMs int64) float64 {
	if len(segs) == 0 || predictedBudget <= 0 || endMs <= startMs {
		return 0
	}
	totalFrac := 0.0
	for _, s := range segs {
		if s.DeltaFrac <= 0 {
			continue
		}
		anchor := s.EndMs
		if anchor <= 0 {
			anchor = s.StartMs
		}
		if anchor >= startMs && anchor <= endMs {
			totalFrac += s.DeltaFrac
		}
	}
	if totalFrac <= 0 {
		return 0
	}
	return round2(predictedBudget * clamp01(totalFrac))
}

// FormatBucketCalibrationNote 为单个配额桶生成面向用户的简洁实测反推证据说明。
func FormatBucketCalibrationNote(b spi.BucketEstimate) string {
	switch b.Source {
	case "official":
		return "官方账单限额"
	case "calibrated":
		if b.CleanSegmentCount > 0 && b.CleanDeltaFraction > 0 && b.CleanObservedCostUsd > 0 {
			return fmt.Sprintf("%d 段实测 · Δ$%.2f / Δ%.1f%%", b.CleanSegmentCount, b.CleanObservedCostUsd, b.CleanDeltaFraction*100.0)
		}
		return "本周期实测反推"
	case "ewma":
		return "本号历史周期记忆"
	case "cross_window":
		return "双窗同步跌幅比例推导"
	case "tier_pool":
		return "同套餐实测群体参考"
	default:
		return "套餐先验 · 待实测校准"
	}
}

// WindowAnchorCandidate 描述单个账号已激活配额窗口的起点指纹（用于重装后历史归属恢复）。
type WindowAnchorCandidate struct {
	AccountKey    string
	PoolKey       string
	WindowStartMs int64
}

// MatchWindowStartAnchors 通过 5h/7d 官方配额窗口精确起点与本机未归属事件时间戳匹配，
// 跳过窗口起点间距 < 120s 的模糊候选以避免多号误归属，仅产出高置信度历史时间线锚点。
func MatchWindowStartAnchors(
	candidates []WindowAnchorCandidate,
	events []spi.UsageEvent,
	poolOfModel func(string) string,
) []spi.UsageTimelineHint {
	if len(candidates) == 0 || len(events) == 0 {
		return nil
	}
	const (
		ambiguityGapMs = 120_000
		matchWindowMs  = 90_000
		leadBufferMs   = 5_000
	)
	valid := make([]WindowAnchorCandidate, 0, len(candidates))
	for _, c := range candidates {
		k := strings.ToLower(strings.TrimSpace(c.AccountKey))
		if k == "" || c.WindowStartMs <= 0 {
			continue
		}
		valid = append(valid, WindowAnchorCandidate{
			AccountKey:    k,
			PoolKey:       strings.ToLower(strings.TrimSpace(c.PoolKey)),
			WindowStartMs: c.WindowStartMs,
		})
	}
	if len(valid) == 0 {
		return nil
	}

	// 过滤掉彼此间距过近的不同账号窗口起点，防止串号。
	unambiguous := make([]WindowAnchorCandidate, 0, len(valid))
	for i, c := range valid {
		ambiguous := false
		for j, other := range valid {
			if i == j || other.AccountKey == c.AccountKey {
				continue
			}
			if c.PoolKey != "" && other.PoolKey != "" && c.PoolKey != other.PoolKey {
				continue
			}
			if absInt64(c.WindowStartMs-other.WindowStartMs) < ambiguityGapMs {
				ambiguous = true
				break
			}
		}
		if !ambiguous {
			unambiguous = append(unambiguous, c)
		}
	}

	var hints []spi.UsageTimelineHint
	for _, c := range unambiguous {
		bestDiff := int64(matchWindowMs + 1)
		bestTs := int64(0)
		for _, ev := range events {
			if ev.TimestampMs <= 0 || strings.TrimSpace(ev.AccountEmail) != "" {
				continue
			}
			if c.PoolKey != "" && poolOfModel != nil {
				if ep := strings.ToLower(strings.TrimSpace(poolOfModel(ev.Model))); ep != "" && ep != c.PoolKey {
					continue
				}
			}
			diff := absInt64(ev.TimestampMs - c.WindowStartMs)
			if diff <= matchWindowMs && diff < bestDiff {
				bestDiff = diff
				bestTs = ev.TimestampMs
			}
		}
		if bestTs > 0 {
			since := bestTs - leadBufferMs
			if since < 1 {
				since = 1
			}
			hints = append(hints, spi.UsageTimelineHint{
				AccountKey: c.AccountKey,
				SinceMs:    since,
				Source:     "window_fingerprint",
			})
		}
	}
	sort.Slice(hints, func(i, j int) bool { return hints[i].SinceMs < hints[j].SinceMs })
	return hints
}
