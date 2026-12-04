package aihub

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/platform"
)

const (
	aihubNamespace = "aihub"
	aihubStateKey  = "hub_state_v1"
	maxRequestLogs = 200
	maxSnapshots   = 60
)

type persistedHubState struct {
	Config         ProxyConfig            `json:"config"`
	Accounts       []AccountEntry         `json:"accounts"`
	Profiles       []CLIProfile           `json:"profiles"`
	ActiveProfiles map[string]string      `json:"activeProfiles"`
	MCPServers     []MCPServerSpec        `json:"mcpServers"`
	Snapshots      []ConfigSnapshotRecord `json:"snapshots"`
}

// Runtime 是 AI 额度切换与多通道调度中心的唯一无头状态机。
type Runtime struct {
	mu                 sync.RWMutex
	paths              foundation.AppPaths
	homeDir            string
	store              *persistence.Store
	vault              *persistence.SecretVault
	logger             *logging.Logger
	resolveBinaryFunc  func(engineID string) (string, bool)
	onBroadcast        func(topic string, payload any)
	state              persistedHubState
	requestLogs        []ProxyRequestLog
	gateway            *localGateway
}

func NewRuntime(
	paths foundation.AppPaths,
	store *persistence.Store,
	vault *persistence.SecretVault,
	logger *logging.Logger,
	resolveBinaryFunc func(engineID string) (string, bool),
	onBroadcast func(topic string, payload any),
) *Runtime {
	return NewRuntimeWithHome(paths, platform.UserHomeDir(), store, vault, logger, resolveBinaryFunc, onBroadcast)
}

func NewRuntimeWithHome(
	paths foundation.AppPaths,
	homeDir string,
	store *persistence.Store,
	vault *persistence.SecretVault,
	logger *logging.Logger,
	resolveBinaryFunc func(engineID string) (string, bool),
	onBroadcast func(topic string, payload any),
) *Runtime {
	r := &Runtime{
		paths:             paths,
		homeDir:           homeDir,
		store:             store,
		vault:             vault,
		logger:            logger,
		resolveBinaryFunc: resolveBinaryFunc,
		onBroadcast:       onBroadcast,
		state: persistedHubState{
			Config:         defaultProxyConfig(),
			ActiveProfiles: make(map[string]string),
		},
	}
	r.gateway = newLocalGateway(r)
	r.loadState()
	return r
}

func defaultProxyConfig() ProxyConfig {
	return ProxyConfig{
		EngineMode:      "builtin_gateway",
		Host:            "127.0.0.1",
		Port:            8317,
		LocalAPIKey:     "mote-sk-" + randomHex(12),
		RoutingStrategy: "priority",
		FailoverOn429:   true,
		CooldownSeconds: 60,
		AutoStart:       false,
	}
}

func (r *Runtime) loadState() {
	if r.store == nil {
		return
	}
	raw, ok, err := r.store.GetDocument(context.Background(), aihubNamespace, aihubStateKey)
	if err != nil || !ok || strings.TrimSpace(raw) == "" {
		return
	}
	var loaded persistedHubState
	if json.Unmarshal([]byte(raw), &loaded) == nil {
		if loaded.Config.Host == "" {
			loaded.Config.Host = "127.0.0.1"
		}
		if loaded.Config.Port <= 0 {
			loaded.Config.Port = 8317
		}
		if loaded.Config.LocalAPIKey == "" {
			loaded.Config.LocalAPIKey = "mote-sk-" + randomHex(12)
		}
		if loaded.Config.CooldownSeconds <= 0 {
			loaded.Config.CooldownSeconds = 60
		}
		if loaded.ActiveProfiles == nil {
			loaded.ActiveProfiles = make(map[string]string)
		}
		r.state = loaded
	}
}

func (r *Runtime) saveStateLocked(ctx context.Context) error {
	if r.store == nil {
		return nil
	}
	raw, err := json.Marshal(r.state)
	if err != nil {
		return err
	}
	return r.store.PutDocument(ctx, aihubNamespace, aihubStateKey, string(raw), time.Now().UnixMilli())
}

func (r *Runtime) resolveCLIProxyBinary() (string, bool) {
	if r.resolveBinaryFunc == nil {
		return "", false
	}
	return r.resolveBinaryFunc("cliproxyapi")
}

func (r *Runtime) currentConfig() ProxyConfig {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.state.Config
}

