package aihub

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	maxConcurrentRefresh     = 2
	maxConcurrentAutoRefresh = 1
)

type refreshTarget struct {
	platform string
	id       string
	label    string
}

func (r *Runtime) startScheduler() {
	r.bgWG.Add(1)
	go func() {
		defer r.bgWG.Done()
		for {
			r.mu.RLock()
			mins := r.state.Settings.AutoRefreshMinutes
			r.mu.RUnlock()

			if mins <= 0 {
				select {
				case <-r.bgCtx.Done():
					return
				case <-r.schedWake:
					continue
				}
			}

			timer := time.NewTimer(time.Duration(mins) * time.Minute)
			select {
			case <-r.bgCtx.Done():
				timer.Stop()
				return
			case <-r.schedWake:
				timer.Stop()
				continue
			case <-timer.C:
				ctx, cancel := context.WithTimeout(r.bgCtx, 4*time.Minute)
				r.refreshAllBackground(ctx)
				cancel()
			}
		}
	}()
}

func (r *Runtime) startActiveAccountScheduler() {
	r.bgWG.Add(1)
	go func() {
		defer r.bgWG.Done()
		for {
			r.mu.RLock()
			mins := r.state.Settings.ActiveRefreshMinutes
			r.mu.RUnlock()

			if mins <= 0 {
				select {
				case <-r.bgCtx.Done():
					return
				case <-r.activeSchedWake:
					continue
				}
			}

			timer := time.NewTimer(time.Duration(mins) * time.Minute)
			select {
			case <-r.bgCtx.Done():
				timer.Stop()
				return
			case <-r.activeSchedWake:
				timer.Stop()
				continue
			case <-timer.C:
				ctx, cancel := context.WithTimeout(r.bgCtx, 45*time.Second)
				r.refreshActiveAccountsOnly(ctx)
				cancel()
			}
		}
	}()
}

// refreshActiveAccountsOnly 低频刷新三平台当前激活的 1~3 个账号并评估低额预警/自动切号；自动跳过异常/冷却中账号。
func (r *Runtime) refreshActiveAccountsOnly(ctx context.Context) {
	snap := r.Snapshot()
	active := snap.ActiveAccountIDs
	if len(active) == 0 {
		return
	}
	now := time.Now()
	changed := false
	if cid := strings.TrimSpace(active[PlatformCodex]); cid != "" {
		if acc, ok := r.findCodexAccount(cid); ok && !shouldSkipCodexBackgroundRefresh(acc) {
			if allowed, _ := r.riskGuard.canAutoRefreshAccount(PlatformCodex, cid, now); allowed {
				r.riskGuard.markAutoRefreshAttempt(PlatformCodex, cid, now)
				if err := r.refreshFlight.Do(ctx, PlatformCodex+":"+cid, func() error {
					return r.refreshCodexAccountWithMode(ctx, cid, false)
				}); err == nil {
					changed = true
					r.evaluateAutoGuard(ctx, PlatformCodex)
				}
			}
		}
	}
	if aid := strings.TrimSpace(active[PlatformAntigravity]); aid != "" {
		if acc, ok := r.findAntigravityAccount(aid); ok && !shouldSkipAntigravityBackgroundRefresh(acc) {
			if allowed, _ := r.riskGuard.canAutoRefreshAccount(PlatformAntigravity, aid, now); allowed {
				r.riskGuard.markAutoRefreshAttempt(PlatformAntigravity, aid, now)
				if err := r.refreshFlight.Do(ctx, PlatformAntigravity+":"+aid, func() error {
					return r.refreshAntigravityAccountWithMode(ctx, aid, false, false)
				}); err == nil {
					changed = true
					r.evaluateAutoGuard(ctx, PlatformAntigravity)
				}
			}
		}
	}
	if wid := strings.TrimSpace(active[PlatformWorkBuddy]); wid != "" {
		if acc, ok := r.findWorkBuddyAccount(wid); ok && !shouldSkipWorkBuddyBackgroundRefresh(acc) {
			if allowed, _ := r.riskGuard.canAutoRefreshAccount(PlatformWorkBuddy, wid, now); allowed {
				r.riskGuard.markAutoRefreshAttempt(PlatformWorkBuddy, wid, now)
				if err := r.refreshFlight.Do(ctx, PlatformWorkBuddy+":"+wid, func() error {
					return r.refreshWorkBuddyAccount(ctx, wid)
				}); err == nil {
					changed = true
					r.evaluateAutoGuard(ctx, PlatformWorkBuddy)
				}
			}
		}
	}
	if r.refreshActiveNewPlatforms(ctx, "all", active, now, false) > 0 {
		changed = true
	}
	if changed {
		r.broadcastSnapshot()
	}
}

