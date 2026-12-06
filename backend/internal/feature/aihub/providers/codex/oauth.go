package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"time"

	"mote/backend/internal/core/logging"
	"mote/backend/internal/feature/aihub/hostenv"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/oauth"
	"mote/backend/internal/feature/aihub/providers"
)

const (
	envCodexOAuthClientID   = "MOTE_CODEX_OAUTH_CLIENT_ID"
	codexOAuthScopes        = "openid profile email offline_access api.connectors.read api.connectors.invoke"
	codexOAuthOriginator    = "Codex Desktop"
	codexDefaultClientVer   = "26.1.0"
	codexWebReferer         = "https://chatgpt.com/"
	codexWebUserAgent       = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/147.0.0.0 Safari/537.36"
	codexOAuthCallbackPort         = 1455
	codexOAuthFallbackCallbackPort = 1457
	codexTokenSkewSeconds          = 300
	codexDeviceVerifyURL    = "https://auth.openai.com/codex/device"
	codexDeviceRedirectURI  = "https://auth.openai.com/deviceauth/callback"
)

func (d *Driver) codexOfficialClientVersion() string {
	if !d.deps.Env.IsolatedHost {
		d.deps.Repo.RLock()
		custom := d.deps.Repo.StateLocked().Settings.CustomClientPaths
		d.deps.Repo.RUnlock()
		if inst := d.ResolveInstall(custom); strings.TrimSpace(inst.Version) != "" {
			return strings.TrimSpace(inst.Version)
		}
	}
	return codexDefaultClientVer
}

func (d *Driver) codexDesktopUserAgent() string {
	osLabel := runtime.GOOS
	switch runtime.GOOS {
	case "windows":
		osLabel = "Windows 11"
	case "darwin":
		osLabel = "Mac OS"
	case "linux":
		osLabel = "Linux"
	}
	archLabel := runtime.GOARCH
	if archLabel == "amd64" {
		archLabel = "x86_64"
	}
	return fmt.Sprintf("%s/%s (%s; %s)", codexOAuthOriginator, d.codexOfficialClientVersion(), osLabel, archLabel)
}

func (d *Driver) applyCodexAuthIdentityHeaders(req *http.Request) {
	req.Header.Set("User-Agent", d.codexDesktopUserAgent())
	req.Header.Set("originator", codexOAuthOriginator)
}

func (d *Driver) resolveCodexOAuthClientID(hintIDToken ...string) (string, error) {
	cid := strings.TrimSpace(d.OAuthClientID)
	if cid != "" {
		return cid, nil
	}
	if !d.deps.Env.IsolatedHost {
		cid = strings.TrimSpace(os.Getenv(envCodexOAuthClientID))
		if cid != "" {
			return cid, nil
		}
	}
	if ext, ok := oauth.ReadExternalOAuthClientsFile(d.deps.Env.Paths.DataDir); ok {
		if c := strings.TrimSpace(ext.Codex.ClientID); c != "" {
			return c, nil
		}
	}
	var hint string
	if len(hintIDToken) > 0 {
		hint = hintIDToken[0]
	}
	if cid = d.discoverCodexClientIDFromLocalSources(hint); cid != "" {
		return cid, nil
	}
	return "", fmt.Errorf("未自动发现 Codex OAuth Client ID，请先在本机登录 Codex，或配置 %s / 环境变量 %s", oauth.OAuthClientsFileName, envCodexOAuthClientID)
}

type codexTokenBundle struct {
	IDToken      string
	AccessToken  string
	RefreshToken string
}

type codexPendingOAuth struct {
	LoginID         string
	State           string
	CodeVerifier    string
	RedirectURI     string
	ReauthAccountID string
	ExpiresAt       int64
}


