package instances

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mote/backend/internal/feature/aihub/fingerprint"
	"mote/backend/internal/feature/aihub/hostenv"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/proxy"
	"mote/backend/internal/feature/aihub/store"
)

// LaunchPlan 描述各平台驱动准备完实例目录后交由 instances.Service 统一启动的进程参数。
type LaunchPlan struct {
	IsTerminal    bool
	TerminalCmd   string
	Executable    string
	Args          []string
	ExtraEnv      []string
	RemoveEnvKeys []string
	WorkDir       string
}

// PlatformOps 为 aihub/instances 隔离具体 7 平台凭据注入、回采与可执行文件探测的倒置端口。
type PlatformOps interface {
	Launcher() hostenv.ClientLauncher
	Snapshot() model.HubSnapshot
	BroadcastSnapshot(snap model.HubSnapshot)
	ForbiddenHostRoots(platformID string) []string
	ValidatePlatformInstanceDir(platformID, profileDir string) (handled bool, err error)
	ValidateBoundAccountHealth(inst model.ManagedInstance) error
	CheckHostAccountConcurrency(inst model.ManagedInstance) error
	ValidatePlatformPreconditions(inst model.ManagedInstance, customPaths map[string]string) error
	ReconcileWriteback(ctx context.Context, inst model.ManagedInstance) bool
	PrepareLaunchPlan(
		ctx context.Context,
		inst model.ManagedInstance,
		fp *model.DeviceFingerprintProfile,
		customPaths map[string]string,
		proxyFlags []string,
		proxyEnv []string,
		proxyRemoveEnv []string,
		extraArgs []string,
		buildIDEArgs func() []string,
	) (LaunchPlan, error)
}

// Service 编排全平台受管多开实例的生命周期、合规预检、隔离写盘与代理/指纹绑定。
type Service struct {
	repo  *store.Repository
	env   *hostenv.Env
	proxy *proxy.Service
	fp    *fingerprint.Service
	ops   PlatformOps
}

func NewService(repo *store.Repository, env *hostenv.Env, proxySvc *proxy.Service, fpSvc *fingerprint.Service, ops PlatformOps) *Service {
	return &Service{
		repo:  repo,
		env:   env,
		proxy: proxySvc,
		fp:    fpSvc,
		ops:   ops,
	}
}

func (s *Service) launcher() hostenv.ClientLauncher {
	if s.ops != nil {
		if l := s.ops.Launcher(); l != nil {
			return l
		}
	}
	if s.env != nil && s.env.Launcher != nil {
		return s.env.Launcher
	}
	return hostenv.NoopClientLauncher{}
}

func (s *Service) ManagedRoot() string {
	base := ""
	home := ""
	if s.env != nil {
		base = strings.TrimSpace(s.env.Paths.DataDir)
		home = s.env.HomeDir
	}
	if base == "" {
		base = filepath.Join(home, ".mote")
	}
	return filepath.Join(base, "aihub_instances")
}

func NormalizeExtensionsMode(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), model.ExtensionsModeIsolated) {
		return model.ExtensionsModeIsolated
	}
	return model.ExtensionsModeShared
}

