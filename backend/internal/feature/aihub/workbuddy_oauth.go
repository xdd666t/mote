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

	"mote/backend/internal/core/logging"
)

const (
	wbAPIPrefix       = "/v2/plugin"
	wbPlatformParam   = "workbuddy"
	wbDefaultDomain   = "copilot.tencent.com"
	wbChromeUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	wbOAuthTimeout    = 10 * time.Minute
	wbOAuthPollEvery  = 1500 * time.Millisecond
)

type wbUpsertInput struct {
	Email          string
	UID            string
	Nickname       string
	EnterpriseID   string
	EnterpriseName string
	AccessToken    string
	RefreshToken   string
	TokenType      string
	ExpiresAt      int64
	Domain         string
	AuthRaw        map[string]any
	ProfileRaw     map[string]any
	ReauthTargetID string
}

func (r *Runtime) newWorkBuddyRequest(
	ctx context.Context,
	method, path string,
	bodyObj any,
	accessToken, uid, enterpriseID, domain string,
	noAuthHeaders bool,
) (*http.Request, error) {
	var bodyReader io.Reader
	if bodyObj != nil {
		raw, err := json.Marshal(bodyObj)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(raw)
	}
	fullURL := strings.TrimRight(r.workbuddyAPIBase, "/") + path
	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", wbChromeUserAgent)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	if bodyObj != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if noAuthHeaders {
		req.Header.Set("X-No-Authorization", "true")
		req.Header.Set("X-No-User-Id", "true")
		req.Header.Set("X-No-Enterprise-Id", "true")
		req.Header.Set("X-No-Department-Info", "true")
	}
	if strings.TrimSpace(accessToken) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(accessToken))
	}
	if strings.TrimSpace(uid) != "" {
		req.Header.Set("X-User-Id", strings.TrimSpace(uid))
	}
	if strings.TrimSpace(enterpriseID) != "" {
		eid := strings.TrimSpace(enterpriseID)
		req.Header.Set("X-Enterprise-Id", eid)
		req.Header.Set("X-Tenant-Id", eid)
	}
	if strings.TrimSpace(domain) != "" {
		req.Header.Set("X-Domain", strings.TrimSpace(domain))
	}
	return req, nil
}

