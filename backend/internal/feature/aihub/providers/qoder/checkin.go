package qoder

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"mote/backend/internal/feature/aihub/hostenv"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

const (
	qoderCampaignsPath  = "/sash/api/v1/me/campaigns"
	qoderCampaignsQuery = "?forceRefresh=true"
	qoderSashClientType = "10"
	qoderSashUserAgent  = "Qoder"
)

type qoderCampaign struct {
	CampaignID   string
	CampaignKey  string
	ActionType   string
	ClaimStatus  string
	Amount       float64
	ValidityDays int64
	EndAtSec     int64
}

func (d *Driver) qoderSashRequest(ctx context.Context, acc model.StoredQoderAccount, method, pathAndQuery string, body any) (int, []byte, model.StoredQoderAccount, error) {
	ctx = d.deps.Host.WithAccountProxy(ctx, model.PlatformQoder, acc.ID)
	ch := model.NormalizeQoderChannel(acc.Channel)
	endpoint := d.qoderOpenAPIBase(ch)
	renewed := false
	for {
		accessTok := d.deps.Env.OpenSecret(acc.AccessTokenSealed)
		if strings.TrimSpace(accessTok) == "" {
			return 0, nil, acc, errors.New("Qoder 账号缺少 accessToken")
		}
		var bodyReader io.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			bodyReader = bytes.NewReader(raw)
		}
		req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(endpoint, "/")+pathAndQuery, bodyReader)
		if err != nil {
			return 0, nil, acc, err
		}
		req.Header.Set("Authorization", "Bearer "+accessTok)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("cosy-clienttype", qoderSashClientType)
		req.Header.Set("User-Agent", qoderSashUserAgent)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := d.deps.Host.HTTPClient().Do(req)
		if err != nil {
			return 0, nil, acc, err
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()

		if resp.StatusCode == http.StatusUnauthorized && !renewed {
			refreshTok := d.deps.Env.OpenSecret(acc.RefreshTokenSealed)
			if refreshTok == "" {
				return resp.StatusCode, raw, acc, errQoderUnauthorized
			}
			newAT, newRT, newExp, rErr := d.renewQoderDeviceToken(ctx, endpoint, accessTok, refreshTok)
			if rErr != nil {
				return resp.StatusCode, raw, acc, rErr
			}
			if s, e := d.deps.Env.SealSecret(newAT); e == nil {
				acc.AccessTokenSealed = s
			}
			if newRT != "" {
				if s, e := d.deps.Env.SealSecret(newRT); e == nil {
					acc.RefreshTokenSealed = s
				}
			}
			if newExp > 0 {
				acc.ExpiresAt = newExp
			}
			d.persistQoderAccountUpdate(ctx, acc)
			renewed = true
			continue
		}
		return resp.StatusCode, raw, acc, nil
	}
}

func parseQoderCampaigns(raw []byte) ([]qoderCampaign, error) {
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	arr, _ := root["campaigns"].([]any)
	if arr == nil {
		if data, ok := root["data"].(map[string]any); ok {
			arr, _ = data["campaigns"].([]any)
		}
	}
	out := make([]qoderCampaign, 0, len(arr))
	for _, it := range arr {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		cid := providers.FirstString(m, "campaignId")
		if cid == "" {
			continue
		}
		c := qoderCampaign{
			CampaignID:  cid,
			CampaignKey: providers.FirstString(m, "campaignKey"),
			ActionType:  providers.FirstString(m, "actionType"),
			ClaimStatus: providers.FirstString(m, "claimStatus"),
		}
		if ben, ok := m["benefit"].(map[string]any); ok {
			if amt, ok := providers.AnyFloat(ben["amount"]); ok {
				c.Amount = amt
			}
			if val, ok := ben["validity"].(map[string]any); ok && providers.FirstString(val, "mode") == "RELATIVE_DAYS" {
				if d, ok := providers.AnyFloat(val["days"]); ok {
					c.ValidityDays = int64(d)
				}
			}
		}
		if c.Amount == 0 {
			if amt, ok := providers.AnyFloat(m["amount"]); ok {
				c.Amount = amt
			}
		}
		if endAt, ok := providers.AnyFloat(m["endAt"]); ok {
			c.EndAtSec = int64(endAt)
		}
		out = append(out, c)
	}
	return out, nil
}

