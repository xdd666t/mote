package automation

import (
	"context"
	"strings"
	"sync"

	"mote/backend/internal/feature/aihub/hostenv"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/store"
	"mote/backend/internal/feature/aihub/usage"
)

const maxSwitchHistoryItems = 60

// HostPort 隔离 aihub/automation 对外层运行时与各平台刷新/切号/签到的倒置接口。
type HostPort interface {
	Snapshot() model.HubSnapshot
	SnapshotFast() model.HubSnapshot
	SnapshotAuthoritative() model.HubSnapshot
	BroadcastLatestSnapshot()
	BroadcastSnapshotWith(snap model.HubSnapshot)
	BroadcastProgress(ev model.ProgressEvent)
	InvalidateReconcileCache()
	ReconcileLocal() model.HubSnapshot
	CodexHomeDir() string

	RefreshCodexAccountWithMode(ctx context.Context, accountID string, force bool) error
	RefreshAntigravityAccountWithMode(ctx context.Context, accountID string, force, isManual bool) error
	RefreshWorkBuddyAccount(ctx context.Context, accountID string) error
	RefreshTraeAccount(ctx context.Context, accountID string) error
	RefreshQoderAccount(ctx context.Context, accountID string) error
	RefreshKiroAccount(ctx context.Context, accountID string) error
	RefreshCursorAccount(ctx context.Context, accountID string) error

	SwitchAccount(ctx context.Context, platformID, accountID string, restartOverride *bool) (model.SwitchAccountResult, error)
	SwitchAccountWithOptions(ctx context.Context, opts model.SwitchAccountOptions) (model.SwitchAccountResult, error)
	StopPlatformClient(ctx context.Context, platformID string) error
	LaunchPlatformClient(ctx context.Context, platformID string) error

	GetWorkBuddyCheckinStatus(ctx context.Context, accountID string) (model.WorkBuddyCheckinState, error)
	PerformWorkBuddyCheckin(ctx context.Context, accountID string) (model.HubSnapshot, model.WorkBuddyCheckinState, error)
	PerformWorkBuddyCheckinAll(ctx context.Context, trigger string) (model.HubSnapshot, model.WorkBuddyCheckinLogRecord, error)
	ListWorkBuddyCheckinLogs() []model.WorkBuddyCheckinLogRecord
	ClearWorkBuddyCheckinLogs(ctx context.Context) error

	GetTraeCheckinStatus(ctx context.Context, accountID string) (model.HubSnapshot, model.TraeCheckinState, error)
	PerformTraeCheckin(ctx context.Context, accountID string) (model.HubSnapshot, model.TraeCheckinState, error)
	PerformTraeCheckinAll(ctx context.Context, trigger string) (model.HubSnapshot, model.PlatformCheckinLogRecord, error)
	ListTraeCheckinLogs() []model.PlatformCheckinLogRecord
	ClearTraeCheckinLogs(ctx context.Context) error

	GetQoderCheckinStatus(ctx context.Context, accountID string) (model.HubSnapshot, model.QoderCheckinState, error)
	PerformQoderCheckin(ctx context.Context, accountID string) (model.HubSnapshot, model.QoderCheckinState, error)
	PerformQoderCheckinAll(ctx context.Context, trigger string) (model.HubSnapshot, model.PlatformCheckinLogRecord, error)
	ListQoderCheckinLogs() []model.PlatformCheckinLogRecord
	ClearQoderCheckinLogs(ctx context.Context) error

	ReadWinCred(target string) ([]byte, bool, error)
	WriteWinCred(target, userName string, secret []byte) error
	DeleteWinCred(target string) error
}

