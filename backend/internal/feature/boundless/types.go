package boundless

import "encoding/json"

const (
	boundlessNamespace = "boundless"
	boundlessConfigKey = "module_config"
)

const (
	ModeUninstalled = "uninstalled"
	ModeManaged     = "managed"
	ModeLocalDir    = "local-dir"
	ModeRemoteURL   = "remote-url"
)

// ConfigState 持久化用户对无界（Boundless）扩展的挂载来源与启用功能配置。
type ConfigState struct {
	Installed          bool     `json:"installed"`
	Mode               string   `json:"mode"`
	InstallID          string   `json:"installId,omitempty"`
	SyncedPinInstallID string   `json:"syncedPinInstallId,omitempty"`
	InstalledVersion   string   `json:"installedVersion,omitempty"`
	SkippedVersion     string   `json:"skippedVersion,omitempty"`
	SourcePath         string   `json:"sourcePath,omitempty"`
	RemoteURL          string   `json:"remoteUrl,omitempty"`
	RemoteToken        string   `json:"remoteToken,omitempty"`
	EnabledWorkshops   []string `json:"enabledWorkshops,omitempty"`
	AutoStart          bool     `json:"autoStart"`
}

const (
	UpdatePhaseIdle        = "idle"
	UpdatePhaseChecking    = "checking"
	UpdatePhaseAvailable   = "available"
	UpdatePhaseDownloading = "downloading"
	UpdatePhaseVerifying   = "verifying"
	UpdatePhaseApplying    = "applying"
	UpdatePhaseFailed      = "failed"

	ErrCodeActiveJobs = "BOUNDLESS_ACTIVE_JOBS"
)

// UpdateStatus 描述无界模块的版本检查、下载进度、校验与应用状态。
type UpdateStatus struct {
	Phase            string `json:"phase"`
	CurrentVersion   string `json:"currentVersion,omitempty"`
	LatestVersion    string `json:"latestVersion,omitempty"`
	HasUpdate        bool   `json:"hasUpdate"`
	CanDirectUpgrade bool   `json:"canDirectUpgrade"`
	UpdateSource     string `json:"updateSource,omitempty"` // "github" | "local-rebuild" | "remote" | "archive"
	ReleaseNotes     string `json:"releaseNotes,omitempty"`
	ReleaseURL       string `json:"releaseUrl,omitempty"`
	PublishedAt      string `json:"publishedAt,omitempty"`
	AssetSizeBytes   int64  `json:"assetSizeBytes,omitempty"`
	SkippedVersion   string `json:"skippedVersion,omitempty"`
	ProgressPercent  int    `json:"progressPercent,omitempty"`
	DownloadedBytes  int64  `json:"downloadedBytes,omitempty"`
	TotalBytes       int64  `json:"totalBytes,omitempty"`
	CheckedAt        int64  `json:"checkedAt,omitempty"`
	Message          string `json:"message,omitempty"`
	Error            string `json:"error,omitempty"`
}

// UpgradeOptions 控制无界模块升级来源与安全保护策略。
type UpgradeOptions struct {
	Source          string `json:"source,omitempty"`
	ExpectedSHA256  string `json:"expectedSha256,omitempty"`
	Force           bool   `json:"force,omitempty"`
	SwitchToManaged bool   `json:"switchToManaged,omitempty"`
}

// StatusSnapshot 返回给前端的 Boundless 模块实时状态快照。
type StatusSnapshot struct {
	Installed            bool            `json:"installed"`
	Running              bool            `json:"running"`
	Mode                 string          `json:"mode"`
	InstallID            string          `json:"installId,omitempty"`
	NeedsInitialPinReset bool            `json:"needsInitialPinReset,omitempty"`
	SourcePath           string          `json:"sourcePath"`
	EndpointURL          string          `json:"endpointUrl"`
	SessionToken         string          `json:"sessionToken,omitempty"`
	Version              string          `json:"version"`
	NativeBackend        bool            `json:"nativeBackend"`
	EnabledWorkshops     []string        `json:"enabledWorkshops"`
	Manifest             json.RawMessage `json:"manifest,omitempty"`
	LastError            string          `json:"lastError,omitempty"`
	ManagedDir           string          `json:"managedDir"`
	Update               UpdateStatus    `json:"update"`
}

// LocalDetectionResult 描述自动探测本机 Boundless 扩展包或仓库目录的结果。
type LocalDetectionResult struct {
	Found      bool   `json:"found"`
	SourcePath string `json:"sourcePath"`
	BinaryPath string `json:"binaryPath"`
	WebDistDir string `json:"webDistDir"`
	Kind       string `json:"kind"` // "pack" | "repo" | "none"
}

type manifestHeader struct {
	ProtocolVersion string `json:"protocolVersion"`
	ModuleID        string `json:"moduleId"`
	Version         string `json:"version"`
	Capabilities    struct {
		NativeBackend bool `json:"nativeBackend"`
	} `json:"capabilities"`
	Workshops []struct {
		ID string `json:"id"`
	} `json:"workshops"`
}

type packMetadata struct {
	ModuleID   string `json:"moduleId"`
	ModuleName string `json:"moduleName"`
	Version    string `json:"version"`
	Platform   string `json:"platform"`
	Binary     string `json:"binary"`
	WebDist    string `json:"webDist"`
}
