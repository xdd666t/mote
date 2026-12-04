package aihub

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/process"
)

const maxRequestBodyBytes = 16 * 1024 * 1024

type resolvedAccount struct {
	entry  AccountEntry
	apiKey string
}

// localGateway 统一承接内置纯 Go 故障转移网关与受管 CLIProxyAPI 独立进程两种模式。
type localGateway struct {
	mu           sync.Mutex
	runtime      *Runtime
	httpServer   *http.Server
	listener     net.Listener
	sidecar      *process.ManagedProcess
	running      bool
	activeMode   string
	endpointURL  string
	startedAt    int64
	lastError    string
	rrCounter    atomic.Uint64
	upstreamHTTP *http.Client
}

func newLocalGateway(rt *Runtime) *localGateway {
	return &localGateway{
		runtime: rt,
		upstreamHTTP: &http.Client{
			Transport: &http.Transport{
				Proxy:                 http.ProxyFromEnvironment,
				MaxIdleConns:          32,
				MaxIdleConnsPerHost:   16,
				IdleConnTimeout:       90 * time.Second,
				ResponseHeaderTimeout: 90 * time.Second,
			},
		},
	}
}

func (g *localGateway) Start() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.running {
		return nil
	}
	cfg := g.runtime.currentConfig()
	host := strings.TrimSpace(cfg.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	port := cfg.Port
	if port <= 0 || port > 65535 {
		port = 8317
	}

	mode := cfg.EngineMode
	if mode == "cliproxyapi" {
		binPath, ok := g.runtime.resolveCLIProxyBinary()
		if ok && binPath != "" {
			return g.startCLIProxySidecarLocked(binPath, host, port, cfg)
		}
		// 若用户未安装 CLIProxyAPI，透明降级为内置纯 Go 网关并给出明确运行模式标识
		mode = "builtin_gateway"
	}
	return g.startBuiltinLocked(host, port, mode)
}

func (g *localGateway) startBuiltinLocked(host string, port int, mode string) error {
	addr := fmt.Sprintf("%s:%d", host, port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		g.lastError = fmt.Sprintf("监听本地端口 %s 失败: %v", addr, err)
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", g.handleHealth)
	mux.HandleFunc("/v1/models", g.handleModels)
	mux.HandleFunc("/", g.handleProxy)

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 15 * time.Second,
	}
	g.listener = ln
	g.httpServer = srv
	g.running = true
	g.activeMode = mode
	g.endpointURL = "http://" + ln.Addr().String()
	g.startedAt = time.Now().UnixMilli()
	g.lastError = ""

	go func() {
		if serveErr := srv.Serve(ln); serveErr != nil && serveErr != http.ErrServerClosed {
			g.mu.Lock()
			g.running = false
			g.lastError = serveErr.Error()
			g.mu.Unlock()
			g.runtime.broadcastSnapshot()
		}
	}()
	return nil
}

func (g *localGateway) startCLIProxySidecarLocked(binPath, host string, port int, cfg ProxyConfig) error {
	cfgPath := filepath.Join(g.runtime.paths.DataDir, "aihub", "cliproxyapi-config.yaml")
	yamlBody := g.renderCLIProxyConfigYAML(host, port, cfg)
	if err := persistence.AtomicWriteFile(cfgPath, []byte(yamlBody), 0o600); err != nil {
		g.lastError = err.Error()
		return err
	}
	mp, err := process.StartProcess(process.StartOptions{
		Name:       "CLIProxyAPI",
		Executable: binPath,
		Args:       []string{"--config", cfgPath},
		WorkDir:    filepath.Dir(cfgPath),
		OnLine: func(line string) {
			if g.runtime.logger != nil {
				g.runtime.logger.Info("cliproxyapi", "%s", line)
			}
		},
		OnExit: func(exitCode int, exitErr error) {
			g.mu.Lock()
			if g.sidecar != nil && !g.sidecar.IsRunning() {
				g.running = false
				if exitErr != nil {
					g.lastError = fmt.Sprintf("CLIProxyAPI 退出 (code=%d): %v", exitCode, exitErr)
				}
			}
			g.mu.Unlock()
			g.runtime.broadcastSnapshot()
		},
	})
	if err != nil {
		g.lastError = err.Error()
		return err
	}
	g.sidecar = mp
	g.running = true
	g.activeMode = "cliproxyapi"
	g.endpointURL = fmt.Sprintf("http://%s:%d", host, port)
	g.startedAt = time.Now().UnixMilli()
	g.lastError = ""
	return nil
}

