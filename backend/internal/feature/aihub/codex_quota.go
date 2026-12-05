package aihub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"mote/backend/internal/core/logging"
)

var errCodexDeviceRestricted = errors.New(codexDeviceRestrictedMsg)

type codexUsageResponse struct {
	PlanType              string              `json:"plan_type"`
	RateLimit             *codexRateLimitInfo `json:"rate_limit"`
	CodeReviewRateLimit   *codexRateLimitInfo `json:"code_review_rate_limit"`
	RateLimitResetCredits *struct {
		AvailableCount int `json:"available_count"`
	} `json:"rate_limit_reset_credits"`
}

type codexRateLimitInfo struct {
	Allowed         *bool            `json:"allowed"`
	LimitReached    *bool            `json:"limit_reached"`
	PrimaryWindow   *codexWindowInfo `json:"primary_window"`
	SecondaryWindow *codexWindowInfo `json:"secondary_window"`
}

type codexWindowInfo struct {
	UsedPercent        *float64 `json:"used_percent"`
	LimitWindowSeconds *int64   `json:"limit_window_seconds"`
	ResetAfterSeconds  *int64   `json:"reset_after_seconds"`
	ResetAt            *int64   `json:"reset_at"`
}

type codexAccountCheckMeta struct {
	PlanType                string
	SubscriptionActiveUntil string
	AccountName             string
	AccountStructure        string
}

func (r *Runtime) refreshCodexAccount(ctx context.Context, accountID string) error {
	return r.refreshCodexAccountWithMode(ctx, accountID, true)
}