func (r *Runtime) Snapshot() HubSnapshot {
	proxyStatus := r.gateway.Status()

	r.mu.RLock()
	now := time.Now().UnixMilli()
	accounts := make([]AccountEntry, len(r.state.Accounts))
	for i, acc := range r.state.Accounts {
		if acc.Status == "cooldown" && acc.CooldownUntil > 0 && now >= acc.CooldownUntil {
			acc.Status = "ready"
			acc.CooldownUntil = 0
		}
		if acc.Models == nil {
			acc.Models = []string{}
		}
		accounts[i] = acc
	}
	profiles := make([]CLIProfile, len(r.state.Profiles))
	copy(profiles, r.state.Profiles)
	mcps := make([]MCPServerSpec, len(r.state.MCPServers))
	copy(mcps, r.state.MCPServers)
	for i := range mcps {
		if mcps[i].Args == nil {
			mcps[i].Args = []string{}
		}
		if mcps[i].Targets == nil {
			mcps[i].Targets = []string{}
		}
	}
	snaps := make([]ConfigSnapshotRecord, len(r.state.Snapshots))
	copy(snaps, r.state.Snapshots)
	logs := make([]ProxyRequestLog, len(r.requestLogs))
	copy(logs, r.requestLogs)
	activeMap := make(map[string]string, len(r.state.ActiveProfiles))
	for k, v := range r.state.ActiveProfiles {
		activeMap[k] = v
	}
	cfg := r.state.Config
	r.mu.RUnlock()

	cliTargets := r.inspectCLITargets(proxyStatus.EndpointURL, activeMap)
	return HubSnapshot{
		Config:      cfg,
		ProxyStatus: proxyStatus,
		Accounts:    accounts,
		CLITargets:  cliTargets,
		Profiles:    profiles,
		MCPServers:  mcps,
		Snapshots:   snaps,
		RequestLogs: logs,
	}
}

func (r *Runtime) broadcastSnapshot() {
	if r.onBroadcast != nil {
		r.onBroadcast("aihub.updated", r.Snapshot())
	}
}

func (r *Runtime) IsProxyRunning() bool {
	return r.gateway.Status().Running
}

func (r *Runtime) StartProxy() (HubSnapshot, error) {
	if err := r.gateway.Start(); err != nil {
		r.broadcastSnapshot()
		return r.Snapshot(), err
	}
	if r.logger != nil {
		st := r.gateway.Status()
		r.logger.Info("aihub", "本地 AI 网关已启动 (%s -> %s)", st.ActiveEngineMode, st.EndpointURL)
	}
	snap := r.Snapshot()
	r.broadcastSnapshot()
	return snap, nil
}

func (r *Runtime) StopProxy(ctx context.Context) (HubSnapshot, error) {
	if err := r.gateway.Stop(ctx); err != nil {
		return r.Snapshot(), err
	}
	if r.logger != nil {
		r.logger.Info("aihub", "本地 AI 网关已停止")
	}
	snap := r.Snapshot()
	r.broadcastSnapshot()
	return snap, nil
}

func (r *Runtime) UpdateConfig(ctx context.Context, next ProxyConfig) (HubSnapshot, error) {
	if strings.TrimSpace(next.Host) == "" {
		next.Host = "127.0.0.1"
	}
	if next.Port <= 0 || next.Port > 65535 {
		next.Port = 8317
	}
	if next.EngineMode != "builtin_gateway" && next.EngineMode != "cliproxyapi" {
		next.EngineMode = "builtin_gateway"
	}
	if next.RoutingStrategy != "priority" && next.RoutingStrategy != "round_robin" && next.RoutingStrategy != "quota_drain" {
		next.RoutingStrategy = "priority"
	}
	if next.CooldownSeconds < 5 {
		next.CooldownSeconds = 60
	}

	r.mu.Lock()
	if strings.TrimSpace(next.LocalAPIKey) == "" {
		next.LocalAPIKey = r.state.Config.LocalAPIKey
	}
	r.state.Config = next
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshot()
	return snap, nil
}

