package instances

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"mote/backend/internal/feature/aihub/fingerprint"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

func PlatformProcessImageNames(platformID, targetVariant string) []string {
	switch platformID {
	case model.PlatformCodex:
		return []string{"Codex.exe", "ChatGPT.exe", "codex.exe"}
	case model.PlatformAntigravity:
		if strings.EqualFold(strings.TrimSpace(targetVariant), "ide") {
			return []string{"Antigravity IDE.exe", "Antigravity.exe"}
		}
		return []string{"Antigravity.exe", "Antigravity IDE.exe"}
	case model.PlatformWorkBuddy:
		return []string{"WorkBuddy.exe", "WorkBuddy-app.exe"}
	case model.PlatformCursor:
		return []string{"Cursor.exe"}
	case model.PlatformKiro:
		return []string{"Kiro.exe"}
	case model.PlatformTrae:
		return []string{"Trae CN.exe", "Trae.exe", "TRAE SOLO CN.exe", "TRAE SOLO.exe", "Trae Solo CN.exe", "Trae Solo.exe"}
	case model.PlatformQoder:
		return []string{"Qoder CN.exe", "QoderCN.exe", "Qoder.exe"}
	default:
		return nil
	}
}

func BuildIsolatedDesktopBaseEnv(profileDir string) []string {
	return providers.BuildIsolatedDesktopBaseEnv(profileDir)
}

