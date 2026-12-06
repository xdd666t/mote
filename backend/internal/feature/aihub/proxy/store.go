package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"mote/backend/internal/feature/aihub/model"
)

type ParsedAddress struct {
	Scheme   string
	Host     string
	Port     int
	Username string
	Password string
}

func NormalizeScheme(raw string) (string, error) {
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

// ParseAddress 解析标准代理 URI（支持 http/https/socks5/socks5h 及 host:port 简写）。
func ParseAddress(raw string) (ParsedAddress, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ParsedAddress{}, errors.New("代理地址不能为空")
	}
	if strings.ContainsAny(trimmed, " \t\r\n") {
		return ParsedAddress{}, errors.New("代理地址不能包含空格或换行符")
	}
	if !strings.Contains(trimmed, "://") {
		trimmed = "http://" + trimmed
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return ParsedAddress{}, fmt.Errorf("代理地址格式非法: %w", err)
	}
	scheme, err := NormalizeScheme(u.Scheme)
	if err != nil {
		return ParsedAddress{}, err
	}
	host := strings.TrimSpace(u.Hostname())
	if host == "" {
		return ParsedAddress{}, errors.New("代理主机不能为空")
	}
	portStr := strings.TrimSpace(u.Port())
	if portStr == "" {
		return ParsedAddress{}, errors.New("代理端口不能为空（请填写 host:port）")
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return ParsedAddress{}, fmt.Errorf("代理端口超出有效范围 (1-65535): %s", portStr)
	}
	var user, pass string
	if u.User != nil {
		user = u.User.Username()
		pass, _ = u.User.Password()
	}
	return ParsedAddress{
		Scheme:   scheme,
		Host:     host,
		Port:     port,
		Username: user,
		Password: pass,
	}, nil
}

func NormalizeCountryCode(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if len(s) > 8 {
		s = s[:8]
	}
	return s
}

func NormalizeMode(raw string, allowAccount bool) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case model.ProxyModeAccount:
		if allowAccount {
			return model.ProxyModeAccount
		}
		return model.ProxyModeInherit
	case model.ProxyModeDirect:
		return model.ProxyModeDirect
	case model.ProxyModeProfile:
		return model.ProxyModeProfile
	case model.ProxyModeCustom:
		return model.ProxyModeCustom
	case model.ProxyModeInherit, "":
		if allowAccount {
			return model.ProxyModeAccount
		}
		return model.ProxyModeInherit
	default:
		if allowAccount {
			return model.ProxyModeAccount
		}
		return model.ProxyModeInherit
	}
}

// sanitizeAndSealProxyBinding 校验并加密自定义代理中的账密，确保落库与对外零明文泄漏。
func (s *Service) SanitizeAndSealBinding(in model.ProxyBindingConfig, prev *model.ProxyBindingConfig, allowAccount bool) (model.ProxyBindingConfig, error) {
	mode := NormalizeMode(in.Mode, allowAccount)
	out := model.ProxyBindingConfig{
		Mode:            mode,
		ProfileID:       strings.TrimSpace(in.ProfileID),
		ExpectedCountry: NormalizeCountryCode(in.ExpectedCountry),
		BypassList:      strings.TrimSpace(in.BypassList),
		FailClosed:      in.FailClosed,
		StrictDNSGuard:  in.StrictDNSGuard,
		WebRTCLeakGuard: in.WebRTCLeakGuard,
	}
	if mode != model.ProxyModeProfile {
		out.ProfileID = ""
	}
	if mode != model.ProxyModeCustom {
		return out, nil
	}
	raw := strings.TrimSpace(in.CustomURL)
	if raw == "" && prev != nil && prev.Mode == model.ProxyModeCustom && prev.CustomURLRedacted != "" {
		out.CustomURL = prev.CustomURL
		out.CustomAuthSealed = prev.CustomAuthSealed
		out.CustomURLRedacted = prev.CustomURLRedacted
		return out, nil
	}
	if raw == "" {
		return model.ProxyBindingConfig{}, errors.New("自定义代理地址不能为空")
	}
	// 若前端原样回传脱敏占位串（含 ***），则沿用既有密文凭据
	if prev != nil && prev.CustomURLRedacted != "" && raw == prev.CustomURLRedacted {
		out.CustomURL = prev.CustomURL
		out.CustomAuthSealed = prev.CustomAuthSealed
		out.CustomURLRedacted = prev.CustomURLRedacted
		return out, nil
	}
	parsed, err := ParseAddress(raw)
	if err != nil {
		return model.ProxyBindingConfig{}, err
	}
	hostOnly := fmt.Sprintf("%s://%s:%d", parsed.Scheme, model.FormatHostForURL(parsed.Host), parsed.Port)
	out.CustomURL = hostOnly
	out.CustomURLRedacted = model.FormatRedactedProxyEndpoint(parsed.Scheme, parsed.Host, parsed.Port, parsed.Username, parsed.Password != "")
	if parsed.Username != "" || parsed.Password != "" {
		authRaw, _ := json.Marshal(map[string]string{"u": parsed.Username, "p": parsed.Password})
		sealed, sErr := s.env.SealSecret(string(authRaw))
		if sErr != nil {
			return model.ProxyBindingConfig{}, fmt.Errorf("加密自定义代理凭据失败: %w", sErr)
		}
		out.CustomAuthSealed = sealed
	}
	return out, nil
}