func IsPathInsideDir(targetPath, rootDir string) bool {
	absTarget, err1 := filepath.Abs(targetPath)
	absRoot, err2 := filepath.Abs(rootDir)
	if err1 != nil || err2 != nil {
		return false
	}
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (s *Service) Find(id string) (model.ManagedInstance, bool) {
	var found model.ManagedInstance
	var ok bool
	s.repo.Read(func(st *model.PersistedHubStateV4) {
		for _, inst := range st.Instances {
			if inst.ID == id {
				found = inst
				ok = true
				return
			}
		}
	})
	return found, ok
}

// List 返回全部或指定平台的受管多开实例（附实时 PID、代理与指纹可观测状态）。
func (s *Service) List(platformID string) []model.ManagedInstance {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	var raw []model.ManagedInstance
	s.repo.Read(func(st *model.PersistedHubStateV4) {
		raw = make([]model.ManagedInstance, 0, len(st.Instances))
		for _, inst := range st.Instances {
			if plat == "" || plat == "all" || inst.Platform == plat {
				raw = append(raw, inst)
			}
		}
	})
	out := make([]model.ManagedInstance, 0, len(raw))
	for _, inst := range raw {
		out = append(out, s.AnnotateForView(inst))
	}
	return out
}

// Upsert 新建或编辑一个受管多开实例（目录严格限定在受管根目录下，自动锁定粘性设备指纹并加密自定义代理凭据）。
func (s *Service) Upsert(ctx context.Context, in model.ManagedInstanceInput) (model.HubSnapshot, model.ManagedInstance, error) {
	plat := strings.ToLower(strings.TrimSpace(in.Platform))
	if !store.IsValidPlatform(plat) {
		return s.ops.Snapshot(), model.ManagedInstance{}, fmt.Errorf("不支持的多开平台: %s", in.Platform)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return s.ops.Snapshot(), model.ManagedInstance{}, errors.New("实例名称不能为空")
	}
	launchMode := strings.ToLower(strings.TrimSpace(in.LaunchMode))
	if launchMode != "cli" {
		launchMode = "app"
	}
	fpMode := fingerprint.NormalizeMode(in.FingerprintMode)
	extMode := NormalizeExtensionsMode(in.ExtensionsMode)
	targetVariant := strings.ToLower(strings.TrimSpace(in.TargetVariant))

	now := time.Now().UnixMilli()
	var saved model.ManagedInstance

	err := s.repo.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		if strings.TrimSpace(in.ID) != "" {
			idx := -1
			for i := range st.Instances {
				if st.Instances[i].ID == in.ID {
					idx = i
					break
				}
			}
			if idx < 0 {
				return false, fmt.Errorf("未找到多开实例: %s", in.ID)
			}
			cur := &st.Instances[idx]
			cur.Name = name
			cur.BindAccountID = strings.TrimSpace(in.BindAccountID)
			cur.LaunchMode = launchMode
			cur.TargetVariant = targetVariant
			cur.ExtensionsMode = extMode
			if in.SyncEditorPrefs != nil {
				cur.SyncEditorPrefs = *in.SyncEditorPrefs
			}
			cur.WorkDir = strings.TrimSpace(in.WorkDir)
			cur.ExtraArgs = strings.TrimSpace(in.ExtraArgs)
			if strings.TrimSpace(in.FingerprintMode) != "" {
				cur.FingerprintMode = fpMode
			}
			if cur.FingerprintMode == "" {
				cur.FingerprintMode = model.FingerprintModeAutoIsolated
			}
			if cur.FingerprintMode == model.FingerprintModeBoundProfile {
				cur.FingerprintID = strings.TrimSpace(in.FingerprintID)
			} else {
				cur.FingerprintID = ""
			}
			if cur.FingerprintMode == model.FingerprintModeAutoIsolated && cur.InlineFingerprint == nil {
				fp := fingerprint.NewGeneratedProfile(name+" 独立指纹", plat)
				cur.InlineFingerprint = &fp
			}
			if in.DisableTelemetry != nil {
				cur.DisableTelemetry = *in.DisableTelemetry
			}
			if in.Proxy != nil {
				prevProxy := cur.Proxy
				cleanedProxy, pErr := s.proxy.SanitizeAndSealBinding(*in.Proxy, &prevProxy, true)
				if pErr != nil {
					return false, pErr
				}
				cur.Proxy = cleanedProxy
			}
			saved = *cur
			return true, nil
		}

		id := fmt.Sprintf("inst_%s_%s", plat[:2], model.RandomHex(5))
		profileDir := filepath.Join(s.ManagedRoot(), plat, id)
		if err := os.MkdirAll(profileDir, 0o700); err != nil {
			return false, fmt.Errorf("创建实例目录失败: %w", err)
		}
		proxyCfg := model.ProxyBindingConfig{Mode: model.ProxyModeAccount}
		if in.Proxy != nil {
			var pErr error
			proxyCfg, pErr = s.proxy.SanitizeAndSealBinding(*in.Proxy, nil, true)
			if pErr != nil {
				return false, pErr
			}
		}
		disableTel := true
		if in.DisableTelemetry != nil {
			disableTel = *in.DisableTelemetry
		}
		syncPrefs := false
		if in.SyncEditorPrefs != nil {
			syncPrefs = *in.SyncEditorPrefs
		}
		var inlineFP *model.DeviceFingerprintProfile
		if fpMode == model.FingerprintModeAutoIsolated {
			fp := fingerprint.NewGeneratedProfile(name+" 独立指纹", plat)
			inlineFP = &fp
		}
		saved = model.ManagedInstance{
			ID:                id,
			Platform:          plat,
			Name:              name,
			ProfileDir:        profileDir,
			BindAccountID:     strings.TrimSpace(in.BindAccountID),
			LaunchMode:        launchMode,
			TargetVariant:     targetVariant,
			ExtensionsMode:    extMode,
			SyncEditorPrefs:   syncPrefs,
			WorkDir:           strings.TrimSpace(in.WorkDir),
			ExtraArgs:         strings.TrimSpace(in.ExtraArgs),
			FingerprintMode:   fpMode,
			FingerprintID:     strings.TrimSpace(in.FingerprintID),
			InlineFingerprint: inlineFP,
			DisableTelemetry:  disableTel,
			Proxy:             proxyCfg,
			CreatedAt:         now,
		}
		st.Instances = append(st.Instances, saved)
		return true, nil
	})
	if err != nil {
		return s.ops.Snapshot(), model.ManagedInstance{}, err
	}
	snap := s.ops.Snapshot()
	s.ops.BroadcastSnapshot(snap)
	return snap, s.AnnotateForView(saved), nil
}

