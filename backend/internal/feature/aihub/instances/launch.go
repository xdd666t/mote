package instances

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mote/backend/internal/core/process"
	"mote/backend/internal/feature/aihub/fingerprint"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/proxy"
)

var chromiumStaleLockFiles = []string{
	"SingletonLock",
	"SingletonCookie",
	"SingletonSocket",
	"DevToolsActivePort",
	"lockfile",
}

// CleanupStaleChromiumLockfiles 仅在确认该实例无活跃进程时清理残留的 Chromium 单实例死锁文件。
func CleanupStaleChromiumLockfiles(profileDir string) {
	if strings.TrimSpace(profileDir) == "" {
		return
	}
	roots := []string{
		profileDir,
		filepath.Join(profileDir, "codex-app-data"),
	}
	for _, root := range roots {
		for _, name := range chromiumStaleLockFiles {
			_ = os.Remove(filepath.Join(root, name))
		}
	}
}

func SplitArgsLoose(raw string) []string {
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

// Start 执行 6 步启动前合规闸门、回采新鲜令牌、写入粘性指纹、按需拉起回环代理桥并启动隔离进程。
func (s *Service) Start(ctx context.Context, instanceID string) (model.HubSnapshot, model.ManagedInstance, error) {
	return s.startInternal(ctx, instanceID, false)
}

// BootstrapQoder 一键以未绑定空壳模式冷启动 Qoder 多开实例，让客户端自动生成独立的 Local State 加密密钥。
func (s *Service) BootstrapQoder(ctx context.Context, instanceID string) (model.HubSnapshot, model.ManagedInstance, error) {
	inst, ok := s.Find(strings.TrimSpace(instanceID))
	if !ok {
		return s.ops.Snapshot(), model.ManagedInstance{}, fmt.Errorf("未找到多开实例: %s", instanceID)
	}
	if inst.Platform != model.PlatformQoder {
		return s.ops.Snapshot(), model.ManagedInstance{}, errors.New("仅 Qoder 实例需要初始化 Local State")
	}
	return s.startInternal(ctx, instanceID, true)
}

func (s *Service) startInternal(ctx context.Context, instanceID string, unboundBootstrap bool) (model.HubSnapshot, model.ManagedInstance, error) {
	inst, ok := s.Find(strings.TrimSpace(instanceID))
	if !ok {
		return s.ops.Snapshot(), model.ManagedInstance{}, fmt.Errorf("未找到多开实例: %s", instanceID)
	}
	inst = s.EnsureStickyFingerprint(ctx, inst)

	launchInst := inst
	if unboundBootstrap {
		launchInst.BindAccountID = ""
	}

	effProxy := s.proxy.ResolveEffectiveForInstance(launchInst)
	preflight := s.RunPreflight(ctx, launchInst, effProxy.FailClosed)
	if !preflight.CanStart {
		return s.ops.Snapshot(), s.AnnotateForView(inst), errors.New(model.NonEmptyOr(preflight.BlockingError, "启动前合规检查未通过"))
	}

	if err := os.MkdirAll(launchInst.ProfileDir, 0o700); err != nil {
		return s.ops.Snapshot(), model.ManagedInstance{}, fmt.Errorf("准备实例目录失败: %w", err)
	}

	if livePID := s.ResolveLivePID(launchInst); livePID == 0 {
		CleanupStaleChromiumLockfiles(launchInst.ProfileDir)
	}
	if !unboundBootstrap {
		s.ops.ReconcileWriteback(ctx, launchInst)
	}

	if launchInst.SyncEditorPrefs && launchInst.Platform != model.PlatformCodex && launchInst.LaunchMode != "cli" {
		s.fp.SyncSafeUserEditorAssets(s.env.IsolatedHost, launchInst.Platform, launchInst.ProfileDir)
	}

	var fp *model.DeviceFingerprintProfile
	var customPaths map[string]string
	s.repo.Read(func(st *model.PersistedHubStateV4) {
		fp, _ = s.fp.ResolveEffectiveLocked(st, launchInst)
		customPaths = make(map[string]string, len(st.Settings.CustomClientPaths))
		for k, v := range st.Settings.CustomClientPaths {
			customPaths[k] = v
		}
	})

	if fp != nil {
		fpTargetDir := launchInst.ProfileDir
		if launchInst.Platform == model.PlatformCodex {
			fpTargetDir = filepath.Join(launchInst.ProfileDir, "codex-app-data")
		}
		if err := fingerprint.ApplyVSCodeFingerprint(fpTargetDir, *fp, launchInst.DisableTelemetry); err != nil {
			return s.ops.Snapshot(), model.ManagedInstance{}, err
		}
	}

	var bridgeURL string
	if effProxy.NeedsLocalBridge() {
		var bErr error
		bridgeURL, bErr = s.proxy.EnsureBridge(launchInst.ID, effProxy)
		if bErr != nil {
			return s.ops.Snapshot(), model.ManagedInstance{}, fmt.Errorf("启动实例本地代理转发桥失败: %w", bErr)
		}
	} else {
		s.proxy.StopBridge(launchInst.ID)
	}
	effectiveProxyURL := bridgeURL
	if effectiveProxyURL == "" && effProxy.Mode == model.ProxyModeCustom {
		effectiveProxyURL = effProxy.RawURL()
	}
	proxyFlags, proxyEnv, proxyRemoveEnv := proxy.BuildLaunchArtifacts(effProxy, bridgeURL)

	if launchInst.Platform == model.PlatformCodex {
		_ = fingerprint.ApplyCodexInstanceEnvFile(launchInst.ProfileDir, effectiveProxyURL, effProxy.BypassList, effProxy.Mode)
	} else if launchInst.LaunchMode != "cli" {
		_ = fingerprint.ApplyVSCodeProxySettings(launchInst.ProfileDir, effectiveProxyURL, effProxy.Mode)
	}

	extraArgs := SplitArgsLoose(launchInst.ExtraArgs)
	buildIDEArgs := func() []string {
		args := []string{"--user-data-dir=" + launchInst.ProfileDir}
		if NormalizeExtensionsMode(launchInst.ExtensionsMode) == model.ExtensionsModeIsolated {
			extDir := filepath.Join(launchInst.ProfileDir, "extensions")
			_ = os.MkdirAll(extDir, 0o700)
			args = append(args, "--extensions-dir="+extDir)
		} else if hostExt := fingerprint.ResolveHostExtensionsDir(s.env.HomeDir, launchInst.Platform); hostExt != "" {
			args = append(args, "--extensions-dir="+hostExt)
		}
		args = append(args, proxyFlags...)
		args = append(args, extraArgs...)
		return args
	}

	plan, planErr := s.ops.PrepareLaunchPlan(ctx, launchInst, fp, customPaths, proxyFlags, proxyEnv, proxyRemoveEnv, extraArgs, buildIDEArgs)
	if planErr != nil {
		s.proxy.StopBridge(launchInst.ID)
		return s.ops.Snapshot(), model.ManagedInstance{}, planErr
	}

	var pid int
	var launchErr error
	if plan.IsTerminal {
		launchErr = s.launcher().LaunchInTerminalWithRemoveEnv(plan.WorkDir, plan.TerminalCmd, plan.ExtraEnv, plan.RemoveEnvKeys)
	} else {
		pid, launchErr = s.launcher().LaunchDetachedWithOptions(process.LaunchDetachedOptions{
			Executable:    plan.Executable,
			Args:          plan.Args,
			ExtraEnv:      plan.ExtraEnv,
			RemoveEnvKeys: plan.RemoveEnvKeys,
			WorkDir:       plan.WorkDir,
		})
	}
	if launchErr != nil {
		s.proxy.StopBridge(launchInst.ID)
		return s.ops.Snapshot(), model.ManagedInstance{}, launchErr
	}

	now := time.Now().UnixMilli()
	_ = s.repo.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		for i := range st.Instances {
			if st.Instances[i].ID == inst.ID {
				if pid > 0 {
					st.Instances[i].LastPID = uint32(pid)
					st.Instances[i].Running = true
				}
				st.Instances[i].LastLaunchedAt = now
				if preflight.ProxyProbe != nil && preflight.ProxyProbe.Reachable {
					st.Instances[i].LastExitIP = preflight.ProxyProbe.ExitIP
					st.Instances[i].LastExitCountry = preflight.ProxyProbe.CountryCode
				}
				inst = st.Instances[i]
				break
			}
		}
		return true, nil
	})

	snap := s.ops.Snapshot()
	s.ops.BroadcastSnapshot(snap)
	return snap, s.AnnotateForView(inst), nil
}

