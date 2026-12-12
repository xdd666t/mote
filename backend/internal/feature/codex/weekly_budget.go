package codex

import (
	"encoding/json"
	"math"
	"strings"

	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/usage"
)

// 仅在缺少可用读数或用户指定参考模式时，使用套餐基准外推。
func codexPriorBudgetUsd(planType, period string) float64 {
	u := strings.ToUpper(strings.TrimSpace(planType))
	isWeekly := strings.EqualFold(period, "weekly") || strings.EqualFold(period, "7d")
	switch {
	case strings.Contains(u, "PRO"):
		if isWeekly {
			return 1200
		}
		return 240
	case strings.Contains(u, "TEAM") || strings.Contains(u, "ENTERPRISE") || strings.Contains(u, "BUSINESS"):
		if isWeekly {
			return 240
		}
		return 48
	case strings.Contains(u, "PLUS"):
		if isWeekly {
			return 120
		}
		return 24
	default:
		if isWeekly {
			return 25
		}
		return 6
	}
}

// 每个会话文件仅保存最后一次带周窗读数的请求。按事件 ID 关联扫描后的账号归属，
// 不按当前登录账号猜测归属，也不把日志里的百分比写回远端配额快照。
type weeklySample struct {
	EventID string  `json:"eventId"`
	ResetMs int64   `json:"resetMs"`
	Used    float64 `json:"used"`
}

func parseWeeklySample(raw json.RawMessage, id string) *weeklySample {
	var limits struct {
		ID        string `json:"limit_id"`
		Secondary struct {
			Used    *float64 `json:"used_percent"`
			Minutes int64    `json:"window_minutes"`
			Reset   int64    `json:"resets_at"`
		} `json:"secondary"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &limits) != nil || limits.ID != PlatformID {
		return nil
	}
	w := limits.Secondary
	if w.Used == nil || *w.Used < 0 || *w.Used > 100 || w.Minutes != 7*24*60 || w.Reset <= 0 {
		return nil
	}
	return &weeklySample{EventID: id, ResetMs: w.Reset * 1000, Used: *w.Used}
}

// 旧快照只记录整数剩余比例。新快照保留服务端小数，避免不足 1% 时分母变成零。
func (q *Quota) weeklyUsed() float64 {
	if q.WeeklyUsedPercent > 0 {
		return math.Min(100, q.WeeklyUsedPercent)
	}
	return float64(100 - codexRemoteAnchorPct(q.WeeklyPercentage, q.WeeklyRemotePercentage, q.WeeklyLive))
}

func (p *Plugin) weeklyReading(q *Quota, key string, events []spi.UsageEvent, at, now int64) (int64, float64) {
	used := q.weeklyUsed()
	if p.scanner == nil || q.WeeklyResetAt <= now || at >= now || key == "" {
		return at, used
	}
	p.scanner.mu.Lock()
	samples := p.scanner.weeklyByEvent // 扫描器只整体替换索引，已发布的 map 只读。
	p.scanner.mu.Unlock()
	if len(samples) == 0 {
		return at, used
	}
	for i := range events {
		ev := &events[i]
		if ev.TimestampMs <= at || ev.TimestampMs > now || !strings.EqualFold(ev.AccountEmail, key) {
			continue
		}
		s, ok := samples[ev.ID]
		if !ok || s.ResetMs/1000 != q.WeeklyResetAt/1000 || s.Used < used {
			continue
		}
		at, used = ev.TimestampMs, s.Used
	}
	return at, used
}

// 仅用同一时刻的累计费用和用量反推。低置信读数也可展示，不写入账号或套餐的长期记忆。
func (p *Plugin) estimateWeekly(in usage.QuotaBucketInput, cost float64, tokens int64, requests, unpriced int, at int64) spi.BucketEstimate {
	b := p.calibrator.EstimateOnly(in, cost, tokens, requests, unpriced, at)
	used := 1 - in.RemainingFraction
	if used <= 0 || cost <= 0 {
		if b.Source != "prior" {
			return b
		}
		b.EstimatedGapCostUsd, b.GapFraction = 0, 0
		b.EstimatedTotalCostUsd = b.ObservedCostUsd
		return b
	}

	total := cost / used
	// 不完整周期优先使用已有的分段校准样本，去掉只有远端扣量的区间。
	// 至少覆盖两个百分点，避免整数百分比在单个跳点处放大误差。
	segmented := b.Source == "calibrated" && b.CleanSegmentCount > 0 && b.CleanObservedCostUsd > 0 &&
		b.CleanDeltaFraction >= 0.02 && b.CleanDeltaFraction < used-0.0001 &&
		(in.HistoryTruncated || unpriced > 0 || b.HasRemoteGap)
	if segmented {
		total = math.Max(cost, b.CleanObservedCostUsd/b.CleanDeltaFraction)
	} else {
		if b.CleanSegmentCount == 0 || b.CleanDeltaFraction < used-0.0001 || unpriced > 0 || in.HistoryTruncated {
			b.Confidence = "low"
		}
		b.CleanSegmentCount, b.CleanRequests = 0, 0
		b.CleanDeltaFraction, b.CleanObservedCostUsd = 0, 0
	}
	b.Source, b.TierPoolSource, b.RatioHintSource = "calibrated", false, ""
	b.PredictedTotalUsd = math.Round(total*100) / 100
	b.RemainingUsd = math.Round(total*in.RemainingFraction*100) / 100
	// 仅在独立区间确实支持补算时保留差额，禁止沿用套餐参考值推导出的消费。
	b.EstimatedGapCostUsd, b.GapFraction = 0, 0
	if segmented && total*used-cost > math.Max(0.50, total*0.015) {
		b.EstimatedGapCostUsd = math.Round((total*used-cost)*100) / 100
		b.GapFraction = b.EstimatedGapCostUsd / total
	}
	b.HasRemoteGap = b.EstimatedGapCostUsd > 0
	b.EstimatedTotalCostUsd = math.Round((cost+b.EstimatedGapCostUsd)*100) / 100
	return b
}