func (d *Driver) startCodexBrowserOAuth(reauthAccountID string) (model.OAuthSessionView, error) {
	clientID, err := d.resolveCodexOAuthClientID()
	if err != nil {
		return model.OAuthSessionView{}, err
	}
	loginID := "codex_oauth_" + model.RandomHex(6)
	state := oauth.RandomBase64URL(24)
	verifier := oauth.RandomBase64URL(32)
	challenge := oauth.PKCEChallenge(verifier)
	callbackPort := codexOAuthCallbackPort
	listener, bindErr := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", callbackPort))
	if bindErr != nil {
		if alt, altErr := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", codexOAuthFallbackCallbackPort)); altErr == nil {
			listener = alt
			bindErr = nil
			callbackPort = codexOAuthFallbackCallbackPort
		}
	}
	redirectURI := fmt.Sprintf("http://localhost:%d/auth/callback", callbackPort)

	q := url.Values{}
	q.Set("response_type", "code")
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("scope", codexOAuthScopes)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	q.Set("state", state)
	q.Set("id_token_add_organizations", "true")
	q.Set("codex_cli_simplified_flow", "true")
	q.Set("originator", codexOAuthOriginator)
	authURL := strings.TrimRight(d.AuthBaseURL, "/") + "/oauth/authorize?" + q.Encode()

	expiresAt := time.Now().Add(5 * time.Minute).UnixMilli()
	hint := "完成浏览器授权后会自动回到 Mote；若未自动跳转，可复制浏览器地址栏回调链接粘贴至下方。"
	if bindErr != nil {
		hint = fmt.Sprintf("本地端口 %d/%d 均被占用，完成登录后请直接复制浏览器地址栏的 http://localhost:%d/auth/callback?... 链接粘贴至下方，或改用设备码登录。", codexOAuthCallbackPort, codexOAuthFallbackCallbackPort, callbackPort)
	}

	view := model.OAuthSessionView{
		Platform:        model.PlatformCodex,
		Mode:            "browser",
		LoginID:         loginID,
		AuthURL:         authURL,
		CallbackHint:    hint,
		ReauthAccountID: strings.TrimSpace(reauthAccountID),
		Status:          "pending",
		ExpiresAt:       expiresAt,
	}
	ctx := d.deps.Host.OAuthBegin(d.deps.Host.BackgroundContext(), view)
	d.oauthMu.Lock()
	d.pending = &codexPendingOAuth{
		LoginID:         loginID,
		State:           state,
		CodeVerifier:    verifier,
		RedirectURI:     redirectURI,
		ReauthAccountID: strings.TrimSpace(reauthAccountID),
		ExpiresAt:       expiresAt,
	}
	d.oauthMu.Unlock()

	if listener != nil {
		oauth.SpawnLoopbackListener(d.deps.Host.BackgroundWG(), ctx, listener, "/auth/callback", func(reqURL *url.URL) (string, error) {
			return d.handleCodexCallbackQuery(ctx, loginID, reqURL.Query())
		})
	}
	return view, nil
}

func (d *Driver) handleCodexCallbackQuery(ctx context.Context, loginID string, q url.Values) (string, error) {
	if errParam := strings.TrimSpace(q.Get("error")); errParam != "" {
		desc := strings.TrimSpace(q.Get("error_description"))
		msg := fmt.Sprintf("授权被拒绝: %s %s", errParam, desc)
		d.deps.Host.OAuthFinish(loginID, "failed", strings.TrimSpace(msg))
		return "", errors.New(strings.TrimSpace(msg))
	}
	code := strings.TrimSpace(q.Get("code"))
	gotState := strings.TrimSpace(q.Get("state"))
	if code == "" || gotState == "" {
		return "", errors.New("回调缺少 code 或 state 参数")
	}

	d.oauthMu.Lock()
	pending := d.pending
	d.oauthMu.Unlock()
	if pending == nil || pending.LoginID != loginID {
		return "", errors.New("OAuth 会话已失效，请重新发起")
	}
	if gotState != pending.State {
		return "", errors.New("回调 state 校验失败")
	}

	tokens, err := d.exchangeCodexCode(ctx, code, pending.CodeVerifier, pending.RedirectURI)
	if err != nil {
		d.deps.Host.OAuthFinish(loginID, "failed", logging.RedactSecrets(err.Error()))
		return "", err
	}
	acc, err := d.upsertCodexFromOAuthTokens(ctx, tokens, "", pending.ReauthAccountID)
	if err != nil {
		d.deps.Host.OAuthFinish(loginID, "failed", logging.RedactSecrets(err.Error()))
		return "", err
	}
	_ = d.refreshCodexAccount(ctx, acc.ID)
	d.deps.Host.OAuthFinish(loginID, "completed", "")
	return acc.Email, nil
}

