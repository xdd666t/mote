package automation

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"
	"mote/backend/internal/feature/aihub/usage"
	"mote/backend/internal/feature/aihub/model"
)

const codexLivePollInterval = 20 * time.Second

func (c *Coordinator) isLiveQuotaProjectionEnabled() bool {
	c.repo.RLock()
	enabled := c.repo.StateLocked().Settings.LiveQuotaProjectionEnabled
	c.repo.RUnlock()
	return enabled
}

func (c *Coordinator) codexUsageRoots() []string {
	c.repo.RLock()
	wslEnabled := c.repo.StateLocked().Settings.CodexSyncWSL
	wslDir := strings.TrimSpace(c.repo.StateLocked().Settings.CodexWSLConfigDir)
	c.repo.RUnlock()
	roots := []string{c.host.CodexHomeDir()}
	if wslEnabled && wslDir != "" {
		roots = append(roots, wslDir)
	}
	return roots
}

// recomputeAGLiveProjections 为指定 Antigravity 账号列表基于本地事件与校准预算重算内存实时外推投影。
func (c *Coordinator) recomputeAGLiveProjections(
	accounts []model.StoredAntigravityAccount,
	events []model.AGUsageEvent,
	rates []model.AGPricingRate,
	pricingMode string,
	nowMs int64,
) bool {
	if c.liveQuota == nil || c.usage == nil {
		return false
	}
	strat := c.currentRefreshStrategy()
	if !strat.LocalProjectAntigravity {
		return false
	}
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	anyChanged := false

	for _, acc := range accounts {
		if acc.Quota == nil || len(acc.Quota.Buckets) == 0 || acc.Quota.IsForbidden {
			continue
		}
		email := usage.NormalizeAGEmail(acc.Email)
		tier := "FREE"
		if strings.TrimSpace(acc.Quota.SubscriptionTier) != "" {
			tier = normalizeAGSubscriptionTier(acc.Quota.SubscriptionTier)
		}
		anchorAt := resolveAGQuotaAnchorAtMs(acc)
		if anchorAt <= 0 {
			anchorAt = nowMs
		}

		for _, b := range acc.Quota.Buckets {
			poolKey := usage.AGBucketPoolKey(b.Group, b.Key)
			if poolKey == "" {
				continue
			}
			period := normalizeAGBucketPeriod(b)
			winMs := int64(usage.AGFiveHoursMs)
			if period == "weekly" {
				winMs = usage.AGSevenDaysMs
			}
			cycleStartMs := nowMs - winMs
			if b.ResetAt > nowMs {
				cycleStartMs = b.ResetAt - winMs
			}

			var cycleCost float64
			var cycleTokens int64
			cycleReqs, cycleUnpriced := 0, 0
			for _, ev := range events {
				if usage.NormalizeAGEmail(ev.AccountEmail) != email || usage.AGRequestPoolKey(ev.Model) != poolKey {
					continue
				}
				billed := usage.AGBilledAtMs(ev)
				if billed <= cycleStartMs || billed > nowMs {
					continue
				}
				if c, ok := usage.EstimateAGEventCost(ev, rates, pricingMode); ok {
					cycleCost += c
				} else if ev.Status != "error" {
					cycleUnpriced++
				}
				cycleTokens += ev.InputTokens + ev.CacheReadTokens + ev.OutputTokens
				cycleReqs++
			}

			budgetUsd, budgetSrc, budgetConf := c.usage.AGTracker.ResolveBucketBudget(
				email, tier, b, poolKey, period,
				cycleStartMs, b.ResetAt, nowMs,
				cycleCost, cycleTokens, cycleReqs, cycleUnpriced, pricingMode,
				strat.BudgetSourceMode,
			)

			effAnchorAt := anchorAt
			if strat.CrossResetVirtualAnchor && b.ResetAt > 0 && nowMs >= b.ResetAt && anchorAt < b.ResetAt {
				effAnchorAt = b.ResetAt
			}
			deltaCost, deltaReqs, deltaUnpriced := sumAGPoolDelta(events, email, poolKey, effAnchorAt, nowMs, rates, pricingMode)

			wKey := liveWindowKey(model.PlatformAntigravity, acc.ID, b.Key)
			lastRec := c.liveQuota.lastReconcile(wKey)
			anchorFrac := usage.AGBucketFraction(b)
			anchorPct := clampQuotaInt(b.Percentage)

			projPct, projFrac, meta := projectWindowQuota(
				anchorFrac, anchorPct, anchorAt, b.ResetAt, nowMs,
				deltaCost, deltaReqs, deltaUnpriced,
				budgetUsd, budgetSrc, budgetConf, lastRec,
				strat.FloorClampPct, strat.CrossResetVirtualAnchor,
			)

			next := liveWindowProjection{
				SourceAnchorAtMs:  anchorAt,
				SourceAnchorPct:   anchorPct,
				SourceResetAtMs:   b.ResetAt,
				ProjectedPct:      projPct,
				ProjectedFraction: projFrac,
				Meta:              meta,
				ComputedAtMs:      nowMs,
			}

			c.liveQuota.mu.Lock()
			prev, hadPrev := c.liveQuota.agWindows[wKey]
			c.liveQuota.agWindows[wKey] = next
			c.liveQuota.mu.Unlock()
			if liveWindowMeaningfullyChanged(prev, hadPrev, next) {
				anyChanged = true
				c.liveQuota.logProjection(strat.LocalCalcDebugLog, model.PlatformAntigravity, acc.ID, email, tier, b.Key, pricingMode, strat.BudgetSourceMode,
					anchorAt, b.ResetAt, nowMs, cycleCost, cycleReqs, cycleTokens, projPct, projFrac, strat.FloorClampPct, meta)
			}
		}
	}
	return anyChanged
}