func qoderStateFromCampaigns(list []qoderCampaign, forceClaimed bool) model.QoderCheckinState {
	var daily *qoderCampaign
	for i := range list {
		if strings.EqualFold(list[i].ActionType, "CLAIM_BENEFIT") {
			daily = &list[i]
			break
		}
	}
	if daily == nil {
		return model.QoderCheckinState{LastMessage: "当前没有可领取的签到活动"}
	}
	claimed := strings.EqualFold(daily.ClaimStatus, "CLAIMED")
	claimable := strings.EqualFold(daily.ClaimStatus, "CLAIMABLE")
	checkedIn := forceClaimed || claimed
	msg := "本周期可领取"
	if checkedIn {
		msg = "本周期已领取"
	} else if !claimable {
		msg = "当前状态：" + model.NonEmptyOr(daily.ClaimStatus, "不可领取")
	}
	st := model.QoderCheckinState{
		CheckedInToday: checkedIn,
		Active:         checkedIn || claimable,
		Amount:         daily.Amount,
		ValidityDays:   daily.ValidityDays,
		CampaignKey:    daily.CampaignKey,
		LastMessage:    msg,
	}
	if daily.EndAtSec > 0 {
		st.NextRefreshAt = daily.EndAtSec * 1000
	}
	if checkedIn {
		st.LastCheckinAt = time.Now().UnixMilli()
	}
	return st
}

// GetQoderCheckinStatus 查询国内版 Qoder CN 每日活动签到状态。
func (d *Driver) GetQoderCheckinStatus(ctx context.Context, accountID string) (model.HubSnapshot, model.QoderCheckinState, error) {
	acc, ok := d.deps.Repo.FindQoderAccount(accountID)
	if !ok {
		return d.deps.Host.Snapshot(), model.QoderCheckinState{}, fmt.Errorf("未找到 Qoder 账号: %s", accountID)
	}
	if model.NormalizeQoderChannel(acc.Channel) != model.QoderChannelCN {
		return d.deps.Host.Snapshot(), model.QoderCheckinState{}, errors.New("仅国内版 Qoder CN 支持每日签到")
	}
	code, raw, _, err := d.qoderSashRequest(ctx, acc, http.MethodGet, qoderCampaignsPath+qoderCampaignsQuery, nil)
	if err != nil {
		return d.deps.Host.Snapshot(), model.QoderCheckinState{}, err
	}
	if code < 200 || code >= 300 {
		return d.deps.Host.Snapshot(), model.QoderCheckinState{}, fmt.Errorf("查询 Qoder 签到活动失败 (HTTP %d)", code)
	}
	list, err := parseQoderCampaigns(raw)
	if err != nil {
		return d.deps.Host.Snapshot(), model.QoderCheckinState{}, err
	}
	st := qoderStateFromCampaigns(list, false)
	d.saveQoderCheckinState(ctx, acc.ID, st)
	snap := d.deps.Host.Snapshot()
	d.deps.Host.BroadcastSnapshotWith(snap)
	return snap, st, nil
}

