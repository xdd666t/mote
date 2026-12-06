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

func (s *Service) Preflight(ctx context.Context, instanceID string, probeNetwork bool) (spi.InstancePreflightReport, error) {
	inst, ok, err := s.repo.GetInstance(ctx, instanceID)
	if err != nil {
		return spi.InstancePreflightReport{}, err
	}
	if !ok {
		return spi.InstancePreflightReport{}, fmt.Errorf("未找到多开实例: %s", instanceID)
	}
	return s.RunPreflight(ctx, inst, probeNetwork), nil
}

func (s *Service) RunPreflight(ctx context.Context, inst spi.ManagedInstance, probeNetwork bool) spi.InstancePreflightReport {
	report := spi.InstancePreflightReport{
		InstanceID: inst.ID,
		CanStart:   true,
		Checks:     make([]spi.InstancePreflightCheck, 0, 6),
		CheckedAt:  time.Now().UnixMilli(),
	}
	addCheck := func(c spi.InstancePreflightCheck) {
		report.Checks = append(report.Checks, c)
		if c.Status == "block" {
			report.CanStart = false
			if report.BlockingError == "" {
				report.BlockingError = c.Message
			}
		}
	}

	// 1. 隔离目录校验
	if err := s.ValidateManagedDir(inst.Platform, inst.ProfileDir); err != nil {
		addCheck(spi.InstancePreflightCheck{Key: "directory", Label: "隔离目录安全", Status: "block", Message: err.Error()})
	} else {
		addCheck(spi.InstancePreflightCheck{Key: "directory", Label: "隔离目录安全", Status: "pass", Message: "已与宿主默认目录物理隔离"})
	}

	// 2. 绑定账号健康度与并发防重
	var boundAcc *spi.StoredAccount
	if strings.TrimSpace(inst.BindAccountID) != "" {
		if acc, ok, _ := s.repo.GetAccount(ctx, inst.Platform, inst.BindAccountID); !ok {
			addCheck(spi.InstancePreflightCheck{Key: "account", Label: "绑定账号状态", Status: "block", Message: "绑定的账号不存在或已移入回收站"})
		} else {
			boundAcc = &acc
			if acc.RequiresReauth {
				addCheck(spi.InstancePreflightCheck{Key: "account", Label: "绑定账号状态", Status: "block", Message: "绑定账号需要重新授权后方可启动"})
			} else {
				addCheck(spi.InstancePreflightCheck{Key: "account", Label: "绑定账号状态", Status: "pass", Message: "账号凭据状态正常"})
			}
		}
	}
	if err := s.CheckAccountConcurrency(ctx, inst); err != nil {
		addCheck(spi.InstancePreflightCheck{Key: "concurrency", Label: "同号防并发冲突", Status: "block", Message: err.Error()})
	} else {
		addCheck(spi.InstancePreflightCheck{Key: "concurrency", Label: "同号防并发冲突", Status: "pass", Message: "无同账号并发冲突"})
	}

	// 3. 代理策略与可选 Fail-Closed 出口探测
	effProxy := s.proxy.ResolveEffectiveForInstance(ctx, inst)
	report.EffectiveProxyLabel = effProxy.Label
	if probeNetwork && effProxy.Mode != spi.ProxyModeInherit {
		probe := s.proxy.ProbeResolved(ctx, effProxy)
		report.ProxyProbe = &probe
		if !probe.Reachable {
			st := "warn"
			if effProxy.FailClosed {
				st = "block"
			}
			addCheck(spi.InstancePreflightCheck{Key: "proxy", Label: "代理连通与国家门禁", Status: st, Message: spi.NonEmptyOr(probe.Error, "代理节点不可达")})
		} else if !probe.CountryMatched {
			st := "warn"
			if effProxy.FailClosed {
				st = "block"
			}
			addCheck(spi.InstancePreflightCheck{Key: "proxy", Label: "代理连通与国家门禁", Status: st, Message: fmt.Sprintf("实际出口国家 %s 与预期 %s 不符", probe.CountryCode, effProxy.ExpectedCountry)})
		} else {
			addCheck(spi.InstancePreflightCheck{Key: "proxy", Label: "代理连通与国家门禁", Status: "pass", Message: fmt.Sprintf("出口 %s (%s) · %dms", probe.ExitIP, probe.CountryCode, probe.LatencyMs)})
		}
	} else {
		addCheck(spi.InstancePreflightCheck{Key: "proxy", Label: "代理路由", Status: "pass", Message: effProxy.Label})
	}

	// 4. 平台专属预检（委托给 InstanceCapable，零硬编码）
	if _, ic, err := s.instanceCapable(inst.Platform); err == nil {
		for _, c := range ic.PreflightInstance(ctx, inst, boundAcc) {
			addCheck(c)
		}
	}
	return report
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
	if effProxy.NeedsLocalBridge() {
		bridgeURL, err = s.proxy.EnsureBridge(launchInst.ID, effProxy)
		if err != nil {
			return spi.ManagedInstance{}, fmt.Errorf("启动实例本地代理桥失败: %w", err)
		}
	} else {
		s.proxy.StopBridge(launchInst.ID)
	}
	effectiveProxyURL := bridgeURL
	if effectiveProxyURL == "" && effProxy.Mode == spi.ProxyModeCustom {
		effectiveProxyURL = effProxy.RawURL()
	}
	proxyFlags, proxyEnv, proxyRemoveEnv := proxy.BuildLaunchArtifacts(effProxy, bridgeURL)
	globalSettings := s.repo.GetGlobalSettings(ctx)

	spec, err := ic.PrepareInstanceLaunch(ctx, spi.InstanceLaunchPrepReq{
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