// Delete 停止并删除受管多开实例；仅允许清理位于 ManagedRoot 内的目录以防误删外部目录。
func (s *Service) Delete(ctx context.Context, instanceID string) (model.HubSnapshot, error) {
	id := strings.TrimSpace(instanceID)
	if id == "" {
		return s.ops.Snapshot(), errors.New("实例 ID 不能为空")
	}
	var target *model.ManagedInstance
	err := s.repo.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		for i := range st.Instances {
			if st.Instances[i].ID == id {
				cp := st.Instances[i]
				target = &cp
				st.Instances = append(st.Instances[:i], st.Instances[i+1:]...)
				return true, nil
			}
		}
		return false, fmt.Errorf("未找到多开实例: %s", id)
	})
	if err != nil {
		return s.ops.Snapshot(), err
	}

	if pid := s.ResolveLivePID(*target); pid > 0 {
		_ = s.launcher().StopPIDs(ctx, []uint32{pid}, true, 5*time.Second)
	}
	s.proxy.StopBridge(target.ID)
	s.ops.ReconcileWriteback(ctx, *target)
	if target.ProfileDir != "" && IsPathInsideDir(target.ProfileDir, s.ManagedRoot()) {
		_ = os.RemoveAll(target.ProfileDir)
	}
	snap := s.ops.Snapshot()
	s.ops.BroadcastSnapshot(snap)
	return snap, nil
}

