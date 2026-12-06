package boundless

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	netutil "mote/backend/internal/core/http"
	"mote/backend/internal/core/process"
)

type resolvedPackLayout struct {
	RootDir    string
	PackDir    string
	BinaryPath string
	WebDistDir string
	Kind       string
	Version    string
	Platform   string
}

func boundlessBinaryNames() []string {
	if runtime.GOOS == "windows" {
		return []string{"boundlessd.exe", "boundlessd"}
	}
	return []string{"boundlessd", "boundlessd.exe"}
}

func readPackMetadata(packDir string) packMetadata {
	raw, err := os.ReadFile(filepath.Join(packDir, "pack.json"))
	if err != nil {
		return packMetadata{}
	}
	var meta packMetadata
	if json.Unmarshal(raw, &meta) != nil {
		return packMetadata{}
	}
	meta.Version = normalizeSemver(meta.Version)
	meta.Platform = strings.TrimSpace(meta.Platform)
	return meta
}

func makePackLayout(rootDir, packDir, binPath, webDir, kind string) resolvedPackLayout {
	meta := readPackMetadata(packDir)
	return resolvedPackLayout{
		RootDir:    rootDir,
		PackDir:    packDir,
		BinaryPath: binPath,
		WebDistDir: webDir,
		Kind:       kind,
		Version:    meta.Version,
		Platform:   meta.Platform,
	}
}

// resolvePackLayout 解析一个本地目录（支持扩展包根目录 dist/pack 或 Boundless 源码仓根）。
func resolvePackLayout(rawDir string) (resolvedPackLayout, error) {
	cleaned := filepath.Clean(strings.TrimSpace(rawDir))
	if cleaned == "" || cleaned == "." {
		return resolvedPackLayout{}, fmt.Errorf("请提供有效的无界模块本地目录")
	}
	absDir, err := filepath.Abs(cleaned)
	if err != nil {
		return resolvedPackLayout{}, err
	}
	info, err := os.Stat(absDir)
	if err != nil || !info.IsDir() {
		return resolvedPackLayout{}, fmt.Errorf("目录不存在: %s", absDir)
	}

	// 1. 优先识别标准扩展包目录（<dir>/boundlessd[.exe] + <dir>/web-dist/index.html）
	for _, binName := range boundlessBinaryNames() {
		binCandidate := filepath.Join(absDir, binName)
		webCandidate := filepath.Join(absDir, "web-dist")
		if isFile(binCandidate) && isFile(filepath.Join(webCandidate, "index.html")) {
			return makePackLayout(absDir, absDir, binCandidate, webCandidate, "pack"), nil
		}
	}

	// 2. 兼容直接选择 Boundless 仓库根目录（自动查找 <repo>/dist/pack）
	distPack := filepath.Join(absDir, "dist", "pack")
	for _, binName := range boundlessBinaryNames() {
		binCandidate := filepath.Join(distPack, binName)
		webCandidate := filepath.Join(distPack, "web-dist")
		if isFile(binCandidate) && isFile(filepath.Join(webCandidate, "index.html")) {
			return makePackLayout(absDir, distPack, binCandidate, webCandidate, "repo"), nil
		}
	}

	// 3. 兼容仅解压出单层嵌套目录的 zip 归档
	entries, _ := os.ReadDir(absDir)
	if len(entries) == 1 && entries[0].IsDir() {
		nested := filepath.Join(absDir, entries[0].Name())
		for _, binName := range boundlessBinaryNames() {
			binCandidate := filepath.Join(nested, binName)
			webCandidate := filepath.Join(nested, "web-dist")
			if isFile(binCandidate) && isFile(filepath.Join(webCandidate, "index.html")) {
				return makePackLayout(nested, nested, binCandidate, webCandidate, "pack"), nil
			}
		}
	}

	return resolvedPackLayout{}, fmt.Errorf("目录中未找到 boundlessd 可执行文件与 web-dist 前端产物（请先在 Boundless 仓库执行 build-pack 或选择有效扩展包目录）")
}

