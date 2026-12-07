package freebies

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"

	"mote/backend/internal/core/contract"
)

const (
	DefaultAihotFeedID   = "aihot-free-tokens"
	DefaultAihotFeedURL  = "https://aihot.news/free-tokens.md"
	DefaultAihotPageURL  = "https://aihot.news/free-tokens"
	DefaultAihotFeedName = "AIHOT · Token 羊毛清单"

	TaskModeHTTP    = "http"
	TaskModeWebView = "webview"

	OfferCatDaily   = "daily"
	OfferCatWeekly  = "weekly"
	OfferCatMonthly = "monthly"
	OfferCatOther   = "other"

	TrackNone    = "none"
	TrackWatch   = "watching"
	TrackClaimed = "claimed"
	TrackIgnored = "ignored"

	StatusIdle        = "idle"
	StatusOK          = "ok"
	StatusAlready     = "already"
	StatusNeedsHuman  = "needs_human"
	StatusAuthExpired = "auth_expired"
	StatusCircuitOpen = "circuit_open"
	StatusFailed      = "failed"
)

// PolicyConfig 描述全局自动签到风控、错峰调度与情报源同步策略。
type PolicyConfig struct {
	AutoCheckinEnabled   bool   `json:"autoCheckinEnabled"`
	WindowStart          string `json:"windowStart"`          // HH:MM, 默认 "08:30"
	WindowEnd            string `json:"windowEnd"`            // HH:MM, 默认 "10:30"
	MinJitterSec         int    `json:"minJitterSec"`         // 账号间最小抖动秒数，默认 3
	MaxJitterSec         int    `json:"maxJitterSec"`         // 账号间最大抖动秒数，默认 10
	CircuitThreshold     int    `json:"circuitThreshold"`     // 连续鉴权失败熔断阈值，默认 3
	AutoRefreshFeedHours int    `json:"autoRefreshFeedHours"` // 情报源自动同步周期（小时），默认 6
	LogRetentionCount    int    `json:"logRetentionCount"`    // 执行日志最大保留条数，默认 500
	ShowWebViewOnRun     bool   `json:"showWebViewOnRun"`     // 受控巡检默认是否可见（遇人机验证必然前置显示）
}

func DefaultPolicyConfig() PolicyConfig {
	return PolicyConfig{
		AutoCheckinEnabled:   true,
		WindowStart:          "08:30",
		WindowEnd:            "10:30",
		MinJitterSec:         3,
		MaxJitterSec:         10,
		CircuitThreshold:     3,
		AutoRefreshFeedHours: 6,
		LogRetentionCount:    500,
		ShowWebViewOnRun:     false,
	}
}

func NormalizePolicyConfig(in PolicyConfig) PolicyConfig {
	def := DefaultPolicyConfig()
	if !isValidHHMM(in.WindowStart) {
		in.WindowStart = def.WindowStart
	}
	if !isValidHHMM(in.WindowEnd) {
		in.WindowEnd = def.WindowEnd
	}
	if in.MinJitterSec < 1 || in.MinJitterSec > 60 {
		in.MinJitterSec = def.MinJitterSec
	}
	if in.MaxJitterSec < in.MinJitterSec || in.MaxJitterSec > 180 {
		in.MaxJitterSec = maxInt(in.MinJitterSec+5, def.MaxJitterSec)
	}
	if in.CircuitThreshold < 1 || in.CircuitThreshold > 10 {
		in.CircuitThreshold = def.CircuitThreshold
	}
	if in.AutoRefreshFeedHours < 1 || in.AutoRefreshFeedHours > 72 {
		in.AutoRefreshFeedHours = def.AutoRefreshFeedHours
	}
	if in.LogRetentionCount < 50 || in.LogRetentionCount > 2000 {
		in.LogRetentionCount = def.LogRetentionCount
	}
	return in
}

// FeedSource 描述一个全网羊毛情报订阅源。
type FeedSource struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Kind           string `json:"kind"` // "aihot_md" | "custom_md" | "custom_json" | "manual"
	URL            string `json:"url"`
	Enabled        bool   `json:"enabled"`
	BuiltIn        bool   `json:"builtIn"`
	ETag           string `json:"etag,omitempty"`
	LastModified   string `json:"lastModified,omitempty"`
	LastFetchedAt  int64  `json:"lastFetchedAt,omitempty"`
	SourceUpdated  string `json:"sourceUpdated,omitempty"`
	LastError      string `json:"lastError,omitempty"`
	CooldownMin    int    `json:"cooldownMin"`
	AttributionURL string `json:"attributionUrl,omitempty"`
	ItemCount      int    `json:"itemCount"`
	UpdatedAt      int64  `json:"updatedAt"`
}

