package spi

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// OAuthSessionView 描述当前进行中的 OAuth / 设备码授权状态。
type OAuthSessionView struct {
	Platform        string `json:"platform"`
	Mode            string `json:"mode"` // browser | device
	LoginID         string `json:"loginId"`
	AuthURL         string `json:"authUrl"`
	UserCode        string `json:"userCode,omitempty"`
	CallbackHint    string `json:"callbackHint,omitempty"`
	ReauthAccountID string `json:"reauthAccountId,omitempty"`
	Status          string `json:"status"` // pending | completed | failed | cancelled
	Error           string `json:"error,omitempty"`
	Warning         string `json:"warning,omitempty"`
	ValidationURL   string `json:"validationUrl,omitempty"`
	ExpiresAt       int64  `json:"expiresAt"`
}

// StartOAuthReq 描述通用 OAuth 发起请求（平台特有参数通过 Extra 透传）。
type StartOAuthReq struct {
	Platform        string          `json:"platform"`
	Mode            string          `json:"mode,omitempty"`
	ReauthAccountID string          `json:"reauthAccountId,omitempty"`
	Extra           json.RawMessage `json:"extra,omitempty"`
}

// CheckinState 描述单个账号的每日签到结果。
type CheckinState struct {
	CheckedInToday bool            `json:"checkedInToday"`
	Active         bool            `json:"active"`
	LastCheckinAt  int64           `json:"lastCheckinAt,omitempty"`
	LastMessage    string          `json:"lastMessage,omitempty"`
	Extra          json.RawMessage `json:"extra,omitempty"`
}

// CheckinAccountLog 记录批量签到中单个账号的执行明细。
type CheckinAccountLog struct {
	AccountID string `json:"accountId"`
	Label     string `json:"label"`
	Status    string `json:"status"` // ok | already | skipped | failed
	Message   string `json:"message,omitempty"`
}

// CheckinLogRecord 记录单平台一次批量签到的汇总日志。
type CheckinLogRecord struct {
	ID                  string              `json:"id"`
	Platform            string              `json:"platform"`
	Trigger             string              `json:"trigger"`
	SuccessCount        int                 `json:"successCount"`
	AlreadyCheckedCount int                 `json:"alreadyCheckedCount"`
	FailedCount         int                 `json:"failedCount"`
	Entries             []CheckinAccountLog `json:"entries,omitempty"`
	CreatedAt           int64               `json:"createdAt"`
}

// AutoSwitchDecision 描述单平台自动守护评估结果。
type AutoSwitchDecision struct {
	ShouldSwitch bool
	CandidateID  string
	Reason       string
	Restart      bool
}

// PercentAutoSwitchConfig 是通用百分比低额自动切号守护配置。
type PercentAutoSwitchConfig struct {
	AlertEnabled        bool     `json:"alertEnabled"`
	AutoSwitchEnabled   bool     `json:"autoSwitchEnabled"`
	Threshold           int      `json:"threshold"`
	ScopeMode           string   `json:"scopeMode"` // all | group | selected
	CandidateGroupID    string   `json:"candidateGroupId,omitempty"`
	CandidateAccountIDs []string `json:"candidateAccountIds,omitempty"`
	RestartOnAutoSwitch bool     `json:"restartOnAutoSwitch"`
}

func DefaultPercentAutoSwitchConfig() PercentAutoSwitchConfig {
	return PercentAutoSwitchConfig{
		Threshold:           15,
		ScopeMode:           "all",
		RestartOnAutoSwitch: true,
	}
}

// AutoBackupSettings 配置本地定时加密备份策略。
type AutoBackupSettings struct {
	Enabled       bool   `json:"enabled"`
	IntervalHours int    `json:"intervalHours"`
	RetentionDays int    `json:"retentionDays"`
	MaxCount      int    `json:"maxCount"`
	Format        string `json:"format"` // vault | encrypted
	LastBackupAt  int64  `json:"lastBackupAt,omitempty"`
}

// QuotaRefreshStrategySettings 是平台无关的全局刷新、静默时段与本地推算通用参数。
type QuotaRefreshStrategySettings struct {
	Mode                     string          `json:"mode"` // hybrid | local_first | remote_first | manual_only | custom
	ActiveRefreshMinutes     int             `json:"activeRefreshMinutes"`
	AutoRefreshMinutes       int             `json:"autoRefreshMinutes"`
	AutoRefreshSeconds       int             `json:"autoRefreshSeconds,omitempty"`
	ForegroundRefreshEnabled bool            `json:"foregroundRefreshEnabled"`
	QuietHoursEnabled        bool            `json:"quietHoursEnabled"`
	QuietHoursStart          string          `json:"quietHoursStart"`
	QuietHoursEnd            string          `json:"quietHoursEnd"`
	ResetDueAutoVerify       bool            `json:"resetDueAutoVerify"`
	LocalPollSeconds         int             `json:"localPollSeconds"`
	BudgetSourceMode         string          `json:"budgetSourceMode"` // auto | ewma_prior | prior_only
	FloorClampPct            int             `json:"floorClampPct"`
	CrossResetVirtualAnchor  bool            `json:"crossResetVirtualAnchor"`
	RemoteGapAntiPollution   bool            `json:"remoteGapAntiPollution"`
	LowQuotaPreGuardVerify   bool            `json:"lowQuotaPreGuardVerify"`
	LocalCalcDebugLog        bool            `json:"localCalcDebugLog"`
	PlatformAutoRefresh      map[string]bool `json:"platformAutoRefresh,omitempty"`
	PlatformLiveProjection   map[string]bool `json:"platformLiveProjection,omitempty"`
}

