package model

import (
	"encoding/json"
	"strings"
	"time"
)

// PersistedHubStateV4 是 SQLite 落盘单一真相源，包含全部静态加密凭据、分组、回收站、切号与签到日志。
type PersistedHubStateV4 struct {
	Version             int                          `json:"version"`
	Settings            AIHubSettings                `json:"settings"`
	ActiveAccountIDs    map[string]string            `json:"activeAccountIds"`
	Groups              []AccountGroup               `json:"groups"`
	Tags                []AccountTag                 `json:"tags"`
	CodexAccounts         []StoredCodexAccount         `json:"codexAccounts"`
	AntigravityAccounts   []StoredAntigravityAccount   `json:"antigravityAccounts"`
	WorkBuddyAccounts     []StoredWorkBuddyAccount     `json:"workBuddyAccounts"`
	TraeAccounts          []StoredTraeAccount          `json:"traeAccounts,omitempty"`
	QoderAccounts         []StoredQoderAccount         `json:"qoderAccounts,omitempty"`
	KiroAccounts          []StoredKiroAccount          `json:"kiroAccounts,omitempty"`
	CursorAccounts        []StoredCursorAccount        `json:"cursorAccounts,omitempty"`
	RecycledAccounts      []StoredRecycledAccount      `json:"recycledAccounts,omitempty"`
	SwitchHistory         []SwitchHistoryEntry         `json:"switchHistory,omitempty"`
	CheckinLogs           []WorkBuddyCheckinLogRecord  `json:"checkinLogs,omitempty"`
	CheckinSchedules      map[string]WBCheckinSchedule `json:"checkinSchedules,omitempty"`
	TraeCheckinLogs       []PlatformCheckinLogRecord   `json:"traeCheckinLogs,omitempty"`
	TraeCheckinSchedules  map[string]WBCheckinSchedule `json:"traeCheckinSchedules,omitempty"`
	QoderCheckinLogs      []PlatformCheckinLogRecord   `json:"qoderCheckinLogs,omitempty"`
	QoderCheckinSchedules map[string]WBCheckinSchedule `json:"qoderCheckinSchedules,omitempty"`
	Instances                  []ManagedInstance             `json:"instances,omitempty"`
	ProxyProfiles              []StoredProxyProfile          `json:"proxyProfiles,omitempty"`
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

type WBCheckinSchedule struct {
	Date            string `json:"date"`
	ScheduledMinute int    `json:"scheduledMinute"`
	LastCheckedDate string `json:"lastCheckedDate,omitempty"`
}

func DefaultStateV4() PersistedHubStateV4 {
	return PersistedHubStateV4{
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
			AntigravitySmartRefresh:    DefaultAntigravitySmartRefreshSettings(),
			LiveQuotaProjectionEnabled: true,
			QuotaRefreshStrategy:       DefaultQuotaRefreshStrategySettings(),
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
			AutoGuard: DefaultAutoGuardSettings(),
		},
		ActiveAccountIDs:       map[string]string{},
		Groups:                 make([]AccountGroup, 0),
		Tags:                   make([]AccountTag, 0),
		CodexAccounts:          make([]StoredCodexAccount, 0),
		AntigravityAccounts:    make([]StoredAntigravityAccount, 0),
		WorkBuddyAccounts:      make([]StoredWorkBuddyAccount, 0),
		TraeAccounts:           make([]StoredTraeAccount, 0),
		QoderAccounts:          make([]StoredQoderAccount, 0),
		KiroAccounts:           make([]StoredKiroAccount, 0),
		CursorAccounts:         make([]StoredCursorAccount, 0),
		RecycledAccounts:       make([]StoredRecycledAccount, 0),
		SwitchHistory:          make([]SwitchHistoryEntry, 0),
		CheckinLogs:            make([]WorkBuddyCheckinLogRecord, 0),
		CheckinSchedules:       map[string]WBCheckinSchedule{},
		TraeCheckinLogs:        make([]PlatformCheckinLogRecord, 0),
		TraeCheckinSchedules:   map[string]WBCheckinSchedule{},
		QoderCheckinLogs:       make([]PlatformCheckinLogRecord, 0),
		QoderCheckinSchedules:  map[string]WBCheckinSchedule{},
		Instances:              make([]ManagedInstance, 0),
		WakeupTasks:            make([]WakeupTask, 0),
		WakeupHistory:          make([]WakeupHistoryEntry, 0),
		SwitchRestartMigrated:            true,
		SafetyDefaultsMigrated:           true,
		AntigravityGuardDefaultsMigrated: true,
		SafeRefreshCadenceMigrated:       true,
		LiveQuotaDefaultMigrated:         true,
		QuotaRefreshStrategyMigrated:     true,
		ProxyProfiles:                    make([]StoredProxyProfile, 0),
		FingerprintProfiles:              make([]DeviceFingerprintProfile, 0),
		AccountProxyBindings:             make(map[string]ProxyBindingConfig),
		AccountFingerprintBindings:       make(map[string]string),
		PlatformDefaultProxies:           make(map[string]ProxyBindingConfig),
	}
}

func NormalizeLoadedStateV4(s *PersistedHubStateV4) {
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
		s.CodexAccounts = make([]StoredCodexAccount, 0)
	}
	if s.AntigravityAccounts == nil {
		s.AntigravityAccounts = make([]StoredAntigravityAccount, 0)
	}
	if s.WorkBuddyAccounts == nil {
		s.WorkBuddyAccounts = make([]StoredWorkBuddyAccount, 0)
	}
	if s.RecycledAccounts == nil {
		s.RecycledAccounts = make([]StoredRecycledAccount, 0)
	}
	if s.SwitchHistory == nil {
		s.SwitchHistory = make([]SwitchHistoryEntry, 0)
	}
	if s.CheckinLogs == nil {
		s.CheckinLogs = make([]WorkBuddyCheckinLogRecord, 0)
	}
	if s.CheckinSchedules == nil {
		s.CheckinSchedules = map[string]WBCheckinSchedule{}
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
	NormalizeNewPlatformsStateV4(s)
	NormalizeProxyAndFingerprintStateV4(s)
	if s.Settings.AutoGuard.Codex.ScopeMode == "" {
		s.Settings.AutoGuard = DefaultAutoGuardSettings()
	}
	NormalizeAntigravitySmartRefreshSettings(&s.Settings.AntigravitySmartRefresh)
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
	NormalizeQuotaRefreshStrategyState(s)
}

// MigrateV3ToV4 将旧版 hub_state_v3 无损迁入 v4 结构。
func MigrateV3ToV4(raw string) (PersistedHubStateV4, bool) {
	var v3 struct {
		Settings            AIHubSettings              `json:"settings"`
		ActiveAccountIDs    map[string]string          `json:"activeAccountIds"`
		CodexAccounts       []StoredCodexAccount       `json:"codexAccounts"`
		AntigravityAccounts []StoredAntigravityAccount `json:"antigravityAccounts"`
		WorkBuddyAccounts   []StoredWorkBuddyAccount   `json:"workBuddyAccounts"`
	}
	if json.Unmarshal([]byte(raw), &v3) != nil {
		return PersistedHubStateV4{}, false
	}
	st := DefaultStateV4()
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
	NormalizeLoadedStateV4(&st)
	return st, true
}

func MigrateV2ToV4(raw string) (PersistedHubStateV4, int) {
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
		return DefaultStateV4(), 0
	}
	st := DefaultStateV4()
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
		st.CodexAccounts = append(st.CodexAccounts, StoredCodexAccount{
			ID:           "codex_" + RandomHex(6),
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
