package aihub

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// ImportLocalWithTarget 支持按平台与可选子变体/渠道目标从本机客户端导入登录态。
func (r *Runtime) ImportLocalWithTarget(ctx context.Context, platformID, target string) (HubSnapshot, error) {
	var err error
	switch strings.ToLower(strings.TrimSpace(platformID)) {
	case PlatformCodex:
		err = r.importCodexFromLocal(ctx)
	case PlatformAntigravity:
		err = r.importAntigravityFromLocal(ctx)
	case PlatformWorkBuddy:
		err = r.importWorkBuddyFromLocal(ctx)
	case PlatformTrae:
		err = r.importTraeFromLocal(ctx, target)
	case PlatformQoder:
		err = r.importQoderFromLocal(ctx, target)
	case PlatformKiro:
		err = r.importKiroFromLocal(ctx)
	case PlatformCursor:
		err = r.importCursorFromLocal(ctx)
	default:
		return r.Snapshot(), fmt.Errorf("不支持的平台: %s", platformID)
	}
	r.invalidateReconcileCache()
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, err
}

func (r *Runtime) appendNewPlatformRefreshTargetsLocked(scope string, targets []refreshTarget, bgOnly bool) []refreshTarget {
	strat := r.state.Settings.QuotaRefreshStrategy
	if (scope == "all" || scope == PlatformTrae) && (!bgOnly || isPlatformAutoRefreshEnabled(strat, PlatformTrae)) {
		for _, a := range r.state.TraeAccounts {
			if bgOnly && a.RequiresReauth {
				continue
			}
			targets = append(targets, refreshTarget{PlatformTrae, a.ID, nonEmptyOr(a.Nickname, nonEmptyOr(a.Email, a.UserID))})
		}
	}
	if (scope == "all" || scope == PlatformQoder) && (!bgOnly || isPlatformAutoRefreshEnabled(strat, PlatformQoder)) {
		for _, a := range r.state.QoderAccounts {
			if bgOnly && a.RequiresReauth {
				continue
			}
			targets = append(targets, refreshTarget{PlatformQoder, a.ID, nonEmptyOr(a.DisplayName, nonEmptyOr(a.Email, a.UserID))})
		}
	}
	if (scope == "all" || scope == PlatformKiro) && (!bgOnly || isPlatformAutoRefreshEnabled(strat, PlatformKiro)) {
		for _, a := range r.state.KiroAccounts {
			// 封禁账号在批量与后台巡检中均跳过，避免无意义重试
			if isKiroStatusBanned(a.Status, a.StatusReason) {
				continue
			}
			if bgOnly && a.RequiresReauth {
				continue
			}
			targets = append(targets, refreshTarget{PlatformKiro, a.ID, nonEmptyOr(a.Email, a.UserID)})
		}
	}
	if (scope == "all" || scope == PlatformCursor) && (!bgOnly || isPlatformAutoRefreshEnabled(strat, PlatformCursor)) {
		for _, a := range r.state.CursorAccounts {
			if bgOnly && a.RequiresReauth {
				continue
			}
			targets = append(targets, refreshTarget{PlatformCursor, a.ID, nonEmptyOr(a.Email, a.Name)})
		}
	}
	return targets
}

func (r *Runtime) batchNewPlatformTargetsLocked(plat string, idSet map[string]struct{}) ([]refreshTarget, bool) {
	var targets []refreshTarget
	switch plat {
	case PlatformTrae:
		for _, a := range r.state.TraeAccounts {
			if _, ok := idSet[a.ID]; ok {
				targets = append(targets, refreshTarget{PlatformTrae, a.ID, nonEmptyOr(a.Nickname, nonEmptyOr(a.Email, a.UserID))})
			}
		}
		return targets, true
	case PlatformQoder:
		for _, a := range r.state.QoderAccounts {
			if _, ok := idSet[a.ID]; ok {
				targets = append(targets, refreshTarget{PlatformQoder, a.ID, nonEmptyOr(a.DisplayName, nonEmptyOr(a.Email, a.UserID))})
			}
		}
		return targets, true
	case PlatformKiro:
		for _, a := range r.state.KiroAccounts {
			if _, ok := idSet[a.ID]; ok && !isKiroStatusBanned(a.Status, a.StatusReason) {
				targets = append(targets, refreshTarget{PlatformKiro, a.ID, nonEmptyOr(a.Email, a.UserID)})
			}
		}
		return targets, true
	case PlatformCursor:
		for _, a := range r.state.CursorAccounts {
			if _, ok := idSet[a.ID]; ok {
				targets = append(targets, refreshTarget{PlatformCursor, a.ID, nonEmptyOr(a.Email, a.Name)})
			}
		}
		return targets, true
	}
	return nil, false
}

func (r *Runtime) refreshNewPlatformTarget(ctx context.Context, plat, accountID string) (error, bool) {
	switch plat {
	case PlatformTrae:
		return r.refreshFlight.Do(ctx, plat+":"+accountID, func() error { return r.refreshTraeAccount(ctx, accountID) }), true
	case PlatformQoder:
		return r.refreshFlight.Do(ctx, plat+":"+accountID, func() error { return r.refreshQoderAccount(ctx, accountID) }), true
	case PlatformKiro:
		return r.refreshFlight.Do(ctx, plat+":"+accountID, func() error { return r.refreshKiroAccount(ctx, accountID) }), true
	case PlatformCursor:
		return r.refreshFlight.Do(ctx, plat+":"+accountID, func() error { return r.refreshCursorAccount(ctx, accountID) }), true
	default:
		return nil, false
	}
}