func (r *Runtime) refreshCodexAccountWithMode(ctx context.Context, accountID string, isManual bool) error {
	lock := r.lockForAccount(PlatformCodex, accountID)
	lock.Lock()
	defer lock.Unlock()

	acc, ok := r.findCodexAccount(accountID)
	if !ok {
		return fmt.Errorf("未找到 Codex 账号: %s", accountID)
	}
	if acc.AuthMode == "apikey" {
		return nil
	}

	// 优先从本机官方 auth.json 回读可能已由官方客户端刷新的最新 Token，避免拿着旧 refresh_token 抢刷。
	if synced, changed := r.syncCodexAccountFromLocalAuthority(ctx, acc); changed {
		acc = synced
	}
	officialUsingAccount := r.isCodexAccountUsedByRunningClient(acc)

	access := strings.TrimSpace(r.openSecret(acc.AccessTokenSealed))
	refresh := strings.TrimSpace(r.openSecret(acc.RefreshTokenSealed))
	idTok := strings.TrimSpace(r.openSecret(acc.IDTokenSealed))
	gen := acc.TokenGeneration

	// 若 access_token 已到期或为空：官方 Codex 正在占用此账号时禁止后台私自轮换 refresh_token，防止 refresh_token_reused。
	if (access == "" || isCodexJWTExpired(access)) && refresh != "" {
		if officialUsingAccount {
			if access == "" {
				return nil
			}
		} else {
			refreshed, errCode, err := r.refreshCodexToken(ctx, refresh, idTok)
			if err != nil {
				if isCodexReauthError(errCode, err.Error()) {
					r.recordCodexError(ctx, accountID, logging.RedactSecrets(err.Error()), true)
					return err
				}
				if access == "" {
					r.recordCodexError(ctx, accountID, logging.RedactSecrets(err.Error()), false)
					return err
				}
			} else {
				if updated, upErr := r.upsertCodexFromOAuthTokensCAS(ctx, refreshed, acc.AccountID, acc.ID, gen); upErr == nil {
					acc = updated
					gen = updated.TokenGeneration
					access = strings.TrimSpace(r.openSecret(updated.AccessTokenSealed))
					refresh = strings.TrimSpace(r.openSecret(updated.RefreshTokenSealed))
					idTok = strings.TrimSpace(r.openSecret(updated.IDTokenSealed))
				}
			}
		}
	}

	accountHeader := strings.TrimSpace(acc.AccountID)
	if accountHeader == "" {
		accountHeader = extractCodexIdentity(idTok, access).AccountID
	}

	quota, planType, statusCode, retryAfter, err := r.fetchCodexUsage(ctx, acc, access, accountHeader)
	if errors.Is(err, errCodexDeviceRestricted) {
		r.recordCodexDeviceRestricted(ctx, accountID, codexDeviceRestrictedMsg)
		return err
	}
	if err != nil && statusCode == http.StatusUnauthorized && refresh != "" {
		if synced, changed := r.syncCodexAccountFromLocalAuthority(ctx, acc); changed {
			acc = synced
			access = strings.TrimSpace(r.openSecret(acc.AccessTokenSealed))
			quota, planType, statusCode, retryAfter, err = r.fetchCodexUsage(ctx, acc, access, accountHeader)
		}
		if err != nil && statusCode == http.StatusUnauthorized && !officialUsingAccount {
			refreshed, errCode, refErr := r.refreshCodexToken(ctx, refresh, idTok)
			if refErr != nil {
				reauth := isCodexReauthError(errCode, refErr.Error())
				r.recordCodexError(ctx, accountID, logging.RedactSecrets(refErr.Error()), reauth)
				return refErr
			}
			if updated, upErr := r.upsertCodexFromOAuthTokensCAS(ctx, refreshed, acc.AccountID, acc.ID, gen); upErr == nil {
				acc = updated
				access = strings.TrimSpace(r.openSecret(updated.AccessTokenSealed))
			} else {
				access = refreshed.AccessToken
			}
			accountHeader = nonEmptyOr(acc.AccountID, extractCodexIdentity(refreshed.IDToken, access).AccountID)
			quota, planType, statusCode, retryAfter, err = r.fetchCodexUsage(ctx, acc, access, accountHeader)
		} else if err != nil && statusCode == http.StatusUnauthorized && officialUsingAccount {
			// 官方客户端正在持有该账号的轮换 refresh_token，延后等待客户端自行续期，不标错不抢刷。
			return nil
		}
	}

	if errors.Is(err, errCodexDeviceRestricted) {
		r.recordCodexDeviceRestricted(ctx, accountID, codexDeviceRestrictedMsg)
		return err
	}
	if err != nil {
		if statusCode == http.StatusTooManyRequests {
			r.riskGuard.recordRateLimitOrRisk(PlatformCodex, accountID, retryAfter, "codex_429", true)
		}
		reauth := statusCode == http.StatusUnauthorized
		r.recordCodexError(ctx, accountID, logging.RedactSecrets(err.Error()), reauth)
		return err
	}

	// 按需拉取订阅到期日与工作区名称（仅缺元数据、手动刷新或超过 24h 时查询，减少 50% 请求量）
	now := time.Now().UnixMilli()
	var checkMeta codexAccountCheckMeta
	shouldCheckMeta := acc.PlanType == "" || acc.SubscriptionActiveUntil == "" || isManual || (now-acc.LastAccountCheckAt >= codexAccountCheckCacheTTL.Milliseconds())
	if shouldCheckMeta {
		checkMeta = r.fetchCodexAccountCheck(ctx, access, accountHeader)
	}

	r.riskGuard.clearAccountBackoff(PlatformCodex, accountID)
	r.mu.Lock()
	for i := range r.state.CodexAccounts {
		a := &r.state.CodexAccounts[i]
		if a.ID == accountID {
			a.Quota = quota
			if p := nonEmptyOr(strings.TrimSpace(planType), checkMeta.PlanType); p != "" {
				a.PlanType = p
			}
			if checkMeta.SubscriptionActiveUntil != "" {
				a.SubscriptionActiveUntil = checkMeta.SubscriptionActiveUntil
			}
			if checkMeta.AccountName != "" {
				a.AccountName = checkMeta.AccountName
			}
			if checkMeta.AccountStructure != "" {
				a.AccountStructure = checkMeta.AccountStructure
			}
			if shouldCheckMeta {
				a.LastAccountCheckAt = now
			}
			a.QuotaError = ""
			a.RequiresReauth = false
			a.ReauthReason = ""
			a.Disabled = false
			a.DisabledReason = ""
			a.DeviceRestricted = false
			a.DeviceRestrictedReason = ""
			a.LastRefreshedAt = now
			break
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
	return nil
}

// syncCodexAccountFromLocalAuthority 读取本机官方 Codex auth.json，若属于同一账号且 access_token 更新鲜则同步回库。
func (r *Runtime) syncCodexAccountFromLocalAuthority(ctx context.Context, acc storedCodexAccount) (storedCodexAccount, bool) {
	raw, err := r.readCodexLocalAuthRaw()
	if err != nil {
		return acc, false
	}
	var af codexAuthFile
	if json.Unmarshal(raw, &af) != nil || af.Tokens == nil {
		return acc, false
	}
	localAccTok := strings.TrimSpace(af.Tokens.AccessToken)
	localIDTok := strings.TrimSpace(af.Tokens.IDToken)
	localRefTok := strings.TrimSpace(af.Tokens.RefreshToken)
	if localAccTok == "" {
		return acc, false
	}
	ident := extractCodexIdentity(localIDTok, localAccTok)
	localAccountID := nonEmptyOr(strings.TrimSpace(af.Tokens.AccountID), ident.AccountID)
	matched := false
	if acc.AccountID != "" && localAccountID != "" && strings.EqualFold(acc.AccountID, localAccountID) {
		matched = true
	} else if acc.Email != "" && ident.Email != "" && strings.EqualFold(acc.Email, ident.Email) {
		matched = true
	}
	if !matched {
		return acc, false
	}
	curAccTok := strings.TrimSpace(r.openSecret(acc.AccessTokenSealed))
	curRefTok := strings.TrimSpace(r.openSecret(acc.RefreshTokenSealed))
	if localAccTok == curAccTok && (localRefTok == "" || localRefTok == curRefTok) {
		return acc, false
	}
	// 仅当本机 access_token 未过期，或库内 token 已过期时才回读覆盖
	if isCodexJWTExpired(localAccTok) && !isCodexJWTExpired(curAccTok) {
		return acc, false
	}
	updated, upErr := r.upsertCodexFromOAuthTokensCAS(ctx, codexTokenBundle{
		IDToken:      nonEmptyOr(localIDTok, r.openSecret(acc.IDTokenSealed)),
		AccessToken:  localAccTok,
		RefreshToken: nonEmptyOr(localRefTok, curRefTok),
	}, localAccountID, acc.ID, acc.TokenGeneration)
	if upErr != nil {
		return acc, false
	}
	return updated, true
}

func (r *Runtime) isCodexAccountUsedByRunningClient(acc storedCodexAccount) bool {
	if !r.launcher().IsAnyImageRunning([]string{"Codex.exe", "ChatGPT.exe"}) {
		return false
	}
	raw, err := r.readCodexLocalAuthRaw()
	if err != nil {
		return false
	}
	var af codexAuthFile
	if json.Unmarshal(raw, &af) != nil || af.Tokens == nil {
		return false
	}
	ident := extractCodexIdentity(af.Tokens.IDToken, af.Tokens.AccessToken)
	localAccountID := nonEmptyOr(strings.TrimSpace(af.Tokens.AccountID), ident.AccountID)
	if acc.AccountID != "" && localAccountID != "" && strings.EqualFold(acc.AccountID, localAccountID) {
		return true
	}
	return acc.Email != "" && ident.Email != "" && strings.EqualFold(acc.Email, ident.Email)
}

func (r *Runtime) fetchCodexUsage(ctx context.Context, acc storedCodexAccount, accessToken, chatgptAccountID string) (*CodexQuota, string, int, time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.codexUsageURL, nil)
	if err != nil {
		return nil, "", 0, 0, err
	}
	// 严格对齐官方 codex default_client：只带官方形态 User-Agent + originator，不伪造网页 Referer。
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	r.applyCodexAuthIdentityHeaders(req)
	if strings.TrimSpace(chatgptAccountID) != "" {
		req.Header.Set("ChatGPT-Account-Id", strings.TrimSpace(chatgptAccountID))
	}

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, "", 0, 0, fmt.Errorf("查询 Codex 配额网络失败: %w", err)
	}
	defer resp.Body.Close()
	retryAfter := parseRetryAfterDuration(resp.Header)
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if isExplicitCodexDeviceLimitMessage(body) {
			return nil, "", resp.StatusCode, retryAfter, errCodexDeviceRestricted
		}
		code := extractJSONErrorCode(body)
		if code != "" {
			return nil, "", resp.StatusCode, retryAfter, fmt.Errorf("Codex 配额接口返回 HTTP %d (%s)", resp.StatusCode, code)
		}
		return nil, "", resp.StatusCode, retryAfter, fmt.Errorf("Codex 配额接口返回 HTTP %d", resp.StatusCode)
	}

	if err = validateCodexUsageIdentity(acc, body); err != nil {
		return nil, "", resp.StatusCode, 0, err
	}
	var usage codexUsageResponse
	if err = json.Unmarshal(body, &usage); err != nil {
		return nil, "", resp.StatusCode, 0, fmt.Errorf("解析 Codex 配额响应失败: %w", err)
	}
	return normalizeCodexQuota(&usage), usage.PlanType, resp.StatusCode, 0, nil
}

