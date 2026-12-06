package automation

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"mote/backend/internal/feature/aihub/model"
)

const (
	maxConcurrentRefresh     = 2
	maxConcurrentAutoRefresh = 1
)

func (c *Coordinator) startScheduler() {
	c.bgWG.Add(1)
	go func() {
		defer c.bgWG.Done()
		for {
			c.repo.RLock()
			mins := c.repo.StateLocked().Settings.AutoRefreshMinutes
			c.repo.RUnlock()

			if mins <= 0 {
				select {
				case <-c.bgCtx.Done():
					return
				case <-c.schedWake:
					continue
				}
			}

			timer := time.NewTimer(time.Duration(mins) * time.Minute)
			select {
			case <-c.bgCtx.Done():
				timer.Stop()
				return
			case <-c.schedWake:
				timer.Stop()
				continue
			case <-timer.C:
				ctx, cancel := context.WithTimeout(c.bgCtx, 4*time.Minute)
				c.refreshAllBackground(ctx)
				cancel()
			}
		}
	}()
}

func (c *Coordinator) startActiveAccountScheduler() {
	c.bgWG.Add(1)
	go func() {
		defer c.bgWG.Done()
		for {
			c.repo.RLock()
			mins := c.repo.StateLocked().Settings.ActiveRefreshMinutes
			c.repo.RUnlock()

			if mins <= 0 {
				select {
				case <-c.bgCtx.Done():
					return
				case <-c.activeSchedWake:
					continue
				}
			}

			timer := time.NewTimer(time.Duration(mins) * time.Minute)
			select {
			case <-c.bgCtx.Done():
				timer.Stop()
				return
			case <-c.activeSchedWake:
				timer.Stop()
				continue
			case <-timer.C:
				ctx, cancel := context.WithTimeout(c.bgCtx, 45*time.Second)
				c.refreshActiveAccountsOnly(ctx)
				cancel()
			}
		}
	}()
}

// refreshActiveAccountsOnly 低频刷新三平台当前激活的 1~3 个账号并评估低额预警/自动切号；自动跳过异常/冷却中账号。
func (c *Coordinator) refreshActiveAccountsOnly(ctx context.Context) {
	strat := c.currentRefreshStrategy()
	if model.IsTimeInQuietHours(strat, time.Now()) {
		return
	}
	snap := c.host.Snapshot()
	active := snap.ActiveAccountIDs
	if len(active) == 0 {
		return
	}
	now := time.Now()
	changed := false
	if model.IsPlatformAutoRefreshEnabled(strat, model.PlatformCodex) {
		if cid := strings.TrimSpace(active[model.PlatformCodex]); cid != "" {
			if acc, ok := c.repo.FindCodexAccount(cid); ok && !shouldSkipCodexBackgroundRefresh(acc) {
				if allowed, _ := c.env.RiskGuard.CanAutoRefreshAccount(model.PlatformCodex, cid, now); allowed {
					c.env.RiskGuard.MarkAutoRefreshAttempt(model.PlatformCodex, cid, now)
					if err := c.env.RefreshFlight.Do(ctx, model.PlatformCodex+":"+cid, func() error {
						return c.host.RefreshCodexAccountWithMode(ctx, cid, false)
					}); err == nil {
						changed = true
						c.evaluateAutoGuard(ctx, model.PlatformCodex)
					}
				}
			}
		}
	}
	if model.IsPlatformAutoRefreshEnabled(strat, model.PlatformAntigravity) {
		if aid := strings.TrimSpace(active[model.PlatformAntigravity]); aid != "" {
			if acc, ok := c.repo.FindAntigravityAccount(aid); ok && !shouldSkipAntigravityBackgroundRefresh(acc) {
				if allowed, _ := c.env.RiskGuard.CanAutoRefreshAccount(model.PlatformAntigravity, aid, now); allowed {
					c.env.RiskGuard.MarkAutoRefreshAttempt(model.PlatformAntigravity, aid, now)
					if err := c.env.RefreshFlight.Do(ctx, model.PlatformAntigravity+":"+aid, func() error {
						return c.host.RefreshAntigravityAccountWithMode(ctx, aid, false, false)
					}); err == nil {
						changed = true
						c.evaluateAutoGuard(ctx, model.PlatformAntigravity)
					}
				}
			}
		}
	}
	if model.IsPlatformAutoRefreshEnabled(strat, model.PlatformWorkBuddy) {
		if wid := strings.TrimSpace(active[model.PlatformWorkBuddy]); wid != "" {
			if acc, ok := c.repo.FindWorkBuddyAccount(wid); ok && !shouldSkipWorkBuddyBackgroundRefresh(acc) {
				if allowed, _ := c.env.RiskGuard.CanAutoRefreshAccount(model.PlatformWorkBuddy, wid, now); allowed {
					c.env.RiskGuard.MarkAutoRefreshAttempt(model.PlatformWorkBuddy, wid, now)
					if err := c.env.RefreshFlight.Do(ctx, model.PlatformWorkBuddy+":"+wid, func() error {
						return c.host.RefreshWorkBuddyAccount(ctx, wid)
					}); err == nil {
						changed = true
						c.evaluateAutoGuard(ctx, model.PlatformWorkBuddy)
					}
				}
			}
		}
	}
	if c.refreshActiveNewPlatforms(ctx, "all", active, now, false) > 0 {
		changed = true
	}
	if changed {
		c.host.BroadcastLatestSnapshot()
	}
}

