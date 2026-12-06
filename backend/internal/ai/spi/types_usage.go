package spi

import "encoding/json"

const DefaultCNYRate = 6.7

// CurrencyMeta 描述受支持的费用展示币种元数据。
type CurrencyMeta struct {
	Code     string
	Symbol   string
	Decimals int
	Fallback float64
	Min      float64
	Max      float64
}

var CurrencyCatalog = map[string]CurrencyMeta{
	"USD": {Code: "USD", Symbol: "$", Decimals: 2, Fallback: 1.0, Min: 1.0, Max: 1.0},
	"CNY": {Code: "CNY", Symbol: "¥", Decimals: 2, Fallback: DefaultCNYRate, Min: 3.0, Max: 15.0},
	"HKD": {Code: "HKD", Symbol: "HK$", Decimals: 2, Fallback: 7.8, Min: 4.0, Max: 16.0},
	"TWD": {Code: "TWD", Symbol: "NT$", Decimals: 2, Fallback: 32.5, Min: 15.0, Max: 65.0},
	"EUR": {Code: "EUR", Symbol: "€", Decimals: 2, Fallback: 0.92, Min: 0.4, Max: 2.5},
	"GBP": {Code: "GBP", Symbol: "£", Decimals: 2, Fallback: 0.79, Min: 0.35, Max: 2.0},
	"JPY": {Code: "JPY", Symbol: "¥", Decimals: 0, Fallback: 150.0, Min: 50.0, Max: 400.0},
	"KRW": {Code: "KRW", Symbol: "₩", Decimals: 0, Fallback: 1380.0, Min: 600.0, Max: 3500.0},
	"SGD": {Code: "SGD", Symbol: "S$", Decimals: 2, Fallback: 1.34, Min: 0.6, Max: 3.0},
}

// LiveQuotaWindowMeta 描述单个配额窗口在两次远端刷新之间基于本机消费的实时推算与远端校验元数据。
type LiveQuotaWindowMeta struct {
	Projected              bool    `json:"projected"`
	AnchorPercentage       int     `json:"anchorPercentage"`
	AnchorFraction         float64 `json:"anchorFraction"`
	AnchorAtMs             int64   `json:"anchorAtMs"`
	AnchorFromReset        bool    `json:"anchorFromReset,omitempty"`
	EstimatedDropPct       float64 `json:"estimatedDropPct"`
	DeltaCostUsd           float64 `json:"deltaCostUsd"`
	DeltaRequests          int     `json:"deltaRequests"`
	BudgetUsd              float64 `json:"budgetUsd"`
	BudgetSource           string  `json:"budgetSource"`
	BudgetConfidence       string  `json:"budgetConfidence"`
	FloorClamped           bool    `json:"floorClamped,omitempty"`
	UnpricedRequests       int     `json:"unpricedRequests,omitempty"`
	LastReconciledAtMs     int64   `json:"lastReconciledAtMs,omitempty"`
	LastCorrectionDeltaPct float64 `json:"lastCorrectionDeltaPct,omitempty"`
	LastReconcileKind      string  `json:"lastReconcileKind,omitempty"`
}

// UsageCapabilities 描述单个 AI 平台用量统计的能力边界与诚实提示。
type UsageCapabilities struct {
	Platform            string `json:"platform"`
	Mode                string `json:"mode"`       // token_full | token_session | token_conditional | credits_snapshot
	SourceKind          string `json:"sourceKind"` // local | cloud | hybrid
	SourceLabel         string `json:"sourceLabel"`
	HasCacheMetrics     bool   `json:"hasCacheMetrics"`
	HasLatencyMetrics   bool   `json:"hasLatencyMetrics"`
	HasErrorEvents      bool   `json:"hasErrorEvents"`
	HasBucketPrediction bool   `json:"hasBucketPrediction"`
	HasPricingTable     bool   `json:"hasPricingTable"`
	HasSmartRefresh     bool   `json:"hasSmartRefresh"`
	CanManualSync       bool   `json:"canManualSync"`
	DataSourceHint      string `json:"dataSourceHint"`
	LimitationNotice    string `json:"limitationNotice,omitempty"`
}

