package codex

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

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/oauth"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/logging"
)

var errDeviceRestricted = errors.New(codexDeviceLimitMsg)

type usageResponse struct {
	PlanType              string         `json:"plan_type"`
	RateLimit             *rateLimitInfo `json:"rate_limit"`
	CodeReviewRateLimit   *rateLimitInfo `json:"code_review_rate_limit"`
	RateLimitResetCredits *struct {
		AvailableCount int `json:"available_count"`
	} `json:"rate_limit_reset_credits"`
}

type rateLimitInfo struct {
	PrimaryWindow   *windowInfo `json:"primary_window"`
	SecondaryWindow *windowInfo `json:"secondary_window"`
}

type windowInfo struct {
	UsedPercent        *float64 `json:"used_percent"`
	LimitWindowSeconds *int64   `json:"limit_window_seconds"`
	ResetAfterSeconds  *int64   `json:"reset_after_seconds"`
	ResetAt            *int64   `json:"reset_at"`
}

type accountCheckMeta struct {
	PlanType                string
	SubscriptionActiveUntil string
	AccountName             string
	AccountStructure        string
}

func isDeviceLimitMessage(body []byte) bool {
	low := strings.ToLower(string(body))
	return strings.Contains(low, "device limit") || strings.Contains(low, "maximum number of devices") || strings.Contains(low, "too many devices")
}

