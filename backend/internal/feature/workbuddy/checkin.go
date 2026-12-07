package workbuddy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
)

type wbCheckinSchedule struct {
	Date            string `json:"date"`
	ScheduledMinute int    `json:"scheduledMinute"`
	LastCheckedDate string `json:"lastCheckedDate,omitempty"`
}

func toSPICheckinState(c CheckinInfo) spi.CheckinState {
	return spi.CheckinState{
		CheckedInToday: c.CheckedInToday, Active: c.Active,
		LastCheckinAt: c.LastCheckinAt, LastMessage: c.LastMessage,
		Extra: hostenv.MustMarshalJSON(c),
	}
}

func (p *Plugin) fetchCheckinStatus(ctx context.Context, access, uid, entID, domain string) (CheckinInfo, error) {
	var lastErr error
	for _, path := range []string{"/v2/billing/meter/checkin-activity-status", "/v2/billing/meter/checkin-status"} {
		doc, err := p.postBilling(ctx, PartitionCN, path, map[string]any{}, access, uid, entID, domain)
		if err != nil {
			lastErr = err
			continue
		}
		if code, ok := hostenv.JSONInt64Field(doc, "code"); ok && code != 0 {
			lastErr = fmt.Errorf("%s code=%d", path, code)
			continue
		}
		data, _ := doc["data"].(map[string]any)
		if data == nil {
			continue
		}
		checked, _ := hostenv.ParseJSONBool(data, "today_checked_in", "todayCheckedIn")
		activeVal, hasActive := hostenv.ParseJSONBool(data, "active", "Active")
		if !hasActive {
			activeVal = true
		}
		st := CheckinInfo{CheckedInToday: checked, Active: activeVal}
		if v, ok := hostenv.JSONInt64Field(data, "streak_days", "streakDays"); ok {
			st.StreakDays = int(v)
		}
		if v, ok := hostenv.JSONInt64Field(data, "daily_credit", "dailyCredit"); ok {
			st.DailyCredit = v
		}
		if v, ok := hostenv.JSONInt64Field(data, "today_credit", "todayCredit"); ok {
			st.TodayCredit = v
		}
		if v, ok := hostenv.JSONInt64Field(data, "next_streak_day", "nextStreakDay"); ok {
			st.NextStreakDay = int(v)
		}
		if v, ok := hostenv.JSONInt64Field(data, "streak_bonus_credit", "streakBonusCredit"); ok {
			st.StreakBonusCredit = v
		}
		return st, nil
	}
	if lastErr == nil {
		lastErr = errors.New("查询签到状态失败")
	}
	return CheckinInfo{}, lastErr
}

func (p *Plugin) GetCheckinStatus(ctx context.Context, acc spi.StoredAccount) (spi.CheckinState, error) {
	if p.svc.Proxy != nil {
		ctx = p.svc.Proxy.WithAccountProxy(ctx, PlatformID, acc.ID)
	}
	pl := decodePayload(acc)
	if !specForPartition(pl.Partition).IsCN {
		return spi.CheckinState{Active: false, LastMessage: "WorkBuddy AI 国际版不支持每日签到"}, nil
	}
	creds := p.openCredentials(acc)
	st, err := p.fetchCheckinStatus(ctx, creds.AccessToken, pl.UID, strings.TrimSpace(pl.EnterpriseID), pl.Domain)
	if err != nil {
		return spi.CheckinState{}, err
	}
	pl.Checkin = &st
	_, _ = p.svc.Store.ApplyAccountMutation(ctx, acc.ID, spi.AccountMutation{Payload: hostenv.MustMarshalJSON(pl)})
	p.svc.Events.NotifyPlatformChanged(PlatformID)
	return toSPICheckinState(st), nil
}