// OfferItem 描述单条结构化免费额度/羊毛情报条目。
type OfferItem struct {
	ID             string   `json:"id"`
	FeedID         string   `json:"feedId"`
	Fingerprint    string   `json:"fingerprint"`
	Category       string   `json:"category"` // daily | weekly | monthly | other
	Title          string   `json:"title"`
	Provider       string   `json:"provider"`
	ValueText      string   `json:"valueText"`
	CNYValue       float64  `json:"cnyValue"`
	HowToClaim     string   `json:"howToClaim"`
	UsableModels   string   `json:"usableModels"`
	Thresholds     []string `json:"thresholds"`
	ValidityText   string   `json:"validityText"`
	DeadlineAt     int64    `json:"deadlineAt,omitempty"`
	DeadlineText   string   `json:"deadlineText,omitempty"`
	VerifiedAtText string   `json:"verifiedAtText,omitempty"`
	ClaimURL       string   `json:"claimUrl"`
	DiffStatus     string   `json:"diffStatus"` // "" | "new" | "changed" | "removed"
	ExpiringSoon   bool     `json:"expiringSoon"`
	FirstSeenAt    int64    `json:"firstSeenAt"`
	LastSeenAt     int64    `json:"lastSeenAt"`
	RemovedAt      int64    `json:"removedAt,omitempty"`

	// 合并自 freebies_offer_states 的个人追踪字段
	TrackStatus  string `json:"trackStatus"` // none | watching | claimed | ignored
	Starred      bool   `json:"starred"`
	LinkedTaskID string `json:"linkedTaskId,omitempty"`
	LinkedKeyID  string `json:"linkedKeyId,omitempty"`
	Note         string `json:"note,omitempty"`
}

// OfferState 记录用户对某条羊毛情报的个人追踪状态。
type OfferState struct {
	OfferID      string `json:"offerId"`
	TrackStatus  string `json:"trackStatus"`
	Starred      bool   `json:"starred"`
	LinkedTaskID string `json:"linkedTaskId,omitempty"`
	LinkedKeyID  string `json:"linkedKeyId,omitempty"`
	Note         string `json:"note,omitempty"`
	UpdatedAt    int64  `json:"updatedAt"`
}

// HTTPCheckinConfig 描述纯 Go HTTP 协议签到及可选查额请求模板（严禁存明文凭据）。
type HTTPCheckinConfig struct {
	Method           string            `json:"method"`
	URL              string            `json:"url"`
	Headers          map[string]string `json:"headers,omitempty"`
	Body             string            `json:"body,omitempty"`
	ContentType      string            `json:"contentType,omitempty"`
	BalanceURL       string            `json:"balanceUrl,omitempty"`
	BalanceMethod    string            `json:"balanceMethod,omitempty"`
	BalanceJSONPath  string            `json:"balanceJsonPath,omitempty"`
	BalanceDivisor   float64           `json:"balanceDivisor,omitempty"` // 如 NewAPI 500000 = $1
	BalanceUnit      string            `json:"balanceUnit,omitempty"`
	SuccessJSONPath  string            `json:"successJsonPath,omitempty"`
	SuccessExpected  string            `json:"successExpected,omitempty"`
	SuccessKeywords  []string          `json:"successKeywords,omitempty"`
	AlreadyKeywords  []string          `json:"alreadyKeywords,omitempty"`
	AuthFailKeywords []string          `json:"authFailKeywords,omitempty"`
	RewardJSONPath   string            `json:"rewardJsonPath,omitempty"`
	RewardRegex      string            `json:"rewardRegex,omitempty"`
	TimeoutSec       int               `json:"timeoutSec,omitempty"`
}

