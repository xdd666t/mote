package geminidesktop

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/platform"
)

func accountIDFromSeed(seed string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(seed))))
	return "geminidesktop_" + hex.EncodeToString(sum[:12])
}

func (p *Plugin) supportsNativeDesktop() bool {
	if p.nativeSupportedOverride != nil {
		return p.nativeSupportedOverride()
	}
	return runtime.GOOS == "darwin"
}

func (p *Plugin) macAppSupportRoot() string {
	home := ""
	if p.svc.Host != nil {
		home = p.svc.Host.HomeDir()
	}
	return filepath.Join(home, "Library", "Application Support", macBundleID)
}

func isValidAlias(alias string) bool {
	if !strings.HasPrefix(alias, "user") {
		return false
	}
	suffix := strings.TrimPrefix(alias, "user")
	if len(suffix) == 0 || len(suffix) > 10 {
		return false
	}
	for i := 0; i < len(suffix); i++ {
		if suffix[i] < '0' || suffix[i] > '9' {
			return false
		}
	}
	return true
}

func collectAliases(cfg AccountConfig) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(a string) {
		if isValidAlias(a) && !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	for _, e := range cfg.Stored {
		if e.HasAlias {
			add(e.Alias)
		}
	}
	if cfg.HasActive {
		add(cfg.Active)
	}
	return out
}

func (p *Plugin) loadKeychainKeystore() (Keystore, error) {
	if p.svc.Host == nil || p.svc.Host.Creds() == nil {
		return Keystore{}, errors.New("凭据库未初始化，无法读取 Gemini Safe Storage")
	}
	raw, found, err := p.svc.Host.Creds().Read(platform.CredentialSpec{
		Service: keychainServiceName,
		Account: keychainAccountName,
	})
	if err != nil {
		return Keystore{}, fmt.Errorf("读取 macOS Keychain (%s/%s) 失败: %w", keychainServiceName, keychainAccountName, err)
	}
	if !found || len(raw) == 0 {
		return Keystore{}, errors.New("未在 macOS Keychain 中找到 Gemini Safe Storage / Gemini Keys，请先登录一次 Gemini Desktop 客户端")
	}
	return ParseKeystore(raw)
}

