package automation

import (
	"context"
	"fmt"
	"strings"
	"time"

	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/usage"
)

const (
	resetDueGraceMs        = 20_000
	liveVerifyCooldownMs   = 90_000
)

// LiveQuotaLogPath 返回实时配额推算调试日志 JSONL 文件路径。
func (c *Coordinator) LiveQuotaLogPath() string {
	if c == nil {
		return ""
	}
	if c.liveLog != nil && c.liveLog.LogPath() != "" {
		return c.liveLog.LogPath()
	}
	if c.env == nil {
		return ""
	}
	return usage.ResolveLiveQuotaLogPath(c.env.AppPaths)
}

func (c *Coordinator) isPlatformLiveProjectionEnabled(ctx context.Context, platformID string) bool {
	strat := c.currentRefreshStrategy(ctx)
	if strat.Mode == "manual_only" {
		return false
	}
	return spi.IsPlatformLiveProjectionEnabled(strat, platformID)
}

func (c *Coordinator) isResetAlreadyTriggered(key string, resetAtMs int64) bool {
	c.liveMu.Lock()
	defer c.liveMu.Unlock()
	last, ok := c.resetTriggered[key]
	return ok && last == resetAtMs
}

func (c *Coordinator) markResetTriggered(key string, resetAtMs int64) {
	c.liveMu.Lock()
	c.resetTriggered[key] = resetAtMs
	c.liveMu.Unlock()
}

func (c *Coordinator) canTriggerLiveVerify(key string, nowMs int64) bool {
	c.liveMu.Lock()
	defer c.liveMu.Unlock()
	last, ok := c.preGuardLast[key]
	return !ok || nowMs-last >= liveVerifyCooldownMs
}

func (c *Coordinator) markLiveVerify(key string, nowMs int64) {
	c.liveMu.Lock()
	c.preGuardLast[key] = nowMs
	c.liveMu.Unlock()
}

