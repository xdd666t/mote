package boundless

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// SetMirrorPrefixProvider 注入来自全局设置的下载镜像前缀提供器（保持与 feature/settings 零耦合）。
func (r *Runtime) SetMirrorPrefixProvider(fn func() string) {
	r.mu.Lock()
	r.mirrorPrefixFn = fn
	r.mu.Unlock()
}

func (r *Runtime) resolveMirrorPrefix() string {
	r.mu.Lock()
	fn := r.mirrorPrefixFn
	r.mu.Unlock()
	if fn == nil {
		return ""
	}
	return strings.TrimRight(strings.TrimSpace(fn()), "/")
}

func (r *Runtime) currentVersionLocked() string {
	if v := normalizeSemver(r.version); v != "" {
		return v
	}
	if v := normalizeSemver(r.cfg.InstalledVersion); v != "" {
		return v
	}
	dir := r.cfg.SourcePath
	if r.cfg.Mode == ModeManaged && dir == "" {
		dir = r.managedDir
	}
	if dir != "" {
		if layout, err := resolvePackLayout(dir); err == nil && layout.Version != "" {
			return layout.Version
		}
	}
	return ""
}

// CheckUpdate 检查无界模块是否有可用新版本：
// - managed: 查询 GitHub 最新发行版并按 semver 比对；
// - local-dir: 优先检查本地目录 pack.json 是否已重新构建更高版本，同时检查远程 GitHub 最新版；
// - remote-url: 探测远端 /boundless/manifest.json 版本变化。
func (r *Runtime) CheckUpdate(ctx context.Context, manual bool) (StatusSnapshot, error) {
	r.mu.Lock()
	if r.update.Phase == UpdatePhaseDownloading || r.update.Phase == UpdatePhaseVerifying || r.update.Phase == UpdatePhaseApplying {
		snap := r.snapshotLocked()
		r.mu.Unlock()
		return snap, nil
	}
	cfg := r.cfg
	currentVer := r.currentVersionLocked()
	prevUpdate := r.update
	if manual {
		r.update.Phase = UpdatePhaseChecking
		r.update.CurrentVersion = currentVer
		r.update.Error = ""
		r.update.Message = "正在检查无界更新..."
	}
	r.mu.Unlock()
	if manual {
		r.emitSnapshot()
	}

	nowMs := time.Now().UnixMilli()

	// 1. 远程 URL 模式：重新读取远端清单比对版本
	if cfg.Installed && cfg.Mode == ModeRemoteURL {
		rawManifest, hdr, err := fetchAndValidateManifest(ctx, r.rawHTTPClient(), cfg.RemoteURL)
		if err != nil {
			return r.finishCheckError(prevUpdate, manual, err)
		}
		latestVer := normalizeSemver(hdr.Version)
		hasNew := currentVer != "" && latestVer != "" && compareSemver(currentVer, latestVer) < 0
		r.mu.Lock()
		r.manifestRaw = rawManifest
		r.version = latestVer
		r.nativeBackend = hdr.Capabilities.NativeBackend
		if latestVer != "" {
			r.cfg.InstalledVersion = latestVer
			_ = r.saveConfigLocked(ctx)
		}
		r.update = UpdateStatus{
			Phase:            UpdatePhaseIdle,
			CurrentVersion:   latestVer,
			LatestVersion:    latestVer,
			HasUpdate:        false,
			CanDirectUpgrade: false,
			UpdateSource:     "remote",
			SkippedVersion:   cfg.SkippedVersion,
			CheckedAt:        nowMs,
			Message:          remoteCheckMessage(hasNew, latestVer),
		}
		snap := r.snapshotLocked()
		r.mu.Unlock()
		r.emitSnapshot()
		return snap, nil
	}

	// 2. 本地目录模式：优先检测磁盘 pack.json 是否已有比当前运行中更新的本地构建
	if cfg.Installed && cfg.Mode == ModeLocalDir && strings.TrimSpace(cfg.SourcePath) != "" {
		if layout, err := resolvePackLayout(cfg.SourcePath); err == nil {
			diskVer := normalizeSemver(layout.Version)
			if diskVer != "" && currentVer != "" && compareSemver(currentVer, diskVer) < 0 {
				r.mu.Lock()
				r.cachedRelease = nil
				r.update = UpdateStatus{
					Phase:            UpdatePhaseAvailable,
					CurrentVersion:   currentVer,
					LatestVersion:    diskVer,
					HasUpdate:        true,
					CanDirectUpgrade: true,
					UpdateSource:     "local-rebuild",
					SkippedVersion:   cfg.SkippedVersion,
					CheckedAt:        nowMs,
					Message:          fmt.Sprintf("检测到本地目录已构建新版本 v%s，可立即重载升级", diskVer),
				}
				snap := r.snapshotLocked()
				r.mu.Unlock()
				r.emitSnapshot()
				return snap, nil
			}
		}
	}

	// 3. 查询 GitHub 最新发行版（支持下载镜像前缀与 API 限流重定向回退）
	asset, err := resolveLatestReleaseAsset(ctx, r.rawHTTPClient(), r.resolveMirrorPrefix())
	if err != nil {
		return r.finishCheckError(prevUpdate, manual, err)
	}

	latestVer := normalizeSemver(asset.Version)
	if latestVer == "" {
		latestVer = normalizeSemver(asset.TagName)
	}
	hasUpdate := cfg.Installed && latestVer != "" && (currentVer == "" || compareSemver(currentVer, latestVer) < 0)
	skipped := normalizeSemver(cfg.SkippedVersion)
	isSkipped := !manual && hasUpdate && skipped != "" && compareSemver(latestVer, skipped) <= 0

	nextStatus := UpdateStatus{
		Phase:            UpdatePhaseIdle,
		CurrentVersion:   currentVer,
		LatestVersion:    latestVer,
		HasUpdate:        hasUpdate,
		CanDirectUpgrade: cfg.Mode == ModeManaged || !cfg.Installed,
		UpdateSource:     "github",
		ReleaseNotes:     asset.ReleaseNotes,
		ReleaseURL:       asset.ReleaseURL,
		PublishedAt:      asset.PublishedAt,
		AssetSizeBytes:   asset.SizeBytes,
		SkippedVersion:   skipped,
		CheckedAt:        nowMs,
	}
	switch {
	case hasUpdate && !isSkipped:
		nextStatus.Phase = UpdatePhaseAvailable
		nextStatus.Message = fmt.Sprintf("发现无界新版本 v%s", latestVer)
	case hasUpdate && isSkipped:
		nextStatus.Phase = UpdatePhaseIdle
		nextStatus.Message = fmt.Sprintf("已跳过无界 v%s 更新", latestVer)
	default:
		nextStatus.Phase = UpdatePhaseIdle
		if currentVer != "" {
			nextStatus.Message = fmt.Sprintf("无界扩展已是最新版本 (v%s)", currentVer)
		} else {
			nextStatus.Message = fmt.Sprintf("最新发行版为 v%s", latestVer)
		}
	}

	r.mu.Lock()
	copiedAsset := asset
	r.cachedRelease = &copiedAsset
	r.cachedReleaseAt = time.Now()
	r.update = nextStatus
	snap := r.snapshotLocked()
	r.mu.Unlock()
	r.emitSnapshot()
	return snap, nil
}

