package workbuddy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"mote/backend/internal/core/logging"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

func (d *Driver) refreshWorkBuddyAccount(ctx context.Context, accountID string) error {
	lock := d.deps.Locks.ForAccount(model.PlatformWorkBuddy, accountID)
	lock.Lock()
	defer lock.Unlock()

	acc, ok := d.deps.Repo.FindWorkBuddyAccount(accountID)
	if !ok {
		return fmt.Errorf("未找到 WorkBuddy 账号: %s", accountID)
	}
	ctx = d.deps.Host.WithAccountProxy(ctx, model.PlatformWorkBuddy, accountID)
	origAccessSealed := acc.AccessTokenSealed
	origRefreshSealed := acc.RefreshTokenSealed
	access := strings.TrimSpace(d.deps.Env.OpenSecret(origAccessSealed))
	refresh := strings.TrimSpace(d.deps.Env.OpenSecret(origRefreshSealed))
	domain := acc.Domain
	if access == "" {
		return errors.New("WorkBuddy 账号缺少 accessToken")
	}

	// 仅在 Token 临期（<= 10 分钟）时主动刷新，避免每次查额高频轮换腾讯网关 Token 触发风控或踢掉官方客户端。
	wbRefreshLeadMs := int64(10 * 60 * 1000)
	refreshedOnce := false
	var tokenRefreshErr error
	tryRefreshWB := func() bool {
		if refresh == "" || refreshedOnce {
			return false
		}
		refreshedOnce = true
		tokData, err := d.refreshWorkBuddyToken(ctx, access, refresh, domain)
		if err != nil {
			tokenRefreshErr = err
			return false
		}
		nextAccess := providers.FirstString(tokData, "accessToken", "access_token")
		nextRefresh := providers.FirstString(tokData, "refreshToken", "refresh_token")
		nextDomain := providers.FirstString(tokData, "domain")
		nextExp := parseWBTokenExpiryMs(tokData)
		changed := false
		if nextAccess != "" {
			access = nextAccess
			changed = true
			if sealed, sErr := d.deps.Env.SealSecret(nextAccess); sErr == nil {
				acc.AccessTokenSealed = sealed
			}
		}
		if nextRefresh != "" {
			refresh = nextRefresh
			if sealed, sErr := d.deps.Env.SealSecret(nextRefresh); sErr == nil {
				acc.RefreshTokenSealed = sealed
			}
		}
		if nextDomain != "" {
			domain = nextDomain
			acc.Domain = nextDomain
		}
		if nextExp > 0 {
			acc.ExpiresAt = nextExp
		}
		return changed
	}

	if acc.ExpiresAt > 0 && time.Now().UnixMilli() >= acc.ExpiresAt-wbRefreshLeadMs {
		tryRefreshWB()
	}

	// 严格按 uid + enterpriseId 同步账号最新资料（不串选同 Token 下其他企业身份）
	if prof, pErr := d.fetchWorkBuddyProfileStrict(ctx, acc, access, domain); pErr == nil {
		if prof.Nickname != "" {
			acc.Nickname = prof.Nickname
		}
		if prof.EnterpriseName != "" {
			acc.EnterpriseName = prof.EnterpriseName
		}
		if prof.Email != "" && (!strings.Contains(acc.Email, "@") || strings.Contains(prof.Email, "@")) {
			acc.Email = prof.Email
		}
		if prof.ProfileRaw != nil {
			if b, mErr := json.Marshal(prof.ProfileRaw); mErr == nil {
				if sealed, sErr := d.deps.Env.SealSecret(string(b)); sErr == nil {
					acc.ProfileRawSealed = sealed
				}
			}
		}
	}

	entID := strings.TrimSpace(acc.EnterpriseID)
	queryWBBilling := func() (map[string]any, map[string]any, map[string]any, error) {
		dosage, _ := d.postWorkBuddyBilling(ctx, "/v2/billing/meter/get-dosage-notify", map[string]any{}, access, acc.UID, entID, domain)
		payment, _ := d.postWorkBuddyBilling(ctx, "/v2/billing/meter/get-payment-type", map[string]any{}, access, acc.UID, entID, domain)
		var res map[string]any
		var err error
		if entID != "" {
			entDoc, eErr := d.postWorkBuddyBilling(ctx, "/v2/billing/meter/get-enterprise-user-usage", map[string]any{}, access, acc.UID, entID, domain)
			if eErr != nil {
				err = eErr
			} else {
				res = wrapWBEnterpriseUsage(entDoc)
			}
		} else {
			res, err = d.fetchWorkBuddyResourceV59(ctx, access, acc.UID, domain)
		}
		return dosage, payment, res, err
	}

	dosageDoc, paymentDoc, resDoc, resErr := queryWBBilling()
	if resErr != nil && isWBQuotaUnauthorizedError(resErr.Error()) && tryRefreshWB() {
		dosageDoc, paymentDoc, resDoc, resErr = queryWBBilling()
	}
	if resErr != nil && isWBQuotaRateLimitedError(resErr.Error()) {
		d.deps.Env.RiskGuard.RecordRateLimitOrRisk(model.PlatformWorkBuddy, accountID, 0, "workbuddy_429", true)
	} else if resErr == nil {
		d.deps.Env.RiskGuard.ClearAccountBackoff(model.PlatformWorkBuddy, accountID)
	}

	checkinState, checkinErr := d.fetchWorkBuddyCheckinStatus(ctx, access, acc.UID, entID, domain)

	nowMs := time.Now().UnixMilli()
	var profileMap map[string]any
	if s := d.deps.Env.OpenSecret(acc.ProfileRawSealed); s != "" {
		_ = json.Unmarshal([]byte(s), &profileMap)
	}

	quota := buildWorkBuddyQuota(resDoc, dosageDoc, paymentDoc, profileMap, nowMs)
	var quotaRawSealed string
	if resErr == nil && resDoc != nil {
		rawBundle := map[string]any{"userResource": resDoc}
		if dosageDoc != nil {
			rawBundle["dosage"] = dosageDoc
		}
		if paymentDoc != nil {
			rawBundle["paymentType"] = paymentDoc
		}
		if b, mErr := json.Marshal(rawBundle); mErr == nil {
			quotaRawSealed, _ = d.deps.Env.SealSecret(string(b))
		}
	}
	var errMsg string
	reauth := false
	if resErr != nil {
		var classified string
		reauth, classified = classifyWorkBuddyQuotaRefreshError(tokenRefreshErr, resErr, refresh != "")
		errMsg = logging.RedactSecrets(classified)
	}

	d.deps.Repo.Lock()
	var updatedWB model.StoredWorkBuddyAccount
	foundWB := false
	for i := range d.deps.Repo.StateLocked().WorkBuddyAccounts {
		a := &d.deps.Repo.StateLocked().WorkBuddyAccounts[i]
		if a.ID == accountID {
			// CAS 防竞态：若并发 OAuth 重登期间凭据已更新，则不覆盖新凭据
			if a.AccessTokenSealed == origAccessSealed && a.RefreshTokenSealed == origRefreshSealed {
				a.AccessTokenSealed = acc.AccessTokenSealed
				a.RefreshTokenSealed = acc.RefreshTokenSealed
				a.Domain = acc.Domain
				a.ExpiresAt = acc.ExpiresAt
			}
			a.Nickname = model.NonEmptyOr(acc.Nickname, a.Nickname)
			a.EnterpriseID = entID
			a.EnterpriseName = model.NonEmptyOr(acc.EnterpriseName, a.EnterpriseName)
			if acc.Email != "" {
				a.Email = acc.Email
			}
			if acc.ProfileRawSealed != "" {
				a.ProfileRawSealed = acc.ProfileRawSealed
			}
			if resErr == nil {
				a.Quota = quota
				if quotaRawSealed != "" {
					a.QuotaRawSealed = quotaRawSealed
				}
				if quota.PaymentType != "" {
					a.PaymentType = quota.PaymentType
				}
			} else if a.Quota == nil {
				a.Quota = quota
			}
			if checkinErr == nil {
				cp := checkinState
				a.Checkin = &cp
			}
			a.QuotaError = errMsg
			a.RequiresReauth = reauth
			if reauth {
				a.ReauthReason = errMsg
			} else {
				a.ReauthReason = ""
			}
			a.LastRefreshedAt = nowMs
			updatedWB = *a
			foundWB = true
			break
		}
	}
	_ = d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()
	if resErr == nil && foundWB {
		d.deps.Host.OnWorkBuddyQuotaUpdated(updatedWB)
	}
	return resErr
}

