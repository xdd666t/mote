package aihub

// ProxyConfig 定义本地统一 AI 网关与多账号故障转移策略。
type ProxyConfig struct {
	EngineMode      string `json:"engineMode"`      // "builtin_gateway" | "cliproxyapi"
	Host            string `json:"host"`            // 默认 "127.0.0.1"
	Port            int    `json:"port"`            // 默认 8317
	LocalAPIKey     string `json:"localApiKey"`     // 本地客户端鉴权密钥（自动生成 mote-sk-...）
	RoutingStrategy string `json:"routingStrategy"` // "priority" | "round_robin" | "quota_drain"
	FailoverOn429   bool   `json:"failoverOn429"`
	CooldownSeconds int    `json:"cooldownSeconds"` // 触发 429 后单账号冷却秒数
	AutoStart       bool   `json:"autoStart"`
}

// AccountEntry 表示账号池中的单个上游渠道/订阅账号或 API Key。
type AccountEntry struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Provider        string   `json:"provider"` // "claude" | "codex" | "gemini" | "antigravity" | "openai" | "deepseek" | "openrouter" | "custom"
	AuthMode        string   `json:"authMode"` // "api_key" | "oauth_cli"
	BaseURL         string   `json:"baseUrl"`
	APIKeySealed    string   `json:"-"`              // 仅落盘密文，严禁直返前端
	APIKeyMasked    string   `json:"apiKeyMasked"`   // 前端脱敏展示，如 "sk-ant-***9a2f"
	Models          []string `json:"models"`
	Enabled         bool     `json:"enabled"`
	Priority        int      `json:"priority"`
	QuotaWindow5h   float64  `json:"quotaWindow5h"`  // 0..100 剩余百分比
	QuotaWeekly     float64  `json:"quotaWeekly"`    // 0..100 剩余百分比
	Reset5hAt       int64    `json:"reset5hAt"`      // Unix ms
	ResetWeeklyAt   int64    `json:"resetWeeklyAt"`  // Unix ms
	Status          string   `json:"status"`         // "ready" | "cooldown" | "exhausted" | "disabled" | "error"
	CooldownUntil   int64    `json:"cooldownUntil"`  // Unix ms
	RequestCount    int64    `json:"requestCount"`
	FailoverCount   int64    `json:"failoverCount"`
	LastError       string   `json:"lastError"`
	UpdatedAt       int64    `json:"updatedAt"`
}

// AccountUpsertInput 是前端创建/编辑账号的入参（APIKey 留空表示保留原密钥）。
type AccountUpsertInput struct {
	ID            string   `json:"id,omitempty"`
	Name          string   `json:"name"`
	Provider      string   `json:"provider"`
	AuthMode      string   `json:"authMode"`
	BaseURL       string   `json:"baseUrl"`
	APIKey        string   `json:"apiKey,omitempty"`
	Models        []string `json:"models"`
	Enabled       bool     `json:"enabled"`
	QuotaWindow5h float64  `json:"quotaWindow5h"`
	QuotaWeekly   float64  `json:"quotaWeekly"`
	Reset5hAt     int64    `json:"reset5hAt"`
	ResetWeeklyAt int64    `json:"resetWeeklyAt"`
}

// CLIProfile 表示保存的单个 AI 编程工具配置方案（支持直连或一键接入本地代理）。
type CLIProfile struct {
	ID           string            `json:"id"`
	Target       string            `json:"target"` // "claude" | "codex" | "gemini" | "opencode"
	Name         string            `json:"name"`
	Mode         string            `json:"mode"` // "direct" | "mote_proxy"
	BaseURL      string            `json:"baseUrl"`
	Model        string            `json:"model"`
	APIKeySealed string            `json:"-"`
	APIKeyMasked string            `json:"apiKeyMasked"`
	ExtraEnv     map[string]string `json:"extraEnv,omitempty"`
	UpdatedAt    int64             `json:"updatedAt"`
}

