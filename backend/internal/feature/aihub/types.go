package aihub

// AccountProfile 表示一个可一键切换的 AI 账号 / 配置档案（直写真实 CLI 配置，不做本地反代）。
type AccountProfile struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Target          string            `json:"target"`          // "claude" | "codex" | "gemini" | "antigravity" | "opencode" | "api"
	Provider        string            `json:"provider"`        // "anthropic" | "openai" | "google" | "deepseek" | "openrouter" | "custom"
	PlanLabel       string            `json:"planLabel"`       // 例如 "Max 5x" / "Pro" / "Pay-as-you-go"
	BaseURL         string            `json:"baseUrl"`
	Model           string            `json:"model"`
	APIKeySealed    string            `json:"-"`               // 本机 AES-256-GCM 密文，绝不直返前端
	APIKeyMasked    string            `json:"apiKeyMasked"`
	ExtraEnv        map[string]string `json:"extraEnv,omitempty"`
	RawSnapshotPath string            `json:"rawSnapshotPath,omitempty"` // 捕获自本机磁盘的完整原配置文件备份路径
	Priority        int               `json:"priority"`
	// 额度与余额遥测
	QuotaMode       string            `json:"quotaMode"`       // "window" (5h+周窗口) | "balance" (实时货币余额) | "both"
	Quota5hPct      float64           `json:"quota5hPct"`      // 0..100 剩余百分比
	QuotaWeeklyPct  float64           `json:"quotaWeeklyPct"`  // 0..100 剩余百分比
	Reset5hAt       int64             `json:"reset5hAt"`       // Unix ms
	ResetWeeklyAt   int64             `json:"resetWeeklyAt"`   // Unix ms
	BalanceAmount   float64           `json:"balanceAmount"`   // 剩余余额数值（如 14.82）
	BalanceCurrency string            `json:"balanceCurrency"` // "USD" | "CNY"
	BalanceTotal    float64           `json:"balanceTotal"`    // 总额度（用于算进度条，可选）
	LastProbedAt    int64             `json:"lastProbedAt"`
	ProbeStatus     string            `json:"probeStatus"`     // "idle" | "ok" | "error"
	ProbeMessage    string            `json:"probeMessage,omitempty"`
	Notes           string            `json:"notes,omitempty"`
	UpdatedAt       int64             `json:"updatedAt"`
}

// AccountUpsertInput 是创建/编辑账号档案的入参。
type AccountUpsertInput struct {
	ID              string            `json:"id,omitempty"`
	Name            string            `json:"name"`
	Target          string            `json:"target"`
	Provider        string            `json:"provider"`
	PlanLabel       string            `json:"planLabel"`
	BaseURL         string            `json:"baseUrl"`
	Model           string            `json:"model"`
	APIKey          string            `json:"apiKey,omitempty"`
	ExtraEnv        map[string]string `json:"extraEnv,omitempty"`
	QuotaMode       string            `json:"quotaMode"`
	Quota5hPct      float64           `json:"quota5hPct"`
	QuotaWeeklyPct  float64           `json:"quotaWeeklyPct"`
	Reset5hAt       int64             `json:"reset5hAt"`
	ResetWeeklyAt   int64             `json:"resetWeeklyAt"`
	BalanceAmount   float64           `json:"balanceAmount"`
	BalanceCurrency string            `json:"balanceCurrency"`
	BalanceTotal    float64           `json:"balanceTotal"`
	Notes           string            `json:"notes,omitempty"`
}

// CLITargetStatus 展示各 AI 工具在本机磁盘上的实时探测状态。
type CLITargetStatus struct {
	Target          string `json:"target"`
	DisplayName     string `json:"displayName"`
	ConfigPath      string `json:"configPath"`
	ConfigExists    bool   `json:"configExists"`
	ActiveAccountID string `json:"activeAccountId"`
	ActiveName      string `json:"activeName"`
	CurrentBaseURL  string `json:"currentBaseUrl"`
	CurrentModel    string `json:"currentModel"`
	MCPCount        int    `json:"mcpCount"`
}

// MCPServerSpec 表示跨 AI CLI 统一维护的 MCP 服务定义。
type MCPServerSpec struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env,omitempty"`
	Targets []string          `json:"targets"`
	Enabled bool              `json:"enabled"`
}

// ConfigSnapshotRecord 表示每次切换配置前自动留存的安全备份快照。
type ConfigSnapshotRecord struct {
	ID         string `json:"id"`
	Target     string `json:"target"`
	FilePath   string `json:"filePath"`
	BackupPath string `json:"backupPath"`
	Reason     string `json:"reason"`
	ByteSize   int64  `json:"byteSize"`
	CreatedAt  int64  `json:"createdAt"`
}

// QuotaSummary 顶栏高可读全景额度汇总指标。
type QuotaSummary struct {
	TotalAccounts     int     `json:"totalAccounts"`
	HealthyAccounts   int     `json:"healthyAccounts"`
	LowQuotaAccounts  int     `json:"lowQuotaAccounts"`
	AvgWindow5hPct    float64 `json:"avgWindow5hPct"`
	TotalBalanceUSD   float64 `json:"totalBalanceUsd"`
	TotalBalanceCNY   float64 `json:"totalBalanceCny"`
	DetectedCLICount  int     `json:"detectedCliCount"`
}

// HubSnapshot 返回给前端的 AI 额度看板与配置切换中心完整快照。
type HubSnapshot struct {
	Summary    QuotaSummary           `json:"summary"`
	Accounts   []AccountProfile       `json:"accounts"`
	CLITargets []CLITargetStatus      `json:"cliTargets"`
	MCPServers []MCPServerSpec        `json:"mcpServers"`
	Snapshots  []ConfigSnapshotRecord `json:"snapshots"`
}
