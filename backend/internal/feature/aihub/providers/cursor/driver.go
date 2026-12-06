package cursor

import (
	"context"
	"sync"

	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

type Driver struct {
	deps       providers.Deps
	APIBaseURL string
	WebBaseURL string

	oauthMu sync.Mutex
	pending *cursorPendingOAuth
}

func NewDriver(deps providers.Deps) *Driver {
	return &Driver{
		deps:       deps,
		APIBaseURL: "https://api2.cursor.sh",
		WebBaseURL: "https://cursor.com",
	}
}

func (d *Driver) ID() string { return model.PlatformCursor }
func (d *Driver) Descriptor() model.PlatformDescriptor {
	return providers.PlatformDescriptorByID(model.PlatformCursor)
}

func (d *Driver) RefreshAccount(ctx context.Context, accountID string, _ bool) error {
	return d.refreshCursorAccount(ctx, accountID)
}

func (d *Driver) ImportLocal(ctx context.Context, _ string) error {
	return d.importCursorFromLocal(ctx)
}

func (d *Driver) SwitchAccount(ctx context.Context, accountID string) error {
	return d.switchCursorAccount(ctx, accountID)
}

func (d *Driver) StartOAuth(ctx context.Context, reauthAccountID string) (model.OAuthSessionView, error) {
	return d.startCursorOAuth(ctx, reauthAccountID)
}

func (d *Driver) UpsertAccount(ctx context.Context, in model.CursorUpsertInput) (model.StoredCursorAccount, error) {
	return d.upsertCursorAccount(ctx, in)
}

func (d *Driver) ImportTokens(ctx context.Context, text string) (int, int, error) {
	return d.importCursorTokens(ctx, text)
}

func (d *Driver) DataRoot() string    { return d.cursorDataRoot() }
func (d *Driver) StateDBPath() string { return d.cursorStateDBPath() }
func (d *Driver) WebBase() string     { return d.cursorWebBase() }
func (d *Driver) DetectLocalCredential() (bool, string) {
	return d.detectCursorLocalCredential()
}
func (d *Driver) ReadLocalAuth() (model.CursorUpsertInput, error) {
	return d.readCursorLocalAuth()
}
func (d *Driver) InjectStateDB(dbPath string, acc model.StoredCursorAccount) error {
	return d.injectCursorStateDB(dbPath, acc)
}
func (d *Driver) ClearPendingOAuth() {
	d.oauthMu.Lock()
	d.pending = nil
	d.oauthMu.Unlock()
}

const (
	KeyAccessToken  = cursorKeyAccessToken
	KeyRefreshToken = cursorKeyRefreshToken
	KeyCachedEmail  = cursorKeyCachedEmail
)

var (
	NormalizeAccessToken = normalizeCursorAccessToken
	ExtractUserIDFromJWT = extractCursorUserIDFromJWT
)

var _ providers.PlatformDriver = (*Driver)(nil)