// recomputeCodexLiveProjections 为指定 Codex OAuth 账号列表重算 5h / 7d 窗口内存实时外推投影。
func (c *Coordinator) recomputeCodexLiveProjections(
	accounts []model.StoredCodexAccount,
	events []model.AGUsageEvent,
	rates []model.AGPricingRate,
	pricingMode string,
	nowMs int64,
) bool {
	if c.liveQuota == nil || c.usage == nil {
		return false
	}
	strat := c.currentRefreshStrategy()
	if !strat.LocalProjectCodex {
		return false
	}
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	anyChanged := false

	for _, acc := range accounts {
		if acc.AuthMode == "apikey" || acc.Quota == nil {
			continue
		}
		acctKey := usage.CodexAccountUsageKey(acc)
		tier := model.NonEmptyOr(acc.PlanType, "FREE")
		anchorAt := resolveCodexQuotaAnchorAtMs(acc)
		if anchorAt <= 0 {
			anchorAt = nowMs
		}

		computeOne := func(bucketKey, period, label string, pct int, resetAt, winMins, defaultWinMs int64) {
			winMs := defaultWinMs
			if winMins > 0 {
				winMs = winMins * 60 * 1000
			}
			cycleStart := nowMs - winMs
			if resetAt > nowMs {
				cycleStart = resetAt - winMs
			}
			cycleSt := usage.AggregateEventsForAccount(model.PlatformCodex, events, acctKey, cycleStart, nowMs, rates, pricingMode)
			anchorFrac := clampFloat(float64(pct)/100.0, 0, 1)
			in := usage.GenericQuotaBucketInput{
				HistoryID:         "codex::" + acctKey + "::" + bucketKey,
				BucketKey:         bucketKey,
				PoolKey:           "codex",
				Period:            period,
				Label:             label,
				RemainingFraction: anchorFrac,
				ResetTimeMs:       resetAt,
				WindowMs:          winMs,
				PriorBudgetUsd:    usage.CodexPriorBudgetUsd(tier, period),
			}
			budgetUsd, budgetSrc, budgetConf := c.usage.Calibrator.ResolveBucketBudget(
				in, cycleSt.CostSum(), cycleSt.TotalTok(), cycleSt.ReqCount(), cycleSt.UnpricedCnt(), nowMs, strat.BudgetSourceMode,
			)

			effAnchorAt := anchorAt
			if strat.CrossResetVirtualAnchor && resetAt > 0 && nowMs >= resetAt && anchorAt < resetAt {
				effAnchorAt = resetAt
			}
			deltaCost, deltaReqs, deltaUnpriced := sumPlatformAccountDelta(model.PlatformCodex, events, acctKey, effAnchorAt, nowMs, rates, pricingMode)

			wKey := liveWindowKey(model.PlatformCodex, acc.ID, bucketKey)
			lastRec := c.liveQuota.lastReconcile(wKey)
			anchorPct := clampQuotaInt(pct)

			projPct, projFrac, meta := projectWindowQuota(
				anchorFrac, anchorPct, anchorAt, resetAt, nowMs,
				deltaCost, deltaReqs, deltaUnpriced,
				budgetUsd, budgetSrc, budgetConf, lastRec,
				strat.FloorClampPct, strat.CrossResetVirtualAnchor,
			)
			next := liveWindowProjection{
				SourceAnchorAtMs:  anchorAt,
				SourceAnchorPct:   anchorPct,
				SourceResetAtMs:   resetAt,
				ProjectedPct:      projPct,
				ProjectedFraction: projFrac,
				Meta:              meta,
				ComputedAtMs:      nowMs,
			}

			c.liveQuota.mu.Lock()
			prev, hadPrev := c.liveQuota.codexWindows[wKey]
			c.liveQuota.codexWindows[wKey] = next
			c.liveQuota.mu.Unlock()
			if liveWindowMeaningfullyChanged(prev, hadPrev, next) {
				anyChanged = true
				c.liveQuota.logProjection(strat.LocalCalcDebugLog, model.PlatformCodex, acc.ID, acctKey, tier, bucketKey, pricingMode, strat.BudgetSourceMode,
					anchorAt, resetAt, nowMs, cycleSt.CostSum(), cycleSt.ReqCount(), cycleSt.TotalTok(), projPct, projFrac, strat.FloorClampPct, meta)
			}
		}

		if acc.Quota.HourlyPresent {
			computeOne("codex:5h", "5h", "Codex · 5h 主窗口", acc.Quota.HourlyPercentage, acc.Quota.HourlyResetAt, acc.Quota.HourlyWindowMinutes, usage.AGFiveHoursMs)
		}
		if acc.Quota.WeeklyPresent {
			computeOne("codex:weekly", "weekly", "Codex · 7d 周窗口", acc.Quota.WeeklyPercentage, acc.Quota.WeeklyResetAt, acc.Quota.WeeklyWindowMinutes, usage.AGSevenDaysMs)
		}
	}
	return anyChanged
}

