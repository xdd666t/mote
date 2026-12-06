package aihub

import (
	"context"
	"fmt"
	"strings"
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
		return r.providers.Codex.StartOAuth(ctx, opts.Mode, opts.ReauthAccountID)
	case PlatformAntigravity:
		return r.providers.Antigravity.StartOAuth(opts.ReauthAccountID)
	case PlatformWorkBuddy:
		return r.providers.WorkBuddy.StartOAuth(ctx, opts.ReauthAccountID)
	case PlatformTrae:
		return r.providers.Trae.StartOAuth(ctx, opts.Variant, opts.ReauthAccountID)
	case PlatformQoder:
		return r.providers.Qoder.StartOAuth(ctx, opts.Channel, opts.ReauthAccountID)
	case PlatformKiro:
		return r.providers.Kiro.StartOAuth(ctx, opts)
	case PlatformCursor:
		return r.providers.Cursor.StartOAuth(ctx, opts.ReauthAccountID)
	default:
		return OAuthSessionView{}, fmt.Errorf("不支持的 OAuth 平台: %s", opts.Platform)
	}
}

func (r *Runtime) SubmitOAuthCallback(ctx context.Context, platformID, loginID, callbackURL string) (HubSnapshot, error) {
	var err error
	switch strings.ToLower(strings.TrimSpace(platformID)) {
	case PlatformCodex:
		err = r.providers.Codex.SubmitOAuthCallback(ctx, loginID, callbackURL)
	case PlatformAntigravity:
		err = r.providers.Antigravity.SubmitOAuthCallback(ctx, loginID, callbackURL)
	case PlatformTrae:
		err = r.providers.Trae.SubmitOAuthCallback(ctx, loginID, callbackURL)
	case PlatformKiro:
		err = r.providers.Kiro.SubmitOAuthCallback(ctx, loginID, callbackURL)
	default:
		return r.Snapshot(), fmt.Errorf("平台 %s 不支持手动回调链接", platformID)
	}
	snap := r.Snapshot()
	r.broadcastSnapshot()
	return snap, err
}

func (r *Runtime) CancelOAuth(loginID string) HubSnapshot {
	r.oauthMgr.Cancel(loginID)
	r.providers.ClearAllPendingOAuth()
	snap := r.Snapshot()
	r.broadcastSnapshot()
	return snap
}
