package aihub

import (
	"bytes"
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

const (
	cursorBalancePath = "/grok_api_v2.GrokBuildBilling/ListPrepaidBalanceChanges"
)

func (r *Runtime) refreshCursorAccount(ctx context.Context, accountID string) error {
	mu := r.lockForAccount(PlatformCursor, accountID)
	mu.Lock()
	defer mu.Unlock()

	acc, ok := r.findCursorAccount(accountID)
	if !ok {
		return fmt.Errorf("未找到 Cursor 账号: %s", accountID)
	}
	ctx = r.withAccountProxy(ctx, PlatformCursor, accountID)
	accessTok := r.openSecret(acc.AccessTokenSealed)
	refreshTok := r.openSecret(acc.RefreshTokenSealed)
	if strings.TrimSpace(accessTok) == "" {
		return errors.New("Cursor 账号缺少 accessToken")
	}

	// 1. JWT 即将过期（<= 5m）且有 refreshToken 时先刷新 OAuth Token
	if refreshTok != "" && isCursorJWTExpiringSoon(accessTok, 5*time.Minute) {
		newAT, newRT, shouldLogout, rErr := r.refreshCursorOAuthToken(ctx, refreshTok)
		if shouldLogout {
			acc.RequiresReauth = true
			acc.ReauthReason = "Cursor 会话已登出，请重新登录"
			acc.QuotaError = acc.ReauthReason
			acc.LastRefreshedAt = time.Now().UnixMilli()
			r.persistCursorAccountUpdate(ctx, acc)
			return errors.New(acc.ReauthReason)
		}
		if rErr == nil && newAT != "" {
			accessTok = newAT
			if s, e := r.sealSecret(accessTok); e == nil {
				acc.AccessTokenSealed = s
			}
			if newRT != "" {
				refreshTok = newRT
				if s, e := r.sealSecret(refreshTok); e == nil {
					acc.RefreshTokenSealed = s
				}
			}
			r.persistCursorAccountUpdate(ctx, acc)
		}
	}

	// 2. GetUserMeta + Stripe Profile
	if meta, err := r.postCursorBearerJSON(ctx, r.cursorAPIBase()+"/aiserver.v1.AuthService/GetUserMeta", accessTok, map[string]any{}, false); err == nil {
		if em := firstString(meta, "email"); em != "" {
			acc.Email = strings.ToLower(em)
		}
		if nm := firstString(meta, "name", "displayName"); nm != "" {
			acc.Name = nm
		}
	}
	stripe, sErr := r.getCursorBearerJSON(ctx, r.cursorAPIBase()+"/auth/full_stripe_profile", accessTok)
	if sErr != nil {
		stripe, sErr = r.getCursorBearerJSON(ctx, r.cursorAPIBase()+"/auth/stripe_profile", accessTok)
	}
	if sErr == nil && stripe != nil {
		if mt := firstString(stripe, "membershipType"); mt != "" {
			acc.MembershipType = mt
		}
		if ss := firstString(stripe, "subscriptionStatus"); ss != "" {
			acc.SubscriptionStatus = ss
		}
		if b, ok := stripe["isEnterprise"].(bool); ok {
			acc.IsEnterprise = b
		}
		if b, ok := stripe["isTeamMember"].(bool); ok {
			acc.IsTeamMember = b
		}
	}

	// 3. Connect-RPC DashboardService: GetPlanInfo + GetCurrentPeriodUsage
	planResp, _ := r.cursorDashboardRead(ctx, accessTok, "GetPlanInfo", map[string]any{})
	periodResp, periodErr := r.cursorDashboardRead(ctx, accessTok, "GetCurrentPeriodUsage", map[string]any{})

	unified := isCursorUnifiedUsage(planResp, acc.MembershipType)
	var legacySummary map[string]any
	var creditsObj map[string]any
	var sand *CursorSandUsage

	if !unified {
		legacySummary, _ = r.fetchCursorUsageSummary(ctx, accessTok)
		if su, suErr := r.fetchCursorSandUsage(ctx, accessTok); suErr == nil && su != nil {
			sand = su
		} else if acc.SandUsage != nil {
			cp := *acc.SandUsage
			cp.Stale = true
			sand = &cp
		}
	} else if !acc.IsEnterprise {
		creditsObj = r.readCursorCredits(ctx, accessTok)
	}

	var usage map[string]any
	if periodResp != nil {
		usage = periodResp
	} else if legacySummary != nil {
		usage = legacySummary
	} else if periodErr != nil {
		acc.QuotaError = periodErr.Error()
		acc.LastRefreshedAt = time.Now().UnixMilli()
		r.persistCursorAccountUpdate(ctx, acc)
		return periodErr
	} else {
		usage = map[string]any{}
	}

	if legacySummary != nil {
		if mt := firstString(legacySummary, "membershipType"); mt != "" {
			acc.MembershipType = mt
		}
		for _, k := range []string{
			"individualUsage", "individual_usage", "teamUsage", "team_usage",
			"limitType", "limit_type", "isUnlimited", "is_unlimited",
			"unifiedIncludedUsage", "includedUsagePeriod", "includedUsageResetsAt",
			"billingCycleEnd", "billing_cycle_end",
		} {
			if v, ok := legacySummary[k]; ok {
				usage[k] = v
			}
		}
	}
	if planResp != nil {
		if pi, ok := planResp["planInfo"].(map[string]any); ok {
			usage["planInfo"] = pi
		}
		if m, ok := planResp["isMerged"].(bool); ok {
			usage["isMerged"] = m && !acc.IsEnterprise
		}
	}
	if creditsObj != nil {
		usage["credits"] = creditsObj
	}
	if sand != nil {
		acc.SandUsage = sand
	}
	if raw, mErr := json.Marshal(usage); mErr == nil {
		if s, e := r.sealSecret(string(raw)); e == nil {
			acc.UsageRawSealed = s
		}
	}
	acc.Quota = parseCursorQuota(acc.MembershipType, acc.IsEnterprise, usage, acc.SandUsage)
	acc.QuotaError = ""
	acc.RequiresReauth = false
	acc.ReauthReason = ""
	acc.LastRefreshedAt = time.Now().UnixMilli()
	r.persistCursorAccountUpdate(ctx, acc)
	r.onCursorQuotaUpdated(ctx, acc)
	return nil
}

func isCursorJWTExpiringSoon(token string, window time.Duration) bool {
	claims := decodeJWTPayload(token)
	if claims == nil {
		return false
	}
	exp, ok := anyFloat(claims["exp"])
	if !ok || exp <= 0 {
		return false
	}
	return int64(exp)*1000 <= time.Now().Add(window).UnixMilli()
}

func (r *Runtime) refreshCursorOAuthToken(ctx context.Context, refreshTok string) (string, string, bool, error) {
	body, _ := json.Marshal(map[string]string{
		"grant_type":    "refresh_token",
		"client_id":     cursorOAuthClientID,
		"refresh_token": refreshTok,
	})
	resp, err := r.postJSONSimple(ctx, r.cursorAPIBase()+"/oauth/token", body)
	if err != nil {
		return "", "", false, err
	}
	if sl, ok := resp["shouldLogout"].(bool); ok && sl {
		return "", "", true, errors.New("shouldLogout")
	}
	return firstString(resp, "access_token", "accessToken"), firstString(resp, "refresh_token", "refreshToken"), false, nil
}

func (r *Runtime) cursorDashboardRead(ctx context.Context, token, method string, payload map[string]any) (map[string]any, error) {
	return r.postCursorBearerJSON(ctx, r.cursorAPIBase()+"/aiserver.v1.DashboardService/"+method, token, payload, true)
}

func (r *Runtime) postCursorBearerJSON(ctx context.Context, endpoint, token string, payload any, connectRPC bool) (map[string]any, error) {
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if connectRPC {
		req.Header.Set("Connect-Protocol-Version", "1")
	}
	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var obj map[string]any
	if err := json.Unmarshal(body, &obj); err != nil {
		return nil, err
	}
	return obj, nil
}

func (r *Runtime) getCursorBearerJSON(ctx context.Context, endpoint, token string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var obj map[string]any
	if err := json.Unmarshal(body, &obj); err != nil {
		return nil, err
	}
	return obj, nil
}

func cursorSessionCookieHeader(accessTok string) string {
	uid := extractCursorUserIDFromJWT(accessTok)
	if uid == "" {
		return ""
	}
	return "WorkosCursorSessionToken=" + uid + "%3A%3A" + accessTok
}

func (r *Runtime) fetchCursorUsageSummary(ctx context.Context, token string) (map[string]any, error) {
	cookie := cursorSessionCookieHeader(token)
	if cookie == "" {
		return nil, errors.New("Cursor token 无法构造 Session Cookie")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.cursorWebBase()+"/api/usage-summary", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Accept", "application/json")
	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var obj map[string]any
	if err := json.Unmarshal(body, &obj); err != nil {
		return nil, err
	}
	return obj, nil
}

func (r *Runtime) fetchCursorSandUsage(ctx context.Context, token string) (*CursorSandUsage, error) {
	cookie := cursorSessionCookieHeader(token)
	if cookie == "" {
		return nil, errors.New("missing cookie")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.cursorWebBase()+"/api/dashboard/get-sand-usage-status", bytes.NewReader([]byte(`{}`)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var obj map[string]any
	if err := json.Unmarshal(body, &obj); err != nil {
		return nil, err
	}
	pct, ok := anyFloat(obj["percentUsed"])
	if !ok {
		pct, ok = anyFloat(obj["percent_used"])
	}
	if !ok {
		return nil, nil
	}
	return &CursorSandUsage{
		PercentUsed: clampFloat(pct, 0, 100),
		ResetAt:     parseTraeTimestampMs(obj["resetAt"]),
		Stale:       false,
	}, nil
}

func (r *Runtime) readCursorCredits(ctx context.Context, token string) map[string]any {
	credits := map[string]any{}
	if cents, ok, err := r.readCursorWalletBalance(ctx, token); err == nil && ok {
		credits["balanceCents"] = cents
	}
	billing, bErr := r.cursorDashboardRead(ctx, token, "GetUserPrepaidBilling", map[string]any{"limit": 1})
	limit, _ := r.cursorDashboardRead(ctx, token, "GetHardLimit", map[string]any{"personalScope": true})
	if bErr == nil && billing["eligible"] == true {
		if spent, ok := anyFloat(billing["spentThisMonthCents"]); ok {
			credits["monthlyUsedCents"] = int64(spent)
		}
		if rule, ok := billing["autoTopUp"].(map[string]any); ok {
			enabled, _ := rule["enabled"].(bool)
			credits["autoTopUpEnabled"] = enabled
			if enabled {
				if th, ok := anyFloat(rule["thresholdCents"]); ok {
					credits["autoTopUpThresholdCents"] = int64(th)
				}
				if am, ok := anyFloat(rule["topUpAmountCents"]); ok {
					credits["autoTopUpAmountCents"] = int64(am)
				}
			}
		} else {
			credits["autoTopUpEnabled"] = false
		}
		if limit != nil {
			if limit["noUsageBasedAllowed"] == true {
				credits["monthlyLimitCents"] = int64(0)
			} else if hl, ok := anyFloat(limit["hardLimit"]); ok {
				n := int64(hl)
				if n <= 0 {
					credits["monthlyLimitCents"] = int64(0)
				} else if n >= math.MaxInt32 {
					credits["monthlyLimitCents"] = nil
				} else {
					credits["monthlyLimitCents"] = n * 100
				}
			}
		}
	}
	return credits
}

func (r *Runtime) readCursorWalletBalance(ctx context.Context, token string) (int64, bool, error) {
	auth, err := r.cursorDashboardRead(ctx, token, "GetXaiCommerceBearerToken", map[string]any{"purpose": 2})
	if err != nil {
		return 0, false, err
	}
	if _, refused := auth["refusal"]; refused {
		return 0, false, nil
	}
	cred, _ := auth["credential"].(map[string]any)
	walletTok := firstString(cred, "token")
	edgeBase := firstString(cred, "edgeBaseUrl")
	if walletTok == "" || edgeBase == "" {
		return 0, false, errors.New("Cursor 钱包响应缺少凭据或地址")
	}
	u, err := url.Parse(edgeBase)
	if err != nil || (u.Scheme != "https" && r.cursorAPIBaseURL == "") || u.Host == "" {
		return 0, false, errors.New("Cursor 钱包地址无效")
	}
	u.Path = cursorBalancePath
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader([]byte{0, 0, 0, 0, 0}))
	if err != nil {
		return 0, false, err
	}
	req.Header.Set("Authorization", "Bearer "+walletTok)
	req.Header.Set("Content-Type", "application/grpc-web+proto")
	req.Header.Set("X-Grpc-Web", "1")
	resp, err := r.httpClient.Do(req)
	if err != nil {
		return 0, false, err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, false, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return decodeCursorWalletBalanceGRPCWeb(body)
}

func (r *Runtime) persistCursorAccountUpdate(ctx context.Context, acc storedCursorAccount) {
	r.mu.Lock()
	r.upsertCursorLocked(acc)
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
}

