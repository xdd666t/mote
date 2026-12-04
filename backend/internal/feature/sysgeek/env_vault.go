package sysgeek

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"filippo.io/age"

	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/process"
)

type PathEntry struct {
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
}

type EnvVarItem struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type EnvSnapshot struct {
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

// InspectEnvironment 真实解析本机 PATH 列表并逐条校验磁盘存在性（标出死链目录）。
func InspectEnvironment() EnvSnapshot {
	rawPath := os.Getenv("PATH")
	if rawPath == "" {
		rawPath = os.Getenv("Path")
	}
	sep := string(os.PathListSeparator)
	parts := strings.Split(rawPath, sep)
	pathEntries := make([]PathEntry, 0, len(parts))
	deadCount := 0
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			continue
		}
		info, err := os.Stat(trimmed)
		exists := err == nil && info.IsDir()
		if !exists {
			deadCount++
		}
		pathEntries = append(pathEntries, PathEntry{Path: trimmed, Exists: exists})
	}

	rawEnvs := os.Environ()
	vars := make([]EnvVarItem, 0, len(rawEnvs))
	for _, kv := range rawEnvs {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || strings.EqualFold(k, "PATH") {
			continue
		}
		vars = append(vars, EnvVarItem{Key: k, Value: v})
	}
	sort.Slice(vars, func(i, j int) bool {
		return strings.ToLower(vars[i].Key) < strings.ToLower(vars[j].Key)
	})

	return EnvSnapshot{
		PathEntries: pathEntries,
		Variables:   vars,
		DeadCount:   deadCount,
	}
}

// SaveUserPath 变更前自动备份当前 PATH 快照，并在 Windows 上写入当前用户级 PATH 环境变量。
func (r *Runtime) SaveUserPath(ctx context.Context, entries []string) (string, error) {
	cleaned := make([]string, 0, len(entries))
	for _, e := range entries {
		if t := strings.TrimSpace(e); t != "" {
			cleaned = append(cleaned, t)
		}
	}
	if len(cleaned) == 0 {
		return "", fmt.Errorf("PATH 列表不能为空")
	}

	// 自动留存变更前 JSON 快照
	snapBytes, _ := json.MarshalIndent(InspectEnvironment(), "", "  ")
	bakPath := filepath.Join(r.paths.BackupsDir, "env", fmt.Sprintf("env-%s.json", time.Now().Format("20060102-150405")))
	_ = persistence.AtomicWriteFile(bakPath, snapBytes, 0o600)

	joined := strings.Join(cleaned, string(os.PathListSeparator))
	if runtime.GOOS != "windows" {
		return bakPath, fmt.Errorf("非 Windows 平台请在 ~/.zshrc 或 ~/.bashrc 中更新 PATH（已保存快照至 %s）", bakPath)
	}

	ps := fmt.Sprintf(`[Environment]::SetEnvironmentVariable('Path', '%s', 'User')`, strings.ReplaceAll(joined, "'", "''"))
	out, err := process.RunOneShot(ctx, process.StartOptions{
		Name:       "set-user-path",
		Executable: "powershell.exe",
		Args:       []string{"-NoProfile", "-NonInteractive", "-Command", ps},
	})
	if err != nil {
		return bakPath, fmt.Errorf("更新用户 PATH 失败: %w (%s)", err, strings.TrimSpace(out))
	}
	return bakPath, nil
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
