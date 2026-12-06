package aihub

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"
)

const codexLivePollInterval = 20 * time.Second

func (r *Runtime) isLiveQuotaProjectionEnabled() bool {
	r.mu.RLock()
	enabled := r.state.Settings.LiveQuotaProjectionEnabled
	r.mu.RUnlock()
	return enabled
}

func (r *Runtime) codexUsageRoots() []string {
	r.mu.RLock()
	wslEnabled := r.state.Settings.CodexSyncWSL
	wslDir := strings.TrimSpace(r.state.Settings.CodexWSLConfigDir)
	r.mu.RUnlock()
	roots := []string{r.codexHomeDir()}
	if wslEnabled && wslDir != "" {
		roots = append(roots, wslDir)
	}
	return roots
}

// recomputeAGLiveProjections 为指定 Antigravity 账号列表基于本地事件与校准预算重算内存实时外推投影。
func (r *Runtime) recomputeAGLiveProjections(
	accounts []storedAntigravityAccount,
	events []AGUsageEvent,
	rates []AGPricingRate,
	pricingMode string,
	nowMs int64,
) bool {
	if r.liveQuota == nil || r.agUsage == nil {
		return false
	}
	strat := r.currentRefreshStrategy()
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
		email := normalizeAGEmail(acc.Email)
		tier := "FREE"
		if strings.TrimSpace(acc.Quota.SubscriptionTier) != "" {
			tier = normalizeAGSubscriptionTier(acc.Quota.SubscriptionTier)
		}
		anchorAt := resolveAGQuotaAnchorAtMs(acc)
		if anchorAt <= 0 {
			anchorAt = nowMs
		}

		for _, b := range acc.Quota.Buckets {
			poolKey := agBucketPoolKey(b.Group, b.Key)
			if poolKey == "" {
				continue
			}
			period := normalizeAGBucketPeriod(b)
			winMs := int64(agFiveHoursMs)
			if period == "weekly" {
				winMs = agSevenDaysMs
			}
			cycleStartMs := nowMs - winMs
			if b.ResetAt > nowMs {
				cycleStartMs = b.ResetAt - winMs
			}

			var cycleCost float64
			var cycleTokens int64
			cycleReqs, cycleUnpriced := 0, 0
			for _, ev := range events {
				if normalizeAGEmail(ev.AccountEmail) != email || agRequestPoolKey(ev.Model) != poolKey {
					continue
				}
				billed := agBilledAtMs(ev)
				if billed <= cycleStartMs || billed > nowMs {
					continue
				}
				if c, ok := estimateAGEventCost(ev, rates, pricingMode); ok {
					cycleCost += c
				} else if ev.Status != "error" {
					cycleUnpriced++
				}
				cycleTokens += ev.InputTokens + ev.CacheReadTokens + ev.OutputTokens
				cycleReqs++
			}

			budgetUsd, budgetSrc, budgetConf := r.agUsage.tracker.ResolveBucketBudget(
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

			wKey := liveWindowKey(PlatformAntigravity, acc.ID, b.Key)
			lastRec := r.liveQuota.lastReconcile(wKey)
			anchorFrac := agBucketFraction(b)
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

			r.liveQuota.mu.Lock()
			prev, hadPrev := r.liveQuota.agWindows[wKey]
			r.liveQuota.agWindows[wKey] = next
			r.liveQuota.mu.Unlock()
			if liveWindowMeaningfullyChanged(prev, hadPrev, next) {
				anyChanged = true
				r.liveQuota.logProjection(strat.LocalCalcDebugLog, PlatformAntigravity, acc.ID, email, tier, b.Key, pricingMode, strat.BudgetSourceMode,
					anchorAt, b.ResetAt, nowMs, cycleCost, cycleReqs, cycleTokens, projPct, projFrac, strat.FloorClampPct, meta)
			}
		}
	}
	return anyChanged
}

