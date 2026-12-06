package model

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

const (
	ProxyModeAccount = "account" // 实例跟随绑定账号的代理策略（默认推荐）
	ProxyModeInherit = "inherit" // 继承本机系统代理 / 平台默认
	ProxyModeDirect  = "direct"  // 强制直连（剥离宿主代理环境变量 + --no-proxy-server）
	ProxyModeProfile = "profile" // 引用代理池中命名代理档案
	ProxyModeCustom  = "custom"  // 直接填写自定义代理地址

	FingerprintModeAutoIsolated  = "auto_isolated"  // 默认：每实例自动生成并永久固定一份独立设备指纹
	FingerprintModeBoundProfile  = "bound_profile"  // 绑定指纹库中某份持久化档案（跨实例/重加账号复用）
	FingerprintModeSystemDefault = "system_default" // 不干预，由目标客户端自行初始化

	ExtensionsModeShared   = "shared"   // 共享本机默认扩展目录（扩展运行态仍在隔离 user-data-dir 内）
	ExtensionsModeIsolated = "isolated" // 实例独立扩展目录 (--extensions-dir=<profileDir>/extensions)
)

// ProxyProbeResult 记录代理节点连通性、延迟与出口 IP/国家地区实测结果。
type ProxyProbeResult struct {
	Reachable      bool   `json:"reachable"`
	LatencyMs      int64  `json:"latencyMs"`
	ExitIP         string `json:"exitIp,omitempty"`
	CountryCode    string `json:"countryCode,omitempty"`
	CountryName    string `json:"countryName,omitempty"`
	Region         string `json:"region,omitempty"`
	City           string `json:"city,omitempty"`
	ISP            string `json:"isp,omitempty"`
	CountryMatched bool   `json:"countryMatched"`
	Error          string `json:"error,omitempty"`
	CheckedAt      int64  `json:"checkedAt"`
}

// StoredProxyProfile 为持久化层代理节点档案，密码以 SecretVault 密文落库，绝不直返前端。
type StoredProxyProfile struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Scheme          string            `json:"scheme"` // http | https | socks5 | socks5h
	Host            string            `json:"host"`
	Port            int               `json:"port"`
	Username        string            `json:"username,omitempty"`
	PasswordSealed  string            `json:"passwordSealed,omitempty"`
	ExpectedCountry string            `json:"expectedCountry,omitempty"`
	BypassList      string            `json:"bypassList,omitempty"`
	Notes           string            `json:"notes,omitempty"`
	LastProbe       *ProxyProbeResult `json:"lastProbe,omitempty"`
	CreatedAt       int64             `json:"createdAt"`
	UpdatedAt       int64             `json:"updatedAt"`
}

// ProxyProfileView 为返回前端的零明文密码代理节点视图。
type ProxyProfileView struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Scheme          string            `json:"scheme"`
	Host            string            `json:"host"`
	Port            int               `json:"port"`
	Username        string            `json:"username,omitempty"`
	HasPassword     bool              `json:"hasPassword"`
	DisplayEndpoint string            `json:"displayEndpoint"`
	ExpectedCountry string            `json:"expectedCountry,omitempty"`
	BypassList      string            `json:"bypassList,omitempty"`
	Notes           string            `json:"notes,omitempty"`
	LastProbe       *ProxyProbeResult `json:"lastProbe,omitempty"`
	CreatedAt       int64             `json:"createdAt"`
	UpdatedAt       int64             `json:"updatedAt"`
}

func (s StoredProxyProfile) ToView() ProxyProfileView {
	var probeCopy *ProxyProbeResult
	if s.LastProbe != nil {
		cp := *s.LastProbe
		probeCopy = &cp
	}
	hasPwd := strings.TrimSpace(s.PasswordSealed) != ""
	return ProxyProfileView{
		ID:              s.ID,
		Name:            s.Name,
		Scheme:          s.Scheme,
		Host:            s.Host,
		Port:            s.Port,
		Username:        s.Username,
		HasPassword:     hasPwd,
		DisplayEndpoint: FormatRedactedProxyEndpoint(s.Scheme, s.Host, s.Port, s.Username, hasPwd),
		ExpectedCountry: strings.ToUpper(strings.TrimSpace(s.ExpectedCountry)),
		BypassList:      s.BypassList,
		Notes:           s.Notes,
		LastProbe:       probeCopy,
		CreatedAt:       s.CreatedAt,
		UpdatedAt:       s.UpdatedAt,
	}
}

