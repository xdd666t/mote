package model

const (
	PlatformCodex       = "codex"
	PlatformAntigravity = "antigravity"
	PlatformWorkBuddy   = "workbuddy"
	PlatformTrae        = "trae"
	PlatformQoder       = "qoder"
	PlatformKiro        = "kiro"
	PlatformCursor      = "cursor"
)

// WorkBuddyAutoCheckinSettings 配置国内版 WorkBuddy 每日错峰自动签到窗口。
type WorkBuddyAutoCheckinSettings struct {
	Enabled   bool   `json:"enabled"`
	StartTime string `json:"startTime"` // "HH:MM", 默认 "08:30"
	EndTime   string `json:"endTime"`   // "HH:MM", 默认 "10:30"
}

// AutoBackupSettings 配置 AI 额度中心的本地定时自动备份策略。
type AutoBackupSettings struct {
	Enabled       bool   `json:"enabled"`
	IntervalHours int    `json:"intervalHours"` // 默认 24
	RetentionDays int    `json:"retentionDays"` // 默认 15
	MaxCount      int    `json:"maxCount"`      // 默认 20
	Format        string `json:"format"`        // "vault" | "encrypted"
	LastBackupAt  int64  `json:"lastBackupAt,omitempty"`
}

// QuotaRefreshCustomProfile 独立持久化「自定义」模式下的完整刷新与推算配置，避免切换预设模式后丢失用户自定义参数。
type QuotaRefreshCustomProfile struct {
	ActiveRefreshMinutes       int                             `json:"activeRefreshMinutes"`
	AutoRefreshMinutes         int                             `json:"autoRefreshMinutes"`
	CodexRefreshPlanFilter     []string                        `json:"codexRefreshPlanFilter,omitempty"`
	AntigravityStrictCLIMode   bool                            `json:"antigravityStrictCliMode"`
	AntigravitySmartRefresh    AntigravitySmartRefreshSettings `json:"antigravitySmartRefresh"`
	LiveQuotaProjectionEnabled bool                            `json:"liveQuotaProjectionEnabled"`
	QuotaRefreshStrategy       QuotaRefreshStrategySettings    `json:"quotaRefreshStrategy"`
}

// AIHubSettings 持久化用户的刷新、三端联动、WSL、自动签到、守护与自动备份偏好。
type AIHubSettings struct {
	ActiveRefreshMinutes    int                          `json:"activeRefreshMinutes"` // 0 | 1 | 2 | 5，当前活跃账号高频刷新
	AutoRefreshMinutes      int                          `json:"autoRefreshMinutes"`   // 0 | 5 | 15 | 30 | 60，全量低频巡检
	CodexRefreshPlanFilter  []string                     `json:"codexRefreshPlanFilter,omitempty"`
	RestartOnSwitch         bool                         `json:"restartOnSwitch"`
	PrivacyMode             bool                         `json:"privacyMode"`
	CustomClientPaths       map[string]string            `json:"customClientPaths,omitempty"`
	CodexSyncWSL            bool                         `json:"codexSyncWsl"`
	CodexWSLConfigDir       string                       `json:"codexWslConfigDir,omitempty"`
	CodexRestartAppOnSwitch bool                         `json:"codexRestartAppOnSwitch"`
	CodexSpecifiedAppPath   string                       `json:"codexSpecifiedAppPath,omitempty"`
	AntigravitySyncIDE       bool                            `json:"antigravitySyncIde"`
	AntigravitySyncCLI       bool                            `json:"antigravitySyncCli"`
	AntigravityStrictCLIMode   bool                            `json:"antigravityStrictCliMode"`
	AntigravitySmartRefresh    AntigravitySmartRefreshSettings `json:"antigravitySmartRefresh"`
	LiveQuotaProjectionEnabled bool                            `json:"liveQuotaProjectionEnabled"`
	QuotaRefreshStrategy       QuotaRefreshStrategySettings    `json:"quotaRefreshStrategy"`
	QuotaRefreshCustomProfile  *QuotaRefreshCustomProfile      `json:"quotaRefreshCustomProfile,omitempty"`
	WorkBuddyAutoCheckin     WorkBuddyAutoCheckinSettings    `json:"workbuddyAutoCheckin"`
	TraeAutoCheckin          TraeAutoCheckinSettings      `json:"traeAutoCheckin"`
	QoderAutoCheckin         QoderAutoCheckinSettings     `json:"qoderAutoCheckin"`
	AutoBackup              AutoBackupSettings           `json:"autoBackup"`
	AutoGuard               AutoGuardSettings            `json:"autoGuard"`
	WakeupRiskAccepted      bool                         `json:"wakeupRiskAccepted"`
}