func (d *Driver) submitCodexCallbackURL(ctx context.Context, loginID, rawURL string) error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return fmt.Errorf("回调链接格式无效: %w", err)
	}
	if parsed.Path != "/auth/callback" {
		return errors.New("回调链接路径必须为 /auth/callback")
	}
	_, err = d.handleCodexCallbackQuery(ctx, loginID, parsed.Query())
	return err
}

func (d *Driver) startCodexDeviceOAuth(ctx context.Context, reauthAccountID string) (model.OAuthSessionView, error) {
	clientID, err := d.resolveCodexOAuthClientID()
	if err != nil {
		return model.OAuthSessionView{}, err
	}
	reqBody, _ := json.Marshal(map[string]string{"client_id": clientID})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(d.AuthBaseURL, "/")+"/api/accounts/deviceauth/usercode", bytes.NewReader(reqBody))
	if err != nil {
		return model.OAuthSessionView{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	d.applyCodexAuthIdentityHeaders(req)
	resp, err := d.deps.Host.HTTPClient().Do(req)
	if err != nil {
		return model.OAuthSessionView{}, fmt.Errorf("请求 Codex 设备授权码失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return model.OAuthSessionView{}, fmt.Errorf("Codex 设备授权码请求失败 (HTTP %d)", resp.StatusCode)
	}
	var payload struct {
		DeviceAuthID string `json:"device_auth_id"`
		UserCode     string `json:"user_code"`
		UsercodeAlt  string `json:"usercode"`
		Interval     any    `json:"interval"`
	}
	if err = json.Unmarshal(body, &payload); err != nil {
		return model.OAuthSessionView{}, fmt.Errorf("解析设备授权响应失败: %w", err)
	}
	userCode := strings.TrimSpace(payload.UserCode)
	if userCode == "" {
		userCode = strings.TrimSpace(payload.UsercodeAlt)
	}
	deviceID := strings.TrimSpace(payload.DeviceAuthID)
	if deviceID == "" || userCode == "" {
		return model.OAuthSessionView{}, errors.New("设备授权响应缺少 device_auth_id 或 user_code")
	}
	pollSec := oauth.ParseIntervalSeconds(payload.Interval, 5)
	loginID := "codex_dev_" + model.RandomHex(6)
	view := model.OAuthSessionView{
		Platform:        model.PlatformCodex,
		Mode:            "device",
		LoginID:         loginID,
		AuthURL:         codexDeviceVerifyURL,
		UserCode:        userCode,
		CallbackHint:    "请在浏览器打开验证链接并输入上方设备码，完成后 Mote 将自动同步账号。",
		ReauthAccountID: strings.TrimSpace(reauthAccountID),
		Status:          "pending",
		ExpiresAt:       time.Now().Add(15 * time.Minute).UnixMilli(),
	}
	pollCtx := d.deps.Host.OAuthBegin(d.deps.Host.BackgroundContext(), view)
	d.deps.Host.BackgroundWG().Add(1)
	go func() {
		defer d.deps.Host.BackgroundWG().Done()
		d.pollCodexDeviceToken(pollCtx, loginID, deviceID, userCode, time.Duration(pollSec)*time.Second, strings.TrimSpace(reauthAccountID))
	}()
	return view, nil
}

func (d *Driver) pollCodexDeviceToken(ctx context.Context, loginID, deviceID, userCode string, interval time.Duration, reauthID string) {
	deadline := time.Now().Add(15 * time.Minute)
	tokenURL := strings.TrimRight(d.AuthBaseURL, "/") + "/api/accounts/deviceauth/token"
	for {
		if time.Now().After(deadline) {
			d.deps.Host.OAuthFinish(loginID, "failed", "设备码授权超时，请重新发起")
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
		reqBody, _ := json.Marshal(map[string]string{
			"device_auth_id": deviceID,
			"user_code":      userCode,
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, bytes.NewReader(reqBody))
		if err != nil {
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		d.applyCodexAuthIdentityHeaders(req)
		resp, err := d.deps.Host.HTTPClient().Do(req)
		if err != nil {
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		resp.Body.Close()

		if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusBadRequest {
			if hostenv.IsExplicitCodexDeviceLimitMessage(body) {
				d.deps.Host.OAuthFinish(loginID, "failed", codexDeviceRestrictedMsg)
				return
			}
			continue // 尚未在浏览器确认
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			d.deps.Host.OAuthFinish(loginID, "failed", fmt.Sprintf("设备码轮询返回 HTTP %d", resp.StatusCode))
			return
		}
		var devResp struct {
			AuthorizationCode string `json:"authorization_code"`
			CodeVerifier      string `json:"code_verifier"`
		}
		if json.Unmarshal(body, &devResp) != nil || strings.TrimSpace(devResp.AuthorizationCode) == "" {
			continue
		}
		tokens, exErr := d.exchangeCodexCode(ctx, strings.TrimSpace(devResp.AuthorizationCode), strings.TrimSpace(devResp.CodeVerifier), codexDeviceRedirectURI)
		if exErr != nil {
			d.deps.Host.OAuthFinish(loginID, "failed", logging.RedactSecrets(exErr.Error()))
			return
		}
		acc, upErr := d.upsertCodexFromOAuthTokens(ctx, tokens, "", reauthID)
		if upErr != nil {
			d.deps.Host.OAuthFinish(loginID, "failed", logging.RedactSecrets(upErr.Error()))
			return
		}
		_ = d.refreshCodexAccount(ctx, acc.ID)
		d.deps.Host.OAuthFinish(loginID, "completed", "")
		return
	}
}

func (d *Driver) exchangeCodexCode(ctx context.Context, code, verifier, redirectURI string) (codexTokenBundle, error) {
	clientID, err := d.resolveCodexOAuthClientID()
	if err != nil {
		return codexTokenBundle{}, err
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("client_id", clientID)
	form.Set("code_verifier", verifier)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(d.AuthBaseURL, "/")+"/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return codexTokenBundle{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	d.applyCodexAuthIdentityHeaders(req)
	resp, err := d.deps.Host.HTTPClient().Do(req)
	if err != nil {
		return codexTokenBundle{}, fmt.Errorf("Codex Token 交换网络失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return codexTokenBundle{}, fmt.Errorf("Codex Token 交换失败 (HTTP %d)", resp.StatusCode)
	}
	var tok struct {
		IDToken      string `json:"id_token"`
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err = json.Unmarshal(body, &tok); err != nil {
		return codexTokenBundle{}, fmt.Errorf("解析 Codex Token 失败: %w", err)
	}
	if strings.TrimSpace(tok.AccessToken) == "" {
		return codexTokenBundle{}, errors.New("Codex 响应缺少 access_token")
	}
	return codexTokenBundle{
		IDToken:      strings.TrimSpace(tok.IDToken),
		AccessToken:  strings.TrimSpace(tok.AccessToken),
		RefreshToken: strings.TrimSpace(tok.RefreshToken),
	}, nil
}

func (d *Driver) refreshCodexToken(ctx context.Context, refreshToken, currentIDToken string) (codexTokenBundle, string, error) {
	clientID, err := d.resolveCodexOAuthClientID(currentIDToken)
	if err != nil {
		return codexTokenBundle{}, "missing_oauth_config", err
	}
	payload, _ := json.Marshal(map[string]string{
		"client_id":     clientID,
		"grant_type":    "refresh_token",
		"refresh_token": refreshToken,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(d.AuthBaseURL, "/")+"/oauth/token", bytes.NewReader(payload))
	if err != nil {
		return codexTokenBundle{}, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	d.applyCodexAuthIdentityHeaders(req)

	resp, err := d.deps.Host.HTTPClient().Do(req)
	if err != nil {
		return codexTokenBundle{}, "", fmt.Errorf("Codex Token 刷新请求失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errCode := oauth.ExtractJSONErrorCode(body)
		return codexTokenBundle{}, errCode, fmt.Errorf("Codex Token 刷新失败 (HTTP %d, code=%s)", resp.StatusCode, errCode)
	}
	var tok struct {
		IDToken      string `json:"id_token"`
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err = json.Unmarshal(body, &tok); err != nil {
		return codexTokenBundle{}, "", fmt.Errorf("解析刷新后的 Token 失败: %w", err)
	}
	if strings.TrimSpace(tok.AccessToken) == "" {
		return codexTokenBundle{}, "", errors.New("刷新响应缺少 access_token")
	}
	idTok := strings.TrimSpace(tok.IDToken)
	if idTok == "" {
		idTok = strings.TrimSpace(currentIDToken)
	}
	refTok := strings.TrimSpace(tok.RefreshToken)
	if refTok == "" {
		refTok = refreshToken
	}
	return codexTokenBundle{
		IDToken:      idTok,
		AccessToken:  strings.TrimSpace(tok.AccessToken),
		RefreshToken: refTok,
	}, "", nil
}

func isCodexJWTExpired(jwt string) bool {
	payload := providers.DecodeJWTPayload(jwt)
	if payload == nil {
		return false // 非 JWT 不透明 token 交由服务端返回 401 判断
	}
	exp, ok := payload["exp"].(float64)
	if !ok || exp <= 0 {
		return false
	}
	return int64(exp) <= time.Now().Unix()+codexTokenSkewSeconds
}

func extractCodexIdentity(idToken, accessToken string) model.CodexIdentity {
	var out model.CodexIdentity
	applyClaims := func(claims map[string]any) {
		if claims == nil {
			return
		}
		if out.Email == "" {
			if e, _ := claims["email"].(string); strings.TrimSpace(e) != "" {
				out.Email = strings.TrimSpace(e)
			} else if prof, ok := claims["https://api.openai.com/profile"].(map[string]any); ok {
				if e, _ := prof["email"].(string); strings.TrimSpace(e) != "" {
					out.Email = strings.TrimSpace(e)
				}
			}
		}
		if auth, ok := claims["https://api.openai.com/auth"].(map[string]any); ok {
			if out.AccountID == "" {
				out.AccountID = providers.FirstString(auth, "chatgpt_account_id", "account_id")
			}
			if out.UserID == "" {
				out.UserID = providers.FirstString(auth, "chatgpt_user_id", "user_id")
			}
			if out.PlanType == "" {
				out.PlanType = providers.FirstString(auth, "chatgpt_plan_type")
			}
			if out.OrganizationID == "" {
				out.OrganizationID = extractCodexOrgID(auth)
			}
		}
		if out.UserID == "" {
			if sub, _ := claims["sub"].(string); strings.TrimSpace(sub) != "" {
				out.UserID = strings.TrimSpace(sub)
			}
		}
	}
	// access_token 的 workspace/org 声明最权威，id_token 补足 email/plan
	applyClaims(providers.DecodeJWTPayload(accessToken))
	applyClaims(providers.DecodeJWTPayload(idToken))
	return out
}

func extractCodexOrgID(auth map[string]any) string {
	if direct := providers.FirstString(auth, "organization_id", "chatgpt_organization_id", "chatgpt_org_id", "org_id", "poid", "POID"); direct != "" {
		return direct
	}
	orgs, _ := auth["organizations"].([]any)
	for _, raw := range orgs {
		if m, ok := raw.(map[string]any); ok {
			if isDef, _ := m["is_default"].(bool); isDef {
				if id, _ := m["id"].(string); strings.TrimSpace(id) != "" {
					return strings.TrimSpace(id)
				}
			}
		}
	}
	if len(orgs) > 0 {
		if m, ok := orgs[0].(map[string]any); ok {
			if id, _ := m["id"].(string); strings.TrimSpace(id) != "" {
				return strings.TrimSpace(id)
			}
		}
	}
	return ""
}
