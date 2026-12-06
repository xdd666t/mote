package aihub

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// lockForPlatformSwitch 返回平台级全局切号互斥锁（固定加锁序：先平台切号锁，再单账号锁）。
func (r *Runtime) lockForPlatformSwitch(platformID string) *sync.Mutex {
	return r.locks.ForPlatformSwitch(platformID)
}

// ImportLocal 统一分派一键从本机客户端导入登录态。
func (r *Runtime) ImportLocal(ctx context.Context, platformID string) (HubSnapshot, error) {
	return r.ImportLocalWithTarget(ctx, platformID, "")
}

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

// ImportTokens 统一分派从粘贴的 Token / JSON 批量导入账号（小批量同步刷新，大批量走后台并发队列）。
func (r *Runtime) ImportTokens(ctx context.Context, platformID, raw string) (HubSnapshot, int, error) {
	prev, err := r.PreviewImport(nil, raw, platformID, "")
	if err != nil {
		return r.Snapshot(), 0, err
	}
	syncRefresh := prev.TotalAccounts <= 3
	res, err := r.CommitImport(ctx, ImportCommitInput{
		PreviewID:    prev.PreviewID,
		ImportGroups: true,
		RefreshAfter: !syncRefresh,
	})
	if err != nil {
		return r.Snapshot(), 0, err
	}
	if syncRefresh {
		snap, _ := r.RefreshAll(ctx, platformID, true)
		return snap, res.ImportedCount + res.UpdatedCount, nil
	}
	return res.Snapshot, res.ImportedCount + res.UpdatedCount, nil
}

// SwitchAccount 统一分派一键切换指定平台本机客户端账号（带切前快照、三端同步与可选重启）。
func (r *Runtime) SwitchAccount(ctx context.Context, platformID, accountID string, restartOverride *bool) (SwitchAccountResult, error) {
	return r.SwitchAccountWithOptions(ctx, SwitchAccountOptions{
		Platform:      platformID,
		AccountID:     accountID,
		RestartClient: restartOverride,
	})
}

// SwitchAccountWithOptions 支持按目标端（Desktop / IDE / CLI / Specified）与实例执行安全切号。
func (r *Runtime) SwitchAccountWithOptions(ctx context.Context, opts SwitchAccountOptions) (SwitchAccountResult, error) {
	r.repo.RLock()
	restart := r.repo.StateLocked().Settings.RestartOnSwitch
	r.repo.RUnlock()
	if opts.RestartClient != nil {
		restart = *opts.RestartClient
	}

	var res SwitchAccountResult
	var err error
	switch strings.ToLower(strings.TrimSpace(opts.Platform)) {
	case PlatformCodex:
		res, err = r.switchCodexAccount(ctx, opts, restart)
	case PlatformAntigravity:
		res, err = r.switchAntigravityAccount(ctx, opts, restart)
	case PlatformWorkBuddy:
		res, err = r.switchWorkBuddyAccount(ctx, opts, restart)
	case PlatformTrae, PlatformQoder, PlatformKiro, PlatformCursor:
		res, err = r.switchNewPlatformWithOptions(ctx, opts, restart)
	default:
		return SwitchAccountResult{}, fmt.Errorf("不支持的平台: %s", opts.Platform)
	}
	r.invalidateReconcileCache()
	snap := r.Snapshot()
	res.Snapshot = snap
	r.broadcastSnapshotWith(snap)
	return res, err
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
	r.repo.RLock()
	if hist := r.repo.StateLocked().SwitchHistory; len(hist) > 0 {
		h := hist[0]
		if h.Platform == plat && h.AccountID == opts.AccountID {
			snapID = h.SnapshotID
			if h.WrittenTarget != "" {
				written = h.WrittenTarget
			}
		}
	}
	r.repo.RUnlock()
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
