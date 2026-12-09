package qoder

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"mote/backend/internal/ai/fingerprint"
	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/platform"
)

// SwitchAccount 严格按渠道隔离切号（CN 只写 CN Desktop/CLI，国际只写 Global IDE/Desktop/CLI）。
func (p *Plugin) SwitchAccount(ctx context.Context, acc spi.StoredAccount, opts spi.SwitchOptions) (spi.SwitchResult, error) {
	pl := decodePayload(acc)
	ch := pl.Channel
	spec := specForChannel(ch)
	creds := p.openCredentials(acc)
	if err := validateChannelMarker(creds.UserInfoRaw, creds.UserPlanRaw, ch); err != nil {
		return spi.SwitchResult{}, fmt.Errorf("渠道隔离拦截 (%s): 禁止跨区切号", err.Error())
	}
	accessTok := strings.TrimSpace(creds.AccessToken)
	refreshTok := strings.TrimSpace(creds.RefreshToken)
	if accessTok == "" {
		return spi.SwitchResult{}, errors.New("Qoder 账号缺少 accessToken，请重新登录")
	}

	var warnParts []string
	if refreshTok != "" && pl.ExpiresAt > 0 && pl.ExpiresAt-time.Now().UnixMilli() <= qoderRenewalWindowMs {
		if newAT, newRT, newExp, rErr := p.renewDeviceToken(ctx, p.openAPIBase(ch), accessTok, refreshTok); rErr == nil && newAT != "" {
			accessTok, creds.AccessToken = newAT, newAT
			if newRT != "" {
				refreshTok, creds.RefreshToken = newRT, newRT
			}
			if newExp > 0 {
				pl.ExpiresAt = newExp
			}
			if p.svc.Store != nil {
				sealed := p.sealCredentials(creds)
				_, _ = p.svc.Store.ApplyAccountMutation(ctx, acc.ID, spi.AccountMutation{
					CredentialsSealed: &sealed, Payload: hostenv.MustMarshalJSON(pl),
				})
			}
		} else if rErr != nil && strings.Contains(rErr.Error(), "QODER_REAUTH_REQUIRED") {
			return spi.SwitchResult{}, errors.New("Qoder RefreshToken 已失效，请重新登录")
		} else if rErr != nil {
			warnParts = append(warnParts, "切号前续期 Qoder 令牌遇临时故障，已使用当前令牌继续切号")
		}
	}

	label := spi.NonEmptyOr(pl.DisplayName, spi.NonEmptyOr(acc.DisplayName, spi.NonEmptyOr(acc.Identity, pl.UserID)))
	deskDir := p.desktopDir(ch)
	deskFile := filepath.Join(deskDir, qoderDesktopAuthFile)
	cliDir := p.cliDir(ch)
	cliFile := filepath.Join(cliDir, qoderCLIUserFile)

	gs := p.svc.Store.GetGlobalSettings(ctx)
	ideRoot := p.ideDataRootForChannel(ch, gs.CustomClientPaths)
	ideDB := filepath.Join(ideRoot, "User", "globalStorage", "state.vscdb")
	backupFiles := []string{deskFile, cliFile}
	var sqliteSpecs []spi.SQLiteKeyBackupSpec
	if spec.SupportsIDE {
		sqliteSpecs = append(sqliteSpecs, spi.SQLiteKeyBackupSpec{
			DBPath: ideDB,
			Table:  "ItemTable",
			Keys: []string{
				qoderIDEKeyUserInfo,
				qoderIDEKeyUserPlan,
				qoderIDEKeyCreditUsage,
				qoderIDEKeyEnterpriseUsage,
			},
		})
	}
	restart := opts.ShouldRestartClient()
	taskID := "sw_" + spi.RandomHex(4)
	p.svc.SwitchSafety.EmitStage(taskID, 1, 4, label, "留存 "+spec.DisplayName+" 键级快照")
	snapID := p.svc.SwitchSafety.CaptureSnapshotEx(PlatformID, backupFiles, nil, sqliteSpecs)

	if restart {
		p.svc.SwitchSafety.EmitStage(taskID, 2, 4, label, "正在关闭 "+spec.DisplayName)
		_ = p.StopClient(ctx, ch)
	}

	p.svc.SwitchSafety.EmitStage(taskID, 3, 4, label, "正在注入 "+spec.DisplayName+" 凭据")
	written := make([]string, 0, 3)

	// 1. 写入对应渠道 CLI .auth/user
	cliProfile := buildClientProfile(acc, pl, creds.UserInfoRaw, accessTok, refreshTok, false)
	if rawCLI, err := json.Marshal(cliProfile); err == nil {
		if encCLI, err := encryptCLIBytes(cliDir, rawCLI); err == nil {
			if persistence.AtomicWriteFile(cliFile, encCLI, 0o600) == nil {
				written = append(written, "CLI")
			}
		}
	}

	// 2. 写入对应渠道 Desktop auth.v1.dat（跨平台 SafeStorage：Windows 需 Local State，macOS/Linux 用系统密钥环）
	if hostenv.IsElectronSafeStorageReady(deskDir) {
		deskProfile := buildClientProfile(acc, pl, creds.UserInfoRaw, accessTok, refreshTok, true)
		if rawDesk, mErr := json.Marshal(deskProfile); mErr == nil {
			if encDesk, eErr := encryptQoderSafeStorage(deskDir, ch, rawDesk); eErr == nil {
				if persistence.AtomicWriteFile(deskFile, encDesk, 0o600) == nil {
					for _, ov := range qoderDesktopOverlayFiles {
						_ = os.Remove(filepath.Join(deskDir, ov))
					}
					written = append(written, "Desktop")
				}
			}
		}
	}

	// 3. 写入对应渠道 Qoder IDE / Qoder CN IDE state.vscdb（单事务 BEGIN IMMEDIATE）
	if spec.SupportsIDE && hostenv.FileExistsRegular(ideDB) {
		if ideErr := p.injectIDEStateDBAt(ch, ideRoot, ideDB, creds.UserInfoRaw, creds.UserPlanRaw, creds.CreditUsageRaw, accessTok, refreshTok); ideErr != nil {
			warnParts = append(warnParts, "同步 Qoder IDE state.vscdb 失败: "+ideErr.Error())
		} else {
			written = append(written, "IDE")
		}
	}

	if len(written) == 0 {
		return spi.SwitchResult{}, fmt.Errorf("未能写入任何 %s 客户端存储", spec.DisplayName)
	}

	if accs, err := p.svc.Store.ListAccounts(ctx); err == nil {
		chCnt := 0
		for _, a := range accs {
			if decodePayload(a).Channel == ch {
				chCnt++
			}
		}
		key := strings.ToLower(strings.TrimSpace(spi.NonEmptyOr(acc.Identity, spi.NonEmptyOr(pl.DisplayName, pl.UserID))))
		p.svc.Events.RecordUsageTimeline(ch, key, time.Now().UnixMilli(), chCnt)
	}

	restarted := false
	if restart {
		p.svc.SwitchSafety.EmitStage(taskID, 4, 4, label, "正在启动 "+spec.DisplayName)
		launchTarget := ch
		if strings.EqualFold(strings.TrimSpace(opts.Target), "cli") {
			if spec.IsCN {
				launchTarget = "qoder_cn_cli"
			} else {
				launchTarget = "qoder_cli"
			}
		}
		if err := p.LaunchClient(ctx, launchTarget); err != nil {
			warnParts = append(warnParts, err.Error())
		} else {
			restarted = true
		}
	}
	warn := strings.Join(warnParts, "；")
	p.svc.SwitchSafety.EmitDone(taskID, label, warn)
	return spi.SwitchResult{
		Platform: PlatformID, AccountID: acc.ID, AccountLabel: label, SnapshotID: snapID,
		WrittenTarget: fmt.Sprintf("已写入 %s (%s)", spec.DisplayName, strings.Join(written, "+")),
		Restarted:     restarted, RestartWarn: warn,
	}, nil
}