func (s *Service) EnsureStickyFingerprint(ctx context.Context, inst model.ManagedInstance) model.ManagedInstance {
	mode := fingerprint.NormalizeMode(inst.FingerprintMode)
	if mode != model.FingerprintModeAutoIsolated || inst.InlineFingerprint != nil {
		return inst
	}
	fp := fingerprint.NewGeneratedProfile(inst.Name+" 独立指纹", inst.Platform)
	_ = s.repo.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		for i := range st.Instances {
			if st.Instances[i].ID == inst.ID {
				if st.Instances[i].InlineFingerprint == nil {
					st.Instances[i].FingerprintMode = model.FingerprintModeAutoIsolated
					st.Instances[i].InlineFingerprint = &fp
					inst = st.Instances[i]
					return true, nil
				}
				inst = st.Instances[i]
				return false, nil
			}
		}
		return false, nil
	})
	return inst
}

// Stop 关闭指定受管多开实例进程树、释放回环代理桥并回采最新轮换令牌。
func (s *Service) Stop(ctx context.Context, instanceID string, force bool) (model.HubSnapshot, error) {
	inst, ok := s.Find(strings.TrimSpace(instanceID))
	if !ok {
		return s.ops.Snapshot(), fmt.Errorf("未找到多开实例: %s", instanceID)
	}
	if pid := s.ResolveLivePID(inst); pid > 0 {
		_ = s.launcher().StopPIDs(ctx, []uint32{pid}, force, 6*time.Second)
	}
	s.proxy.StopBridge(inst.ID)
	s.ops.ReconcileWriteback(ctx, inst)

	_ = s.repo.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		for i := range st.Instances {
			if st.Instances[i].ID == inst.ID {
				st.Instances[i].LastPID = 0
				st.Instances[i].Running = false
				break
			}
		}
		return true, nil
	})

	snap := s.ops.Snapshot()
	s.ops.BroadcastSnapshot(snap)
	return snap, nil
}

