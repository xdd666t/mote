package aihub

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"mote/backend/internal/core/persistence"
)

type codexCredStoreMode string

const (
	codexCredStoreFile      codexCredStoreMode = "file"
	codexCredStoreKeyring   codexCredStoreMode = "keyring"
	codexCredStoreAuto      codexCredStoreMode = "auto"
	codexCredStoreEphemeral codexCredStoreMode = "ephemeral"
)

var codexCredStoreLineRe = regexp.MustCompile(`(?i)^\s*cli_auth_credentials_store\s*=\s*"([^"]+)"`)

// parseCodexCredStoreMode 解析 ~/.codex/config.toml 根区的 cli_auth_credentials_store（对齐 cockpit-tools/codex_account_windows_auth_store.rs）。
func parseCodexCredStoreMode(baseDir string) codexCredStoreMode {
	raw, err := os.ReadFile(filepath.Join(baseDir, "config.toml"))
	if err != nil {
		return codexCredStoreFile
	}
	inRoot := true
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if idx := strings.IndexByte(trimmed, '#'); idx >= 0 {
			trimmed = strings.TrimSpace(trimmed[:idx])
		}
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			inRoot = false
			continue
		}
		if !inRoot {
			continue
		}
		if m := codexCredStoreLineRe.FindStringSubmatch(trimmed); len(m) > 1 {
			switch strings.ToLower(strings.TrimSpace(m[1])) {
			case "file":
				return codexCredStoreFile
			case "keyring":
				return codexCredStoreKeyring
			case "auto":
				return codexCredStoreAuto
			case "ephemeral":
				return codexCredStoreEphemeral
			}
		}
	}
	if isCodexDirectKeyringStore(baseDir) {
		return codexCredStoreKeyring
	}
	return codexCredStoreFile
}

// writeCodexCredStoreForSwitch 根据 config.toml 的 cli_auth_credentials_store 安全落盘 Codex 凭据：
// - ephemeral：显式拒绝破坏性切号；
// - keyring：必须成功写入系统凭据库（Direct 或 age），同时同步已存在的 auth.json；
// - auto / file：原子写入 auth.json，并同步已启用/已存在的 Keyring / age 存储防旧凭据残留。
func (r *Runtime) writeCodexCredStoreForSwitch(home, authPath, agePath string, merged map[string]any) ([]string, error) {
	mode := parseCodexCredStoreMode(home)
	if mode == codexCredStoreEphemeral {
		return nil, errors.New("当前 Codex config.toml 配置为 cli_auth_credentials_store = \"ephemeral\"（内存会话模式），不支持磁盘切号；请改为 file / auto / keyring 后重试")
	}

	encoded, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return nil, err
	}
	encoded = append(encoded, '\n')

	written := make([]string, 0, 3)
	directKeyring := mode == codexCredStoreKeyring || isCodexDirectKeyringStore(home)
	_, ageExistsErr := os.Stat(agePath)
	hasAge := ageExistsErr == nil

	if mode == codexCredStoreKeyring {
		if hasAge && !isCodexDirectKeyringStore(home) {
			if wErr := r.writeCodexWindowsAgeAuth(home, agePath, merged); wErr != nil {
				return nil, fmt.Errorf("写入 Codex age 凭据库失败: %w", wErr)
			}
			written = append(written, agePath)
		} else {
			if wErr := r.writeCodexWindowsDirectAuth(home, merged); wErr != nil {
				return nil, fmt.Errorf("写入 Codex Windows 凭据管理器失败: %w", wErr)
			}
			written = append(written, "CredManager:Codex Auth")
		}
		if _, stErr := os.Stat(authPath); stErr == nil {
			if fErr := persistence.AtomicWriteFile(authPath, encoded, 0o600); fErr == nil {
				written = append(written, authPath)
			}
		}
		return written, nil
	}

	// file / auto 模式：先原子落盘 auth.json
	if err = persistence.AtomicWriteFile(authPath, encoded, 0o600); err != nil {
		return nil, fmt.Errorf("写入 Codex auth.json 失败: %w", err)
	}
	written = append(written, authPath)

	if mode == codexCredStoreAuto || directKeyring {
		if hasAge && !isCodexDirectKeyringStore(home) {
			if wErr := r.writeCodexWindowsAgeAuth(home, agePath, merged); wErr == nil {
				written = append(written, agePath)
			}
		} else if directKeyring || r.hasCodexWindowsDirectAuth(home) {
			if wErr := r.writeCodexWindowsDirectAuth(home, merged); wErr == nil {
				written = append(written, "CredManager:Codex Auth")
			}
		}
	} else if hasAge {
		if wErr := r.writeCodexWindowsAgeAuth(home, agePath, merged); wErr == nil {
			written = append(written, agePath)
		}
	}
	return written, nil
}

func (r *Runtime) hasCodexWindowsDirectAuth(baseDir string) bool {
	_, err := r.readCodexWindowsDirectAuth(baseDir)
	return err == nil
}
