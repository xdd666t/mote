package codex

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
	"mote/backend/internal/core/process"
)

// Plugin 是 Codex 平台的自治后端实现，实现全部必需与适用扩展 SPI。
type Plugin struct {
	svc              spi.RuntimeServices
	UsageURL         string
	AuthBaseURL      string
	CheckURL         string
	SubscriptionsURL string
	OAuthClientID    string

	oauthDiscoveryMu sync.Mutex
	discoveredID     string

	oauthMu sync.Mutex
	pending *pendingOAuth

	scanner    *rolloutScanner
	calibrator *usage.QuotaCalibrator
}

var (
	_ spi.PlatformPlugin   = (*Plugin)(nil)
	_ spi.OAuthCapable     = (*Plugin)(nil)
	_ spi.InstanceCapable  = (*Plugin)(nil)
	_ spi.UsageCapable     = (*Plugin)(nil)
	_ spi.AutoGuardCapable = (*Plugin)(nil)
	_ spi.TransferCapable  = (*Plugin)(nil)
	_ spi.SettingsCapable  = (*Plugin)(nil)
	_ spi.CustomRPCCapable = (*Plugin)(nil)
)

func New() *Plugin {
	return &Plugin{
		UsageURL:         "https://chatgpt.com/backend-api/wham/usage",
		AuthBaseURL:      "https://auth.openai.com",
		CheckURL:         "https://chatgpt.com/backend-api/accounts/check/v4-2023-04-27",
		SubscriptionsURL: "https://chatgpt.com/backend-api/subscriptions",
	}
}

func (p *Plugin) Init(svc spi.RuntimeServices) {
	p.svc = svc
	cacheDir := ""
	if svc.Host != nil && svc.Host.Paths().DataDir != "" {
		cacheDir = filepath.Join(svc.Host.Paths().DataDir, "ai_usage", PlatformID)
	}
	p.scanner = newRolloutScanner(cacheDir)
	p.calibrator = usage.NewQuotaCalibrator(cacheDir)
}

// Contract 声明 Codex 专属自治 RPC（codex.*），由 mote-cli 生成至 web/packages/feature/codex-ui/src/generated/。
func (p *Plugin) Contract() contract.FeatureContract {
	return contract.FeatureContract{
		ID:          PlatformID,
		RPCPrefixes: []string{"codex."},
		RPCSchemas: []contract.RPCSchemaEntry{
			{Method: "codex.upsertApiKey", ReqTS: "{ id?: string; name?: string; apiKey?: string; baseUrl?: string; model?: string; notes?: string }", RespTS: "{ accountId: string }"},
		},
		FrontendPkg:      "feature/codex-ui",
		TraceConstPrefix: "CODEX",
	}
}

func (p *Plugin) RegisterRPC(reg contract.RPCRegistrar) {
	reg.Register("codex.upsertApiKey", func(ctx context.Context, raw json.RawMessage) (any, error) {
		in, err := contract.DecodeParams[APIKeyInput](raw)
		if err != nil {
			return nil, err
		}
		acc, err := p.UpsertAPIKey(ctx, in)
		if err != nil {
			return nil, err
		}
		if p.svc.Events != nil {
			p.svc.Events.NotifyPlatformChanged(PlatformID)
		}
		return map[string]any{"accountId": acc.ID}, nil
	})
}

func (p *Plugin) UpsertAPIKey(ctx context.Context, in APIKeyInput) (spi.StoredAccount, error) {
	rawKey := strings.TrimSpace(in.APIKey)
	if rawKey == "" && strings.TrimSpace(in.ID) == "" {
		return spi.StoredAccount{}, errors.New("API Key 不能为空")
	}
	var existing *spi.StoredAccount
	if strings.TrimSpace(in.ID) != "" {
		if acc, found, _ := p.svc.Store.GetAccount(ctx, strings.TrimSpace(in.ID)); found {
			existing = &acc
		}
	}

	var pl Payload
	var creds Credentials
	if existing != nil {
		pl = decodePayload(*existing)
		if m := hostenv.UnsealJSONMap(p.svc.Host, existing.CredentialsSealed); m != nil {
			creds.APIKey = hostenv.FirstString(m, "apiKey")
		}
	}
	pl.AuthMode = "apikey"
	pl.PlanType = "API_KEY"
	pl.APIBaseURL = strings.TrimSpace(in.BaseURL)
	pl.APIModel = strings.TrimSpace(in.Model)
	if rawKey != "" {
		creds.APIKey = rawKey
		pl.APIKeyMasked = spi.MaskSecret(rawKey)
	}
	sealed := hostenv.SealJSONMap(p.svc.Host, map[string]any{"apiKey": creds.APIKey})

	label := strings.TrimSpace(in.Name)
	if label == "" {
		if existing != nil && existing.DisplayName != "" {
			label = existing.DisplayName
		} else {
			label = "API Key (" + pl.APIKeyMasked + ")"
		}
	}
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = spi.StableID("codex_key", rawKey)
	}
	acc, _, err := p.svc.Store.UpsertAccount(ctx, spi.UpsertAccountCmd{
		ID:                id,
		Platform:          PlatformID,
		Identity:          label,
		DisplayName:       label,
		Notes:             strings.TrimSpace(in.Notes),
		CredentialsSealed: sealed,
		Payload:           hostenv.MustMarshalJSON(pl),
		MarkUsed:          true,
	})
	return acc, err
}

