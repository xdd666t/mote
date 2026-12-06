package automation

import (
	"context"
	"strings"
	"time"

	"mote/backend/internal/feature/aihub/model"
)

// RefreshActiveOnForeground 在桌面窗口从后台切换回前台可见时，安全刷新当前生效账号（严格走 60s 冷却 + riskGuard 退避 + 单飞去重 + 非侵入模式）。
func (c *Coordinator) RefreshActiveOnForeground(ctx context.Context, scope string) (model.HubSnapshot, int) {
	strat := c.currentRefreshStrategy()
	if !strat.ForegroundRefreshEnabled {
		return c.host.Snapshot(), 0
	}
	normScope := strings.ToLower(strings.TrimSpace(scope))
	if normScope == "" {
		normScope = "all"
	}
	snap := c.host.Snapshot()
	active := snap.ActiveAccountIDs
	if len(active) == 0 {
		return snap, 0
	}
	now := time.Now()
	refreshed := 0

	if model.IsPlatformAutoRefreshEnabled(strat, model.PlatformCodex) && (normScope == "all" || normScope == model.PlatformCodex) && strings.TrimSpace(active[model.PlatformCodex]) != "" {
		cid := strings.TrimSpace(active[model.PlatformCodex])
		if acc, ok := c.repo.FindCodexAccount(cid); ok && !shouldSkipCodexBackgroundRefresh(acc) {
			if allowed, _ := c.env.RiskGuard.CanForegroundRefreshAccount(model.PlatformCodex, cid, now); allowed {
				c.env.RiskGuard.MarkForegroundRefreshAttempt(model.PlatformCodex, cid, now)
				if err := c.env.RefreshFlight.Do(ctx, model.PlatformCodex+":"+cid, func() error {
					return c.host.RefreshCodexAccountWithMode(ctx, cid, false)
				}); err == nil {
					refreshed++
					c.evaluateAutoGuard(ctx, model.PlatformCodex)
				}
			}
		}
	}
	if model.IsPlatformAutoRefreshEnabled(strat, model.PlatformAntigravity) && (normScope == "all" || normScope == model.PlatformAntigravity) && strings.TrimSpace(active[model.PlatformAntigravity]) != "" {
		aid := strings.TrimSpace(active[model.PlatformAntigravity])
		if acc, ok := c.repo.FindAntigravityAccount(aid); ok && !shouldSkipAntigravityBackgroundRefresh(acc) {
			if allowed, _ := c.env.RiskGuard.CanForegroundRefreshAccount(model.PlatformAntigravity, aid, now); allowed {
				c.env.RiskGuard.MarkForegroundRefreshAttempt(model.PlatformAntigravity, aid, now)
				if err := c.env.RefreshFlight.Do(ctx, model.PlatformAntigravity+":"+aid, func() error {
					return c.host.RefreshAntigravityAccountWithMode(ctx, aid, false, false)
				}); err == nil {
					refreshed++
					c.evaluateAutoGuard(ctx, model.PlatformAntigravity)
				}
			}
		}
	}
	if model.IsPlatformAutoRefreshEnabled(strat, model.PlatformWorkBuddy) && (normScope == "all" || normScope == model.PlatformWorkBuddy) && strings.TrimSpace(active[model.PlatformWorkBuddy]) != "" {
		wid := strings.TrimSpace(active[model.PlatformWorkBuddy])
		if acc, ok := c.repo.FindWorkBuddyAccount(wid); ok && !shouldSkipWorkBuddyBackgroundRefresh(acc) {
			if allowed, _ := c.env.RiskGuard.CanForegroundRefreshAccount(model.PlatformWorkBuddy, wid, now); allowed {
				c.env.RiskGuard.MarkForegroundRefreshAttempt(model.PlatformWorkBuddy, wid, now)
				if err := c.env.RefreshFlight.Do(ctx, model.PlatformWorkBuddy+":"+wid, func() error {
					return c.host.RefreshWorkBuddyAccount(ctx, wid)
				}); err == nil {
					refreshed++
					c.evaluateAutoGuard(ctx, model.PlatformWorkBuddy)
				}
			}
		}
	}
	refreshed += c.refreshActiveNewPlatforms(ctx, normScope, active, now, true)

	nextSnap := c.host.Snapshot()
	if refreshed > 0 {
		c.host.BroadcastSnapshotWith(nextSnap)
	}
	return nextSnap, refreshed
}
