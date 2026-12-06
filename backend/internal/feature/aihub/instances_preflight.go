package aihub

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func platformProcessImageNames(platformID, targetVariant string) []string {
	switch platformID {
	case PlatformCodex:
		return []string{"Codex.exe", "ChatGPT.exe", "codex.exe"}
	case PlatformAntigravity:
		if strings.EqualFold(strings.TrimSpace(targetVariant), "ide") {
			return []string{"Antigravity IDE.exe", "Antigravity.exe"}
		}
		return []string{"Antigravity.exe", "Antigravity IDE.exe"}
	case PlatformWorkBuddy:
		return []string{"WorkBuddy.exe", "WorkBuddy-app.exe"}
	case PlatformCursor:
		return []string{"Cursor.exe"}
	case PlatformKiro:
		return []string{"Kiro.exe"}
	case PlatformTrae:
		return []string{"Trae CN.exe", "Trae.exe", "TRAE SOLO CN.exe", "TRAE SOLO.exe", "Trae Solo CN.exe", "Trae Solo.exe"}
	case PlatformQoder:
		return []string{"Qoder CN.exe", "QoderCN.exe", "Qoder.exe"}
	default:
		return nil
	}
}

// resolveInstanceLivePID 优先按进程映像名 + 命令行包含实例 ProfileDir 精准定位实时进程（防 Electron 启动器派生丢 PID 与 PID 复用误杀）。
func (r *Runtime) resolveInstanceLivePID(inst ManagedInstance) uint32 {
	if inst.LaunchMode != "cli" && strings.TrimSpace(inst.ProfileDir) != "" {
		images := platformProcessImageNames(inst.Platform, inst.TargetVariant)
		if pids := r.launcher().FindPIDsByImageAndCmdline(images, inst.ProfileDir); len(pids) > 0 {
			return pids[0]
		}
	}
	if inst.LastPID > 0 && r.launcher().IsPIDRunning(inst.LastPID) {
		return inst.LastPID
	}
	return 0
}

// FocusInstanceWindow 一键将指定运行中受管实例的桌面窗口置前聚焦。
func (r *Runtime) FocusInstanceWindow(instanceID string) (bool, error) {
	inst, ok := r.findInstance(strings.TrimSpace(instanceID))
	if !ok {
		return false, fmt.Errorf("未找到多开实例: %s", instanceID)
	}
	pid := r.resolveInstanceLivePID(inst)
	if pid == 0 {
		return false, errors.New("该多开实例当前未在运行")
	}
	if !r.launcher().FocusWindowByPID(pid) {
		return false, errors.New("未找到该实例的可见桌面窗口（可能为终端模式或已最小化到托盘）")
	}
	return true, nil
}

// PreflightInstance 执行启动前 6 步合规与稳定性预检（不修改磁盘、不拉起客户端）。
func (r *Runtime) PreflightInstance(ctx context.Context, instanceID string, probeNetwork bool) (InstancePreflightReport, error) {
	inst, ok := r.findInstance(strings.TrimSpace(instanceID))
	if !ok {
		return InstancePreflightReport{}, fmt.Errorf("未找到多开实例: %s", instanceID)
	}
	return r.runInstancePreflight(ctx, inst, probeNetwork), nil
}

