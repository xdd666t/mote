package antigravity

import (
	"context"
	"path/filepath"
	"strings"
	"sync"

	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

type Driver struct {
	deps providers.Deps

	TokenURL          string
	UserURL           string
	DailyURL          string
	ProdURL           string
	OAuthClientID     string
	OAuthClientSecret string

	AgyRunner            AgyCLIRunner
	AgyBinaryOverride    string
	AgyManifestBaseURL   string
	AgyAllowLoopbackTest bool

	agyInstallMu  sync.Mutex
	agyInstallJob *agyCLIInstallJob
	agyProbeMu    sync.Mutex
	agyProbeCache *agyCLIProbeCache

	oauthDiscoveryMu     sync.Mutex
	agDiscoveredID       string
	agDiscoveredSecrets  []string
	agDiscoveredVerified bool
	agDiscoveredSrcPath  string
	agDiscoveredSrcSize  int64
	agDiscoveredSrcMod   int64

	oauthMu sync.Mutex
	pending *agPendingOAuth

	agCacheMu sync.Mutex
	agCache   map[string]agCachedQuota
}

func NewDriver(deps providers.Deps) *Driver {
	return &Driver{
		deps:     deps,
		TokenURL: "https://oauth2.googleapis.com/token",
		UserURL:  "https://www.googleapis.com/oauth2/v2/userinfo",
		DailyURL: "https://daily-cloudcode-pa.googleapis.com",
		ProdURL:  "https://cloudcode-pa.googleapis.com",
		agCache:  make(map[string]agCachedQuota),
	}
}

func (d *Driver) ID() string { return model.PlatformAntigravity }
func (d *Driver) Descriptor() model.PlatformDescriptor {
	return providers.PlatformDescriptorByID(model.PlatformAntigravity)
}

func (d *Driver) RefreshAccount(ctx context.Context, accountID string, force bool) error {
	return d.refreshAntigravityAccount(ctx, accountID, force)
}

func (d *Driver) RefreshAccountWithMode(ctx context.Context, accountID string, force, isManual bool) error {
	return d.refreshAntigravityAccountWithMode(ctx, accountID, force, isManual)
}

func (d *Driver) ImportLocal(ctx context.Context, _ string) error {
	return d.importAntigravityFromLocal(ctx)
}

func (d *Driver) SwitchAccount(ctx context.Context, accountID string) error {
	_, err := d.switchAntigravityAccount(ctx, model.SwitchAccountOptions{
		Platform:  model.PlatformAntigravity,
		AccountID: accountID,
	}, false)
	return err
}

func (d *Driver) SwitchAccountWithOptions(ctx context.Context, opts model.SwitchAccountOptions, restart bool) (model.SwitchAccountResult, error) {
	return d.switchAntigravityAccount(ctx, opts, restart)
}

func (d *Driver) StartOAuth(reauthAccountID string) (model.OAuthSessionView, error) {
	return d.startAntigravityOAuth(reauthAccountID)
}

func (d *Driver) SubmitOAuthCallback(ctx context.Context, loginID, callbackURL string) error {
	return d.submitAntigravityCallbackURL(ctx, loginID, callbackURL)
}

func (d *Driver) ClearPendingOAuth() {
	d.oauthMu.Lock()
	d.pending = nil
	d.oauthMu.Unlock()
}

func (d *Driver) EnsureFreshToken(ctx context.Context, acc model.StoredAntigravityAccount) (string, string, string, int64, error) {
	return d.ensureAntigravityFreshToken(ctx, acc)
}

func (d *Driver) ValidateInstanceDir(profileDir string) error {
	return d.validateAntigravityInstanceDir(profileDir)
}

func (d *Driver) VerifyDesktopIsolationSupport(isolatedHost bool, exePath string) error {
	return d.verifyAntigravityDesktopIsolationSupport(isolatedHost, exePath)
}

func (d *Driver) DetectAgyCLIBinary() string {
	return d.detectAgyCLIBinary()
}

func (d *Driver) InvalidateAgyProbeCache() {
	d.invalidateAgyProbeCache()
}

func (d *Driver) InspectLocalAgyCLI(ctx context.Context, force bool) agyLocalInspectResult {
	return d.inspectLocalAgyCLI(ctx, force)
}

func (d *Driver) ClearStaleAgyCLIBlockedErrors(ctx context.Context) {
	d.clearStaleAgyCLIBlockedErrors(ctx)
}

func (d *Driver) InstallRoots() []string {
	return d.antigravityInstallRoots()
}

func (d *Driver) DetectLocalCredential() (bool, string) {
	return d.detectAntigravityLocalCredential()
}

func (d *Driver) FallbackPath() string {
	return d.antigravityFallbackPath()
}

func (d *Driver) StateDBPaths() []string {
	return d.antigravityStateDBPaths()
}

func (d *Driver) GetCLIInstallStatus(ctx context.Context, force bool) AgyCLIInstallStatus {
	return d.GetAgyCLIInstallStatus(ctx, force)
}

func (d *Driver) StartCLIInstall() (AgyCLIInstallStatus, error) {
	return d.StartAgyCLIInstall()
}

func (d *Driver) ReconcileInstanceWriteback(ctx context.Context, profileDir, accountID string) bool {
	acc, ok := d.deps.Repo.FindAntigravityAccount(accountID)
	if !ok {
		return false
	}
	curAccess := strings.TrimSpace(d.deps.Env.OpenSecret(acc.AccessTokenSealed))
	curRef := strings.TrimSpace(d.deps.Env.OpenSecret(acc.RefreshTokenSealed))
	curID := strings.TrimSpace(d.deps.Env.OpenSecret(acc.IDTokenSealed))
	candidates := []string{
		filepath.Join(profileDir, ".gemini", agFallbackFileName),
		filepath.Join(profileDir, ".gemini", "antigravity-cli", agCLISessionFileName),
	}
	var best agRenewedToken
	found := false
	for _, p := range candidates {
		if renewed, ok := readAgyCLIRenewedToken(p, curAccess, curRef, curID, acc.TokenExpirySec); ok {
			if !found || renewed.expirySec > best.expirySec {
				best = renewed
				found = true
			}
		}
	}
	if !found || best.expirySec <= acc.TokenExpirySec {
		return false
	}
	accessSealed, err1 := d.deps.Env.SealSecret(best.access)
	refSealed, err2 := d.deps.Env.SealSecret(best.refresh)
	idSealed, _ := d.deps.Env.SealSecret(best.idToken)
	if err1 != nil || err2 != nil {
		return false
	}
	d.deps.Repo.Lock()
	for i := range d.deps.Repo.StateLocked().AntigravityAccounts {
		if d.deps.Repo.StateLocked().AntigravityAccounts[i].ID == acc.ID {
			d.deps.Repo.StateLocked().AntigravityAccounts[i].AccessTokenSealed = accessSealed
			if refSealed != "" {
				d.deps.Repo.StateLocked().AntigravityAccounts[i].RefreshTokenSealed = refSealed
			}
			if idSealed != "" {
				d.deps.Repo.StateLocked().AntigravityAccounts[i].IDTokenSealed = idSealed
			}
			d.deps.Repo.StateLocked().AntigravityAccounts[i].TokenExpirySec = best.expirySec
			break
		}
	}
	_ = d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()
	return true
}

func (d *Driver) launchAntigravityCLI(workDir string) error {
	cliCmd := "agy"
	if bin := d.detectAgyCLIBinary(); bin != "" {
		cliCmd = "& " + "'" + strings.ReplaceAll(bin, "'", "''") + "'"
	}
	return d.deps.Host.ClientLauncher().LaunchInTerminal(workDir, cliCmd, nil)
}

type (
	AgyCLIRunner            = agyCLIRunner
	SystemCredentialPayload = agSystemCredentialPayload
	RenewedToken            = agRenewedToken
)

const (
	FallbackFileName   = agFallbackFileName
	CLISessionFileName = agCLISessionFileName
	WinCredTarget      = agWinCredTarget
	WinCredUser        = agWinCredUser
)

var (
	DesktopIsolatedEnv              = agDesktopIsolatedEnv
	ValidateSwitchPreconditions     = validateAntigravitySwitchPreconditions
	InjectStateDB                   = injectAntigravityStateDB
	ReadAgyCLIRenewedToken          = readAgyCLIRenewedToken
	ParseSystemRefreshToken         = parseAntigravitySystemRefreshToken
	ReadRefreshTokenFromDB          = readRefreshTokenFromAntigravityDB
	PBEncodeVarint                  = pbEncodeVarint
	PBEncodeVarintField             = pbEncodeVarintField
	PBEncodeLenDelim                = pbEncodeLenDelim
	PBEncodeString                  = pbEncodeString
	NormalizeSubscriptionTier       = normalizeAGSubscriptionTier
)

var _ providers.PlatformDriver = (*Driver)(nil)
