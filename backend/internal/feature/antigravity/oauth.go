package antigravity

import (
	"bufio"
	"context"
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
	"mote/backend/internal/ai/oauth"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/logging"
)

const (
	envOAuthClientID      = "MOTE_ANTIGRAVITY_OAUTH_CLIENT_ID"
	envOAuthClientSecret  = "MOTE_ANTIGRAVITY_OAUTH_CLIENT_SECRET"
	googleAuthURL         = "https://accounts.google.com/o/oauth2/v2/auth"
	nativeOAuthUA         = "vscode/1.X.X (Antigravity/4.3.0)"
	tokenSkewSeconds      = 900
	discoveryCacheDocKey  = "oauth_discovery_v1"
	agAICodeScopeMarker   = "https://www.googleapis.com/auth/aicode"
)

var (
	reGoogleClientID     = regexp.MustCompile(`\d{10,15}-[a-z0-9]{20,40}\.apps\.googleusercontent\.com`)
	reGoogleClientSecret = regexp.MustCompile(`GOCSPX-[A-Za-z0-9_-]{28}`)
)

type pendingOAuth struct {
	LoginID, State, RedirectURI, ReauthAccountID string
	ExpiresAt                                    int64
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	Scope        string `json:"scope"`
}

type userInfo struct {
	Email      string `json:"email"`
	Name       string `json:"name"`
	GivenName  string `json:"given_name"`
	FamilyName string `json:"family_name"`
}

func (u userInfo) displayName() string {
	return spi.NonEmptyOr(strings.TrimSpace(u.Name), strings.TrimSpace(u.GivenName+" "+u.FamilyName))
}

type oauthCandidates struct {
	ClientID   string
	Secrets    []string
	Verified   bool
	SourcePath string
	SourceSize int64
	SourceMod  int64
}

