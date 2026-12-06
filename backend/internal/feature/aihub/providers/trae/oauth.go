package trae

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
	"runtime"
	"strings"
	"time"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/oauth"
	"mote/backend/internal/feature/aihub/providers"
)

const (
	traeCallbackPath          = "/authorize"
	traeAuthorizationPath     = "/authorization"
	traeLegacyExchangePath    = "/cloudide/api/v3/trae/oauth/ExchangeToken"
	traeAuthCodeExchangePath  = "/trae/api/v3/oauth/ExchangeToken"
	traeGetUserInfoPath       = "/cloudide/api/v3/trae/GetUserInfo"
	traeCheckLoginPath        = "/cloudide/api/v3/trae/CheckLogin"
	traeLoginGuidancePath     = "/cloudide/api/v3/trae/GetLoginGuidance"
	traeOAuthTimeout          = 10 * time.Minute
)

type traePendingOAuth struct {
	LoginID         string
	Variant         string
	LoginTraceID    string
	CodeVerifier    string
	CodeChallenge   string
	CallbackURL     string
	LoginHost       string
	ClientID        string
	DeviceID        string
	MachineID       string
	ReauthAccountID string
	ExpiresAt       int64
}

func (d *Driver) startTraeOAuth(ctx context.Context, variant, reauthAccountID string) (model.OAuthSessionView, error) {
	normVariant := model.NormalizeTraeVariant(variant)
	spec := traeSpecForVariant(normVariant)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return model.OAuthSessionView{}, fmt.Errorf("监听 Trae OAuth 本地回调端口失败: %w", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	callbackURL := fmt.Sprintf("http://127.0.0.1:%d%s", port, traeCallbackPath)

	loginID := "tr_oauth_" + model.RandomHex(6)
	traceID := model.RandomUUIDv4()
	verifier := oauth.RandomBase64URL(48)
	challenge := oauth.PKCEChallenge(verifier)
	machineID := model.RandomUUIDv4()
	deviceID := "0"

	loginHost, gErr := d.requestTraeLoginGuidance(ctx, normVariant, traceID)
	if gErr != nil || strings.TrimSpace(loginHost) == "" {
		loginHost = spec.DefaultHost
	}
	authURL, err := buildTraeVerificationURI(spec, loginHost, traceID, callbackURL, machineID, deviceID, challenge)
	if err != nil {
		_ = ln.Close()
		return model.OAuthSessionView{}, err
	}

	expiresAt := time.Now().Add(traeOAuthTimeout).UnixMilli()
	pending := &traePendingOAuth{
		LoginID:         loginID,
		Variant:         normVariant,
		LoginTraceID:    traceID,
		CodeVerifier:    verifier,
		CodeChallenge:   challenge,
		CallbackURL:     callbackURL,
		LoginHost:       loginHost,
		ClientID:        spec.ClientID,
		DeviceID:        deviceID,
		MachineID:       machineID,
		ReauthAccountID: strings.TrimSpace(reauthAccountID),
		ExpiresAt:       expiresAt,
	}

	view := model.OAuthSessionView{
		LoginID:      loginID,
		Platform:     model.PlatformTrae,
		Mode:         normVariant,
		Status:       "pending",
		AuthURL:      authURL,
		CallbackHint: callbackURL,
		ExpiresAt:    expiresAt,
	}
	oauthCtx := d.deps.Host.OAuthBegin(d.deps.Host.BackgroundContext(), view)
	d.oauthMu.Lock()
	d.pending = pending
	d.oauthMu.Unlock()

	oauth.SpawnLoopbackListener(d.deps.Host.BackgroundWG(), oauthCtx, ln, traeCallbackPath, func(reqURL *url.URL) (string, error) {
		return d.completeTraeCallback(oauthCtx, pending, reqURL)
	})
	return view, nil
}

func (d *Driver) submitTraeCallbackURL(ctx context.Context, loginID, rawCallback string) error {
	d.oauthMu.Lock()
	pending := d.pending
	d.oauthMu.Unlock()
	if pending == nil || (loginID != "" && pending.LoginID != loginID) {
		return errors.New("当前没有进行中的 Trae 授权会话")
	}
	u, err := url.Parse(strings.TrimSpace(rawCallback))
	if err != nil {
		return fmt.Errorf("回调链接格式无效: %w", err)
	}
	_, err = d.completeTraeCallback(ctx, pending, u)
	return err
}

func (d *Driver) requestTraeLoginGuidance(ctx context.Context, variant, traceID string) (string, error) {
	spec := traeSpecForVariant(variant)
	var endpoints []string
	if spec.IsCN {
		if d.CNAPIBase != "" {
			endpoints = []string{strings.TrimRight(d.CNAPIBase, "/") + traeLoginGuidancePath}
		} else {
			endpoints = []string{
				"https://api.trae.cn" + traeLoginGuidancePath,
				"https://api.trae.com.cn" + traeLoginGuidancePath,
				"https://www.trae.cn" + traeLoginGuidancePath,
			}
		}
	} else {
		if d.GlobalAPIBase != "" {
			endpoints = []string{strings.TrimRight(d.GlobalAPIBase, "/") + traeLoginGuidancePath}
		} else {
			endpoints = []string{
				"https://api.marscode.com" + traeLoginGuidancePath,
				"https://api.trae.ai" + traeLoginGuidancePath,
				"https://www.trae.ai" + traeLoginGuidancePath,
			}
		}
	}
	payload, _ := json.Marshal(map[string]any{
		"loginTraceID":   traceID,
		"login_trace_id": traceID,
	})
	for _, ep := range endpoints {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, bytes.NewReader(payload))
		if err != nil {
			continue
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "Trae/1.0.0 mote-aihub")
		resp, err := d.deps.Host.HTTPClient().Do(req)
		if err != nil {
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			continue
		}
		var obj map[string]any
		if json.Unmarshal(body, &obj) != nil {
			continue
		}
		if host := providers.ExtractNestedString(obj,
			[]string{"Result", "LoginHost"}, []string{"Result", "loginHost"},
			[]string{"Result", "LoginURL"}, []string{"result", "loginHost"},
			[]string{"data", "loginHost"}, []string{"LoginHost"}, []string{"loginHost"},
		); host != "" {
			return host, nil
		}
	}
	return spec.DefaultHost, nil
}