// refreshAllBackground 后台定时全量巡检：严格串行（并发=1）+ 账号间随机抖动 + 自动跳过禁用/风控/冷却中账号。
func (c *Coordinator) refreshAllBackground(ctx context.Context) {
	strat := c.currentRefreshStrategy()
	if model.IsTimeInQuietHours(strat, time.Now()) {
		return
	}
	c.repo.RLock()
	planFilter := make(map[string]struct{}, len(c.repo.StateLocked().Settings.CodexRefreshPlanFilter))
	for _, p := range c.repo.StateLocked().Settings.CodexRefreshPlanFilter {
		if trimmed := strings.ToUpper(strings.TrimSpace(p)); trimmed != "" {
			planFilter[trimmed] = struct{}{}
		}
	}
	var targets []model.RefreshTarget
	if model.IsPlatformAutoRefreshEnabled(strat, model.PlatformCodex) {
		for _, a := range c.repo.StateLocked().CodexAccounts {
			if shouldSkipCodexBackgroundRefresh(a) {
				continue
			}
			if len(planFilter) > 0 {
				pt := strings.ToUpper(strings.TrimSpace(a.PlanType))
				if _, ok := planFilter[pt]; !ok {
					continue
				}
			}
			targets = append(targets, model.RefreshTarget{model.PlatformCodex, a.ID, model.NonEmptyOr(a.DisplayName, a.Email)})
		}
	}
	if model.IsPlatformAutoRefreshEnabled(strat, model.PlatformAntigravity) {
		for _, a := range c.repo.StateLocked().AntigravityAccounts {
			if shouldSkipAntigravityBackgroundRefresh(a) {
				continue
			}
			targets = append(targets, model.RefreshTarget{model.PlatformAntigravity, a.ID, model.NonEmptyOr(a.Email, a.DisplayName)})
		}
	}
	if model.IsPlatformAutoRefreshEnabled(strat, model.PlatformWorkBuddy) {
		for _, a := range c.repo.StateLocked().WorkBuddyAccounts {
			if shouldSkipWorkBuddyBackgroundRefresh(a) {
				continue
			}
			targets = append(targets, model.RefreshTarget{model.PlatformWorkBuddy, a.ID, model.NonEmptyOr(a.Nickname, a.Email)})
		}
	}
	targets = c.appendNewPlatformRefreshTargetsLocked("all", targets, true)
	c.repo.RUnlock()

	if len(targets) == 0 {
		return
	}
	dispatched := 0
	for _, tk := range targets {
		if ctx.Err() != nil {
			break
		}
		now := time.Now()
		if allowed, _ := c.env.RiskGuard.CanAutoRefreshAccount(tk.Platform, tk.ID, now); !allowed {
			continue
		}
		if dispatched > 0 && !c.sleepWithJitter(ctx, 1000, 2500) {
			break
		}
		dispatched++
		c.env.RiskGuard.MarkAutoRefreshAttempt(tk.Platform, tk.ID, now)
		switch tk.Platform {
		case model.PlatformCodex:
			_ = c.env.RefreshFlight.Do(ctx, model.PlatformCodex+":"+tk.ID, func() error {
				return c.host.RefreshCodexAccountWithMode(ctx, tk.ID, false)
			})
		case model.PlatformAntigravity:
			_ = c.env.RefreshFlight.Do(ctx, model.PlatformAntigravity+":"+tk.ID, func() error {
				return c.host.RefreshAntigravityAccountWithMode(ctx, tk.ID, false, false)
			})
		case model.PlatformWorkBuddy:
			_ = c.env.RefreshFlight.Do(ctx, model.PlatformWorkBuddy+":"+tk.ID, func() error {
				return c.host.RefreshWorkBuddyAccount(ctx, tk.ID)
			})
		default:
			_, _ = c.refreshNewPlatformTarget(ctx, tk.Platform, tk.ID)
		}
	}
	if dispatched > 0 {
		c.host.BroadcastLatestSnapshot()
	}
}

