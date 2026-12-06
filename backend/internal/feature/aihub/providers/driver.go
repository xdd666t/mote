package providers

import (
	"context"
	"net/http"
	"strings"
	"sync"

	"mote/backend/internal/feature/aihub/hostenv"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/store"
)

// LockManager 提供跨平台统一的并发加锁序（固定序：先平台切号锁，再单账号锁）。
type LockManager struct {
	accountLocks        sync.Map // "platform:id" -> *sync.Mutex
	platformSwitchLocks sync.Map // "switch:platform" -> *sync.Mutex
}

func NewLockManager() *LockManager {
	return &LockManager{}
}

func (l *LockManager) ForAccount(platformID, accountID string) *sync.Mutex {
	key := strings.ToLower(strings.TrimSpace(platformID)) + ":" + strings.TrimSpace(accountID)
	val, _ := l.accountLocks.LoadOrStore(key, &sync.Mutex{})
	return val.(*sync.Mutex)
}

func (l *LockManager) ForPlatformSwitch(platformID string) *sync.Mutex {
	key := "switch:" + strings.ToLower(strings.TrimSpace(platformID))
	val, _ := l.platformSwitchLocks.LoadOrStore(key, &sync.Mutex{})
	return val.(*sync.Mutex)
}

// HostCallbacks 为各平台驱动提供的极简反向回调端口，严禁反向依赖 usage/automation/transfer/instances/root。
type HostCallbacks interface {
	HTTPClient() *http.Client
	ClientLauncher() hostenv.ClientLauncher
	CredStore() hostenv.CredentialStore
	WithAccountProxy(ctx context.Context, platformID, accountID string) context.Context
	ResolveEffectiveProxyForAccount(platformID, accountID string) model.ResolvedProxySpec
	OAuthBegin(parentCtx context.Context, view model.OAuthSessionView) context.Context
	OAuthFinish(loginID, status, errMsg string)
	OAuthFinishWithNotice(loginID, status, errMsg, warning, validationURL, callbackHint string)
	OAuthUpdate(loginID string, fn func(s *model.OAuthSessionView))
	OAuthIsActive(loginID string) bool

	Snapshot() model.HubSnapshot
	BroadcastLatestSnapshot()
	BroadcastSnapshotWith(snap model.HubSnapshot)
	BroadcastProgress(ev model.ProgressEvent)
	InvalidateReconcileCache()
	BroadcastUsageUpdated()

	CaptureSwitchSnapshot(platformID string, filePaths []string, winCredTargets [][2]string) string
	RecordSwitchHistory(ctx context.Context, entry model.SwitchHistoryEntry)
	EmitSwitchStage(taskID string, step, total int, label, message string)
	EmitSwitchDone(taskID, label, warn string)
	RecordAGTimeline(email string, tsMs int64, total int)
	RecordPlatformTimeline(scope, key string, tsMs int64, total int)

	OnCodexQuotaUpdated(acc model.StoredCodexAccount, prevQuota *model.CodexQuota, prevAnchorAtMs int64)
	OnAntigravityQuotaApplied(acc model.StoredAntigravityAccount, prevQuota *model.AntigravityQuota, prevAnchorAtMs int64)
	OnWorkBuddyQuotaUpdated(acc model.StoredWorkBuddyAccount)
	OnTraeQuotaUpdated(ctx context.Context, acc model.StoredTraeAccount)
	OnQoderQuotaUpdated(acc model.StoredQoderAccount)
	OnKiroQuotaUpdated(acc model.StoredKiroAccount)
	OnCursorQuotaUpdated(ctx context.Context, acc model.StoredCursorAccount)
	ResolveAGQuotaAnchorAtMs(acc model.StoredAntigravityAccount) int64
	ResolveCodexQuotaAnchorAtMs(acc model.StoredCodexAccount) int64

	ImportEntryLocal(ctx context.Context, platformID string, m map[string]any, hint string) (string, bool, error)
	StopPlatformClient(ctx context.Context, platformID string) error
	LaunchPlatformClient(ctx context.Context, platformID string) error
	ResolveClientExecutable(exeKey string, customPaths map[string]string) string
	IsProcessRunning(imageNames []string) bool
	CheckinWakeChan() <-chan struct{}
	BackgroundContext() context.Context
	BackgroundWG() *sync.WaitGroup
}

// Deps 聚合全部平台驱动共享的只读内核依赖。
type Deps struct {
	Repo  *store.Repository
	Env   *hostenv.Env
	Locks *LockManager
	Host  HostCallbacks
}

// PlatformDriver 是所有 AI 平台驱动必须实现的最小核心契约。
type PlatformDriver interface {
	ID() string
	Descriptor() model.PlatformDescriptor
	RefreshAccount(ctx context.Context, accountID string, force bool) error
	ImportLocal(ctx context.Context, target string) error
	SwitchAccount(ctx context.Context, accountID string) error
}

// CheckinDriver 是支持每日签到的平台（WorkBuddy / Trae / Qoder）可选实现的扩展契约。
type CheckinDriver interface {
	PerformCheckinAll(ctx context.Context, trigger string) (model.HubSnapshot, model.PlatformCheckinLogRecord, error)
	ListCheckinLogs() []model.PlatformCheckinLogRecord
	ClearCheckinLogs(ctx context.Context) error
}
