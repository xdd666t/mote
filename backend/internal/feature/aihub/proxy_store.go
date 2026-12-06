package aihub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type parsedProxySpec struct {
	Scheme   string
	Host     string
	Port     int
	Username string
	Password string
}

func normalizeProxyScheme(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "http":
		return "http", nil
	case "https":
		return "https", nil
	case "socks5":
		return "socks5", nil
	case "socks5h":
		return "socks5h", nil
	default:
		return "", fmt.Errorf("不支持的代理协议 %q（仅支持 http / https / socks5 / socks5h）", raw)
	}
}

func parsePortInt(portStr, scheme string) int {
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

// parseProxyAddress 解析标准代理 URI（支持 http/https/socks5/socks5h 及 host:port 简写）。
func parseProxyAddress(raw string) (parsedProxySpec, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return parsedProxySpec{}, errors.New("代理地址不能为空")
	}
	if strings.ContainsAny(trimmed, " \t\r\n") {
		return parsedProxySpec{}, errors.New("代理地址不能包含空格或换行符")
	}
	if !strings.Contains(trimmed, "://") {
		trimmed = "http://" + trimmed
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return parsedProxySpec{}, fmt.Errorf("代理地址格式非法: %w", err)
	}
	scheme, err := normalizeProxyScheme(u.Scheme)
	if err != nil {
		return parsedProxySpec{}, err
	}
	host := strings.TrimSpace(u.Hostname())
	if host == "" {
		return parsedProxySpec{}, errors.New("代理主机不能为空")
	}
	portStr := strings.TrimSpace(u.Port())
	if portStr == "" {
		return parsedProxySpec{}, errors.New("代理端口不能为空（请填写 host:port）")
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return parsedProxySpec{}, fmt.Errorf("代理端口超出有效范围 (1-65535): %s", portStr)
	}
	var user, pass string
	if u.User != nil {
		user = u.User.Username()
		pass, _ = u.User.Password()
	}
	return parsedProxySpec{
		Scheme:   scheme,
		Host:     host,
		Port:     port,
		Username: user,
		Password: pass,
	}, nil
}

func normalizeCountryCode(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if len(s) > 8 {
		s = s[:8]
	}
	return s
}

func normalizeProxyMode(raw string, allowAccount bool) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case ProxyModeAccount:
		if allowAccount {
			return ProxyModeAccount
		}
		return ProxyModeInherit
	case ProxyModeDirect:
		return ProxyModeDirect
	case ProxyModeProfile:
		return ProxyModeProfile
	case ProxyModeCustom:
		return ProxyModeCustom
	case ProxyModeInherit, "":
		if allowAccount {
			return ProxyModeAccount
		}
		return ProxyModeInherit
	default:
		if allowAccount {
			return ProxyModeAccount
		}
		return ProxyModeInherit
	}
}

