package automation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"mote/backend/internal/feature/aihub/model"
)

const maxWakeupHistoryItems = 50

func (c *Coordinator) startWakeupLoop() {
	c.bgWG.Add(1)
	go func() {
		defer c.bgWG.Done()
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		lastMinuteKey := ""
		for {
			select {
			case <-c.bgCtx.Done():
				return
			case <-c.wakeupWake:
				continue
			case now := <-ticker.C:
				minuteKey := now.Format("2006-01-02 15:04")
				if minuteKey == lastMinuteKey {
					continue
				}
				lastMinuteKey = minuteKey
				c.tickWakeupTasks(now)
			}
		}
	}()
}

func (c *Coordinator) tickWakeupTasks(now time.Time) {
	hhmm := now.Format("15:04")
	nowMs := now.UnixMilli()

	c.repo.RLock()
	tasks := make([]model.WakeupTask, len(c.repo.StateLocked().WakeupTasks))
	copy(tasks, c.repo.StateLocked().WakeupTasks)
	c.repo.RUnlock()

	for _, t := range tasks {
		if !t.Enabled {
			continue
		}
		shouldRun := false
		trigger := "schedule"
		if t.Mode == "on_reset" {
			if c.hasWakeupResetDue(t, nowMs) {
				shouldRun = true
				trigger = "on_reset"
			}
		} else {
			for _, sched := range t.Times {
				if strings.TrimSpace(sched) == hhmm {
					shouldRun = true
					break
				}
			}
		}
		if shouldRun {
			ctx, cancel := context.WithTimeout(c.bgCtx, 60*time.Second)
			_, _, _ = c.executeWakeupTask(ctx, t, trigger)
			cancel()
		}
	}
}

func (c *Coordinator) hasWakeupResetDue(task model.WakeupTask, nowMs int64) bool {
	if nowMs-task.LastRunAt < 5*60*1000 {
		return false
	}
	idSet := makeIDSet(task.AccountIDs)
	c.repo.RLock()
	defer c.repo.RUnlock()
	if task.Platform == model.PlatformAntigravity {
		for _, a := range c.repo.StateLocked().AntigravityAccounts {
			if len(idSet) > 0 {
				if _, ok := idSet[a.ID]; !ok {
					continue
				}
			}
			if a.Quota == nil {
				continue
			}
			for _, b := range a.Quota.Buckets {
				if b.ResetAt > 0 && b.ResetAt <= nowMs && b.ResetAt > task.LastRunAt {
					return true
				}
			}
		}
	} else if task.Platform == model.PlatformCodex {
		for _, a := range c.repo.StateLocked().CodexAccounts {
			if len(idSet) > 0 {
				if _, ok := idSet[a.ID]; !ok {
					continue
				}
			}
			if a.Quota == nil {
				continue
			}
			if a.Quota.HourlyResetAt > 0 && a.Quota.HourlyResetAt <= nowMs && a.Quota.HourlyResetAt > task.LastRunAt {
				return true
			}
		}
	}
	return false
}

