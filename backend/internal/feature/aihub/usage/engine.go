package usage

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"mote/backend/internal/core/contract"
	"mote/backend/internal/feature/aihub/hostenv"
	"mote/backend/internal/feature/aihub/model"
)

// Exported component aliases so automation (live quota / smart refresh) can consume usage cleanly.
type (
	AGUsageDBScanner        = agUsageDBScanner
	AGAccountTimeline       = agAccountTimeline
	AGPricingStore          = agPricingStore
	AGQuotaTracker          = agQuotaTracker
	PlatformAccountTimelines = platformAccountTimelines
	PlatformQuotaCalibrator  = platformQuotaCalibrator
	GenericQuotaBucketInput  = genericQuotaBucketInput
	KiroCreditsLedger        = kiroCreditsLedger
	CodexUsageScanner       = codexUsageScanner
	QoderUsageScanner       = qoderUsageScanner
	WorkBuddyUsageScanner   = workbuddyUsageScanner
	TraeUsageFetcher        = traeUsageFetcher
	CursorUsageFetcher      = cursorUsageFetcher
)

// HostStateSnapshot 为 usage 引擎提供的只读账号与历史快照（严禁持有仓储写锁）。
type HostStateSnapshot struct {
	Settings            model.AIHubSettings
	SwitchHistory       []model.SwitchHistoryEntry
	ActiveAccountIDs    map[string]string
	CodexAccounts       []model.StoredCodexAccount
	AntigravityAccounts []model.StoredAntigravityAccount
	WorkBuddyAccounts   []model.StoredWorkBuddyAccount
	TraeAccounts        []model.StoredTraeAccount
	QoderAccounts       []model.StoredQoderAccount
	KiroAccounts        []model.StoredKiroAccount
	CursorAccounts      []model.StoredCursorAccount
}

// HostPort 是 aihub/usage 消费外部宿主状态的极简倒置接口，确保零依赖 store / providers/*。
type HostPort interface {
	ReadStateSnapshot() HostStateSnapshot
	CodexHomeDir() string
	CursorWebBase() string
	TraeAPIOriginForAccount(acc model.StoredTraeAccount, loginHost string) string
	PostTraeJSON(ctx context.Context, url, accessToken, authScheme string, payload any) (map[string]any, error)
	UnsealJSONMap(sealed string) map[string]any
	IsLiveQuotaProjectionEnabled() bool
	InjectLiveBucketEstimates(platformID, accountID string, anchorAtMs int64, buckets []model.AGBucketEstimate)
	RecomputeCodexLiveProjections(accounts []model.StoredCodexAccount, events []model.AGUsageEvent, rates []model.AGPricingRate, pricingMode string, nowMs int64)
	ReconcileCodexLiveQuota(acc model.StoredCodexAccount, prevQuota *model.CodexQuota, prevAnchorAtMs int64, events []model.AGUsageEvent, rates []model.AGPricingRate, pricingMode string, nowMs int64, strat model.QuotaRefreshStrategySettings) (sup5h, supWeekly bool)
	GetAGSmartRefreshStatus(cfg model.AntigravitySmartRefreshSettings, activeID, activeEmail string, nowMs int64) model.AGSmartRefreshRuntimeStatus
}

// Engine 统一编排 Antigravity 与其他 6 大平台的本地/云端用量扫描、时间线归属、定价汇率、校准与查询仪表盘。
type Engine struct {
	env  *hostenv.Env
	host HostPort

	AGScanner  *agUsageDBScanner
	AGTimeline *agAccountTimeline
	AGPricing  *agPricingStore
	AGTracker  *agQuotaTracker

	Timelines  *platformAccountTimelines
	Calibrator *platformQuotaCalibrator
	KiroLedger *kiroCreditsLedger
	Codex      *codexUsageScanner
	Qoder      *qoderUsageScanner
	WorkBuddy  *workbuddyUsageScanner
	Trae       *traeUsageFetcher
	Cursor     *cursorUsageFetcher
}

func NewEngine(env *hostenv.Env, host HostPort) *Engine {
	cacheDir := ""
	if env != nil && strings.TrimSpace(env.Paths.DataDir) != "" {
		cacheDir = filepath.Join(env.Paths.DataDir, "aihub_usage")
	}
	homeDir := ""
	isolated := true
	if env != nil {
		homeDir = env.HomeDir
		isolated = env.IsolatedHost
	}
	return &Engine{
		env:        env,
		host:       host,
		AGScanner:  newAGUsageDBScanner(homeDir, cacheDir, isolated),
		AGTimeline: newAGAccountTimeline(cacheDir, homeDir, isolated),
		AGPricing:  newAGPricingStore(cacheDir),
		AGTracker:  newAGQuotaTracker(cacheDir),
		Timelines:  newPlatformAccountTimelines(cacheDir),
		Calibrator: newPlatformQuotaCalibrator(cacheDir),
		KiroLedger: newKiroCreditsLedger(cacheDir),
		Codex:      newCodexUsageScanner(cacheDir),
		Qoder:      newQoderUsageScanner(cacheDir),
		WorkBuddy:  newWorkBuddyUsageScanner(cacheDir),
		Trae:       newTraeUsageFetcher(cacheDir),
		Cursor:     newCursorUsageFetcher(cacheDir),
	}
}

func (e *Engine) ResolveCurrentAGUsageConfig() (model.AntigravitySmartRefreshSettings, []model.StoredAntigravityAccount, string, string) {
	return e.resolveCurrentAGUsageConfig()
}