// sanitizeAndSealProxyBinding 校验并加密自定义代理中的账密，确保落库与对外零明文泄漏。
func (r *Runtime) sanitizeAndSealProxyBinding(in ProxyBindingConfig, prev *ProxyBindingConfig, allowAccount bool) (ProxyBindingConfig, error) {
	mode := normalizeProxyMode(in.Mode, allowAccount)
	out := ProxyBindingConfig{
		Mode:            mode,
		ProfileID:       strings.TrimSpace(in.ProfileID),
		ExpectedCountry: normalizeCountryCode(in.ExpectedCountry),
		BypassList:      strings.TrimSpace(in.BypassList),
		FailClosed:      in.FailClosed,
		StrictDNSGuard:  in.StrictDNSGuard,
		WebRTCLeakGuard: in.WebRTCLeakGuard,
	}
	if mode != ProxyModeProfile {
		out.ProfileID = ""
	}
	if mode != ProxyModeCustom {
		return out, nil
	}
	raw := strings.TrimSpace(in.CustomURL)
	if raw == "" && prev != nil && prev.Mode == ProxyModeCustom && prev.CustomURLRedacted != "" {
		out.CustomURL = prev.CustomURL
		out.CustomAuthSealed = prev.CustomAuthSealed
		out.CustomURLRedacted = prev.CustomURLRedacted
		return out, nil
	}
	if raw == "" {
		return ProxyBindingConfig{}, errors.New("自定义代理地址不能为空")
	}
	// 若前端原样回传脱敏占位串（含 ***），则沿用既有密文凭据
	if prev != nil && prev.CustomURLRedacted != "" && raw == prev.CustomURLRedacted {
		out.CustomURL = prev.CustomURL
		out.CustomAuthSealed = prev.CustomAuthSealed
		out.CustomURLRedacted = prev.CustomURLRedacted
		return out, nil
	}
	parsed, err := parseProxyAddress(raw)
	if err != nil {
		return ProxyBindingConfig{}, err
	}
	hostOnly := fmt.Sprintf("%s://%s:%d", parsed.Scheme, formatHostForURL(parsed.Host), parsed.Port)
	out.CustomURL = hostOnly
	out.CustomURLRedacted = formatRedactedProxyEndpoint(parsed.Scheme, parsed.Host, parsed.Port, parsed.Username, parsed.Password != "")
	if parsed.Username != "" || parsed.Password != "" {
		authRaw, _ := json.Marshal(map[string]string{"u": parsed.Username, "p": parsed.Password})
		sealed, sErr := r.sealSecret(string(authRaw))
		if sErr != nil {
			return ProxyBindingConfig{}, fmt.Errorf("加密自定义代理凭据失败: %w", sErr)
		}
		out.CustomAuthSealed = sealed
	}
	return out, nil
}

// ListProxyProfiles 返回全部已脱敏的代理池节点。
func (r *Runtime) ListProxyProfiles() []ProxyProfileView {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]ProxyProfileView, 0, len(r.state.ProxyProfiles))
	for _, p := range r.state.ProxyProfiles {
		out = append(out, p.toView())
	}
	return out
}