func buildTraeVerificationURI(spec traeVariantSpec, loginHost, traceID, callbackURL, machineID, deviceID, codeChallenge string) (string, error) {
	base := strings.TrimSpace(loginHost)
	if base == "" {
		base = spec.DefaultHost
	}
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "https://" + strings.TrimLeft(base, "/")
	}
	u, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	u.Path = traeAuthorizationPath
	osType := "windows"
	brand := "PC"
	switch runtime.GOOS {
	case "darwin":
		osType, brand = "mac", "Apple"
	case "linux":
		osType, brand = "linux", "Linux"
	}
	pairs := [][3]string{
		{"login_version", "1", "0"},
		{"auth_from", spec.AuthFrom, "0"},
		{"login_channel", "native_ide", "0"},
		{"plugin_version", "local", "1"},
		{"auth_type", "local", "0"},
		{"client_id", spec.ClientID, "0"},
		{"redirect", "0", "0"},
		{"login_trace_id", traceID, "1"},
		{"auth_callback_url", callbackURL, "0"},
		{"machine_id", machineID, "1"},
		{"device_id", deviceID, "1"},
		{"x_device_id", deviceID, "1"},
		{"x_machine_id", machineID, "1"},
		{"x_device_brand", brand, "1"},
		{"x_device_type", osType, "1"},
		{"x_os_version", runtime.GOOS, "1"},
		{"x_env", "prod", "1"},
		{"x_app_version", traeDefaultIDEVer, "1"},
		{"x_app_type", "stable", "1"},
		{"code_challenge", codeChallenge, "1"},
		{"code_challenge_method", "S256", "0"},
	}
	if spec.IsSolo {
		pairs = append(pairs, [3]string{"hide_saas_login", "true", "0"})
	}
	var q strings.Builder
	for i, p := range pairs {
		if i > 0 {
			q.WriteByte('&')
		}
		q.WriteString(p[0])
		q.WriteByte('=')
		if p[2] == "1" {
			q.WriteString(url.QueryEscape(p[1]))
		} else {
			q.WriteString(p[1])
		}
	}
	u.RawQuery = q.String()
	return u.String(), nil
}

