package boundless

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/core/foundation"
	netutil "mote/backend/internal/core/http"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/process"
)

// Runtime 负责 Mote 对无界（Boundless）外部模块的发现、安装、托管启停与彻底卸载。
type Runtime struct {
	mu          sync.Mutex
	paths       foundation.AppPaths
	store       *persistence.Store
	httpClient  *netutil.Client
	logger      *logging.Logger
	onBroadcast func(topic string, payload any)

	managedDir    string
	cfg           ConfigState
	proc          *process.ManagedProcess
	endpointURL   string
	sessionToken  string
	manifestRaw   json.RawMessage
	version       string
	nativeBackend bool
	lastError     string
	shuttingDown  bool
}

func NewRuntime(
	paths foundation.AppPaths,
	store *persistence.Store,
	httpClient *netutil.Client,
	logger *logging.Logger,
	onBroadcast func(topic string, payload any),
) *Runtime {
	r := &Runtime{
		paths:       paths,
		store:       store,
		httpClient:  httpClient,
		logger:      logger,
		onBroadcast: onBroadcast,
		managedDir:  filepath.Join(paths.DataDir, "modules", "boundless"),
		cfg: ConfigState{
			Installed: false,
			Mode:      ModeUninstalled,
			AutoStart: true,
		},
	}
	r.loadConfig()
	return r
}

func (r *Runtime) loadConfig() {
	if r.store == nil {
		return
	}
	raw, ok, err := r.store.GetDocument(context.Background(), boundlessNamespace, boundlessConfigKey)
	if err != nil || !ok || strings.TrimSpace(raw) == "" {
		return
	}
	var loaded ConfigState
	if json.Unmarshal([]byte(raw), &loaded) == nil {
		if loaded.Mode == "" {
			loaded.Mode = ModeUninstalled
		}
		needsSave := false
		if loaded.Installed && strings.TrimSpace(loaded.InstallID) == "" {
			// 旧版本升级迁入：赋予一次性安装 ID，确保曾内置固化的旧侧栏记录被重置为默认不固定。
			loaded.InstallID = randomBoundlessToken()[:16]
			needsSave = true
		}
		r.cfg = loaded
		if needsSave {
			_ = r.saveConfigLocked(context.Background())
		}
	}
}

func (r *Runtime) saveConfigLocked(ctx context.Context) error {
	if r.store == nil {
		return nil
	}
	raw, err := json.Marshal(r.cfg)
	if err != nil {
		return err
	}
	return r.store.PutDocument(ctx, boundlessNamespace, boundlessConfigKey, string(raw), time.Now().UnixMilli())
}

// StartAsyncIfInstalled 在宿主启动后异步拉起已安装的 Boundless 模块，不阻塞主窗口冷启。
func (r *Runtime) StartAsyncIfInstalled() {
	r.mu.Lock()
	shouldStart := r.cfg.Installed && r.cfg.AutoStart && r.cfg.Mode != ModeUninstalled
	r.mu.Unlock()
	if !shouldStart {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := r.Start(ctx); err != nil && r.logger != nil {
			r.logger.Warn("boundless", "自动挂载无界模块失败: %v", err)
		}
	}()
}

func (r *Runtime) Snapshot() StatusSnapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.snapshotLocked()
}

func (r *Runtime) snapshotLocked() StatusSnapshot {
	running := false
	switch r.cfg.Mode {
	case ModeManaged, ModeLocalDir:
		running = r.proc != nil && r.proc.IsRunning() && r.endpointURL != ""
	case ModeRemoteURL:
		running = r.endpointURL != "" && len(r.manifestRaw) > 0
	}
	enabledCopy := make([]string, len(r.cfg.EnabledWorkshops))
	copy(enabledCopy, r.cfg.EnabledWorkshops)
	var manifestCopy json.RawMessage
	if len(r.manifestRaw) > 0 {
		manifestCopy = append(json.RawMessage(nil), r.manifestRaw...)
	}
	return StatusSnapshot{
		Installed:            r.cfg.Installed,
		Running:              running,
		Mode:                 r.cfg.Mode,
		InstallID:            r.cfg.InstallID,
		NeedsInitialPinReset: r.cfg.Installed && r.cfg.InstallID != "" && r.cfg.SyncedPinInstallID != r.cfg.InstallID,
		SourcePath:           r.cfg.SourcePath,
		EndpointURL:      r.endpointURL,
		SessionToken:     r.sessionToken,
		Version:          r.version,
		NativeBackend:    r.nativeBackend,
		EnabledWorkshops: enabledCopy,
		Manifest:         manifestCopy,
		LastError:        r.lastError,
		ManagedDir:       r.managedDir,
	}
}