// ListProfiles 返回所有脱敏后的代理档案。
func (s *Service) ListProfiles() []model.ProxyProfileView {
	var out []model.ProxyProfileView
	s.repo.Read(func(st *model.PersistedHubStateV4) {
		out = make([]model.ProxyProfileView, 0, len(st.ProxyProfiles))
		for _, p := range st.ProxyProfiles {
			out = append(out, p.ToView())
		}
	})
	return out
}

// UpsertProfile 新增或更新代理池档案（凭据经 Vault 密文落库）。
func (s *Service) UpsertProfile(ctx context.Context, in model.ProxyProfileInput) (model.ProxyProfileView, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return model.ProxyProfileView{}, errors.New("代理档案名称不能为空")
	}
	var scheme, host, username, password string
	var port int
	passwordProvided := false
	if strings.TrimSpace(in.RawURL) != "" {
		parsed, err := ParseAddress(in.RawURL)
		if err != nil {
			return model.ProxyProfileView{}, err
		}
		scheme, host, port = parsed.Scheme, parsed.Host, parsed.Port
		username, password = parsed.Username, parsed.Password
		if password != "" {
			passwordProvided = true
		}
	} else {
		sc, err := NormalizeScheme(in.Scheme)
		if err != nil {
			return model.ProxyProfileView{}, err
		}
		scheme = sc
		host = strings.TrimSpace(in.Host)
		if host == "" {
			return model.ProxyProfileView{}, errors.New("代理主机地址不能为空")
		}
		if in.Port < 1 || in.Port > 65535 {
			return model.ProxyProfileView{}, errors.New("代理端口必须在 1~65535 之间")
		}
		port = in.Port
		username = strings.TrimSpace(in.Username)
		if in.Password != "" {
			password = in.Password
			passwordProvided = true
		}
	}
	if strings.TrimSpace(in.Username) != "" {
		username = strings.TrimSpace(in.Username)
	}
	if in.Password != "" {
		password = in.Password
		passwordProvided = true
	}
	expectedCC := NormalizeCountryCode(in.ExpectedCountry)
	bypass := strings.TrimSpace(in.BypassList)
	notes := strings.TrimSpace(in.Notes)
	now := time.Now().UnixMilli()

	var saved model.StoredProxyProfile
	err := s.repo.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		var existing *model.StoredProxyProfile
		existingIdx := -1
		if strings.TrimSpace(in.ID) != "" {
			for i := range st.ProxyProfiles {
				if st.ProxyProfiles[i].ID == strings.TrimSpace(in.ID) {
					existing = &st.ProxyProfiles[i]
					existingIdx = i
					break
				}
			}
		}
		var pwdSealed string
		if in.ClearPassword {
			pwdSealed = ""
		} else if passwordProvided {
			sealed, err := s.env.SealSecret(password)
			if err != nil {
				return false, fmt.Errorf("加密保存代理密码失败: %w", err)
			}
			pwdSealed = sealed
		} else if existing != nil {
			pwdSealed = existing.PasswordSealed
		}
		if existing != nil {
			existing.Name = name
			existing.Scheme = scheme
			existing.Host = host
			existing.Port = port
			existing.Username = username
			existing.PasswordSealed = pwdSealed
			existing.ExpectedCountry = expectedCC
			existing.BypassList = bypass
			existing.Notes = notes
			existing.UpdatedAt = now
			saved = st.ProxyProfiles[existingIdx]
		} else {
			saved = model.StoredProxyProfile{
				ID: "proxy_" + model.RandomHex(5), Name: name, Scheme: scheme,
				Host: host, Port: port, Username: username, PasswordSealed: pwdSealed,
				ExpectedCountry: expectedCC, BypassList: bypass, Notes: notes,
				CreatedAt: now, UpdatedAt: now,
			}
			st.ProxyProfiles = append(st.ProxyProfiles, saved)
		}
		return true, nil
	})
	if err != nil {
		return model.ProxyProfileView{}, err
	}
	s.InvalidatePool()
	return saved.ToView(), nil
}

