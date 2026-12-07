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
	"mote/backend/internal/ai/usage"
)

type Plugin struct {
	svc           spi.RuntimeServices
	APIBase       string
	wbKeyMu       sync.Mutex
	wbKeyCache    wbKeyState
	WBKeyOverride *wbOfficialKey
	scanner       *wbUsageScanner
	calibrator    *usage.QuotaCalibrator
}

var (
	_ spi.PlatformPlugin   = (*Plugin)(nil)
	_ spi.OAuthCapable     = (*Plugin)(nil)
	_ spi.CheckinCapable   = (*Plugin)(nil)
	_ spi.InstanceCapable  = (*Plugin)(nil)
	_ spi.UsageCapable            = (*Plugin)(nil)
	_ spi.UsageRecoveryCapable    = (*Plugin)(nil)
	_ spi.UsageCalibrationCapable = (*Plugin)(nil)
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
	p.calibrator = usage.NewQuotaCalibrator(cacheDir)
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
	matchedID := p.identifyDiskAccount(ctx, accs)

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

func (p *Plugin) identifyDiskAccount(ctx context.Context, accs []spi.StoredAccount) string {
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
		if cached == nil && p.svc.Host != nil && !p.svc.Host.IsolatedHost() {
			fetchCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			if key, kErr := p.getOfficialKey(fetchCtx); kErr == nil {
				cached = key
			}
			cancel()
		}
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

func (p *Plugin) ImportAliases() []string {
	return []string{PlatformID}
}

func (p *Plugin) CockpitGroupConfigKeys() []string {
	return nil
}

func (p *Plugin) DedupeImportKey(cmd spi.UpsertAccountCmd) string {
	return strings.ToLower(cmd.ID)
}

// ClaimImportItem 认领 cockpit-tools / JSON 导出的 WorkBuddy 账号（保留 auth_raw / profile_raw / quota_raw / 签到与标签）。
func (p *Plugin) ClaimImportItem(raw map[string]any, hint string) (spi.UpsertAccountCmd, bool, error) {
	hintLow := strings.ToLower(strings.TrimSpace(hint))
	isWBHint := hintLow == PlatformID || strings.Contains(hintLow, "workbuddy")

	authRawObj, _ := raw["auth_raw"].(map[string]any)
	if authRawObj == nil {
		authRawObj, _ = raw["auth"].(map[string]any)
	}
	if authRawObj == nil {
		if rawStr := hostenv.FirstString(raw, "authRaw"); rawStr != "" {
			_ = json.Unmarshal([]byte(rawStr), &authRawObj)
		}
	}
	profileRawObj, _ := raw["profile_raw"].(map[string]any)
	if profileRawObj == nil {
		profileRawObj, _ = raw["account"].(map[string]any)
	}
	if profileRawObj == nil {
		if rawStr := hostenv.FirstString(raw, "profileRaw"); rawStr != "" {
			_ = json.Unmarshal([]byte(rawStr), &profileRawObj)
		}
	}
	quotaRawObj, _ := raw["quota_raw"].(map[string]any)

	tok := hostenv.FirstString(raw, "access_token", "accessToken", "token")
	if tok == "" && authRawObj != nil {
		tok = hostenv.FirstString(authRawObj, "accessToken", "access_token")
	}
	if tok == "" && isWBHint {
		tok = hostenv.FirstString(raw, "raw_token")
	}
	if tok == "" {
		return spi.UpsertAccountCmd{}, false, nil
	}
	hasWBShape := isWBHint ||
		hostenv.FirstString(raw, "enterprise_id", "enterpriseId", "domain") == wbDefaultDomain ||
		quotaRawObj != nil || profileRawObj != nil || authRawObj != nil ||
		raw["payment_type"] != nil || raw["dosage_notify_code"] != nil || raw["checkin_streak"] != nil
	if !hasWBShape {
		return spi.UpsertAccountCmd{}, false, nil
	}

	uidFromTok, cleanTok := extractWBTokenParts(tok)
	uid := spi.NonEmptyOr(hostenv.FirstString(raw, "uid"), spi.NonEmptyOr(hostenv.FirstString(profileRawObj, "uid", "id"), uidFromTok))
	nick := spi.NonEmptyOr(hostenv.FirstString(raw, "nickname", "name", "displayName"), hostenv.FirstString(profileRawObj, "nickname", "label"))
	email := spi.NonEmptyOr(hostenv.FirstString(raw, "email"), spi.NonEmptyOr(hostenv.FirstString(profileRawObj, "email"), spi.NonEmptyOr(nick, spi.NonEmptyOr(uid, "unknown"))))
	entID := spi.NonEmptyOr(hostenv.FirstString(raw, "enterprise_id", "enterpriseId"), hostenv.FirstString(profileRawObj, "enterpriseId", "enterprise_id"))
	entName := spi.NonEmptyOr(hostenv.FirstString(raw, "enterprise_name", "enterpriseName"), hostenv.FirstString(profileRawObj, "enterpriseName", "enterprise_name"))
	domain := spi.NonEmptyOr(hostenv.FirstString(raw, "domain"), hostenv.FirstString(authRawObj, "domain"))
	payType := hostenv.FirstString(raw, "payment_type", "paymentType")
	expAt := parseWBTokenExpiryMs(raw)
	if expAt == 0 && authRawObj != nil {
		expAt = parseWBTokenExpiryMs(authRawObj)
	}

	var checkin *CheckinInfo
	if streak, hasStreak := hostenv.JSONInt64Field(raw, "checkin_streak", "checkinStreak"); hasStreak || raw["last_checkin_time"] != nil {
		lastTs, _ := hostenv.JSONInt64Field(raw, "last_checkin_time", "lastCheckinTime")
		lastMs := hostenv.ParseTimestampMs(lastTs)
		checkedToday := lastMs > 0 && time.UnixMilli(lastMs).Format("2006-01-02") == time.Now().Format("2006-01-02")
		var todayCredit int64
		if rw, ok := raw["checkin_rewards"].(map[string]any); ok {
			todayCredit, _ = hostenv.JSONInt64Field(rw, "credit", "todayCredit")
		}
		checkin = &CheckinInfo{
			CheckedInToday: checkedToday,
			Active:         true,
			StreakDays:     int(streak),
			TodayCredit:    todayCredit,
			LastCheckinAt:  lastMs,
		}
	}

	pl := Payload{
		UID: uid, Nickname: nick, EnterpriseID: entID, EnterpriseName: entName,
		Domain: domain, TokenType: spi.NonEmptyOr(hostenv.FirstString(raw, "token_type", "tokenType"), spi.NonEmptyOr(hostenv.FirstString(authRawObj, "tokenType", "token_type"), "Bearer")),
		ExpiresAt: expAt, PaymentType: payType, Checkin: checkin,
	}
	creds := Credentials{
		AccessToken:  cleanTok,
		RefreshToken: spi.NonEmptyOr(hostenv.FirstString(raw, "refresh_token", "refreshToken"), hostenv.FirstString(authRawObj, "refreshToken", "refresh_token")),
	}
	if authRawObj != nil {
		if b, err := json.Marshal(authRawObj); err == nil {
			creds.AuthRaw = string(b)
		}
	}
	if profileRawObj != nil {
		if b, err := json.Marshal(profileRawObj); err == nil {
			creds.ProfileRaw = string(b)
		}
	}
	var quotaRaw json.RawMessage
	if quotaRawObj != nil {
		if b, err := json.Marshal(quotaRawObj); err == nil {
			creds.QuotaRaw = string(b)
		}
		if q := buildQuotaFromRaw(quotaRawObj, profileRawObj, payType, time.Now().UnixMilli()); q != nil {
			quotaRaw = hostenv.MustMarshalJSON(q)
		}
	} else if qm, ok := raw["quota"].(map[string]any); ok && len(qm) > 0 {
		if b, err := json.Marshal(qm); err == nil {
			var q Quota
			if json.Unmarshal(b, &q) == nil {
				quotaRaw = b
			}
		}
	}
	var refs []string
	for _, r := range []string{email, uid, hostenv.FirstString(raw, "id")} {
		if r != "" {
			refs = append(refs, strings.ToLower(r))
		}
	}
	seed := spi.NonEmptyOr(uid, spi.NonEmptyOr(email, cleanTok))
	return spi.UpsertAccountCmd{
		ID: spi.StableID("workbuddy", seed), Platform: PlatformID, Identity: email, DisplayName: nick,
		Tags:  hostenv.ExtractStringSlice(raw, "tags"),
		Notes: hostenv.FirstString(raw, "notes", "note", "account_note"),
		CredentialsSealed: p.sealCredentials(creds),
		Payload:           hostenv.MustMarshalJSON(pl),
		Quota:             quotaRaw,
		ImportRefKeys:     refs,
	}, true, nil
}

func (p *Plugin) SanitizeExportAccount(acc spi.PortableAccount, mode string) spi.PortableAccount {
	if mode == "sanitized" {
		acc.Credentials = nil
		return acc
	}
	acc.Credentials = hostenv.StripJSONKeys(acc.Credentials, "quotaRaw")
	return acc
}
