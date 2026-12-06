package qoder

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
	pending *qoderPendingOAuth
}

func NewDriver(deps providers.Deps) *Driver {
	return &Driver{
		deps:          deps,
		CNAPIBase:     "https://openapi.qoder.com.cn",
		GlobalAPIBase: "https://openapi.qoder.sh",
	}
}

func (d *Driver) ID() string { return model.PlatformQoder }
func (d *Driver) Descriptor() model.PlatformDescriptor {
	return providers.PlatformDescriptorByID(model.PlatformQoder)
}

func (d *Driver) RefreshAccount(ctx context.Context, accountID string, _ bool) error {
	return d.refreshQoderAccount(ctx, accountID)
}

func (d *Driver) ImportLocal(ctx context.Context, target string) error {
	return d.importQoderFromLocal(ctx, target)
}

func (d *Driver) SwitchAccount(ctx context.Context, accountID string) error {
	return d.switchQoderAccount(ctx, accountID)
}

func (d *Driver) StartOAuth(ctx context.Context, channel, reauthAccountID string) (model.OAuthSessionView, error) {
	return d.startQoderOAuth(ctx, channel, reauthAccountID)
}

func (d *Driver) UpsertAccount(ctx context.Context, in model.QoderUpsertInput) (model.StoredQoderAccount, error) {
	return d.upsertQoderAccount(ctx, in)
}

func (d *Driver) ImportTokens(ctx context.Context, text, channelHint string) (int, int, error) {
	return d.importQoderTokens(ctx, text, channelHint)
}

func (d *Driver) RunDueAutoCheckins() {
	d.runDueQoderAutoCheckins()
}

func (d *Driver) DesktopDir(ch string) string { return d.qoderDesktopDir(ch) }
func (d *Driver) IDEDataRoot() string         { return d.qoderIDEDataRoot() }
func (d *Driver) CLIDir(ch string) string     { return d.qoderCLIDir(ch) }
func (d *Driver) DetectLocalCredential(ch string) (bool, string) {
	return d.detectQoderLocalCredential(ch)
}

func (d *Driver) DetectAnyLocalCredential() (bool, string, string) {
	return d.detectAnyQoderLocalCredential()
}
func (d *Driver) ReadLocalAuthForChannel(ch string) (model.QoderUpsertInput, error) {
	return d.readQoderLocalForChannel(ch)
}
func (d *Driver) InjectIDEStateDBAt(ideRoot, dbPath string, info, plan, usageMap map[string]any, accessTok, refreshTok string) error {
	return d.injectQoderIDEStateDBAt(ideRoot, dbPath, info, plan, usageMap, accessTok, refreshTok)
}
func (d *Driver) ClearPendingOAuth() {
	d.oauthMu.Lock()
	d.pending = nil
	d.oauthMu.Unlock()
}

func (d *Driver) PerformCheckinAll(ctx context.Context, trigger string) (model.HubSnapshot, model.PlatformCheckinLogRecord, error) {
	return d.PerformQoderCheckinAll(ctx, trigger)
}

func (d *Driver) ListCheckinLogs() []model.PlatformCheckinLogRecord {
	return d.ListQoderCheckinLogs()
}

func (d *Driver) ClearCheckinLogs(ctx context.Context) error {
	return d.ClearQoderCheckinLogs(ctx)
}

const (
	CLIUserFile     = qoderCLIUserFile
	DesktopAuthFile = qoderDesktopAuthFile
)

var (
	AllChannels          = allQoderChannels
	DesktopOverlayFiles  = qoderDesktopOverlayFiles
	SpecForChannel       = qoderSpecForChannel
	ValidateChannelMarker = validateQoderChannelMarker
	DetectChannelFromMaps = detectQoderChannelFromMaps
	BuildClientProfile   = buildQoderClientProfile
	EncryptCLIBytes      = qoderEncryptCLIBytes
	LoadElectronKey      = qoderLoadElectronKey
	EncryptV10WithKey    = qoderEncryptV10WithKey
	DecryptV10WithKey    = qoderDecryptV10WithKey
	EncryptV10ForTest    = qoderEncryptV10WithKey
)

var (
	_ providers.PlatformDriver = (*Driver)(nil)
	_ providers.CheckinDriver  = (*Driver)(nil)
)
