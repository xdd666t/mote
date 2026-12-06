package aihub

// SwitchAccountOptions 描述一次带目标端与重启策略的切号入参。
type SwitchAccountOptions struct {
	Platform      string `json:"platform"`
	AccountID     string `json:"id"`
	RestartClient *bool  `json:"restartClient,omitempty"`
	Target        string `json:"target,omitempty"`     // "" | "desktop" | "ide" | "cli" | "specified"
	WorkDir       string `json:"workDir,omitempty"`    // CLI 启动工作目录
	InstanceID    string `json:"instanceId,omitempty"` // 指定受管多开实例 ID
	Trigger       string `json:"trigger,omitempty"`    // "manual" | "auto" | "tray" | "floating"
	AutoReason    string `json:"autoReason,omitempty"`
}

// CodexAutoSwitchConfig 配置 Codex 的低额预警与自动切号策略。
type CodexAutoSwitchConfig struct {
	AlertEnabled        bool     `json:"alertEnabled"`
	AutoSwitchEnabled   bool     `json:"autoSwitchEnabled"`
	PrimaryThreshold    int      `json:"primaryThreshold"`    // 5h 主窗口阈值（%）
	SecondaryThreshold  int      `json:"secondaryThreshold"`  // 7d 周窗口阈值（%）
	ScopeMode           string   `json:"scopeMode"`           // "all" | "group" | "selected"
	CandidateGroupID    string   `json:"candidateGroupId,omitempty"`
	CandidateAccountIDs []string `json:"candidateAccountIds,omitempty"`
	RestartOnAutoSwitch bool     `json:"restartOnAutoSwitch"`
}

// AntigravityAutoSwitchConfig 配置 Antigravity 按模型族与时间窗口的低额预警与自动切号策略。
type AntigravityAutoSwitchConfig struct {
	AlertEnabled        bool     `json:"alertEnabled"`
	AutoSwitchEnabled   bool     `json:"autoSwitchEnabled"`
	ClaudeEnabled       bool     `json:"claudeEnabled"`
	ClaudeThreshold     int      `json:"claudeThreshold"`
	GeminiEnabled       bool     `json:"geminiEnabled"`
	GeminiThreshold     int      `json:"geminiThreshold"`
	FiveHourThreshold   int      `json:"fiveHourThreshold"`
	WeeklyThreshold     int      `json:"weeklyThreshold"`
	ScopeMode           string   `json:"scopeMode"` // "all" | "group" | "selected"
	CandidateGroupID    string   `json:"candidateGroupId,omitempty"`
	CandidateAccountIDs []string `json:"candidateAccountIds,omitempty"`
	RestartOnAutoSwitch bool     `json:"restartOnAutoSwitch"`
}

// WorkBuddyAlertConfig 配置国内版 WorkBuddy 低积分与 24h 临期预警。
type WorkBuddyAlertConfig struct {
	AlertEnabled         bool    `json:"alertEnabled"`
	MinCreditsThreshold  float64 `json:"minCreditsThreshold"`
	Expiring24hAlert     bool    `json:"expiring24hAlert"`
}

// PercentAutoSwitchConfig 配置按剩余百分比阈值的低额预警与自动切号策略（Trae / Qoder / Kiro / Cursor 共用）。
type PercentAutoSwitchConfig struct {
	AlertEnabled        bool     `json:"alertEnabled"`
	AutoSwitchEnabled   bool     `json:"autoSwitchEnabled"`
	Threshold           int      `json:"threshold"` // 剩余百分比阈值（%）
	ScopeMode           string   `json:"scopeMode"` // "all" | "group" | "selected"
	CandidateGroupID    string   `json:"candidateGroupId,omitempty"`
	CandidateAccountIDs []string `json:"candidateAccountIds,omitempty"`
	RestartOnAutoSwitch bool     `json:"restartOnAutoSwitch"`
}

func defaultPercentAutoSwitchConfig() PercentAutoSwitchConfig {
	return PercentAutoSwitchConfig{
		AlertEnabled:        false,
		AutoSwitchEnabled:   false,
		Threshold:           15,
		ScopeMode:           "all",
		RestartOnAutoSwitch: true,
	}
}

// AutoGuardSettings 聚合全平台的低额预警与自动切号守护配置。
type AutoGuardSettings struct {
	Codex       CodexAutoSwitchConfig       `json:"codex"`
	Antigravity AntigravityAutoSwitchConfig `json:"antigravity"`
	WorkBuddy   WorkBuddyAlertConfig        `json:"workbuddy"`
	Trae        PercentAutoSwitchConfig     `json:"trae"`
	Qoder       PercentAutoSwitchConfig     `json:"qoder"`
	Kiro        PercentAutoSwitchConfig     `json:"kiro"`
	Cursor      PercentAutoSwitchConfig     `json:"cursor"`
}

