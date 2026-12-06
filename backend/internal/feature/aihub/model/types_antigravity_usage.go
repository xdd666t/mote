package model

import "strings"

const AGDefaultCNYRate = 6.7

// AGCurrencyMeta 描述受支持的费用展示币种元数据。
type AGCurrencyMeta struct {
	Code     string
	Symbol   string
	Decimals int
	Fallback float64
	Min      float64
	Max      float64
}

var AGCurrencyCatalog = map[string]AGCurrencyMeta{
	"USD": {Code: "USD", Symbol: "$", Decimals: 2, Fallback: 1.0, Min: 1.0, Max: 1.0},
	"CNY": {Code: "CNY", Symbol: "¥", Decimals: 2, Fallback: AGDefaultCNYRate, Min: 3.0, Max: 15.0},
	"HKD": {Code: "HKD", Symbol: "HK$", Decimals: 2, Fallback: 7.8, Min: 4.0, Max: 16.0},
	"TWD": {Code: "TWD", Symbol: "NT$", Decimals: 2, Fallback: 32.5, Min: 15.0, Max: 65.0},
	"EUR": {Code: "EUR", Symbol: "€", Decimals: 2, Fallback: 0.92, Min: 0.4, Max: 2.5},
	"GBP": {Code: "GBP", Symbol: "£", Decimals: 2, Fallback: 0.79, Min: 0.35, Max: 2.0},
	"JPY": {Code: "JPY", Symbol: "¥", Decimals: 0, Fallback: 150.0, Min: 50.0, Max: 400.0},
	"KRW": {Code: "KRW", Symbol: "₩", Decimals: 0, Fallback: 1380.0, Min: 600.0, Max: 3500.0},
	"SGD": {Code: "SGD", Symbol: "S$", Decimals: 2, Fallback: 1.34, Min: 0.6, Max: 3.0},
}

// LiveQuotaWindowMeta 描述单个配额窗口在两次远端刷新之间基于本机消费的实时推算与最近一次远端校验元数据。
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

// AntigravitySmartRefreshSettings 配置基于本地会话消费估算的 Antigravity 主动智能刷新与用量显示口径。
type AntigravitySmartRefreshSettings struct {
	Enabled                bool    `json:"enabled"`
	Profile                string  `json:"profile"`                // "balanced" | "sensitive" | "conservative" | "custom"
	MinCooldownSeconds     int     `json:"minCooldownSeconds"`     // 硬底线 >= 60，默认 90
	MaxHourlyRefreshes     int     `json:"maxHourlyRefreshes"`     // 默认 20，防异常高频
	UltraLite5hDropPct     float64 `json:"ultraLite5hDropPct"`     // 5x Ultra (ULTRA LITE) 5h 触发跌幅，默认 5
	UltraLiteWeeklyDropPct float64 `json:"ultraLiteWeeklyDropPct"` // 5x Ultra (ULTRA LITE) 周触发跌幅，默认 1
	Ultra5hDropPct         float64 `json:"ultra5hDropPct"`         // 20x Ultra 5h 触发跌幅，默认 3
	UltraWeeklyDropPct     float64 `json:"ultraWeeklyDropPct"`     // 20x Ultra 周触发跌幅，默认 1
	Pro5hDropPct           float64 `json:"pro5hDropPct"`           // PRO 5h 触发跌幅，默认 10
	ProWeeklyDropPct       float64 `json:"proWeeklyDropPct"`       // PRO 周触发跌幅，默认 3
	Free5hDropPct          float64 `json:"free5hDropPct"`          // FREE 5h 触发跌幅，默认 15
	FreeWeeklyDropPct      float64 `json:"freeWeeklyDropPct"`      // FREE 周触发跌幅，默认 5
	LowQuotaAccelerate     bool    `json:"lowQuotaAccelerate"`     // 桶余量 <= 20% 时阈值减半（不破硬冷却）
	DisplayCurrency        string  `json:"displayCurrency"`        // "USD" | "CNY" | ...
	PricingMode            string  `json:"pricingMode"`            // "standard" | "promo"
}

func DefaultAntigravitySmartRefreshSettings() AntigravitySmartRefreshSettings {
	return AntigravitySmartRefreshSettings{
		Enabled:                true,
		Profile:                "balanced",
		MinCooldownSeconds:     90,
		MaxHourlyRefreshes:     20,
		UltraLite5hDropPct:     5,
		UltraLiteWeeklyDropPct: 1,
		Ultra5hDropPct:         3,
		UltraWeeklyDropPct:     1,
		Pro5hDropPct:           10,
		ProWeeklyDropPct:       3,
		Free5hDropPct:          15,
		FreeWeeklyDropPct:      5,
		LowQuotaAccelerate:     true,
		DisplayCurrency:        "USD",
		PricingMode:            "standard",
	}
}

