package antigravity

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/usage"
	"mote/backend/internal/core/contract"
)

// Plugin 是 Antigravity 平台的自治后端实现，覆盖 OAuth/CLI/IDE/Desktop 三端切换、agy CLI 查额与安装、SQLite 会话用量扫描与实时推算。
type Plugin struct {
	svc               spi.RuntimeServices
	TokenURL          string
	UserURL           string
	DailyURL          string
	ProdURL           string
	OAuthClientID     string
	OAuthClientSecret string

	AgyBinaryOverride    string
	AgyManifestBaseURL   string
	AgyAllowLoopbackTest bool
	AgyRunner            agyCLIRunner

	oauthDiscoveryMu   sync.Mutex
	discoveredID       string
	discoveredSecrets  []string
	discoveredVerified bool
	discoveredSrcPath  string
	discoveredSrcSize  int64
	discoveredSrcMod   int64

	oauthMu sync.Mutex
	pending *pendingOAuth

	cacheMu sync.Mutex
	qCache  map[string]cachedQuota

	agyProbeMu    sync.Mutex
	agyProbeCache *agyCLIProbeCache

	agyInstallMu  sync.Mutex
	agyInstallJob *agyCLIInstallJob

	scanner    *convDBScanner
	calibrator *usage.QuotaCalibrator
}

type cachedQuota struct {
	UpdatedAt time.Time
	Quota     *Quota
}

var (
	_ spi.PlatformPlugin   = (*Plugin)(nil)
	_ spi.OAuthCapable     = (*Plugin)(nil)
	_ spi.InstanceCapable  = (*Plugin)(nil)
	_ spi.UsageCapable     = (*Plugin)(nil)
	_ spi.LiveQuotaCapable = (*Plugin)(nil)
	_ spi.AutoGuardCapable = (*Plugin)(nil)
	_ spi.TransferCapable  = (*Plugin)(nil)
	_ spi.SettingsCapable  = (*Plugin)(nil)
	_ spi.CustomRPCCapable = (*Plugin)(nil)
	_ spi.WakeupCapable    = (*Plugin)(nil)
)

func New() *Plugin {
	return &Plugin{
		TokenURL: "https://oauth2.googleapis.com/token",
		UserURL:  "https://www.googleapis.com/oauth2/v2/userinfo",
		DailyURL: "https://daily-cloudcode-pa.sandbox.googleapis.com",
		ProdURL:  "https://cloudcode-pa.googleapis.com",
		qCache:   make(map[string]cachedQuota),
	}
}

func (p *Plugin) Init(svc spi.RuntimeServices) {
	p.svc = svc
	home, dataDir, isolated := "", "", true
	if svc.Host != nil {
		home = svc.Host.HomeDir()
		dataDir = svc.Host.Paths().DataDir
		isolated = svc.Host.IsolatedHost()
	}
	cacheDir := ""
	if dataDir != "" {
		cacheDir = filepath.Join(dataDir, "ai_usage", PlatformID)
	}
	p.scanner = newConvDBScanner(home, cacheDir, isolated)
	p.calibrator = usage.NewQuotaCalibrator(cacheDir)
}

