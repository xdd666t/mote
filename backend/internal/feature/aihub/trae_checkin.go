package aihub

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	traeCheckinStatusPath = "/trae/api/v2/ug/checkin_credits/status"
	traeCheckinClaimPath  = "/trae/api/v2/ug/checkin_credits/claim"
)

type traeCheckinStatusResp struct {
	CheckedIn bool   `json:"checked_in"`
	Credits   int64  `json:"credits"`
	Code      int    `json:"code"`
	Enable    bool   `json:"enable"`
	Message   string `json:"message"`
}

type traeCheckinClaimResp struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func traeCheckinCodeMsg(code int, msg string) string {
	switch code {
	case 1001:
		return "会话失效，请重新刷新账号或重新登录"
	case 9074:
		return "签到被拒绝（账号风控限制）"
	default:
		if strings.TrimSpace(msg) != "" {
			return fmt.Sprintf("签到接口异常 (code=%d): %s", code, strings.TrimSpace(msg))
		}
		return fmt.Sprintf("签到接口异常 (code=%d)", code)
	}
}

func (r *Runtime) traeCheckinBaseURL() string {
	if r.traeCNAPIBase != "" {
		return strings.TrimRight(r.traeCNAPIBase, "/")
	}
	return traeAPIOriginCN
}

func (r *Runtime) callTraeCheckinAPI(ctx context.Context, path, accessTok, deviceID string) ([]byte, error) {
	body, _ := json.Marshal(map[string]any{"req_source": 1})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.traeCheckinBaseURL()+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://www.trae.cn")
	req.Header.Set("Referer", "https://www.trae.cn/")
	req.Header.Set("User-Agent", "Trae/1.0.0 mote-aihub")
	req.Header.Set("x-app-type", "trae")
	req.Header.Set("x-user-region", "cn")
	req.Header.Set("Authorization", "Cloud-IDE-JWT "+accessTok)
	if strings.TrimSpace(deviceID) != "" {
		req.Header.Set("x-device-id", strings.TrimSpace(deviceID))
	}
	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return raw, nil
}

func (r *Runtime) traeDeviceIDForAccount(acc storedTraeAccount) string {
	if m := r.unsealJSONMap(acc.AuthRawSealed); m != nil {
		if id := firstString(m, "deviceId", "device_id"); id != "" {
			return id
		}
		if di, ok := m["deviceInfo"].(map[string]any); ok {
			if id := firstString(di, "DeviceID"); id != "" {
				return id
			}
		}
	}
	return acc.ID
}

// GetTraeCheckinStatus 查询国内版 Trae CN 今日签到状态。
func (r *Runtime) GetTraeCheckinStatus(ctx context.Context, accountID string) (HubSnapshot, TraeCheckinState, error) {
	acc, ok := r.findTraeAccount(accountID)
	if !ok {
		return r.Snapshot(), TraeCheckinState{}, fmt.Errorf("未找到 Trae 账号: %s", accountID)
	}
	ctx = r.withAccountProxy(ctx, PlatformTrae, accountID)
	if !isTraeCNVariant(acc.Variant) {
		return r.Snapshot(), TraeCheckinState{}, errors.New("仅国内版 Trae CN / TRAE SOLO CN 支持每日签到")
	}
	accessTok := r.openSecret(acc.AccessTokenSealed)
	if accessTok == "" {
		return r.Snapshot(), TraeCheckinState{}, errors.New("Trae 账号缺少 accessToken")
	}
	raw, err := r.callTraeCheckinAPI(ctx, traeCheckinStatusPath, accessTok, r.traeDeviceIDForAccount(acc))
	if err != nil {
		return r.Snapshot(), TraeCheckinState{}, err
	}
	var parsed traeCheckinStatusResp
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return r.Snapshot(), TraeCheckinState{}, fmt.Errorf("解析 Trae 签到状态失败: %w", err)
	}
	if parsed.Code != 0 {
		return r.Snapshot(), TraeCheckinState{}, errors.New(traeCheckinCodeMsg(parsed.Code, parsed.Message))
	}
	msg := "今日未签到"
	if parsed.CheckedIn {
		msg = fmt.Sprintf("今日已签到 · 共 %d 积分", parsed.Credits)
	}
	state := TraeCheckinState{
		CheckedInToday: parsed.CheckedIn,
		Active:         parsed.Enable,
		TotalCredits:   parsed.Credits,
		LastMessage:    msg,
	}
	if parsed.CheckedIn {
		state.LastCheckinAt = time.Now().UnixMilli()
	}
	r.saveTraeCheckinState(ctx, acc.ID, state)
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, state, nil
}

