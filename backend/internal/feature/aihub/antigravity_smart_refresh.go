package aihub

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
)

const (
	agSmartPollInterval = 20 * time.Second
	agResetTriggerGrace = 20 * 1000 // 重置时间过后等待 20s 再校验
)

type agSmartAnchor struct {
	AccountID          string
	Email              string
	AnchorAtMs         int64
	LastTriggerAtMs    int64
	LastCheckAtMs      int64
	LastTriggerReason  string
	LastSkipReason     string
	ActivePool         string
	DeltaCostUsd       float64
	DeltaRequests      int
	EstDrop5hPct       float64
	Threshold5hPct     float64
	EstDropWeeklyPct   float64
	ThresholdWeeklyPct float64
	Budget5hUsd        float64
	BudgetWeeklyUsd    float64
	DriftMultiplier    float64
	LastKnownFractions map[string]float64
	ResetTriggeredAt   map[string]int64
	HourlyTriggers     []int64
}

type agSmartRefreshController struct {
	mu     sync.Mutex
	anchor agSmartAnchor
}

func newAGSmartRefreshController() *agSmartRefreshController {
	return &agSmartRefreshController{
		anchor: agSmartAnchor{
			DriftMultiplier:    1.0,
			LastKnownFractions: make(map[string]float64),
			ResetTriggeredAt:   make(map[string]int64),
		},
	}
}

func (c *agSmartRefreshController) Status(cfg AntigravitySmartRefreshSettings, activeID, activeEmail string, nowMs int64) AGSmartRefreshRuntimeStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.anchor
	c.pruneHourlyLocked(nowMs)
	coolRem := 0
	if a.LastTriggerAtMs > 0 {
		elapsedSec := int((nowMs - a.LastTriggerAtMs) / 1000)
		if rem := cfg.MinCooldownSeconds - elapsedSec; rem > 0 {
			coolRem = rem
		}
	}
	drift := a.DriftMultiplier
	if drift <= 0 {
		drift = 1.0
	}
	return AGSmartRefreshRuntimeStatus{
		Enabled:             cfg.Enabled,
		Profile:             cfg.Profile,
		ActiveAccountID:     nonEmptyOr(a.AccountID, activeID),
		ActiveEmail:         nonEmptyOr(a.Email, activeEmail),
		ActivePool:          a.ActivePool,
		DeltaCostUsd:        math.Round(a.DeltaCostUsd*10000) / 10000,
		DeltaRequests:       a.DeltaRequests,
		EstDrop5hPct:        math.Round(a.EstDrop5hPct*100) / 100,
		Threshold5hPct:      math.Round(a.Threshold5hPct*100) / 100,
		EstDropWeeklyPct:    math.Round(a.EstDropWeeklyPct*100) / 100,
		ThresholdWeeklyPct:  math.Round(a.ThresholdWeeklyPct*100) / 100,
		Budget5hUsd:         math.Round(a.Budget5hUsd*100) / 100,
		BudgetWeeklyUsd:     math.Round(a.BudgetWeeklyUsd*100) / 100,
		DriftMultiplier:     drift,
		CooldownRemainingS:  coolRem,
		HourlyRefreshesUsed: len(c.anchor.HourlyTriggers),
		HourlyRefreshesMax:  cfg.MaxHourlyRefreshes,
		LastCheckAtMs:       a.LastCheckAtMs,
		LastTriggeredAtMs:   a.LastTriggerAtMs,
		LastTriggerReason:   a.LastTriggerReason,
		LastSkipReason:      a.LastSkipReason,
	}
}

func (c *agSmartRefreshController) pruneHourlyLocked(nowMs int64) {
	cutoff := nowMs - 3600_000
	kept := c.anchor.HourlyTriggers[:0]
	for _, ts := range c.anchor.HourlyTriggers {
		if ts > cutoff {
			kept = append(kept, ts)
		}
	}
	c.anchor.HourlyTriggers = kept
}

func (c *agSmartRefreshController) resetForAccountLocked(accountID, email string, nowMs int64, quota *AntigravityQuota) {
	c.anchor.AccountID = accountID
	c.anchor.Email = email
	c.anchor.AnchorAtMs = nowMs
	c.anchor.DeltaCostUsd = 0
	c.anchor.DeltaRequests = 0
	c.anchor.EstDrop5hPct = 0
	c.anchor.EstDropWeeklyPct = 0
	c.anchor.DriftMultiplier = 1.0
	c.anchor.LastSkipReason = ""
	c.anchor.LastKnownFractions = snapshotBucketFractions(quota)
	c.anchor.ResetTriggeredAt = make(map[string]int64)
}