func (p *Plugin) Contract() contract.FeatureContract {
	return contract.FeatureContract{
		ID:          PlatformID,
		RPCPrefixes: []string{"antigravity."},
		RPCSchemas: []contract.RPCSchemaEntry{
			{Method: "antigravity.cliStatus", ReqTS: "{ force?: boolean }", RespTS: "Record<string, unknown>"},
			{Method: "antigravity.installCli", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
			{Method: "antigravity.cancelCliInstall", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
		},
		FrontendPkg:      "feature/antigravity-ui",
		TraceConstPrefix: "ANTIGRAVITY",
	}
}

func (p *Plugin) RegisterRPC(reg contract.RPCRegistrar) {
	reg.Register("antigravity.cliStatus", func(ctx context.Context, raw json.RawMessage) (any, error) {
		q, _ := contract.DecodeParams[struct {
			Force bool `json:"force"`
		}](raw)
		return p.GetCLIInstallStatus(ctx, q.Force), nil
	})
	reg.Register("antigravity.installCli", func(_ context.Context, _ json.RawMessage) (any, error) {
		return p.StartCLIInstall()
	})
	reg.Register("antigravity.cancelCliInstall", func(ctx context.Context, _ json.RawMessage) (any, error) {
		return p.CancelCLIInstall(ctx), nil
	})
}

func (p *Plugin) openCredentials(acc spi.StoredAccount) Credentials {
	m := hostenv.UnsealJSONMap(p.svc.Host, acc.CredentialsSealed)
	if m == nil {
		return Credentials{}
	}
	return Credentials{
		AccessToken:  hostenv.FirstString(m, "accessToken"),
		RefreshToken: hostenv.FirstString(m, "refreshToken"),
		IDToken:      hostenv.FirstString(m, "idToken"),
	}
}

func (p *Plugin) sealCredentials(c Credentials) string {
	m := make(map[string]any, 3)
	if c.AccessToken != "" {
		m["accessToken"] = c.AccessToken
	}
	if c.RefreshToken != "" {
		m["refreshToken"] = c.RefreshToken
	}
	if c.IDToken != "" {
		m["idToken"] = c.IDToken
	}
	return hostenv.SealJSONMap(p.svc.Host, m)
}

func (p *Plugin) ResolveExecutable(customPaths map[string]string) spi.ExecutableTarget {
	return p.resolveTargetExecutable("desktop", customPaths)
}

func (p *Plugin) resolveTargetExecutable(target string, customPaths map[string]string) spi.ExecutableTarget {
	key := PlatformID
	if target == "ide" {
		key = "antigravity_ide"
	} else if target == "cli" {
		if bin := p.detectAgyCLIBinary(); bin != "" {
			return spi.ExecutableTarget{InstallKind: "exe", ExePath: bin}
		}
		return spi.ExecutableTarget{InstallKind: "none"}
	}
	if customPaths != nil {
		if c := strings.TrimSpace(customPaths[key]); c != "" && hostenv.FileExistsRegular(c) {
			return spi.ExecutableTarget{InstallKind: "exe", ExePath: c}
		}
	}
	if runtime.GOOS == "windows" && p.svc.Host != nil {
		local := p.svc.Host.LocalAppDir()
		var cands []string
		if target == "ide" {
			cands = []string{filepath.Join(local, "Programs", "Antigravity IDE", "Antigravity IDE.exe")}
		} else {
			cands = []string{
				filepath.Join(local, "Programs", "Antigravity", "Antigravity.exe"),
				filepath.Join(local, "Antigravity", "Antigravity.exe"),
			}
		}
		for _, c := range cands {
			if hostenv.FileExistsRegular(c) {
				return spi.ExecutableTarget{InstallKind: "exe", ExePath: c}
			}
		}
	}
	return spi.ExecutableTarget{InstallKind: "none"}
}

func (p *Plugin) StopClient(ctx context.Context, target string) error {
	var imgs []string
	switch strings.ToLower(strings.TrimSpace(target)) {
	case "ide":
		imgs = []string{"Antigravity IDE.exe"}
	case "desktop":
		imgs = []string{"Antigravity.exe"}
	default:
		imgs = []string{"Antigravity.exe", "Antigravity IDE.exe"}
	}
	return p.svc.Host.Launcher().StopProcessTree(ctx, imgs, nil, 6*time.Second)
}

func (p *Plugin) LaunchClient(ctx context.Context, target string) error {
	gs := p.svc.Store.GetGlobalSettings(ctx)
	t := strings.ToLower(strings.TrimSpace(target))
	if t == "cli" {
		return p.launchCLI("")
	}
	exe := p.resolveTargetExecutable(spi.NonEmptyOr(t, "desktop"), gs.CustomClientPaths)
	if exe.ExePath == "" {
		return errors.New("未检测到 Antigravity 客户端路径，请在设置中配置")
	}
	_, err := p.svc.Host.Launcher().LaunchDetachedWithEnv(exe.ExePath, nil, nil, "")
	return err
}

func (p *Plugin) launchCLI(workDir string) error {
	bin := p.detectAgyCLIBinary()
	if bin == "" {
		return errors.New("未检测到本机 agy CLI")
	}
	return p.svc.Host.Launcher().LaunchInTerminal(workDir, `"`+bin+`"`, nil)
}

func (p *Plugin) ReconcileClient(ctx context.Context, accs []spi.StoredAccount, activeID string) (spi.ClientStatus, string) {
	gs := p.svc.Store.GetGlobalSettings(ctx)
	deskExe := p.resolveTargetExecutable("desktop", gs.CustomClientPaths)
	ideExe := p.resolveTargetExecutable("ide", gs.CustomClientPaths)
	cliExe := p.resolveTargetExecutable("cli", gs.CustomClientPaths)
	hasCred, credPath := p.detectLocalCredential()
	deskRun := p.svc.Host.Launcher().IsAnyImageRunning([]string{"Antigravity.exe"})
	ideRun := p.svc.Host.Launcher().IsAnyImageRunning([]string{"Antigravity IDE.exe"})

	matchedID := ""
	if localRT, err := p.extractLocalRefreshToken(); err == nil && localRT != "" {
		for _, a := range accs {
			if p.openCredentials(a).RefreshToken == localRT {
				matchedID = a.ID
				break
			}
		}
	}
	st := spi.ClientStatus{
		Platform:        PlatformID,
		DisplayName:     "Antigravity",
		Detected:        hasCred || deskExe.ExePath != "" || ideExe.ExePath != "" || cliExe.ExePath != "",
		Running:         deskRun || ideRun,
		CredentialPath:  credPath,
		ClientExePath:   spi.NonEmptyOr(deskExe.ExePath, ideExe.ExePath),
		ClientExeExists: deskExe.ExePath != "" || ideExe.ExePath != "",
		InstallKind:     spi.NonEmptyOr(deskExe.InstallKind, ideExe.InstallKind),
		ActiveAccountID: spi.NonEmptyOr(matchedID, activeID),
		DiskMatched:     matchedID != "",
		Targets: []spi.ClientTargetStatus{
			{ID: "desktop", Label: "Desktop", Detected: deskExe.ExePath != "", Running: deskRun, Path: deskExe.ExePath, ActiveAccountID: matchedID, Synced: matchedID != ""},
			{ID: "ide", Label: "IDE", Detected: ideExe.ExePath != "" || len(p.stateDBPaths()) > 0, Running: ideRun, Path: ideExe.ExePath},
			{ID: "cli", Label: "agy CLI", Detected: cliExe.ExePath != "", Path: cliExe.ExePath},
		},
	}
	for _, a := range accs {
		if a.ID == st.ActiveAccountID {
			st.ActiveLabel = spi.NonEmptyOr(a.DisplayName, a.Identity)
			break
		}
	}
	return st, matchedID
}

// ClaimImportItem 认领 Antigravity 外部导出（cockpit-tools / Google refresh_token 1//...）。
func (p *Plugin) ClaimImportItem(raw map[string]any, hint string) (spi.UpsertAccountCmd, bool, error) {
	hintLow := strings.ToLower(strings.TrimSpace(hint))
	rt := hostenv.FirstString(raw, "refresh_token", "refreshToken")
	if rt == "" {
		if tok, ok := raw["token"].(map[string]any); ok {
			rt = hostenv.FirstString(tok, "refresh_token", "refreshToken")
		}
	}
	if rt == "" {
		return spi.UpsertAccountCmd{}, false, nil
	}
	isGoogleRT := strings.HasPrefix(rt, "1//")
	if !isGoogleRT && hintLow != PlatformID && !strings.Contains(hintLow, "antigravity") {
		return spi.UpsertAccountCmd{}, false, nil
	}
	email := strings.ToLower(hostenv.FirstString(raw, "email"))
	if email == "" {
		email = spi.StableID("ag", rt) + "@pending.local"
	}
	access := hostenv.FirstString(raw, "access_token", "accessToken")
	idTok := hostenv.FirstString(raw, "id_token", "idToken")
	if tok, ok := raw["token"].(map[string]any); ok {
		access = spi.NonEmptyOr(access, hostenv.FirstString(tok, "access_token", "accessToken"))
		idTok = spi.NonEmptyOr(idTok, hostenv.FirstString(tok, "id_token", "idToken"))
	}
	pl := Payload{
		ProjectID: validProjectID(hostenv.FirstString(raw, "project_id", "projectId")),
	}
	return spi.UpsertAccountCmd{
		ID:                spi.StableID("ag", email),
		Platform:          PlatformID,
		Identity:          email,
		DisplayName:       hostenv.FirstString(raw, "name", "displayName"),
		Notes:             hostenv.FirstString(raw, "notes"),
		CredentialsSealed: p.sealCredentials(Credentials{AccessToken: access, RefreshToken: rt, IDToken: idTok}),
		Payload:           hostenv.MustMarshalJSON(pl),
	}, true, nil
}

func (p *Plugin) SanitizeExportAccount(acc spi.PortableAccount, mode string) spi.PortableAccount {
	if mode == "sanitized" {
		acc.Credentials = nil
	}
	return acc
}

// WakeupAccount 通过官方 agy CLI 或轻量刷新激活账号配额周期窗口。
func (p *Plugin) WakeupAccount(ctx context.Context, acc spi.StoredAccount, _ string) error {
	_, err := p.RefreshAccount(ctx, acc, true)
	return err
}

func (p *Plugin) userDataDirs() []string {
	if p.svc.Host == nil {
		return nil
	}
	cands := []string{
		filepath.Join(p.svc.Host.AppDataDir(), "Antigravity IDE"),
		filepath.Join(p.svc.Host.AppDataDir(), "Antigravity"),
	}
	var out []string
	for _, c := range cands {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			out = append(out, c)
		}
	}
	return out
}

func (p *Plugin) stateDBPaths() []string {
	var out []string
	for _, dir := range p.userDataDirs() {
		db := filepath.Join(dir, "User", "globalStorage", "state.vscdb")
		if hostenv.FileExistsRegular(db) {
			out = append(out, db)
		}
	}
	return out
}
