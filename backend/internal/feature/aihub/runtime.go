package aihub

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/core/foundation"
	netutil "mote/backend/internal/core/http"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/platform"
	"mote/backend/internal/feature/aihub/automation"
	"mote/backend/internal/feature/aihub/fingerprint"
	"mote/backend/internal/feature/aihub/hostenv"
	"mote/backend/internal/feature/aihub/instances"
	"mote/backend/internal/feature/aihub/oauth"
	"mote/backend/internal/feature/aihub/providers"
	"mote/backend/internal/feature/aihub/providers/registry"
	"mote/backend/internal/feature/aihub/proxy"
	aihubstore "mote/backend/internal/feature/aihub/store"
	"mote/backend/internal/feature/aihub/transfer"
	"mote/backend/internal/feature/aihub/tray"
	"mote/backend/internal/feature/aihub/usage"
)

const (
	defaultRefreshMin     = 5
	reconcileCacheTTL     = 2 * time.Second
	maxSwitchHistoryItems = 60
	maxCheckinLogDays     = 30
)

type cachedReconcile struct {
	at      time.Time
	clients []PlatformClientStatus
	active  map[string]string
}

// Runtime 是 Mote 三平台（Codex / Antigravity / WorkBuddy）真实额度与安全切号中心无头运行时。
type Runtime struct {
	paths         foundation.AppPaths
	homeDir       string
	appDataDir    string
	localAppDir   string
	isolatedHost  bool
	env           *hostenv.Env
	repo          *aihubstore.Repository
	locks         *providers.LockManager
	oauthMgr      *oauth.SessionManager
	providers     *registry.Registry
	proxySvc      *proxy.Service
	fpSvc         *fingerprint.Service
	traySvc       *tray.Service
	instSvc       *instances.Service
	transferSvc   *transfer.Service
	autoCoord     *automation.Coordinator
	creds         hostenv.CredentialStore
	procLauncher  hostenv.ClientLauncher
	store         *persistence.Store
	vault         *persistence.SecretVault
	logger        *logging.Logger
	onBroadcast   func(topic string, payload any)
	httpClient    *http.Client
	proxyPool     *proxy.TransportPool
	proxyBridges  *proxy.BridgeManager
	proxyProbeURL string
	refreshFlight *hostenv.AccountRefreshFlight
	riskGuard     *hostenv.RiskGuardState

	// 磁盘实时对账短缓存（避免高频 Snapshot 反复读文件）
	reconcileMu    sync.Mutex
	reconcileCache cachedReconcile

	// 后台定时自动刷新 / 自动签到 / 自动备份 / 定时唤醒 / Antigravity 智能刷新 / 全平台用量统计 / 实时配额推算
	usageEngine *usage.Engine
	bgCtx       context.Context
	bgCancel    context.CancelFunc
	bgWG        sync.WaitGroup
	closeOnce   sync.Once
}

func NewRuntime(
	paths foundation.AppPaths,
	store *persistence.Store,
	vault *persistence.SecretVault,
	logger *logging.Logger,
	onBroadcast func(topic string, payload any),
) *Runtime {
	homeDir := platform.UserHomeDir()
	appData := strings.TrimSpace(os.Getenv("APPDATA"))
	if appData == "" && homeDir != "" {
		appData = filepath.Join(homeDir, "AppData", "Roaming")
	}
	localApp := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if localApp == "" && homeDir != "" {
		localApp = filepath.Join(homeDir, "AppData", "Local")
	}
	return newRuntimeInternal(paths, homeDir, appData, localApp, false, hostenv.OSCredentialStore{}, store, vault, logger, onBroadcast)
}

// NewRuntimeWithHome 构建宿主完全隔离的 Runtime（用于单测或沙盒）：
// 严格从传入 homeDir 派生 AppData/LocalAppData/.codex，并注入内存凭据库，绝不读写宿主系统凭据或环境变量目录。
func NewRuntimeWithHome(
	paths foundation.AppPaths,
	homeDir string,
	store *persistence.Store,
	vault *persistence.SecretVault,
	logger *logging.Logger,
	onBroadcast func(topic string, payload any),
) *Runtime {
	appData := ""
	localApp := ""
	if strings.TrimSpace(homeDir) != "" {
		appData = filepath.Join(homeDir, "AppData", "Roaming")
		localApp = filepath.Join(homeDir, "AppData", "Local")
	}
	return newRuntimeInternal(paths, homeDir, appData, localApp, true, hostenv.NewMemoryCredentialStore(), store, vault, logger, onBroadcast)
}