func (r *Runtime) runInstancePreflight(ctx context.Context, inst ManagedInstance, probeNetwork bool) InstancePreflightReport {
	report := InstancePreflightReport{
		InstanceID: inst.ID,
		CanStart:   true,
		Checks:     make([]InstancePreflightCheck, 0, 6),
		CheckedAt:  time.Now().UnixMilli(),
	}
	addCheck := func(c InstancePreflightCheck) {
		report.Checks = append(report.Checks, c)
		if c.Status == "block" {
			report.CanStart = false
			if report.BlockingError == "" {
				report.BlockingError = c.Message
			}
		}
	}

	// 1. 隔离目录边界校验
	if err := r.validateManagedInstanceDir(inst.Platform, inst.ProfileDir); err != nil {
		addCheck(InstancePreflightCheck{Key: "directory", Label: "目录隔离", Status: "block", Message: err.Error()})
	} else {
		addCheck(InstancePreflightCheck{Key: "directory", Label: "目录隔离", Status: "pass", Message: "独立受管目录，与宿主数据零重叠"})
	}

	// 2. 绑定账号健康度校验
	if err := r.validateInstanceBoundAccountHealth(inst); err != nil {
		addCheck(InstancePreflightCheck{Key: "account", Label: "账号健康", Status: "block", Message: err.Error()})
	} else if strings.TrimSpace(inst.BindAccountID) == "" {
		addCheck(InstancePreflightCheck{Key: "account", Label: "账号健康", Status: "warn", Message: "未绑定账号（将在实例内手动登录）"})
	} else {
		addCheck(InstancePreflightCheck{Key: "account", Label: "账号健康", Status: "pass", Message: "绑定账号状态正常，允许启动"})
	}

	// 3. 同号并发双开与主端冲突校验
	if err := r.checkInstanceAccountConcurrency(inst); err != nil {
		addCheck(InstancePreflightCheck{Key: "concurrency", Label: "并发防撞", Status: "block", Message: err.Error()})
	} else if warn := r.checkHostClientAccountWarning(inst); warn != "" {
		addCheck(InstancePreflightCheck{Key: "concurrency", Label: "并发防撞", Status: "warn", Message: warn})
	} else {
		addCheck(InstancePreflightCheck{Key: "concurrency", Label: "并发防撞", Status: "pass", Message: "未检测到同账号并发双开冲突"})
	}

	// 4. 设备指纹与碰撞检测
	r.mu.RLock()
	fp, fpLabel := r.resolveEffectiveFingerprintLocked(inst)
	fpWarns := r.detectInstanceFingerprintCollisionsLocked(inst, fp)
	r.mu.RUnlock()
	if normalizeFingerprintMode(inst.FingerprintMode) == FingerprintModeSystemDefault {
		addCheck(InstancePreflightCheck{Key: "fingerprint", Label: "设备指纹", Status: "warn", Message: "当前使用客户端默认初始化，未锁定粘性指纹"})
	} else if len(fpWarns) > 0 {
		addCheck(InstancePreflightCheck{Key: "fingerprint", Label: "设备指纹", Status: "warn", Message: strings.Join(fpWarns, "；")})
	} else {
		addCheck(InstancePreflightCheck{Key: "fingerprint", Label: "设备指纹", Status: "pass", Message: "已绑定固定独立指纹：" + fpLabel})
	}

	// 5. 代理出口与 Fail-Closed 门禁
	spec := r.resolveEffectiveProxyForInstance(inst)
	report.EffectiveProxyLabel = spec.Label
	if spec.Mode == ProxyModeProfile && spec.Host == "" {
		st := "warn"
		if spec.FailClosed {
			st = "block"
		}
		addCheck(InstancePreflightCheck{Key: "proxy", Label: "代理出口", Status: st, Message: "引用的代理池节点不存在或已被删除"})
	} else if probeNetwork && (spec.Mode == ProxyModeCustom || spec.FailClosed) {
		probe := r.probeResolvedProxy(ctx, spec)
		report.ProxyProbe = &probe
		if !probe.Reachable {
			st := "warn"
			if spec.FailClosed {
				st = "block"
			}
			addCheck(InstancePreflightCheck{
				Key: "proxy", Label: "代理出口", Status: st,
				Message: fmt.Sprintf("代理不可达（%s）%s", spec.Label, func() string {
					if spec.FailClosed {
						return "，已触发 Fail-Closed 阻断以防泄露真实 IP"
					}
					return ""
				}()),
				Detail: probe.Error,
			})
		} else if spec.ExpectedCountry != "" && !probe.CountryMatched {
			st := "warn"
			if spec.FailClosed {
				st = "block"
			}
			addCheck(InstancePreflightCheck{
				Key: "proxy", Label: "代理出口", Status: st,
				Message: fmt.Sprintf("实测出口国家 %s 与期望 %s 不符（%s）", nonEmptyOr(probe.CountryCode, "未知"), spec.ExpectedCountry, probe.ExitIP),
			})
		} else {
			addCheck(InstancePreflightCheck{
				Key: "proxy", Label: "代理出口", Status: "pass",
				Message: fmt.Sprintf("%s · %s (%s) · %dms", spec.Label, nonEmptyOr(probe.CountryCode, "OK"), probe.ExitIP, probe.LatencyMs),
			})
		}
	} else if spec.Mode == ProxyModeCustom {
		addCheck(InstancePreflightCheck{Key: "proxy", Label: "代理出口", Status: "pass", Message: fmt.Sprintf("已绑定代理 %s (%s)", spec.Label, spec.redactedEndpoint())})
	} else if spec.Mode == ProxyModeDirect {
		addCheck(InstancePreflightCheck{Key: "proxy", Label: "代理出口", Status: "warn", Message: "强制直连模式（共享本机公网出口 IP）"})
	} else {
		addCheck(InstancePreflightCheck{Key: "proxy", Label: "代理出口", Status: "warn", Message: "继承系统代理（多实例可能共享同一出口 IP）"})
	}

	// 6. 平台前置可执行文件与特殊条件检查
	if err := r.validateInstancePlatformPreconditions(inst); err != nil {
		addCheck(InstancePreflightCheck{Key: "platform", Label: "客户端环境", Status: "block", Message: err.Error()})
	} else {
		addCheck(InstancePreflightCheck{Key: "platform", Label: "客户端环境", Status: "pass", Message: "目标客户端可执行环境已就绪"})
	}
	return report
}