func (r *Runtime) startWorkBuddyOAuth(ctx context.Context, reauthAccountID string) (OAuthSessionView, error) {
	req, err := r.newWorkBuddyRequest(ctx, http.MethodPost, wbAPIPrefix+"/auth/state?platform="+wbPlatformParam, map[string]any{}, "", "", "", "", true)
	if err != nil {
		return OAuthSessionView{}, err
	}
	resp, err := r.httpClient.Do(req)
	if err != nil {
		return OAuthSessionView{}, fmt.Errorf("请求 WorkBuddy auth/state 失败: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return OAuthSessionView{}, fmt.Errorf("WorkBuddy auth/state 返回 HTTP %d", resp.StatusCode)
	}
	var doc map[string]any
	if err = json.Unmarshal(raw, &doc); err != nil {
		return OAuthSessionView{}, fmt.Errorf("解析 WorkBuddy auth/state 响应失败: %w", err)
	}
	data, _ := doc["data"].(map[string]any)
	state := firstString(data, "state")
	if state == "" {
		return OAuthSessionView{}, errors.New("WorkBuddy auth/state 响应缺少 state")
	}
	authURL := firstString(data, "authUrl", "auth_url", "url")
	if authURL == "" {
		authURL = strings.TrimRight(r.workbuddyAPIBase, "/") + "/login?state=" + url.QueryEscape(state)
	}
	authURL = decorateWorkBuddyAuthURL(authURL, randomHex(16))

	loginID := "wb_oauth_" + randomHex(6)
	view := OAuthSessionView{
		Platform:        PlatformWorkBuddy,
		Mode:            "browser",
		LoginID:         loginID,
		AuthURL:         authURL,
		CallbackHint:    "请在浏览器中完成腾讯 WorkBuddy 扫码或登录，Mote 将自动轮询并同步账号积分。",
		ReauthAccountID: strings.TrimSpace(reauthAccountID),
		Status:          "pending",
		ExpiresAt:       time.Now().Add(wbOAuthTimeout).UnixMilli(),
	}
	pollCtx := r.beginOAuthSession(view)
	r.bgWG.Add(1)
	go func() {
		defer r.bgWG.Done()
		r.pollWorkBuddyOAuthToken(pollCtx, loginID, state, strings.TrimSpace(reauthAccountID))
	}()
	return view, nil
}

func decorateWorkBuddyAuthURL(rawURL, sessionID string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	// 对齐 cockpit-tools：旧版 copilot.tencent.com/login 会跳转到 CodeBuddy 入口，规范化为 www.workbuddy.cn/login。
	if strings.EqualFold(u.Scheme, "https") && strings.EqualFold(u.Hostname(), "copilot.tencent.com") && u.Port() == "" && (u.Path == "/login" || u.Path == "/login/") {
		u.Host = "www.workbuddy.cn"
	}
	q := u.Query()
	q.Set("loginSessionId", sessionID)
	u.RawQuery = q.Encode()
	return u.String()
}

func (r *Runtime) pollWorkBuddyOAuthToken(ctx context.Context, loginID, state, reauthID string) {
	deadline := time.Now().Add(wbOAuthTimeout)
	for {
		if time.Now().After(deadline) {
			r.finishOAuthSession(loginID, "failed", "WorkBuddy 登录超时，请重新发起")
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wbOAuthPollEvery):
		}
		req, err := r.newWorkBuddyRequest(ctx, http.MethodGet, wbAPIPrefix+"/auth/token?state="+url.QueryEscape(state), nil, "", "", "", "", true)
		if err != nil {
			continue
		}
		resp, err := r.httpClient.Do(req)
		if err != nil {
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
		resp.Body.Close()

		var body map[string]any
		if json.Unmarshal(raw, &body) != nil {
			continue
		}
		code, hasCode := jsonInt64Field(body, "code")
		if !hasCode || (code != 0 && code != 200) {
			continue
		}
		data, _ := body["data"].(map[string]any)
		accessToken := firstString(data, "accessToken", "access_token")
		if accessToken == "" {
			continue
		}
		domain := firstString(data, "domain")
		in := wbUpsertInput{
			AccessToken:    accessToken,
			RefreshToken:   firstString(data, "refreshToken", "refresh_token"),
			TokenType:      nonEmptyOr(firstString(data, "tokenType", "token_type"), "Bearer"),
			ExpiresAt:      parseWBTokenExpiryMs(data),
			Domain:         domain,
			AuthRaw:        data,
			ReauthTargetID: reauthID,
		}
		if prof, pErr := r.fetchWorkBuddyLoginAccount(ctx, accessToken, state, domain); pErr == nil {
			in.UID = prof.UID
			in.Nickname = prof.Nickname
			in.Email = prof.Email
			in.EnterpriseID = prof.EnterpriseID
			in.EnterpriseName = prof.EnterpriseName
			in.ProfileRaw = prof.ProfileRaw
		}
		acc, upErr := r.upsertWorkBuddyAccount(ctx, in)
		if upErr != nil {
			r.finishOAuthSession(loginID, "failed", logging.RedactSecrets(upErr.Error()))
			return
		}
		_ = r.refreshWorkBuddyAccount(ctx, acc.ID)
		r.finishOAuthSession(loginID, "completed", "")
		return
	}
}

func (r *Runtime) fetchWorkBuddyLoginAccount(ctx context.Context, accessToken, state, domain string) (wbUpsertInput, error) {
	req, err := r.newWorkBuddyRequest(ctx, http.MethodGet, wbAPIPrefix+"/login/account?state="+url.QueryEscape(state), nil, accessToken, "", "", domain, false)
	if err != nil {
		return wbUpsertInput{}, err
	}
	req.Header.Set("X-No-User-Id", "true")
	req.Header.Set("X-No-Enterprise-Id", "true")
	req.Header.Set("X-No-Department-Info", "true")

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return wbUpsertInput{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	var doc map[string]any
	if err = json.Unmarshal(raw, &doc); err != nil {
		return wbUpsertInput{}, err
	}
	data, _ := doc["data"].(map[string]any)
	return parseWBProfileMap(data), nil
}

func (r *Runtime) fetchWorkBuddyAccountsByToken(ctx context.Context, accessToken string) (wbUpsertInput, error) {
	req, err := r.newWorkBuddyRequest(ctx, http.MethodGet, wbAPIPrefix+"/accounts", nil, accessToken, "", "", "", false)
	if err != nil {
		return wbUpsertInput{}, err
	}
	resp, err := r.httpClient.Do(req)
	if err != nil {
		return wbUpsertInput{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return wbUpsertInput{}, fmt.Errorf("查询 WorkBuddy 账号列表失败 (HTTP %d)", resp.StatusCode)
	}
	var doc map[string]any
	if err = json.Unmarshal(raw, &doc); err != nil {
		return wbUpsertInput{}, err
	}
	data, _ := doc["data"].(map[string]any)
	arr, _ := data["accounts"].([]any)
	var picked map[string]any
	for _, it := range arr {
		if m, ok := it.(map[string]any); ok {
			if picked == nil {
				picked = m
			}
			if last, _ := m["lastLogin"].(bool); last {
				picked = m
				break
			}
		}
	}
	if picked == nil {
		return wbUpsertInput{}, errors.New("未在 /accounts 中返回有效 WorkBuddy 账号")
	}
	return parseWBProfileMap(picked), nil
}

func (r *Runtime) fetchWorkBuddyProfileStrict(ctx context.Context, acc storedWorkBuddyAccount, accessToken, domain string) (wbUpsertInput, error) {
	uid := strings.TrimSpace(acc.UID)
	if uid == "" {
		return wbUpsertInput{}, errors.New("缺少 UID，无法严格匹配资料")
	}
	entID := strings.TrimSpace(acc.EnterpriseID)
	req, err := r.newWorkBuddyRequest(ctx, http.MethodGet, wbAPIPrefix+"/accounts", nil, accessToken, "", "", domain, false)
	if err != nil {
		return wbUpsertInput{}, err
	}
	resp, err := r.httpClient.Do(req)
	if err != nil {
		return wbUpsertInput{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return wbUpsertInput{}, fmt.Errorf("请求账号资料失败 (HTTP %d)", resp.StatusCode)
	}
	var doc map[string]any
	if err = json.Unmarshal(raw, &doc); err != nil {
		return wbUpsertInput{}, err
	}
	if code, ok := jsonInt64Field(doc, "code"); ok && code != 0 && code != 200 {
		return wbUpsertInput{}, fmt.Errorf("请求账号资料失败 (code=%d)", code)
	}
	data, _ := doc["data"].(map[string]any)
	arr, _ := data["accounts"].([]any)
	for _, it := range arr {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		if strings.TrimSpace(firstString(m, "uid", "id")) == uid &&
			strings.TrimSpace(firstString(m, "enterpriseId", "enterprise_id")) == entID {
			return parseWBProfileMap(m), nil
		}
	}
	return wbUpsertInput{}, errors.New("账号资料响应中未找到匹配的 UID 和企业身份")
}

func (r *Runtime) refreshWorkBuddyToken(ctx context.Context, accessToken, refreshToken, domain string) (map[string]any, error) {
	effectiveDomain := strings.TrimSpace(domain)
	if effectiveDomain == "" {
		effectiveDomain = wbDefaultDomain
	}
	req, err := r.newWorkBuddyRequest(ctx, http.MethodPost, wbAPIPrefix+"/auth/token/refresh", map[string]any{}, accessToken, "", "", effectiveDomain, false)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Refresh-Token", refreshToken)
	req.Header.Set("X-Auth-Refresh-Source", "plugin")

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("刷新 WorkBuddy Token 失败: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	var doc map[string]any
	if err = json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("解析 WorkBuddy Token 刷新响应失败: %w", err)
	}
	code, ok := jsonInt64Field(doc, "code")
	if !ok || (code != 0 && code != 200) {
		msg := nonEmptyOr(firstString(doc, "message", "msg"), "unknown error")
		return nil, fmt.Errorf("刷新 WorkBuddy Token 失败 (code=%d): %s", code, msg)
	}
	data, _ := doc["data"].(map[string]any)
	if data == nil {
		return nil, errors.New("刷新 WorkBuddy Token 响应缺少 data")
	}
	return data, nil
}

func parseWBProfileMap(data map[string]any) wbUpsertInput {
	if data == nil {
		return wbUpsertInput{}
	}
	uid := firstString(data, "uid", "id")
	nick := firstString(data, "nickname", "label", "name")
	email := firstString(data, "email")
	if email == "" {
		email = nonEmptyOr(nick, uid)
	}
	return wbUpsertInput{
		Email:          email,
		UID:            uid,
		Nickname:       nick,
		EnterpriseID:   firstString(data, "enterpriseId", "enterprise_id"),
		EnterpriseName: firstString(data, "enterpriseName", "enterprise_name"),
		ProfileRaw:     data,
	}
}

func parseWBTokenExpiryMs(data map[string]any) int64 {
	if v, ok := jsonInt64Field(data, "expiresAt", "expires_at"); ok && v > 0 {
		if v < 100_000_000_000 {
			return v * 1000
		}
		return v
	}
	if sec, ok := jsonInt64Field(data, "expiresIn", "expires_in"); ok && sec > 0 {
		return time.Now().Add(time.Duration(sec) * time.Second).UnixMilli()
	}
	return 0
}

func jsonInt64Field(m map[string]any, keys ...string) (int64, bool) {
	if m == nil {
		return 0, false
	}
	for _, k := range keys {
		raw, exists := m[k]
		if !exists || raw == nil {
			continue
		}
		switch v := raw.(type) {
		case float64:
			return int64(v), true
		case int64:
			return v, true
		case int:
			return int64(v), true
		case string:
			var n int64
			if _, err := fmt.Sscanf(strings.TrimSpace(v), "%d", &n); err == nil {
				return n, true
			}
		}
	}
	return 0, false
}
