package aihub

// Trae 变体常量（对齐 cockpit-tools TraePlatformKind）。
const (
	TraeVariantCN     = "trae_cn"
	TraeVariantGlobal = "trae"
	TraeVariantSoloCN = "trae_solo_cn"
	TraeVariantSolo   = "trae_solo"
)

// Qoder 渠道常量（对齐 cockpit-tools qoder_channel::Channel）。
const (
	QoderChannelCN     = "qoder_cn"
	QoderChannelGlobal = "qoder"
)

// TraeAutoCheckinSettings 配置国内版 Trae CN 每日错峰自动签到窗口。
type TraeAutoCheckinSettings struct {
	Enabled   bool   `json:"enabled"`
	StartTime string `json:"startTime"` // "HH:MM", 默认 "08:30"
	EndTime   string `json:"endTime"`   // "HH:MM", 默认 "10:30"
}

// QoderAutoCheckinSettings 配置国内版 Qoder CN 每日错峰自动签到窗口。
type QoderAutoCheckinSettings struct {
	Enabled   bool   `json:"enabled"`
	StartTime string `json:"startTime"` // "HH:MM", 默认 "08:30"
	EndTime   string `json:"endTime"`   // "HH:MM", 默认 "10:30"
}

// StartOAuthOptions 封装统一 OAuth / 设备码授权入参（支持四平台渠道与区域选项）。
type StartOAuthOptions struct {
	Platform        string `json:"platform"`
	Mode            string `json:"mode,omitempty"`
	ReauthAccountID string `json:"reauthAccountId,omitempty"`
	Variant         string `json:"variant,omitempty"`  // Trae: trae_cn | trae | trae_solo_cn | trae_solo
	Channel         string `json:"channel,omitempty"`  // Qoder: qoder_cn | qoder
	Region          string `json:"region,omitempty"`   // Kiro IdC AWS region, 默认 us-east-1
	StartURL        string `json:"startUrl,omitempty"` // Kiro IdC start URL
}

// TraeCheckinState 记录 Trae CN 每日签到状态与总积分。
type TraeCheckinState struct {
	CheckedInToday bool   `json:"checkedInToday"`
	Active         bool   `json:"active"`
	TotalCredits   int64  `json:"totalCredits,omitempty"`
	LastCheckinAt  int64  `json:"lastCheckinAt,omitempty"`
	LastMessage    string `json:"lastMessage,omitempty"`
}

// TraeQuota 聚合 Trae 国际站（USD）与国内站（积分制 / 速通 fast_request）三套计费模型。
type TraeQuota struct {
	PlanLabel            string   `json:"planLabel"`
	IdentityStr          string   `json:"identityStr,omitempty"`
	UsageModel           string   `json:"usageModel"` // "credits" | "fast_request" | "usd" | "unknown"
	UsedPercent          int      `json:"usedPercent"`
	RemainingPercent     int      `json:"remainingPercent"`
	HasUsage             bool     `json:"hasUsage"`
	SpentUSD             float64  `json:"spentUsd,omitempty"`
	TotalUSD             float64  `json:"totalUsd,omitempty"`
	BasicQuota           float64  `json:"basicQuota,omitempty"`
	BasicUsage           float64  `json:"basicUsage,omitempty"`
	BonusQuota           float64  `json:"bonusQuota,omitempty"`
	BonusUsage           float64  `json:"bonusUsage,omitempty"`
	CreditsUsed          float64  `json:"creditsUsed,omitempty"`
	CreditsLimit         float64  `json:"creditsLimit,omitempty"`
	CreditsRemaining     float64  `json:"creditsRemaining,omitempty"`
	CreditsUnlimited     bool     `json:"creditsUnlimited,omitempty"`
	FastRequestAvailable float64  `json:"fastRequestAvailable,omitempty"`
	FastRequestLimit     float64  `json:"fastRequestLimit,omitempty"`
	FastRequestUsed      float64  `json:"fastRequestUsed,omitempty"`
	PayAsYouGoOpen       bool     `json:"payAsYouGoOpen,omitempty"`
	PayAsYouGoUSD        float64  `json:"payAsYouGoUsd,omitempty"`
	UsageExhausted       bool     `json:"usageExhausted,omitempty"`
	ResetAt              int64    `json:"resetAt,omitempty"`       // Unix ms
	NextBillingAt        int64    `json:"nextBillingAt,omitempty"` // Unix ms
	IsCanceled           bool     `json:"isCanceled,omitempty"`
	UpdatedAt            int64    `json:"updatedAt"`
}