// WebViewCheckinConfig 描述隔离 WebView2 受控登录捕获与页面巡检配置。
type WebViewCheckinConfig struct {
	LoginURL         string   `json:"loginUrl"`
	CheckinURL       string   `json:"checkinUrl"`
	Visible          bool     `json:"visible"`
	WaitMs           int      `json:"waitMs"`
	ClickSelector    string   `json:"clickSelector,omitempty"`
	AutoClickTexts   []string `json:"autoClickTexts,omitempty"`
	SuccessKeywords  []string `json:"successKeywords,omitempty"`
	AlreadyKeywords  []string `json:"alreadyKeywords,omitempty"`
	LoginURLKeywords []string `json:"loginUrlKeywords,omitempty"`
	RewardRegex      string   `json:"rewardRegex,omitempty"`
	LocalStorageKeys []string `json:"localStorageKeys,omitempty"`
	SessionStoreKeys []string `json:"sessionStoreKeys,omitempty"`
	TimeoutSec       int      `json:"timeoutSec,omitempty"`
}

// CheckinTask 描述单个站点/活动的自动化签到规则（支持挂载多个独立账号）。
type CheckinTask struct {
	ID                  string                `json:"id"`
	Name                string                `json:"name"`
	SiteURL             string                `json:"siteUrl"`
	Category            string                `json:"category"` // daily | weekly | monthly
	Mode                string                `json:"mode"`     // http | webview
	TemplateID          string                `json:"templateId,omitempty"`
	LinkedOfferID       string                `json:"linkedOfferId,omitempty"`
	Enabled             bool                  `json:"enabled"`
	ResetHour           int                   `json:"resetHour"` // 0..23（北京时间重置小时，如 0/5/8/10）
	ScheduleWindowStart string                `json:"scheduleWindowStart,omitempty"`
	ScheduleWindowEnd   string                `json:"scheduleWindowEnd,omitempty"`
	HTTPConfig          *HTTPCheckinConfig    `json:"httpConfig,omitempty"`
	WebViewConfig       *WebViewCheckinConfig `json:"webViewConfig,omitempty"`
	CreatedAt           int64                 `json:"createdAt"`
	UpdatedAt           int64                 `json:"updatedAt"`
}

// AccountCredentials 为内部明文凭据模型（仅在 Go 内存加解密，严禁直接返回前端）。
type AccountCredentials struct {
	Cookie        string            `json:"cookie,omitempty"`
	Authorization string            `json:"authorization,omitempty"`
	UserID        string            `json:"userId,omitempty"`
	Headers       map[string]string `json:"headers,omitempty"`
	LocalStorage  map[string]string `json:"localStorage,omitempty"`
	Extra         map[string]string `json:"extra,omitempty"`
}

// AccountRecord 内部持久层完整账号记录（凭据字段为 DPAPI+AES-256-GCM 密文）。
type AccountRecord struct {
	ID                      string
	TaskID                  string
	Label                   string
	Identity                string
	Enabled                 bool
	ProxyID                 string
	SessionName             string
	CredSealed              string
	CredSummary             string
	Status                  string
	ConsecutiveAuthFailures int
	CircuitOpen             bool
	CircuitReason           string
	StreakDays              int
	LastCheckinDate         string
	LastCheckinAt           int64
	LastRewardText          string
	LastBalanceText         string
	LastMessage             string
	NextRunAt               int64
	CreatedAt               int64
	UpdatedAt               int64
}

// AccountView 返回给前端的脱敏账号视图（零凭据明文）。
type AccountView struct {
	ID                      string `json:"id"`
	TaskID                  string `json:"taskId"`
	Label                   string `json:"label"`
	Identity                string `json:"identity,omitempty"`
	Enabled                 bool   `json:"enabled"`
	ProxyID                 string `json:"proxyId,omitempty"`
	SessionName             string `json:"sessionName"`
	HasCredentials          bool   `json:"hasCredentials"`
	CredentialSummary       string `json:"credentialSummary"`
	Status                  string `json:"status"`
	ConsecutiveAuthFailures int    `json:"consecutiveAuthFailures"`
	CircuitOpen             bool   `json:"circuitOpen"`
	CircuitReason           string `json:"circuitReason,omitempty"`
	StreakDays              int    `json:"streakDays"`
	LastCheckinDate         string `json:"lastCheckinDate,omitempty"`
	LastCheckinAt           int64  `json:"lastCheckinAt,omitempty"`
	LastRewardText          string `json:"lastRewardText,omitempty"`
	LastBalanceText         string `json:"lastBalanceText,omitempty"`
	LastMessage             string `json:"lastMessage,omitempty"`
	NextRunAt               int64  `json:"nextRunAt,omitempty"`
	HumanReason             string `json:"humanReason,omitempty"`
	HumanWindowOpen         bool   `json:"humanWindowOpen,omitempty"`
	CreatedAt               int64  `json:"createdAt"`
	UpdatedAt               int64  `json:"updatedAt"`
}