// Clone 复制实例基础配置并自动分配全新目录与全新独立粘性指纹（严禁克隆旧缓存或共享指纹）。
func (s *Service) Clone(ctx context.Context, instanceID, newName string) (model.HubSnapshot, model.ManagedInstance, error) {
	src, ok := s.Find(strings.TrimSpace(instanceID))
	if !ok {
		return s.ops.Snapshot(), model.ManagedInstance{}, fmt.Errorf("未找到多开实例: %s", instanceID)
	}
	name := strings.TrimSpace(newName)
	if name == "" {
		name = src.Name + " 副本"
	}
	id := fmt.Sprintf("inst_%s_%s", src.Platform[:2], model.RandomHex(5))
	profileDir := filepath.Join(s.ManagedRoot(), src.Platform, id)
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		return s.ops.Snapshot(), model.ManagedInstance{}, fmt.Errorf("创建克隆实例目录失败: %w", err)
	}
	fp := fingerprint.NewGeneratedProfile(name+" 独立指纹", src.Platform)
	cloned := model.ManagedInstance{
		ID:                id,
		Platform:          src.Platform,
		Name:              name,
		ProfileDir:        profileDir,
		BindAccountID:     "",
		LaunchMode:        src.LaunchMode,
		TargetVariant:     src.TargetVariant,
		ExtensionsMode:    src.ExtensionsMode,
		SyncEditorPrefs:   src.SyncEditorPrefs,
		WorkDir:           src.WorkDir,
		ExtraArgs:         src.ExtraArgs,
		FingerprintMode:   model.FingerprintModeAutoIsolated,
		InlineFingerprint: &fp,
		DisableTelemetry:  src.DisableTelemetry,
		Proxy:             src.Proxy,
		CreatedAt:         time.Now().UnixMilli(),
	}
	err := s.repo.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		st.Instances = append(st.Instances, cloned)
		return true, nil
	})
	if err != nil {
		return s.ops.Snapshot(), model.ManagedInstance{}, err
	}
	snap := s.ops.Snapshot()
	s.ops.BroadcastSnapshot(snap)
	return snap, s.AnnotateForView(cloned), nil
}

// ResetProfile 重置受管多开实例的隔离目录（仅允许停止态且严格限定在 ManagedRoot 内）。
func (s *Service) ResetProfile(ctx context.Context, instanceID string, preserveEditorPrefs bool) (model.HubSnapshot, error) {
	inst, ok := s.Find(strings.TrimSpace(instanceID))
	if !ok {
		return s.ops.Snapshot(), fmt.Errorf("未找到多开实例: %s", instanceID)
	}
	if pid := s.ResolveLivePID(inst); pid > 0 {
		return s.ops.Snapshot(), errors.New("请先停止该多开实例后再重置其隔离目录")
	}
	if !IsPathInsideDir(inst.ProfileDir, s.ManagedRoot()) {
		return s.ops.Snapshot(), errors.New("拒绝重置非受管根目录内的路径")
	}
	s.ops.ReconcileWriteback(ctx, inst)

	var savedSettings, savedKeybindings []byte
	if preserveEditorPrefs {
		savedSettings, _ = os.ReadFile(filepath.Join(inst.ProfileDir, "User", "settings.json"))
		savedKeybindings, _ = os.ReadFile(filepath.Join(inst.ProfileDir, "User", "keybindings.json"))
	}
	if err := os.RemoveAll(inst.ProfileDir); err != nil {
		return s.ops.Snapshot(), fmt.Errorf("清理实例目录失败: %w", err)
	}
	if err := os.MkdirAll(inst.ProfileDir, 0o700); err != nil {
		return s.ops.Snapshot(), fmt.Errorf("重建实例目录失败: %w", err)
	}
	if preserveEditorPrefs && (len(savedSettings) > 0 || len(savedKeybindings) > 0) {
		userDir := filepath.Join(inst.ProfileDir, "User")
		_ = os.MkdirAll(userDir, 0o700)
		if len(savedSettings) > 0 {
			_ = os.WriteFile(filepath.Join(userDir, "settings.json"), savedSettings, 0o600)
		}
		if len(savedKeybindings) > 0 {
			_ = os.WriteFile(filepath.Join(userDir, "keybindings.json"), savedKeybindings, 0o600)
		}
	}
	snap := s.ops.Snapshot()
	s.ops.BroadcastSnapshot(snap)
	return snap, nil
}
