package instances

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mote/backend/internal/ai/fingerprint"
	"mote/backend/internal/ai/proxy"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/process"
)

var chromiumStaleLockFiles = []string{
	"SingletonLock", "SingletonCookie", "SingletonSocket", "DevToolsActivePort", "lockfile",
}

func CleanupStaleChromiumLockfiles(profileDir string) {
	if strings.TrimSpace(profileDir) == "" {
		return
	}
	for _, name := range chromiumStaleLockFiles {
		_ = os.Remove(filepath.Join(profileDir, name))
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

func (s *Service) ValidateManagedDir(platformID, profileDir string) error {
	_, ic, err := s.instanceCapable(platformID)
	if err != nil {
		return err
	}
	cleanProfile, err := CanonicalizePathForOverlap(profileDir)
	if err != nil {
		return fmt.Errorf("解析多开实例目录失败: %w", err)
	}
	for _, root := range ic.HostDataRoots() {
		cleanRoot, rErr := CanonicalizePathForOverlap(root)
		if rErr != nil || cleanRoot == "" {
			continue
		}
		if PathsOverlap(cleanProfile, cleanRoot) {
			return fmt.Errorf("多开目录 %s 与宿主默认数据目录 %s 重叠，已阻止启动以防串号污染", profileDir, root)
		}
	}
	return nil
}

func (s *Service) CheckAccountConcurrency(ctx context.Context, inst spi.ManagedInstance) error {
	bindID := strings.TrimSpace(inst.BindAccountID)
	if bindID == "" {
		return nil
	}
	others, _ := s.repo.ListInstances(ctx, inst.Platform)
	for _, other := range others {
		if other.ID == inst.ID || strings.TrimSpace(other.BindAccountID) != bindID {
			continue
		}
		if s.ResolveLivePID(other) != 0 {
			return fmt.Errorf("该账号已在运行中的多开实例「%s」中使用，已阻止同号并发双开", other.Name)
		}
	}
	return nil
}

func (s *Service) Start(ctx context.Context, instanceID string) (spi.ManagedInstance, error) {
	return s.StartWithOptions(ctx, instanceID, false)
}

// StartWithOptions 执行完整启动流（unboundBootstrap=true 时以空壳模式初始化独立目录）。
func (s *Service) StartWithOptions(ctx context.Context, instanceID string, unboundBootstrap bool) (spi.ManagedInstance, error) {
	inst, ok, err := s.repo.GetInstance(ctx, instanceID)
	if err != nil {
		return spi.ManagedInstance{}, err
	}
	if !ok {
		return spi.ManagedInstance{}, fmt.Errorf("未找到多开实例: %s", instanceID)
	}
	_, ic, err := s.instanceCapable(inst.Platform)
	if err != nil {
		return spi.ManagedInstance{}, err
	}
	// 确保粘性指纹已生成
	if fingerprint.NormalizeMode(inst.FingerprintMode) == spi.FingerprintModeAutoIsolated && inst.InlineFingerprint == nil {
		fp := fingerprint.NewGeneratedProfile(inst.Name+" 独立指纹", inst.Platform)
		inst.InlineFingerprint = &fp
		_ = s.repo.SaveInstance(ctx, inst)
	}

	launchInst := inst
	if unboundBootstrap {
		launchInst.BindAccountID = ""
	}
	effProxy := s.proxy.ResolveEffectiveForInstance(ctx, launchInst)
	preflight := s.RunPreflight(ctx, launchInst, effProxy.FailClosed)
	if !preflight.CanStart {
		return s.AnnotateForView(ctx, inst), errors.New(spi.NonEmptyOr(preflight.BlockingError, "启动前合规预检未通过"))
	}
	if err = os.MkdirAll(launchInst.ProfileDir, 0o700); err != nil {
		return spi.ManagedInstance{}, fmt.Errorf("准备实例目录失败: %w", err)
	}
	if s.ResolveLivePID(launchInst) == 0 {
		CleanupStaleChromiumLockfiles(launchInst.ProfileDir)
	}

	var boundAcc *spi.StoredAccount
	if !unboundBootstrap && strings.TrimSpace(launchInst.BindAccountID) != "" {
		if acc, found, _ := s.repo.GetAccount(ctx, launchInst.Platform, launchInst.BindAccountID); found {
			ic.ReconcileInstanceWriteback(ctx, launchInst.ProfileDir, acc)
			if refreshed, found2, _ := s.repo.GetAccount(ctx, launchInst.Platform, launchInst.BindAccountID); found2 {
				boundAcc = &refreshed
			} else {
				boundAcc = &acc
			}
		}
	}

	fp, _ := s.fp.ResolveEffective(ctx, launchInst)
	var bridgeURL string
	startedBridge := false
	if effProxy.NeedsLocalBridge() {
		bridgeURL, err = s.proxy.EnsureBridge(launchInst.ID, effProxy)
		if err != nil {
			return spi.ManagedInstance{}, fmt.Errorf("启动实例本地代理桥失败: %w", err)
		}
		startedBridge = true
	} else {
		s.proxy.StopBridge(launchInst.ID)
	}
	launchSucceeded := false
	defer func() {
		if startedBridge && !launchSucceeded {
			s.proxy.StopBridge(launchInst.ID)
		}
	}()

	effectiveProxyURL := bridgeURL
	if effectiveProxyURL == "" && effProxy.Mode == spi.ProxyModeCustom {
		effectiveProxyURL = effProxy.RawURL()
	}
	proxyFlags, proxyEnv, proxyRemoveEnv := proxy.BuildLaunchArtifacts(effProxy, bridgeURL)
	globalSettings := s.repo.GetGlobalSettings(ctx)

	prepCtx := ctx
	if boundAcc != nil && s.proxy != nil {
		prepCtx = s.proxy.WithAccountProxy(ctx, launchInst.Platform, boundAcc.ID)
	}
	spec, err := ic.PrepareInstanceLaunch(prepCtx, spi.InstanceLaunchPrepReq{
		Instance:          launchInst,
		BoundAccount:      boundAcc,
		Fingerprint:       fp,
		CustomPaths:       globalSettings.CustomClientPaths,
		EffectiveProxy:    effProxy,
		EffectiveProxyURL: effectiveProxyURL,
		ProxyFlags:        proxyFlags,
		ProxyEnv:          proxyEnv,
		ProxyRemoveEnv:    proxyRemoveEnv,
		ExtraArgs:         SplitArgsLoose(launchInst.ExtraArgs),
		UnboundBootstrap:  unboundBootstrap,
	})
	if err != nil {
		return spi.ManagedInstance{}, err
	}
	if spec.FingerprintTargetDir != "" && spec.FingerprintTargetDir != launchInst.ProfileDir && s.ResolveLivePID(launchInst) == 0 {
		CleanupStaleChromiumLockfiles(spec.FingerprintTargetDir)
	}
	// 统一按 ExtensionsMode 与 HostExtensionsDirs 注入 --extensions-dir（零平台硬编码）
	if launchInst.LaunchMode != "cli" && !spec.UseTerminal && !hasArgPrefix(spec.Args, "--extensions-dir") {
		if hostExts := ic.HostExtensionsDirs(); len(hostExts) > 0 {
			if NormalizeExtensionsMode(launchInst.ExtensionsMode) == spi.ExtensionsModeIsolated {
				extDir := filepath.Join(launchInst.ProfileDir, "extensions")
				_ = os.MkdirAll(extDir, 0o700)
				spec.Args = append(spec.Args, "--extensions-dir="+extDir)
			} else if hostExt := pickHostExtensionsDir(hostExts); hostExt != "" {
				spec.Args = append(spec.Args, "--extensions-dir="+hostExt)
			}
		}
	}
	if !spec.SkipEditorPrefSync && launchInst.SyncEditorPrefs && launchInst.LaunchMode != "cli" {
		s.fp.SyncSafeUserEditorAssets(s.env.Isolated, launchInst.Platform, launchInst.ProfileDir)
	}
	if fp != nil {
		fpTargetDir := spi.NonEmptyOr(spec.FingerprintTargetDir, launchInst.ProfileDir)
		if err = fingerprint.ApplyVSCodeFingerprint(fpTargetDir, *fp, launchInst.DisableTelemetry); err != nil {
			return spi.ManagedInstance{}, err
		}
	}

	var pid int
	if spec.UseTerminal {
		err = s.launcher().LaunchInTerminalWithRemoveEnv(spec.WorkDir, spec.TerminalCommand, spec.ExtraEnv, spec.RemoveEnv)
	} else {
		pid, err = s.launcher().LaunchDetachedWithOptions(process.LaunchDetachedOptions{
			Executable:    spec.ExePath,
			Args:          spec.Args,
			ExtraEnv:      spec.ExtraEnv,
			RemoveEnvKeys: spec.RemoveEnv,
			WorkDir:       spec.WorkDir,
		})
	}
	if err != nil {
		return spi.ManagedInstance{}, fmt.Errorf("启动多开实例失败: %w", err)
	}
	launchSucceeded = true
	inst.LastPID = uint32(pid)
	inst.LastLaunchedAt = time.Now().UnixMilli()
	if preflight.ProxyProbe != nil && preflight.ProxyProbe.Reachable {
		inst.LastExitIP = preflight.ProxyProbe.ExitIP
		inst.LastExitCountry = preflight.ProxyProbe.CountryCode
	}
	_ = s.repo.SaveInstance(ctx, inst)
	if s.resolver != nil {
		s.resolver.NotifyChanged(inst.Platform)
	}
	return s.AnnotateForView(ctx, inst), nil
}

func (s *Service) Stop(ctx context.Context, instanceID string, force bool) error {
	inst, ok, err := s.repo.GetInstance(ctx, instanceID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("未找到多开实例: %s", instanceID)
	}
	if pid := s.ResolveLivePID(inst); pid != 0 {
		_ = s.launcher().StopPIDs(ctx, []uint32{pid}, force, 8*time.Second)
	}
	s.proxy.StopBridge(inst.ID)
	if strings.TrimSpace(inst.BindAccountID) != "" {
		if _, ic, iErr := s.instanceCapable(inst.Platform); iErr == nil {
			if acc, found, _ := s.repo.GetAccount(ctx, inst.Platform, inst.BindAccountID); found {
				ic.ReconcileInstanceWriteback(ctx, inst.ProfileDir, acc)
			}
		}
	}
	inst.LastPID = 0
	inst.Running = false
	_ = s.repo.SaveInstance(ctx, inst)
	if s.resolver != nil {
		s.resolver.NotifyChanged(inst.Platform)
	}
	return nil
}

func (s *Service) StopAll(ctx context.Context, platformID string, force bool) int {
	list, _ := s.repo.ListInstances(ctx, platformID)
	stopped := 0
	for _, inst := range list {
		if s.ResolveLivePID(inst) != 0 {
			if s.Stop(ctx, inst.ID, force) == nil {
				stopped++
			}
		} else {
			s.proxy.StopBridge(inst.ID)
		}
	}
	return stopped
}

func hasArgPrefix(args []string, prefix string) bool {
	low := strings.ToLower(prefix)
	for _, a := range args {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(a)), low) {
			return true
		}
	}
	return false
}

func pickHostExtensionsDir(candidates []string) string {
	for _, d := range candidates {
		if strings.TrimSpace(d) == "" {
			continue
		}
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			return d
		}
	}
	if len(candidates) > 0 {
		return strings.TrimSpace(candidates[0])
	}
	return ""
}
