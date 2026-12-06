package trae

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

	"mote/backend/internal/feature/aihub/hostenv"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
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

func (d *Driver) traeCheckinBaseURL() string {
	if d.CNAPIBase != "" {
		return strings.TrimRight(d.CNAPIBase, "/")
	}
	return traeAPIOriginCN
}

func (d *Driver) callTraeCheckinAPI(ctx context.Context, path, accessTok, deviceID string) ([]byte, error) {
	body, _ := json.Marshal(map[string]any{"req_source": 1})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.traeCheckinBaseURL()+path, bytes.NewReader(body))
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
	resp, err := d.deps.Host.HTTPClient().Do(req)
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

func (d *Driver) traeDeviceIDForAccount(acc model.StoredTraeAccount) string {
	if m := providers.UnsealJSONMap(d.deps.Env, acc.AuthRawSealed); m != nil {
		if id := providers.FirstString(m, "deviceId", "device_id"); id != "" {
			return id
		}
		if di, ok := m["deviceInfo"].(map[string]any); ok {
			if id := providers.FirstString(di, "DeviceID"); id != "" {
				return id
			}
		}
	}
	return acc.ID
}

// GetTraeCheckinStatus 查询国内版 Trae CN 今日签到状态。
func (d *Driver) GetTraeCheckinStatus(ctx context.Context, accountID string) (model.HubSnapshot, model.TraeCheckinState, error) {
	acc, ok := d.deps.Repo.FindTraeAccount(accountID)
	if !ok {
		return d.deps.Host.Snapshot(), model.TraeCheckinState{}, fmt.Errorf("未找到 Trae 账号: %s", accountID)
	}
	ctx = d.deps.Host.WithAccountProxy(ctx, model.PlatformTrae, accountID)
	if !model.IsTraeCNVariant(acc.Variant) {
		return d.deps.Host.Snapshot(), model.TraeCheckinState{}, errors.New("仅国内版 Trae CN / TRAE SOLO CN 支持每日签到")
	}
	accessTok := d.deps.Env.OpenSecret(acc.AccessTokenSealed)
	if accessTok == "" {
		return d.deps.Host.Snapshot(), model.TraeCheckinState{}, errors.New("Trae 账号缺少 accessToken")
	}
	raw, err := d.callTraeCheckinAPI(ctx, traeCheckinStatusPath, accessTok, d.traeDeviceIDForAccount(acc))
	if err != nil {
		return d.deps.Host.Snapshot(), model.TraeCheckinState{}, err
	}
	var parsed traeCheckinStatusResp
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return d.deps.Host.Snapshot(), model.TraeCheckinState{}, fmt.Errorf("解析 Trae 签到状态失败: %w", err)
	}
	if parsed.Code != 0 {
		return d.deps.Host.Snapshot(), model.TraeCheckinState{}, errors.New(traeCheckinCodeMsg(parsed.Code, parsed.Message))
	}
	msg := "今日未签到"
	if parsed.CheckedIn {
		msg = fmt.Sprintf("今日已签到 · 共 %d 积分", parsed.Credits)
	}
	state := model.TraeCheckinState{
		CheckedInToday: parsed.CheckedIn,
		Active:         parsed.Enable,
		TotalCredits:   parsed.Credits,
		LastMessage:    msg,
	}
	if parsed.CheckedIn {
		state.LastCheckinAt = time.Now().UnixMilli()
	}
	d.saveTraeCheckinState(ctx, acc.ID, state)
	snap := d.deps.Host.Snapshot()
	d.deps.Host.BroadcastSnapshotWith(snap)
	return snap, state, nil
}