// ClientTargetStatus 描述单平台下某一具体本机端（如 Antigravity Desktop / IDE / CLI 或 Codex Default / WSL）的实时对账态。
type ClientTargetStatus struct {
	ID              string `json:"id"`
	Label           string `json:"label"`
	Detected        bool   `json:"detected"`
	Running         bool   `json:"running"`
	Path            string `json:"path,omitempty"`
	ActiveAccountID string `json:"activeAccountId,omitempty"`
	ActiveLabel     string `json:"activeLabel,omitempty"`
	Synced          bool   `json:"synced"`
	Detail          string `json:"detail,omitempty"`
}

// PlatformClientStatus 描述本机三大客户端的实时探测、运行态与磁盘对账状态。
type PlatformClientStatus struct {
	Platform         string               `json:"platform"` // "codex" | "antigravity" | "workbuddy"
	DisplayName      string               `json:"displayName"`
	Detected         bool                 `json:"detected"`
	Running          bool                 `json:"running"`
	CredentialPath   string               `json:"credentialPath"`
	ClientExePath    string               `json:"clientExePath,omitempty"`
	ClientExeExists  bool                 `json:"clientExeExists"`
	InstallKind      string               `json:"installKind,omitempty"`      // "msix" | "exe" | "none"
	StoreAppID       string               `json:"storeAppId,omitempty"`       // Windows Store AppUserModelId
	InstalledVersion string               `json:"installedVersion,omitempty"` // MSIX / 客户端版本
	ActiveAccountID  string               `json:"activeAccountId,omitempty"`
	ActiveLabel      string               `json:"activeLabel,omitempty"`
	DiskMatched      bool                 `json:"diskMatched"`
	SyncWarning      string               `json:"syncWarning,omitempty"`
	Detail           string               `json:"detail,omitempty"`
	Targets          []ClientTargetStatus `json:"targets,omitempty"`
}

// AccountGroup 表示按平台划分的自定义账号分组（兼容导入 cockpit-tools 分组）。
type AccountGroup struct {
	ID        string `json:"id"`
	Platform  string `json:"platform"`
	Name      string `json:"name"`
	Order     int    `json:"order"`
	CreatedAt int64  `json:"createdAt"`
}

// AccountTag 表示按平台划分的自定义账号标签（与 AccountGroup 同级的一等实体）。
type AccountTag struct {
	ID        string `json:"id"`
	Platform  string `json:"platform"`
	Name      string `json:"name"`
	Order     int    `json:"order"`
	CreatedAt int64  `json:"createdAt"`
}

// OAuthSessionView 描述当前进行中的 OAuth / 设备码授权状态。
type OAuthSessionView struct {
	Platform        string `json:"platform"`
	Mode            string `json:"mode"` // "browser" | "device"
	LoginID         string `json:"loginId"`
	AuthURL         string `json:"authUrl"`
	UserCode        string `json:"userCode,omitempty"`
	CallbackHint    string `json:"callbackHint,omitempty"`
	ReauthAccountID string `json:"reauthAccountId,omitempty"`
	Status          string `json:"status"` // "pending" | "completed" | "failed" | "cancelled"
	Error           string `json:"error,omitempty"`
	Warning         string `json:"warning,omitempty"`
	ValidationURL   string `json:"validationUrl,omitempty"`
	ExpiresAt       int64  `json:"expiresAt"` // Unix ms
}