func validateCodexUsageIdentity(acc storedCodexAccount, body []byte) error {
	var raw map[string]any
	if json.Unmarshal(body, &raw) != nil {
		return nil
	}
	if respAccID := strings.TrimSpace(firstString(raw, "account_id")); respAccID != "" && acc.AccountID != "" && !strings.EqualFold(respAccID, acc.AccountID) {
		return errors.New("Codex 配额响应 account_id 与目标账号不匹配，已拦截写入")
	}
	if respUID := strings.TrimSpace(firstString(raw, "user_id")); respUID != "" && acc.UserID != "" && !strings.EqualFold(respUID, acc.UserID) {
		return errors.New("Codex 配额响应 user_id 与目标账号不匹配，已拦截写入")
	}
	return nil
}

func (r *Runtime) fetchCodexAccountCheck(ctx context.Context, accessToken, chatgptAccountID string) codexAccountCheckMeta {
	if strings.TrimSpace(r.codexCheckURL) == "" || strings.TrimSpace(accessToken) == "" {
		return codexAccountCheckMeta{}
	}
	checkURL := r.codexCheckURL
	if parsed, err := url.Parse(checkURL); err == nil {
		q := parsed.Query()
		if q.Get("timezone_offset_min") == "" {
			_, offsetSec := time.Now().Zone()
			q.Set("timezone_offset_min", strconv.Itoa(-offsetSec/60))
			parsed.RawQuery = q.Encode()
			checkURL = parsed.String()
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, checkURL, nil)
	if err != nil {
		return codexAccountCheckMeta{}
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Referer", codexWebReferer)
	req.Header.Set("User-Agent", codexWebUserAgent)
	req.Header.Set("x-openai-target-path", "/backend-api/accounts/check/v4-2023-04-27")
	req.Header.Set("x-openai-target-route", "/backend-api/accounts/check/v4-2023-04-27")
	if strings.TrimSpace(chatgptAccountID) != "" {
		req.Header.Set("ChatGPT-Account-Id", strings.TrimSpace(chatgptAccountID))
	}
	resp, err := r.httpClient.Do(req)
	if err != nil {
		return codexAccountCheckMeta{}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return codexAccountCheckMeta{}
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		return codexAccountCheckMeta{}
	}
	accounts, _ := doc["accounts"].(map[string]any)
	if len(accounts) == 0 {
		return codexAccountCheckMeta{}
	}
	var entry map[string]any
	if chatgptAccountID != "" {
		entry, _ = accounts[chatgptAccountID].(map[string]any)
	}
	if entry == nil {
		for k, v := range accounts {
			if k == "default" {
				continue
			}
			if m, ok := v.(map[string]any); ok {
				entry = m
				break
			}
		}
	}
	if entry == nil {
		return codexAccountCheckMeta{}
	}
	var meta codexAccountCheckMeta
	if accObj, ok := entry["account"].(map[string]any); ok {
		meta.PlanType = firstString(accObj, "plan_type")
		meta.AccountName = firstString(accObj, "name")
		meta.AccountStructure = firstString(accObj, "structure")
	}
	if ent, ok := entry["entitlement"].(map[string]any); ok {
		meta.SubscriptionActiveUntil = firstString(ent, "expires_at", "active_until")
		if meta.PlanType == "" {
			meta.PlanType = firstString(ent, "subscription_plan")
		}
	}
	return meta
}

func normalizeCodexQuota(usage *codexUsageResponse) *CodexQuota {
	nowMs := time.Now().UnixMilli()
	q := &CodexQuota{
		HourlyPercentage: 100,
		WeeklyPercentage: 100,
		UpdatedAt:        nowMs,
	}
	if usage == nil {
		return q
	}
	if usage.RateLimitResetCredits != nil && usage.RateLimitResetCredits.AvailableCount > 0 {
		q.ResetCreditsAvailable = usage.RateLimitResetCredits.AvailableCount
	}
	if usage.CodeReviewRateLimit != nil && usage.CodeReviewRateLimit.PrimaryWindow != nil {
		q.CodeReviewPresent = true
		q.CodeReviewPercentage = codexRemainingPct(usage.CodeReviewRateLimit.PrimaryWindow)
	}
	if usage.RateLimit == nil {
		return q
	}
	if p := usage.RateLimit.PrimaryWindow; p != nil {
		q.HourlyPresent = true
		q.HourlyPercentage = codexRemainingPct(p)
		q.HourlyResetAt = codexResetAtMs(p)
		q.HourlyWindowMinutes = codexWindowMinutes(p)
	}
	if s := usage.RateLimit.SecondaryWindow; s != nil {
		q.WeeklyPresent = true
		q.WeeklyPercentage = codexRemainingPct(s)
		q.WeeklyResetAt = codexResetAtMs(s)
		q.WeeklyWindowMinutes = codexWindowMinutes(s)
	}
	return q
}

// codexRemainingPct 使用 math.Ceil(100 - used) 保留正小数余量（与 cockpit-tools 一致）。
func codexRemainingPct(w *codexWindowInfo) int {
	if w == nil || w.UsedPercent == nil {
		return 100
	}
	used := *w.UsedPercent
	if math.IsNaN(used) || math.IsInf(used, 0) {
		return 100
	}
	if used <= 0 {
		return 100
	}
	if used >= 100 {
		return 0
	}
	rem := int(math.Ceil(100.0 - used))
	if rem < 0 {
		return 0
	}
	if rem > 100 {
		return 100
	}
	return rem
}

func codexWindowMinutes(w *codexWindowInfo) int64 {
	if w == nil || w.LimitWindowSeconds == nil || *w.LimitWindowSeconds <= 0 {
		return 0
	}
	return (*w.LimitWindowSeconds + 59) / 60
}

func codexResetAtMs(w *codexWindowInfo) int64 {
	if w == nil {
		return 0
	}
	if w.ResetAt != nil && *w.ResetAt > 0 {
		if *w.ResetAt < 100_000_000_000 {
			return *w.ResetAt * 1000
		}
		return *w.ResetAt
	}
	if w.ResetAfterSeconds != nil && *w.ResetAfterSeconds >= 0 {
		return (time.Now().Unix() + *w.ResetAfterSeconds) * 1000
	}
	return 0
}

func isCodexReauthError(errCode, msg string) bool {
	lower := strings.ToLower(errCode + " " + msg)
	for _, needle := range []string{
		"refresh_token_reused",
		"refresh_token_expired",
		"token_invalidated",
		"token_revoked",
		"invalid_grant",
		"invalid_refresh_token",
		"invalid_client",
	} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}

func (r *Runtime) recordCodexError(ctx context.Context, accountID, errMsg string, requiresReauth bool) {
	r.mu.Lock()
	for i := range r.state.CodexAccounts {
		if r.state.CodexAccounts[i].ID == accountID {
			r.state.CodexAccounts[i].QuotaError = errMsg
			if requiresReauth {
				r.state.CodexAccounts[i].RequiresReauth = true
				r.state.CodexAccounts[i].ReauthReason = errMsg
			}
			break
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
}

func (r *Runtime) recordCodexDeviceRestricted(ctx context.Context, accountID, reason string) {
	r.mu.Lock()
	for i := range r.state.CodexAccounts {
		if r.state.CodexAccounts[i].ID == accountID {
			r.state.CodexAccounts[i].DeviceRestricted = true
			r.state.CodexAccounts[i].DeviceRestrictedReason = reason
			r.state.CodexAccounts[i].QuotaError = reason
			break
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
}
