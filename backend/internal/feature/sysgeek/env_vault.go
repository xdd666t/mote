package sysgeek

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"filippo.io/age"

	"mote/backend/internal/core/persistence"
)

type PathEntry struct {
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
	Scope  string `json:"scope,omitempty"` // "user" | "system"
}

type EnvVarItem struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Scope string `json:"scope,omitempty"` // "user" | "system"
}

type EnvSnapshot struct {
	UserPathEntries   []PathEntry  `json:"userPathEntries"`
	SystemPathEntries []PathEntry  `json:"systemPathEntries"`
	UserVariables     []EnvVarItem `json:"userVariables"`
	SystemVariables   []EnvVarItem `json:"systemVariables"`
	UserDeadCount     int          `json:"userDeadCount"`
	SystemDeadCount   int          `json:"systemDeadCount"`
	DualTrackReady    bool         `json:"dualTrackReady"`
	// 兼容字段：汇总视图（仅用于只读展示，写盘严格仅操作 UserPathEntries）。
	PathEntries []PathEntry  `json:"pathEntries"`
	Variables   []EnvVarItem `json:"variables"`
	DeadCount   int          `json:"deadCount"`
}

type AgeCryptoResult struct {
	InputPath  string `json:"inputPath"`
	OutputPath string `json:"outputPath"`
	Mode       string `json:"mode"` // "encrypt" | "decrypt"
	AfterBytes int64  `json:"afterBytes"`
}

// InspectEnvironment 在 Windows 上严格分离读取 HKCU(用户级) 与 HKLM(系统级) 注册表 PATH 与环境变量，防止写坏用户注册表。
func InspectEnvironment() EnvSnapshot {
	userPathRaw, sysPathRaw, userVars, sysVars, dualOK := readPlatformDualEnv()
	if dualOK {
		uPaths, uDead := parsePathEntries(userPathRaw, "user")
		sPaths, sDead := parsePathEntries(sysPathRaw, "system")
		for i := range userVars {
			userVars[i].Scope = "user"
		}
		for i := range sysVars {
			sysVars[i].Scope = "system"
		}
		allPaths := append(append([]PathEntry{}, uPaths...), sPaths...)
		allVars := append(append([]EnvVarItem{}, userVars...), sysVars...)
		return EnvSnapshot{
			UserPathEntries:   uPaths,
			SystemPathEntries: sPaths,
			UserVariables:     userVars,
			SystemVariables:   sysVars,
			UserDeadCount:     uDead,
			SystemDeadCount:   sDead,
			DualTrackReady:    true,
			PathEntries:       allPaths,
			Variables:         allVars,
			DeadCount:         uDead + sDead,
		}
	}

	rawPath := os.Getenv("PATH")
	if rawPath == "" {
		rawPath = os.Getenv("Path")
	}
	uPaths, uDead := parsePathEntries(rawPath, "user")
	rawEnvs := os.Environ()
	vars := make([]EnvVarItem, 0, len(rawEnvs))
	for _, kv := range rawEnvs {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || strings.EqualFold(k, "PATH") {
			continue
		}
		vars = append(vars, EnvVarItem{Key: k, Value: v, Scope: "user"})
	}
	sort.Slice(vars, func(i, j int) bool {
		return strings.ToLower(vars[i].Key) < strings.ToLower(vars[j].Key)
	})

	return EnvSnapshot{
		UserPathEntries:   uPaths,
		SystemPathEntries: []PathEntry{},
		UserVariables:     vars,
		SystemVariables:   []EnvVarItem{},
		UserDeadCount:     uDead,
		SystemDeadCount:   0,
		DualTrackReady:    false,
		PathEntries:       uPaths,
		Variables:         vars,
		DeadCount:         uDead,
	}
}