// DetectLocalBoundless 探测常见相邻目录中的本地 Boundless 扩展包，方便零门槛一键挂载。
func DetectLocalBoundless() LocalDetectionResult {
	var candidates []string
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			filepath.Join(wd, "..", "boundless"),
			filepath.Join(wd, "..", "..", "boundless"),
			filepath.Join(wd, "boundless"),
		)
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "boundless"),
			filepath.Join(exeDir, "modules", "boundless"),
			filepath.Join(exeDir, "..", "..", "..", "boundless"),
		)
	}
	if envPath := strings.TrimSpace(os.Getenv("BOUNDLESS_LOCAL_DIR")); envPath != "" {
		candidates = append([]string{envPath}, candidates...)
	}

	seen := make(map[string]struct{}, len(candidates))
	for _, c := range candidates {
		abs, err := filepath.Abs(c)
		if err != nil {
			continue
		}
		key := strings.ToLower(filepath.ToSlash(abs))
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		if layout, okErr := resolvePackLayout(abs); okErr == nil {
			return LocalDetectionResult{
				Found:      true,
				SourcePath: layout.RootDir,
				BinaryPath: layout.BinaryPath,
				WebDistDir: layout.WebDistDir,
				Kind:       layout.Kind,
			}
		}
		if zipPath := findLocalPackZip(abs); zipPath != "" {
			return LocalDetectionResult{
				Found:      true,
				SourcePath: zipPath,
				Kind:       "zip",
			}
		}
	}
	return LocalDetectionResult{Found: false, Kind: "none"}
}

func fetchAndValidateManifest(ctx context.Context, client *http.Client, rawEndpoint string) (json.RawMessage, manifestHeader, error) {
	endpoint := strings.TrimRight(strings.TrimSpace(rawEndpoint), "/")
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, manifestHeader{}, fmt.Errorf("无效的 Boundless 端点地址: %s", rawEndpoint)
	}

	reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint+"/boundless/manifest.json", nil)
	if err != nil {
		return nil, manifestHeader{}, err
	}
	if client == nil {
		client = &http.Client{Timeout: 6 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, manifestHeader{}, fmt.Errorf("连接无界清单失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, manifestHeader{}, fmt.Errorf("读取无界清单失败 (HTTP %d)", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return nil, manifestHeader{}, err
	}
	var hdr manifestHeader
	if err = json.Unmarshal(raw, &hdr); err != nil {
		return nil, manifestHeader{}, fmt.Errorf("无界清单 JSON 格式无效: %w", err)
	}
	if len(hdr.Workshops) == 0 {
		return nil, manifestHeader{}, fmt.Errorf("无界清单未包含任何可挂载工坊节点")
	}
	if hdr.ProtocolVersion != "" && !strings.HasPrefix(hdr.ProtocolVersion, "1.") {
		return nil, manifestHeader{}, fmt.Errorf("不兼容的无界协议版本: %s", hdr.ProtocolVersion)
	}
	return json.RawMessage(raw), hdr, nil
}

func verifyLocalFileSHA256(filePath, expectedSHA256 string) error {
	want := strings.ToLower(strings.TrimSpace(expectedSHA256))
	if want == "" {
		return nil
	}
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return err
	}
	actual := hex.EncodeToString(h.Sum(nil))
	if actual != want {
		return fmt.Errorf("SHA-256 校验失败: 期望 %s, 实际 %s", want, actual)
	}
	return nil
}

