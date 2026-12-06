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
	"strings"
	"time"
)

func (r *Runtime) kiroMgmtURL(region, profileARN string) string {
	base := strings.TrimRight(r.kiroMgmtBaseURL, "/")
	if base == "" {
		base = fmt.Sprintf("https://management.%s.kiro.dev", normalizeKiroRegion(region))
	}
	u, _ := url.Parse(base + "/Get-Usage-Limits")
	q := u.Query()
	q.Set("origin", "AI_EDITOR")
	q.Set("isEmailRequired", "true")
	if strings.TrimSpace(profileARN) != "" {
		q.Set("profileArn", strings.TrimSpace(profileARN))
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func kiroUsageTokenTypeHeader(authMethod string) string {
	switch strings.TrimSpace(authMethod) {
	case "IdC":
		return "SSO_OIDC"
	case "external_idp":
		return "EXTERNAL_IDP"
	case "machine_token":
		return "KIRO_MACHINE_TOKEN"
	case "api_key":
		return "API_KEY"
	default:
		return ""
	}
}

func (r *Runtime) refreshKiroAccount(ctx context.Context, accountID string) error {
	mu := r.lockForAccount(PlatformKiro, accountID)
	mu.Lock()
	defer mu.Unlock()

	acc, ok := r.findKiroAccount(accountID)
	if !ok {
		return fmt.Errorf("未找到 Kiro 账号: %s", accountID)
	}
	ctx = r.withAccountProxy(ctx, PlatformKiro, accountID)
	accessTok := r.openSecret(acc.AccessTokenSealed)
	refreshTok := r.openSecret(acc.RefreshTokenSealed)
	clientSecret := r.openSecret(acc.ClientSecretSealed)

	// 到期或缺少 accessToken 时按渠道分离刷新
	if refreshTok != "" && (accessTok == "" || acc.ExpiresAt <= 0 || acc.ExpiresAt-time.Now().UnixMilli() <= 5*60*1000) {
		newAT, newRT, newExp, refErr := r.refreshKiroTokenByChannel(ctx, acc, refreshTok, clientSecret)
		if refErr != nil {
			acc.RequiresReauth = true
			acc.ReauthReason = refErr.Error()
			acc.QuotaError = refErr.Error()
			acc.LastRefreshedAt = time.Now().UnixMilli()
			r.persistKiroAccountUpdate(ctx, acc)
			return refErr
		}
		if newAT != "" {
			accessTok = newAT
			if s, e := r.sealSecret(accessTok); e == nil {
				acc.AccessTokenSealed = s
			}
		}
		if newRT != "" {
			refreshTok = newRT
			if s, e := r.sealSecret(refreshTok); e == nil {
				acc.RefreshTokenSealed = s
			}
		}
		if newExp > 0 {
			acc.ExpiresAt = newExp
		}
		r.persistKiroAccountUpdate(ctx, acc)
	}

	if accessTok == "" {
		return errors.New("Kiro 账号缺少 accessToken")
	}

	authRaw := r.unsealJSONMap(acc.AuthRawSealed)
	profRaw := r.unsealJSONMap(acc.ProfileRawSealed)
	profileARN := nonEmptyOr(firstString(profRaw, "arn", "profileArn"), firstString(authRaw, "profileArn", "profile_arn", "arn"))

	endpoint := r.kiroMgmtURL(acc.IDCRegion, profileARN)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessTok)
	req.Header.Set("Accept", "application/json")
	if tt := kiroUsageTokenTypeHeader(acc.AuthMethod); tt != "" {
		req.Header.Set("TokenType", tt)
	}

	resp, err := r.httpClient.Do(req)
	if err != nil {
		acc.QuotaError = err.Error()
		acc.LastRefreshedAt = time.Now().UnixMilli()
		r.persistKiroAccountUpdate(ctx, acc)
		return err
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	_ = resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden {
		bodyStr := string(raw)
		if strings.Contains(bodyStr, "TemporarilySuspended") || strings.Contains(strings.ToLower(bodyStr), "suspended") || strings.Contains(strings.ToLower(bodyStr), "banned") {
			acc.Status = "banned"
			acc.StatusReason = "账号已被官方封禁/暂停 (TemporarilySuspended)"
			acc.QuotaError = acc.StatusReason
			acc.LastRefreshedAt = time.Now().UnixMilli()
			r.persistKiroAccountUpdate(ctx, acc)
			return errors.New(acc.StatusReason)
		}
	}
	if resp.StatusCode == http.StatusUnauthorized {
		acc.RequiresReauth = true
		acc.ReauthReason = "Kiro 授权已过期 (HTTP 401)"
		acc.QuotaError = acc.ReauthReason
		acc.LastRefreshedAt = time.Now().UnixMilli()
		r.persistKiroAccountUpdate(ctx, acc)
		return errors.New(acc.ReauthReason)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		acc.QuotaError = fmt.Sprintf("Kiro Get-Usage-Limits 失败 (HTTP %d)", resp.StatusCode)
		acc.LastRefreshedAt = time.Now().UnixMilli()
		r.persistKiroAccountUpdate(ctx, acc)
		return errors.New(acc.QuotaError)
	}

	var usageObj map[string]any
	if err := json.Unmarshal(raw, &usageObj); err != nil {
		return err
	}
	if em := extractTraeNestedString(usageObj, []string{"userInfo", "email"}, []string{"email"}); em != "" {
		acc.Email = strings.ToLower(em)
	}
	if uid := extractTraeNestedString(usageObj, []string{"userInfo", "userId"}, []string{"userId"}); uid != "" {
		acc.UserID = uid
	}
	if s, e := r.sealSecret(string(raw)); e == nil {
		acc.UsageRawSealed = s
	}
	acc.Quota = parseKiroQuota(usageObj)
	acc.Status = "normal"
	acc.StatusReason = ""
	acc.QuotaError = ""
	acc.RequiresReauth = false
	acc.ReauthReason = ""
	acc.LastRefreshedAt = time.Now().UnixMilli()
	r.persistKiroAccountUpdate(ctx, acc)
	r.onKiroQuotaUpdated(acc)
	return nil
}

func (r *Runtime) refreshKiroTokenByChannel(ctx context.Context, acc storedKiroAccount, refreshTok, clientSecret string) (string, string, int64, error) {
	if strings.EqualFold(acc.AuthMethod, "IdC") {
		if acc.ClientID == "" || clientSecret == "" {
			return "", "", 0, errors.New("Kiro IdC 账号缺少 clientId/clientSecret，请重新登录")
		}
		body, _ := json.Marshal(map[string]any{
			"clientId":     acc.ClientID,
			"clientSecret": clientSecret,
			"grantType":    "refresh_token",
			"refreshToken": refreshTok,
		})
		resp, err := r.postJSONSimple(ctx, r.kiroOIDCBase(acc.IDCRegion)+"/token", body)
		if err != nil {
			return "", "", 0, fmt.Errorf("Kiro IdC Token 刷新失败: %w", err)
		}
		at := firstString(resp, "accessToken", "access_token")
		rt := firstString(resp, "refreshToken", "refresh_token")
		var exp int64
		if sec, ok := anyFloat(resp["expiresIn"]); ok && sec > 0 {
			exp = time.Now().Add(time.Duration(sec) * time.Second).UnixMilli()
		}
		return at, rt, exp, nil
	}
	body, _ := json.Marshal(map[string]any{"refreshToken": refreshTok})
	resp, err := r.postJSONSimple(ctx, r.kiroAuthBase()+"/refreshToken", body)
	if err != nil {
		return "", "", 0, fmt.Errorf("Kiro Social Token 刷新失败: %w", err)
	}
	at := firstString(resp, "accessToken", "access_token")
	rt := firstString(resp, "refreshToken", "refresh_token")
	exp := parseTraeTimestampMs(resp["expiresAt"])
	if exp == 0 {
		if sec, ok := anyFloat(resp["expiresIn"]); ok && sec > 0 {
			exp = time.Now().Add(time.Duration(sec) * time.Second).UnixMilli()
		}
	}
	return at, rt, exp, nil
}

func (r *Runtime) persistKiroAccountUpdate(ctx context.Context, acc storedKiroAccount) {
	r.mu.Lock()
	r.upsertKiroLocked(acc)
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
}

func parseKiroQuota(raw map[string]any) *KiroQuota {
	q := &KiroQuota{
		PlanName:  "Free",
		UpdatedAt: time.Now().UnixMilli(),
	}
	if raw == nil {
		return q
	}
	root := raw
	if inner, ok := raw["kiro.resourceNotifications.usageState"].(map[string]any); ok {
		root = inner
	} else if inner, ok := raw["usageState"].(map[string]any); ok {
		root = inner
	}

	if pn := extractTraeNestedString(root,
		[]string{"subscriptionInfo", "subscriptionTitle"},
		[]string{"subscriptionInfo", "subscriptionName"},
		[]string{"planName"}, []string{"currentPlanName"}, []string{"plan", "name"},
	); pn != "" {
		q.PlanName = pn
	}
	q.PlanTier = extractTraeNestedString(root, []string{"subscriptionInfo", "type"}, []string{"planTier"}, []string{"tier"})

	var breakdown map[string]any
	if list, ok := root["usageBreakdownList"].([]any); ok && len(list) > 0 {
		breakdown, _ = list[0].(map[string]any)
	} else if list, ok := root["usageBreakdowns"].([]any); ok && len(list) > 0 {
		breakdown, _ = list[0].(map[string]any)
	}

	if breakdown != nil {
		total, hasTotal := anyFloat(breakdown["usageLimitWithPrecision"])
		if !hasTotal {
			total, hasTotal = anyFloat(breakdown["usageLimit"])
		}
		used, hasUsed := anyFloat(breakdown["currentUsageWithPrecision"])
		if !hasUsed {
			used, hasUsed = anyFloat(breakdown["currentUsage"])
		}
		if hasTotal {
			q.CreditsTotal = total
			q.CreditsUsed = used
			q.CreditsRemaining = math.Max(total-used, 0)
			q.HasCredits = true
			if total > 0 {
				q.RemainingPercent = int(math.Round(clampFloat(q.CreditsRemaining/total*100, 0, 100)))
			}
		}
		ft, _ := breakdown["freeTrialInfo"].(map[string]any)
		if ft == nil {
			ft, _ = breakdown["freeTrialUsage"].(map[string]any)
		}
		if ft != nil {
			bt, hasBT := anyFloat(ft["usageLimitWithPrecision"])
			if !hasBT {
				bt, hasBT = anyFloat(ft["usageLimit"])
			}
			bu, _ := anyFloat(ft["currentUsageWithPrecision"])
			if bu == 0 {
				bu, _ = anyFloat(ft["currentUsage"])
			}
			if hasBT && bt > 0 {
				q.BonusTotal = bt
				q.BonusUsed = bu
				q.BonusRemaining = math.Max(bt-bu, 0)
				q.HasBonus = true
			}
			if d, ok := anyFloat(ft["daysRemaining"]); ok {
				q.BonusExpireDays = int64(math.Round(d))
			} else if exp := parseTraeTimestampMs(ft["freeTrialExpiry"]); exp > time.Now().UnixMilli() {
				q.BonusExpireDays = int64(math.Ceil(float64(exp-time.Now().UnixMilli()) / float64(24*time.Hour.Milliseconds())))
			}
		}
		if rs := parseTraeTimestampMs(breakdown["nextDateReset"]); rs > 0 {
			q.UsageResetAt = rs
		} else if rs := parseTraeTimestampMs(breakdown["resetDate"]); rs > 0 {
			q.UsageResetAt = rs
		}
	}
	if q.UsageResetAt == 0 {
		q.UsageResetAt = extractTraeNestedTimestampMs(root, []string{"nextDateReset"}, []string{"resetAt"}, []string{"resetTime"})
	}
	return q
}