func (r *Runtime) UpsertAccount(ctx context.Context, in AccountUpsertInput) (HubSnapshot, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return r.Snapshot(), fmt.Errorf("账号名称不能为空")
	}
	provider := strings.ToLower(strings.TrimSpace(in.Provider))
	if provider == "" {
		provider = "openai"
	}
	authMode := strings.ToLower(strings.TrimSpace(in.AuthMode))
	if authMode != "oauth_cli" {
		authMode = "api_key"
	}

	var sealedKey, maskedKey string
	if rawKey := strings.TrimSpace(in.APIKey); rawKey != "" {
		maskedKey = maskSecret(rawKey)
		if r.vault != nil {
			var err error
			sealedKey, err = r.vault.Seal(rawKey)
			if err != nil {
				return r.Snapshot(), err
			}
		} else {
			sealedKey = rawKey
		}
	}

	now := time.Now().UnixMilli()
	r.mu.Lock()
	idx := -1
	if in.ID != "" {
		for i := range r.state.Accounts {
			if r.state.Accounts[i].ID == in.ID {
				idx = i
				break
			}
		}
	}

	if idx >= 0 {
		cur := r.state.Accounts[idx]
		cur.Name = name
		cur.Provider = provider
		cur.AuthMode = authMode
		cur.BaseURL = strings.TrimSpace(in.BaseURL)
		cur.Models = cleanStringSlice(in.Models)
		cur.Enabled = in.Enabled
		cur.QuotaWindow5h = clampPct(in.QuotaWindow5h)
		cur.QuotaWeekly = clampPct(in.QuotaWeekly)
		cur.Reset5hAt = in.Reset5hAt
		cur.ResetWeeklyAt = in.ResetWeeklyAt
		if sealedKey != "" {
			cur.APIKeySealed = sealedKey
			cur.APIKeyMasked = maskedKey
		}
		if !cur.Enabled {
			cur.Status = "disabled"
		} else if cur.Status == "disabled" {
			cur.Status = "ready"
		}
		cur.UpdatedAt = now
		r.state.Accounts[idx] = cur
	} else {
		status := "ready"
		if !in.Enabled {
			status = "disabled"
		}
		entry := AccountEntry{
			ID:            "acc_" + randomHex(6),
			Name:          name,
			Provider:      provider,
			AuthMode:      authMode,
			BaseURL:       strings.TrimSpace(in.BaseURL),
			APIKeySealed:  sealedKey,
			APIKeyMasked:  maskedKey,
			Models:        cleanStringSlice(in.Models),
			Enabled:       in.Enabled,
			Priority:      len(r.state.Accounts),
			QuotaWindow5h: clampPct(in.QuotaWindow5h),
			QuotaWeekly:   clampPct(in.QuotaWeekly),
			Reset5hAt:     in.Reset5hAt,
			ResetWeeklyAt: in.ResetWeeklyAt,
			Status:        status,
			UpdatedAt:     now,
		}
		r.state.Accounts = append(r.state.Accounts, entry)
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshot()
	return snap, nil
}

func (r *Runtime) DeleteAccount(ctx context.Context, id string) (HubSnapshot, error) {
	r.mu.Lock()
	filtered := make([]AccountEntry, 0, len(r.state.Accounts))
	for _, a := range r.state.Accounts {
		if a.ID != id {
			a.Priority = len(filtered)
			filtered = append(filtered, a)
		}
	}
	r.state.Accounts = filtered
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshot()
	return snap, nil
}

func (r *Runtime) ReorderAccounts(ctx context.Context, orderedIDs []string) (HubSnapshot, error) {
	r.mu.Lock()
	byID := make(map[string]AccountEntry, len(r.state.Accounts))
	for _, a := range r.state.Accounts {
		byID[a.ID] = a
	}
	rebuilt := make([]AccountEntry, 0, len(r.state.Accounts))
	seen := make(map[string]struct{}, len(r.state.Accounts))
	for _, id := range orderedIDs {
		if acc, ok := byID[id]; ok {
			acc.Priority = len(rebuilt)
			rebuilt = append(rebuilt, acc)
			seen[id] = struct{}{}
		}
	}
	for _, a := range r.state.Accounts {
		if _, ok := seen[a.ID]; !ok {
			a.Priority = len(rebuilt)
			rebuilt = append(rebuilt, a)
		}
	}
	r.state.Accounts = rebuilt
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshot()
	return snap, nil
}