// PerformQoderCheckin 执行国内版 Qoder CN 活动签到领取（HTTP 409 视为幂等已领取）。
func (d *Driver) PerformQoderCheckin(ctx context.Context, accountID string) (model.HubSnapshot, model.QoderCheckinState, error) {
	acc, ok := d.deps.Repo.FindQoderAccount(accountID)
	if !ok {
		return d.deps.Host.Snapshot(), model.QoderCheckinState{}, fmt.Errorf("未找到 Qoder 账号: %s", accountID)
	}
	if model.NormalizeQoderChannel(acc.Channel) != model.QoderChannelCN {
		return d.deps.Host.Snapshot(), model.QoderCheckinState{}, errors.New("仅国内版 Qoder CN 支持每日签到")
	}
	code, raw, acc, err := d.qoderSashRequest(ctx, acc, http.MethodGet, qoderCampaignsPath+qoderCampaignsQuery, nil)
	if err != nil {
		return d.deps.Host.Snapshot(), model.QoderCheckinState{}, err
	}
	if code < 200 || code >= 300 {
		return d.deps.Host.Snapshot(), model.QoderCheckinState{}, fmt.Errorf("获取 Qoder 签到活动失败 (HTTP %d)", code)
	}
	list, err := parseQoderCampaigns(raw)
	if err != nil {
		return d.deps.Host.Snapshot(), model.QoderCheckinState{}, err
	}
	var daily *qoderCampaign
	for i := range list {
		if strings.EqualFold(list[i].ActionType, "CLAIM_BENEFIT") {
			daily = &list[i]
			break
		}
	}
	if daily == nil || strings.EqualFold(daily.ClaimStatus, "CLAIMED") || !strings.EqualFold(daily.ClaimStatus, "CLAIMABLE") {
		st := qoderStateFromCampaigns(list, daily != nil && strings.EqualFold(daily.ClaimStatus, "CLAIMED"))
		d.saveQoderCheckinState(ctx, acc.ID, st)
		snap := d.deps.Host.Snapshot()
		d.deps.Host.BroadcastSnapshotWith(snap)
		return snap, st, nil
	}

	claimPath := fmt.Sprintf("%s/%s/claim", qoderCampaignsPath, url.PathEscape(daily.CampaignID))
	cCode, cRaw, _, err := d.qoderSashRequest(ctx, acc, http.MethodPost, claimPath, map[string]any{})
	if err != nil {
		return d.deps.Host.Snapshot(), model.QoderCheckinState{}, err
	}
	if cCode == http.StatusConflict {
		st := qoderStateFromCampaigns(list, true)
		st.LastMessage = "本周期已领取"
		d.saveQoderCheckinState(ctx, acc.ID, st)
		snap := d.deps.Host.Snapshot()
		d.deps.Host.BroadcastSnapshotWith(snap)
		return snap, st, nil
	}
	if cCode < 200 || cCode >= 300 {
		return d.deps.Host.Snapshot(), model.QoderCheckinState{}, fmt.Errorf("领取 Qoder 签到积分失败 (HTTP %d)", cCode)
	}
	var cBody map[string]any
	_ = json.Unmarshal(cRaw, &cBody)
	upStatus := strings.ToUpper(providers.FirstString(cBody, "status"))
	confirmed := upStatus == "CLAIMED" || upStatus == "SUCCESS" || cBody["success"] == true || cBody["replayed"] == true
	if !confirmed {
		return d.deps.Host.Snapshot(), model.QoderCheckinState{}, fmt.Errorf("领取签到积分未完成（上游状态 %s）", model.NonEmptyOr(upStatus, "未知"))
	}
	st := qoderStateFromCampaigns(list, true)
	st.LastMessage = fmt.Sprintf("签到成功！领取 %.0f 积分", st.Amount)
	if st.Amount <= 0 {
		st.LastMessage = "签到成功"
	}
	d.saveQoderCheckinState(ctx, acc.ID, st)
	snap := d.deps.Host.Snapshot()
	d.deps.Host.BroadcastSnapshotWith(snap)
	return snap, st, nil
}

func (d *Driver) saveQoderCheckinState(ctx context.Context, accountID string, st model.QoderCheckinState) {
	d.deps.Repo.Lock()
	for i := range d.deps.Repo.StateLocked().QoderAccounts {
		if d.deps.Repo.StateLocked().QoderAccounts[i].ID == accountID {
			cp := st
			d.deps.Repo.StateLocked().QoderAccounts[i].Checkin = &cp
			break
		}
	}
	_ = d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()
}

