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
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/process"
)

const defaultGeminiOAuthScopes = "openid https://www.googleapis.com/auth/userinfo.email https://www.googleapis.com/auth/userinfo.profile https://www.googleapis.com/auth/assistant https://www.googleapis.com/auth/client_channel https://www.googleapis.com/auth/gemini https://www.googleapis.com/auth/calendar https://www.googleapis.com/auth/drive https://www.googleapis.com/auth/photos.image.readonly https://www.googleapis.com/auth/photospicker.mediaitems.readonly https://www.googleapis.com/auth/oauth_integrations https://www.googleapis.com/auth/experimentsandconfigs https://www.googleapis.com/auth/cclog https://www.googleapis.com/auth/supportcontent https://www.googleapis.com/auth/mobile_user_preferences https://www.googleapis.com/auth/notifications https://www.googleapis.com/auth/cloud-platform https://www.googleapis.com/auth/aicode"

type oauthClientConfig struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
}

type pendingOAuth struct {
	LoginID      string
	State        string
	Verifier     string
	CallbackURL  string
	ClientID     string
	ClientSecret string
	TargetID     string
	Server       *http.Server
	Done         chan struct{}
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

// discoverOAuthClient 从环境变量、外部配置文件或本机应用配置发现 OAuth 客户端标识（源码零硬编码密钥）。
func (p *Plugin) discoverOAuthClient(creds Credentials) (oauthClientConfig, error) {
	cid := strings.TrimSpace(creds.ClientID)
	csec := strings.TrimSpace(creds.ClientSecret)
	if cid != "" {
		return oauthClientConfig{ClientID: cid, ClientSecret: csec}, nil
	}
	if envID := strings.TrimSpace(os.Getenv(oauthEnvClientID)); envID != "" {
		return oauthClientConfig{
			ClientID:     envID,
			ClientSecret: strings.TrimSpace(os.Getenv(oauthEnvClientSecret)),
		}, nil
	}
	if p.svc.Host != nil && strings.TrimSpace(p.svc.Host.Paths().DataDir) != "" {
		cfgPath := filepath.Join(p.svc.Host.Paths().DataDir, "gemini_desktop_oauth.json")
		if raw, err := os.ReadFile(cfgPath); err == nil {
			var cfg oauthClientConfig
			if json.Unmarshal(raw, &cfg) == nil && strings.TrimSpace(cfg.ClientID) != "" {
				return oauthClientConfig{
					ClientID:     strings.TrimSpace(cfg.ClientID),
					ClientSecret: strings.TrimSpace(cfg.ClientSecret),
				}, nil
			}
		}
	}
	if runtime.GOOS == "darwin" {
		homeDir := ""
		isolated := false
		if p.svc.Host != nil {
			homeDir = p.svc.Host.HomeDir()
			isolated = p.svc.Host.IsolatedHost()
		}
		var customPath string
		if p.svc.Store != nil {
			customPath = p.svc.Store.GetGlobalSettings(context.Background()).CustomClientPaths[PlatformID]
		}
		if cfg, ok := probeMacOSBundleOAuthClient(homeDir, isolated, customPath); ok {
			return cfg, nil
		}
	}
	return oauthClientConfig{}, errors.New("未配置 Gemini Desktop Google OAuth 客户端凭据：请设置环境变量 MOTE_GEMINI_DESKTOP_CLIENT_ID / MOTE_GEMINI_DESKTOP_CLIENT_SECRET 或在数据目录放置 gemini_desktop_oauth.json，也可直接通过刷新令牌 / 本机扫描导入账号")
}

var (
	reGoogleClientID         = regexp.MustCompile(`\d{8,16}-[A-Za-z0-9_-]{6,80}\.apps\.googleusercontent\.com`)
	reReversedGoogleClientID = regexp.MustCompile(`com\.googleusercontent\.apps\.(\d{8,16}-[A-Za-z0-9_-]{6,80})`)
)

func probeMacOSBundleOAuthClient(homeDir string, isolated bool, customAppPath string) (oauthClientConfig, bool) {
	var bundles []string
	if clean := strings.TrimSpace(customAppPath); clean != "" {
		if idx := strings.Index(strings.ToLower(filepath.ToSlash(clean)), ".app"); idx > 0 {
			bundles = append(bundles, filepath.FromSlash(filepath.ToSlash(clean)[:idx+4]))
		}
	}
	if !isolated {
		bundles = append(bundles, "/Applications/Gemini.app", "/Applications/Google Gemini.app")
	}
	if strings.TrimSpace(homeDir) != "" {
		bundles = append(
			bundles,
			filepath.Join(homeDir, "Applications", "Gemini.app"),
			filepath.Join(homeDir, "Applications", "Google Gemini.app"),
		)
	}
	seen := make(map[string]struct{}, len(bundles))
	for _, b := range bundles {
		clean := filepath.Clean(b)
		if _, dup := seen[clean]; dup {
			continue
		}
		seen[clean] = struct{}{}
		plistCandidates := []string{
			filepath.Join(clean, "Contents", "Resources", "GoogleService-Info.plist"),
		}
		if matches, gErr := filepath.Glob(filepath.Join(clean, "Contents", "Resources", "*.bundle", "GoogleService-Info.plist")); gErr == nil {
			plistCandidates = append(plistCandidates, matches...)
		}
		if matches, gErr := filepath.Glob(filepath.Join(clean, "Contents", "PlugIns", "*", "Contents", "Resources", "GoogleService-Info.plist")); gErr == nil {
			plistCandidates = append(plistCandidates, matches...)
		}
		plistCandidates = append(plistCandidates, filepath.Join(clean, "Contents", "Info.plist"))
		for _, plistPath := range plistCandidates {
			if cid := extractGoogleServiceClientID(plistPath); cid != "" {
				return oauthClientConfig{ClientID: cid}, true
			}
		}
	}
	return oauthClientConfig{}, false
}

func extractGoogleServiceClientID(plistPath string) string {
	raw, err := os.ReadFile(plistPath)
	if err != nil {
		return ""
	}
	if cid := parseGoogleServicePlistXML(string(raw)); cid != "" {
		return cid
	}
	// Binary plist 回退：经 core/process 受控调用 /usr/libexec/PlistBuddy 读取 CLIENT_ID / GIDClientID / REVERSED_CLIENT_ID
	if runtime.GOOS == "darwin" {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		for _, expr := range []string{"Print :CLIENT_ID", "Print :GIDClientID", "Print :REVERSED_CLIENT_ID"} {
			if res, rErr := process.RunCaptured(ctx, process.CaptureOptions{
				Name:           "plistbuddy-gemini-oauth",
				Executable:     "/usr/libexec/PlistBuddy",
				Args:           []string{"-c", expr, plistPath},
				MaxOutputBytes: 4096,
			}); rErr == nil && res.ExitCode == 0 {
				if cid := normalizeClientIDCandidate(string(res.Stdout)); cid != "" {
					return cid
				}
			}
		}
	}
	return ""
}

func normalizeClientIDCandidate(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasSuffix(s, ".apps.googleusercontent.com") {
		return s
	}
	if strings.HasPrefix(s, "com.googleusercontent.apps.") {
		idPart := strings.TrimPrefix(s, "com.googleusercontent.apps.")
		if idPart != "" {
			return idPart + ".apps.googleusercontent.com"
		}
	}
	if m := reGoogleClientID.FindString(s); m != "" {
		return m
	}
	if m := reReversedGoogleClientID.FindStringSubmatch(s); len(m) == 2 && m[1] != "" {
		return m[1] + ".apps.googleusercontent.com"
	}
	return ""
}

func parseGoogleServicePlistXML(text string) string {
	for _, keyTag := range []string{"<key>CLIENT_ID</key>", "<key>GIDClientID</key>", "<key>REVERSED_CLIENT_ID</key>"} {
		if idx := strings.Index(text, keyTag); idx >= 0 {
			rest := text[idx+len(keyTag):]
			start := strings.Index(rest, "<string>")
			end := strings.Index(rest, "</string>")
			if start >= 0 && end > start+8 {
				if cid := normalizeClientIDCandidate(rest[start+8 : end]); cid != "" {
					return cid
				}
			}
		}
	}
	return normalizeClientIDCandidate(text)
}

func randomURLToken() (string, error) {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf[:]), nil
}