func (c *Coordinator) emitSwitchStage(taskID string, step, total int, label, message string) {
	c.host.BroadcastProgress(model.ProgressEvent{
		TaskID:       taskID,
		Kind:         "switch_account",
		Status:       "running",
		Completed:    step,
		Total:        total,
		CurrentLabel: label,
		Message:      message,
	})
}

func (c *Coordinator) emitSwitchDone(taskID, label, warn string) {
	status := "completed"
	msg := "切号完成"
	if warn != "" {
		msg = warn
	}
	c.host.BroadcastProgress(model.ProgressEvent{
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
func (c *Coordinator) RefreshAccount(ctx context.Context, platformID, accountID string, force bool) (model.HubSnapshot, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	var err error
	switch plat {
	case model.PlatformCodex:
		err = c.env.RefreshFlight.Do(ctx, plat+":"+accountID, func() error {
			return c.host.RefreshCodexAccountWithMode(ctx, accountID, false)
		})
	case model.PlatformAntigravity:
		err = c.env.RefreshFlight.Do(ctx, plat+":"+accountID, func() error {
			return c.host.RefreshAntigravityAccountWithMode(ctx, accountID, force, true)
		})
	case model.PlatformWorkBuddy:
		err = c.env.RefreshFlight.Do(ctx, plat+":"+accountID, func() error {
			return c.host.RefreshWorkBuddyAccount(ctx, accountID)
		})
	default:
		var handled bool
		err, handled = c.refreshNewPlatformTarget(ctx, plat, accountID)
		if !handled {
			return c.host.Snapshot(), fmt.Errorf("不支持的平台: %s", platformID)
		}
	}
	if err == nil {
		c.evaluateAutoGuard(ctx, plat)
	}
	snap := c.host.Snapshot()
	c.host.BroadcastSnapshotWith(snap)
	return snap, err
}

// RefreshAll 批量刷新全部或单平台账号配额，并实时经 SSE 推送进度。
func (c *Coordinator) RefreshAll(ctx context.Context, scope string, force bool) (model.HubSnapshot, error) {
	return c.RefreshAllWithOrder(ctx, scope, force, nil)
}

// BatchRefreshAccounts 刷新勾选的一组同平台账号并推送进度。
func (c *Coordinator) BatchRefreshAccounts(ctx context.Context, platformID string, ids []string, force bool) (model.HubSnapshot, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	idSet := makeIDSet(ids)
	var targets []model.RefreshTarget
	c.repo.RLock()
	switch plat {
	case model.PlatformCodex:
		for _, a := range c.repo.StateLocked().CodexAccounts {
			if _, ok := idSet[a.ID]; ok && a.AuthMode != "apikey" {
				targets = append(targets, model.RefreshTarget{model.PlatformCodex, a.ID, model.NonEmptyOr(a.DisplayName, a.Email)})
			}
		}
	case model.PlatformAntigravity:
		for _, a := range c.repo.StateLocked().AntigravityAccounts {
			if _, ok := idSet[a.ID]; ok && !a.PendingOAuth {
				targets = append(targets, model.RefreshTarget{model.PlatformAntigravity, a.ID, model.NonEmptyOr(a.Email, a.DisplayName)})
			}
		}
	case model.PlatformWorkBuddy:
		for _, a := range c.repo.StateLocked().WorkBuddyAccounts {
			if _, ok := idSet[a.ID]; ok {
				targets = append(targets, model.RefreshTarget{model.PlatformWorkBuddy, a.ID, model.NonEmptyOr(a.Nickname, a.Email)})
			}
		}
	default:
		if extra, ok := c.batchNewPlatformTargetsLocked(plat, idSet); ok {
			targets = extra
		} else {
			c.repo.RUnlock()
			return c.host.Snapshot(), fmt.Errorf("不支持的平台: %s", platformID)
		}
	}
	c.repo.RUnlock()
	if len(targets) == 0 {
		return c.host.Snapshot(), nil
	}
	firstErr := c.runRefreshTargetsSync(ctx, "refresh_all", "bref_"+model.RandomHex(4), targets, force)
	snap := c.host.Snapshot()
	c.host.BroadcastSnapshotWith(snap)
	return snap, firstErr
}

// launchAsyncRefreshTargets 在后台协程中有界并发刷新刚导入的账号，不阻塞 RPC 调用。
func (c *Coordinator) launchAsyncRefreshTargets(kind string, targets []model.RefreshTarget, force bool) string {
	taskID := "bg_" + model.RandomHex(5)
	c.bgWG.Add(1)
	go func() {
		defer c.bgWG.Done()
		ctx, cancel := context.WithTimeout(c.bgCtx, 3*time.Minute)
		defer cancel()
		_ = c.runRefreshTargetsSync(ctx, kind, taskID, targets, force)
		c.host.BroadcastLatestSnapshot()
	}()
	return taskID
}

func (c *Coordinator) runRefreshTargetsSync(ctx context.Context, kind, taskID string, targets []model.RefreshTarget, force bool) error {
	total := len(targets)
	c.host.BroadcastProgress(model.ProgressEvent{
		TaskID: taskID, Kind: kind, Status: "running", Total: total,
	})
	sem := make(chan struct{}, maxConcurrentRefresh)
	var wg sync.WaitGroup
	var errMu sync.Mutex
	var firstErr error
	var completed, succeeded, failed atomic.Int32

	for idx, t := range targets {
		wg.Add(1)
		go func(i int, tk model.RefreshTarget) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			if i > 0 && !c.sleepWithJitter(ctx, 250, 600) {
				return
			}

			err := c.refreshSingleTarget(ctx, tk, force, kind != "import_refresh")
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
			c.host.BroadcastProgress(model.ProgressEvent{
				TaskID:       taskID,
				Kind:         kind,
				Status:       "running",
				Completed:    done,
				Total:        total,
				Succeeded:    int(succeeded.Load()),
				Failed:       int(failed.Load()),
				CurrentLabel: tk.Label,
			})
			if done%3 == 0 || done == total {
				c.host.BroadcastLatestSnapshot()
			}
		}(idx, t)
	}
	wg.Wait()
	c.host.BroadcastProgress(model.ProgressEvent{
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