// recomputeCodexLiveProjections 为指定 Codex OAuth 账号列表重算 5h / 7d 窗口内存实时外推投影。
func (r *Runtime) recomputeCodexLiveProjections(
	accounts []storedCodexAccount,
	events []AGUsageEvent,
	rates []AGPricingRate,
	pricingMode string,
	nowMs int64,
) bool {
	if r.liveQuota == nil || r.platformUsage == nil {
		return false
	}
	strat := r.currentRefreshStrategy()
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
		acctKey := codexAccountUsageKey(acc)
		tier := nonEmptyOr(acc.PlanType, "FREE")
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
			cycleSt := aggregateEventsForAccount(PlatformCodex, events, acctKey, cycleStart, nowMs, rates, pricingMode)
			anchorFrac := clampFloat(float64(pct)/100.0, 0, 1)
			in := genericQuotaBucketInput{
				HistoryID:         "codex::" + acctKey + "::" + bucketKey,
				BucketKey:         bucketKey,
				PoolKey:           "codex",
				Period:            period,
				Label:             label,
				RemainingFraction: anchorFrac,
				ResetTimeMs:       resetAt,
				WindowMs:          winMs,
				PriorBudgetUsd:    codexPriorBudgetUsd(tier, period),
			}
			budgetUsd, budgetSrc, budgetConf := r.platformUsage.calibrator.ResolveBucketBudget(
				in, cycleSt.costSum, cycleSt.totalTok, cycleSt.reqCount, cycleSt.unpricedCnt, nowMs, strat.BudgetSourceMode,
			)

			effAnchorAt := anchorAt
			if strat.CrossResetVirtualAnchor && resetAt > 0 && nowMs >= resetAt && anchorAt < resetAt {
				effAnchorAt = resetAt
			}
			deltaCost, deltaReqs, deltaUnpriced := sumPlatformAccountDelta(PlatformCodex, events, acctKey, effAnchorAt, nowMs, rates, pricingMode)

			wKey := liveWindowKey(PlatformCodex, acc.ID, bucketKey)
			lastRec := r.liveQuota.lastReconcile(wKey)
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

			r.liveQuota.mu.Lock()
			prev, hadPrev := r.liveQuota.codexWindows[wKey]
			r.liveQuota.codexWindows[wKey] = next
			r.liveQuota.mu.Unlock()
			if liveWindowMeaningfullyChanged(prev, hadPrev, next) {
				anyChanged = true
				r.liveQuota.logProjection(strat.LocalCalcDebugLog, PlatformCodex, acc.ID, acctKey, tier, bucketKey, pricingMode, strat.BudgetSourceMode,
					anchorAt, resetAt, nowMs, cycleSt.costSum, cycleSt.reqCount, cycleSt.totalTok, projPct, projFrac, strat.FloorClampPct, meta)
			}
		}

		if acc.Quota.HourlyPresent {
			computeOne("codex:5h", "5h", "Codex · 5h 主窗口", acc.Quota.HourlyPercentage, acc.Quota.HourlyResetAt, acc.Quota.HourlyWindowMinutes, agFiveHoursMs)
		}
		if acc.Quota.WeeklyPresent {
			computeOne("codex:weekly", "weekly", "Codex · 7d 周窗口", acc.Quota.WeeklyPercentage, acc.Quota.WeeklyResetAt, acc.Quota.WeeklyWindowMinutes, agSevenDaysMs)
		}
	}
	return anyChanged
}

// RefreshLiveQuotaProjections 同步重算 Antigravity 与 Codex 双平台实时外推投影（纯本地零网络）。
func (r *Runtime) RefreshLiveQuotaProjections(nowMs int64, forceScan bool) (agChanged, codexChanged bool) {
	if !r.isLiveQuotaProjectionEnabled() {
		return false, false
	}
	strat := r.currentRefreshStrategy()
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	cfg, agAccounts, _, _ := r.resolveCurrentAGUsageConfig()
	if strat.LocalProjectAntigravity && r.agUsage != nil && len(agAccounts) > 0 {
		events, rates, _ := r.scanAttributedAGEvents(forceScan, cfg.PricingMode)
		agChanged = r.recomputeAGLiveProjections(agAccounts, events, rates, cfg.PricingMode, nowMs)
	}
	r.mu.RLock()
	codexAccounts := append([]storedCodexAccount(nil), r.state.CodexAccounts...)
	r.mu.RUnlock()
	if strat.LocalProjectCodex && r.platformUsage != nil && len(codexAccounts) > 0 {
		events, rates, _ := r.scanAttributedPlatformEvents(PlatformCodex, forceScan, cfg.PricingMode)
		codexChanged = r.recomputeCodexLiveProjections(codexAccounts, events, rates, cfg.PricingMode, nowMs)
	}
	return agChanged, codexChanged
}

