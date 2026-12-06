package trae

import (
	"context"
	"sync"

	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

const maxCheckinLogDays = 30

type Driver struct {
	deps          providers.Deps
	CNAPIBase     string
	GlobalAPIBase string

	oauthMu sync.Mutex
	pending *traePendingOAuth
}

func NewDriver(deps providers.Deps) *Driver {
	return &Driver{
		deps:          deps,
		CNAPIBase:     "https://api.trae.cn",
		GlobalAPIBase: "https://grow-normal.trae.ai",
	}
}

func (d *Driver) ID() string { return model.PlatformTrae }
func (d *Driver) Descriptor() model.PlatformDescriptor {
	return providers.PlatformDescriptorByID(model.PlatformTrae)
}

func (d *Driver) RefreshAccount(ctx context.Context, accountID string, _ bool) error {
	return d.refreshTraeAccount(ctx, accountID)
}

func (d *Driver) ImportLocal(ctx context.Context, target string) error {
	return d.importTraeFromLocal(ctx, target)
}

func (d *Driver) SwitchAccount(ctx context.Context, accountID string) error {
	return d.switchTraeAccount(ctx, accountID)
}

func (d *Driver) StartOAuth(ctx context.Context, variant, reauthAccountID string) (model.OAuthSessionView, error) {
	return d.startTraeOAuth(ctx, variant, reauthAccountID)
}

func (d *Driver) SubmitOAuthCallback(ctx context.Context, loginID, callbackURL string) error {
	return d.submitTraeCallbackURL(ctx, loginID, callbackURL)
}

func (d *Driver) UpsertAccount(ctx context.Context, in model.TraeUpsertInput) (model.StoredTraeAccount, error) {
	return d.upsertTraeAccount(ctx, in)
}

func (d *Driver) ImportTokens(ctx context.Context, text, variantHint string) (int, int, error) {
	return d.importTraeTokens(ctx, text, variantHint)
}

func (d *Driver) RunDueAutoCheckins() {
	d.runDueTraeAutoCheckins()
}

func (d *Driver) StoragePathForVariant(variant string) string {
	return d.traeStoragePathForVariant(variant)
}

func (d *Driver) InjectToStoragePath(ctx context.Context, storagePath string, acc model.StoredTraeAccount) error {
	return d.injectTraeToStoragePath(ctx, storagePath, acc)
}

func (d *Driver) APIOriginForAccount(variant, loginHost, region string) string {
	return d.traeAPIOriginForAccount(traeSpecForVariant(variant), loginHost, region)
}

func (d *Driver) PostJSON(ctx context.Context, endpoint, accessTok, authScheme string, payload any) (map[string]any, error) {
	return d.postTraeJSON(ctx, endpoint, accessTok, authScheme, payload)
}

func (d *Driver) DetectLocalCredential(variant string) (bool, string) {
	return d.detectTraeLocalCredential(variant)
}

func (d *Driver) DetectAnyLocalCredential() (bool, string, string) {
	return d.detectAnyTraeLocalCredential()
}

func (d *Driver) ClearPendingOAuth() {
	d.oauthMu.Lock()
	d.pending = nil
	d.oauthMu.Unlock()
}

func (d *Driver) PerformCheckinAll(ctx context.Context, trigger string) (model.HubSnapshot, model.PlatformCheckinLogRecord, error) {
	return d.PerformTraeCheckinAll(ctx, trigger)
}

func (d *Driver) ListCheckinLogs() []model.PlatformCheckinLogRecord {
	return d.ListTraeCheckinLogs()
}

func (d *Driver) ClearCheckinLogs(ctx context.Context) error {
	return d.ClearTraeCheckinLogs(ctx)
}

var (
	AllVariants           = allTraeVariants
	SpecForVariant        = traeSpecForVariant
	ReadLocalAuth         = readTraeLocalAuth
	DetectVariantFromMaps = detectTraeVariantFromMaps
	ParseQuota            = parseTraeQuota
	GenerateDeviceKeyPair = traeGenerateDeviceKeyPair
)

var (
	_ providers.PlatformDriver = (*Driver)(nil)
	_ providers.CheckinDriver  = (*Driver)(nil)
)