// ManagedInstance 表示一个受管多开实例（独立目录、粘性设备指纹、独立代理与生命周期）。
type ManagedInstance struct {
	ID                  string                    `json:"id"`
	Platform            string                    `json:"platform"`
	Name                string                    `json:"name"`
	IsDefault           bool                      `json:"isDefault,omitempty"`
	ProfileDir          string                    `json:"profileDir"`
	BindAccountID       string                    `json:"bindAccountId,omitempty"`
	LaunchMode          string                    `json:"launchMode"`              // "app" | "cli"
	TargetVariant       string                    `json:"targetVariant,omitempty"` // Antigravity: desktop|ide; Trae: trae_cn|trae|trae_solo_cn|trae_solo; Qoder: qoder_cn|qoder
	ExtensionsMode      string                    `json:"extensionsMode,omitempty"` // "shared" | "isolated"
	SyncEditorPrefs     bool                      `json:"syncEditorPrefs,omitempty"`
	WorkDir             string                    `json:"workDir,omitempty"`
	ExtraArgs           string                    `json:"extraArgs,omitempty"`
	FingerprintMode     string                    `json:"fingerprintMode,omitempty"` // "auto_isolated" | "bound_profile" | "system_default"
	FingerprintID       string                    `json:"fingerprintId,omitempty"`
	InlineFingerprint   *DeviceFingerprintProfile `json:"inlineFingerprint,omitempty"`
	DisableTelemetry    bool                      `json:"disableTelemetry,omitempty"`
	Proxy               ProxyBindingConfig        `json:"proxy,omitempty"`
	LastPID             uint32                    `json:"lastPid,omitempty"`
	Running             bool                      `json:"running"`
	CreatedAt           int64                     `json:"createdAt"`
	LastLaunchedAt      int64                     `json:"lastLaunchedAt,omitempty"`
	LastExitIP          string                    `json:"lastExitIp,omitempty"`
	LastExitCountry     string                    `json:"lastExitCountry,omitempty"`
	EffectiveProxyLabel string                    `json:"effectiveProxyLabel,omitempty"`
	ActiveBridgeAddr    string                    `json:"activeBridgeAddr,omitempty"`
	LocalStateReady     bool                      `json:"localStateReady,omitempty"`
	FingerprintLabel    string                    `json:"fingerprintLabel,omitempty"`
	FingerprintShort    string                    `json:"fingerprintShort,omitempty"`
	IsolationWarnings   []string                  `json:"isolationWarnings,omitempty"`
}

// ManagedInstanceInput 是新建或编辑多开实例的入参。
type ManagedInstanceInput struct {
	ID               string              `json:"id,omitempty"`
	Platform         string              `json:"platform"`
	Name             string              `json:"name"`
	BindAccountID    string              `json:"bindAccountId,omitempty"`
	LaunchMode       string              `json:"launchMode,omitempty"` // "app" | "cli"
	TargetVariant    string              `json:"targetVariant,omitempty"`
	ExtensionsMode   string              `json:"extensionsMode,omitempty"`
	SyncEditorPrefs  *bool               `json:"syncEditorPrefs,omitempty"`
	WorkDir          string              `json:"workDir,omitempty"`
	ExtraArgs        string              `json:"extraArgs,omitempty"`
	FingerprintMode  string              `json:"fingerprintMode,omitempty"`
	FingerprintID    string              `json:"fingerprintId,omitempty"`
	DisableTelemetry *bool               `json:"disableTelemetry,omitempty"`
	Proxy            *ProxyBindingConfig `json:"proxy,omitempty"`
}

// WakeupTask 表示一条定时/重置后自动唤醒配额窗口的任务配置。
type WakeupTask struct {
	ID          string   `json:"id"`
	Platform    string   `json:"platform"` // "antigravity" | "codex"
	Name        string   `json:"name"`
	Enabled     bool     `json:"enabled"`
	Mode        string   `json:"mode"` // "schedule" | "on_reset"
	Times       []string `json:"times,omitempty"` // ["07:30", "13:00"]
	AccountIDs  []string `json:"accountIds,omitempty"`
	Model       string   `json:"model,omitempty"`
	LastRunAt   int64    `json:"lastRunAt,omitempty"`
	LastStatus  string   `json:"lastStatus,omitempty"` // "ok" | "partial" | "failed"
	LastSummary string   `json:"lastSummary,omitempty"`
	CreatedAt   int64    `json:"createdAt"`
}

// WakeupTaskInput 是新建或编辑唤醒任务的入参。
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

// WakeupHistoryEntry 记录单次唤醒任务的执行结果。
type WakeupHistoryEntry struct {
	ID         string `json:"id"`
	TaskID     string `json:"taskId"`
	TaskName   string `json:"taskName"`
	Platform   string `json:"platform"`
	Trigger    string `json:"trigger"` // "schedule" | "on_reset" | "manual"
	Total      int    `json:"total"`
	Succeeded  int    `json:"succeeded"`
	Failed     int    `json:"failed"`
	Summary    string `json:"summary"`
	DurationMs int64  `json:"durationMs"`
	ExecutedAt int64  `json:"executedAt"`
}

// DesktopNotification 描述需要交由宿主弹出的系统原生通知。
type DesktopNotification struct {
	Title    string `json:"title"`
	Body     string `json:"body"`
	Platform string `json:"platform,omitempty"`
}

func defaultAutoGuardSettings() AutoGuardSettings {
	return AutoGuardSettings{
		Codex: CodexAutoSwitchConfig{
			AlertEnabled:        false,
			AutoSwitchEnabled:   false,
			PrimaryThreshold:    15,
			SecondaryThreshold:  10,
			ScopeMode:           "all",
			RestartOnAutoSwitch: true,
		},
		Antigravity: AntigravityAutoSwitchConfig{
			AlertEnabled:        false,
			AutoSwitchEnabled:   false,
			ClaudeEnabled:       false,
			ClaudeThreshold:     15,
			GeminiEnabled:       false,
			GeminiThreshold:     15,
			FiveHourThreshold:   15,
			WeeklyThreshold:     10,
			ScopeMode:           "all",
			RestartOnAutoSwitch: true,
		},
		WorkBuddy: WorkBuddyAlertConfig{
			AlertEnabled:        false,
			MinCreditsThreshold: 20,
			Expiring24hAlert:    false,
		},
		Trae:   defaultPercentAutoSwitchConfig(),
		Qoder:  defaultPercentAutoSwitchConfig(),
		Kiro:   defaultPercentAutoSwitchConfig(),
		Cursor: defaultPercentAutoSwitchConfig(),
	}
}
