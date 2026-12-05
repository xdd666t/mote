package aihub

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

func (r *Runtime) cursorAPIBase() string {
	if r.cursorAPIBaseURL != "" {
		return strings.TrimRight(r.cursorAPIBaseURL, "/")
	}
	return cursorDefaultAPIBase
}

func (r *Runtime) cursorWebBase() string {
	if r.cursorWebBaseURL != "" {
		return strings.TrimRight(r.cursorWebBaseURL, "/")
	}
	return cursorDefaultWebBase
}

func (r *Runtime) startCursorOAuth(ctx context.Context, reauthAccountID string) (OAuthSessionView, error) {
	verifier := randomBase64URL(32)
	challenge := pkceChallenge(verifier)
	loginUUID := randomUUIDv4()
	authURL := fmt.Sprintf("%s/loginDeepControl?challenge=%s&uuid=%s&mode=login", r.cursorWebBase(), challenge, loginUUID)
	expiresAt := time.Now().Add(cursorOAuthTimeout).UnixMilli()

	pending := &cursorPendingOAuth{
		LoginID:         loginUUID,
		UUID:            loginUUID,
		CodeVerifier:    verifier,
		ReauthAccountID: strings.TrimSpace(reauthAccountID),
		ExpiresAt:       expiresAt,
	}
	view := OAuthSessionView{
		LoginID:   loginUUID,
		Platform:  PlatformCursor,
		Mode:      "browser",
		Status:    "pending",
		AuthURL:   authURL,
		ExpiresAt: expiresAt,
	}
	oauthCtx := r.beginOAuthSession(view)
	r.oauthMu.Lock()
	r.cursorPending = pending
	r.oauthMu.Unlock()

	r.bgWG.Add(1)
	go func() {
		defer r.bgWG.Done()
		r.pollCursorOAuthLoop(oauthCtx, pending)
	}()
	_ = ctx
	return view, nil
}

func (r *Runtime) pollCursorOAuthLoop(ctx context.Context, pending *cursorPendingOAuth) {
	reqBody, _ := json.Marshal(map[string]string{
		"uuid":     pending.UUID,
		"verifier": pending.CodeVerifier,
	})
	endpoint := r.cursorAPIBase() + "/auth/poll"
	delay := cursorPollInterval

	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		if time.Now().UnixMilli() > pending.ExpiresAt {
			r.finishOAuthSession(pending.LoginID, "failed", "Cursor OAuth 授权已过期，请重试")
			return
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
		if err != nil {
			continue
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Content-Type", "application/json")
		resp, err := r.httpClient.Do(req)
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
			r.finishOAuthSession(pending.LoginID, "failed", fmt.Sprintf("Cursor 授权轮询失败 (HTTP %d)", resp.StatusCode))
			return
		}
		in, parseErr := parseCursorPollResponse(raw)
		if parseErr != nil {
			r.finishOAuthSession(pending.LoginID, "failed", parseErr.Error())
			return
		}
		acc, upErr := r.upsertCursorAccount(ctx, in)
		if upErr != nil {
			r.finishOAuthSession(pending.LoginID, "failed", upErr.Error())
			return
		}
		r.setActiveAccount(ctx, PlatformCursor, acc.ID)
		_ = r.refreshCursorAccount(ctx, acc.ID)
		r.finishOAuthSession(pending.LoginID, "completed", "")
		return
	}
}

// parseCursorPollResponse 严格阻断 DPoP 设备绑定会话（token_type=DPoP 或 session_rt_ 前缀）。
func parseCursorPollResponse(raw []byte) (cursorUpsertInput, error) {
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
		return cursorUpsertInput{}, fmt.Errorf("解析 Cursor 授权响应失败: %w", err)
	}
	tokType := nonEmptyOr(parsed.TokenType, parsed.TokenTypeAlt)
	rt := nonEmptyOr(parsed.RefreshToken, parsed.RefreshTokenAlt)
	if strings.EqualFold(tokType, "DPoP") || strings.HasPrefix(rt, "session_rt_") {
		return cursorUpsertInput{}, errors.New("CURSOR_OAUTH_DEVICE_BOUND: Cursor 返回了设备绑定 DPoP 令牌，请改用「从本地导入」")
	}
	at := nonEmptyOr(parsed.AccessToken, parsed.AccessTokenAlt)
	if at == "" || rt == "" {
		return cursorUpsertInput{}, errors.New("Cursor 授权响应缺少 accessToken 或 refreshToken")
	}
	authID := nonEmptyOr(parsed.AuthID, parsed.AuthIDAlt)
	email := ""
	if strings.Contains(authID, "@") {
		email = strings.ToLower(authID)
	}
	return cursorUpsertInput{
		Email:        nonEmptyOr(email, "unknown@cursor.local"),
		AuthID:       nonEmptyOr(authID, extractCursorAuthIDFromJWT(at)),
		AccessToken:  at,
		RefreshToken: rt,
		AuthRaw: map[string]any{
			"accessToken":  at,
			"refreshToken": rt,
			"authId":       authID,
		},
	}, nil
}