func (e *Engine) BroadcastUsageUpdated() {
	if e.env != nil {
		e.env.Broadcast("aihub.usageUpdated", map[string]any{
			"platform":    model.PlatformAntigravity,
			"updatedAtMs": time.Now().UnixMilli(),
		})
	}
}

func (e *Engine) BroadcastUsageUpdatedFor(platformID string) {
	if e.env != nil {
		e.env.Broadcast("aihub.usageUpdated", map[string]any{
			"platform":    strings.ToLower(strings.TrimSpace(platformID)),
			"updatedAtMs": time.Now().UnixMilli(),
		})
	}
}

func (e *Engine) NotifyUsageWindowTarget(target contract.PlatformUsageWindowTarget) {
	if e.env != nil {
		e.env.Broadcast("aihub.usageWindowTarget", target)
	}
}

func (e *Engine) AGHasQuickChanges() bool {
	return e != nil && e.AGScanner != nil && e.AGScanner.HasQuickChanges()
}

func (e *Engine) RecordAGTimelineAccount(email string, tsMs int64, total int) {
	if e != nil && e.AGTimeline != nil {
		e.AGTimeline.RecordAccount(email, tsMs, total)
	}
}

func (e *Engine) RecordPlatformTimeline(scope, key string, tsMs int64, total int) {
	if e != nil && e.Timelines != nil {
		e.Timelines.Record(scope, key, tsMs, total)
	}
}

func (e *Engine) SetAGMemoryForTest(email, poolKey string, budgetUsd float64, updatedAt int64, confidence string) {
	if e == nil || e.AGTracker == nil {
		return
	}
	e.AGTracker.mu.Lock()
	e.AGTracker.memories[normalizeAGEmail(email)+"::"+poolKey] = agCalibratedMemory{
		BudgetUsd: budgetUsd, UpdatedAt: updatedAt, Confidence: confidence,
	}
	e.AGTracker.mu.Unlock()
}

func (e *Engine) GetAGMemoryBudgetForTest(email, poolKey string) float64 {
	if e == nil || e.AGTracker == nil {
		return 0
	}
	e.AGTracker.mu.RLock()
	defer e.AGTracker.mu.RUnlock()
	return e.AGTracker.memories[normalizeAGEmail(email)+"::"+poolKey].BudgetUsd
}

func (e *Engine) SetCodexMemoryForTest(historyKey string, budgetUsd float64, updatedAt int64, confidence string) {
	if e == nil || e.Calibrator == nil {
		return
	}
	e.Calibrator.mu.Lock()
	e.Calibrator.memories[historyKey] = agCalibratedMemory{
		BudgetUsd: budgetUsd, UpdatedAt: updatedAt, Confidence: confidence,
	}
	e.Calibrator.mu.Unlock()
}

func (e *Engine) HasAGMemory(email, poolKey string) bool {
	if e == nil || e.AGTracker == nil {
		return false
	}
	e.AGTracker.mu.Lock()
	defer e.AGTracker.mu.Unlock()
	_, ok := e.AGTracker.memories[normalizeAGEmail(email)+"::"+poolKey]
	return ok
}

func (e *Engine) HasPlatformMemory(historyKey string) bool {
	if e == nil || e.Calibrator == nil {
		return false
	}
	e.Calibrator.mu.Lock()
	defer e.Calibrator.mu.Unlock()
	_, ok := e.Calibrator.memories[historyKey]
	return ok
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// Exported constants and helper delegates consumed by automation (live quota / smart refresh) and root tests.
const (
	AGFiveHoursMs        = agFiveHoursMs
	AGSevenDaysMs        = agSevenDaysMs
	AGResetTimeJitterMs  = agResetTimeJitterMs
	TraeUsageSessionPath = traeUsageSessionPath
)

var (
	NormalizeAGEmail            = normalizeAGEmail
	EstimateAGEventCost         = estimateAGEventCost
	EstimatePlatformEventCost   = estimatePlatformEventCost
	ResolveAGQuotaAnchorAtMs    = resolveAGQuotaAnchorAtMs
	ResolveCodexQuotaAnchorAtMs = resolveCodexQuotaAnchorAtMs
	CodexAccountUsageKey        = codexAccountUsageKey
	QoderAccountUsageKey        = qoderAccountUsageKey
	WorkBuddyAccountUsageKey    = workBuddyAccountUsageKey
	TraeAccountUsageKey         = traeAccountUsageKey
	CursorAccountUsageKey       = cursorAccountUsageKey
	KiroAccountUsageKey         = kiroAccountUsageKey
	AGRequestPoolKey            = agRequestPoolKey
	AGBucketPoolKey             = agBucketPoolKey
	AGBucketFraction            = agBucketFraction
	AGBilledAtMs                = agBilledAtMs
	AGPriorTierBudgetUsd        = agPriorTierBudgetUsd
	CodexPriorBudgetUsd         = codexPriorBudgetUsd
	DefaultAGPricingRates       = defaultAGPricingRates
	NormalizePlatformAccountKey = normalizePlatformAccountKey
	AggregateEventsForAccount   = aggregateEventsForAccount
	MatchAGTierForEmail         = inferAGAccountTierFromQuota
)

func inferAGAccountTierFromQuota(q *model.AntigravityQuota) string {
	if q == nil {
		return "pro"
	}
	return normalizeAGSubscriptionTier(q.SubscriptionTier)
}