func (r *Runtime) validateInstanceBoundAccountHealth(inst ManagedInstance) error {
	bindID := strings.TrimSpace(inst.BindAccountID)
	if bindID == "" {
		return nil
	}
	switch inst.Platform {
	case PlatformCodex:
		acc, ok := r.findCodexAccount(bindID)
		if !ok {
			return fmt.Errorf("实例绑定的 Codex 账号不存在: %s", bindID)
		}
		return validateCodexSwitchPreconditions(acc)
	case PlatformAntigravity:
		acc, ok := r.findAntigravityAccount(bindID)
		if !ok {
			return fmt.Errorf("实例绑定的 Antigravity 账号不存在: %s", bindID)
		}
		return r.validateAntigravityInstanceAccount(acc)
	case PlatformWorkBuddy:
		acc, ok := r.findWorkBuddyAccount(bindID)
		if !ok {
			return fmt.Errorf("实例绑定的 WorkBuddy 账号不存在: %s", bindID)
		}
		if acc.RequiresReauth {
			return errors.New("该 WorkBuddy 账号需要重新授权，已阻止启动多开实例")
		}
	case PlatformCursor:
		acc, ok := r.findCursorAccount(bindID)
		if !ok {
			return fmt.Errorf("实例绑定的 Cursor 账号不存在: %s", bindID)
		}
		if isKiroStatusBanned(acc.Status, acc.StatusReason) {
			return errors.New("该 Cursor 账号处于封禁/受限状态，已阻止启动多开实例")
		}
	case PlatformKiro:
		acc, ok := r.findKiroAccount(bindID)
		if !ok {
			return fmt.Errorf("实例绑定的 Kiro 账号不存在: %s", bindID)
		}
		if isKiroStatusBanned(acc.Status, acc.StatusReason) {
			return errors.New("该 Kiro 账号处于封禁/受限状态，已阻止启动多开实例")
		}
	case PlatformTrae:
		if _, ok := r.findTraeAccount(bindID); !ok {
			return fmt.Errorf("实例绑定的 Trae 账号不存在: %s", bindID)
		}
	case PlatformQoder:
		if _, ok := r.findQoderAccount(bindID); !ok {
			return fmt.Errorf("实例绑定的 Qoder 账号不存在: %s", bindID)
		}
	}
	return nil
}

func (r *Runtime) checkHostClientAccountWarning(inst ManagedInstance) string {
	bindID := strings.TrimSpace(inst.BindAccountID)
	if bindID == "" || inst.Platform == PlatformCodex {
		return ""
	}
	r.mu.RLock()
	activeHostID := r.state.ActiveAccountIDs[inst.Platform]
	r.mu.RUnlock()
	if activeHostID != bindID {
		return ""
	}
	images := platformProcessImageNames(inst.Platform, inst.TargetVariant)
	if !r.launcher().IsAnyImageRunning(images) {
		return ""
	}
	// 若运行中进程全都是托管实例（不是宿主主端），不误报
	if len(r.launcher().FindPIDsByImageAndCmdline(images, inst.ProfileDir)) > 0 {
		return ""
	}
	return "本机主客户端当前活跃账号与该实例相同，同时在线可能造成会话互踢，建议在主端切换其他账号"
}

