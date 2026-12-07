package webdav

import "context"

// ConfigInput 描述前端或持久化保存的 WebDAV 配置输入（不含明文密码回显）。
type ConfigInput struct {
	Enabled        bool   `json:"enabled"`
	AutoSync       bool   `json:"autoSync"`
	URL            string `json:"url"`
	Username       string `json:"username"`
	Password       string `json:"password,omitempty"`       // 非空时更新 SecretVault
	SyncPassphrase string `json:"syncPassphrase,omitempty"` // 非空时更新 SecretVault
	RemoteDir      string `json:"remoteDir"`
	RetentionDays  int    `json:"retentionDays"`
	IntervalHours  int    `json:"intervalHours"`
}

// ConfigView 返回前端展示的脱敏配置（绝不返回密码或同步主密码原文）。
type ConfigView struct {
	Enabled           bool   `json:"enabled"`
	AutoSync          bool   `json:"autoSync"`
	URL               string `json:"url"`
	Username          string `json:"username"`
	RemoteDir         string `json:"remoteDir"`
	RetentionDays     int    `json:"retentionDays"`
	IntervalHours     int    `json:"intervalHours"`
	HasPassword       bool   `json:"hasPassword"`
	HasSyncPassphrase bool   `json:"hasSyncPassphrase"`
}

// RemoteNotice 描述启动或巡检发现的其他设备较新快照提醒。
type RemoteNotice struct {
	FileName  string `json:"fileName"`
	CreatedAt int64  `json:"createdAt"`
	SizeBytes int64  `json:"sizeBytes"`
	Encrypted bool   `json:"encrypted"`
	RemoteDir string `json:"remoteDir"`
}

// StatusSnapshot 是向前端推送及快照查询的 WebDAV 全量状态。
type StatusSnapshot struct {
	Config                ConfigView    `json:"config"`
	Operation             string        `json:"operation"` // "idle" | "testing" | "uploading" | "restoring" | "deleting" | "listing"
	DeviceName            string        `json:"deviceName"`
	LastSyncAt            int64         `json:"lastSyncAt,omitempty"`
	LastSyncStatus        string        `json:"lastSyncStatus,omitempty"` // "" | "success" | "error"
	LastSyncError         string        `json:"lastSyncError,omitempty"`
	LastUploadFileName    string        `json:"lastUploadFileName,omitempty"`
	LastAutoSkipAt        int64         `json:"lastAutoSkipAt,omitempty"`
	LastRestoreAt         int64         `json:"lastRestoreAt,omitempty"`
	LastRestoreFileName   string        `json:"lastRestoreFileName,omitempty"`
	RemoteNotice          *RemoteNotice `json:"remoteNotice,omitempty"`
}

// RemoteBackupItem 表示 PROPFIND 列举的单条云端快照元数据。
type RemoteBackupItem struct {
	FileName     string `json:"fileName"`
	Href         string `json:"href"`
	Encrypted    bool   `json:"encrypted"`
	SizeBytes    int64  `json:"sizeBytes"`
	LastModified int64  `json:"lastModified,omitempty"`
	ETag         string `json:"etag,omitempty"`
	CreatedAt    int64  `json:"createdAt,omitempty"`
}

// TestConnectionResult 返回连接与目录自适应校验结果。
type TestConnectionResult struct {
	OK           bool   `json:"ok"`
	BaseURL      string `json:"baseUrl"`
	RemoteDir    string `json:"remoteDir"`
	TargetDirURL string `json:"targetDirUrl"`
	Message      string `json:"message"`
}

// UploadResult 描述一次云端加密上传及过期清理回执。
type UploadResult struct {
	Skipped             bool     `json:"skipped"`
	FileName            string   `json:"fileName,omitempty"`
	UploadedAt          int64    `json:"uploadedAt,omitempty"`
	SizeBytes           int64    `json:"sizeBytes,omitempty"`
	RemoteDir           string   `json:"remoteDir,omitempty"`
	DeletedExpiredFiles []string `json:"deletedExpiredFiles,omitempty"`
	Message             string   `json:"message"`
}

// ManifestStats 记录脱敏清单中的模块数量统计（零邮箱/Token/Key 明文，动态按平台计数）。
type ManifestStats struct {
	HasSettings        bool           `json:"hasSettings"`
	HasAISettings      bool           `json:"hasAiSettings"`
	HasTaskbarConfig   bool           `json:"hasTaskbarConfig,omitempty"`
	HasBoundlessConfig bool           `json:"hasBoundlessConfig,omitempty"`
	AIPlatformCounts   map[string]int `json:"aiPlatformCounts,omitempty"`
	GroupCount         int            `json:"groupCount"`
	WakeupTaskCount    int            `json:"wakeupTaskCount"`
	ProxyCount         int            `json:"proxyCount,omitempty"`
	FingerprintCount   int            `json:"fingerprintCount,omitempty"`
	InstanceCount      int            `json:"instanceCount,omitempty"`
	HostsProfileCount    int            `json:"hostsProfileCount"`
	FreebiesTaskCount    int            `json:"freebiesTaskCount,omitempty"`
	FreebiesAccountCount int            `json:"freebiesAccountCount,omitempty"`
	FreebiesKeyCount     int            `json:"freebiesKeyCount,omitempty"`
	TraceKeyCount        int            `json:"traceKeyCount"`
}