// RefreshLiveQuotaProjections 同步重算 Antigravity 与 Codex 双平台实时外推投影（纯本地零网络）。
func (c *Coordinator) RefreshLiveQuotaProjections(nowMs int64, forceScan bool) (agChanged, codexChanged bool) {
	if !c.isLiveQuotaProjectionEnabled() {
		return false, false
	}
	strat := c.currentRefreshStrategy()
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	cfg, agAccounts, _, _ := c.usage.ResolveCurrentAGUsageConfig()
	if strat.LocalProjectAntigravity && c.usage != nil && len(agAccounts) > 0 {
		events, rates, _ := c.usage.ScanAttributedAGEvents(forceScan, cfg.PricingMode)
		agChanged = c.recomputeAGLiveProjections(agAccounts, events, rates, cfg.PricingMode, nowMs)
	}
	c.repo.RLock()
	codexAccounts := append([]model.StoredCodexAccount(nil), c.repo.StateLocked().CodexAccounts...)
	c.repo.RUnlock()
	if strat.LocalProjectCodex && c.usage != nil && len(codexAccounts) > 0 {
		events, rates, _ := c.usage.ScanAttributedPlatformEvents(model.PlatformCodex, forceScan, cfg.PricingMode)
		codexChanged = c.recomputeCodexLiveProjections(codexAccounts, events, rates, cfg.PricingMode, nowMs)
	}
	return agChanged, codexChanged
}

