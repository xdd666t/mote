package cursor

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
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/store"
	"mote/backend/internal/feature/aihub/providers"
)

const (
	cursorBalancePath = "/grok_api_v2.GrokBuildBilling/ListPrepaidBalanceChanges"
)

func (d *Driver) refreshCursorAccount(ctx context.Context, accountID string) error {
	mu := d.deps.Locks.ForAccount(model.PlatformCursor, accountID)
	mu.Lock()
	defer mu.Unlock()

	acc, ok := d.deps.Repo.FindCursorAccount(accountID)
	if !ok {
		return fmt.Errorf("未找到 Cursor 账号: %s", accountID)
	}
	ctx = d.deps.Host.WithAccountProxy(ctx, model.PlatformCursor, accountID)
	accessTok := d.deps.Env.OpenSecret(acc.AccessTokenSealed)
	refreshTok := d.deps.Env.OpenSecret(acc.RefreshTokenSealed)
	if strings.TrimSpace(accessTok) == "" {
		return errors.New("Cursor 账号缺少 accessToken")
	}

	// 1. JWT 即将过期（<= 5m）且有 refreshToken 时先刷新 OAuth Token
	if refreshTok != "" && isCursorJWTExpiringSoon(accessTok, 5*time.Minute) {
		newAT, newRT, shouldLogout, rErr := d.refreshCursorOAuthToken(ctx, refreshTok)
		if shouldLogout {
			acc.RequiresReauth = true
			acc.ReauthReason = "Cursor 会话已登出，请重新登录"
			acc.QuotaError = acc.ReauthReason
			acc.LastRefreshedAt = time.Now().UnixMilli()
			d.persistCursorAccountUpdate(ctx, acc)
			return errors.New(acc.ReauthReason)
		}
		if rErr == nil && newAT != "" {
			accessTok = newAT
			if s, e := d.deps.Env.SealSecret(accessTok); e == nil {
				acc.AccessTokenSealed = s
			}
			if newRT != "" {
				refreshTok = newRT
				if s, e := d.deps.Env.SealSecret(refreshTok); e == nil {
					acc.RefreshTokenSealed = s
				}
			}
			d.persistCursorAccountUpdate(ctx, acc)
		}
	}

	// 2. GetUserMeta + Stripe Profile
	if meta, err := d.postCursorBearerJSON(ctx, d.cursorAPIBase()+"/aiserver.v1.AuthService/GetUserMeta", accessTok, map[string]any{}, false); err == nil {
		if em := providers.FirstString(meta, "email"); em != "" {
			acc.Email = strings.ToLower(em)
		}
		if nm := providers.FirstString(meta, "name", "displayName"); nm != "" {
			acc.Name = nm
		}
	}
	stripe, sErr := d.getCursorBearerJSON(ctx, d.cursorAPIBase()+"/auth/full_stripe_profile", accessTok)
	if sErr != nil {
		stripe, sErr = d.getCursorBearerJSON(ctx, d.cursorAPIBase()+"/auth/stripe_profile", accessTok)
	}
	if sErr == nil && stripe != nil {
		if mt := providers.FirstString(stripe, "membershipType"); mt != "" {
			acc.MembershipType = mt
		}
		if ss := providers.FirstString(stripe, "subscriptionStatus"); ss != "" {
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
	planResp, _ := d.cursorDashboardRead(ctx, accessTok, "GetPlanInfo", map[string]any{})
	periodResp, periodErr := d.cursorDashboardRead(ctx, accessTok, "GetCurrentPeriodUsage", map[string]any{})

	unified := isCursorUnifiedUsage(planResp, acc.MembershipType)
	var legacySummary map[string]any
	var creditsObj map[string]any
	var sand *model.CursorSandUsage

	if !unified {
		legacySummary, _ = d.fetchCursorUsageSummary(ctx, accessTok)
		if su, suErr := d.fetchCursorSandUsage(ctx, accessTok); suErr == nil && su != nil {
			sand = su
		} else if acc.SandUsage != nil {
			cp := *acc.SandUsage
			cp.Stale = true
			sand = &cp
		}
	} else if !acc.IsEnterprise {
		creditsObj = d.readCursorCredits(ctx, accessTok)
	}

	var usage map[string]any
	if periodResp != nil {
		usage = periodResp
	} else if legacySummary != nil {
		usage = legacySummary
	} else if periodErr != nil {
		acc.QuotaError = periodErr.Error()
		acc.LastRefreshedAt = time.Now().UnixMilli()
		d.persistCursorAccountUpdate(ctx, acc)
		return periodErr
	} else {
		usage = map[string]any{}
	}

	if legacySummary != nil {
		if mt := providers.FirstString(legacySummary, "membershipType"); mt != "" {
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
		if s, e := d.deps.Env.SealSecret(string(raw)); e == nil {
			acc.UsageRawSealed = s
		}
	}
	acc.Quota = parseCursorQuota(acc.MembershipType, acc.IsEnterprise, usage, acc.SandUsage)
	acc.QuotaError = ""
	acc.RequiresReauth = false
	acc.ReauthReason = ""
	acc.LastRefreshedAt = time.Now().UnixMilli()
	d.persistCursorAccountUpdate(ctx, acc)
	d.deps.Host.OnCursorQuotaUpdated(ctx, acc)
	return nil
}

func isCursorJWTExpiringSoon(token string, window time.Duration) bool {
	claims := providers.DecodeJWTPayload(token)
	if claims == nil {
		return false
	}
	exp, ok := providers.AnyFloat(claims["exp"])
	if !ok || exp <= 0 {
		return false
	}
	return int64(exp)*1000 <= time.Now().Add(window).UnixMilli()
}

func (d *Driver) refreshCursorOAuthToken(ctx context.Context, refreshTok string) (string, string, bool, error) {
	body, _ := json.Marshal(map[string]string{
		"grant_type":    "refresh_token",
		"client_id":     cursorOAuthClientID,
		"refresh_token": refreshTok,
	})
	resp, err := providers.PostJSONSimple(ctx, d.deps.Host.HTTPClient(), d.cursorAPIBase()+"/oauth/token", body)
	if err != nil {
		return "", "", false, err
	}
	if sl, ok := resp["shouldLogout"].(bool); ok && sl {
		return "", "", true, errors.New("shouldLogout")
	}
	return providers.FirstString(resp, "access_token", "accessToken"), providers.FirstString(resp, "refresh_token", "refreshToken"), false, nil
}

func (d *Driver) cursorDashboardRead(ctx context.Context, token, method string, payload map[string]any) (map[string]any, error) {
	return d.postCursorBearerJSON(ctx, d.cursorAPIBase()+"/aiserver.v1.DashboardService/"+method, token, payload, true)
}

func (d *Driver) postCursorBearerJSON(ctx context.Context, endpoint, token string, payload any, connectRPC bool) (map[string]any, error) {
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
	resp, err := d.deps.Host.HTTPClient().Do(req)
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

func (d *Driver) getCursorBearerJSON(ctx context.Context, endpoint, token string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	resp, err := d.deps.Host.HTTPClient().Do(req)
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

func (d *Driver) fetchCursorUsageSummary(ctx context.Context, token string) (map[string]any, error) {
	cookie := cursorSessionCookieHeader(token)
	if cookie == "" {
		return nil, errors.New("Cursor token 无法构造 Session Cookie")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.cursorWebBase()+"/api/usage-summary", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Accept", "application/json")
	resp, err := d.deps.Host.HTTPClient().Do(req)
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

func (d *Driver) fetchCursorSandUsage(ctx context.Context, token string) (*model.CursorSandUsage, error) {
	cookie := cursorSessionCookieHeader(token)
	if cookie == "" {
		return nil, errors.New("missing cookie")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.cursorWebBase()+"/api/dashboard/get-sand-usage-status", bytes.NewReader([]byte(`{}`)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := d.deps.Host.HTTPClient().Do(req)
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
	pct, ok := providers.AnyFloat(obj["percentUsed"])
	if !ok {
		pct, ok = providers.AnyFloat(obj["percent_used"])
	}
	if !ok {
		return nil, nil
	}
	return &model.CursorSandUsage{
		PercentUsed: providers.ClampFloat(pct, 0, 100),
		ResetAt:     providers.ParseTimestampMs(obj["resetAt"]),
		Stale:       false,
	}, nil
}

func (d *Driver) readCursorCredits(ctx context.Context, token string) map[string]any {
	credits := map[string]any{}
	if cents, ok, err := d.readCursorWalletBalance(ctx, token); err == nil && ok {
		credits["balanceCents"] = cents
	}
	billing, bErr := d.cursorDashboardRead(ctx, token, "GetUserPrepaidBilling", map[string]any{"limit": 1})
	limit, _ := d.cursorDashboardRead(ctx, token, "GetHardLimit", map[string]any{"personalScope": true})
	if bErr == nil && billing["eligible"] == true {
		if spent, ok := providers.AnyFloat(billing["spentThisMonthCents"]); ok {
			credits["monthlyUsedCents"] = int64(spent)
		}
		if rule, ok := billing["autoTopUp"].(map[string]any); ok {
			enabled, _ := rule["enabled"].(bool)
			credits["autoTopUpEnabled"] = enabled
			if enabled {
				if th, ok := providers.AnyFloat(rule["thresholdCents"]); ok {
					credits["autoTopUpThresholdCents"] = int64(th)
				}
				if am, ok := providers.AnyFloat(rule["topUpAmountCents"]); ok {
					credits["autoTopUpAmountCents"] = int64(am)
				}
			}
		} else {
			credits["autoTopUpEnabled"] = false
		}
		if limit != nil {
			if limit["noUsageBasedAllowed"] == true {
				credits["monthlyLimitCents"] = int64(0)
			} else if hl, ok := providers.AnyFloat(limit["hardLimit"]); ok {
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

func (d *Driver) readCursorWalletBalance(ctx context.Context, token string) (int64, bool, error) {
	auth, err := d.cursorDashboardRead(ctx, token, "GetXaiCommerceBearerToken", map[string]any{"purpose": 2})
	if err != nil {
		return 0, false, err
	}
	if _, refused := auth["refusal"]; refused {
		return 0, false, nil
	}
	cred, _ := auth["credential"].(map[string]any)
	walletTok := providers.FirstString(cred, "token")
	edgeBase := providers.FirstString(cred, "edgeBaseUrl")
	if walletTok == "" || edgeBase == "" {
		return 0, false, errors.New("Cursor 钱包响应缺少凭据或地址")
	}
	u, err := url.Parse(edgeBase)
	if err != nil || (u.Scheme != "https" && d.APIBaseURL == "") || u.Host == "" {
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
	resp, err := d.deps.Host.HTTPClient().Do(req)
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

func (d *Driver) persistCursorAccountUpdate(ctx context.Context, acc model.StoredCursorAccount) {
	d.deps.Repo.Lock()
	store.UpsertCursorLocked(d.deps.Repo.StateLocked(), acc)
	_ = d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()
}

