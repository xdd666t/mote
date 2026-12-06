package cursor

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
	"mote/backend/internal/core/contract"
)

type Plugin struct {
	svc        spi.RuntimeServices
	APIBaseURL string
	WebBaseURL string

	oauthMu sync.Mutex
	pending *pendingOAuth

	fetcher *cursorUsageFetcher
}

var (
	_ spi.PlatformPlugin   = (*Plugin)(nil)
	_ spi.OAuthCapable     = (*Plugin)(nil)
	_ spi.InstanceCapable  = (*Plugin)(nil)
	_ spi.UsageCapable     = (*Plugin)(nil)
	_ spi.TransferCapable  = (*Plugin)(nil)
	_ spi.SettingsCapable  = (*Plugin)(nil)
	_ spi.CustomRPCCapable = (*Plugin)(nil)
)

func New() *Plugin {
	return &Plugin{
		APIBaseURL: cursorDefaultAPIBase,
		WebBaseURL: cursorDefaultWebBase,
	}
}

func (p *Plugin) Init(svc spi.RuntimeServices) {
	p.svc = svc
	cacheDir := ""
	if svc.Host != nil && svc.Host.Paths().DataDir != "" {
		cacheDir = filepath.Join(svc.Host.Paths().DataDir, "ai_usage", PlatformID)
	}
	p.fetcher = newCursorUsageFetcher(cacheDir)
}

func (p *Plugin) Contract() contract.FeatureContract {
	return contract.FeatureContract{
		ID:          PlatformID,
		RPCPrefixes: []string{"cursor."},
		RPCSchemas: []contract.RPCSchemaEntry{
			{Method: "cursor.importTokens", ReqTS: "{ text: string }", RespTS: "{ added: number; updated: number }"},
		},
		FrontendPkg:      "feature/cursor-ui",
		TraceConstPrefix: "CURSOR",
	}
}