func buildClientProfile(acc spi.StoredAccount, pl Payload, info map[string]any, accessTok, refreshTok string, desktop bool) map[string]any {
	expiryMs := pl.ExpiresAt
	if expiryMs <= 0 {
		expiryMs = time.Now().Add(7 * 24 * time.Hour).UnixMilli()
	}
	user := map[string]any{
		"id":    spi.NonEmptyOr(pl.UserID, hostenv.FirstString(info, "id", "uid")),
		"name":  spi.NonEmptyOr(pl.DisplayName, hostenv.FirstString(info, "name")),
		"email": acc.Identity,
	}
	if desktop {
		return map[string]any{
			"schemaVersion": 1, "token": accessTok, "refreshToken": refreshTok,
			"expiresAt": time.UnixMilli(expiryMs).UTC().Format(time.RFC3339), "user": user,
		}
	}
	return map[string]any{
		"uid": user["id"], "security_oauth_token": accessTok, "access_token": accessTok,
		"refresh_token": refreshTok, "expire_time": expiryMs / 1000, "name": user["name"],
		"login_method": "browser", "login_timestamp": time.Now().Unix(),
		"encrypt_user_info": "", "key": "",
	}
}

func buildIDESecretPayloads(ch string, info, plan, usage map[string]any, accessTok, refreshTok string) (infoDoc, planDoc map[string]any, personalUsage any, enterpriseUsage any) {
	spec := specForChannel(ch)
	infoDoc = hostenv.DeepCloneJSONMap(info)
	if infoDoc == nil {
		infoDoc = map[string]any{}
	}
	infoDoc["token"] = accessTok
	infoDoc["securityOauthToken"] = accessTok
	if refreshTok != "" {
		infoDoc["refreshToken"] = refreshTok
	}
	infoDoc["login_source"] = spec.IDELoginSource

	planDoc = hostenv.DeepCloneJSONMap(plan)
	if spec.IsCN {
		if planDoc == nil {
			planDoc = map[string]any{}
		}
		planDoc["login_source"] = spec.IDELoginSource
		planDoc["login_version"] = "2.0"
	}

	if usage != nil {
		if ent, ok := usage["enterpriseUsage"].(map[string]any); ok {
			enterpriseUsage = hostenv.DeepCloneJSONMap(ent)
		} else if ent, ok := usage["enterprise_usage"].(map[string]any); ok {
			enterpriseUsage = hostenv.DeepCloneJSONMap(ent)
		}
		if pers, ok := usage["qoderUsage"].(map[string]any); ok {
			personalUsage = hostenv.DeepCloneJSONMap(pers)
		} else if strings.EqualFold(hostenv.FirstString(usage, "displayMode"), "enterprise") {
			personalUsage = nil
		} else {
			personalUsage = hostenv.DeepCloneJSONMap(usage)
		}
	}
	return infoDoc, planDoc, personalUsage, enterpriseUsage
}

