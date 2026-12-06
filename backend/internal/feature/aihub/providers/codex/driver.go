package codex

import (
	"context"
	"strings"
	"sync"

	"mote/backend/internal/core/process"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

type InstallTarget struct {
	InstallKind string // "msix" | "exe" | "none"
	StoreAppID  string
	ExePath     string
	Version     string
}

type Driver struct {
	deps             providers.Deps
	UsageURL         string
	AuthBaseURL      string
	CheckURL         string
	SubscriptionsURL string
	OAuthClientID    string

	oauthDiscoveryMu sync.Mutex
	discoveredID     string

	oauthMu sync.Mutex
	pending *codexPendingOAuth
}

func NewDriver(deps providers.Deps) *Driver {
	return &Driver{
		deps:             deps,
		UsageURL:         "https://chatgpt.com/backend-api/wham/usage",
		AuthBaseURL:      "https://auth.openai.com",
		CheckURL:         "https://chatgpt.com/backend-api/accounts/check/v4-2023-04-27",
		SubscriptionsURL: "https://chatgpt.com/backend-api/subscriptions",
	}
}

func (d *Driver) ID() string { return model.PlatformCodex }
func (d *Driver) Descriptor() model.PlatformDescriptor {
	return providers.PlatformDescriptorByID(model.PlatformCodex)
}

func (d *Driver) RefreshAccount(ctx context.Context, accountID string, force bool) error {
	return d.refreshCodexAccountWithMode(ctx, accountID, force)
}

func (d *Driver) ImportLocal(ctx context.Context, _ string) error {
	return d.importCodexFromLocal(ctx)
}

func (d *Driver) SwitchAccount(ctx context.Context, accountID string) error {
	_, err := d.switchCodexAccount(ctx, model.SwitchAccountOptions{
		Platform:  model.PlatformCodex,
		AccountID: accountID,
	}, false)
	return err
}

func (d *Driver) SwitchAccountWithOptions(ctx context.Context, opts model.SwitchAccountOptions, restart bool) (model.SwitchAccountResult, error) {
	return d.switchCodexAccount(ctx, opts, restart)
}

func (d *Driver) StartOAuth(ctx context.Context, mode, reauthAccountID string) (model.OAuthSessionView, error) {
	if strings.EqualFold(strings.TrimSpace(mode), "device") {
		return d.startCodexDeviceOAuth(ctx, reauthAccountID)
	}
	return d.startCodexBrowserOAuth(reauthAccountID)
}

func (d *Driver) SubmitOAuthCallback(ctx context.Context, loginID, callbackURL string) error {
	return d.submitCodexCallbackURL(ctx, loginID, callbackURL)
}

func (d *Driver) ClearPendingOAuth() {
	d.oauthMu.Lock()
	d.pending = nil
	d.oauthMu.Unlock()
}

func (d *Driver) UpsertAPIKey(ctx context.Context, in model.CodexAPIKeyInput) (model.HubSnapshot, error) {
	return d.UpsertCodexAPIKey(ctx, in)
}

func (d *Driver) UpsertAPIKeyInternal(ctx context.Context, in model.CodexAPIKeyInput) (model.StoredCodexAccount, error) {
	return d.upsertCodexAPIKeyInternal(ctx, in)
}

func (d *Driver) UpsertFromOAuthTokensCAS(ctx context.Context, idTok, accessTok, refreshTok, accountIDHint, reauthTargetID string, expectedGen int64) (model.StoredCodexAccount, error) {
	return d.upsertCodexFromOAuthTokensCAS(ctx, codexTokenBundle{
		IDToken:      idTok,
		AccessToken:  accessTok,
		RefreshToken: refreshTok,
	}, accountIDHint, reauthTargetID, expectedGen)
}

func (d *Driver) HomeDir() string                { return d.codexHomeDir() }
func (d *Driver) ReadLocalAuthRaw() ([]byte, error) { return d.readCodexLocalAuthRaw() }
func (d *Driver) BuildAuthPayload(acc model.StoredCodexAccount) (map[string]any, error) {
	return d.buildCodexAuthPayload(acc)
}
func (d *Driver) DetectLocalCredential() (bool, string) {
	p, err := d.readCodexLocalAuthRaw()
	if err != nil || len(p) == 0 {
		return false, ""
	}
	return true, d.codexAuthJSONPath()
}

func (d *Driver) ResolveInstall(customPaths map[string]string) InstallTarget {
	custom := ""
	if customPaths != nil {
		custom = strings.TrimSpace(customPaths[model.PlatformCodex])
	}
	storeInfo, hasStore := d.deps.Host.ClientLauncher().DetectCodexStoreApp()
	if custom != "" && providers.FileExistsRegular(custom) {
		if process.IsWindowsAppsPath(custom) {
			if hasStore && storeInfo.AppUserModelID != "" {
				return InstallTarget{
					InstallKind: "msix",
					StoreAppID:  storeInfo.AppUserModelID,
					ExePath:     custom,
					Version:     storeInfo.Version,
				}
			}
		} else {
			return InstallTarget{InstallKind: "exe", ExePath: custom}
		}
	}
	if hasStore && storeInfo.AppUserModelID != "" {
		return InstallTarget{
			InstallKind: "msix",
			StoreAppID:  storeInfo.AppUserModelID,
			ExePath:     storeInfo.MainExePath,
			Version:     storeInfo.Version,
		}
	}
	if exe := d.deps.Host.ResolveClientExecutable(model.PlatformCodex, customPaths); exe != "" {
		if process.IsWindowsAppsPath(exe) && hasStore && storeInfo.AppUserModelID != "" {
			return InstallTarget{
				InstallKind: "msix",
				StoreAppID:  storeInfo.AppUserModelID,
				ExePath:     exe,
				Version:     storeInfo.Version,
			}
		}
		return InstallTarget{InstallKind: "exe", ExePath: exe}
	}
	return InstallTarget{InstallKind: "none"}
}

type AuthFile = codexAuthFile

var (
	ExtractIdentity             = extractCodexIdentity
	ValidateSwitchPreconditions = validateCodexSwitchPreconditions
	RawMatchesAccount           = codexRawMatchesAccount
	AccountMatchesIdentity      = codexAccountMatchesIdentity
	ParseLastRefreshUnix        = parseCodexLastRefreshUnix
	ShouldAdoptLocalSnapshot    = shouldAdoptLocalCodexSnapshot
	MergeAuthJSON               = mergeCodexAuthJSON
	PatchConfigTOML             = patchCodexConfigTOML
)

var _ providers.PlatformDriver = (*Driver)(nil)