func (p *Plugin) RegisterRPC(reg contract.RPCRegistrar) {
	reg.Register("cursor.importTokens", func(ctx context.Context, raw json.RawMessage) (any, error) {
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

func (p *Plugin) apiBase() string {
	if p.APIBaseURL != "" {
		return strings.TrimRight(p.APIBaseURL, "/")
	}
	return cursorDefaultAPIBase
}

func (p *Plugin) webBase() string {
	if p.WebBaseURL != "" {
		return strings.TrimRight(p.WebBaseURL, "/")
	}
	return cursorDefaultWebBase
}

func (p *Plugin) dataRoot() string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(p.svc.Host.HomeDir(), "Library", "Application Support", "Cursor")
	case "linux":
		return filepath.Join(p.svc.Host.HomeDir(), ".config", "Cursor")
	default:
		return filepath.Join(p.svc.Host.AppDataDir(), "Cursor")
	}
}

func (p *Plugin) stateDBPath() string {
	return filepath.Join(p.dataRoot(), "User", "globalStorage", "state.vscdb")
}

func (p *Plugin) openCredentials(acc spi.StoredAccount) Credentials {
	m := hostenv.UnsealJSONMap(p.svc.Host, acc.CredentialsSealed)
	if m == nil {
		return Credentials{}
	}
	c := Credentials{
		AccessToken:  hostenv.FirstString(m, "accessToken"),
		RefreshToken: hostenv.FirstString(m, "refreshToken"),
	}
	if v, ok := m["authRaw"].(map[string]any); ok {
		c.AuthRaw = v
	}
	if v, ok := m["usageRaw"].(map[string]any); ok {
		c.UsageRaw = v
	}
	return c
}

func (p *Plugin) sealCredentials(c Credentials) string {
	m := map[string]any{}
	if c.AccessToken != "" {
		m["accessToken"] = c.AccessToken
	}
	if c.RefreshToken != "" {
		m["refreshToken"] = c.RefreshToken
	}
	if len(c.AuthRaw) > 0 {
		m["authRaw"] = c.AuthRaw
	}
	if len(c.UsageRaw) > 0 {
		m["usageRaw"] = c.UsageRaw
	}
	return hostenv.SealJSONMap(p.svc.Host, m)
}

func (p *Plugin) ResolveExecutable(customPaths map[string]string) spi.ExecutableTarget {
	if customPaths != nil {
		if c := strings.TrimSpace(customPaths[PlatformID]); c != "" && hostenv.FileExistsRegular(c) {
			return spi.ExecutableTarget{InstallKind: "exe", ExePath: c}
		}
	}
	if runtime.GOOS == "windows" && p.svc.Host != nil {
		local := p.svc.Host.LocalAppDir()
		dirs := []string{filepath.Join(local, "Programs", "cursor"), filepath.Join(local, "Programs", "Cursor"), filepath.Join(local, "Cursor")}
		if !p.svc.Host.IsolatedHost() {
			if pf := os.Getenv("PROGRAMFILES"); pf != "" {
				dirs = append(dirs, filepath.Join(pf, "cursor"), filepath.Join(pf, "Cursor"))
			}
		}
		for _, dir := range dirs {
			if cand := filepath.Join(dir, "Cursor.exe"); hostenv.FileExistsRegular(cand) {
				return spi.ExecutableTarget{InstallKind: "exe", ExePath: cand}
			}
		}
	}
	return spi.ExecutableTarget{InstallKind: "none"}
}

func (p *Plugin) StopClient(ctx context.Context, _ string) error {
	return p.svc.Host.Launcher().StopProcessTree(ctx, []string{"Cursor.exe"}, nil, 6*time.Second)
}

func (p *Plugin) LaunchClient(ctx context.Context, _ string) error {
	gs := p.svc.Store.GetGlobalSettings(ctx)
	exe := p.ResolveExecutable(gs.CustomClientPaths)
	if exe.ExePath == "" {
		return errors.New("未检测到本机 Cursor 客户端路径，请在设置中指定")
	}
	_, err := p.svc.Host.Launcher().LaunchDetachedWithEnv(exe.ExePath, nil, nil, "")
	return err
}

func (p *Plugin) ReconcileClient(ctx context.Context, accs []spi.StoredAccount, activeID string) (spi.ClientStatus, string) {
	gs := p.svc.Store.GetGlobalSettings(ctx)
	exe := p.ResolveExecutable(gs.CustomClientPaths)
	running := p.svc.Host.Launcher().IsAnyImageRunning([]string{"Cursor.exe"})
	dbPath := p.stateDBPath()
	local, err := p.readLocalAuth()
	credOK := err == nil && local.AccessToken != ""
	matchedID := ""
	if credOK {
		for _, a := range accs {
			pl := decodePayload(a)
			if (pl.AuthID != "" && local.AuthID != "" && strings.EqualFold(pl.AuthID, local.AuthID)) ||
				(a.Identity != "" && !strings.EqualFold(a.Identity, "unknown@cursor.local") && strings.EqualFold(a.Identity, local.Email)) {
				matchedID = a.ID
				break
			}
			if p.openCredentials(a).AccessToken == local.AccessToken {
				matchedID = a.ID
				break
			}
		}
	}
	st := spi.ClientStatus{
		Platform: PlatformID, DisplayName: "Cursor", Detected: credOK || exe.ExePath != "", Running: running,
		CredentialPath: dbPath, ClientExePath: exe.ExePath, ClientExeExists: exe.ExePath != "",
		InstallKind: exe.InstallKind, ActiveAccountID: spi.NonEmptyOr(matchedID, activeID), DiskMatched: matchedID != "",
	}
	for _, a := range accs {
		if a.ID == st.ActiveAccountID {
			pl := decodePayload(a)
			st.ActiveLabel = spi.NonEmptyOr(pl.Name, spi.NonEmptyOr(a.DisplayName, a.Identity))
			break
		}
	}
	return st, matchedID
}

func (p *Plugin) ClaimImportItem(raw map[string]any, hint string) (spi.UpsertAccountCmd, bool, error) {
	hintLow := strings.ToLower(strings.TrimSpace(hint))
	tokRaw := hostenv.FirstString(raw, "accessToken", "access_token", "WorkosCursorSessionToken", "sessionToken", "token")
	tok, uid := normalizeAccessToken(tokRaw)
	if tok == "" {
		return spi.UpsertAccountCmd{}, false, nil
	}
	isCursor := hintLow == PlatformID || raw["membershipType"] != nil || raw["WorkosCursorSessionToken"] != nil ||
		strings.Contains(tokRaw, "WorkosCursorSessionToken=") || strings.Contains(tokRaw, "::") ||
		raw["authId"] != nil
	if !isCursor {
		return spi.UpsertAccountCmd{}, false, nil
	}
	authID := spi.NonEmptyOr(hostenv.FirstString(raw, "authId", "auth_id"), spi.NonEmptyOr(extractAuthIDFromJWT(tok), uid))
	email := strings.ToLower(spi.NonEmptyOr(hostenv.FirstString(raw, "email"), "unknown@cursor.local"))
	in := upsertInput{
		Email:              email,
		AuthID:             authID,
		Name:               hostenv.FirstString(raw, "name", "displayName"),
		MembershipType:     hostenv.FirstString(raw, "membershipType", "membership_type"),
		SubscriptionStatus: hostenv.FirstString(raw, "subscriptionStatus", "subscription_status"),
		SignUpType:         hostenv.FirstString(raw, "signUpType", "sign_up_type"),
		AccessToken:        tok,
		RefreshToken:       hostenv.FirstString(raw, "refreshToken", "refresh_token"),
		AuthRaw:            raw,
	}
	return p.buildUpsertCmd(in, ""), true, nil
}

func (p *Plugin) SanitizeExportAccount(acc spi.PortableAccount, mode string) spi.PortableAccount {
	if mode == "sanitized" {
		acc.Credentials = nil
	}
	return acc
}
