package automation

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"mote/backend/internal/ai/spi"
)

// Key 返回平台与账号组成的唯一刷新标识键（小写平台 + ":" + 账号 ID）。
func (t RefreshTarget) Key() string {
	return strings.ToLower(strings.TrimSpace(t.Platform)) + ":" + strings.TrimSpace(t.AccountID)
}

// PartitionTargetsByVisibleOrder 按前端当前筛选可见顺序，将全部可刷新目标切分为「当前筛选可见」与「已筛选隐藏」两段。
func PartitionTargetsByVisibleOrder(allTargets []RefreshTarget, visibleKeys []string) (visible, hidden []RefreshTarget) {
	byKey := make(map[string]RefreshTarget, len(allTargets))
	for _, t := range allTargets {
		byKey[t.Key()] = t
	}
	seenVisible := make(map[string]struct{}, len(visibleKeys))
	for _, rawKey := range visibleKeys {
		k := strings.ToLower(strings.TrimSpace(rawKey))
		if k == "" {
			continue
		}
		if _, dup := seenVisible[k]; dup {
			continue
		}
		if t, ok := byKey[k]; ok {
			seenVisible[k] = struct{}{}
			visible = append(visible, t)
		}
	}
	for _, t := range allTargets {
		if _, ok := seenVisible[t.Key()]; !ok {
			hidden = append(hidden, t)
		}
	}
	return visible, hidden
}

// LaunchPhasedRefresh 异步启动双轨分阶段批量刷新：先按序刷新当前筛选可见项，再按序刷新已筛选隐藏项。
// 当目标总数为 0 时立刻广播 completed 事件，避免前端刷新态永久转圈。
func (c *Coordinator) LaunchPhasedRefresh(kind string, visibleTargets, hiddenTargets []RefreshTarget, force bool) string {
	taskID := "rf_" + spi.RandomHex(6)
	if len(visibleTargets)+len(hiddenTargets) == 0 {
		c.host.BroadcastProgress(spi.ProgressEvent{
			TaskID:    taskID,
			Kind:      kind,
			Done:      0,
			Completed: 0,
			Total:     0,
			Status:    "completed",
			Message:   "当前无可刷新账号",
			Tracks: []spi.ProgressTrack{
				{Key: "visible", Label: "当前筛选可见", Status: "skipped", Total: 0},
				{Key: "hidden", Label: "已筛选隐藏", Status: "skipped", Total: 0},
			},
		})
		return taskID
	}
	runCtx := c.bgCtx
	if runCtx == nil {
		runCtx = context.Background()
	}
	visCopy := append([]RefreshTarget(nil), visibleTargets...)
	hidCopy := append([]RefreshTarget(nil), hiddenTargets...)
	c.spawn(func() {
		runtimeCtx, done := c.registerRefreshTask(runCtx, taskID)
		defer done()
		runtimeCtx = spi.WithQuotaOnlyRefresh(runtimeCtx)
		c.runPhasedOrderedRefreshSync(runtimeCtx, taskID, kind, visCopy, hidCopy, force)
	})
	return taskID
}

