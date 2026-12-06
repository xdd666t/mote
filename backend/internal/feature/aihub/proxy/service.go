package proxy

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/feature/aihub/hostenv"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/store"
)

type accountProxyCtxKey struct{}

// Service 统一管理代理档案 CRUD、每账号隔离 HTTP Transport 池、多开本地回环桥与连通性探活。
type Service struct {
	repo     *store.Repository
	env      *hostenv.Env
	Pool     *TransportPool
	Bridges  *BridgeManager
	ProbeURL string
}

func NewService(repo *store.Repository, env *hostenv.Env, pool *TransportPool, bridges *BridgeManager) *Service {
	if pool == nil {
		pool = NewTransportPool()
	}
	if bridges == nil {
		bridges = NewBridgeManager()
	}
	return &Service{
		repo:    repo,
		env:     env,
		Pool:    pool,
		Bridges: bridges,
	}
}

func (s *Service) WithAccountProxy(ctx context.Context, platformID, accountID string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, already := ResolvedProxyFromContext(ctx); already {
		return ctx
	}
	spec := s.ResolveEffectiveForAccount(platformID, accountID)
	if spec.Mode == model.ProxyModeInherit {
		return ctx
	}
	return context.WithValue(ctx, accountProxyCtxKey{}, spec)
}

func ResolvedProxyFromContext(ctx context.Context) (model.ResolvedProxySpec, bool) {
	if ctx == nil {
		return model.ResolvedProxySpec{}, false
	}
	spec, ok := ctx.Value(accountProxyCtxKey{}).(model.ResolvedProxySpec)
	return spec, ok
}

// TransportPool 为不同代理档案维护严格隔离的 *http.Transport（独立连接池且禁用跨档案 TLS Session 复用）。
type TransportPool struct {
	mu            sync.Mutex
	transports    map[string]*http.Transport
	AllowLoopback bool
}

func NewTransportPool() *TransportPool {
	return &TransportPool{
		transports: make(map[string]*http.Transport),
	}
}

func proxySpecTransportKey(spec model.ResolvedProxySpec) string {
	if spec.Mode == model.ProxyModeDirect {
		return "direct"
	}
	sum := sha256.Sum256([]byte(spec.RawURL()))
	return "proxy:" + hex.EncodeToString(sum[:12])
}

func (p *TransportPool) TransportFor(spec model.ResolvedProxySpec) *http.Transport {
	key := proxySpecTransportKey(spec)
	p.mu.Lock()
	if tr, ok := p.transports[key]; ok {
		p.mu.Unlock()
		return tr
	}
	tr := BuildIsolatedProxyTransport(spec)
	p.transports[key] = tr
	p.mu.Unlock()
	return tr
}