// PerformTraeCheckin 执行国内版 Trae CN 每日签到（code 9095 幂等视为今日已签到）。
func (r *Runtime) PerformTraeCheckin(ctx context.Context, accountID string) (HubSnapshot, TraeCheckinState, error) {
	acc, ok := r.findTraeAccount(accountID)
	if !ok {
		return r.Snapshot(), TraeCheckinState{}, fmt.Errorf("未找到 Trae 账号: %s", accountID)
	}
	ctx = r.withAccountProxy(ctx, PlatformTrae, accountID)
	if !isTraeCNVariant(acc.Variant) {
		return r.Snapshot(), TraeCheckinState{}, errors.New("仅国内版 Trae CN / TRAE SOLO CN 支持每日签到")
	}
	accessTok := r.openSecret(acc.AccessTokenSealed)
	if accessTok == "" {
		return r.Snapshot(), TraeCheckinState{}, errors.New("Trae 账号缺少 accessToken")
	}
	devID := r.traeDeviceIDForAccount(acc)
	raw, err := r.callTraeCheckinAPI(ctx, traeCheckinClaimPath, accessTok, devID)
	if err != nil {
		return r.Snapshot(), TraeCheckinState{}, err
	}
	var claim traeCheckinClaimResp
	if err := json.Unmarshal(raw, &claim); err != nil {
		return r.Snapshot(), TraeCheckinState{}, fmt.Errorf("解析 Trae 签到领取响应失败: %w", err)
	}
	if claim.Code != 0 && claim.Code != 9095 {
		return r.Snapshot(), TraeCheckinState{}, errors.New(traeCheckinCodeMsg(claim.Code, claim.Message))
	}

	state := TraeCheckinState{
		CheckedInToday: true,
		Active:         true,
		LastCheckinAt:  time.Now().UnixMilli(),
		LastMessage:    "签到成功",
	}
	if claim.Code == 9095 {
		state.LastMessage = "今日已签到"
	}
	if sRaw, sErr := r.callTraeCheckinAPI(ctx, traeCheckinStatusPath, accessTok, devID); sErr == nil {
		var st traeCheckinStatusResp
		if json.Unmarshal(sRaw, &st) == nil && st.Code == 0 {
			state.TotalCredits = st.Credits
			state.Active = st.Enable || claim.Code == 9095
			if claim.Code == 0 {
				state.LastMessage = fmt.Sprintf("签到成功！当前共 %d 积分", st.Credits)
			} else {
				state.LastMessage = fmt.Sprintf("今日已签到 · 共 %d 积分", st.Credits)
			}
		}
	}
	r.saveTraeCheckinState(ctx, acc.ID, state)
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, state, nil
}