// stageArchiveToDir 下载（支持镜像回退与实时进度）并安全解压扩展包到独立 staging 目录，不触碰正在运行的现有目录。
func stageArchiveToDir(
	ctx context.Context,
	httpClient *netutil.Client,
	source string,
	expectedSHA256 string,
	mirrorPrefix string,
	stageDir string,
	tempDir string,
	onProgress func(downloaded, total int64),
) (resolvedPackLayout, error) {
	trimmed := strings.TrimSpace(source)
	if trimmed == "" {
		return resolvedPackLayout{}, fmt.Errorf("请提供无界扩展包 .zip 路径或下载地址")
	}
	archivePath := trimmed
	cleanupArchive := false
	lowerSrc := strings.ToLower(trimmed)
	if strings.HasPrefix(lowerSrc, "http://") || strings.HasPrefix(lowerSrc, "https://") {
		if httpClient == nil {
			return resolvedPackLayout{}, fmt.Errorf("HTTP 下载客户端未就绪")
		}
		if err := os.MkdirAll(tempDir, 0o755); err != nil {
			return resolvedPackLayout{}, err
		}
		tmpZip := filepath.Join(tempDir, fmt.Sprintf("boundless-pack-%d.zip", time.Now().UnixMilli()))
		if _, err := httpClient.DownloadFile(ctx, netutil.DownloadOptions{
			URLs:           candidateDownloadURLs(trimmed, mirrorPrefix),
			DestPath:       tmpZip,
			ExpectedSHA256: strings.TrimSpace(expectedSHA256),
			OnProgress:     onProgress,
		}); err != nil {
			_ = os.Remove(tmpZip)
			return resolvedPackLayout{}, fmt.Errorf("下载无界扩展包失败: %w", err)
		}
		archivePath = tmpZip
		cleanupArchive = true
	} else {
		if !isFile(archivePath) {
			return resolvedPackLayout{}, fmt.Errorf("扩展包文件不存在: %s", archivePath)
		}
		if err := verifyLocalFileSHA256(archivePath, expectedSHA256); err != nil {
			return resolvedPackLayout{}, err
		}
	}
	if cleanupArchive {
		defer os.Remove(archivePath)
	}

	_ = os.RemoveAll(stageDir)
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		return resolvedPackLayout{}, err
	}
	if err := netutil.SafeExtractZip(archivePath, stageDir); err != nil {
		_ = os.RemoveAll(stageDir)
		return resolvedPackLayout{}, fmt.Errorf("安全解压无界扩展包失败: %w", err)
	}
	layout, err := resolvePackLayout(stageDir)
	if err != nil {
		_ = os.RemoveAll(stageDir)
		return resolvedPackLayout{}, err
	}
	wantPlatform := runtime.GOOS + "/" + runtime.GOARCH
	if layout.Platform != "" && !strings.EqualFold(layout.Platform, wantPlatform) {
		_ = os.RemoveAll(stageDir)
		return resolvedPackLayout{}, fmt.Errorf("无界扩展包平台不匹配（当前 %s，扩展包为 %s）", wantPlatform, layout.Platform)
	}
	return layout, nil
}

// smokeVerifyPack 在切换生产目录前对 staging 中的 boundlessd 执行冒烟自检，拦截损坏二进制或契约失配包。
func smokeVerifyPack(ctx context.Context, layout resolvedPackLayout, tempDir string) error {
	smokeDataDir := filepath.Join(tempDir, fmt.Sprintf("boundless-smoke-%d", time.Now().UnixNano()))
	defer os.RemoveAll(smokeDataDir)

	smokeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	res, err := process.RunCaptured(smokeCtx, process.CaptureOptions{
		Name:       "boundlessd-smoke",
		Executable: layout.BinaryPath,
		Args: []string{
			"--smoke-verify",
			"--static-dir", layout.WebDistDir,
			"--data-dir", smokeDataDir,
		},
		WorkDir: filepath.Dir(layout.BinaryPath),
	})
	if err != nil {
		detail := strings.TrimSpace(string(res.Stderr))
		if detail == "" {
			detail = strings.TrimSpace(string(res.Stdout))
		}
		if detail != "" {
			return fmt.Errorf("新版本冒烟自检失败: %s", detail)
		}
		return fmt.Errorf("新版本冒烟自检失败: %w", err)
	}
	if !strings.Contains(string(res.Stdout), "BOUNDLESS_SMOKE_OK") {
		return fmt.Errorf("新版本冒烟自检未返回就绪标记")
	}
	return nil
}

