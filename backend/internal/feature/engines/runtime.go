package engines

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/core/foundation"
	netutil "mote/backend/internal/core/http"
	"mote/backend/internal/core/jobs"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/platform"
	"mote/backend/internal/core/process"
)

const (
	enginesNamespace = "engines"
	customPathsKey   = "custom_paths"
)

type EngineHubSnapshot struct {
	PlatformKey    string                 `json:"platformKey"`
	EnginesDir     string                 `json:"enginesDir"`
	TotalDiskBytes int64                  `json:"totalDiskBytes"`
	ReadyCount     int                    `json:"readyCount"`
	TotalCount     int                    `json:"totalCount"`
	Engines        []EngineStatusSnapshot `json:"engines"`
	Models         []ModelStatusSnapshot  `json:"models"`
}

type Runtime struct {
	mu           sync.RWMutex
	paths        foundation.AppPaths
	store        *persistence.Store
	httpClient   *netutil.Client
	jobManager   *jobs.Manager
	logger       *logging.Logger
	mirrorFunc   func() string
	onBroadcast  func(topic string, payload any)
	customPaths  map[string]string
	installing   map[string]string // engineID -> jobID
	lastErrors   map[string]string
	cachedSnaps  map[string]EngineStatusSnapshot
	cachedModels []ModelStatusSnapshot
}

func NewRuntime(
	paths foundation.AppPaths,
	store *persistence.Store,
	httpClient *netutil.Client,
	jobManager *jobs.Manager,
	logger *logging.Logger,
	mirrorFunc func() string,
	onBroadcast func(topic string, payload any),
) *Runtime {
	r := &Runtime{
		paths:       paths,
		store:       store,
		httpClient:  httpClient,
		jobManager:  jobManager,
		logger:      logger,
		mirrorFunc:  mirrorFunc,
		onBroadcast: onBroadcast,
		customPaths: make(map[string]string),
		installing:  make(map[string]string),
		lastErrors:  make(map[string]string),
		cachedSnaps: make(map[string]EngineStatusSnapshot),
	}
	r.loadCustomPaths()
	r.Rescan()
	return r
}

func (r *Runtime) loadCustomPaths() {
	if r.store == nil {
		return
	}
	raw, ok, err := r.store.GetDocument(context.Background(), enginesNamespace, customPathsKey)
	if err != nil || !ok || strings.TrimSpace(raw) == "" {
		return
	}
	var m map[string]string
	if json.Unmarshal([]byte(raw), &m) == nil && m != nil {
		r.customPaths = m
	}
}

func (r *Runtime) saveCustomPaths(ctx context.Context) error {
	if r.store == nil {
		return nil
	}
	r.mu.RLock()
	raw, err := json.Marshal(r.customPaths)
	r.mu.RUnlock()
	if err != nil {
		return err
	}
	return r.store.PutDocument(ctx, enginesNamespace, customPathsKey, string(raw), time.Now().UnixMilli())
}

// Rescan 重新探测所有受管目录、自定义绑定路径与系统 PATH 中的开源引擎。
func (r *Runtime) Rescan() EngineHubSnapshot {
	platKey := platform.PlatformKey()
	next := make(map[string]EngineStatusSnapshot, len(BuiltinCatalog))

	r.mu.RLock()
	customCopy := make(map[string]string, len(r.customPaths))
	for k, v := range r.customPaths {
		customCopy[k] = v
	}
	installCopy := make(map[string]string, len(r.installing))
	for k, v := range r.installing {
		installCopy[k] = v
	}
	errCopy := make(map[string]string, len(r.lastErrors))
	for k, v := range r.lastErrors {
		errCopy[k] = v
	}
	r.mu.RUnlock()

	for _, spec := range BuiltinCatalog {
		snap := r.probeSingle(spec, platKey, customCopy[spec.ID], installCopy[spec.ID], errCopy[spec.ID])
		next[spec.ID] = snap
	}
	models := r.probeModelsLocked(installCopy, errCopy)

	r.mu.Lock()
	r.cachedSnaps = next
	r.cachedModels = models
	r.mu.Unlock()

	hubSnap := r.Snapshot()
	if r.onBroadcast != nil {
		r.onBroadcast("engines.updated", hubSnap)
	}
	return hubSnap
}