func (g *localGateway) renderCLIProxyConfigYAML(host string, port int, cfg ProxyConfig) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("host: %q\n", host))
	b.WriteString(fmt.Sprintf("port: %d\n", port))
	b.WriteString("api-keys:\n")
	b.WriteString(fmt.Sprintf("  - %q\n", cfg.LocalAPIKey))
	b.WriteString("routing:\n")
	if cfg.RoutingStrategy == "priority" {
		b.WriteString("  strategy: \"fill-first\"\n")
	} else {
		b.WriteString("  strategy: \"round-robin\"\n")
	}
	b.WriteString("quota-exceeded:\n")
	b.WriteString(fmt.Sprintf("  switch-project: %t\n", cfg.FailoverOn429))
	b.WriteString(fmt.Sprintf("  switch-preview-model: %t\n", cfg.FailoverOn429))
	b.WriteString("auth-dir: \"./auths\"\n")
	return b.String()
}

func (g *localGateway) Stop(ctx context.Context) error {
	g.mu.Lock()
	srv := g.httpServer
	sidecar := g.sidecar
	g.httpServer = nil
	g.listener = nil
	g.sidecar = nil
	g.running = false
	g.mu.Unlock()

	if srv != nil {
		_ = srv.Shutdown(ctx)
	}
	if sidecar != nil {
		_ = sidecar.Stop(2 * time.Second)
	}
	g.upstreamHTTP.CloseIdleConnections()
	return nil
}

func (g *localGateway) Status() ProxyRuntimeStatus {
	g.mu.Lock()
	running := g.running
	activeMode := g.activeMode
	endpoint := g.endpointURL
	startedAt := g.startedAt
	lastErr := g.lastError
	pid := 0
	if g.sidecar != nil && g.sidecar.IsRunning() {
		pid = g.sidecar.PID()
	}
	g.mu.Unlock()

	binPath, installed := g.runtime.resolveCLIProxyBinary()
	cfg := g.runtime.currentConfig()
	if endpoint == "" {
		host := cfg.Host
		if host == "" {
			host = "127.0.0.1"
		}
		port := cfg.Port
		if port <= 0 {
			port = 8317
		}
		endpoint = fmt.Sprintf("http://%s:%d", host, port)
	}
	if activeMode == "" {
		activeMode = cfg.EngineMode
	}

	readyCount, cooldownCount, totalReqs, totalFailovers := g.runtime.accountMetrics()
	return ProxyRuntimeStatus{
		Running:              running,
		ActiveEngineMode:     activeMode,
		EndpointURL:          endpoint,
		CLIProxyInstalled:    installed,
		CLIProxyBinaryPath:   binPath,
		PID:                  pid,
		StartedAt:            startedAt,
		TotalRequests:        totalReqs,
		TotalFailovers:       totalFailovers,
		ReadyAccountCount:    readyCount,
		CooldownAccountCount: cooldownCount,
		LastError:            lastErr,
	}
}

func (g *localGateway) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":      true,
		"service": "mote-ai-gateway",
		"status":  g.Status(),
	})
}

func (g *localGateway) handleModels(w http.ResponseWriter, r *http.Request) {
	if !g.authorizeLocalClient(r) {
		http.Error(w, `{"error":{"message":"invalid local api key"}}`, http.StatusUnauthorized)
		return
	}
	candidates := g.runtime.resolvedActiveAccounts("")
	seen := make(map[string]struct{})
	data := make([]map[string]any, 0)
	for _, acc := range candidates {
		for _, m := range acc.entry.Models {
			trimmed := strings.TrimSpace(m)
			if trimmed == "" {
				continue
			}
			if _, ok := seen[trimmed]; ok {
				continue
			}
			seen[trimmed] = struct{}{}
			data = append(data, map[string]any{
				"id":       trimmed,
				"object":   "model",
				"owned_by": acc.entry.Provider,
			})
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"object": "list",
		"data":   data,
	})
}

