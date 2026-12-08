package automation

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"mote/backend/internal/ai/spi"
)

const (
	adaptiveGuardTickInterval    = 30 * time.Second
	adaptiveGuardCriticalWindow  = 60 * time.Second
	adaptiveGuardMidWindow       = 3 * time.Minute
	adaptiveGuardHealthyWindow   = 10 * time.Minute
	adaptiveGuardCriticalMargin  = 15
	adaptiveGuardMidPctCeiling   = 50
)

type clientRunningChecker interface {
	IsPlatformClientRunning(ctx context.Context, platformID string) bool
}

func (c *Coordinator) runAdaptiveGuardLoop() {
	timer := time.NewTimer(adaptiveGuardTickInterval)
	defer timer.Stop()
	for {
		select {
		case <-c.bgCtx.Done():
			return
		case <-c.guardWake:
		case <-timer.C:
		}
		c.TickAdaptiveAutoGuardRefresh(c.bgCtx)
		timer.Reset(adaptiveGuardTickInterval)
	}
}

// TickAdaptiveAutoGuardRefresh 为所有已开启自动切号且本机客户端正在运行的非实时推算平台提供自适应活跃号巡检：
//   - 余量 > 50%：10 分钟刷新一次
//   - 余量 25%~50%：3 分钟刷新一次
//   - 余量 <= 阈值+15%：60 秒高频监测（紧贴 429 风控护栏）
//   - 客户端未运行或未开启自动切号：0 网络请求
func (c *Coordinator) TickAdaptiveAutoGuardRefresh(ctx context.Context) int {
	if c == nil || c.host == nil || c.repo == nil {
		return 0
	}
	strat := c.currentRefreshStrategy(ctx)
	if strat.Mode == "manual_only" {
		return 0
	}
	now := time.Now()
	if spi.IsTimeInQuietHours(strat, now) {
		return 0
	}
	nowMs := now.UnixMilli()
	runningChecker, hasRunningCheck := c.host.(clientRunningChecker)

	type guardTarget struct {
		plat     string
		activeID string
	}
	var due []guardTarget
	for _, plug := range c.host.AllPlugins() {
		desc := plug.Descriptor()
		plat := desc.ID
		if desc.AutoSwitchUnsupported || !c.isPlatformAutoRefreshEnabled(ctx, plat) {
			continue
		}
		// 已启用本地实时配额推算的平台由 20s LiveQuotaLoop + LowQuotaPreGuardVerify 负责，不重复轮询。
		if _, isLive := plug.(spi.LiveQuotaCapable); isLive && c.isPlatformLiveProjectionEnabled(ctx, plat) {
			continue
		}
		enabled, threshold := extractAutoSwitchGuardSpec(c.repo.GetPlatformSettings(ctx, plat))
		if !enabled {
			continue
		}
		if hasRunningCheck && !runningChecker.IsPlatformClientRunning(ctx, plat) {
			continue
		}
		activeID := c.repo.GetActiveAccountID(ctx, plat)
		if activeID == "" {
			continue
		}
		acc, found, err := c.repo.GetAccount(ctx, plat, activeID)
		if err != nil || !found || acc.RequiresReauth || acc.Status == "banned" || acc.Status == "disabled" {
			continue
		}
		proj := plug.ProjectAccount(acc, nowMs)
		if !proj.CanRefresh || !proj.EligibleForAuto || proj.Unlimited {
			continue
		}
		if rf, hasFilter := plug.(spi.RefreshFilterCapable); hasFilter && !rf.ShouldAutoRefreshAccount(ctx, acc, false) {
			continue
		}

		interval := computeAdaptiveGuardInterval(proj.RemainingPct, threshold)
		key := plat + ":" + activeID
		c.guardRefreshMu.Lock()
		last, seen := c.guardRefreshLast[key]
		c.guardRefreshMu.Unlock()
		if seen && now.Sub(last) < interval {
			continue
		}
		if c.env != nil && c.env.RiskGuard != nil {
			if ok, _ := c.env.RiskGuard.CanAdaptiveGuardRefresh(plat, activeID, now, interval); !ok {
				continue
			}
			c.env.RiskGuard.MarkAdaptiveGuardRefresh(plat, activeID, now)
		}
		c.guardRefreshMu.Lock()
		c.guardRefreshLast[key] = now
		c.guardRefreshMu.Unlock()
		due = append(due, guardTarget{plat: plat, activeID: activeID})
	}
	if len(due) == 0 {
		return 0
	}

	verifyCtx := spi.WithAutoVerifyRefresh(ctx)
	runTarget := func(t guardTarget) {
		if err := c.host.RefreshAccount(verifyCtx, t.plat, t.activeID, false); err == nil {
			c.EvaluateAutoGuard(ctx, t.plat)
		}
	}
	if len(due) == 1 {
		runTarget(due[0])
		return 1
	}
	var wg sync.WaitGroup
	wg.Add(len(due))
	for _, t := range due {
		go func(item guardTarget) {
			defer wg.Done()
			runTarget(item)
		}(t)
	}
	wg.Wait()
	return len(due)
}

func computeAdaptiveGuardInterval(remainingPct *int, threshold int) time.Duration {
	if remainingPct == nil {
		return adaptiveGuardHealthyWindow
	}
	pct := *remainingPct
	if threshold <= 0 || threshold > 100 {
		threshold = 15
	}
	if pct <= threshold+adaptiveGuardCriticalMargin {
		return adaptiveGuardCriticalWindow
	}
	if pct <= adaptiveGuardMidPctCeiling {
		return adaptiveGuardMidWindow
	}
	return adaptiveGuardHealthyWindow
}

// extractAutoSwitchGuardSpec 平台无关地从平台设置 JSON 提取自动切号开关与百分比预警阈值。
func extractAutoSwitchGuardSpec(raw json.RawMessage) (enabled bool, threshold int) {
	if len(raw) == 0 {
		return false, 15
	}
	var wrap struct {
		AutoSwitch *struct {
			AutoSwitchEnabled  bool `json:"autoSwitchEnabled"`
			Threshold          int  `json:"threshold"`
			PrimaryThreshold   int  `json:"primaryThreshold"`
			SecondaryThreshold int  `json:"secondaryThreshold"`
			FiveHourThreshold  int  `json:"fiveHourThreshold"`
			WeeklyThreshold    int  `json:"weeklyThreshold"`
			ClaudeThreshold    int  `json:"claudeThreshold"`
			GeminiThreshold    int  `json:"geminiThreshold"`
		} `json:"autoSwitch"`
		Alert *struct {
			AutoSwitchEnabled bool `json:"autoSwitchEnabled"`
		} `json:"alert"`
	}
	if json.Unmarshal(raw, &wrap) != nil {
		return false, 15
	}
	if wrap.AutoSwitch != nil && wrap.AutoSwitch.AutoSwitchEnabled {
		best := 0
		for _, v := range []int{
			wrap.AutoSwitch.Threshold,
			wrap.AutoSwitch.PrimaryThreshold,
			wrap.AutoSwitch.SecondaryThreshold,
			wrap.AutoSwitch.FiveHourThreshold,
			wrap.AutoSwitch.WeeklyThreshold,
			wrap.AutoSwitch.ClaudeThreshold,
			wrap.AutoSwitch.GeminiThreshold,
		} {
			if v > 0 && v <= 100 && v > best {
				best = v
			}
		}
		if best == 0 {
			best = 15
		}
		return true, best
	}
	if wrap.Alert != nil && wrap.Alert.AutoSwitchEnabled {
		return true, 15
	}
	return false, 15
}
