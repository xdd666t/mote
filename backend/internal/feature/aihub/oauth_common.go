package aihub

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

func (r *Runtime) StartOAuth(ctx context.Context, platformID, mode, reauthAccountID string) (OAuthSessionView, error) {
	return r.StartOAuthWithOptions(ctx, StartOAuthOptions{
		Platform:        platformID,
		Mode:            mode,
		ReauthAccountID: reauthAccountID,
	})
}

func (r *Runtime) StartOAuthWithOptions(ctx context.Context, opts StartOAuthOptions) (OAuthSessionView, error) {
	switch strings.ToLower(strings.TrimSpace(opts.Platform)) {
	case PlatformCodex:
		if strings.EqualFold(strings.TrimSpace(opts.Mode), "device") {
			return r.startCodexDeviceOAuth(ctx, opts.ReauthAccountID)
		}
		return r.startCodexBrowserOAuth(opts.ReauthAccountID)
	case PlatformAntigravity:
		return r.startAntigravityOAuth(opts.ReauthAccountID)
	case PlatformWorkBuddy:
		return r.startWorkBuddyOAuth(ctx, opts.ReauthAccountID)
	case PlatformTrae:
		return r.startTraeOAuth(ctx, opts.Variant, opts.ReauthAccountID)
	case PlatformQoder:
		return r.startQoderOAuth(ctx, opts.Channel, opts.ReauthAccountID)
	case PlatformKiro:
		return r.startKiroOAuth(ctx, opts)
	case PlatformCursor:
		return r.startCursorOAuth(ctx, opts.ReauthAccountID)
	default:
		return OAuthSessionView{}, fmt.Errorf("不支持的 OAuth 平台: %s", opts.Platform)
	}
}

func (r *Runtime) SubmitOAuthCallback(ctx context.Context, platformID, loginID, callbackURL string) (HubSnapshot, error) {
	var err error
	switch strings.ToLower(strings.TrimSpace(platformID)) {
	case PlatformCodex:
		err = r.submitCodexCallbackURL(ctx, loginID, callbackURL)
	case PlatformAntigravity:
		err = r.submitAntigravityCallbackURL(ctx, loginID, callbackURL)
	case PlatformTrae:
		err = r.submitTraeCallbackURL(ctx, loginID, callbackURL)
	case PlatformKiro:
		err = r.submitKiroCallbackURL(ctx, loginID, callbackURL)
	default:
		return r.Snapshot(), fmt.Errorf("平台 %s 不支持手动回调链接", platformID)
	}
	snap := r.Snapshot()
	r.broadcastSnapshot()
	return snap, err
}

func (r *Runtime) CancelOAuth(loginID string) HubSnapshot {
	r.oauthMu.Lock()
	if r.oauthSession != nil && (loginID == "" || r.oauthSession.LoginID == loginID) {
		if r.oauthCancel != nil {
			r.oauthCancel()
			r.oauthCancel = nil
		}
		r.oauthSession = nil
		r.codexPending = nil
		r.agPending = nil
		r.traePending = nil
		r.qoderPending = nil
		r.kiroPending = nil
		r.cursorPending = nil
	}
	r.oauthMu.Unlock()
	snap := r.Snapshot()
	r.broadcastSnapshot()
	return snap
}

func (r *Runtime) beginOAuthSession(view OAuthSessionView) context.Context {
	r.oauthMu.Lock()
	if r.oauthCancel != nil {
		r.oauthCancel()
	}
	ctx, cancel := context.WithCancel(r.bgCtx)
	r.oauthCancel = cancel
	cp := view
	r.oauthSession = &cp
	r.oauthMu.Unlock()
	r.broadcastSnapshot()
	return ctx
}

func (r *Runtime) finishOAuthSession(loginID, status, errMsg string) {
	r.finishOAuthSessionWithNotice(loginID, status, errMsg, "", "", "")
}