// UsageEvent 是跨平台通用的单次模型调用或会话账单事件。
type UsageEvent struct {
	ID              string        `json:"id"`
	ConversationID  string        `json:"conversationId"`
	StepIndex       int           `json:"stepIndex"`
	ProjectName     string        `json:"projectName,omitempty"`
	ProjectPath     string        `json:"projectPath,omitempty"`
	TimestampMs     int64         `json:"timestampMs"`
	Model           string        `json:"model"`
	Role            string        `json:"role,omitempty"`
	Kind            string        `json:"kind,omitempty"`
	AccountEmail    string        `json:"accountEmail,omitempty"`
	InputTokens     int64         `json:"inputTokens"`
	CacheReadTokens int64         `json:"cacheReadTokens"`
	OutputTokens    int64         `json:"outputTokens"`
	ThinkingTokens  int64         `json:"thinkingTokens,omitempty"`
	ResponseTokens  int64         `json:"responseTokens,omitempty"`
	CacheHitPercent *float64      `json:"cacheHitPercent,omitempty"`
	TTFTMs          *float64      `json:"ttftMs,omitempty"`
	StreamingMs     *float64      `json:"streamingMs,omitempty"`
	DurationMs      *float64      `json:"durationMs,omitempty"`
	TPSDurationMs   *float64      `json:"tpsDurationMs,omitempty"`
	TPS             *float64      `json:"tps,omitempty"`
	WholeTPS        *float64      `json:"wholeTps,omitempty"`
	TPSMode         string        `json:"tpsMode,omitempty"`
	CostUsd         *float64      `json:"costUsd,omitempty"`
	Status          string        `json:"status"` // success | error | recorded
	Error           string        `json:"error,omitempty"`
	Retries         int           `json:"retries,omitempty"`
	RetryErrors     []string      `json:"retryErrors,omitempty"`
	CacheAnomaly    *CacheAnomaly `json:"cacheAnomaly,omitempty"`
}

type CacheAnomaly struct {
	Kind        string  `json:"kind"`
	GapMs       int64   `json:"gapMs"`
	PrevHit     float64 `json:"prevHit"`
	CurHit      float64 `json:"curHit"`
	PrevCache   int64   `json:"prevCache"`
	CurCache    int64   `json:"curCache"`
	PrevTotalIn int64   `json:"prevTotalIn"`
}

type BucketEstimate struct {
	BucketKey         string               `json:"bucketKey"`
	PoolKey           string               `json:"poolKey"`
	Period            string               `json:"period"`
	Label             string               `json:"label"`
	RemainingFraction float64              `json:"remainingFraction"`
	CycleStartMs      int64                `json:"cycleStartMs"`
	ResetTimeMs       int64                `json:"resetTimeMs,omitempty"`
	PredictedTotalUsd float64              `json:"predictedTotalUsd"`
	RemainingUsd      float64              `json:"remainingUsd"`
	ObservedCostUsd   float64              `json:"observedCostUsd"`
	ObservedTokens    int64                `json:"observedTokens"`
	ObservedRequests  int                  `json:"observedRequests"`
	Confidence        string               `json:"confidence"`
	Source            string               `json:"source"`
	HasRemoteGap      bool                 `json:"hasRemoteGap,omitempty"`
	ExpectedPacePct   *float64             `json:"expectedPacePct,omitempty"`
	Live              *LiveQuotaWindowMeta `json:"live,omitempty"`
}

type SmartRefreshStatus struct {
	Enabled             bool    `json:"enabled"`
	Profile             string  `json:"profile"`
	ActiveAccountID     string  `json:"activeAccountId,omitempty"`
	ActiveEmail         string  `json:"activeEmail,omitempty"`
	Tier                string  `json:"tier,omitempty"`
	ActivePool          string  `json:"activePool,omitempty"`
	DeltaCostUsd        float64 `json:"deltaCostUsd"`
	DeltaRequests       int     `json:"deltaRequests"`
	EstDrop5hPct        float64 `json:"estDrop5hPct"`
	Threshold5hPct      float64 `json:"threshold5hPct"`
	EstDropWeeklyPct    float64 `json:"estDropWeeklyPct"`
	ThresholdWeeklyPct  float64 `json:"thresholdWeeklyPct"`
	Budget5hUsd         float64 `json:"budget5hUsd"`
	BudgetWeeklyUsd     float64 `json:"budgetWeeklyUsd"`
	DriftMultiplier     float64 `json:"driftMultiplier"`
	CooldownRemainingS  int     `json:"cooldownRemainingSec"`
	HourlyRefreshesUsed int     `json:"hourlyRefreshesUsed"`
	HourlyRefreshesMax  int     `json:"hourlyRefreshesMax"`
	LastCheckAtMs       int64   `json:"lastCheckAtMs,omitempty"`
	LastTriggeredAtMs   int64   `json:"lastTriggeredAtMs,omitempty"`
	LastTriggerReason   string  `json:"lastTriggerReason,omitempty"`
	LastSkipReason      string  `json:"lastSkipReason,omitempty"`
}