func (c *Coordinator) tickLiveQuotaPlugins(ctx context.Context) {
	nowMs := time.Now().UnixMilli()
	nowTime := time.UnixMilli(nowMs)
	strat := c.currentRefreshStrategy(ctx)

	for _, plug := range c.host.AllPlugins() {
		lq, ok := plug.(spi.LiveQuotaCapable)
		if !ok {
			continue
		}
		plat := plug.Descriptor().ID
		liveEnabled := c.isPlatformLiveProjectionEnabled(ctx, plat)
		accs, err := c.repo.ListAccounts(ctx, plat)
		if err != nil || len(accs) == 0 {
			continue
		}
		activeID := c.repo.GetActiveAccountID(ctx, plat)
		var activeAcc *spi.StoredAccount
		platChanged := false

		for i := range accs {
			a := accs[i]
			if liveEnabled {
				if updatedQuota, changed := lq.ProjectLiveQuota(ctx, a, nowMs); changed && len(updatedQuota) > 0 {
					if saved, mErr := c.repo.ApplyAccountMutation(ctx, plat, a.ID, spi.AccountMutation{Quota: updatedQuota}); mErr == nil {
						a = saved
					} else {
						a.Quota = updatedQuota
					}
					platChanged = true
				}
			} else if vc, okV := plug.(spi.LiveQuotaVerifyCapable); okV {
				if cleared, changed := vc.ClearLiveQuota(ctx, a); changed && len(cleared) > 0 {
					if saved, mErr := c.repo.ApplyAccountMutation(ctx, plat, a.ID, spi.AccountMutation{Quota: cleared}); mErr == nil {
						a = saved
					} else {
						a.Quota = cleared
					}
					platChanged = true
				}
			}
			if a.ID == activeID {
				cp := a
				activeAcc = &cp
			}
		}

		if platChanged {
			c.host.NotifyPlatformChanged(plat)
			if ub, okU := c.host.(interface{ BroadcastUsageUpdated(string) }); okU {
				ub.BroadcastUsageUpdated(plat)
			}
		}

		if activeAcc == nil || activeAcc.RequiresReauth || activeAcc.Status == "banned" || activeAcc.Status == "disabled" {
			continue
		}
		if proj := plug.ProjectAccount(*activeAcc, nowMs); !proj.CanRefresh {
			continue
		}

		shouldRefresh := false
		triggerReason := ""
		needsVerifyCooldown := false
		resetDueKey := ""
		resetDueAt := int64(0)

		if strat.Mode != "local_first" {
			if okSmart, reason := lq.EvaluateSmartRefresh(ctx, *activeAcc, nowMs); okSmart {
				shouldRefresh = true
				triggerReason = spi.NonEmptyOr(reason, "smart_refresh")
			}
		}
		if !shouldRefresh && strat.ResetDueAutoVerify {
			if vc, okV := plug.(spi.LiveQuotaVerifyCapable); okV {
				if winKey, rAt, due := vc.FindResetDueWindow(ctx, *activeAcc, nowMs, resetDueGraceMs); due && rAt > 0 {
					rk := plat + ":" + activeAcc.ID + ":" + winKey
					if !c.isResetAlreadyTriggered(rk, rAt) {
						shouldRefresh = true
						needsVerifyCooldown = true
						resetDueKey = rk
						resetDueAt = rAt
						triggerReason = fmt.Sprintf("%s 重置窗口到期核验", winKey)
					}
				}
			}
		}
		if !shouldRefresh && liveEnabled && strat.LowQuotaPreGuardVerify {
			if vc, okV := plug.(spi.LiveQuotaVerifyCapable); okV {
				if reason, needed := vc.NeedsLowQuotaPreGuardVerify(ctx, *activeAcc, nowMs); needed {
					shouldRefresh = true
					needsVerifyCooldown = true
					triggerReason = spi.NonEmptyOr(reason, "low_quota_preguard")
				}
			}
		}
		if !shouldRefresh {
			continue
		}

		acctLabel := spi.NonEmptyOr(activeAcc.Identity, activeAcc.DisplayName)
		if !c.isPlatformAutoRefreshEnabled(ctx, plat) {
			c.liveLog.LogDecision(strat.LocalCalcDebugLog, "skip", plat, activeAcc.ID, acctLabel, "platform_disabled:"+triggerReason, 0, 0, 0, nowMs)
			continue
		}
		if spi.IsTimeInQuietHours(strat, nowTime) {
			c.liveLog.LogDecision(strat.LocalCalcDebugLog, "skip", plat, activeAcc.ID, acctLabel, "quiet_hours:"+triggerReason, 0, 0, 0, nowMs)
			continue
		}
		verifyKey := plat + ":" + activeAcc.ID
		if needsVerifyCooldown && !c.canTriggerLiveVerify(verifyKey, nowMs) {
			c.liveLog.LogDecision(strat.LocalCalcDebugLog, "skip", plat, activeAcc.ID, acctLabel, "verify_cooldown:"+triggerReason, 0, 0, 0, nowMs)
			continue
		}
		if c.env != nil && c.env.RiskGuard != nil {
			if rgOK, rgReason := c.env.RiskGuard.CanForegroundRefreshAccount(plat, activeAcc.ID, nowTime); !rgOK && rgReason != "foreground_cooldown" {
				c.liveLog.LogDecision(strat.LocalCalcDebugLog, "skip", plat, activeAcc.ID, acctLabel, "risk_guard_"+rgReason+":"+triggerReason, 0, 0, 0, nowMs)
				continue
			}
		}

		if resetDueKey != "" {
			c.markResetTriggered(resetDueKey, resetDueAt)
		}
		if needsVerifyCooldown {
			c.markLiveVerify(verifyKey, nowMs)
		}
		c.liveLog.LogDecision(strat.LocalCalcDebugLog, "trigger", plat, activeAcc.ID, acctLabel, triggerReason, 0, 0, 0, nowMs)

		if refErr := c.host.RefreshAccount(ctx, plat, activeAcc.ID, false); refErr == nil {
			c.EvaluateAutoGuard(ctx, plat)
		}
	}
}