func (r *Runtime) validateInstancePlatformPreconditions(inst ManagedInstance) error {
	r.mu.RLock()
	customPaths := make(map[string]string, len(r.state.Settings.CustomClientPaths))
	for k, v := range r.state.Settings.CustomClientPaths {
		customPaths[k] = v
	}
	r.mu.RUnlock()

	if inst.LaunchMode == "cli" {
		return nil
	}
	switch inst.Platform {
	case PlatformCodex:
		codexInst := r.resolveCodexInstall(customPaths)
		if codexInst.InstallKind == "msix" {
			return errors.New("Windows Store MSIX 版 Codex 受系统沙盒限制不支持直接多开桌面端；请改用「终端 CLI 模式」或在设置中指定独立版 Codex.exe")
		}
		if codexInst.ExePath == "" {
			return errors.New("未定位到 Codex 可执行文件，请在设置中指定路径或改用 CLI 模式")
		}
	case PlatformAntigravity:
		exeKey := PlatformAntigravity
		if strings.EqualFold(strings.TrimSpace(inst.TargetVariant), "ide") {
			exeKey = "antigravity_ide"
		}
		exe := r.resolveClientExecutable(exeKey, customPaths)
		if exe == "" && exeKey == "antigravity_ide" {
			exe = r.resolveClientExecutable(PlatformAntigravity, customPaths)
		}
		if exe == "" {
			return errors.New("未定位到 Antigravity 可执行文件，请在设置中指定路径")
		}
		return r.verifyAntigravityDesktopIsolationSupport(exe)
	case PlatformQoder:
		if strings.TrimSpace(inst.BindAccountID) != "" && !fileExistsRegular(filepath.Join(inst.ProfileDir, "Local State")) {
			return errors.New("Qoder 实例尚未生成独立 Local State 加密密钥；请先点击「一键初始化」冷启动一次后再绑定账号启动")
		}
	}
	return nil
}

func (r *Runtime) detectInstanceFingerprintCollisionsLocked(inst ManagedInstance, fp *DeviceFingerprintProfile) []string {
	if fp == nil {
		return nil
	}
	var warns []string
	for _, other := range r.state.Instances {
		if other.ID == inst.ID || other.Platform != inst.Platform {
			continue
		}
		// 绑定不同账号但复用同一设备指纹时发出防撞告警
		if inst.BindAccountID != "" && other.BindAccountID != "" && inst.BindAccountID == other.BindAccountID {
			continue
		}
		otherFP, _ := r.resolveEffectiveFingerprintLocked(other)
		if otherFP != nil && (strings.EqualFold(otherFP.MachineID, fp.MachineID) || strings.EqualFold(otherFP.DevDeviceID, fp.DevDeviceID)) {
			warns = append(warns, fmt.Sprintf("与实例「%s」共享同一设备指纹", other.Name))
			break
		}
	}
	return warns
}

// buildProxyLaunchArtifacts 根据最终解析代理与本地回环桥地址，构造客户端 CLI 参数、全量大小写环境变量与需剔除的宿主代理键。
func buildProxyLaunchArtifacts(spec resolvedProxySpec, bridgeURL string) (cliFlags []string, extraEnv []string, removeEnv []string) {
	allProxyEnvKeys := []string{
		"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY",
		"http_proxy", "https_proxy", "all_proxy", "no_proxy",
	}
	switch spec.Mode {
	case ProxyModeDirect:
		return []string{"--no-proxy-server"}, nil, allProxyEnvKeys
	case ProxyModeCustom:
		effectiveURL := strings.TrimSpace(bridgeURL)
		if effectiveURL == "" {
			effectiveURL = spec.rawURL()
		}
		if effectiveURL == "" {
			return nil, nil, nil
		}
		bypass := nonEmptyOr(spec.BypassList, "localhost,127.0.0.1,::1,.local")
		chromiumBypass := strings.ReplaceAll(bypass, ",", ";")
		if !strings.Contains(chromiumBypass, "<-loopback>") {
			chromiumBypass = "<-loopback>;" + chromiumBypass
		}
		cliFlags = append(cliFlags,
			"--proxy-server="+effectiveURL,
			"--proxy-bypass-list="+chromiumBypass,
		)
		if spec.WebRTCLeakGuard {
			cliFlags = append(cliFlags, "--force-webrtc-ip-handling-policy=disable_non_proxied_udp")
		}
		if spec.StrictDNSGuard {
			// 严格防止本机 DNS 泄露，同时强制放行 localhost / 127.0.0.1 保证 IDE 与内置 language_server 正常通信
			cliFlags = append(cliFlags, "--host-resolver-rules=MAP * ~NOTFOUND , EXCLUDE 127.0.0.1 , EXCLUDE localhost")
		}
		extraEnv = []string{
			"HTTP_PROXY=" + effectiveURL,
			"HTTPS_PROXY=" + effectiveURL,
			"ALL_PROXY=" + effectiveURL,
			"NO_PROXY=" + bypass,
			"http_proxy=" + effectiveURL,
			"https_proxy=" + effectiveURL,
			"all_proxy=" + effectiveURL,
			"no_proxy=" + bypass,
		}
		return cliFlags, extraEnv, allProxyEnvKeys
	default:
		// 继承系统代理：不强行注入代理参数，但若启用 WebRTC 防护可按需注入
		return nil, nil, nil
	}
}

