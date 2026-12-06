package aihub

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"mote/backend/internal/core/process"
	"mote/backend/internal/feature/aihub/hostenv"
	"mote/backend/internal/feature/aihub/instances"
	"mote/backend/internal/feature/aihub/model"
)

var _ instances.PlatformOps = (*Runtime)(nil)

func (r *Runtime) ListInstances(platformID string) []ManagedInstance {
	return r.instSvc.List(platformID)
}

func (r *Runtime) UpsertInstance(ctx context.Context, in ManagedInstanceInput) (HubSnapshot, ManagedInstance, error) {
	return r.instSvc.Upsert(ctx, in)
}

func (r *Runtime) DeleteInstance(ctx context.Context, instanceID string) (HubSnapshot, error) {
	return r.instSvc.Delete(ctx, instanceID)
}

func (r *Runtime) StartInstance(ctx context.Context, instanceID string) (HubSnapshot, ManagedInstance, error) {
	return r.instSvc.Start(ctx, instanceID)
}

func (r *Runtime) BootstrapQoderInstance(ctx context.Context, instanceID string) (HubSnapshot, ManagedInstance, error) {
	return r.instSvc.BootstrapQoder(ctx, instanceID)
}

func (r *Runtime) StopInstance(ctx context.Context, instanceID string, force bool) (HubSnapshot, error) {
	return r.instSvc.Stop(ctx, instanceID, force)
}

func (r *Runtime) StopAllInstances(ctx context.Context, platformID string, force bool) (HubSnapshot, int, error) {
	return r.instSvc.StopAll(ctx, platformID, force)
}

func (r *Runtime) FocusInstanceWindow(instanceID string) (bool, error) {
	return r.instSvc.FocusWindow(instanceID)
}

func (r *Runtime) PreflightInstance(ctx context.Context, instanceID string, probeNetwork bool) (InstancePreflightReport, error) {
	return r.instSvc.Preflight(ctx, instanceID, probeNetwork)
}

func (r *Runtime) CloneInstance(ctx context.Context, instanceID, newName string) (HubSnapshot, ManagedInstance, error) {
	return r.instSvc.Clone(ctx, instanceID, newName)
}

func (r *Runtime) ResetInstanceProfile(ctx context.Context, instanceID string, preserveEditorPrefs bool) (HubSnapshot, error) {
	return r.instSvc.ResetProfile(ctx, instanceID, preserveEditorPrefs)
}

func (r *Runtime) annotateInstanceForView(inst ManagedInstance) ManagedInstance {
	return r.instSvc.AnnotateForView(inst)
}

func (r *Runtime) validateManagedInstanceDir(platformID, profileDir string) error {
	return r.instSvc.ValidateManagedDir(platformID, profileDir)
}

func (r *Runtime) Launcher() hostenv.ClientLauncher {
	return r.launcher()
}

func (r *Runtime) BroadcastSnapshot(snap model.HubSnapshot) {
	r.broadcastSnapshotWith(snap)
}

func (r *Runtime) ReconcileWriteback(ctx context.Context, inst ManagedInstance) bool {
	return r.providers.ReconcileInstanceWriteback(ctx, inst)
}

func (r *Runtime) ValidatePlatformInstanceDir(platformID, profileDir string) (bool, error) {
	if platformID == PlatformAntigravity {
		return true, r.validateAntigravityInstanceDir(profileDir)
	}
	return false, nil
}

func (r *Runtime) ForbiddenHostRoots(plat string) []string {
	switch plat {
	case PlatformCodex:
		return []string{r.codexHomeDir()}
	case PlatformCursor:
		return []string{r.cursorDataRoot()}
	case PlatformTrae:
		var roots []string
		for _, v := range allTraeVariants {
			storagePath := r.traeStoragePathForVariant(v)
			roots = append(roots, filepath.Dir(filepath.Dir(filepath.Dir(storagePath))))
		}
		return roots
	case PlatformKiro:
		return []string{r.kiroDataRoot(), filepath.Join(r.homeDir, ".aws"), r.kiroSSOCacheDir()}
	case PlatformWorkBuddy:
		return []string{filepath.Dir(r.workBuddyAuthFilePath()), filepath.Join(r.appDataDir, "WorkBuddy")}
	case PlatformQoder:
		return []string{
			r.qoderDesktopDir(QoderChannelCN),
			r.qoderDesktopDir(QoderChannelGlobal),
			r.qoderIDEDataRoot(),
			r.qoderCLIDir(QoderChannelCN),
			r.qoderCLIDir(QoderChannelGlobal),
		}
	default:
		return nil
	}
}