// refreshAllBackground 后台定时全量巡检：严格串行（并发=1）+ 账号间随机抖动 + 自动跳过禁用/风控/冷却中账号。
func (r *Runtime) refreshAllBackground(ctx context.Context) {
	r.mu.RLock()
	planFilter := make(map[string]struct{}, len(r.state.Settings.CodexRefreshPlanFilter))
	for _, p := range r.state.Settings.CodexRefreshPlanFilter {
		if trimmed := strings.ToUpper(strings.TrimSpace(p)); trimmed != "" {
			planFilter[trimmed] = struct{}{}
		}
	}
	var targets []refreshTarget
	for _, a := range r.state.CodexAccounts {
		if shouldSkipCodexBackgroundRefresh(a) {
			continue
		}
		if len(planFilter) > 0 {
			pt := strings.ToUpper(strings.TrimSpace(a.PlanType))
			if _, ok := planFilter[pt]; !ok {
				continue
			}
		}
		targets = append(targets, refreshTarget{PlatformCodex, a.ID, nonEmptyOr(a.DisplayName, a.Email)})
	}
	for _, a := range r.state.AntigravityAccounts {
		if shouldSkipAntigravityBackgroundRefresh(a) {
			continue
		}
		targets = append(targets, refreshTarget{PlatformAntigravity, a.ID, nonEmptyOr(a.Email, a.DisplayName)})
	}
	for _, a := range r.state.WorkBuddyAccounts {
		if shouldSkipWorkBuddyBackgroundRefresh(a) {
			continue
		}
		targets = append(targets, refreshTarget{PlatformWorkBuddy, a.ID, nonEmptyOr(a.Nickname, a.Email)})
	}
	targets = r.appendNewPlatformRefreshTargetsLocked("all", targets, true)
	r.mu.RUnlock()

	if len(targets) == 0 {
		return
	}
	dispatched := 0
	for _, tk := range targets {
		if ctx.Err() != nil {
			break
		}
		now := time.Now()
		if allowed, _ := r.riskGuard.canAutoRefreshAccount(tk.platform, tk.id, now); !allowed {
			continue
		}
		if dispatched > 0 && !r.sleepWithJitter(ctx, 1000, 2500) {
			break
		}
		dispatched++
		r.riskGuard.markAutoRefreshAttempt(tk.platform, tk.id, now)
		switch tk.platform {
		case PlatformCodex:
			_ = r.refreshFlight.Do(ctx, PlatformCodex+":"+tk.id, func() error {
				return r.refreshCodexAccountWithMode(ctx, tk.id, false)
			})
		case PlatformAntigravity:
			_ = r.refreshFlight.Do(ctx, PlatformAntigravity+":"+tk.id, func() error {
				return r.refreshAntigravityAccountWithMode(ctx, tk.id, false, false)
			})
		case PlatformWorkBuddy:
			_ = r.refreshFlight.Do(ctx, PlatformWorkBuddy+":"+tk.id, func() error {
				return r.refreshWorkBuddyAccount(ctx, tk.id)
			})
		default:
			_, _ = r.refreshNewPlatformTarget(ctx, tk.platform, tk.id)
		}
	}
	if dispatched > 0 {
		r.broadcastSnapshot()
	}
}

func (r *Runtime) emitSwitchStage(taskID string, step, total int, label, message string) {
	r.broadcastProgress(ProgressEvent{
		TaskID:       taskID,
		Kind:         "switch_account",
		Status:       "running",
		Completed:    step,
		Total:        total,
		CurrentLabel: label,
		Message:      message,
	})
}

func (r *Runtime) emitSwitchDone(taskID, label, warn string) {
	status := "completed"
	msg := "切号完成"
	if warn != "" {
		msg = warn
	}
	r.broadcastProgress(ProgressEvent{
		TaskID:       taskID,
		Kind:         "switch_account",
		Status:       status,
		Completed:    4,
		Total:        4,
		Succeeded:    1,
		CurrentLabel: label,
		Message:      msg,
	})
}