func PresetSmartRefreshSettings(profile string) AntigravitySmartRefreshSettings {
	cfg := DefaultAntigravitySmartRefreshSettings()
	switch strings.ToLower(strings.TrimSpace(profile)) {
	case "sensitive":
		cfg.Profile = "sensitive"
		cfg.MinCooldownSeconds = 60
		cfg.MaxHourlyRefreshes = 24
		cfg.UltraLite5hDropPct = 5
		cfg.UltraLiteWeeklyDropPct = 1
		cfg.Ultra5hDropPct = 2
		cfg.UltraWeeklyDropPct = 1
		cfg.Pro5hDropPct = 6
		cfg.ProWeeklyDropPct = 2
		cfg.Free5hDropPct = 10
		cfg.FreeWeeklyDropPct = 3
	case "conservative":
		cfg.Profile = "conservative"
		cfg.MinCooldownSeconds = 180
		cfg.MaxHourlyRefreshes = 12
		cfg.UltraLite5hDropPct = 8
		cfg.UltraLiteWeeklyDropPct = 2
		cfg.Ultra5hDropPct = 5
		cfg.UltraWeeklyDropPct = 2
		cfg.Pro5hDropPct = 15
		cfg.ProWeeklyDropPct = 5
		cfg.Free5hDropPct = 20
		cfg.FreeWeeklyDropPct = 8
	default:
		cfg.Profile = "balanced"
	}
	return cfg
}

func NormalizeAntigravitySmartRefreshSettings(cfg *AntigravitySmartRefreshSettings) {
	if cfg == nil {
		return
	}
	// 首次从旧配置平滑升级时（Profile 为空）填充默认均衡策略并启用。
	if strings.TrimSpace(cfg.Profile) == "" && cfg.MinCooldownSeconds == 0 && cfg.Pro5hDropPct == 0 {
		*cfg = DefaultAntigravitySmartRefreshSettings()
		return
	}
	p := strings.ToLower(strings.TrimSpace(cfg.Profile))
	if p != "balanced" && p != "sensitive" && p != "conservative" && p != "custom" {
		p = "balanced"
	}
	cfg.Profile = p
	if p != "custom" {
		preset := PresetSmartRefreshSettings(p)
		enabled := cfg.Enabled
		lowAcc := cfg.LowQuotaAccelerate
		cur := cfg.DisplayCurrency
		pm := cfg.PricingMode
		*cfg = preset
		cfg.Enabled = enabled
		cfg.LowQuotaAccelerate = lowAcc
		cfg.DisplayCurrency = cur
		cfg.PricingMode = pm
	}
	if cfg.MinCooldownSeconds < 60 {
		cfg.MinCooldownSeconds = 60
	}
	if cfg.MinCooldownSeconds > 3600 {
		cfg.MinCooldownSeconds = 3600
	}
	if cfg.MaxHourlyRefreshes < 4 {
		cfg.MaxHourlyRefreshes = 20
	}
	if cfg.MaxHourlyRefreshes > 40 {
		cfg.MaxHourlyRefreshes = 40
	}
	clampPct := func(v *float64, fallback, minV, maxV float64) {
		if *v <= 0 {
			*v = fallback
		}
		if *v < minV {
			*v = minV
		}
		if *v > maxV {
			*v = maxV
		}
	}
	clampPct(&cfg.UltraLite5hDropPct, 5, 1, 50)
	clampPct(&cfg.UltraLiteWeeklyDropPct, 1, 0.5, 30)
	clampPct(&cfg.Ultra5hDropPct, 3, 1, 50)
	clampPct(&cfg.UltraWeeklyDropPct, 1, 0.5, 30)
	clampPct(&cfg.Pro5hDropPct, 10, 2, 60)
	clampPct(&cfg.ProWeeklyDropPct, 3, 1, 40)
	clampPct(&cfg.Free5hDropPct, 15, 3, 80)
	clampPct(&cfg.FreeWeeklyDropPct, 5, 1, 50)

	cur := strings.ToUpper(strings.TrimSpace(cfg.DisplayCurrency))
	if _, ok := AGCurrencyCatalog[cur]; !ok {
		cur = "USD"
	}
	cfg.DisplayCurrency = cur

	pm := strings.ToLower(strings.TrimSpace(cfg.PricingMode))
	if pm != "promo" && pm != "standard" {
		pm = "standard"
	}
	cfg.PricingMode = pm
}