// TraeAccountRecord 为返回前端的零凭据公开 Trae 账号视图。
type TraeAccountRecord struct {
	ID              string            `json:"id"`
	Email           string            `json:"email"`
	UserID          string            `json:"userId,omitempty"`
	Nickname        string            `json:"nickname,omitempty"`
	Variant         string            `json:"variant"` // trae_cn | trae | trae_solo_cn | trae_solo
	Region          string            `json:"region,omitempty"`
	PlanType        string            `json:"planType,omitempty"`
	PlanResetAt     int64             `json:"planResetAt,omitempty"`
	Status          string            `json:"status,omitempty"`
	StatusReason    string            `json:"statusReason,omitempty"`
	HasRefreshToken bool              `json:"hasRefreshToken"`
	HasAccessToken  bool              `json:"hasAccessToken"`
	ExpiresAt       int64             `json:"expiresAt,omitempty"`
	Quota           *TraeQuota        `json:"quota,omitempty"`
	Checkin         *TraeCheckinState `json:"checkin,omitempty"`
	QuotaError      string            `json:"quotaError,omitempty"`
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

// QoderQuotaBucket 表示 Qoder 个人套餐或加量包积分桶。
type QoderQuotaBucket struct {
	Used       float64 `json:"used"`
	Total      float64 `json:"total"`
	Remaining  float64 `json:"remaining"`
	Percentage int     `json:"percentage"` // 已用百分比 0..100
	Present    bool    `json:"present"`
}

// QoderCheckinState 记录 Qoder CN 每日活动签到状态。
type QoderCheckinState struct {
	CheckedInToday bool    `json:"checkedInToday"`
	Active         bool    `json:"active"`
	Amount         float64 `json:"amount,omitempty"`
	ValidityDays   int64   `json:"validityDays,omitempty"`
	NextRefreshAt  int64   `json:"nextRefreshAt,omitempty"`
	CampaignKey    string  `json:"campaignKey,omitempty"`
	LastCheckinAt  int64   `json:"lastCheckinAt,omitempty"`
	LastMessage    string  `json:"lastMessage,omitempty"`
}

// QoderQuota 聚合 Qoder 1.38 Usage Envelope 个人与企业配额快照。
type QoderQuota struct {
	PlanTag                 string           `json:"planTag"`
	UserType                string           `json:"userType,omitempty"`
	IsPersonalVersion       bool             `json:"isPersonalVersion,omitempty"`
	IsEnterpriseManaged     bool             `json:"isEnterpriseManaged,omitempty"`
	UserQuota               QoderQuotaBucket `json:"userQuota"`
	AddOnQuota              QoderQuotaBucket `json:"addOnQuota"`
	SharedCreditPackageUsed float64          `json:"sharedCreditPackageUsed,omitempty"`
	TotalUsagePercent       int              `json:"totalUsagePercent"`
	RemainingPercent        int              `json:"remainingPercent"`
	HasUsage                bool             `json:"hasUsage"`
	ExpiresAt               int64            `json:"expiresAt,omitempty"` // Unix ms
	DetailURL               string           `json:"detailUrl,omitempty"`
	UpgradeURL              string           `json:"upgradeUrl,omitempty"`
	AddCreditsURL           string           `json:"addCreditsUrl,omitempty"`
	UpdatedAt               int64            `json:"updatedAt"`
}

// QoderAccountRecord 为返回前端的零凭据公开 Qoder 账号视图。
type QoderAccountRecord struct {
	ID              string             `json:"id"`
	Email           string             `json:"email"`
	UserID          string             `json:"userId,omitempty"`
	DisplayName     string             `json:"displayName,omitempty"`
	Channel         string             `json:"channel"` // qoder_cn | qoder
	PlanType        string             `json:"planType,omitempty"`
	HasRefreshToken bool               `json:"hasRefreshToken"`
	HasAccessToken  bool               `json:"hasAccessToken"`
	ExpiresAt       int64              `json:"expiresAt,omitempty"`
	Quota           *QoderQuota        `json:"quota,omitempty"`
	Checkin         *QoderCheckinState `json:"checkin,omitempty"`
	QuotaError      string             `json:"quotaError,omitempty"`
	RequiresReauth  bool               `json:"requiresReauth"`
	ReauthReason    string             `json:"reauthReason,omitempty"`
	GroupID         string             `json:"groupId,omitempty"`
	Tags            []string           `json:"tags,omitempty"`
	Notes           string             `json:"notes,omitempty"`
	Priority        int                `json:"priority"`
	CreatedAt       int64              `json:"createdAt"`
	LastUsedAt      int64              `json:"lastUsedAt"`
	LastSwitchedAt  int64              `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt int64              `json:"lastRefreshedAt"`
}

// KiroQuota 聚合 Kiro Prompt Credits 与 Bonus / Free Trial 额度。
type KiroQuota struct {
	PlanName         string  `json:"planName"`
	PlanTier         string  `json:"planTier,omitempty"`
	CreditsTotal     float64 `json:"creditsTotal"`
	CreditsUsed      float64 `json:"creditsUsed"`
	CreditsRemaining float64 `json:"creditsRemaining"`
	RemainingPercent int     `json:"remainingPercent"`
	HasCredits       bool    `json:"hasCredits"`
	BonusTotal       float64 `json:"bonusTotal,omitempty"`
	BonusUsed        float64 `json:"bonusUsed,omitempty"`
	BonusRemaining   float64 `json:"bonusRemaining,omitempty"`
	HasBonus         bool    `json:"hasBonus,omitempty"`
	BonusExpireDays  int64   `json:"bonusExpireDays,omitempty"`
	UsageResetAt     int64   `json:"usageResetAt,omitempty"` // Unix ms
	UpdatedAt        int64   `json:"updatedAt"`
}

// KiroAccountRecord 为返回前端的零凭据公开 Kiro 账号视图。
type KiroAccountRecord struct {
	ID              string     `json:"id"`
	Email           string     `json:"email"`
	UserID          string     `json:"userId,omitempty"`
	LoginProvider   string     `json:"loginProvider,omitempty"` // Google | Github | BuilderId | Enterprise
	AuthMethod      string     `json:"authMethod,omitempty"`    // social | IdC | external_idp
	IDCRegion       string     `json:"idcRegion,omitempty"`
	IssuerURL       string     `json:"issuerUrl,omitempty"`
	ClientID        string     `json:"clientId,omitempty"`
	Status          string     `json:"status,omitempty"`
	StatusReason    string     `json:"statusReason,omitempty"`
	IsBanned        bool       `json:"isBanned"`
	HasRefreshToken bool       `json:"hasRefreshToken"`
	HasAccessToken  bool       `json:"hasAccessToken"`
	ExpiresAt       int64      `json:"expiresAt,omitempty"`
	Quota           *KiroQuota `json:"quota,omitempty"`
	QuotaError      string     `json:"quotaError,omitempty"`
	RequiresReauth  bool       `json:"requiresReauth"`
	ReauthReason    string     `json:"reauthReason,omitempty"`
	GroupID         string     `json:"groupId,omitempty"`
	Tags            []string   `json:"tags,omitempty"`
	Notes           string     `json:"notes,omitempty"`
	Priority        int        `json:"priority"`
	CreatedAt       int64      `json:"createdAt"`
	LastUsedAt      int64      `json:"lastUsedAt"`
	LastSwitchedAt  int64      `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt int64      `json:"lastRefreshedAt"`
}

// CursorCreditsSnapshot 描述 Cursor 统一计费钱包余额与按量上限。
type CursorCreditsSnapshot struct {
	BalanceCents            *int64 `json:"balanceCents,omitempty"`
	MonthlyUsedCents        *int64 `json:"monthlyUsedCents,omitempty"`
	MonthlyLimitCents       *int64 `json:"monthlyLimitCents,omitempty"`
	HasUnlimitedMonthlyCap  bool   `json:"hasUnlimitedMonthlyCap,omitempty"`
	AutoTopUpEnabled        *bool  `json:"autoTopUpEnabled,omitempty"`
	AutoTopUpThresholdCents *int64 `json:"autoTopUpThresholdCents,omitempty"`
	AutoTopUpAmountCents    *int64 `json:"autoTopUpAmountCents,omitempty"`
}

// CursorSandUsage 描述 Cursor Sand 试用/额外额度。
type CursorSandUsage struct {
	PercentUsed float64 `json:"percentUsed"`
	ResetAt     int64   `json:"resetAt,omitempty"` // Unix ms
	Stale       bool    `json:"stale"`
}

// CursorQuota 聚合 Cursor 订阅套餐、月/周窗口用量、Auto/API 占比、On-Demand 与钱包余额。
type CursorQuota struct {
	PlanLabel             string                 `json:"planLabel"`
	PlanBadge             string                 `json:"planBadge"` // FREE | PRO | PRO_PLUS | ULTRA | ENTERPRISE | TEAM | FREE_TRIAL | UNKNOWN
	AllowancePeriod       string                 `json:"allowancePeriod,omitempty"` // "weekly" | "monthly"
	UnifiedBilling        bool                   `json:"unifiedBilling,omitempty"`
	UsedPercent           int                    `json:"usedPercent"`
	RemainingPercent      int                    `json:"remainingPercent"`
	HasUsage              bool                   `json:"hasUsage"`
	AutoPercentUsed       *float64               `json:"autoPercentUsed,omitempty"`
	APIPercentUsed        *float64               `json:"apiPercentUsed,omitempty"`
	PlanUsedCents         *int64                 `json:"planUsedCents,omitempty"`
	PlanLimitCents        *int64                 `json:"planLimitCents,omitempty"`
	OnDemandUsedCents     *int64                 `json:"onDemandUsedCents,omitempty"`
	OnDemandLimitCents    *int64                 `json:"onDemandLimitCents,omitempty"`
	TeamOnDemandUsedCents *int64                 `json:"teamOnDemandUsedCents,omitempty"`
	TeamOnDemandLimitCents *int64                `json:"teamOnDemandLimitCents,omitempty"`
	OnDemandEnabled       *bool                  `json:"onDemandEnabled,omitempty"`
	OnDemandLimitType     string                 `json:"onDemandLimitType,omitempty"`
	IsUnlimited           bool                   `json:"isUnlimited,omitempty"`
	AllowanceResetAt      int64                  `json:"allowanceResetAt,omitempty"` // Unix ms
	Credits               *CursorCreditsSnapshot `json:"credits,omitempty"`
	SandUsage             *CursorSandUsage       `json:"sandUsage,omitempty"`
	UpdatedAt             int64                  `json:"updatedAt"`
}

// CursorAccountRecord 为返回前端的零凭据公开 Cursor 账号视图。
type CursorAccountRecord struct {
	ID                 string       `json:"id"`
	Email              string       `json:"email"`
	AuthID             string       `json:"authId,omitempty"`
	Name               string       `json:"name,omitempty"`
	MembershipType     string       `json:"membershipType,omitempty"`
	SubscriptionStatus string       `json:"subscriptionStatus,omitempty"`
	SignUpType         string       `json:"signUpType,omitempty"`
	IsEnterprise       bool         `json:"isEnterprise,omitempty"`
	IsTeamMember       bool         `json:"isTeamMember,omitempty"`
	Status             string       `json:"status,omitempty"`
	StatusReason       string       `json:"statusReason,omitempty"`
	IsBanned           bool         `json:"isBanned"`
	HasRefreshToken    bool         `json:"hasRefreshToken"`
	HasAccessToken     bool         `json:"hasAccessToken"`
	Quota              *CursorQuota `json:"quota,omitempty"`
	QuotaError         string       `json:"quotaError,omitempty"`
	RequiresReauth     bool         `json:"requiresReauth"`
	ReauthReason       string       `json:"reauthReason,omitempty"`
	GroupID            string       `json:"groupId,omitempty"`
	Tags               []string     `json:"tags,omitempty"`
	Notes              string       `json:"notes,omitempty"`
	Priority           int          `json:"priority"`
	CreatedAt          int64        `json:"createdAt"`
	LastUsedAt         int64        `json:"lastUsedAt"`
	LastSwitchedAt     int64        `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt    int64        `json:"lastRefreshedAt"`
}

// PlatformCheckinLogRecord 通用单日签到日志（Trae CN / Qoder CN 与 WorkBuddy 同构）。
type PlatformCheckinLogRecord = WorkBuddyCheckinLogRecord