func (c *Coordinator) runPhasedOrderedRefreshSync(
	ctx context.Context,
	taskID, kind string,
	visibleTargets, hiddenTargets []RefreshTarget,
	force bool,
) {
	total := len(visibleTargets) + len(hiddenTargets)
	if total == 0 {
		return
	}

	visibleTrack := spi.ProgressTrack{
		Key:    "visible",
		Label:  "当前筛选可见",
		Status: "pending",
		Total:  len(visibleTargets),
	}
	if len(visibleTargets) == 0 {
		visibleTrack.Status = "skipped"
	}
	hiddenTrack := spi.ProgressTrack{
		Key:    "hidden",
		Label:  "已筛选隐藏",
		Status: "pending",
		Total:  len(hiddenTargets),
	}
	if len(hiddenTargets) == 0 {
		hiddenTrack.Status = "skipped"
	}

	var mu sync.Mutex
	completed, succeeded, failed := 0, 0, 0
	touched := make(map[string]bool)

	emitLocked := func(status, activeTrack, currentKey, currentLabel string) {
		c.host.BroadcastProgress(spi.ProgressEvent{
			TaskID:       taskID,
			Kind:         kind,
			Status:       status,
			Done:         completed,
			Completed:    completed,
			Total:        total,
			Succeeded:    succeeded,
			Failed:       failed,
			CurrentKey:   currentKey,
			CurrentLabel: currentLabel,
			Label:        currentLabel,
			ActiveTrack:  activeTrack,
			Tracks:       []spi.ProgressTrack{visibleTrack, hiddenTrack},
		})
	}

	runPhase := func(track *spi.ProgressTrack, phaseTargets []RefreshTarget) bool {
		if len(phaseTargets) == 0 {
			return true
		}
		firstLabel := spi.NonEmptyOr(phaseTargets[0].Label, phaseTargets[0].AccountID)
		mu.Lock()
		track.Status = "running"
		track.CurrentKey = phaseTargets[0].Key()
		track.CurrentLabel = firstLabel
		emitLocked("running", track.Key, phaseTargets[0].Key(), firstLabel)
		mu.Unlock()

		// 按平台分组：不同平台并发刷新，同平台内保持严格顺序与防风控抖动间隔。
		platOrder := make([]string, 0, 4)
		byPlat := make(map[string][]RefreshTarget, 4)
		for _, tk := range phaseTargets {
			p := strings.ToLower(strings.TrimSpace(tk.Platform))
			if _, exists := byPlat[p]; !exists {
				platOrder = append(platOrder, p)
			}
			byPlat[p] = append(byPlat[p], tk)
		}

		aborted := false
		runPlat := func(list []RefreshTarget) {
			platID := ""
			if len(list) > 0 {
				platID = list[0].Platform
			}
			_, minMs, maxMs := c.resolveRefreshPacing(platID, false)
			for idx, tk := range list {
				if ctx.Err() != nil {
					mu.Lock()
					aborted = true
					mu.Unlock()
					return
				}
				if idx > 0 && c.env != nil && maxMs > 0 && !c.env.SleepWithJitter(ctx, minMs, maxMs) {
					mu.Lock()
					aborted = true
					mu.Unlock()
					return
				}
				err := c.host.RefreshAccount(ctx, tk.Platform, tk.AccountID, force)
				if err != nil && ctx.Err() != nil {
					mu.Lock()
					aborted = true
					mu.Unlock()
					return
				}
				mu.Lock()
				if err != nil {
					failed++
					track.Failed++
				} else {
					succeeded++
					track.Succeeded++
					touched[tk.Platform] = true
				}
				completed++
				track.Completed++
				track.Done = track.Completed
				if idx+1 < len(list) {
					next := list[idx+1]
					nextLabel := spi.NonEmptyOr(next.Label, next.AccountID)
					track.CurrentKey = next.Key()
					track.CurrentLabel = nextLabel
					emitLocked("running", track.Key, next.Key(), nextLabel)
				} else if track.Completed < track.Total {
					curLabel := spi.NonEmptyOr(tk.Label, tk.AccountID)
					emitLocked("running", track.Key, tk.Key(), curLabel)
				} else {
					track.CurrentKey = ""
					track.CurrentLabel = ""
				}
				mu.Unlock()
			}
		}

		if len(platOrder) <= 1 {
			runPlat(phaseTargets)
		} else {
			var wg sync.WaitGroup
			wg.Add(len(platOrder))
			for _, p := range platOrder {
				list := byPlat[p]
				go func(items []RefreshTarget) {
					defer wg.Done()
					runPlat(items)
				}(list)
			}
			wg.Wait()
		}

		mu.Lock()
		if aborted {
			mu.Unlock()
			return false
		}
		track.Status = "completed"
		track.CurrentKey = ""
		track.CurrentLabel = ""
		mu.Unlock()
		return true
	}

	cancelledLocked := func() {
		for _, t := range []*spi.ProgressTrack{&visibleTrack, &hiddenTrack} {
			if t.Status == "running" || t.Status == "pending" {
				t.Status = "cancelled"
				t.CurrentKey, t.CurrentLabel = "", ""
			}
		}
		emitLocked("cancelled", "", "", "已终止刷新")
	}

	if !runPhase(&visibleTrack, visibleTargets) {
		mu.Lock()
		cancelledLocked()
		mu.Unlock()
		return
	}
	if len(hiddenTargets) > 0 {
		if !runPhase(&hiddenTrack, hiddenTargets) {
			mu.Lock()
			cancelledLocked()
			mu.Unlock()
			return
		}
	}
	for p := range touched {
		c.EvaluateAutoGuard(ctx, p)
	}
	mu.Lock()
	emitLocked("completed", "", "", fmt.Sprintf("已完成 %d 个账号配额刷新", total))
	mu.Unlock()
}