// GetWorkBuddyCheckinStatus 查询国内版 WorkBuddy 每日签到状态。
func (d *Driver) GetWorkBuddyCheckinStatus(ctx context.Context, accountID string) (model.WorkBuddyCheckinState, error) {
	acc, ok := d.deps.Repo.FindWorkBuddyAccount(accountID)
	if !ok {
		return model.WorkBuddyCheckinState{}, fmt.Errorf("未找到 WorkBuddy 账号: %s", accountID)
	}
	ctx = d.deps.Host.WithAccountProxy(ctx, model.PlatformWorkBuddy, accountID)
	access := strings.TrimSpace(d.deps.Env.OpenSecret(acc.AccessTokenSealed))
	state, err := d.fetchWorkBuddyCheckinStatus(ctx, access, acc.UID, strings.TrimSpace(acc.EnterpriseID), acc.Domain)
	if err != nil {
		return model.WorkBuddyCheckinState{}, err
	}
	d.deps.Repo.Lock()
	for i := range d.deps.Repo.StateLocked().WorkBuddyAccounts {
		if d.deps.Repo.StateLocked().WorkBuddyAccounts[i].ID == accountID {
			cp := state
			d.deps.Repo.StateLocked().WorkBuddyAccounts[i].Checkin = &cp
			break
		}
	}
	_ = d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()
	d.deps.Host.BroadcastLatestSnapshot()
	return state, nil
}

