package aihub

import (
	"encoding/json"
	"net"
	"strings"
)

func (r *Runtime) materializeProxyBindingLocked(cfg ProxyBindingConfig) resolvedProxySpec {
	base := resolvedProxySpec{
		Mode:            ProxyModeInherit,
		Label:           "继承系统代理",
		ExpectedCountry: normalizeCountryCode(cfg.ExpectedCountry),
		BypassList:      strings.TrimSpace(cfg.BypassList),
		FailClosed:      cfg.FailClosed,
		StrictDNSGuard:  cfg.StrictDNSGuard,
		WebRTCLeakGuard: cfg.webrtcGuardEnabled(),
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Mode)) {
	case ProxyModeDirect:
		base.Mode = ProxyModeDirect
		base.Label = "强制直连"
		return base
	case ProxyModeProfile:
		if p, ok := r.findProxyProfileLocked(strings.TrimSpace(cfg.ProfileID)); ok {
			base.Mode = ProxyModeCustom
			base.ProfileID = p.ID
			base.Label = p.Name
			base.Scheme = p.Scheme
			base.Host = p.Host
			base.Port = p.Port
			base.Username = p.Username
			base.Password = r.openSecret(p.PasswordSealed)
			if base.ExpectedCountry == "" {
				base.ExpectedCountry = normalizeCountryCode(p.ExpectedCountry)
			}
			if base.BypassList == "" {
				base.BypassList = strings.TrimSpace(p.BypassList)
			}
			return base
		}
		if cfg.FailClosed && strings.TrimSpace(cfg.ProfileID) != "" {
			base.Mode = ProxyModeProfile
			base.ProfileID = strings.TrimSpace(cfg.ProfileID)
			base.Label = "缺失代理档案"
		}
		return base
	case ProxyModeCustom:
		raw := strings.TrimSpace(cfg.CustomURL)
		if parsed, err := parseProxyAddress(raw); err == nil {
			base.Mode = ProxyModeCustom
			base.Label = formatRedactedProxyEndpoint(parsed.Scheme, parsed.Host, parsed.Port, "", false)
			base.Scheme = parsed.Scheme
			base.Host = parsed.Host
			base.Port = parsed.Port
			base.Username = parsed.Username
			base.Password = parsed.Password
			if cfg.CustomAuthSealed != "" {
				var authDoc struct {
					U string `json:"u"`
					P string `json:"p"`
				}
				if json.Unmarshal([]byte(r.openSecret(cfg.CustomAuthSealed)), &authDoc) == nil {
					if authDoc.U != "" {
						base.Username = authDoc.U
					}
					if authDoc.P != "" {
						base.Password = authDoc.P
					}
				}
			}
			return base
		}
		return base
	default:
		return base
	}
}

func mergeInstanceProxyOverrides(base resolvedProxySpec, instProxy ProxyBindingConfig) resolvedProxySpec {
	if instProxy.FailClosed {
		base.FailClosed = true
	}
	if instProxy.ExpectedCountry != "" {
		base.ExpectedCountry = normalizeCountryCode(instProxy.ExpectedCountry)
	}
	if instProxy.BypassList != "" {
		base.BypassList = strings.TrimSpace(instProxy.BypassList)
	}
	if instProxy.StrictDNSGuard {
		base.StrictDNSGuard = true
	}
	base.WebRTCLeakGuard = instProxy.webrtcGuardEnabled()
	return base
}

// resolveEffectiveProxyForAccount 解析某账号在后台请求（刷新/查额/签到/唤醒）应使用的同源代理：
// 优先级：账号显式代理 > 绑定该账号的实例显式代理 > 平台默认代理 > 继承系统代理。
func (r *Runtime) resolveEffectiveProxyForAccount(platformID, accountID string) resolvedProxySpec {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	accID := strings.TrimSpace(accountID)
	r.mu.RLock()
	defer r.mu.RUnlock()

	if accID != "" {
		if bind, ok := r.state.AccountProxyBindings[plat+":"+accID]; ok {
			if bind.Mode != "" && bind.Mode != ProxyModeInherit {
				return r.materializeProxyBindingLocked(bind)
			}
		}
		var fallbackInst *ManagedInstance
		for i := range r.state.Instances {
			inst := &r.state.Instances[i]
			if inst.Platform != plat || strings.TrimSpace(inst.BindAccountID) != accID {
				continue
			}
			m := strings.ToLower(strings.TrimSpace(inst.Proxy.Mode))
			if m == ProxyModeProfile || m == ProxyModeCustom || m == ProxyModeDirect {
				if inst.Running {
					return r.materializeProxyBindingLocked(inst.Proxy)
				}
				if fallbackInst == nil {
					fallbackInst = inst
				}
			}
		}
		if fallbackInst != nil {
			return r.materializeProxyBindingLocked(fallbackInst.Proxy)
		}
	}
	if platDef, ok := r.state.PlatformDefaultProxies[plat]; ok && platDef.Mode != "" && platDef.Mode != ProxyModeInherit {
		return r.materializeProxyBindingLocked(platDef)
	}
	return resolvedProxySpec{Mode: ProxyModeInherit, Label: "继承系统代理", WebRTCLeakGuard: true}
}

// resolveEffectiveProxyForInstance 解析某多开实例最终生效的代理策略。
func (r *Runtime) resolveEffectiveProxyForInstance(inst ManagedInstance) resolvedProxySpec {
	r.mu.RLock()
	defer r.mu.RUnlock()

	mode := normalizeProxyMode(inst.Proxy.Mode, true)
	if mode != ProxyModeAccount {
		if mode == ProxyModeInherit {
			if platDef, ok := r.state.PlatformDefaultProxies[inst.Platform]; ok && platDef.Mode != "" && platDef.Mode != ProxyModeInherit {
				return mergeInstanceProxyOverrides(r.materializeProxyBindingLocked(platDef), inst.Proxy)
			}
		}
		return r.materializeProxyBindingLocked(inst.Proxy)
	}

	if accID := strings.TrimSpace(inst.BindAccountID); accID != "" {
		if bind, ok := r.state.AccountProxyBindings[inst.Platform+":"+accID]; ok && bind.Mode != "" && bind.Mode != ProxyModeInherit {
			return mergeInstanceProxyOverrides(r.materializeProxyBindingLocked(bind), inst.Proxy)
		}
	}
	if platDef, ok := r.state.PlatformDefaultProxies[inst.Platform]; ok && platDef.Mode != "" && platDef.Mode != ProxyModeInherit {
		return mergeInstanceProxyOverrides(r.materializeProxyBindingLocked(platDef), inst.Proxy)
	}
	return resolvedProxySpec{
		Mode:            ProxyModeInherit,
		Label:           "继承系统代理",
		ExpectedCountry: normalizeCountryCode(inst.Proxy.ExpectedCountry),
		BypassList:      strings.TrimSpace(inst.Proxy.BypassList),
		FailClosed:      inst.Proxy.FailClosed,
		StrictDNSGuard:  inst.Proxy.StrictDNSGuard,
		WebRTCLeakGuard: inst.Proxy.webrtcGuardEnabled(),
	}
}

func isLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" || h == "localhost" || h == "127.0.0.1" || h == "::1" {
		return true
	}
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() {
		return true
	}
	return false
}
