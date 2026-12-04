package aihub

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mote/backend/internal/core/persistence"
)

// ActivateAccount 将所选账号配置原子写入对应 CLI 磁盘配置文件，写入前自动备份快照。
func (r *Runtime) ActivateAccount(ctx context.Context, accountID string) (HubSnapshot, error) {
	r.mu.RLock()
	var matched *AccountProfile
	for i := range r.state.Accounts {
		if r.state.Accounts[i].ID == accountID {
			cp := r.state.Accounts[i]
			matched = &cp
			break
		}
	}
	mcps := append([]MCPServerSpec(nil), r.state.MCPServers...)
	r.mu.RUnlock()

	if matched == nil {
		return r.Snapshot(), fmt.Errorf("未找到目标账号配置: %s", accountID)
	}
	_, cfgPath, err := r.resolveCLIConfigPath(matched.Target)
	if err != nil {
		return r.Snapshot(), err
	}

	plainKey := matched.APIKeySealed
	if r.vault != nil && plainKey != "" {
		if opened, openErr := r.vault.Open(plainKey); openErr == nil {
			plainKey = opened
		}
	}

	snapRec, backupErr := r.backupFileBeforeWrite(matched.Target, cfgPath, "切换至账号: "+matched.Name)
	if backupErr != nil {
		return r.Snapshot(), fmt.Errorf("切换前备份原配置失败: %w", backupErr)
	}

	if err = r.applyAccountToDisk(*matched, plainKey, mcps); err != nil {
		return r.Snapshot(), err
	}

	r.mu.Lock()
	if snapRec != nil {
		r.state.Snapshots = append([]ConfigSnapshotRecord{*snapRec}, r.state.Snapshots...)
		if len(r.state.Snapshots) > maxSnapshots {
			r.state.Snapshots = r.state.Snapshots[:maxSnapshots]
		}
	}
	r.state.ActiveAccounts[matched.Target] = matched.ID
	err = r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	if r.logger != nil {
		r.logger.Info("aihub", "已将 %s 切换至账号档案 [%s]", matched.Target, matched.Name)
	}
	snap := r.Snapshot()
	r.broadcastSnapshot()
	return snap, nil
}

// CaptureCurrentCLI 将本机磁盘上当前生效的 CLI 配置文件一键捕获并保存为可复用的账号档案。
func (r *Runtime) CaptureCurrentCLI(ctx context.Context, target, profileName string) (HubSnapshot, error) {
	meta, cfgPath, err := r.resolveCLIConfigPath(target)
	if err != nil {
		return r.Snapshot(), err
	}
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return r.Snapshot(), fmt.Errorf("未检测到 %s 配置文件 (%s)", meta.DisplayName, cfgPath)
	}

	name := strings.TrimSpace(profileName)
	if name == "" {
		name = fmt.Sprintf("%s 本机配置 (%s)", meta.DisplayName, time.Now().Format("01-02 15:04"))
	}

	captureDir := filepath.Join(r.paths.BackupsDir, "aihub-captured", target)
	capturePath := filepath.Join(captureDir, fmt.Sprintf("captured-%d-%s", time.Now().UnixMilli(), filepath.Base(cfgPath)))
	if err = persistence.AtomicWriteFile(capturePath, raw, 0o600); err != nil {
		return r.Snapshot(), err
	}

	var baseURL, model string
	switch target {
	case "claude":
		baseURL, model, _ = parseClaudeConfig(raw)
	case "codex":
		baseURL, model, _ = parseCodexTOML(string(raw))
	case "gemini":
		baseURL, model, _ = parseGeminiConfig(raw)
	case "opencode":
		baseURL, model, _ = parseOpenCodeConfig(raw)
	}

	now := time.Now().UnixMilli()
	newAcc := AccountProfile{
		ID:              "acc_" + randomHex(6),
		Name:            name,
		Target:          target,
		Provider:        defaultProviderForTarget(target),
		PlanLabel:       "本机捕获快照",
		BaseURL:         baseURL,
		Model:           model,
		RawSnapshotPath: capturePath,
		QuotaMode:       "window",
		Quota5hPct:      100,
		QuotaWeeklyPct:  100,
		BalanceCurrency: "USD",
		ProbeStatus:     "idle",
		UpdatedAt:       now,
	}

	r.mu.Lock()
	newAcc.Priority = len(r.state.Accounts)
	r.state.Accounts = append(r.state.Accounts, newAcc)
	r.state.ActiveAccounts[target] = newAcc.ID
	err = r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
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

	if err = r.applyAccountToDisk(AccountProfile{Target: target}, "", mcps); err != nil {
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