func (r *Runtime) probeSingle(spec EngineSpec, platKey, customPath, installJobID, lastErr string) EngineStatusSnapshot {
	canAuto := (spec.GitHubRepo != "" && strings.TrimSpace(spec.AssetPatterns[platKey]) != "") ||
		strings.TrimSpace(spec.DirectURLs[platKey]) != ""
	if spec.Tier == "builtin" {
		return EngineStatusSnapshot{
			Spec:        spec,
			Status:      "builtin",
			Source:      "builtin",
			VersionText: "已内置",
		}
	}

	snap := EngineStatusSnapshot{
		Spec:           spec,
		Status:         "not_installed",
		InstallJobID:   installJobID,
		LastError:      lastErr,
		CanInstallAuto: canAuto,
	}
	if installJobID != "" {
		snap.Status = "installing"
		return snap
	}

	// 1. 优先检查自定义路径
	if trimmed := strings.TrimSpace(customPath); trimmed != "" {
		if info, err := os.Stat(trimmed); err == nil && !info.IsDir() {
			snap.Status = "ready"
			snap.Source = "custom_path"
			snap.BinaryPath = trimmed
			snap.VersionText = r.probeVersionQuick(trimmed, spec.HealthArgs)
			return snap
		}
	}

	// 2. 检查 Mote 托管目录
	managedDir := filepath.Join(r.paths.EnginesDir, spec.ID)
	if binPath := findBinaryInDir(managedDir, spec.BinaryNames); binPath != "" {
		snap.Status = "ready"
		snap.Source = "managed"
		snap.BinaryPath = binPath
		snap.DiskBytes = dirSizeBytes(managedDir)
		snap.VersionText = r.probeVersionQuick(binPath, spec.HealthArgs)
		snap.CanUninstall = true
		return snap
	}

	// 3. 探测系统 PATH 与常见安装目录（零下载直接复用）
	if sysPath := platform.FindExecutable(spec.BinaryNames, platform.EngineInstallHints(spec.ID)); sysPath != "" {
		snap.Status = "ready"
		snap.Source = "system_path"
		snap.BinaryPath = sysPath
		snap.VersionText = r.probeVersionQuick(sysPath, spec.HealthArgs)
		return snap
	}

	if lastErr != "" {
		snap.Status = "error"
	}
	return snap
}

func (r *Runtime) probeVersionQuick(binPath string, args []string) string {
	if len(args) == 0 {
		return "已就绪"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := process.RunOneShot(ctx, process.StartOptions{
		Name:       filepath.Base(binPath),
		Executable: binPath,
		Args:       args,
	})
	if err != nil && strings.TrimSpace(out) == "" {
		return "已就绪"
	}
	for _, line := range strings.Split(out, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			if len(trimmed) > 72 {
				return trimmed[:72] + "…"
			}
			return trimmed
		}
	}
	return "已就绪"
}

func (r *Runtime) Snapshot() EngineHubSnapshot {
	r.mu.RLock()
	defer r.mu.RUnlock()

	list := make([]EngineStatusSnapshot, 0, len(BuiltinCatalog))
	var totalBytes int64
	readyCount := 0
	for _, spec := range BuiltinCatalog {
		s, ok := r.cachedSnaps[spec.ID]
		if !ok {
			s = EngineStatusSnapshot{Spec: spec, Status: "not_installed"}
		}
		totalBytes += s.DiskBytes
		if s.Status == "ready" || s.Status == "builtin" {
			readyCount++
		}
		list = append(list, s)
	}
	modelsCopy := make([]ModelStatusSnapshot, len(r.cachedModels))
	copy(modelsCopy, r.cachedModels)
	for _, m := range modelsCopy {
		totalBytes += m.DiskBytes
	}
	return EngineHubSnapshot{
		PlatformKey:    platform.PlatformKey(),
		EnginesDir:     r.paths.EnginesDir,
		TotalDiskBytes: totalBytes,
		ReadyCount:     readyCount,
		TotalCount:     len(list),
		Engines:        list,
		Models:         modelsCopy,
	}
}

// ResolveBinary 返回某个引擎的当前可用可执行路径（供后台组合根注入到各工坊）。
func (r *Runtime) ResolveBinary(engineID string) (string, bool) {
	r.mu.RLock()
	snap, ok := r.cachedSnaps[engineID]
	r.mu.RUnlock()
	if ok && snap.Status == "ready" && snap.BinaryPath != "" {
		return snap.BinaryPath, true
	}
	return "", false
}

// BindCustomPath 将用户本机已有的外部可执行文件绑定到指定引擎。
func (r *Runtime) BindCustomPath(ctx context.Context, engineID, binaryPath string) (EngineHubSnapshot, error) {
	spec, found := findSpec(engineID)
	if !found {
		return r.Snapshot(), fmt.Errorf("未知引擎标识: %s", engineID)
	}
	trimmed := strings.TrimSpace(binaryPath)
	if trimmed != "" {
		info, err := os.Stat(trimmed)
		if err != nil || info.IsDir() {
			return r.Snapshot(), fmt.Errorf("指定的引擎可执行文件不存在: %s", trimmed)
		}
	}
	r.mu.Lock()
	if trimmed == "" {
		delete(r.customPaths, spec.ID)
	} else {
		r.customPaths[spec.ID] = trimmed
	}
	delete(r.lastErrors, spec.ID)
	r.mu.Unlock()

	if err := r.saveCustomPaths(ctx); err != nil {
		return r.Snapshot(), err
	}
	return r.Rescan(), nil
}

