package freebies

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"time"
)

// RunAccountCheckin 执行单个账号的签到或受控巡检（内置单飞去重与熔断护栏）。
func (rt *Runtime) RunAccountCheckin(ctx context.Context, accountID string, trigger string) (AccountView, CheckinLogEntry, error) {
	id := strings.TrimSpace(accountID)
	if !rt.acquireInFlight(id) {
		return AccountView{}, CheckinLogEntry{}, fmt.Errorf("该账号正在执行签到，请勿重复触发")
	}
	defer rt.releaseInFlight(id)

	acc, ok, err := rt.repo.getAccount(ctx, id)
	if err != nil {
		return AccountView{}, CheckinLogEntry{}, err
	}
	if !ok {
		return AccountView{}, CheckinLogEntry{}, fmt.Errorf("未找到目标账号")
	}
	task, ok, err := rt.repo.getTask(ctx, acc.TaskID)
	if err != nil {
		return AccountView{}, CheckinLogEntry{}, err
	}
	if !ok {
		return AccountView{}, CheckinLogEntry{}, fmt.Errorf("未找到所属签到任务")
	}

	trig := firstNonEmpty(trigger, "manual")
	// 自动调度跳过已熔断或停用账号；手动执行允许重新验证并自动解除熔断
	if trig == "schedule" && (!task.Enabled || !acc.Enabled || acc.CircuitOpen) {
		return rt.toAccountView(acc), CheckinLogEntry{}, nil
	}

	var outcome checkinExecOutcome
	if task.Mode == TaskModeWebView {
		outcome = rt.executeWebViewCheckin(ctx, task, acc)
	} else {
		outcome = rt.executeHTTPCheckin(ctx, task, acc)
	}

	updated, err := rt.applyCheckinOutcome(ctx, task, acc, trig, outcome)
	if err != nil {
		return AccountView{}, CheckinLogEntry{}, err
	}
	logEntry := CheckinLogEntry{
		TaskID:       task.ID,
		AccountID:    updated.ID,
		TaskName:     task.Name,
		AccountLabel: updated.Label,
		Mode:         task.Mode,
		Trigger:      trig,
		Status:       updated.Status,
		RewardText:   outcome.RewardText,
		BalanceText:  outcome.BalanceText,
		HTTPStatus:   outcome.HTTPStatus,
		Message:      outcome.Message,
		DurationMs:   outcome.DurationMs,
		CreatedAt:    time.Now().UnixMilli(),
	}
	return rt.toAccountView(updated), logEntry, nil
}