// ProxyProfileInput 是新建或编辑代理池节点的入参。
type ProxyProfileInput struct {
	ID              string `json:"id,omitempty"`
	Name            string `json:"name"`
	RawURL          string `json:"rawUrl,omitempty"` // 可选整串粘贴自动解析 scheme/user/pass/host/port
	Scheme          string `json:"scheme,omitempty"`
	Host            string `json:"host,omitempty"`
	Port            int    `json:"port,omitempty"`
	Username        string `json:"username,omitempty"`
	Password        string `json:"password,omitempty"`
	ClearPassword   bool   `json:"clearPassword,omitempty"`
	ExpectedCountry string `json:"expectedCountry,omitempty"`
	BypassList      string `json:"bypassList,omitempty"`
	Notes           string `json:"notes,omitempty"`
}

// ProxyBindingConfig 描述实例、账号或平台默认的代理路由与防泄露策略。
// 注意：CustomAuthSealed 仅存于持久化层，公开投影时必须剥离并通过 CustomURLRedacted 脱敏展示。
type ProxyBindingConfig struct {
	Mode              string `json:"mode,omitempty"` // account | inherit | direct | profile | custom
	ProfileID         string `json:"profileId,omitempty"`
	CustomURL         string `json:"customUrl,omitempty"`         // 输入或无密明文 URL
	CustomAuthSealed  string `json:"customAuthSealed,omitempty"`  // 若 customUrl 含账密，自动拆出并密文存储
	CustomURLRedacted string `json:"customUrlRedacted,omitempty"` // 脱敏后的展示串
	ExpectedCountry   string `json:"expectedCountry,omitempty"`
	BypassList        string `json:"bypassList,omitempty"`
	FailClosed        bool   `json:"failClosed,omitempty"`      // 代理不可达或国家不匹配时硬阻断启动
	StrictDNSGuard    bool   `json:"strictDnsGuard,omitempty"`  // Chromium --host-resolver-rules 防本机 DNS 泄露
	WebRTCLeakGuard   *bool  `json:"webrtcLeakGuard,omitempty"` // 默认 true: disable_non_proxied_udp
}

func (c ProxyBindingConfig) PublicCopy() ProxyBindingConfig {
	cp := c
	cp.CustomAuthSealed = ""
	if cp.CustomURLRedacted != "" {
		cp.CustomURL = cp.CustomURLRedacted
	} else if cp.CustomURL != "" {
		cp.CustomURL = RedactRawProxyURL(cp.CustomURL)
		cp.CustomURLRedacted = cp.CustomURL
	}
	return cp
}

func (c ProxyBindingConfig) WebRTCGuardEnabled() bool {
	if c.WebRTCLeakGuard == nil {
		return true
	}
	return *c.WebRTCLeakGuard
}

// ResolvedProxySpec 为后端内部解析完成的可执行代理规格（含解密后凭据，仅存内存）。
type ResolvedProxySpec struct {
	Mode            string // inherit | direct | custom
	ProfileID       string
	Label           string
	Scheme          string // http | https | socks5 | socks5h
	Host            string
	Port            int
	Username        string
	Password        string
	ExpectedCountry string
	BypassList      string
	FailClosed      bool
	StrictDNSGuard  bool
	WebRTCLeakGuard bool
}

func (p ResolvedProxySpec) HasAuth() bool {
	return p.Username != "" || p.Password != ""
}

func (p ResolvedProxySpec) NeedsLocalBridge() bool {
	if p.Mode != ProxyModeCustom || p.Host == "" || p.Port <= 0 {
		return false
	}
	// Chromium 原生不支持 SOCKS5 账密鉴权，也不应在进程命令行中暴露任何明文账密，
	// 且对 SOCKS5 经由纯 Go 本地桥发 ATYP=0x03 域名可确保 100% 远程 DNS 解析零泄露。
	return p.HasAuth() || strings.HasPrefix(p.Scheme, "socks5")
}

func (p ResolvedProxySpec) RawURL() string {
	if p.Mode != ProxyModeCustom || p.Host == "" || p.Port <= 0 {
		return ""
	}
	u := &url.URL{
		Scheme: p.Scheme,
		Host:   fmt.Sprintf("%s:%d", FormatHostForURL(p.Host), p.Port),
	}
	if p.Username != "" || p.Password != "" {
		u.User = url.UserPassword(p.Username, p.Password)
	}
	return u.String()
}

