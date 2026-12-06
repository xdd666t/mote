package workbuddy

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
)

type Plugin struct {
	svc           spi.RuntimeServices
	APIBase       string
	wbKeyMu       sync.Mutex
	wbKeyCache    wbKeyState
	WBKeyOverride *wbOfficialKey
	scanner       *wbUsageScanner
}

var (
	_ spi.PlatformPlugin   = (*Plugin)(nil)
	_ spi.OAuthCapable     = (*Plugin)(nil)
	_ spi.CheckinCapable   = (*Plugin)(nil)
	_ spi.InstanceCapable  = (*Plugin)(nil)
	_ spi.UsageCapable     = (*Plugin)(nil)
	_ spi.AutoGuardCapable = (*Plugin)(nil)
	_ spi.TransferCapable  = (*Plugin)(nil)
	_ spi.SettingsCapable  = (*Plugin)(nil)
)

func New() *Plugin {
	return &Plugin{APIBase: "https://copilot.tencent.com"}
}

func (p *Plugin) Init(svc spi.RuntimeServices) {
	p.svc = svc
	cacheDir := ""
	if svc.Host != nil && svc.Host.Paths().DataDir != "" {
		cacheDir = filepath.Join(svc.Host.Paths().DataDir, "ai_usage", PlatformID)
	}
	p.scanner = newWBUsageScanner(cacheDir)
}

