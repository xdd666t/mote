package antigravity

import (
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

	"mote/backend/internal/core/logging"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/oauth"
)

const (
	envAntigravityOAuthClientID     = "MOTE_ANTIGRAVITY_OAUTH_CLIENT_ID"
	envAntigravityOAuthClientSecret = "MOTE_ANTIGRAVITY_OAUTH_CLIENT_SECRET"
	agOAuthAuthURL                  = "https://accounts.google.com/o/oauth2/v2/auth"
	agNativeOAuthUA                 = "vscode/1.X.X (Antigravity/4.3.0)"
	agTokenSkewSeconds              = 900
)

func (d *Driver) resolveAntigravityOAuthClient() (string, string, error) {
	cand, err := d.resolveAntigravityOAuthCandidates()
	if err != nil {
		return "", "", err
	}
	return cand.ClientID, cand.Secrets[0], nil
}

type agPendingOAuth struct {
	LoginID         string
	State           string
	RedirectURI     string
	ReauthAccountID string
	ExpiresAt       int64
}

type agTokenResponse struct {
	AccessToken  string `json:"access_token"`
	ExpiresIn    int64  `json:"expires_in"`
	TokenType    string `json:"token_type"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	Scope        string `json:"scope"`
}

type agUserInfo struct {
	ID         string `json:"id"`
	Email      string `json:"email"`
	Name       string `json:"name"`
	GivenName  string `json:"given_name"`
	FamilyName string `json:"family_name"`
}

func (u agUserInfo) displayName() string {
	if strings.TrimSpace(u.Name) != "" {
		return strings.TrimSpace(u.Name)
	}
	full := strings.TrimSpace(u.GivenName + " " + u.FamilyName)
	return full
}

func (d *Driver) startAntigravityOAuth(reauthAccountID string) (model.OAuthSessionView, error) {
	clientID, _, err := d.resolveAntigravityOAuthClient()
	if err != nil {
		return model.OAuthSessionView{}, err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return model.OAuthSessionView{}, fmt.Errorf("无法创建 Antigravity OAuth 本地回调端口: %w", err)
	}
	addr := listener.Addr().(*net.TCPAddr)
	redirectURI := fmt.Sprintf("http://127.0.0.1:%d/oauth/callback", addr.Port)
	loginID := "ag_oauth_" + model.RandomHex(6)
	state := oauth.RandomBase64URL(24)

	scopes := strings.Join([]string{
		"openid",
		"https://www.googleapis.com/auth/cloud-platform",
		"https://www.googleapis.com/auth/userinfo.email",
		"https://www.googleapis.com/auth/userinfo.profile",
		"https://www.googleapis.com/auth/cclog",
		"https://www.googleapis.com/auth/experimentsandconfigs",
		"https://www.googleapis.com/auth/aicode",
	}, " ")

	q := url.Values{}
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("response_type", "code")
	q.Set("scope", scopes)
	q.Set("access_type", "offline")
	q.Set("prompt", "consent")
	q.Set("include_granted_scopes", "true")
	q.Set("state", state)
	authURL := agOAuthAuthURL + "?" + q.Encode()

	expiresAt := time.Now().Add(5 * time.Minute).UnixMilli()
	view := model.OAuthSessionView{
		Platform:        model.PlatformAntigravity,
		Mode:            "browser",
		LoginID:         loginID,
		AuthURL:         authURL,
		CallbackHint:    "请在浏览器完成 Google 账号授权，完成后将自动导入并刷新配额；也可手动粘贴回调链接。",
		ReauthAccountID: strings.TrimSpace(reauthAccountID),
		Status:          "pending",
		ExpiresAt:       expiresAt,
	}
	ctx := d.deps.Host.OAuthBegin(d.deps.Host.BackgroundContext(), view)
	d.oauthMu.Lock()
	d.pending = &agPendingOAuth{
		LoginID:         loginID,
		State:           state,
		RedirectURI:     redirectURI,
		ReauthAccountID: strings.TrimSpace(reauthAccountID),
		ExpiresAt:       expiresAt,
	}
	d.oauthMu.Unlock()

	oauth.SpawnLoopbackListener(d.deps.Host.BackgroundWG(), ctx, listener, "/oauth/callback", func(reqURL *url.URL) (string, error) {
		return d.handleAntigravityCallbackQuery(ctx, loginID, reqURL.Query())
	})
	return view, nil
}

func (d *Driver) handleAntigravityCallbackQuery(ctx context.Context, loginID string, q url.Values) (string, error) {
	if errParam := strings.TrimSpace(q.Get("error")); errParam != "" {
		msg := "Google 授权被取消或拒绝: " + errParam
		d.deps.Host.OAuthFinish(loginID, "failed", msg)
		return "", errors.New(msg)
	}
	code := strings.TrimSpace(q.Get("code"))
	gotState := strings.TrimSpace(q.Get("state"))
	if code == "" || gotState == "" {
		return "", errors.New("回调缺少 code 或 state")
	}

	d.oauthMu.Lock()
	pending := d.pending
	d.oauthMu.Unlock()
	if pending == nil || pending.LoginID != loginID {
		return "", errors.New("Antigravity OAuth 会话已失效，请重新发起")
	}
	if gotState != pending.State {
		return "", errors.New("回调 state 校验失败")
	}

	tok, err := d.exchangeAntigravityCode(ctx, code, pending.RedirectURI)
	if err != nil {
		d.deps.Host.OAuthFinish(loginID, "failed", logging.RedactSecrets(err.Error()))
		return "", err
	}
	userInfo, err := d.fetchAntigravityUserInfo(ctx, tok.AccessToken)
	if err != nil {
		d.deps.Host.OAuthFinish(loginID, "failed", logging.RedactSecrets(err.Error()))
		return "", err
	}
	acc, err := d.upsertAntigravityAccount(ctx, userInfo.Email, userInfo.displayName(), tok, pending.ReauthAccountID)
	if err != nil {
		d.deps.Host.OAuthFinish(loginID, "failed", logging.RedactSecrets(err.Error()))
		return "", err
	}
	refreshErr := d.refreshAntigravityAccount(ctx, acc.ID, true)
	after, _ := d.deps.Repo.FindAntigravityAccount(acc.ID)
	warning, validationURL, hint := buildAntigravityOAuthCompletionNotice(after, acc.Email, refreshErr)
	d.deps.Host.OAuthFinishWithNotice(loginID, "completed", "", warning, validationURL, hint)
	return acc.Email, nil
}

func buildAntigravityOAuthCompletionNotice(acc model.StoredAntigravityAccount, email string, refreshErr error) (warning, validationURL, hint string) {
	validationURL = strings.TrimSpace(acc.ValidationURL)
	reason := strings.ToUpper(strings.TrimSpace(acc.ErrorReason))
	switch {
	case reason == "VALIDATION_REQUIRED" || strings.Contains(acc.QuotaError, "Verify your account"):
		if validationURL != "" {
			warning = "OAuth 令牌已同步，但该账号仍受 Google Cloud Code 核验限制 (VALIDATION_REQUIRED)。重复授权无法解除，请先点击下方「去验证」完成核验后再刷新。"
		} else {
			warning = "OAuth 令牌已同步，但该账号仍受 Google Cloud Code 核验限制 (VALIDATION_REQUIRED)。重复授权无法解除，请先在官方 Antigravity 客户端或浏览器完成 Google 账号验证后再刷新。"
		}
		return warning, validationURL, ""
	case reason == "ACCOUNT_DISABLED":
		return "OAuth 令牌已同步，但该账号已被 Google 停用或受限 (ACCOUNT_DISABLED)，已自动熔断停刷。", "", ""
	case reason == "SUBSCRIPTION_REQUIRED":
		return "OAuth 令牌已同步，但该账号当前需要有效订阅才能使用 Antigravity (SUBSCRIPTION_REQUIRED)。", "", ""
	case refreshErr != nil:
		return "OAuth 令牌已同步，但立即刷新配额未成功：" + logging.RedactSecrets(refreshErr.Error()), validationURL, ""
	default:
		if strings.TrimSpace(email) != "" {
			return "", "", fmt.Sprintf("账号 %s 已完成同步并刷新配额。", email)
		}
		return "", "", "账号已完成同步并刷新配额。"
	}
}

func (d *Driver) submitAntigravityCallbackURL(ctx context.Context, loginID, rawURL string) error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return fmt.Errorf("回调链接格式无效: %w", err)
	}
	_, err = d.handleAntigravityCallbackQuery(ctx, loginID, parsed.Query())
	return err
}

func (d *Driver) exchangeAntigravityCode(ctx context.Context, code, redirectURI string) (agTokenResponse, error) {
	clientID, clientSecret, err := d.ensureVerifiedAntigravityOAuthClient(ctx)
	if err != nil {
		return agTokenResponse{}, err
	}
	form := url.Values{}
	form.Set("client_id", clientID)
	form.Set("client_secret", clientSecret)
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("grant_type", "authorization_code")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return agTokenResponse{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", agNativeOAuthUA)

	resp, err := d.deps.Host.HTTPClient().Do(req)
	if err != nil {
		return agTokenResponse{}, fmt.Errorf("Google Token 交换网络失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return agTokenResponse{}, fmt.Errorf("Google Token 交换失败 (HTTP %d)", resp.StatusCode)
	}
	var out agTokenResponse
	if err = json.Unmarshal(body, &out); err != nil {
		return agTokenResponse{}, fmt.Errorf("解析 Google Token 响应失败: %w", err)
	}
	if strings.TrimSpace(out.AccessToken) == "" {
		return agTokenResponse{}, errors.New("Google 未返回 access_token")
	}
	return out, nil
}

func (d *Driver) refreshAntigravityToken(ctx context.Context, refreshToken string) (agTokenResponse, string, error) {
	cand, err := d.resolveAntigravityOAuthCandidates()
	if err != nil {
		return agTokenResponse{}, "missing_oauth_config", err
	}
	// 当本机客户端存在多个候选密钥且尚未完成首次配对时，先通过 ensureVerifiedAntigravityOAuthClient
	// 在互斥锁下完成一次确定性配对并持久化缓存，避免并发刷新 20+ 账号时重复试错。
	secretsToTry := cand.Secrets
	if !cand.Verified && len(secretsToTry) > 1 {
		if _, verifiedSec, vErr := d.ensureVerifiedAntigravityOAuthClient(ctx); vErr == nil && verifiedSec != "" {
			ordered := make([]string, 0, len(secretsToTry))
			ordered = append(ordered, verifiedSec)
			for _, s := range secretsToTry {
				if s != verifiedSec {
					ordered = append(ordered, s)
				}
			}
			secretsToTry = ordered
		}
	}

	var lastErrCode string
	var lastErr error
	for _, clientSecret := range secretsToTry {
		form := url.Values{}
		form.Set("client_id", cand.ClientID)
		form.Set("client_secret", clientSecret)
		form.Set("refresh_token", refreshToken)
		form.Set("grant_type", "refresh_token")

		clientRejected := false
		for attempt := 0; attempt < 2; attempt++ {
			req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, d.TokenURL, strings.NewReader(form.Encode()))
			if reqErr != nil {
				return agTokenResponse{}, "", reqErr
			}
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("User-Agent", agNativeOAuthUA)

			resp, doErr := d.deps.Host.HTTPClient().Do(req)
			if doErr != nil {
				return agTokenResponse{}, "transport", fmt.Errorf("Google Token 刷新网络失败: %w", doErr)
			}
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
			resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				var out agTokenResponse
				if err = json.Unmarshal(body, &out); err != nil {
					return agTokenResponse{}, "", fmt.Errorf("解析 Google 刷新响应失败: %w", err)
				}
				if strings.TrimSpace(out.RefreshToken) == "" {
					out.RefreshToken = refreshToken
				}
				if !cand.Verified {
					d.lockVerifiedAntigravitySecret(cand.ClientID, clientSecret, cand.SourcePath, cand.SourceSize, cand.SourceModUnix)
				}
				return out, "", nil
			}
			errCode := strings.ToLower(oauth.ExtractJSONErrorCode(body))
			if errCode == "invalid_client" || errCode == "unauthorized_client" {
				lastErrCode = errCode
				lastErr = fmt.Errorf("Google Token 刷新失败 (HTTP %d, code=%s)", resp.StatusCode, errCode)
				clientRejected = true
				break
			}
			if !cand.Verified && errCode != "" {
				d.lockVerifiedAntigravitySecret(cand.ClientID, clientSecret, cand.SourcePath, cand.SourceSize, cand.SourceModUnix)
			}
			if attempt == 0 && errCode == "invalid_grant" {
				select {
				case <-ctx.Done():
					return agTokenResponse{}, errCode, ctx.Err()
				case <-time.After(500 * time.Millisecond):
				}
				continue
			}
			return agTokenResponse{}, errCode, fmt.Errorf("Google Token 刷新失败 (HTTP %d, code=%s)", resp.StatusCode, errCode)
		}
		if !clientRejected {
			break
		}
	}
	if lastErr != nil {
		return agTokenResponse{}, lastErrCode, lastErr
	}
	return agTokenResponse{}, "", errors.New("Google Token 刷新重试耗尽")
}

func (d *Driver) fetchAntigravityUserInfo(ctx context.Context, accessToken string) (agUserInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.UserURL, nil)
	if err != nil {
		return agUserInfo{}, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := d.deps.Host.HTTPClient().Do(req)
	if err != nil {
		return agUserInfo{}, fmt.Errorf("获取 Google 用户资料网络失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return agUserInfo{}, fmt.Errorf("获取 Google 用户资料失败 (HTTP %d)", resp.StatusCode)
	}
	var info agUserInfo
	if err = json.Unmarshal(body, &info); err != nil {
		return agUserInfo{}, fmt.Errorf("解析 Google 用户资料失败: %w", err)
	}
	if strings.TrimSpace(info.Email) == "" {
		return agUserInfo{}, errors.New("Google 用户资料缺少 email")
	}
	return info, nil
}

func (d *Driver) ensureAntigravityFreshToken(ctx context.Context, acc model.StoredAntigravityAccount) (string, string, string, int64, error) {
	ctx = d.deps.Host.WithAccountProxy(ctx, model.PlatformAntigravity, acc.ID)
	access := strings.TrimSpace(d.deps.Env.OpenSecret(acc.AccessTokenSealed))
	refresh := strings.TrimSpace(d.deps.Env.OpenSecret(acc.RefreshTokenSealed))
	idTok := strings.TrimSpace(d.deps.Env.OpenSecret(acc.IDTokenSealed))
	now := time.Now().Unix()

	if access != "" && acc.TokenExpirySec > now+agTokenSkewSeconds {
		return access, refresh, idTok, acc.TokenExpirySec, nil
	}
	if refresh == "" {
		if access != "" {
			return access, "", idTok, acc.TokenExpirySec, nil
		}
		return "", "", "", 0, fmt.Errorf("缺少 refresh_token，请重新授权")
	}

	tok, errCode, err := d.refreshAntigravityToken(ctx, refresh)
	if err != nil {
		if access != "" && acc.TokenExpirySec > now+30 && errCode != "invalid_grant" && errCode != "invalid_client" {
			return access, refresh, idTok, acc.TokenExpirySec, nil
		}
		return "", "", "", 0, err
	}
	if tok.IDToken == "" {
		tok.IDToken = idTok
	}
	updated, upErr := d.upsertAntigravityAccount(ctx, acc.Email, acc.DisplayName, tok, acc.ID)
	if upErr != nil {
		return tok.AccessToken, tok.RefreshToken, tok.IDToken, now + tok.ExpiresIn, nil
	}
	return tok.AccessToken, tok.RefreshToken, tok.IDToken, updated.TokenExpirySec, nil
}