func managedStagingDir(managedDir string) string { return managedDir + ".staging" }
func managedBackupDir(managedDir string) string  { return managedDir + ".backup" }

func renameWithRetry(src, dst string, attempts int, delay time.Duration) error {
	if attempts < 1 {
		attempts = 1
	}
	var lastErr error
	for i := 0; i < attempts; i++ {
		if err := os.Rename(src, dst); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if i+1 < attempts {
			time.Sleep(delay)
		}
	}
	return lastErr
}

// swapManagedDirWithBackup 以可回滚事务方式将 staging 目录切换为正式受管目录。
func swapManagedDirWithBackup(stageDir, managedDir string) (hadBackup bool, err error) {
	backupDir := managedBackupDir(managedDir)
	_ = os.RemoveAll(backupDir)
	if err := os.MkdirAll(filepath.Dir(managedDir), 0o755); err != nil {
		return false, err
	}
	if _, statErr := os.Stat(managedDir); statErr == nil {
		if err := renameWithRetry(managedDir, backupDir, 8, 120*time.Millisecond); err != nil {
			return false, fmt.Errorf("备份旧版本无界目录失败: %w", err)
		}
		hadBackup = true
	}
	if err := renameWithRetry(stageDir, managedDir, 8, 120*time.Millisecond); err != nil {
		if hadBackup {
			_ = renameWithRetry(backupDir, managedDir, 8, 120*time.Millisecond)
		}
		return false, fmt.Errorf("切换新版本无界目录失败: %w", err)
	}
	return hadBackup, nil
}

// restoreManagedDirBackup 在新版本启动或清单验证失败时原子回滚至 .backup 旧版本目录。
func restoreManagedDirBackup(managedDir string) error {
	backupDir := managedBackupDir(managedDir)
	if _, err := os.Stat(backupDir); err != nil {
		return err
	}
	_ = os.RemoveAll(managedDir)
	return renameWithRetry(backupDir, managedDir, 8, 120*time.Millisecond)
}

// recoverManagedDirIfNeeded 在宿主启动时清理残余 staging，并在上次升级意外中断导致主目录缺失时自动从 .backup 恢复。
func recoverManagedDirIfNeeded(managedDir string) {
	if strings.TrimSpace(managedDir) == "" {
		return
	}
	_ = os.RemoveAll(managedStagingDir(managedDir))
	backupDir := managedBackupDir(managedDir)
	_, backupErr := os.Stat(backupDir)
	if backupErr != nil {
		return
	}
	if _, mainErr := resolvePackLayout(managedDir); mainErr != nil {
		if _, bkLayoutErr := resolvePackLayout(backupDir); bkLayoutErr == nil {
			_ = os.RemoveAll(managedDir)
			_ = renameWithRetry(backupDir, managedDir, 4, 80*time.Millisecond)
			return
		}
	}
	_ = os.RemoveAll(backupDir)
}

func cleanupStaleManagedDirs(managedDir string) {
	if strings.TrimSpace(managedDir) == "" {
		return
	}
	_ = os.RemoveAll(managedStagingDir(managedDir))
	_ = os.RemoveAll(managedBackupDir(managedDir))
}

func findLocalPackZip(dir string) string {
	distDir := filepath.Join(dir, "dist")
	entries, err := os.ReadDir(distDir)
	if err != nil {
		return ""
	}
	suffix := strings.ToLower(fmt.Sprintf("-%s-%s.zip", runtime.GOOS, runtime.GOARCH))
	var bestPath, bestVer string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		lower := strings.ToLower(e.Name())
		if !strings.HasPrefix(lower, "boundless-pack-") || !strings.HasSuffix(lower, suffix) {
			continue
		}
		ver := strings.TrimSuffix(strings.TrimPrefix(lower, "boundless-pack-"), suffix)
		if bestPath == "" || compareSemver(bestVer, ver) < 0 {
			bestPath = filepath.Join(distDir, e.Name())
			bestVer = ver
		}
	}
	return bestPath
}

func isFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}