func (p *Plugin) injectIDEStateDBAt(ch, ideRoot, dbPath string, info, plan, usage map[string]any, accessTok, refreshTok string) error {
	if !hostenv.IsElectronSafeStorageReady(ideRoot) {
		return errors.New("Qoder IDE 安全存储目录尚未初始化")
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return err
	}
	infoCopy, planCopy, personalUsage, enterpriseUsage := buildIDESecretPayloads(ch, info, plan, usage, accessTok, refreshTok)

	encodeBuffer := func(v any) (string, error) {
		raw, err := json.Marshal(v)
		if err != nil {
			return "", err
		}
		enc, err := encryptQoderSafeStorage(ideRoot, ch, raw)
		if err != nil {
			return "", err
		}
		nums := make([]int, len(enc))
		for i, b := range enc {
			nums[i] = int(b)
		}
		buf, err := json.Marshal(map[string]any{"type": "Buffer", "data": nums})
		return string(buf), err
	}
	valInfo, err := encodeBuffer(infoCopy)
	if err != nil {
		return err
	}
	db, err := sql.Open("sqlite", fmt.Sprintf("file:%s?_busy_timeout=3000", filepath.ToSlash(dbPath)))
	if err != nil {
		return err
	}
	defer db.Close()

	_, _ = db.Exec(`CREATE TABLE IF NOT EXISTS ItemTable (key TEXT UNIQUE ON CONFLICT REPLACE, value TEXT)`)
	if _, err := db.Exec(`BEGIN IMMEDIATE`); err != nil {
		return err
	}
	upsert := func(k, v string) error {
		_, e := db.Exec(`INSERT OR REPLACE INTO ItemTable(key, value) VALUES (?, ?)`, k, v)
		return e
	}
	if err := upsert(qoderIDEKeyUserInfo, valInfo); err != nil {
		_, _ = db.Exec(`ROLLBACK`)
		return err
	}
	if planCopy != nil {
		if vp, e := encodeBuffer(planCopy); e == nil {
			_ = upsert(qoderIDEKeyUserPlan, vp)
		}
	}
	if personalUsage != nil {
		if vu, e := encodeBuffer(personalUsage); e == nil {
			_ = upsert(qoderIDEKeyCreditUsage, vu)
		}
	}
	// 第 4 键：始终同步写入 enterpriseUsage（无企业配额时写入加密 null，防止残留上一个企业账号配额）
	if ve, e := encodeBuffer(enterpriseUsage); e == nil {
		_ = upsert(qoderIDEKeyEnterpriseUsage, ve)
	}
	if _, err = db.Exec(`COMMIT`); err != nil {
		return err
	}
	// 写后回读校验，确保 userInfo 已落库
	var checkVal string
	if err := db.QueryRow(`SELECT value FROM ItemTable WHERE key = ?`, qoderIDEKeyUserInfo).Scan(&checkVal); err != nil || checkVal == "" {
		return errors.New("Qoder IDE state.vscdb 写后回读校验失败")
	}
	return nil
}