func newRuntimeInternal(
	paths foundation.AppPaths,
	homeDir, appData, localApp string,
	isolatedHost bool,
	creds hostenv.CredentialStore,
	store *persistence.Store,
	vault *persistence.SecretVault,
	logger *logging.Logger,
	onBroadcast func(topic string, payload any),
) *Runtime {
	bgCtx, bgCancel := context.WithCancel(context.Background())
	if creds == nil {
		if isolatedHost {
			creds = hostenv.NewMemoryCredentialStore()
		} else {
			creds = hostenv.OSCredentialStore{}
		}
	}
	var defaultLauncher hostenv.ClientLauncher = hostenv.OSClientLauncher{}
	if isolatedHost {
		defaultLauncher = hostenv.NoopClientLauncher{}
	}
	proxyPool := proxy.NewTransportPool()
	proxyBridges := proxy.NewBridgeManager()
	baseTransport := &http.Transport{
		Proxy:                 netutil.ResolveProxy,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       60 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
	}
	httpClient := &http.Client{
		Timeout: 25 * time.Second,
		Transport: &proxy.AccountProxyRoundTripper{
			Fallback: baseTransport,
			Pool:     proxyPool,
		},
	}
	riskGuard := hostenv.NewRiskGuardState()
	refreshFlight := hostenv.NewAccountRefreshFlight()
	env := &hostenv.Env{
		Paths:         paths,
		HomeDir:       homeDir,
		AppDataDir:    appData,
		LocalAppDir:   localApp,
		IsolatedHost:  isolatedHost,
		Creds:         creds,
		Launcher:      defaultLauncher,
		Vault:         vault,
		Logger:        logger,
		HTTPClient:    httpClient,
		OnBroadcast:   onBroadcast,
		RefreshFlight: refreshFlight,
		RiskGuard:     riskGuard,
	}
	r := &Runtime{
		paths:               paths,
		homeDir:             homeDir,
		appDataDir:          appData,
		localAppDir:         localApp,
		isolatedHost:        isolatedHost,
		env:                 env,
		creds:         creds,
		procLauncher:  defaultLauncher,
		store:         store,
		vault:         vault,
		logger:        logger,
		onBroadcast:   onBroadcast,
		riskGuard:     riskGuard,
		refreshFlight: refreshFlight,
		proxyPool:     proxyPool,
		proxyBridges:  proxyBridges,
		httpClient:    httpClient,
		locks:         providers.NewLockManager(),
		bgCtx:         bgCtx,
		bgCancel:      bgCancel,
	}
	r.oauthMgr = oauth.NewSessionManager(r.broadcastSnapshot)
	r.repo = aihubstore.NewRepository(store, logger)
	r.providers = registry.New(providers.Deps{
		Repo:  r.repo,
		Env:   r.env,
		Locks: r.locks,
		Host:  r,
	})
	r.proxySvc = proxy.NewService(r.repo, r.env, proxyPool, proxyBridges)
	r.fpSvc = fingerprint.NewService(r.repo, r.hostPlatformDataRoots)
	r.traySvc = tray.NewService(r.repo, r)
	r.instSvc = instances.NewService(r.repo, r.env, r.proxySvc, r.fpSvc, r)
	r.transferSvc = transfer.NewService(r.repo, r.env, r, r.bgCtx, &r.bgWG)
	r.usageEngine = usage.NewEngine(r.env, r)
	r.autoCoord = automation.NewCoordinator(r.repo, r.env, r.usageEngine, r, r.bgCtx, &r.bgWG)
	r.loadOrMigrateState()
	r.autoCoord.StartAll()
	r.providers.StartAutoCheckinLoop(r.bgCtx, &r.bgWG, r.autoCoord.CheckinWakeChan())
	r.transferSvc.StartAutoBackupLoop()
	return r
}

func (r *Runtime) credStore() hostenv.CredentialStore {
	if r.creds != nil {
		return r.creds
	}
	if r.isolatedHost {
		r.creds = hostenv.NewMemoryCredentialStore()
		return r.creds
	}
	return hostenv.OSCredentialStore{}
}

func (r *Runtime) launcher() hostenv.ClientLauncher {
	if r.procLauncher != nil {
		return r.procLauncher
	}
	if r.isolatedHost {
		return hostenv.NoopClientLauncher{}
	}
	return hostenv.OSClientLauncher{}
}

func (r *Runtime) readWinCred(target string) ([]byte, bool, error) {
	return r.credStore().Read(target)
}