func BuildIsolatedProxyTransport(spec model.ResolvedProxySpec) *http.Transport {
	dialer := &net.Dialer{
		Timeout:   15 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	tr := &http.Transport{
		MaxIdleConns:          8,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       60 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		TLSClientConfig: &tls.Config{
			MinVersion:         tls.VersionTLS12,
			ClientSessionCache: nil,
		},
	}
	if spec.Mode == model.ProxyModeDirect {
		tr.Proxy = nil
		tr.DialContext = dialer.DialContext
		return tr
	}
	switch spec.Scheme {
	case "socks5", "socks5h":
		tr.Proxy = nil
		tr.DialContext = func(ctx context.Context, _, addr string) (net.Conn, error) {
			return dialViaSOCKS5(ctx, spec, addr)
		}
	default:
		proxyURL, _ := url.Parse(spec.RawURL())
		tr.Proxy = http.ProxyURL(proxyURL)
		tr.DialContext = dialer.DialContext
	}
	return tr
}

func (p *TransportPool) CloseAll() {
	if p == nil {
		return
	}
	p.mu.Lock()
	all := make([]*http.Transport, 0, len(p.transports))
	for k, tr := range p.transports {
		all = append(all, tr)
		delete(p.transports, k)
	}
	p.mu.Unlock()
	for _, tr := range all {
		tr.CloseIdleConnections()
	}
}

// AccountProxyRoundTripper 根据 ctx 携带的账号代理规格自动切换独立传输池。
type AccountProxyRoundTripper struct {
	Fallback http.RoundTripper
	Pool     *TransportPool
}

func (rt *AccountProxyRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if rt.Pool != nil {
		if spec, ok := ResolvedProxyFromContext(req.Context()); ok {
			if spec.Mode == model.ProxyModeProfile && spec.FailClosed {
				return nil, errors.New("账号绑定的代理档案已失效且启用了 Fail-Closed 阻断，已拒绝回落直连")
			}
			if spec.Mode == model.ProxyModeDirect || (spec.Mode == model.ProxyModeCustom && spec.Host != "" && spec.Port > 0) {
				if !rt.Pool.AllowLoopback && IsLoopbackHost(req.URL.Hostname()) {
					return rt.Fallback.RoundTrip(req)
				}
				return rt.Pool.TransportFor(spec).RoundTrip(req)
			}
		}
	}
	return rt.Fallback.RoundTrip(req)
}

func (s *Service) InvalidatePool() {
	if s.Pool != nil {
		s.Pool.CloseAll()
	}
}

func (s *Service) ProbeProfile(ctx context.Context, profileID string) (model.ProxyProbeResult, error) {
	id := strings.TrimSpace(profileID)
	var prof model.StoredProxyProfile
	var found bool
	s.repo.Read(func(st *model.PersistedHubStateV4) {
		for _, p := range st.ProxyProfiles {
			if p.ID == id {
				prof = p
				found = true
				break
			}
		}
	})
	if !found {
		return model.ProxyProbeResult{}, fmt.Errorf("未找到代理档案: %s", id)
	}
	spec := model.ResolvedProxySpec{
		Mode:            model.ProxyModeCustom,
		ProfileID:       prof.ID,
		Label:           prof.Name,
		Scheme:          prof.Scheme,
		Host:            prof.Host,
		Port:            prof.Port,
		Username:        prof.Username,
		Password:        s.env.OpenSecret(prof.PasswordSealed),
		ExpectedCountry: prof.ExpectedCountry,
		BypassList:      prof.BypassList,
	}
	res := s.ProbeResolved(ctx, spec)
	_ = s.repo.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		for i := range st.ProxyProfiles {
			if st.ProxyProfiles[i].ID == id {
				st.ProxyProfiles[i].LastProbe = &res
				return true, nil
			}
		}
		return false, nil
	})
	return res, nil
}

func (s *Service) ProbeAll(ctx context.Context) map[string]model.ProxyProbeResult {
	var list []model.StoredProxyProfile
	s.repo.Read(func(st *model.PersistedHubStateV4) {
		list = append(list, st.ProxyProfiles...)
	})
	results := make(map[string]model.ProxyProbeResult, len(list))
	var wg sync.WaitGroup
	var resMu sync.Mutex
	sem := make(chan struct{}, 4)
	for _, prof := range list {
		p := prof
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			spec := model.ResolvedProxySpec{
				Mode:            model.ProxyModeCustom,
				ProfileID:       p.ID,
				Label:           p.Name,
				Scheme:          p.Scheme,
				Host:            p.Host,
				Port:            p.Port,
				Username:        p.Username,
				Password:        s.env.OpenSecret(p.PasswordSealed),
				ExpectedCountry: p.ExpectedCountry,
				BypassList:      p.BypassList,
			}
			r1 := s.ProbeResolved(ctx, spec)
			resMu.Lock()
			results[p.ID] = r1
			resMu.Unlock()
		}()
	}
	wg.Wait()
	_ = s.repo.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		for i := range st.ProxyProfiles {
			if r1, ok := results[st.ProxyProfiles[i].ID]; ok {
				cp := r1
				st.ProxyProfiles[i].LastProbe = &cp
			}
		}
		return len(results) > 0, nil
	})
	return results
}