func FileExistsRegular(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func CanonicalizePathForOverlap(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	cleaned := filepath.Clean(abs)
	if runtime.GOOS == "windows" {
		cleaned = strings.ToLower(cleaned)
	}
	return cleaned, nil
}

func PathsOverlap(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	sep := string(filepath.Separator)
	return strings.HasPrefix(a, b+sep) || strings.HasPrefix(b, a+sep)
}

// ValidateManagedDir 校验任意平台的多开目录不得与该平台的默认宿主配置或凭据目录重叠，防止串号与覆盖。
func (s *Service) ValidateManagedDir(platformID, profileDir string) error {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	if handled, err := s.ops.ValidatePlatformInstanceDir(plat, profileDir); handled {
		return err
	}
	cleanProfile, err := CanonicalizePathForOverlap(profileDir)
	if err != nil {
		return fmt.Errorf("解析多开实例目录失败: %w", err)
	}
	for _, root := range s.ops.ForbiddenHostRoots(plat) {
		if strings.TrimSpace(root) == "" {
			continue
		}
		cleanRoot, rErr := CanonicalizePathForOverlap(root)
		if rErr != nil || cleanRoot == "" {
			continue
		}
		if PathsOverlap(cleanProfile, cleanRoot) {
			return fmt.Errorf("多开目录 %s 与默认 %s 宿主数据目录 %s 重叠，已阻止启动以防串号污染", profileDir, plat, root)
		}
	}
	return nil
}

// CheckAccountConcurrency 阻止同一账号在多个活跃客户端/实例中并发双开，防止 OAuth refresh_token 轮换碰撞或触发风控。
func (s *Service) CheckAccountConcurrency(inst model.ManagedInstance) error {
	bindID := strings.TrimSpace(inst.BindAccountID)
	if bindID == "" {
		return nil
	}
	var isCodexAPIKey bool
	var others []model.ManagedInstance
	s.repo.Read(func(st *model.PersistedHubStateV4) {
		if inst.Platform == model.PlatformCodex {
			for _, a := range st.CodexAccounts {
				if a.ID == bindID && a.AuthMode == "apikey" {
					isCodexAPIKey = true
					break
				}
			}
		}
		others = append([]model.ManagedInstance(nil), st.Instances...)
	})
	if isCodexAPIKey {
		return nil
	}
	for _, other := range others {
		if other.ID == inst.ID || other.Platform != inst.Platform {
			continue
		}
		if strings.TrimSpace(other.BindAccountID) != bindID {
			continue
		}
		if other.LastPID > 0 && s.launcher().IsPIDRunning(other.LastPID) {
			return fmt.Errorf("该账号已在运行中的多开实例「%s」中使用，已阻止同号并发双开以防 Token 轮换碰撞或触发风控", other.Name)
		}
	}
	return s.ops.CheckHostAccountConcurrency(inst)
}

// ResolveLivePID 优先按进程映像名 + 命令行包含实例 ProfileDir 精准定位实时进程。
func (s *Service) ResolveLivePID(inst model.ManagedInstance) uint32 {
	if inst.LaunchMode != "cli" && strings.TrimSpace(inst.ProfileDir) != "" {
		images := PlatformProcessImageNames(inst.Platform, inst.TargetVariant)
		if pids := s.launcher().FindPIDsByImageAndCmdline(images, inst.ProfileDir); len(pids) > 0 {
			return pids[0]
		}
	}
	if inst.LastPID > 0 && s.launcher().IsPIDRunning(inst.LastPID) {
		return inst.LastPID
	}
	return 0
}

// FocusWindow 一键将指定运行中受管实例的桌面窗口置前聚焦。
func (s *Service) FocusWindow(instanceID string) (bool, error) {
	inst, ok := s.Find(strings.TrimSpace(instanceID))
	if !ok {
		return false, fmt.Errorf("未找到多开实例: %s", instanceID)
	}
	pid := s.ResolveLivePID(inst)
	if pid == 0 {
		return false, errors.New("该多开实例当前未在运行")
	}
	if !s.launcher().FocusWindowByPID(pid) {
		return false, errors.New("未找到该实例的可见桌面窗口（可能为终端模式或已最小化到托盘）")
	}
	return true, nil
}

// Preflight 执行启动前 6 步合规与稳定性预检（不修改磁盘、不拉起客户端）。
func (s *Service) Preflight(ctx context.Context, instanceID string, probeNetwork bool) (model.InstancePreflightReport, error) {
	inst, ok := s.Find(strings.TrimSpace(instanceID))
	if !ok {
		return model.InstancePreflightReport{}, fmt.Errorf("未找到多开实例: %s", instanceID)
	}
	return s.RunPreflight(ctx, inst, probeNetwork), nil
}

func (s *Service) RunPreflight(ctx context.Context, inst model.ManagedInstance, probeNetwork bool) model.InstancePreflightReport {
	report := model.InstancePreflightReport{
		InstanceID: inst.ID,
		CanStart:   true,
		Checks:     make([]model.InstancePreflightCheck, 0, 6),
		CheckedAt:  time.Now().UnixMilli(),
	}
	addCheck := func(c model.InstancePreflightCheck) {
		report.Checks = append(report.Checks, c)
		if c.Status == "block" {
			report.CanStart = false
			if report.BlockingError == "" {
				report.BlockingError = c.Message
			}
		}
	}

	if err := s.ValidateManagedDir(inst.Platform, inst.ProfileDir); err != nil {
		addCheck(model.InstancePreflightCheck{Key: "directory", Label: "目录隔离", Status: "block", Message: err.Error()})
	} else {
		addCheck(model.InstancePreflightCheck{Key: "directory", Label: "目录隔离", Status: "pass", Message: "独立受管目录，与宿主数据零重叠"})
	}

	if err := s.ops.ValidateBoundAccountHealth(inst); err != nil {
		addCheck(model.InstancePreflightCheck{Key: "account", Label: "账号健康", Status: "block", Message: err.Error()})
	} else if strings.TrimSpace(inst.BindAccountID) == "" {
		addCheck(model.InstancePreflightCheck{Key: "account", Label: "账号健康", Status: "warn", Message: "未绑定账号（将在实例内手动登录）"})
	} else {
		addCheck(model.InstancePreflightCheck{Key: "account", Label: "账号健康", Status: "pass", Message: "绑定账号状态正常，允许启动"})
	}

	if err := s.CheckAccountConcurrency(inst); err != nil {
		addCheck(model.InstancePreflightCheck{Key: "concurrency", Label: "并发防撞", Status: "block", Message: err.Error()})
	} else if warn := s.checkHostClientAccountWarning(inst); warn != "" {
		addCheck(model.InstancePreflightCheck{Key: "concurrency", Label: "并发防撞", Status: "warn", Message: warn})
	} else {
		addCheck(model.InstancePreflightCheck{Key: "concurrency", Label: "并发防撞", Status: "pass", Message: "未检测到同账号并发双开冲突"})
	}

	var fpLabel string
	var fpWarns []string
	var customPaths map[string]string
	s.repo.Read(func(st *model.PersistedHubStateV4) {
		var fp *model.DeviceFingerprintProfile
		fp, fpLabel = s.fp.ResolveEffectiveLocked(st, inst)
		fpWarns = s.detectFingerprintCollisionsLocked(st, inst, fp)
		customPaths = make(map[string]string, len(st.Settings.CustomClientPaths))
		for k, v := range st.Settings.CustomClientPaths {
			customPaths[k] = v
		}
	})
	if fingerprint.NormalizeMode(inst.FingerprintMode) == model.FingerprintModeSystemDefault {
		addCheck(model.InstancePreflightCheck{Key: "fingerprint", Label: "设备指纹", Status: "warn", Message: "当前使用客户端默认初始化，未锁定粘性指纹"})
	} else if len(fpWarns) > 0 {
		addCheck(model.InstancePreflightCheck{Key: "fingerprint", Label: "设备指纹", Status: "warn", Message: strings.Join(fpWarns, "；")})
	} else {
		addCheck(model.InstancePreflightCheck{Key: "fingerprint", Label: "设备指纹", Status: "pass", Message: "已绑定固定独立指纹：" + fpLabel})
	}

	spec := s.proxy.ResolveEffectiveForInstance(inst)
	report.EffectiveProxyLabel = spec.Label
	if spec.Mode == model.ProxyModeProfile && spec.Host == "" {
		st := "warn"
		if spec.FailClosed {
			st = "block"
		}
		addCheck(model.InstancePreflightCheck{Key: "proxy", Label: "代理出口", Status: st, Message: "引用的代理池节点不存在或已被删除"})
	} else if probeNetwork && (spec.Mode == model.ProxyModeCustom || spec.FailClosed) {
		probe := s.proxy.ProbeResolved(ctx, spec)
		report.ProxyProbe = &probe
		if !probe.Reachable {
			st := "warn"
			if spec.FailClosed {
				st = "block"
			}
			suffix := ""
			if spec.FailClosed {
				suffix = "，已触发 Fail-Closed 阻断以防泄露真实 IP"
			}
			addCheck(model.InstancePreflightCheck{
				Key: "proxy", Label: "代理出口", Status: st,
				Message: fmt.Sprintf("代理不可达（%s）%s", spec.Label, suffix),
				Detail:  probe.Error,
			})
		} else if spec.ExpectedCountry != "" && !probe.CountryMatched {
			st := "warn"
			if spec.FailClosed {
				st = "block"
			}
			addCheck(model.InstancePreflightCheck{
				Key: "proxy", Label: "代理出口", Status: st,
				Message: fmt.Sprintf("实测出口国家 %s 与期望 %s 不符（%s）", model.NonEmptyOr(probe.CountryCode, "未知"), spec.ExpectedCountry, probe.ExitIP),
			})
		} else {
			addCheck(model.InstancePreflightCheck{
				Key: "proxy", Label: "代理出口", Status: "pass",
				Message: fmt.Sprintf("%s · %s (%s) · %dms", spec.Label, model.NonEmptyOr(probe.CountryCode, "OK"), probe.ExitIP, probe.LatencyMs),
			})
		}
	} else if spec.Mode == model.ProxyModeCustom {
		addCheck(model.InstancePreflightCheck{Key: "proxy", Label: "代理出口", Status: "pass", Message: fmt.Sprintf("已绑定代理 %s (%s)", spec.Label, spec.RedactedEndpoint())})
	} else if spec.Mode == model.ProxyModeDirect {
		addCheck(model.InstancePreflightCheck{Key: "proxy", Label: "代理出口", Status: "warn", Message: "强制直连模式（共享本机公网出口 IP）"})
	} else {
		addCheck(model.InstancePreflightCheck{Key: "proxy", Label: "代理出口", Status: "warn", Message: "继承系统代理（多实例可能共享同一出口 IP）"})
	}

	if err := s.ops.ValidatePlatformPreconditions(inst, customPaths); err != nil {
		addCheck(model.InstancePreflightCheck{Key: "platform", Label: "客户端环境", Status: "block", Message: err.Error()})
	} else {
		addCheck(model.InstancePreflightCheck{Key: "platform", Label: "客户端环境", Status: "pass", Message: "目标客户端可执行环境已就绪"})
	}
	return report
}

func (s *Service) checkHostClientAccountWarning(inst model.ManagedInstance) string {
	bindID := strings.TrimSpace(inst.BindAccountID)
	if bindID == "" || inst.Platform == model.PlatformCodex {
		return ""
	}
	var activeHostID string
	s.repo.Read(func(st *model.PersistedHubStateV4) {
		activeHostID = st.ActiveAccountIDs[inst.Platform]
	})
	if activeHostID != bindID {
		return ""
	}
	images := PlatformProcessImageNames(inst.Platform, inst.TargetVariant)
	if !s.launcher().IsAnyImageRunning(images) {
		return ""
	}
	if len(s.launcher().FindPIDsByImageAndCmdline(images, inst.ProfileDir)) > 0 {
		return ""
	}
	return "本机主客户端当前活跃账号与该实例相同，同时在线可能造成会话互踢，建议在主端切换其他账号"
}

func (s *Service) detectFingerprintCollisionsLocked(st *model.PersistedHubStateV4, inst model.ManagedInstance, fp *model.DeviceFingerprintProfile) []string {
	if fp == nil {
		return nil
	}
	var warns []string
	for _, other := range st.Instances {
		if other.ID == inst.ID || other.Platform != inst.Platform {
			continue
		}
		if inst.BindAccountID != "" && other.BindAccountID != "" && inst.BindAccountID == other.BindAccountID {
			continue
		}
		otherFP, _ := s.fp.ResolveEffectiveLocked(st, other)
		if otherFP != nil && (strings.EqualFold(otherFP.MachineID, fp.MachineID) || strings.EqualFold(otherFP.DevDeviceID, fp.DevDeviceID)) {
			warns = append(warns, fmt.Sprintf("与实例「%s」共享同一设备指纹", other.Name))
			break
		}
	}
	return warns
}

// AnnotateForView 为前端快照计算实例只读可观测态。
func (s *Service) AnnotateForView(inst model.ManagedInstance) model.ManagedInstance {
	cp := inst
	cp.Proxy = inst.Proxy.PublicCopy()
	if cp.Proxy.Mode == "" {
		cp.Proxy.Mode = model.ProxyModeAccount
	}
	if cp.FingerprintMode == "" {
		cp.FingerprintMode = model.FingerprintModeAutoIsolated
	}
	if cp.ExtensionsMode == "" {
		cp.ExtensionsMode = model.ExtensionsModeShared
	}
	livePID := s.ResolveLivePID(inst)
	if livePID > 0 {
		cp.LastPID = livePID
		cp.Running = true
	} else {
		cp.Running = false
	}
	spec := s.proxy.ResolveEffectiveForInstance(inst)
	cp.EffectiveProxyLabel = spec.Label
	if spec.ProfileID != "" {
		s.repo.Read(func(st *model.PersistedHubStateV4) {
			if prof, ok := s.proxy.FindProfileLocked(st, spec.ProfileID); ok && prof.LastProbe != nil && prof.LastProbe.Reachable {
				if cp.LastExitIP == "" {
					cp.LastExitIP = prof.LastProbe.ExitIP
					cp.LastExitCountry = prof.LastProbe.CountryCode
				}
			}
		})
	}
	cp.ActiveBridgeAddr = s.proxy.ActiveBridgeAddr(inst.ID)
	if inst.Platform == model.PlatformQoder {
		cp.LocalStateReady = FileExistsRegular(filepath.Join(inst.ProfileDir, "Local State"))
	}

	var warns []string
	var otherRunning []model.ManagedInstance
	s.repo.Read(func(st *model.PersistedHubStateV4) {
		fp, fpLabel := s.fp.ResolveEffectiveLocked(st, inst)
		cp.FingerprintLabel = fpLabel
		cp.FingerprintShort = fingerprint.ShortLabel(fp)
		warns = s.detectFingerprintCollisionsLocked(st, inst, fp)
		if cp.Running && cp.BindAccountID != "" {
			for _, other := range st.Instances {
				if other.ID == inst.ID || other.Platform != inst.Platform || other.BindAccountID == "" || other.BindAccountID == inst.BindAccountID {
					continue
				}
				if other.Running {
					otherRunning = append(otherRunning, other)
				}
			}
		}
	})
	for _, other := range otherRunning {
		otherSpec := s.proxy.ResolveEffectiveForInstance(other)
		if spec.Mode == otherSpec.Mode && spec.RedactedEndpoint() == otherSpec.RedactedEndpoint() {
			warns = append(warns, fmt.Sprintf("与运行中实例「%s」共享同一网络出口", other.Name))
			break
		}
	}
	if inst.Platform == model.PlatformQoder && !cp.LocalStateReady && strings.TrimSpace(inst.BindAccountID) != "" {
		warns = append(warns, "缺少独立 Local State，请先一键初始化")
	}
	cp.IsolationWarnings = warns
	return cp
}