func (r *Runtime) ResetAccountCooldown(ctx context.Context, id string) (HubSnapshot, error) {
	r.mu.Lock()
	for i := range r.state.Accounts {
		if r.state.Accounts[i].ID == id {
			r.state.Accounts[i].CooldownUntil = 0
			r.state.Accounts[i].LastError = ""
			if r.state.Accounts[i].Enabled {
				r.state.Accounts[i].Status = "ready"
			}
			break
		}
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshot()
	return snap, nil
}

func (r *Runtime) ClearRequestLogs() HubSnapshot {
	r.mu.Lock()
	r.requestLogs = nil
	r.mu.Unlock()
	snap := r.Snapshot()
	r.broadcastSnapshot()
	return snap
}

func (r *Runtime) Shutdown(ctx context.Context) error {
	return r.gateway.Stop(ctx)
}

func (r *Runtime) resolvedActiveAccounts(model string) []resolvedAccount {
	r.mu.RLock()
	defer r.mu.RUnlock()
	now := time.Now().UnixMilli()
	out := make([]resolvedAccount, 0, len(r.state.Accounts))
	for _, acc := range r.state.Accounts {
		if !acc.Enabled {
			continue
		}
		if acc.Status == "cooldown" && acc.CooldownUntil > now {
			continue
		}
		if model != "" && len(acc.Models) > 0 && !containsModel(acc.Models, model) {
			continue
		}
		plainKey := acc.APIKeySealed
		if r.vault != nil {
			if opened, err := r.vault.Open(acc.APIKeySealed); err == nil {
				plainKey = opened
			}
		}
		out = append(out, resolvedAccount{entry: acc, apiKey: plainKey})
	}
	return out
}

func (r *Runtime) accountMetrics() (ready, cooldown int, totalReqs, totalFailovers int64) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	now := time.Now().UnixMilli()
	for _, a := range r.state.Accounts {
		totalReqs += a.RequestCount
		totalFailovers += a.FailoverCount
		if !a.Enabled {
			continue
		}
		if a.Status == "cooldown" && a.CooldownUntil > now {
			cooldown++
		} else {
			ready++
		}
	}
	return ready, cooldown, totalReqs, totalFailovers
}

func (r *Runtime) recordAccountResult(accountID string, statusCode int, latencyMs int64, model, method, path, failoverFrom, errSummary string, cooldownSec int, isFailover bool) {
	now := time.Now().UnixMilli()
	r.mu.Lock()
	var accName, provider string
	for i := range r.state.Accounts {
		if r.state.Accounts[i].ID == accountID {
			r.state.Accounts[i].RequestCount++
			accName = r.state.Accounts[i].Name
			provider = r.state.Accounts[i].Provider
			if isFailover {
				r.state.Accounts[i].FailoverCount++
				r.state.Accounts[i].Status = "cooldown"
				r.state.Accounts[i].CooldownUntil = now + int64(cooldownSec)*1000
				r.state.Accounts[i].LastError = trimErrorText(errSummary)
			} else if statusCode >= 200 && statusCode < 300 {
				r.state.Accounts[i].Status = "ready"
				r.state.Accounts[i].CooldownUntil = 0
				r.state.Accounts[i].LastError = ""
			}
			break
		}
	}
	logItem := ProxyRequestLog{
		ID:           "req_" + randomHex(5),
		Timestamp:    now,
		Method:       method,
		Path:         path,
		Model:        model,
		AccountID:    accountID,
		AccountName:  accName,
		Provider:     provider,
		StatusCode:   statusCode,
		LatencyMs:    latencyMs,
		FailoverFrom: failoverFrom,
		ErrorSummary: trimErrorText(errSummary),
	}
	r.requestLogs = append([]ProxyRequestLog{logItem}, r.requestLogs...)
	if len(r.requestLogs) > maxRequestLogs {
		r.requestLogs = r.requestLogs[:maxRequestLogs]
	}
	r.mu.Unlock()
	r.broadcastSnapshot()
}

func containsModel(models []string, target string) bool {
	for _, m := range models {
		if m == "*" || strings.EqualFold(strings.TrimSpace(m), strings.TrimSpace(target)) {
			return true
		}
	}
	return false
}

func maskSecret(secret string) string {
	n := len(secret)
	if n <= 8 {
		return "****"
	}
	return secret[:6] + "•••" + secret[n-4:]
}

func cleanStringSlice(items []string) []string {
	out := make([]string, 0, len(items))
	for _, s := range items {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func clampPct(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func trimErrorText(s string) string {
	clean := logging.RedactSecrets(strings.TrimSpace(s))
	if len(clean) > 160 {
		return clean[:160] + "…"
	}
	return clean
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