func (p *Plugin) StartOAuth(ctx context.Context, req spi.StartOAuthReq) (spi.OAuthSessionView, error) {
	oauthCfg, err := p.discoverOAuthClient(Credentials{})
	if err != nil {
		return spi.OAuthSessionView{}, err
	}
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
		LoginID:      loginID,
		State:        state,
		Verifier:     verifier,
		CallbackURL:  callbackURL,
		ClientID:     oauthCfg.ClientID,
		ClientSecret: oauthCfg.ClientSecret,
		TargetID:     strings.TrimSpace(req.ReauthAccountID),
		Server:       srv,
		Done:         done,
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
	form := url.Values{
		"code":          {code},
		"client_id":     {pend.ClientID},
		"redirect_uri":  {pend.CallbackURL},
		"grant_type":    {"authorization_code"},
		"code_verifier": {pend.Verifier},
	}
	if pend.ClientSecret != "" {
		form.Set("client_secret", pend.ClientSecret)
	}
	tok, err := p.exchangeOAuthToken(ctx, form)
	if err != nil {
		if p.svc.OAuth != nil {
			p.svc.OAuth.Finish(pend.LoginID, "failed", err.Error())
		}
		p.ClearPendingOAuth()
		return err
	}
	cmd, err := p.buildUpsertFromTokens(ctx, tok, Credentials{
		AccessToken:  tok.AccessToken,
		RefreshToken: tok.RefreshToken,
		IDToken:      tok.IDToken,
		ClientID:     pend.ClientID,
		ClientSecret: pend.ClientSecret,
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

func (p *Plugin) exchangeOAuthToken(ctx context.Context, form url.Values) (oauthTokenResponse, error) {
	tokenURL := spi.NonEmptyOr(strings.TrimSpace(p.TokenURL), googleTokenURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return oauthTokenResponse{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := http.DefaultClient
	if p.svc.Host != nil && p.svc.Host.HTTPClient() != nil {
		client = p.svc.Host.HTTPClient()
	}
	resp, err := client.Do(req)
	if err != nil {
		return oauthTokenResponse{}, fmt.Errorf("交换 Google OAuth Token 失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return oauthTokenResponse{}, fmt.Errorf("Google OAuth Token 接口返回 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out oauthTokenResponse
	if err := json.Unmarshal(body, &out); err != nil || strings.TrimSpace(out.AccessToken) == "" {
		return oauthTokenResponse{}, errors.New("解析 Google OAuth Token 响应失败")
	}
	return out, nil
}

func (p *Plugin) refreshAccessToken(ctx context.Context, creds Credentials) (oauthTokenResponse, error) {
	if strings.TrimSpace(creds.RefreshToken) == "" {
		return oauthTokenResponse{}, errors.New("缺少 refresh_token，无法续期")
	}
	cfg, err := p.discoverOAuthClient(creds)
	if err != nil {
		return oauthTokenResponse{}, err
	}
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {strings.TrimSpace(creds.RefreshToken)},
		"client_id":     {cfg.ClientID},
	}
	if cfg.ClientSecret != "" {
		form.Set("client_secret", cfg.ClientSecret)
	}
	return p.exchangeOAuthToken(ctx, form)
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