// GlobalAISettings 仅保留真正跨平台的通用设置（零平台私货）。
type GlobalAISettings struct {
	RestartOnSwitch           bool                          `json:"restartOnSwitch"`
	PrivacyMode               bool                          `json:"privacyMode"`
	CustomClientPaths         map[string]string             `json:"customClientPaths,omitempty"`
	DisplayCurrency           string                        `json:"displayCurrency"`
	PricingMode               string                        `json:"pricingMode"` // standard | promo
	RefreshStrategy           QuotaRefreshStrategySettings  `json:"refreshStrategy"`
	QuotaRefreshCustomProfile *QuotaRefreshStrategySettings `json:"quotaRefreshCustomProfile,omitempty"`
	AutoBackup                AutoBackupSettings            `json:"autoBackup"`
	WakeupRiskAccepted        bool                          `json:"wakeupRiskAccepted"`
}

func DefaultGlobalAISettings() GlobalAISettings {
	return GlobalAISettings{
		RestartOnSwitch:   true,
		PrivacyMode:       false,
		CustomClientPaths: map[string]string{},
		DisplayCurrency:   "USD",
		PricingMode:       "standard",
		RefreshStrategy: QuotaRefreshStrategySettings{
			Mode:                     "hybrid",
			ActiveRefreshMinutes:     0,
			AutoRefreshMinutes:       30,
			ForegroundRefreshEnabled: true,
			QuietHoursEnabled:        false,
			QuietHoursStart:          "00:00",
			QuietHoursEnd:            "07:00",
			ResetDueAutoVerify:       true,
			LocalPollSeconds:         20,
			BudgetSourceMode:         "auto",
			FloorClampPct:            1,
			CrossResetVirtualAnchor:  true,
			RemoteGapAntiPollution:   true,
			LowQuotaPreGuardVerify:   true,
			LocalCalcDebugLog:        false,
			PlatformAutoRefresh:      map[string]bool{},
			PlatformLiveProjection:   map[string]bool{},
		},
		AutoBackup: AutoBackupSettings{
			Enabled:       false,
			IntervalHours: 24,
			RetentionDays: 15,
			MaxCount:      20,
			Format:        "vault",
		},
	}
}

func NormalizeGlobalAISettings(s *GlobalAISettings) {
	if s == nil {
		return
	}
	if s.CustomClientPaths == nil {
		s.CustomClientPaths = map[string]string{}
	}
	cur := strings.ToUpper(strings.TrimSpace(s.DisplayCurrency))
	if _, ok := CurrencyCatalog[cur]; !ok {
		cur = "USD"
	}
	s.DisplayCurrency = cur
	if s.PricingMode != "promo" {
		s.PricingMode = "standard"
	}
	normalizeRefreshStrategy(&s.RefreshStrategy)
	if s.QuotaRefreshCustomProfile != nil {
		normalizeRefreshStrategy(s.QuotaRefreshCustomProfile)
		s.QuotaRefreshCustomProfile.Mode = "custom"
	}
	if s.AutoBackup.IntervalHours <= 0 {
		s.AutoBackup.IntervalHours = 24
	}
	if s.AutoBackup.RetentionDays <= 0 {
		s.AutoBackup.RetentionDays = 15
	}
	if s.AutoBackup.MaxCount <= 0 {
		s.AutoBackup.MaxCount = 20
	}
	if s.AutoBackup.Format != "vault" && s.AutoBackup.Format != "encrypted" {
		s.AutoBackup.Format = "vault"
	}
}

