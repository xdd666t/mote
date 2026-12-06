package cursor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/oauth"
)

const (
	cursorDefaultWebBase  = "https://cursor.com"
	cursorDefaultAPIBase  = "https://api2.cursor.sh"
	cursorOAuthClientID   = "KbZUR41cY7W6zRSdpSUJ7I7mLYBKOCmB"
	cursorOAuthTimeout    = 5 * time.Minute
	cursorPollInterval    = 2 * time.Second
)

type cursorPendingOAuth struct {
	LoginID         string
	UUID            string
	CodeVerifier    string
	ReauthAccountID string
	ExpiresAt       int64
}

func (d *Driver) cursorAPIBase() string {
	if d.APIBaseURL != "" {
		return strings.TrimRight(d.APIBaseURL, "/")
	}
	return cursorDefaultAPIBase
}

func (d *Driver) cursorWebBase() string {
	if d.WebBaseURL != "" {
		return strings.TrimRight(d.WebBaseURL, "/")
	}
	return cursorDefaultWebBase
}

func (d *Driver) startCursorOAuth(ctx context.Context, reauthAccountID string) (model.OAuthSessionView, error) {
	verifier := oauth.RandomBase64URL(32)
	challenge := oauth.PKCEChallenge(verifier)
	loginUUID := model.RandomUUIDv4()
	authURL := fmt.Sprintf("%s/loginDeepControl?challenge=%s&uuid=%s&mode=login", d.cursorWebBase(), challenge, loginUUID)
	expiresAt := time.Now().Add(cursorOAuthTimeout).UnixMilli()

	pending := &cursorPendingOAuth{
		LoginID:         loginUUID,
		UUID:            loginUUID,
		CodeVerifier:    verifier,
		ReauthAccountID: strings.TrimSpace(reauthAccountID),
		ExpiresAt:       expiresAt,
	}
	view := model.OAuthSessionView{
		LoginID:   loginUUID,
		Platform:  model.PlatformCursor,
		Mode:      "browser",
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
		d.pollCursorOAuthLoop(oauthCtx, pending)
	}()
	_ = ctx
	return view, nil
}

func (d *Driver) pollCursorOAuthLoop(ctx context.Context, pending *cursorPendingOAuth) {
	reqBody, _ := json.Marshal(map[string]string{
		"uuid":     pending.UUID,
		"verifier": pending.CodeVerifier,
	})
	endpoint := d.cursorAPIBase() + "/auth/poll"
	delay := cursorPollInterval

	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		if time.Now().UnixMilli() > pending.ExpiresAt {
			d.deps.Host.OAuthFinish(pending.LoginID, "failed", "Cursor OAuth 授权已过期，请重试")
			return
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
		if err != nil {
			continue
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Content-Type", "application/json")
		resp, err := d.deps.Host.HTTPClient().Do(req)
		if err != nil {
			delay = cursorPollInterval * 2
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()

		if resp.StatusCode == http.StatusNotFound {
			delay = cursorPollInterval
			continue
		}
		if resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests {
			delay = cursorPollInterval * 2
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			d.deps.Host.OAuthFinish(pending.LoginID, "failed", fmt.Sprintf("Cursor 授权轮询失败 (HTTP %d)", resp.StatusCode))
			return
		}
		in, parseErr := parseCursorPollResponse(raw)
		if parseErr != nil {
			d.deps.Host.OAuthFinish(pending.LoginID, "failed", parseErr.Error())
			return
		}
		acc, upErr := d.upsertCursorAccount(ctx, in)
		if upErr != nil {
			d.deps.Host.OAuthFinish(pending.LoginID, "failed", upErr.Error())
			return
		}
		d.deps.Repo.SetActiveAccount(ctx, model.PlatformCursor, acc.ID)
		_ = d.refreshCursorAccount(ctx, acc.ID)
		d.deps.Host.OAuthFinish(pending.LoginID, "completed", "")
		return
	}
}

// parseCursorPollResponse 严格阻断 DPoP 设备绑定会话（token_type=DPoP 或 session_rt_ 前缀）。
func parseCursorPollResponse(raw []byte) (model.CursorUpsertInput, error) {
	var parsed struct {
		AccessToken     string `json:"accessToken"`
		AccessTokenAlt  string `json:"access_token"`
		RefreshToken    string `json:"refreshToken"`
		RefreshTokenAlt string `json:"refresh_token"`
		AuthID          string `json:"authId"`
		AuthIDAlt       string `json:"auth_id"`
		TokenType       string `json:"tokenType"`
		TokenTypeAlt    string `json:"token_type"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return model.CursorUpsertInput{}, fmt.Errorf("解析 Cursor 授权响应失败: %w", err)
	}
	tokType := model.NonEmptyOr(parsed.TokenType, parsed.TokenTypeAlt)
	rt := model.NonEmptyOr(parsed.RefreshToken, parsed.RefreshTokenAlt)
	if strings.EqualFold(tokType, "DPoP") || strings.HasPrefix(rt, "session_rt_") {
		return model.CursorUpsertInput{}, errors.New("CURSOR_OAUTH_DEVICE_BOUND: Cursor 返回了设备绑定 DPoP 令牌，请改用「从本地导入」")
	}
	at := model.NonEmptyOr(parsed.AccessToken, parsed.AccessTokenAlt)
	if at == "" || rt == "" {
		return model.CursorUpsertInput{}, errors.New("Cursor 授权响应缺少 accessToken 或 refreshToken")
	}
	authID := model.NonEmptyOr(parsed.AuthID, parsed.AuthIDAlt)
	email := ""
	if strings.Contains(authID, "@") {
		email = strings.ToLower(authID)
	}
	return model.CursorUpsertInput{
		Email:        model.NonEmptyOr(email, "unknown@cursor.local"),
		AuthID:       model.NonEmptyOr(authID, extractCursorAuthIDFromJWT(at)),
		AccessToken:  at,
		RefreshToken: rt,
		AuthRaw: map[string]any{
			"accessToken":  at,
			"refreshToken": rt,
			"authId":       authID,
		},
	}, nil
}
