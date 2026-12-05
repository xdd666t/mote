package aihub

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

const maxWakeupHistoryItems = 50

func (r *Runtime) startWakeupLoop() {
	r.bgWG.Add(1)
	go func() {
		defer r.bgWG.Done()
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		lastMinuteKey := ""
		for {
			select {
			case <-r.bgCtx.Done():
				return
			case <-r.wakeupWake:
				continue
			case now := <-ticker.C:
				minuteKey := now.Format("2006-01-02 15:04")
				if minuteKey == lastMinuteKey {
					continue
				}
				lastMinuteKey = minuteKey
				r.tickWakeupTasks(now)
			}
		}
	}()
}

func (r *Runtime) tickWakeupTasks(now time.Time) {
	hhmm := now.Format("15:04")
	nowMs := now.UnixMilli()

	r.mu.RLock()
	tasks := make([]WakeupTask, len(r.state.WakeupTasks))
	copy(tasks, r.state.WakeupTasks)
	r.mu.RUnlock()

	for _, t := range tasks {
		if !t.Enabled {
			continue
		}
		shouldRun := false
		trigger := "schedule"
		if t.Mode == "on_reset" {
			if r.hasWakeupResetDue(t, nowMs) {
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
			ctx, cancel := context.WithTimeout(r.bgCtx, 60*time.Second)
			_, _, _ = r.executeWakeupTask(ctx, t, trigger)
			cancel()
		}
	}
}

func (r *Runtime) hasWakeupResetDue(task WakeupTask, nowMs int64) bool {
	if nowMs-task.LastRunAt < 5*60*1000 {
		return false
	}
	idSet := makeIDSet(task.AccountIDs)
	r.mu.RLock()
	defer r.mu.RUnlock()
	if task.Platform == PlatformAntigravity {
		for _, a := range r.state.AntigravityAccounts {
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
	} else if task.Platform == PlatformCodex {
		for _, a := range r.state.CodexAccounts {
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
func (r *Runtime) UpsertWakeupTask(ctx context.Context, in WakeupTaskInput) (HubSnapshot, WakeupTask, error) {
	plat := strings.ToLower(strings.TrimSpace(in.Platform))
	if plat != PlatformAntigravity && plat != PlatformCodex {
		return r.Snapshot(), WakeupTask{}, fmt.Errorf("定时唤醒仅支持 Antigravity 与 Codex，不支持: %s", in.Platform)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return r.Snapshot(), WakeupTask{}, errors.New("唤醒任务名称不能为空")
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
	var saved WakeupTask
	r.mu.Lock()
	if strings.TrimSpace(in.ID) != "" {
		idx := -1
		for i := range r.state.WakeupTasks {
			if r.state.WakeupTasks[i].ID == in.ID {
				idx = i
				break
			}
		}
		if idx < 0 {
			r.mu.Unlock()
			return r.Snapshot(), WakeupTask{}, fmt.Errorf("未找到唤醒任务: %s", in.ID)
		}
		cur := &r.state.WakeupTasks[idx]
		cur.Name = name
		cur.Enabled = in.Enabled
		cur.Mode = mode
		cur.Times = times
		cur.AccountIDs = append([]string(nil), in.AccountIDs...)
		cur.Model = strings.TrimSpace(in.Model)
		saved = *cur
	} else {
		saved = WakeupTask{
			ID:         "wake_" + randomHex(5),
			Platform:   plat,
			Name:       name,
			Enabled:    in.Enabled,
			Mode:       mode,
			Times:      times,
			AccountIDs: append([]string(nil), in.AccountIDs...),
			Model:      strings.TrimSpace(in.Model),
			CreatedAt:  now,
		}
		r.state.WakeupTasks = append(r.state.WakeupTasks, saved)
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), WakeupTask{}, err
	}
	wakeSignal(r.wakeupWake)
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, saved, nil
}

// DeleteWakeupTask 删除指定唤醒任务。
func (r *Runtime) DeleteWakeupTask(ctx context.Context, taskID string) (HubSnapshot, error) {
	r.mu.Lock()
	found := false
	for i := range r.state.WakeupTasks {
		if r.state.WakeupTasks[i].ID == taskID {
			r.state.WakeupTasks = append(r.state.WakeupTasks[:i], r.state.WakeupTasks[i+1:]...)
			found = true
			break
		}
	}
	if !found {
		r.mu.Unlock()
		return r.Snapshot(), fmt.Errorf("未找到唤醒任务: %s", taskID)
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

// RunWakeupTaskNow 立即手动执行一次指定唤醒任务。
func (r *Runtime) RunWakeupTaskNow(ctx context.Context, taskID string) (HubSnapshot, WakeupHistoryEntry, error) {
	var task *WakeupTask
	r.mu.RLock()
	for i := range r.state.WakeupTasks {
		if r.state.WakeupTasks[i].ID == taskID {
			cp := r.state.WakeupTasks[i]
			task = &cp
			break
		}
	}
	r.mu.RUnlock()
	if task == nil {
		return r.Snapshot(), WakeupHistoryEntry{}, fmt.Errorf("未找到唤醒任务: %s", taskID)
	}
	return r.executeWakeupTask(ctx, *task, "manual")
}

// ListWakeupHistory 返回最近 50 条唤醒执行记录。
func (r *Runtime) ListWakeupHistory(platformID string) []WakeupHistoryEntry {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	r.mu.RLock()
	out := make([]WakeupHistoryEntry, 0, len(r.state.WakeupHistory))
	for _, h := range r.state.WakeupHistory {
		if plat == "" || plat == "all" || h.Platform == plat {
			out = append(out, h)
		}
	}
	r.mu.RUnlock()
	return out
}

func (r *Runtime) executeWakeupTask(ctx context.Context, task WakeupTask, trigger string) (HubSnapshot, WakeupHistoryEntry, error) {
	started := time.Now()
	idSet := makeIDSet(task.AccountIDs)
	var targetIDs []string

	r.mu.RLock()
	if task.Platform == PlatformAntigravity {
		for _, a := range r.state.AntigravityAccounts {
			if shouldSkipAntigravityBackgroundRefresh(a) {
				continue
			}
			if len(idSet) == 0 {
				targetIDs = append(targetIDs, a.ID)
			} else if _, ok := idSet[a.ID]; ok {
				targetIDs = append(targetIDs, a.ID)
			}
		}
	} else if task.Platform == PlatformCodex {
		for _, a := range r.state.CodexAccounts {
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
	r.mu.RUnlock()

	succeeded := 0
	failed := 0
	isManual := trigger == "manual"
	for idx, accID := range targetIDs {
		if ctx.Err() != nil {
			break
		}
		if !isManual {
			now := time.Now()
			if allowed, _ := r.riskGuard.canAutoRefreshAccount(task.Platform, accID, now); !allowed {
				continue
			}
			r.riskGuard.markAutoRefreshAttempt(task.Platform, accID, now)
		}
		if idx > 0 && !r.sleepWithJitter(ctx, 1000, 2200) {
			break
		}
		var err error
		if task.Platform == PlatformAntigravity {
			err = r.refreshAntigravityAccount(ctx, accID, isManual)
		} else {
			err = r.refreshCodexAccountWithMode(ctx, accID, isManual)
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
	entry := WakeupHistoryEntry{
		ID:         "wh_" + randomHex(5),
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

	r.mu.Lock()
	for i := range r.state.WakeupTasks {
		if r.state.WakeupTasks[i].ID == task.ID {
			r.state.WakeupTasks[i].LastRunAt = nowMs
			r.state.WakeupTasks[i].LastStatus = status
			r.state.WakeupTasks[i].LastSummary = summary
			break
		}
	}
	r.state.WakeupHistory = append([]WakeupHistoryEntry{entry}, r.state.WakeupHistory...)
	if len(r.state.WakeupHistory) > maxWakeupHistoryItems {
		r.state.WakeupHistory = r.state.WakeupHistory[:maxWakeupHistoryItems]
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()

	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, entry, nil
}