func (s *Service) ProbeBinding(ctx context.Context, cfg model.ProxyBindingConfig, platformID, bindAccountID string) model.ProxyProbeResult {
	inst := model.ManagedInstance{
		Platform:      strings.ToLower(strings.TrimSpace(platformID)),
		BindAccountID: strings.TrimSpace(bindAccountID),
		Proxy:         cfg,
	}
	spec := s.ResolveEffectiveForInstance(inst)
	return s.ProbeResolved(ctx, spec)
}

var defaultProxyProbeEndpoints = []string{
	"https://ipwho.is/",
	"https://api.ip.sb/geoip",
}

func (s *Service) ProbeResolved(ctx context.Context, spec model.ResolvedProxySpec) model.ProxyProbeResult {
	nowMs := time.Now().UnixMilli()
	if spec.Mode == model.ProxyModeProfile && spec.Host == "" {
		return model.ProxyProbeResult{
			Reachable: false,
			Error:     "所绑定的代理池档案不存在或已被删除",
			CheckedAt: nowMs,
		}
	}

	probeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	var client *http.Client
	if spec.Mode == model.ProxyModeInherit {
		if s.env != nil && s.env.HTTPClient != nil {
			client = s.env.HTTPClient
		} else {
			client = &http.Client{Timeout: 9 * time.Second}
		}
	} else {
		tr := BuildIsolatedProxyTransport(spec)
		defer tr.CloseIdleConnections()
		client = &http.Client{Timeout: 9 * time.Second, Transport: tr}
	}

	endpoints := defaultProxyProbeEndpoints
	if strings.TrimSpace(s.ProbeURL) != "" {
		endpoints = []string{strings.TrimSpace(s.ProbeURL)}
	}

	var lastErr error
	for _, ep := range endpoints {
		started := time.Now()
		req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, ep, nil)
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "Mote-ProxyCheck/1.0")
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 32*1024))
		_ = resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("探测端返回 HTTP %d", resp.StatusCode)
			continue
		}
		parsed, ok := parseGeoIPProbeBody(body)
		if !ok {
			lastErr = errors.New("探测响应未包含有效出口 IP 信息")
			continue
		}
		parsed.Reachable = true
		parsed.LatencyMs = time.Since(started).Milliseconds()
		parsed.CheckedAt = time.Now().UnixMilli()
		exp := NormalizeCountryCode(spec.ExpectedCountry)
		if exp == "" {
			parsed.CountryMatched = true
		} else {
			parsed.CountryMatched = strings.EqualFold(parsed.CountryCode, exp)
		}
		return parsed
	}

	errMsg := "代理连接探测失败"
	if lastErr != nil {
		errMsg = lastErr.Error()
	}
	return model.ProxyProbeResult{
		Reachable: false,
		Error:     errMsg,
		CheckedAt: time.Now().UnixMilli(),
	}
}

func parseGeoIPProbeBody(body []byte) (model.ProxyProbeResult, bool) {
	var m map[string]any
	if json.Unmarshal(body, &m) != nil || m == nil {
		return model.ProxyProbeResult{}, false
	}
	getStr := func(doc map[string]any, keys ...string) string {
		for _, k := range keys {
			if v, ok := doc[k].(string); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
		return ""
	}
	ip := getStr(m, "ip", "query", "ip_address")
	if ip == "" {
		return model.ProxyProbeResult{}, false
	}
	cc := strings.ToUpper(getStr(m, "country_code", "country_iso", "countryCode"))
	cn := getStr(m, "country", "country_name")
	if cc == "" && len(cn) == 2 {
		cc = strings.ToUpper(cn)
	}
	region := getStr(m, "region", "regionName", "region_name")
	city := getStr(m, "city")
	isp := getStr(m, "isp", "organization", "asn_org")
	if isp == "" {
		if connObj, ok := m["connection"].(map[string]any); ok {
			isp = getStr(connObj, "isp", "org")
		}
	}
	return model.ProxyProbeResult{
		ExitIP:      ip,
		CountryCode: cc,
		CountryName: cn,
		Region:      region,
		City:        city,
		ISP:         isp,
	}, true
}
