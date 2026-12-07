package codebuddy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
)

type checkinScheduleState struct {
	Date            string `json:"date"`
	LastCheckedDate string `json:"lastCheckedDate,omitempty"`
}

func toSPICheckinState(c CheckinInfo) spi.CheckinState {
	return spi.CheckinState{
		CheckedInToday: c.CheckedInToday,
		Active:         c.Active,
		LastCheckinAt:  c.LastCheckinAt,
		LastMessage:    c.LastMessage,
		Extra:          hostenv.MustMarshalJSON(c),
	}
}

func (p *Plugin) fetchCheckinStatus(ctx context.Context, pl Payload, accessToken string) (CheckinInfo, error) {
	if !specForPartition(pl.Partition).IsCN {
		return CheckinInfo{Active: false}, nil
	}
	body, _, err := p.postBillingMeter(ctx, pl, accessToken, "/v2/billing/meter/checkin-activity-status", map[string]any{})
	if err != nil {
		body, _, err = p.postBillingMeter(ctx, pl, accessToken, "/v2/billing/meter/checkin-status", map[string]any{})
		if err != nil {
			return CheckinInfo{}, err
		}
	}
	data, _ := body["data"].(map[string]any)
	checked, _ := hostenv.ParseJSONBool(data, "today_checked_in", "todayCheckedIn")
	active := true
	if a, hasA := hostenv.ParseJSONBool(data, "active", "Active"); hasA {
		active = a
	}
	streak, _ := hostenv.JSONInt64Field(data, "streak_days", "streakDays")
	daily, _ := hostenv.JSONInt64Field(data, "daily_credit", "dailyCredit")
	today, _ := hostenv.JSONInt64Field(data, "today_credit", "todayCredit")
	nextDay, _ := hostenv.JSONInt64Field(data, "next_streak_day", "nextStreakDay")
	bonus, _ := hostenv.JSONInt64Field(data, "streak_bonus_credit", "streakBonusCredit")
	return CheckinInfo{
		CheckedInToday:    checked,
		Active:            active,
		StreakDays:        streak,
		DailyCredit:       daily,
		TodayCredit:       today,
		NextStreakDay:     nextDay,
		StreakBonusCredit: bonus,
	}, nil
}

func (p *Plugin) GetCheckinStatus(ctx context.Context, acc spi.StoredAccount) (spi.CheckinState, error) {
	pl := decodePayload(acc)
	if !specForPartition(pl.Partition).IsCN {
		return spi.CheckinState{Active: false, LastMessage: "CodeBuddy 国际版不支持每日签到"}, nil
	}
	creds := p.openCredentials(acc)
	if creds.AccessToken == "" {
		return spi.CheckinState{}, errors.New("缺少 CodeBuddy CN 令牌")
	}
	info, err := p.fetchCheckinStatus(ctx, pl, creds.AccessToken)
	if err != nil {
		return spi.CheckinState{}, err
	}
	pl.Checkin = &info
	_, _ = p.svc.Store.ApplyAccountMutation(ctx, acc.ID, spi.AccountMutation{Payload: hostenv.MustMarshalJSON(pl)})
	return toSPICheckinState(info), nil
}

func (p *Plugin) PerformCheckin(ctx context.Context, acc spi.StoredAccount) (spi.CheckinState, error) {
	if p.svc.Proxy != nil {
		ctx = p.svc.Proxy.WithAccountProxy(ctx, PlatformID, acc.ID)
	}
	pl := decodePayload(acc)
	if !specForPartition(pl.Partition).IsCN {
		return spi.CheckinState{}, errors.New("仅 CodeBuddy CN（国内版）支持每日签到")
	}
	creds := p.openCredentials(acc)
	if creds.AccessToken == "" {
		return spi.CheckinState{}, errors.New("缺少 CodeBuddy CN 令牌，请先重新登录")
	}
	body, _, err := p.postBillingMeter(ctx, pl, creds.AccessToken, "/v2/billing/meter/daily-checkin", map[string]any{})
	nowMs := time.Now().UnixMilli()
	if err != nil {
		msg := err.Error()
		if strings.Contains(msg, "已签到") || strings.Contains(strings.ToLower(msg), "already") {
			info := CheckinInfo{CheckedInToday: true, Active: true, LastCheckinAt: nowMs, LastMessage: msg}
			pl.Checkin = &info
			_, _ = p.svc.Store.ApplyAccountMutation(ctx, acc.ID, spi.AccountMutation{Payload: hostenv.MustMarshalJSON(pl)})
			return toSPICheckinState(info), nil
		}
		return spi.CheckinState{}, err
	}
	data, _ := body["data"].(map[string]any)
	credit, _ := hostenv.JSONInt64Field(data, "credit", "today_credit")
	streak, _ := hostenv.JSONInt64Field(data, "streak_days", "streakDays")
	msg := hostenv.FirstString(data, "message")
	if msg == "" {
		if credit > 0 {
			msg = fmt.Sprintf("签到成功，获得 %d 积分", credit)
		} else {
			msg = "签到成功"
		}
	}
	info := CheckinInfo{
		CheckedInToday: true,
		Active:         true,
		StreakDays:     streak,
		TodayCredit:    credit,
		LastCheckinAt:  nowMs,
		LastMessage:    msg,
	}
	pl.Checkin = &info
	_, _ = p.svc.Store.ApplyAccountMutation(ctx, acc.ID, spi.AccountMutation{Payload: hostenv.MustMarshalJSON(pl)})
	p.svc.Events.NotifyPlatformChanged(PlatformID)
	return toSPICheckinState(info), nil
}