// startCodexLiveMonitorLoop 启动 Codex 轻量本地消费监听循环（本地实时外推 + 消费达标 / 重置核验 / 低额预检时触发远端核验）。
func (r *Runtime) startCodexLiveMonitorLoop() {
	if r.platformUsage == nil {
		return
	}
	isolated := r.isolatedHost
	r.bgWG.Add(1)
	go func() {
		defer r.bgWG.Done()
		var initTimer *time.Timer
		var initCh <-chan time.Time
		if !isolated {
			initTimer = time.NewTimer(1800 * time.Millisecond)
			initCh = initTimer.C
			defer initTimer.Stop()
		}
		curPoll := time.Duration(r.currentRefreshStrategy().LocalPollSeconds) * time.Second
		if curPoll < 10*time.Second {
			curPoll = codexLivePollInterval
		}
		ticker := time.NewTicker(curPoll)
		defer ticker.Stop()
		syncTicker := func() {
			nextPoll := time.Duration(r.currentRefreshStrategy().LocalPollSeconds) * time.Second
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
			case <-r.bgCtx.Done():
				return
			case <-initCh:
				initCh = nil
				ctx, cancel := context.WithTimeout(r.bgCtx, 20*time.Second)
				r.evaluateCodexLiveMonitorOnce(ctx, time.Now().UnixMilli(), false)
				cancel()
			case <-r.liveMonitorWake:
				syncTicker()
				ctx, cancel := context.WithTimeout(r.bgCtx, 35*time.Second)
				r.evaluateCodexLiveMonitorOnce(ctx, time.Now().UnixMilli(), false)
				cancel()
			case <-ticker.C:
				syncTicker()
				ctx, cancel := context.WithTimeout(r.bgCtx, 35*time.Second)
				r.evaluateCodexLiveMonitorOnce(ctx, time.Now().UnixMilli(), false)
				cancel()
			}
		}
	}()
}

