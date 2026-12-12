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
			return c.executeWakeupTask(ctx, t, "manual", 0), nil
		}
	}
	return spi.WakeupHistoryEntry{}, errors.New("未找到指定的唤醒任务")
}

func (c *Coordinator) tickWakeupTasks(ctx context.Context) time.Duration {
	interval := 30 * time.Second
	tasks, err := c.repo.ListWakeupTasks(ctx, "all")
	if err != nil || len(tasks) == 0 || c.host == nil {
		return interval
	}
	now := time.Now()
	nowMs := now.UnixMilli()
	hhmm := now.Format("15:04")
	for _, t := range tasks {
		if !t.Enabled {
			continue
		}
		plug, ok := c.host.Plugin(t.Platform)
		if !ok || !plug.Descriptor().SupportsWakeup {
			continue
		}
		if _, okW := plug.(spi.WakeupCapable); !okW {
			continue
		}
		if t.Mode == "on_reset" {
			// 到期核验可能改写窗口时间，先在核验宽限期内扫描。
			interval = time.Duration(resetDueGraceMs/2) * time.Millisecond
			c.executeWakeupTask(ctx, t, "scheduled", nowMs)
			continue
		}
		if t.LastRunAt > 0 && nowMs-t.LastRunAt < 2*60*1000 {
			continue
		}
		for _, tm := range t.Times {
			if strings.TrimSpace(tm) == hhmm {
				c.executeWakeupTask(ctx, t, "scheduled", 0)
				break
			}
		}
	}
	return interval
}

// 倒计时只展示未来的重置点，窗口明细仍保留刚到期的时间。
func resetDue(proj spi.AccountProjection, after, now int64) bool {
	due := func(at int64) bool { return at > after && at <= now }
	if due(proj.ResetAtMs) {
		return true
	}
	for _, chip := range proj.QuotaChips {
		if due(chip.ResetAtMs) {
			return true
		}
	}
	return false
}

func (c *Coordinator) executeWakeupTask(ctx context.Context, task spi.WakeupTask, trigger string, resetCutoff int64) spi.WakeupHistoryEntry {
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
		if resetCutoff > 0 && !resetDue(plug.ProjectAccount(a, resetCutoff), max(task.CreatedAt, task.LastRunAt), resetCutoff) {
			continue
		}
		matched = append(matched, a)
	}
	if resetCutoff > 0 {
		if len(matched) == 0 {
			return entry
		}
		// 发请求前先落盘，避免进程退出或写入失败后重复消耗同一窗口。
		task.LastRunAt = resetCutoff
		task.LastStatus = "running"
		task.LastSummary = "唤醒中"
		if err := c.repo.SaveWakeupTask(ctx, task); err != nil {
			return entry
		}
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
	if resetCutoff == 0 {
		task.LastRunAt = startMs
	}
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
