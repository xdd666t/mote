package geminidesktop

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/contract"
)

type Plugin struct {
	svc         spi.RuntimeServices
	RobinOrigin string
	AuthURL     string
	TokenURL    string
	UserInfoURL string

	nativeSupportedOverride func() bool

	oauthMu            sync.Mutex
	pending            *pendingOAuth
	oauthDiscoveryMu   sync.Mutex
	discoveredPairs    []oauthCandidatePair
	discoveredVerified *oauthCandidatePair
}

var (
	_ spi.PlatformPlugin         = (*Plugin)(nil)
	_ spi.OAuthCapable           = (*Plugin)(nil)
	_ spi.TransferCapable        = (*Plugin)(nil)
	_ spi.CockpitImportCapable   = (*Plugin)(nil)
	_ spi.CockpitExportCapable   = (*Plugin)(nil)
	_ spi.SettingsCapable        = (*Plugin)(nil)
	_ spi.CustomRPCCapable       = (*Plugin)(nil)
	_ spi.RefreshFilterCapable   = (*Plugin)(nil)
	_ spi.RefreshPacingCapable   = (*Plugin)(nil)
	_ spi.TaskbarQuotaCapable    = (*Plugin)(nil)
	_ spi.InstanceProcessCapable = (*Plugin)(nil)
)

func New() *Plugin {
	return &Plugin{
		RobinOrigin: robinServiceOrigin,
		AuthURL:     googleAuthURL,
		TokenURL:    googleTokenURL,
		UserInfoURL: googleUserInfoURL,
	}
}

func (p *Plugin) Init(svc spi.RuntimeServices) {
	p.svc = svc
}

func (p *Plugin) Contract() contract.FeatureContract {
	return contract.FeatureContract{
		ID:          PlatformID,
		RPCPrefixes: []string{"geminidesktop."},
		RPCSchemas: []contract.RPCSchemaEntry{
			{Method: "geminidesktop.importTokens", ReqTS: "{ text: string }", RespTS: "{ added: number; updated: number }"},
		},
		FrontendPkg:      "feature/geminidesktop-ui",
		TraceConstPrefix: "GEMINIDESKTOP",
	}
}

func (p *Plugin) RegisterRPC(reg contract.RPCRegistrar) {
	reg.Register("geminidesktop.importTokens", func(ctx context.Context, raw json.RawMessage) (any, error) {
		in, err := contract.DecodeParams[struct {
			Text string `json:"text"`
		}](raw)
		if err != nil {
			return nil, err
		}
		added, updated, err := p.ImportTokens(ctx, in.Text)
		if err != nil {
			return nil, err
		}
		p.svc.Events.NotifyPlatformChanged(PlatformID)
		return map[string]int{"added": added, "updated": updated}, nil
	})
}

func (p *Plugin) openCredentials(acc spi.StoredAccount) Credentials {
	m := hostenv.UnsealJSONMap(p.svc.Host, acc.CredentialsSealed)
	if m == nil {
		return Credentials{}
	}
	return Credentials{
		AccessToken:  hostenv.FirstString(m, "accessToken", "access_token"),
		RefreshToken: hostenv.FirstString(m, "refreshToken", "refresh_token"),
		IDToken:      hostenv.FirstString(m, "idToken", "id_token"),
		ClientID:     hostenv.FirstString(m, "clientId", "client_id"),
		ClientSecret: hostenv.FirstString(m, "clientSecret", "client_secret"),
	}
}

func (p *Plugin) sealCredentials(c Credentials) string {
	m := map[string]any{}
	if c.AccessToken != "" {
		m["accessToken"] = c.AccessToken
	}
	if c.RefreshToken != "" {
		m["refreshToken"] = c.RefreshToken
	}
	if c.IDToken != "" {
		m["idToken"] = c.IDToken
	}
	if c.ClientID != "" {
		m["clientId"] = c.ClientID
	}
	if c.ClientSecret != "" {
		m["clientSecret"] = c.ClientSecret
	}
	return hostenv.SealJSONMap(p.svc.Host, m)
}

func (p *Plugin) ProcessImageNames(_ string) []string {
	if runtime.GOOS == "darwin" {
		return []string{"Gemini"}
	}
	return []string{"Gemini.exe"}
}