func (p *Plugin) PerformCheckinAll(ctx context.Context, trigger string) (spi.CheckinLogRecord, error) {
	accs, err := p.svc.Store.ListAccounts(ctx)
	if err != nil {
		return spi.CheckinLogRecord{}, err
	}
	var targets []spi.StoredAccount
	for _, acc := range accs {
		pl := decodePayload(acc)
		if specForPartition(pl.Partition).IsCN && !acc.RequiresReauth {
			targets = append(targets, acc)
		}
	}
	rec := spi.CheckinLogRecord{
		ID:        "chk_cb_" + spi.RandomHex(5),
		Platform:  PlatformID,
		Trigger:   spi.NonEmptyOr(strings.TrimSpace(trigger), "manual"),
		CreatedAt: time.Now().UnixMilli(),
	}
	if len(targets) == 0 {
		return rec, nil
	}
	taskID := "chk_cb_" + spi.RandomHex(4)
	p.svc.Events.BroadcastProgress(spi.ProgressEvent{
		TaskID: taskID, Kind: "batch_checkin", Platform: PlatformID, Status: "running", Total: len(targets),
	})
	for idx, acc := range targets {
		if ctx.Err() != nil {
			break
		}
		pl := decodePayload(acc)
		label := spi.NonEmptyOr(pl.Nickname, spi.NonEmptyOr(pl.Email, acc.Identity))
		if pl.Checkin != nil && pl.Checkin.CheckedInToday {
			rec.AlreadyCheckedCount++
			rec.Entries = append(rec.Entries, spi.CheckinAccountLog{
				AccountID: acc.ID, Label: label, Status: "already", Message: "今日已签",
			})
			continue
		}
		accCtx := ctx
		if p.svc.Proxy != nil {
			accCtx = p.svc.Proxy.WithAccountProxy(ctx, PlatformID, acc.ID)
		}
		st, cErr := p.PerformCheckin(accCtx, acc)
		ent := spi.CheckinAccountLog{AccountID: acc.ID, Label: label}
		if cErr != nil {
			rec.FailedCount++
			ent.Status, ent.Message = "failed", cErr.Error()
		} else if strings.Contains(st.LastMessage, "已签到") {
			rec.AlreadyCheckedCount++
			ent.Status, ent.Message = "already", st.LastMessage
		} else {
			rec.SuccessCount++
			ent.Status, ent.Message = "ok", spi.NonEmptyOr(st.LastMessage, "签到成功")
		}
		rec.Entries = append(rec.Entries, ent)
		p.svc.Events.BroadcastProgress(spi.ProgressEvent{
			TaskID: taskID, Kind: "batch_checkin", Platform: PlatformID, Status: "running",
			Done: idx + 1, Total: len(targets), Succeeded: rec.SuccessCount + rec.AlreadyCheckedCount, Failed: rec.FailedCount, Label: label,
		})
	}
	_ = p.svc.Store.AppendCheckinLog(ctx, rec)
	p.svc.Events.BroadcastProgress(spi.ProgressEvent{
		TaskID: taskID, Kind: "batch_checkin", Platform: PlatformID, Status: "completed",
		Done: len(targets), Total: len(targets), Succeeded: rec.SuccessCount + rec.AlreadyCheckedCount, Failed: rec.FailedCount,
	})
	p.svc.Events.NotifyPlatformChanged(PlatformID)
	return rec, nil
}

func (p *Plugin) RunDueAutoCheckins(ctx context.Context) {
	cfg := p.loadSettings(ctx).AutoCheckin
	if !cfg.Enabled {
		return
	}
	today := time.Now().Format("2006-01-02")
	var sched checkinScheduleState
	if raw, err := p.svc.Store.GetCheckinSchedule(ctx); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &sched)
	}
	if sched.LastCheckedDate == today {
		return
	}
	if !withinTimeWindow(time.Now(), cfg.StartTime, cfg.EndTime) {
		return
	}
	if _, err := p.PerformCheckinAll(ctx, "auto"); err == nil {
		sched.Date = today
		sched.LastCheckedDate = today
		_ = p.svc.Store.SaveCheckinSchedule(ctx, hostenv.MustMarshalJSON(sched))
	}
}

func withinTimeWindow(now time.Time, startHHMM, endHHMM string) bool {
	cur := now.Hour()*60 + now.Minute()
	start := parseHHMM(startHHMM, 8*60+30)
	end := parseHHMM(endHHMM, 10*60+30)
	if start <= end {
		return cur >= start && cur <= end
	}
	return cur >= start || cur <= end
}

func parseHHMM(s string, fallback int) int {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 2 {
		return fallback
	}
	var h, m int
	if _, err := fmt.Sscanf(parts[0], "%d", &h); err != nil {
		return fallback
	}
	if _, err := fmt.Sscanf(parts[1], "%d", &m); err != nil {
		return fallback
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return fallback
	}
	return h*60 + m
}
