package webdav

import (
	"context"
	"strings"
	"time"
)

const (
	remoteNewerClockToleranceMs = 60_000
	startupSyncDelay            = 8 * time.Second
	periodicCheckInterval       = 30 * time.Minute
)

// detectNewerRemoteBackup 按水线文件名与 60s 时钟容差判定远端是否存在其他设备上传的新快照。
func detectNewerRemoteBackup(items []RemoteBackupItem, st persistedSyncState, remoteDir string) *RemoteNotice {
	if len(items) == 0 {
		return nil
	}
	latest := items[0]
	if latest.FileName == "" {
		return nil
	}
	if latest.FileName == st.LastUploadFileName ||
		latest.FileName == st.LastRestoreFileName ||
		latest.FileName == st.DismissedRemoteFileName {
		return nil
	}
	remoteTs := latest.CreatedAt
	if remoteTs == 0 {
		remoteTs = latest.LastModified
	}
	if remoteTs <= 0 {
		return nil
	}
	localKnownTs := st.LastSyncAt
	if st.LastRestoreAt > localKnownTs {
		localKnownTs = st.LastRestoreAt
	}
	if localKnownTs > 0 && remoteTs <= localKnownTs+remoteNewerClockToleranceMs {
		return nil
	}
	return &RemoteNotice{
		FileName:  latest.FileName,
		CreatedAt: remoteTs,
		SizeBytes: latest.SizeBytes,
		Encrypted: latest.Encrypted,
		RemoteDir: remoteDir,
	}
}

func (r *Runtime) startScheduler() {
	r.bgWG.Add(1)
	go func() {
		defer r.bgWG.Done()
		startupTimer := time.NewTimer(startupSyncDelay)
		select {
		case <-r.bgCtx.Done():
			startupTimer.Stop()
			return
		case <-startupTimer.C:
			r.runStartupSyncCycle(r.bgCtx)
		}

		ticker := time.NewTicker(periodicCheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-r.bgCtx.Done():
				return
			case <-ticker.C:
				_ = r.runAutoBackupIfDue(r.bgCtx, time.Now())
			}
		}
	}()
}

func (r *Runtime) canRunBackgroundSync() (persistedConfig, string, string, persistedSyncState, bool) {
	r.mu.RLock()
	cfg := r.config
	pass := r.openVaultSecret(r.secrets.PasswordSealed)
	syncPass := r.openVaultSecret(r.secrets.SyncPassphraseSealed)
	st := r.syncState
	r.mu.RUnlock()

	if !cfg.Enabled || strings.TrimSpace(cfg.URL) == "" || strings.TrimSpace(cfg.Username) == "" || strings.TrimSpace(pass) == "" {
		return cfg, "", "", st, false
	}
	return cfg, pass, syncPass, st, true
}

func (r *Runtime) runStartupSyncCycle(ctx context.Context) {
	cfg, pass, _, st, ok := r.canRunBackgroundSync()
	if !ok {
		return
	}
	if !r.beginOperation("listing") {
		return
	}
	checkCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	items, _, effDir, err := r.listBackupsInternal(checkCtx, cfg, pass)
	cancel()
	if err == nil {
		notice := detectNewerRemoteBackup(items, st, effDir)
		r.mu.Lock()
		r.remoteNotice = notice
		r.mu.Unlock()
		r.endOperation()
		if notice != nil {
			return
		}
	} else {
		r.endOperation()
	}

	_ = r.runAutoBackupIfDue(ctx, time.Now())
}

func (r *Runtime) runAutoBackupIfDue(ctx context.Context, now time.Time) bool {
	cfg, _, syncPass, st, ok := r.canRunBackgroundSync()
	if !ok || !cfg.AutoSync || strings.TrimSpace(syncPass) == "" {
		return false
	}
	intervalMs := int64(cfg.IntervalHours) * 60 * 60 * 1000
	if intervalMs <= 0 {
		intervalMs = 24 * 60 * 60 * 1000
	}
	if st.LastSyncAt > 0 && now.UnixMilli()-st.LastSyncAt < intervalMs {
		return false
	}
	if !r.beginOperation("uploading") {
		return false
	}
	defer r.endOperation()

	upCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	res, err := r.uploadInternal(upCtx, false, now)
	return err == nil && !res.Skipped
}

// Shutdown 优雅中止后台 WebDAV 巡检协程并等待当前任务收口。
func (r *Runtime) Shutdown(ctx context.Context) error {
	r.shutdownOnce.Do(func() {
		r.bgCancel()
		done := make(chan struct{})
		go func() {
			r.bgWG.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-ctx.Done():
		}
		if r.client != nil && r.client.httpClient != nil {
			r.client.httpClient.CloseIdleConnections()
		}
	})
	return nil
}
