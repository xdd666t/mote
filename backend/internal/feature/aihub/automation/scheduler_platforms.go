package automation

import (
	"context"
	"strings"
	"time"
	"mote/backend/internal/feature/aihub/model"
)

func (c *Coordinator) appendNewPlatformRefreshTargetsLocked(scope string, targets []model.RefreshTarget, bgOnly bool) []model.RefreshTarget {
	strat := c.repo.StateLocked().Settings.QuotaRefreshStrategy
	if (scope == "all" || scope == model.PlatformTrae) && (!bgOnly || model.IsPlatformAutoRefreshEnabled(strat, model.PlatformTrae)) {
		for _, a := range c.repo.StateLocked().TraeAccounts {
			if bgOnly && a.RequiresReauth {
				continue
			}
			targets = append(targets, model.RefreshTarget{model.PlatformTrae, a.ID, model.NonEmptyOr(a.Nickname, model.NonEmptyOr(a.Email, a.UserID))})
		}
	}
	if (scope == "all" || scope == model.PlatformQoder) && (!bgOnly || model.IsPlatformAutoRefreshEnabled(strat, model.PlatformQoder)) {
		for _, a := range c.repo.StateLocked().QoderAccounts {
			if bgOnly && a.RequiresReauth {
				continue
			}
			targets = append(targets, model.RefreshTarget{model.PlatformQoder, a.ID, model.NonEmptyOr(a.DisplayName, model.NonEmptyOr(a.Email, a.UserID))})
		}
	}
	if (scope == "all" || scope == model.PlatformKiro) && (!bgOnly || model.IsPlatformAutoRefreshEnabled(strat, model.PlatformKiro)) {
		for _, a := range c.repo.StateLocked().KiroAccounts {
			// 封禁账号在批量与后台巡检中均跳过，避免无意义重试
			if isKiroStatusBanned(a.Status, a.StatusReason) {
				continue
			}
			if bgOnly && a.RequiresReauth {
				continue
			}
			targets = append(targets, model.RefreshTarget{model.PlatformKiro, a.ID, model.NonEmptyOr(a.Email, a.UserID)})
		}
	}
	if (scope == "all" || scope == model.PlatformCursor) && (!bgOnly || model.IsPlatformAutoRefreshEnabled(strat, model.PlatformCursor)) {
		for _, a := range c.repo.StateLocked().CursorAccounts {
			if bgOnly && a.RequiresReauth {
				continue
			}
			targets = append(targets, model.RefreshTarget{model.PlatformCursor, a.ID, model.NonEmptyOr(a.Email, a.Name)})
		}
	}
	return targets
}

func (c *Coordinator) batchNewPlatformTargetsLocked(plat string, idSet map[string]struct{}) ([]model.RefreshTarget, bool) {
	var targets []model.RefreshTarget
	switch plat {
	case model.PlatformTrae:
		for _, a := range c.repo.StateLocked().TraeAccounts {
			if _, ok := idSet[a.ID]; ok {
				targets = append(targets, model.RefreshTarget{model.PlatformTrae, a.ID, model.NonEmptyOr(a.Nickname, model.NonEmptyOr(a.Email, a.UserID))})
			}
		}
		return targets, true
	case model.PlatformQoder:
		for _, a := range c.repo.StateLocked().QoderAccounts {
			if _, ok := idSet[a.ID]; ok {
				targets = append(targets, model.RefreshTarget{model.PlatformQoder, a.ID, model.NonEmptyOr(a.DisplayName, model.NonEmptyOr(a.Email, a.UserID))})
			}
		}
		return targets, true
	case model.PlatformKiro:
		for _, a := range c.repo.StateLocked().KiroAccounts {
			if _, ok := idSet[a.ID]; ok && !isKiroStatusBanned(a.Status, a.StatusReason) {
				targets = append(targets, model.RefreshTarget{model.PlatformKiro, a.ID, model.NonEmptyOr(a.Email, a.UserID)})
			}
		}
		return targets, true
	case model.PlatformCursor:
		for _, a := range c.repo.StateLocked().CursorAccounts {
			if _, ok := idSet[a.ID]; ok {
				targets = append(targets, model.RefreshTarget{model.PlatformCursor, a.ID, model.NonEmptyOr(a.Email, a.Name)})
			}
		}
		return targets, true
	}
	return nil, false
}

