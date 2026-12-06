package kiro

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
	"strings"
	"time"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/oauth"
	"mote/backend/internal/feature/aihub/providers"
)

const (
	kiroPortalSignInURL     = "https://app.kiro.dev/signin"
	kiroDefaultAuthBase     = "https://prod.us-east-1.auth.desktop.kiro.dev"
	kiroDefaultBuilderStart = "https://view.awsapps.com/start"
	kiroOAuthTimeout        = 10 * time.Minute
)

var kiroCallbackPortCandidates = []int{3128, 4649, 6588, 8008, 9091, 49153, 50153, 51153, 52153, 53153}

type kiroPendingOAuth struct {
	LoginID         string
	Flow            string // "social" | "idc"
	StateToken      string
	CodeVerifier    string
	CallbackURL     string
	Provider        string
	Region          string
	StartURL        string
	ClientID        string
	ClientSecret    string
	ClientIDHash    string
	DeviceCode      string
	IntervalSeconds int
	ReauthAccountID string
	ExpiresAt       int64
}

func (d *Driver) kiroAuthBase() string {
	if d.AuthBaseURL != "" {
		return strings.TrimRight(d.AuthBaseURL, "/")
	}
	return kiroDefaultAuthBase
}

func (d *Driver) kiroOIDCBase(region string) string {
	if d.OIDCBaseURL != "" {
		return strings.TrimRight(d.OIDCBaseURL, "/")
	}
	rg := normalizeKiroRegion(region)
	return fmt.Sprintf("https://oidc.%s.amazonaws.com", rg)
}

func normalizeKiroRegion(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || len(s) > 32 || !strings.Contains(s, "-") {
		return "us-east-1"
	}
	return s
}

func (d *Driver) startKiroOAuth(ctx context.Context, opts model.StartOAuthOptions) (model.OAuthSessionView, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" || mode == "social" || mode == "browser" {
		return d.startKiroSocialOAuth(opts.ReauthAccountID)
	}
	return d.startKiroIDCOAuth(ctx, opts)
}

func (d *Driver) startKiroSocialOAuth(reauthAccountID string) (model.OAuthSessionView, error) {
	var ln net.Listener
	var err error
	for _, port := range kiroCallbackPortCandidates {
		ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			break
		}
	}
	if ln == nil {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return model.OAuthSessionView{}, fmt.Errorf("监听 Kiro OAuth 本地回调端口失败: %w", err)
		}
	}
	port := ln.Addr().(*net.TCPAddr).Port
	callbackURL := fmt.Sprintf("http://localhost:%d", port)
	loginID := "kr_oauth_" + model.RandomHex(6)
	stateTok := oauth.RandomBase64URL(24)
	verifier := oauth.RandomBase64URL(32)
	challenge := oauth.PKCEChallenge(verifier)

	authURL := fmt.Sprintf("%s?state=%s&code_challenge=%s&code_challenge_method=S256&redirect_uri=%s&redirect_from=KiroIDE",
		kiroPortalSignInURL,
		url.QueryEscape(stateTok),
		url.QueryEscape(challenge),
		url.QueryEscape(callbackURL),
	)
	expiresAt := time.Now().Add(kiroOAuthTimeout).UnixMilli()
	pending := &kiroPendingOAuth{
		LoginID:         loginID,
		Flow:            "social",
		StateToken:      stateTok,
		CodeVerifier:    verifier,
		CallbackURL:     callbackURL,
		ReauthAccountID: strings.TrimSpace(reauthAccountID),
		ExpiresAt:       expiresAt,
	}
	view := model.OAuthSessionView{
		LoginID:      loginID,
		Platform:     model.PlatformKiro,
		Mode:         "social",
		Status:       "pending",
		AuthURL:      authURL,
		CallbackHint: callbackURL,
		ExpiresAt:    expiresAt,
	}
	oauthCtx := d.deps.Host.OAuthBegin(d.deps.Host.BackgroundContext(), view)
	d.oauthMu.Lock()
	d.pending = pending
	d.oauthMu.Unlock()

	oauth.SpawnLoopbackListener(d.deps.Host.BackgroundWG(), oauthCtx, ln, "/", func(reqURL *url.URL) (string, error) {
		return d.completeKiroSocialCallback(oauthCtx, pending, reqURL)
	})
	return view, nil
}

