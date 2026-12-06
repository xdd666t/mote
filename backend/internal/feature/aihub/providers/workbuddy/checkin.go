package workbuddy

import (
	"context"
	"strings"
	"time"

	"mote/backend/internal/feature/aihub/hostenv"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

// PerformWorkBuddyCheckinAll 顺序或小批次为全部 WorkBuddy 账号执行每日签到，记录 30 天日志并推送实时进度。
func (d *Driver) PerformWorkBuddyCheckinAll(ctx context.Context, trigger string) (model.HubSnapshot, model.WorkBuddyCheckinLogRecord, error) {
	trig := strings.TrimSpace(trigger)
	if trig == "" {
		trig = "manual"
	}
	d.deps.Repo.RLock()
	accounts := append([]model.StoredWorkBuddyAccount(nil), d.deps.Repo.StateLocked().WorkBuddyAccounts...)
	d.deps.Repo.RUnlock()

	now := time.Now()
	logRec := model.WorkBuddyCheckinLogRecord{
		Date:          now.Format("2006-01-02"),
		Timestamp:     now.UnixMilli(),
		Trigger:       trig,
		TotalAccounts: len(accounts),
		Details:       make([]model.WorkBuddyCheckinAccountLog, 0, len(accounts)),
	}
	if len(accounts) == 0 {
		return d.deps.Host.Snapshot(), logRec, nil
	}

	taskID := "chk_" + model.RandomHex(4)
	d.deps.Host.BroadcastProgress(model.ProgressEvent{
		TaskID: taskID, Kind: "batch_checkin", Status: "running", Total: len(accounts),
	})

	for idx, acc := range accounts {
		if ctx.Err() != nil {
			break
		}
		label := model.NonEmptyOr(acc.Nickname, model.NonEmptyOr(acc.Email, acc.UID))
		entry := model.WorkBuddyCheckinAccountLog{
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
			if idx > 0 && !hostenv.SleepWithJitter(ctx, d.deps.Env.IsolatedHost, 1200, 2800) {
				break
			}
			_, state, err := d.PerformWorkBuddyCheckin(ctx, acc.ID)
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
				entry.Message = model.NonEmptyOr(state.LastMessage, "签到成功")
				logRec.SuccessCount++
			} else {
				entry.Status = "failed"
				entry.Message = model.NonEmptyOr(state.LastMessage, "签到未完成")
				logRec.FailedCount++
			}
		}
		logRec.Details = append(logRec.Details, entry)
		d.deps.Host.BroadcastProgress(model.ProgressEvent{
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

	d.appendWorkBuddyCheckinLog(ctx, logRec)
	d.deps.Host.BroadcastProgress(model.ProgressEvent{
		TaskID:    taskID,
		Kind:      "batch_checkin",
		Status:    "completed",
		Completed: len(accounts),
		Total:     len(accounts),
		Succeeded: logRec.SuccessCount + logRec.AlreadyCheckedCount,
		Failed:    logRec.FailedCount,
	})
	snap := d.deps.Host.Snapshot()
	d.deps.Host.BroadcastSnapshotWith(snap)
	return snap, logRec, nil
}

// ListWorkBuddyCheckinLogs 返回近 30 天的批量/自动签到日志（按时间倒序）。
func (d *Driver) ListWorkBuddyCheckinLogs() []model.WorkBuddyCheckinLogRecord {
	d.deps.Repo.RLock()
	out := make([]model.WorkBuddyCheckinLogRecord, len(d.deps.Repo.StateLocked().CheckinLogs))
	copy(out, d.deps.Repo.StateLocked().CheckinLogs)
	d.deps.Repo.RUnlock()
	return out
}

// ClearWorkBuddyCheckinLogs 清空历史签到日志。
func (d *Driver) ClearWorkBuddyCheckinLogs(ctx context.Context) error {
	d.deps.Repo.Lock()
	d.deps.Repo.StateLocked().CheckinLogs = make([]model.WorkBuddyCheckinLogRecord, 0)
	err := d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()
	return err
}

func (d *Driver) appendWorkBuddyCheckinLog(ctx context.Context, rec model.WorkBuddyCheckinLogRecord) {
	cutoff := time.Now().AddDate(0, 0, -maxCheckinLogDays).UnixMilli()
	d.deps.Repo.Lock()
	next := make([]model.WorkBuddyCheckinLogRecord, 0, len(d.deps.Repo.StateLocked().CheckinLogs)+1)
	next = append(next, rec)
	for _, old := range d.deps.Repo.StateLocked().CheckinLogs {
		if old.Timestamp >= cutoff && len(next) < 90 {
			next = append(next, old)
		}
	}
	d.deps.Repo.StateLocked().CheckinLogs = next
	_ = d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()
}

func (d *Driver) runDueAutoCheckins() {
	d.deps.Repo.Lock()
	cfg := d.deps.Repo.StateLocked().Settings.WorkBuddyAutoCheckin
	if !cfg.Enabled || len(d.deps.Repo.StateLocked().WorkBuddyAccounts) == 0 {
		d.deps.Repo.Unlock()
		return
	}
	now := time.Now()
	today := now.Format("2006-01-02")
	curMin := now.Hour()*60 + now.Minute()
	startMin := providers.ParseClockMinute(cfg.StartTime, 8*60+30)
	endMin := providers.ParseClockMinute(cfg.EndTime, 10*60+30)
	if endMin < startMin {
		endMin = startMin + 60
	}

	var due []model.StoredWorkBuddyAccount
	dirty := false
	for _, acc := range d.deps.Repo.StateLocked().WorkBuddyAccounts {
		sched, ok := d.deps.Repo.StateLocked().CheckinSchedules[acc.ID]
		if !ok || sched.Date != today {
			span := endMin - startMin
			offset := 0
			if span > 0 {
				offset = hostenv.CryptoRandIntn(span + 1)
			}
			sched = model.WBCheckinSchedule{
				Date:            today,
				ScheduledMinute: startMin + offset,
				LastCheckedDate: sched.LastCheckedDate,
			}
			d.deps.Repo.StateLocked().CheckinSchedules[acc.ID] = sched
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
		_ = d.deps.Repo.SaveLocked(d.deps.Host.BackgroundContext())
	}
	d.deps.Repo.Unlock()

	if len(due) == 0 {
		return
	}

	logRec := model.WorkBuddyCheckinLogRecord{
		Date:          today,
		Timestamp:     now.UnixMilli(),
		Trigger:       "auto",
		TotalAccounts: len(due),
		Details:       make([]model.WorkBuddyCheckinAccountLog, 0, len(due)),
	}
	ctx, cancel := context.WithTimeout(d.deps.Host.BackgroundContext(), 2*time.Minute)
	defer cancel()

	for _, acc := range due {
		label := model.NonEmptyOr(acc.Nickname, model.NonEmptyOr(acc.Email, acc.UID))
		entry := model.WorkBuddyCheckinAccountLog{
			AccountID: acc.ID,
			Label:     label,
			Time:      time.Now().Format("15:04:05"),
		}
		_, state, err := d.PerformWorkBuddyCheckin(ctx, acc.ID)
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
			entry.Message = model.NonEmptyOr(state.LastMessage, "自动签到成功")
			logRec.SuccessCount++
		} else {
			entry.Status = "failed"
			entry.Message = model.NonEmptyOr(state.LastMessage, "自动签到未完成")
			logRec.FailedCount++
		}
		logRec.Details = append(logRec.Details, entry)

		d.deps.Repo.Lock()
		sc := d.deps.Repo.StateLocked().CheckinSchedules[acc.ID]
		sc.Date = today
		sc.LastCheckedDate = today
		d.deps.Repo.StateLocked().CheckinSchedules[acc.ID] = sc
		_ = d.deps.Repo.SaveLocked(d.deps.Host.BackgroundContext())
		d.deps.Repo.Unlock()
	}
	d.appendWorkBuddyCheckinLog(d.deps.Host.BackgroundContext(), logRec)
}