func (r *Runtime) emitSnapshot() {
	if r.onBroadcast != nil {
		r.onBroadcast("boundless.updated", r.Snapshot())
	}
}

// AutoInstall 零表单一键安装无界模块：优先复用本机已构建包，否则自动拉取 GitHub 最新正式扩展包。
func (r *Runtime) AutoInstall(ctx context.Context) (StatusSnapshot, error) {
	if detected := DetectLocalBoundless(); detected.Found {
		if detected.Kind == "zip" {
			return r.InstallArchive(ctx, detected.SourcePath, "")
		}
		return r.MountLocal(ctx, detected.SourcePath)
	}
	asset, err := resolveLatestReleaseAsset(ctx, r.rawHTTPClient())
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
	r.cfg.Installed = true
	r.cfg.Mode = ModeLocalDir
	r.cfg.InstallID = randomBoundlessToken()[:16]
	r.cfg.SyncedPinInstallID = ""
	r.cfg.SourcePath = layout.RootDir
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

	r.mu.Lock()
	r.stopProcLocked()
	r.cfg.Installed = true
	r.cfg.Mode = ModeRemoteURL
	r.cfg.InstallID = randomBoundlessToken()[:16]
	r.cfg.SyncedPinInstallID = ""
	r.cfg.SourcePath = ""
	r.cfg.RemoteURL = cleanURL
	r.cfg.RemoteToken = strings.TrimSpace(token)
	r.cfg.AutoStart = true
	if len(r.cfg.EnabledWorkshops) == 0 {
		r.cfg.EnabledWorkshops = extractWorkshopIDs(hdr)
	}
	r.endpointURL = cleanURL
	r.sessionToken = strings.TrimSpace(token)
	r.manifestRaw = rawManifest
	r.version = hdr.Version
	r.nativeBackend = hdr.Capabilities.NativeBackend
	r.lastError = ""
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
	r.mu.Lock()
	r.stopProcLocked()
	managedDir := r.managedDir
	r.mu.Unlock()

	layout, err := installArchiveIntoDir(ctx, r.httpClient, source, expectedSHA256, managedDir, r.paths.TempDir)
	if err != nil {
		return r.Snapshot(), err
	}

	r.mu.Lock()
	r.cfg.Installed = true
	r.cfg.Mode = ModeManaged
	r.cfg.InstallID = randomBoundlessToken()[:16]
	r.cfg.SyncedPinInstallID = ""
	r.cfg.SourcePath = layout.RootDir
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

func (r *Runtime) Start(ctx context.Context) (StatusSnapshot, error) {
	r.mu.Lock()
	if r.shuttingDown {
		snap := r.snapshotLocked()
		r.mu.Unlock()
		return snap, fmt.Errorf("宿主正在停机")
	}
	cfg := r.cfg
	r.mu.Unlock()

	if !cfg.Installed || cfg.Mode == ModeUninstalled {
		return r.Snapshot(), fmt.Errorf("尚未安装或挂载无界模块")
	}

	if cfg.Mode == ModeRemoteURL {
		return r.MountRemote(ctx, cfg.RemoteURL, cfg.RemoteToken)
	}

	sourceDir := cfg.SourcePath
	if cfg.Mode == ModeManaged && sourceDir == "" {
		sourceDir = r.managedDir
	}
	layout, err := resolvePackLayout(sourceDir)
	if err != nil {
		r.setErrorAndBroadcast(err.Error())
		return r.Snapshot(), err
	}

	token := randomBoundlessToken()
	readyCh := make(chan string, 1)
	var readyOnce sync.Once

	r.mu.Lock()
	r.stopProcLocked()
	boundlessDataDir := filepath.Join(r.paths.DataDir, "modules", "boundless-data")
	proc, startErr := process.StartProcess(process.StartOptions{
		Name:       "boundlessd",
		Executable: layout.BinaryPath,
		Args: []string{
			"--addr", "127.0.0.1:0",
			"--data-dir", boundlessDataDir,
			"--engines-dir", r.paths.EnginesDir,
			"--static-dir", layout.WebDistDir,
			"--parent-pid", strconv.Itoa(os.Getpid()),
		},
		WorkDir:  filepath.Dir(layout.BinaryPath),
		ExtraEnv: []string{"BOUNDLESS_SESSION_TOKEN=" + token},
		OnLine: func(line string) {
			const prefix = "BOUNDLESS_READY "
			if strings.HasPrefix(line, prefix) {
				var payload struct {
					BaseURL string `json:"baseUrl"`
				}
				if json.Unmarshal([]byte(strings.TrimPrefix(line, prefix)), &payload) == nil && payload.BaseURL != "" {
					readyOnce.Do(func() {
						readyCh <- payload.BaseURL
					})
				}
			}
		},
		OnExit: func(_ int, exitErr error) {
			r.mu.Lock()
			if r.shuttingDown {
				r.mu.Unlock()
				return
			}
			if r.proc != nil && !r.proc.IsRunning() {
				r.endpointURL = ""
				if exitErr != nil {
					r.lastError = "boundlessd 异常退出: " + exitErr.Error()
				}
			}
			r.mu.Unlock()
			r.emitSnapshot()
		},
	})
	if startErr != nil {
		r.lastError = startErr.Error()
		snap := r.snapshotLocked()
		r.mu.Unlock()
		r.emitSnapshot()
		return snap, startErr
	}
	r.proc = proc
	r.mu.Unlock()

	var baseURL string
	waitTimer := time.NewTimer(12 * time.Second)
	defer waitTimer.Stop()
	select {
	case baseURL = <-readyCh:
	case <-proc.Done():
		errMsg := fmt.Errorf("boundlessd 启动后立即退出: %s", proc.RecentLogs())
		r.setErrorAndBroadcast(errMsg.Error())
		return r.Snapshot(), errMsg
	case <-ctx.Done():
		r.mu.Lock()
		r.stopProcLocked()
		r.mu.Unlock()
		return r.Snapshot(), ctx.Err()
	case <-waitTimer.C:
		r.mu.Lock()
		r.stopProcLocked()
		r.mu.Unlock()
		errMsg := fmt.Errorf("等待 boundlessd 就绪超时")
		r.setErrorAndBroadcast(errMsg.Error())
		return r.Snapshot(), errMsg
	}

	rawManifest, hdr, mErr := fetchAndValidateManifest(ctx, r.rawHTTPClient(), baseURL)
	if mErr != nil {
		r.mu.Lock()
		r.stopProcLocked()
		r.lastError = mErr.Error()
		snap := r.snapshotLocked()
		r.mu.Unlock()
		r.emitSnapshot()
		return snap, mErr
	}

	r.mu.Lock()
	r.endpointURL = baseURL
	r.sessionToken = token
	r.manifestRaw = rawManifest
	r.version = hdr.Version
	r.nativeBackend = hdr.Capabilities.NativeBackend
	r.lastError = ""
	if len(r.cfg.EnabledWorkshops) == 0 {
		r.cfg.EnabledWorkshops = extractWorkshopIDs(hdr)
		_ = r.saveConfigLocked(ctx)
	}
	snap := r.snapshotLocked()
	r.mu.Unlock()

	if r.logger != nil {
		r.logger.Info("boundless", "无界模块已挂载运行 (v%s, %s)", hdr.Version, baseURL)
	}
	r.emitSnapshot()
	return snap, nil
}

func (r *Runtime) Stop() StatusSnapshot {
	r.mu.Lock()
	r.stopProcLocked()
	r.endpointURL = ""
	r.sessionToken = ""
	r.lastError = ""
	snap := r.snapshotLocked()
	r.mu.Unlock()
	r.emitSnapshot()
	return snap
}

func (r *Runtime) SetEnabledWorkshops(ctx context.Context, ids []string) (StatusSnapshot, error) {
	r.mu.Lock()
	clean := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" {
			continue
		}
		if _, dup := seen[trimmed]; !dup {
			seen[trimmed] = struct{}{}
			clean = append(clean, trimmed)
		}
	}
	r.cfg.EnabledWorkshops = clean
	err := r.saveConfigLocked(ctx)
	snap := r.snapshotLocked()
	r.mu.Unlock()
	if err != nil {
		return snap, err
	}
	r.emitSnapshot()
	return snap, nil
}