func (p *Plugin) PerformCheckin(ctx context.Context, acc spi.StoredAccount) (spi.CheckinState, error) {
	if p.svc.Proxy != nil {
		ctx = p.svc.Proxy.WithAccountProxy(ctx, PlatformID, acc.ID)
	}
	pl := decodePayload(acc)
	if !specForPartition(pl.Partition).IsCN {
		return spi.CheckinState{}, errors.New("仅 WorkBuddy 国内版支持每日签到")
	}
	creds := p.openCredentials(acc)
	req, err := p.newRequestFor(ctx, PartitionCN, http.MethodPost, "/v2/billing/meter/daily-checkin", map[string]any{}, creds.AccessToken, pl.UID, strings.TrimSpace(pl.EnterpriseID), pl.Domain, false)
	if err != nil {
		return spi.CheckinState{}, err
	}
	resp, err := p.svc.Host.HTTPClient().Do(req)
	if err != nil {
		return spi.CheckinState{}, fmt.Errorf("请求 daily-checkin 失败: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	var doc map[string]any
	if err = json.Unmarshal(raw, &doc); err != nil {
		return spi.CheckinState{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return spi.CheckinState{}, fmt.Errorf("签到请求失败: %s", spi.NonEmptyOr(hostenv.FirstString(doc, "message", "msg"), fmt.Sprintf("HTTP %d", resp.StatusCode)))
	}
	code, _ := hostenv.JSONInt64Field(doc, "code")
	apiMsg := hostenv.FirstString(doc, "message", "msg")
	st := CheckinInfo{Active: true, LastCheckinAt: time.Now().UnixMilli()}
	if pl.Checkin != nil {
		st = *pl.Checkin
		st.LastCheckinAt = time.Now().UnixMilli()
	}
	if code != 0 {
		st.LastMessage = spi.NonEmptyOr(apiMsg, fmt.Sprintf("签到未完成 (code=%d)", code))
		if strings.Contains(st.LastMessage, "已签到") || strings.Contains(strings.ToLower(st.LastMessage), "already") {
			st.CheckedInToday = true
		}
	} else {
		data, _ := doc["data"].(map[string]any)
		st.CheckedInToday = true
		if streak, ok := hostenv.JSONInt64Field(data, "streak_days", "streakDays"); ok {
			st.StreakDays = int(streak)
		} else {
			st.StreakDays++
		}
		if credit, ok := hostenv.JSONInt64Field(data, "credit", "today_credit", "todayCredit"); ok {
			st.TodayCredit = credit
		}
		st.LastMessage = spi.NonEmptyOr(hostenv.FirstString(data, "message"), "今日签到成功")
	}
	pl.Checkin = &st
	_, _ = p.svc.Store.ApplyAccountMutation(ctx, acc.ID, spi.AccountMutation{Payload: hostenv.MustMarshalJSON(pl)})
	if code == 0 {
		_ = p.svc.Events.TriggerRefreshAccount(ctx, PlatformID, acc.ID, true)
	}
	p.svc.Events.NotifyPlatformChanged(PlatformID)
	return toSPICheckinState(st), nil
}

func (p *Plugin) PerformCheckinAll(ctx context.Context, trigger string) (spi.CheckinLogRecord, error) {
	trig := spi.NonEmptyOr(strings.TrimSpace(trigger), "manual")
	allAccs, err := p.svc.Store.ListAccounts(ctx)
	if err != nil {
		return spi.CheckinLogRecord{}, err
	}
	var accs []spi.StoredAccount
	for _, a := range allAccs {
		if specForPartition(decodePayload(a).Partition).IsCN {
			accs = append(accs, a)
		}
	}
	now := time.Now()
	today := now.Format("2006-01-02")
	rec := spi.CheckinLogRecord{
		ID: "chk_" + spi.RandomHex(5), Platform: PlatformID, Trigger: trig,
		Entries: make([]spi.CheckinAccountLog, 0, len(accs)), CreatedAt: now.UnixMilli(),
	}
	if len(accs) == 0 {
		return rec, nil
	}
	taskID := "chk_" + spi.RandomHex(4)
	p.svc.Events.BroadcastProgress(spi.ProgressEvent{TaskID: taskID, Kind: "batch_checkin", Platform: PlatformID, Status: "running", Total: len(accs)})

	for idx, acc := range accs {
		if ctx.Err() != nil {
			break
		}
		pl := decodePayload(acc)
		label := spi.NonEmptyOr(pl.Nickname, spi.NonEmptyOr(acc.DisplayName, spi.NonEmptyOr(acc.Identity, pl.UID)))
		ent := spi.CheckinAccountLog{AccountID: acc.ID, Label: label}
		if pl.Checkin != nil && pl.Checkin.CheckedInToday && pl.Checkin.LastCheckinAt > 0 && time.UnixMilli(pl.Checkin.LastCheckinAt).Format("2006-01-02") == today {
			ent.Status, ent.Message = "already", "今日已签到"
			rec.AlreadyCheckedCount++
		} else {
			if idx > 0 && !p.svc.Host.SleepWithJitter(ctx, 1200, 2800) {
				break
			}
			accCtx := ctx
			if p.svc.Proxy != nil {
				accCtx = p.svc.Proxy.WithAccountProxy(ctx, PlatformID, acc.ID)
			}
			st, cErr := p.PerformCheckin(accCtx, acc)
			if cErr != nil {
				ent.Status, ent.Message = "failed", cErr.Error()
				rec.FailedCount++
			} else if strings.Contains(st.LastMessage, "已签到") || strings.Contains(strings.ToLower(st.LastMessage), "already") {
				ent.Status, ent.Message = "already", st.LastMessage
				rec.AlreadyCheckedCount++
			} else if st.CheckedInToday {
				ent.Status, ent.Message = "ok", spi.NonEmptyOr(st.LastMessage, "签到成功")
				rec.SuccessCount++
			} else {
				ent.Status, ent.Message = "failed", spi.NonEmptyOr(st.LastMessage, "签到未完成")
				rec.FailedCount++
			}
		}
		rec.Entries = append(rec.Entries, ent)
		p.svc.Events.BroadcastProgress(spi.ProgressEvent{
			TaskID: taskID, Kind: "batch_checkin", Platform: PlatformID, Status: "running",
			Done: idx + 1, Total: len(accs), Succeeded: rec.SuccessCount + rec.AlreadyCheckedCount, Failed: rec.FailedCount, Label: label,
		})
	}
	_ = p.svc.Store.AppendCheckinLog(ctx, rec)
	p.svc.Events.BroadcastProgress(spi.ProgressEvent{
		TaskID: taskID, Kind: "batch_checkin", Platform: PlatformID, Status: "completed",
		Done: len(accs), Total: len(accs), Succeeded: rec.SuccessCount + rec.AlreadyCheckedCount, Failed: rec.FailedCount,
	})
	p.svc.Events.NotifyPlatformChanged(PlatformID)
	return rec, nil
}

func (p *Plugin) RunDueAutoCheckins(ctx context.Context) {
	cfg := p.loadSettings(ctx).AutoCheckin
	if !cfg.Enabled {
		return
	}
	accs, err := p.svc.Store.ListAccounts(ctx)
	if err != nil || len(accs) == 0 {
		return
	}
	schedules := map[string]wbCheckinSchedule{}
	if raw, err := p.svc.Store.GetCheckinSchedule(ctx); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &schedules)
	}
	now := time.Now()
	today := now.Format("2006-01-02")
	curMin := now.Hour()*60 + now.Minute()
	startMin := parseClockMinute(cfg.StartTime, 8*60+30)
	endMin := parseClockMinute(cfg.EndTime, 10*60+30)
	if endMin < startMin {
		endMin = startMin + 60
	}
	var due []spi.StoredAccount
	dirty := false
	for _, a := range accs {
		if !specForPartition(decodePayload(a).Partition).IsCN {
			continue
		}
		sc, ok := schedules[a.ID]
		if !ok || sc.Date != today {
			span := endMin - startMin
			off := 0
			if span > 0 {
				off = hostenv.CryptoRandIntn(span + 1)
			}
			sc = wbCheckinSchedule{Date: today, ScheduledMinute: startMin + off, LastCheckedDate: sc.LastCheckedDate}
			schedules[a.ID] = sc
			dirty = true
		}
		if sc.LastCheckedDate != today && curMin >= sc.ScheduledMinute && curMin <= endMin+15 {
			due = append(due, a)
		}
	}
	if dirty {
		_ = p.svc.Store.SaveCheckinSchedule(ctx, hostenv.MustMarshalJSON(schedules))
	}
	if len(due) == 0 {
		return
	}
	rec := spi.CheckinLogRecord{ID: "chk_" + spi.RandomHex(5), Platform: PlatformID, Trigger: "auto", CreatedAt: now.UnixMilli()}
	runCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	for _, a := range due {
		pl := decodePayload(a)
		label := spi.NonEmptyOr(pl.Nickname, spi.NonEmptyOr(a.DisplayName, a.Identity))
		st, cErr := p.PerformCheckin(runCtx, a)
		ent := spi.CheckinAccountLog{AccountID: a.ID, Label: label}
		if cErr != nil {
			ent.Status, ent.Message = "failed", cErr.Error()
			rec.FailedCount++
		} else if st.CheckedInToday {
			ent.Status, ent.Message = "ok", spi.NonEmptyOr(st.LastMessage, "自动签到成功")
			rec.SuccessCount++
		} else {
			ent.Status, ent.Message = "failed", spi.NonEmptyOr(st.LastMessage, "自动签到未完成")
			rec.FailedCount++
		}
		rec.Entries = append(rec.Entries, ent)
		sc := schedules[a.ID]
		sc.Date, sc.LastCheckedDate = today, today
		schedules[a.ID] = sc
	}
	_ = p.svc.Store.SaveCheckinSchedule(ctx, hostenv.MustMarshalJSON(schedules))
	_ = p.svc.Store.AppendCheckinLog(ctx, rec)
}

func parseClockMinute(hhmm string, fallback int) int {
	parts := strings.Split(strings.TrimSpace(hhmm), ":")
	if len(parts) != 2 {
		return fallback
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return fallback
	}
	return h*60 + m
}