func (p *Plugin) ResolveExecutable(customPaths map[string]string) spi.ExecutableTarget {
	custom := ""
	if customPaths != nil {
		custom = strings.TrimSpace(customPaths[PlatformID])
	}
	launcher := p.svc.Host.Launcher()
	storeInfo, hasStore := launcher.DetectStoreApp(
		[]string{"OpenAI.Codex", "OpenAI.ChatGPT"},
		[]string{"Codex"},
		[]string{"Codex.exe"},
	)
	if custom != "" && hostenv.FileExistsRegular(custom) {
		if process.IsWindowsAppsPath(custom) && hasStore && storeInfo.AppUserModelID != "" {
			return spi.ExecutableTarget{InstallKind: "msix", StoreAppID: storeInfo.AppUserModelID, ExePath: custom, Version: storeInfo.Version}
		}
		return spi.ExecutableTarget{InstallKind: "exe", ExePath: custom}
	}
	if hasStore && storeInfo.AppUserModelID != "" {
		return spi.ExecutableTarget{InstallKind: "msix", StoreAppID: storeInfo.AppUserModelID, ExePath: storeInfo.MainExePath, Version: storeInfo.Version}
	}
	for _, cand := range p.candidateExePaths() {
		if hostenv.FileExistsRegular(cand) {
			return spi.ExecutableTarget{InstallKind: "exe", ExePath: cand}
		}
	}
	return spi.ExecutableTarget{InstallKind: "none"}
}

func (p *Plugin) candidateExePaths() []string {
	if runtime.GOOS != "windows" {
		return nil
	}
	local := p.svc.Host.LocalAppDir()
	appData := p.svc.Host.AppDataDir()
	return []string{
		filepath.Join(local, "Programs", "Codex", "Codex.exe"),
		filepath.Join(local, "Codex", "Codex.exe"),
		filepath.Join(appData, "npm", "codex.cmd"),
	}
}

func (p *Plugin) StopClient(ctx context.Context, _ string) error {
	return p.svc.Host.Launcher().StopProcessTree(ctx, []string{"Codex.exe", "codex.exe"}, nil, 6*time.Second)
}

func (p *Plugin) LaunchClient(ctx context.Context, _ string) error {
	gs := p.svc.Store.GetGlobalSettings(ctx)
	target := p.ResolveExecutable(gs.CustomClientPaths)
	switch target.InstallKind {
	case "msix":
		return p.svc.Host.Launcher().LaunchStoreApp(ctx, target.StoreAppID)
	case "exe":
		_, err := p.svc.Host.Launcher().LaunchDetachedWithEnv(target.ExePath, nil, nil, "")
		return err
	default:
		return errors.New("未检测到 Codex 客户端可执行文件，请在设置中手动指定路径")
	}
}

func (p *Plugin) ReconcileClient(ctx context.Context, accs []spi.StoredAccount, activeID string) (spi.ClientStatus, string) {
	gs := p.svc.Store.GetGlobalSettings(ctx)
	exeTarget := p.ResolveExecutable(gs.CustomClientPaths)
	hasCred, credPath := p.detectLocalCredential()
	running := p.svc.Host.Launcher().IsAnyImageRunning([]string{"Codex.exe", "codex.exe"})

	st := spi.ClientStatus{
		Platform:         PlatformID,
		DisplayName:      "Codex",
		Detected:         hasCred || exeTarget.InstallKind != "none",
		Running:          running,
		CredentialPath:   credPath,
		ClientExePath:    exeTarget.ExePath,
		ClientExeExists:  exeTarget.InstallKind != "none",
		InstallKind:      exeTarget.InstallKind,
		StoreAppID:       exeTarget.StoreAppID,
		InstalledVersion: exeTarget.Version,
	}

	matchedID := ""
	if raw, err := p.readLocalAuthRaw(); err == nil && len(raw) > 0 {
		for _, a := range accs {
			pl := decodePayload(a)
			creds := p.openCredentials(a)
			if rawMatchesAccount(raw, a, pl, creds) {
				matchedID = a.ID
				st.ActiveAccountID = a.ID
				st.ActiveLabel = spi.NonEmptyOr(a.DisplayName, a.Identity)
				st.DiskMatched = true
				break
			}
		}
	}
	if matchedID == "" && activeID != "" {
		st.ActiveAccountID = activeID
		for _, a := range accs {
			if a.ID == activeID {
				st.ActiveLabel = spi.NonEmptyOr(a.DisplayName, a.Identity)
				break
			}
		}
	}
	return st, matchedID
}

