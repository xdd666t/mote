package aihub

import (
	"encoding/json"
	"strings"
	"time"
)

const (
	aihubNamespace  = "aihub"
	aihubStateKeyV4 = "hub_state_v4"
	aihubStateKeyV3 = "hub_state_v3"
	aihubStateKeyV2 = "hub_state_v2"
)

// storedCodexAccount 为持久化层专属结构：密文字段显式序列化进 SQLite，绝不直返前端。
type storedCodexAccount struct {
	ID                      string      `json:"id"`
	Email                   string      `json:"email"`
	DisplayName             string      `json:"displayName,omitempty"`
	AccountName             string      `json:"accountName,omitempty"`
	AccountStructure        string      `json:"accountStructure,omitempty"`
	AuthMode                string      `json:"authMode"`
	APIProviderMode         string      `json:"apiProviderMode,omitempty"`
	PlanType                string      `json:"planType,omitempty"`
	SubscriptionActiveUntil string      `json:"subscriptionActiveUntil,omitempty"`
	AccountID               string      `json:"accountId,omitempty"`
	OrganizationID          string      `json:"organizationId,omitempty"`
	UserID                  string      `json:"userId,omitempty"`
	APIBaseURL              string      `json:"apiBaseUrl,omitempty"`
	APIModel                string      `json:"apiModel,omitempty"`
	APIKeyMasked            string      `json:"apiKeyMasked,omitempty"`
	Quota                   *CodexQuota `json:"quota,omitempty"`
	QuotaError              string      `json:"quotaError,omitempty"`
	RequiresReauth          bool        `json:"requiresReauth"`
	ReauthReason            string      `json:"reauthReason,omitempty"`
	TokenRevoked            bool        `json:"tokenRevoked,omitempty"`
	Disabled                bool        `json:"disabled"`
	DisabledReason          string      `json:"disabledReason,omitempty"`
	DeviceRestricted        bool        `json:"deviceRestricted,omitempty"`
	DeviceRestrictedReason  string      `json:"deviceRestrictedReason,omitempty"`
	LastAccountCheckAt      int64       `json:"lastAccountCheckAt,omitempty"`
	GroupID                 string      `json:"groupId,omitempty"`
	Tags                    []string    `json:"tags,omitempty"`
	Notes                   string      `json:"notes,omitempty"`
	Priority                int         `json:"priority"`
	CreatedAt               int64       `json:"createdAt"`
	LastUsedAt              int64       `json:"lastUsedAt"`
	LastSwitchedAt          int64       `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt         int64       `json:"lastRefreshedAt"`
	TokenGeneration         int64       `json:"tokenGeneration,omitempty"`
	TokenUpdatedAt          int64       `json:"tokenUpdatedAt,omitempty"`
	AccessTokenSealed       string      `json:"accessTokenSealed,omitempty"`
	RefreshTokenSealed      string      `json:"refreshTokenSealed,omitempty"`
	IDTokenSealed           string      `json:"idTokenSealed,omitempty"`
	APIKeySealed            string      `json:"apiKeySealed,omitempty"`
}

func (s storedCodexAccount) toPublic() CodexAccountRecord {
	var tags []string
	if len(s.Tags) > 0 {
		tags = append([]string(nil), s.Tags...)
	}
	var quota *CodexQuota
	if s.Quota != nil {
		cp := *s.Quota
		quota = &cp
	}
	return CodexAccountRecord{
		ID:                      s.ID,
		Email:                   s.Email,
		DisplayName:             s.DisplayName,
		AccountName:             s.AccountName,
		AccountStructure:        s.AccountStructure,
		AuthMode:                s.AuthMode,
		APIProviderMode:         s.APIProviderMode,
		PlanType:                s.PlanType,
		SubscriptionActiveUntil: s.SubscriptionActiveUntil,
		AccountID:               s.AccountID,
		OrganizationID:          s.OrganizationID,
		UserID:                  s.UserID,
		APIBaseURL:              s.APIBaseURL,
		APIModel:                s.APIModel,
		APIKeyMasked:            s.APIKeyMasked,
		HasRefreshToken:         strings.TrimSpace(s.RefreshTokenSealed) != "",
		HasAccessToken:          strings.TrimSpace(s.AccessTokenSealed) != "",
		TokenGeneration:         s.TokenGeneration,
		TokenUpdatedAt:          s.TokenUpdatedAt,
		Quota:                   quota,
		QuotaError:              s.QuotaError,
		RequiresReauth:          s.RequiresReauth,
		ReauthReason:            s.ReauthReason,
		TokenRevoked:            s.TokenRevoked,
		Disabled:                s.Disabled,
		DisabledReason:          s.DisabledReason,
		DeviceRestricted:        s.DeviceRestricted,
		DeviceRestrictedReason:  s.DeviceRestrictedReason,
		GroupID:                 s.GroupID,
		Tags:                    tags,
		Notes:                   s.Notes,
		Priority:                s.Priority,
		CreatedAt:               s.CreatedAt,
		LastUsedAt:              s.LastUsedAt,
		LastSwitchedAt:          s.LastSwitchedAt,
		LastRefreshedAt:         s.LastRefreshedAt,
	}
}

// storedAntigravityAccount 为持久化层专属 Antigravity 记录。
type storedAntigravityAccount struct {
	ID                 string            `json:"id"`
	Email              string            `json:"email"`
	DisplayName        string            `json:"displayName,omitempty"`
	ProjectID          string            `json:"projectId,omitempty"`
	IsGCPTos           bool              `json:"isGcpTos"`
	PendingOAuth       bool              `json:"pendingOAuth"`
	Disabled           bool              `json:"disabled"`
	DisabledReason     string            `json:"disabledReason,omitempty"`
	Quota              *AntigravityQuota `json:"quota,omitempty"`
	QuotaError         string            `json:"quotaError,omitempty"`
	QuotaErrorCode     int               `json:"quotaErrorCode,omitempty"`
	ErrorReason        string            `json:"errorReason,omitempty"`
	ValidationURL      string            `json:"validationUrl,omitempty"`
	RequiresReauth     bool              `json:"requiresReauth"`
	ReauthReason       string            `json:"reauthReason,omitempty"`
	GroupID            string            `json:"groupId,omitempty"`
	Tags               []string          `json:"tags,omitempty"`
	Notes              string            `json:"notes,omitempty"`
	Priority           int               `json:"priority"`
	CreatedAt          int64             `json:"createdAt"`
	LastUsedAt         int64             `json:"lastUsedAt"`
	LastSwitchedAt     int64             `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt    int64             `json:"lastRefreshedAt"`
	TokenExpirySec     int64             `json:"tokenExpirySec,omitempty"`
	OAuthScope         string            `json:"oauthScope,omitempty"`
	AccessTokenSealed  string            `json:"accessTokenSealed,omitempty"`
	RefreshTokenSealed string            `json:"refreshTokenSealed,omitempty"`
	IDTokenSealed      string            `json:"idTokenSealed,omitempty"`
}