// UpsertProxyProfile 新建或更新代理池节点，密码使用 SecretVault 密文持久化。
func (r *Runtime) UpsertProxyProfile(ctx context.Context, in ProxyProfileInput) (HubSnapshot, ProxyProfileView, error) {
	name := strings.TrimSpace(in.Name)
	var parsed parsedProxySpec
	var err error
	if strings.TrimSpace(in.RawURL) != "" {
		parsed, err = parseProxyAddress(in.RawURL)
		if err != nil {
			return r.Snapshot(), ProxyProfileView{}, err
		}
		if strings.TrimSpace(in.Username) != "" {
			parsed.Username = strings.TrimSpace(in.Username)
		}
		if strings.TrimSpace(in.Password) != "" {
			parsed.Password = in.Password
		}
	} else {
		scheme, sErr := normalizeProxyScheme(in.Scheme)
		if sErr != nil {
			return r.Snapshot(), ProxyProfileView{}, sErr
		}
		host := strings.TrimSpace(in.Host)
		if host == "" || strings.ContainsAny(host, " \t\r\n/") {
			return r.Snapshot(), ProxyProfileView{}, errors.New("代理主机名不能为空且不能包含空格或斜杠")
		}
		if in.Port < 1 || in.Port > 65535 {
			return r.Snapshot(), ProxyProfileView{}, errors.New("代理端口必须位于 1-65535 之间")
		}
		parsed = parsedProxySpec{
			Scheme:   scheme,
			Host:     host,
			Port:     in.Port,
			Username: strings.TrimSpace(in.Username),
			Password: in.Password,
		}
	}
	if name == "" {
		name = fmt.Sprintf("%s:%d", parsed.Host, parsed.Port)
	}
	var sealedPwd string
	if parsed.Password != "" {
		sealedPwd, err = r.sealSecret(parsed.Password)
		if err != nil {
			return r.Snapshot(), ProxyProfileView{}, fmt.Errorf("加密代理密码失败: %w", err)
		}
	}

	now := time.Now().UnixMilli()
	var saved storedProxyProfile
	r.mu.Lock()
	if strings.TrimSpace(in.ID) != "" {
		idx := -1
		for i := range r.state.ProxyProfiles {
			if r.state.ProxyProfiles[i].ID == in.ID {
				idx = i
				break
			}
		}
		if idx < 0 {
			r.mu.Unlock()
			return r.Snapshot(), ProxyProfileView{}, fmt.Errorf("未找到代理档案: %s", in.ID)
		}
		cur := &r.state.ProxyProfiles[idx]
		cur.Name = name
		cur.Scheme = parsed.Scheme
		cur.Host = parsed.Host
		cur.Port = parsed.Port
		cur.Username = parsed.Username
		if in.ClearPassword {
			cur.PasswordSealed = ""
		} else if sealedPwd != "" {
			cur.PasswordSealed = sealedPwd
		}
		cur.ExpectedCountry = normalizeCountryCode(in.ExpectedCountry)
		cur.BypassList = strings.TrimSpace(in.BypassList)
		cur.Notes = strings.TrimSpace(in.Notes)
		cur.UpdatedAt = now
		saved = *cur
	} else {
		saved = storedProxyProfile{
			ID:              "px_" + randomHex(5),
			Name:            name,
			Scheme:          parsed.Scheme,
			Host:            parsed.Host,
			Port:            parsed.Port,
			Username:        parsed.Username,
			PasswordSealed:  sealedPwd,
			ExpectedCountry: normalizeCountryCode(in.ExpectedCountry),
			BypassList:      strings.TrimSpace(in.BypassList),
			Notes:           strings.TrimSpace(in.Notes),
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		r.state.ProxyProfiles = append(r.state.ProxyProfiles, saved)
	}
	err = r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), ProxyProfileView{}, err
	}
	r.invalidateProxyTransportPool()
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, saved.toView(), nil
}