// StopAll 批量停止指定平台（或全部平台）的运行中受管多开实例并回收所有关联代理桥。
func (s *Service) StopAll(ctx context.Context, platformID string, force bool) (model.HubSnapshot, int, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	var targets []model.ManagedInstance
	s.repo.Read(func(st *model.PersistedHubStateV4) {
		for _, inst := range st.Instances {
			if plat == "" || plat == "all" || inst.Platform == plat {
				targets = append(targets, inst)
			}
		}
	})

	var pids []uint32
	for _, inst := range targets {
		if pid := s.ResolveLivePID(inst); pid > 0 {
			pids = append(pids, pid)
		}
		s.proxy.StopBridge(inst.ID)
	}
	if len(pids) > 0 {
		_ = s.launcher().StopPIDs(ctx, pids, force, 8*time.Second)
	}
	for _, inst := range targets {
		s.ops.ReconcileWriteback(ctx, inst)
	}

	_ = s.repo.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		for i := range st.Instances {
			if plat == "" || plat == "all" || st.Instances[i].Platform == plat {
				st.Instances[i].LastPID = 0
				st.Instances[i].Running = false
			}
		}
		return true, nil
	})
	snap := s.ops.Snapshot()
	s.ops.BroadcastSnapshot(snap)
	return snap, len(pids), nil
}