type CreditsDeltaEntry struct {
	ID               string  `json:"id"`
	AccountID        string  `json:"accountId"`
	AccountLabel     string  `json:"accountLabel"`
	TimestampMs      int64   `json:"timestampMs"`
	CreditsUsed      float64 `json:"creditsUsed"`
	DeltaCredits     float64 `json:"deltaCredits"`
	CreditsTotal     float64 `json:"creditsTotal"`
	BonusUsed        float64 `json:"bonusUsed,omitempty"`
	RemainingPercent int     `json:"remainingPercent"`
	ResetAtMs        int64   `json:"resetAtMs,omitempty"`
}

type AccountUsageSummary struct {
	AccountID            string           `json:"accountId"`
	AccountKey           string           `json:"accountKey"`
	Email                string           `json:"email"`
	Tier                 string           `json:"tier"`
	WindowStatus         string           `json:"windowStatus"`
	WindowStartMs        int64            `json:"windowStartMs"`
	WindowResetMs        int64            `json:"windowResetMs,omitempty"`
	RequestCount         int              `json:"requestCount"`
	SuccessCount         int              `json:"successCount"`
	ErrorCount           int              `json:"errorCount"`
	TotalTokens          int64            `json:"totalTokens"`
	InputTokens          int64            `json:"inputTokens"`
	CacheReadTokens      int64            `json:"cacheReadTokens"`
	OutputTokens         int64            `json:"outputTokens"`
	CacheHitPercent      *float64         `json:"cacheHitPercent,omitempty"`
	CostUsd              float64          `json:"costUsd"`
	CacheSavingsUsd      float64          `json:"cacheSavingsUsd"`
	PredictedWeeklyUsd   float64          `json:"predictedWeeklyUsd"`
	RemainingWeeklyUsd   float64          `json:"remainingWeeklyUsd"`
	Predicted5hUsd       float64          `json:"predicted5hUsd"`
	PredictionSource     string           `json:"predictionSource"`
	PredictionConfidence string           `json:"predictionConfidence"`
	Buckets              []BucketEstimate `json:"buckets,omitempty"`
	MetricMode           string           `json:"metricMode"` // usd_budget | usd_spent_only | credits_ledger
	PeriodLabel          string           `json:"periodLabel,omitempty"`
	OfficialCostUsd      *float64         `json:"officialCostUsd,omitempty"`
	OfficialLimitUsd     *float64         `json:"officialLimitUsd,omitempty"`
	CreditsUsed          *float64         `json:"creditsUsed,omitempty"`
	CreditsTotal         *float64         `json:"creditsTotal,omitempty"`
	DailyBurnCredits     *float64         `json:"dailyBurnCredits,omitempty"`
	EstDaysLeft          *float64         `json:"estDaysLeft,omitempty"`
	SyncStatus           string           `json:"syncStatus,omitempty"`
	SyncHint             string           `json:"syncHint,omitempty"`
}

type UsageSummariesResponse struct {
	Platform     string                         `json:"platform"`
	UpdatedAtMs  int64                          `json:"updatedAtMs"`
	Currency     string                         `json:"currency"`
	FxRate       float64                        `json:"fxRate"`
	PricingMode  string                         `json:"pricingMode"`
	Capabilities UsageCapabilities              `json:"capabilities"`
	Summaries    map[string]AccountUsageSummary `json:"summaries"`
	SmartRefresh *SmartRefreshStatus            `json:"smartRefresh,omitempty"`
}