func (c *agSmartRefreshController) OnQuotaRefreshed(accountID, email string, prevQuota, nextQuota *AntigravityQuota, nowMs int64, fromSmartTrigger bool) {
	normEmail := normalizeAGEmail(email)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.anchor.AccountID != "" && c.anchor.AccountID != accountID {
		return
	}
	nextFracs := snapshotBucketFractions(nextQuota)
	changedFraction := false
	if prevQuota != nil {
		prevFracs := snapshotBucketFractions(prevQuota)
		for k, nf := range nextFracs {
			if pf, ok := prevFracs[k]; !ok || math.Abs(pf-nf) >= 0.002 {
				changedFraction = true
				break
			}
		}
	} else if len(nextFracs) > 0 {
		changedFraction = true
	}

	c.anchor.AccountID = accountID
	c.anchor.Email = normEmail
	c.anchor.AnchorAtMs = nowMs
	c.anchor.DeltaCostUsd = 0
	c.anchor.DeltaRequests = 0
	c.anchor.EstDrop5hPct = 0
	c.anchor.EstDropWeeklyPct = 0
	c.anchor.LastKnownFractions = nextFracs

	// 防漂移死循环锁：若智能触发刷新后真实 fraction 毫无变化，则逐步放大触发阈值倍率；一旦观测到真实变化立即恢复 1.0x。
	if fromSmartTrigger {
		if changedFraction {
			c.anchor.DriftMultiplier = 1.0
		} else {
			switch {
			case c.anchor.DriftMultiplier < 1.5:
				c.anchor.DriftMultiplier = 1.5
			case c.anchor.DriftMultiplier < 2.0:
				c.anchor.DriftMultiplier = 2.0
			default:
				c.anchor.DriftMultiplier = 3.0
			}
		}
	} else if changedFraction {
		c.anchor.DriftMultiplier = 1.0
	}
}

// startAntigravitySmartRefreshLoop 启动后台轻量消费监听循环（零网络轮询；本地实时外推 + 消费达标/低额预检时走官方 agy CLI 刷新当前活跃号）。
func (r *Runtime) startAntigravitySmartRefreshLoop() {
	if r.agUsage == nil {
		return
	}
	isolated := r.isolatedHost
	r.bgWG.Add(1)
	go func() {
		defer r.bgWG.Done()
		var initTimer *time.Timer
		var initCh <-chan time.Time
		if !isolated {
			initTimer = time.NewTimer(1500 * time.Millisecond)
			initCh = initTimer.C
			defer initTimer.Stop()
		}
		curPoll := time.Duration(r.currentRefreshStrategy().LocalPollSeconds) * time.Second
		if curPoll < 10*time.Second {
			curPoll = agSmartPollInterval
		}
		ticker := time.NewTicker(curPoll)
		defer ticker.Stop()
		syncTicker := func() {
			nextPoll := time.Duration(r.currentRefreshStrategy().LocalPollSeconds) * time.Second
			if nextPoll < 10*time.Second {
				nextPoll = agSmartPollInterval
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
				ctx, cancel := context.WithTimeout(r.bgCtx, 25*time.Second)
				r.evaluateAntigravitySmartRefreshOnce(ctx, time.Now().UnixMilli(), false)
				cancel()
			case <-r.smartRefreshWake:
				syncTicker()
				ctx, cancel := context.WithTimeout(r.bgCtx, 40*time.Second)
				r.evaluateAntigravitySmartRefreshOnce(ctx, time.Now().UnixMilli(), false)
				cancel()
			case <-ticker.C:
				syncTicker()
				ctx, cancel := context.WithTimeout(r.bgCtx, 40*time.Second)
				r.evaluateAntigravitySmartRefreshOnce(ctx, time.Now().UnixMilli(), false)
				cancel()
			}
		}
	}()
}