// PerformQoderCheckinAll 批量执行全部 Qoder CN 账号每日签到并记录 30 天日志。
func (d *Driver) PerformQoderCheckinAll(ctx context.Context, trigger string) (model.HubSnapshot, model.PlatformCheckinLogRecord, error) {
	trig := model.NonEmptyOr(trigger, "manual")
	d.deps.Repo.RLock()
	var targets []model.StoredQoderAccount
	for _, acc := range d.deps.Repo.StateLocked().QoderAccounts {
		if model.NormalizeQoderChannel(acc.Channel) == model.QoderChannelCN {
			targets = append(targets, acc)
		}
	}
	d.deps.Repo.RUnlock()

	now := time.Now()
	logRec := model.PlatformCheckinLogRecord{
		Date: now.Format("2006-01-02"), Timestamp: now.UnixMilli(), Trigger: trig,
		TotalAccounts: len(targets), Details: make([]model.WorkBuddyCheckinAccountLog, 0, len(targets)),
	}
	if len(targets) == 0 {
		return d.deps.Host.Snapshot(), logRec, nil
	}
	taskID := "chk_qd_" + model.RandomHex(4)
	d.deps.Host.BroadcastProgress(model.ProgressEvent{TaskID: taskID, Kind: "batch_checkin", Status: "running", Total: len(targets)})

	for idx, acc := range targets {
		if ctx.Err() != nil {
			break
		}
		label := model.NonEmptyOr(acc.DisplayName, model.NonEmptyOr(acc.Email, acc.UserID))
		entry := model.WorkBuddyCheckinAccountLog{AccountID: acc.ID, Label: label, Time: time.Now().Format("15:04:05")}
		if idx > 0 && !hostenv.SleepWithJitter(ctx, d.deps.Env.IsolatedHost, 1200, 2600) {
			break
		}
		_, st, err := d.PerformQoderCheckin(ctx, acc.ID)
		if err != nil {
			entry.Status = "failed"
			entry.Message = err.Error()
			logRec.FailedCount++
		} else if strings.Contains(st.LastMessage, "已领取") {
			entry.Status = "already_checked"
			entry.Credit = int64(st.Amount)
			entry.Message = st.LastMessage
			logRec.AlreadyCheckedCount++
		} else if st.CheckedInToday {
			entry.Status = "success"
			entry.Credit = int64(st.Amount)
			entry.Message = model.NonEmptyOr(st.LastMessage, "签到成功")
			logRec.SuccessCount++
		} else {
			entry.Status = "failed"
			entry.Message = model.NonEmptyOr(st.LastMessage, "当前无可用签到活动")
			logRec.FailedCount++
		}
		logRec.Details = append(logRec.Details, entry)
		d.deps.Host.BroadcastProgress(model.ProgressEvent{
			TaskID: taskID, Kind: "batch_checkin", Status: "running",
			Completed: idx + 1, Total: len(targets),
			Succeeded: logRec.SuccessCount + logRec.AlreadyCheckedCount,
			Failed:    logRec.FailedCount, CurrentLabel: label,
		})
	}
	d.appendQoderCheckinLog(ctx, logRec)
	d.deps.Host.BroadcastProgress(model.ProgressEvent{
		TaskID: taskID, Kind: "batch_checkin", Status: "completed",
		Completed: len(targets), Total: len(targets),
		Succeeded: logRec.SuccessCount + logRec.AlreadyCheckedCount, Failed: logRec.FailedCount,
	})
	snap := d.deps.Host.Snapshot()
	d.deps.Host.BroadcastSnapshotWith(snap)
	return snap, logRec, nil
}

func (d *Driver) ListQoderCheckinLogs() []model.PlatformCheckinLogRecord {
	d.deps.Repo.RLock()
	out := append([]model.PlatformCheckinLogRecord(nil), d.deps.Repo.StateLocked().QoderCheckinLogs...)
	d.deps.Repo.RUnlock()
	return out
}

func (d *Driver) ClearQoderCheckinLogs(ctx context.Context) error {
	d.deps.Repo.Lock()
	d.deps.Repo.StateLocked().QoderCheckinLogs = make([]model.PlatformCheckinLogRecord, 0)
	err := d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()
	return err
}