func (p *Plugin) RefreshAccount(ctx context.Context, acc spi.StoredAccount, force bool) (spi.AccountMutation, error) {
	if p.svc.Proxy != nil {
		ctx = p.svc.Proxy.WithAccountProxy(ctx, PlatformID, acc.ID)
	}
	pl := decodePayload(acc)
	if pl.AuthMode == "apikey" {
		return spi.AccountMutation{}, nil
	}
	if synced, changed := p.syncAccountFromLocalAuthority(ctx, acc); changed {
		acc = synced
		pl = decodePayload(acc)
	}
	officialUsing := p.isUsedByRunningClient(acc, pl)
	creds := p.openCredentials(acc)
	credsDirty := false

	if (creds.AccessToken == "" || isJWTExpired(creds.AccessToken)) && creds.RefreshToken != "" && !officialUsing {
		refreshed, errCode, err := p.refreshToken(ctx, creds.RefreshToken, creds.IDToken)
		if err != nil {
			class, reauth, revoked, friendly := classifyAuthError(errCode, err.Error())
			if class == authErrReused {
				if synced, changed := p.syncAccountFromLocalAuthority(ctx, acc); changed {
					acc = synced
					pl = decodePayload(acc)
					creds = p.openCredentials(acc)
					err = nil
				}
			}
			if err != nil {
				if reauth || creds.AccessToken == "" {
					p.recordAuthError(ctx, acc, pl, logging.RedactSecrets(friendly), reauth, revoked)
					return spi.AccountMutation{}, err
				}
			}
		} else {
			creds.AccessToken, creds.RefreshToken, creds.IDToken = refreshed.AccessToken, refreshed.RefreshToken, refreshed.IDToken
			pl.TokenGeneration++
			pl.TokenUpdatedAt = time.Now().Unix()
			credsDirty = true
		}
	}

	accountHeader := spi.NonEmptyOr(pl.AccountID, ExtractIdentity(creds.IDToken, creds.AccessToken).AccountID)
	quota, planType, statusCode, retryAfter, err := p.fetchUsage(ctx, pl, creds.AccessToken, accountHeader)
	if errors.Is(err, errDeviceRestricted) {
		pl.DeviceRestricted = true
		pl.DeviceRestrictedReason = codexDeviceLimitMsg
		return spi.AccountMutation{Payload: hostenv.MustMarshalJSON(pl), QuotaError: hostenv.StrPtr(codexDeviceLimitMsg)}, err
	}
	if err != nil && statusCode == http.StatusUnauthorized && creds.RefreshToken != "" {
		if synced, changed := p.syncAccountFromLocalAuthority(ctx, acc); changed {
			acc = synced
			pl = decodePayload(acc)
			creds = p.openCredentials(acc)
			quota, planType, statusCode, retryAfter, err = p.fetchUsage(ctx, pl, creds.AccessToken, accountHeader)
		}
		if err != nil && statusCode == http.StatusUnauthorized && !officialUsing {
			refreshed, errCode, refErr := p.refreshToken(ctx, creds.RefreshToken, creds.IDToken)
			if refErr != nil {
				_, reauth, revoked, friendly := classifyAuthError(errCode, refErr.Error())
				p.recordAuthError(ctx, acc, pl, logging.RedactSecrets(friendly), reauth, revoked)
				return spi.AccountMutation{}, refErr
			}
			creds.AccessToken, creds.RefreshToken, creds.IDToken = refreshed.AccessToken, refreshed.RefreshToken, refreshed.IDToken
			pl.TokenGeneration++
			pl.TokenUpdatedAt = time.Now().Unix()
			credsDirty = true
			accountHeader = spi.NonEmptyOr(pl.AccountID, ExtractIdentity(creds.IDToken, creds.AccessToken).AccountID)
			quota, planType, statusCode, retryAfter, err = p.fetchUsage(ctx, pl, creds.AccessToken, accountHeader)
		} else if err != nil && statusCode == http.StatusUnauthorized && officialUsing {
			return spi.AccountMutation{}, nil
		}
	}

	if errors.Is(err, errDeviceRestricted) {
		pl.DeviceRestricted = true
		pl.DeviceRestrictedReason = codexDeviceLimitMsg
		return spi.AccountMutation{Payload: hostenv.MustMarshalJSON(pl), QuotaError: hostenv.StrPtr(codexDeviceLimitMsg)}, err
	}
	if err != nil {
		if statusCode == http.StatusTooManyRequests && p.svc.Host != nil {
			p.svc.Host.RecordRateLimit(PlatformID, acc.ID, retryAfter, "codex_429", true)
		}
		_, reauth, revoked, friendly := classifyAuthError("", err.Error())
		if statusCode == http.StatusUnauthorized && !reauth && creds.RefreshToken == "" {
			reauth = true
		}
		p.recordAuthError(ctx, acc, pl, logging.RedactSecrets(friendly), reauth, revoked)
		return spi.AccountMutation{}, err
	}

	nowMs := time.Now().UnixMilli()
	var meta accountCheckMeta
	shouldCheck := pl.PlanType == "" || pl.SubscriptionActiveUntil == "" || force || (nowMs-pl.LastAccountCheckAt >= codexAccountCheckTTL.Milliseconds())
	if shouldCheck {
		meta = p.fetchAccountCheck(ctx, creds.AccessToken, accountHeader)
		if meta.PlanType == "" || meta.SubscriptionActiveUntil == "" {
			sub := p.fetchSubscriptionFallback(ctx, creds.AccessToken, accountHeader)
			meta.PlanType = spi.NonEmptyOr(meta.PlanType, sub.PlanType)
			meta.SubscriptionActiveUntil = spi.NonEmptyOr(meta.SubscriptionActiveUntil, sub.SubscriptionActiveUntil)
		}
		pl.LastAccountCheckAt = nowMs
	}
	if p.svc.Host != nil {
		p.svc.Host.ClearAccountBackoff(PlatformID, acc.ID)
	}
	pl.PlanType = spi.NonEmptyOr(spi.NonEmptyOr(strings.TrimSpace(planType), meta.PlanType), pl.PlanType)
	pl.SubscriptionActiveUntil = spi.NonEmptyOr(meta.SubscriptionActiveUntil, pl.SubscriptionActiveUntil)
	pl.AccountName = spi.NonEmptyOr(meta.AccountName, pl.AccountName)
	pl.AccountStructure = spi.NonEmptyOr(meta.AccountStructure, pl.AccountStructure)
	pl.TokenRevoked = false
	pl.DeviceRestricted = false
	pl.DeviceRestrictedReason = ""

	mut := spi.AccountMutation{
		Payload:          hostenv.MustMarshalJSON(pl),
		Quota:            hostenv.MustMarshalJSON(quota),
		QuotaError:       hostenv.StrPtr(""),
		RequiresReauth:   hostenv.BoolPtr(false),
		ReauthReason:     hostenv.StrPtr(""),
		TouchedRefreshed: true,
	}
	if credsDirty {
		sealed := p.sealCredentials(creds)
		mut.CredentialsSealed = &sealed
	}
	return mut, nil
}