// startCodexLiveMonitorLoop 启动 Codex 轻量本地消费监听循环（本地实时外推 + 消费达标 / 重置核验 / 低额预检时触发远端核验）。
func (c *Coordinator) startCodexLiveMonitorLoop() {
	if c.usage == nil {
		return
	}
	isolated := c.env.IsolatedHost
	c.bgWG.Add(1)
	go func() {
		defer c.bgWG.Done()
		var initTimer *time.Timer
		var initCh <-chan time.Time
		if !isolated {
			initTimer = time.NewTimer(1800 * time.Millisecond)
			initCh = initTimer.C
			defer initTimer.Stop()
		}
		curPoll := time.Duration(c.currentRefreshStrategy().LocalPollSeconds) * time.Second
		if curPoll < 10*time.Second {
			curPoll = codexLivePollInterval
		}
		ticker := time.NewTicker(curPoll)
		defer ticker.Stop()
		syncTicker := func() {
			nextPoll := time.Duration(c.currentRefreshStrategy().LocalPollSeconds) * time.Second
			if nextPoll < 10*time.Second {
				nextPoll = codexLivePollInterval
			}
			if nextPoll != curPoll {
				ticker.Reset(nextPoll)
				curPoll = nextPoll
			}
		}
		for {
			select {
			case <-c.bgCtx.Done():
				return
			case <-initCh:
				initCh = nil
				ctx, cancel := context.WithTimeout(c.bgCtx, 20*time.Second)
				c.evaluateCodexLiveMonitorOnce(ctx, time.Now().UnixMilli(), false)
				cancel()
			case <-c.liveMonitorWake:
				syncTicker()
				ctx, cancel := context.WithTimeout(c.bgCtx, 35*time.Second)
				c.evaluateCodexLiveMonitorOnce(ctx, time.Now().UnixMilli(), false)
				cancel()
			case <-ticker.C:
				syncTicker()
				ctx, cancel := context.WithTimeout(c.bgCtx, 35*time.Second)
				c.evaluateCodexLiveMonitorOnce(ctx, time.Now().UnixMilli(), false)
				cancel()
			}
		}
	}()
}