// DeleteProfile 删除代理档案并解绑引用。
func (s *Service) DeleteProfile(ctx context.Context, profileID string) error {
	id := strings.TrimSpace(profileID)
	if id == "" {
		return errors.New("缺少代理档案 ID")
	}
	err := s.repo.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		idx := -1
		for i := range st.ProxyProfiles {
			if st.ProxyProfiles[i].ID == id {
				idx = i
				break
			}
		}
		if idx < 0 {
			return false, fmt.Errorf("未找到代理档案: %s", id)
		}
		st.ProxyProfiles = append(st.ProxyProfiles[:idx], st.ProxyProfiles[idx+1:]...)
		for k, bind := range st.AccountProxyBindings {
			if bind.Mode == model.ProxyModeProfile && bind.ProfileID == id {
				delete(st.AccountProxyBindings, k)
			}
		}
		for k, bind := range st.PlatformDefaultProxies {
			if bind.Mode == model.ProxyModeProfile && bind.ProfileID == id {
				delete(st.PlatformDefaultProxies, k)
			}
		}
		for i := range st.Instances {
			if st.Instances[i].Proxy.Mode == model.ProxyModeProfile && st.Instances[i].Proxy.ProfileID == id {
				st.Instances[i].Proxy.ProfileID = ""
				if !st.Instances[i].Proxy.FailClosed {
					st.Instances[i].Proxy.Mode = model.ProxyModeAccount
				}
			}
		}
		return true, nil
	})
	if err != nil {
		return err
	}
	s.InvalidatePool()
	return nil
}

func (s *Service) SetAccountBinding(ctx context.Context, platformID, accountID string, in model.ProxyBindingConfig) error {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	accID := strings.TrimSpace(accountID)
	if plat == "" || accID == "" {
		return errors.New("缺少平台或账号 ID")
	}
	key := plat + ":" + accID
	err := s.repo.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		if st.AccountProxyBindings == nil {
			st.AccountProxyBindings = make(map[string]model.ProxyBindingConfig)
		}
		var prev *model.ProxyBindingConfig
		if existing, ok := st.AccountProxyBindings[key]; ok {
			cp := existing
			prev = &cp
		}
		clean, err := s.SanitizeAndSealBinding(in, prev, false)
		if err != nil {
			return false, err
		}
		if clean.Mode == model.ProxyModeInherit && !clean.FailClosed && !clean.StrictDNSGuard && clean.ExpectedCountry == "" && clean.BypassList == "" {
			delete(st.AccountProxyBindings, key)
		} else {
			st.AccountProxyBindings[key] = clean
		}
		return true, nil
	})
	if err != nil {
		return err
	}
	s.InvalidatePool()
	return nil
}

func (s *Service) SetPlatformDefault(ctx context.Context, platformID string, in model.ProxyBindingConfig) error {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	if plat == "" {
		return errors.New("缺少平台 ID")
	}
	err := s.repo.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		if st.PlatformDefaultProxies == nil {
			st.PlatformDefaultProxies = make(map[string]model.ProxyBindingConfig)
		}
		var prev *model.ProxyBindingConfig
		if existing, ok := st.PlatformDefaultProxies[plat]; ok {
			cp := existing
			prev = &cp
		}
		clean, err := s.SanitizeAndSealBinding(in, prev, false)
		if err != nil {
			return false, err
		}
		if clean.Mode == model.ProxyModeInherit && !clean.FailClosed && !clean.StrictDNSGuard && clean.ExpectedCountry == "" && clean.BypassList == "" {
			delete(st.PlatformDefaultProxies, plat)
		} else {
			st.PlatformDefaultProxies[plat] = clean
		}
		return true, nil
	})
	if err != nil {
		return err
	}
	s.InvalidatePool()
	return nil
}

func (s *Service) FindProfileLocked(st *model.PersistedHubStateV4, id string) (model.StoredProxyProfile, bool) {
	return s.findProfileLocked(st, id)
}

func (s *Service) findProfileLocked(st *model.PersistedHubStateV4, id string) (model.StoredProxyProfile, bool) {
	for _, p := range st.ProxyProfiles {
		if p.ID == id {
			return p, true
		}
	}
	return model.StoredProxyProfile{}, false
}
