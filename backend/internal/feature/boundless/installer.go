package boundless

import (
	"context"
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
)

type resolvedPackLayout struct {
	RootDir    string
	BinaryPath string
	WebDistDir string
	Kind       string
}

func boundlessBinaryNames() []string {
	if runtime.GOOS == "windows" {
		return []string{"boundlessd.exe", "boundlessd"}
	}
	return []string{"boundlessd", "boundlessd.exe"}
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
			return resolvedPackLayout{
				RootDir:    absDir,
				BinaryPath: binCandidate,
				WebDistDir: webCandidate,
				Kind:       "pack",
			}, nil
		}
	}

	// 2. 兼容直接选择 Boundless 仓库根目录（自动查找 <repo>/dist/pack）
	distPack := filepath.Join(absDir, "dist", "pack")
	for _, binName := range boundlessBinaryNames() {
		binCandidate := filepath.Join(distPack, binName)
		webCandidate := filepath.Join(distPack, "web-dist")
		if isFile(binCandidate) && isFile(filepath.Join(webCandidate, "index.html")) {
			return resolvedPackLayout{
				RootDir:    absDir,
				BinaryPath: binCandidate,
				WebDistDir: webCandidate,
				Kind:       "repo",
			}, nil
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
				return resolvedPackLayout{
					RootDir:    nested,
					BinaryPath: binCandidate,
					WebDistDir: webCandidate,
					Kind:       "pack",
				}, nil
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

func installArchiveIntoDir(ctx context.Context, httpClient *netutil.Client, source, expectedSHA256, destDir, tempDir string) (resolvedPackLayout, error) {
	trimmed := strings.TrimSpace(source)
	if trimmed == "" {
		return resolvedPackLayout{}, fmt.Errorf("请提供无界扩展包 .zip 路径或下载地址")
	}
	archivePath := trimmed
	cleanupArchive := false
	if strings.HasPrefix(strings.ToLower(trimmed), "http://") || strings.HasPrefix(strings.ToLower(trimmed), "https://") {
		if httpClient == nil {
			return resolvedPackLayout{}, fmt.Errorf("HTTP 下载客户端未就绪")
		}
		tmpZip := filepath.Join(tempDir, fmt.Sprintf("boundless-pack-%d.zip", time.Now().UnixMilli()))
		if _, err := httpClient.DownloadFile(ctx, netutil.DownloadOptions{
			URLs:           []string{trimmed},
			DestPath:       tmpZip,
			ExpectedSHA256: strings.TrimSpace(expectedSHA256),
		}); err != nil {
			_ = os.Remove(tmpZip)
			return resolvedPackLayout{}, fmt.Errorf("下载无界扩展包失败: %w", err)
		}
		archivePath = tmpZip
		cleanupArchive = true
	} else if !isFile(archivePath) {
		return resolvedPackLayout{}, fmt.Errorf("扩展包文件不存在: %s", archivePath)
	}
	if cleanupArchive {
		defer os.Remove(archivePath)
	}

	stageDir := destDir + ".staging"
	_ = os.RemoveAll(stageDir)
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		return resolvedPackLayout{}, err
	}
	if err := netutil.SafeExtractZip(archivePath, stageDir); err != nil {
		_ = os.RemoveAll(stageDir)
		return resolvedPackLayout{}, fmt.Errorf("安全解压无界扩展包失败: %w", err)
	}
	if _, err := resolvePackLayout(stageDir); err != nil {
		_ = os.RemoveAll(stageDir)
		return resolvedPackLayout{}, err
	}

	_ = os.RemoveAll(destDir)
	if err := os.MkdirAll(filepath.Dir(destDir), 0o755); err != nil {
		_ = os.RemoveAll(stageDir)
		return resolvedPackLayout{}, err
	}
	if err := os.Rename(stageDir, destDir); err != nil {
		_ = os.RemoveAll(stageDir)
		return resolvedPackLayout{}, fmt.Errorf("落盘无界扩展包目录失败: %w", err)
	}
	return resolvePackLayout(destDir)
}

const defaultBoundlessReleaseAPI = "https://api.github.com/repos/xdd666t/boundless/releases/latest"

type releaseAssetInfo struct {
	DownloadURL string
	SHA256      string
	TagName     string
}

func resolveLatestReleaseAsset(ctx context.Context, client *http.Client) (releaseAssetInfo, error) {
	apiURL := strings.TrimSpace(os.Getenv("BOUNDLESS_RELEASE_API"))
	if apiURL == "" {
		apiURL = defaultBoundlessReleaseAPI
	}
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second}
	}
	reqCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, apiURL, nil)
	if err != nil {
		return releaseAssetInfo{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Mote-Boundless-Installer/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return releaseAssetInfo{}, fmt.Errorf("查询无界最新发行版失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return releaseAssetInfo{}, fmt.Errorf("未在本机发现无界包，且远程 GitHub Releases 尚未发布正式资产")
	}
	if resp.StatusCode != http.StatusOK {
		return releaseAssetInfo{}, fmt.Errorf("查询无界发行版失败 (HTTP %d)", resp.StatusCode)
	}
	var payload struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2*1024*1024)).Decode(&payload); err != nil {
		return releaseAssetInfo{}, fmt.Errorf("解析无界发行版清单失败: %w", err)
	}

	targetSuffix := strings.ToLower(fmt.Sprintf("-%s-%s.zip", runtime.GOOS, runtime.GOARCH))
	var zipName, zipURL, shaURL string
	for _, asset := range payload.Assets {
		lower := strings.ToLower(strings.TrimSpace(asset.Name))
		if strings.HasPrefix(lower, "boundless-pack-") && strings.HasSuffix(lower, targetSuffix) {
			zipName = asset.Name
			zipURL = strings.TrimSpace(asset.BrowserDownloadURL)
			break
		}
	}
	if zipURL == "" {
		return releaseAssetInfo{}, fmt.Errorf("无界发行版 %s 缺少当前平台 (%s/%s) 扩展包", payload.TagName, runtime.GOOS, runtime.GOARCH)
	}
	wantShaName := strings.ToLower(zipName + ".sha256")
	for _, asset := range payload.Assets {
		if strings.ToLower(strings.TrimSpace(asset.Name)) == wantShaName {
			shaURL = strings.TrimSpace(asset.BrowserDownloadURL)
			break
		}
	}
	var expectedSHA string
	if shaURL != "" {
		if shaReq, reqErr := http.NewRequestWithContext(reqCtx, http.MethodGet, shaURL, nil); reqErr == nil {
			shaReq.Header.Set("User-Agent", "Mote-Boundless-Installer/1.0")
			if shaResp, doErr := client.Do(shaReq); doErr == nil {
				if shaResp.StatusCode == http.StatusOK {
					if body, readErr := io.ReadAll(io.LimitReader(shaResp.Body, 1024)); readErr == nil {
						fields := strings.Fields(string(body))
						if len(fields) > 0 && len(fields[0]) == 64 {
							expectedSHA = strings.ToLower(fields[0])
						}
					}
				}
				_ = shaResp.Body.Close()
			}
		}
	}
	return releaseAssetInfo{
		DownloadURL: zipURL,
		SHA256:      expectedSHA,
		TagName:     payload.TagName,
	}, nil
}

func findLocalPackZip(dir string) string {
	distDir := filepath.Join(dir, "dist")
	entries, err := os.ReadDir(distDir)
	if err != nil {
		return ""
	}
	suffix := strings.ToLower(fmt.Sprintf("-%s-%s.zip", runtime.GOOS, runtime.GOARCH))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		lower := strings.ToLower(e.Name())
		if strings.HasPrefix(lower, "boundless-pack-") && strings.HasSuffix(lower, suffix) {
			return filepath.Join(distDir, e.Name())
		}
	}
	return ""
}

func isFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}