// AGUsageEvent 表示从本地 Antigravity 会话数据库解析出的单次模型调用事件。
type AGUsageEvent struct {
	ID              string   `json:"id"`
	ConversationID  string   `json:"conversationId"`
	StepIndex       int      `json:"stepIndex"`
	ProjectName     string   `json:"projectName,omitempty"`
	ProjectPath     string   `json:"projectPath,omitempty"`
	TimestampMs     int64    `json:"timestampMs"`
	Model           string   `json:"model"`
	Role            string   `json:"role,omitempty"`
	Kind            string   `json:"kind,omitempty"`
	AccountEmail    string   `json:"accountEmail,omitempty"`
	InputTokens     int64    `json:"inputTokens"`
	CacheReadTokens int64    `json:"cacheReadTokens"`
	OutputTokens    int64    `json:"outputTokens"`
	ThinkingTokens  int64    `json:"thinkingTokens,omitempty"`
	ResponseTokens  int64    `json:"responseTokens,omitempty"`
	CacheHitPercent *float64 `json:"cacheHitPercent,omitempty"`
	TTFTMs          *float64 `json:"ttftMs,omitempty"`
	StreamingMs     *float64 `json:"streamingMs,omitempty"`
	DurationMs      *float64 `json:"durationMs,omitempty"`
	TPSDurationMs   *float64 `json:"tpsDurationMs,omitempty"`
	TPS             *float64 `json:"tps,omitempty"`
	WholeTPS        *float64 `json:"wholeTps,omitempty"`
	TPSMode         string   `json:"tpsMode,omitempty"`
	CostUsd         *float64 `json:"costUsd,omitempty"`
	Status          string   `json:"status"` // "success" | "error" | "recorded"
	Error           string   `json:"error,omitempty"`
	Retries         int      `json:"retries,omitempty"`
	RetryErrors     []string `json:"retryErrors,omitempty"`
	CacheAnomaly    *AGCacheAnomaly `json:"cacheAnomaly,omitempty"`
}

// AGCacheAnomaly 标注同会话同模型短间隔缓存清空、骤降或连续未命中异常。
type AGCacheAnomaly struct {
	Kind        string  `json:"kind"` // "cleared" | "dropped" | "missed"
	GapMs       int64   `json:"gapMs"`
	PrevHit     float64 `json:"prevHit"`
	CurHit      float64 `json:"curHit"`
	PrevCache   int64   `json:"prevCache"`
	CurCache    int64   `json:"curCache"`
	PrevTotalIn int64   `json:"prevTotalIn"`
}

// AGBucketEstimate 描述单个配额桶（如 Gemini 5h / Weekly）的实测或先验容量预测。
type AGBucketEstimate struct {
	BucketKey          string   `json:"bucketKey"` // "gemini:5h" | "gemini:weekly" | "claude:5h" | "claude:weekly"
	PoolKey            string   `json:"poolKey"`   // "gemini" | "claude"
	Period             string   `json:"period"`    // "5h" | "weekly"
	Label              string   `json:"label"`
	RemainingFraction  float64  `json:"remainingFraction"`
	CycleStartMs       int64    `json:"cycleStartMs"`
	ResetTimeMs        int64    `json:"resetTimeMs,omitempty"`
	PredictedTotalUsd  float64  `json:"predictedTotalUsd"`
	RemainingUsd       float64  `json:"remainingUsd"`
	ObservedCostUsd    float64  `json:"observedCostUsd"`
	ObservedTokens     int64    `json:"observedTokens"`
	ObservedRequests   int      `json:"observedRequests"`
	Confidence         string   `json:"confidence"` // "high" | "medium" | "low" | "prior"
	Source             string   `json:"source"`     // "calibrated" | "ewma" | "prior"
	HasRemoteGap       bool                 `json:"hasRemoteGap,omitempty"`
	ExpectedPacePct    *float64             `json:"expectedPacePct,omitempty"` // 周限额 7 天匀速参考剩余百分比
	Live               *LiveQuotaWindowMeta `json:"live,omitempty"`
}

