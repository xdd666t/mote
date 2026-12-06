package qoder

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/oauth"
	"mote/backend/internal/feature/aihub/providers"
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

func (d *Driver) startQoderOAuth(ctx context.Context, channel, reauthAccountID string) (model.OAuthSessionView, error) {
	ch := model.NormalizeQoderChannel(channel)
	loginID := "qd_oauth_" + model.RandomHex(6)
	nonce := model.RandomUUIDv4()
	verifier := oauth.RandomBase64URL(32)
	challenge := oauth.PKCEChallenge(verifier)
	authURL := buildQoderSignInURL(ch, nonce, challenge)
	openapiBase := d.qoderOpenAPIBase(ch)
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
	view := model.OAuthSessionView{
		LoginID:   loginID,
		Platform:  model.PlatformQoder,
		Mode:      ch,
		Status:    "pending",
		AuthURL:   authURL,
		ExpiresAt: expiresAt,
	}
	oauthCtx := d.deps.Host.OAuthBegin(d.deps.Host.BackgroundContext(), view)
	d.oauthMu.Lock()
	d.pending = pending
	d.oauthMu.Unlock()

	d.deps.Host.BackgroundWG().Add(1)
	go func() {
		defer d.deps.Host.BackgroundWG().Done()
		d.pollQoderOAuthLoop(oauthCtx, pending)
	}()
	_ = ctx
	return view, nil
}

func (d *Driver) pollQoderOAuthLoop(ctx context.Context, pending *qoderPendingOAuth) {
	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if time.Now().UnixMilli() > pending.ExpiresAt {
				d.deps.Host.OAuthFinish(pending.LoginID, "failed", "Qoder OAuth 授权超时，请重试")
				return
			}
			tok, done, err := d.pollQoderDeviceTokenOnce(ctx, pending)
			if err != nil {
				continue
			}
			if !done {
				continue
			}
			if cErr := d.finalizeQoderOAuth(ctx, pending, tok); cErr != nil {
				d.deps.Host.OAuthFinish(pending.LoginID, "failed", cErr.Error())
				return
			}
			d.deps.Host.OAuthFinish(pending.LoginID, "completed", "")
			return
		}
	}
}

func (d *Driver) pollQoderDeviceTokenOnce(ctx context.Context, pending *qoderPendingOAuth) (qoderPollTokenResp, bool, error) {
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
	resp, err := d.deps.Host.HTTPClient().Do(req)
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

func (d *Driver) finalizeQoderOAuth(ctx context.Context, pending *qoderPendingOAuth, tok qoderPollTokenResp) error {
	accessTok := strings.TrimSpace(tok.Token)
	refreshTok := model.NonEmptyOr(tok.RefreshToken, tok.RefreshTokenAlt)
	expiresAt := parseQoderMillis(model.NonEmptyOr(tok.ExpiresAt, tok.ExpiresAtAlt))

	userInfo, _ := d.fetchQoderJSON(ctx, pending.OpenAPIBase, qoderUserInfoPath, accessTok, true)
	userStatus, statusErr := d.fetchQoderJSON(ctx, pending.OpenAPIBase, qoderUserStatusPath, accessTok, true)
	if statusErr != nil && userInfo == nil {
		return statusErr
	}
	_, _ = d.fetchQoderJSON(ctx, pending.OpenAPIBase, qoderDataPolicyPath+"?requestId="+model.RandomUUIDv4(), accessTok, true)
	userPlan, _ := d.fetchQoderJSON(ctx, pending.OpenAPIBase, qoderUserPlanPath, accessTok, true)
	creditUsage, _ := d.fetchQoderJSON(ctx, pending.OpenAPIBase, qoderCreditUsagePath, accessTok, false)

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

	uid := model.NonEmptyOr(providers.FirstString(merged, "id", "user_id"), model.NonEmptyOr(tok.UserID, tok.UserIDAlt))
	email := model.NonEmptyOr(providers.FirstString(merged, "email"), "unknown@qoder.local")
	name := providers.FirstString(merged, "name", "nickname")

	acc, err := d.upsertQoderAccount(ctx, model.QoderUpsertInput{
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
	d.deps.Repo.SetActiveAccount(ctx, model.PlatformQoder, acc.ID)
	d.deps.Host.InvalidateReconcileCache()
	return nil
}