func (rt *Runtime) applyCheckinOutcome(ctx context.Context, task CheckinTask, acc AccountRecord, trigger string, out checkinExecOutcome) (AccountRecord, error) {
	now := time.Now()
	nowMs := now.UnixMilli()
	today := logicalCheckinDate(now, task.ResetHour)
	policy := rt.repo.getPolicy(ctx)

	acc.LastCheckinAt = nowMs
	acc.LastMessage = scrubLogMessage(out.Message)
	if out.RewardText != "" {
		acc.LastRewardText = out.RewardText
	}
	if out.BalanceText != "" {
		acc.LastBalanceText = out.BalanceText
	}

	switch out.Status {
	case StatusOK, StatusAlready:
		if acc.LastCheckinDate != today {
			yesterday := logicalCheckinDate(now.AddDate(0, 0, -1), task.ResetHour)
			if acc.LastCheckinDate == yesterday {
				acc.StreakDays++
			} else {
				acc.StreakDays = 1
			}
			acc.LastCheckinDate = today
		} else if acc.StreakDays == 0 {
			acc.StreakDays = 1
		}
		acc.Status = out.Status
		acc.ConsecutiveAuthFailures = 0
		acc.CircuitOpen = false
		acc.CircuitReason = ""
		acc.NextRunAt = computeNextRunAt(now, task, acc.ID, policy)
		rt.clearHumanWait(acc.ID)

	case StatusNeedsHuman:
		acc.Status = StatusNeedsHuman
		rt.setHumanWait(acc.ID, out.HumanReason, out.HumanWindowOpen)
		rt.broadcastEvent("freebies.humanActionRequired", map[string]any{
			"accountId":    acc.ID,
			"taskId":       task.ID,
			"taskName":     task.Name,
			"accountLabel": acc.Label,
			"reason":       firstNonEmpty(out.HumanReason, "检测到人机验证，请手工确认"),
			"windowOpen":   out.HumanWindowOpen,
		})

	case StatusAuthExpired:
		acc.ConsecutiveAuthFailures++
		acc.Status = StatusAuthExpired
		if acc.ConsecutiveAuthFailures >= policy.CircuitThreshold {
			acc.CircuitOpen = true
			acc.Status = StatusCircuitOpen
			acc.CircuitReason = fmt.Sprintf("连续 %d 次鉴权失败已自动熔断，请重新登录捕获凭据以防风控", acc.ConsecutiveAuthFailures)
		}
		if out.HumanWindowOpen {
			rt.setHumanWait(acc.ID, firstNonEmpty(out.HumanReason, "登录态失效"), true)
			rt.broadcastEvent("freebies.humanActionRequired", map[string]any{
				"accountId":    acc.ID,
				"taskId":       task.ID,
				"taskName":     task.Name,
				"accountLabel": acc.Label,
				"reason":       "站点登录态已失效，请在隔离窗口重新登录",
				"windowOpen":   true,
			})
		}

	default:
		acc.Status = StatusFailed
		if out.RetryAfterSec > 0 {
			acc.NextRunAt = now.Add(time.Duration(out.RetryAfterSec) * time.Second).UnixMilli()
		}
	}

	saved, err := rt.repo.saveAccount(ctx, acc)
	if err != nil {
		return acc, err
	}
	_ = rt.repo.appendLog(ctx, CheckinLogEntry{
		TaskID:       task.ID,
		AccountID:    saved.ID,
		TaskName:     task.Name,
		AccountLabel: saved.Label,
		Mode:         task.Mode,
		Trigger:      trigger,
		Status:       saved.Status,
		RewardText:   out.RewardText,
		BalanceText:  out.BalanceText,
		HTTPStatus:   out.HTTPStatus,
		Message:      out.Message,
		DurationMs:   out.DurationMs,
		CreatedAt:    nowMs,
	}, policy.LogRetentionCount)

	rt.notifyUpdated()
	return saved, nil
}

// BatchRunSummary 描述一次批量签到或一键补签汇总结果。
type BatchRunSummary struct {
	Total        int `json:"total"`
	Succeeded    int `json:"succeeded"`
	Already      int `json:"already"`
	NeedsHuman   int `json:"needsHuman"`
	Failed       int `json:"failed"`
	Skipped      int `json:"skipped"`
}

func (rt *Runtime) RunTaskCheckin(ctx context.Context, taskID string, trigger string) (BatchRunSummary, error) {
	accs, err := rt.repo.listAccounts(ctx)
	if err != nil {
		return BatchRunSummary{}, err
	}
	var targets []AccountRecord
	for _, a := range accs {
		if a.TaskID == taskID && a.Enabled {
			targets = append(targets, a)
		}
	}
	return rt.runAccountBatch(ctx, targets, firstNonEmpty(trigger, "manual"), false)
}