// CodexQuota 真实 Codex 5h 主窗口、7d 周窗口与重置次数。
type CodexQuota struct {
	HourlyPercentage      int                  `json:"hourlyPercentage"`
	HourlyResetAt         int64                `json:"hourlyResetAt,omitempty"`       // Unix ms
	HourlyWindowMinutes   int64                `json:"hourlyWindowMinutes,omitempty"` // 默认 300
	HourlyPresent         bool                 `json:"hourlyPresent"`
	HourlyLive            *LiveQuotaWindowMeta `json:"hourlyLive,omitempty"`
	WeeklyPercentage      int                  `json:"weeklyPercentage"`
	WeeklyResetAt         int64                `json:"weeklyResetAt,omitempty"`       // Unix ms
	WeeklyWindowMinutes   int64                `json:"weeklyWindowMinutes,omitempty"` // 默认 10080
	WeeklyPresent         bool                 `json:"weeklyPresent"`
	WeeklyLive            *LiveQuotaWindowMeta `json:"weeklyLive,omitempty"`
	ResetCreditsAvailable int   `json:"resetCreditsAvailable,omitempty"`
	CodeReviewPercentage  int   `json:"codeReviewPercentage,omitempty"`
	CodeReviewPresent     bool  `json:"codeReviewPresent,omitempty"`
	UpdatedAt             int64 `json:"updatedAt"` // Unix ms
}

// CodexAccountRecord 为返回前端的零凭据公开 Codex 账号视图。
type CodexAccountRecord struct {
	ID                      string      `json:"id"`
	Email                   string      `json:"email"`
	DisplayName             string      `json:"displayName,omitempty"`
	AccountName             string      `json:"accountName,omitempty"`
	AccountStructure        string      `json:"accountStructure,omitempty"` // personal | workspace
	AuthMode                string      `json:"authMode"`                   // "oauth" | "apikey"
	APIProviderMode         string      `json:"apiProviderMode,omitempty"`  // openai_builtin | custom
	PlanType                string      `json:"planType,omitempty"`
	SubscriptionActiveUntil string      `json:"subscriptionActiveUntil,omitempty"`
	AccountID               string      `json:"accountId,omitempty"`
	OrganizationID          string      `json:"organizationId,omitempty"`
	UserID                  string      `json:"userId,omitempty"`
	APIBaseURL              string      `json:"apiBaseUrl,omitempty"`
	APIModel                string      `json:"apiModel,omitempty"`
	APIKeyMasked            string      `json:"apiKeyMasked,omitempty"`
	HasRefreshToken         bool        `json:"hasRefreshToken"`
	HasAccessToken          bool        `json:"hasAccessToken"`
	TokenGeneration         int64       `json:"tokenGeneration,omitempty"`
	TokenUpdatedAt          int64       `json:"tokenUpdatedAt,omitempty"`
	Quota                   *CodexQuota `json:"quota,omitempty"`
	QuotaError              string      `json:"quotaError,omitempty"`
	RequiresReauth          bool        `json:"requiresReauth"`
	ReauthReason            string      `json:"reauthReason,omitempty"`
	TokenRevoked            bool        `json:"tokenRevoked,omitempty"`
	Disabled                bool        `json:"disabled"`
	DisabledReason          string      `json:"disabledReason,omitempty"`
	DeviceRestricted        bool        `json:"deviceRestricted,omitempty"`
	DeviceRestrictedReason  string      `json:"deviceRestrictedReason,omitempty"`
	GroupID                 string      `json:"groupId,omitempty"`
	Tags                    []string    `json:"tags,omitempty"`
	Notes                   string      `json:"notes,omitempty"`
	Priority                int         `json:"priority"`
	CreatedAt               int64       `json:"createdAt"`
	LastUsedAt              int64       `json:"lastUsedAt"`
	LastSwitchedAt          int64       `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt         int64       `json:"lastRefreshedAt"`
}

// AntigravityCredit 表示付费账号返回的 AI Credits。
type AntigravityCredit struct {
	CreditType string `json:"creditType"`
	Amount     string `json:"amount"`
	MinUsage   string `json:"minUsage,omitempty"`
}

// AntigravityQuotaBucket 表示 Gemini / Claude 的 5h / Weekly 配额窗口。
type AntigravityQuotaBucket struct {
	Key               string   `json:"key"`
	Group             string   `json:"group"`
	Period            string   `json:"period"`
	Label             string   `json:"label"`
	Percentage        int      `json:"percentage"`
	RemainingFraction *float64 `json:"remainingFraction,omitempty"`
	ResetAt           int64                `json:"resetAt,omitempty"`
	ResetRaw          string               `json:"resetRaw,omitempty"`
	Exhausted         bool                 `json:"exhausted"`
	Live              *LiveQuotaWindowMeta `json:"live,omitempty"`
}

// AntigravityModelQuota 表示单个模型的独立配额余量与重置时间。
type AntigravityModelQuota struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	Percentage  int    `json:"percentage"`
	ResetAt     int64  `json:"resetAt,omitempty"`
	ResetRaw    string `json:"resetRaw,omitempty"`
}

// AntigravityQuota 聚合 Antigravity Cloud Code 配额快照。
type AntigravityQuota struct {
	SubscriptionTier string                   `json:"subscriptionTier,omitempty"` // FREE | PRO | ULTRA
	TierID           string                   `json:"tierId,omitempty"`
	ProjectID        string                   `json:"projectId,omitempty"`
	IsGCPTos         bool                     `json:"isGcpTos"`
	IsForbidden      bool                     `json:"isForbidden"`
	Stale            bool                     `json:"stale"`
	Credits          []AntigravityCredit      `json:"credits,omitempty"`
	Buckets          []AntigravityQuotaBucket `json:"buckets,omitempty"`
	Models           []AntigravityModelQuota  `json:"models,omitempty"`
	UpdatedAt        int64                    `json:"updatedAt"`
}

// AntigravityAccountRecord 为返回前端的零凭据公开 Antigravity 账号视图。
type AntigravityAccountRecord struct {
	ID              string            `json:"id"`
	Email           string            `json:"email"`
	DisplayName     string            `json:"displayName,omitempty"`
	ProjectID       string            `json:"projectId,omitempty"`
	IsGCPTos        bool              `json:"isGcpTos"`
	PendingOAuth    bool              `json:"pendingOAuth"`
	Disabled        bool              `json:"disabled"`
	DisabledReason  string            `json:"disabledReason,omitempty"`
	HasRefreshToken bool              `json:"hasRefreshToken"`
	HasAccessToken  bool              `json:"hasAccessToken"`
	TokenExpirySec  int64             `json:"tokenExpirySec,omitempty"`
	ScopeWarning    string            `json:"scopeWarning,omitempty"`
	Quota           *AntigravityQuota `json:"quota,omitempty"`
	QuotaError      string            `json:"quotaError,omitempty"`
	QuotaErrorCode  int               `json:"quotaErrorCode,omitempty"`
	ErrorReason     string            `json:"errorReason,omitempty"`
	ValidationURL   string            `json:"validationUrl,omitempty"`
	RequiresReauth  bool              `json:"requiresReauth"`
	ReauthReason    string            `json:"reauthReason,omitempty"`
	GroupID         string            `json:"groupId,omitempty"`
	Tags            []string          `json:"tags,omitempty"`
	Notes           string            `json:"notes,omitempty"`
	Priority        int               `json:"priority"`
	CreatedAt       int64             `json:"createdAt"`
	LastUsedAt      int64             `json:"lastUsedAt"`
	LastSwitchedAt  int64             `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt int64             `json:"lastRefreshedAt"`
}

