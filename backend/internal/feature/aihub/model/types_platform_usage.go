package model

// PlatformUsageCapabilities 描述某一平台用量统计的能力边界与诚实提示。
type PlatformUsageCapabilities struct {
	Platform            string `json:"platform"`
	Mode                string `json:"mode"`                // "token_full" | "token_session" | "token_conditional" | "credits_snapshot"
	SourceKind          string `json:"sourceKind"`          // "local" | "cloud" | "hybrid"
	SourceLabel         string `json:"sourceLabel"`         // "本地会话" | "云端账单" | "混合双源" | "积分快照"
	HasCacheMetrics     bool   `json:"hasCacheMetrics"`     // 是否支持真实缓存命中率与缓存节省
	HasLatencyMetrics   bool   `json:"hasLatencyMetrics"`   // 是否具备首字/流式耗时指标
	HasErrorEvents      bool   `json:"hasErrorEvents"`      // 是否具备错误/限频事件流水
	HasBucketPrediction bool   `json:"hasBucketPrediction"` // 是否支持周期总额预测校准
	HasPricingTable     bool   `json:"hasPricingTable"`     // 是否展示参考模型单价表
	HasSmartRefresh     bool   `json:"hasSmartRefresh"`     // 是否挂载消费驱动智能刷新
	CanManualSync       bool   `json:"canManualSync"`       // 是否允许手动重扫/同步
	DataSourceHint      string `json:"dataSourceHint"`      // 数据来源简述
	LimitationNotice    string `json:"limitationNotice,omitempty"`
}