// evaluateCodexLiveMonitorOnce 执行单轮 Codex 本地实时消费投影、消费触发刷新、重置核验与低额预检核验。
func (r *Runtime) evaluateCodexLiveMonitorOnce(ctx context.Context, nowMs int64, forceScan bool) (bool, string) {
	if r.platformUsage == nil || r.liveQuota == nil {
		return false, "service_disabled"
	}
	strat := r.currentRefreshStrategy()
	liveEnabled := r.isLiveQuotaProjectionEnabled() && strat.LocalProjectCodex
	if !liveEnabled && !strat.CodexSmartRefreshEnabled && !strat.ResetDueAutoVerify {
		return false, "disabled"
	}
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}

	r.mu.RLock()
	codexAccounts := append([]storedCodexAccount(nil), r.state.CodexAccounts...)
	activeID := r.state.ActiveAccountIDs[PlatformCodex]
	guardCfg := r.state.Settings.AutoGuard.Codex
	pricingMode := r.state.Settings.AntigravitySmartRefresh.PricingMode
	r.mu.RUnlock()
	if pricingMode == "" {
		pricingMode = "standard"
	}
	if len(codexAccounts) == 0 {
		return false, "no_accounts"
	}

	var activeAcc *storedCodexAccount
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
			if !r.codexPreGuard.resetAlreadyTriggered(key, activeAcc.Quota.HourlyResetAt) {
				resetDueKey = key
			}
		} else if activeAcc.Quota.WeeklyPresent && activeAcc.Quota.WeeklyPercentage < 100 && activeAcc.Quota.WeeklyResetAt > 0 && nowMs >= activeAcc.Quota.WeeklyResetAt+agResetTriggerGrace {
			key := activeAcc.ID + ":codex:weekly"
			if !r.codexPreGuard.resetAlreadyTriggered(key, activeAcc.Quota.WeeklyResetAt) {
				resetDueKey = key
			}
		}
	}
	if !liveEnabled && !strat.CodexSmartRefreshEnabled && resetDueKey == "" {
		return false, "disabled"
	}

	roots := r.codexUsageRoots()
	hasDiskChanges := r.platformUsage.codex.HasQuickChanges(roots)
	if !forceScan && resetDueKey == "" && !hasResetExpired && !hasDiskChanges {
		return false, "no_disk_changes"
	}

	events, rates, _ := r.scanAttributedPlatformEventsCtx(ctx, PlatformCodex, forceScan || hasDiskChanges || resetDueKey != "" || hasResetExpired, pricingMode)
	if ctx.Err() != nil {
		return false, "cancelled"
	}
	liveChanged := false
	if liveEnabled {
		liveChanged = r.recomputeCodexLiveProjections(codexAccounts, events, rates, pricingMode, nowMs)
	}

	triggerReason := ""
	if activeRunnable && activeAcc.Quota != nil {
		anchorAt := resolveCodexQuotaAnchorAtMs(*activeAcc)
		if strat.CodexSmartRefreshEnabled {
			acctKey := codexAccountUsageKey(*activeAcc)
			deltaCost, deltaReqs, _ := sumPlatformAccountDelta(PlatformCodex, events, acctKey, anchorAt, nowMs, rates, pricingMode)
			if deltaReqs > 0 && deltaCost > 0 {
				b5h, bW := r.resolveCodexLiveBudgets(*activeAcc, events, rates, pricingMode, nowMs, strat.BudgetSourceMode)
				driftMult := r.codexPreGuard.driftFor(activeAcc.ID)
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
			triggerReason = r.checkCodexLowQuotaPreGuardNeeded(*activeAcc, guardCfg)
		}
		if triggerReason != "" {
			acctLabel := codexAccountUsageKey(*activeAcc)
			if !isPlatformAutoRefreshEnabled(strat, PlatformCodex) {
				r.liveQuota.logDecision(strat.LocalCalcDebugLog, "skip", PlatformCodex, activeAcc.ID, acctLabel, "platform_disabled:"+triggerReason, 0, 0, 0, nowMs)
				if liveChanged {
					r.broadcastSnapshot()
					r.broadcastUsageUpdatedFor(PlatformCodex)
				}
				return false, "platform_disabled"
			}
			nowTime := time.UnixMilli(nowMs)
			if isTimeInQuietHours(strat, nowTime) {
				r.liveQuota.logDecision(strat.LocalCalcDebugLog, "skip", PlatformCodex, activeAcc.ID, acctLabel, "quiet_hours:"+triggerReason, 0, 0, 0, nowMs)
				if liveChanged {
					r.broadcastSnapshot()
					r.broadcastUsageUpdatedFor(PlatformCodex)
				}
				return false, "quiet_hours"
			}
			if allowed, skip := r.codexPreGuard.canTrigger(activeAcc.ID, anchorAt, nowMs, strat.CodexMinCooldownSeconds, strat.CodexMaxHourlyRefreshes); allowed {
				if rgOK, rgReason := r.riskGuard.canForegroundRefreshAccount(PlatformCodex, activeAcc.ID, nowTime); rgOK || rgReason == "foreground_cooldown" {
					if r.sleepWithJitter(ctx, 2000, 5000) {
						r.codexPreGuard.markTriggered(activeAcc.ID, anchorAt, nowMs, resetDueKey)
						r.liveQuota.logDecision(strat.LocalCalcDebugLog, "trigger", PlatformCodex, activeAcc.ID, acctLabel, triggerReason, 0, 0, 0, nowMs)
						prevQuota := activeAcc.Quota
						err := r.refreshFlight.Do(ctx, PlatformCodex+":"+activeAcc.ID, func() error {
							return r.refreshCodexAccountWithMode(ctx, activeAcc.ID, false)
						})
						if err == nil {
							if updatedAcc, ok := r.findCodexAccount(activeAcc.ID); ok {
								r.codexPreGuard.recordOutcome(activeAcc.ID, prevQuota, updatedAcc.Quota)
							}
							r.evaluateAutoGuard(ctx, PlatformCodex)
							r.broadcastSnapshot()
							r.broadcastUsageUpdatedFor(PlatformCodex)
							return true, triggerReason
						}
					}
				}
			} else {
				r.liveQuota.logDecision(strat.LocalCalcDebugLog, "skip", PlatformCodex, activeAcc.ID, acctLabel, "preguard_"+skip+":"+triggerReason, 0, 0, 0, nowMs)
				if liveChanged {
					r.broadcastSnapshot()
					r.broadcastUsageUpdatedFor(PlatformCodex)
				}
				return false, "preguard_" + skip
			}
		}
	}

	if liveChanged {
		r.broadcastSnapshot()
		r.broadcastUsageUpdatedFor(PlatformCodex)
		return false, "live_projected"
	}
	return false, "no_projection_change"
}

// injectLiveBucketEstimates 将实时外推投影同步回「额度与价格」配额桶明细，保持与主卡片及任务栏 100% 同源。
func (r *Runtime) injectLiveBucketEstimates(platformID, accountID string, anchorAtMs int64, buckets []AGBucketEstimate) {
	if r.liveQuota == nil || !r.isLiveQuotaProjectionEnabled() || len(buckets) == 0 {
		return
	}
	strat := r.currentRefreshStrategy()
	if (platformID == PlatformAntigravity && !strat.LocalProjectAntigravity) || (platformID == PlatformCodex && !strat.LocalProjectCodex) {
		return
	}
	for i := range buckets {
		var proj liveWindowProjection
		var ok bool
		if platformID == PlatformAntigravity {
			proj, ok = r.liveQuota.getAGWindow(accountID, buckets[i].BucketKey)
		} else if platformID == PlatformCodex {
			proj, ok = r.liveQuota.getCodexWindow(accountID, buckets[i].BucketKey)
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
