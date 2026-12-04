package aihub

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"mote/backend/internal/core/persistence"
)

func (r *Runtime) UpsertCLIProfile(ctx context.Context, in CLIProfileUpsertInput) (HubSnapshot, error) {
	if _, _, err := r.resolveCLIConfigPath(in.Target); err != nil {
		return r.Snapshot(), err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return r.Snapshot(), fmt.Errorf("配置方案名称不能为空")
	}
	mode := in.Mode
	if mode != "mote_proxy" {
		mode = "direct"
	}

	var sealedKey, maskedKey string
	if rawKey := strings.TrimSpace(in.APIKey); rawKey != "" {
		maskedKey = maskSecret(rawKey)
		if r.vault != nil {
			var err error
			sealedKey, err = r.vault.Seal(rawKey)
			if err != nil {
				return r.Snapshot(), err
			}
		} else {
			sealedKey = rawKey
		}
	}

	now := time.Now().UnixMilli()
	r.mu.Lock()
	idx := -1
	if in.ID != "" {
		for i := range r.state.Profiles {
			if r.state.Profiles[i].ID == in.ID {
				idx = i
				break
			}
		}
	}
	if idx >= 0 {
		cur := r.state.Profiles[idx]
		cur.Name = name
		cur.Mode = mode
		cur.BaseURL = strings.TrimSpace(in.BaseURL)
		cur.Model = strings.TrimSpace(in.Model)
		cur.ExtraEnv = in.ExtraEnv
		if sealedKey != "" {
			cur.APIKeySealed = sealedKey
			cur.APIKeyMasked = maskedKey
		}
		cur.UpdatedAt = now
		r.state.Profiles[idx] = cur
	} else {
		r.state.Profiles = append(r.state.Profiles, CLIProfile{
			ID:           "prof_" + randomHex(6),
			Target:       in.Target,
			Name:         name,
			Mode:         mode,
			BaseURL:      strings.TrimSpace(in.BaseURL),
			Model:        strings.TrimSpace(in.Model),
			APIKeySealed: sealedKey,
			APIKeyMasked: maskedKey,
			ExtraEnv:     in.ExtraEnv,
			UpdatedAt:    now,
		})
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshot()
	return snap, nil
}

func (r *Runtime) DeleteCLIProfile(ctx context.Context, profileID string) (HubSnapshot, error) {
	r.mu.Lock()
	next := make([]CLIProfile, 0, len(r.state.Profiles))
	for _, p := range r.state.Profiles {
		if p.ID != profileID {
			next = append(next, p)
		}
	}
	r.state.Profiles = next
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshot()
	return snap, nil
}

// ApplyCLIProfile 将指定方案（或一键 Mote 代理模式）原子写入目标 CLI 配置文件，并自动留存回滚快照。
func (r *Runtime) ApplyCLIProfile(ctx context.Context, target, profileID string, connectMoteProxy bool) (HubSnapshot, error) {
	_, cfgPath, err := r.resolveCLIConfigPath(target)
	if err != nil {
		return r.Snapshot(), err
	}

	proxySt := r.gateway.Status()
	cfg := r.currentConfig()

	var baseURL, apiKey, model, reason string
	var extraEnv map[string]string
	var mcps []MCPServerSpec

	r.mu.RLock()
	mcps = append([]MCPServerSpec(nil), r.state.MCPServers...)
	var matched *CLIProfile
	for i := range r.state.Profiles {
		if r.state.Profiles[i].ID == profileID && r.state.Profiles[i].Target == target {
			cp := r.state.Profiles[i]
			matched = &cp
			break
		}
	}
	r.mu.RUnlock()

	if connectMoteProxy {
		baseURL = proxySt.EndpointURL
		apiKey = cfg.LocalAPIKey
		reason = "一键接入 Mote 本地多账号代理网关"
		profileID = "__mote_proxy__"
	} else if matched != nil {
		if matched.Mode == "mote_proxy" {
			baseURL = proxySt.EndpointURL
			apiKey = cfg.LocalAPIKey
		} else {
			baseURL = matched.BaseURL
			if r.vault != nil {
				apiKey, _ = r.vault.Open(matched.APIKeySealed)
			} else {
				apiKey = matched.APIKeySealed
			}
		}
		model = matched.Model
		extraEnv = matched.ExtraEnv
		reason = "切换配置方案: " + matched.Name
	} else {
		return r.Snapshot(), fmt.Errorf("未找到目标 %s 的配置方案 %s", target, profileID)
	}

	snapRec, backupErr := r.backupFileBeforeWrite(target, cfgPath, reason)
	if backupErr != nil {
		return r.Snapshot(), fmt.Errorf("写入前创建安全快照失败: %w", backupErr)
	}

	if err = r.applyProfileToDisk(target, baseURL, apiKey, model, extraEnv, mcps); err != nil {
		return r.Snapshot(), err
	}

	r.mu.Lock()
	if snapRec != nil {
		r.state.Snapshots = append([]ConfigSnapshotRecord{*snapRec}, r.state.Snapshots...)
		if len(r.state.Snapshots) > maxSnapshots {
			r.state.Snapshots = r.state.Snapshots[:maxSnapshots]
		}
	}
	r.state.ActiveProfiles[target] = profileID
	err = r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	if r.logger != nil {
		r.logger.Info("aihub", "已更新 %s 配置 (%s)", target, reason)
	}
	snap := r.Snapshot()
	r.broadcastSnapshot()
	return snap, nil
}

func (r *Runtime) UpsertMCPServer(ctx context.Context, srv MCPServerSpec) (HubSnapshot, error) {
	srv.Name = strings.TrimSpace(srv.Name)
	srv.Command = strings.TrimSpace(srv.Command)
	if srv.Name == "" || srv.Command == "" {
		return r.Snapshot(), fmt.Errorf("MCP 名称与启动命令不能为空")
	}
	r.mu.Lock()
	idx := -1
	if srv.ID != "" {
		for i := range r.state.MCPServers {
			if r.state.MCPServers[i].ID == srv.ID {
				idx = i
				break
			}
		}
	}
	if idx >= 0 {
		r.state.MCPServers[idx] = srv
	} else {
		srv.ID = "mcp_" + randomHex(6)
		r.state.MCPServers = append(r.state.MCPServers, srv)
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshot()
	return snap, nil
}

func (r *Runtime) DeleteMCPServer(ctx context.Context, id string) (HubSnapshot, error) {
	r.mu.Lock()
	next := make([]MCPServerSpec, 0, len(r.state.MCPServers))
	for _, s := range r.state.MCPServers {
		if s.ID != id {
			next = append(next, s)
		}
	}
	r.state.MCPServers = next
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshot()
	return snap, nil
}

// SyncMCPToTarget 仅同步已勾选的 MCP Servers 到目标 CLI 配置文件并自动留存快照。
func (r *Runtime) SyncMCPToTarget(ctx context.Context, target string) (HubSnapshot, error) {
	_, cfgPath, err := r.resolveCLIConfigPath(target)
	if err != nil {
		return r.Snapshot(), err
	}
	snapRec, err := r.backupFileBeforeWrite(target, cfgPath, "同步 MCP Servers 清单")
	if err != nil {
		return r.Snapshot(), err
	}
	r.mu.RLock()
	mcps := append([]MCPServerSpec(nil), r.state.MCPServers...)
	r.mu.RUnlock()

	if err = r.applyProfileToDisk(target, "", "", "", nil, mcps); err != nil {
		return r.Snapshot(), err
	}
	r.mu.Lock()
	if snapRec != nil {
		r.state.Snapshots = append([]ConfigSnapshotRecord{*snapRec}, r.state.Snapshots...)
	}
	err = r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshot()
	return snap, nil
}

// RestoreSnapshot 将历史备份快照原子还原回原配置文件。
func (r *Runtime) RestoreSnapshot(ctx context.Context, snapshotID string) (HubSnapshot, error) {
	r.mu.RLock()
	var targetRec *ConfigSnapshotRecord
	for i := range r.state.Snapshots {
		if r.state.Snapshots[i].ID == snapshotID {
			cp := r.state.Snapshots[i]
			targetRec = &cp
			break
		}
	}
	r.mu.RUnlock()
	if targetRec == nil {
		return r.Snapshot(), fmt.Errorf("未找到配置快照: %s", snapshotID)
	}
	raw, err := os.ReadFile(targetRec.BackupPath)
	if err != nil {
		return r.Snapshot(), fmt.Errorf("读取历史快照文件失败: %w", err)
	}
	if err = persistence.AtomicWriteFile(targetRec.FilePath, raw, 0o600); err != nil {
		return r.Snapshot(), err
	}
	if r.logger != nil {
		r.logger.Info("aihub", "已将 %s 回滚到快照 %s", targetRec.Target, targetRec.ID)
	}
	snap := r.Snapshot()
	r.broadcastSnapshot()
	return snap, nil
}