func (r *Runtime) refreshActiveNewPlatforms(ctx context.Context, scope string, active map[string]string, now time.Time, foreground bool) int {
	strat := r.currentRefreshStrategy()
	refreshed := 0
	checkAndRun := func(plat, id string, skip bool, fn func() error) {
		if id == "" || skip || !isPlatformAutoRefreshEnabled(strat, plat) {
			return
		}
		if scope != "all" && scope != plat {
			return
		}
		var allowed bool
		if foreground {
			allowed, _ = r.riskGuard.canForegroundRefreshAccount(plat, id, now)
		} else {
			allowed, _ = r.riskGuard.canAutoRefreshAccount(plat, id, now)
		}
		if !allowed {
			return
		}
		if foreground {
			r.riskGuard.markForegroundRefreshAttempt(plat, id, now)
		} else {
			r.riskGuard.markAutoRefreshAttempt(plat, id, now)
		}
		if err := r.refreshFlight.Do(ctx, plat+":"+id, fn); err == nil {
			refreshed++
			r.evaluateAutoGuard(ctx, plat)
		}
	}
	if id := strings.TrimSpace(active[PlatformTrae]); id != "" {
		if acc, ok := r.findTraeAccount(id); ok {
			checkAndRun(PlatformTrae, id, acc.RequiresReauth, func() error { return r.refreshTraeAccount(ctx, id) })
		}
	}
	if id := strings.TrimSpace(active[PlatformQoder]); id != "" {
		if acc, ok := r.findQoderAccount(id); ok {
			checkAndRun(PlatformQoder, id, acc.RequiresReauth, func() error { return r.refreshQoderAccount(ctx, id) })
		}
	}
	if id := strings.TrimSpace(active[PlatformKiro]); id != "" {
		if acc, ok := r.findKiroAccount(id); ok {
			checkAndRun(PlatformKiro, id, acc.RequiresReauth || isKiroStatusBanned(acc.Status, acc.StatusReason), func() error { return r.refreshKiroAccount(ctx, id) })
		}
	}
	if id := strings.TrimSpace(active[PlatformCursor]); id != "" {
		if acc, ok := r.findCursorAccount(id); ok {
			checkAndRun(PlatformCursor, id, acc.RequiresReauth, func() error { return r.refreshCursorAccount(ctx, id) })
		}
	}
	return refreshed
}

func (r *Runtime) switchNewPlatformWithOptions(ctx context.Context, opts SwitchAccountOptions, restart bool) (SwitchAccountResult, error) {
	plat := strings.ToLower(strings.TrimSpace(opts.Platform))
	swLock := r.lockForPlatformSwitch(plat)
	swLock.Lock()
	defer swLock.Unlock()

	var label, restartTarget string
	var err error
	switch plat {
	case PlatformTrae:
		if acc, ok := r.findTraeAccount(opts.AccountID); ok {
			label = nonEmptyOr(acc.Nickname, nonEmptyOr(acc.Email, acc.UserID))
			restartTarget = normalizeTraeVariant(acc.Variant)
		}
		if restart {
			_ = r.stopPlatformClient(ctx, nonEmptyOr(restartTarget, PlatformTrae))
		}
		err = r.switchTraeAccount(ctx, opts.AccountID)
	case PlatformQoder:
		if acc, ok := r.findQoderAccount(opts.AccountID); ok {
			label = nonEmptyOr(acc.DisplayName, nonEmptyOr(acc.Email, acc.UserID))
			restartTarget = normalizeQoderChannel(acc.Channel)
		}
		if restart {
			_ = r.stopPlatformClient(ctx, nonEmptyOr(restartTarget, PlatformQoder))
		}
		err = r.switchQoderAccount(ctx, opts.AccountID)
	case PlatformKiro:
		if acc, ok := r.findKiroAccount(opts.AccountID); ok {
			label = nonEmptyOr(acc.Email, acc.UserID)
		}
		if restart {
			_ = r.stopPlatformClient(ctx, PlatformKiro)
		}
		err = r.switchKiroAccount(ctx, opts.AccountID)
	case PlatformCursor:
		if acc, ok := r.findCursorAccount(opts.AccountID); ok {
			label = nonEmptyOr(acc.Email, acc.Name)
		}
		if restart {
			_ = r.stopPlatformClient(ctx, PlatformCursor)
		}
		err = r.switchCursorAccount(ctx, opts.AccountID)
	default:
		return SwitchAccountResult{}, fmt.Errorf("不支持的平台: %s", opts.Platform)
	}
	if err != nil {
		return SwitchAccountResult{Platform: plat, AccountID: opts.AccountID, AccountLabel: label}, err
	}
	snapID := ""
	written := nonEmptyOr(restartTarget, plat)
	r.mu.RLock()
	if len(r.state.SwitchHistory) > 0 {
		h := r.state.SwitchHistory[0]
		if h.Platform == plat && h.AccountID == opts.AccountID {
			snapID = h.SnapshotID
			if h.WrittenTarget != "" {
				written = h.WrittenTarget
			}
		}
	}
	r.mu.RUnlock()
	res := SwitchAccountResult{
		Platform:      plat,
		AccountID:     opts.AccountID,
		AccountLabel:  label,
		SnapshotID:    snapID,
		WrittenTarget: written,
	}
	if restart {
		if rErr := r.launchPlatformClient(ctx, nonEmptyOr(restartTarget, plat)); rErr != nil {
			res.RestartWarn = rErr.Error()
		} else {
			res.Restarted = true
		}
	}
	return res, nil
}