// RecomputeLiveQuota 同步重算全平台本地实时配额推算（纯本地零网络；关闭推算时回退为远端权威锚点）。
func (c *Coordinator) RecomputeLiveQuota(ctx context.Context) []string {
	if c == nil || c.host == nil || c.repo == nil {
		return nil
	}
	nowMs := time.Now().UnixMilli()
	strat := c.currentRefreshStrategy(ctx)
	var changedPlatforms []string

	for _, plug := range c.host.AllPlugins() {
		lq, ok := plug.(spi.LiveQuotaCapable)
		if !ok {
			continue
		}
		plat := plug.Descriptor().ID
		liveEnabled := c.isPlatformLiveProjectionEnabled(ctx, plat)
		accs, err := c.repo.ListAccounts(ctx, plat)
		if err != nil || len(accs) == 0 {
			continue
		}
		platChanged := false
		for _, a := range accs {
			if liveEnabled {
				if updatedQuota, changed := lq.ProjectLiveQuota(ctx, a, nowMs); changed && len(updatedQuota) > 0 {
					_, _ = c.repo.ApplyAccountMutation(ctx, plat, a.ID, spi.AccountMutation{Quota: updatedQuota})
					platChanged = true
				}
			} else if vc, okV := plug.(spi.LiveQuotaVerifyCapable); okV {
				if cleared, changed := vc.ClearLiveQuota(ctx, a); changed && len(cleared) > 0 {
					_, _ = c.repo.ApplyAccountMutation(ctx, plat, a.ID, spi.AccountMutation{Quota: cleared})
					platChanged = true
				}
			}
		}
		if platChanged {
			c.host.NotifyPlatformChanged(plat)
			if ub, okU := c.host.(interface{ BroadcastUsageUpdated(string) }); okU {
				ub.BroadcastUsageUpdated(plat)
			}
			changedPlatforms = append(changedPlatforms, plat)
			c.liveLog.LogDecision(strat.LocalCalcDebugLog, "recompute", plat, "", "", "manual_recompute", 0, 0, 0, nowMs)
		}
	}
	return changedPlatforms
}

// RefreshActiveOnForeground 在应用回到前台或切换工作台时，受策略、静默时段与 60s 冷却保护刷新当前激活账号远端配额。
func (c *Coordinator) RefreshActiveOnForeground(ctx context.Context, scope string) int {
	if c == nil || c.host == nil || c.repo == nil {
		return 0
	}
	strat := c.currentRefreshStrategy(ctx)
	if strat.Mode == "manual_only" || !strat.ForegroundRefreshEnabled {
		return 0
	}
	now := time.Now()
	if spi.IsTimeInQuietHours(strat, now) {
		return 0
	}
	sc := strings.ToLower(strings.TrimSpace(scope))
	nowMs := now.UnixMilli()
	refreshed := 0

	for _, plug := range c.host.AllPlugins() {
		plat := plug.Descriptor().ID
		if sc != "" && sc != "all" && sc != plat {
			continue
		}
		if !c.isPlatformAutoRefreshEnabled(ctx, plat) {
			continue
		}
		activeID := c.repo.GetActiveAccountID(ctx, plat)
		if activeID == "" {
			continue
		}
		acc, found, err := c.repo.GetAccount(ctx, plat, activeID)
		if err != nil || !found {
			continue
		}
		if acc.RequiresReauth || acc.Status == "banned" || acc.Status == "disabled" {
			continue
		}
		if !plug.ProjectAccount(acc, nowMs).CanRefresh {
			continue
		}
		if c.env != nil && c.env.RiskGuard != nil {
			if ok, _ := c.env.RiskGuard.CanForegroundRefreshAccount(plat, activeID, now); !ok {
				continue
			}
			c.env.RiskGuard.MarkForegroundRefreshAttempt(plat, activeID, now)
		}
		if refErr := c.host.RefreshAccount(ctx, plat, activeID, false); refErr == nil {
			refreshed++
			c.EvaluateAutoGuard(ctx, plat)
		}
	}
	return refreshed
}