func (r *Runtime) finishOAuthSessionWithNotice(loginID, status, errMsg, warning, validationURL, callbackHint string) {
	r.oauthMu.Lock()
	if r.oauthSession != nil && r.oauthSession.LoginID == loginID {
		r.oauthSession.Status = status
		r.oauthSession.Error = errMsg
		r.oauthSession.Warning = warning
		r.oauthSession.ValidationURL = validationURL
		if callbackHint != "" || status == "completed" {
			r.oauthSession.CallbackHint = callbackHint
		}
		if status == "completed" {
			r.codexPending = nil
			r.agPending = nil
			r.traePending = nil
			r.qoderPending = nil
			r.kiroPending = nil
			r.cursorPending = nil
		}
	}
	r.oauthMu.Unlock()
	r.broadcastSnapshot()
}

func (r *Runtime) spawnLoopbackOAuthServer(
	ctx context.Context,
	listener net.Listener,
	callbackPath string,
	handler func(reqURL *url.URL) (string, error),
) {
	mux := http.NewServeMux()
	var once sync.Once
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	mux.HandleFunc(callbackPath, func(w http.ResponseWriter, req *http.Request) {
		label, err := handler(req.URL)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprintf(w, "<!doctype html><html><meta charset='utf-8'><body style='font-family:system-ui;padding:40px;text-align:center'><h2>授权未完成</h2><p>%s</p></body></html>", err.Error())
		} else {
			_, _ = fmt.Fprintf(w, "<!doctype html><html><meta charset='utf-8'><body style='font-family:system-ui;padding:40px;text-align:center'><h2>授权成功</h2><p>已导入账号 %s，可关闭此标签页返回 Mote。</p></body></html>", label)
		}
		once.Do(func() {
			go func() {
				time.Sleep(300 * time.Millisecond)
				_ = srv.Close()
			}()
		})
	})

	r.bgWG.Add(1)
	go func() {
		defer r.bgWG.Done()
		go func() {
			select {
			case <-ctx.Done():
				_ = srv.Close()
			case <-time.After(5 * time.Minute):
				_ = srv.Close()
			}
		}()
		_ = srv.Serve(listener)
	}()
}

func (r *Runtime) setActiveAccount(ctx context.Context, platformID, accountID string) {
	r.mu.Lock()
	if r.state.ActiveAccountIDs == nil {
		r.state.ActiveAccountIDs = map[string]string{}
	}
	r.state.ActiveAccountIDs[platformID] = accountID
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
}

func decodeJWTPayload(jwt string) map[string]any {
	parts := strings.Split(strings.TrimSpace(jwt), ".")
	if len(parts) < 2 {
		return nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		raw, err = base64.URLEncoding.DecodeString(parts[1])
		if err != nil {
			return nil
		}
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	return m
}

func randomBase64URL(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func extractJSONErrorCode(body []byte) string {
	var m map[string]any
	if json.Unmarshal(body, &m) != nil {
		return ""
	}
	if s, ok := m["error"].(string); ok && s != "" {
		return s
	}
	if obj, ok := m["error"].(map[string]any); ok {
		if c := firstString(obj, "code", "type"); c != "" {
			return c
		}
	}
	if obj, ok := m["detail"].(map[string]any); ok {
		if c := firstString(obj, "code"); c != "" {
			return c
		}
	}
	return firstString(m, "code")
}

func parseIntervalSeconds(v any, fallback int) int {
	switch n := v.(type) {
	case float64:
		if int(n) > 0 {
			return int(n)
		}
	case int:
		if n > 0 {
			return n
		}
	}
	return fallback
}

func parseISO8601Ms(raw string) int64 {
	if raw == "" {
		return 0
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t.UnixMilli()
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UnixMilli()
	}
	return 0
}

func randomUUIDv4() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func nonEmptyOr(primary, fallback string) string {
	if strings.TrimSpace(primary) != "" {
		return strings.TrimSpace(primary)
	}
	return fallback
}