// ClaimImportItem 认领外部导出（cockpit-tools / OpenAI auth.json / 裸 sk- API Key）。
func (p *Plugin) ClaimImportItem(raw map[string]any, hint string) (spi.UpsertAccountCmd, bool, error) {
	hintLow := strings.ToLower(strings.TrimSpace(hint))
	if hintLow != "" && hintLow != PlatformID && !strings.Contains(hintLow, "codex") && !strings.Contains(hintLow, "openai") {
		if _, hasOpenAI := raw["OPENAI_API_KEY"]; !hasOpenAI && hostenv.FirstString(raw, "chatgpt_account_id", "id_token") == "" {
			return spi.UpsertAccountCmd{}, false, nil
		}
	}
	if apiKey := hostenv.FirstString(raw, "OPENAI_API_KEY", "api_key", "apiKey"); strings.HasPrefix(apiKey, "sk-") {
		name := hostenv.FirstString(raw, "name", "displayName", "label")
		if name == "" {
			name = "API Key (" + spi.MaskSecret(apiKey) + ")"
		}
		pl := Payload{
			AuthMode: "apikey", PlanType: "API_KEY",
			APIBaseURL:   hostenv.FirstString(raw, "base_url", "baseUrl", "apiBaseUrl"),
			APIModel:     hostenv.FirstString(raw, "model", "apiModel"),
			APIKeyMasked: spi.MaskSecret(apiKey),
		}
		return spi.UpsertAccountCmd{
			ID: spi.StableID("codex_key", apiKey), Platform: PlatformID, Identity: name, DisplayName: name,
			CredentialsSealed: hostenv.SealJSONMap(p.svc.Host, map[string]any{"apiKey": apiKey}),
			Payload:           hostenv.MustMarshalJSON(pl),
		}, true, nil
	}

	tokMap, _ := raw["tokens"].(map[string]any)
	if tokMap == nil {
		tokMap = raw
	}
	access := hostenv.FirstString(tokMap, "access_token", "accessToken", "personal_access_token")
	refresh := hostenv.FirstString(tokMap, "refresh_token", "refreshToken")
	idTok := hostenv.FirstString(tokMap, "id_token", "idToken")
	if access == "" && refresh == "" {
		return spi.UpsertAccountCmd{}, false, nil
	}
	// 仅在包含明确 Codex/OpenAI 特征或显式 hint 时认领
	ident := ExtractIdentity(idTok, access)
	accID := spi.NonEmptyOr(hostenv.FirstString(tokMap, "account_id", "chatgpt_account_id"), ident.AccountID)
	if hintLow != PlatformID && !strings.Contains(hintLow, "codex") && ident.AccountID == "" && idTok == "" && raw["auth_mode"] != "chatgpt" {
		return spi.UpsertAccountCmd{}, false, nil
	}
	email := spi.NonEmptyOr(hostenv.FirstString(raw, "email"), ident.Email)
	if email == "" {
		email = spi.NonEmptyOr(accID, spi.StableID("codex", access))
	}
	pl := Payload{
		AuthMode:       "oauth",
		UserID:         ident.UserID,
		PlanType:       spi.NonEmptyOr(hostenv.FirstString(raw, "plan_type", "planType"), ident.PlanType),
		AccountID:      accID,
		OrganizationID: ident.OrganizationID,
		TokenUpdatedAt: time.Now().Unix(),
	}
	creds := map[string]any{"accessToken": access, "refreshToken": refresh, "idToken": idTok}
	return spi.UpsertAccountCmd{
		ID:                spi.StableID("codex", email+"|"+accID+"|"+ident.OrganizationID),
		Platform:          PlatformID,
		Identity:          email,
		DisplayName:       hostenv.FirstString(raw, "displayName", "name"),
		Notes:             hostenv.FirstString(raw, "notes"),
		CredentialsSealed: hostenv.SealJSONMap(p.svc.Host, creds),
		Payload:           hostenv.MustMarshalJSON(pl),
	}, true, nil
}

func (p *Plugin) SanitizeExportAccount(acc spi.PortableAccount, mode string) spi.PortableAccount {
	if mode == "sanitized" {
		acc.Credentials = nil
	}
	return acc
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
		APIKey:       hostenv.FirstString(m, "apiKey"),
	}
}

func (p *Plugin) sealCredentials(c Credentials) string {
	m := make(map[string]any, 4)
	if c.AccessToken != "" {
		m["accessToken"] = c.AccessToken
	}
	if c.RefreshToken != "" {
		m["refreshToken"] = c.RefreshToken
	}
	if c.IDToken != "" {
		m["idToken"] = c.IDToken
	}
	if c.APIKey != "" {
		m["apiKey"] = c.APIKey
	}
	return hostenv.SealJSONMap(p.svc.Host, m)
}

func (p *Plugin) codexHomeDir() string {
	if p.svc.Host != nil && !p.svc.Host.IsolatedHost() {
		if env := strings.TrimSpace(os.Getenv("CODEX_HOME")); env != "" {
			return env
		}
	}
	if p.svc.Host == nil {
		return ".codex"
	}
	return filepath.Join(p.svc.Host.HomeDir(), ".codex")
}