// AccountUpsertInput 供前端创建或更新账号（Credentials 留空表示保持原有密文不动）。
type AccountUpsertInput struct {
	ID               string              `json:"id,omitempty"`
	TaskID           string              `json:"taskId"`
	Label            string              `json:"label"`
	Identity         string              `json:"identity,omitempty"`
	Enabled          bool                `json:"enabled"`
	ProxyID          string              `json:"proxyId,omitempty"`
	ClearCredentials bool                `json:"clearCredentials,omitempty"`
	Credentials      *AccountCredentials `json:"credentials,omitempty"`
}

// CheckinLogEntry 记录单次签到或巡检执行流水（凭据已脱敏）。
type CheckinLogEntry struct {
	ID           string `json:"id"`
	TaskID       string `json:"taskId"`
	AccountID    string `json:"accountId"`
	TaskName     string `json:"taskName"`
	AccountLabel string `json:"accountLabel"`
	Mode         string `json:"mode"`
	Trigger      string `json:"trigger"`
	Status       string `json:"status"`
	RewardText   string `json:"rewardText,omitempty"`
	BalanceText  string `json:"balanceText,omitempty"`
	HTTPStatus   int    `json:"httpStatus,omitempty"`
	Message      string `json:"message"`
	DurationMs   int64  `json:"durationMs"`
	CreatedAt    int64  `json:"createdAt"`
}

// VaultKeyRecord 内部持久层免费 API Key 记录。
type VaultKeyRecord struct {
	ID              string
	Name            string
	Provider        string
	APIStyle        string // openai | anthropic | gemini | custom
	BaseURL         string
	KeySealed       string
	KeyMask         string
	FreeModels      []string
	DailyLimitText  string
	ExpiresAt       int64
	ProxyID         string
	LinkedOfferID   string
	ProbeURL        string
	Status          string // unknown | healthy | expiring | expired | error
	LastProbeAt     int64
	LastLatencyMs   int64
	LastBalanceText string
	LastModelsCount int
	LastError       string
	Notes           string
	CreatedAt       int64
	UpdatedAt       int64
}

// VaultKeyView 返回给前端的脱敏免费 API Key 视图。
type VaultKeyView struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Provider        string   `json:"provider"`
	APIStyle        string   `json:"apiStyle"`
	BaseURL         string   `json:"baseUrl"`
	KeyMask         string   `json:"keyMask"`
	HasKey          bool     `json:"hasKey"`
	FreeModels      []string `json:"freeModels"`
	DailyLimitText  string   `json:"dailyLimitText,omitempty"`
	ExpiresAt       int64    `json:"expiresAt,omitempty"`
	ExpiringSoon    bool     `json:"expiringSoon"`
	ProxyID         string   `json:"proxyId,omitempty"`
	LinkedOfferID   string   `json:"linkedOfferId,omitempty"`
	ProbeURL        string   `json:"probeUrl,omitempty"`
	Status          string   `json:"status"`
	LastProbeAt     int64    `json:"lastProbeAt,omitempty"`
	LastLatencyMs   int64    `json:"lastLatencyMs,omitempty"`
	LastBalanceText string   `json:"lastBalanceText,omitempty"`
	LastModelsCount int      `json:"lastModelsCount,omitempty"`
	LastError       string   `json:"lastError,omitempty"`
	Notes           string   `json:"notes,omitempty"`
	CreatedAt       int64    `json:"createdAt"`
	UpdatedAt       int64    `json:"updatedAt"`
}

// VaultKeyUpsertInput 供前端新增或更新免费 API Key。
type VaultKeyUpsertInput struct {
	ID             string   `json:"id,omitempty"`
	Name           string   `json:"name"`
	Provider       string   `json:"provider"`
	APIStyle       string   `json:"apiStyle"`
	BaseURL        string   `json:"baseUrl"`
	APIKey         string   `json:"apiKey,omitempty"` // 留空则保持既有密文
	FreeModels     []string `json:"freeModels,omitempty"`
	DailyLimitText string   `json:"dailyLimitText,omitempty"`
	ExpiresAt      int64    `json:"expiresAt,omitempty"`
	ProxyID        string   `json:"proxyId,omitempty"`
	LinkedOfferID  string   `json:"linkedOfferId,omitempty"`
	ProbeURL       string   `json:"probeUrl,omitempty"`
	Notes          string   `json:"notes,omitempty"`
}