// PerformTraeCheckin 执行国内版 Trae CN 每日签到（code 9095 幂等视为今日已签到）。
func (d *Driver) PerformTraeCheckin(ctx context.Context, accountID string) (model.HubSnapshot, model.TraeCheckinState, error) {
	acc, ok := d.deps.Repo.FindTraeAccount(accountID)
	if !ok {
		return d.deps.Host.Snapshot(), model.TraeCheckinState{}, fmt.Errorf("未找到 Trae 账号: %s", accountID)
	}
	ctx = d.deps.Host.WithAccountProxy(ctx, model.PlatformTrae, accountID)
	if !model.IsTraeCNVariant(acc.Variant) {
		return d.deps.Host.Snapshot(), model.TraeCheckinState{}, errors.New("仅国内版 Trae CN / TRAE SOLO CN 支持每日签到")
	}
	accessTok := d.deps.Env.OpenSecret(acc.AccessTokenSealed)
	if accessTok == "" {
		return d.deps.Host.Snapshot(), model.TraeCheckinState{}, errors.New("Trae 账号缺少 accessToken")
	}
	devID := d.traeDeviceIDForAccount(acc)
	raw, err := d.callTraeCheckinAPI(ctx, traeCheckinClaimPath, accessTok, devID)
	if err != nil {
		return d.deps.Host.Snapshot(), model.TraeCheckinState{}, err
	}
	var claim traeCheckinClaimResp
	if err := json.Unmarshal(raw, &claim); err != nil {
		return d.deps.Host.Snapshot(), model.TraeCheckinState{}, fmt.Errorf("解析 Trae 签到领取响应失败: %w", err)
	}
	if claim.Code != 0 && claim.Code != 9095 {
		return d.deps.Host.Snapshot(), model.TraeCheckinState{}, errors.New(traeCheckinCodeMsg(claim.Code, claim.Message))
	}

	state := model.TraeCheckinState{
		CheckedInToday: true,
		Active:         true,
		LastCheckinAt:  time.Now().UnixMilli(),
		LastMessage:    "签到成功",
	}
	if claim.Code == 9095 {
		state.LastMessage = "今日已签到"
	}
	if sRaw, sErr := d.callTraeCheckinAPI(ctx, traeCheckinStatusPath, accessTok, devID); sErr == nil {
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
	d.saveTraeCheckinState(ctx, acc.ID, state)
	snap := d.deps.Host.Snapshot()
	d.deps.Host.BroadcastSnapshotWith(snap)
	return snap, state, nil
}

func (d *Driver) saveTraeCheckinState(ctx context.Context, accountID string, st model.TraeCheckinState) {
	d.deps.Repo.Lock()
	for i := range d.deps.Repo.StateLocked().TraeAccounts {
		if d.deps.Repo.StateLocked().TraeAccounts[i].ID == accountID {
			cp := st
			d.deps.Repo.StateLocked().TraeAccounts[i].Checkin = &cp
			break
		}
	}
	_ = d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()
}

// PerformTraeCheckinAll 为全部国内版 Trae CN 账号批量签到（按 userId 去重，避免 CN 与 SOLO CN 重复签到）。
func (d *Driver) PerformTraeCheckinAll(ctx context.Context, trigger string) (model.HubSnapshot, model.PlatformCheckinLogRecord, error) {
	trig := model.NonEmptyOr(trigger, "manual")
	d.deps.Repo.RLock()
	var targets []model.StoredTraeAccount
	seenUID := map[string]bool{}
	for _, acc := range d.deps.Repo.StateLocked().TraeAccounts {
		if !model.IsTraeCNVariant(acc.Variant) {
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
	d.deps.Repo.RUnlock()

	now := time.Now()
	logRec := model.PlatformCheckinLogRecord{
		Date:          now.Format("2006-01-02"),
		Timestamp:     now.UnixMilli(),
		Trigger:       trig,
		TotalAccounts: len(targets),
		Details:       make([]model.WorkBuddyCheckinAccountLog, 0, len(targets)),
	}
	if len(targets) == 0 {
		return d.deps.Host.Snapshot(), logRec, nil
	}
	taskID := "chk_tr_" + model.RandomHex(4)
	d.deps.Host.BroadcastProgress(model.ProgressEvent{TaskID: taskID, Kind: "batch_checkin", Status: "running", Total: len(targets)})

	for idx, acc := range targets {
		if ctx.Err() != nil {
			break
		}
		label := model.NonEmptyOr(acc.Nickname, model.NonEmptyOr(acc.Email, acc.UserID))
		entry := model.WorkBuddyCheckinAccountLog{AccountID: acc.ID, Label: label, Time: time.Now().Format("15:04:05")}
		if acc.Checkin != nil && acc.Checkin.CheckedInToday && acc.Checkin.LastCheckinAt > 0 &&
			time.UnixMilli(acc.Checkin.LastCheckinAt).Format("2006-01-02") == logRec.Date {
			entry.Status = "already_checked"
			entry.Credit = acc.Checkin.TotalCredits
			entry.Message = "今日已签到"
			logRec.AlreadyCheckedCount++
		} else {
			if idx > 0 && !hostenv.SleepWithJitter(ctx, d.deps.Env.IsolatedHost, 1200, 2600) {
				break
			}
			_, st, err := d.PerformTraeCheckin(ctx, acc.ID)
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
				entry.Message = model.NonEmptyOr(st.LastMessage, "签到成功")
				logRec.SuccessCount++
			}
		}
		logRec.Details = append(logRec.Details, entry)
		d.deps.Host.BroadcastProgress(model.ProgressEvent{
			TaskID: taskID, Kind: "batch_checkin", Status: "running",
			Completed: idx + 1, Total: len(targets),
			Succeeded: logRec.SuccessCount + logRec.AlreadyCheckedCount,
			Failed:    logRec.FailedCount, CurrentLabel: label,
		})
	}
	d.appendTraeCheckinLog(ctx, logRec)
	d.deps.Host.BroadcastProgress(model.ProgressEvent{
		TaskID: taskID, Kind: "batch_checkin", Status: "completed",
		Completed: len(targets), Total: len(targets),
		Succeeded: logRec.SuccessCount + logRec.AlreadyCheckedCount, Failed: logRec.FailedCount,
	})
	snap := d.deps.Host.Snapshot()
	d.deps.Host.BroadcastSnapshotWith(snap)
	return snap, logRec, nil
}

func (d *Driver) ListTraeCheckinLogs() []model.PlatformCheckinLogRecord {
	d.deps.Repo.RLock()
	out := append([]model.PlatformCheckinLogRecord(nil), d.deps.Repo.StateLocked().TraeCheckinLogs...)
	d.deps.Repo.RUnlock()
	return out
}

func (d *Driver) ClearTraeCheckinLogs(ctx context.Context) error {
	d.deps.Repo.Lock()
	d.deps.Repo.StateLocked().TraeCheckinLogs = make([]model.PlatformCheckinLogRecord, 0)
	err := d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()
	return err
}

func (d *Driver) appendTraeCheckinLog(ctx context.Context, rec model.PlatformCheckinLogRecord) {
	cutoff := time.Now().AddDate(0, 0, -maxCheckinLogDays).UnixMilli()
	d.deps.Repo.Lock()
	next := make([]model.PlatformCheckinLogRecord, 0, len(d.deps.Repo.StateLocked().TraeCheckinLogs)+1)
	next = append(next, rec)
	for _, old := range d.deps.Repo.StateLocked().TraeCheckinLogs {
		if old.Timestamp >= cutoff && len(next) < 90 {
			next = append(next, old)
		}
	}
	d.deps.Repo.StateLocked().TraeCheckinLogs = next
	_ = d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()
}

func (d *Driver) runDueTraeAutoCheckins() {
	d.deps.Repo.Lock()
	cfg := d.deps.Repo.StateLocked().Settings.TraeAutoCheckin
	if !cfg.Enabled || len(d.deps.Repo.StateLocked().TraeAccounts) == 0 {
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
	if d.deps.Repo.StateLocked().TraeCheckinSchedules == nil {
		d.deps.Repo.StateLocked().TraeCheckinSchedules = map[string]model.WBCheckinSchedule{}
	}
	var due []model.StoredTraeAccount
	seenUID := map[string]bool{}
	dirty := false
	for _, acc := range d.deps.Repo.StateLocked().TraeAccounts {
		if !model.IsTraeCNVariant(acc.Variant) {
			continue
		}
		if acc.UserID != "" {
			if seenUID[acc.UserID] {
				continue
			}
			seenUID[acc.UserID] = true
		}
		sched, ok := d.deps.Repo.StateLocked().TraeCheckinSchedules[acc.ID]
		if !ok || sched.Date != today {
			span := endMin - startMin
			offset := 0
			if span > 0 {
				offset = hostenv.CryptoRandIntn(span + 1)
			}
			sched = model.WBCheckinSchedule{Date: today, ScheduledMinute: startMin + offset, LastCheckedDate: sched.LastCheckedDate}
			d.deps.Repo.StateLocked().TraeCheckinSchedules[acc.ID] = sched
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
		label := model.NonEmptyOr(acc.Nickname, model.NonEmptyOr(acc.Email, acc.UserID))
		entry := model.WorkBuddyCheckinAccountLog{AccountID: acc.ID, Label: label, Time: time.Now().Format("15:04:05")}
		_, st, err := d.PerformTraeCheckin(ctx, acc.ID)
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
			entry.Message = model.NonEmptyOr(st.LastMessage, "自动签到成功")
			logRec.SuccessCount++
		}
		logRec.Details = append(logRec.Details, entry)
		d.deps.Repo.Lock()
		sc := d.deps.Repo.StateLocked().TraeCheckinSchedules[acc.ID]
		sc.Date = today
		sc.LastCheckedDate = today
		d.deps.Repo.StateLocked().TraeCheckinSchedules[acc.ID] = sc
		_ = d.deps.Repo.SaveLocked(d.deps.Host.BackgroundContext())
		d.deps.Repo.Unlock()
	}
	d.appendTraeCheckinLog(d.deps.Host.BackgroundContext(), logRec)
}