// Coordinator 统一编排后台定时刷新、活跃号策略、自动切号守卫、定时唤醒、全平台签到分派、切前快照、AG 智能刷新与实时配额推算。
type Coordinator struct {
	repo  *store.Repository
	env   *hostenv.Env
	usage *usage.Engine
	host  HostPort

	agSmart       *agSmartRefreshController
	liveQuota     *liveQuotaManager
	codexPreGuard *codexPreGuardController

	autoGuardMu    sync.Mutex
	autoSwitchLast map[string]int64

	bgCtx            context.Context
	bgWG             *sync.WaitGroup
	schedWake        chan struct{}
	activeSchedWake  chan struct{}
	checkinWake      chan struct{}
	wakeupWake       chan struct{}
	smartRefreshWake chan struct{}
	liveMonitorWake  chan struct{}
}

func NewCoordinator(repo *store.Repository, env *hostenv.Env, usageEngine *usage.Engine, host HostPort, bgCtx context.Context, bgWG *sync.WaitGroup) *Coordinator {
	return &Coordinator{
		repo:             repo,
		env:              env,
		usage:            usageEngine,
		host:             host,
		agSmart:          newAGSmartRefreshController(),
		liveQuota:        newLiveQuotaManagerWithLog(resolveLiveQuotaLogPath(env.Paths), env.Logger),
		codexPreGuard:    newCodexPreGuardController(),
		autoSwitchLast:   make(map[string]int64),
		bgCtx:            bgCtx,
		bgWG:             bgWG,
		schedWake:        make(chan struct{}, 1),
		activeSchedWake:  make(chan struct{}, 1),
		checkinWake:      make(chan struct{}, 1),
		wakeupWake:       make(chan struct{}, 1),
		smartRefreshWake: make(chan struct{}, 1),
		liveMonitorWake:  make(chan struct{}, 1),
	}
}

func (c *Coordinator) sleepWithJitter(ctx context.Context, minMs, maxMs int) bool {
	return hostenv.SleepWithJitter(ctx, c.env.IsolatedHost, minMs, maxMs)
}

func wakeSignal(ch chan struct{}) {
	if ch == nil {
		return
	}
	select {
	case ch <- struct{}{}:
	default:
	}
}

// StartAll 启动全部由 automation 托管的后台调度协程。
func (c *Coordinator) StartAll() {
	c.startScheduler()
	c.startActiveAccountScheduler()
	c.startWakeupLoop()
	c.startAntigravitySmartRefreshLoop()
	c.startCodexLiveMonitorLoop()
}

func (c *Coordinator) WakeSettingsChanged(smartOrLiveUpdated bool) {
	wakeSignal(c.schedWake)
	wakeSignal(c.activeSchedWake)
	wakeSignal(c.checkinWake)
	wakeSignal(c.wakeupWake)
	if smartOrLiveUpdated {
		wakeSignal(c.smartRefreshWake)
		wakeSignal(c.liveMonitorWake)
	}
}

func (c *Coordinator) WakeWakeupLoop()       { wakeSignal(c.wakeupWake) }
func (c *Coordinator) WakeSmartRefreshLoop() { wakeSignal(c.smartRefreshWake) }
func (c *Coordinator) WakeLiveMonitorLoop()  { wakeSignal(c.liveMonitorWake) }
func (c *Coordinator) CheckinWakeChan() <-chan struct{} {
	return c.checkinWake
}

func (c *Coordinator) LiveQuotaLogPath() string {
	if c == nil || c.liveQuota == nil {
		return ""
	}
	return c.liveQuota.LogPath()
}

func (c *Coordinator) ApplyLiveProjectionsToPublic(enabled, projectAG, projectCodex bool, ag []model.AntigravityAccountRecord, codex []model.CodexAccountRecord) {
	if c == nil || c.liveQuota == nil {
		return
	}
	c.liveQuota.applyLiveProjectionsToPublic(enabled, projectAG, projectCodex, ag, codex)
}

func (c *Coordinator) IsLiveQuotaProjectionEnabled() bool {
	return c.isLiveQuotaProjectionEnabled()
}