type HealthBucket struct {
	Good            int `json:"good"`
	Errors          int `json:"errors"`
	Recorded        int `json:"recorded"`
	RetryErrorCount int `json:"retryErrorCount"`
}

type SeriesPoint struct {
	Requests int     `json:"requests"`
	Tokens   int64   `json:"tokens"`
	CostUsd  float64 `json:"costUsd"`
}

type HeatmapCell struct {
	StartMs  int64   `json:"startMs"`
	EndMs    int64   `json:"endMs"`
	Requests int     `json:"requests"`
	Tokens   int64   `json:"tokens"`
	CostUsd  float64 `json:"costUsd"`
}

type ModelStat struct {
	ID              string         `json:"id"`
	Requests        int            `json:"requests"`
	Success         int            `json:"success"`
	Errors          int            `json:"errors"`
	Recorded        int            `json:"recorded"`
	RetryErrorCount int            `json:"retryErrorCount"`
	Tokens          int64          `json:"tokens"`
	InputTokens     int64          `json:"inputTokens"`
	CacheReadTokens int64          `json:"cacheReadTokens"`
	OutputTokens    int64          `json:"outputTokens"`
	ThinkingTokens  int64          `json:"thinkingTokens"`
	CacheHitPercent *float64       `json:"cacheHitPercent,omitempty"`
	CostUsd         *float64       `json:"costUsd,omitempty"`
	Priced          int            `json:"priced"`
	AvgTTFTMs       *float64       `json:"avgTtftMs,omitempty"`
	P50TTFTMs       *float64       `json:"p50TtftMs,omitempty"`
	P90TTFTMs       *float64       `json:"p90TtftMs,omitempty"`
	AvgTPS          *float64       `json:"avgTps,omitempty"`
	PeakTPS         *float64       `json:"peakTps,omitempty"`
	HealthBuckets   []HealthBucket `json:"healthBuckets"`
}

type UsageDashboardQuery struct {
	Platform    string `json:"platform"`
	Preset      string `json:"preset"`
	AccountKey  string `json:"accountKey,omitempty"`
	ModelFilter string `json:"modelFilter,omitempty"`
	ForceScan   bool   `json:"forceScan,omitempty"`
}

type UsageDashboardResult struct {
	Platform          string              `json:"platform"`
	Capabilities      UsageCapabilities   `json:"capabilities"`
	UpdatedAtMs       int64               `json:"updatedAtMs"`
	Preset            string              `json:"preset"`
	RangeStartMs      int64               `json:"rangeStartMs"`
	RangeEndMs        int64               `json:"rangeEndMs"`
	RangeResetMs      int64               `json:"rangeResetMs,omitempty"`
	RangeStatus       string              `json:"rangeStatus"`
	ActiveAccountKey  string              `json:"activeAccountKey,omitempty"`
	SelectedAccount   string              `json:"selectedAccount"`
	AvailableAccounts []string            `json:"availableAccounts"`
	HasUnattributed   bool                `json:"hasUnattributed"`
	TotalRequests     int                 `json:"totalRequests"`
	SuccessCount      int                 `json:"successCount"`
	ErrorCount        int                 `json:"errorCount"`
	RecordedCount     int                 `json:"recordedCount"`
	RetryErrorCount   int                 `json:"retryErrorCount"`
	TotalTokens       int64               `json:"totalTokens"`
	InputTokens       int64               `json:"inputTokens"`
	CacheReadTokens   int64               `json:"cacheReadTokens"`
	OutputTokens      int64               `json:"outputTokens"`
	ThinkingTokens    int64               `json:"thinkingTokens"`
	CacheHitPercent   *float64            `json:"cacheHitPercent,omitempty"`
	CostUsd           *float64            `json:"costUsd,omitempty"`
	PricedCount       int                 `json:"pricedCount"`
	AvgCostUsd        *float64            `json:"avgCostUsd,omitempty"`
	CacheSavingsUsd   float64             `json:"cacheSavingsUsd"`
	Currency          string              `json:"currency"`
	FxRate            float64             `json:"fxRate"`
	PricingMode       string              `json:"pricingMode"`
	Series            []SeriesPoint       `json:"series"`
	Heatmap           []HeatmapCell       `json:"heatmap"`
	Models            []ModelStat         `json:"models"`
	BucketEstimates   []BucketEstimate    `json:"bucketEstimates,omitempty"`
	SmartRefresh      *SmartRefreshStatus `json:"smartRefresh,omitempty"`
	SyncStatus        string              `json:"syncStatus,omitempty"`
	SyncHint          string              `json:"syncHint,omitempty"`
	CreditsUsed       *float64            `json:"creditsUsed,omitempty"`
	CreditsTotal      *float64            `json:"creditsTotal,omitempty"`
	DailyBurnCredits  *float64            `json:"dailyBurnCredits,omitempty"`
	EstDaysLeft       *float64            `json:"estDaysLeft,omitempty"`
	CreditsLedger     []CreditsDeltaEntry `json:"creditsLedger,omitempty"`
	Extra             json.RawMessage     `json:"extra,omitempty"`
}