func (p *Plugin) ImportLocal(ctx context.Context, _ string) ([]spi.UpsertAccountCmd, error) {
	if !p.supportsNativeDesktop() {
		return nil, errors.New("Gemini Desktop 原生本地容器仅支持 macOS（com.google.GeminiMacOS）；Windows/Linux 请使用 Google OAuth 登录或粘贴 Token 导入以监控 5h/周限配额")
	}
	root := p.macAppSupportRoot()
	cfgRaw, err := os.ReadFile(filepath.Join(root, "account_config"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("未找到 Gemini Desktop 配置文件 (%s)", filepath.Join(root, "account_config"))
		}
		return nil, fmt.Errorf("读取 Gemini Desktop account_config 失败: %w", err)
	}
	cfg, err := ParseAccountConfig(cfgRaw)
	if err != nil {
		return nil, fmt.Errorf("解析 Gemini Desktop account_config 失败: %w", err)
	}
	ks, err := p.loadKeychainKeystore()
	if err != nil {
		return nil, err
	}

	aliases := collectAliases(cfg)
	type importItem struct {
		cmd spi.UpsertAccountCmd
		ok  bool
	}
	items := make([]importItem, len(aliases))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for idx, alias := range aliases {
		authPath := filepath.Join(root, "Data", alias, "auth")
		authRaw, rErr := os.ReadFile(authPath)
		if rErr != nil {
			continue
		}
		rec, _, dErr := DecryptAuthContainer(authRaw, ks)
		if dErr != nil || (rec.RefreshToken == "" && rec.Email == "") {
			continue
		}
		wg.Add(1)
		go func(i int, al string, r StoredCredentialData) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			identity := spi.NonEmptyOr(r.Email, spi.NonEmptyOr(r.GaiaID, al))
			accID := accountIDFromSeed(spi.NonEmptyOr(r.GaiaID, identity))
			pl := Payload{
				Email:            r.Email,
				GaiaID:           r.GaiaID,
				ProfileName:      r.ProfileName,
				ProfilePhotoURL:  r.ProfilePhotoURL,
				HostedDomain:     r.HostedDomain,
				Alias:            al,
				Scopes:           r.Scopes,
				TokenFingerprint: TokenFingerprint(r.RefreshToken, r.Scopes),
			}
			creds := Credentials{
				RefreshToken: r.RefreshToken,
				IDToken:      r.IDToken,
			}
			if p.svc.Store != nil {
				if existing, found, _ := p.svc.Store.GetAccount(ctx, accID); found {
					exPl := decodePayload(existing)
					if pl.PlanType == "" && exPl.PlanType != "" {
						pl.PlanType = exPl.PlanType
						pl.IsWorkspace = exPl.IsWorkspace
					}
					exCreds := p.openCredentials(existing)
					if creds.ClientID == "" {
						creds.ClientID = exCreds.ClientID
						creds.ClientSecret = exCreds.ClientSecret
					}
				}
			}

			reqCtx := ctx
			if p.svc.Proxy != nil {
				reqCtx = p.svc.Proxy.WithAccountProxy(ctx, PlatformID, accID)
			}
			reqCtx, cancel := context.WithTimeout(reqCtx, 15*time.Second)
			defer cancel()

			var quotaRaw []byte
			var quotaErr string
			if tok, tErr := p.refreshAccessToken(reqCtx, creds); tErr == nil && tok.AccessToken != "" {
				creds.AccessToken = tok.AccessToken
				if tok.RefreshToken != "" {
					creds.RefreshToken = tok.RefreshToken
				}
				if tok.ExpiresIn > 0 {
					pl.ExpiresAt = time.Now().Add(time.Duration(tok.ExpiresIn) * time.Second).UnixMilli()
				}
				if q, qErr := p.fetchRobinUsage(reqCtx, tok.AccessToken); qErr == nil {
					if q.UserTier != "" {
						pl.PlanType = q.UserTier
					}
					if q.IsWorkspace != nil {
						pl.IsWorkspace = *q.IsWorkspace
					}
					quotaRaw = hostenv.MustMarshalJSON(q)
				} else {
					quotaErr = qErr.Error()
				}
			} else if tErr != nil {
				quotaErr = tErr.Error()
			}

			items[i] = importItem{
				ok: true,
				cmd: spi.UpsertAccountCmd{
					ID:                accID,
					Platform:          PlatformID,
					Identity:          identity,
					DisplayName:       spi.NonEmptyOr(r.ProfileName, identity),
					QuotaError:        quotaErr,
					CredentialsSealed: p.sealCredentials(creds),
					Payload:           hostenv.MustMarshalJSON(pl),
					Quota:             quotaRaw,
					ImportRefKeys:     []string{r.GaiaID, r.Email, al},
					SetActive:         cfg.HasActive && al == cfg.Active,
					MarkRefreshed:     len(quotaRaw) > 0,
				},
			}
		}(idx, alias, rec)
	}
	wg.Wait()

	var cmds []spi.UpsertAccountCmd
	for _, it := range items {
		if it.ok {
			cmds = append(cmds, it.cmd)
		}
	}
	if len(cmds) == 0 {
		return nil, errors.New("未在 Gemini Desktop 本地容器中解析出有效登录账号")
	}
	return cmds, nil
}