func (p *Plugin) ResolveExecutable(customPaths map[string]string) spi.ExecutableTarget {
	if custom := strings.TrimSpace(customPaths[PlatformID]); custom != "" {
		if hostenv.AppTargetExists(custom) {
			return spi.ExecutableTarget{InstallKind: "exe", ExePath: custom}
		}
	}
	if runtime.GOOS == "darwin" {
		home := ""
		if p.svc.Host != nil {
			home = p.svc.Host.HomeDir()
		}
		for _, cand := range []string{
			"/Applications/Gemini.app",
			"/Applications/Google Gemini.app",
			filepath.Join(home, "Applications", "Gemini.app"),
			filepath.Join(home, "Applications", "Google Gemini.app"),
		} {
			if hostenv.AppTargetExists(cand) {
				return spi.ExecutableTarget{InstallKind: "exe", ExePath: cand}
			}
		}
		if p.svc.Host == nil || !p.svc.Host.IsolatedHost() {
			if found := findMacBundleByIdentifier(macBundleID); found != "" {
				return spi.ExecutableTarget{InstallKind: "exe", ExePath: found}
			}
		}
	} else if runtime.GOOS == "windows" && p.svc.Host != nil {
		local := p.svc.Host.LocalAppDir()
		for _, cand := range []string{
			filepath.Join(local, "Google", "Gemini", "Gemini.exe"),
			filepath.Join(local, "Programs", "Gemini", "Gemini.exe"),
			filepath.Join(local, "Gemini", "Gemini.exe"),
		} {
			if hostenv.FileExistsRegular(cand) {
				return spi.ExecutableTarget{InstallKind: "exe", ExePath: cand}
			}
		}
	}
	return spi.ExecutableTarget{InstallKind: "none"}
}

func (p *Plugin) StopClient(ctx context.Context, _ string) error {
	if p.svc.Host == nil || p.svc.Host.Launcher() == nil {
		return nil
	}
	return p.svc.Host.Launcher().StopProcessTree(ctx, p.ProcessImageNames(""), []string{"Gemini.app", macBundleID}, 5*time.Second)
}

func (p *Plugin) LaunchClient(ctx context.Context, _ string) error {
	if p.svc.Host == nil || p.svc.Host.Launcher() == nil {
		return errors.New("进程启动器未初始化")
	}
	var customPaths map[string]string
	if p.svc.Store != nil {
		customPaths = p.svc.Store.GetGlobalSettings(ctx).CustomClientPaths
	}
	exe := p.ResolveExecutable(customPaths)
	if exe.ExePath == "" {
		return errors.New("未检测到 Gemini Desktop 客户端，请确认已安装 Gemini.app 或手动配置应用路径")
	}
	_, err := p.svc.Host.Launcher().LaunchDetachedWithEnv(exe.ExePath, nil, nil, "")
	return err
}

func (p *Plugin) ImportAliases() []string {
	return []string{"geminidesktop", "gemini_desktop", "gemini-desktop", "gemini_macos"}
}

func (p *Plugin) CockpitGroupConfigKeys() []string {
	return []string{"gemini_desktop_groups", "geminidesktop_groups"}
}

func (p *Plugin) DedupeImportKey(cmd spi.UpsertAccountCmd) string {
	pl, _ := hostenv.UnmarshalJSON[Payload](cmd.Payload)
	return strings.ToLower(spi.NonEmptyOr(pl.GaiaID, spi.NonEmptyOr(pl.Email, spi.NonEmptyOr(cmd.Identity, cmd.ID))))
}

func (p *Plugin) SanitizeExportAccount(acc spi.PortableAccount, mode string) spi.PortableAccount {
	if mode == "sanitized" {
		acc.Credentials = nil
	}
	return acc
}