func normalizeRefreshStrategy(rs *QuotaRefreshStrategySettings) {
	if rs == nil {
		return
	}
	switch strings.ToLower(strings.TrimSpace(rs.Mode)) {
	case "hybrid", "local_first", "remote_first", "manual_only", "custom":
		rs.Mode = strings.ToLower(strings.TrimSpace(rs.Mode))
	default:
		rs.Mode = "hybrid"
	}
	if rs.ActiveRefreshMinutes < 0 {
		rs.ActiveRefreshMinutes = 0
	} else if rs.ActiveRefreshMinutes > 0 && rs.ActiveRefreshMinutes < 15 {
		rs.ActiveRefreshMinutes = 15
	} else if rs.ActiveRefreshMinutes > 60 {
		rs.ActiveRefreshMinutes = 60
	}
	if rs.AutoRefreshSeconds < 0 {
		rs.AutoRefreshSeconds = 0
	} else if rs.AutoRefreshSeconds > 0 {
		if rs.AutoRefreshSeconds < 10 {
			rs.AutoRefreshSeconds = 10
		} else if rs.AutoRefreshSeconds > 120*60 {
			rs.AutoRefreshSeconds = 120 * 60
		}
		rs.AutoRefreshMinutes = 0
	}
	if rs.AutoRefreshSeconds == 0 {
		if rs.AutoRefreshMinutes < 0 {
			rs.AutoRefreshMinutes = 0
		} else if rs.AutoRefreshMinutes > 0 && rs.AutoRefreshMinutes < 30 {
			rs.AutoRefreshMinutes = 30
		} else if rs.AutoRefreshMinutes > 120 {
			rs.AutoRefreshMinutes = 120
		}
	}
	if _, ok := ParseHHMMMinutes(rs.QuietHoursStart); !ok {
		rs.QuietHoursStart = "00:00"
	}
	if _, ok := ParseHHMMMinutes(rs.QuietHoursEnd); !ok {
		rs.QuietHoursEnd = "07:00"
	}
	if rs.LocalPollSeconds <= 0 {
		rs.LocalPollSeconds = 20
	} else if rs.LocalPollSeconds < 10 {
		rs.LocalPollSeconds = 10
	} else if rs.LocalPollSeconds > 120 {
		rs.LocalPollSeconds = 120
	}
	switch strings.ToLower(strings.TrimSpace(rs.BudgetSourceMode)) {
	case "auto", "ewma_prior", "prior_only":
		rs.BudgetSourceMode = strings.ToLower(strings.TrimSpace(rs.BudgetSourceMode))
	default:
		rs.BudgetSourceMode = "auto"
	}
	if rs.FloorClampPct < 0 {
		rs.FloorClampPct = 0
	} else if rs.FloorClampPct > 10 {
		rs.FloorClampPct = 10
	}
	if rs.PlatformAutoRefresh == nil {
		rs.PlatformAutoRefresh = map[string]bool{}
	}
	if rs.PlatformLiveProjection == nil {
		rs.PlatformLiveProjection = map[string]bool{}
	}
}

// AutoRefreshInterval 返回全量账号池后台串行巡检的有效间隔；0 表示关闭。
// 优先使用秒级配置（如 10s 档位），未设置时回退兼容既有分钟配置。
func (rs QuotaRefreshStrategySettings) AutoRefreshInterval() time.Duration {
	if rs.AutoRefreshSeconds > 0 {
		return time.Duration(rs.AutoRefreshSeconds) * time.Second
	}
	if rs.AutoRefreshMinutes > 0 {
		return time.Duration(rs.AutoRefreshMinutes) * time.Minute
	}
	return 0
}

func IsPlatformAutoRefreshEnabled(cfg QuotaRefreshStrategySettings, platformID string) bool {
	if len(cfg.PlatformAutoRefresh) == 0 {
		return true
	}
	v, ok := cfg.PlatformAutoRefresh[strings.ToLower(strings.TrimSpace(platformID))]
	if !ok {
		return true
	}
	return v
}

func IsPlatformLiveProjectionEnabled(cfg QuotaRefreshStrategySettings, platformID string) bool {
	if len(cfg.PlatformLiveProjection) == 0 {
		return true
	}
	v, ok := cfg.PlatformLiveProjection[strings.ToLower(strings.TrimSpace(platformID))]
	if !ok {
		return true
	}
	return v
}

// ProgressTrack 与 ProgressEvent 描述长耗时批量刷新/切号/导入进度。
type ProgressTrack struct {
	Key          string `json:"key,omitempty"`
	Platform     string `json:"platform,omitempty"`
	Done         int    `json:"done"`
	Completed    int    `json:"completed"`
	Total        int    `json:"total"`
	Succeeded    int    `json:"succeeded"`
	Failed       int    `json:"failed"`
	CurrentKey   string `json:"currentKey,omitempty"`
	CurrentLabel string `json:"currentLabel,omitempty"`
	Label        string `json:"label,omitempty"`
	Status       string `json:"status"`
}