func remoteCheckMessage(upgraded bool, ver string) string {
	if upgraded && ver != "" {
		return fmt.Sprintf("远程无界服务已同步至 v%s", ver)
	}
	if ver != "" {
		return fmt.Sprintf("远程无界服务当前版本 v%s", ver)
	}
	return "已刷新远程无界清单"
}

func (r *Runtime) finishCheckError(prev UpdateStatus, manual bool, err error) (StatusSnapshot, error) {
	r.mu.Lock()
	if manual {
		r.update = prev
		r.update.Phase = UpdatePhaseFailed
		r.update.Error = err.Error()
		r.update.Message = "检查无界更新失败"
		r.update.CheckedAt = time.Now().UnixMilli()
	} else {
		r.update = prev
	}
	snap := r.snapshotLocked()
	r.mu.Unlock()
	if manual {
		r.emitSnapshot()
		return snap, err
	}
	return snap, nil
}

// SkipUpdateVersion 持久化跳过指定版本号，避免启动后台静默检查反复提醒同一版本。
func (r *Runtime) SkipUpdateVersion(ctx context.Context, version string) (StatusSnapshot, error) {
	norm := normalizeSemver(version)
	r.mu.Lock()
	r.cfg.SkippedVersion = norm
	r.update.SkippedVersion = norm
	if norm != "" && r.update.LatestVersion != "" && compareSemver(r.update.LatestVersion, norm) <= 0 {
		r.update.Phase = UpdatePhaseIdle
		r.update.Message = fmt.Sprintf("已跳过无界 v%s 更新", norm)
	}
	err := r.saveConfigLocked(ctx)
	snap := r.snapshotLocked()
	r.mu.Unlock()
	if err != nil {
		return snap, err
	}
	r.emitSnapshot()
	return snap, nil
}