func (p *Plugin) ClaimImportItem(raw map[string]any, hint string) (spi.UpsertAccountCmd, bool, error) {
	lowHint := strings.ToLower(strings.TrimSpace(hint))
	if lowHint != "" && lowHint != "geminidesktop" && lowHint != "gemini_desktop" && lowHint != "gemini-desktop" && lowHint != "gemini_macos" && lowHint != "auto" {
		return spi.UpsertAccountCmd{}, false, nil
	}
	refreshTok := hostenv.FirstString(raw, "refresh_token", "refreshToken")
	accessTok := hostenv.FirstString(raw, "access_token", "accessToken")
	if tokObj, ok := raw["token"].(map[string]any); ok {
		refreshTok = spi.NonEmptyOr(refreshTok, hostenv.FirstString(tokObj, "refresh_token", "refreshToken"))
		accessTok = spi.NonEmptyOr(accessTok, hostenv.FirstString(tokObj, "access_token", "accessToken"))
	}
	if refreshTok == "" && accessTok == "" {
		return spi.UpsertAccountCmd{}, false, nil
	}
	if lowHint == "auto" {
		gaia := hostenv.FirstString(raw, "gaia_id", "gaiaId")
		alias := hostenv.FirstString(raw, "alias", "local_alias")
		if gaia == "" && !isValidAlias(alias) {
			return spi.UpsertAccountCmd{}, false, nil
		}
	}
	email := hostenv.FirstString(raw, "email")
	gaiaID := hostenv.FirstString(raw, "gaia_id", "gaiaId")
	name := hostenv.FirstString(raw, "profile_name", "profileName", "name")
	scopes := NormalizeScopes(hostenv.ExtractStringSlice(raw, "scopes"))
	if len(scopes) == 0 {
		if scopeStr := hostenv.FirstString(raw, "scope"); scopeStr != "" {
			scopes = NormalizeScopes(strings.Fields(scopeStr))
		}
	}
	planType := hostenv.FirstString(raw, "user_tier", "plan_tier", "planTier", "plan_type", "planType")
	var isWorkspace bool
	if ws, ok := raw["is_workspace_user"].(bool); ok {
		isWorkspace = ws
	} else if ws, ok := raw["isWorkspace"].(bool); ok {
		isWorkspace = ws
	}
	if usageObj, ok := raw["usage"].(map[string]any); ok {
		if planType == "" {
			planType = hostenv.FirstString(usageObj, "user_tier", "userTier")
		}
		if planType == "" {
			if codeF, ok := usageObj["user_tier_code"].(float64); ok && int(codeF) > 0 {
				planType = tierCodeToName(int(codeF))
			}
		}
		if !isWorkspace {
			if ws, ok := usageObj["is_workspace_user"].(bool); ok {
				isWorkspace = ws
			} else if ws, ok := usageObj["isWorkspace"].(bool); ok {
				isWorkspace = ws
			}
		}
	}
	pl := Payload{
		Email:            email,
		GaiaID:           gaiaID,
		ProfileName:      name,
		ProfilePhotoURL:  hostenv.FirstString(raw, "profile_photo_url", "profilePhotoUrl"),
		HostedDomain:     hostenv.FirstString(raw, "hosted_domain", "hostedDomain"),
		Alias:            hostenv.FirstString(raw, "alias", "local_alias"),
		Scopes:           scopes,
		PlanType:         planType,
		IsWorkspace:      isWorkspace,
		TokenFingerprint: TokenFingerprint(refreshTok, scopes),
	}
	creds := Credentials{
		AccessToken:  accessTok,
		RefreshToken: refreshTok,
		IDToken:      hostenv.FirstString(raw, "id_token", "idToken"),
		ClientID:     hostenv.FirstString(raw, "client_id", "clientId"),
		ClientSecret: hostenv.FirstString(raw, "client_secret", "clientSecret"),
	}
	identity := spi.NonEmptyOr(email, spi.NonEmptyOr(gaiaID, "gemini_"+spi.RandomHex(4)))
	id := spi.NonEmptyOr(hostenv.FirstString(raw, "id"), accountIDFromSeed(spi.NonEmptyOr(gaiaID, identity)))
	return spi.UpsertAccountCmd{
		ID:                id,
		Platform:          PlatformID,
		Identity:          identity,
		DisplayName:       spi.NonEmptyOr(name, identity),
		Tags:              hostenv.ExtractStringSlice(raw, "tags"),
		Notes:             hostenv.FirstString(raw, "notes"),
		CredentialsSealed: p.sealCredentials(creds),
		Payload:           hostenv.MustMarshalJSON(pl),
		ImportRefKeys:     []string{gaiaID, email, pl.Alias},
		CreatedAt:         hostenv.ParseTimestampMs(raw["created_at"]),
		LastUsedAt:        hostenv.ParseTimestampMs(raw["last_used"]),
	}, true, nil
}