type ProgressEvent struct {
	TaskID       string          `json:"taskId"`
	Kind         string          `json:"kind"` // refresh_all | batch_refresh | switch_account | import | import_refresh | batch_checkin
	Platform     string          `json:"platform,omitempty"`
	Done         int             `json:"done"`
	Completed    int             `json:"completed"`
	Total        int             `json:"total"`
	Succeeded    int             `json:"succeeded"`
	Failed       int             `json:"failed"`
	CurrentKey   string          `json:"currentKey,omitempty"`
	CurrentLabel string          `json:"currentLabel,omitempty"`
	ActiveTrack  string          `json:"activeTrack,omitempty"`
	Label        string          `json:"label,omitempty"`
	Message      string          `json:"message,omitempty"`
	Status       string          `json:"status"` // running | completed | failed
	Tracks       []ProgressTrack `json:"tracks,omitempty"`
}

// WakeupTask 与 WakeupHistoryEntry 描述定时/重置后唤醒任务。
type WakeupTask struct {
	ID          string   `json:"id"`
	Platform    string   `json:"platform"`
	Name        string   `json:"name"`
	Enabled     bool     `json:"enabled"`
	Mode        string   `json:"mode"` // schedule | on_reset
	Times       []string `json:"times,omitempty"`
	AccountIDs  []string `json:"accountIds,omitempty"`
	Model       string   `json:"model,omitempty"`
	LastRunAt   int64    `json:"lastRunAt,omitempty"`
	LastStatus  string   `json:"lastStatus,omitempty"`
	LastSummary string   `json:"lastSummary,omitempty"`
	CreatedAt   int64    `json:"createdAt"`
}

type WakeupTaskInput struct {
	ID         string   `json:"id,omitempty"`
	Platform   string   `json:"platform"`
	Name       string   `json:"name"`
	Enabled    bool     `json:"enabled"`
	Mode       string   `json:"mode"`
	Times      []string `json:"times,omitempty"`
	AccountIDs []string `json:"accountIds,omitempty"`
	Model      string   `json:"model,omitempty"`
}

type WakeupHistoryEntry struct {
	ID         string `json:"id"`
	TaskID     string `json:"taskId"`
	TaskName   string `json:"taskName"`
	Platform   string `json:"platform"`
	Trigger    string `json:"trigger"`
	Total      int    `json:"total"`
	Succeeded  int    `json:"succeeded"`
	Failed     int    `json:"failed"`
	Summary    string `json:"summary"`
	DurationMs int64  `json:"durationMs"`
	ExecutedAt int64  `json:"executedAt"`
}

// --- 通用纯工具函数 ---

func StableID(prefix, seed string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(seed))))
	return prefix + "_" + hex.EncodeToString(sum[:8])
}

func RandomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func RandomUUIDv4() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func MaskSecret(secret string) string {
	n := len(secret)
	if n <= 8 {
		return "****"
	}
	return secret[:6] + "•••" + secret[n-4:]
}

func NonEmptyOr(primary, fallback string) string {
	if strings.TrimSpace(primary) != "" {
		return strings.TrimSpace(primary)
	}
	return fallback
}

func ParseHHMMMinutes(raw string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 2 {
		return 0, false
	}
	h, errH := strconv.Atoi(parts[0])
	m, errM := strconv.Atoi(parts[1])
	if errH != nil || errM != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

func IsTimeInQuietHours(cfg QuotaRefreshStrategySettings, now time.Time) bool {
	if !cfg.QuietHoursEnabled {
		return false
	}
	startMin, okS := ParseHHMMMinutes(cfg.QuietHoursStart)
	endMin, okE := ParseHHMMMinutes(cfg.QuietHoursEnd)
	if !okS || !okE || startMin == endMin {
		return false
	}
	curMin := now.Hour()*60 + now.Minute()
	if startMin < endMin {
		return curMin >= startMin && curMin < endMin
	}
	return curMin >= startMin || curMin < endMin
}

func NormalizeTierKey(raw string) string {
	u := strings.ToUpper(strings.TrimSpace(raw))
	if u == "" {
		return "FREE"
	}
	if strings.Contains(u, "API") {
		return "API_KEY"
	}
	if (strings.Contains(u, "ULTRA") && strings.Contains(u, "LITE")) || strings.Contains(u, "5X") {
		return "ULTRA_LITE"
	}
	if strings.Contains(u, "ULTRA") || strings.Contains(u, "FLAGSHIP") || strings.Contains(u, "旗舰") {
		return "ULTRA"
	}
	if strings.Contains(u, "ENTERPRISE") || strings.Contains(u, "TEAM") || strings.Contains(u, "BUSINESS") || strings.Contains(u, "POWER") || strings.Contains(u, "企业") {
		return "ENTERPRISE"
	}
	if strings.Contains(u, "PRO") || strings.Contains(u, "PLUS") || strings.Contains(u, "专业") {
		return "PRO"
	}
	if strings.Contains(u, "TRIAL") || strings.Contains(u, "试用") {
		return "TRIAL"
	}
	if strings.Contains(u, "FREE") || strings.Contains(u, "免费") {
		return "FREE"
	}
	return u
}