// --- InstanceCapable ---

func (p *Plugin) HostDataRoots() []string {
	if p.svc.Host == nil {
		return nil
	}
	return []string{
		p.desktopDir(ChannelCN),
		p.desktopDir(ChannelGlobal),
		p.ideDataRootForChannel(ChannelCN, nil),
		p.ideDataRootForChannel(ChannelGlobal, nil),
	}
}

func (p *Plugin) HostExtensionsDirs() []string {
	if p.svc.Host == nil {
		return nil
	}
	return []string{filepath.Join(p.svc.Host.HomeDir(), ".qoder", "extensions")}
}

func (p *Plugin) IsInstanceLocalStateReady(profileDir string) bool {
	return hostenv.IsElectronSafeStorageReady(profileDir)
}

func (p *Plugin) PreflightInstance(_ context.Context, inst spi.ManagedInstance, acc *spi.StoredAccount) []spi.InstancePreflightCheck {
	var checks []spi.InstancePreflightCheck
	if acc != nil {
		if acc.RequiresReauth {
			checks = append(checks, spi.InstancePreflightCheck{Key: "qoder_auth", Label: "Qoder 凭据", Status: "block", Message: "账号需要重新登录"})
		}
		if !p.IsInstanceLocalStateReady(inst.ProfileDir) {
			checks = append(checks, spi.InstancePreflightCheck{
				Key: "qoder_local_state", Label: "独立 Local State", Status: "block",
				Message: "首次启动前尚未生成独立 Local State 加密密钥，请先以「不绑定账号」引导启动一次并关闭",
			})
		}
	}
	return checks
}

