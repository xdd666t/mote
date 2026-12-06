package workbuddy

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
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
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

func (d *Driver) newWorkBuddyRequest(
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
	fullURL := strings.TrimRight(d.APIBase, "/") + path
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

func (d *Driver) startWorkBuddyOAuth(ctx context.Context, reauthAccountID string) (model.OAuthSessionView, error) {
	req, err := d.newWorkBuddyRequest(ctx, http.MethodPost, wbAPIPrefix+"/auth/state?platform="+wbPlatformParam, map[string]any{}, "", "", "", "", true)
	if err != nil {
		return model.OAuthSessionView{}, err
	}
	resp, err := d.deps.Host.HTTPClient().Do(req)
	if err != nil {
		return model.OAuthSessionView{}, fmt.Errorf("请求 WorkBuddy auth/state 失败: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return model.OAuthSessionView{}, fmt.Errorf("WorkBuddy auth/state 返回 HTTP %d", resp.StatusCode)
	}
	var doc map[string]any
	if err = json.Unmarshal(raw, &doc); err != nil {
		return model.OAuthSessionView{}, fmt.Errorf("解析 WorkBuddy auth/state 响应失败: %w", err)
	}
	data, _ := doc["data"].(map[string]any)
	state := providers.FirstString(data, "state")
	if state == "" {
		return model.OAuthSessionView{}, errors.New("WorkBuddy auth/state 响应缺少 state")
	}
	authURL := providers.FirstString(data, "authUrl", "auth_url", "url")
	if authURL == "" {
		authURL = strings.TrimRight(d.APIBase, "/") + "/login?state=" + url.QueryEscape(state)
	}
	authURL = decorateWorkBuddyAuthURL(authURL, model.RandomHex(16))

	loginID := "wb_oauth_" + model.RandomHex(6)
	view := model.OAuthSessionView{
		Platform:        model.PlatformWorkBuddy,
		Mode:            "browser",
		LoginID:         loginID,
		AuthURL:         authURL,
		CallbackHint:    "请在浏览器中完成腾讯 WorkBuddy 扫码或登录，Mote 将自动轮询并同步账号积分。",
		ReauthAccountID: strings.TrimSpace(reauthAccountID),
		Status:          "pending",
		ExpiresAt:       time.Now().Add(wbOAuthTimeout).UnixMilli(),
	}
	pollCtx := d.deps.Host.OAuthBegin(d.deps.Host.BackgroundContext(), view)
	d.deps.Host.BackgroundWG().Add(1)
	go func() {
		defer d.deps.Host.BackgroundWG().Done()
		d.pollWorkBuddyOAuthToken(pollCtx, loginID, state, strings.TrimSpace(reauthAccountID))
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

func (d *Driver) pollWorkBuddyOAuthToken(ctx context.Context, loginID, state, reauthID string) {
	deadline := time.Now().Add(wbOAuthTimeout)
	for {
		if time.Now().After(deadline) {
			d.deps.Host.OAuthFinish(loginID, "failed", "WorkBuddy 登录超时，请重新发起")
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wbOAuthPollEvery):
		}
		req, err := d.newWorkBuddyRequest(ctx, http.MethodGet, wbAPIPrefix+"/auth/token?state="+url.QueryEscape(state), nil, "", "", "", "", true)
		if err != nil {
			continue
		}
		resp, err := d.deps.Host.HTTPClient().Do(req)
		if err != nil {
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
		resp.Body.Close()

		var body map[string]any
		if json.Unmarshal(raw, &body) != nil {
			continue
		}
		code, hasCode := providers.JSONInt64Field(body, "code")
		if !hasCode || (code != 0 && code != 200) {
			continue
		}
		data, _ := body["data"].(map[string]any)
		accessToken := providers.FirstString(data, "accessToken", "access_token")
		if accessToken == "" {
			continue
		}
		domain := providers.FirstString(data, "domain")
		in := wbUpsertInput{
			AccessToken:    accessToken,
			RefreshToken:   providers.FirstString(data, "refreshToken", "refresh_token"),
			TokenType:      model.NonEmptyOr(providers.FirstString(data, "tokenType", "token_type"), "Bearer"),
			ExpiresAt:      parseWBTokenExpiryMs(data),
			Domain:         domain,
			AuthRaw:        data,
			ReauthTargetID: reauthID,
		}
		if prof, pErr := d.fetchWorkBuddyLoginAccount(ctx, accessToken, state, domain); pErr == nil {
			in.UID = prof.UID
			in.Nickname = prof.Nickname
			in.Email = prof.Email
			in.EnterpriseID = prof.EnterpriseID
			in.EnterpriseName = prof.EnterpriseName
			in.ProfileRaw = prof.ProfileRaw
		}
		acc, upErr := d.upsertWorkBuddyAccount(ctx, in)
		if upErr != nil {
			d.deps.Host.OAuthFinish(loginID, "failed", logging.RedactSecrets(upErr.Error()))
			return
		}
		_ = d.refreshWorkBuddyAccount(ctx, acc.ID)
		d.deps.Host.OAuthFinish(loginID, "completed", "")
		return
	}
}

func (d *Driver) fetchWorkBuddyLoginAccount(ctx context.Context, accessToken, state, domain string) (wbUpsertInput, error) {
	req, err := d.newWorkBuddyRequest(ctx, http.MethodGet, wbAPIPrefix+"/login/account?state="+url.QueryEscape(state), nil, accessToken, "", "", domain, false)
	if err != nil {
		return wbUpsertInput{}, err
	}
	req.Header.Set("X-No-User-Id", "true")
	req.Header.Set("X-No-Enterprise-Id", "true")
	req.Header.Set("X-No-Department-Info", "true")

	resp, err := d.deps.Host.HTTPClient().Do(req)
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

func (d *Driver) fetchWorkBuddyAccountsByToken(ctx context.Context, accessToken string) (wbUpsertInput, error) {
	req, err := d.newWorkBuddyRequest(ctx, http.MethodGet, wbAPIPrefix+"/accounts", nil, accessToken, "", "", "", false)
	if err != nil {
		return wbUpsertInput{}, err
	}
	resp, err := d.deps.Host.HTTPClient().Do(req)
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

func (d *Driver) fetchWorkBuddyProfileStrict(ctx context.Context, acc model.StoredWorkBuddyAccount, accessToken, domain string) (wbUpsertInput, error) {
	uid := strings.TrimSpace(acc.UID)
	if uid == "" {
		return wbUpsertInput{}, errors.New("缺少 UID，无法严格匹配资料")
	}
	entID := strings.TrimSpace(acc.EnterpriseID)
	req, err := d.newWorkBuddyRequest(ctx, http.MethodGet, wbAPIPrefix+"/accounts", nil, accessToken, "", "", domain, false)
	if err != nil {
		return wbUpsertInput{}, err
	}
	resp, err := d.deps.Host.HTTPClient().Do(req)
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
	if code, ok := providers.JSONInt64Field(doc, "code"); ok && code != 0 && code != 200 {
		return wbUpsertInput{}, fmt.Errorf("请求账号资料失败 (code=%d)", code)
	}
	data, _ := doc["data"].(map[string]any)
	arr, _ := data["accounts"].([]any)
	for _, it := range arr {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		if strings.TrimSpace(providers.FirstString(m, "uid", "id")) == uid &&
			strings.TrimSpace(providers.FirstString(m, "enterpriseId", "enterprise_id")) == entID {
			return parseWBProfileMap(m), nil
		}
	}
	return wbUpsertInput{}, errors.New("账号资料响应中未找到匹配的 UID 和企业身份")
}

func (d *Driver) refreshWorkBuddyToken(ctx context.Context, accessToken, refreshToken, domain string) (map[string]any, error) {
	effectiveDomain := strings.TrimSpace(domain)
	if effectiveDomain == "" {
		effectiveDomain = wbDefaultDomain
	}
	req, err := d.newWorkBuddyRequest(ctx, http.MethodPost, wbAPIPrefix+"/auth/token/refresh", map[string]any{}, accessToken, "", "", effectiveDomain, false)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Refresh-Token", refreshToken)
	req.Header.Set("X-Auth-Refresh-Source", "plugin")

	resp, err := d.deps.Host.HTTPClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("刷新 WorkBuddy Token 失败: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	var doc map[string]any
	if err = json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("解析 WorkBuddy Token 刷新响应失败: %w", err)
	}
	code, ok := providers.JSONInt64Field(doc, "code")
	if !ok || (code != 0 && code != 200) {
		msg := model.NonEmptyOr(providers.FirstString(doc, "message", "msg"), "unknown error")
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
	uid := providers.FirstString(data, "uid", "id")
	nick := providers.FirstString(data, "nickname", "label", "name")
	email := providers.FirstString(data, "email")
	if email == "" {
		email = model.NonEmptyOr(nick, uid)
	}
	return wbUpsertInput{
		Email:          email,
		UID:            uid,
		Nickname:       nick,
		EnterpriseID:   providers.FirstString(data, "enterpriseId", "enterprise_id"),
		EnterpriseName: providers.FirstString(data, "enterpriseName", "enterprise_name"),
		ProfileRaw:     data,
	}
}

func parseWBTokenExpiryMs(data map[string]any) int64 {
	if v, ok := providers.JSONInt64Field(data, "expiresAt", "expires_at"); ok && v > 0 {
		if v < 100_000_000_000 {
			return v * 1000
		}
		return v
	}
	if sec, ok := providers.JSONInt64Field(data, "expiresIn", "expires_in"); ok && sec > 0 {
		return time.Now().Add(time.Duration(sec) * time.Second).UnixMilli()
	}
	return 0
}

