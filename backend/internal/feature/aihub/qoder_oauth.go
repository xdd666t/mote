package aihub

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	qoderDevicePollPath    = "/api/v1/deviceToken/poll"
	qoderDeviceRefreshPath = "/api/v1/deviceToken/refresh"
	qoderUserInfoPath      = "/api/v1/userinfo"
	qoderUserStatusPath    = "/api/v3/user/status"
	qoderDataPolicyPath    = "/api/v2/config/getDataPolicy"
	qoderUserPlanPath      = "/api/v2/user/plan"
	qoderCreditUsagePath   = "/sash/api/v2/me/usage"
	qoderOAuthTimeout      = 10 * time.Minute
)

type qoderPendingOAuth struct {
	LoginID         string
	Channel         string
	Nonce           string
	Verifier        string
	OpenAPIBase     string
	ReauthAccountID string
	ExpiresAt       int64
}

type qoderPollTokenResp struct {
	Token                 string `json:"token"`
	RefreshToken          string `json:"refresh_token"`
	RefreshTokenAlt       string `json:"refreshToken"`
	UserID                string `json:"user_id"`
	UserIDAlt             string `json:"userId"`
	ExpiresAt             string `json:"expires_at"`
	ExpiresAtAlt          string `json:"expiresAt"`
	RefreshTokenExpiresAt string `json:"refresh_token_expires_at"`
}

func (r *Runtime) startQoderOAuth(ctx context.Context, channel, reauthAccountID string) (OAuthSessionView, error) {
	ch := normalizeQoderChannel(channel)
	loginID := "qd_oauth_" + randomHex(6)
	nonce := randomUUIDv4()
	verifier := randomBase64URL(32)
	challenge := pkceChallenge(verifier)
	authURL := buildQoderSignInURL(ch, nonce, challenge)
	openapiBase := r.qoderOpenAPIBase(ch)
	expiresAt := time.Now().Add(qoderOAuthTimeout).UnixMilli()

	pending := &qoderPendingOAuth{
		LoginID:         loginID,
		Channel:         ch,
		Nonce:           nonce,
		Verifier:        verifier,
		OpenAPIBase:     openapiBase,
		ReauthAccountID: strings.TrimSpace(reauthAccountID),
		ExpiresAt:       expiresAt,
	}
	view := OAuthSessionView{
		LoginID:   loginID,
		Platform:  PlatformQoder,
		Mode:      ch,
		Status:    "pending",
		AuthURL:   authURL,
		ExpiresAt: expiresAt,
	}
	oauthCtx := r.beginOAuthSession(view)
	r.oauthMu.Lock()
	r.qoderPending = pending
	r.oauthMu.Unlock()

	r.bgWG.Add(1)
	go func() {
		defer r.bgWG.Done()
		r.pollQoderOAuthLoop(oauthCtx, pending)
	}()
	_ = ctx
	return view, nil
}

func (r *Runtime) pollQoderOAuthLoop(ctx context.Context, pending *qoderPendingOAuth) {
	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if time.Now().UnixMilli() > pending.ExpiresAt {
				r.finishOAuthSession(pending.LoginID, "failed", "Qoder OAuth 授权超时，请重试")
				return
			}
			tok, done, err := r.pollQoderDeviceTokenOnce(ctx, pending)
			if err != nil {
				continue
			}
			if !done {
				continue
			}
			if cErr := r.finalizeQoderOAuth(ctx, pending, tok); cErr != nil {
				r.finishOAuthSession(pending.LoginID, "failed", cErr.Error())
				return
			}
			r.finishOAuthSession(pending.LoginID, "completed", "")
			return
		}
	}
}

func (r *Runtime) pollQoderDeviceTokenOnce(ctx context.Context, pending *qoderPendingOAuth) (qoderPollTokenResp, bool, error) {
	u, err := url.Parse(strings.TrimRight(pending.OpenAPIBase, "/") + qoderDevicePollPath)
	if err != nil {
		return qoderPollTokenResp{}, false, err
	}
	q := u.Query()
	q.Set("nonce", pending.Nonce)
	q.Set("verifier", pending.Verifier)
	q.Set("challenge_method", "S256")
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return qoderPollTokenResp{}, false, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := r.httpClient.Do(req)
	if err != nil {
		return qoderPollTokenResp{}, false, err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return qoderPollTokenResp{}, false, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return qoderPollTokenResp{}, false, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var parsed qoderPollTokenResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return qoderPollTokenResp{}, false, err
	}
	if strings.TrimSpace(parsed.Token) == "" {
		return qoderPollTokenResp{}, false, nil
	}
	return parsed, true, nil
}

func (r *Runtime) finalizeQoderOAuth(ctx context.Context, pending *qoderPendingOAuth, tok qoderPollTokenResp) error {
	accessTok := strings.TrimSpace(tok.Token)
	refreshTok := nonEmptyOr(tok.RefreshToken, tok.RefreshTokenAlt)
	expiresAt := parseQoderMillis(nonEmptyOr(tok.ExpiresAt, tok.ExpiresAtAlt))

	userInfo, _ := r.fetchQoderJSON(ctx, pending.OpenAPIBase, qoderUserInfoPath, accessTok, true)
	userStatus, statusErr := r.fetchQoderJSON(ctx, pending.OpenAPIBase, qoderUserStatusPath, accessTok, true)
	if statusErr != nil && userInfo == nil {
		return statusErr
	}
	_, _ = r.fetchQoderJSON(ctx, pending.OpenAPIBase, qoderDataPolicyPath+"?requestId="+randomUUIDv4(), accessTok, true)
	userPlan, _ := r.fetchQoderJSON(ctx, pending.OpenAPIBase, qoderUserPlanPath, accessTok, true)
	creditUsage, _ := r.fetchQoderJSON(ctx, pending.OpenAPIBase, qoderCreditUsagePath, accessTok, false)

	merged := map[string]any{}
	for k, v := range userInfo {
		merged[k] = v
	}
	for k, v := range userStatus {
		merged[k] = v
	}
	spec := qoderSpecForChannel(pending.Channel)
	merged["token"] = accessTok
	if refreshTok != "" {
		merged["refreshToken"] = refreshTok
	}
	if expiresAt > 0 {
		merged["expireTime"] = fmt.Sprintf("%d", expiresAt)
	}
	merged["login_source"] = spec.Marker

	uid := nonEmptyOr(firstString(merged, "id", "user_id"), nonEmptyOr(tok.UserID, tok.UserIDAlt))
	email := nonEmptyOr(firstString(merged, "email"), "unknown@qoder.local")
	name := firstString(merged, "name", "nickname")

	acc, err := r.upsertQoderAccount(ctx, qoderUpsertInput{
		Email:          strings.ToLower(strings.TrimSpace(email)),
		UserID:         uid,
		DisplayName:    name,
		Channel:        pending.Channel,
		ExpiresAt:      expiresAt,
		AccessToken:    accessTok,
		RefreshToken:   refreshTok,
		UserInfoRaw:    merged,
		UserPlanRaw:    userPlan,
		CreditUsageRaw: creditUsage,
	})
	if err != nil {
		return err
	}
	r.setActiveAccount(ctx, PlatformQoder, acc.ID)
	r.invalidateReconcileCache()
	return nil
}