func (g *localGateway) handleProxy(w http.ResponseWriter, r *http.Request) {
	if !g.authorizeLocalClient(r) {
		http.Error(w, `{"error":{"message":"unauthorized local gateway client"}}`, http.StatusUnauthorized)
		return
	}

	rawBody, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBodyBytes))
	if err != nil {
		http.Error(w, `{"error":{"message":"failed reading request body"}}`, http.StatusBadRequest)
		return
	}
	modelName := extractModelFromJSON(rawBody)

	cfg := g.runtime.currentConfig()
	candidates := g.selectCandidateOrder(g.runtime.resolvedActiveAccounts(modelName), cfg.RoutingStrategy)
	if len(candidates) == 0 {
		http.Error(w, `{"error":{"message":"no available accounts in Mote AI Hub pool"}}`, http.StatusServiceUnavailable)
		return
	}

	var failoverFrom string
	var lastResp *http.Response
	var lastBody []byte
	var lastErr error

	for idx, acc := range candidates {
		t0 := time.Now()
		resp, err := g.forwardOnce(r.Context(), r, acc, rawBody)
		latency := time.Since(t0).Milliseconds()

		if err != nil {
			lastErr = err
			g.runtime.recordAccountResult(acc.entry.ID, 502, latency, modelName, r.Method, r.URL.Path, failoverFrom, err.Error(), cfg.CooldownSeconds, false)
			if cfg.FailoverOn429 && idx+1 < len(candidates) {
				failoverFrom = acc.entry.Name
				continue
			}
			http.Error(w, fmt.Sprintf(`{"error":{"message":%q}}`, err.Error()), http.StatusBadGateway)
			return
		}

		shouldRetry := cfg.FailoverOn429 && (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == 502 || resp.StatusCode == 503 || resp.StatusCode == 529)
		if shouldRetry && idx+1 < len(candidates) {
			errPreview, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			g.runtime.recordAccountResult(acc.entry.ID, resp.StatusCode, latency, modelName, r.Method, r.URL.Path, failoverFrom, string(errPreview), cfg.CooldownSeconds, true)
			failoverFrom = acc.entry.Name
			continue
		}

		if shouldRetry {
			lastBody, _ = io.ReadAll(io.LimitReader(resp.Body, 64*1024))
			_ = resp.Body.Close()
			lastResp = resp
			g.runtime.recordAccountResult(acc.entry.ID, resp.StatusCode, latency, modelName, r.Method, r.URL.Path, failoverFrom, string(lastBody), cfg.CooldownSeconds, true)
			break
		}

		// 成功响应：流式透传给客户端（支持 SSE）
		g.runtime.recordAccountResult(acc.entry.ID, resp.StatusCode, latency, modelName, r.Method, r.URL.Path, failoverFrom, "", 0, false)
		copyResponseHeaders(w.Header(), resp.Header)
		w.Header().Set("X-Mote-Account", acc.entry.Name)
		if failoverFrom != "" {
			w.Header().Set("X-Mote-Failover-From", failoverFrom)
		}
		w.WriteHeader(resp.StatusCode)
		streamResponseBody(w, resp.Body)
		_ = resp.Body.Close()
		return
	}

	if lastResp != nil {
		copyResponseHeaders(w.Header(), lastResp.Header)
		w.WriteHeader(lastResp.StatusCode)
		_, _ = w.Write(lastBody)
		return
	}
	errText := "all upstream accounts exhausted"
	if lastErr != nil {
		errText = lastErr.Error()
	}
	http.Error(w, fmt.Sprintf(`{"error":{"message":%q}}`, errText), http.StatusBadGateway)
}