func (p *Plugin) StartOAuth(ctx context.Context, req spi.StartOAuthReq) (spi.OAuthSessionView, error) {
	cand, err := p.resolveOAuthCandidates(ctx)
	if err != nil {
		return spi.OAuthSessionView{}, err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return spi.OAuthSessionView{}, fmt.Errorf("无法创建 Antigravity OAuth 本地回调端口: %w", err)
	}
	addr := listener.Addr().(*net.TCPAddr)
	redirectURI := fmt.Sprintf("http://127.0.0.1:%d/oauth/callback", addr.Port)
	loginID := "ag_oauth_" + spi.RandomHex(6)
	state := oauth.RandomBase64URL(24)

	scopes := strings.Join([]string{
		"openid",
		"https://www.googleapis.com/auth/cloud-platform",
		"https://www.googleapis.com/auth/userinfo.email",
		"https://www.googleapis.com/auth/userinfo.profile",
		"https://www.googleapis.com/auth/cclog",
		"https://www.googleapis.com/auth/experimentsandconfigs",
		agRequiredScope,
	}, " ")
	q := url.Values{}
	q.Set("client_id", cand.ClientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("response_type", "code")
	q.Set("scope", scopes)
	q.Set("access_type", "offline")
	q.Set("prompt", "consent")
	q.Set("include_granted_scopes", "true")
	q.Set("state", state)

	expiresAt := time.Now().Add(5 * time.Minute).UnixMilli()
	view := spi.OAuthSessionView{
		Platform: PlatformID, Mode: "browser", LoginID: loginID, AuthURL: googleAuthURL + "?" + q.Encode(),
		CallbackHint:    "请在浏览器完成 Google 授权，完成后将自动同步并刷新配额；也可粘贴回调链接。",
		ReauthAccountID: strings.TrimSpace(req.ReauthAccountID), Status: "pending", ExpiresAt: expiresAt,
	}
	sessCtx := p.svc.OAuth.Begin(p.svc.Events.BackgroundContext(), view)
	p.oauthMu.Lock()
	p.pending = &pendingOAuth{LoginID: loginID, State: state, RedirectURI: redirectURI, ReauthAccountID: strings.TrimSpace(req.ReauthAccountID), ExpiresAt: expiresAt}
	p.oauthMu.Unlock()
	oauth.SpawnLoopbackListener(p.svc.Events.BackgroundWG(), sessCtx, listener, "/oauth/callback", func(reqURL *url.URL) (string, error) {
		return p.handleCallbackQuery(sessCtx, loginID, reqURL.Query())
	})
	return view, nil
}

func (p *Plugin) SubmitOAuthCallback(ctx context.Context, loginID, callbackURL string) error {
	parsed, err := url.Parse(strings.TrimSpace(callbackURL))
	if err != nil {
		return fmt.Errorf("回调链接格式无效: %w", err)
	}
	_, err = p.handleCallbackQuery(ctx, loginID, parsed.Query())
	return err
}

func (p *Plugin) ClearPendingOAuth() {
	p.oauthMu.Lock()
	p.pending = nil
	p.oauthMu.Unlock()
}

func (p *Plugin) handleCallbackQuery(ctx context.Context, loginID string, q url.Values) (string, error) {
	if errParam := strings.TrimSpace(q.Get("error")); errParam != "" {
		msg := "Google 授权被取消或拒绝: " + errParam
		p.svc.OAuth.Finish(loginID, "failed", msg)
		return "", errors.New(msg)
	}
	code, gotState := strings.TrimSpace(q.Get("code")), strings.TrimSpace(q.Get("state"))
	if code == "" || gotState == "" {
		return "", errors.New("回调缺少 code 或 state")
	}
	p.oauthMu.Lock()
	pending := p.pending
	p.oauthMu.Unlock()
	if pending == nil || pending.LoginID != loginID || gotState != pending.State {
		return "", errors.New("Antigravity OAuth 会话无效或 state 校验失败")
	}
	tok, err := p.exchangeCode(ctx, code, pending.RedirectURI)
	if err != nil {
		p.svc.OAuth.Finish(loginID, "failed", logging.RedactSecrets(err.Error()))
		return "", err
	}
	ui, err := p.fetchUserInfo(ctx, tok.AccessToken)
	if err != nil {
		p.svc.OAuth.Finish(loginID, "failed", logging.RedactSecrets(err.Error()))
		return "", err
	}
	acc, _, err := p.svc.Store.UpsertAccount(ctx, p.buildOAuthUpsertCmd(ui.Email, ui.displayName(), tok, pending.ReauthAccountID))
	if err != nil {
		p.svc.OAuth.Finish(loginID, "failed", logging.RedactSecrets(err.Error()))
		return "", err
	}
	refErr := p.svc.Events.TriggerRefreshAccount(ctx, PlatformID, acc.ID, true)
	after, _, _ := p.svc.Store.GetAccount(ctx, acc.ID)
	afterPl := decodePayload(after)
	warn := ""
	if afterPl.ErrorReason == "VALIDATION_REQUIRED" {
		warn = "OAuth 令牌已同步，但账号受 Google 验证限制 (VALIDATION_REQUIRED)，请点击验证链接完成核验。"
	} else if refErr != nil {
		warn = "OAuth 令牌已同步，但立即刷新配额未成功：" + logging.RedactSecrets(refErr.Error())
	}
	p.svc.OAuth.FinishWithNotice(loginID, "completed", "", warn, afterPl.ValidationURL, fmt.Sprintf("账号 %s 已完成同步。", acc.Identity))
	return acc.Identity, nil
}

func (p *Plugin) exchangeCode(ctx context.Context, code, redirectURI string) (tokenResponse, error) {
	cand, err := p.resolveOAuthCandidates(ctx)
	if err != nil {
		return tokenResponse{}, err
	}
	var lastErr error
	for _, sec := range cand.Secrets {
		form := url.Values{}
		form.Set("client_id", cand.ClientID)
		form.Set("client_secret", sec)
		form.Set("code", code)
		form.Set("redirect_uri", redirectURI)
		form.Set("grant_type", "authorization_code")
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, p.TokenURL, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("User-Agent", nativeOAuthUA)
		resp, doErr := p.svc.Host.HTTPClient().Do(req)
		if doErr != nil {
			return tokenResponse{}, doErr
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
		resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			var out tokenResponse
			if json.Unmarshal(body, &out) == nil && out.AccessToken != "" {
				p.lockVerifiedSecret(ctx, cand.ClientID, sec, cand.SourcePath, cand.SourceSize, cand.SourceMod)
				return out, nil
			}
		}
		lastErr = fmt.Errorf("Google Token 交换失败 (HTTP %d)", resp.StatusCode)
	}
	return tokenResponse{}, lastErr
}

func (p *Plugin) refreshToken(ctx context.Context, refreshTok string) (tokenResponse, string, error) {
	cand, err := p.resolveOAuthCandidates(ctx)
	if err != nil {
		return tokenResponse{}, "missing_oauth_config", err
	}
	var lastCode string
	var lastErr error
	for _, sec := range cand.Secrets {
		form := url.Values{}
		form.Set("client_id", cand.ClientID)
		form.Set("client_secret", sec)
		form.Set("refresh_token", refreshTok)
		form.Set("grant_type", "refresh_token")
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, p.TokenURL, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("User-Agent", nativeOAuthUA)
		resp, doErr := p.svc.Host.HTTPClient().Do(req)
		if doErr != nil {
			return tokenResponse{}, "transport", doErr
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
		resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			var out tokenResponse
			if json.Unmarshal(body, &out) == nil && out.AccessToken != "" {
				out.RefreshToken = spi.NonEmptyOr(strings.TrimSpace(out.RefreshToken), refreshTok)
				if !cand.Verified {
					p.lockVerifiedSecret(ctx, cand.ClientID, sec, cand.SourcePath, cand.SourceSize, cand.SourceMod)
				}
				return out, "", nil
			}
		}
		code := strings.ToLower(oauth.ExtractJSONErrorCode(body))
		lastCode = code
		lastErr = fmt.Errorf("Google Token 刷新失败 (HTTP %d, code=%s)", resp.StatusCode, code)
		if code != "invalid_client" && code != "unauthorized_client" {
			return tokenResponse{}, code, lastErr
		}
	}
	return tokenResponse{}, lastCode, lastErr
}

func (p *Plugin) ensureFreshToken(ctx context.Context, acc spi.StoredAccount, pl Payload, creds Credentials) (string, string, string, int64, error) {
	if creds.AccessToken != "" && pl.TokenExpirySec > time.Now().Unix()+tokenSkewSeconds {
		return creds.AccessToken, creds.RefreshToken, creds.IDToken, pl.TokenExpirySec, nil
	}
	if creds.RefreshToken == "" {
		return "", "", "", 0, errors.New("缺少有效 refresh_token")
	}
	tok, _, err := p.refreshToken(ctx, creds.RefreshToken)
	if err != nil {
		return "", "", "", 0, err
	}
	expSec := time.Now().Unix() + tok.ExpiresIn
	if tok.ExpiresIn <= 0 {
		expSec = time.Now().Unix() + 3600
	}
	creds.AccessToken = tok.AccessToken
	creds.RefreshToken = spi.NonEmptyOr(tok.RefreshToken, creds.RefreshToken)
	creds.IDToken = spi.NonEmptyOr(tok.IDToken, creds.IDToken)
	pl.TokenExpirySec = expSec
	sealed := p.sealCredentials(creds)
	_, _ = p.svc.Store.ApplyAccountMutation(ctx, acc.ID, spi.AccountMutation{
		CredentialsSealed: &sealed, Payload: hostenv.MustMarshalJSON(pl),
	})
	return creds.AccessToken, creds.RefreshToken, creds.IDToken, expSec, nil
}

func (p *Plugin) fetchUserInfo(ctx context.Context, accessToken string) (userInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.UserURL, nil)
	if err != nil {
		return userInfo{}, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := p.svc.Host.HTTPClient().Do(req)
	if err != nil {
		return userInfo{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return userInfo{}, fmt.Errorf("获取 Google 用户资料失败 (HTTP %d)", resp.StatusCode)
	}
	var ui userInfo
	if err = json.Unmarshal(body, &ui); err != nil || strings.TrimSpace(ui.Email) == "" {
		return userInfo{}, errors.New("Google 用户资料缺少 email")
	}
	return ui, nil
}

// --- 本机 OAuth Client 自动发现与密文持久化缓存 ---

func (p *Plugin) installRoots(ctx context.Context) []string {
	seen := make(map[string]struct{})
	var roots []string
	add := func(dir string) {
		c := filepath.Clean(strings.TrimSpace(dir))
		if c == "" || c == "." {
			return
		}
		k := strings.ToLower(c)
		if _, dup := seen[k]; dup {
			return
		}
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			seen[k] = struct{}{}
			roots = append(roots, c)
		}
	}
	if p.svc.Store != nil {
		gs := p.svc.Store.GetGlobalSettings(ctx)
		for _, k := range []string{PlatformID, "antigravity_ide"} {
			if exe := strings.TrimSpace(gs.CustomClientPaths[k]); exe != "" {
				add(filepath.Dir(exe))
				add(filepath.Dir(filepath.Dir(exe)))
			}
		}
	}
	if p.svc.Host != nil && runtime.GOOS == "windows" {
		local := p.svc.Host.LocalAppDir()
		add(filepath.Join(local, "Programs", "Antigravity"))
		add(filepath.Join(local, "Antigravity"))
		add(filepath.Join(local, "Programs", "Antigravity IDE"))
		if !p.svc.Host.IsolatedHost() {
			if pf := os.Getenv("PROGRAMFILES"); pf != "" {
				add(filepath.Join(pf, "Antigravity"))
			}
		}
	}
	return roots
}

func (p *Plugin) resolveOAuthCandidates(ctx context.Context) (oauthCandidates, error) {
	if p.OAuthClientID != "" && p.OAuthClientSecret != "" {
		return oauthCandidates{ClientID: p.OAuthClientID, Secrets: []string{p.OAuthClientSecret}, Verified: true}, nil
	}
	if p.svc.Host != nil && !p.svc.Host.IsolatedHost() {
		if id, sec := strings.TrimSpace(os.Getenv(envOAuthClientID)), strings.TrimSpace(os.Getenv(envOAuthClientSecret)); id != "" && sec != "" {
			return oauthCandidates{ClientID: id, Secrets: []string{sec}, Verified: true}, nil
		}
	}
	if p.svc.Host != nil {
		var ext struct {
			ClientID     string `json:"client_id"`
			ClientSecret string `json:"client_secret"`
		}
		if oauth.ReadExternalOAuthClientsSection(p.svc.Host.Paths().DataDir, PlatformID, &ext) && ext.ClientID != "" && ext.ClientSecret != "" {
			return oauthCandidates{ClientID: ext.ClientID, Secrets: []string{ext.ClientSecret}, Verified: true}, nil
		}
	}

	p.oauthDiscoveryMu.Lock()
	defer p.oauthDiscoveryMu.Unlock()
	if p.discoveredID != "" && len(p.discoveredSecrets) > 0 {
		return oauthCandidates{ClientID: p.discoveredID, Secrets: append([]string(nil), p.discoveredSecrets...), Verified: p.discoveredVerified, SourcePath: p.discoveredSrcPath, SourceSize: p.discoveredSrcSize, SourceMod: p.discoveredSrcMod}, nil
	}
	if p.svc.Store != nil {
		if raw, ok, _ := p.svc.Store.GetRawDocument(ctx, discoveryCacheDocKey); ok && raw != "" {
			var doc struct {
				CIDSealed, SecSealed, SrcPath string
				SrcSize, SrcMod               int64
			}
			if json.Unmarshal([]byte(raw), &doc) == nil {
				cid := strings.TrimSpace(p.svc.Host.OpenSecret(doc.CIDSealed))
				sec := strings.TrimSpace(p.svc.Host.OpenSecret(doc.SecSealed))
				if cid != "" && sec != "" && doc.SrcPath != "" {
					if st, err := os.Stat(doc.SrcPath); err == nil && st.Size() == doc.SrcSize && st.ModTime().Unix() == doc.SrcMod {
						p.discoveredID, p.discoveredSecrets, p.discoveredVerified = cid, []string{sec}, true
						p.discoveredSrcPath, p.discoveredSrcSize, p.discoveredSrcMod = doc.SrcPath, doc.SrcSize, doc.SrcMod
						return oauthCandidates{ClientID: cid, Secrets: []string{sec}, Verified: true, SourcePath: doc.SrcPath, SourceSize: doc.SrcSize, SourceMod: doc.SrcMod}, nil
					}
				}
			}
		}
	}

	var preferredCID, fallbackCID, srcPath string
	var secrets []string
	var srcSize, srcMod int64
	for _, root := range p.installRoots(ctx) {
		for _, res := range []string{filepath.Join(root, "resources"), root} {
			if preferredCID == "" {
				if asar := filepath.Join(res, "app.asar"); hostenv.FileExistsRegular(asar) {
					preferredCID = extractClientIDFromAsar(asar)
				}
			}
			for _, rel := range []string{
				filepath.Join("bin", "language_server.exe"),
				filepath.Join("app", "extensions", "antigravity", "bin", "language_server_windows_x64.exe"),
			} {
				lp := filepath.Join(res, rel)
				if !hostenv.FileExistsRegular(lp) {
					continue
				}
				cids, secs, sz, mod := scanBinaryForOAuth(lp)
				if fallbackCID == "" && len(cids) > 0 {
					fallbackCID = cids[0]
				}
				if len(secs) > 0 {
					secrets, srcPath, srcSize, srcMod = secs, lp, sz, mod
					break
				}
			}
		}
	}
	cid := spi.NonEmptyOr(preferredCID, fallbackCID)
	if cid == "" || len(secrets) == 0 {
		return oauthCandidates{}, fmt.Errorf("未自动发现本机 Antigravity 客户端 OAuth 配置，请安装官方客户端或配置 %s", oauth.ExternalOAuthClientsFileName)
	}
	p.discoveredID, p.discoveredSecrets, p.discoveredVerified = cid, secrets, len(secrets) == 1
	p.discoveredSrcPath, p.discoveredSrcSize, p.discoveredSrcMod = srcPath, srcSize, srcMod
	return oauthCandidates{ClientID: cid, Secrets: secrets, Verified: p.discoveredVerified, SourcePath: srcPath, SourceSize: srcSize, SourceMod: srcMod}, nil
}

func (p *Plugin) lockVerifiedSecret(ctx context.Context, cid, sec, srcPath string, srcSize, srcMod int64) {
	p.oauthDiscoveryMu.Lock()
	p.discoveredID, p.discoveredSecrets, p.discoveredVerified = cid, []string{sec}, true
	p.oauthDiscoveryMu.Unlock()
	if p.svc.Store != nil && p.svc.Host != nil && srcPath != "" {
		cidS, _ := p.svc.Host.SealSecret(cid)
		secS, _ := p.svc.Host.SealSecret(sec)
		raw, _ := json.Marshal(map[string]any{"CIDSealed": cidS, "SecSealed": secS, "SrcPath": srcPath, "SrcSize": srcSize, "SrcMod": srcMod})
		_ = p.svc.Store.PutRawDocument(ctx, discoveryCacheDocKey, string(raw))
	}
}

func extractClientIDFromAsar(path string) string {
	st, err := os.Stat(path)
	if err != nil || st.Size() <= 0 || st.Size() > 32<<20 {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	locs := reGoogleClientID.FindAllIndex(data, 64)
	if len(locs) == 0 {
		return ""
	}
	marker := strings.Index(string(data), agAICodeScopeMarker)
	if marker < 0 {
		return string(data[locs[0][0]:locs[0][1]])
	}
	bestIdx, bestDist := 0, 1<<30
	for i, loc := range locs {
		d := marker - loc[1]
		if d < 0 {
			d = -d + 4096
		}
		if d < bestDist {
			bestDist, bestIdx = d, i
		}
	}
	return string(data[locs[bestIdx][0]:locs[bestIdx][1]])
}

func scanBinaryForOAuth(path string) (cids, secs []string, sz, mod int64) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, 0, 0
	}
	defer f.Close()
	if st, sErr := f.Stat(); sErr == nil {
		sz, mod = st.Size(), st.ModTime().Unix()
	}
	seenC, seenS := map[string]bool{}, map[string]bool{}
	buf := make([]byte, 1<<20)
	var tail []byte
	r := bufio.NewReaderSize(f, 1<<20)
	for {
		n, rErr := r.Read(buf)
		if n > 0 {
			win := append(append([]byte(nil), tail...), buf[:n]...)
			for _, m := range reGoogleClientID.FindAll(win, 32) {
				if s := string(m); !seenC[s] {
					seenC[s] = true
					cids = append(cids, s)
				}
			}
			for _, m := range reGoogleClientSecret.FindAll(win, 32) {
				if s := string(m); !seenS[s] {
					seenS[s] = true
					secs = append(secs, s)
				}
			}
			if len(win) > 512 {
				tail = append(tail[:0], win[len(win)-512:]...)
			} else {
				tail = append(tail[:0], win...)
			}
		}
		if rErr != nil {
			break
		}
	}
	return
}