// Upgrade 执行无界模块升级：
// 1. 先检查活跃任务守卫（无 force 时不中断运行中的 FFmpeg/OCR 等任务）；
// 2. 在旧版继续运行的零停机状态下下载、SHA-256 校验、安全解压至 staging 并运行 --smoke-verify；
// 3. 事务备份旧目录并切换新目录，启动后验证 Manifest v1 协议；任何失败均自动回滚并恢复旧版服务；
// 4. 全程保留 InstallID / SyncedPinInstallID / EnabledWorkshops，绝不清空用户侧栏固定与本地数据。
func (r *Runtime) Upgrade(ctx context.Context, opts UpgradeOptions) (StatusSnapshot, error) {
	r.opMu.Lock()
	defer r.opMu.Unlock()

	r.mu.Lock()
	cfg := r.cfg
	currentVer := r.currentVersionLocked()
	cached := r.cachedRelease
	cachedFresh := cached != nil && time.Since(r.cachedReleaseAt) < 10*time.Minute
	r.mu.Unlock()

	// 分支 A：指定了离线 .zip 或自定义 URL 升级
	if strings.TrimSpace(opts.Source) != "" {
		return r.applyArchiveTransactionLocked(ctx, opts.Source, opts.ExpectedSHA256, opts.Force, true, "archive")
	}

	if !cfg.Installed || cfg.Mode == ModeUninstalled {
		return r.Snapshot(), fmt.Errorf("尚未安装无界模块，请先执行安装")
	}

	// 分支 B：远程 URL 模式，直接刷新清单同步版本
	if cfg.Mode == ModeRemoteURL {
		return r.CheckUpdate(ctx, true)
	}

	// 分支 C：本地目录模式且未要求切为托管包 -> 热重载本地最新构建
	if cfg.Mode == ModeLocalDir && !opts.SwitchToManaged {
		if !opts.Force && r.HasActiveWork() {
			return r.Snapshot(), fmt.Errorf("%s: 无界扩展当前有正在运行的后台任务，请等待任务完成或确认强制升级", ErrCodeActiveJobs)
		}
		r.setUpdateProgress(UpdatePhaseApplying, 0, 0, 0, "正在重载本地无界新版本...")
		snap, err := r.Start(ctx)
		if err != nil {
			r.setUpdateFailure("重载本地无界版本失败", err)
			return r.Snapshot(), err
		}
		r.markUpgradeComplete(snap.Version, "local-rebuild")
		return r.Snapshot(), nil
	}

	// 分支 D：托管模式（或本地模式显式切换为托管模式）从 GitHub Releases 升级
	var asset releaseAssetInfo
	if cachedFresh && cached.DownloadURL != "" {
		asset = *cached
	} else {
		r.setUpdateProgress(UpdatePhaseChecking, 0, 0, 0, "正在获取无界最新发行版信息...")
		resolved, err := resolveLatestReleaseAsset(ctx, r.rawHTTPClient(), r.resolveMirrorPrefix())
		if err != nil {
			r.setUpdateFailure("获取无界最新版本失败", err)
			return r.Snapshot(), err
		}
		asset = resolved
	}

	latestVer := normalizeSemver(asset.Version)
	if !opts.Force && cfg.Mode == ModeManaged && currentVer != "" && latestVer != "" && compareSemver(currentVer, latestVer) >= 0 {
		r.mu.Lock()
		r.update.Phase = UpdatePhaseIdle
		r.update.HasUpdate = false
		r.update.CurrentVersion = currentVer
		r.update.LatestVersion = latestVer
		r.update.Error = ""
		r.update.Message = fmt.Sprintf("无界扩展已是最新版本 (v%s)", currentVer)
		snap := r.snapshotLocked()
		r.mu.Unlock()
		r.emitSnapshot()
		return snap, nil
	}

	return r.applyArchiveTransactionLocked(ctx, asset.DownloadURL, asset.SHA256, opts.Force, true, "github")
}

