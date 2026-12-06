package codex

import (
	"context"

	"mote/backend/internal/feature/aihub/model"
)

const (
	AuthErrReused       = codexAuthErrReused
	AuthErrRevoked      = codexAuthErrRevoked
	AuthErrTransient    = codexAuthErrTransient
	CredStoreEphemeral  = codexCredStoreEphemeral
	EnvOAuthClientID    = envCodexOAuthClientID
)

type (
	TokenBundle      = codexTokenBundle
	WindowInfo       = codexWindowInfo
	AccountCheckMeta = codexAccountCheckMeta
)

var (
	ClassifyAuthError    = classifyCodexAuthError
	RemainingPct         = codexRemainingPct
	IsDirectKeyringStore = isCodexDirectKeyringStore
	ParseCredStoreMode   = parseCodexCredStoreMode
)

func (d *Driver) FetchSubscriptionFallback(ctx context.Context, accessToken, chatgptAccountID string) AccountCheckMeta {
	return d.fetchCodexSubscriptionFallback(ctx, accessToken, chatgptAccountID)
}
func (d *Driver) ResolveOAuthClientID(hintIDToken ...string) (string, error) {
	return d.resolveCodexOAuthClientID(hintIDToken...)
}
func (d *Driver) SyncActiveAccountBeforeSwitch(ctx context.Context) {
	d.syncActiveCodexAccountBeforeSwitch(ctx)
}
func (d *Driver) UpsertFromOAuthTokens(ctx context.Context, tokens TokenBundle, accountIDHint, reauthTargetID string) (model.StoredCodexAccount, error) {
	return d.upsertCodexFromOAuthTokens(ctx, tokens, accountIDHint, reauthTargetID)
}
func (d *Driver) WriteCredStoreForSwitch(home, authPath, agePath string, merged map[string]any) ([]string, error) {
	return d.writeCodexCredStoreForSwitch(home, authPath, agePath, merged)
}