func (p *Plugin) PrepareInstanceLaunch(_ context.Context, req spi.InstanceLaunchPrepReq) (spi.InstanceLaunchSpec, error) {
	ch := ChannelCN
	if strings.TrimSpace(req.Instance.TargetVariant) != "" {
		ch = NormalizeChannel(req.Instance.TargetVariant)
	}
	baseEnv := hostenv.BuildIsolatedDesktopBaseEnv(req.Instance.ProfileDir)
	if req.BoundAccount != nil && !req.UnboundBootstrap {
		acc := *req.BoundAccount
		pl := decodePayload(acc)
		ch = pl.Channel
		spec := specForChannel(ch)
		creds := p.openCredentials(acc)
		if err := validateChannelMarker(creds.UserInfoRaw, creds.UserPlanRaw, ch); err != nil {
			return spi.InstanceLaunchSpec{}, fmt.Errorf("渠道隔离拦截 (%s): 禁止跨区注入多开实例", err.Error())
		}
		accessTok := strings.TrimSpace(creds.AccessToken)
		refreshTok := strings.TrimSpace(creds.RefreshToken)
		if accessTok == "" {
			return spi.InstanceLaunchSpec{}, errors.New("Qoder 账号缺少 accessToken，请重新登录")
		}
		cliDir := filepath.Join(req.Instance.ProfileDir, spec.CLIDir, ".auth")
		if req.Fingerprint != nil {
			_ = fingerprint.ApplyCLIMachineID(cliDir, *req.Fingerprint)
		}
		cliProfile := buildClientProfile(acc, pl, creds.UserInfoRaw, accessTok, refreshTok, false)
		if rawCLI, err := json.Marshal(cliProfile); err == nil {
			if encCLI, err := encryptCLIBytes(cliDir, rawCLI); err == nil {
				_ = persistence.AtomicWriteFile(filepath.Join(cliDir, qoderCLIUserFile), encCLI, 0o600)
			}
		}
		if !p.IsInstanceLocalStateReady(req.Instance.ProfileDir) {
			return spi.InstanceLaunchSpec{}, errors.New("Qoder 多开实例首次启动前尚未生成独立的 Local State 加密密钥，已阻止覆盖全局登录态；请先将绑定账号设为「不绑定」启动一次并关闭，之后即可绑定账号隔离启动")
		}
		deskProfile := buildClientProfile(acc, pl, creds.UserInfoRaw, accessTok, refreshTok, true)
		rawDesk, err := json.Marshal(deskProfile)
		if err != nil {
			return spi.InstanceLaunchSpec{}, err
		}
		encDesk, err := encryptQoderSafeStorage(req.Instance.ProfileDir, ch, rawDesk)
		if err != nil {
			return spi.InstanceLaunchSpec{}, fmt.Errorf("加密实例 Qoder Desktop 凭据失败: %w", err)
		}
		if err := persistence.AtomicWriteFile(filepath.Join(req.Instance.ProfileDir, qoderDesktopAuthFile), encDesk, 0o600); err != nil {
			return spi.InstanceLaunchSpec{}, fmt.Errorf("写入实例 Qoder Desktop 凭据失败: %w", err)
		}
		for _, ov := range qoderDesktopOverlayFiles {
			_ = os.Remove(filepath.Join(req.Instance.ProfileDir, ov))
		}
		if spec.SupportsIDE {
			_ = p.injectIDEStateDBAt(ch, req.Instance.ProfileDir, filepath.Join(req.Instance.ProfileDir, "User", "globalStorage", "state.vscdb"), creds.UserInfoRaw, creds.UserPlanRaw, creds.CreditUsageRaw, accessTok, refreshTok)
		}
	}
	if req.Instance.LaunchMode == "cli" {
		bin := p.detectCLIBinaryForChannel(ch, req.CustomPaths)
		if bin == "" {
			return spi.InstanceLaunchSpec{}, fmt.Errorf("未检测到 %s CLI 可执行文件，请在设置中指定路径", specForChannel(ch).DisplayName)
		}
		cmd := `"` + bin + `"`
		if len(req.ExtraArgs) > 0 {
			cmd += " " + strings.Join(req.ExtraArgs, " ")
		}
		return spi.InstanceLaunchSpec{
			UseTerminal: true, TerminalCommand: cmd, WorkDir: req.Instance.WorkDir,
			ExtraEnv: append(baseEnv, req.ProxyEnv...), RemoveEnv: req.ProxyRemoveEnv, SkipEditorPrefSync: true,
		}, nil
	}
	exe := p.resolveChannelExecutable(ch, req.CustomPaths)
	if exe.ExePath == "" {
		return spi.InstanceLaunchSpec{}, fmt.Errorf("未检测到 %s 客户端可执行程序", specForChannel(ch).DisplayName)
	}
	_ = fingerprint.ApplyVSCodeProxySettings(req.Instance.ProfileDir, req.EffectiveProxyURL, req.EffectiveProxy.Mode)
	args := append([]string{"--user-data-dir=" + req.Instance.ProfileDir}, req.ProxyFlags...)
	args = append(args, req.ExtraArgs...)
	extraEnv := append(baseEnv, req.ProxyEnv...)
	return spi.InstanceLaunchSpec{
		ExePath: exe.ExePath, Args: args, WorkDir: req.Instance.WorkDir,
		ExtraEnv: extraEnv, RemoveEnv: req.ProxyRemoveEnv,
	}, nil
}

