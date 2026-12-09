package geminidesktop

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/oauth"
	"mote/backend/internal/ai/spi"
)

const defaultGeminiOAuthScopes = "openid https://www.googleapis.com/auth/userinfo.email https://www.googleapis.com/auth/userinfo.profile https://www.googleapis.com/auth/assistant https://www.googleapis.com/auth/client_channel https://www.googleapis.com/auth/gemini https://www.googleapis.com/auth/calendar https://www.googleapis.com/auth/drive https://www.googleapis.com/auth/photos.image.readonly https://www.googleapis.com/auth/photospicker.mediaitems.readonly https://www.googleapis.com/auth/oauth_integrations https://www.googleapis.com/auth/experimentsandconfigs https://www.googleapis.com/auth/cclog https://www.googleapis.com/auth/supportcontent https://www.googleapis.com/auth/mobile_user_preferences https://www.googleapis.com/auth/notifications https://www.googleapis.com/auth/cloud-platform https://www.googleapis.com/auth/aicode"

type oauthClientConfig struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
}

type pendingOAuth struct {
	LoginID          string
	State            string
	Verifier         string
	CallbackURL      string
	ClientID         string
	ClientSecret     string
	CandidateSecrets []string
	TargetID         string
	Server           *http.Server
	Done             chan struct{}
}

type oauthTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
}

type googleUserInfo struct {
	ID      string `json:"id"`
	Sub     string `json:"sub"`
	Email   string `json:"email"`
	Name    string `json:"name"`
	Picture string `json:"picture"`
	HD      string `json:"hd"`
}

func randomURLToken() (string, error) {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf[:]), nil
}

func (p *Plugin) StartOAuth(ctx context.Context, req spi.StartOAuthReq) (spi.OAuthSessionView, error) {
	cands, err := p.resolveOAuthCandidates(ctx, Credentials{})
	if err != nil {
		return spi.OAuthSessionView{}, err
	}
	oauthCfg := cands.primary()
	state, err := randomURLToken()
	if err != nil {
		return spi.OAuthSessionView{}, err
	}
	verifier, err := randomURLToken()
	if err != nil {
		return spi.OAuthSessionView{}, err
	}
	challengeSum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(challengeSum[:])

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return spi.OAuthSessionView{}, fmt.Errorf("无法绑定 OAuth 本地回调端口: %w", err)
	}
	callbackURL := fmt.Sprintf("http://%s", ln.Addr().String())

	authBase := spi.NonEmptyOr(strings.TrimSpace(p.AuthURL), googleAuthURL)
	u, err := url.Parse(authBase)
	if err != nil {
		_ = ln.Close()
		return spi.OAuthSessionView{}, err
	}
	q := u.Query()
	q.Set("client_id", oauthCfg.ClientID)
	q.Set("redirect_uri", callbackURL)
	q.Set("response_type", "code")
	q.Set("scope", defaultGeminiOAuthScopes)
	q.Set("access_type", "offline")
	q.Set("prompt", "consent")
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	q.Set("state", state)
	var loginHint string
	if len(req.Extra) > 0 {
		var extra map[string]any
		if json.Unmarshal(req.Extra, &extra) == nil {
			loginHint = strings.TrimSpace(hostenv.FirstString(extra, "loginHint", "login_hint"))
		}
	}
	if loginHint == "" && strings.TrimSpace(req.ReauthAccountID) != "" && p.svc.Store != nil {
		if acc, ok, _ := p.svc.Store.GetAccount(ctx, strings.TrimSpace(req.ReauthAccountID)); ok {
			pl := decodePayload(acc)
			loginHint = strings.TrimSpace(spi.NonEmptyOr(pl.Email, acc.Identity))
		}
	}
	if loginHint != "" {
		q.Set("login_hint", loginHint)
	}
	u.RawQuery = q.Encode()

	loginID := "gm-oauth-" + spi.RandomHex(6)
	view := spi.OAuthSessionView{
		LoginID:         loginID,
		Platform:        PlatformID,
		Mode:            "browser",
		AuthURL:         u.String(),
		CallbackHint:    callbackURL,
		ReauthAccountID: strings.TrimSpace(req.ReauthAccountID),
		Status:          "pending",
		ExpiresAt:       time.Now().Add(10 * time.Minute).UnixMilli(),
	}
	p.ClearPendingOAuth()

	done := make(chan struct{})
	mux := http.NewServeMux()
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	pend := &pendingOAuth{
		LoginID:          loginID,
		State:            state,
		Verifier:         verifier,
		CallbackURL:      callbackURL,
		ClientID:         oauthCfg.ClientID,
		ClientSecret:     oauthCfg.ClientSecret,
		CandidateSecrets: cands.secretsForClient(oauthCfg.ClientID),
		TargetID:         strings.TrimSpace(req.ReauthAccountID),
		Server:           srv,
		Done:             done,
	}
	p.oauthMu.Lock()
	p.pending = pend
	p.oauthMu.Unlock()

	sessionCtx := ctx
	if p.svc.OAuth != nil {
		sessionCtx = p.svc.OAuth.Begin(ctx, view)
	}

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		cbFull := callbackURL + r.URL.RequestURI()
		if cbErr := p.finishOAuthCallback(sessionCtx, pend, cbFull); cbErr != nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, "<h3>Gemini Desktop 授权失败</h3><p>"+cbErr.Error()+"</p>")
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, "<h3>Gemini Desktop 授权成功</h3><p>已导入 Mote，可关闭此标签页。</p>")
	})

	go func() {
		defer close(done)
		_ = srv.Serve(ln)
	}()
	go func() {
		select {
		case <-sessionCtx.Done():
			_ = srv.Close()
		case <-time.After(10 * time.Minute):
			_ = srv.Close()
		case <-done:
		}
	}()

	return view, nil
}

