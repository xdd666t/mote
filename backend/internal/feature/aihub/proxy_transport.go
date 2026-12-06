package aihub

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
)

type accountProxyCtxKey struct{}

// withAccountProxy 将目标账号的同源代理规格注入 ctx，使下层所有 r.httpClient.Do(req) 自动走独立传输池。
func (r *Runtime) withAccountProxy(ctx context.Context, platformID, accountID string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, already := resolvedProxyFromContext(ctx); already {
		return ctx
	}
	spec := r.resolveEffectiveProxyForAccount(platformID, accountID)
	if spec.Mode == ProxyModeInherit {
		return ctx
	}
	return context.WithValue(ctx, accountProxyCtxKey{}, spec)
}

func resolvedProxyFromContext(ctx context.Context) (resolvedProxySpec, bool) {
	if ctx == nil {
		return resolvedProxySpec{}, false
	}
	spec, ok := ctx.Value(accountProxyCtxKey{}).(resolvedProxySpec)
	return spec, ok
}

// proxyTransportPool 为不同代理档案维护严格隔离的 *http.Transport（独立连接池且禁用跨档案 TLS Session 复用）。
type proxyTransportPool struct {
	mu               sync.Mutex
	transports       map[string]*http.Transport
	allowLoopback    bool
}

func newProxyTransportPool() *proxyTransportPool {
	return &proxyTransportPool{
		transports: make(map[string]*http.Transport),
	}
}

func proxySpecTransportKey(spec resolvedProxySpec) string {
	if spec.Mode == ProxyModeDirect {
		return "direct"
	}
	sum := sha256.Sum256([]byte(spec.rawURL()))
	return "proxy:" + hex.EncodeToString(sum[:12])
}

func (p *proxyTransportPool) transportFor(spec resolvedProxySpec) *http.Transport {
	key := proxySpecTransportKey(spec)
	p.mu.Lock()
	if tr, ok := p.transports[key]; ok {
		p.mu.Unlock()
		return tr
	}
	tr := buildIsolatedProxyTransport(spec)
	p.transports[key] = tr
	p.mu.Unlock()
	return tr
}

func buildIsolatedProxyTransport(spec resolvedProxySpec) *http.Transport {
	dialer := &net.Dialer{
		Timeout:   15 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	tr := &http.Transport{
		DialContext:           dialer.DialContext,
		MaxIdleConns:          8,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       45 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		TLSHandshakeTimeout:   12 * time.Second,
		// 禁用跨连接 TLS Session Ticket 缓存，降低跨账号连接特征关联
		TLSClientConfig: &tls.Config{
			MinVersion:         tls.VersionTLS12,
			ClientSessionCache: nil,
		},
	}
	if spec.Mode == ProxyModeDirect {
		tr.Proxy = nil
		return tr
	}
	if spec.Mode == ProxyModeCustom && spec.Host != "" && spec.Port > 0 {
		if strings.HasPrefix(spec.Scheme, "socks5") {
			// 通过内置 RFC 1928/1929 SOCKS5 拨号器走 ATYP=0x03 远程域名解析，确保零本机 DNS 泄露
			tr.Proxy = nil
			tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				return dialViaSOCKS5(ctx, spec, addr)
			}
			return tr
		}
		if u, err := url.Parse(spec.rawURL()); err == nil {
			tr.Proxy = http.ProxyURL(u)
		}
	}
	return tr
}

func (p *proxyTransportPool) closeAll() {
	if p == nil {
		return
	}
	p.mu.Lock()
	for k, tr := range p.transports {
		tr.CloseIdleConnections()
		delete(p.transports, k)
	}
	p.mu.Unlock()
}

// accountProxyRoundTripper 挂接于 Runtime.httpClient.Transport，按 ctx 自动分流至对应代理的隔离传输池。
type accountProxyRoundTripper struct {
	fallback http.RoundTripper
	pool     *proxyTransportPool
}

func (rt *accountProxyRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if spec, ok := resolvedProxyFromContext(req.Context()); ok && spec.Mode != ProxyModeInherit {
		if rt.pool != nil && (rt.pool.allowLoopback || !isLoopbackHost(req.URL.Hostname())) {
			if spec.Mode == ProxyModeProfile && spec.Host == "" {
				return nil, fmt.Errorf("绑定的代理档案 (%s) 不存在或已失效，已阻止回退直连", spec.ProfileID)
			}
			return rt.pool.transportFor(spec).RoundTrip(req)
		}
	}
	return rt.fallback.RoundTrip(req)
}

func (r *Runtime) invalidateProxyTransportPool() {
	if r.proxyPool != nil {
		r.proxyPool.closeAll()
	}
}

var defaultProxyProbeEndpoints = []string{
	"https://api.ip.sb/geoip",
	"https://ipwho.is/",
	"https://ifconfig.co/json",
}