func (p *Plugin) recordAuthError(ctx context.Context, acc spi.StoredAccount, pl Payload, msg string, reauth, revoked bool) {
	if p.svc.Store == nil {
		return
	}
	if revoked {
		pl.TokenRevoked = true
	}
	mut := spi.AccountMutation{QuotaError: &msg, Payload: hostenv.MustMarshalJSON(pl)}
	if reauth {
		mut.RequiresReauth = hostenv.BoolPtr(true)
		mut.ReauthReason = &msg
	}
	_, _ = p.svc.Store.ApplyAccountMutation(ctx, acc.ID, mut)
}

func (p *Plugin) isUsedByRunningClient(acc spi.StoredAccount, pl Payload) bool {
	if p.svc.Host == nil || !p.svc.Host.Launcher().IsAnyImageRunning([]string{"Codex.exe", "ChatGPT.exe", "codex.exe"}) {
		return false
	}
	raw, err := p.readLocalAuthRaw()
	if err != nil {
		return false
	}
	return rawMatchesAccount(raw, acc, pl, p.openCredentials(acc))
}

func (p *Plugin) fetchUsage(ctx context.Context, pl Payload, accessToken, chatgptAccountID string) (*Quota, string, int, time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.UsageURL, nil)
	if err != nil {
		return nil, "", 0, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	p.applyAuthHeaders(ctx, req)
	if chatgptAccountID != "" {
		req.Header.Set("ChatGPT-Account-Id", chatgptAccountID)
	}
	resp, err := p.svc.Host.HTTPClient().Do(req)
	if err != nil {
		return nil, "", 0, 0, fmt.Errorf("查询 Codex 配额网络失败: %w", err)
	}
	defer resp.Body.Close()
	retryAfter := hostenv.ParseRetryAfterDuration(resp.Header)
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if isDeviceLimitMessage(body) {
			return nil, "", resp.StatusCode, retryAfter, errDeviceRestricted
		}
		if code := oauth.ExtractJSONErrorCode(body); code != "" {
			return nil, "", resp.StatusCode, retryAfter, fmt.Errorf("Codex 配额接口返回 HTTP %d (%s)", resp.StatusCode, code)
		}
		return nil, "", resp.StatusCode, retryAfter, fmt.Errorf("Codex 配额接口返回 HTTP %d", resp.StatusCode)
	}
	var rawMap map[string]any
	if json.Unmarshal(body, &rawMap) == nil {
		if respAccID := hostenv.FirstString(rawMap, "account_id"); respAccID != "" && pl.AccountID != "" && !strings.EqualFold(respAccID, pl.AccountID) {
			return nil, "", resp.StatusCode, 0, errors.New("Codex 配额响应 account_id 与目标账号不匹配")
		}
		if respUID := hostenv.FirstString(rawMap, "user_id"); respUID != "" && pl.UserID != "" && !strings.EqualFold(respUID, pl.UserID) {
			return nil, "", resp.StatusCode, 0, errors.New("Codex 配额响应 user_id 与目标账号不匹配")
		}
	}
	var ur usageResponse
	if err = json.Unmarshal(body, &ur); err != nil {
		return nil, "", resp.StatusCode, 0, fmt.Errorf("解析 Codex 配额响应失败: %w", err)
	}
	return normalizeQuota(&ur), ur.PlanType, resp.StatusCode, 0, nil
}

func (p *Plugin) fetchAccountCheck(ctx context.Context, accessToken, chatgptAccountID string) accountCheckMeta {
	if strings.TrimSpace(p.CheckURL) == "" || accessToken == "" {
		return accountCheckMeta{}
	}
	checkURL := p.CheckURL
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
		return accountCheckMeta{}
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Referer", webReferer)
	req.Header.Set("User-Agent", webUserAgent)
	req.Header.Set("x-openai-target-path", "/backend-api/accounts/check/v4-2023-04-27")
	req.Header.Set("x-openai-target-route", "/backend-api/accounts/check/v4-2023-04-27")
	if chatgptAccountID != "" {
		req.Header.Set("ChatGPT-Account-Id", chatgptAccountID)
	}
	resp, err := p.svc.Host.HTTPClient().Do(req)
	if err != nil {
		return accountCheckMeta{}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return accountCheckMeta{}
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		return accountCheckMeta{}
	}
	accounts, _ := doc["accounts"].(map[string]any)
	var entry map[string]any
	if chatgptAccountID != "" {
		entry, _ = accounts[chatgptAccountID].(map[string]any)
	}
	if entry == nil {
		for k, v := range accounts {
			if k != "default" {
				if m, ok := v.(map[string]any); ok {
					entry = m
					break
				}
			}
		}
	}
	if entry == nil {
		return accountCheckMeta{}
	}
	var meta accountCheckMeta
	if accObj, ok := entry["account"].(map[string]any); ok {
		meta.PlanType = hostenv.FirstString(accObj, "plan_type")
		meta.AccountName = hostenv.FirstString(accObj, "name")
		meta.AccountStructure = hostenv.FirstString(accObj, "structure")
	}
	if ent, ok := entry["entitlement"].(map[string]any); ok {
		meta.SubscriptionActiveUntil = hostenv.FirstString(ent, "expires_at", "active_until")
		meta.PlanType = spi.NonEmptyOr(meta.PlanType, hostenv.FirstString(ent, "subscription_plan"))
	}
	return meta
}