func (rt *Runtime) RunAllDueCheckins(ctx context.Context, trigger string, includeAI bool) (BatchRunSummary, error) {
	tasks, err := rt.repo.listTasks(ctx)
	if err != nil {
		return BatchRunSummary{}, err
	}
	taskMap := make(map[string]CheckinTask, len(tasks))
	for _, t := range tasks {
		if t.Enabled {
			taskMap[t.ID] = t
		}
	}
	accs, err := rt.repo.listAccounts(ctx)
	if err != nil {
		return BatchRunSummary{}, err
	}
	now := time.Now()
	var targets []AccountRecord
	for _, a := range accs {
		t, ok := taskMap[a.TaskID]
		if !ok || !a.Enabled || a.CircuitOpen {
			continue
		}
		today := logicalCheckinDate(now, t.ResetHour)
		if a.LastCheckinDate == today && (a.Status == StatusOK || a.Status == StatusAlready) {
			continue
		}
		targets = append(targets, a)
	}
	summary, runErr := rt.runAccountBatch(ctx, targets, firstNonEmpty(trigger, "manual"), true)

	if includeAI && rt.aiCheckins != nil {
		trig := firstNonEmpty(trigger, "freebies_batch")
		var aiWG sync.WaitGroup
		for _, p := range rt.aiCheckins.SummarizeCheckins(ctx) {
			if p.PendingCount > 0 {
				aiWG.Add(1)
				go func(platID string) {
					defer aiWG.Done()
					_, _ = rt.aiCheckins.TriggerPlatformCheckinAll(ctx, platID, trig)
				}(p.PlatformID)
			}
		}
		aiWG.Wait()
	}
	rt.notifyUpdated()
	return summary, runErr
}

func (rt *Runtime) runAccountBatch(ctx context.Context, targets []AccountRecord, trigger string, skipDoneToday bool) (BatchRunSummary, error) {
	policy := rt.repo.getPolicy(ctx)
	sum := BatchRunSummary{Total: len(targets)}
	if len(targets) == 0 {
		return sum, nil
	}
	batchID := randomID("batch")
	rt.broadcastEvent("freebies.progress", map[string]any{
		"batchId": batchID, "status": "running", "done": 0, "total": len(targets),
	})

	for idx, acc := range targets {
		if ctx.Err() != nil {
			break
		}
		if idx > 0 {
			jitterSec := policy.MinJitterSec
			if policy.MaxJitterSec > policy.MinJitterSec {
				jitterSec += rand.Intn(policy.MaxJitterSec - policy.MinJitterSec + 1)
			}
			// 仅在真实运行（非单测极短上下文）时执行拟人抖动
			if !sleepContext(ctx, time.Duration(jitterSec)*time.Second) {
				break
			}
		}
		if skipDoneToday {
			if task, ok, _ := rt.repo.getTask(ctx, acc.TaskID); ok {
				today := logicalCheckinDate(time.Now(), task.ResetHour)
				if acc.LastCheckinDate == today && (acc.Status == StatusOK || acc.Status == StatusAlready) {
					sum.Skipped++
					continue
				}
			}
		}
		view, _, err := rt.RunAccountCheckin(ctx, acc.ID, trigger)
		if err != nil {
			sum.Failed++
		} else {
			switch view.Status {
			case StatusOK:
				sum.Succeeded++
			case StatusAlready:
				sum.Already++
			case StatusNeedsHuman:
				sum.NeedsHuman++
			default:
				sum.Failed++
			}
		}
		rt.broadcastEvent("freebies.progress", map[string]any{
			"batchId": batchID, "status": "running", "done": idx + 1, "total": len(targets), "label": acc.Label,
		})
	}
	rt.broadcastEvent("freebies.progress", map[string]any{
		"batchId": batchID, "status": "done", "done": len(targets), "total": len(targets), "summary": sum,
	})
	return sum, nil
}

func (rt *Runtime) backgroundLoop(ctx context.Context) {
	defer rt.bgWG.Done()
	// 启动 20s 后先温和检查一次情报源是否为空（避免抢占冷启动 CPU/网络）
	if !sleepContext(ctx, 20*time.Second) {
		return
	}
	rt.checkScheduledWork(ctx)

	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			rt.checkScheduledWork(ctx)
		}
	}
}