func (d *Driver) submitKiroCallbackURL(ctx context.Context, loginID, rawCallback string) error {
	d.oauthMu.Lock()
	pending := d.pending
	d.oauthMu.Unlock()
	if pending == nil || pending.Flow != "social" || (loginID != "" && pending.LoginID != loginID) {
		return errors.New("当前没有进行中的 Kiro 社交授权会话")
	}
	u, err := url.Parse(strings.TrimSpace(rawCallback))
	if err != nil {
		return fmt.Errorf("回调链接无效: %w", err)
	}
	_, err = d.completeKiroSocialCallback(ctx, pending, u)
	return err
}

func (d *Driver) completeKiroSocialCallback(ctx context.Context, pending *kiroPendingOAuth, reqURL *url.URL) (string, error) {
	q := reqURL.Query()
	if errMsg := strings.TrimSpace(q.Get("error_description")); errMsg != "" {
		d.deps.Host.OAuthFinish(pending.LoginID, "failed", errMsg)
		return "", errors.New(errMsg)
	}
	code := strings.TrimSpace(q.Get("code"))
	if code == "" {
		err := errors.New("Kiro 回调缺少 code 参数")
		d.deps.Host.OAuthFinish(pending.LoginID, "failed", err.Error())
		return "", err
	}
	if st := strings.TrimSpace(q.Get("state")); st != "" && st != pending.StateToken {
		err := errors.New("Kiro 回调 state 校验不匹配")
		d.deps.Host.OAuthFinish(pending.LoginID, "failed", err.Error())
		return "", err
	}
	loginOption := strings.ToLower(strings.TrimSpace(q.Get("login_option")))
	provider := "Social"
	switch loginOption {
	case "google":
		provider = "Google"
	case "github":
		provider = "Github"
	}

	body, _ := json.Marshal(map[string]any{
		"code":          code,
		"code_verifier": pending.CodeVerifier,
		"redirect_uri":  pending.CallbackURL,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.kiroAuthBase()+"/oauth/token", bytes.NewReader(body))
	if err != nil {
		d.deps.Host.OAuthFinish(pending.LoginID, "failed", err.Error())
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := d.deps.Host.HTTPClient().Do(req)
	if err != nil {
		d.deps.Host.OAuthFinish(pending.LoginID, "failed", err.Error())
		return "", err
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		err := fmt.Errorf("Kiro 交换 Token 失败 (HTTP %d)", resp.StatusCode)
		d.deps.Host.OAuthFinish(pending.LoginID, "failed", err.Error())
		return "", err
	}
	var tokObj map[string]any
	if err := json.Unmarshal(raw, &tokObj); err != nil {
		d.deps.Host.OAuthFinish(pending.LoginID, "failed", err.Error())
		return "", err
	}
	accessTok := providers.FirstString(tokObj, "accessToken", "access_token")
	refreshTok := providers.FirstString(tokObj, "refreshToken", "refresh_token")
	if accessTok == "" {
		err := errors.New("Kiro Token 响应缺少 accessToken")
		d.deps.Host.OAuthFinish(pending.LoginID, "failed", err.Error())
		return "", err
	}
	expiresAt := providers.ParseTimestampMs(tokObj["expiresAt"])
	if expiresAt == 0 {
		if sec, ok := providers.AnyFloat(tokObj["expiresIn"]); ok && sec > 0 {
			expiresAt = time.Now().Add(time.Duration(sec) * time.Second).UnixMilli()
		}
	}
	tokObj["authMethod"] = "social"
	tokObj["provider"] = provider

	acc, err := d.upsertKiroAccount(ctx, model.KiroUpsertInput{
		Email:         "unknown@kiro.local",
		LoginProvider: provider,
		AuthMethod:    "social",
		IDCRegion:     "us-east-1",
		TokenType:     "Bearer",
		ExpiresAt:     expiresAt,
		AccessToken:   accessTok,
		RefreshToken:  refreshTok,
		AuthRaw:       tokObj,
	})
	if err != nil {
		d.deps.Host.OAuthFinish(pending.LoginID, "failed", err.Error())
		return "", err
	}
	d.deps.Repo.SetActiveAccount(ctx, model.PlatformKiro, acc.ID)
	_ = d.refreshKiroAccount(ctx, acc.ID)
	updated, _ := d.deps.Repo.FindKiroAccount(acc.ID)
	label := model.NonEmptyOr(updated.Email, acc.ID)
	d.deps.Host.OAuthFinish(pending.LoginID, "completed", "")
	return label, nil
}

func (d *Driver) startKiroIDCOAuth(ctx context.Context, opts model.StartOAuthOptions) (model.OAuthSessionView, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	provider := "BuilderId"
	startURL := kiroDefaultBuilderStart
	if mode == "enterprise" || mode == "internal" {
		provider = "Enterprise"
		u := strings.TrimSpace(opts.StartURL)
		parsed, err := url.Parse(u)
		if err != nil || parsed.Scheme != "https" || !strings.HasSuffix(strings.ToLower(parsed.Host), ".awsapps.com") {
			return model.OAuthSessionView{}, errors.New("IAM Identity Center Start URL 必须为 https://*.awsapps.com")
		}
		startURL = u
	}
	region := normalizeKiroRegion(opts.Region)
	oidcBase := d.kiroOIDCBase(region)
	clientIDHash := computeKiroClientIDHash(startURL)

	// 1. Dynamic RFC 7591 public client registration
	regBody, _ := json.Marshal(map[string]any{
		"clientName": "Mote Kiro Client",
		"clientType": "public",
		"scopes": []string{
			"codewhisperer:completions",
			"codewhisperer:analysis",
			"codewhisperer:conversations",
			"codewhisperer:transformations",
			"codewhisperer:taskassist",
		},
		"grantTypes": []string{"urn:ietf:params:oauth:grant-type:device_code", "refresh_token"},
		"issuerUrl":  startURL,
	})
	regResp, err := providers.PostJSONSimple(ctx, d.deps.Host.HTTPClient(), oidcBase+"/client/register", regBody)
	if err != nil {
		return model.OAuthSessionView{}, fmt.Errorf("注册 AWS OIDC 客户端失败: %w", err)
	}
	clientID := providers.FirstString(regResp, "clientId")
	clientSecret := providers.FirstString(regResp, "clientSecret")
	if clientID == "" || clientSecret == "" {
		return model.OAuthSessionView{}, errors.New("AWS OIDC 客户端注册响应缺少 clientId/clientSecret")
	}

	// 2. Device authorization
	devBody, _ := json.Marshal(map[string]any{
		"clientId":     clientID,
		"clientSecret": clientSecret,
		"startUrl":     startURL,
	})
	devResp, err := providers.PostJSONSimple(ctx, d.deps.Host.HTTPClient(), oidcBase+"/device_authorization", devBody)
	if err != nil {
		return model.OAuthSessionView{}, fmt.Errorf("发起 AWS 设备授权失败: %w", err)
	}
	deviceCode := providers.FirstString(devResp, "deviceCode")
	userCode := providers.FirstString(devResp, "userCode")
	verifyURI := providers.FirstString(devResp, "verificationUri")
	verifyComplete := model.NonEmptyOr(providers.FirstString(devResp, "verificationUriComplete"), verifyURI)
	if deviceCode == "" || userCode == "" {
		return model.OAuthSessionView{}, errors.New("AWS 设备授权响应缺少 deviceCode/userCode")
	}
	expiresIn := oauth.ParseIntervalSeconds(devResp["expiresIn"], 600)
	interval := oauth.ParseIntervalSeconds(devResp["interval"], 5)
	loginID := "kr_idc_" + model.RandomHex(6)
	expiresAt := time.Now().Add(time.Duration(expiresIn) * time.Second).UnixMilli()

	pending := &kiroPendingOAuth{
		LoginID:         loginID,
		Flow:            "idc",
		Provider:        provider,
		Region:          region,
		StartURL:        startURL,
		ClientID:        clientID,
		ClientSecret:    clientSecret,
		ClientIDHash:    clientIDHash,
		DeviceCode:      deviceCode,
		IntervalSeconds: interval,
		ReauthAccountID: strings.TrimSpace(opts.ReauthAccountID),
		ExpiresAt:       expiresAt,
	}
	view := model.OAuthSessionView{
		LoginID:   loginID,
		Platform:  model.PlatformKiro,
		Mode:      strings.ToLower(provider),
		Status:    "pending",
		AuthURL:   verifyComplete,
		UserCode:  userCode,
		ExpiresAt: expiresAt,
	}
	oauthCtx := d.deps.Host.OAuthBegin(d.deps.Host.BackgroundContext(), view)
	d.oauthMu.Lock()
	d.pending = pending
	d.oauthMu.Unlock()

	d.deps.Host.BackgroundWG().Add(1)
	go func() {
		defer d.deps.Host.BackgroundWG().Done()
		d.pollKiroIDCLoop(oauthCtx, pending)
	}()
	return view, nil
}

func (d *Driver) pollKiroIDCLoop(ctx context.Context, pending *kiroPendingOAuth) {
	delay := time.Duration(pending.IntervalSeconds) * time.Second
	if delay < time.Second {
		delay = 2 * time.Second
	}
	oidcBase := d.kiroOIDCBase(pending.Region)
	ticker := time.NewTicker(delay)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if time.Now().UnixMilli() > pending.ExpiresAt {
				d.deps.Host.OAuthFinish(pending.LoginID, "failed", "AWS 设备码授权超时，请重试")
				return
			}
			body, _ := json.Marshal(map[string]any{
				"clientId":     pending.ClientID,
				"clientSecret": pending.ClientSecret,
				"deviceCode":   pending.DeviceCode,
				"grantType":    "urn:ietf:params:oauth:grant-type:device_code",
			})
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, oidcBase+"/token", bytes.NewReader(body))
			if err != nil {
				continue
			}
			req.Header.Set("Content-Type", "application/json")
			resp, err := d.deps.Host.HTTPClient().Do(req)
			if err != nil {
				continue
			}
			raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusBadRequest {
				errCode := oauth.ExtractJSONErrorCode(raw)
				if errCode == "authorization_pending" || errCode == "slow_down" {
					continue
				}
				d.deps.Host.OAuthFinish(pending.LoginID, "failed", "AWS 设备授权失败: "+model.NonEmptyOr(errCode, string(raw)))
				return
			}
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				continue
			}
			var tokObj map[string]any
			if json.Unmarshal(raw, &tokObj) != nil {
				continue
			}
			accessTok := providers.FirstString(tokObj, "accessToken", "access_token")
			refreshTok := providers.FirstString(tokObj, "refreshToken", "refresh_token")
			if accessTok == "" {
				continue
			}
			var expiresAt int64
			if sec, ok := providers.AnyFloat(tokObj["expiresIn"]); ok && sec > 0 {
				expiresAt = time.Now().Add(time.Duration(sec) * time.Second).UnixMilli()
			}
			tokObj["authMethod"] = "IdC"
			tokObj["provider"] = pending.Provider
			tokObj["region"] = pending.Region
			tokObj["startUrl"] = pending.StartURL
			tokObj["clientIdHash"] = pending.ClientIDHash

			acc, err := d.upsertKiroAccount(ctx, model.KiroUpsertInput{
				Email:         "unknown@kiro.local",
				LoginProvider: pending.Provider,
				AuthMethod:    "IdC",
				IDCRegion:     pending.Region,
				IssuerURL:     pending.StartURL,
				ClientID:      pending.ClientID,
				ClientIDHash:  pending.ClientIDHash,
				TokenType:     "Bearer",
				ExpiresAt:     expiresAt,
				AccessToken:   accessTok,
				RefreshToken:  refreshTok,
				ClientSecret:  pending.ClientSecret,
				AuthRaw:       tokObj,
			})
			if err != nil {
				d.deps.Host.OAuthFinish(pending.LoginID, "failed", err.Error())
				return
			}
			d.deps.Repo.SetActiveAccount(ctx, model.PlatformKiro, acc.ID)
			_ = d.refreshKiroAccount(ctx, acc.ID)
			d.deps.Host.OAuthFinish(pending.LoginID, "completed", "")
			return
		}
	}
}

