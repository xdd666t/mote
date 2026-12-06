package aihub

import (
	"context"
	"encoding/json"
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
	mu           sync.RWMutex
	paths        foundation.AppPaths
	homeDir      string
	appDataDir   string
	localAppDir  string
	isolatedHost bool
	creds        genericCredentialStore
	procLauncher clientLauncher
	store        *persistence.Store
	vault        *persistence.SecretVault
	logger       *logging.Logger
	onBroadcast  func(topic string, payload any)
	onNotify     func(DesktopNotification)
	httpClient   *http.Client
	proxyPool    *proxyTransportPool
	proxyBridges *instanceProxyBridgeManager
	proxyProbeURL string
	state               persistedHubStateV4
	accountLocks        sync.Map // string(platform:id) -> *sync.Mutex
	platformSwitchLocks sync.Map // string(switch:platform) -> *sync.Mutex
	refreshFlight       *accountRefreshFlight

	// 低额预警与自动切号防抖状态
	autoGuardMu          sync.Mutex
	autoAlertLast        map[string]int64
	autoSwitchLast       map[string]int64
	riskGuard            *riskGuardState
	agyRunner            agyCLIRunner
	agyBinaryOverride    string
	agyManifestBaseURL   string
	agyAllowLoopbackTest bool
	agyInstallMu         sync.Mutex
	agyInstallJob        *agyCLIInstallJob
	agyProbeMu           sync.Mutex
	agyProbeCache        *agyCLIProbeCache

	// 可替换外部端点与测试 OAuth 凭据（生产 OAuth 客户端凭据仅由环境变量提供，严禁源码硬编码）
	codexUsageURL         string
	codexAuthBaseURL      string
	codexCheckURL         string
	codexSubscriptionsURL string
	codexOAuthClientID    string
	antigravityTokenURL string
	antigravityUserURL  string
	antigravityDailyURL string
	antigravityProdURL  string
	agOAuthClientID     string
	agOAuthClientSecret string
	workbuddyAPIBase    string
	traeCNAPIBase       string
	traeGlobalAPIBase   string
	qoderCNAPIBase      string
	qoderGlobalAPIBase  string
	kiroAuthBaseURL     string
	kiroMgmtBaseURL     string
	kiroOIDCBaseURL     string
	cursorAPIBaseURL    string
	cursorWebBaseURL    string

	// OAuth 客户端凭据外部发现与单次验证缓存（源码不内置密钥）
	oauthDiscoveryMu     sync.Mutex
	agDiscoveredID       string
	agDiscoveredSecrets  []string
	agDiscoveredVerified bool
	agDiscoveredSrcPath  string
	agDiscoveredSrcSize  int64
	agDiscoveredSrcMod   int64
	codexDiscoveredID    string

	// OAuth 活动会话管理
	oauthMu      sync.Mutex
	oauthSession *OAuthSessionView
	oauthCancel   context.CancelFunc
	codexPending  *codexPendingOAuth
	agPending     *agPendingOAuth
	traePending   *traePendingOAuth
	qoderPending  *qoderPendingOAuth
	kiroPending   *kiroPendingOAuth
	cursorPending *cursorPendingOAuth

	// Antigravity 60s 内存配额缓存
	agCacheMu sync.Mutex
	agCache   map[string]agCachedQuota

	// WorkBuddy 5.6+ 官方加密密钥缓存（60s TTL + 5s 失败冷却）
	wbKeyMu       sync.Mutex
	wbKeyCache    wbKeyState
	wbKeyOverride *wbOfficialKey

	// 磁盘实时对账短缓存（避免高频 Snapshot 反复读文件）
	reconcileMu    sync.Mutex
	reconcileCache cachedReconcile

	// 导入预览临时会话缓存（最多保留 8 份，15 分钟自动过期）
	previewMu      sync.Mutex
	importPreviews map[string]*pendingImportBundle

	// 后台定时自动刷新 / 自动签到 / 自动备份 / 定时唤醒 / Antigravity 智能刷新 / 全平台用量统计 / 实时配额推算
	agUsage          *agUsageService
	platformUsage    *platformUsageService
	liveQuota        *liveQuotaManager
	codexPreGuard    *codexPreGuardController
	bgCtx            context.Context
	bgCancel         context.CancelFunc
	bgWG             sync.WaitGroup
	schedWake        chan struct{}
	activeSchedWake  chan struct{}
	checkinWake      chan struct{}
	backupWake       chan struct{}
	wakeupWake       chan struct{}
	smartRefreshWake chan struct{}
	liveMonitorWake  chan struct{}
	closeOnce        sync.Once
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
	return newRuntimeInternal(paths, homeDir, appData, localApp, false, osCredentialStore{}, store, vault, logger, onBroadcast)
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
	return newRuntimeInternal(paths, homeDir, appData, localApp, true, newMemoryCredentialStore(), store, vault, logger, onBroadcast)
}