func (c *Coordinator) InjectLiveBucketEstimates(platformID, accountID string, anchorAtMs int64, buckets []model.AGBucketEstimate) {
	c.injectLiveBucketEstimates(platformID, accountID, anchorAtMs, buckets)
}

func (c *Coordinator) RecomputeCodexLiveProjections(accounts []model.StoredCodexAccount, events []model.AGUsageEvent, rates []model.AGPricingRate, pricingMode string, nowMs int64) {
	c.recomputeCodexLiveProjections(accounts, events, rates, pricingMode, nowMs)
}

func (c *Coordinator) ReconcileCodexLiveQuota(acc model.StoredCodexAccount, prevQuota *model.CodexQuota, prevAnchorAtMs int64, events []model.AGUsageEvent, rates []model.AGPricingRate, pricingMode string, nowMs int64, strat model.QuotaRefreshStrategySettings) (bool, bool) {
	if c == nil || c.liveQuota == nil || c.usage == nil {
		return false, false
	}
	return c.liveQuota.ReconcileCodex(acc, prevQuota, prevAnchorAtMs, events, rates, pricingMode, c.usage.Calibrator, nowMs, strat)
}

func (c *Coordinator) ReconcileAGLiveQuota(acc model.StoredAntigravityAccount, prevQuota *model.AntigravityQuota, prevAnchorAtMs int64, events []model.AGUsageEvent, rates []model.AGPricingRate, pricingMode string, nowMs int64, strat model.QuotaRefreshStrategySettings) map[string]bool {
	if c == nil || c.liveQuota == nil || c.usage == nil {
		return nil
	}
	return c.liveQuota.ReconcileAG(acc, prevQuota, prevAnchorAtMs, events, rates, pricingMode, c.usage.AGTracker, nowMs, strat)
}

func (c *Coordinator) GetAGSmartRefreshStatus(cfg model.AntigravitySmartRefreshSettings, activeID, activeEmail string, nowMs int64) model.AGSmartRefreshRuntimeStatus {
	if c == nil || c.agSmart == nil {
		return model.AGSmartRefreshRuntimeStatus{}
	}
	return c.agSmart.Status(cfg, activeID, activeEmail, nowMs)
}

func (c *Coordinator) OnAntigravityQuotaApplied(acc model.StoredAntigravityAccount, prevQuota *model.AntigravityQuota, prevAnchorAtMs int64) {
	c.onAntigravityQuotaApplied(acc, prevQuota, prevAnchorAtMs)
}

func (c *Coordinator) EvaluateAutoGuard(ctx context.Context, platformID string) {
	c.evaluateAutoGuard(ctx, platformID)
}

func (c *Coordinator) CurrentRefreshStrategy() model.QuotaRefreshStrategySettings {
	return c.currentRefreshStrategy()
}

func (c *Coordinator) CaptureSwitchSnapshot(platformID string, files []string, winCreds [][2]string) string {
	return c.captureSwitchSnapshot(platformID, files, winCreds)
}

func (c *Coordinator) RecordSwitchHistory(ctx context.Context, entry model.SwitchHistoryEntry) {
	c.recordSwitchHistory(ctx, entry)
}

func (c *Coordinator) LaunchAsyncRefreshTargets(kind string, targets []model.RefreshTarget, force bool) string {
	return c.launchAsyncRefreshTargets(kind, targets, force)
}

func (c *Coordinator) EmitSwitchStage(taskID string, step, total int, label, message string) {
	c.emitSwitchStage(taskID, step, total, label, message)
}

func (c *Coordinator) EmitSwitchDone(taskID, label, warn string) {
	c.emitSwitchDone(taskID, label, warn)
}

func (c *Coordinator) LastLiveReconcileForTest(platformID, accountID, bucketKey string) (kind string, corrDelta float64, ok bool) {
	if c == nil || c.liveQuota == nil {
		return "", 0, false
	}
	rec := c.liveQuota.lastReconcile(liveWindowKey(platformID, accountID, bucketKey))
	if rec == nil {
		return "", 0, false
	}
	return rec.Kind, rec.CorrectionDeltaPct, true
}

