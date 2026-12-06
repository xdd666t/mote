package kiro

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

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
)

func (p *Plugin) mgmtURL(region, profileARN string) string {
	base := strings.TrimRight(p.MgmtBaseURL, "/")
	if base == "" {
		base = fmt.Sprintf("https://management.%s.kiro.dev", normalizeRegion(region))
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

func usageTokenTypeHeader(authMethod string) string {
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

func (p *Plugin) RefreshAccount(ctx context.Context, acc spi.StoredAccount, _ bool) (spi.AccountMutation, error) {
	if p.svc.Proxy != nil {
		ctx = p.svc.Proxy.WithAccountProxy(ctx, PlatformID, acc.ID)
	}
	pl := decodePayload(acc)
	creds := p.openCredentials(acc)
	accessTok := strings.TrimSpace(creds.AccessToken)
	refreshTok := strings.TrimSpace(creds.RefreshToken)
	clientSecret := strings.TrimSpace(creds.ClientSecret)

	credsChanged := false
	if refreshTok != "" && (accessTok == "" || pl.ExpiresAt <= 0 || pl.ExpiresAt-time.Now().UnixMilli() <= 5*60*1000) {
		newAT, newRT, newExp, refErr := p.refreshTokenByChannel(ctx, pl, refreshTok, clientSecret)
		if refErr != nil {
			errStr := refErr.Error()
			return spi.AccountMutation{
				RequiresReauth: hostenv.BoolPtr(true), ReauthReason: &errStr, QuotaError: &errStr, TouchedRefreshed: true,
			}, refErr
		}
		if newAT != "" {
			accessTok, creds.AccessToken, credsChanged = newAT, newAT, true
		}
		if newRT != "" {
			refreshTok, creds.RefreshToken, credsChanged = newRT, newRT, true
		}
		if newExp > 0 {
			pl.ExpiresAt = newExp
		}
		sealed := p.sealCredentials(creds)
		_, _ = p.svc.Store.ApplyAccountMutation(ctx, acc.ID, spi.AccountMutation{
			CredentialsSealed: &sealed, Payload: hostenv.MustMarshalJSON(pl),
		})
	}

	if accessTok == "" {
		return spi.AccountMutation{TouchedRefreshed: true}, errors.New("Kiro 账号缺少 accessToken")
	}

	profileARN := spi.NonEmptyOr(
		hostenv.FirstString(creds.ProfileRaw, "arn", "profileArn"),
		hostenv.FirstString(creds.AuthRaw, "profileArn", "profile_arn", "arn"),
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.mgmtURL(pl.IDCRegion, profileARN), nil)
	if err != nil {
		return spi.AccountMutation{}, err
	}
	req.Header.Set("Authorization", "Bearer "+accessTok)
	req.Header.Set("Accept", "application/json")
	if tt := usageTokenTypeHeader(pl.AuthMethod); tt != "" {
		req.Header.Set("TokenType", tt)
	}

	resp, err := p.svc.Host.HTTPClient().Do(req)
	if err != nil {
		errStr := err.Error()
		return spi.AccountMutation{QuotaError: &errStr, TouchedRefreshed: true}, err
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	_ = resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden {
		bodyStr := string(raw)
		if strings.Contains(bodyStr, "TemporarilySuspended") || strings.Contains(strings.ToLower(bodyStr), "suspended") || strings.Contains(strings.ToLower(bodyStr), "banned") {
			reason := "账号已被官方封禁/暂停 (TemporarilySuspended)"
			pl.StatusReason = reason
			return spi.AccountMutation{
				Status: hostenv.StrPtr("banned"), Payload: hostenv.MustMarshalJSON(pl), QuotaError: &reason, TouchedRefreshed: true,
			}, errors.New(reason)
		}
	}
	if resp.StatusCode == http.StatusUnauthorized {
		reason := "Kiro 授权已过期 (HTTP 401)"
		return spi.AccountMutation{
			RequiresReauth: hostenv.BoolPtr(true), ReauthReason: &reason, QuotaError: &reason, TouchedRefreshed: true,
		}, errors.New(reason)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := fmt.Sprintf("Kiro Get-Usage-Limits 失败 (HTTP %d)", resp.StatusCode)
		return spi.AccountMutation{QuotaError: &msg, TouchedRefreshed: true}, errors.New(msg)
	}

	var usageObj map[string]any
	if err := json.Unmarshal(raw, &usageObj); err != nil {
		return spi.AccountMutation{}, err
	}
	var idPtr, dnPtr *string
	if em := hostenv.ExtractNestedString(usageObj, []string{"userInfo", "email"}, []string{"email"}); em != "" {
		low := strings.ToLower(em)
		idPtr = &low
		if acc.DisplayName == "" || strings.EqualFold(acc.DisplayName, "unknown@kiro.local") {
			dnPtr = &low
		}
	}
	if uid := hostenv.ExtractNestedString(usageObj, []string{"userInfo", "userId"}, []string{"userId"}); uid != "" {
		pl.UserID = uid
	}
	creds.UsageRaw = usageObj
	credsChanged = true

	pl.StatusReason = ""
	q := parseKiroQuota(usageObj)
	mut := spi.AccountMutation{
		Identity:         idPtr,
		DisplayName:      dnPtr,
		Status:           hostenv.StrPtr("normal"),
		Payload:          hostenv.MustMarshalJSON(pl),
		Quota:            hostenv.MustMarshalJSON(q),
		QuotaError:       hostenv.StrPtr(""),
		RequiresReauth:   hostenv.BoolPtr(false),
		ReauthReason:     hostenv.StrPtr(""),
		TouchedRefreshed: true,
	}
	if credsChanged {
		sealed := p.sealCredentials(creds)
		mut.CredentialsSealed = &sealed
	}
	return mut, nil
}

func (p *Plugin) refreshTokenByChannel(ctx context.Context, pl Payload, refreshTok, clientSecret string) (string, string, int64, error) {
	if strings.EqualFold(pl.AuthMethod, "IdC") {
		if pl.ClientID == "" || clientSecret == "" {
			return "", "", 0, errors.New("Kiro IdC 账号缺少 clientId/clientSecret，请重新登录")
		}
		body, _ := json.Marshal(map[string]any{
			"clientId": pl.ClientID, "clientSecret": clientSecret,
			"grantType": "refresh_token", "refreshToken": refreshTok,
		})
		resp, _, err := hostenv.PostJSONSimple(ctx, p.svc.Host.HTTPClient(), p.oidcBase(pl.IDCRegion)+"/token", body, nil)
		if err != nil {
			return "", "", 0, fmt.Errorf("Kiro IdC Token 刷新失败: %w", err)
		}
		at := hostenv.FirstString(resp, "accessToken", "access_token")
		rt := hostenv.FirstString(resp, "refreshToken", "refresh_token")
		var exp int64
		if sec, ok := hostenv.AnyFloat(resp["expiresIn"]); ok && sec > 0 {
			exp = time.Now().Add(time.Duration(sec) * time.Second).UnixMilli()
		}
		return at, rt, exp, nil
	}
	body, _ := json.Marshal(map[string]any{"refreshToken": refreshTok})
	resp, _, err := hostenv.PostJSONSimple(ctx, p.svc.Host.HTTPClient(), p.authBase()+"/refreshToken", body, nil)
	if err != nil {
		return "", "", 0, fmt.Errorf("Kiro Social Token 刷新失败: %w", err)
	}
	at := hostenv.FirstString(resp, "accessToken", "access_token")
	rt := hostenv.FirstString(resp, "refreshToken", "refresh_token")
	exp := hostenv.ParseTimestampMs(resp["expiresAt"])
	if exp == 0 {
		if sec, ok := hostenv.AnyFloat(resp["expiresIn"]); ok && sec > 0 {
			exp = time.Now().Add(time.Duration(sec) * time.Second).UnixMilli()
		}
	}
	return at, rt, exp, nil
}

func parseKiroQuota(raw map[string]any) *Quota {
	q := &Quota{PlanName: "Free", UpdatedAt: time.Now().UnixMilli()}
	if raw == nil {
		return q
	}
	root := raw
	if inner, ok := raw["kiro.resourceNotifications.usageState"].(map[string]any); ok {
		root = inner
	} else if inner, ok := raw["usageState"].(map[string]any); ok {
		root = inner
	}

	if pn := hostenv.ExtractNestedString(root,
		[]string{"subscriptionInfo", "subscriptionTitle"},
		[]string{"subscriptionInfo", "subscriptionName"},
		[]string{"planName"}, []string{"currentPlanName"}, []string{"plan", "name"},
	); pn != "" {
		q.PlanName = pn
	}
	q.PlanTier = hostenv.ExtractNestedString(root, []string{"subscriptionInfo", "type"}, []string{"planTier"}, []string{"tier"})

	var breakdown map[string]any
	if list, ok := root["usageBreakdownList"].([]any); ok && len(list) > 0 {
		breakdown, _ = list[0].(map[string]any)
	} else if list, ok := root["usageBreakdowns"].([]any); ok && len(list) > 0 {
		breakdown, _ = list[0].(map[string]any)
	}

	if breakdown != nil {
		total, hasTotal := hostenv.AnyFloat(breakdown["usageLimitWithPrecision"])
		if !hasTotal {
			total, hasTotal = hostenv.AnyFloat(breakdown["usageLimit"])
		}
		used, _ := hostenv.AnyFloat(breakdown["currentUsageWithPrecision"])
		if used == 0 {
			used, _ = hostenv.AnyFloat(breakdown["currentUsage"])
		}
		if hasTotal {
			q.CreditsTotal, q.CreditsUsed = total, used
			q.CreditsRemaining = math.Max(total-used, 0)
			q.HasCredits = true
			if total > 0 {
				q.RemainingPercent = int(math.Round(hostenv.ClampFloat(q.CreditsRemaining/total*100, 0, 100)))
			}
		}
		ft, _ := breakdown["freeTrialInfo"].(map[string]any)
		if ft == nil {
			ft, _ = breakdown["freeTrialUsage"].(map[string]any)
		}
		if ft != nil {
			bt, hasBT := hostenv.AnyFloat(ft["usageLimitWithPrecision"])
			if !hasBT {
				bt, hasBT = hostenv.AnyFloat(ft["usageLimit"])
			}
			bu, _ := hostenv.AnyFloat(ft["currentUsageWithPrecision"])
			if bu == 0 {
				bu, _ = hostenv.AnyFloat(ft["currentUsage"])
			}
			if hasBT && bt > 0 {
				q.BonusTotal, q.BonusUsed = bt, bu
				q.BonusRemaining = math.Max(bt-bu, 0)
				q.HasBonus = true
			}
			if d, ok := hostenv.AnyFloat(ft["daysRemaining"]); ok {
				q.BonusExpireDays = int64(math.Round(d))
			} else if exp := hostenv.ParseTimestampMs(ft["freeTrialExpiry"]); exp > time.Now().UnixMilli() {
				q.BonusExpireDays = int64(math.Ceil(float64(exp-time.Now().UnixMilli()) / float64(24*time.Hour.Milliseconds())))
			}
		}
		if rs := hostenv.ParseTimestampMs(breakdown["nextDateReset"]); rs > 0 {
			q.UsageResetAt = rs
		} else if rs := hostenv.ParseTimestampMs(breakdown["resetDate"]); rs > 0 {
			q.UsageResetAt = rs
		}
	}
	if q.UsageResetAt == 0 {
		q.UsageResetAt = hostenv.ExtractNestedTimestampMs(root, []string{"nextDateReset"}, []string{"resetAt"}, []string{"resetTime"})
	}
	return q
}