func newRuntimeInternal(
	paths foundation.AppPaths,
	homeDir, appData, localApp string,
	isolatedHost bool,
	creds genericCredentialStore,
	store *persistence.Store,
	vault *persistence.SecretVault,
	logger *logging.Logger,
	onBroadcast func(topic string, payload any),
) *Runtime {
	bgCtx, bgCancel := context.WithCancel(context.Background())
	if creds == nil {
		if isolatedHost {
			creds = newMemoryCredentialStore()
		} else {
			creds = osCredentialStore{}
		}
	}
	var defaultLauncher clientLauncher = osClientLauncher{}
	if isolatedHost {
		defaultLauncher = noopClientLauncher{}
	}
	proxyPool := newProxyTransportPool()
	baseTransport := &http.Transport{
		Proxy:                 netutil.ResolveProxy,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       60 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
	}
	r := &Runtime{
		paths:               paths,
		homeDir:             homeDir,
		appDataDir:          appData,
		localAppDir:         localApp,
		isolatedHost:        isolatedHost,
		creds:               creds,
		procLauncher:        defaultLauncher,
		store:               store,
		vault:               vault,
		logger:              logger,
		onBroadcast:         onBroadcast,
		autoAlertLast:       make(map[string]int64),
		autoSwitchLast:      make(map[string]int64),
		riskGuard:           newRiskGuardState(),
		refreshFlight:       newAccountRefreshFlight(),
		proxyPool:           proxyPool,
		proxyBridges:        newInstanceProxyBridgeManager(),
		httpClient: &http.Client{
			Timeout: 25 * time.Second,
			Transport: &accountProxyRoundTripper{
				fallback: baseTransport,
				pool:     proxyPool,
			},
		},
		codexUsageURL:         "https://chatgpt.com/backend-api/wham/usage",
		codexAuthBaseURL:      "https://auth.openai.com",
		codexCheckURL:         "https://chatgpt.com/backend-api/accounts/check/v4-2023-04-27",
		codexSubscriptionsURL: "https://chatgpt.com/backend-api/subscriptions",
		antigravityTokenURL: "https://oauth2.googleapis.com/token",
		antigravityUserURL:  "https://www.googleapis.com/oauth2/v2/userinfo",
		antigravityDailyURL: "https://daily-cloudcode-pa.googleapis.com",
		antigravityProdURL:  "https://cloudcode-pa.googleapis.com",
		workbuddyAPIBase:    "https://copilot.tencent.com",
		traeCNAPIBase:       "https://api.trae.cn",
		traeGlobalAPIBase:   "https://grow-normal.trae.ai",
		qoderCNAPIBase:      "https://openapi.qoder.com.cn",
		qoderGlobalAPIBase:  "https://openapi.qoder.sh",
		kiroAuthBaseURL:     "https://prod.us-east-1.auth.desktop.kiro.dev",
		cursorAPIBaseURL:    "https://api2.cursor.sh",
		cursorWebBaseURL:    "https://cursor.com",
		agCache:             make(map[string]agCachedQuota),
		importPreviews:      make(map[string]*pendingImportBundle),
		agUsage:             newAGUsageService(paths.DataDir, homeDir, isolatedHost),
		platformUsage:       newPlatformUsageService(paths.DataDir),
		liveQuota:           newLiveQuotaManagerWithLog(resolveLiveQuotaLogPath(paths), logger),
		codexPreGuard:       newCodexPreGuardController(),
		bgCtx:               bgCtx,
		bgCancel:            bgCancel,
		schedWake:           make(chan struct{}, 1),
		activeSchedWake:     make(chan struct{}, 1),
		checkinWake:         make(chan struct{}, 1),
		backupWake:          make(chan struct{}, 1),
		wakeupWake:          make(chan struct{}, 1),
		smartRefreshWake:    make(chan struct{}, 1),
		liveMonitorWake:     make(chan struct{}, 1),
		state:               defaultStateV4(),
	}
	r.loadOrMigrateState()
	r.startScheduler()
	r.startActiveAccountScheduler()
	r.startWorkBuddyAutoCheckinLoop()
	r.startAutoBackupLoop()
	r.startWakeupLoop()
	r.startAntigravitySmartRefreshLoop()
	r.startCodexLiveMonitorLoop()
	return r
}

