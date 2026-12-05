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
)

// StartInstance 为指定受管多开实例写入绑定账号凭据并启动独立隔离进程。
func (r *Runtime) StartInstance(ctx context.Context, instanceID string) (HubSnapshot, ManagedInstance, error) {
	inst, ok := r.findInstance(instanceID)
	if !ok {
		return r.Snapshot(), ManagedInstance{}, fmt.Errorf("未找到多开实例: %s", instanceID)
	}
	if err := os.MkdirAll(inst.ProfileDir, 0o700); err != nil {
		return r.Snapshot(), ManagedInstance{}, fmt.Errorf("准备实例目录失败: %w", err)
	}

	r.mu.RLock()
	customPaths := make(map[string]string, len(r.state.Settings.CustomClientPaths))
	for k, v := range r.state.Settings.CustomClientPaths {
		customPaths[k] = v
	}
	r.mu.RUnlock()

	extraArgs := splitArgsLoose(inst.ExtraArgs)
	var pid int
	var launchErr error

	switch inst.Platform {
	case PlatformCodex:
		if err := r.prepareCodexInstanceDir(inst); err != nil {
			return r.Snapshot(), ManagedInstance{}, err
		}
		if inst.LaunchMode == "cli" {
			launchErr = r.launcher().LaunchInTerminal(inst.WorkDir, "codex", []string{"CODEX_HOME=" + inst.ProfileDir})
		} else {
			codexInst := r.resolveCodexInstall(customPaths)
			if codexInst.ExePath == "" {
				return r.Snapshot(), ManagedInstance{}, errors.New("未定位到 Codex 可执行文件，请先确认已安装 Codex 或在设置中指定路径")
			}
			appUserDataDir := filepath.Join(inst.ProfileDir, "codex-app-data")
			_ = os.MkdirAll(appUserDataDir, 0o700)
			env := []string{
				"CODEX_HOME=" + inst.ProfileDir,
				"CODEX_ELECTRON_USER_DATA_PATH=" + appUserDataDir,
			}
			pid, launchErr = r.launcher().LaunchDetachedWithEnv(codexInst.ExePath, extraArgs, env, inst.WorkDir)
		}

	case PlatformAntigravity:
		if inst.BindAccountID != "" {
			noRestart := false
			_, _ = r.SwitchAccountWithOptions(ctx, SwitchAccountOptions{
				Platform:      PlatformAntigravity,
				AccountID:     inst.BindAccountID,
				RestartClient: &noRestart,
				Trigger:       "manual",
			})
		}
		if inst.LaunchMode == "cli" {
			launchErr = r.launchAntigravityCLI(inst.WorkDir)
		} else {
			exe := r.resolveClientExecutable(PlatformAntigravity, customPaths)
			if exe == "" {
				return r.Snapshot(), ManagedInstance{}, errors.New("未定位到 Antigravity 可执行文件，请在设置中指定路径")
			}
			args := append([]string{"--user-data-dir=" + inst.ProfileDir}, extraArgs...)
			pid, launchErr = r.launcher().LaunchDetachedWithEnv(exe, args, nil, inst.WorkDir)
		}

	case PlatformWorkBuddy:
		if inst.BindAccountID != "" {
			noRestart := false
			_, _ = r.SwitchAccountWithOptions(ctx, SwitchAccountOptions{
				Platform:      PlatformWorkBuddy,
				AccountID:     inst.BindAccountID,
				RestartClient: &noRestart,
				Trigger:       "manual",
			})
		}
		exe := r.resolveClientExecutable(PlatformWorkBuddy, customPaths)
		if exe == "" {
			return r.Snapshot(), ManagedInstance{}, errors.New("未定位到 WorkBuddy 可执行文件，请在设置中指定路径")
		}
		args := append([]string{"--user-data-dir=" + inst.ProfileDir}, extraArgs...)
		pid, launchErr = r.launcher().LaunchDetachedWithEnv(exe, args, nil, inst.WorkDir)

	default:
		return r.Snapshot(), ManagedInstance{}, fmt.Errorf("不支持的多开平台: %s", inst.Platform)
	}

	if launchErr != nil {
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
			inst = r.state.Instances[i]
			break
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()

	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, inst, nil
}

// StopInstance 关闭指定受管多开实例进程树。
func (r *Runtime) StopInstance(ctx context.Context, instanceID string, force bool) (HubSnapshot, error) {
	inst, ok := r.findInstance(instanceID)
	if !ok {
		return r.Snapshot(), fmt.Errorf("未找到多开实例: %s", instanceID)
	}
	if inst.LastPID > 0 {
		_ = r.launcher().StopPIDs(ctx, []uint32{inst.LastPID}, force, 6*time.Second)
	}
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

// StopAllInstances 批量停止指定平台（或全部平台）的运行中受管多开实例。
func (r *Runtime) StopAllInstances(ctx context.Context, platformID string, force bool) (HubSnapshot, int, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	var pids []uint32
	r.mu.RLock()
	for _, inst := range r.state.Instances {
		if (plat == "" || plat == "all" || inst.Platform == plat) && inst.LastPID > 0 {
			pids = append(pids, inst.LastPID)
		}
	}
	r.mu.RUnlock()
	if len(pids) > 0 {
		_ = r.launcher().StopPIDs(ctx, pids, force, 8*time.Second)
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

func (r *Runtime) prepareCodexInstanceDir(inst ManagedInstance) error {
	r.syncCodexSharedAssets(inst.ProfileDir)
	if inst.BindAccountID == "" {
		return nil
	}
	acc, ok := r.findCodexAccount(inst.BindAccountID)
	if !ok {
		return fmt.Errorf("实例绑定的 Codex 账号不存在: %s", inst.BindAccountID)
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