// applyArchiveTransactionLocked 统一执行受管扩展包的首次安装或事务升级（由调用方持有 r.opMu）。
func (r *Runtime) applyArchiveTransactionLocked(
	ctx context.Context,
	source string,
	expectedSHA256 string,
	force bool,
	isUpgrade bool,
	updateSource string,
) (StatusSnapshot, error) {
	r.mu.Lock()
	wasInstalled := r.cfg.Installed
	prevCfg := r.cfg
	prevVersion := r.currentVersionLocked()
	prevManifest := append(json.RawMessage(nil), r.manifestRaw...)
	managedDir := r.managedDir
	r.mu.Unlock()

	preserveUserState := isUpgrade && wasInstalled
	if preserveUserState && !force && r.HasActiveWork() {
		return r.Snapshot(), fmt.Errorf("%s: 无界扩展当前有正在运行的后台任务，请等待任务完成或确认强制升级", ErrCodeActiveJobs)
	}

	stageDir := managedStagingDir(managedDir)
	defer os.RemoveAll(stageDir)

	// 1. 零停机阶段：在旧版本保持运行的同时下载、校验并安全解压到 staging 目录
	r.setUpdateProgress(UpdatePhaseDownloading, 0, 0, 0, "正在下载并校验无界扩展包...")
	lastEmitPct := -1
	lastEmitAt := time.Time{}
	onProgress := func(downloaded, total int64) {
		pct := 0
		if total > 0 {
			pct = int((downloaded * 100) / total)
			if pct > 100 {
				pct = 100
			}
		}
		now := time.Now()
		if pct == lastEmitPct && now.Sub(lastEmitAt) < 150*time.Millisecond {
			return
		}
		if pct-lastEmitPct < 2 && pct < 100 && now.Sub(lastEmitAt) < 150*time.Millisecond {
			return
		}
		lastEmitPct = pct
		lastEmitAt = now
		r.setUpdateProgress(UpdatePhaseDownloading, pct, downloaded, total, "正在下载无界扩展包...")
	}

	stagedLayout, err := stageArchiveToDir(
		ctx,
		r.httpClient,
		source,
		expectedSHA256,
		r.resolveMirrorPrefix(),
		stageDir,
		r.paths.TempDir,
		onProgress,
	)
	if err != nil {
		r.setUpdateFailure("下载或解压无界扩展包失败", err)
		return r.Snapshot(), err
	}

	// 2. 切换前冒烟自检（不触碰正在运行的旧进程与旧目录）
	r.setUpdateProgress(UpdatePhaseVerifying, 100, 0, 0, "正在校验新版本运行态...")
	verifyFn := r.smokeVerifyFn
	if verifyFn == nil {
		verifyFn = smokeVerifyPack
	}
	if err := verifyFn(ctx, stagedLayout, r.paths.TempDir); err != nil {
		r.setUpdateFailure("新版本自检未通过", err)
		return r.Snapshot(), err
	}

	// 3. 停旧进程 + 事务备份并原子切换目录
	r.setUpdateProgress(UpdatePhaseApplying, 100, 0, 0, "正在切换无界新版本...")
	r.mu.Lock()
	r.stopProcLocked()
	r.mu.Unlock()

	hadBackup, swapErr := swapManagedDirWithBackup(stageDir, managedDir)
	if swapErr != nil {
		if preserveUserState {
			_, _ = r.Start(ctx)
		}
		r.setUpdateFailure("切换无界扩展包目录失败", swapErr)
		return r.Snapshot(), swapErr
	}

	finalLayout, layoutErr := resolvePackLayout(managedDir)
	if layoutErr != nil {
		r.rollbackManagedUpgrade(ctx, prevCfg, hadBackup, preserveUserState)
		r.setUpdateFailure("新版本目录结构无效，已自动回滚", layoutErr)
		return r.Snapshot(), fmt.Errorf("升级失败并已回滚: %w", layoutErr)
	}

	r.mu.Lock()
	r.cfg.Installed = true
	r.cfg.Mode = ModeManaged
	if !preserveUserState || strings.TrimSpace(r.cfg.InstallID) == "" {
		r.cfg.InstallID = randomBoundlessToken()[:16]
		r.cfg.SyncedPinInstallID = ""
	}
	r.cfg.SourcePath = finalLayout.RootDir
	r.cfg.RemoteURL = ""
	r.cfg.RemoteToken = ""
	r.cfg.AutoStart = true
	if finalLayout.Version != "" {
		r.cfg.InstalledVersion = finalLayout.Version
	}
	r.lastError = ""
	saveErr := r.saveConfigLocked(ctx)
	r.mu.Unlock()
	if saveErr != nil {
		r.rollbackManagedUpgrade(ctx, prevCfg, hadBackup, preserveUserState)
		r.setUpdateFailure("保存无界配置失败，已自动回滚", saveErr)
		return r.Snapshot(), saveErr
	}

	// 4. 拉起新版本并校验 Manifest v1；任何异常立即回滚至 .backup 并重启旧版
	snap, startErr := r.Start(ctx)
	if startErr != nil {
		r.rollbackManagedUpgrade(ctx, prevCfg, hadBackup, preserveUserState)
		msg := "新版本启动失败"
		if preserveUserState && prevVersion != "" {
			msg = fmt.Sprintf("升级失败，已自动回滚至 v%s", prevVersion)
		} else if preserveUserState {
			msg = "升级失败，已自动回滚至原版本"
		}
		r.setUpdateFailure(msg, startErr)
		return r.Snapshot(), fmt.Errorf("%s: %w", msg, startErr)
	}

	// 5. 升级成功：清理旧备份、平滑合并新增扩展功能并广播最终态
	if hadBackup {
		_ = os.RemoveAll(managedBackupDir(managedDir))
	}
	r.mergeWorkshopsAfterUpgrade(ctx, prevCfg.EnabledWorkshops, prevManifest)
	r.markUpgradeComplete(snap.Version, updateSource)
	if r.logger != nil {
		if preserveUserState {
			r.logger.Info("boundless", "无界模块已升级完成 (v%s -> v%s)", prevVersion, snap.Version)
		} else {
			r.logger.Info("boundless", "无界模块已安装并启动 (v%s)", snap.Version)
		}
	}
	return r.Snapshot(), nil
}