// RefreshAccount 刷新单个指定平台的账号配额（同账号并发单飞去重）。
func (r *Runtime) RefreshAccount(ctx context.Context, platformID, accountID string, force bool) (HubSnapshot, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	var err error
	switch plat {
	case PlatformCodex:
		err = r.refreshFlight.Do(ctx, plat+":"+accountID, func() error {
			return r.refreshCodexAccount(ctx, accountID)
		})
	case PlatformAntigravity:
		err = r.refreshFlight.Do(ctx, plat+":"+accountID, func() error {
			return r.refreshAntigravityAccountWithMode(ctx, accountID, force, true)
		})
	case PlatformWorkBuddy:
		err = r.refreshFlight.Do(ctx, plat+":"+accountID, func() error {
			return r.refreshWorkBuddyAccount(ctx, accountID)
		})
	default:
		var handled bool
		err, handled = r.refreshNewPlatformTarget(ctx, plat, accountID)
		if !handled {
			return r.Snapshot(), fmt.Errorf("不支持的平台: %s", platformID)
		}
	}
	if err == nil {
		r.evaluateAutoGuard(ctx, plat)
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, err
}

// RefreshAll 按有界并发（<=5）批量刷新全部或单平台账号配额，并实时经 SSE 推送进度。
func (r *Runtime) RefreshAll(ctx context.Context, scope string, force bool) (HubSnapshot, error) {
	scope = strings.ToLower(strings.TrimSpace(scope))
	if scope == "" {
		scope = "all"
	}

	r.mu.RLock()
	planFilter := make(map[string]struct{}, len(r.state.Settings.CodexRefreshPlanFilter))
	for _, p := range r.state.Settings.CodexRefreshPlanFilter {
		if trimmed := strings.ToUpper(strings.TrimSpace(p)); trimmed != "" {
			planFilter[trimmed] = struct{}{}
		}
	}
	var targets []refreshTarget
	if scope == "all" || scope == PlatformCodex {
		for _, a := range r.state.CodexAccounts {
			if a.AuthMode == "apikey" {
				continue
			}
			if !force && len(planFilter) > 0 {
				pt := strings.ToUpper(strings.TrimSpace(a.PlanType))
				if _, ok := planFilter[pt]; !ok {
					continue
				}
			}
			targets = append(targets, refreshTarget{PlatformCodex, a.ID, nonEmptyOr(a.DisplayName, a.Email)})
		}
	}
	if scope == "all" || scope == PlatformAntigravity {
		for _, a := range r.state.AntigravityAccounts {
			if !a.PendingOAuth {
				targets = append(targets, refreshTarget{PlatformAntigravity, a.ID, nonEmptyOr(a.Email, a.DisplayName)})
			}
		}
	}
	if scope == "all" || scope == PlatformWorkBuddy {
		for _, a := range r.state.WorkBuddyAccounts {
			targets = append(targets, refreshTarget{PlatformWorkBuddy, a.ID, nonEmptyOr(a.Nickname, a.Email)})
		}
	}
	targets = r.appendNewPlatformRefreshTargetsLocked(scope, targets, false)
	r.mu.RUnlock()

	if len(targets) == 0 {
		return r.Snapshot(), nil
	}
	firstErr := r.runRefreshTargetsSync(ctx, "refresh_all", "ref_"+randomHex(4), targets, force)
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, firstErr
}

// BatchRefreshAccounts 刷新勾选的一组同平台账号并推送进度。
func (r *Runtime) BatchRefreshAccounts(ctx context.Context, platformID string, ids []string, force bool) (HubSnapshot, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	idSet := makeIDSet(ids)
	var targets []refreshTarget
	r.mu.RLock()
	switch plat {
	case PlatformCodex:
		for _, a := range r.state.CodexAccounts {
			if _, ok := idSet[a.ID]; ok && a.AuthMode != "apikey" {
				targets = append(targets, refreshTarget{PlatformCodex, a.ID, nonEmptyOr(a.DisplayName, a.Email)})
			}
		}
	case PlatformAntigravity:
		for _, a := range r.state.AntigravityAccounts {
			if _, ok := idSet[a.ID]; ok && !a.PendingOAuth {
				targets = append(targets, refreshTarget{PlatformAntigravity, a.ID, nonEmptyOr(a.Email, a.DisplayName)})
			}
		}
	case PlatformWorkBuddy:
		for _, a := range r.state.WorkBuddyAccounts {
			if _, ok := idSet[a.ID]; ok {
				targets = append(targets, refreshTarget{PlatformWorkBuddy, a.ID, nonEmptyOr(a.Nickname, a.Email)})
			}
		}
	default:
		if extra, ok := r.batchNewPlatformTargetsLocked(plat, idSet); ok {
			targets = extra
		} else {
			r.mu.RUnlock()
			return r.Snapshot(), fmt.Errorf("不支持的平台: %s", platformID)
		}
	}
	r.mu.RUnlock()
	if len(targets) == 0 {
		return r.Snapshot(), nil
	}
	firstErr := r.runRefreshTargetsSync(ctx, "refresh_all", "bref_"+randomHex(4), targets, force)
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, firstErr
}

// launchAsyncRefreshTargets 在后台协程中有界并发刷新刚导入的账号，不阻塞 RPC 调用。
func (r *Runtime) launchAsyncRefreshTargets(kind string, targets []refreshTarget, force bool) string {
	taskID := "bg_" + randomHex(5)
	r.bgWG.Add(1)
	go func() {
		defer r.bgWG.Done()
		ctx, cancel := context.WithTimeout(r.bgCtx, 3*time.Minute)
		defer cancel()
		_ = r.runRefreshTargetsSync(ctx, kind, taskID, targets, force)
		r.broadcastSnapshot()
	}()
	return taskID
}

func (r *Runtime) runRefreshTargetsSync(ctx context.Context, kind, taskID string, targets []refreshTarget, force bool) error {
	total := len(targets)
	r.broadcastProgress(ProgressEvent{
		TaskID: taskID, Kind: kind, Status: "running", Total: total,
	})
	sem := make(chan struct{}, maxConcurrentRefresh)
	var wg sync.WaitGroup
	var errMu sync.Mutex
	var firstErr error
	var completed, succeeded, failed atomic.Int32

	for idx, t := range targets {
		wg.Add(1)
		go func(i int, tk refreshTarget) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			if i > 0 && !r.sleepWithJitter(ctx, 250, 600) {
				return
			}

			var err error
			switch tk.platform {
			case PlatformCodex:
				err = r.refreshFlight.Do(ctx, tk.platform+":"+tk.id, func() error {
					return r.refreshCodexAccountWithMode(ctx, tk.id, force)
				})
			case PlatformAntigravity:
				err = r.refreshFlight.Do(ctx, tk.platform+":"+tk.id, func() error {
					return r.refreshAntigravityAccountWithMode(ctx, tk.id, force, kind != "import_refresh")
				})
			case PlatformWorkBuddy:
				err = r.refreshFlight.Do(ctx, tk.platform+":"+tk.id, func() error {
					return r.refreshWorkBuddyAccount(ctx, tk.id)
				})
			default:
				err, _ = r.refreshNewPlatformTarget(ctx, tk.platform, tk.id)
			}
			if err != nil {
				failed.Add(1)
				errMu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				errMu.Unlock()
			} else {
				succeeded.Add(1)
			}
			done := int(completed.Add(1))
			r.broadcastProgress(ProgressEvent{
				TaskID:       taskID,
				Kind:         kind,
				Status:       "running",
				Completed:    done,
				Total:        total,
				Succeeded:    int(succeeded.Load()),
				Failed:       int(failed.Load()),
				CurrentLabel: tk.label,
			})
			if done%3 == 0 || done == total {
				r.broadcastSnapshot()
			}
		}(idx, t)
	}
	wg.Wait()
	r.broadcastProgress(ProgressEvent{
		TaskID:    taskID,
		Kind:      kind,
		Status:    "completed",
		Completed: total,
		Total:     total,
		Succeeded: int(succeeded.Load()),
		Failed:    int(failed.Load()),
	})
	return firstErr
}

// ImportLocal 统一分派一键从本机客户端导入登录态。
func (r *Runtime) ImportLocal(ctx context.Context, platformID string) (HubSnapshot, error) {
	return r.ImportLocalWithTarget(ctx, platformID, "")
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
	r.mu.RLock()
	restart := r.state.Settings.RestartOnSwitch
	r.mu.RUnlock()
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
		return SwitchAccountResult{Snapshot: r.Snapshot()}, fmt.Errorf("不支持的平台: %s", opts.Platform)
	}
	r.invalidateReconcileCache()
	res.Snapshot = r.Snapshot()
	if err == nil {
		r.broadcastSnapshotWith(res.Snapshot)
	}
	return res, err
}
