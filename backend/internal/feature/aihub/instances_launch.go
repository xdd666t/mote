package aihub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/process"
)

// StartInstance 执行 6 步启动前合规闸门、回采新鲜令牌、写入粘性指纹、按需拉起回环代理桥并启动完全隔离的受管进程。
func (r *Runtime) StartInstance(ctx context.Context, instanceID string) (HubSnapshot, ManagedInstance, error) {
	return r.startInstanceInternal(ctx, instanceID, false)
}

// BootstrapQoderInstance 一键以未绑定空壳模式冷启动 Qoder 多开实例，让客户端自动生成独立的 Local State 加密密钥。
func (r *Runtime) BootstrapQoderInstance(ctx context.Context, instanceID string) (HubSnapshot, ManagedInstance, error) {
	inst, ok := r.findInstance(strings.TrimSpace(instanceID))
	if !ok {
		return r.Snapshot(), ManagedInstance{}, fmt.Errorf("未找到多开实例: %s", instanceID)
	}
	if inst.Platform != PlatformQoder {
		return r.Snapshot(), ManagedInstance{}, errors.New("仅 Qoder 实例需要初始化 Local State")
	}
	return r.startInstanceInternal(ctx, instanceID, true)
}

func (r *Runtime) startInstanceInternal(ctx context.Context, instanceID string, unboundBootstrap bool) (HubSnapshot, ManagedInstance, error) {
	inst, ok := r.findInstance(strings.TrimSpace(instanceID))
	if !ok {
		return r.Snapshot(), ManagedInstance{}, fmt.Errorf("未找到多开实例: %s", instanceID)
	}
	inst = r.ensureInstanceStickyFingerprint(ctx, inst)

	launchInst := inst
	if unboundBootstrap {
		launchInst.BindAccountID = ""
	}

	// 1. 6 步启动前合规预检（Fail-Closed 开启时同步强制执行真实出口 IP / 国家校验）
	effProxy := r.resolveEffectiveProxyForInstance(launchInst)
	preflight := r.runInstancePreflight(ctx, launchInst, effProxy.FailClosed)
	if !preflight.CanStart {
		return r.Snapshot(), r.annotateInstanceForView(inst), errors.New(nonEmptyOr(preflight.BlockingError, "启动前合规检查未通过"))
	}

	if err := os.MkdirAll(launchInst.ProfileDir, 0o700); err != nil {
		return r.Snapshot(), ManagedInstance{}, fmt.Errorf("准备实例目录失败: %w", err)
	}

	// 2. 确认无存活进程后，清理残留 Chromium 死锁文件并先回采实例内可能轮换的新鲜令牌
	if livePID := r.resolveInstanceLivePID(launchInst); livePID == 0 {
		cleanupStaleChromiumLockfiles(launchInst.ProfileDir)
	}
	if !unboundBootstrap {
		r.reconcileInstanceCredentialsToStore(ctx, launchInst)
	}

	// 3. 按需白名单同步非敏感编辑偏好（严禁复制任何凭据/指纹/Local State）
	if launchInst.SyncEditorPrefs && launchInst.Platform != PlatformCodex && launchInst.LaunchMode != "cli" {
		r.syncSafeUserEditorAssets(launchInst.Platform, launchInst.ProfileDir)
	}

	// 4. 解析并落盘粘性设备指纹（仅作用于受管隔离目录）
	r.mu.RLock()
	fp, _ := r.resolveEffectiveFingerprintLocked(launchInst)
	customPaths := make(map[string]string, len(r.state.Settings.CustomClientPaths))
	for k, v := range r.state.Settings.CustomClientPaths {
		customPaths[k] = v
	}
	r.mu.RUnlock()

	if fp != nil {
		fpTargetDir := launchInst.ProfileDir
		if launchInst.Platform == PlatformCodex {
			fpTargetDir = filepath.Join(launchInst.ProfileDir, "codex-app-data")
		}
		if err := applyVSCodeFingerprint(fpTargetDir, *fp, launchInst.DisableTelemetry); err != nil {
			return r.Snapshot(), ManagedInstance{}, err
		}
	}

	// 5. 按需拉起纯 Go 本地回环代理转发桥（彻底规避 Chromium SOCKS5 账密失败与进程命令行密码泄露）
	var bridgeURL string
	if r.proxyBridges != nil {
		if effProxy.needsLocalBridge() {
			var bErr error
			bridgeURL, bErr = r.proxyBridges.ensureBridge(launchInst.ID, effProxy)
			if bErr != nil {
				return r.Snapshot(), ManagedInstance{}, fmt.Errorf("启动实例本地代理转发桥失败: %w", bErr)
			}
		} else {
			r.proxyBridges.Stop(launchInst.ID)
		}
	}
	effectiveProxyURL := bridgeURL
	if effectiveProxyURL == "" && effProxy.Mode == ProxyModeCustom {
		effectiveProxyURL = effProxy.rawURL()
	}
	proxyFlags, proxyEnv, proxyRemoveEnv := buildProxyLaunchArtifacts(effProxy, bridgeURL)

	// 同步写入 VS Code settings.json / Codex .env 代理配置，覆盖扩展宿主与子进程
	if launchInst.Platform == PlatformCodex {
		_ = applyCodexInstanceEnvFile(launchInst.ProfileDir, effectiveProxyURL, effProxy.BypassList, effProxy.Mode)
	} else if launchInst.LaunchMode != "cli" {
		_ = applyVSCodeProxySettings(launchInst.ProfileDir, effectiveProxyURL, effProxy.Mode)
	}

	extraArgs := splitArgsLoose(launchInst.ExtraArgs)
	buildIDEArgs := func() []string {
		args := []string{"--user-data-dir=" + launchInst.ProfileDir}
		if normalizeExtensionsMode(launchInst.ExtensionsMode) == ExtensionsModeIsolated {
			extDir := filepath.Join(launchInst.ProfileDir, "extensions")
			_ = os.MkdirAll(extDir, 0o700)
			args = append(args, "--extensions-dir="+extDir)
		} else if hostExt := r.resolveHostExtensionsDir(launchInst.Platform); hostExt != "" {
			args = append(args, "--extensions-dir="+hostExt)
		}
		args = append(args, proxyFlags...)
		args = append(args, extraArgs...)
		return args
	}

	var pid int
	var launchErr error

	switch launchInst.Platform {
	case PlatformCodex:
		if err := r.prepareCodexInstanceDir(launchInst); err != nil {
			r.stopInstanceBridge(launchInst.ID)
			return r.Snapshot(), ManagedInstance{}, err
		}
		if launchInst.LaunchMode == "cli" {
			cliEnv := append([]string{"CODEX_HOME=" + launchInst.ProfileDir}, proxyEnv...)
			launchErr = r.launcher().LaunchInTerminalWithRemoveEnv(launchInst.WorkDir, "codex", cliEnv, proxyRemoveEnv)
		} else {
			codexInst := r.resolveCodexInstall(customPaths)
			if codexInst.InstallKind == "msix" || process.IsWindowsAppsPath(codexInst.ExePath) {
				r.stopInstanceBridge(launchInst.ID)
				return r.Snapshot(), ManagedInstance{}, errors.New("Windows Store MSIX 版 Codex 受系统包沙盒限制不支持直接裸启桌面端多开；请改用 CLI 隔离模式，或在设置中指定独立安装的 Codex.exe 路径")
			}
			if codexInst.ExePath == "" {
				r.stopInstanceBridge(launchInst.ID)
				return r.Snapshot(), ManagedInstance{}, errors.New("未定位到 Codex 可执行文件，请先确认已安装 Codex 或在设置中指定路径")
			}
			appUserDataDir := filepath.Join(launchInst.ProfileDir, "codex-app-data")
			_ = os.MkdirAll(appUserDataDir, 0o700)
			env := append(buildIsolatedDesktopBaseEnv(launchInst.ProfileDir),
				"CODEX_HOME="+launchInst.ProfileDir,
				"CODEX_ELECTRON_USER_DATA_PATH="+appUserDataDir,
			)
			env = append(env, proxyEnv...)
			args := append(append([]string{}, proxyFlags...), extraArgs...)
			pid, launchErr = r.launcher().LaunchDetachedWithOptions(process.LaunchDetachedOptions{
				Executable:    codexInst.ExePath,
				Args:          args,
				ExtraEnv:      env,
				RemoveEnvKeys: proxyRemoveEnv,
				WorkDir:       launchInst.WorkDir,
			})
		}

	case PlatformAntigravity:
		if err := r.prepareAntigravityInstanceDir(ctx, launchInst); err != nil {
			r.stopInstanceBridge(launchInst.ID)
			return r.Snapshot(), ManagedInstance{}, err
		}
		agEnv := append(agDesktopIsolatedEnv(launchInst.ProfileDir), buildIsolatedDesktopBaseEnv(launchInst.ProfileDir)...)
		agEnv = append(agEnv, proxyEnv...)
		agRemove := append([]string{
			"ANTIGRAVITY_GEMINI_DIR", "ANTIGRAVITY_APP_DATA_DIR", "JETSKI_OAUTH_TOKEN", "GOOGLE_APPLICATION_CREDENTIALS",
		}, proxyRemoveEnv...)
		if launchInst.LaunchMode == "cli" {
			cliCmd := "agy"
			if bin := r.detectAgyCLIBinary(); bin != "" {
				cliCmd = "& " + "'" + strings.ReplaceAll(bin, "'", "''") + "'"
			}
			launchErr = r.launcher().LaunchInTerminalWithRemoveEnv(launchInst.WorkDir, cliCmd, agEnv, agRemove)
		} else {
			exeKey := PlatformAntigravity
			if strings.EqualFold(strings.TrimSpace(launchInst.TargetVariant), "ide") {
				exeKey = "antigravity_ide"
			}
			exe := r.resolveClientExecutable(exeKey, customPaths)
			if exe == "" && exeKey == "antigravity_ide" {
				exe = r.resolveClientExecutable(PlatformAntigravity, customPaths)
			}
			if exe == "" {
				r.stopInstanceBridge(launchInst.ID)
				return r.Snapshot(), ManagedInstance{}, errors.New("未定位到 Antigravity 可执行文件，请在设置中指定路径")
			}
			if err := r.verifyAntigravityDesktopIsolationSupport(exe); err != nil {
				r.stopInstanceBridge(launchInst.ID)
				return r.Snapshot(), ManagedInstance{}, err
			}
			pid, launchErr = r.launcher().LaunchDetachedWithOptions(process.LaunchDetachedOptions{
				Executable:    exe,
				Args:          buildIDEArgs(),
				ExtraEnv:      agEnv,
				RemoveEnvKeys: agRemove,
				WorkDir:       launchInst.WorkDir,
			})
		}

	case PlatformWorkBuddy:
		wbEnv, err := r.prepareWorkBuddyInstanceDir(ctx, launchInst)
		if err != nil {
			r.stopInstanceBridge(launchInst.ID)
			return r.Snapshot(), ManagedInstance{}, err
		}
		exe := r.resolveClientExecutable(PlatformWorkBuddy, customPaths)
		if exe == "" {
			r.stopInstanceBridge(launchInst.ID)
			return r.Snapshot(), ManagedInstance{}, errors.New("未定位到 WorkBuddy 可执行文件，请在设置中指定路径")
		}
		pid, launchErr = r.launcher().LaunchDetachedWithOptions(process.LaunchDetachedOptions{
			Executable:    exe,
			Args:          buildIDEArgs(),
			ExtraEnv:      append(wbEnv, proxyEnv...),
			RemoveEnvKeys: proxyRemoveEnv,
			WorkDir:       launchInst.WorkDir,
		})

	case PlatformCursor:
		if err := r.prepareCursorInstanceDir(launchInst); err != nil {
			r.stopInstanceBridge(launchInst.ID)
			return r.Snapshot(), ManagedInstance{}, err
		}
		exe := r.resolveClientExecutable(PlatformCursor, customPaths)
		if exe == "" {
			r.stopInstanceBridge(launchInst.ID)
			return r.Snapshot(), ManagedInstance{}, errors.New("未定位到 Cursor 可执行文件，请在设置中指定路径")
		}
		curEnv := append(buildIsolatedDesktopBaseEnv(launchInst.ProfileDir), proxyEnv...)
		pid, launchErr = r.launcher().LaunchDetachedWithOptions(process.LaunchDetachedOptions{
			Executable:    exe,
			Args:          buildIDEArgs(),
			ExtraEnv:      curEnv,
			RemoveEnvKeys: proxyRemoveEnv,
			WorkDir:       launchInst.WorkDir,
		})

	case PlatformTrae:
		exeKey, err := r.prepareTraeInstanceDir(ctx, launchInst)
		if err != nil {
			r.stopInstanceBridge(launchInst.ID)
			return r.Snapshot(), ManagedInstance{}, err
		}
		exe := r.resolveClientExecutable(exeKey, customPaths)
		if exe == "" {
			exe = r.resolveClientExecutable(PlatformTrae, customPaths)
		}
		if exe == "" {
			r.stopInstanceBridge(launchInst.ID)
			return r.Snapshot(), ManagedInstance{}, errors.New("未定位到 Trae 可执行文件，请在设置中指定路径")
		}
		traeEnv := append(buildIsolatedDesktopBaseEnv(launchInst.ProfileDir), proxyEnv...)
		pid, launchErr = r.launcher().LaunchDetachedWithOptions(process.LaunchDetachedOptions{
			Executable:    exe,
			Args:          buildIDEArgs(),
			ExtraEnv:      traeEnv,
			RemoveEnvKeys: proxyRemoveEnv,
			WorkDir:       launchInst.WorkDir,
		})

	case PlatformKiro:
		kiroEnv, err := r.prepareKiroInstanceDir(launchInst)
		if err != nil {
			r.stopInstanceBridge(launchInst.ID)
			return r.Snapshot(), ManagedInstance{}, err
		}
		exe := r.resolveClientExecutable(PlatformKiro, customPaths)
		if exe == "" {
			r.stopInstanceBridge(launchInst.ID)
			return r.Snapshot(), ManagedInstance{}, errors.New("未定位到 Kiro 可执行文件，请在设置中指定路径")
		}
		pid, launchErr = r.launcher().LaunchDetachedWithOptions(process.LaunchDetachedOptions{
			Executable:    exe,
			Args:          buildIDEArgs(),
			ExtraEnv:      append(kiroEnv, proxyEnv...),
			RemoveEnvKeys: proxyRemoveEnv,
			WorkDir:       launchInst.WorkDir,
		})

	case PlatformQoder:
		exeKey, qoderEnv, err := r.prepareQoderInstanceDir(launchInst, fp)
		if err != nil {
			r.stopInstanceBridge(launchInst.ID)
			return r.Snapshot(), ManagedInstance{}, err
		}
		exe := r.resolveClientExecutable(exeKey, customPaths)
		if exe == "" {
			exe = r.resolveClientExecutable(PlatformQoder, customPaths)
		}
		if exe == "" {
			r.stopInstanceBridge(launchInst.ID)
			return r.Snapshot(), ManagedInstance{}, errors.New("未定位到 Qoder 可执行文件，请在设置中指定路径")
		}
		pid, launchErr = r.launcher().LaunchDetachedWithOptions(process.LaunchDetachedOptions{
			Executable:    exe,
			Args:          buildIDEArgs(),
			ExtraEnv:      append(qoderEnv, proxyEnv...),
			RemoveEnvKeys: proxyRemoveEnv,
			WorkDir:       launchInst.WorkDir,
		})

	default:
		r.stopInstanceBridge(launchInst.ID)
		return r.Snapshot(), ManagedInstance{}, fmt.Errorf("不支持的多开平台: %s", launchInst.Platform)
	}

	if launchErr != nil {
		r.stopInstanceBridge(launchInst.ID)
		return r.Snapshot(), ManagedInstance{}, launchErr
	}

	now := time.Now().UnixMilli()
	r.mu.Lock()
	for i := range r.state.Instances {
		if r.state.Instances[i].ID == inst.ID {
			if pid > 0 {
				r.state.Instances[i].LastPID = uint32(pid)
				r.state.Instances[i].Running = true
			}
			r.state.Instances[i].LastLaunchedAt = now
			if preflight.ProxyProbe != nil && preflight.ProxyProbe.Reachable {
				r.state.Instances[i].LastExitIP = preflight.ProxyProbe.ExitIP
				r.state.Instances[i].LastExitCountry = preflight.ProxyProbe.CountryCode
			}
			inst = r.state.Instances[i]
			break
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()

	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, r.annotateInstanceForView(inst), nil
}

func (r *Runtime) stopInstanceBridge(instanceID string) {
	if r.proxyBridges != nil {
		r.proxyBridges.Stop(instanceID)
	}
}

func (r *Runtime) ensureInstanceStickyFingerprint(ctx context.Context, inst ManagedInstance) ManagedInstance {
	mode := normalizeFingerprintMode(inst.FingerprintMode)
	if mode != FingerprintModeAutoIsolated || inst.InlineFingerprint != nil {
		return inst
	}
	fp := newGeneratedFingerprintProfile(inst.Name+" 独立指纹", inst.Platform)
	r.mu.Lock()
	for i := range r.state.Instances {
		if r.state.Instances[i].ID == inst.ID {
			if r.state.Instances[i].InlineFingerprint == nil {
				r.state.Instances[i].FingerprintMode = FingerprintModeAutoIsolated
				r.state.Instances[i].InlineFingerprint = &fp
				_ = r.saveStateLocked(ctx)
			}
			inst = r.state.Instances[i]
			break
		}
	}
	r.mu.Unlock()
	return inst
}

// StopInstance 关闭指定受管多开实例进程树、释放回环代理桥并回采最新轮换令牌。
func (r *Runtime) StopInstance(ctx context.Context, instanceID string, force bool) (HubSnapshot, error) {
	inst, ok := r.findInstance(strings.TrimSpace(instanceID))
	if !ok {
		return r.Snapshot(), fmt.Errorf("未找到多开实例: %s", instanceID)
	}
	if pid := r.resolveInstanceLivePID(inst); pid > 0 {
		_ = r.launcher().StopPIDs(ctx, []uint32{pid}, force, 6*time.Second)
	}
	r.stopInstanceBridge(inst.ID)
	r.reconcileInstanceCredentialsToStore(ctx, inst)

	r.mu.Lock()
	for i := range r.state.Instances {
		if r.state.Instances[i].ID == inst.ID {
			r.state.Instances[i].LastPID = 0
			r.state.Instances[i].Running = false
			break
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()

	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

// StopAllInstances 批量停止指定平台（或全部平台）的运行中受管多开实例并回收所有关联代理桥。
func (r *Runtime) StopAllInstances(ctx context.Context, platformID string, force bool) (HubSnapshot, int, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	r.mu.RLock()
	var targets []ManagedInstance
	for _, inst := range r.state.Instances {
		if plat == "" || plat == "all" || inst.Platform == plat {
			targets = append(targets, inst)
		}
	}
	r.mu.RUnlock()

	var pids []uint32
	for _, inst := range targets {
		if pid := r.resolveInstanceLivePID(inst); pid > 0 {
			pids = append(pids, pid)
		}
		r.stopInstanceBridge(inst.ID)
	}
	if len(pids) > 0 {
		_ = r.launcher().StopPIDs(ctx, pids, force, 8*time.Second)
	}
	for _, inst := range targets {
		r.reconcileInstanceCredentialsToStore(ctx, inst)
	}

	r.mu.Lock()
	for i := range r.state.Instances {
		if plat == "" || plat == "all" || r.state.Instances[i].Platform == plat {
			r.state.Instances[i].LastPID = 0
			r.state.Instances[i].Running = false
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, len(pids), nil
}

func (r *Runtime) prepareAntigravityInstanceDir(ctx context.Context, inst ManagedInstance) error {
	geminiDir := filepath.Join(inst.ProfileDir, ".gemini")
	if err := os.MkdirAll(geminiDir, 0o700); err != nil {
		return fmt.Errorf("准备 Antigravity 实例凭据目录失败: %w", err)
	}
	if strings.TrimSpace(inst.BindAccountID) == "" {
		return nil
	}
	acc, ok := r.findAntigravityAccount(inst.BindAccountID)
	if !ok {
		return fmt.Errorf("实例绑定的 Antigravity 账号不存在: %s", inst.BindAccountID)
	}
	if err := r.validateAntigravityInstanceAccount(acc); err != nil {
		return err
	}
	agCtx := r.withAccountProxy(ctx, PlatformAntigravity, acc.ID)
	access, refresh, idTok, expirySec, err := r.ensureAntigravityFreshToken(agCtx, acc)
	if err != nil {
		return fmt.Errorf("准备实例 Antigravity Token 失败: %w", err)
	}
	var payload agSystemCredentialPayload
	payload.Token.AccessToken = access
	payload.Token.TokenType = "Bearer"
	payload.Token.RefreshToken = refresh
	payload.Token.Expiry = time.Unix(expirySec, 0).UTC().Format("2006-01-02T15:04:05.000000Z")
	payload.AuthMethod = "consumer"
	payload.IDToken = idTok
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if err = persistence.AtomicWriteFile(filepath.Join(geminiDir, agFallbackFileName), raw, 0o600); err != nil {
		return fmt.Errorf("写入 Antigravity 实例凭据失败: %w", err)
	}
	cliDir := filepath.Join(geminiDir, "antigravity-cli")
	if err = os.MkdirAll(cliDir, 0o700); err == nil {
		_ = persistence.AtomicWriteFile(filepath.Join(cliDir, agCLISessionFileName), raw, 0o600)
	}
	if strings.EqualFold(strings.TrimSpace(inst.TargetVariant), "ide") {
		instDBPath := filepath.Join(inst.ProfileDir, "User", "globalStorage", "state.vscdb")
		_ = os.MkdirAll(filepath.Dir(instDBPath), 0o700)
		_ = injectAntigravityStateDB(ctx, instDBPath, acc, access, refresh, idTok, expirySec)
	}
	return nil
}

func (r *Runtime) prepareCodexInstanceDir(inst ManagedInstance) error {
	r.syncCodexSharedAssets(inst.ProfileDir)
	if inst.BindAccountID == "" {
		return nil
	}
	acc, ok := r.findCodexAccount(inst.BindAccountID)
	if !ok {
		return fmt.Errorf("实例绑定的 Codex 账号不存在: %s", inst.BindAccountID)
	}
	if err := validateCodexSwitchPreconditions(acc); err != nil {
		return err
	}
	payload, err := r.buildCodexAuthPayload(acc)
	if err != nil {
		return err
	}
	authPath := filepath.Join(inst.ProfileDir, "auth.json")
	merged := mergeCodexAuthJSON(authPath, payload)
	enc, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return err
	}
	if err = persistence.AtomicWriteFile(authPath, append(enc, '\n'), 0o600); err != nil {
		return fmt.Errorf("写入 Codex 实例 auth.json 失败: %w", err)
	}
	if acc.AuthMode == "apikey" && (acc.APIBaseURL != "" || acc.APIModel != "") {
		_ = patchCodexConfigTOML(filepath.Join(inst.ProfileDir, "config.toml"), acc.APIBaseURL, acc.APIModel)
	}
	return nil
}

func (r *Runtime) findInstance(id string) (ManagedInstance, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, inst := range r.state.Instances {
		if inst.ID == id {
			return inst, true
		}
	}
	return ManagedInstance{}, false
}

func splitArgsLoose(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var out []string
	var cur strings.Builder
	inQuote := rune(0)
	for _, ch := range raw {
		switch {
		case inQuote != 0:
			if ch == inQuote {
				inQuote = 0
			} else {
				cur.WriteRune(ch)
			}
		case ch == '"' || ch == '\'':
			inQuote = ch
		case ch == ' ' || ch == '\t':
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(ch)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}
