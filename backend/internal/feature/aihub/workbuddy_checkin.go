package aihub

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"strings"
	"time"
)

// PerformWorkBuddyCheckinAll 顺序或小批次为全部 WorkBuddy 账号执行每日签到，记录 30 天日志并推送实时进度。
func (r *Runtime) PerformWorkBuddyCheckinAll(ctx context.Context, trigger string) (HubSnapshot, WorkBuddyCheckinLogRecord, error) {
	trig := strings.TrimSpace(trigger)
	if trig == "" {
		trig = "manual"
	}
	r.mu.RLock()
	accounts := append([]storedWorkBuddyAccount(nil), r.state.WorkBuddyAccounts...)
	r.mu.RUnlock()

	now := time.Now()
	logRec := WorkBuddyCheckinLogRecord{
		Date:          now.Format("2006-01-02"),
		Timestamp:     now.UnixMilli(),
		Trigger:       trig,
		TotalAccounts: len(accounts),
		Details:       make([]WorkBuddyCheckinAccountLog, 0, len(accounts)),
	}
	if len(accounts) == 0 {
		return r.Snapshot(), logRec, nil
	}

	taskID := "chk_" + randomHex(4)
	r.broadcastProgress(ProgressEvent{
		TaskID: taskID, Kind: "batch_checkin", Status: "running", Total: len(accounts),
	})

	for idx, acc := range accounts {
		if ctx.Err() != nil {
			break
		}
		label := nonEmptyOr(acc.Nickname, nonEmptyOr(acc.Email, acc.UID))
		entry := WorkBuddyCheckinAccountLog{
			AccountID: acc.ID,
			Label:     label,
			Time:      time.Now().Format("15:04:05"),
		}
		if acc.Checkin != nil && acc.Checkin.CheckedInToday && acc.Checkin.LastCheckinAt > 0 &&
			time.UnixMilli(acc.Checkin.LastCheckinAt).Format("2006-01-02") == logRec.Date {
			entry.Status = "already_checked"
			entry.Credit = acc.Checkin.TodayCredit
			entry.Message = "今日已签到"
			logRec.AlreadyCheckedCount++
		} else {
			if idx > 0 && !r.sleepWithJitter(ctx, 1200, 2800) {
				break
			}
			_, state, err := r.PerformWorkBuddyCheckin(ctx, acc.ID)
			if err != nil {
				entry.Status = "failed"
				entry.Message = err.Error()
				logRec.FailedCount++
			} else if strings.Contains(state.LastMessage, "已签到") || strings.Contains(strings.ToLower(state.LastMessage), "already") {
				entry.Status = "already_checked"
				entry.Credit = state.TodayCredit
				entry.Message = state.LastMessage
				logRec.AlreadyCheckedCount++
			} else if state.CheckedInToday {
				entry.Status = "success"
				entry.Credit = state.TodayCredit
				entry.Message = nonEmptyOr(state.LastMessage, "签到成功")
				logRec.SuccessCount++
			} else {
				entry.Status = "failed"
				entry.Message = nonEmptyOr(state.LastMessage, "签到未完成")
				logRec.FailedCount++
			}
		}
		logRec.Details = append(logRec.Details, entry)
		r.broadcastProgress(ProgressEvent{
			TaskID:       taskID,
			Kind:         "batch_checkin",
			Status:       "running",
			Completed:    idx + 1,
			Total:        len(accounts),
			Succeeded:    logRec.SuccessCount + logRec.AlreadyCheckedCount,
			Failed:       logRec.FailedCount,
			CurrentLabel: label,
		})
	}

	r.appendWorkBuddyCheckinLog(ctx, logRec)
	r.broadcastProgress(ProgressEvent{
		TaskID:    taskID,
		Kind:      "batch_checkin",
		Status:    "completed",
		Completed: len(accounts),
		Total:     len(accounts),
		Succeeded: logRec.SuccessCount + logRec.AlreadyCheckedCount,
		Failed:    logRec.FailedCount,
	})
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, logRec, nil
}

// ListWorkBuddyCheckinLogs 返回近 30 天的批量/自动签到日志（按时间倒序）。
func (r *Runtime) ListWorkBuddyCheckinLogs() []WorkBuddyCheckinLogRecord {
	r.mu.RLock()
	out := make([]WorkBuddyCheckinLogRecord, len(r.state.CheckinLogs))
	copy(out, r.state.CheckinLogs)
	r.mu.RUnlock()
	return out
}

// ClearWorkBuddyCheckinLogs 清空历史签到日志。
func (r *Runtime) ClearWorkBuddyCheckinLogs(ctx context.Context) error {
	r.mu.Lock()
	r.state.CheckinLogs = make([]WorkBuddyCheckinLogRecord, 0)
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	return err
}

func (r *Runtime) appendWorkBuddyCheckinLog(ctx context.Context, rec WorkBuddyCheckinLogRecord) {
	cutoff := time.Now().AddDate(0, 0, -maxCheckinLogDays).UnixMilli()
	r.mu.Lock()
	next := make([]WorkBuddyCheckinLogRecord, 0, len(r.state.CheckinLogs)+1)
	next = append(next, rec)
	for _, old := range r.state.CheckinLogs {
		if old.Timestamp >= cutoff && len(next) < 90 {
			next = append(next, old)
		}
	}
	r.state.CheckinLogs = next
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
}