// evaluateAntigravitySmartRefreshOnce 执行单轮本地实时投影、消费阈值评估与低额预检核验，返回是否发起并完成了主动刷新。
func (r *Runtime) evaluateAntigravitySmartRefreshOnce(ctx context.Context, nowMs int64, forceScan bool) (bool, string) {
	if r.agUsage == nil {
		return false, "service_disabled"
	}
	cfg, accounts, activeID, activeEmail := r.resolveCurrentAGUsageConfig()
	strat := r.currentRefreshStrategy()
	liveEnabled := r.isLiveQuotaProjectionEnabled() && strat.LocalProjectAntigravity
	if !cfg.Enabled && !liveEnabled && !strat.ResetDueAutoVerify {
		return false, "disabled"
	}
	if len(accounts) == 0 {
		return false, "no_active_account"
	}
	var acc *storedAntigravityAccount
	for i := range accounts {
		if accounts[i].ID == activeID {
			acc = &accounts[i]
			break
		}
	}
	activeRunnable := activeID != "" && activeEmail != "" && acc != nil && !shouldSkipAntigravityBackgroundRefresh(*acc)
	if !liveEnabled {
		if activeID == "" || activeEmail == "" {
			return false, "no_active_account"
		}
		if !activeRunnable {
			r.recordSmartSkip(activeID, activeEmail, nowMs, "account_skipped")
			return false, "account_skipped"
		}
	}

	// 检查是否有已消耗桶刚跨过重置时间
	resetDueKey := ""
	anyResetExpired := false
	if activeRunnable && acc.Quota != nil && strat.ResetDueAutoVerify {
		for _, b := range acc.Quota.Buckets {
			if agBucketFraction(b) < 0.999 && b.ResetAt > 0 && nowMs >= b.ResetAt+agResetTriggerGrace {
				r.agUsage.smart.mu.Lock()
				lastDone := r.agUsage.smart.anchor.ResetTriggeredAt[b.Key]
				r.agUsage.smart.mu.Unlock()
				if lastDone < b.ResetAt {
					resetDueKey = b.Key
					break
				}
			}
		}
	}
	if !cfg.Enabled && !liveEnabled && resetDueKey == "" {
		return false, "disabled"
	}
	if liveEnabled && strat.CrossResetVirtualAnchor {
		for _, a := range accounts {
			if a.Quota == nil || a.Quota.IsForbidden {
				continue
			}
			anchorAt := resolveAGQuotaAnchorAtMs(a)
			for _, b := range a.Quota.Buckets {
				if b.ResetAt > 0 && nowMs >= b.ResetAt && anchorAt < b.ResetAt {
					anyResetExpired = true
					break
				}
			}
			if anyResetExpired {
				break
			}
		}
	}

	// 零消耗快速路径：既无新会话文件变动，也无重置到期，不触发解析、不发网络请求
	hasDiskChanges := r.agUsage.scanner.HasQuickChanges()
	if !forceScan && resetDueKey == "" && !anyResetExpired && !hasDiskChanges {
		r.agUsage.smart.mu.Lock()
		r.agUsage.smart.anchor.LastCheckAtMs = nowMs
		r.agUsage.smart.mu.Unlock()
		return false, "no_disk_changes"
	}

	events, rates, changed := r.scanAttributedAGEventsCtx(ctx, forceScan || hasDiskChanges || changedHint(resetDueKey) || anyResetExpired, cfg.PricingMode)
	if ctx.Err() != nil {
		return false, "cancelled"
	}

	liveChanged := false
	if liveEnabled {
		liveChanged = r.recomputeAGLiveProjections(accounts, events, rates, cfg.PricingMode, nowMs)
	}
	if !activeRunnable {
		if liveChanged {
			r.broadcastSnapshot()
		}
		if changed || liveChanged {
			r.broadcastUsageUpdated()
		}
		if activeID == "" || activeEmail == "" {
			return false, "no_active_account"
		}
		r.recordSmartSkip(activeID, activeEmail, nowMs, "account_skipped")
		return false, "account_skipped"
	}

	r.agUsage.smart.mu.Lock()
	if r.agUsage.smart.anchor.AccountID != acc.ID {
		anchorAt := resolveAGQuotaAnchorAtMs(*acc)
		if anchorAt <= 0 {
			anchorAt = nowMs
		}
		r.agUsage.smart.resetForAccountLocked(acc.ID, activeEmail, anchorAt, acc.Quota)
	}
	anchorAt := r.agUsage.smart.anchor.AnchorAtMs
	if accAnchor := resolveAGQuotaAnchorAtMs(*acc); accAnchor > anchorAt {
		anchorAt = accAnchor
		r.agUsage.smart.anchor.AnchorAtMs = anchorAt
	}
	driftMult := r.agUsage.smart.anchor.DriftMultiplier
	if driftMult < 1.0 {
		driftMult = 1.0
	}
	r.agUsage.smart.mu.Unlock()

	// 统计自 anchorAt 以来归属当前活跃账号的各池新增费用与请求数
	poolCost := map[string]float64{"gemini": 0, "claude": 0}
	poolReqs := map[string]int{"gemini": 0, "claude": 0}
	for _, ev := range events {
		if normalizeAGEmail(ev.AccountEmail) != activeEmail {
			continue
		}
		if agBilledAtMs(ev) <= anchorAt {
			continue
		}
		pk := agRequestPoolKey(ev.Model)
		if pk == "" {
			pk = "gemini"
		}
		if ev.CostUsd != nil && *ev.CostUsd > 0 {
			poolCost[pk] += *ev.CostUsd
		}
		poolReqs[pk]++
	}

	tier := "FREE"
	if acc.Quota != nil && strings.TrimSpace(acc.Quota.SubscriptionTier) != "" {
		tier = normalizeAGSubscriptionTier(acc.Quota.SubscriptionTier)
	}
	base5hPct, baseWeeklyPct := tierSmartRefreshThresholds(cfg, tier)

	// 选取消费占比最高或最先触发的池进行评估
	bestPool := "gemini"
	bestScore := -1.0
	var chosenCost float64
	var chosenReqs int
	var chosenDrop5h, chosenDropW, chosenThresh5h, chosenThreshW, chosenBud5h, chosenBudW float64
	triggerReason := ""

	for _, pk := range []string{"gemini", "claude"} {
		cost := poolCost[pk]
		reqs := poolReqs[pk]
		b5h, bW := r.agUsage.tracker.BudgetForPoolWithMode(activeEmail, tier, pk, strat.BudgetSourceMode)
		drop5h := 0.0
		if b5h > 0 {
			drop5h = (cost / b5h) * 100.0
		}
		dropW := 0.0
		if bW > 0 {
			dropW = (cost / bW) * 100.0
		}
		th5h := base5hPct * driftMult
		thW := baseWeeklyPct * driftMult
		if cfg.LowQuotaAccelerate && acc.Quota != nil {
			for _, b := range acc.Quota.Buckets {
				if agBucketPoolKey(b.Group, b.Key) != pk {
					continue
				}
				if agBucketFraction(b) <= 0.20 {
					if b.Period == "5h" {
						th5h = math.Max(1.0, th5h*0.5)
					} else if b.Period == "weekly" {
						thW = math.Max(0.5, thW*0.5)
					}
				}
			}
		}
		ratio := math.Max(drop5h/math.Max(0.1, th5h), dropW/math.Max(0.1, thW))
		if ratio > bestScore || (pk == "gemini" && bestScore < 0) {
			bestScore = ratio
			bestPool = pk
			chosenCost, chosenReqs = cost, reqs
			chosenDrop5h, chosenDropW = drop5h, dropW
			chosenThresh5h, chosenThreshW = th5h, thW
			chosenBud5h, chosenBudW = b5h, bW
			if cfg.Enabled {
				if reqs > 0 && drop5h >= th5h {
					triggerReason = fmt.Sprintf("%s 5h 估算消耗 %.1f%% (>= %.1f%%)", pk, drop5h, th5h)
				} else if reqs > 0 && dropW >= thW {
					triggerReason = fmt.Sprintf("%s 周额度估算消耗 %.1f%% (>= %.1f%%)", pk, dropW, thW)
				}
			}
		}
	}

	if triggerReason == "" && resetDueKey != "" {
		triggerReason = fmt.Sprintf("%s 重置窗口到期核验", resetDueKey)
	}
	// A3 联动：当本地实时推算跌破 AutoGuard 预警/切号阈值且远端尚未确认低额时，发起受安全门禁保护的远端核验刷新
	if triggerReason == "" && liveEnabled && strat.LowQuotaPreGuardVerify {
		r.mu.RLock()
		agGuard := r.state.Settings.AutoGuard.Antigravity
		r.mu.RUnlock()
		if lowReason := r.checkAGLowQuotaPreGuardNeeded(*acc, agGuard); lowReason != "" {
			triggerReason = lowReason
		}
	}

	r.agUsage.smart.mu.Lock()
	r.agUsage.smart.anchor.LastCheckAtMs = nowMs
	r.agUsage.smart.anchor.ActivePool = bestPool
	r.agUsage.smart.anchor.DeltaCostUsd = chosenCost
	r.agUsage.smart.anchor.DeltaRequests = chosenReqs
	r.agUsage.smart.anchor.EstDrop5hPct = chosenDrop5h
	r.agUsage.smart.anchor.Threshold5hPct = chosenThresh5h
	r.agUsage.smart.anchor.EstDropWeeklyPct = chosenDropW
	r.agUsage.smart.anchor.ThresholdWeeklyPct = chosenThreshW
	r.agUsage.smart.anchor.Budget5hUsd = chosenBud5h
	r.agUsage.smart.anchor.BudgetWeeklyUsd = chosenBudW
	r.agUsage.smart.anchor.DriftMultiplier = driftMult
	r.agUsage.smart.mu.Unlock()

	if changed || liveChanged {
		r.broadcastUsageUpdated()
	}
	if triggerReason == "" {
		if liveChanged {
			r.broadcastSnapshot()
			if !cfg.Enabled {
				return false, "live_projected"
			}
		}
		if !cfg.Enabled {
			return false, "disabled"
		}
		return false, "below_threshold"
	}

	// 安全门禁 0：分平台自动刷新关闭或静默时段仅阻断后台远端触发，保留本地推算结果推送
	if !isPlatformAutoRefreshEnabled(strat, PlatformAntigravity) {
		r.recordSmartSkip(acc.ID, activeEmail, nowMs, "platform_disabled")
		if liveChanged {
			r.broadcastSnapshot()
		}
		return false, "platform_disabled"
	}
	nowTime := time.UnixMilli(nowMs)
	if isTimeInQuietHours(strat, nowTime) {
		r.recordSmartSkip(acc.ID, activeEmail, nowMs, "quiet_hours")
		r.liveQuota.logDecision(strat.LocalCalcDebugLog, "skip", PlatformAntigravity, acc.ID, activeEmail, "quiet_hours:"+triggerReason, chosenCost, chosenReqs, chosenDrop5h, nowMs)
		if liveChanged {
			r.broadcastSnapshot()
		}
		return false, "quiet_hours"
	}

	// 安全门禁 1：硬冷却 + 每小时配额上限（即使被冷却拦截，仍需先把本轮本地实时扣减推送至界面与任务栏）
	r.agUsage.smart.mu.Lock()
	r.agUsage.smart.pruneHourlyLocked(nowMs)
	if r.agUsage.smart.anchor.LastTriggerAtMs > 0 && nowMs-r.agUsage.smart.anchor.LastTriggerAtMs < int64(cfg.MinCooldownSeconds)*1000 {
		r.agUsage.smart.anchor.LastSkipReason = "cooldown"
		r.agUsage.smart.mu.Unlock()
		r.liveQuota.logDecision(strat.LocalCalcDebugLog, "skip", PlatformAntigravity, acc.ID, activeEmail, "cooldown:"+triggerReason, chosenCost, chosenReqs, chosenDrop5h, nowMs)
		if liveChanged {
			r.broadcastSnapshot()
		}
		return false, "cooldown"
	}
	if len(r.agUsage.smart.anchor.HourlyTriggers) >= cfg.MaxHourlyRefreshes {
		r.agUsage.smart.anchor.LastSkipReason = "hourly_cap"
		r.agUsage.smart.mu.Unlock()
		r.liveQuota.logDecision(strat.LocalCalcDebugLog, "skip", PlatformAntigravity, acc.ID, activeEmail, "hourly_cap:"+triggerReason, chosenCost, chosenReqs, chosenDrop5h, nowMs)
		if liveChanged {
			r.broadcastSnapshot()
		}
		return false, "hourly_cap"
	}
	r.agUsage.smart.mu.Unlock()

	// 安全门禁 2：尊重 riskGuard 账号与平台级 429/风控退避
	if allowed, reason := r.riskGuard.canForegroundRefreshAccount(PlatformAntigravity, acc.ID, nowTime); !allowed && reason != "foreground_cooldown" {
		r.recordSmartSkip(acc.ID, activeEmail, nowMs, "risk_guard:"+reason)
		r.liveQuota.logDecision(strat.LocalCalcDebugLog, "skip", PlatformAntigravity, acc.ID, activeEmail, "risk_guard:"+reason, chosenCost, chosenReqs, chosenDrop5h, nowMs)
		if liveChanged {
			r.broadcastSnapshot()
		}
		return false, "risk_guard:" + reason
	}

	// 安全门禁 3：触发前插入 2~5s 随机错峰抖动（单测隔离模式自动跳过）
	if !r.sleepWithJitter(ctx, 2000, 5000) {
		return false, "cancelled"
	}

	// 记录本次触发并复用单飞去重 + 官方 agy CLI 非手动模式（绝不静默回退裸 HTTP）
	r.agUsage.smart.mu.Lock()
	r.agUsage.smart.anchor.LastTriggerAtMs = nowMs
	r.agUsage.smart.anchor.LastTriggerReason = triggerReason
	r.agUsage.smart.anchor.LastSkipReason = ""
	r.agUsage.smart.anchor.HourlyTriggers = append(r.agUsage.smart.anchor.HourlyTriggers, nowMs)
	if resetDueKey != "" {
		r.agUsage.smart.anchor.ResetTriggeredAt[resetDueKey] = nowMs
	}
	r.agUsage.smart.mu.Unlock()
	r.liveQuota.logDecision(strat.LocalCalcDebugLog, "trigger", PlatformAntigravity, acc.ID, activeEmail, triggerReason, chosenCost, chosenReqs, chosenDrop5h, nowMs)

	prevQuota := acc.Quota
	err := r.refreshFlight.Do(ctx, PlatformAntigravity+":"+acc.ID, func() error {
		return r.refreshAntigravityAccountWithMode(ctx, acc.ID, true, false)
	})
	if err != nil {
		r.recordSmartSkip(acc.ID, activeEmail, nowMs, "refresh_error")
		return false, "refresh_error"
	}

	if updatedAcc, ok := r.findAntigravityAccount(acc.ID); ok {
		r.agUsage.smart.OnQuotaRefreshed(acc.ID, activeEmail, prevQuota, updatedAcc.Quota, nowMs, true)
	}
	r.evaluateAutoGuard(ctx, PlatformAntigravity)
	r.broadcastSnapshot()
	r.broadcastUsageUpdated()
	return true, triggerReason
}