func buildIsolatedDesktopBaseEnv(profileDir string) []string {
	env := []string{
		"HOME=" + profileDir,
		"USERPROFILE=" + profileDir,
	}
	switch runtime.GOOS {
	case "windows":
		env = append(env,
			"APPDATA="+filepath.Join(profileDir, "appdata"),
			"LOCALAPPDATA="+filepath.Join(profileDir, "localappdata"),
		)
	case "linux":
		env = append(env,
			"XDG_CONFIG_HOME="+filepath.Join(profileDir, ".config"),
			"XDG_DATA_HOME="+filepath.Join(profileDir, ".local", "share"),
		)
	}
	return env
}

// annotateInstanceForView 为前端快照计算实例只读可观测态（实时 PID、代理标签、指纹摘要、碰撞提醒、Qoder Local State 就绪态）。
func (r *Runtime) annotateInstanceForView(inst ManagedInstance) ManagedInstance {
	cp := inst
	cp.Proxy = inst.Proxy.publicCopy()
	if cp.Proxy.Mode == "" {
		cp.Proxy.Mode = ProxyModeAccount
	}
	if cp.FingerprintMode == "" {
		cp.FingerprintMode = FingerprintModeAutoIsolated
	}
	if cp.ExtensionsMode == "" {
		cp.ExtensionsMode = ExtensionsModeShared
	}
	livePID := r.resolveInstanceLivePID(inst)
	if livePID > 0 {
		cp.LastPID = livePID
		cp.Running = true
	} else {
		cp.Running = false
	}
	spec := r.resolveEffectiveProxyForInstance(inst)
	cp.EffectiveProxyLabel = spec.Label
	if spec.ProfileID != "" {
		r.mu.RLock()
		if prof, ok := r.findProxyProfileLocked(spec.ProfileID); ok && prof.LastProbe != nil && prof.LastProbe.Reachable {
			if cp.LastExitIP == "" {
				cp.LastExitIP = prof.LastProbe.ExitIP
				cp.LastExitCountry = prof.LastProbe.CountryCode
			}
		}
		r.mu.RUnlock()
	}
	if r.proxyBridges != nil {
		cp.ActiveBridgeAddr = r.proxyBridges.ActiveAddr(inst.ID)
	}
	if inst.Platform == PlatformQoder {
		cp.LocalStateReady = fileExistsRegular(filepath.Join(inst.ProfileDir, "Local State"))
	}

	r.mu.RLock()
	fp, fpLabel := r.resolveEffectiveFingerprintLocked(inst)
	cp.FingerprintLabel = fpLabel
	cp.FingerprintShort = fingerprintShortLabel(fp)
	warns := r.detectInstanceFingerprintCollisionsLocked(inst, fp)
	// 检测同平台运行中多实例是否共享了同一出口 IP 或都未配独立代理
	if cp.Running && cp.BindAccountID != "" {
		for _, other := range r.state.Instances {
			if other.ID == inst.ID || other.Platform != inst.Platform || other.BindAccountID == "" || other.BindAccountID == inst.BindAccountID {
				continue
			}
			if !other.Running {
				continue
			}
			otherSpec := r.resolveEffectiveProxyForInstance(other)
			if spec.Mode == otherSpec.Mode && spec.redactedEndpoint() == otherSpec.redactedEndpoint() {
				warns = append(warns, fmt.Sprintf("与运行中实例「%s」共享同一网络出口", other.Name))
				break
			}
		}
	}
	r.mu.RUnlock()
	if inst.Platform == PlatformQoder && !cp.LocalStateReady && strings.TrimSpace(inst.BindAccountID) != "" {
		warns = append(warns, "缺少独立 Local State，请先一键初始化")
	}
	cp.IsolationWarnings = warns
	return cp
}