// WorkBuddyCreditGroup 表示按套餐基础 / 套餐赠送 / 奖励权益 / 加量包聚合后的积分条目。
type WorkBuddyCreditGroup struct {
	Kind       string  `json:"kind"` // "planBase" | "planBonus" | "benefit" | "addon"
	Label      string  `json:"label"`
	Total      float64 `json:"total"`
	Used       float64 `json:"used"`
	Left       float64 `json:"left"`
	RemainPct  int     `json:"remainPct"`
	UsedPct    int     `json:"usedPct"`
	TimeMs     int64   `json:"timeMs,omitempty"`
	UsesExpiry bool    `json:"usesExpiry"`
	Expiring   bool    `json:"expiring"`
	Unlimited  bool    `json:"unlimited"`
}

// WorkBuddyCreditPackage 表示单个积分包明细。
type WorkBuddyCreditPackage struct {
	ID          string  `json:"id"`
	PackageCode string  `json:"packageCode"`
	GroupKind   string  `json:"groupKind"`
	Name        string  `json:"name"`
	Total       float64 `json:"total"`
	Used        float64 `json:"used"`
	Left        float64 `json:"left"`
	ExpireAt    int64   `json:"expireAt,omitempty"`
	RefreshAt   int64   `json:"refreshAt,omitempty"`
	Unlimited   bool    `json:"unlimited"`
}

