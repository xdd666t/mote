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

// ConfigState 持久化用户对无界（Boundless）模块的挂载来源与启用工坊配置。
type ConfigState struct {
	Installed          bool     `json:"installed"`
	Mode               string   `json:"mode"`
	InstallID          string   `json:"installId,omitempty"`
	SyncedPinInstallID string   `json:"syncedPinInstallId,omitempty"`
	SourcePath         string   `json:"sourcePath,omitempty"`
	RemoteURL          string   `json:"remoteUrl,omitempty"`
	RemoteToken        string   `json:"remoteToken,omitempty"`
	EnabledWorkshops   []string `json:"enabledWorkshops,omitempty"`
	AutoStart          bool     `json:"autoStart"`
}

// StatusSnapshot 返回给前端的 Boundless 模块实时状态快照。
type StatusSnapshot struct {
	Installed            bool            `json:"installed"`
	Running              bool            `json:"running"`
	Mode                 string          `json:"mode"`
	InstallID            string          `json:"installId,omitempty"`
	NeedsInitialPinReset bool            `json:"needsInitialPinReset,omitempty"`
	SourcePath           string          `json:"sourcePath"`
	EndpointURL      string          `json:"endpointUrl"`
	SessionToken     string          `json:"sessionToken,omitempty"`
	Version          string          `json:"version"`
	NativeBackend    bool            `json:"nativeBackend"`
	EnabledWorkshops []string        `json:"enabledWorkshops"`
	Manifest         json.RawMessage `json:"manifest,omitempty"`
	LastError        string          `json:"lastError,omitempty"`
	ManagedDir       string          `json:"managedDir"`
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