// PerformWorkBuddyCheckin 执行一次国内版 WorkBuddy 每日签到并刷新积分。
func (d *Driver) PerformWorkBuddyCheckin(ctx context.Context, accountID string) (model.HubSnapshot, model.WorkBuddyCheckinState, error) {
	acc, ok := d.deps.Repo.FindWorkBuddyAccount(accountID)
	if !ok {
		return d.deps.Host.Snapshot(), model.WorkBuddyCheckinState{}, fmt.Errorf("未找到 WorkBuddy 账号: %s", accountID)
	}
	ctx = d.deps.Host.WithAccountProxy(ctx, model.PlatformWorkBuddy, accountID)
	access := strings.TrimSpace(d.deps.Env.OpenSecret(acc.AccessTokenSealed))
	req, err := d.newWorkBuddyRequest(ctx, http.MethodPost, "/v2/billing/meter/daily-checkin", map[string]any{}, access, acc.UID, strings.TrimSpace(acc.EnterpriseID), acc.Domain, false)
	if err != nil {
		return d.deps.Host.Snapshot(), model.WorkBuddyCheckinState{}, err
	}
	resp, err := d.deps.Host.HTTPClient().Do(req)
	if err != nil {
		return d.deps.Host.Snapshot(), model.WorkBuddyCheckinState{}, fmt.Errorf("请求 daily-checkin 失败: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	var doc map[string]any
	if err = json.Unmarshal(raw, &doc); err != nil {
		return d.deps.Host.Snapshot(), model.WorkBuddyCheckinState{}, fmt.Errorf("解析 daily-checkin 响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := model.NonEmptyOr(providers.FirstString(doc, "message", "msg"), fmt.Sprintf("HTTP %d", resp.StatusCode))
		return d.deps.Host.Snapshot(), model.WorkBuddyCheckinState{}, fmt.Errorf("签到请求失败: %s", msg)
	}

	code, _ := providers.JSONInt64Field(doc, "code")
	apiMsg := providers.FirstString(doc, "message", "msg")
	state := model.WorkBuddyCheckinState{
		Active:        true,
		LastCheckinAt: time.Now().UnixMilli(),
	}
	if acc.Checkin != nil {
		state = *acc.Checkin
		state.LastCheckinAt = time.Now().UnixMilli()
	}

	if code != 0 {
		state.LastMessage = model.NonEmptyOr(apiMsg, fmt.Sprintf("签到未完成 (code=%d)", code))
		if strings.Contains(state.LastMessage, "已签到") || strings.Contains(strings.ToLower(state.LastMessage), "already") {
			state.CheckedInToday = true
		}
	} else {
		data, _ := doc["data"].(map[string]any)
		state.CheckedInToday = true
		if streak, ok := providers.JSONInt64Field(data, "streak_days", "streakDays"); ok {
			state.StreakDays = int(streak)
		} else {
			state.StreakDays++
		}
		if credit, ok := providers.JSONInt64Field(data, "credit", "today_credit", "todayCredit"); ok {
			state.TodayCredit = credit
		}
		state.LastMessage = model.NonEmptyOr(providers.FirstString(data, "message"), "今日签到成功")
	}

	d.deps.Repo.Lock()
	for i := range d.deps.Repo.StateLocked().WorkBuddyAccounts {
		if d.deps.Repo.StateLocked().WorkBuddyAccounts[i].ID == accountID {
			cp := state
			d.deps.Repo.StateLocked().WorkBuddyAccounts[i].Checkin = &cp
			break
		}
	}
	_ = d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()

	if code == 0 {
		_ = d.refreshWorkBuddyAccount(ctx, accountID)
	}
	snap := d.deps.Host.Snapshot()
	d.deps.Host.BroadcastLatestSnapshot()
	return snap, state, nil
}

func (d *Driver) fetchWorkBuddyCheckinStatus(ctx context.Context, access, uid, entID, domain string) (model.WorkBuddyCheckinState, error) {
	paths := []string{"/v2/billing/meter/checkin-activity-status", "/v2/billing/meter/checkin-status"}
	var lastErr error
	for _, p := range paths {
		doc, err := d.postWorkBuddyBilling(ctx, p, map[string]any{}, access, uid, entID, domain)
		if err != nil {
			lastErr = err
			continue
		}
		if code, ok := providers.JSONInt64Field(doc, "code"); ok && code != 0 {
			lastErr = fmt.Errorf("%s 返回 code=%d", p, code)
			continue
		}
		data, _ := doc["data"].(map[string]any)
		if data == nil {
			lastErr = fmt.Errorf("%s 缺少 data", p)
			continue
		}
		state := model.WorkBuddyCheckinState{
			CheckedInToday: providers.ParseJSONBool(data, "today_checked_in", "todayCheckedIn", false),
			Active:         providers.ParseJSONBool(data, "active", "Active", true),
		}
		if v, ok := providers.JSONInt64Field(data, "streak_days", "streakDays"); ok {
			state.StreakDays = int(v)
		}
		if v, ok := providers.JSONInt64Field(data, "daily_credit", "dailyCredit"); ok {
			state.DailyCredit = v
		}
		if v, ok := providers.JSONInt64Field(data, "today_credit", "todayCredit"); ok {
			state.TodayCredit = v
		}
		if v, ok := providers.JSONInt64Field(data, "next_streak_day", "nextStreakDay"); ok {
			state.NextStreakDay = int(v)
		}
		if v, ok := providers.JSONInt64Field(data, "streak_bonus_credit", "streakBonusCredit"); ok {
			state.StreakBonusCredit = v
		}
		return state, nil
	}
	if lastErr == nil {
		lastErr = errors.New("查询签到状态失败")
	}
	return model.WorkBuddyCheckinState{}, lastErr
}

func (d *Driver) postWorkBuddyBilling(ctx context.Context, path string, body any, access, uid, entID, domain string) (map[string]any, error) {
	req, err := d.newWorkBuddyRequest(ctx, http.MethodPost, path, body, access, uid, entID, domain, false)
	if err != nil {
		return nil, err
	}
	resp, err := d.deps.Host.HTTPClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 %s 失败: %w", path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	var doc map[string]any
	if err = json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("解析 %s 响应失败 (http=%d): %w", path, resp.StatusCode, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := model.NonEmptyOr(providers.FirstString(doc, "message", "msg"), "unknown error")
		return nil, fmt.Errorf("请求 %s 失败 (http=%d): %s", path, resp.StatusCode, msg)
	}
	if code, ok := providers.JSONInt64Field(doc, "code"); ok && code != 0 && code != 200 {
		msg := model.NonEmptyOr(providers.FirstString(doc, "message", "msg"), "unknown error")
		return nil, fmt.Errorf("请求 %s 失败 (code=%d): %s", path, code, msg)
	}
	return doc, nil
}
