package aihub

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

func (r *Runtime) qoderSashRequest(ctx context.Context, acc storedQoderAccount, method, pathAndQuery string, body any) (int, []byte, storedQoderAccount, error) {
	ctx = r.withAccountProxy(ctx, PlatformQoder, acc.ID)
	ch := normalizeQoderChannel(acc.Channel)
	endpoint := r.qoderOpenAPIBase(ch)
	renewed := false
	for {
		accessTok := r.openSecret(acc.AccessTokenSealed)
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
		resp, err := r.httpClient.Do(req)
		if err != nil {
			return 0, nil, acc, err
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()

		if resp.StatusCode == http.StatusUnauthorized && !renewed {
			refreshTok := r.openSecret(acc.RefreshTokenSealed)
			if refreshTok == "" {
				return resp.StatusCode, raw, acc, errQoderUnauthorized
			}
			newAT, newRT, newExp, rErr := r.renewQoderDeviceToken(ctx, endpoint, accessTok, refreshTok)
			if rErr != nil {
				return resp.StatusCode, raw, acc, rErr
			}
			if s, e := r.sealSecret(newAT); e == nil {
				acc.AccessTokenSealed = s
			}
			if newRT != "" {
				if s, e := r.sealSecret(newRT); e == nil {
					acc.RefreshTokenSealed = s
				}
			}
			if newExp > 0 {
				acc.ExpiresAt = newExp
			}
			r.persistQoderAccountUpdate(ctx, acc)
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
		cid := firstString(m, "campaignId")
		if cid == "" {
			continue
		}
		c := qoderCampaign{
			CampaignID:  cid,
			CampaignKey: firstString(m, "campaignKey"),
			ActionType:  firstString(m, "actionType"),
			ClaimStatus: firstString(m, "claimStatus"),
		}
		if ben, ok := m["benefit"].(map[string]any); ok {
			if amt, ok := anyFloat(ben["amount"]); ok {
				c.Amount = amt
			}
			if val, ok := ben["validity"].(map[string]any); ok && firstString(val, "mode") == "RELATIVE_DAYS" {
				if d, ok := anyFloat(val["days"]); ok {
					c.ValidityDays = int64(d)
				}
			}
		}
		if c.Amount == 0 {
			if amt, ok := anyFloat(m["amount"]); ok {
				c.Amount = amt
			}
		}
		if endAt, ok := anyFloat(m["endAt"]); ok {
			c.EndAtSec = int64(endAt)
		}
		out = append(out, c)
	}
	return out, nil
}

func qoderStateFromCampaigns(list []qoderCampaign, forceClaimed bool) QoderCheckinState {
	var daily *qoderCampaign
	for i := range list {
		if strings.EqualFold(list[i].ActionType, "CLAIM_BENEFIT") {
			daily = &list[i]
			break
		}
	}
	if daily == nil {
		return QoderCheckinState{LastMessage: "当前没有可领取的签到活动"}
	}
	claimed := strings.EqualFold(daily.ClaimStatus, "CLAIMED")
	claimable := strings.EqualFold(daily.ClaimStatus, "CLAIMABLE")
	checkedIn := forceClaimed || claimed
	msg := "本周期可领取"
	if checkedIn {
		msg = "本周期已领取"
	} else if !claimable {
		msg = "当前状态：" + nonEmptyOr(daily.ClaimStatus, "不可领取")
	}
	st := QoderCheckinState{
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
func (r *Runtime) GetQoderCheckinStatus(ctx context.Context, accountID string) (HubSnapshot, QoderCheckinState, error) {
	acc, ok := r.findQoderAccount(accountID)
	if !ok {
		return r.Snapshot(), QoderCheckinState{}, fmt.Errorf("未找到 Qoder 账号: %s", accountID)
	}
	if normalizeQoderChannel(acc.Channel) != QoderChannelCN {
		return r.Snapshot(), QoderCheckinState{}, errors.New("仅国内版 Qoder CN 支持每日签到")
	}
	code, raw, _, err := r.qoderSashRequest(ctx, acc, http.MethodGet, qoderCampaignsPath+qoderCampaignsQuery, nil)
	if err != nil {
		return r.Snapshot(), QoderCheckinState{}, err
	}
	if code < 200 || code >= 300 {
		return r.Snapshot(), QoderCheckinState{}, fmt.Errorf("查询 Qoder 签到活动失败 (HTTP %d)", code)
	}
	list, err := parseQoderCampaigns(raw)
	if err != nil {
		return r.Snapshot(), QoderCheckinState{}, err
	}
	st := qoderStateFromCampaigns(list, false)
	r.saveQoderCheckinState(ctx, acc.ID, st)
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, st, nil
}

// PerformQoderCheckin 执行国内版 Qoder CN 活动签到领取（HTTP 409 视为幂等已领取）。
func (r *Runtime) PerformQoderCheckin(ctx context.Context, accountID string) (HubSnapshot, QoderCheckinState, error) {
	acc, ok := r.findQoderAccount(accountID)
	if !ok {
		return r.Snapshot(), QoderCheckinState{}, fmt.Errorf("未找到 Qoder 账号: %s", accountID)
	}
	if normalizeQoderChannel(acc.Channel) != QoderChannelCN {
		return r.Snapshot(), QoderCheckinState{}, errors.New("仅国内版 Qoder CN 支持每日签到")
	}
	code, raw, acc, err := r.qoderSashRequest(ctx, acc, http.MethodGet, qoderCampaignsPath+qoderCampaignsQuery, nil)
	if err != nil {
		return r.Snapshot(), QoderCheckinState{}, err
	}
	if code < 200 || code >= 300 {
		return r.Snapshot(), QoderCheckinState{}, fmt.Errorf("获取 Qoder 签到活动失败 (HTTP %d)", code)
	}
	list, err := parseQoderCampaigns(raw)
	if err != nil {
		return r.Snapshot(), QoderCheckinState{}, err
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
		r.saveQoderCheckinState(ctx, acc.ID, st)
		snap := r.Snapshot()
		r.broadcastSnapshotWith(snap)
		return snap, st, nil
	}

	claimPath := fmt.Sprintf("%s/%s/claim", qoderCampaignsPath, url.PathEscape(daily.CampaignID))
	cCode, cRaw, _, err := r.qoderSashRequest(ctx, acc, http.MethodPost, claimPath, map[string]any{})
	if err != nil {
		return r.Snapshot(), QoderCheckinState{}, err
	}
	if cCode == http.StatusConflict {
		st := qoderStateFromCampaigns(list, true)
		st.LastMessage = "本周期已领取"
		r.saveQoderCheckinState(ctx, acc.ID, st)
		snap := r.Snapshot()
		r.broadcastSnapshotWith(snap)
		return snap, st, nil
	}
	if cCode < 200 || cCode >= 300 {
		return r.Snapshot(), QoderCheckinState{}, fmt.Errorf("领取 Qoder 签到积分失败 (HTTP %d)", cCode)
	}
	var cBody map[string]any
	_ = json.Unmarshal(cRaw, &cBody)
	upStatus := strings.ToUpper(firstString(cBody, "status"))
	confirmed := upStatus == "CLAIMED" || upStatus == "SUCCESS" || cBody["success"] == true || cBody["replayed"] == true
	if !confirmed {
		return r.Snapshot(), QoderCheckinState{}, fmt.Errorf("领取签到积分未完成（上游状态 %s）", nonEmptyOr(upStatus, "未知"))
	}
	st := qoderStateFromCampaigns(list, true)
	st.LastMessage = fmt.Sprintf("签到成功！领取 %.0f 积分", st.Amount)
	if st.Amount <= 0 {
		st.LastMessage = "签到成功"
	}
	r.saveQoderCheckinState(ctx, acc.ID, st)
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, st, nil
}

func (r *Runtime) saveQoderCheckinState(ctx context.Context, accountID string, st QoderCheckinState) {
	r.mu.Lock()
	for i := range r.state.QoderAccounts {
		if r.state.QoderAccounts[i].ID == accountID {
			cp := st
			r.state.QoderAccounts[i].Checkin = &cp
			break
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
}

// PerformQoderCheckinAll 批量执行全部 Qoder CN 账号每日签到并记录 30 天日志。
func (r *Runtime) PerformQoderCheckinAll(ctx context.Context, trigger string) (HubSnapshot, PlatformCheckinLogRecord, error) {
	trig := nonEmptyOr(trigger, "manual")
	r.mu.RLock()
	var targets []storedQoderAccount
	for _, acc := range r.state.QoderAccounts {
		if normalizeQoderChannel(acc.Channel) == QoderChannelCN {
			targets = append(targets, acc)
		}
	}
	r.mu.RUnlock()

	now := time.Now()
	logRec := PlatformCheckinLogRecord{
		Date: now.Format("2006-01-02"), Timestamp: now.UnixMilli(), Trigger: trig,
		TotalAccounts: len(targets), Details: make([]WorkBuddyCheckinAccountLog, 0, len(targets)),
	}
	if len(targets) == 0 {
		return r.Snapshot(), logRec, nil
	}
	taskID := "chk_qd_" + randomHex(4)
	r.broadcastProgress(ProgressEvent{TaskID: taskID, Kind: "batch_checkin", Status: "running", Total: len(targets)})

	for idx, acc := range targets {
		if ctx.Err() != nil {
			break
		}
		label := nonEmptyOr(acc.DisplayName, nonEmptyOr(acc.Email, acc.UserID))
		entry := WorkBuddyCheckinAccountLog{AccountID: acc.ID, Label: label, Time: time.Now().Format("15:04:05")}
		if idx > 0 && !r.sleepWithJitter(ctx, 1200, 2600) {
			break
		}
		_, st, err := r.PerformQoderCheckin(ctx, acc.ID)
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
			entry.Message = nonEmptyOr(st.LastMessage, "签到成功")
			logRec.SuccessCount++
		} else {
			entry.Status = "failed"
			entry.Message = nonEmptyOr(st.LastMessage, "当前无可用签到活动")
			logRec.FailedCount++
		}
		logRec.Details = append(logRec.Details, entry)
		r.broadcastProgress(ProgressEvent{
			TaskID: taskID, Kind: "batch_checkin", Status: "running",
			Completed: idx + 1, Total: len(targets),
			Succeeded: logRec.SuccessCount + logRec.AlreadyCheckedCount,
			Failed:    logRec.FailedCount, CurrentLabel: label,
		})
	}
	r.appendQoderCheckinLog(ctx, logRec)
	r.broadcastProgress(ProgressEvent{
		TaskID: taskID, Kind: "batch_checkin", Status: "completed",
		Completed: len(targets), Total: len(targets),
		Succeeded: logRec.SuccessCount + logRec.AlreadyCheckedCount, Failed: logRec.FailedCount,
	})
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, logRec, nil
}

func (r *Runtime) ListQoderCheckinLogs() []PlatformCheckinLogRecord {
	r.mu.RLock()
	out := append([]PlatformCheckinLogRecord(nil), r.state.QoderCheckinLogs...)
	r.mu.RUnlock()
	return out
}

func (r *Runtime) ClearQoderCheckinLogs(ctx context.Context) error {
	r.mu.Lock()
	r.state.QoderCheckinLogs = make([]PlatformCheckinLogRecord, 0)
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	return err
}

func (r *Runtime) appendQoderCheckinLog(ctx context.Context, rec PlatformCheckinLogRecord) {
	cutoff := time.Now().AddDate(0, 0, -maxCheckinLogDays).UnixMilli()
	r.mu.Lock()
	next := make([]PlatformCheckinLogRecord, 0, len(r.state.QoderCheckinLogs)+1)
	next = append(next, rec)
	for _, old := range r.state.QoderCheckinLogs {
		if old.Timestamp >= cutoff && len(next) < 90 {
			next = append(next, old)
		}
	}
	r.state.QoderCheckinLogs = next
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
}

func (r *Runtime) runDueQoderAutoCheckins() {
	r.mu.Lock()
	cfg := r.state.Settings.QoderAutoCheckin
	if !cfg.Enabled || len(r.state.QoderAccounts) == 0 {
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
	if r.state.QoderCheckinSchedules == nil {
		r.state.QoderCheckinSchedules = map[string]wbCheckinSchedule{}
	}
	var due []storedQoderAccount
	dirty := false
	for _, acc := range r.state.QoderAccounts {
		if normalizeQoderChannel(acc.Channel) != QoderChannelCN {
			continue
		}
		sched, ok := r.state.QoderCheckinSchedules[acc.ID]
		if !ok || sched.Date != today {
			span := endMin - startMin
			offset := 0
			if span > 0 {
				offset = cryptoRandIntn(span + 1)
			}
			sched = wbCheckinSchedule{Date: today, ScheduledMinute: startMin + offset, LastCheckedDate: sched.LastCheckedDate}
			r.state.QoderCheckinSchedules[acc.ID] = sched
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
	logRec := PlatformCheckinLogRecord{
		Date: today, Timestamp: now.UnixMilli(), Trigger: "auto", TotalAccounts: len(due),
		Details: make([]WorkBuddyCheckinAccountLog, 0, len(due)),
	}
	ctx, cancel := context.WithTimeout(r.bgCtx, 2*time.Minute)
	defer cancel()
	for _, acc := range due {
		label := nonEmptyOr(acc.DisplayName, nonEmptyOr(acc.Email, acc.UserID))
		entry := WorkBuddyCheckinAccountLog{AccountID: acc.ID, Label: label, Time: time.Now().Format("15:04:05")}
		_, st, err := r.PerformQoderCheckin(ctx, acc.ID)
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
			entry.Message = nonEmptyOr(st.LastMessage, "自动签到成功")
			logRec.SuccessCount++
		} else {
			entry.Status = "failed"
			entry.Message = nonEmptyOr(st.LastMessage, "签到未完成")
			logRec.FailedCount++
		}
		logRec.Details = append(logRec.Details, entry)
		r.mu.Lock()
		sc := r.state.QoderCheckinSchedules[acc.ID]
		sc.Date = today
		sc.LastCheckedDate = today
		r.state.QoderCheckinSchedules[acc.ID] = sc
		_ = r.saveStateLocked(r.bgCtx)
		r.mu.Unlock()
	}
	r.appendQoderCheckinLog(r.bgCtx, logRec)
}