func (d *Driver) appendQoderCheckinLog(ctx context.Context, rec model.PlatformCheckinLogRecord) {
	cutoff := time.Now().AddDate(0, 0, -maxCheckinLogDays).UnixMilli()
	d.deps.Repo.Lock()
	next := make([]model.PlatformCheckinLogRecord, 0, len(d.deps.Repo.StateLocked().QoderCheckinLogs)+1)
	next = append(next, rec)
	for _, old := range d.deps.Repo.StateLocked().QoderCheckinLogs {
		if old.Timestamp >= cutoff && len(next) < 90 {
			next = append(next, old)
		}
	}
	d.deps.Repo.StateLocked().QoderCheckinLogs = next
	_ = d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()
}

func (d *Driver) runDueQoderAutoCheckins() {
	d.deps.Repo.Lock()
	cfg := d.deps.Repo.StateLocked().Settings.QoderAutoCheckin
	if !cfg.Enabled || len(d.deps.Repo.StateLocked().QoderAccounts) == 0 {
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
	if d.deps.Repo.StateLocked().QoderCheckinSchedules == nil {
		d.deps.Repo.StateLocked().QoderCheckinSchedules = map[string]model.WBCheckinSchedule{}
	}
	var due []model.StoredQoderAccount
	dirty := false
	for _, acc := range d.deps.Repo.StateLocked().QoderAccounts {
		if model.NormalizeQoderChannel(acc.Channel) != model.QoderChannelCN {
			continue
		}
		sched, ok := d.deps.Repo.StateLocked().QoderCheckinSchedules[acc.ID]
		if !ok || sched.Date != today {
			span := endMin - startMin
			offset := 0
			if span > 0 {
				offset = hostenv.CryptoRandIntn(span + 1)
			}
			sched = model.WBCheckinSchedule{Date: today, ScheduledMinute: startMin + offset, LastCheckedDate: sched.LastCheckedDate}
			d.deps.Repo.StateLocked().QoderCheckinSchedules[acc.ID] = sched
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
	logRec := model.PlatformCheckinLogRecord{
		Date: today, Timestamp: now.UnixMilli(), Trigger: "auto", TotalAccounts: len(due),
		Details: make([]model.WorkBuddyCheckinAccountLog, 0, len(due)),
	}
	ctx, cancel := context.WithTimeout(d.deps.Host.BackgroundContext(), 2*time.Minute)
	defer cancel()
	for _, acc := range due {
		label := model.NonEmptyOr(acc.DisplayName, model.NonEmptyOr(acc.Email, acc.UserID))
		entry := model.WorkBuddyCheckinAccountLog{AccountID: acc.ID, Label: label, Time: time.Now().Format("15:04:05")}
		_, st, err := d.PerformQoderCheckin(ctx, acc.ID)
		if err != nil {
			entry.Status = "failed"
			entry.Message = err.Error()
			logRec.FailedCount++
		} else if strings.Contains(st.LastMessage, "已领取") {
			entry.Status = "already_checked"
			entry.Credit = int64(st.Amount)
			entry.Message = st.LastMessage
			logRec.AlreadyCheckedCount++
		} else if st.CheckedInToday {
			entry.Status = "success"
			entry.Credit = int64(st.Amount)
			entry.Message = model.NonEmptyOr(st.LastMessage, "自动签到成功")
			logRec.SuccessCount++
		} else {
			entry.Status = "failed"
			entry.Message = model.NonEmptyOr(st.LastMessage, "签到未完成")
			logRec.FailedCount++
		}
		logRec.Details = append(logRec.Details, entry)
		d.deps.Repo.Lock()
		sc := d.deps.Repo.StateLocked().QoderCheckinSchedules[acc.ID]
		sc.Date = today
		sc.LastCheckedDate = today
		d.deps.Repo.StateLocked().QoderCheckinSchedules[acc.ID] = sc
		_ = d.deps.Repo.SaveLocked(d.deps.Host.BackgroundContext())
		d.deps.Repo.Unlock()
	}
	d.appendQoderCheckinLog(d.deps.Host.BackgroundContext(), logRec)
}