func (p *Plugin) fetchSubscriptionFallback(ctx context.Context, accessToken, chatgptAccountID string) accountCheckMeta {
	if strings.TrimSpace(p.SubscriptionsURL) == "" || accessToken == "" {
		return accountCheckMeta{}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.SubscriptionsURL, nil)
	if err != nil {
		return accountCheckMeta{}
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	p.applyAuthHeaders(ctx, req)
	if chatgptAccountID != "" {
		req.Header.Set("ChatGPT-Account-Id", chatgptAccountID)
	}
	resp, err := p.svc.Host.HTTPClient().Do(req)
	if err != nil {
		return accountCheckMeta{}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return accountCheckMeta{}
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		return accountCheckMeta{}
	}
	var meta accountCheckMeta
	meta.PlanType = hostenv.FirstString(doc, "plan_type", "subscription_plan")
	meta.SubscriptionActiveUntil = hostenv.FirstString(doc, "active_until", "expires_at", "current_period_end")
	if meta.PlanType == "" || meta.SubscriptionActiveUntil == "" {
		if items, ok := doc["subscriptions"].([]any); ok {
			for _, it := range items {
				if m, ok := it.(map[string]any); ok {
					meta.PlanType = spi.NonEmptyOr(meta.PlanType, hostenv.FirstString(m, "plan_type", "subscription_plan"))
					meta.SubscriptionActiveUntil = spi.NonEmptyOr(meta.SubscriptionActiveUntil, hostenv.FirstString(m, "active_until", "expires_at", "current_period_end"))
				}
			}
		}
	}
	return meta
}

func normalizeQuota(ur *usageResponse) *Quota {
	q := &Quota{HourlyPercentage: 100, WeeklyPercentage: 100, UpdatedAt: time.Now().UnixMilli()}
	if ur == nil {
		return q
	}
	if ur.RateLimitResetCredits != nil && ur.RateLimitResetCredits.AvailableCount > 0 {
		q.ResetCreditsAvailable = ur.RateLimitResetCredits.AvailableCount
	}
	if ur.CodeReviewRateLimit != nil && ur.CodeReviewRateLimit.PrimaryWindow != nil {
		q.CodeReviewPresent = true
		q.CodeReviewPercentage = remainingPct(ur.CodeReviewRateLimit.PrimaryWindow)
	}
	if ur.RateLimit == nil {
		return q
	}
	if w := ur.RateLimit.PrimaryWindow; w != nil {
		q.HourlyPresent = true
		q.HourlyPercentage = remainingPct(w)
		q.HourlyResetAt = resetAtMs(w)
		q.HourlyWindowMinutes = windowMins(w)
	}
	if w := ur.RateLimit.SecondaryWindow; w != nil {
		q.WeeklyPresent = true
		q.WeeklyPercentage = remainingPct(w)
		q.WeeklyResetAt = resetAtMs(w)
		q.WeeklyWindowMinutes = windowMins(w)
	}
	return q
}

func remainingPct(w *windowInfo) int {
	if w == nil || w.UsedPercent == nil || math.IsNaN(*w.UsedPercent) || math.IsInf(*w.UsedPercent, 0) {
		return 100
	}
	if *w.UsedPercent <= 0 {
		return 100
	}
	if *w.UsedPercent >= 100 {
		return 0
	}
	return hostenv.ClampQuotaInt(int(math.Ceil(100.0 - *w.UsedPercent)))
}

func windowMins(w *windowInfo) int64 {
	if w == nil || w.LimitWindowSeconds == nil || *w.LimitWindowSeconds <= 0 {
		return 0
	}
	return (*w.LimitWindowSeconds + 59) / 60
}

func resetAtMs(w *windowInfo) int64 {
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