// ProbeProxyProfile 测试代理池中指定节点的连通性、延迟与出口国家/IP，并持久化最新体检结果。
func (r *Runtime) ProbeProxyProfile(ctx context.Context, profileID string) (HubSnapshot, ProxyProbeResult, error) {
	id := strings.TrimSpace(profileID)
	r.mu.RLock()
	p, ok := r.findProxyProfileLocked(id)
	r.mu.RUnlock()
	if !ok {
		return r.Snapshot(), ProxyProbeResult{}, fmt.Errorf("未找到代理档案: %s", id)
	}
	spec := resolvedProxySpec{
		Mode:            ProxyModeCustom,
		ProfileID:       p.ID,
		Label:           p.Name,
		Scheme:          p.Scheme,
		Host:            p.Host,
		Port:            p.Port,
		Username:        p.Username,
		Password:        r.openSecret(p.PasswordSealed),
		ExpectedCountry: normalizeCountryCode(p.ExpectedCountry),
	}
	res := r.probeResolvedProxy(ctx, spec)

	r.mu.Lock()
	for i := range r.state.ProxyProfiles {
		if r.state.ProxyProfiles[i].ID == id {
			cp := res
			r.state.ProxyProfiles[i].LastProbe = &cp
			break
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()

	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, res, nil
}

// ProbeAllProxies 并发（上限 4）体检代理池中全部节点并回写状态。
func (r *Runtime) ProbeAllProxies(ctx context.Context) (HubSnapshot, map[string]ProxyProbeResult, error) {
	r.mu.RLock()
	profiles := append([]storedProxyProfile(nil), r.state.ProxyProfiles...)
	r.mu.RUnlock()

	results := make(map[string]ProxyProbeResult, len(profiles))
	var resMu sync.Mutex
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for _, p := range profiles {
		p := p
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			spec := resolvedProxySpec{
				Mode:            ProxyModeCustom,
				ProfileID:       p.ID,
				Label:           p.Name,
				Scheme:          p.Scheme,
				Host:            p.Host,
				Port:            p.Port,
				Username:        p.Username,
				Password:        r.openSecret(p.PasswordSealed),
				ExpectedCountry: normalizeCountryCode(p.ExpectedCountry),
			}
			probe := r.probeResolvedProxy(ctx, spec)
			resMu.Lock()
			results[p.ID] = probe
			resMu.Unlock()
		}()
	}
	wg.Wait()

	r.mu.Lock()
	for i := range r.state.ProxyProfiles {
		if pr, ok := results[r.state.ProxyProfiles[i].ID]; ok {
			cp := pr
			r.state.ProxyProfiles[i].LastProbe = &cp
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()

	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, results, nil
}

// ProbeProxyBinding 直接体检任意代理绑定配置（供新建/编辑弹窗点击「测试出口 IP」使用）。
func (r *Runtime) ProbeProxyBinding(ctx context.Context, cfg ProxyBindingConfig, platformID, bindAccountID string) ProxyProbeResult {
	inst := ManagedInstance{
		Platform:      strings.ToLower(strings.TrimSpace(platformID)),
		BindAccountID: strings.TrimSpace(bindAccountID),
		Proxy:         cfg,
	}
	spec := r.resolveEffectiveProxyForInstance(inst)
	return r.probeResolvedProxy(ctx, spec)
}

func (r *Runtime) probeResolvedProxy(ctx context.Context, spec resolvedProxySpec) ProxyProbeResult {
	nowMs := time.Now().UnixMilli()
	if spec.Mode == ProxyModeProfile && spec.Host == "" {
		return ProxyProbeResult{
			Reachable: false,
			Error:     "所绑定的代理池档案不存在或已被删除",
			CheckedAt: nowMs,
		}
	}

	probeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	var client *http.Client
	if spec.Mode == ProxyModeInherit {
		client = r.httpClient
	} else {
		tr := buildIsolatedProxyTransport(spec)
		defer tr.CloseIdleConnections()
		client = &http.Client{Timeout: 9 * time.Second, Transport: tr}
	}

	endpoints := defaultProxyProbeEndpoints
	if strings.TrimSpace(r.proxyProbeURL) != "" {
		endpoints = []string{strings.TrimSpace(r.proxyProbeURL)}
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
		exp := normalizeCountryCode(spec.ExpectedCountry)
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
	return ProxyProbeResult{
		Reachable: false,
		Error:     errMsg,
		CheckedAt: time.Now().UnixMilli(),
	}
}

func parseGeoIPProbeBody(body []byte) (ProxyProbeResult, bool) {
	var m map[string]any
	if json.Unmarshal(body, &m) != nil || m == nil {
		return ProxyProbeResult{}, false
	}
	ip := firstString(m, "ip", "query", "ip_address")
	if ip == "" {
		return ProxyProbeResult{}, false
	}
	cc := strings.ToUpper(firstString(m, "country_code", "country_iso", "countryCode"))
	cn := firstString(m, "country", "country_name")
	if cc == "" && len(cn) == 2 {
		cc = strings.ToUpper(cn)
	}
	region := firstString(m, "region", "regionName", "region_name")
	city := firstString(m, "city")
	isp := firstString(m, "isp", "organization", "asn_org")
	if isp == "" {
		if connObj, ok := m["connection"].(map[string]any); ok {
			isp = firstString(connObj, "isp", "org")
		}
	}
	return ProxyProbeResult{
		ExitIP:      ip,
		CountryCode: cc,
		CountryName: cn,
		Region:      region,
		City:        city,
		ISP:         isp,
	}, true
}
