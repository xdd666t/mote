package model

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

const AGRequiredAICodeScope = "https://www.googleapis.com/auth/aicode"

// PlatformDescriptor 描述单个 AI 平台的静态视觉与能力元数据（供驱动注册表、托盘、任务栏与 WebDAV 统一消费）。
type PlatformDescriptor struct {
	ID              string
	DisplayName     string
	ShortName       string
	MicroCode       string
	BrandColorLight string
	BrandColorDark  string
	GlyphKind       string
	SupportsCheckin bool
	SupportsUsage   bool
}

// PlatformAccountSummary 描述单平台的健康度与低额汇总计数。
type PlatformAccountSummary struct {
	Total       int
	Healthy     int
	LowQuota    int
	NeedsReauth int
	CheckedIn   int
}

// TrayFilterSpec 描述托盘渲染时单平台的筛选与排序偏好。
type TrayFilterSpec struct {
	RawFilterJSON string
	NowMs         int64
}

// AutoSwitchDecision 描述单平台自动守护评估结果。
type AutoSwitchDecision struct {
	ShouldSwitch bool
	CandidateID  string
	Reason       string
}

// KnownPlatformDescriptors 返回内建 7 大 AI 平台的权威视觉与能力描述符列表（保序）。
func KnownPlatformDescriptors() []PlatformDescriptor {
	return []PlatformDescriptor{
		{ID: PlatformCodex, DisplayName: "Codex", ShortName: "Codex", MicroCode: "CX", BrandColorLight: "#109470", BrandColorDark: "#34D399", GlyphKind: "codex", SupportsUsage: true},
		{ID: PlatformAntigravity, DisplayName: "Antigravity", ShortName: "AG", MicroCode: "AG", BrandColorLight: "#4F62E0", BrandColorDark: "#818CF8", GlyphKind: "antigravity", SupportsUsage: true},
		{ID: PlatformWorkBuddy, DisplayName: "WorkBuddy", ShortName: "WB", MicroCode: "WB", BrandColorLight: "#D97706", BrandColorDark: "#FBBF24", GlyphKind: "workbuddy", SupportsCheckin: true, SupportsUsage: true},
		{ID: PlatformTrae, DisplayName: "Trae", ShortName: "Trae", MicroCode: "TR", BrandColorLight: "#DB2777", BrandColorDark: "#F472B6", GlyphKind: "trae", SupportsCheckin: true, SupportsUsage: true},
		{ID: PlatformQoder, DisplayName: "Qoder", ShortName: "Qoder", MicroCode: "QD", BrandColorLight: "#7C3AED", BrandColorDark: "#A78BFA", GlyphKind: "qoder", SupportsCheckin: true, SupportsUsage: true},
		{ID: PlatformKiro, DisplayName: "Kiro", ShortName: "Kiro", MicroCode: "KR", BrandColorLight: "#9333EA", BrandColorDark: "#C084FC", GlyphKind: "kiro", SupportsUsage: true},
		{ID: PlatformCursor, DisplayName: "Cursor", ShortName: "Cursor", MicroCode: "CR", BrandColorLight: "#0891B2", BrandColorDark: "#38BDF8", GlyphKind: "cursor", SupportsUsage: true},
	}
}

// CheckAntigravityOAuthScope 检查已记录的 OAuth Scope 是否包含 Antigravity 2.35+ 必需的 aicode 权限。
func CheckAntigravityOAuthScope(scope string) (missingAICode bool, warning string) {
	trimmed := strings.TrimSpace(scope)
	if trimmed == "" {
		return false, ""
	}
	for _, token := range strings.Fields(trimmed) {
		if strings.EqualFold(token, AGRequiredAICodeScope) {
			return false, ""
		}
	}
	return true, "当前 OAuth 授权缺少 aicode 权限，Antigravity 2.35+ 切号后可能被自动登出，请重新授权"
}

// NormalizeProxyAndFingerprintStateV4 补齐代理池与设备指纹切片/映射的非 nil 初始值。
func NormalizeProxyAndFingerprintStateV4(s *PersistedHubStateV4) {
	if s.ProxyProfiles == nil {
		s.ProxyProfiles = make([]StoredProxyProfile, 0)
	}
	if s.FingerprintProfiles == nil {
		s.FingerprintProfiles = make([]DeviceFingerprintProfile, 0)
	}
	if s.AccountProxyBindings == nil {
		s.AccountProxyBindings = make(map[string]ProxyBindingConfig)
	}
	if s.AccountFingerprintBindings == nil {
		s.AccountFingerprintBindings = make(map[string]string)
	}
	if s.PlatformDefaultProxies == nil {
		s.PlatformDefaultProxies = make(map[string]ProxyBindingConfig)
	}
}

func StableID(prefix, seed string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(seed))))
	return prefix + "_" + hex.EncodeToString(sum[:8])
}

func RandomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func MaskSecret(secret string) string {
	n := len(secret)
	if n <= 8 {
		return "****"
	}
	return secret[:6] + "•••" + secret[n-4:]
}

func RandomUUIDv4() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func NonEmptyOr(primary, fallback string) string {
	if strings.TrimSpace(primary) != "" {
		return strings.TrimSpace(primary)
	}
	return fallback
}