func (p *Plugin) RefreshAccount(ctx context.Context, acc spi.StoredAccount, force bool) (spi.AccountMutation, error) {
	if p.svc.Proxy != nil {
		ctx = p.svc.Proxy.WithAccountProxy(ctx, PlatformID, acc.ID)
	}
	creds := p.openCredentials(acc)
	pl := decodePayload(acc)
	nowMs := time.Now().UnixMilli()
	credsChanged := false

	accessTok := strings.TrimSpace(creds.AccessToken)
	needRefresh := accessTok == "" || (pl.ExpiresAt > 0 && pl.ExpiresAt <= nowMs+60_000) || (force && creds.RefreshToken != "")
	refreshedOnce := false
	if needRefresh && strings.TrimSpace(creds.RefreshToken) != "" {
		if tok, err := p.refreshAccessToken(ctx, creds); err == nil && tok.AccessToken != "" {
			accessTok = tok.AccessToken
			creds.AccessToken = tok.AccessToken
			if tok.RefreshToken != "" {
				creds.RefreshToken = tok.RefreshToken
			}
			if tok.IDToken != "" {
				creds.IDToken = tok.IDToken
			}
			if tok.ExpiresIn > 0 {
				pl.ExpiresAt = time.Now().Add(time.Duration(tok.ExpiresIn) * time.Second).UnixMilli()
			}
			credsChanged = true
			refreshedOnce = true
		} else if accessTok == "" {
			return spi.AccountMutation{
				QuotaError:       hostenv.StrPtr(err.Error()),
				TouchedRefreshed: true,
			}, err
		}
	}
	if accessTok == "" {
		return spi.AccountMutation{
			RequiresReauth:   hostenv.BoolPtr(true),
			ReauthReason:     hostenv.StrPtr("缺少可用的 Access Token 或 OAuth 续期配置，请重新授权"),
			TouchedRefreshed: true,
		}, errors.New("缺少可用的 Access Token")
	}

	q, err := p.fetchRobinUsage(ctx, accessTok)
	if (errors.Is(err, errRobinAuthRequired) || errors.Is(err, errRobinForbidden)) && !refreshedOnce && strings.TrimSpace(creds.RefreshToken) != "" {
		if tok, rErr := p.refreshAccessToken(ctx, creds); rErr == nil && tok.AccessToken != "" {
			accessTok = tok.AccessToken
			creds.AccessToken = tok.AccessToken
			if tok.RefreshToken != "" {
				creds.RefreshToken = tok.RefreshToken
			}
			if tok.ExpiresIn > 0 {
				pl.ExpiresAt = time.Now().Add(time.Duration(tok.ExpiresIn) * time.Second).UnixMilli()
			}
			credsChanged = true
			q, err = p.fetchRobinUsage(ctx, accessTok)
		}
	}
	if err != nil {
		if errors.Is(err, errRobinRateLimited) && p.svc.Host != nil {
			p.svc.Host.RecordRateLimit(PlatformID, acc.ID, 0, "geminidesktop_429", false)
		}
		if errors.Is(err, errRobinAuthRequired) {
			reason := "Google 令牌已失效，请重新授权 Gemini Desktop 账号"
			return spi.AccountMutation{
				RequiresReauth:   hostenv.BoolPtr(true),
				ReauthReason:     &reason,
				QuotaError:       &reason,
				TouchedRefreshed: true,
			}, err
		}
		mut := spi.AccountMutation{
			QuotaError:       hostenv.StrPtr(err.Error()),
			TouchedRefreshed: true,
		}
		if credsChanged {
			sealed := p.sealCredentials(creds)
			mut.CredentialsSealed = &sealed
			mut.Payload = hostenv.MustMarshalJSON(pl)
		}
		return mut, err
	}
	if p.svc.Host != nil {
		p.svc.Host.ClearAccountBackoff(PlatformID, acc.ID)
	}

	if q.UserTier != "" {
		pl.PlanType = q.UserTier
	}
	if q.IsWorkspace != nil {
		pl.IsWorkspace = *q.IsWorkspace
	}
	mut := spi.AccountMutation{
		Payload:          hostenv.MustMarshalJSON(pl),
		Quota:            hostenv.MustMarshalJSON(q),
		RequiresReauth:   hostenv.BoolPtr(false),
		ReauthReason:     hostenv.StrPtr(""),
		QuotaError:       hostenv.StrPtr(""),
		TouchedRefreshed: true,
	}
	if credsChanged {
		sealed := p.sealCredentials(creds)
		mut.CredentialsSealed = &sealed
	}
	return mut, nil
}

func aliasMatchesOwner(rec StoredCredentialData, email, gaiaID string) bool {
	if gaiaID != "" && rec.GaiaID != "" {
		return rec.GaiaID == gaiaID
	}
	if email != "" && rec.Email != "" {
		return strings.EqualFold(rec.Email, email)
	}
	return false
}

