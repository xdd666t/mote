package proxy

import (
	"encoding/json"
	"net"
	"strings"

	"mote/backend/internal/feature/aihub/model"
)

func (s *Service) MaterializeBindingLocked(st *model.PersistedHubStateV4, cfg model.ProxyBindingConfig) model.ResolvedProxySpec {
	base := model.ResolvedProxySpec{
		Mode:            model.ProxyModeInherit,
		Label:           "继承系统代理",
		ExpectedCountry: NormalizeCountryCode(cfg.ExpectedCountry),
		BypassList:      strings.TrimSpace(cfg.BypassList),
		FailClosed:      cfg.FailClosed,
		StrictDNSGuard:  cfg.StrictDNSGuard,
		WebRTCLeakGuard: cfg.WebRTCGuardEnabled(),
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Mode)) {
	case model.ProxyModeDirect:
		base.Mode = model.ProxyModeDirect
		base.Label = "强制直连"
		return base
	case model.ProxyModeProfile:
		if p, ok := s.findProfileLocked(st, strings.TrimSpace(cfg.ProfileID)); ok {
			base.Mode = model.ProxyModeCustom
			base.ProfileID = p.ID
			base.Label = p.Name
			base.Scheme = p.Scheme
			base.Host = p.Host
			base.Port = p.Port
			base.Username = p.Username
			base.Password = s.env.OpenSecret(p.PasswordSealed)
			if base.ExpectedCountry == "" {
				base.ExpectedCountry = NormalizeCountryCode(p.ExpectedCountry)
			}
			if base.BypassList == "" {
				base.BypassList = strings.TrimSpace(p.BypassList)
			}
			return base
		}
		if cfg.FailClosed && strings.TrimSpace(cfg.ProfileID) != "" {
			base.Mode = model.ProxyModeProfile
			base.ProfileID = strings.TrimSpace(cfg.ProfileID)
			base.Label = "缺失代理档案"
		}
		return base
	case model.ProxyModeCustom:
		raw := strings.TrimSpace(cfg.CustomURL)
		if parsed, err := ParseAddress(raw); err == nil {
			base.Mode = model.ProxyModeCustom
			base.Label = model.FormatRedactedProxyEndpoint(parsed.Scheme, parsed.Host, parsed.Port, "", false)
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
				if json.Unmarshal([]byte(s.env.OpenSecret(cfg.CustomAuthSealed)), &authDoc) == nil {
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

func mergeInstanceProxyOverrides(base model.ResolvedProxySpec, instProxy model.ProxyBindingConfig) model.ResolvedProxySpec {
	if instProxy.FailClosed {
		base.FailClosed = true
	}
	if instProxy.ExpectedCountry != "" {
		base.ExpectedCountry = NormalizeCountryCode(instProxy.ExpectedCountry)
	}
	if instProxy.BypassList != "" {
		base.BypassList = strings.TrimSpace(instProxy.BypassList)
	}
	if instProxy.StrictDNSGuard {
		base.StrictDNSGuard = true
	}
	base.WebRTCLeakGuard = instProxy.WebRTCGuardEnabled()
	return base
}

// resolveEffectiveProxyForAccount 解析某账号在后台请求（刷新/查额/签到/唤醒）应使用的同源代理：
// 优先级：账号显式代理 > 绑定该账号的实例显式代理 > 平台默认代理 > 继承系统代理。
func (s *Service) ResolveEffectiveForAccount(platformID, accountID string) model.ResolvedProxySpec {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	accID := strings.TrimSpace(accountID)
	var out model.ResolvedProxySpec
	s.repo.Read(func(st *model.PersistedHubStateV4) {
		out = s.resolveEffectiveForAccountLocked(st, plat, accID)
	})
	return out
}

func (s *Service) resolveEffectiveForAccountLocked(st *model.PersistedHubStateV4, plat, accID string) model.ResolvedProxySpec {

	if accID != "" {
		if bind, ok := st.AccountProxyBindings[plat+":"+accID]; ok {
			if bind.Mode != "" && bind.Mode != model.ProxyModeInherit {
				return s.MaterializeBindingLocked(st, bind)
			}
		}
		var fallbackInst *model.ManagedInstance
		for i := range st.Instances {
			inst := &st.Instances[i]
			if inst.Platform != plat || strings.TrimSpace(inst.BindAccountID) != accID {
				continue
			}
			m := strings.ToLower(strings.TrimSpace(inst.Proxy.Mode))
			if m == model.ProxyModeProfile || m == model.ProxyModeCustom || m == model.ProxyModeDirect {
				if inst.Running {
					return s.MaterializeBindingLocked(st, inst.Proxy)
				}
				if fallbackInst == nil {
					fallbackInst = inst
				}
			}
		}
		if fallbackInst != nil {
			return s.MaterializeBindingLocked(st, fallbackInst.Proxy)
		}
	}
	if platDef, ok := st.PlatformDefaultProxies[plat]; ok && platDef.Mode != "" && platDef.Mode != model.ProxyModeInherit {
		return s.MaterializeBindingLocked(st, platDef)
	}
	return model.ResolvedProxySpec{Mode: model.ProxyModeInherit, Label: "继承系统代理", WebRTCLeakGuard: true}
}

// ResolveEffectiveForInstance 解析某多开实例最终生效的代理策略。
func (s *Service) ResolveEffectiveForInstance(inst model.ManagedInstance) model.ResolvedProxySpec {
	var out model.ResolvedProxySpec
	s.repo.Read(func(st *model.PersistedHubStateV4) {
		mode := NormalizeMode(inst.Proxy.Mode, true)
		if mode != model.ProxyModeAccount {
			if mode == model.ProxyModeInherit {
				if platDef, ok := st.PlatformDefaultProxies[inst.Platform]; ok && platDef.Mode != "" && platDef.Mode != model.ProxyModeInherit {
					out = mergeInstanceProxyOverrides(s.MaterializeBindingLocked(st, platDef), inst.Proxy)
					return
				}
			}
			out = s.MaterializeBindingLocked(st, inst.Proxy)
			return
		}
		if accID := strings.TrimSpace(inst.BindAccountID); accID != "" {
			if bind, ok := st.AccountProxyBindings[inst.Platform+":"+accID]; ok && bind.Mode != "" && bind.Mode != model.ProxyModeInherit {
				out = mergeInstanceProxyOverrides(s.MaterializeBindingLocked(st, bind), inst.Proxy)
				return
			}
		}
		if platDef, ok := st.PlatformDefaultProxies[inst.Platform]; ok && platDef.Mode != "" && platDef.Mode != model.ProxyModeInherit {
			out = mergeInstanceProxyOverrides(s.MaterializeBindingLocked(st, platDef), inst.Proxy)
			return
		}
		out = model.ResolvedProxySpec{
			Mode:            model.ProxyModeInherit,
			Label:           "继承系统代理",
			ExpectedCountry: NormalizeCountryCode(inst.Proxy.ExpectedCountry),
			BypassList:      strings.TrimSpace(inst.Proxy.BypassList),
			FailClosed:      inst.Proxy.FailClosed,
			StrictDNSGuard:  inst.Proxy.StrictDNSGuard,
			WebRTCLeakGuard: inst.Proxy.WebRTCGuardEnabled(),
		}
	})
	return out
}

func IsLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" || h == "localhost" || h == "127.0.0.1" || h == "::1" {
		return true
	}
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() {
		return true
	}
	return false
}

func (s *Service) EnsureBridge(instanceID string, upstream model.ResolvedProxySpec) (string, error) {
	if s == nil || s.Bridges == nil {
		return "", nil
	}
	return s.Bridges.EnsureBridge(instanceID, upstream)
}

func (s *Service) StopBridge(instanceID string) {
	if s == nil || s.Bridges == nil {
		return
	}
	s.Bridges.Stop(instanceID)
}

func (s *Service) ActiveBridgeAddr(instanceID string) string {
	if s == nil || s.Bridges == nil {
		return ""
	}
	return s.Bridges.ActiveAddr(instanceID)
}

// BuildLaunchArtifacts 根据最终解析代理与本地回环桥地址，构造客户端 CLI 参数、全量大小写环境变量与需剔除的宿主代理键。
func BuildLaunchArtifacts(spec model.ResolvedProxySpec, bridgeURL string) (cliFlags []string, extraEnv []string, removeEnv []string) {
	allProxyEnvKeys := []string{
		"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY",
		"http_proxy", "https_proxy", "all_proxy", "no_proxy",
	}
	switch spec.Mode {
	case model.ProxyModeDirect:
		return []string{"--no-proxy-server"}, nil, allProxyEnvKeys
	case model.ProxyModeCustom:
		effectiveURL := strings.TrimSpace(bridgeURL)
		if effectiveURL == "" {
			effectiveURL = spec.RawURL()
		}
		if effectiveURL == "" {
			return nil, nil, nil
		}
		bypass := model.NonEmptyOr(spec.BypassList, "localhost,127.0.0.1,::1,.local")
		chromiumBypass := strings.ReplaceAll(bypass, ",", ";")
		if !strings.Contains(chromiumBypass, "<-loopback>") {
			chromiumBypass = "<-loopback>;" + chromiumBypass
		}
		cliFlags = append(cliFlags,
			"--proxy-server="+effectiveURL,
			"--proxy-bypass-list="+chromiumBypass,
		)
		if spec.WebRTCLeakGuard {
			cliFlags = append(cliFlags, "--force-webrtc-ip-handling-policy=disable_non_proxied_udp")
		}
		if spec.StrictDNSGuard {
			cliFlags = append(cliFlags, "--host-resolver-rules=MAP * ~NOTFOUND , EXCLUDE 127.0.0.1 , EXCLUDE localhost")
		}
		extraEnv = []string{
			"HTTP_PROXY=" + effectiveURL,
			"HTTPS_PROXY=" + effectiveURL,
			"ALL_PROXY=" + effectiveURL,
			"NO_PROXY=" + bypass,
			"http_proxy=" + effectiveURL,
			"https_proxy=" + effectiveURL,
			"all_proxy=" + effectiveURL,
			"no_proxy=" + bypass,
		}
		return cliFlags, extraEnv, allProxyEnvKeys
	default:
		return nil, nil, nil
	}
}