// UpsertWakeupTask 新建或更新一条定时唤醒任务（启用前要求用户知情同意风控提示）。
func (c *Coordinator) UpsertWakeupTask(ctx context.Context, in model.WakeupTaskInput) (model.HubSnapshot, model.WakeupTask, error) {
	plat := strings.ToLower(strings.TrimSpace(in.Platform))
	if plat != model.PlatformAntigravity && plat != model.PlatformCodex {
		return c.host.Snapshot(), model.WakeupTask{}, fmt.Errorf("定时唤醒仅支持 Antigravity 与 Codex，不支持: %s", in.Platform)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return c.host.Snapshot(), model.WakeupTask{}, errors.New("唤醒任务名称不能为空")
	}
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	if mode != "on_reset" {
		mode = "schedule"
	}
	times := make([]string, 0, len(in.Times))
	for _, t := range in.Times {
		if trimmed := strings.TrimSpace(t); trimmed != "" {
			times = append(times, trimmed)
		}
	}
	if mode == "schedule" && len(times) == 0 {
		times = []string{"08:00"}
	}

	now := time.Now().UnixMilli()
	var saved model.WakeupTask
	c.repo.Lock()
	if strings.TrimSpace(in.ID) != "" {
		idx := -1
		for i := range c.repo.StateLocked().WakeupTasks {
			if c.repo.StateLocked().WakeupTasks[i].ID == in.ID {
				idx = i
				break
			}
		}
		if idx < 0 {
			c.repo.Unlock()
			return c.host.Snapshot(), model.WakeupTask{}, fmt.Errorf("未找到唤醒任务: %s", in.ID)
		}
		cur := &c.repo.StateLocked().WakeupTasks[idx]
		cur.Name = name
		cur.Enabled = in.Enabled
		cur.Mode = mode
		cur.Times = times
		cur.AccountIDs = append([]string(nil), in.AccountIDs...)
		cur.Model = strings.TrimSpace(in.Model)
		saved = *cur
	} else {
		saved = model.WakeupTask{
			ID:         "wake_" + model.RandomHex(5),
			Platform:   plat,
			Name:       name,
			Enabled:    in.Enabled,
			Mode:       mode,
			Times:      times,
			AccountIDs: append([]string(nil), in.AccountIDs...),
			Model:      strings.TrimSpace(in.Model),
			CreatedAt:  now,
		}
		c.repo.StateLocked().WakeupTasks = append(c.repo.StateLocked().WakeupTasks, saved)
	}
	err := c.repo.SaveLocked(ctx)
	c.repo.Unlock()
	if err != nil {
		return c.host.Snapshot(), model.WakeupTask{}, err
	}
	wakeSignal(c.wakeupWake)
	snap := c.host.Snapshot()
	c.host.BroadcastSnapshotWith(snap)
	return snap, saved, nil
}

// DeleteWakeupTask 删除指定唤醒任务。
func (c *Coordinator) DeleteWakeupTask(ctx context.Context, taskID string) (model.HubSnapshot, error) {
	c.repo.Lock()
	found := false
	for i := range c.repo.StateLocked().WakeupTasks {
		if c.repo.StateLocked().WakeupTasks[i].ID == taskID {
			c.repo.StateLocked().WakeupTasks = append(c.repo.StateLocked().WakeupTasks[:i], c.repo.StateLocked().WakeupTasks[i+1:]...)
			found = true
			break
		}
	}
	if !found {
		c.repo.Unlock()
		return c.host.Snapshot(), fmt.Errorf("未找到唤醒任务: %s", taskID)
	}
	err := c.repo.SaveLocked(ctx)
	c.repo.Unlock()
	if err != nil {
		return c.host.Snapshot(), err
	}
	snap := c.host.Snapshot()
	c.host.BroadcastSnapshotWith(snap)
	return snap, nil
}

// RunWakeupTaskNow 立即手动执行一次指定唤醒任务。
func (c *Coordinator) RunWakeupTaskNow(ctx context.Context, taskID string) (model.HubSnapshot, model.WakeupHistoryEntry, error) {
	var task *model.WakeupTask
	c.repo.RLock()
	for i := range c.repo.StateLocked().WakeupTasks {
		if c.repo.StateLocked().WakeupTasks[i].ID == taskID {
			cp := c.repo.StateLocked().WakeupTasks[i]
			task = &cp
			break
		}
	}
	c.repo.RUnlock()
	if task == nil {
		return c.host.Snapshot(), model.WakeupHistoryEntry{}, fmt.Errorf("未找到唤醒任务: %s", taskID)
	}
	return c.executeWakeupTask(ctx, *task, "manual")
}

// ListWakeupHistory 返回最近 50 条唤醒执行记录。
func (c *Coordinator) ListWakeupHistory(platformID string) []model.WakeupHistoryEntry {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	c.repo.RLock()
	out := make([]model.WakeupHistoryEntry, 0, len(c.repo.StateLocked().WakeupHistory))
	for _, h := range c.repo.StateLocked().WakeupHistory {
		if plat == "" || plat == "all" || h.Platform == plat {
			out = append(out, h)
		}
	}
	c.repo.RUnlock()
	return out
}