func (d *Driver) completeTraeCallback(ctx context.Context, pending *traePendingOAuth, reqURL *url.URL) (string, error) {
	q := reqURL.Query()
	if strings.EqualFold(q.Get("isRedirect"), "false") {
		err := errors.New("Trae 回调返回 isRedirect=false")
		d.deps.Host.OAuthFinish(pending.LoginID, "failed", err.Error())
		return "", err
	}
	refreshTok := firstQueryVal(q, "refreshToken", "refresh_token", "RefreshToken", "refresh-token")
	authCode := extractTraeCallbackAuthCode(q)
	if refreshTok == "" && authCode == "" {
		err := errors.New("Trae 回调缺少 AuthCode 或 refreshToken")
		d.deps.Host.OAuthFinish(pending.LoginID, "failed", err.Error())
		return "", err
	}
	loginHost := model.NonEmptyOr(firstQueryVal(q, "loginHost", "login_host", "LoginHost", "host", "consoleHost"), pending.LoginHost)
	loginRegion := firstQueryVal(q, "loginRegion", "login_region", "region", "userRegion", "storeRegion")
	userTag := firstQueryVal(q, "userTag", "user_tag", "UserTag")
	cloudIDEToken := firstQueryVal(q, "cloudideToken", "cloudide_token", "token")

	spec := traeSpecForVariant(pending.Variant)
	var accessTok, newRefreshTok, tokenType string
	var expiresAt int64
	var deviceKP *model.TraeDeviceKeyPair
	var deviceInfo map[string]any
	var exchangeResp map[string]any

	if authCode != "" {
		kp, kErr := traeGenerateDeviceKeyPair()
		if kErr != nil {
			d.deps.Host.OAuthFinish(pending.LoginID, "failed", kErr.Error())
			return "", kErr
		}
		deviceKP = &kp
		deviceInfo = map[string]any{
			"DeviceID":        pending.DeviceID,
			"MachineID":       pending.MachineID,
			"PlatformCode":    spec.PlatformCode,
			"DeviceType":      "PC",
			"DeviceName":      "PC",
			"DeviceModel":     "PC",
			"ClientVersion":   traeDefaultIDEVer,
			"DevicePublicKey": kp.PublicKeyPEM,
			"DeviceBrand":     "Microsoft",
			"DeviceCPU":       "",
			"OSInfo":          runtime.GOOS,
			"OSVersion":       runtime.GOOS,
		}
		exResp, exErr := d.exchangeTraeAuthCode(ctx, spec, loginHost, authCode, pending.CodeVerifier, deviceInfo)
		if exErr != nil {
			d.deps.Host.OAuthFinish(pending.LoginID, "failed", exErr.Error())
			return "", exErr
		}
		exchangeResp = exResp
		accessTok = providers.ExtractNestedString(exResp, []string{"Result", "AccessToken"}, []string{"Result", "Token"}, []string{"result", "accessToken"}, []string{"data", "accessToken"}, []string{"Token"}, []string{"accessToken"})
		newRefreshTok = providers.ExtractNestedString(exResp, []string{"Result", "RefreshToken"}, []string{"result", "refreshToken"}, []string{"data", "refreshToken"}, []string{"refreshToken"})
		tokenType = providers.ExtractNestedString(exResp, []string{"Result", "TokenType"}, []string{"tokenType"})
		expiresAt = providers.ExtractNestedTimestampMs(exResp, []string{"Result", "TokenExpireAt"}, []string{"Result", "ExpiresAt"}, []string{"data", "expiresAt"}, []string{"expiresAt"})
	} else {
		exResp, exErr := d.exchangeTraeLegacyRefresh(ctx, spec, loginHost, refreshTok, cloudIDEToken)
		if exErr != nil {
			d.deps.Host.OAuthFinish(pending.LoginID, "failed", exErr.Error())
			return "", exErr
		}
		exchangeResp = exResp
		accessTok = providers.ExtractNestedString(exResp, []string{"Result", "AccessToken"}, []string{"Result", "Token"}, []string{"Token"}, []string{"accessToken"})
		newRefreshTok = model.NonEmptyOr(providers.ExtractNestedString(exResp, []string{"Result", "RefreshToken"}, []string{"refreshToken"}), refreshTok)
		tokenType = providers.ExtractNestedString(exResp, []string{"Result", "TokenType"}, []string{"tokenType"})
		expiresAt = providers.ExtractNestedTimestampMs(exResp, []string{"Result", "TokenExpireAt"}, []string{"Result", "ExpiresAt"}, []string{"expiresAt"})
	}

	if accessTok == "" {
		err := errors.New("Trae ExchangeToken 响应缺少 accessToken")
		d.deps.Host.OAuthFinish(pending.LoginID, "failed", err.Error())
		return "", err
	}

	profileRaw, _ := d.fetchTraeUserInfo(ctx, spec, loginHost, accessTok)
	userID := providers.ExtractNestedString(profileRaw, []string{"Result", "UserID"}, []string{"Result", "userId"}, []string{"Result", "UID"}, []string{"data", "userId"})
	email := providers.ExtractNestedString(profileRaw, []string{"Result", "Email"}, []string{"Result", "NonPlainTextEmail"}, []string{"data", "email"})
	if email == "" {
		email = "unknown"
	}
	nickname := providers.ExtractNestedString(profileRaw, []string{"Result", "ScreenName"}, []string{"Result", "Nickname"}, []string{"Result", "Name"})
	region := model.NonEmptyOr(providers.ExtractNestedString(profileRaw, []string{"Result", "StoreRegion"}, []string{"Result", "AIRegion"}), loginRegion)

	authRaw := map[string]any{
		"token":            accessTok,
		"accessToken":      accessTok,
		"refreshToken":     newRefreshTok,
		"userId":           userID,
		"email":            email,
		"tokenType":        tokenType,
		"host":             d.traeAPIOriginForAccount(spec, loginHost, region),
		"loginHost":        loginHost,
		"authClientId":     spec.ClientID,
		"platformId":       spec.Variant,
		"exchangeResponse": exchangeResp,
	}
	if deviceInfo != nil {
		authRaw["deviceInfo"] = deviceInfo
	}
	if userTag != "" {
		authRaw["userTag"] = userTag
	}

	acc, err := d.upsertTraeAccount(ctx, model.TraeUpsertInput{
		Email:         strings.ToLower(strings.TrimSpace(email)),
		UserID:        userID,
		Nickname:      nickname,
		Variant:       pending.Variant,
		Region:        region,
		TokenType:     tokenType,
		ExpiresAt:     expiresAt,
		AccessToken:   accessTok,
		RefreshToken:  newRefreshTok,
		AuthRaw:       authRaw,
		ProfileRaw:    profileRaw,
		UserTagRaw:    userTag,
		DeviceKeyPair: deviceKP,
	})
	if err != nil {
		d.deps.Host.OAuthFinish(pending.LoginID, "failed", err.Error())
		return "", err
	}
	d.deps.Repo.SetActiveAccount(ctx, model.PlatformTrae, acc.ID)
	_ = d.refreshTraeAccount(ctx, acc.ID)
	label := model.NonEmptyOr(acc.Nickname, model.NonEmptyOr(acc.Email, acc.UserID))
	d.deps.Host.OAuthFinish(pending.LoginID, "completed", "")
	return label, nil
}