// Uninstall 仅安全移除 Mote 托管目录下的引擎文件，绝不触碰用户系统目录。
func (r *Runtime) Uninstall(engineID string) (EngineHubSnapshot, error) {
	spec, found := findSpec(engineID)
	if !found {
		return r.Snapshot(), fmt.Errorf("未知引擎标识: %s", engineID)
	}
	managedDir := filepath.Join(r.paths.EnginesDir, spec.ID)
	if err := os.RemoveAll(managedDir); err != nil {
		return r.Snapshot(), fmt.Errorf("清理受管引擎目录失败: %w", err)
	}
	r.mu.Lock()
	delete(r.lastErrors, spec.ID)
	r.mu.Unlock()
	if r.logger != nil {
		r.logger.Info("engines", "已卸载受管引擎 %s", spec.Name)
	}
	return r.Rescan(), nil
}

// Install 异步提交受管引擎一键拉取、SHA-256 校验（如上游提供摘要）、防爆解压与健康探针任务。
func (r *Runtime) Install(engineID string) (jobs.JobRecord, error) {
	spec, found := findSpec(engineID)
	if !found {
		return jobs.JobRecord{}, fmt.Errorf("未知引擎标识: %s", engineID)
	}
	platKey := platform.PlatformKey()
	pattern := strings.TrimSpace(spec.AssetPatterns[platKey])
	directURL := strings.TrimSpace(spec.DirectURLs[platKey])
	if (spec.GitHubRepo == "" || pattern == "") && directURL == "" {
		return jobs.JobRecord{}, fmt.Errorf("%s 暂未配置 %s 平台自动拉取源，请绑定本机已安装路径", spec.Name, platKey)
	}

	r.mu.Lock()
	if existingJob := r.installing[spec.ID]; existingJob != "" {
		r.mu.Unlock()
		return jobs.JobRecord{}, fmt.Errorf("%s 正在安装中", spec.Name)
	}
	r.mu.Unlock()

	jobRec := r.jobManager.Submit("engine.install", "安装引擎 · "+spec.Name, func(ctx context.Context, report jobs.Reporter) (string, error) {
		defer func() {
			r.mu.Lock()
			delete(r.installing, spec.ID)
			r.mu.Unlock()
			r.Rescan()
		}()

		var assetURL, assetName, expectedSHA string
		var err error
		if directURL != "" {
			assetURL = directURL
			assetName = filepath.Base(directURL)
			report(12, "准备官方直链安装源", assetName)
		} else {
			report(8, "解析官方最新版本", spec.GitHubRepo)
			assetURL, assetName, expectedSHA, err = r.resolveLatestGitHubAsset(ctx, spec.GitHubRepo, pattern)
			if err != nil {
				r.setLastError(spec.ID, err.Error())
				return "", err
			}
		}

		urls := buildCandidateURLs(assetURL, r.mirrorPrefix())
		tmpArchive := filepath.Join(r.paths.TempDir, fmt.Sprintf("%s-%d-%s", spec.ID, time.Now().Unix(), assetName))
		defer func() { _ = os.Remove(tmpArchive) }()

		report(15, "下载安装包", assetName)
		actualSHA, err := r.httpClient.DownloadFile(ctx, netutil.DownloadOptions{
			URLs:           urls,
			DestPath:       tmpArchive,
			ExpectedSHA256: expectedSHA,
			OnProgress: func(downloaded, total int64) {
				if total > 0 {
					pct := 15 + int(float64(downloaded)/float64(total)*65.0)
					report(pct, "下载中", fmt.Sprintf("%.1f / %.1f MB", float64(downloaded)/(1024*1024), float64(total)/(1024*1024)))
				}
			},
		})
		if err != nil {
			r.setLastError(spec.ID, err.Error())
			return "", err
		}
		if r.logger != nil {
			r.logger.Info("engines", "引擎 %s 下载完成 (SHA-256=%s)", spec.Name, actualSHA[:16]+"...")
		}

		report(84, "安全解压与落盘", "校验路径穿越与解压体积上限")
		stageDir := filepath.Join(r.paths.EnginesDir, spec.ID+".staging")
		_ = os.RemoveAll(stageDir)
		if mkErr := os.MkdirAll(stageDir, 0o755); mkErr != nil {
			r.setLastError(spec.ID, mkErr.Error())
			return "", mkErr
		}
		defer func() { _ = os.RemoveAll(stageDir) }()

		lowerName := strings.ToLower(assetName)
		switch {
		case strings.HasSuffix(lowerName, ".zip"):
			if err = netutil.SafeExtractZip(tmpArchive, stageDir); err != nil {
				r.setLastError(spec.ID, err.Error())
				return "", err
			}
		case strings.HasSuffix(lowerName, ".tar.gz") || strings.HasSuffix(lowerName, ".tgz"):
			if err = netutil.SafeExtractTarGz(tmpArchive, stageDir); err != nil {
				r.setLastError(spec.ID, err.Error())
				return "", err
			}
		case strings.HasSuffix(lowerName, ".tar.bz2") || strings.HasSuffix(lowerName, ".tbz2"):
			if err = netutil.SafeExtractTarBz2(tmpArchive, stageDir); err != nil {
				r.setLastError(spec.ID, err.Error())
				return "", err
			}
		default:
			rawBytes, readErr := os.ReadFile(tmpArchive)
			if readErr != nil {
				r.setLastError(spec.ID, readErr.Error())
				return "", readErr
			}
			destBin := filepath.Join(stageDir, assetName)
			if writeErr := persistence.AtomicWriteFile(destBin, rawBytes, 0o755); writeErr != nil {
				r.setLastError(spec.ID, writeErr.Error())
				return "", writeErr
			}
		}

		binPath := findBinaryInDir(stageDir, spec.BinaryNames)
		if binPath == "" {
			err = fmt.Errorf("安装包中未找到预期可执行文件 (%v)", spec.BinaryNames)
			r.setLastError(spec.ID, err.Error())
			return "", err
		}
		if strings.EqualFold(filepath.Base(binPath), "exiftool(-k).exe") {
			normalized := filepath.Join(filepath.Dir(binPath), "exiftool.exe")
			_ = os.Rename(binPath, normalized)
		}

		report(94, "原子切换目录", spec.ID)
		finalDir := filepath.Join(r.paths.EnginesDir, spec.ID)
		_ = os.RemoveAll(finalDir)
		if err = os.Rename(stageDir, finalDir); err != nil {
			r.setLastError(spec.ID, err.Error())
			return "", err
		}
		finalBin := findBinaryInDir(finalDir, spec.BinaryNames)
		r.setLastError(spec.ID, "")
		return finalBin, nil
	})

	r.mu.Lock()
	r.installing[spec.ID] = jobRec.ID
	r.mu.Unlock()
	r.Rescan()
	return jobRec, nil
}