func (p ResolvedProxySpec) RedactedEndpoint() string {
	if p.Mode == ProxyModeDirect {
		return "direct"
	}
	if p.Mode != ProxyModeCustom || p.Host == "" || p.Port <= 0 {
		return "inherit"
	}
	return FormatRedactedProxyEndpoint(p.Scheme, p.Host, p.Port, p.Username, p.Password != "")
}

// DeviceFingerprintProfile 表示一份持久化、格式合规的粘性设备指纹档案（仅作用于受管隔离目录）。
type DeviceFingerprintProfile struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Source           string `json:"source"` // "generated" | "captured_host" | "imported"
	PlatformHint     string `json:"platformHint,omitempty"`
	MachineID        string `json:"machineId"`        // 64 位小写 hex (SHA-256 形态)
	MacMachineID     string `json:"macMachineId"`     // 64 位小写 hex
	DevDeviceID      string `json:"devDeviceId"`      // 标准小写 UUIDv4
	SqmID            string `json:"sqmId"`            // {UPPERCASE-UUIDV4}
	ServiceMachineID string `json:"serviceMachineId"` // 标准小写 UUIDv4
	CLIMachineID     string `json:"cliMachineId"`     // 标准小写 UUIDv4（Qoder CLI / machineid 文件）
	Notes            string `json:"notes,omitempty"`
	CreatedAt        int64  `json:"createdAt"`
	UpdatedAt        int64  `json:"updatedAt"`
}

// FingerprintProfileInput 是新建或编辑设备指纹档案的入参。
type FingerprintProfileInput struct {
	ID               string `json:"id,omitempty"`
	Name             string `json:"name"`
	PlatformHint     string `json:"platformHint,omitempty"`
	MachineID        string `json:"machineId,omitempty"`
	MacMachineID     string `json:"macMachineId,omitempty"`
	DevDeviceID      string `json:"devDeviceId,omitempty"`
	SqmID            string `json:"sqmId,omitempty"`
	ServiceMachineID string `json:"serviceMachineId,omitempty"`
	CLIMachineID     string `json:"cliMachineId,omitempty"`
	Notes            string `json:"notes,omitempty"`
}

// InstancePreflightCheck 描述启动前 6 步合规闸门中的单项体检结果。
type InstancePreflightCheck struct {
	Key      string `json:"key"`      // directory | account | concurrency | fingerprint | proxy | platform
	Label    string `json:"label"`
	Status   string `json:"status"`   // "pass" | "warn" | "block"
	Message  string `json:"message"`
	Detail   string `json:"detail,omitempty"`
}

// InstancePreflightReport 是启动前合规预检的结构化报告。
type InstancePreflightReport struct {
	InstanceID          string                   `json:"instanceId"`
	CanStart            bool                     `json:"canStart"`
	BlockingError       string                   `json:"blockingError,omitempty"`
	EffectiveProxyLabel string                   `json:"effectiveProxyLabel,omitempty"`
	ProxyProbe          *ProxyProbeResult        `json:"proxyProbe,omitempty"`
	Checks              []InstancePreflightCheck `json:"checks"`
	CheckedAt           int64                    `json:"checkedAt"`
}

func FormatHostForURL(host string) string {
	h := strings.TrimSpace(host)
	if strings.Contains(h, ":") && !strings.HasPrefix(h, "[") {
		return "[" + h + "]"
	}
	return h
}

func FormatRedactedProxyEndpoint(scheme, host string, port int, username string, hasPassword bool) string {
	if host == "" || port <= 0 {
		return ""
	}
	sc := strings.ToLower(strings.TrimSpace(scheme))
	if sc == "" {
		sc = "http"
	}
	authPart := ""
	if username != "" && hasPassword {
		authPart = username + ":***@"
	} else if username != "" {
		authPart = username + "@"
	} else if hasPassword {
		authPart = "***@"
	}
	return fmt.Sprintf("%s://%s%s:%d", sc, authPart, FormatHostForURL(host), port)
}

func RedactRawProxyURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		return trimmed
	}
	if u.User == nil {
		return trimmed
	}
	user := u.User.Username()
	_, hasPwd := u.User.Password()
	return FormatRedactedProxyEndpoint(u.Scheme, u.Hostname(), ParsePortInt(u.Port(), u.Scheme), user, hasPwd)
}

func ParsePortInt(portStr, scheme string) int {
	if p, err := strconv.Atoi(strings.TrimSpace(portStr)); err == nil && p >= 1 && p <= 65535 {
		return p
	}
	switch strings.ToLower(strings.TrimSpace(scheme)) {
	case "https":
		return 443
	case "socks5", "socks5h":
		return 1080
	default:
		return 8080
	}
}