func extractTraeCallbackAuthCode(q url.Values) string {
	if code := firstQueryVal(q, "authCode", "auth_code", "AuthCode", "code"); code != "" {
		return code
	}
	info := firstQueryVal(q, "authCodeInfo", "auth_code_info")
	if info == "" {
		return ""
	}
	var obj map[string]any
	if json.Unmarshal([]byte(info), &obj) == nil && obj != nil {
		return providers.FirstString(obj, "AuthCode", "authCode", "auth_code", "code")
	}
	return ""
}

func firstQueryVal(q url.Values, keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(q.Get(k)); v != "" {
			return v
		}
	}
	return ""
}

func (d *Driver) exchangeTraeAuthCode(ctx context.Context, spec traeVariantSpec, loginHost, authCode, verifier string, deviceInfo map[string]any) (map[string]any, error) {
	origin := d.traeAPIOriginForAccount(spec, loginHost, "")
	endpoint := strings.TrimRight(origin, "/") + traeAuthCodeExchangePath
	body := map[string]any{
		"ClientID":     spec.ClientID,
		"AuthCode":     authCode,
		"CodeVerifier": verifier,
		"DeviceInfo":   deviceInfo,
		"IDEVersion":   traeDefaultIDEVer,
	}
	return d.postTraeJSON(ctx, endpoint, "", "", body)
}

