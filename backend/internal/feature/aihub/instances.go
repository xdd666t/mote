package aihub

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (r *Runtime) managedInstancesRoot() string {
	base := strings.TrimSpace(r.paths.DataDir)
	if base == "" {
		base = filepath.Join(r.homeDir, ".mote")
	}
	return filepath.Join(base, "aihub_instances")
}

// ListInstances 返回全部或指定平台的受管多开实例（附实时 PID、代理与指纹可观测状态）。
func (r *Runtime) ListInstances(platformID string) []ManagedInstance {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	r.mu.RLock()
	raw := make([]ManagedInstance, 0, len(r.state.Instances))
	for _, inst := range r.state.Instances {
		if plat == "" || plat == "all" || inst.Platform == plat {
			raw = append(raw, inst)
		}
	}
	r.mu.RUnlock()
	out := make([]ManagedInstance, 0, len(raw))
	for _, inst := range raw {
		out = append(out, r.annotateInstanceForView(inst))
	}
	return out
}

func normalizeExtensionsMode(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), ExtensionsModeIsolated) {
		return ExtensionsModeIsolated
	}
	return ExtensionsModeShared
}

// UpsertInstance 新建或编辑一个受管多开实例（目录严格限定在受管根目录下，自动锁定粘性设备指纹并加密自定义代理凭据）。
func (r *Runtime) UpsertInstance(ctx context.Context, in ManagedInstanceInput) (HubSnapshot, ManagedInstance, error) {
	plat := strings.ToLower(strings.TrimSpace(in.Platform))
	if !isValidPlatform(plat) {
		return r.Snapshot(), ManagedInstance{}, fmt.Errorf("不支持的多开平台: %s", in.Platform)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return r.Snapshot(), ManagedInstance{}, errors.New("实例名称不能为空")
	}
	launchMode := strings.ToLower(strings.TrimSpace(in.LaunchMode))
	if launchMode != "cli" {
		launchMode = "app"
	}
	fpMode := normalizeFingerprintMode(in.FingerprintMode)
	extMode := normalizeExtensionsMode(in.ExtensionsMode)
	targetVariant := strings.ToLower(strings.TrimSpace(in.TargetVariant))

	now := time.Now().UnixMilli()
	var saved ManagedInstance

	r.mu.Lock()
	if strings.TrimSpace(in.ID) != "" {
		idx := -1
		for i := range r.state.Instances {
			if r.state.Instances[i].ID == in.ID {
				idx = i
				break
			}
		}
		if idx < 0 {
			r.mu.Unlock()
			return r.Snapshot(), ManagedInstance{}, fmt.Errorf("未找到多开实例: %s", in.ID)
		}
		cur := &r.state.Instances[idx]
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
			cur.FingerprintMode = FingerprintModeAutoIsolated
		}
		if cur.FingerprintMode == FingerprintModeBoundProfile {
			cur.FingerprintID = strings.TrimSpace(in.FingerprintID)
		} else {
			cur.FingerprintID = ""
		}
		if cur.FingerprintMode == FingerprintModeAutoIsolated && cur.InlineFingerprint == nil {
			fp := newGeneratedFingerprintProfile(name+" 独立指纹", plat)
			cur.InlineFingerprint = &fp
		}
		if in.DisableTelemetry != nil {
			cur.DisableTelemetry = *in.DisableTelemetry
		}
		if in.Proxy != nil {
			prevProxy := cur.Proxy
			cleanedProxy, pErr := r.sanitizeAndSealProxyBinding(*in.Proxy, &prevProxy, true)
			if pErr != nil {
				r.mu.Unlock()
				return r.Snapshot(), ManagedInstance{}, pErr
			}
			cur.Proxy = cleanedProxy
		}
		saved = *cur
	} else {
		id := fmt.Sprintf("inst_%s_%s", plat[:2], randomHex(5))
		profileDir := filepath.Join(r.managedInstancesRoot(), plat, id)
		if err := os.MkdirAll(profileDir, 0o700); err != nil {
			r.mu.Unlock()
			return r.Snapshot(), ManagedInstance{}, fmt.Errorf("创建实例目录失败: %w", err)
		}
		proxyCfg := ProxyBindingConfig{Mode: ProxyModeAccount}
		if in.Proxy != nil {
			var pErr error
			proxyCfg, pErr = r.sanitizeAndSealProxyBinding(*in.Proxy, nil, true)
			if pErr != nil {
				r.mu.Unlock()
				return r.Snapshot(), ManagedInstance{}, pErr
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
		var inlineFP *DeviceFingerprintProfile
		if fpMode == FingerprintModeAutoIsolated {
			fp := newGeneratedFingerprintProfile(name+" 独立指纹", plat)
			inlineFP = &fp
		}
		saved = ManagedInstance{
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
		r.state.Instances = append(r.state.Instances, saved)
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), ManagedInstance{}, err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, r.annotateInstanceForView(saved), nil
}

// DeleteInstance 停止并删除受管多开实例；仅允许清理位于 managedInstancesRoot 内的目录以防误删外部目录。
func (r *Runtime) DeleteInstance(ctx context.Context, instanceID string) (HubSnapshot, error) {
	id := strings.TrimSpace(instanceID)
	if id == "" {
		return r.Snapshot(), errors.New("实例 ID 不能为空")
	}
	var target *ManagedInstance
	r.mu.Lock()
	for i := range r.state.Instances {
		if r.state.Instances[i].ID == id {
			cp := r.state.Instances[i]
			target = &cp
			r.state.Instances = append(r.state.Instances[:i], r.state.Instances[i+1:]...)
			break
		}
	}
	if target == nil {
		r.mu.Unlock()
		return r.Snapshot(), fmt.Errorf("未找到多开实例: %s", id)
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}

	if pid := r.resolveInstanceLivePID(*target); pid > 0 {
		_ = r.launcher().StopPIDs(ctx, []uint32{pid}, true, 5*time.Second)
	}
	if r.proxyBridges != nil {
		r.proxyBridges.Stop(target.ID)
	}
	r.reconcileInstanceCredentialsToStore(ctx, *target)
	if target.ProfileDir != "" && isPathInsideDir(target.ProfileDir, r.managedInstancesRoot()) {
		_ = os.RemoveAll(target.ProfileDir)
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

func isPathInsideDir(targetPath, rootDir string) bool {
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

// syncCodexSharedAssets 将默认 ~/.codex 下的 skills/rules/AGENTS.md 安全复制到受管多开实例目录。
func (r *Runtime) syncCodexSharedAssets(profileDir string) {
	defaultHome := r.codexHomeDir()
	if strings.EqualFold(filepath.Clean(defaultHome), filepath.Clean(profileDir)) {
		return
	}
	for _, sub := range []string{"skills", "rules"} {
		srcDir := filepath.Join(defaultHome, sub)
		if st, err := os.Stat(srcDir); err == nil && st.IsDir() {
			_ = copyDirIfMissing(srcDir, filepath.Join(profileDir, sub))
		}
	}
	agentsSrc := filepath.Join(defaultHome, "AGENTS.md")
	agentsDst := filepath.Join(profileDir, "AGENTS.md")
	if fileExistsRegular(agentsSrc) && !fileExistsRegular(agentsDst) {
		_ = copyFileSimple(agentsSrc, agentsDst)
	}
}

func copyDirIfMissing(src, dst string) error {
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		rel, rErr := filepath.Rel(src, path)
		if rErr != nil {
			return nil
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		return copyFileSimple(path, target)
	})
}

func copyFileSimple(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