func allocateAlias(cfg AccountConfig, preferred string, root string, ks Keystore, email, gaiaID string) string {
	if isValidAlias(preferred) {
		prefAuth := filepath.Join(root, "Data", preferred, "auth")
		raw, err := os.ReadFile(prefAuth)
		if err != nil {
			if os.IsNotExist(err) {
				return preferred
			}
		} else if rec, _, dErr := DecryptAuthContainer(raw, ks); dErr == nil {
			if aliasMatchesOwner(rec, email, gaiaID) || (rec.GaiaID == "" && rec.Email == "") {
				return preferred
			}
			// 磁盘上 preferred 目录属于另一账号，严禁静默覆盖，回退重新匹配或分配新槽位
		} else {
			return preferred
		}
	}
	existing := collectAliases(cfg)
	for _, a := range existing {
		raw, err := os.ReadFile(filepath.Join(root, "Data", a, "auth"))
		if err != nil {
			continue
		}
		rec, _, err := DecryptAuthContainer(raw, ks)
		if err != nil {
			continue
		}
		if aliasMatchesOwner(rec, email, gaiaID) {
			return a
		}
	}
	used := make(map[string]bool, len(existing))
	for _, a := range existing {
		used[a] = true
	}
	for i := 0; i < 1000; i++ {
		cand := "user" + strconv.Itoa(i)
		if !used[cand] {
			return cand
		}
	}
	return "user0"
}

func (p *Plugin) SwitchAccount(ctx context.Context, acc spi.StoredAccount, opts spi.SwitchOptions) (spi.SwitchResult, error) {
	if !p.supportsNativeDesktop() {
		return spi.SwitchResult{}, errors.New("Gemini Desktop 原生客户端切号仅支持 macOS（com.google.GeminiMacOS）；当前系统可使用跨平台额度监控与 OAuth 管理")
	}
	creds := p.openCredentials(acc)
	if strings.TrimSpace(creds.RefreshToken) == "" {
		return spi.SwitchResult{}, errors.New("该 Gemini Desktop 账号缺少 refresh_token，无法写入原生加密容器")
	}
	pl := decodePayload(acc)
	root := p.macAppSupportRoot()
	cfgPath := filepath.Join(root, "account_config")
	ks, err := p.loadKeychainKeystore()
	if err != nil {
		return spi.SwitchResult{}, err
	}

	var cfg AccountConfig
	if raw, rErr := os.ReadFile(cfgPath); rErr == nil {
		cfg, err = ParseAccountConfig(raw)
		if err != nil {
			return spi.SwitchResult{}, fmt.Errorf("解析 account_config 失败: %w", err)
		}
	}
	alias := allocateAlias(cfg, pl.Alias, root, ks, pl.Email, pl.GaiaID)
	authPath := filepath.Join(root, "Data", alias, "auth")

	label := spi.NonEmptyOr(acc.DisplayName, spi.NonEmptyOr(pl.Email, acc.Identity))
	wantRestart := opts.ShouldRestartClient()

	taskID := "switch-geminidesktop-" + spi.RandomHex(4)
	var snapID string
	if p.svc.SwitchSafety != nil {
		p.svc.SwitchSafety.EmitStage(taskID, 1, 3, label, "保存容器与配置快照")
		snapID = p.svc.SwitchSafety.CaptureSnapshot(PlatformID, []string{cfgPath, authPath}, nil)
	}

	var warns []string
	if wantRestart {
		if err := p.StopClient(ctx, PlatformID); err != nil {
			warns = append(warns, "停止 Gemini Desktop 失败: "+err.Error())
		}
	}

	if p.svc.SwitchSafety != nil {
		p.svc.SwitchSafety.EmitStage(taskID, 2, 3, label, "写入 AES-256-GCM 凭据容器与 account_config")
	}
	isFST := true
	scopes := pl.Scopes
	if len(scopes) == 0 {
		scopes = NormalizeScopes(strings.Fields(defaultGeminiOAuthScopes))
	}
	rec := StoredCredentialData{
		GaiaID:          pl.GaiaID,
		Email:           spi.NonEmptyOr(pl.Email, acc.Identity),
		Scopes:          scopes,
		RefreshToken:    creds.RefreshToken,
		IDToken:         creds.IDToken,
		ProfileName:     pl.ProfileName,
		ProfilePhotoURL: pl.ProfilePhotoURL,
		HostedDomain:    pl.HostedDomain,
		IsFST:           &isFST,
	}
	encrypted, err := EncryptAuthContainer(rec, ks)
	if err != nil {
		return spi.SwitchResult{}, fmt.Errorf("加密 Gemini Desktop 凭据容器失败: %w", err)
	}
	prevAuthBytes, prevAuthErr := os.ReadFile(authPath)
	hadPrevAuth := prevAuthErr == nil
	if err := os.MkdirAll(filepath.Dir(authPath), 0o700); err != nil {
		return spi.SwitchResult{}, err
	}
	if err := persistence.AtomicWriteFile(authPath, encrypted, 0o600); err != nil {
		return spi.SwitchResult{}, fmt.Errorf("写入 Gemini Desktop 凭据容器失败: %w", err)
	}

	cfg.Select(alias)
	if err := os.MkdirAll(root, 0o700); err != nil {
		if hadPrevAuth {
			_ = persistence.AtomicWriteFile(authPath, prevAuthBytes, 0o600)
		} else {
			_ = os.Remove(authPath)
		}
		return spi.SwitchResult{}, err
	}
	if err := persistence.AtomicWriteFile(cfgPath, cfg.Encode(), 0o600); err != nil {
		if hadPrevAuth {
			_ = persistence.AtomicWriteFile(authPath, prevAuthBytes, 0o600)
		} else {
			_ = os.Remove(authPath)
		}
		return spi.SwitchResult{}, fmt.Errorf("写入 Gemini Desktop account_config 失败: %w", err)
	}
	if pl.Alias != alias && p.svc.Store != nil && acc.ID != "" {
		pl.Alias = alias
		_, _ = p.svc.Store.ApplyAccountMutation(ctx, acc.ID, spi.AccountMutation{
			Payload: hostenv.MustMarshalJSON(pl),
		})
	}

	restarted := false
	if wantRestart {
		if p.svc.SwitchSafety != nil {
			p.svc.SwitchSafety.EmitStage(taskID, 3, 3, label, "重启 Gemini Desktop")
		}
		if err := p.LaunchClient(ctx, PlatformID); err != nil {
			warns = append(warns, "重启 Gemini Desktop 失败: "+err.Error())
		} else {
			restarted = true
		}
	}
	warnText := strings.Join(warns, "；")
	if p.svc.SwitchSafety != nil {
		p.svc.SwitchSafety.EmitDone(taskID, label, warnText)
	}
	return spi.SwitchResult{
		Platform:      PlatformID,
		AccountID:     acc.ID,
		AccountLabel:  label,
		SnapshotID:    snapID,
		WrittenTarget: "已原子写入 " + alias + "/auth 与 account_config",
		Restarted:     restarted,
		RestartWarn:   warnText,
	}, nil
}