func (g *localGateway) forwardOnce(ctx context.Context, orig *http.Request, acc resolvedAccount, body []byte) (*http.Response, error) {
	base := strings.TrimRight(strings.TrimSpace(acc.entry.BaseURL), "/")
	if base == "" {
		base = defaultBaseURLForProvider(acc.entry.Provider)
	}
	parsedBase, err := url.Parse(base)
	if err != nil {
		return nil, fmt.Errorf("无效上游地址 (%s): %w", base, err)
	}
	targetPath := orig.URL.Path
	// 防止 base 已含 /v1 而请求路径也以 /v1 开头导致 /v1/v1
	if strings.HasSuffix(parsedBase.Path, "/v1") && strings.HasPrefix(targetPath, "/v1/") {
		targetPath = strings.TrimPrefix(targetPath, "/v1")
	}
	targetURL := *parsedBase
	targetURL.Path = strings.TrimRight(parsedBase.Path, "/") + targetPath
	targetURL.RawQuery = orig.URL.RawQuery

	req, err := http.NewRequestWithContext(ctx, orig.Method, targetURL.String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for k, vals := range orig.Header {
		lk := strings.ToLower(k)
		if lk == "host" || lk == "authorization" || lk == "x-api-key" || lk == "content-length" || lk == "connection" {
			continue
		}
		for _, v := range vals {
			req.Header.Add(k, v)
		}
	}
	if acc.apiKey != "" {
		if acc.entry.Provider == "claude" || strings.HasPrefix(orig.URL.Path, "/v1/messages") {
			req.Header.Set("x-api-key", acc.apiKey)
			if req.Header.Get("anthropic-version") == "" {
				req.Header.Set("anthropic-version", "2023-06-01")
			}
		} else {
			req.Header.Set("Authorization", "Bearer "+acc.apiKey)
		}
	}
	return g.upstreamHTTP.Do(req)
}

func (g *localGateway) authorizeLocalClient(r *http.Request) bool {
	cfg := g.runtime.currentConfig()
	expected := strings.TrimSpace(cfg.LocalAPIKey)
	if expected == "" {
		return true
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") && strings.TrimSpace(auth[7:]) == expected {
		return true
	}
	if strings.TrimSpace(r.Header.Get("x-api-key")) == expected {
		return true
	}
	if strings.TrimSpace(r.URL.Query().Get("key")) == expected {
		return true
	}
	return false
}

func (g *localGateway) selectCandidateOrder(accounts []resolvedAccount, strategy string) []resolvedAccount {
	if len(accounts) <= 1 {
		return accounts
	}
	ordered := make([]resolvedAccount, len(accounts))
	copy(ordered, accounts)

	switch strategy {
	case "quota_drain":
		sort.SliceStable(ordered, func(i, j int) bool {
			return ordered[i].entry.QuotaWindow5h > ordered[j].entry.QuotaWindow5h
		})
	case "round_robin":
		shift := int(g.rrCounter.Add(1)-1) % len(ordered)
		ordered = append(ordered[shift:], ordered[:shift]...)
	default: // "priority"
		sort.SliceStable(ordered, func(i, j int) bool {
			return ordered[i].entry.Priority < ordered[j].entry.Priority
		})
	}
	return ordered
}

func extractModelFromJSON(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	var payload struct {
		Model string `json:"model"`
	}
	if json.Unmarshal(body, &payload) == nil {
		return strings.TrimSpace(payload.Model)
	}
	return ""
}

func defaultBaseURLForProvider(provider string) string {
	switch strings.ToLower(provider) {
	case "claude":
		return "https://api.anthropic.com"
	case "gemini", "antigravity":
		return "https://generativelanguage.googleapis.com/v1beta/openai"
	case "deepseek":
		return "https://api.deepseek.com/v1"
	case "openrouter":
		return "https://openrouter.ai/api/v1"
	default:
		return "https://api.openai.com/v1"
	}
}

func copyResponseHeaders(dst, src http.Header) {
	for k, vals := range src {
		lk := strings.ToLower(k)
		if lk == "content-length" || lk == "transfer-encoding" || lk == "connection" {
			continue
		}
		for _, v := range vals {
			dst.Add(k, v)
		}
	}
}

func streamResponseBody(w http.ResponseWriter, body io.Reader) {
	flusher, canFlush := w.(http.Flusher)
	buf := make([]byte, 8192)
	for {
		n, err := body.Read(buf)
		if n > 0 {
			_, _ = w.Write(buf[:n])
			if canFlush {
				flusher.Flush()
			}
		}
		if err != nil {
			break
		}
	}
}