// AckInitialPins 确认宿主前端已完成本次安装的默认侧栏不固定初始化。
func (r *Runtime) AckInitialPins(ctx context.Context, installID string) (StatusSnapshot, error) {
	r.mu.Lock()
	cleanID := strings.TrimSpace(installID)
	if r.cfg.Installed && r.cfg.InstallID != "" && (cleanID == "" || cleanID == r.cfg.InstallID) {
		if r.cfg.SyncedPinInstallID != r.cfg.InstallID {
			r.cfg.SyncedPinInstallID = r.cfg.InstallID
			_ = r.saveConfigLocked(ctx)
		}
	}
	snap := r.snapshotLocked()
	r.mu.Unlock()
	return snap, nil
}

// Uninstall 彻底卸载无界模块：停掉进程树、清空挂载配置、物理删除受管安装目录（绝不删除外部源码目录）。
func (r *Runtime) Uninstall(ctx context.Context) (StatusSnapshot, error) {
	r.mu.Lock()
	prevMode := r.cfg.Mode
	managedDir := r.managedDir
	r.stopProcLocked()
	r.cfg = ConfigState{
		Installed: false,
		Mode:      ModeUninstalled,
		AutoStart: true,
	}
	r.endpointURL = ""
	r.sessionToken = ""
	r.manifestRaw = nil
	r.version = ""
	r.nativeBackend = false
	r.lastError = ""
	saveErr := r.saveConfigLocked(ctx)
	snap := r.snapshotLocked()
	r.mu.Unlock()

	if prevMode == ModeManaged && strings.TrimSpace(managedDir) != "" {
		_ = os.RemoveAll(managedDir)
	}
	if r.logger != nil {
		r.logger.Info("boundless", "已彻底卸载无界模块 (原模式=%s)", prevMode)
	}
	r.emitSnapshot()
	return snap, saveErr
}