// ProxyRecord 内部持久层代理配置记录。
type ProxyRecord struct {
	ID            string
	Name          string
	Scheme        string // http | https | socks5 | socks5h
	Host          string
	Port          int
	Username      string
	AuthSealed    string // 仅加密密码
	HasPassword   bool
	Enabled       bool
	LastLatencyMs int64
	LastTestAt    int64
	LastError     string
	CreatedAt     int64
	UpdatedAt     int64
}

// ProxyView 返回给前端的脱敏代理视图。
type ProxyView struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Scheme        string `json:"scheme"`
	Host          string `json:"host"`
	Port          int    `json:"port"`
	Username      string `json:"username,omitempty"`
	HasPassword   bool   `json:"hasPassword"`
	Enabled       bool   `json:"enabled"`
	LastLatencyMs int64  `json:"lastLatencyMs,omitempty"`
	LastTestAt    int64  `json:"lastTestAt,omitempty"`
	LastError     string `json:"lastError,omitempty"`
	CreatedAt     int64  `json:"createdAt"`
	UpdatedAt     int64  `json:"updatedAt"`
}

// ProxyUpsertInput 供前端增改代理。
type ProxyUpsertInput struct {
	ID            string `json:"id,omitempty"`
	Name          string `json:"name"`
	Scheme        string `json:"scheme"`
	Host          string `json:"host"`
	Port          int    `json:"port"`
	Username      string `json:"username,omitempty"`
	Password      string `json:"password,omitempty"`
	ClearPassword bool   `json:"clearPassword,omitempty"`
	Enabled       bool   `json:"enabled"`
}

// ProtocolTemplate 描述内置或可复用的签到协议模板。
type ProtocolTemplate struct {
	ID            string                `json:"id"`
	Name          string                `json:"name"`
	Category      string                `json:"category"`
	Mode          string                `json:"mode"`
	Description   string                `json:"description"`
	SiteURL       string                `json:"siteUrl,omitempty"`
	ResetHour     int                   `json:"resetHour"`
	HTTPConfig    *HTTPCheckinConfig    `json:"httpConfig,omitempty"`
	WebViewConfig *WebViewCheckinConfig `json:"webViewConfig,omitempty"`
	Hints         []string              `json:"hints,omitempty"`
}

// CurlParseResult 返回粘贴 cURL 一键解析后的非敏感模板预览与分离出的凭据键摘要。
type CurlParseResult struct {
	SiteURL             string              `json:"siteUrl"`
	SuggestedName       string              `json:"suggestedName"`
	HTTPConfig          HTTPCheckinConfig   `json:"httpConfig"`
	ExtractedSecrets    AccountCredentials  `json:"extractedSecrets"`
	DetectedSecretNames []string            `json:"detectedSecretNames"`
	Warnings            []string            `json:"warnings,omitempty"`
}

// DailyTrendPoint 记录近 14 天每日签到统计。
type DailyTrendPoint struct {
	Date    string `json:"date"`
	Success int    `json:"success"`
	Already int    `json:"already"`
	Failed  int    `json:"failed"`
}

// OverviewStats 聚合全站（本模块 + AI 平台）今日签到总览数据。
type OverviewStats struct {
	Date                  string                              `json:"date"`
	FreebiesTotalAccounts int                                 `json:"freebiesTotalAccounts"`
	FreebiesDoneToday     int                                 `json:"freebiesDoneToday"`
	FreebiesPendingToday  int                                 `json:"freebiesPendingToday"`
	FreebiesNeedsHuman    int                                 `json:"freebiesNeedsHuman"`
	FreebiesCircuitOpen   int                                 `json:"freebiesCircuitOpen"`
	AIPlatforms           []contract.AICheckinPlatformSummary `json:"aiPlatforms"`
	TotalAllAccounts      int                                 `json:"totalAllAccounts"`
	DoneAllToday          int                                 `json:"doneAllToday"`
	PendingAllToday       int                                 `json:"pendingAllToday"`
	ActiveOffersCount     int                                 `json:"activeOffersCount"`
	NewOffersCount        int                                 `json:"newOffersCount"`
	ExpiringOffersCount   int                                 `json:"expiringOffersCount"`
	TotalCNYValue         float64                             `json:"totalCnyValue"`
	VaultKeysCount        int                                 `json:"vaultKeysCount"`
	VaultHealthyCount     int                                 `json:"vaultHealthyCount"`
	VaultExpiringCount    int                                 `json:"vaultExpiringCount"`
	Trend14d              []DailyTrendPoint                   `json:"trend14d"`
}