type CLIProfileUpsertInput struct {
	ID       string            `json:"id,omitempty"`
	Target   string            `json:"target"`
	Name     string            `json:"name"`
	Mode     string            `json:"mode"`
	BaseURL  string            `json:"baseUrl"`
	Model    string            `json:"model"`
	APIKey   string            `json:"apiKey,omitempty"`
	ExtraEnv map[string]string `json:"extraEnv,omitempty"`
}

// MCPServerSpec 表示跨 AI CLI 统一维护的 MCP 服务定义。
type MCPServerSpec struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env,omitempty"`
	Targets []string          `json:"targets"` // ["claude", "codex", "gemini"]
	Enabled bool              `json:"enabled"`
}

// ConfigSnapshotRecord 表示修改任意本机 CLI 配置前自动留存的安全备份快照。
type ConfigSnapshotRecord struct {
	ID         string `json:"id"`
	Target     string `json:"target"`
	FilePath   string `json:"filePath"`
	BackupPath string `json:"backupPath"`
	Reason     string `json:"reason"`
	ByteSize   int64  `json:"byteSize"`
	CreatedAt  int64  `json:"createdAt"`
}

// CLITargetStatus 展示某个 AI 编程工具在本机磁盘上的实时探测状态。
type CLITargetStatus struct {
	Target          string `json:"target"`
	DisplayName     string `json:"displayName"`
	ConfigPath      string `json:"configPath"`
	ConfigExists    bool   `json:"configExists"`
	ActiveProfileID string `json:"activeProfileId"`
	CurrentBaseURL  string `json:"currentBaseUrl"`
	CurrentModel    string `json:"currentModel"`
	UsingMoteProxy  bool   `json:"usingMoteProxy"`
	MCPCount        int    `json:"mcpCount"`
}

// ProxyRequestLog 记录单次经本地网关转发的脱敏请求轨迹。
type ProxyRequestLog struct {
	ID           string `json:"id"`
	Timestamp    int64  `json:"timestamp"`
	Method       string `json:"method"`
	Path         string `json:"path"`
	Model        string `json:"model"`
	AccountID    string `json:"accountId"`
	AccountName  string `json:"accountName"`
	Provider     string `json:"provider"`
	StatusCode   int    `json:"statusCode"`
	LatencyMs    int64  `json:"latencyMs"`
	FailoverFrom string `json:"failoverFrom,omitempty"`
	ErrorSummary string `json:"errorSummary,omitempty"`
}

// ProxyRuntimeStatus 描述本地代理网关实时运行态。
type ProxyRuntimeStatus struct {
	Running              bool   `json:"running"`
	ActiveEngineMode     string `json:"activeEngineMode"` // "builtin_gateway" | "cliproxyapi"
	EndpointURL          string `json:"endpointUrl"`
	CLIProxyInstalled    bool   `json:"cliProxyInstalled"`
	CLIProxyBinaryPath   string `json:"cliProxyBinaryPath"`
	PID                  int    `json:"pid"`
	StartedAt            int64  `json:"startedAt"`
	TotalRequests        int64  `json:"totalRequests"`
	TotalFailovers       int64  `json:"totalFailovers"`
	ReadyAccountCount    int    `json:"readyAccountCount"`
	CooldownAccountCount int    `json:"cooldownAccountCount"`
	LastError            string `json:"lastError,omitempty"`
}

// HubSnapshot 返回给前端的 AI 额度与多通道调度中心完整快照。
type HubSnapshot struct {
	Config      ProxyConfig            `json:"config"`
	ProxyStatus ProxyRuntimeStatus     `json:"proxyStatus"`
	Accounts    []AccountEntry         `json:"accounts"`
	CLITargets  []CLITargetStatus      `json:"cliTargets"`
	Profiles    []CLIProfile           `json:"profiles"`
	MCPServers  []MCPServerSpec        `json:"mcpServers"`
	Snapshots   []ConfigSnapshotRecord `json:"snapshots"`
	RequestLogs []ProxyRequestLog      `json:"requestLogs"`
}