func (r *Runtime) writeWinCred(target, userName string, secret []byte) error {
	return r.credStore().Write(target, userName, secret)
}

func (r *Runtime) deleteWinCred(target string) error {
	return r.credStore().Delete(target)
}

// Shutdown 逆序回收全部后台协程与活动 OAuth 本地监听。
func (r *Runtime) Shutdown(_ context.Context) {
	r.closeOnce.Do(func() {
		r.CancelOAuth("")
		r.bgCancel()
		r.bgWG.Wait()
		if r.proxyBridges != nil {
			r.proxyBridges.StopAll()
		}
		if r.proxyPool != nil {
			r.proxyPool.CloseAll()
		}
		if r.httpClient != nil {
			r.httpClient.CloseIdleConnections()
		}
	})
}

func (r *Runtime) loadOrMigrateState() {
	if r.repo != nil {
		r.repo.LoadOrMigrate()
	}
}

func (r *Runtime) saveStateLocked(ctx context.Context) error {
	if r.repo != nil {
		return r.repo.SaveLocked(ctx)
	}
	return nil
}

func (r *Runtime) sealSecret(plain string) (string, error) {
	if plain == "" || r.vault == nil {
		return plain, nil
	}
	return r.vault.Seal(plain)
}

func (r *Runtime) openSecret(sealed string) string {
	if sealed == "" || r.vault == nil {
		return sealed
	}
	opened, err := r.vault.Open(sealed)
	if err != nil {
		return ""
	}
	return opened
}

func (r *Runtime) lockForAccount(platformID, accountID string) *sync.Mutex {
	return r.locks.ForAccount(platformID, accountID)
}

func (r *Runtime) invalidateReconcileCache() {
	r.reconcileMu.Lock()
	r.reconcileCache.at = time.Time{}
	r.reconcileMu.Unlock()
}

// Snapshot 返回零凭据且完成本机磁盘对账与实时消费投影的完整快照。
func (r *Runtime) Snapshot() HubSnapshot {
	return r.snapshotInternal(false, false, true)
}

// snapshotFast 复用已有本机对账缓存生成快照，供轻量设置切换（币种/隐私/策略等）毫秒级返回。
func (r *Runtime) snapshotFast() HubSnapshot {
	return r.snapshotInternal(false, true, true)
}

// snapshotAuthoritative 返回不叠加本地消费估算的纯远端权威快照，专供 AutoGuard 低额告警/自动切号使用。
func (r *Runtime) snapshotAuthoritative() HubSnapshot {
	return r.snapshotInternal(false, true, false)
}

// ReconcileLocal 强制穿透缓存重新对账本机三平台客户端与磁盘凭据状态。
func (r *Runtime) ReconcileLocal() HubSnapshot {
	snap := r.snapshotInternal(true, false, true)
	r.broadcastSnapshotWith(snap)
	return snap
}