// WorkBuddyCheckinState 记录每日签到状态与连签天数。
type WorkBuddyCheckinState struct {
	CheckedInToday    bool   `json:"checkedInToday"`
	Active            bool   `json:"active"`
	StreakDays        int    `json:"streakDays"`
	DailyCredit       int64  `json:"dailyCredit,omitempty"`
	TodayCredit       int64  `json:"todayCredit,omitempty"`
	NextStreakDay     int    `json:"nextStreakDay,omitempty"`
	StreakBonusCredit int64  `json:"streakBonusCredit,omitempty"`
	LastCheckinAt     int64  `json:"lastCheckinAt,omitempty"`
	LastMessage       string `json:"lastMessage,omitempty"`
}

// WorkBuddyQuota 聚合国内版 WorkBuddy 真实积分、套餐、到期与用量码。
type WorkBuddyQuota struct {
	PlanBadge     string                   `json:"planBadge"` // FREE | PRO | TRIAL | ENTERPRISE | UNKNOWN
	PlanLabel     string                   `json:"planLabel"`
	TotalLeft     float64                  `json:"totalLeft"`
	HasTotalLeft  bool                     `json:"hasTotalLeft"`
	Unlimited     bool                     `json:"unlimited"`
	Expiring24h   float64                  `json:"expiring24h"`
	NextExpiryAt  int64                    `json:"nextExpiryAt,omitempty"`
	Groups        []WorkBuddyCreditGroup   `json:"groups,omitempty"`
	Packages      []WorkBuddyCreditPackage `json:"packages,omitempty"`
	DosageCode    string                   `json:"dosageCode,omitempty"`
	DosageMessage string                   `json:"dosageMessage,omitempty"`
	DosageNormal  bool                     `json:"dosageNormal"`
	PaymentType   string                   `json:"paymentType,omitempty"`
	UpdatedAt     int64                    `json:"updatedAt"`
}