// ApplyAIPlatformCounts 写入动态 AI 平台账号计数（完全零平台硬编码）。
func (s *ManifestStats) ApplyAIPlatformCounts(counts map[string]int) {
	if s == nil {
		return
	}
	if len(counts) > 0 {
		s.AIPlatformCounts = make(map[string]int, len(counts))
		for k, v := range counts {
			s.AIPlatformCounts[k] = v
		}
	}
}

// Manifest 存放于 .enc.zip 明文头 manifest.json，支持免密码查看基础概览。
type Manifest struct {
	Format      string        `json:"format"`
	AppVersion  string        `json:"appVersion"`
	CreatedAt   string        `json:"createdAt"`
	CreatedAtMs int64         `json:"createdAtMs"`
	DeviceName  string        `json:"deviceName,omitempty"`
	Encrypted   bool          `json:"encrypted"`
	KDF         string        `json:"kdf"`
	Cipher      string        `json:"cipher"`
	Compression string        `json:"compression,omitempty"`
	Iterations  int           `json:"iterations"`
	Fingerprint string        `json:"fingerprint"`
	Stats       ManifestStats `json:"stats"`
}

// SyncBundle 是 AES-256-GCM 密文载荷解密后的全量跨机同步包。
type SyncBundle struct {
	Format      string            `json:"format"`
	Version     string            `json:"version"`
	ExportedAt  string            `json:"exportedAt"`
	ExportedMs  int64             `json:"exportedAtMs"`
	DeviceName  string            `json:"deviceName,omitempty"`
	Fingerprint string            `json:"fingerprint"`
	Payload     PortableData      `json:"payload"`
}

// PortableData 聚合各特性模块的可移植业务数据（由 app/background 桥接提供）。
type PortableData struct {
	Settings        any               `json:"settings,omitempty"`
	AI              any               `json:"ai,omitempty"`
	TaskbarConfig   any               `json:"taskbarConfig,omitempty"`
	BoundlessConfig any               `json:"boundlessConfig,omitempty"`
	HostsProfile    any               `json:"hostsProfiles,omitempty"`
	Freebies        any               `json:"freebies,omitempty"`
	Trace           map[string]string `json:"trace,omitempty"`
}

// ModuleDiff 描述单模块预计新增/更新/保留/移除计数。
type ModuleDiff struct {
	Label     string `json:"label"`
	Added     int    `json:"added"`
	Updated   int    `json:"updated"`
	KeptLocal int    `json:"keptLocal"`
	Removed   int    `json:"removed"`
}

// SyncDiffPreview 汇总恢复前向用户展示的跨模块差异预测。
type SyncDiffPreview struct {
	Mode         string       `json:"mode"` // "merge" | "replace"
	TotalAdded   int          `json:"totalAdded"`
	TotalUpdated int          `json:"totalUpdated"`
	TotalKept    int          `json:"totalKept"`
	TotalRemoved int          `json:"totalRemoved"`
	Modules      []ModuleDiff `json:"modules"`
}

// RestorePreviewResult 是下载并预检云端快照后返回给前端二次确认卡的数据。
type RestorePreviewResult struct {
	FileName          string           `json:"fileName"`
	SizeBytes         int64            `json:"sizeBytes"`
	Manifest          Manifest         `json:"manifest"`
	Unlocked          bool             `json:"unlocked"`
	AutoUnlockedVault bool             `json:"autoUnlockedVault"`
	NeedsPassword     bool             `json:"needsPassword"`
	DecryptError      string           `json:"decryptError,omitempty"`
	MergeDiff         *SyncDiffPreview `json:"mergeDiff,omitempty"`
	ReplaceDiff       *SyncDiffPreview `json:"replaceDiff,omitempty"`
}

// RestoreApplyResult 描述一次恢复操作后的执行摘要。
type RestoreApplyResult struct {
	FileName string          `json:"fileName"`
	Mode     string          `json:"mode"`
	Diff     SyncDiffPreview `json:"diff"`
}

// DataPort 解耦 feature/webdav 与其余特性模块（由 app/background 组合根注入实现）。
type DataPort interface {
	CollectPortableData() (PortableData, ManifestStats, error)
	DiffPortableData(incoming PortableData, mode string) (SyncDiffPreview, error)
	ApplyPortableData(ctx context.Context, incoming PortableData, mode string) (SyncDiffPreview, error)
}
