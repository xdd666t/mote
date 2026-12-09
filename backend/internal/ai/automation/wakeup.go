package automation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/ai/spi"
)

// --- 通用定时唤醒管理 ---

func (c *Coordinator) UpsertWakeupTask(ctx context.Context, in spi.WakeupTaskInput) (spi.WakeupTask, error) {
	plat := strings.ToLower(strings.TrimSpace(in.Platform))
	if plat == "" {
		return spi.WakeupTask{}, errors.New("平台标识不能为空")
	}
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	if mode != "on_reset" {
		mode = "schedule"
	}
	task := spi.WakeupTask{
		ID:         strings.TrimSpace(in.ID),
		Platform:   plat,
		Name:       strings.TrimSpace(in.Name),
		Enabled:    in.Enabled,
		Mode:       mode,
		Times:      in.Times,
		AccountIDs: in.AccountIDs,
		Model:      strings.TrimSpace(in.Model),
		CreatedAt:  time.Now().UnixMilli(),
	}
	if task.ID == "" {
		task.ID = "wk_" + spi.RandomHex(6)
	}
	if task.Name == "" {
		task.Name = plat + " 定时唤醒"
	}
	if err := c.repo.SaveWakeupTask(ctx, task); err != nil {
		return spi.WakeupTask{}, err
	}
	c.WakeWakeupLoop()
	return task, nil
}

func (c *Coordinator) DeleteWakeupTask(ctx context.Context, id string) error {
	return c.repo.DeleteWakeupTask(ctx, id)
}

func (c *Coordinator) ListWakeupHistory(ctx context.Context, platform string) ([]spi.WakeupHistoryEntry, error) {
	return c.repo.ListWakeupHistory(ctx, platform)
}

func (c *Coordinator) RunWakeupTaskNow(ctx context.Context, id string) (spi.WakeupHistoryEntry, error) {
	tasks, err := c.repo.ListWakeupTasks(ctx, "all")
	if err != nil {
		return spi.WakeupHistoryEntry{}, err
	}
	for _, t := range tasks {
		if t.ID == id {
			return c.executeWakeupTask(ctx, t, "manual"), nil
		}
	}
	return spi.WakeupHistoryEntry{}, errors.New("未找到指定的唤醒任务")
}

func (c *Coordinator) tickWakeupTasks(ctx context.Context) {
	tasks, err := c.repo.ListWakeupTasks(ctx, "all")
	if err != nil || len(tasks) == 0 {
		return
	}
	now := time.Now()
	nowMs := now.UnixMilli()
	hhmm := now.Format("15:04")
	for _, t := range tasks {
		if !t.Enabled {
			continue
		}
		if c.host != nil {
			plug, ok := c.host.Plugin(t.Platform)
			if !ok || !plug.Descriptor().SupportsWakeup {
				continue
			}
			if _, okW := plug.(spi.WakeupCapable); !okW {
				continue
			}
		}
		if t.LastRunAt > 0 && nowMs-t.LastRunAt < 2*60*1000 {
			continue
		}
		due := false
		if t.Mode == "on_reset" {
			due = c.hasResetDueAccount(ctx, t, nowMs)
		} else {
			for _, tm := range t.Times {
				if strings.TrimSpace(tm) == hhmm {
					due = true
					break
				}
			}
		}
		if due {
			c.executeWakeupTask(ctx, t, "scheduled")
		}
	}
}

func (c *Coordinator) hasResetDueAccount(ctx context.Context, task spi.WakeupTask, nowMs int64) bool {
	plug, ok := c.host.Plugin(task.Platform)
	if !ok {
		return false
	}
	accs, _ := c.repo.ListAccounts(ctx, task.Platform)
	idSet := make(map[string]bool, len(task.AccountIDs))
	for _, id := range task.AccountIDs {
		idSet[id] = true
	}
	for _, a := range accs {
		if len(idSet) > 0 && !idSet[a.ID] {
			continue
		}
		proj := plug.ProjectAccount(a, nowMs)
		if proj.ResetAtMs > 0 && proj.ResetAtMs <= nowMs && proj.ResetAtMs > task.LastRunAt {
			return true
		}
	}
	return false
}

func (c *Coordinator) executeWakeupTask(ctx context.Context, task spi.WakeupTask, trigger string) spi.WakeupHistoryEntry {
	startMs := time.Now().UnixMilli()
	entry := spi.WakeupHistoryEntry{
		ID:         "wh_" + spi.RandomHex(6),
		TaskID:     task.ID,
		TaskName:   task.Name,
		Platform:   task.Platform,
		Trigger:    trigger,
		ExecutedAt: startMs,
	}
	plug, ok := c.host.Plugin(task.Platform)
	if !ok {
		entry.Summary = "平台未注册"
		entry.DurationMs = time.Now().UnixMilli() - startMs
		_ = c.repo.AppendWakeupHistory(ctx, entry)
		return entry
	}
	wc, ok := plug.(spi.WakeupCapable)
	if !ok {
		entry.Summary = "当前平台不支持唤醒请求"
		entry.DurationMs = time.Now().UnixMilli() - startMs
		_ = c.repo.AppendWakeupHistory(ctx, entry)
		return entry
	}
	accs, _ := c.repo.ListAccounts(ctx, task.Platform)
	idFilter := make(map[string]bool, len(task.AccountIDs))
	for _, id := range task.AccountIDs {
		idFilter[id] = true
	}
	var matched []spi.StoredAccount
	for _, a := range accs {
		if len(idFilter) > 0 && !idFilter[a.ID] {
			continue
		}
		matched = append(matched, a)
	}
	entry.Total = len(matched)
	if len(matched) <= 1 {
		for _, a := range matched {
			if err := wc.WakeupAccount(ctx, a, task.Model); err != nil {
				entry.Failed++
			} else {
				entry.Succeeded++
			}
		}
	} else {
		workers := 3
		if len(matched) < workers {
			workers = len(matched)
		}
		jobs := make(chan spi.StoredAccount, len(matched))
		for _, a := range matched {
			jobs <- a
		}
		close(jobs)
		var wkMu sync.Mutex
		var wkWG sync.WaitGroup
		wkWG.Add(workers)
		for w := 0; w < workers; w++ {
			go func() {
				defer wkWG.Done()
				for a := range jobs {
					err := wc.WakeupAccount(ctx, a, task.Model)
					wkMu.Lock()
					if err != nil {
						entry.Failed++
					} else {
						entry.Succeeded++
					}
					wkMu.Unlock()
				}
			}()
		}
		wkWG.Wait()
	}
	nowMs := time.Now().UnixMilli()
	entry.DurationMs = nowMs - startMs
	entry.Summary = fmt.Sprintf("成功 %d / 失败 %d", entry.Succeeded, entry.Failed)
	task.LastRunAt = nowMs
	task.LastStatus = "ok"
	if entry.Failed > 0 && entry.Succeeded == 0 {
		task.LastStatus = "failed"
	} else if entry.Failed > 0 {
		task.LastStatus = "partial"
	}
	task.LastSummary = entry.Summary
	_ = c.repo.SaveWakeupTask(ctx, task)
	_ = c.repo.AppendWakeupHistory(ctx, entry)
	if c.host != nil {
		c.host.NotifyPlatformChanged(task.Platform)
	}
	return entry
}