func (r *Runtime) ValidateBoundAccountHealth(inst model.ManagedInstance) error {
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
		return r.providers.Antigravity.ValidateInstanceAccount(acc)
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

func (r *Runtime) CheckHostAccountConcurrency(inst model.ManagedInstance) error {
	if inst.Platform != PlatformCodex {
		return nil
	}
	if acc, ok := r.findCodexAccount(strings.TrimSpace(inst.BindAccountID)); ok && acc.AuthMode != "apikey" {
		if r.providers.Codex.IsAccountUsedByHostClient(acc) {
			return errors.New("检测到本机 Codex 主客户端正在运行并使用同一 OAuth 账号，已阻止双开以防 refresh_token_reused 导致会话被吊销；请先关闭主客户端或切换其他账号")
		}
	}
	return nil
}

func (r *Runtime) ValidatePlatformPreconditions(inst model.ManagedInstance, customPaths map[string]string) error {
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

func (r *Runtime) PrepareLaunchPlan(
	ctx context.Context,
	launchInst model.ManagedInstance,
	fp *model.DeviceFingerprintProfile,
	customPaths map[string]string,
	proxyFlags, proxyEnv, proxyRemoveEnv, extraArgs []string,
	buildIDEArgs func() []string,
) (instances.LaunchPlan, error) {
	switch launchInst.Platform {
	case PlatformCodex:
		if err := r.providers.Codex.PrepareInstanceDir(launchInst); err != nil {
			return instances.LaunchPlan{}, err
		}
		if launchInst.LaunchMode == "cli" {
			return instances.LaunchPlan{
				IsTerminal:    true,
				TerminalCmd:   "codex",
				ExtraEnv:      append([]string{"CODEX_HOME=" + launchInst.ProfileDir}, proxyEnv...),
				RemoveEnvKeys: proxyRemoveEnv,
				WorkDir:       launchInst.WorkDir,
			}, nil
		}
		codexInst := r.resolveCodexInstall(customPaths)
		if codexInst.InstallKind == "msix" || process.IsWindowsAppsPath(codexInst.ExePath) {
			return instances.LaunchPlan{}, errors.New("Windows Store MSIX 版 Codex 受系统包沙盒限制不支持直接裸启桌面端多开；请改用 CLI 隔离模式，或在设置中指定独立安装的 Codex.exe 路径")
		}
		if codexInst.ExePath == "" {
			return instances.LaunchPlan{}, errors.New("未定位到 Codex 可执行文件，请先确认已安装 Codex 或在设置中指定路径")
		}
		appUserDataDir := filepath.Join(launchInst.ProfileDir, "codex-app-data")
		_ = os.MkdirAll(appUserDataDir, 0o700)
		env := append(instances.BuildIsolatedDesktopBaseEnv(launchInst.ProfileDir),
			"CODEX_HOME="+launchInst.ProfileDir,
			"CODEX_ELECTRON_USER_DATA_PATH="+appUserDataDir,
		)
		return instances.LaunchPlan{
			Executable:    codexInst.ExePath,
			Args:          append(append([]string{}, proxyFlags...), extraArgs...),
			ExtraEnv:      append(env, proxyEnv...),
			RemoveEnvKeys: proxyRemoveEnv,
			WorkDir:       launchInst.WorkDir,
		}, nil

	case PlatformAntigravity:
		if err := r.providers.Antigravity.PrepareInstanceDir(ctx, launchInst); err != nil {
			return instances.LaunchPlan{}, err
		}
		agEnv := append(agDesktopIsolatedEnv(launchInst.ProfileDir), instances.BuildIsolatedDesktopBaseEnv(launchInst.ProfileDir)...)
		agEnv = append(agEnv, proxyEnv...)
		agRemove := append([]string{
			"ANTIGRAVITY_GEMINI_DIR", "ANTIGRAVITY_APP_DATA_DIR", "JETSKI_OAUTH_TOKEN", "GOOGLE_APPLICATION_CREDENTIALS",
		}, proxyRemoveEnv...)
		if launchInst.LaunchMode == "cli" {
			cliCmd := "agy"
			if bin := r.detectAgyCLIBinary(); bin != "" {
				cliCmd = "& " + "'" + strings.ReplaceAll(bin, "'", "''") + "'"
			}
			return instances.LaunchPlan{
				IsTerminal:    true,
				TerminalCmd:   cliCmd,
				ExtraEnv:      agEnv,
				RemoveEnvKeys: agRemove,
				WorkDir:       launchInst.WorkDir,
			}, nil
		}
		exeKey := PlatformAntigravity
		if strings.EqualFold(strings.TrimSpace(launchInst.TargetVariant), "ide") {
			exeKey = "antigravity_ide"
		}
		exe := r.resolveClientExecutable(exeKey, customPaths)
		if exe == "" && exeKey == "antigravity_ide" {
			exe = r.resolveClientExecutable(PlatformAntigravity, customPaths)
		}
		if exe == "" {
			return instances.LaunchPlan{}, errors.New("未定位到 Antigravity 可执行文件，请在设置中指定路径")
		}
		if err := r.verifyAntigravityDesktopIsolationSupport(exe); err != nil {
			return instances.LaunchPlan{}, err
		}
		return instances.LaunchPlan{
			Executable:    exe,
			Args:          buildIDEArgs(),
			ExtraEnv:      agEnv,
			RemoveEnvKeys: agRemove,
			WorkDir:       launchInst.WorkDir,
		}, nil

	case PlatformWorkBuddy:
		wbEnv, err := r.providers.WorkBuddy.PrepareInstanceDir(ctx, launchInst)
		if err != nil {
			return instances.LaunchPlan{}, err
		}
		exe := r.resolveClientExecutable(PlatformWorkBuddy, customPaths)
		if exe == "" {
			return instances.LaunchPlan{}, errors.New("未定位到 WorkBuddy 可执行文件，请在设置中指定路径")
		}
		return instances.LaunchPlan{
			Executable:    exe,
			Args:          buildIDEArgs(),
			ExtraEnv:      append(wbEnv, proxyEnv...),
			RemoveEnvKeys: proxyRemoveEnv,
			WorkDir:       launchInst.WorkDir,
		}, nil

	case PlatformCursor:
		if err := r.providers.Cursor.PrepareInstanceDir(launchInst); err != nil {
			return instances.LaunchPlan{}, err
		}
		exe := r.resolveClientExecutable(PlatformCursor, customPaths)
		if exe == "" {
			return instances.LaunchPlan{}, errors.New("未定位到 Cursor 可执行文件，请在设置中指定路径")
		}
		return instances.LaunchPlan{
			Executable:    exe,
			Args:          buildIDEArgs(),
			ExtraEnv:      append(instances.BuildIsolatedDesktopBaseEnv(launchInst.ProfileDir), proxyEnv...),
			RemoveEnvKeys: proxyRemoveEnv,
			WorkDir:       launchInst.WorkDir,
		}, nil

	case PlatformTrae:
		exeKey, err := r.providers.Trae.PrepareInstanceDir(ctx, launchInst)
		if err != nil {
			return instances.LaunchPlan{}, err
		}
		exe := r.resolveClientExecutable(exeKey, customPaths)
		if exe == "" {
			exe = r.resolveClientExecutable(PlatformTrae, customPaths)
		}
		if exe == "" {
			return instances.LaunchPlan{}, errors.New("未定位到 Trae 可执行文件，请在设置中指定路径")
		}
		return instances.LaunchPlan{
			Executable:    exe,
			Args:          buildIDEArgs(),
			ExtraEnv:      append(instances.BuildIsolatedDesktopBaseEnv(launchInst.ProfileDir), proxyEnv...),
			RemoveEnvKeys: proxyRemoveEnv,
			WorkDir:       launchInst.WorkDir,
		}, nil

	case PlatformKiro:
		kiroEnv, err := r.providers.Kiro.PrepareInstanceDir(launchInst)
		if err != nil {
			return instances.LaunchPlan{}, err
		}
		exe := r.resolveClientExecutable(PlatformKiro, customPaths)
		if exe == "" {
			return instances.LaunchPlan{}, errors.New("未定位到 Kiro 可执行文件，请在设置中指定路径")
		}
		return instances.LaunchPlan{
			Executable:    exe,
			Args:          buildIDEArgs(),
			ExtraEnv:      append(kiroEnv, proxyEnv...),
			RemoveEnvKeys: proxyRemoveEnv,
			WorkDir:       launchInst.WorkDir,
		}, nil

	case PlatformQoder:
		exeKey, qoderEnv, err := r.providers.Qoder.PrepareInstanceDir(launchInst, fp)
		if err != nil {
			return instances.LaunchPlan{}, err
		}
		exe := r.resolveClientExecutable(exeKey, customPaths)
		if exe == "" {
			exe = r.resolveClientExecutable(PlatformQoder, customPaths)
		}
		if exe == "" {
			return instances.LaunchPlan{}, errors.New("未定位到 Qoder 可执行文件，请在设置中指定路径")
		}
		return instances.LaunchPlan{
			Executable:    exe,
			Args:          buildIDEArgs(),
			ExtraEnv:      append(qoderEnv, proxyEnv...),
			RemoveEnvKeys: proxyRemoveEnv,
			WorkDir:       launchInst.WorkDir,
		}, nil

	default:
		return instances.LaunchPlan{}, fmt.Errorf("不支持的多开平台: %s", launchInst.Platform)
	}
}
