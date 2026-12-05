package contract

// TaskbarMonitorConfig 描述任务栏网速与系统状态悬浮胶囊的持久化配置。
type TaskbarMonitorConfig struct {
	Enabled          bool   `json:"enabled"`
	Style            string `json:"style"`            // "trio" | "capsule" | "minimal"
	Dock             string `json:"dock"`             // "left" | "tray-left" | "floating"
	Theme            string `json:"theme"`            // "auto" | "light" | "dark"
	Unit             string `json:"unit"`             // "bytes" | "bits"
	AdapterName      string `json:"adapterName"`      // 空字符串表示自动聚合活跃物理网卡
	OffsetX          int    `json:"offsetX"`          // 任务栏停靠时的水平微调偏移 (DIP)
	FloatX           int    `json:"floatX"`           // 桌面自由悬浮模式 X 坐标
	FloatY           int    `json:"floatY"`           // 桌面自由悬浮模式 Y 坐标
	Locked           bool   `json:"locked"`           // 锁定位置禁止拖拽
	ClickThrough     bool   `json:"clickThrough"`     // 鼠标穿透
	HideOnFullscreen bool   `json:"hideOnFullscreen"` // 全屏应用/游戏时自动隐藏
	AutoStart        bool   `json:"autoStart"`        // Mote 启动时自动开启任务栏状态胶囊
}

// DefaultTaskbarMonitorConfig 返回默认开箱即用的三联状态胶囊配置。
func DefaultTaskbarMonitorConfig() TaskbarMonitorConfig {
	return TaskbarMonitorConfig{
		Enabled:          false,
		Style:            "trio",
		Dock:             "left",
		Theme:            "auto",
		Unit:             "bytes",
		AdapterName:      "",
		OffsetX:          10,
		FloatX:           0,
		FloatY:           0,
		Locked:           false,
		ClickThrough:     false,
		HideOnFullscreen: true,
		AutoStart:        true,
	}
}

// NormalizeTaskbarMonitorConfig 规范化并修补非法配置字段。
func NormalizeTaskbarMonitorConfig(in TaskbarMonitorConfig) TaskbarMonitorConfig {
	switch in.Style {
	case "trio", "capsule", "minimal":
	default:
		in.Style = "trio"
	}
	switch in.Dock {
	case "left", "tray-left", "floating":
	default:
		in.Dock = "left"
	}
	switch in.Theme {
	case "auto", "light", "dark":
	default:
		in.Theme = "auto"
	}
	switch in.Unit {
	case "bytes", "bits":
	default:
		in.Unit = "bytes"
	}
	if in.OffsetX < 0 {
		in.OffsetX = 0
	}
	if in.OffsetX > 1600 {
		in.OffsetX = 1600
	}
	return in
}

// TaskbarMonitorState 描述原生任务栏叠加层的实时运行态。
type TaskbarMonitorState struct {
	Config             TaskbarMonitorConfig `json:"config"`
	Visible            bool                 `json:"visible"`
	Supported          bool                 `json:"supported"`
	SystemLightTheme   bool                 `json:"systemLightTheme"`
	HiddenByFullscreen bool                 `json:"hiddenByFullscreen"`
}

// SystemMetricsSample 描述单秒实时网速与 CPU/内存采样点。
type SystemMetricsSample struct {
	UploadBps   float64 `json:"uploadBps"`
	DownloadBps float64 `json:"downloadBps"`
	CPUPercent  float64 `json:"cpuPercent"`
	MemPercent  float64 `json:"memPercent"`
	MemUsedMB   uint64  `json:"memUsedMb"`
	MemTotalMB  uint64  `json:"memTotalMb"`
	AdapterName string  `json:"adapterName"`
	TimestampMs int64   `json:"timestampMs"`
}

// TaskbarMonitorHost 由 desktophost 实现，使 systools 后端无需反向依赖 Win32/mygo。
type TaskbarMonitorHost interface {
	State() TaskbarMonitorState
	ApplyConfig(cfg TaskbarMonitorConfig) (TaskbarMonitorState, error)
	PushSample(sample SystemMetricsSample)
	SetConfigChangedCallback(fn func(TaskbarMonitorConfig))
	SetOpenSettingsCallback(fn func())
	Close()
}

// FileUnlockerWindowHost 由 desktophost 实现，用于从资源管理器右键毫秒级唤起独立精巧文件解锁窗。
type FileUnlockerWindowHost interface {
	OpenUnlocker(baseURL string, targetPath string) error
	CloseUnlocker()
}

// WakeAction 描述单实例本地 IPC 唤醒请求可携带的定向动作（如右键文件解除占用）。
type WakeAction struct {
	Action     string `json:"action,omitempty"`
	TargetPath string `json:"targetPath,omitempty"`
	SubTool    string `json:"subTool,omitempty"`
}