type UsageEventsQuery struct {
	Platform   string `json:"platform"`
	ErrorsOnly bool   `json:"errorsOnly"`
	Query      string `json:"query,omitempty"`
	AccountKey string `json:"accountKey,omitempty"`
	Model      string `json:"model,omitempty"`
	ModelGroup string `json:"modelGroup,omitempty"`
	Status     string `json:"status,omitempty"`
	Offset     int    `json:"offset,omitempty"`
	Limit      int    `json:"limit,omitempty"`
	ForceScan  bool   `json:"forceScan,omitempty"`
}

type UsageEventsPage struct {
	Platform          string            `json:"platform"`
	Capabilities      UsageCapabilities `json:"capabilities"`
	UpdatedAtMs       int64             `json:"updatedAtMs"`
	Total             int               `json:"total"`
	Offset            int               `json:"offset"`
	Limit             int               `json:"limit"`
	HasMore           bool              `json:"hasMore"`
	Currency          string            `json:"currency"`
	FxRate            float64           `json:"fxRate"`
	PricingMode       string            `json:"pricingMode"`
	AvailableAccounts []string          `json:"availableAccounts"`
	AvailableModels   []string          `json:"availableModels"`
	HasUnattributed   bool              `json:"hasUnattributed"`
	AnomalyCount      int               `json:"anomalyCount"`
	SyncStatus        string            `json:"syncStatus,omitempty"`
	SyncHint          string            `json:"syncHint,omitempty"`
	Items             []UsageEvent      `json:"items"`
}

type PricingRate struct {
	Model         string  `json:"model"`
	Input         float64 `json:"input"`
	Cache         float64 `json:"cache"`
	Output        float64 `json:"output"`
	CacheWrite    float64 `json:"cacheWrite,omitempty"`
	CacheWriteTTL string  `json:"cacheWriteTtl,omitempty"`
	Until         string  `json:"until,omitempty"`
	NextInput     float64 `json:"nextInput,omitempty"`
	NextCache     float64 `json:"nextCache,omitempty"`
	NextOutput    float64 `json:"nextOutput,omitempty"`
	Source        string  `json:"source"`
	VerifiedAt    string  `json:"verifiedAt"`
}

type PricingState struct {
	Platform    string             `json:"platform"`
	Rates       []PricingRate      `json:"rates"`
	CheckedAt   string             `json:"checkedAt"`
	Source      string             `json:"source"`
	Status      string             `json:"status"`
	Currency    string             `json:"currency"`
	PricingMode string             `json:"pricingMode"`
	FxRates     map[string]float64 `json:"fxRates"`
	FxUpdatedAt int64              `json:"fxUpdatedAt,omitempty"`
	FxSource    string             `json:"fxSource,omitempty"`
}

// UsageScanReq 是用量引擎传递给平台 UsageCapable 的扫描请求。
type UsageScanReq struct {
	BypassThrottle  bool
	ForceReparseAll bool
	PricingMode     string
	AccountID       string
}

// UsageScanResult 是平台 UsageCapable 返回的原始事件与状态信息。
type UsageScanResult struct {
	Events     []UsageEvent
	FoundLocal bool
	SyncStatus string
	SyncHint   string
}