func (r *Runtime) credStore() genericCredentialStore {
	if r.creds != nil {
		return r.creds
	}
	if r.isolatedHost {
		r.creds = newMemoryCredentialStore()
		return r.creds
	}
	return osCredentialStore{}
}

func (r *Runtime) launcher() clientLauncher {
	if r.procLauncher != nil {
		return r.procLauncher
	}
	if r.isolatedHost {
		return noopClientLauncher{}
	}
	return osClientLauncher{}
}

// SetNotificationHandler 注册宿主桌面原生通知回调（由 desktophost 通过 mygo.NewNotification 实现）。
func (r *Runtime) SetNotificationHandler(fn func(DesktopNotification)) {
	r.mu.Lock()
	r.onNotify = fn
	r.mu.Unlock()
}

func (r *Runtime) notifyDesktop(n DesktopNotification) {
	r.mu.RLock()
	fn := r.onNotify
	r.mu.RUnlock()
	if fn != nil {
		go fn(n)
	}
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
			r.proxyPool.closeAll()
		}
		if r.httpClient != nil {
			r.httpClient.CloseIdleConnections()
		}
	})
}

func (r *Runtime) loadOrMigrateState() {
	if r.store == nil {
		return
	}
	if raw, ok, err := r.store.GetDocument(context.Background(), aihubNamespace, aihubStateKeyV4); err == nil && ok && strings.TrimSpace(raw) != "" {
		var loaded persistedHubStateV4
		if json.Unmarshal([]byte(raw), &loaded) == nil {
			needSave := !loaded.SwitchRestartMigrated || !loaded.SafetyDefaultsMigrated || !loaded.AntigravityGuardDefaultsMigrated || !loaded.SafeRefreshCadenceMigrated || !loaded.LiveQuotaDefaultMigrated || !loaded.QuotaRefreshStrategyMigrated
			normalizeLoadedStateV4(&loaded)
			if syncAccountTagsIntoRegistry(&loaded) {
				needSave = true
			}
			r.state = loaded
			if needSave {
				_ = r.saveStateLocked(context.Background())
			}
			return
		}
	}
	if v3Raw, ok, err := r.store.GetDocument(context.Background(), aihubNamespace, aihubStateKeyV3); err == nil && ok && strings.TrimSpace(v3Raw) != "" {
		if migrated, good := migrateV3ToV4(v3Raw); good {
			r.state = migrated
			_ = r.saveStateLocked(context.Background())
			return
		}
	}
	if v2Raw, ok, err := r.store.GetDocument(context.Background(), aihubNamespace, aihubStateKeyV2); err == nil && ok && strings.TrimSpace(v2Raw) != "" {
		migrated, count := migrateV2ToV4(v2Raw)
		if count > 0 {
			r.state = migrated
			_ = r.saveStateLocked(context.Background())
			if r.logger != nil {
				r.logger.Info("aihub", "已从旧版 v2 配置平滑迁移 %d 个 Codex API Key 账号", count)
			}
		}
	}
}