func (r *Runtime) setLastError(engineID, msg string) {
	r.mu.Lock()
	if msg == "" {
		delete(r.lastErrors, engineID)
	} else {
		r.lastErrors[engineID] = msg
	}
	r.mu.Unlock()
}

func (r *Runtime) mirrorPrefix() string {
	if r.mirrorFunc != nil {
		return strings.TrimRight(strings.TrimSpace(r.mirrorFunc()), "/")
	}
	return ""
}

func buildCandidateURLs(officialURL, mirrorPrefix string) []string {
	if mirrorPrefix != "" {
		return []string{mirrorPrefix + "/" + officialURL, officialURL}
	}
	return []string{officialURL}
}

type ghReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Digest             string `json:"digest"`
}

type ghReleaseResp struct {
	TagName string           `json:"tag_name"`
	Assets  []ghReleaseAsset `json:"assets"`
}

func (r *Runtime) resolveLatestGitHubAsset(ctx context.Context, repo, pattern string) (downloadURL, assetName, sha256Hex string, err error) {
	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return "", "", "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Mote-Desktop-EngineHub/0.1")

	resp, err := r.httpClient.HTTPClient().Do(req)
	if err != nil {
		return "", "", "", fmt.Errorf("查询上游发布信息失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return "", "", "", fmt.Errorf("GitHub API 返回 HTTP %d (%s)", resp.StatusCode, repo)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return "", "", "", err
	}
	var release ghReleaseResp
	if err = json.Unmarshal(body, &release); err != nil {
		return "", "", "", err
	}

	needle := strings.ToLower(pattern)
	for _, asset := range release.Assets {
		if strings.Contains(strings.ToLower(asset.Name), needle) {
			digest := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(asset.Digest)), "sha256:")
			return asset.BrowserDownloadURL, asset.Name, digest, nil
		}
	}
	return "", "", "", errors.New("未在官方最新版本中找到匹配当前平台的二进制包")
}

func findSpec(id string) (EngineSpec, bool) {
	for _, s := range BuiltinCatalog {
		if s.ID == id {
			return s, true
		}
	}
	return EngineSpec{}, false
}

func findBinaryInDir(root string, names []string) string {
	if _, err := os.Stat(root); err != nil {
		return ""
	}
	lowerTargets := make(map[string]struct{}, len(names))
	for _, n := range names {
		lowerTargets[strings.ToLower(n)] = struct{}{}
	}
	var found string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || found != "" {
			return nil
		}
		if _, match := lowerTargets[strings.ToLower(d.Name())]; match {
			found = p
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

func dirSizeBytes(root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(_ string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, statErr := d.Info(); statErr == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}