func (r *Runtime) rollbackManagedUpgrade(ctx context.Context, prevCfg ConfigState, hadBackup bool, restartPrev bool) {
	r.mu.Lock()
	r.stopProcLocked()
	managedDir := r.managedDir
	r.mu.Unlock()

	if hadBackup {
		_ = restoreManagedDirBackup(managedDir)
	} else {
		_ = os.RemoveAll(managedDir)
	}

	r.mu.Lock()
	r.cfg = prevCfg
	_ = r.saveConfigLocked(ctx)
	r.mu.Unlock()

	if restartPrev && prevCfg.Installed && prevCfg.Mode != ModeUninstalled {
		rollbackCtx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		_, _ = r.Start(rollbackCtx)
	}
}

// mergeWorkshopsAfterUpgrade 在升级后保留用户既有扩展功能开关；若升级前用户启用了全部旧功能，则自动纳入新版本新增的功能。
func (r *Runtime) mergeWorkshopsAfterUpgrade(ctx context.Context, prevEnabled []string, prevManifestRaw []byte) {
	if len(prevEnabled) == 0 || len(prevManifestRaw) == 0 {
		return
	}
	var prevHdr, curHdr manifestHeader
	if json.Unmarshal(prevManifestRaw, &prevHdr) != nil {
		return
	}
	r.mu.Lock()
	curRaw := append([]byte(nil), r.manifestRaw...)
	r.mu.Unlock()
	if json.Unmarshal(curRaw, &curHdr) != nil {
		return
	}

	prevIDs := extractWorkshopIDs(prevHdr)
	curIDs := extractWorkshopIDs(curHdr)
	if len(curIDs) == 0 {
		return
	}
	enabledSet := make(map[string]bool, len(prevEnabled))
	for _, id := range prevEnabled {
		enabledSet[id] = true
	}
	allPrevEnabled := len(prevIDs) > 0
	for _, id := range prevIDs {
		if !enabledSet[id] {
			allPrevEnabled = false
			break
		}
	}
	prevKnown := make(map[string]bool, len(prevIDs))
	for _, id := range prevIDs {
		prevKnown[id] = true
	}

	merged := make([]string, 0, len(curIDs))
	for _, id := range curIDs {
		if enabledSet[id] || (allPrevEnabled && !prevKnown[id]) {
			merged = append(merged, id)
		}
	}
	if len(merged) == 0 {
		merged = curIDs
	}

	r.mu.Lock()
	r.cfg.EnabledWorkshops = merged
	_ = r.saveConfigLocked(ctx)
	r.mu.Unlock()
}

