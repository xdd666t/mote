package platform

import (
	"fmt"
	"strings"
)

// CredentialKind 区分通用凭据与互联网凭据（macOS Keychain 的 generic-password vs internet-password）。
type CredentialKind string

const (
	CredentialKindGeneric  CredentialKind = "generic"
	CredentialKindInternet CredentialKind = "internet"
)

// CredentialSpec 描述跨平台系统凭据定位键，避免把 (service, account) 压扁为单串导致 macOS/Linux 错配。
type CredentialSpec struct {
	Service                 string         `json:"service"`
	Account                 string         `json:"account,omitempty"`
	WindowsTarget           string         `json:"windowsTarget,omitempty"`
	Kind                    CredentialKind `json:"kind,omitempty"`
	ClearServiceBeforeWrite bool           `json:"clearServiceBeforeWrite,omitempty"`
}

// EffectiveKind 返回规范化后的凭据种类（默认 generic）。
func (s CredentialSpec) EffectiveKind() CredentialKind {
	if s.Kind == CredentialKindInternet {
		return CredentialKindInternet
	}
	return CredentialKindGeneric
}

// EffectiveService 返回规范化的 Service 名（非空时优先 Service，回退 WindowsTarget）。
func (s CredentialSpec) EffectiveService() string {
	if v := strings.TrimSpace(s.Service); v != "" {
		return v
	}
	return strings.TrimSpace(s.WindowsTarget)
}

// EffectiveAccount 返回规范化的 Account/UserName。
func (s CredentialSpec) EffectiveAccount() string {
	return strings.TrimSpace(s.Account)
}

// EffectiveWindowsTarget 返回 Windows Credential Manager 的 TargetName。
func (s CredentialSpec) EffectiveWindowsTarget() string {
	if v := strings.TrimSpace(s.WindowsTarget); v != "" {
		return v
	}
	return strings.TrimSpace(s.Service)
}

// DisplayLabel 返回日志/UI 友好的定位描述（不含密钥内容）。
func (s CredentialSpec) DisplayLabel() string {
	svc := s.EffectiveService()
	acct := s.EffectiveAccount()
	if svc != "" && acct != "" {
		return fmt.Sprintf("%s (%s)", svc, acct)
	}
	if svc != "" {
		return svc
	}
	return s.EffectiveWindowsTarget()
}

// TargetNofileSoftLimit 计算 Unix 进程 RLIMIT_NOFILE 软上限提升目标（目标 4096，且不超过硬上限）。
func TargetNofileSoftLimit(cur, max uint64) uint64 {
	const desired uint64 = 4096
	target := desired
	if max > 0 && max < target {
		target = max
	}
	if target <= cur {
		return cur
	}
	return target
}