func (p *Plugin) SubmitOAuthCallback(ctx context.Context, loginID, callbackURL string) error {
	p.oauthMu.Lock()
	pend := p.pending
	p.oauthMu.Unlock()
	if pend == nil || (loginID != "" && pend.LoginID != loginID) {
		return errors.New("未找到进行中的 Gemini Desktop OAuth 会话")
	}
	return p.finishOAuthCallback(ctx, pend, callbackURL)
}

func (p *Plugin) ClearPendingOAuth() {
	p.oauthMu.Lock()
	pend := p.pending
	p.pending = nil
	p.oauthMu.Unlock()
	if pend != nil && pend.Server != nil {
		_ = pend.Server.Close()
	}
}

func (p *Plugin) finishOAuthCallback(ctx context.Context, pend *pendingOAuth, rawCallback string) error {
	u, err := url.Parse(strings.TrimSpace(rawCallback))
	if err != nil {
		return errors.New("回调 URL 格式无效")
	}
	if errParam := u.Query().Get("error"); errParam != "" {
		errMsg := "Google OAuth 拒绝授权: " + errParam
		if p.svc.OAuth != nil {
			p.svc.OAuth.Finish(pend.LoginID, "failed", errMsg)
		}
		p.ClearPendingOAuth()
		return errors.New(errMsg)
	}
	if u.Query().Get("state") != pend.State {
		return errors.New("OAuth state 校验失败")
	}
	code := strings.TrimSpace(u.Query().Get("code"))
	if code == "" {
		return errors.New("回调缺少授权 code")
	}
	secrets := pend.CandidateSecrets
	if len(secrets) == 0 {
		secrets = []string{pend.ClientSecret}
	}
	var tok oauthTokenResponse
	var usedSecret string
	var tokErr error
	var nonEmptySecretErr error
	for _, sec := range secrets {
		form := url.Values{
			"code":          {code},
			"client_id":     {pend.ClientID},
			"redirect_uri":  {pend.CallbackURL},
			"grant_type":    {"authorization_code"},
			"code_verifier": {pend.Verifier},
		}
		if sec != "" {
			form.Set("client_secret", sec)
		}
		var errCode string
		tok, errCode, tokErr = p.exchangeOAuthTokenWithCode(ctx, form)
		if tokErr == nil {
			usedSecret = sec
			break
		}
		if sec != "" && nonEmptySecretErr == nil {
			nonEmptySecretErr = tokErr
		}
		if !isRetriableOAuthClientError(errCode) {
			break
		}
	}
	if tokErr != nil {
		if nonEmptySecretErr != nil && strings.Contains(tokErr.Error(), "client_secret is missing") {
			tokErr = nonEmptySecretErr
		}
		if p.svc.OAuth != nil {
			p.svc.OAuth.Finish(pend.LoginID, "failed", tokErr.Error())
		}
		p.ClearPendingOAuth()
		return tokErr
	}
	cmd, err := p.buildUpsertFromTokens(ctx, tok, Credentials{
		AccessToken:  tok.AccessToken,
		RefreshToken: tok.RefreshToken,
		IDToken:      tok.IDToken,
		ClientID:     pend.ClientID,
		ClientSecret: usedSecret,
	}, pend.TargetID, "")
	if err != nil {
		if p.svc.OAuth != nil {
			p.svc.OAuth.Finish(pend.LoginID, "failed", err.Error())
		}
		p.ClearPendingOAuth()
		return err
	}
	if p.svc.Store != nil {
		if _, _, err := p.svc.Store.UpsertAccount(ctx, cmd); err != nil {
			return err
		}
	}
	if p.svc.OAuth != nil {
		p.svc.OAuth.Finish(pend.LoginID, "completed", "")
	}
	if p.svc.Events != nil {
		p.svc.Events.NotifyPlatformChanged(PlatformID)
	}
	p.ClearPendingOAuth()
	return nil
}