func (r *Runtime) snapshotInternal(forceReconcile, allowStaleReconcile, applyLiveProjection bool) HubSnapshot {
	r.repo.RLock()
	st := r.repo.StateLocked()
	settings := st.Settings
	customPaths := make(map[string]string, len(settings.CustomClientPaths))
	for k, v := range settings.CustomClientPaths {
		customPaths[k] = v
	}
	settings.CustomClientPaths = customPaths
	settings.QuotaRefreshStrategy.PlatformAutoRefresh = normalizePlatformAutoRefreshMap(settings.QuotaRefreshStrategy.PlatformAutoRefresh)
	settings.QuotaRefreshCustomProfile = cloneQuotaRefreshCustomProfile(settings.QuotaRefreshCustomProfile)

	activeMap := make(map[string]string, len(st.ActiveAccountIDs))
	for k, v := range st.ActiveAccountIDs {
		activeMap[k] = v
	}
	groups := make([]AccountGroup, len(st.Groups))
	copy(groups, st.Groups)
	tags := make([]AccountTag, len(st.Tags))
	copy(tags, st.Tags)

	codexStored := make([]storedCodexAccount, len(st.CodexAccounts))
	copy(codexStored, st.CodexAccounts)
	agStored := make([]storedAntigravityAccount, len(st.AntigravityAccounts))
	copy(agStored, st.AntigravityAccounts)
	wbStored := make([]storedWorkBuddyAccount, len(st.WorkBuddyAccounts))
	copy(wbStored, st.WorkBuddyAccounts)
	traeStored := make([]storedTraeAccount, len(st.TraeAccounts))
	copy(traeStored, st.TraeAccounts)
	qoderStored := make([]storedQoderAccount, len(st.QoderAccounts))
	copy(qoderStored, st.QoderAccounts)
	kiroStored := make([]storedKiroAccount, len(st.KiroAccounts))
	copy(kiroStored, st.KiroAccounts)
	cursorStored := make([]storedCursorAccount, len(st.CursorAccounts))
	copy(cursorStored, st.CursorAccounts)
	recycledCount := len(st.RecycledAccounts)
	instances := make([]ManagedInstance, len(st.Instances))
	copy(instances, st.Instances)
	proxyViews, fpViews, accProxies, accFPs, platProxies := r.projectIsolationViewsLocked()
	wakeupTasks := make([]WakeupTask, len(st.WakeupTasks))
	copy(wakeupTasks, st.WakeupTasks)
	r.repo.RUnlock()

	for i := range instances {
		instances[i] = r.annotateInstanceForView(instances[i])
	}

	codexPublic := make([]CodexAccountRecord, len(codexStored))
	for i, s := range codexStored {
		codexPublic[i] = s.ToPublic()
	}
	agPublic := make([]AntigravityAccountRecord, len(agStored))
	for i, s := range agStored {
		agPublic[i] = s.ToPublic()
	}
	wbPublic := make([]WorkBuddyAccountRecord, len(wbStored))
	for i, s := range wbStored {
		wbPublic[i] = s.ToPublic()
	}
	traePublic := make([]TraeAccountRecord, len(traeStored))
	for i, s := range traeStored {
		traePublic[i] = s.ToPublic()
	}
	qoderPublic := make([]QoderAccountRecord, len(qoderStored))
	for i, s := range qoderStored {
		qoderPublic[i] = s.ToPublic()
	}
	kiroPublic := make([]KiroAccountRecord, len(kiroStored))
	for i, s := range kiroStored {
		kiroPublic[i] = s.ToPublic()
	}
	cursorPublic := make([]CursorAccountRecord, len(cursorStored))
	for i, s := range cursorStored {
		cursorPublic[i] = s.ToPublic()
	}

	oauthCopy := r.oauthMgr.Snapshot()

	if applyLiveProjection && r.autoCoord != nil {
		r.autoCoord.ApplyLiveProjectionsToPublic(settings.LiveQuotaProjectionEnabled, settings.QuotaRefreshStrategy.LocalProjectAntigravity, settings.QuotaRefreshStrategy.LocalProjectCodex, agPublic, codexPublic)
	}
	clients, resolvedActive := r.reconcileClientsCached(forceReconcile, allowStaleReconcile, settings, activeMap, codexStored, agStored, wbStored, traeStored, qoderStored, kiroStored, cursorStored)
	summary := aihubstore.ComputeSummary(codexPublic, agPublic, wbPublic, traePublic, qoderPublic, kiroPublic, cursorPublic, clients, recycledCount)

	return HubSnapshot{
		Summary:             summary,
		Settings:            settings,
		Clients:             clients,
		Groups:              groups,
		Tags:                tags,
		ActiveAccountIDs:    resolvedActive,
		CodexAccounts:       codexPublic,
		AntigravityAccounts: agPublic,
		WorkBuddyAccounts:   wbPublic,
		TraeAccounts:        traePublic,
		QoderAccounts:       qoderPublic,
		KiroAccounts:        kiroPublic,
		CursorAccounts:      cursorPublic,
		Instances:                  instances,
		ProxyProfiles:              proxyViews,
		FingerprintProfiles:        fpViews,
		AccountProxyBindings:       accProxies,
		AccountFingerprintBindings: accFPs,
		PlatformDefaultProxies:     platProxies,
		WakeupTasks:                wakeupTasks,
		OAuthSession:               oauthCopy,
		LiveQuotaLogPath:           r.autoCoord.LiveQuotaLogPath(),
	}
}

func (r *Runtime) broadcastSnapshot() {
	if r.onBroadcast != nil {
		r.onBroadcast("aihub.updated", r.Snapshot())
	}
}

func (r *Runtime) broadcastSnapshotWith(snap HubSnapshot) {
	if r.onBroadcast != nil {
		r.onBroadcast("aihub.updated", snap)
	}
}

func (r *Runtime) broadcastProgress(ev ProgressEvent) {
	if r.onBroadcast != nil {
		r.onBroadcast("aihub.progress", ev)
	}
}

func wakeSignal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}