// evaluateCodexLiveMonitorOnce 执行单轮 Codex 本地实时消费投影、消费触发刷新、重置核验与低额预检核验。
func (c *Coordinator) evaluateCodexLiveMonitorOnce(ctx context.Context, nowMs int64, forceScan bool) (bool, string) {
	if c.usage == nil || c.liveQuota == nil {
		return false, "service_disabled"
	}
	strat := c.currentRefreshStrategy()
	liveEnabled := c.isLiveQuotaProjectionEnabled() && strat.LocalProjectCodex
	if !liveEnabled && !strat.CodexSmartRefreshEnabled && !strat.ResetDueAutoVerify {
		return false, "disabled"
	}
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}

	c.repo.RLock()
	codexAccounts := append([]model.StoredCodexAccount(nil), c.repo.StateLocked().CodexAccounts...)
	activeID := c.repo.StateLocked().ActiveAccountIDs[model.PlatformCodex]
	guardCfg := c.repo.StateLocked().Settings.AutoGuard.Codex
	pricingMode := c.repo.StateLocked().Settings.AntigravitySmartRefresh.PricingMode
	c.repo.RUnlock()
	if pricingMode == "" {
		pricingMode = "standard"
	}
	if len(codexAccounts) == 0 {
		return false, "no_accounts"
	}

	var activeAcc *model.StoredCodexAccount
	hasResetExpired := false
	for i := range codexAccounts {
		a := &codexAccounts[i]
		if a.ID == activeID {
			activeAcc = a
		}
		if liveEnabled && strat.CrossResetVirtualAnchor && a.AuthMode != "apikey" && a.Quota != nil {
			anchorAt := resolveCodexQuotaAnchorAtMs(*a)
			if (a.Quota.HourlyPresent && a.Quota.HourlyResetAt > 0 && nowMs >= a.Quota.HourlyResetAt && anchorAt < a.Quota.HourlyResetAt) ||
				(a.Quota.WeeklyPresent && a.Quota.WeeklyResetAt > 0 && nowMs >= a.Quota.WeeklyResetAt && anchorAt < a.Quota.WeeklyResetAt) {
				hasResetExpired = true
			}
		}
	}

	activeRunnable := activeAcc != nil && !shouldSkipCodexBackgroundRefresh(*activeAcc)
	resetDueKey := ""
	if activeRunnable && strat.ResetDueAutoVerify && activeAcc.Quota != nil {
		if activeAcc.Quota.HourlyPresent && activeAcc.Quota.HourlyPercentage < 100 && activeAcc.Quota.HourlyResetAt > 0 && nowMs >= activeAcc.Quota.HourlyResetAt+agResetTriggerGrace {
			key := activeAcc.ID + ":codex:5h"
			if !c.codexPreGuard.resetAlreadyTriggered(key, activeAcc.Quota.HourlyResetAt) {
				resetDueKey = key
			}
		} else if activeAcc.Quota.WeeklyPresent && activeAcc.Quota.WeeklyPercentage < 100 && activeAcc.Quota.WeeklyResetAt > 0 && nowMs >= activeAcc.Quota.WeeklyResetAt+agResetTriggerGrace {
			key := activeAcc.ID + ":codex:weekly"
			if !c.codexPreGuard.resetAlreadyTriggered(key, activeAcc.Quota.WeeklyResetAt) {
				resetDueKey = key
			}
		}
	}
	if !liveEnabled && !strat.CodexSmartRefreshEnabled && resetDueKey == "" {
		return false, "disabled"
	}

	roots := c.codexUsageRoots()
	hasDiskChanges := c.usage.Codex.HasQuickChanges(roots)
	if !forceScan && resetDueKey == "" && !hasResetExpired && !hasDiskChanges {
		return false, "no_disk_changes"
	}

	events, rates, _ := c.usage.ScanAttributedPlatformEventsIncrementalCtx(ctx, model.PlatformCodex, forceScan || hasDiskChanges || resetDueKey != "" || hasResetExpired, forceScan, pricingMode)
	if ctx.Err() != nil {
		return false, "cancelled"
	}
	liveChanged := false
	if liveEnabled {
		liveChanged = c.recomputeCodexLiveProjections(codexAccounts, events, rates, pricingMode, nowMs)
	}

	triggerReason := ""
	if activeRunnable && activeAcc.Quota != nil {
		anchorAt := resolveCodexQuotaAnchorAtMs(*activeAcc)
		if strat.CodexSmartRefreshEnabled {
			acctKey := usage.CodexAccountUsageKey(*activeAcc)
			deltaCost, deltaReqs, _ := sumPlatformAccountDelta(model.PlatformCodex, events, acctKey, anchorAt, nowMs, rates, pricingMode)
			if deltaReqs > 0 && deltaCost > 0 {
				b5h, bW := c.resolveCodexLiveBudgets(*activeAcc, events, rates, pricingMode, nowMs, strat.BudgetSourceMode)
				driftMult := c.codexPreGuard.driftFor(activeAcc.ID)
				if activeAcc.Quota.HourlyPresent && b5h > 0 {
					drop5h := (deltaCost / b5h) * 100.0
					th5h := strat.CodexDrop5hPct * driftMult
					if drop5h >= th5h {
						triggerReason = fmt.Sprintf("Codex 5h 估算消耗 %.1f%% (>= %.1f%%)", drop5h, th5h)
					}
				}
				if triggerReason == "" && activeAcc.Quota.WeeklyPresent && bW > 0 {
					dropW := (deltaCost / bW) * 100.0
					thW := strat.CodexDropWeeklyPct * driftMult
					if dropW >= thW {
						triggerReason = fmt.Sprintf("Codex 周额度估算消耗 %.1f%% (>= %.1f%%)", dropW, thW)
					}
				}
			}
		}
		if triggerReason == "" && resetDueKey != "" {
			triggerReason = fmt.Sprintf("%s 重置窗口到期核验", resetDueKey)
		}
		if triggerReason == "" && liveEnabled && strat.LowQuotaPreGuardVerify {
			triggerReason = c.checkCodexLowQuotaPreGuardNeeded(*activeAcc, guardCfg)
		}
		if triggerReason != "" {
			acctLabel := usage.CodexAccountUsageKey(*activeAcc)
			if !model.IsPlatformAutoRefreshEnabled(strat, model.PlatformCodex) {
				c.liveQuota.logDecision(strat.LocalCalcDebugLog, "skip", model.PlatformCodex, activeAcc.ID, acctLabel, "platform_disabled:"+triggerReason, 0, 0, 0, nowMs)
				if liveChanged {
					c.host.BroadcastLatestSnapshot()
					c.usage.BroadcastUsageUpdatedFor(model.PlatformCodex)
				}
				return false, "platform_disabled"
			}
			nowTime := time.UnixMilli(nowMs)
			if model.IsTimeInQuietHours(strat, nowTime) {
				c.liveQuota.logDecision(strat.LocalCalcDebugLog, "skip", model.PlatformCodex, activeAcc.ID, acctLabel, "quiet_hours:"+triggerReason, 0, 0, 0, nowMs)
				if liveChanged {
					c.host.BroadcastLatestSnapshot()
					c.usage.BroadcastUsageUpdatedFor(model.PlatformCodex)
				}
				return false, "quiet_hours"
			}
			if allowed, skip := c.codexPreGuard.canTrigger(activeAcc.ID, anchorAt, nowMs, strat.CodexMinCooldownSeconds, strat.CodexMaxHourlyRefreshes); allowed {
				if rgOK, rgReason := c.env.RiskGuard.CanForegroundRefreshAccount(model.PlatformCodex, activeAcc.ID, nowTime); rgOK || rgReason == "foreground_cooldown" {
					if c.sleepWithJitter(ctx, 2000, 5000) {
						c.codexPreGuard.markTriggered(activeAcc.ID, anchorAt, nowMs, resetDueKey)
						c.liveQuota.logDecision(strat.LocalCalcDebugLog, "trigger", model.PlatformCodex, activeAcc.ID, acctLabel, triggerReason, 0, 0, 0, nowMs)
						prevQuota := activeAcc.Quota
						err := c.env.RefreshFlight.Do(ctx, model.PlatformCodex+":"+activeAcc.ID, func() error {
							return c.host.RefreshCodexAccountWithMode(ctx, activeAcc.ID, false)
						})
						if err == nil {
							if updatedAcc, ok := c.repo.FindCodexAccount(activeAcc.ID); ok {
								c.codexPreGuard.recordOutcome(activeAcc.ID, prevQuota, updatedAcc.Quota)
							}
							c.evaluateAutoGuard(ctx, model.PlatformCodex)
							c.host.BroadcastLatestSnapshot()
							c.usage.BroadcastUsageUpdatedFor(model.PlatformCodex)
							return true, triggerReason
						}
					}
				}
			} else {
				c.liveQuota.logDecision(strat.LocalCalcDebugLog, "skip", model.PlatformCodex, activeAcc.ID, acctLabel, "preguard_"+skip+":"+triggerReason, 0, 0, 0, nowMs)
				if liveChanged {
					c.host.BroadcastLatestSnapshot()
					c.usage.BroadcastUsageUpdatedFor(model.PlatformCodex)
				}
				return false, "preguard_" + skip
			}
		}
	}

	if liveChanged {
		c.host.BroadcastLatestSnapshot()
		c.usage.BroadcastUsageUpdatedFor(model.PlatformCodex)
		return false, "live_projected"
	}
	return false, "no_projection_change"
}