func (s storedAntigravityAccount) toPublic() AntigravityAccountRecord {
	var tags []string
	if len(s.Tags) > 0 {
		tags = append([]string(nil), s.Tags...)
	}
	var quota *AntigravityQuota
	if s.Quota != nil {
		cp := *s.Quota
		if len(s.Quota.Credits) > 0 {
			cp.Credits = append([]AntigravityCredit(nil), s.Quota.Credits...)
		}
		if len(s.Quota.Buckets) > 0 {
			cp.Buckets = append([]AntigravityQuotaBucket(nil), s.Quota.Buckets...)
		}
		if len(s.Quota.Models) > 0 {
			cp.Models = append([]AntigravityModelQuota(nil), s.Quota.Models...)
		}
		quota = &cp
	}
	_, scopeWarn := checkAntigravityOAuthScope(s.OAuthScope)
	return AntigravityAccountRecord{
		ID:              s.ID,
		Email:           s.Email,
		DisplayName:     s.DisplayName,
		ProjectID:       s.ProjectID,
		IsGCPTos:        s.IsGCPTos,
		PendingOAuth:    s.PendingOAuth,
		Disabled:        s.Disabled,
		DisabledReason:  s.DisabledReason,
		HasRefreshToken: strings.TrimSpace(s.RefreshTokenSealed) != "",
		HasAccessToken:  strings.TrimSpace(s.AccessTokenSealed) != "",
		TokenExpirySec:  s.TokenExpirySec,
		ScopeWarning:    scopeWarn,
		Quota:           quota,
		QuotaError:      s.QuotaError,
		QuotaErrorCode:  s.QuotaErrorCode,
		ErrorReason:     s.ErrorReason,
		ValidationURL:   s.ValidationURL,
		RequiresReauth:  s.RequiresReauth,
		ReauthReason:    s.ReauthReason,
		GroupID:         s.GroupID,
		Tags:            tags,
		Notes:           s.Notes,
		Priority:        s.Priority,
		CreatedAt:       s.CreatedAt,
		LastUsedAt:      s.LastUsedAt,
		LastSwitchedAt:  s.LastSwitchedAt,
		LastRefreshedAt: s.LastRefreshedAt,
	}
}

