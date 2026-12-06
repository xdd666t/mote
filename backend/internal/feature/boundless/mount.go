package boundless

import (
	"context"
	"strings"
)

// AutoInstall 零表单一键安装无界模块：优先复用本机已构建包，否则自动拉取 GitHub 最新正式扩展包。
func (r *Runtime) AutoInstall(ctx context.Context) (StatusSnapshot, error) {
	if detected := DetectLocalBoundless(); detected.Found {
		if detected.Kind == "zip" {
			return r.InstallArchive(ctx, detected.SourcePath, "")
		}
		return r.MountLocal(ctx, detected.SourcePath)
	}
	asset, err := resolveLatestReleaseAsset(ctx, r.rawHTTPClient(), r.resolveMirrorPrefix())
	if err != nil {
		return r.Snapshot(), err
	}
	return r.InstallArchive(ctx, asset.DownloadURL, asset.SHA256)
}

func (r *Runtime) MountLocal(ctx context.Context, localDir string) (StatusSnapshot, error) {
	layout, err := resolvePackLayout(localDir)
	if err != nil {
		return r.Snapshot(), err
	}
	r.mu.Lock()
	r.stopProcLocked()
	preservePins := r.cfg.Installed && r.cfg.Mode == ModeLocalDir && strings.EqualFold(r.cfg.SourcePath, layout.RootDir) && r.cfg.InstallID != ""
	r.cfg.Installed = true
	r.cfg.Mode = ModeLocalDir
	if !preservePins {
		r.cfg.InstallID = randomBoundlessToken()[:16]
		r.cfg.SyncedPinInstallID = ""
	}
	r.cfg.SourcePath = layout.RootDir
	if layout.Version != "" {
		r.cfg.InstalledVersion = layout.Version
	}
	r.cfg.RemoteURL = ""
	r.cfg.RemoteToken = ""
	r.cfg.AutoStart = true
	r.lastError = ""
	saveErr := r.saveConfigLocked(ctx)
	r.mu.Unlock()
	if saveErr != nil {
		return r.Snapshot(), saveErr
	}
	return r.Start(ctx)
}

func (r *Runtime) MountRemote(ctx context.Context, rawURL, token string) (StatusSnapshot, error) {
	cleanURL := strings.TrimRight(strings.TrimSpace(rawURL), "/")
	rawManifest, hdr, err := fetchAndValidateManifest(ctx, r.rawHTTPClient(), cleanURL)
	if err != nil {
		return r.Snapshot(), err
	}

	normVer := normalizeSemver(hdr.Version)
	r.mu.Lock()
	r.stopProcLocked()
	preservePins := r.cfg.Installed && r.cfg.Mode == ModeRemoteURL && r.cfg.RemoteURL == cleanURL && r.cfg.InstallID != ""
	r.cfg.Installed = true
	r.cfg.Mode = ModeRemoteURL
	if !preservePins {
		r.cfg.InstallID = randomBoundlessToken()[:16]
		r.cfg.SyncedPinInstallID = ""
	}
	r.cfg.SourcePath = ""
	r.cfg.RemoteURL = cleanURL
	r.cfg.RemoteToken = strings.TrimSpace(token)
	r.cfg.AutoStart = true
	if normVer != "" {
		r.cfg.InstalledVersion = normVer
	}
	if len(r.cfg.EnabledWorkshops) == 0 {
		r.cfg.EnabledWorkshops = extractWorkshopIDs(hdr)
	}
	r.endpointURL = cleanURL
	r.sessionToken = strings.TrimSpace(token)
	r.manifestRaw = rawManifest
	r.version = normVer
	r.nativeBackend = hdr.Capabilities.NativeBackend
	r.lastError = ""
	r.update.CurrentVersion = normVer
	r.update.CanDirectUpgrade = false
	saveErr := r.saveConfigLocked(ctx)
	snap := r.snapshotLocked()
	r.mu.Unlock()

	if saveErr != nil {
		return snap, saveErr
	}
	r.emitSnapshot()
	return snap, nil
}

func (r *Runtime) InstallArchive(ctx context.Context, source, expectedSHA256 string) (StatusSnapshot, error) {
	r.opMu.Lock()
	defer r.opMu.Unlock()
	r.mu.Lock()
	alreadyInstalled := r.cfg.Installed
	r.mu.Unlock()
	return r.applyArchiveTransactionLocked(ctx, source, expectedSHA256, false, alreadyInstalled, "archive")
}