func (c *Coordinator) executeWakeupTask(ctx context.Context, task model.WakeupTask, trigger string) (model.HubSnapshot, model.WakeupHistoryEntry, error) {
	started := time.Now()
	idSet := makeIDSet(task.AccountIDs)
	var targetIDs []string

	c.repo.RLock()
	if task.Platform == model.PlatformAntigravity {
		for _, a := range c.repo.StateLocked().AntigravityAccounts {
			if shouldSkipAntigravityBackgroundRefresh(a) {
				continue
			}
			if len(idSet) == 0 {
				targetIDs = append(targetIDs, a.ID)
			} else if _, ok := idSet[a.ID]; ok {
				targetIDs = append(targetIDs, a.ID)
			}
		}
	} else if task.Platform == model.PlatformCodex {
		for _, a := range c.repo.StateLocked().CodexAccounts {
			if shouldSkipCodexBackgroundRefresh(a) {
				continue
			}
			if len(idSet) == 0 {
				targetIDs = append(targetIDs, a.ID)
			} else if _, ok := idSet[a.ID]; ok {
				targetIDs = append(targetIDs, a.ID)
			}
		}
	}
	c.repo.RUnlock()

	succeeded := 0
	failed := 0
	isManual := trigger == "manual"
	for idx, accID := range targetIDs {
		if ctx.Err() != nil {
			break
		}
		if !isManual {
			now := time.Now()
			if allowed, _ := c.env.RiskGuard.CanAutoRefreshAccount(task.Platform, accID, now); !allowed {
				continue
			}
			c.env.RiskGuard.MarkAutoRefreshAttempt(task.Platform, accID, now)
		}
		if idx > 0 && !c.sleepWithJitter(ctx, 1000, 2200) {
			break
		}
		var err error
		if task.Platform == model.PlatformAntigravity {
			err = c.host.RefreshAntigravityAccountWithMode(ctx, accID, isManual, true)
		} else {
			err = c.host.RefreshCodexAccountWithMode(ctx, accID, isManual)
		}
		if err != nil {
			failed++
		} else {
			succeeded++
		}
	}
	status := "ok"
	if failed > 0 && succeeded == 0 {
		status = "failed"
	} else if failed > 0 {
		status = "partial"
	}
	summary := fmt.Sprintf("成功 %d / 共 %d 个账号", succeeded, len(targetIDs))
	if failed > 0 {
		summary += fmt.Sprintf("（失败 %d）", failed)
	}

	nowMs := time.Now().UnixMilli()
	entry := model.WakeupHistoryEntry{
		ID:         "wh_" + model.RandomHex(5),
		TaskID:     task.ID,
		TaskName:   task.Name,
		Platform:   task.Platform,
		Trigger:    trigger,
		Total:      len(targetIDs),
		Succeeded:  succeeded,
		Failed:     failed,
		Summary:    summary,
		DurationMs: time.Since(started).Milliseconds(),
		ExecutedAt: nowMs,
	}

	c.repo.Lock()
	for i := range c.repo.StateLocked().WakeupTasks {
		if c.repo.StateLocked().WakeupTasks[i].ID == task.ID {
			c.repo.StateLocked().WakeupTasks[i].LastRunAt = nowMs
			c.repo.StateLocked().WakeupTasks[i].LastStatus = status
			c.repo.StateLocked().WakeupTasks[i].LastSummary = summary
			break
		}
	}
	c.repo.StateLocked().WakeupHistory = append([]model.WakeupHistoryEntry{entry}, c.repo.StateLocked().WakeupHistory...)
	if len(c.repo.StateLocked().WakeupHistory) > maxWakeupHistoryItems {
		c.repo.StateLocked().WakeupHistory = c.repo.StateLocked().WakeupHistory[:maxWakeupHistoryItems]
	}
	_ = c.repo.SaveLocked(ctx)
	c.repo.Unlock()

	snap := c.host.Snapshot()
	c.host.BroadcastSnapshotWith(snap)
	return snap, entry, nil
}
