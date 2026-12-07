package hostenv

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"mote/backend/internal/core/persistence"
)

const (
	openCodeAuthFileName     = "auth.json"
	openClawAuthProfilesFile = "auth-profiles.json"
	openClawDefaultAgentID   = "main"
)

var externalAuthSyncMu sync.Mutex

func expandUserPath(homeDir, raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "~" && homeDir != "" {
		return homeDir
	}
	if strings.HasPrefix(trimmed, "~/") || strings.HasPrefix(trimmed, `~\`) {
		if homeDir != "" {
			return filepath.Join(homeDir, trimmed[2:])
		}
	}
	return trimmed
}

// ResolveOpenCodeAuthPath 解析 OpenCode CLI 的 auth.json 目标路径。
// 隔离测试模式下严格收敛在 homeDir 下，严禁读取宿主机真实环境变量或目录。
func ResolveOpenCodeAuthPath(homeDir, appDataDir string, isolated bool) string {
	if !isolated {
		if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" {
			return filepath.Join(expandUserPath(homeDir, xdg), "opencode", openCodeAuthFileName)
		}
	}
	if strings.TrimSpace(homeDir) != "" {
		primary := filepath.Join(homeDir, ".local", "share", "opencode", openCodeAuthFileName)
		if FileExistsRegular(primary) || isolated {
			return primary
		}
		if strings.TrimSpace(appDataDir) != "" {
			legacy := filepath.Join(appDataDir, "opencode", openCodeAuthFileName)
			if FileExistsRegular(legacy) {
				return legacy
			}
		}
		return primary
	}
	if strings.TrimSpace(appDataDir) != "" {
		return filepath.Join(appDataDir, "opencode", openCodeAuthFileName)
	}
	return ""
}

// UpsertOpenCodeAuthEntry 以 merge 语义原子更新 OpenCode auth.json 中单个 providerKey 条目，
// 完整保留其他提供方配置，既有文件格式损坏时 fail-closed 拒绝覆写。
func UpsertOpenCodeAuthEntry(homeDir, appDataDir string, isolated bool, providerKey string, entry map[string]any) (string, error) {
	key := strings.TrimSpace(providerKey)
	if key == "" {
		return "", errors.New("OpenCode 提供方键名不能为空")
	}
	if len(entry) == 0 {
		return "", errors.New("OpenCode 凭据内容为空")
	}
	targetPath := ResolveOpenCodeAuthPath(homeDir, appDataDir, isolated)
	if targetPath == "" {
		return "", errors.New("无法解析 OpenCode auth.json 路径")
	}

	externalAuthSyncMu.Lock()
	defer externalAuthSyncMu.Unlock()

	root := map[string]any{}
	if raw, err := os.ReadFile(targetPath); err == nil {
		if len(bytes.TrimSpace(raw)) > 0 {
			var parsed any
			if jErr := json.Unmarshal(raw, &parsed); jErr != nil {
				return "", fmt.Errorf("现有 OpenCode auth.json 格式无效，已停止覆写: %w", jErr)
			}
			obj, ok := parsed.(map[string]any)
			if !ok || obj == nil {
				return "", errors.New("现有 OpenCode auth.json 不是 JSON 对象，已停止覆写")
			}
			root = obj
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("读取 OpenCode auth.json 失败: %w", err)
	}

	root[key] = entry
	encoded, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return "", err
	}
	if err := persistence.AtomicWriteFile(targetPath, append(encoded, '\n'), 0o600); err != nil {
		return "", fmt.Errorf("写入 OpenCode auth.json 失败: %w", err)
	}
	return targetPath, nil
}

// ResolveOpenClawAuthProfilesPath 解析 OpenClaw（兼容 ClawdBot / MoltBot）auth-profiles.json 目标路径。
func ResolveOpenClawAuthProfilesPath(homeDir string, isolated bool) string {
	if !isolated {
		for _, envKey := range []string{"OPENCLAW_AGENT_DIR", "PI_CODING_AGENT_DIR"} {
			if val := strings.TrimSpace(os.Getenv(envKey)); val != "" {
				return filepath.Join(expandUserPath(homeDir, val), openClawAuthProfilesFile)
			}
		}
		for _, envKey := range []string{"OPENCLAW_STATE_DIR", "CLAWDBOT_STATE_DIR"} {
			if val := strings.TrimSpace(os.Getenv(envKey)); val != "" {
				return filepath.Join(expandUserPath(homeDir, val), "agents", openClawDefaultAgentID, "agent", openClawAuthProfilesFile)
			}
		}
	}
	if strings.TrimSpace(homeDir) == "" {
		return ""
	}
	stateDirs := []string{
		filepath.Join(homeDir, ".openclaw"),
		filepath.Join(homeDir, ".clawdbot"),
		filepath.Join(homeDir, ".moldbot"),
		filepath.Join(homeDir, ".moltbot"),
	}
	if !isolated {
		for _, d := range stateDirs {
			if st, err := os.Stat(d); err == nil && st.IsDir() {
				return filepath.Join(d, "agents", openClawDefaultAgentID, "agent", openClawAuthProfilesFile)
			}
		}
	}
	return filepath.Join(stateDirs[0], "agents", openClawDefaultAgentID, "agent", openClawAuthProfilesFile)
}

// UpsertOpenClawAuthProfile 以 merge 语义原子更新 OpenClaw auth-profiles.json 中单个 profile 条目。
func UpsertOpenClawAuthProfile(homeDir string, isolated bool, profileID string, entry map[string]any) (string, error) {
	pid := strings.TrimSpace(profileID)
	if pid == "" {
		return "", errors.New("OpenClaw profile ID 不能为空")
	}
	if len(entry) == 0 {
		return "", errors.New("OpenClaw 凭据内容为空")
	}
	targetPath := ResolveOpenClawAuthProfilesPath(homeDir, isolated)
	if targetPath == "" {
		return "", errors.New("无法解析 OpenClaw auth-profiles.json 路径")
	}

	externalAuthSyncMu.Lock()
	defer externalAuthSyncMu.Unlock()

	root := map[string]any{
		"version":  1,
		"profiles": map[string]any{},
	}
	if raw, err := os.ReadFile(targetPath); err == nil {
		if len(bytes.TrimSpace(raw)) > 0 {
			var parsed any
			if jErr := json.Unmarshal(raw, &parsed); jErr != nil {
				return "", fmt.Errorf("现有 OpenClaw auth-profiles.json 格式无效，已停止覆写: %w", jErr)
			}
			obj, ok := parsed.(map[string]any)
			if !ok || obj == nil {
				return "", errors.New("现有 OpenClaw auth-profiles.json 不是 JSON 对象，已停止覆写")
			}
			root = obj
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("读取 OpenClaw auth-profiles.json 失败: %w", err)
	}

	if _, ok := root["version"]; !ok {
		root["version"] = 1
	}
	profiles, ok := root["profiles"].(map[string]any)
	if !ok || profiles == nil {
		profiles = map[string]any{}
		root["profiles"] = profiles
	}
	profiles[pid] = entry

	encoded, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return "", err
	}
	if err := persistence.AtomicWriteFile(targetPath, append(encoded, '\n'), 0o600); err != nil {
		return "", fmt.Errorf("写入 OpenClaw auth-profiles.json 失败: %w", err)
	}
	return targetPath, nil
}
