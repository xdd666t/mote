package kiro

import (
	"context"
	"sync"

	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

type Driver struct {
	deps        providers.Deps
	AuthBaseURL string
	MgmtBaseURL string
	OIDCBaseURL string

	oauthMu sync.Mutex
	pending *kiroPendingOAuth
}

func NewDriver(deps providers.Deps) *Driver {
	return &Driver{
		deps:        deps,
		AuthBaseURL: "https://prod.us-east-1.auth.desktop.kiro.dev",
	}
}

func (d *Driver) ID() string { return model.PlatformKiro }
func (d *Driver) Descriptor() model.PlatformDescriptor {
	return providers.PlatformDescriptorByID(model.PlatformKiro)
}

func (d *Driver) RefreshAccount(ctx context.Context, accountID string, _ bool) error {
	return d.refreshKiroAccount(ctx, accountID)
}

func (d *Driver) ImportLocal(ctx context.Context, _ string) error {
	return d.importKiroFromLocal(ctx)
}

func (d *Driver) SwitchAccount(ctx context.Context, accountID string) error {
	return d.switchKiroAccount(ctx, accountID)
}

func (d *Driver) StartOAuth(ctx context.Context, opts model.StartOAuthOptions) (model.OAuthSessionView, error) {
	return d.startKiroOAuth(ctx, opts)
}

func (d *Driver) SubmitOAuthCallback(ctx context.Context, loginID, callbackURL string) error {
	return d.submitKiroCallbackURL(ctx, loginID, callbackURL)
}

func (d *Driver) UpsertAccount(ctx context.Context, in model.KiroUpsertInput) (model.StoredKiroAccount, error) {
	return d.upsertKiroAccount(ctx, in)
}

func (d *Driver) ImportTokens(ctx context.Context, text string) (int, int, error) {
	return d.importKiroTokens(ctx, text)
}

func (d *Driver) DataRoot() string    { return d.kiroDataRoot() }
func (d *Driver) SSOCacheDir() string { return d.kiroSSOCacheDir() }
func (d *Driver) AuthTokenPath() string {
	return d.kiroAuthTokenPath()
}
func (d *Driver) ProfilePath() string {
	return d.kiroProfilePath()
}
func (d *Driver) DetectLocalCredential() (bool, string) {
	return d.detectKiroLocalCredential()
}
func (d *Driver) ReadLocalAuth() (model.KiroUpsertInput, error) {
	return d.readKiroLocalAuth()
}
func (d *Driver) InjectAccountToPaths(ssoCacheDir, profilePath string, acc model.StoredKiroAccount) error {
	return d.injectKiroAccountToPaths(ssoCacheDir, profilePath, acc)
}
func (d *Driver) ClearPendingOAuth() {
	d.oauthMu.Lock()
	d.pending = nil
	d.oauthMu.Unlock()
}

const LocalAuthFileName = kiroLocalAuthFileName

var _ providers.PlatformDriver = (*Driver)(nil)