func (d *Driver) exchangeTraeLegacyRefresh(ctx context.Context, spec traeVariantSpec, loginHost, refreshTok, cloudTok string) (map[string]any, error) {
	origin := d.traeAPIOriginForAccount(spec, loginHost, "")
	endpoint := strings.TrimRight(origin, "/") + traeLegacyExchangePath
	body := map[string]any{
		"ClientID":     spec.ClientID,
		"RefreshToken": refreshTok,
		"ClientSecret": traeLegacySecret,
		"UserID":       "",
	}
	return d.postTraeJSON(ctx, endpoint, cloudTok, "", body)
}

func (d *Driver) fetchTraeUserInfo(ctx context.Context, spec traeVariantSpec, loginHost, accessTok string) (map[string]any, error) {
	origin := d.traeAPIOriginForAccount(spec, loginHost, "")
	endpoint := strings.TrimRight(origin, "/") + traeGetUserInfoPath
	return d.postTraeJSON(ctx, endpoint, accessTok, "", map[string]any{})
}

func (d *Driver) traeAPIOriginForAccount(spec traeVariantSpec, host, region string) string {
	if spec.IsCN && d.CNAPIBase != "" {
		return strings.TrimRight(d.CNAPIBase, "/")
	}
	if !spec.IsCN && d.GlobalAPIBase != "" {
		return strings.TrimRight(d.GlobalAPIBase, "/")
	}
	if spec.IsCN {
		return traeAPIOriginCN
	}
	switch strings.ToUpper(strings.TrimSpace(region)) {
	case "SG", "US":
		return traeAPIOriginSG
	case "USTTP":
		return traeAPIOriginUSTTP
	}
	if h := strings.TrimSpace(host); strings.HasPrefix(h, "http://") || strings.HasPrefix(h, "https://") {
		if u, err := url.Parse(h); err == nil && u.Host != "" {
			orig := u.Scheme + "://" + u.Host
			switch orig {
			case traeAPIOriginNormal, traeAPIOriginSG, traeAPIOriginUSTTP, traeAPIOriginCN, traeAPIOriginCNAlt:
				return orig
			}
		}
	}
	return spec.DefaultAPI
}

func (d *Driver) postTraeJSON(ctx context.Context, endpoint, accessTok, authScheme string, payload any) (map[string]any, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Trae/1.0.0 mote-aihub")
	if accessTok != "" {
		if authScheme == "Cloud-IDE-JWT" {
			req.Header.Set("Authorization", "Cloud-IDE-JWT "+accessTok)
		} else {
			req.Header.Set("Authorization", "Bearer "+accessTok)
			req.Header.Set("x-cloudide-token", accessTok)
		}
	} else {
		req.Header.Set("x-cloudide-token", "")
	}
	resp, err := d.deps.Host.HTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("解析 Trae 响应失败: %w", err)
	}
	return out, nil
}