func (p *Plugin) ReconcileClient(ctx context.Context, accs []spi.StoredAccount, activeID string) (spi.ClientStatus, string) {
	var custom map[string]string
	if p.svc.Store != nil {
		custom = p.svc.Store.GetGlobalSettings(ctx).CustomClientPaths
	}
	exe := p.ResolveExecutable(custom)
	running := false
	if p.svc.Host != nil && p.svc.Host.Launcher() != nil {
		running = p.svc.Host.Launcher().IsAnyImageRunning(p.ProcessImageNames(""))
	}
	root := p.macAppSupportRoot()
	cfgPath := filepath.Join(root, "account_config")
	status := spi.ClientStatus{
		Platform:        PlatformID,
		DisplayName:     "Gemini Desktop",
		Detected:        exe.ExePath != "" || hostenv.FileExistsRegular(cfgPath),
		Running:         running,
		CredentialPath:  cfgPath,
		ClientExePath:   exe.ExePath,
		ClientExeExists: exe.ExePath != "",
		InstallKind:     exe.InstallKind,
	}
	if !p.supportsNativeDesktop() {
		return status, activeID
	}
	cfgRaw, err := os.ReadFile(cfgPath)
	if err != nil {
		return status, activeID
	}
	cfg, err := ParseAccountConfig(cfgRaw)
	if err != nil || !cfg.HasActive || !isValidAlias(cfg.Active) {
		return status, activeID
	}
	ks, err := p.loadKeychainKeystore()
	if err != nil {
		return status, activeID
	}
	authRaw, err := os.ReadFile(filepath.Join(root, "Data", cfg.Active, "auth"))
	if err != nil {
		return status, activeID
	}
	rec, _, err := DecryptAuthContainer(authRaw, ks)
	if err != nil {
		return status, activeID
	}
	status.ActiveLabel = spi.NonEmptyOr(rec.Email, rec.GaiaID)
	for _, a := range accs {
		pl := decodePayload(a)
		if (rec.GaiaID != "" && pl.GaiaID == rec.GaiaID) || (rec.Email != "" && strings.EqualFold(pl.Email, rec.Email)) {
			status.ActiveAccountID = a.ID
			status.DiskMatched = true
			return status, a.ID
		}
	}
	return status, activeID
}