func isRetriableOAuthClientError(errCode string) bool {
	switch strings.ToLower(strings.TrimSpace(errCode)) {
	case "invalid_client", "unauthorized_client", "invalid_request":
		return true
	default:
		return false
	}
}

func (p *Plugin) exchangeOAuthToken(ctx context.Context, form url.Values) (oauthTokenResponse, error) {
	tok, _, err := p.exchangeOAuthTokenWithCode(ctx, form)
	return tok, err
}

func (p *Plugin) exchangeOAuthTokenWithCode(ctx context.Context, form url.Values) (oauthTokenResponse, string, error) {
	tokenURL := spi.NonEmptyOr(strings.TrimSpace(p.TokenURL), googleTokenURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return oauthTokenResponse{}, "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := http.DefaultClient
	if p.svc.Host != nil && p.svc.Host.HTTPClient() != nil {
		client = p.svc.Host.HTTPClient()
	}
	resp, err := client.Do(req)
	if err != nil {
		return oauthTokenResponse{}, "transport", fmt.Errorf("交换 Google OAuth Token 失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errCode := strings.ToLower(oauth.ExtractJSONErrorCode(body))
		return oauthTokenResponse{}, errCode, fmt.Errorf("Google OAuth Token 接口返回 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out oauthTokenResponse
	if err := json.Unmarshal(body, &out); err != nil || strings.TrimSpace(out.AccessToken) == "" {
		return oauthTokenResponse{}, "bad_response", errors.New("解析 Google OAuth Token 响应失败")
	}
	return out, "", nil
}

func (p *Plugin) refreshAccessToken(ctx context.Context, creds Credentials) (oauthTokenResponse, error) {
	if strings.TrimSpace(creds.RefreshToken) == "" {
		return oauthTokenResponse{}, errors.New("缺少 refresh_token，无法续期")
	}
	cands, err := p.resolveOAuthCandidates(ctx, creds)
	if err != nil {
		return oauthTokenResponse{}, err
	}
	var lastErr error
	var nonEmptySecretErr error
	for _, pair := range cands.Pairs {
		form := url.Values{
			"grant_type":    {"refresh_token"},
			"refresh_token": {strings.TrimSpace(creds.RefreshToken)},
			"client_id":     {pair.ClientID},
		}
		if pair.ClientSecret != "" {
			form.Set("client_secret", pair.ClientSecret)
		}
		tok, errCode, reqErr := p.exchangeOAuthTokenWithCode(ctx, form)
		if reqErr == nil {
			p.lockVerifiedOAuthClient(ctx, pair)
			return tok, nil
		}
		lastErr = reqErr
		if pair.ClientSecret != "" && nonEmptySecretErr == nil {
			nonEmptySecretErr = reqErr
		}
		if !isRetriableOAuthClientError(errCode) {
			return oauthTokenResponse{}, reqErr
		}
	}
	if nonEmptySecretErr != nil && lastErr != nil && strings.Contains(lastErr.Error(), "client_secret is missing") {
		return oauthTokenResponse{}, nonEmptySecretErr
	}
	return oauthTokenResponse{}, lastErr
}

func (p *Plugin) fetchGoogleUserInfo(ctx context.Context, accessToken string) (googleUserInfo, error) {
	infoURL := spi.NonEmptyOr(strings.TrimSpace(p.UserInfoURL), googleUserInfoURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, infoURL, nil)
	if err != nil {
		return googleUserInfo{}, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(accessToken))
	client := http.DefaultClient
	if p.svc.Host != nil && p.svc.Host.HTTPClient() != nil {
		client = p.svc.Host.HTTPClient()
	}
	resp, err := client.Do(req)
	if err != nil {
		return googleUserInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return googleUserInfo{}, fmt.Errorf("userinfo HTTP %d", resp.StatusCode)
	}
	var info googleUserInfo
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32*1024)).Decode(&info); err != nil {
		return googleUserInfo{}, err
	}
	return info, nil
}

func (p *Plugin) buildUpsertFromTokens(ctx context.Context, tok oauthTokenResponse, creds Credentials, targetID, fallbackEmail string) (spi.UpsertAccountCmd, error) {
	info, _ := p.fetchGoogleUserInfo(ctx, tok.AccessToken)
	gaiaID := spi.NonEmptyOr(info.Sub, info.ID)
	email := spi.NonEmptyOr(info.Email, fallbackEmail)
	scopes := NormalizeScopes(strings.Fields(spi.NonEmptyOr(tok.Scope, defaultGeminiOAuthScopes)))
	var expMs int64
	if tok.ExpiresIn > 0 {
		expMs = time.Now().Add(time.Duration(tok.ExpiresIn) * time.Second).UnixMilli()
	}
	pl := Payload{
		Email:            email,
		GaiaID:           gaiaID,
		ProfileName:      info.Name,
		ProfilePhotoURL:  info.Picture,
		HostedDomain:     info.HD,
		Scopes:           scopes,
		ExpiresAt:        expMs,
		TokenFingerprint: TokenFingerprint(creds.RefreshToken, scopes),
	}
	var quotaRaw json.RawMessage
	if q, err := p.fetchRobinUsage(ctx, tok.AccessToken); err == nil {
		pl.PlanType = q.UserTier
		if q.IsWorkspace != nil {
			pl.IsWorkspace = *q.IsWorkspace
		}
		quotaRaw = hostenv.MustMarshalJSON(q)
	}
	identity := spi.NonEmptyOr(email, spi.NonEmptyOr(gaiaID, "gemini_"+spi.RandomHex(4)))
	id := spi.NonEmptyOr(targetID, accountIDFromSeed(spi.NonEmptyOr(gaiaID, identity)))
	return spi.UpsertAccountCmd{
		ID:                id,
		Platform:          PlatformID,
		Identity:          identity,
		DisplayName:       spi.NonEmptyOr(info.Name, identity),
		CredentialsSealed: p.sealCredentials(creds),
		Payload:           hostenv.MustMarshalJSON(pl),
		Quota:             quotaRaw,
		ImportRefKeys:     []string{gaiaID, email},
	}, nil
}