// HasActiveWork 快速探测受管 boundlessd 是否存在运行中后台任务，避免关闭 Mote 误杀进行中任务。
func (r *Runtime) HasActiveWork() bool {
	r.mu.Lock()
	running := r.proc != nil && r.proc.IsRunning() && r.endpointURL != ""
	ep := r.endpointURL
	r.mu.Unlock()
	if !running {
		return false
	}
	client := &http.Client{Timeout: 600 * time.Millisecond}
	resp, err := client.Get(ep + "/api/health")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var body struct {
		ActiveJobs int `json:"activeJobs"`
	}
	if json.NewDecoder(resp.Body).Decode(&body) == nil && body.ActiveJobs > 0 {
		return true
	}
	return false
}

func (r *Runtime) Shutdown(_ context.Context) error {
	r.mu.Lock()
	r.shuttingDown = true
	r.stopProcLocked()
	r.mu.Unlock()
	return nil
}

func (r *Runtime) stopProcLocked() {
	if r.proc != nil {
		_ = r.proc.Stop(2 * time.Second)
		r.proc = nil
	}
}

func (r *Runtime) setErrorAndBroadcast(msg string) {
	r.mu.Lock()
	r.lastError = msg
	r.mu.Unlock()
	r.emitSnapshot()
}

func (r *Runtime) rawHTTPClient() *http.Client {
	if r.httpClient != nil {
		return r.httpClient.HTTPClient()
	}
	return &http.Client{Timeout: 6 * time.Second}
}

func extractWorkshopIDs(hdr manifestHeader) []string {
	out := make([]string, 0, len(hdr.Workshops))
	for _, w := range hdr.Workshops {
		if strings.TrimSpace(w.ID) != "" {
			out = append(out, w.ID)
		}
	}
	return out
}

func randomBoundlessToken() string {
	var b [32]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