func parsePathEntries(rawPath, scope string) ([]PathEntry, int) {
	sep := string(os.PathListSeparator)
	parts := strings.Split(rawPath, sep)
	out := make([]PathEntry, 0, len(parts))
	dead := 0
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			continue
		}
		expanded := expandWinEnvVars(trimmed)
		info, err := os.Stat(expanded)
		exists := err == nil && info.IsDir()
		if !exists {
			dead++
		}
		out = append(out, PathEntry{Path: trimmed, Exists: exists, Scope: scope})
	}
	return out, dead
}

func expandWinEnvVars(raw string) string {
	// 同时支持 %VAR% (Windows 注册表 REG_EXPAND_SZ) 与 $VAR 展开，仅用于存在性检测，落盘保留原模板。
	if !strings.Contains(raw, "%") {
		return os.ExpandEnv(raw)
	}
	var b strings.Builder
	for i := 0; i < len(raw); {
		if raw[i] == '%' {
			end := strings.IndexByte(raw[i+1:], '%')
			if end > 0 {
				varName := raw[i+1 : i+1+end]
				if val, ok := os.LookupEnv(varName); ok {
					b.WriteString(val)
				} else {
					b.WriteString(raw[i : i+2+end])
				}
				i += end + 2
				continue
			}
		}
		b.WriteByte(raw[i])
		i++
	}
	return b.String()
}

// SaveUserPath 变更前自动备份当前双轨快照，并严格仅写入 HKCU\Environment\Path（绝不混入系统 PATH）。
func (r *Runtime) SaveUserPath(_ context.Context, entries []string) (string, error) {
	cleaned := make([]string, 0, len(entries))
	seen := make(map[string]struct{}, len(entries))
	for _, e := range entries {
		t := strings.TrimSpace(e)
		if t == "" {
			continue
		}
		key := strings.ToLower(t)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		cleaned = append(cleaned, t)
	}

	bakPath := r.backupEnvSnapshot()
	if err := writePlatformUserPath(cleaned); err != nil {
		return bakPath, err
	}
	return bakPath, nil
}

// UpsertUserEnvVar 新增或修改单条用户级环境变量（变更前自动备份快照）。
func (r *Runtime) UpsertUserEnvVar(_ context.Context, key, value string) (string, error) {
	name := strings.TrimSpace(key)
	if name == "" || strings.EqualFold(name, "PATH") {
		return "", fmt.Errorf("变量名无效（PATH 请通过路径编辑器修改）")
	}
	bakPath := r.backupEnvSnapshot()
	if err := writePlatformUserEnvVar(name, value); err != nil {
		return bakPath, err
	}
	return bakPath, nil
}

// DeleteUserEnvVar 删除单条用户级环境变量（变更前自动备份快照）。
func (r *Runtime) DeleteUserEnvVar(_ context.Context, key string) (string, error) {
	name := strings.TrimSpace(key)
	if name == "" || strings.EqualFold(name, "PATH") {
		return "", fmt.Errorf("禁止直接删除 PATH 变量")
	}
	bakPath := r.backupEnvSnapshot()
	if err := deletePlatformUserEnvVar(name); err != nil {
		return bakPath, err
	}
	return bakPath, nil
}

func (r *Runtime) backupEnvSnapshot() string {
	snapBytes, _ := json.MarshalIndent(InspectEnvironment(), "", "  ")
	bakPath := filepath.Join(r.paths.BackupsDir, "env", fmt.Sprintf("env-%s.json", time.Now().Format("20060102-150405")))
	_ = persistence.AtomicWriteFile(bakPath, snapBytes, 0o600)
	return bakPath
}