func (p *Plugin) ExportCockpitItem(acc spi.StoredAccount, rawCreds json.RawMessage) (map[string]any, bool) {
	pl := decodePayload(acc)
	var cm map[string]any
	_ = json.Unmarshal(rawCreds, &cm)
	rt := hostenv.FirstString(cm, "refreshToken", "refresh_token")
	at := hostenv.FirstString(cm, "accessToken", "access_token")
	if rt == "" && at == "" {
		return nil, false
	}
	item := map[string]any{
		"id":            acc.ID,
		"email":         spi.NonEmptyOr(pl.Email, acc.Identity),
		"gaia_id":       pl.GaiaID,
		"profile_name":  pl.ProfileName,
		"alias":         pl.Alias,
		"refresh_token": rt,
		"access_token":  at,
		"scopes":        pl.Scopes,
		"plan_type":     pl.PlanType,
		"created_at":    acc.CreatedAt / 1000,
		"last_used":     acc.LastUsedAt / 1000,
	}
	if pl.PlanType != "" {
		item["plan_tier"] = pl.PlanType
	}
	if len(acc.Tags) > 0 {
		item["tags"] = acc.Tags
	}
	if acc.Notes != "" {
		item["notes"] = acc.Notes
	}
	return item, true
}

func (p *Plugin) ImportTokens(ctx context.Context, text string) (int, int, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return 0, 0, errors.New("请粘贴 Gemini Desktop Refresh Token / Access Token 或导出 JSON")
	}
	var cmds []spi.UpsertAccountCmd
	var root any
	if err := json.Unmarshal([]byte(trimmed), &root); err == nil {
		switch v := root.(type) {
		case []any:
			for _, it := range v {
				if m, ok := it.(map[string]any); ok {
					if cmd, claimed, _ := p.ClaimImportItem(m, PlatformID); claimed {
						cmds = append(cmds, cmd)
					}
				}
			}
		case map[string]any:
			if arr, ok := v["accounts"].([]any); ok {
				for _, it := range arr {
					if m, ok := it.(map[string]any); ok {
						if cmd, claimed, _ := p.ClaimImportItem(m, PlatformID); claimed {
							cmds = append(cmds, cmd)
						}
					}
				}
			} else if cmd, claimed, _ := p.ClaimImportItem(v, PlatformID); claimed {
				cmds = append(cmds, cmd)
			}
		}
	} else {
		for _, line := range strings.Split(trimmed, "\n") {
			tok := strings.TrimSpace(line)
			if tok == "" {
				continue
			}
			var creds Credentials
			if strings.HasPrefix(tok, "ya29.") {
				creds.AccessToken = tok
			} else {
				creds.RefreshToken = tok
			}
			accessTok := creds.AccessToken
			if accessTok == "" && creds.RefreshToken != "" {
				if exchanged, exErr := p.refreshAccessToken(ctx, creds); exErr == nil && exchanged.AccessToken != "" {
					accessTok = exchanged.AccessToken
					creds.AccessToken = exchanged.AccessToken
					if exchanged.RefreshToken != "" {
						creds.RefreshToken = exchanged.RefreshToken
					}
					if exchanged.IDToken != "" {
						creds.IDToken = exchanged.IDToken
					}
				}
			}
			var cmd spi.UpsertAccountCmd
			if accessTok != "" {
				cmd, _ = p.buildUpsertFromTokens(ctx, oauthTokenResponse{AccessToken: accessTok, RefreshToken: creds.RefreshToken}, creds, "", "")
			} else {
				id := accountIDFromSeed(tok)
				pl := Payload{TokenFingerprint: TokenFingerprint(creds.RefreshToken, nil)}
				cmd = spi.UpsertAccountCmd{
					ID:                id,
					Platform:          PlatformID,
					Identity:          "gemini_" + id[len(id)-6:],
					DisplayName:       "Gemini Account",
					CredentialsSealed: p.sealCredentials(creds),
					Payload:           hostenv.MustMarshalJSON(pl),
				}
			}
			cmds = append(cmds, cmd)
		}
	}
	if len(cmds) == 0 {
		return 0, 0, errors.New("未识别到有效的 Gemini Desktop 凭据")
	}
	added, updated := 0, 0
	for _, cmd := range cmds {
		_, isNew, err := p.svc.Store.UpsertAccount(ctx, cmd)
		if err != nil {
			return added, updated, err
		}
		if isNew {
			added++
		} else {
			updated++
		}
	}
	return added, updated, nil
}