// Snapshot 是前端拉取的全量只读聚合快照（绝对零明文凭据）。
type Snapshot struct {
	Overview         OverviewStats      `json:"overview"`
	Policy           PolicyConfig       `json:"policy"`
	Feeds            []FeedSource       `json:"feeds"`
	Offers           []OfferItem        `json:"offers"`
	Tasks            []CheckinTask      `json:"tasks"`
	Accounts         []AccountView      `json:"accounts"`
	Logs             []CheckinLogEntry  `json:"logs"`
	VaultKeys        []VaultKeyView     `json:"vaultKeys"`
	Proxies          []ProxyView        `json:"proxies"`
	Templates        []ProtocolTemplate `json:"templates"`
	RecommendedSites []RecommendedSite  `json:"recommendedSites"`
	UpdatedAtMs      int64              `json:"updatedAtMs"`
}

// PortableBundle 用于 Mote 本地加密备份与 WebDAV 跨机加密同步（不含本机 WebView2 缓存）。
type PortableBundle struct {
	Policy       PolicyConfig              `json:"policy"`
	CustomFeeds  []FeedSource              `json:"customFeeds,omitempty"`
	CustomOffers []OfferItem               `json:"customOffers,omitempty"`
	OfferStates  []OfferState              `json:"offerStates,omitempty"`
	Tasks        []CheckinTask             `json:"tasks,omitempty"`
	Accounts     []PortableAccount         `json:"accounts,omitempty"`
	VaultKeys    []PortableVaultKey        `json:"vaultKeys,omitempty"`
	Proxies      []PortableProxy           `json:"proxies,omitempty"`
}

type PortableAccount struct {
	ID          string              `json:"id"`
	TaskID      string              `json:"taskId"`
	Label       string              `json:"label"`
	Identity    string              `json:"identity,omitempty"`
	Enabled     bool                `json:"enabled"`
	ProxyID     string              `json:"proxyId,omitempty"`
	SessionName string              `json:"sessionName"`
	Credentials *AccountCredentials `json:"credentials,omitempty"`
	StreakDays  int                 `json:"streakDays,omitempty"`
	UpdatedAt   int64               `json:"updatedAt"`
}

type PortableVaultKey struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Provider       string   `json:"provider"`
	APIStyle       string   `json:"apiStyle"`
	BaseURL        string   `json:"baseUrl"`
	APIKey         string   `json:"apiKey,omitempty"`
	FreeModels     []string `json:"freeModels,omitempty"`
	DailyLimitText string   `json:"dailyLimitText,omitempty"`
	ExpiresAt      int64    `json:"expiresAt,omitempty"`
	ProxyID        string   `json:"proxyId,omitempty"`
	LinkedOfferID  string   `json:"linkedOfferId,omitempty"`
	ProbeURL       string   `json:"probeUrl,omitempty"`
	Notes          string   `json:"notes,omitempty"`
	UpdatedAt      int64    `json:"updatedAt"`
}

type PortableProxy struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Scheme    string `json:"scheme"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	Enabled   bool   `json:"enabled"`
	UpdatedAt int64  `json:"updatedAt"`
}

func randomID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func isValidHHMM(s string) bool {
	if len(s) != 5 || s[2] != ':' {
		return false
	}
	_, err := time.Parse("15:04", s)
	return err == nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func normalizeCategory(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case OfferCatDaily:
		return OfferCatDaily
	case OfferCatWeekly:
		return OfferCatWeekly
	case OfferCatMonthly:
		return OfferCatMonthly
	default:
		return OfferCatOther
	}
}

func beijingLocation() *time.Location {
	return time.FixedZone("CST", 8*3600)
}

func logicalCheckinDate(now time.Time, resetHour int) string {
	bj := now.In(beijingLocation())
	if resetHour < 0 || resetHour > 23 {
		resetHour = 0
	}
	if bj.Hour() < resetHour {
		bj = bj.AddDate(0, 0, -1)
	}
	return bj.Format("2006-01-02")
}
