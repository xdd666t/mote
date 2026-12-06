package trae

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
	svc           spi.RuntimeServices
	CNAPIBase     string
	GlobalAPIBase string

	oauthMu sync.Mutex
	pending *pendingOAuth

	fetcher *traeUsageFetcher
}

var (
	_ spi.PlatformPlugin  = (*Plugin)(nil)
	_ spi.OAuthCapable    = (*Plugin)(nil)
	_ spi.CheckinCapable  = (*Plugin)(nil)
	_ spi.InstanceCapable = (*Plugin)(nil)
	_ spi.UsageCapable    = (*Plugin)(nil)
	_ spi.TransferCapable = (*Plugin)(nil)
	_ spi.SettingsCapable = (*Plugin)(nil)
	_ spi.CustomRPCCapable = (*Plugin)(nil)
)

func New() *Plugin {
	return &Plugin{
		CNAPIBase:     traeAPIOriginCN,
		GlobalAPIBase: traeAPIOriginNormal,
	}
}

func (p *Plugin) Init(svc spi.RuntimeServices) {
	p.svc = svc
	cacheDir := ""
	if svc.Host != nil && svc.Host.Paths().DataDir != "" {
		cacheDir = filepath.Join(svc.Host.Paths().DataDir, "ai_usage", PlatformID)
	}
	p.fetcher = newTraeUsageFetcher(cacheDir)
}

func (p *Plugin) Contract() contract.FeatureContract {
	return contract.FeatureContract{
		ID:          PlatformID,
		RPCPrefixes: []string{"trae."},
		RPCSchemas: []contract.RPCSchemaEntry{
			{Method: "trae.importTokens", ReqTS: "{ text: string; variant?: string }", RespTS: "{ added: number; updated: number }"},
		},
		FrontendPkg:      "feature/trae-ui",
		TraceConstPrefix: "TRAE",
	}
}