// storedWorkBuddyAccount 为持久化层专属 WorkBuddy 记录。
type storedWorkBuddyAccount struct {
	ID                 string                 `json:"id"`
	Email              string                 `json:"email"`
	UID                string                 `json:"uid,omitempty"`
	Nickname           string                 `json:"nickname,omitempty"`
	EnterpriseID       string                 `json:"enterpriseId,omitempty"`
	EnterpriseName     string                 `json:"enterpriseName,omitempty"`
	Domain             string                 `json:"domain,omitempty"`
	PaymentType        string                 `json:"paymentType,omitempty"`
	PlanType           string                 `json:"planType,omitempty"`
	Quota              *WorkBuddyQuota        `json:"quota,omitempty"`
	Checkin            *WorkBuddyCheckinState `json:"checkin,omitempty"`
	QuotaError         string                 `json:"quotaError,omitempty"`
	RequiresReauth     bool                   `json:"requiresReauth"`
	ReauthReason       string                 `json:"reauthReason,omitempty"`
	GroupID            string                 `json:"groupId,omitempty"`
	Tags               []string               `json:"tags,omitempty"`
	Notes              string                 `json:"notes,omitempty"`
	Priority           int                    `json:"priority"`
	CreatedAt          int64                  `json:"createdAt"`
	LastUsedAt         int64                  `json:"lastUsedAt"`
	LastSwitchedAt     int64                  `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt    int64                  `json:"lastRefreshedAt"`
	TokenType          string                 `json:"tokenType,omitempty"`
	ExpiresAt          int64                  `json:"expiresAt,omitempty"`
	AccessTokenSealed  string                 `json:"accessTokenSealed,omitempty"`
	RefreshTokenSealed string                 `json:"refreshTokenSealed,omitempty"`
	AuthRawSealed      string                 `json:"authRawSealed,omitempty"`
	ProfileRawSealed   string                 `json:"profileRawSealed,omitempty"`
	QuotaRawSealed     string                 `json:"quotaRawSealed,omitempty"`
}

func (s storedWorkBuddyAccount) toPublic() WorkBuddyAccountRecord {
	var tags []string
	if len(s.Tags) > 0 {
		tags = append([]string(nil), s.Tags...)
	}
	var quota *WorkBuddyQuota
	if s.Quota != nil {
		cp := *s.Quota
		if len(s.Quota.Groups) > 0 {
			cp.Groups = append([]WorkBuddyCreditGroup(nil), s.Quota.Groups...)
		}
		if len(s.Quota.Packages) > 0 {
			cp.Packages = append([]WorkBuddyCreditPackage(nil), s.Quota.Packages...)
		}
		quota = &cp
	}
	var chk *WorkBuddyCheckinState
	if s.Checkin != nil {
		cp := *s.Checkin
		chk = &cp
	}
	return WorkBuddyAccountRecord{
		ID:              s.ID,
		Email:           s.Email,
		UID:             s.UID,
		Nickname:        s.Nickname,
		EnterpriseID:    s.EnterpriseID,
		EnterpriseName:  s.EnterpriseName,
		Domain:          s.Domain,
		PaymentType:     s.PaymentType,
		PlanType:        s.PlanType,
		HasRefreshToken: strings.TrimSpace(s.RefreshTokenSealed) != "",
		HasAccessToken:  strings.TrimSpace(s.AccessTokenSealed) != "",
		TokenType:       s.TokenType,
		ExpiresAt:       s.ExpiresAt,
		Quota:           quota,
		Checkin:         chk,
		QuotaError:      s.QuotaError,
		RequiresReauth:  s.RequiresReauth,
		ReauthReason:    s.ReauthReason,
		GroupID:         s.GroupID,
		Tags:            tags,
		Notes:           s.Notes,
		Priority:        s.Priority,
		CreatedAt:       s.CreatedAt,
		LastUsedAt:      s.LastUsedAt,
		LastSwitchedAt:  s.LastSwitchedAt,
		LastRefreshedAt: s.LastRefreshedAt,
	}
}

// storedRecycledAccount 保存移入回收站的完整加密账号快照。
type storedRecycledAccount struct {
	RecycleID     string                    `json:"recycleId"`
	Platform      string                    `json:"platform"`
	AccountID     string                    `json:"accountId"`
	Label         string                    `json:"label"`
	PlanLabel     string                    `json:"planLabel,omitempty"`
	DeletedAt     int64                     `json:"deletedAt"`
	Codex         *storedCodexAccount       `json:"codex,omitempty"`
	Antigravity   *storedAntigravityAccount `json:"antigravity,omitempty"`
	WorkBuddy     *storedWorkBuddyAccount   `json:"workBuddy,omitempty"`
	Trae          *storedTraeAccount        `json:"trae,omitempty"`
	Qoder         *storedQoderAccount       `json:"qoder,omitempty"`
	Kiro          *storedKiroAccount        `json:"kiro,omitempty"`
	Cursor        *storedCursorAccount      `json:"cursor,omitempty"`
}

func (r storedRecycledAccount) toView() RecycledAccountView {
	return RecycledAccountView{
		RecycleID: r.RecycleID,
		Platform:  r.Platform,
		AccountID: r.AccountID,
		Label:     r.Label,
		PlanLabel: r.PlanLabel,
		DeletedAt: r.DeletedAt,
	}
}

// persistedHubStateV4 是 SQLite 落盘单一真相源，包含全部静态加密凭据、分组、回收站、切号与签到日志。
type persistedHubStateV4 struct {
	Version             int                          `json:"version"`
	Settings            AIHubSettings                `json:"settings"`
	ActiveAccountIDs    map[string]string            `json:"activeAccountIds"`
	Groups              []AccountGroup               `json:"groups"`
	Tags                []AccountTag                 `json:"tags"`
	CodexAccounts         []storedCodexAccount         `json:"codexAccounts"`
	AntigravityAccounts   []storedAntigravityAccount   `json:"antigravityAccounts"`
	WorkBuddyAccounts     []storedWorkBuddyAccount     `json:"workBuddyAccounts"`
	TraeAccounts          []storedTraeAccount          `json:"traeAccounts,omitempty"`
	QoderAccounts         []storedQoderAccount         `json:"qoderAccounts,omitempty"`
	KiroAccounts          []storedKiroAccount          `json:"kiroAccounts,omitempty"`
	CursorAccounts        []storedCursorAccount        `json:"cursorAccounts,omitempty"`
	RecycledAccounts      []storedRecycledAccount      `json:"recycledAccounts,omitempty"`
	SwitchHistory         []SwitchHistoryEntry         `json:"switchHistory,omitempty"`
	CheckinLogs           []WorkBuddyCheckinLogRecord  `json:"checkinLogs,omitempty"`
	CheckinSchedules      map[string]wbCheckinSchedule `json:"checkinSchedules,omitempty"`
	TraeCheckinLogs       []PlatformCheckinLogRecord   `json:"traeCheckinLogs,omitempty"`
	TraeCheckinSchedules  map[string]wbCheckinSchedule `json:"traeCheckinSchedules,omitempty"`
	QoderCheckinLogs      []PlatformCheckinLogRecord   `json:"qoderCheckinLogs,omitempty"`
	QoderCheckinSchedules map[string]wbCheckinSchedule `json:"qoderCheckinSchedules,omitempty"`
	Instances                  []ManagedInstance             `json:"instances,omitempty"`
	ProxyProfiles              []storedProxyProfile          `json:"proxyProfiles,omitempty"`
	FingerprintProfiles        []DeviceFingerprintProfile    `json:"fingerprintProfiles,omitempty"`
	AccountProxyBindings       map[string]ProxyBindingConfig `json:"accountProxyBindings,omitempty"`
	AccountFingerprintBindings map[string]string             `json:"accountFingerprintBindings,omitempty"`
	PlatformDefaultProxies     map[string]ProxyBindingConfig `json:"platformDefaultProxies,omitempty"`
	WakeupTasks                []WakeupTask                  `json:"wakeupTasks,omitempty"`
	WakeupHistory          []WakeupHistoryEntry `json:"wakeupHistory,omitempty"`
	SwitchRestartMigrated            bool                 `json:"switchRestartMigrated,omitempty"`
	SafetyDefaultsMigrated           bool                 `json:"safetyDefaultsMigrated,omitempty"`
	AntigravityGuardDefaultsMigrated bool                 `json:"antigravityGuardDefaultsMigrated,omitempty"`
	SafeRefreshCadenceMigrated       bool                 `json:"safeRefreshCadenceMigrated,omitempty"`
	LiveQuotaDefaultMigrated         bool                 `json:"liveQuotaDefaultMigrated,omitempty"`
	QuotaRefreshStrategyMigrated     bool                 `json:"quotaRefreshStrategyMigrated,omitempty"`
}

type wbCheckinSchedule struct {
	Date            string `json:"date"`
	ScheduledMinute int    `json:"scheduledMinute"`
	LastCheckedDate string `json:"lastCheckedDate,omitempty"`
}

func defaultStateV4() persistedHubStateV4 {
	return persistedHubStateV4{
		Version: 4,
		Settings: AIHubSettings{
			ActiveRefreshMinutes:     0,
			AutoRefreshMinutes:       30,
			RestartOnSwitch:          true,
			PrivacyMode:              false,
			CustomClientPaths:        map[string]string{},
			AntigravitySyncIDE:       true,
			AntigravitySyncCLI:       true,
			AntigravityStrictCLIMode:   false,
			AntigravitySmartRefresh:    defaultAntigravitySmartRefreshSettings(),
			LiveQuotaProjectionEnabled: true,
			QuotaRefreshStrategy:       defaultQuotaRefreshStrategySettings(),
			WorkBuddyAutoCheckin: WorkBuddyAutoCheckinSettings{
				Enabled:   false,
				StartTime: "08:30",
				EndTime:   "10:30",
			},
			TraeAutoCheckin: TraeAutoCheckinSettings{
				Enabled:   false,
				StartTime: "08:30",
				EndTime:   "10:30",
			},
			QoderAutoCheckin: QoderAutoCheckinSettings{
				Enabled:   false,
				StartTime: "08:30",
				EndTime:   "10:30",
			},
			AutoBackup: AutoBackupSettings{
				Enabled:       false,
				IntervalHours: 24,
				RetentionDays: 15,
				MaxCount:      20,
				Format:        "vault",
			},
			AutoGuard: defaultAutoGuardSettings(),
		},
		ActiveAccountIDs:       map[string]string{},
		Groups:                 make([]AccountGroup, 0),
		Tags:                   make([]AccountTag, 0),
		CodexAccounts:          make([]storedCodexAccount, 0),
		AntigravityAccounts:    make([]storedAntigravityAccount, 0),
		WorkBuddyAccounts:      make([]storedWorkBuddyAccount, 0),
		TraeAccounts:           make([]storedTraeAccount, 0),
		QoderAccounts:          make([]storedQoderAccount, 0),
		KiroAccounts:           make([]storedKiroAccount, 0),
		CursorAccounts:         make([]storedCursorAccount, 0),
		RecycledAccounts:       make([]storedRecycledAccount, 0),
		SwitchHistory:          make([]SwitchHistoryEntry, 0),
		CheckinLogs:            make([]WorkBuddyCheckinLogRecord, 0),
		CheckinSchedules:       map[string]wbCheckinSchedule{},
		TraeCheckinLogs:        make([]PlatformCheckinLogRecord, 0),
		TraeCheckinSchedules:   map[string]wbCheckinSchedule{},
		QoderCheckinLogs:       make([]PlatformCheckinLogRecord, 0),
		QoderCheckinSchedules:  map[string]wbCheckinSchedule{},
		Instances:              make([]ManagedInstance, 0),
		WakeupTasks:            make([]WakeupTask, 0),
		WakeupHistory:          make([]WakeupHistoryEntry, 0),
		SwitchRestartMigrated:            true,
		SafetyDefaultsMigrated:           true,
		AntigravityGuardDefaultsMigrated: true,
		SafeRefreshCadenceMigrated:       true,
		LiveQuotaDefaultMigrated:         true,
		QuotaRefreshStrategyMigrated:     true,
	}
}

func normalizeLoadedStateV4(s *persistedHubStateV4) {
	if s.Version < 4 {
		s.Version = 4
	}
	if s.ActiveAccountIDs == nil {
		s.ActiveAccountIDs = map[string]string{}
	}
	if s.Settings.CustomClientPaths == nil {
		s.Settings.CustomClientPaths = map[string]string{}
	}
	if s.Settings.WorkBuddyAutoCheckin.StartTime == "" {
		s.Settings.WorkBuddyAutoCheckin.StartTime = "08:30"
	}
	if s.Settings.WorkBuddyAutoCheckin.EndTime == "" {
		s.Settings.WorkBuddyAutoCheckin.EndTime = "10:30"
	}
	if s.Settings.AutoBackup.IntervalHours <= 0 {
		s.Settings.AutoBackup.IntervalHours = 24
	}
	if s.Settings.AutoBackup.RetentionDays <= 0 {
		s.Settings.AutoBackup.RetentionDays = 15
	}
	if s.Settings.AutoBackup.MaxCount <= 0 {
		s.Settings.AutoBackup.MaxCount = 20
	}
	if s.Settings.AutoBackup.Format != "vault" && s.Settings.AutoBackup.Format != "encrypted" {
		s.Settings.AutoBackup.Format = "vault"
	}
	if s.Groups == nil {
		s.Groups = make([]AccountGroup, 0)
	}
	if s.Tags == nil {
		s.Tags = make([]AccountTag, 0)
	}
	if s.CodexAccounts == nil {
		s.CodexAccounts = make([]storedCodexAccount, 0)
	}
	if s.AntigravityAccounts == nil {
		s.AntigravityAccounts = make([]storedAntigravityAccount, 0)
	}
	if s.WorkBuddyAccounts == nil {
		s.WorkBuddyAccounts = make([]storedWorkBuddyAccount, 0)
	}
	if s.RecycledAccounts == nil {
		s.RecycledAccounts = make([]storedRecycledAccount, 0)
	}
	if s.SwitchHistory == nil {
		s.SwitchHistory = make([]SwitchHistoryEntry, 0)
	}
	if s.CheckinLogs == nil {
		s.CheckinLogs = make([]WorkBuddyCheckinLogRecord, 0)
	}
	if s.CheckinSchedules == nil {
		s.CheckinSchedules = map[string]wbCheckinSchedule{}
	}
	if s.Instances == nil {
		s.Instances = make([]ManagedInstance, 0)
	}
	if s.WakeupTasks == nil {
		s.WakeupTasks = make([]WakeupTask, 0)
	}
	if s.WakeupHistory == nil {
		s.WakeupHistory = make([]WakeupHistoryEntry, 0)
	}
	normalizeNewPlatformsStateV4(s)
	normalizeProxyAndFingerprintStateV4(s)
	if s.Settings.AutoGuard.Codex.ScopeMode == "" {
		s.Settings.AutoGuard = defaultAutoGuardSettings()
	}
	normalizeAntigravitySmartRefreshSettings(&s.Settings.AntigravitySmartRefresh)
	if !s.SwitchRestartMigrated {
		s.Settings.RestartOnSwitch = true
		s.Settings.AutoGuard.Codex.RestartOnAutoSwitch = true
		s.Settings.AutoGuard.Antigravity.RestartOnAutoSwitch = true
		s.SwitchRestartMigrated = true
	}
	if !s.SafetyDefaultsMigrated {
		if s.Settings.ActiveRefreshMinutes > 0 && s.Settings.ActiveRefreshMinutes < 5 {
			s.Settings.ActiveRefreshMinutes = 5
		}
		if s.Settings.AutoRefreshMinutes > 0 && s.Settings.AutoRefreshMinutes < 30 {
			s.Settings.AutoRefreshMinutes = 30
		}
		s.SafetyDefaultsMigrated = true
	}
	if !s.AntigravityGuardDefaultsMigrated {
		s.Settings.AutoGuard.Antigravity.AutoSwitchEnabled = false
		s.Settings.AutoGuard.Antigravity.ClaudeEnabled = false
		s.Settings.AutoGuard.Antigravity.GeminiEnabled = false
		s.AntigravityGuardDefaultsMigrated = true
	}
	if !s.SafeRefreshCadenceMigrated {
		if s.Settings.ActiveRefreshMinutes > 0 && s.Settings.ActiveRefreshMinutes < 15 {
			s.Settings.ActiveRefreshMinutes = 0
		}
		if s.Settings.AutoRefreshMinutes > 0 && s.Settings.AutoRefreshMinutes < 30 {
			s.Settings.AutoRefreshMinutes = 30
		}
		s.SafeRefreshCadenceMigrated = true
	}
	if !s.LiveQuotaDefaultMigrated {
		s.Settings.LiveQuotaProjectionEnabled = true
		s.LiveQuotaDefaultMigrated = true
	}
	normalizeQuotaRefreshStrategyState(s)
}

// migrateV3ToV4 将旧版 hub_state_v3 无损迁入 v4 结构。
func migrateV3ToV4(raw string) (persistedHubStateV4, bool) {
	var v3 struct {
		Settings            AIHubSettings              `json:"settings"`
		ActiveAccountIDs    map[string]string          `json:"activeAccountIds"`
		CodexAccounts       []storedCodexAccount       `json:"codexAccounts"`
		AntigravityAccounts []storedAntigravityAccount `json:"antigravityAccounts"`
		WorkBuddyAccounts   []storedWorkBuddyAccount   `json:"workBuddyAccounts"`
	}
	if json.Unmarshal([]byte(raw), &v3) != nil {
		return persistedHubStateV4{}, false
	}
	st := defaultStateV4()
	st.Settings.AutoRefreshMinutes = v3.Settings.AutoRefreshMinutes
	st.Settings.RestartOnSwitch = true
	st.Settings.PrivacyMode = v3.Settings.PrivacyMode
	if v3.Settings.CustomClientPaths != nil {
		st.Settings.CustomClientPaths = v3.Settings.CustomClientPaths
	}
	if v3.ActiveAccountIDs != nil {
		st.ActiveAccountIDs = v3.ActiveAccountIDs
	}
	st.CodexAccounts = v3.CodexAccounts
	st.AntigravityAccounts = v3.AntigravityAccounts
	st.WorkBuddyAccounts = v3.WorkBuddyAccounts
	normalizeLoadedStateV4(&st)
	return st, true
}

func migrateV2ToV4(raw string) (persistedHubStateV4, int) {
	var legacy struct {
		Accounts []struct {
			ID           string `json:"id"`
			Name         string `json:"name"`
			Target       string `json:"target"`
			BaseURL      string `json:"baseUrl"`
			Model        string `json:"model"`
			APIKeySealed string `json:"apiKeySealed"`
			APIKeyMasked string `json:"apiKeyMasked"`
			Notes        string `json:"notes"`
			UpdatedAt    int64  `json:"updatedAt"`
		} `json:"accounts"`
	}
	if json.Unmarshal([]byte(raw), &legacy) != nil {
		return defaultStateV4(), 0
	}
	st := defaultStateV4()
	now := time.Now().UnixMilli()
	migrated := 0
	for _, acc := range legacy.Accounts {
		if !strings.EqualFold(acc.Target, PlatformCodex) || strings.TrimSpace(acc.APIKeySealed) == "" {
			continue
		}
		name := strings.TrimSpace(acc.Name)
		if name == "" {
			name = "Codex API Key"
		}
		st.CodexAccounts = append(st.CodexAccounts, storedCodexAccount{
			ID:           "codex_" + randomHex(6),
			Email:        name,
			DisplayName:  name,
			AuthMode:     "apikey",
			PlanType:     "API_KEY",
			APIBaseURL:   strings.TrimSpace(acc.BaseURL),
			APIModel:     strings.TrimSpace(acc.Model),
			APIKeyMasked: acc.APIKeyMasked,
			APIKeySealed: acc.APIKeySealed,
			Notes:        acc.Notes,
			Priority:     migrated,
			CreatedAt:    now,
			LastUsedAt:   acc.UpdatedAt,
		})
		migrated++
	}
	return st, migrated
}