// KiroCreditsDeltaEntry 记录 Kiro 每次刷新观察到的 Prompt Credits 消耗快照与区间增量。
type KiroCreditsDeltaEntry struct {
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

// PlatformAccountUsageSummary 为各平台账号卡片底部摘要行提供统一的轻量数据（与 AGAccountUsageSummary 字段兼容超集）。
type PlatformAccountUsageSummary struct {
	AccountID            string             `json:"accountId"`
	AccountKey           string             `json:"accountKey"`
	Email                string             `json:"email"`
	Tier                 string             `json:"tier"`
	WindowStatus         string             `json:"windowStatus"` // "active" | "unstarted" | "expired" | "fallback"
	WindowStartMs        int64              `json:"windowStartMs"`
	WindowResetMs        int64              `json:"windowResetMs,omitempty"`
	RequestCount         int                `json:"requestCount"`
	SuccessCount         int                `json:"successCount"`
	ErrorCount           int                `json:"errorCount"`
	TotalTokens          int64              `json:"totalTokens"`
	InputTokens          int64              `json:"inputTokens"`
	CacheReadTokens      int64              `json:"cacheReadTokens"`
	OutputTokens         int64              `json:"outputTokens"`
	CacheHitPercent      *float64           `json:"cacheHitPercent,omitempty"`
	CostUsd              float64            `json:"costUsd"`
	CacheSavingsUsd      float64            `json:"cacheSavingsUsd"`
	PredictedWeeklyUsd   float64            `json:"predictedWeeklyUsd"`
	RemainingWeeklyUsd   float64            `json:"remainingWeeklyUsd"`
	Predicted5hUsd       float64            `json:"predicted5hUsd"`
	PredictionSource     string             `json:"predictionSource"`     // "official" | "calibrated" | "ewma" | "prior"
	PredictionConfidence string             `json:"predictionConfidence"` // "official" | "high" | "medium" | "low" | "prior"
	Buckets              []AGBucketEstimate `json:"buckets,omitempty"`

	// 跨平台扩展字段
	MetricMode       string   `json:"metricMode"`                 // "usd_budget" | "usd_spent_only" | "credits_ledger"
	PeriodLabel      string   `json:"periodLabel,omitempty"`      // "周额" | "月额" | "周期" | "近7天"
	OfficialCostUsd  *float64 `json:"officialCostUsd,omitempty"`  // 官方账单直接给出的本轮花费（如 Cursor / Trae 国际）
	OfficialLimitUsd *float64 `json:"officialLimitUsd,omitempty"` // 官方账单直接给出的本轮上限
	CreditsUsed      *float64 `json:"creditsUsed,omitempty"`      // 积分制平台已耗积分（Trae CN / Qoder / WorkBuddy / Kiro）
	CreditsTotal     *float64 `json:"creditsTotal,omitempty"`     // 积分制平台总积分
	DailyBurnCredits *float64 `json:"dailyBurnCredits,omitempty"` // 日均积分燃尽（Kiro 快照）
	EstDaysLeft      *float64 `json:"estDaysLeft,omitempty"`      // 预计可用天数（Kiro 快照）
	SyncStatus       string   `json:"syncStatus,omitempty"`       // "ready" | "no_local_logs" | "cloud_unfetched" | "cloud_unavailable"
	SyncHint         string   `json:"syncHint,omitempty"`
}

// PlatformUsageSummariesResponse 为 aihub.platformUsageSummaries 的返回体。
type PlatformUsageSummariesResponse struct {
	Platform     string                                 `json:"platform"`
	UpdatedAtMs  int64                                  `json:"updatedAtMs"`
	Currency     string                                 `json:"currency"`
	FxRate       float64                                `json:"fxRate"`
	PricingMode  string                                 `json:"pricingMode"`
	Capabilities PlatformUsageCapabilities              `json:"capabilities"`
	Summaries    map[string]PlatformAccountUsageSummary `json:"summaries"` // key: accountID
	SmartRefresh *AGSmartRefreshRuntimeStatus           `json:"smartRefresh,omitempty"`
}

// PlatformUsageDashboardQuery 为 aihub.platformUsageDashboard 的入参。
type PlatformUsageDashboardQuery struct {
	Platform     string `json:"platform"`
	Preset       string `json:"preset"`       // "weeklyQuota" | "today" | "24h" | "yesterday" | "week" | "30d" | "all"
	AccountEmail string `json:"accountEmail"` // 兼容 Antigravity 参数名
	AccountKey   string `json:"accountKey,omitempty"`
	ModelFilter  string `json:"modelFilter,omitempty"`
	ForceScan    bool   `json:"forceScan,omitempty"`
}

// PlatformUsageDashboardResult 为多平台统计浮窗「概览」与「额度与价格」页签返回体。
type PlatformUsageDashboardResult struct {
	Platform           string                       `json:"platform"`
	Capabilities       PlatformUsageCapabilities    `json:"capabilities"`
	UpdatedAtMs        int64                        `json:"updatedAtMs"`
	Preset             string                       `json:"preset"`
	RangeStartMs       int64                        `json:"rangeStartMs"`
	RangeEndMs         int64                        `json:"rangeEndMs"`
	RangeResetMs       int64                        `json:"rangeResetMs,omitempty"`
	RangeStatus        string                       `json:"rangeStatus"`
	ActiveAccountEmail string                       `json:"activeAccountEmail,omitempty"`
	SelectedAccount    string                       `json:"selectedAccount"`
	AvailableAccounts  []string                     `json:"availableAccounts"`
	HasUnattributed    bool                         `json:"hasUnattributed"`
	TotalRequests      int                          `json:"totalRequests"`
	SuccessCount       int                          `json:"successCount"`
	ErrorCount         int                          `json:"errorCount"`
	RecordedCount      int                          `json:"recordedCount"`
	RetryErrorCount    int                          `json:"retryErrorCount"`
	TotalTokens        int64                        `json:"totalTokens"`
	InputTokens        int64                        `json:"inputTokens"`
	CacheReadTokens    int64                        `json:"cacheReadTokens"`
	OutputTokens       int64                        `json:"outputTokens"`
	ThinkingTokens     int64                        `json:"thinkingTokens"`
	CacheHitPercent    *float64                     `json:"cacheHitPercent,omitempty"`
	CostUsd            *float64                     `json:"costUsd,omitempty"`
	PricedCount        int                          `json:"pricedCount"`
	AvgCostUsd         *float64                     `json:"avgCostUsd,omitempty"`
	CacheSavingsUsd    float64                      `json:"cacheSavingsUsd"`
	Currency           string                       `json:"currency"`
	FxRate             float64                      `json:"fxRate"`
	PricingMode        string                       `json:"pricingMode"`
	Series             []AGSeriesPoint              `json:"series"`
	Heatmap            []AGHeatmapCell              `json:"heatmap"`
	Models             []AGModelStat                `json:"models"`
	BucketEstimates    []AGBucketEstimate           `json:"bucketEstimates,omitempty"`
	SmartRefresh       *AGSmartRefreshRuntimeStatus `json:"smartRefresh,omitempty"`
	SyncStatus         string                       `json:"syncStatus,omitempty"`
	SyncHint           string                       `json:"syncHint,omitempty"`
	CreditsUsed        *float64                     `json:"creditsUsed,omitempty"`
	CreditsTotal       *float64                     `json:"creditsTotal,omitempty"`
	DailyBurnCredits   *float64                     `json:"dailyBurnCredits,omitempty"`
	EstDaysLeft        *float64                     `json:"estDaysLeft,omitempty"`
	CreditsLedger      []KiroCreditsDeltaEntry      `json:"creditsLedger,omitempty"`
}

// PlatformUsageEventsQuery 为 aihub.platformUsageEvents 的入参。
type PlatformUsageEventsQuery struct {
	Platform     string `json:"platform"`
	ErrorsOnly   bool   `json:"errorsOnly"`
	Query        string `json:"query,omitempty"`
	AccountEmail string `json:"accountEmail,omitempty"`
	AccountKey   string `json:"accountKey,omitempty"`
	Model        string `json:"model,omitempty"`
	ModelGroup   string `json:"modelGroup,omitempty"`
	Status       string `json:"status,omitempty"`
	Offset       int    `json:"offset,omitempty"`
	Limit        int    `json:"limit,omitempty"`
	ForceScan    bool   `json:"forceScan,omitempty"`
}

// PlatformUsageEventsPage 为多平台「请求事件 / 错误事件」分页响应。
type PlatformUsageEventsPage struct {
	Platform          string                    `json:"platform"`
	Capabilities      PlatformUsageCapabilities `json:"capabilities"`
	UpdatedAtMs       int64                     `json:"updatedAtMs"`
	Total             int                       `json:"total"`
	Offset            int                       `json:"offset"`
	Limit             int                       `json:"limit"`
	HasMore           bool                      `json:"hasMore"`
	Currency          string                    `json:"currency"`
	FxRate            float64                   `json:"fxRate"`
	PricingMode       string                    `json:"pricingMode"`
	AvailableAccounts []string                  `json:"availableAccounts"`
	AvailableModels   []string                  `json:"availableModels"`
	HasUnattributed   bool                      `json:"hasUnattributed"`
	AnomalyCount      int                       `json:"anomalyCount"`
	SyncStatus        string                    `json:"syncStatus,omitempty"`
	SyncHint          string                    `json:"syncHint,omitempty"`
	Items             []AGUsageEvent            `json:"items"`
}

// PlatformPricingState 为 aihub.platformUsagePricing 返回体（与 AGPricingState 字段兼容）。
type PlatformPricingState struct {
	Platform    string             `json:"platform"`
	Rates       []AGPricingRate    `json:"rates"`
	CheckedAt   string             `json:"checkedAt"`
	Source      string             `json:"source"`
	Status      string             `json:"status"`
	Currency    string             `json:"currency"`
	PricingMode string             `json:"pricingMode"`
	FxRates     map[string]float64 `json:"fxRates"`
	FxUpdatedAt int64              `json:"fxUpdatedAt,omitempty"`
	FxSource    string             `json:"fxSource,omitempty"`
}

func PlatformUsageCapabilitiesFor(platformID string) PlatformUsageCapabilities {
	switch platformID {
	case PlatformAntigravity:
		return PlatformUsageCapabilities{
			Platform:            PlatformAntigravity,
			Mode:                "token_full",
			SourceKind:          "local",
			SourceLabel:         "本地会话库",
			HasCacheMetrics:     true,
			HasLatencyMetrics:   true,
			HasErrorEvents:      true,
			HasBucketPrediction: true,
			HasPricingTable:     true,
			HasSmartRefresh:     true,
			CanManualSync:       true,
			DataSourceHint:      "本地只读扫描 ~/.gemini/antigravity/conversations/*.db",
		}
	case PlatformCodex:
		return PlatformUsageCapabilities{
			Platform:            PlatformCodex,
			Mode:                "token_full",
			SourceKind:          "local",
			SourceLabel:         "本地会话 JSONL",
			HasCacheMetrics:     true,
			HasLatencyMetrics:   false,
			HasErrorEvents:      true,
			HasBucketPrediction: true,
			HasPricingTable:     true,
			HasSmartRefresh:     false,
			CanManualSync:       true,
			DataSourceHint:      "本地增量扫描 ~/.codex/sessions、archived_sessions 与 WSL 会话日志（零网络）",
			LimitationNotice:    "Codex 本地 rollout JSONL 未记录单次首字延迟（TTFT）与流式分段速度，故延迟列显示为 -。",
		}
	case PlatformTrae:
		return PlatformUsageCapabilities{
			Platform:            PlatformTrae,
			Mode:                "token_session",
			SourceKind:          "cloud",
			SourceLabel:         "云端官方账单",
			HasCacheMetrics:     true,
			HasLatencyMetrics:   false,
			HasErrorEvents:      false,
			HasBucketPrediction: true,
			HasPricingTable:     true,
			HasSmartRefresh:     false,
			CanManualSync:       true,
			DataSourceHint:      "按需同步 Trae 官方 query_user_usage_group_by_session 账单并归档本地（天然精准分账号）",
			LimitationNotice:    "Trae 云端接口按 Session 会话粒度聚合，不提供单步 TTFT/TPS、短间隔缓存骤降或客户端报错明细。",
		}
	case PlatformQoder:
		return PlatformUsageCapabilities{
			Platform:            PlatformQoder,
			Mode:                "token_full",
			SourceKind:          "local",
			SourceLabel:         "本地缓存库 + JSONL",
			HasCacheMetrics:     true,
			HasLatencyMetrics:   false,
			HasErrorEvents:      false,
			HasBucketPrediction: true,
			HasPricingTable:     true,
			HasSmartRefresh:     false,
			CanManualSync:       true,
			DataSourceHint:      "只读解析 Qoder / QoderCN local.db（仅元数据，不读正文）与 ~/.qoder/projects JSONL",
			LimitationNotice:    "当使用 Qoder Auto 自动路由模型时，费用按主流编码模型加权参考价估算；国内版与国际版按独立时间线隔离归属。",
		}
	case PlatformCursor:
		return PlatformUsageCapabilities{
			Platform:            PlatformCursor,
			Mode:                "token_conditional",
			SourceKind:          "cloud",
			SourceLabel:         "云端账单明细",
			HasCacheMetrics:     true,
			HasLatencyMetrics:   false,
			HasErrorEvents:      false,
			HasBucketPrediction: true,
			HasPricingTable:     true,
			HasSmartRefresh:     false,
			CanManualSync:       true,
			DataSourceHint:      "按需三路回退同步 Cursor Dashboard 账单明细（V2 Billing → Filtered Events → CSV）并本地归档",
			LimitationNotice:    "Cursor 频繁调整 Dashboard 网页接口且偶发 Cloudflare 限流；若某账号暂无法拉取事件明细，卡片将兜底展示官方周期账单美元数。",
		}
	case PlatformWorkBuddy:
		return PlatformUsageCapabilities{
			Platform:            PlatformWorkBuddy,
			Mode:                "token_conditional",
			SourceKind:          "hybrid",
			SourceLabel:         "本地 JSONL + 日志",
			HasCacheMetrics:     true,
			HasLatencyMetrics:   true,
			HasErrorEvents:      true,
			HasBucketPrediction: true,
			HasPricingTable:     true,
			HasSmartRefresh:     false,
			CanManualSync:       true,
			DataSourceHint:      "扫描 ~/.workbuddy / ~/.workbuddy-ai / ~/.codebuddy 本地 JSONL 会话，并提取本地日志 429 限频事件",
			LimitationNotice:    "腾讯官方计费接口暂不提供单次请求 Token 明细；若当前 WorkBuddy 版本未落盘含 usage 的本地 JSONL，卡片将诚实回退展示积分包已耗汇总。",
		}
	default: // PlatformKiro
		return PlatformUsageCapabilities{
			Platform:            PlatformKiro,
			Mode:                "credits_snapshot",
			SourceKind:          "local",
			SourceLabel:         "积分变动快照",
			HasCacheMetrics:     false,
			HasLatencyMetrics:   false,
			HasErrorEvents:      false,
			HasBucketPrediction: false,
			HasPricingTable:     false,
			HasSmartRefresh:     false,
			CanManualSync:       false,
			DataSourceHint:      "记录每次刷新 Kiro Get-Usage-Limits 观测到的 Prompt Credits 变动快照与燃尽速率",
			LimitationNotice:    "Kiro 官方接口与 IDE 本地存储均未暴露单次请求的真实 Token 与缓存命中数据；为避免估算误导，此处仅展示真实 Credits 消耗快照趋势与刷新扣减流水。",
		}
	}
}