func (c *Coordinator) refreshNewPlatformTarget(ctx context.Context, plat, accountID string) (error, bool) {
	switch plat {
	case model.PlatformTrae:
		return c.env.RefreshFlight.Do(ctx, plat+":"+accountID, func() error { return c.host.RefreshTraeAccount(ctx, accountID) }), true
	case model.PlatformQoder:
		return c.env.RefreshFlight.Do(ctx, plat+":"+accountID, func() error { return c.host.RefreshQoderAccount(ctx, accountID) }), true
	case model.PlatformKiro:
		return c.env.RefreshFlight.Do(ctx, plat+":"+accountID, func() error { return c.host.RefreshKiroAccount(ctx, accountID) }), true
	case model.PlatformCursor:
		return c.env.RefreshFlight.Do(ctx, plat+":"+accountID, func() error { return c.host.RefreshCursorAccount(ctx, accountID) }), true
	default:
		return nil, false
	}
}

func (c *Coordinator) refreshActiveNewPlatforms(ctx context.Context, scope string, active map[string]string, now time.Time, foreground bool) int {
	strat := c.currentRefreshStrategy()
	refreshed := 0
	checkAndRun := func(plat, id string, skip bool, fn func() error) {
		if id == "" || skip || !model.IsPlatformAutoRefreshEnabled(strat, plat) {
			return
		}
		if scope != "all" && scope != plat {
			return
		}
		var allowed bool
		if foreground {
			allowed, _ = c.env.RiskGuard.CanForegroundRefreshAccount(plat, id, now)
		} else {
			allowed, _ = c.env.RiskGuard.CanAutoRefreshAccount(plat, id, now)
		}
		if !allowed {
			return
		}
		if foreground {
			c.env.RiskGuard.MarkForegroundRefreshAttempt(plat, id, now)
		} else {
			c.env.RiskGuard.MarkAutoRefreshAttempt(plat, id, now)
		}
		if err := c.env.RefreshFlight.Do(ctx, plat+":"+id, fn); err == nil {
			refreshed++
			c.evaluateAutoGuard(ctx, plat)
		}
	}
	if id := strings.TrimSpace(active[model.PlatformTrae]); id != "" {
		if acc, ok := c.repo.FindTraeAccount(id); ok {
			checkAndRun(model.PlatformTrae, id, acc.RequiresReauth, func() error { return c.host.RefreshTraeAccount(ctx, id) })
		}
	}
	if id := strings.TrimSpace(active[model.PlatformQoder]); id != "" {
		if acc, ok := c.repo.FindQoderAccount(id); ok {
			checkAndRun(model.PlatformQoder, id, acc.RequiresReauth, func() error { return c.host.RefreshQoderAccount(ctx, id) })
		}
	}
	if id := strings.TrimSpace(active[model.PlatformKiro]); id != "" {
		if acc, ok := c.repo.FindKiroAccount(id); ok {
			checkAndRun(model.PlatformKiro, id, acc.RequiresReauth || isKiroStatusBanned(acc.Status, acc.StatusReason), func() error { return c.host.RefreshKiroAccount(ctx, id) })
		}
	}
	if id := strings.TrimSpace(active[model.PlatformCursor]); id != "" {
		if acc, ok := c.repo.FindCursorAccount(id); ok {
			checkAndRun(model.PlatformCursor, id, acc.RequiresReauth, func() error { return c.host.RefreshCursorAccount(ctx, id) })
		}
	}
	return refreshed
}