// injectLiveBucketEstimates 将实时外推投影同步回「额度与价格」配额桶明细，保持与主卡片及任务栏 100% 同源。
func (c *Coordinator) injectLiveBucketEstimates(platformID, accountID string, anchorAtMs int64, buckets []model.AGBucketEstimate) {
	if c.liveQuota == nil || !c.isLiveQuotaProjectionEnabled() || len(buckets) == 0 {
		return
	}
	strat := c.currentRefreshStrategy()
	if (platformID == model.PlatformAntigravity && !strat.LocalProjectAntigravity) || (platformID == model.PlatformCodex && !strat.LocalProjectCodex) {
		return
	}
	for i := range buckets {
		var proj liveWindowProjection
		var ok bool
		if platformID == model.PlatformAntigravity {
			proj, ok = c.liveQuota.getAGWindow(accountID, buckets[i].BucketKey)
		} else if platformID == model.PlatformCodex {
			proj, ok = c.liveQuota.getCodexWindow(accountID, buckets[i].BucketKey)
		}
		if !ok || (anchorAtMs > 0 && proj.SourceAnchorAtMs != anchorAtMs) {
			continue
		}
		metaCopy := proj.Meta
		buckets[i].Live = &metaCopy
		if proj.Meta.Projected {
			buckets[i].RemainingFraction = proj.ProjectedFraction
			buckets[i].RemainingUsd = math.Round(buckets[i].PredictedTotalUsd*proj.ProjectedFraction*100) / 100
		}
	}
}