func (r *Runtime) saveStateLocked(ctx context.Context) error {
	syncAccountTagsIntoRegistry(&r.state)
	if r.store == nil {
		return nil
	}
	raw, err := json.Marshal(r.state)
	if err != nil {
		return err
	}
	return r.store.PutDocument(ctx, aihubNamespace, aihubStateKeyV4, string(raw), time.Now().UnixMilli())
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
	key := platformID + ":" + accountID
	v, _ := r.accountLocks.LoadOrStore(key, &sync.Mutex{})
	return v.(*sync.Mutex)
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
	r.mu.RLock()
	settings := r.state.Settings
	customPaths := make(map[string]string, len(settings.CustomClientPaths))
	for k, v := range settings.CustomClientPaths {
		customPaths[k] = v
	}
	settings.CustomClientPaths = customPaths
	settings.QuotaRefreshStrategy.PlatformAutoRefresh = normalizePlatformAutoRefreshMap(settings.QuotaRefreshStrategy.PlatformAutoRefresh)
	settings.QuotaRefreshCustomProfile = cloneQuotaRefreshCustomProfile(settings.QuotaRefreshCustomProfile)

	activeMap := make(map[string]string, len(r.state.ActiveAccountIDs))
	for k, v := range r.state.ActiveAccountIDs {
		activeMap[k] = v
	}
	groups := make([]AccountGroup, len(r.state.Groups))
	copy(groups, r.state.Groups)
	tags := make([]AccountTag, len(r.state.Tags))
	copy(tags, r.state.Tags)

	codexStored := make([]storedCodexAccount, len(r.state.CodexAccounts))
	copy(codexStored, r.state.CodexAccounts)
	agStored := make([]storedAntigravityAccount, len(r.state.AntigravityAccounts))
	copy(agStored, r.state.AntigravityAccounts)
	wbStored := make([]storedWorkBuddyAccount, len(r.state.WorkBuddyAccounts))
	copy(wbStored, r.state.WorkBuddyAccounts)
	traeStored := make([]storedTraeAccount, len(r.state.TraeAccounts))
	copy(traeStored, r.state.TraeAccounts)
	qoderStored := make([]storedQoderAccount, len(r.state.QoderAccounts))
	copy(qoderStored, r.state.QoderAccounts)
	kiroStored := make([]storedKiroAccount, len(r.state.KiroAccounts))
	copy(kiroStored, r.state.KiroAccounts)
	cursorStored := make([]storedCursorAccount, len(r.state.CursorAccounts))
	copy(cursorStored, r.state.CursorAccounts)
	recycledCount := len(r.state.RecycledAccounts)
	instances := make([]ManagedInstance, len(r.state.Instances))
	copy(instances, r.state.Instances)
	proxyViews, fpViews, accProxies, accFPs, platProxies := r.projectIsolationViewsLocked()
	wakeupTasks := make([]WakeupTask, len(r.state.WakeupTasks))
	copy(wakeupTasks, r.state.WakeupTasks)
	r.mu.RUnlock()

	for i := range instances {
		instances[i] = r.annotateInstanceForView(instances[i])
	}

	codexPublic := make([]CodexAccountRecord, len(codexStored))
	for i, s := range codexStored {
		codexPublic[i] = s.toPublic()
	}
	agPublic := make([]AntigravityAccountRecord, len(agStored))
	for i, s := range agStored {
		agPublic[i] = s.toPublic()
	}
	wbPublic := make([]WorkBuddyAccountRecord, len(wbStored))
	for i, s := range wbStored {
		wbPublic[i] = s.toPublic()
	}
	traePublic := make([]TraeAccountRecord, len(traeStored))
	for i, s := range traeStored {
		traePublic[i] = s.toPublic()
	}
	qoderPublic := make([]QoderAccountRecord, len(qoderStored))
	for i, s := range qoderStored {
		qoderPublic[i] = s.toPublic()
	}
	kiroPublic := make([]KiroAccountRecord, len(kiroStored))
	for i, s := range kiroStored {
		kiroPublic[i] = s.toPublic()
	}
	cursorPublic := make([]CursorAccountRecord, len(cursorStored))
	for i, s := range cursorStored {
		cursorPublic[i] = s.toPublic()
	}

	r.oauthMu.Lock()
	var oauthCopy *OAuthSessionView
	if r.oauthSession != nil {
		cp := *r.oauthSession
		oauthCopy = &cp
	}
	r.oauthMu.Unlock()

	if applyLiveProjection && r.liveQuota != nil {
		r.liveQuota.applyLiveProjectionsToPublic(settings.LiveQuotaProjectionEnabled, settings.QuotaRefreshStrategy.LocalProjectAntigravity, settings.QuotaRefreshStrategy.LocalProjectCodex, agPublic, codexPublic)
	}
	clients, resolvedActive := r.reconcileClientsCached(forceReconcile, allowStaleReconcile, settings, activeMap, codexStored, agStored, wbStored, traeStored, qoderStored, kiroStored, cursorStored)
	summary := computeSummary(codexPublic, agPublic, wbPublic, traePublic, qoderPublic, kiroPublic, cursorPublic, clients, recycledCount)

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
		LiveQuotaLogPath:           r.liveQuota.LogPath(),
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