// WorkBuddyAccountRecord 为返回前端的零凭据公开 WorkBuddy 账号视图。
type WorkBuddyAccountRecord struct {
	ID              string                 `json:"id"`
	Email           string                 `json:"email"`
	UID             string                 `json:"uid,omitempty"`
	Nickname        string                 `json:"nickname,omitempty"`
	EnterpriseID    string                 `json:"enterpriseId,omitempty"`
	EnterpriseName  string                 `json:"enterpriseName,omitempty"`
	Domain          string                 `json:"domain,omitempty"`
	PaymentType     string                 `json:"paymentType,omitempty"`
	PlanType        string                 `json:"planType,omitempty"`
	HasRefreshToken bool                   `json:"hasRefreshToken"`
	HasAccessToken  bool                   `json:"hasAccessToken"`
	TokenType       string                 `json:"tokenType,omitempty"`
	ExpiresAt       int64                  `json:"expiresAt,omitempty"`
	Quota           *WorkBuddyQuota        `json:"quota,omitempty"`
	Checkin         *WorkBuddyCheckinState `json:"checkin,omitempty"`
	QuotaError      string                 `json:"quotaError,omitempty"`
	RequiresReauth  bool                   `json:"requiresReauth"`
	ReauthReason    string                 `json:"reauthReason,omitempty"`
	GroupID         string                 `json:"groupId,omitempty"`
	Tags            []string               `json:"tags,omitempty"`
	Notes           string                 `json:"notes,omitempty"`
	Priority        int                    `json:"priority"`
	CreatedAt       int64                  `json:"createdAt"`
	LastUsedAt      int64                  `json:"lastUsedAt"`
	LastSwitchedAt  int64                  `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt int64                  `json:"lastRefreshedAt"`
}

// QuotaSummary 面向总览与 Mote 首页工坊卡片的汇总指标。
type QuotaSummary struct {
	TotalAccounts       int     `json:"totalAccounts"`
	CodexCount          int     `json:"codexCount"`
	AntigravityCount    int     `json:"antigravityCount"`
	WorkBuddyCount      int     `json:"workBuddyCount"`
	TraeCount           int     `json:"traeCount"`
	QoderCount          int     `json:"qoderCount"`
	KiroCount           int     `json:"kiroCount"`
	CursorCount         int     `json:"cursorCount"`
	HealthyAccounts     int     `json:"healthyAccounts"`
	LowQuotaAccounts    int     `json:"lowQuotaAccounts"`
	NeedsReauthAccounts int     `json:"needsReauthAccounts"`
	RecycledCount       int     `json:"recycledCount"`
	WorkBuddyTotalLeft  float64 `json:"workBuddyTotalLeft"`
	WorkBuddyExpiring   float64 `json:"workBuddyExpiring"`
	WorkBuddyCheckedIn  int     `json:"workBuddyCheckedIn"`
	TraeCheckedIn       int     `json:"traeCheckedIn"`
	QoderCheckedIn      int     `json:"qoderCheckedIn"`
	DetectedClients     int     `json:"detectedClients"`
}

// RecycledAccountView 为回收站列表返回的无凭据摘要。
type RecycledAccountView struct {
	RecycleID string `json:"recycleId"`
	Platform  string `json:"platform"`
	AccountID string `json:"accountId"`
	Label     string `json:"label"`
	PlanLabel string `json:"planLabel,omitempty"`
	DeletedAt int64  `json:"deletedAt"`
}

// SwitchHistoryEntry 记录一次安全切号操作与可回滚快照 ID。
type SwitchHistoryEntry struct {
	ID            string   `json:"id"`
	Platform      string   `json:"platform"`
	AccountID     string   `json:"accountId"`
	AccountLabel  string   `json:"accountLabel"`
	SnapshotID    string   `json:"snapshotId,omitempty"`
	WrittenTarget string   `json:"writtenTarget"`
	Targets       []string `json:"targets,omitempty"`
	Trigger       string   `json:"trigger,omitempty"`    // "manual" | "auto" | "tray" | "floating"
	AutoReason    string   `json:"autoReason,omitempty"`
	Restarted     bool     `json:"restarted"`
	WSLSynced     bool     `json:"wslSynced,omitempty"`
	Warning       string   `json:"warning,omitempty"`
	Error         string   `json:"error,omitempty"`
	SwitchedAt    int64    `json:"switchedAt"`
	DurationMs    int64    `json:"durationMs"`
}

// AutoBackupEntry 描述本地托管的一份历史备份文件。
type AutoBackupEntry struct {
	FileName     string         `json:"fileName"`
	FilePath     string         `json:"filePath"`
	Format       string         `json:"format"`  // "vault" | "encrypted" | "cockpit_zip" | "json"
	Trigger      string         `json:"trigger"` // "auto" | "manual" | "guard"
	SizeBytes    int64          `json:"sizeBytes"`
	CreatedAt    int64          `json:"createdAt"`
	AccountCount int            `json:"accountCount"`
	Platforms    map[string]int `json:"platforms,omitempty"`
}

// ImportPlatformPreview 展示导入预览中单平台的新增与更新统计。
type ImportPlatformPreview struct {
	Platform    string `json:"platform"`
	Total       int    `json:"total"`
	NewCount    int    `json:"newCount"`
	UpdateCount int    `json:"updateCount"`
	GroupCount  int    `json:"groupCount"`
}

// ImportSkippedPlatform 记录备份包中被按范围跳过的非目标平台。
type ImportSkippedPlatform struct {
	Platform string `json:"platform"`
	Count    int    `json:"count"`
}

// ImportPreviewResult 返回给导入向导确认页的解析预览。
type ImportPreviewResult struct {
	PreviewID        string                  `json:"previewId"`
	DetectedFormat   string                  `json:"detectedFormat"`
	SourceLabel      string                  `json:"sourceLabel"`
	Encrypted        bool                    `json:"encrypted"`
	NeedsPassphrase  bool                    `json:"needsPassphrase"`
	ExportedAt       string                  `json:"exportedAt,omitempty"`
	Platforms        []ImportPlatformPreview `json:"platforms"`
	SkippedPlatforms []ImportSkippedPlatform `json:"skippedPlatforms,omitempty"`
	Warnings         []string                `json:"warnings,omitempty"`
	TotalAccounts    int                     `json:"totalAccounts"`
	TotalGroups      int                     `json:"totalGroups"`
}

// ImportCommitInput 是导入向导确认入库的入参。
type ImportCommitInput struct {
	PreviewID       string   `json:"previewId"`
	Platforms       []string `json:"platforms,omitempty"`
	ImportGroups    bool     `json:"importGroups"`
	RefreshAfter    bool     `json:"refreshAfter"`
}

// ImportCommitResult 是极速落库后的结构化回执。
type ImportCommitResult struct {
	Snapshot         HubSnapshot    `json:"snapshot"`
	ImportedCount    int            `json:"importedCount"`
	UpdatedCount     int            `json:"updatedCount"`
	ImportedGroups   int            `json:"importedGroups"`
	ByPlatform       map[string]int `json:"byPlatform"`
	RefreshTaskID    string         `json:"refreshTaskId,omitempty"`
	Warnings         []string       `json:"warnings,omitempty"`
}

// ProgressTrack 描述批量任务中单条子进度轨（如“当前筛选可见”与“已筛选隐藏”）的实时状态。
type ProgressTrack struct {
	Key          string `json:"key"`                    // "visible" | "hidden"
	Label        string `json:"label"`                  // "当前筛选可见" | "已筛选隐藏"
	Status       string `json:"status"`                 // "pending" | "running" | "completed" | "skipped"
	Completed    int    `json:"completed"`
	Total        int    `json:"total"`
	Succeeded    int    `json:"succeeded"`
	Failed       int    `json:"failed"`
	CurrentLabel string `json:"currentLabel,omitempty"`
}

// ProgressEvent 经 SSE `aihub.progress` 推送批量导入/刷新/签到的实时进度。
type ProgressEvent struct {
	TaskID       string          `json:"taskId"`
	Kind         string          `json:"kind"`   // "import_refresh" | "refresh_all" | "batch_checkin"
	Status       string          `json:"status"` // "running" | "completed" | "failed"
	Completed    int             `json:"completed"`
	Total        int             `json:"total"`
	Succeeded    int             `json:"succeeded"`
	Failed       int             `json:"failed"`
	CurrentKey   string          `json:"currentKey,omitempty"`
	CurrentLabel string          `json:"currentLabel,omitempty"`
	Message      string          `json:"message,omitempty"`
	ActiveTrack  string          `json:"activeTrack,omitempty"` // "visible" | "hidden"
	Tracks       []ProgressTrack `json:"tracks,omitempty"`
}

// WorkBuddyCheckinAccountLog 记录单个 WorkBuddy 账号的签到执行结果。
type WorkBuddyCheckinAccountLog struct {
	AccountID string `json:"accountId"`
	Label     string `json:"label"`
	Status    string `json:"status"` // "success" | "already_checked" | "failed"
	Credit    int64  `json:"credit,omitempty"`
	Message   string `json:"message,omitempty"`
	Time      string `json:"time"`
}

// WorkBuddyCheckinLogRecord 记录某一日的批量/自动签到日志。
type WorkBuddyCheckinLogRecord struct {
	Date                string                       `json:"date"`
	Timestamp           int64                        `json:"timestamp"`
	Trigger             string                       `json:"trigger"` // "auto" | "manual"
	TotalAccounts       int                          `json:"totalAccounts"`
	SuccessCount        int                          `json:"successCount"`
	AlreadyCheckedCount int                          `json:"alreadyCheckedCount"`
	FailedCount         int                          `json:"failedCount"`
	Details             []WorkBuddyCheckinAccountLog `json:"details"`
}

// HubSnapshot 返回给前端的完整三平台额度与切号中心快照（零凭据）。
type HubSnapshot struct {
	Summary             QuotaSummary               `json:"summary"`
	Settings            AIHubSettings              `json:"settings"`
	Clients             []PlatformClientStatus     `json:"clients"`
	Groups              []AccountGroup             `json:"groups"`
	Tags                []AccountTag               `json:"tags"`
	ActiveAccountIDs    map[string]string          `json:"activeAccountIds"`
	CodexAccounts       []CodexAccountRecord       `json:"codexAccounts"`
	AntigravityAccounts []AntigravityAccountRecord `json:"antigravityAccounts"`
	WorkBuddyAccounts   []WorkBuddyAccountRecord   `json:"workBuddyAccounts"`
	TraeAccounts        []TraeAccountRecord        `json:"traeAccounts"`
	QoderAccounts       []QoderAccountRecord       `json:"qoderAccounts"`
	KiroAccounts        []KiroAccountRecord        `json:"kiroAccounts"`
	CursorAccounts      []CursorAccountRecord      `json:"cursorAccounts"`
	Instances                  []ManagedInstance             `json:"instances,omitempty"`
	ProxyProfiles              []ProxyProfileView            `json:"proxyProfiles,omitempty"`
	FingerprintProfiles        []DeviceFingerprintProfile    `json:"fingerprintProfiles,omitempty"`
	AccountProxyBindings       map[string]ProxyBindingConfig `json:"accountProxyBindings,omitempty"`
	AccountFingerprintBindings map[string]string             `json:"accountFingerprintBindings,omitempty"`
	PlatformDefaultProxies     map[string]ProxyBindingConfig `json:"platformDefaultProxies,omitempty"`
	WakeupTasks                []WakeupTask                  `json:"wakeupTasks,omitempty"`
	OAuthSession               *OAuthSessionView             `json:"oauthSession,omitempty"`
	LiveQuotaLogPath           string                        `json:"liveQuotaLogPath,omitempty"`
}

// SwitchAccountResult 描述一次安全切号操作的结构化回执。
type SwitchAccountResult struct {
	Snapshot      HubSnapshot `json:"snapshot"`
	Platform      string      `json:"platform"`
	AccountID     string      `json:"accountId"`
	AccountLabel  string      `json:"accountLabel"`
	SnapshotID    string      `json:"snapshotId,omitempty"`
	Restarted     bool        `json:"restarted"`
	WSLSynced     bool        `json:"wslSynced,omitempty"`
	RestartWarn   string      `json:"restartWarn,omitempty"`
	WrittenTarget string      `json:"writtenTarget"`
}

// CodexAPIKeyInput 是添加或编辑 Codex API Key 账号的入参。
type CodexAPIKeyInput struct {
	ID      string `json:"id,omitempty"`
	Name    string `json:"name,omitempty"`
	APIKey  string `json:"apiKey"`
	BaseURL string `json:"baseUrl,omitempty"`
	Model   string `json:"model,omitempty"`
	Notes   string `json:"notes,omitempty"`
}

// SettingsPatchInput 是更新 AIHubSettings 的增量入参。
type SettingsPatchInput struct {
	ActiveRefreshMinutes    *int                          `json:"activeRefreshMinutes,omitempty"`
	AutoRefreshMinutes      *int                          `json:"autoRefreshMinutes,omitempty"`
	CodexRefreshPlanFilter  *[]string                     `json:"codexRefreshPlanFilter,omitempty"`
	RestartOnSwitch         *bool                         `json:"restartOnSwitch,omitempty"`
	PrivacyMode             *bool                         `json:"privacyMode,omitempty"`
	CustomClientPaths       map[string]string             `json:"customClientPaths,omitempty"`
	CodexSyncWSL            *bool                         `json:"codexSyncWsl,omitempty"`
	CodexWSLConfigDir       *string                       `json:"codexWslConfigDir,omitempty"`
	CodexRestartAppOnSwitch *bool                         `json:"codexRestartAppOnSwitch,omitempty"`
	CodexSpecifiedAppPath   *string                       `json:"codexSpecifiedAppPath,omitempty"`
	AntigravitySyncIDE       *bool                            `json:"antigravitySyncIde,omitempty"`
	AntigravitySyncCLI       *bool                            `json:"antigravitySyncCli,omitempty"`
	AntigravityStrictCLIMode   *bool                            `json:"antigravityStrictCliMode,omitempty"`
	AntigravitySmartRefresh    *AntigravitySmartRefreshSettings `json:"antigravitySmartRefresh,omitempty"`
	LiveQuotaProjectionEnabled *bool                            `json:"liveQuotaProjectionEnabled,omitempty"`
	QuotaRefreshStrategy       *QuotaRefreshStrategySettings    `json:"quotaRefreshStrategy,omitempty"`
	QuotaRefreshCustomProfile  *QuotaRefreshCustomProfile       `json:"quotaRefreshCustomProfile,omitempty"`
	WorkBuddyAutoCheckin     *WorkBuddyAutoCheckinSettings    `json:"workbuddyAutoCheckin,omitempty"`
	TraeAutoCheckin          *TraeAutoCheckinSettings      `json:"traeAutoCheckin,omitempty"`
	QoderAutoCheckin         *QoderAutoCheckinSettings     `json:"qoderAutoCheckin,omitempty"`
	AutoBackup              *AutoBackupSettings           `json:"autoBackup,omitempty"`
	AutoGuard               *AutoGuardSettings            `json:"autoGuard,omitempty"`
	WakeupRiskAccepted      *bool                         `json:"wakeupRiskAccepted,omitempty"`
}