func (rt *Runtime) checkScheduledWork(ctx context.Context) {
	policy := rt.repo.getPolicy(ctx)
	now := time.Now()

	// 1. 低频静默刷新情报源（遵守 ETag + 冷却）
	feeds, err := rt.repo.listFeeds(ctx)
	if err == nil {
		refreshIntervalMs := int64(policy.AutoRefreshFeedHours) * int64(time.Hour/time.Millisecond)
		for _, f := range feeds {
			if !f.Enabled {
				continue
			}
			if f.LastFetchedAt == 0 || now.UnixMilli()-f.LastFetchedAt >= refreshIntervalMs {
				rt.syncSingleFeed(ctx, f, false)
				rt.notifyUpdated()
			}
		}
	}

	// 2. 自动错峰签到巡检
	if !policy.AutoCheckinEnabled {
		return
	}
	tasks, err := rt.repo.listTasks(ctx)
	if err != nil {
		return
	}
	taskMap := make(map[string]CheckinTask, len(tasks))
	for _, t := range tasks {
		if t.Enabled {
			taskMap[t.ID] = t
		}
	}
	accs, err := rt.repo.listAccounts(ctx)
	if err != nil {
		return
	}

	var due []AccountRecord
	for _, acc := range accs {
		t, ok := taskMap[acc.TaskID]
		if !ok || !acc.Enabled || acc.CircuitOpen || acc.Status == StatusNeedsHuman {
			continue
		}
		today := logicalCheckinDate(now, t.ResetHour)
		if acc.LastCheckinDate == today && (acc.Status == StatusOK || acc.Status == StatusAlready) {
			continue
		}
		if acc.NextRunAt <= 0 {
			acc.NextRunAt = computeTodayRunAt(now, t, acc.ID, policy)
			_, _ = rt.repo.saveAccount(ctx, acc)
		}
		if now.UnixMilli() >= acc.NextRunAt {
			due = append(due, acc)
		}
	}
	if len(due) > 0 {
		_, _ = rt.runAccountBatch(ctx, due, "schedule", true)
	}
}

// computeTodayRunAt 为同一账号在当天生成确定性随机错峰执行时刻（北京时间），避免多账号同秒轰炸。
func computeTodayRunAt(now time.Time, task CheckinTask, accountID string, policy PolicyConfig) int64 {
	startStr := firstNonEmpty(task.ScheduleWindowStart, policy.WindowStart, "08:30")
	endStr := firstNonEmpty(task.ScheduleWindowEnd, policy.WindowEnd, "10:30")
	startMin := parseHHMMMinutes(startStr, 8*60+30)
	endMin := parseHHMMMinutes(endStr, 10*60+30)
	if endMin <= startMin {
		endMin = startMin + 60
	}
	resetMin := task.ResetHour * 60
	if startMin < resetMin {
		startMin = resetMin + 5
		if endMin <= startMin {
			endMin = startMin + 60
		}
	}

	bj := now.In(beijingLocation())
	dayKey := logicalCheckinDate(now, task.ResetHour)
	span := endMin - startMin
	h := sha256.Sum256([]byte(dayKey + "|" + task.ID + "|" + accountID))
	offset := int(binary.BigEndian.Uint32(h[:4]) % uint32(span))
	targetMin := startMin + offset
	dayBase := time.Date(bj.Year(), bj.Month(), bj.Day(), 0, 0, 0, 0, beijingLocation())
	return dayBase.Add(time.Duration(targetMin) * time.Minute).UnixMilli()
}

func computeNextRunAt(now time.Time, task CheckinTask, accountID string, policy PolicyConfig) int64 {
	return computeTodayRunAt(now.AddDate(0, 0, 1), task, accountID, policy)
}

func parseHHMMMinutes(hhmm string, fallback int) int {
	t, err := time.Parse("15:04", strings.TrimSpace(hhmm))
	if err != nil {
		return fallback
	}
	return t.Hour()*60 + t.Minute()
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