// AGSmartRefreshRuntimeStatus 描述消费驱动智能刷新引擎对当前活跃账号的实时遥测态。
type AGSmartRefreshRuntimeStatus struct {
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

// AGAccountUsageSummary 为图一账号卡片底部「本轮周用量与预测周额度」摘要行提供的轻量数据。
type AGAccountUsageSummary struct {
	AccountID           string             `json:"accountId"`
	Email               string             `json:"email"`
	Tier                string             `json:"tier"`
	WindowStatus        string             `json:"windowStatus"` // "active" | "unstarted" | "expired" | "fallback"
	WindowStartMs       int64              `json:"windowStartMs"`
	WindowResetMs       int64              `json:"windowResetMs,omitempty"`
	RequestCount        int                `json:"requestCount"`
	SuccessCount        int                `json:"successCount"`
	ErrorCount          int                `json:"errorCount"`
	TotalTokens         int64              `json:"totalTokens"`
	InputTokens         int64              `json:"inputTokens"`
	CacheReadTokens     int64              `json:"cacheReadTokens"`
	OutputTokens        int64              `json:"outputTokens"`
	CacheHitPercent     *float64           `json:"cacheHitPercent,omitempty"`
	CostUsd             float64            `json:"costUsd"`
	CacheSavingsUsd     float64            `json:"cacheSavingsUsd"`
	PredictedWeeklyUsd  float64            `json:"predictedWeeklyUsd"`
	RemainingWeeklyUsd  float64            `json:"remainingWeeklyUsd"`
	Predicted5hUsd      float64            `json:"predicted5hUsd"`
	PredictionSource    string             `json:"predictionSource"`     // "calibrated" | "ewma" | "prior"
	PredictionConfidence string            `json:"predictionConfidence"` // "high" | "medium" | "low" | "prior"
	Buckets             []AGBucketEstimate `json:"buckets,omitempty"`
}

// AGUsageSummariesResponse 为 aihub.antigravityUsageSummaries 的返回体。
type AGUsageSummariesResponse struct {
	UpdatedAtMs  int64                            `json:"updatedAtMs"`
	Currency     string                           `json:"currency"`
	FxRate       float64                          `json:"fxRate"`
	PricingMode  string                           `json:"pricingMode"`
	Summaries    map[string]AGAccountUsageSummary `json:"summaries"` // key: accountID
	SmartRefresh AGSmartRefreshRuntimeStatus      `json:"smartRefresh"`
}

// AGHealthBucket 表示 32 格模型健康时间线单格统计。
type AGHealthBucket struct {
	Good            int `json:"good"`
	Errors          int `json:"errors"`
	Recorded        int `json:"recorded"`
	RetryErrorCount int `json:"retryErrorCount"`
}

// AGSeriesPoint 表示 32 格迷你趋势折线图单点。
type AGSeriesPoint struct {
	Requests int     `json:"requests"`
	Tokens   int64   `json:"tokens"`
	CostUsd  float64 `json:"costUsd"`
}

// AGHeatmapCell 表示 371 格用量热力图单格。
type AGHeatmapCell struct {
	StartMs  int64   `json:"startMs"`
	EndMs    int64   `json:"endMs"`
	Requests int     `json:"requests"`
	Tokens   int64   `json:"tokens"`
	CostUsd  float64 `json:"costUsd"`
}

// AGModelStat 描述概览中单个模型的汇总性能、缓存与费用。
type AGModelStat struct {
	ID              string           `json:"id"`
	Requests        int              `json:"requests"`
	Success         int              `json:"success"`
	Errors          int              `json:"errors"`
	Recorded        int              `json:"recorded"`
	RetryErrorCount int              `json:"retryErrorCount"`
	Tokens          int64            `json:"tokens"`
	InputTokens     int64            `json:"inputTokens"`
	CacheReadTokens int64            `json:"cacheReadTokens"`
	OutputTokens    int64            `json:"outputTokens"`
	ThinkingTokens  int64            `json:"thinkingTokens"`
	CacheHitPercent *float64         `json:"cacheHitPercent,omitempty"`
	CostUsd         *float64         `json:"costUsd,omitempty"`
	Priced          int              `json:"priced"`
	AvgTTFTMs       *float64         `json:"avgTtftMs,omitempty"`
	P50TTFTMs       *float64         `json:"p50TtftMs,omitempty"`
	P90TTFTMs       *float64         `json:"p90TtftMs,omitempty"`
	AvgTPS          *float64         `json:"avgTps,omitempty"`
	PeakTPS         *float64         `json:"peakTps,omitempty"`
	HealthBuckets   []AGHealthBucket `json:"healthBuckets"`
}

// AGUsageDashboardQuery 为 aihub.antigravityUsageDashboard 的入参。
type AGUsageDashboardQuery struct {
	Preset       string `json:"preset"`       // "weeklyQuota" | "today" | "24h" | "yesterday" | "week" | "30d" | "all"
	AccountEmail string `json:"accountEmail"` // "" 或 "all" 表示全部；"__unattributed__" 表示历史未归属
	ModelFilter  string `json:"modelFilter,omitempty"`
	ForceScan    bool   `json:"forceScan,omitempty"`
}

// AGUsageDashboardResult 为图二「概览」及「额度与价格」页签提供的全量聚合快照。
type AGUsageDashboardResult struct {
	UpdatedAtMs        int64                       `json:"updatedAtMs"`
	Preset             string                      `json:"preset"`
	RangeStartMs       int64                       `json:"rangeStartMs"`
	RangeEndMs         int64                       `json:"rangeEndMs"`
	RangeResetMs       int64                       `json:"rangeResetMs,omitempty"`
	RangeStatus        string                      `json:"rangeStatus"`
	ActiveAccountEmail string                      `json:"activeAccountEmail,omitempty"`
	SelectedAccount    string                      `json:"selectedAccount"`
	AvailableAccounts  []string                    `json:"availableAccounts"`
	HasUnattributed    bool                        `json:"hasUnattributed"`
	TotalRequests      int                         `json:"totalRequests"`
	SuccessCount       int                         `json:"successCount"`
	ErrorCount         int                         `json:"errorCount"`
	RecordedCount      int                         `json:"recordedCount"`
	RetryErrorCount    int                         `json:"retryErrorCount"`
	TotalTokens        int64                       `json:"totalTokens"`
	InputTokens        int64                       `json:"inputTokens"`
	CacheReadTokens    int64                       `json:"cacheReadTokens"`
	OutputTokens       int64                       `json:"outputTokens"`
	ThinkingTokens     int64                       `json:"thinkingTokens"`
	CacheHitPercent    *float64                    `json:"cacheHitPercent,omitempty"`
	CostUsd            *float64                    `json:"costUsd,omitempty"`
	PricedCount        int                         `json:"pricedCount"`
	AvgCostUsd         *float64                    `json:"avgCostUsd,omitempty"`
	CacheSavingsUsd    float64                     `json:"cacheSavingsUsd"`
	Currency           string                      `json:"currency"`
	FxRate             float64                     `json:"fxRate"`
	PricingMode        string                      `json:"pricingMode"`
	Series             []AGSeriesPoint             `json:"series"`
	Heatmap            []AGHeatmapCell             `json:"heatmap"`
	Models             []AGModelStat               `json:"models"`
	BucketEstimates    []AGBucketEstimate          `json:"bucketEstimates,omitempty"`
	SmartRefresh       AGSmartRefreshRuntimeStatus `json:"smartRefresh"`
}

// AGUsageEventsQuery 为 aihub.antigravityUsageEvents 的入参。
type AGUsageEventsQuery struct {
	ErrorsOnly   bool   `json:"errorsOnly"`
	Query        string `json:"query,omitempty"`
	AccountEmail string `json:"accountEmail,omitempty"` // "" / "all" / "__unattributed__" / 具体邮箱
	Model        string `json:"model,omitempty"`        // 精确模型名或 "all"
	ModelGroup   string `json:"modelGroup,omitempty"`   // 归一化模型 ID（用于从概览下钻）
	Status       string `json:"status,omitempty"`       // "all" | "success" | "error" | "recorded" | "cache-drop"
	Offset       int    `json:"offset,omitempty"`
	Limit        int    `json:"limit,omitempty"`
	ForceScan    bool   `json:"forceScan,omitempty"`
}

// AGUsageEventsPage 为图三「请求事件 / 错误事件」分页响应。
type AGUsageEventsPage struct {
	UpdatedAtMs       int64          `json:"updatedAtMs"`
	Total             int            `json:"total"`
	Offset            int            `json:"offset"`
	Limit             int            `json:"limit"`
	HasMore           bool           `json:"hasMore"`
	Currency          string         `json:"currency"`
	FxRate            float64        `json:"fxRate"`
	PricingMode       string         `json:"pricingMode"`
	AvailableAccounts []string       `json:"availableAccounts"`
	AvailableModels   []string       `json:"availableModels"`
	HasUnattributed   bool           `json:"hasUnattributed"`
	AnomalyCount      int            `json:"anomalyCount"`
	Items             []AGUsageEvent `json:"items"`
}

// AGPricingRate 描述单模型每百万 Token 的官方参考价格（USD）。
type AGPricingRate struct {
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

// AGPricingState 描述定价表与多币种汇率的当前状态。
type AGPricingState struct {
	Rates       []AGPricingRate    `json:"rates"`
	CheckedAt   string             `json:"checkedAt"`
	Source      string             `json:"source"`
	Status      string             `json:"status"` // "snapshot" | "live"
	Currency    string             `json:"currency"`
	PricingMode string             `json:"pricingMode"`
	FxRates     map[string]float64 `json:"fxRates"`
	FxUpdatedAt int64              `json:"fxUpdatedAt,omitempty"`
	FxSource    string             `json:"fxSource,omitempty"`
}
