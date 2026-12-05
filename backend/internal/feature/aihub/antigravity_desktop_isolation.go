package aihub

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

const (
	// agDesktopForceFileTokenEnv 为 Antigravity Desktop / language_server.exe 官方识别的隔离文件凭据开关（对齐 cockpit-tools）。
	agDesktopForceFileTokenEnv = "AGY_CLI_FORCE_FILE_TOKEN_STORAGE"
)

var (
	agIsolationProbeMu    sync.Mutex
	agIsolationProbeCache = make(map[string]agIsolationProbeEntry)
)

type agIsolationProbeEntry struct {
	size      int64
	modUnix   int64
	supported bool
}

// agDesktopIsolatedEnv 构造 Antigravity Desktop/IDE/CLI 多开隔离环境变量（双置官方文件隔离变量并清空宿主冲突变量）。
func agDesktopIsolatedEnv(profileDir string) []string {
	return []string{
		"HOME=" + profileDir,
		"USERPROFILE=" + profileDir,
		"GEMINI_HOME=" + filepath.Join(profileDir, ".gemini"),
		agDesktopForceFileTokenEnv + "=1",
		agCLIForceProfileEnv + "=1",
		// 显式清空可能从宿主继承的冲突变量，防止多开实例逃逸至全局目录或覆盖凭据
		"ANTIGRAVITY_GEMINI_DIR=",
		"ANTIGRAVITY_APP_DATA_DIR=",
		"JETSKI_OAUTH_TOKEN=",
		"GOOGLE_APPLICATION_CREDENTIALS=",
	}
}

// validateAntigravityInstanceDir 校验多开目录不与默认宿主 Antigravity / .gemini 目录重叠或通过软链逃逸。
func (r *Runtime) validateAntigravityInstanceDir(profileDir string) error {
	cleanProfile, err := canonicalizePathForOverlap(profileDir)
	if err != nil {
		return fmt.Errorf("解析多开实例目录失败: %w", err)
	}
	forbiddenRoots := []string{
		filepath.Join(r.homeDir, ".gemini"),
		filepath.Join(r.appDataDir, "Antigravity"),
		filepath.Join(r.appDataDir, "Antigravity IDE"),
		filepath.Join(r.localAppDir, "Antigravity"),
	}
	for _, root := range forbiddenRoots {
		if strings.TrimSpace(root) == "" {
			continue
		}
		cleanRoot, rErr := canonicalizePathForOverlap(root)
		if rErr != nil || cleanRoot == "" {
			continue
		}
		if pathsOverlap(cleanProfile, cleanRoot) {
			return fmt.Errorf("多开目录 %s 与默认 Antigravity 数据目录 %s 重叠，已阻止启动以防串号污染", profileDir, root)
		}
	}
	return nil
}

// verifyAntigravityDesktopIsolationSupport 探测目标 Antigravity 安装目录内的 language_server 二进制是否支持
// AGY_CLI_FORCE_FILE_TOKEN_STORAGE，避免旧版桌面端忽略隔离变量而争抢全局 Windows 凭据管理器。
func (r *Runtime) verifyAntigravityDesktopIsolationSupport(exePath string) error {
	if r.isolatedHost || strings.TrimSpace(exePath) == "" {
		return nil
	}
	installDir := filepath.Dir(exePath)
	lsCandidates := findAntigravityLanguageServers(installDir)
	if len(lsCandidates) == 0 {
		// 若目录布局未含可定位的 language_server（例如自定义包装脚本），不强行误杀，但确保已注入官方隔离环境变量。
		return nil
	}
	for _, cand := range lsCandidates {
		if binaryContainsMarkerCached(cand, agDesktopForceFileTokenEnv) {
			return nil
		}
	}
	return errors.New("当前安装的 Antigravity Desktop 版本不支持 AGY_CLI_FORCE_FILE_TOKEN_STORAGE 文件隔离，已阻止多开启动以防覆盖全局登录凭据，请先升级 Antigravity")
}

func findAntigravityLanguageServers(installDir string) []string {
	searchRoots := []string{
		installDir,
		filepath.Join(installDir, "resources", "app", "extensions", "antigravity", "bin"),
		filepath.Join(installDir, "resources", "app", "bin"),
		filepath.Join(installDir, "resources", "bin"),
	}
	var out []string
	seen := make(map[string]struct{})
	for _, dir := range searchRoots {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			lower := strings.ToLower(e.Name())
			if strings.HasPrefix(lower, "language_server") {
				full := filepath.Join(dir, e.Name())
				if _, dup := seen[full]; !dup {
					seen[full] = struct{}{}
					out = append(out, full)
				}
			}
		}
	}
	return out
}

func binaryContainsMarkerCached(filePath, marker string) bool {
	st, err := os.Stat(filePath)
	if err != nil || st.IsDir() {
		return false
	}
	cacheKey := filePath + "|" + marker
	agIsolationProbeMu.Lock()
	if cached, ok := agIsolationProbeCache[cacheKey]; ok && cached.size == st.Size() && cached.modUnix == st.ModTime().UnixNano() {
		agIsolationProbeMu.Unlock()
		return cached.supported
	}
	agIsolationProbeMu.Unlock()

	found := fileContainsASCIIStream(filePath, []byte(marker))
	agIsolationProbeMu.Lock()
	agIsolationProbeCache[cacheKey] = agIsolationProbeEntry{
		size:      st.Size(),
		modUnix:   st.ModTime().UnixNano(),
		supported: found,
	}
	agIsolationProbeMu.Unlock()
	return found
}

func fileContainsASCIIStream(filePath string, needle []byte) bool {
	if len(needle) == 0 {
		return false
	}
	f, err := os.Open(filePath)
	if err != nil {
		return false
	}
	defer f.Close()

	const chunkSize = 256 * 1024
	overlap := len(needle) - 1
	buf := make([]byte, chunkSize+overlap)
	carry := 0
	for {
		n, rErr := f.Read(buf[carry : carry+chunkSize])
		if n > 0 {
			window := buf[:carry+n]
			if bytes.Contains(window, needle) {
				return true
			}
			if len(window) >= overlap {
				copy(buf[:overlap], window[len(window)-overlap:])
				carry = overlap
			} else {
				carry = len(window)
			}
		}
		if rErr == io.EOF {
			return false
		}
		if rErr != nil {
			return false
		}
	}
}

func canonicalizePathForOverlap(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	cleaned := filepath.Clean(abs)
	if runtime.GOOS == "windows" {
		cleaned = strings.ToLower(cleaned)
	}
	return cleaned, nil
}

func pathsOverlap(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	sep := string(filepath.Separator)
	return strings.HasPrefix(a, b+sep) || strings.HasPrefix(b, a+sep)
}