func (p *Plugin) RegisterRPC(reg contract.RPCRegistrar) {
	reg.Register("trae.importTokens", func(ctx context.Context, raw json.RawMessage) (any, error) {
		in, err := contract.DecodeParams[struct {
			Text    string `json:"text"`
			Variant string `json:"variant"`
		}](raw)
		if err != nil {
			return nil, err
		}
		added, updated, err := p.ImportTokens(ctx, in.Text, in.Variant)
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
		AccessToken:    hostenv.FirstString(m, "accessToken"),
		RefreshToken:   hostenv.FirstString(m, "refreshToken"),
		AuthRaw:        hostenv.FirstString(m, "authRaw"),
		ProfileRaw:     hostenv.FirstString(m, "profileRaw"),
		EntitlementRaw: hostenv.FirstString(m, "entitlementRaw"),
		UsageRaw:       hostenv.FirstString(m, "usageRaw"),
		ServerRaw:      hostenv.FirstString(m, "serverRaw"),
		DeviceKeyPair:  hostenv.FirstString(m, "deviceKeyPair"),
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
	if c.EntitlementRaw != "" {
		m["entitlementRaw"] = c.EntitlementRaw
	}
	if c.UsageRaw != "" {
		m["usageRaw"] = c.UsageRaw
	}
	if c.ServerRaw != "" {
		m["serverRaw"] = c.ServerRaw
	}
	if c.DeviceKeyPair != "" {
		m["deviceKeyPair"] = c.DeviceKeyPair
	}
	return hostenv.SealJSONMap(p.svc.Host, m)
}

func (p *Plugin) ResolveExecutable(customPaths map[string]string) spi.ExecutableTarget {
	for _, v := range allTraeVariants {
		if t := p.resolveVariantExecutable(v, customPaths); t.ExePath != "" {
			return t
		}
	}
	return spi.ExecutableTarget{InstallKind: "none"}
}

func (p *Plugin) resolveVariantExecutable(variant string, customPaths map[string]string) spi.ExecutableTarget {
	spec := specForVariant(variant)
	if customPaths != nil {
		if c := strings.TrimSpace(customPaths[spec.Variant]); c != "" && hostenv.FileExistsRegular(c) {
			return spi.ExecutableTarget{InstallKind: "exe", ExePath: c}
		}
	}
	if runtime.GOOS == "windows" && p.svc.Host != nil {
		local := p.svc.Host.LocalAppDir()
		dirs := []string{
			filepath.Join(local, "Programs", spec.DataDirName),
			filepath.Join(local, spec.DataDirName),
		}
		if !p.svc.Host.IsolatedHost() {
			if pf := os.Getenv("PROGRAMFILES"); pf != "" {
				dirs = append(dirs, filepath.Join(pf, spec.DataDirName))
			}
		}
		for _, dir := range dirs {
			for _, exe := range spec.WindowsExes {
				if cand := filepath.Join(dir, exe); hostenv.FileExistsRegular(cand) {
					return spi.ExecutableTarget{InstallKind: "exe", ExePath: cand}
				}
			}
		}
	}
	return spi.ExecutableTarget{InstallKind: "none"}
}

func (p *Plugin) StopClient(ctx context.Context, target string) error {
	var imgs []string
	if strings.TrimSpace(target) != "" {
		imgs = specForVariant(target).WindowsExes
	} else {
		for _, v := range allTraeVariants {
			imgs = append(imgs, specForVariant(v).WindowsExes...)
		}
	}
	return p.svc.Host.Launcher().StopProcessTree(ctx, imgs, nil, 6*time.Second)
}

func (p *Plugin) LaunchClient(ctx context.Context, target string) error {
	gs := p.svc.Store.GetGlobalSettings(ctx)
	var exe spi.ExecutableTarget
	if strings.TrimSpace(target) != "" {
		exe = p.resolveVariantExecutable(target, gs.CustomClientPaths)
	} else {
		exe = p.ResolveExecutable(gs.CustomClientPaths)
	}
	if exe.ExePath == "" {
		return errors.New("未检测到本机 Trae 客户端路径，请在设置中指定")
	}
	_, err := p.svc.Host.Launcher().LaunchDetachedWithEnv(exe.ExePath, nil, nil, "")
	return err
}

func (p *Plugin) ReconcileClient(ctx context.Context, accs []spi.StoredAccount, activeID string) (spi.ClientStatus, string) {
	gs := p.svc.Store.GetGlobalSettings(ctx)
	var targets []spi.ClientTargetStatus
	anyDetected, anyRunning := false, false
	primaryExe, primaryCred, matchedID := "", "", ""

	for _, v := range allTraeVariants {
		spec := specForVariant(v)
		exe := p.resolveVariantExecutable(v, gs.CustomClientPaths)
		running := p.svc.Host.Launcher().IsAnyImageRunning(spec.WindowsExes)
		storPath := p.storagePathForVariant(v)
		localAuth, authErr := readTraeLocalAuth(storPath, v)
		hasCred := authErr == nil && localAuth.AccessToken != ""
		det := hasCred || exe.ExePath != ""
		if det {
			anyDetected = true
			if primaryExe == "" && exe.ExePath != "" {
				primaryExe = exe.ExePath
			}
			if primaryCred == "" && hasCred {
				primaryCred = storPath
			}
		}
		if running {
			anyRunning = true
		}
		var tMatch, tLabel string
		if hasCred {
			for _, a := range accs {
				pl := decodePayload(a)
				if pl.Variant != v {
					continue
				}
				if (pl.UserID != "" && localAuth.UserID == pl.UserID) ||
					(a.Identity != "" && a.Identity != "unknown" && strings.EqualFold(a.Identity, localAuth.Email)) {
					tMatch = a.ID
					tLabel = spi.NonEmptyOr(pl.Nickname, spi.NonEmptyOr(a.DisplayName, a.Identity))
					if matchedID == "" || a.ID == activeID {
						matchedID = a.ID
					}
					break
				}
			}
		}
		targets = append(targets, spi.ClientTargetStatus{
			ID: v, Label: spec.DisplayName, Detected: det, Running: running,
			Path: exe.ExePath, ActiveAccountID: tMatch, ActiveLabel: tLabel, Synced: tMatch != "",
		})
	}
	st := spi.ClientStatus{
		Platform: PlatformID, DisplayName: "Trae", Detected: anyDetected, Running: anyRunning,
		CredentialPath: primaryCred, ClientExePath: primaryExe, ClientExeExists: primaryExe != "",
		InstallKind: func() string {
			if primaryExe != "" {
				return "exe"
			}
			return "none"
		}(),
		ActiveAccountID: spi.NonEmptyOr(matchedID, activeID), DiskMatched: matchedID != "", Targets: targets,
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

func (p *Plugin) ClaimImportItem(raw map[string]any, hint string) (spi.UpsertAccountCmd, bool, error) {
	hintLow := strings.ToLower(strings.TrimSpace(hint))
	tok := hostenv.FirstString(raw, "access_token", "accessToken", "token")
	if tok == "" {
		return spi.UpsertAccountCmd{}, false, nil
	}
	isTraeHint := hintLow == PlatformID || strings.Contains(hintLow, "trae") ||
		raw["trae_auth_raw"] != nil || raw["entitlement_raw"] != nil || raw["platformId"] != nil
	if !isTraeHint {
		return spi.UpsertAccountCmd{}, false, nil
	}
	variant := detectTraeVariantFromMaps(hint, raw)
	uid := hostenv.FirstString(raw, "user_id", "userId", "uid")
	email := strings.ToLower(spi.NonEmptyOr(hostenv.FirstString(raw, "email"), "unknown"))
	nick := hostenv.FirstString(raw, "nickname", "screen_name", "name")
	in := upsertInput{
		Email: email, UserID: uid, Nickname: nick, Variant: variant,
		Region:       hostenv.FirstString(raw, "region", "storeRegion"),
		PlanType:     hostenv.FirstString(raw, "plan_type", "planType"),
		AccessToken:  tok,
		RefreshToken: hostenv.FirstString(raw, "refresh_token", "refreshToken"),
		ExpiresAt:    hostenv.ParseTimestampMs(raw["expires_at"]),
	}
	if in.ExpiresAt == 0 {
		in.ExpiresAt = hostenv.ParseTimestampMs(raw["expiresAt"])
	}
	return p.buildUpsertCmd(in, ""), true, nil
}

func (p *Plugin) SanitizeExportAccount(acc spi.PortableAccount, mode string) spi.PortableAccount {
	if mode == "sanitized" {
		acc.Credentials = nil
	}
	return acc
}