func (p *Plugin) openCredentials(acc spi.StoredAccount) Credentials {
	m := hostenv.UnsealJSONMap(p.svc.Host, acc.CredentialsSealed)
	if m == nil {
		return Credentials{}
	}
	return Credentials{
		AccessToken:  hostenv.FirstString(m, "accessToken"),
		RefreshToken: hostenv.FirstString(m, "refreshToken"),
		AuthRaw:      hostenv.FirstString(m, "authRaw"),
		ProfileRaw:   hostenv.FirstString(m, "profileRaw"),
		QuotaRaw:     hostenv.FirstString(m, "quotaRaw"),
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
	if c.AuthRaw != "" {
		m["authRaw"] = c.AuthRaw
	}
	if c.ProfileRaw != "" {
		m["profileRaw"] = c.ProfileRaw
	}
	if c.QuotaRaw != "" {
		m["quotaRaw"] = c.QuotaRaw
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
		cands := []string{
			filepath.Join(local, "Programs", "WorkBuddy", "WorkBuddy.exe"),
			filepath.Join(local, "WorkBuddy", "WorkBuddy.exe"),
		}
		if !p.svc.Host.IsolatedHost() {
			if pf := os.Getenv("PROGRAMFILES"); pf != "" {
				cands = append(cands, filepath.Join(pf, "WorkBuddy", "WorkBuddy.exe"))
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

func (p *Plugin) StopClient(ctx context.Context, _ string) error {
	return p.svc.Host.Launcher().StopProcessTree(ctx, []string{"WorkBuddy.exe", "WorkBuddy-app.exe"}, nil, 6*time.Second)
}

func (p *Plugin) LaunchClient(ctx context.Context, _ string) error {
	gs := p.svc.Store.GetGlobalSettings(ctx)
	exe := p.ResolveExecutable(gs.CustomClientPaths)
	if exe.ExePath == "" {
		return errors.New("未检测到本机 WorkBuddy 客户端路径，请在设置中指定")
	}
	_, err := p.svc.Host.Launcher().LaunchDetachedWithEnv(exe.ExePath, nil, nil, "")
	return err
}

func (p *Plugin) ReconcileClient(ctx context.Context, accs []spi.StoredAccount, activeID string) (spi.ClientStatus, string) {
	gs := p.svc.Store.GetGlobalSettings(ctx)
	exe := p.ResolveExecutable(gs.CustomClientPaths)
	hasCred, credPath := p.detectLocalCredential()
	running := p.svc.Host.Launcher().IsAnyImageRunning([]string{"WorkBuddy.exe", "WorkBuddy-app.exe"})
	matchedID := p.identifyDiskAccount(accs)

	st := spi.ClientStatus{
		Platform: PlatformID, DisplayName: "WorkBuddy",
		Detected: hasCred || exe.ExePath != "", Running: running,
		CredentialPath: credPath, ClientExePath: exe.ExePath, ClientExeExists: exe.ExePath != "",
		InstallKind: exe.InstallKind, ActiveAccountID: spi.NonEmptyOr(matchedID, activeID),
		DiskMatched: matchedID != "",
	}
	for _, a := range accs {
		if a.ID == st.ActiveAccountID {
			pl := decodePayload(a)
			st.ActiveLabel = spi.NonEmptyOr(pl.Nickname, spi.NonEmptyOr(a.DisplayName, a.Identity))
			break
		}
	}
	return st, matchedID
}

func (p *Plugin) identifyDiskAccount(accs []spi.StoredAccount) string {
	authFile := p.authFilePath()
	if !hostenv.FileExistsRegular(authFile) || hostenv.FileExistsRegular(logoutMarkerPath(authFile)) {
		return ""
	}
	raw, err := os.ReadFile(authFile)
	if err != nil {
		return ""
	}
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		return ""
	}
	if containsWBEncryptedWrapper(doc) {
		p.wbKeyMu.Lock()
		cached := p.wbKeyCache.key
		p.wbKeyMu.Unlock()
		if cached != nil {
			_ = decodeWBSessionWithKey(doc, cached)
		}
	}
	accObj, _ := doc["account"].(map[string]any)
	uid := spi.NonEmptyOr(hostenv.FirstString(doc, "uid"), hostenv.FirstString(accObj, "uid", "id"))
	email := spi.NonEmptyOr(hostenv.FirstString(doc, "email"), hostenv.FirstString(accObj, "email"))
	if uid == "" {
		if tok := extractWBJSONAccessToken(doc); tok != "" {
			uid, _ = extractWBTokenParts(tok)
		}
	}
	for _, a := range accs {
		pl := decodePayload(a)
		if (uid != "" && strings.EqualFold(pl.UID, uid)) || (strings.Contains(email, "@") && strings.EqualFold(a.Identity, email)) {
			return a.ID
		}
	}
	return ""
}

// ClaimImportItem 认领 cockpit-tools / JSON 导出的 WorkBuddy 账号。
func (p *Plugin) ClaimImportItem(raw map[string]any, hint string) (spi.UpsertAccountCmd, bool, error) {
	hintLow := strings.ToLower(strings.TrimSpace(hint))
	tok := hostenv.FirstString(raw, "access_token", "accessToken", "token")
	if tok == "" {
		return spi.UpsertAccountCmd{}, false, nil
	}
	hasWBShape := hintLow == PlatformID || strings.Contains(hintLow, "workbuddy") ||
		hostenv.FirstString(raw, "enterprise_id", "enterpriseId", "domain") == wbDefaultDomain ||
		raw["quota_raw"] != nil || raw["payment_type"] != nil
	if !hasWBShape {
		return spi.UpsertAccountCmd{}, false, nil
	}
	uid, cleanTok := extractWBTokenParts(tok)
	uid = spi.NonEmptyOr(hostenv.FirstString(raw, "uid"), uid)
	nick := hostenv.FirstString(raw, "nickname", "name", "displayName")
	email := spi.NonEmptyOr(hostenv.FirstString(raw, "email"), spi.NonEmptyOr(nick, spi.NonEmptyOr(uid, "unknown")))
	entID := hostenv.FirstString(raw, "enterprise_id", "enterpriseId")
	entName := hostenv.FirstString(raw, "enterprise_name", "enterpriseName")
	domain := hostenv.FirstString(raw, "domain")
	payType := hostenv.FirstString(raw, "payment_type", "paymentType")
	pl := Payload{
		UID: uid, Nickname: nick, EnterpriseID: entID, EnterpriseName: entName,
		Domain: domain, TokenType: spi.NonEmptyOr(hostenv.FirstString(raw, "token_type", "tokenType"), "Bearer"),
		ExpiresAt: parseWBTokenExpiryMs(raw), PaymentType: payType,
	}
	creds := Credentials{
		AccessToken:  cleanTok,
		RefreshToken: hostenv.FirstString(raw, "refresh_token", "refreshToken"),
	}
	var quotaRaw json.RawMessage
	if qr, ok := raw["quota_raw"].(map[string]any); ok {
		if b, err := json.Marshal(qr); err == nil {
			creds.QuotaRaw = string(b)
		}
		if q := buildQuotaFromRaw(qr, nil, payType, time.Now().UnixMilli()); q != nil {
			quotaRaw = hostenv.MustMarshalJSON(q)
		}
	}
	seed := spi.NonEmptyOr(uid, spi.NonEmptyOr(email, cleanTok))
	return spi.UpsertAccountCmd{
		ID: spi.StableID("workbuddy", seed), Platform: PlatformID, Identity: email, DisplayName: nick,
		Notes: hostenv.FirstString(raw, "notes"), CredentialsSealed: p.sealCredentials(creds),
		Payload: hostenv.MustMarshalJSON(pl), Quota: quotaRaw,
	}, true, nil
}

func (p *Plugin) SanitizeExportAccount(acc spi.PortableAccount, mode string) spi.PortableAccount {
	if mode == "sanitized" {
		acc.Credentials = nil
	}
	return acc
}