func (r *Runtime) recordSmartSkip(accountID, email string, nowMs int64, reason string) {
	if r.agUsage == nil {
		return
	}
	r.agUsage.smart.mu.Lock()
	r.agUsage.smart.anchor.AccountID = accountID
	r.agUsage.smart.anchor.Email = email
	r.agUsage.smart.anchor.LastCheckAtMs = nowMs
	r.agUsage.smart.anchor.LastSkipReason = reason
	r.agUsage.smart.mu.Unlock()
}

func (r *Runtime) onAntigravityQuotaApplied(acc storedAntigravityAccount, prevQuota *AntigravityQuota, prevAnchorAtMs int64) {
	if r.agUsage == nil || acc.Quota == nil || len(acc.Quota.Buckets) == 0 || acc.Quota.Stale {
		return
	}
	nowMs := time.Now().UnixMilli()
	cfg, _, _, _ := r.resolveCurrentAGUsageConfig()
	events, rates, _ := r.scanAttributedAGEvents(false, cfg.PricingMode)
	strat := r.currentRefreshStrategy()
	suppress := r.liveQuota.ReconcileAG(acc, prevQuota, prevAnchorAtMs, events, rates, cfg.PricingMode, r.agUsage.tracker, nowMs, strat)
	r.agUsage.tracker.ObserveWithGuard(acc, events, rates, cfg.PricingMode, nowMs, suppress)
	r.agUsage.smart.OnQuotaRefreshed(acc.ID, acc.Email, prevQuota, acc.Quota, nowMs, false)
	if r.isLiveQuotaProjectionEnabled() && strat.LocalProjectAntigravity {
		r.recomputeAGLiveProjections([]storedAntigravityAccount{acc}, events, rates, cfg.PricingMode, nowMs)
	}
}