func (p *Plugin) ReconcileInstanceWriteback(ctx context.Context, profileDir string, acc spi.StoredAccount) bool {
	if p.svc.Store == nil || strings.TrimSpace(profileDir) == "" || strings.TrimSpace(acc.ID) == "" {
		return false
	}
	pl := decodePayload(acc)
	spec := specForChannel(pl.Channel)
	var disk upsertInput
	found := false
	if raw, err := os.ReadFile(filepath.Join(profileDir, qoderDesktopAuthFile)); err == nil && len(raw) > 0 {
		if plain, dErr := platform.DecryptElectronSafeStorageForApp(profileDir, spec.SafeStorageHints, raw); dErr == nil {
			var obj map[string]any
			if json.Unmarshal(plain, &obj) == nil && obj != nil {
				if in, pErr := fromClientProfile(obj, spec.Channel); pErr == nil && in.AccessToken != "" {
					disk, found = in, true
				}
			}
		}
	}
	if !found {
		cliDir := filepath.Join(profileDir, spec.CLIDir, ".auth")
		if raw, err := os.ReadFile(filepath.Join(cliDir, qoderCLIUserFile)); err == nil && len(raw) > 0 {
			if plain, dErr := decryptCLIBytes(cliDir, raw); dErr == nil {
				var obj map[string]any
				if json.Unmarshal(plain, &obj) == nil && obj != nil {
					if in, pErr := fromClientProfile(obj, spec.Channel); pErr == nil && in.AccessToken != "" {
						disk, found = in, true
					}
				}
			}
		}
	}
	if !found || disk.AccessToken == "" {
		return false
	}
	if disk.UserID != "" && pl.UserID != "" && !strings.EqualFold(disk.UserID, pl.UserID) {
		return false
	}
	if disk.Email != "" && acc.Identity != "" && !strings.EqualFold(acc.Identity, "unknown@qoder.local") && !strings.EqualFold(disk.Email, acc.Identity) {
		return false
	}
	creds := p.openCredentials(acc)
	if disk.AccessToken == creds.AccessToken && (disk.RefreshToken == "" || disk.RefreshToken == creds.RefreshToken) {
		return false
	}
	creds.AccessToken = disk.AccessToken
	if disk.RefreshToken != "" {
		creds.RefreshToken = disk.RefreshToken
	}
	if disk.ExpiresAt > 0 {
		pl.ExpiresAt = disk.ExpiresAt
	}
	sealed := p.sealCredentials(creds)
	_, err := p.svc.Store.ApplyAccountMutation(ctx, acc.ID, spi.AccountMutation{
		CredentialsSealed: &sealed,
		Payload:           hostenv.MustMarshalJSON(pl),
	})
	return err == nil
}