func (c *Coordinator) SetAGSmartDriftForTest(drift float64) {
	if c != nil && c.agSmart != nil {
		c.agSmart.mu.Lock()
		c.agSmart.anchor.DriftMultiplier = drift
		c.agSmart.mu.Unlock()
	}
}

func (c *Coordinator) EvaluateAGSmartRefreshNowForTest(ctx context.Context, nowMs int64, forceScan bool) (bool, string) {
	return c.evaluateAntigravitySmartRefreshOnce(ctx, nowMs, forceScan)
}

func (c *Coordinator) EvaluateCodexLiveMonitorNowForTest(ctx context.Context, nowMs int64, forceScan bool) (bool, string) {
	return c.evaluateCodexLiveMonitorOnce(ctx, nowMs, forceScan)
}

func (c *Coordinator) SwitchSnapshotsDir() string {
	return c.switchSnapshotsDir()
}

func (c *Coordinator) RefreshAllBackground(ctx context.Context) {
	c.refreshAllBackground(ctx)
}

func (c *Coordinator) RefreshActiveAccountsOnly(ctx context.Context) {
	c.refreshActiveAccountsOnly(ctx)
}

func (c *Coordinator) AppendNewPlatformRefreshTargetsLocked(scope string, targets []model.RefreshTarget, bgOnly bool) []model.RefreshTarget {
	return c.appendNewPlatformRefreshTargetsLocked(scope, targets, bgOnly)
}

type LiveQuotaLogRecord = liveQuotaLogRecord

var ProjectWindowQuota = projectWindowQuota

func clampFloat(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func clampQuotaInt(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func makeIDSet(ids []string) map[string]struct{} {
	set := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if s := strings.TrimSpace(id); s != "" {
			set[s] = struct{}{}
		}
	}
	return set
}

func normalizeAGSubscriptionTier(raw string) string {
	u := strings.ToUpper(strings.TrimSpace(raw))
	switch {
	case u == "":
		return ""
	case strings.Contains(u, "ULTRA") && strings.Contains(u, "LITE"):
		return "ULTRA LITE"
	case strings.Contains(u, "ULTRA"):
		return "ULTRA"
	case strings.Contains(u, "PRO"):
		return "PRO"
	case strings.Contains(u, "FREE") || strings.Contains(u, "LEGACY"):
		return "FREE"
	default:
		return u
	}
}

func isKiroStatusBanned(status, reason string) bool {
	s := strings.ToLower(strings.TrimSpace(status))
	r := strings.ToLower(strings.TrimSpace(reason))
	for _, kw := range []string{"banned", "suspended", "disabled", "restricted", "terminated"} {
		if strings.Contains(s, kw) || strings.Contains(r, kw) {
			return true
		}
	}
	return false
}

func shouldSkipCodexBackgroundRefresh(a model.StoredCodexAccount) bool {
	return a.AuthMode == "apikey" || a.Disabled || a.RequiresReauth || a.TokenRevoked || a.DeviceRestricted
}

func shouldSkipAntigravityBackgroundRefresh(a model.StoredAntigravityAccount) bool {
	if a.PendingOAuth || a.Disabled || a.RequiresReauth {
		return true
	}
	if a.Quota != nil && a.Quota.IsForbidden {
		return true
	}
	switch strings.ToUpper(strings.TrimSpace(a.ErrorReason)) {
	case "VALIDATION_REQUIRED", "SUBSCRIPTION_REQUIRED", "INVALID_GRANT", "ACCOUNT_DISABLED", "AUTH_FAILED", "AGY_CLI_ISOLATION_MISMATCH":
		return true
	}
	return false
}

func shouldSkipWorkBuddyBackgroundRefresh(a model.StoredWorkBuddyAccount) bool {
	return a.RequiresReauth
}