// EncryptFileAge 使用权威开源库 filippo.io/age (Scrypt 口令流式加密) 加密任意本地文件。
func EncryptFileAge(inputPath, outputPath, passphrase string) (AgeCryptoResult, error) {
	cleanIn := filepath.Clean(strings.TrimSpace(inputPath))
	if strings.TrimSpace(passphrase) == "" {
		return AgeCryptoResult{}, fmt.Errorf("加密口令不能为空")
	}
	inFile, err := os.Open(cleanIn)
	if err != nil {
		return AgeCryptoResult{}, fmt.Errorf("无法打开源文件: %w", err)
	}
	defer inFile.Close()

	outPath := strings.TrimSpace(outputPath)
	if outPath == "" {
		outPath = cleanIn + ".age"
	}
	recipient, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		return AgeCryptoResult{}, err
	}

	tmpOut, err := os.CreateTemp(filepath.Dir(outPath), ".mote-age-*.tmp")
	if err != nil {
		return AgeCryptoResult{}, err
	}
	tmpPath := tmpOut.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	ageWriter, err := age.Encrypt(tmpOut, recipient)
	if err != nil {
		_ = tmpOut.Close()
		return AgeCryptoResult{}, err
	}
	if _, err = io.Copy(ageWriter, inFile); err != nil {
		_ = ageWriter.Close()
		_ = tmpOut.Close()
		return AgeCryptoResult{}, err
	}
	if err = ageWriter.Close(); err != nil {
		_ = tmpOut.Close()
		return AgeCryptoResult{}, err
	}
	if err = tmpOut.Sync(); err != nil {
		_ = tmpOut.Close()
		return AgeCryptoResult{}, err
	}
	if err = tmpOut.Close(); err != nil {
		return AgeCryptoResult{}, err
	}
	if err = os.Rename(tmpPath, outPath); err != nil {
		return AgeCryptoResult{}, err
	}
	cleanup = false

	info, _ := os.Stat(outPath)
	var sz int64
	if info != nil {
		sz = info.Size()
	}
	return AgeCryptoResult{
		InputPath:  cleanIn,
		OutputPath: outPath,
		Mode:       "encrypt",
		AfterBytes: sz,
	}, nil
}

// DecryptFileAge 使用 filippo.io/age 流式解密 .age 密文文件。
func DecryptFileAge(inputPath, outputPath, passphrase string) (AgeCryptoResult, error) {
	cleanIn := filepath.Clean(strings.TrimSpace(inputPath))
	if strings.TrimSpace(passphrase) == "" {
		return AgeCryptoResult{}, fmt.Errorf("解密口令不能为空")
	}
	inFile, err := os.Open(cleanIn)
	if err != nil {
		return AgeCryptoResult{}, fmt.Errorf("无法打开密文文件: %w", err)
	}
	defer inFile.Close()

	identity, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return AgeCryptoResult{}, err
	}
	ageReader, err := age.Decrypt(inFile, identity)
	if err != nil {
		return AgeCryptoResult{}, fmt.Errorf("解密失败（口令错误或文件损坏）: %w", err)
	}

	outPath := strings.TrimSpace(outputPath)
	if outPath == "" {
		if strings.HasSuffix(strings.ToLower(cleanIn), ".age") {
			outPath = cleanIn[:len(cleanIn)-4]
		} else {
			outPath = cleanIn + ".decrypted"
		}
	}

	tmpOut, err := os.CreateTemp(filepath.Dir(outPath), ".mote-age-dec-*.tmp")
	if err != nil {
		return AgeCryptoResult{}, err
	}
	tmpPath := tmpOut.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err = io.Copy(tmpOut, ageReader); err != nil {
		_ = tmpOut.Close()
		return AgeCryptoResult{}, fmt.Errorf("读取解密流失败（口令错误或文件损坏）: %w", err)
	}
	if err = tmpOut.Sync(); err != nil {
		_ = tmpOut.Close()
		return AgeCryptoResult{}, err
	}
	if err = tmpOut.Close(); err != nil {
		return AgeCryptoResult{}, err
	}
	if err = os.Rename(tmpPath, outPath); err != nil {
		return AgeCryptoResult{}, err
	}
	cleanup = false

	info, _ := os.Stat(outPath)
	var sz int64
	if info != nil {
		sz = info.Size()
	}
	return AgeCryptoResult{
		InputPath:  cleanIn,
		OutputPath: outPath,
		Mode:       "decrypt",
		AfterBytes: sz,
	}, nil
}