func (r *Runtime) setUpdateProgress(phase string, pct int, downloaded, total int64, msg string) {
	r.mu.Lock()
	r.update.Phase = phase
	r.update.ProgressPercent = pct
	r.update.DownloadedBytes = downloaded
	r.update.TotalBytes = total
	r.update.Error = ""
	r.update.Message = msg
	r.mu.Unlock()
	r.emitSnapshot()
}

func (r *Runtime) setUpdateFailure(msg string, err error) {
	r.mu.Lock()
	r.update.Phase = UpdatePhaseFailed
	r.update.ProgressPercent = 0
	r.update.DownloadedBytes = 0
	r.update.TotalBytes = 0
	r.update.Message = msg
	if err != nil {
		r.update.Error = err.Error()
	}
	r.mu.Unlock()
	r.emitSnapshot()
}

func (r *Runtime) markUpgradeComplete(newVersion, source string) {
	norm := normalizeSemver(newVersion)
	r.mu.Lock()
	if norm != "" {
		r.cfg.InstalledVersion = norm
		if r.cfg.SkippedVersion != "" && compareSemver(r.cfg.SkippedVersion, norm) <= 0 {
			r.cfg.SkippedVersion = ""
		}
		_ = r.saveConfigLocked(context.Background())
	}
	r.cachedRelease = nil
	r.update = UpdateStatus{
		Phase:            UpdatePhaseIdle,
		CurrentVersion:   norm,
		LatestVersion:    norm,
		HasUpdate:        false,
		CanDirectUpgrade: r.cfg.Mode == ModeManaged,
		UpdateSource:     source,
		SkippedVersion:   r.cfg.SkippedVersion,
		CheckedAt:        time.Now().UnixMilli(),
		Message:          fmt.Sprintf("已更新至无界 v%s", norm),
	}
	r.mu.Unlock()
	r.emitSnapshot()
}