// DeleteProxyProfile 删除代理池节点，并自动将引用它的账号/平台/实例回退至默认模式。
func (r *Runtime) DeleteProxyProfile(ctx context.Context, profileID string) (HubSnapshot, error) {
	id := strings.TrimSpace(profileID)
	if id == "" {
		return r.Snapshot(), errors.New("代理档案 ID 不能为空")
	}
	r.mu.Lock()
	idx := -1
	for i := range r.state.ProxyProfiles {
		if r.state.ProxyProfiles[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		r.mu.Unlock()
		return r.Snapshot(), fmt.Errorf("未找到代理档案: %s", id)
	}
	r.state.ProxyProfiles = append(r.state.ProxyProfiles[:idx], r.state.ProxyProfiles[idx+1:]...)
	for k, bind := range r.state.AccountProxyBindings {
		if bind.ProfileID == id {
			delete(r.state.AccountProxyBindings, k)
		}
	}
	for plat, bind := range r.state.PlatformDefaultProxies {
		if bind.ProfileID == id {
			delete(r.state.PlatformDefaultProxies, plat)
		}
	}
	for i := range r.state.Instances {
		if r.state.Instances[i].Proxy.ProfileID == id {
			r.state.Instances[i].Proxy.Mode = ProxyModeAccount
			r.state.Instances[i].Proxy.ProfileID = ""
		}
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	r.invalidateProxyTransportPool()
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

// SetAccountProxyBinding 为指定账号绑定或清除专属代理策略（同时作用于后台请求与默认多开实例）。
func (r *Runtime) SetAccountProxyBinding(ctx context.Context, platformID, accountID string, cfg ProxyBindingConfig) (HubSnapshot, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	accID := strings.TrimSpace(accountID)
	if !isValidPlatform(plat) || accID == "" {
		return r.Snapshot(), errors.New("平台或账号 ID 不能为空")
	}
	key := plat + ":" + accID
	r.mu.Lock()
	var prev *ProxyBindingConfig
	if existing, ok := r.state.AccountProxyBindings[key]; ok {
		cp := existing
		prev = &cp
	}
	cleaned, err := r.sanitizeAndSealProxyBinding(cfg, prev, false)
	if err != nil {
		r.mu.Unlock()
		return r.Snapshot(), err
	}
	if cleaned.Mode == ProxyModeInherit && cleaned.ExpectedCountry == "" && !cleaned.FailClosed {
		delete(r.state.AccountProxyBindings, key)
	} else {
		if r.state.AccountProxyBindings == nil {
			r.state.AccountProxyBindings = make(map[string]ProxyBindingConfig)
		}
		r.state.AccountProxyBindings[key] = cleaned
	}
	err = r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	r.invalidateProxyTransportPool()
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

// SetPlatformDefaultProxy 为指定平台设置默认代理策略。
func (r *Runtime) SetPlatformDefaultProxy(ctx context.Context, platformID string, cfg ProxyBindingConfig) (HubSnapshot, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	if !isValidPlatform(plat) {
		return r.Snapshot(), fmt.Errorf("不支持的平台: %s", platformID)
	}
	r.mu.Lock()
	var prev *ProxyBindingConfig
	if existing, ok := r.state.PlatformDefaultProxies[plat]; ok {
		cp := existing
		prev = &cp
	}
	cleaned, err := r.sanitizeAndSealProxyBinding(cfg, prev, false)
	if err != nil {
		r.mu.Unlock()
		return r.Snapshot(), err
	}
	if cleaned.Mode == ProxyModeInherit && cleaned.ExpectedCountry == "" && !cleaned.FailClosed {
		delete(r.state.PlatformDefaultProxies, plat)
	} else {
		if r.state.PlatformDefaultProxies == nil {
			r.state.PlatformDefaultProxies = make(map[string]ProxyBindingConfig)
		}
		r.state.PlatformDefaultProxies[plat] = cleaned
	}
	err = r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	r.invalidateProxyTransportPool()
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

func (r *Runtime) findProxyProfileLocked(id string) (storedProxyProfile, bool) {
	for _, p := range r.state.ProxyProfiles {
		if p.ID == id {
			return p, true
		}
	}
	return storedProxyProfile{}, false
}

func normalizeProxyAndFingerprintStateV4(s *persistedHubStateV4) {
	if s.ProxyProfiles == nil {
		s.ProxyProfiles = make([]storedProxyProfile, 0)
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

func (r *Runtime) projectIsolationViewsLocked() (
	[]ProxyProfileView,
	[]DeviceFingerprintProfile,
	map[string]ProxyBindingConfig,
	map[string]string,
	map[string]ProxyBindingConfig,
) {
	proxies := make([]ProxyProfileView, 0, len(r.state.ProxyProfiles))
	for _, p := range r.state.ProxyProfiles {
		proxies = append(proxies, p.toView())
	}
	fps := make([]DeviceFingerprintProfile, len(r.state.FingerprintProfiles))
	copy(fps, r.state.FingerprintProfiles)
	accProxies := make(map[string]ProxyBindingConfig, len(r.state.AccountProxyBindings))
	for k, v := range r.state.AccountProxyBindings {
		accProxies[k] = v.publicCopy()
	}
	accFPs := make(map[string]string, len(r.state.AccountFingerprintBindings))
	for k, v := range r.state.AccountFingerprintBindings {
		accFPs[k] = v
	}
	platProxies := make(map[string]ProxyBindingConfig, len(r.state.PlatformDefaultProxies))
	for k, v := range r.state.PlatformDefaultProxies {
		platProxies[k] = v.publicCopy()
	}
	return proxies, fps, accProxies, accFPs, platProxies
}