func (r *Runtime) saveTraeCheckinState(ctx context.Context, accountID string, st TraeCheckinState) {
	r.mu.Lock()
	for i := range r.state.TraeAccounts {
		if r.state.TraeAccounts[i].ID == accountID {
			cp := st
			r.state.TraeAccounts[i].Checkin = &cp
			break
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
}

// PerformTraeCheckinAll 为全部国内版 Trae CN 账号批量签到（按 userId 去重，避免 CN 与 SOLO CN 重复签到）。
func (r *Runtime) PerformTraeCheckinAll(ctx context.Context, trigger string) (HubSnapshot, PlatformCheckinLogRecord, error) {
	trig := nonEmptyOr(trigger, "manual")
	r.mu.RLock()
	var targets []storedTraeAccount
	seenUID := map[string]bool{}
	for _, acc := range r.state.TraeAccounts {
		if !isTraeCNVariant(acc.Variant) {
			continue
		}
		if acc.UserID != "" {
			if seenUID[acc.UserID] {
				continue
			}
			seenUID[acc.UserID] = true
		}
		targets = append(targets, acc)
	}
	r.mu.RUnlock()

	now := time.Now()
	logRec := PlatformCheckinLogRecord{
		Date:          now.Format("2006-01-02"),
		Timestamp:     now.UnixMilli(),
		Trigger:       trig,
		TotalAccounts: len(targets),
		Details:       make([]WorkBuddyCheckinAccountLog, 0, len(targets)),
	}
	if len(targets) == 0 {
		return r.Snapshot(), logRec, nil
	}
	taskID := "chk_tr_" + randomHex(4)
	r.broadcastProgress(ProgressEvent{TaskID: taskID, Kind: "batch_checkin", Status: "running", Total: len(targets)})

	for idx, acc := range targets {
		if ctx.Err() != nil {
			break
		}
		label := nonEmptyOr(acc.Nickname, nonEmptyOr(acc.Email, acc.UserID))
		entry := WorkBuddyCheckinAccountLog{AccountID: acc.ID, Label: label, Time: time.Now().Format("15:04:05")}
		if acc.Checkin != nil && acc.Checkin.CheckedInToday && acc.Checkin.LastCheckinAt > 0 &&
			time.UnixMilli(acc.Checkin.LastCheckinAt).Format("2006-01-02") == logRec.Date {
			entry.Status = "already_checked"
			entry.Credit = acc.Checkin.TotalCredits
			entry.Message = "今日已签到"
			logRec.AlreadyCheckedCount++
		} else {
			if idx > 0 && !r.sleepWithJitter(ctx, 1200, 2600) {
				break
			}
			_, st, err := r.PerformTraeCheckin(ctx, acc.ID)
			if err != nil {
				entry.Status = "failed"
				entry.Message = err.Error()
				logRec.FailedCount++
			} else if strings.Contains(st.LastMessage, "已签到") {
				entry.Status = "already_checked"
				entry.Credit = st.TotalCredits
				entry.Message = st.LastMessage
				logRec.AlreadyCheckedCount++
			} else {
				entry.Status = "success"
				entry.Credit = st.TotalCredits
				entry.Message = nonEmptyOr(st.LastMessage, "签到成功")
				logRec.SuccessCount++
			}
		}
		logRec.Details = append(logRec.Details, entry)
		r.broadcastProgress(ProgressEvent{
			TaskID: taskID, Kind: "batch_checkin", Status: "running",
			Completed: idx + 1, Total: len(targets),
			Succeeded: logRec.SuccessCount + logRec.AlreadyCheckedCount,
			Failed:    logRec.FailedCount, CurrentLabel: label,
		})
	}
	r.appendTraeCheckinLog(ctx, logRec)
	r.broadcastProgress(ProgressEvent{
		TaskID: taskID, Kind: "batch_checkin", Status: "completed",
		Completed: len(targets), Total: len(targets),
		Succeeded: logRec.SuccessCount + logRec.AlreadyCheckedCount, Failed: logRec.FailedCount,
	})
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, logRec, nil
}

func (r *Runtime) ListTraeCheckinLogs() []PlatformCheckinLogRecord {
	r.mu.RLock()
	out := append([]PlatformCheckinLogRecord(nil), r.state.TraeCheckinLogs...)
	r.mu.RUnlock()
	return out
}

func (r *Runtime) ClearTraeCheckinLogs(ctx context.Context) error {
	r.mu.Lock()
	r.state.TraeCheckinLogs = make([]PlatformCheckinLogRecord, 0)
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	return err
}

func (r *Runtime) appendTraeCheckinLog(ctx context.Context, rec PlatformCheckinLogRecord) {
	cutoff := time.Now().AddDate(0, 0, -maxCheckinLogDays).UnixMilli()
	r.mu.Lock()
	next := make([]PlatformCheckinLogRecord, 0, len(r.state.TraeCheckinLogs)+1)
	next = append(next, rec)
	for _, old := range r.state.TraeCheckinLogs {
		if old.Timestamp >= cutoff && len(next) < 90 {
			next = append(next, old)
		}
	}
	r.state.TraeCheckinLogs = next
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
}

func (r *Runtime) runDueTraeAutoCheckins() {
	r.mu.Lock()
	cfg := r.state.Settings.TraeAutoCheckin
	if !cfg.Enabled || len(r.state.TraeAccounts) == 0 {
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
	if r.state.TraeCheckinSchedules == nil {
		r.state.TraeCheckinSchedules = map[string]wbCheckinSchedule{}
	}
	var due []storedTraeAccount
	seenUID := map[string]bool{}
	dirty := false
	for _, acc := range r.state.TraeAccounts {
		if !isTraeCNVariant(acc.Variant) {
			continue
		}
		if acc.UserID != "" {
			if seenUID[acc.UserID] {
				continue
			}
			seenUID[acc.UserID] = true
		}
		sched, ok := r.state.TraeCheckinSchedules[acc.ID]
		if !ok || sched.Date != today {
			span := endMin - startMin
			offset := 0
			if span > 0 {
				offset = cryptoRandIntn(span + 1)
			}
			sched = wbCheckinSchedule{Date: today, ScheduledMinute: startMin + offset, LastCheckedDate: sched.LastCheckedDate}
			r.state.TraeCheckinSchedules[acc.ID] = sched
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
		label := nonEmptyOr(acc.Nickname, nonEmptyOr(acc.Email, acc.UserID))
		entry := WorkBuddyCheckinAccountLog{AccountID: acc.ID, Label: label, Time: time.Now().Format("15:04:05")}
		_, st, err := r.PerformTraeCheckin(ctx, acc.ID)
		if err != nil {
			entry.Status = "failed"
			entry.Message = err.Error()
			logRec.FailedCount++
		} else if strings.Contains(st.LastMessage, "已签到") {
			entry.Status = "already_checked"
			entry.Credit = st.TotalCredits
			entry.Message = st.LastMessage
			logRec.AlreadyCheckedCount++
		} else {
			entry.Status = "success"
			entry.Credit = st.TotalCredits
			entry.Message = nonEmptyOr(st.LastMessage, "自动签到成功")
			logRec.SuccessCount++
		}
		logRec.Details = append(logRec.Details, entry)
		r.mu.Lock()
		sc := r.state.TraeCheckinSchedules[acc.ID]
		sc.Date = today
		sc.LastCheckedDate = today
		r.state.TraeCheckinSchedules[acc.ID] = sc
		_ = r.saveStateLocked(r.bgCtx)
		r.mu.Unlock()
	}
	r.appendTraeCheckinLog(r.bgCtx, logRec)
}