// startWorkBuddyAutoCheckinLoop 按配置的起止时间窗口，为每个 WorkBuddy 账号生成每日随机错峰分钟执行自动签到。
func (r *Runtime) startWorkBuddyAutoCheckinLoop() {
	r.bgWG.Add(1)
	go func() {
		defer r.bgWG.Done()
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-r.bgCtx.Done():
				return
			case <-r.checkinWake:
				r.runDueAutoCheckins()
				r.runDueTraeAutoCheckins()
				r.runDueQoderAutoCheckins()
			case <-ticker.C:
				r.runDueAutoCheckins()
				r.runDueTraeAutoCheckins()
				r.runDueQoderAutoCheckins()
			}
		}
	}()
}

func (r *Runtime) runDueAutoCheckins() {
	r.mu.Lock()
	cfg := r.state.Settings.WorkBuddyAutoCheckin
	if !cfg.Enabled || len(r.state.WorkBuddyAccounts) == 0 {
		r.mu.Unlock()
		return
	}
	now := time.Now()
	today := now.Format("2006-01-02")
	curMin := now.Hour()*60 + now.Minute()
	startMin := parseClockMinute(cfg.StartTime, 8*60+30)
	endMin := parseClockMinute(cfg.EndTime, 10*60+30)
	if endMin < startMin {
		endMin = startMin + 60
	}

	var due []storedWorkBuddyAccount
	dirty := false
	for _, acc := range r.state.WorkBuddyAccounts {
		sched, ok := r.state.CheckinSchedules[acc.ID]
		if !ok || sched.Date != today {
			span := endMin - startMin
			offset := 0
			if span > 0 {
				offset = cryptoRandIntn(span + 1)
			}
			sched = wbCheckinSchedule{
				Date:            today,
				ScheduledMinute: startMin + offset,
				LastCheckedDate: sched.LastCheckedDate,
			}
			r.state.CheckinSchedules[acc.ID] = sched
			dirty = true
		}
		if sched.LastCheckedDate == today {
			continue
		}
		if curMin >= sched.ScheduledMinute && curMin <= endMin+15 {
			due = append(due, acc)
		}
	}
	if dirty {
		_ = r.saveStateLocked(r.bgCtx)
	}
	r.mu.Unlock()

	if len(due) == 0 {
		return
	}

	logRec := WorkBuddyCheckinLogRecord{
		Date:          today,
		Timestamp:     now.UnixMilli(),
		Trigger:       "auto",
		TotalAccounts: len(due),
		Details:       make([]WorkBuddyCheckinAccountLog, 0, len(due)),
	}
	ctx, cancel := context.WithTimeout(r.bgCtx, 2*time.Minute)
	defer cancel()

	for _, acc := range due {
		label := nonEmptyOr(acc.Nickname, nonEmptyOr(acc.Email, acc.UID))
		entry := WorkBuddyCheckinAccountLog{
			AccountID: acc.ID,
			Label:     label,
			Time:      time.Now().Format("15:04:05"),
		}
		_, state, err := r.PerformWorkBuddyCheckin(ctx, acc.ID)
		if err != nil {
			entry.Status = "failed"
			entry.Message = err.Error()
			logRec.FailedCount++
		} else if strings.Contains(state.LastMessage, "已签到") || strings.Contains(strings.ToLower(state.LastMessage), "already") {
			entry.Status = "already_checked"
			entry.Credit = state.TodayCredit
			entry.Message = state.LastMessage
			logRec.AlreadyCheckedCount++
		} else if state.CheckedInToday {
			entry.Status = "success"
			entry.Credit = state.TodayCredit
			entry.Message = nonEmptyOr(state.LastMessage, "自动签到成功")
			logRec.SuccessCount++
		} else {
			entry.Status = "failed"
			entry.Message = nonEmptyOr(state.LastMessage, "自动签到未完成")
			logRec.FailedCount++
		}
		logRec.Details = append(logRec.Details, entry)

		r.mu.Lock()
		sc := r.state.CheckinSchedules[acc.ID]
		sc.Date = today
		sc.LastCheckedDate = today
		r.state.CheckinSchedules[acc.ID] = sc
		_ = r.saveStateLocked(r.bgCtx)
		r.mu.Unlock()
	}
	r.appendWorkBuddyCheckinLog(r.bgCtx, logRec)
}

func parseClockMinute(hhmm string, fallback int) int {
	var h, m int
	if _, err := fmt.Sscanf(strings.TrimSpace(hhmm), "%d:%d", &h, &m); err != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return fallback
	}
	return h*60 + m
}

func cryptoRandIntn(n int) int {
	if n <= 1 {
		return 0
	}
	var b [4]byte
	_, _ = rand.Read(b[:])
	return int(binary.BigEndian.Uint32(b[:]) % uint32(n))
}
