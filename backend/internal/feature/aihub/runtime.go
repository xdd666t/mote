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
	aihubStateKey  = "hub_state_v2"
	maxSnapshots   = 60
)

type persistedHubState struct {
	Accounts       []AccountProfile       `json:"accounts"`
	ActiveAccounts map[string]string      `json:"activeAccounts"` // target -> accountID
	MCPServers     []MCPServerSpec        `json:"mcpServers"`
	Snapshots      []ConfigSnapshotRecord `json:"snapshots"`
}

// Runtime 专注 AI 账号实时额度遥测与本地 CLI 配置一键原子切换（零反代）。
type Runtime struct {
	mu          sync.RWMutex
	paths       foundation.AppPaths
	homeDir     string
	store       *persistence.Store
	vault       *persistence.SecretVault
	logger      *logging.Logger
	onBroadcast func(topic string, payload any)
	state       persistedHubState
}

func NewRuntime(
	paths foundation.AppPaths,
	store *persistence.Store,
	vault *persistence.SecretVault,
	logger *logging.Logger,
	onBroadcast func(topic string, payload any),
) *Runtime {
	return NewRuntimeWithHome(paths, platform.UserHomeDir(), store, vault, logger, onBroadcast)
}

func NewRuntimeWithHome(
	paths foundation.AppPaths,
	homeDir string,
	store *persistence.Store,
	vault *persistence.SecretVault,
	logger *logging.Logger,
	onBroadcast func(topic string, payload any),
) *Runtime {
	r := &Runtime{
		paths:       paths,
		homeDir:     homeDir,
		store:       store,
		vault:       vault,
		logger:      logger,
		onBroadcast: onBroadcast,
		state: persistedHubState{
			Accounts:       make([]AccountProfile, 0),
			ActiveAccounts: make(map[string]string),
			MCPServers:     make([]MCPServerSpec, 0),
			Snapshots:      make([]ConfigSnapshotRecord, 0),
		},
	}
	r.loadState()
	return r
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
		if loaded.ActiveAccounts == nil {
			loaded.ActiveAccounts = make(map[string]string)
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

func (r *Runtime) Snapshot() HubSnapshot {
	r.mu.RLock()
	accounts := make([]AccountProfile, len(r.state.Accounts))
	copy(accounts, r.state.Accounts)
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
	activeMap := make(map[string]string, len(r.state.ActiveAccounts))
	for k, v := range r.state.ActiveAccounts {
		activeMap[k] = v
	}
	r.mu.RUnlock()

	nameByID := make(map[string]string, len(accounts))
	summary := QuotaSummary{TotalAccounts: len(accounts)}
	var sum5h float64
	var winCnt int
	for _, a := range accounts {
		nameByID[a.ID] = a.Name
		if a.QuotaMode != "balance" {
			sum5h += a.Quota5hPct
			winCnt++
		}
		if a.QuotaMode != "window" {
			if strings.EqualFold(a.BalanceCurrency, "CNY") {
				summary.TotalBalanceCNY += a.BalanceAmount
			} else {
				summary.TotalBalanceUSD += a.BalanceAmount
			}
		}
		if a.QuotaMode != "balance" && a.Quota5hPct <= 20 {
			summary.LowQuotaAccounts++
		} else {
			summary.HealthyAccounts++
		}
	}
	if winCnt > 0 {
		summary.AvgWindow5hPct = sum5h / float64(winCnt)
	}

	cliTargets := r.inspectCLITargets(activeMap, nameByID)
	for _, t := range cliTargets {
		if t.ConfigExists {
			summary.DetectedCLICount++
		}
	}

	return HubSnapshot{
		Summary:    summary,
		Accounts:   accounts,
		CLITargets: cliTargets,
		MCPServers: mcps,
		Snapshots:  snaps,
	}
}

func (r *Runtime) broadcastSnapshot() {
	if r.onBroadcast != nil {
		r.onBroadcast("aihub.updated", r.Snapshot())
	}
}

func (r *Runtime) UpsertAccount(ctx context.Context, in AccountUpsertInput) (HubSnapshot, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return r.Snapshot(), fmt.Errorf("账号名称不能为空")
	}
	target := strings.ToLower(strings.TrimSpace(in.Target))
	if target == "" {
		target = "claude"
	}
	provider := strings.ToLower(strings.TrimSpace(in.Provider))
	if provider == "" {
		provider = defaultProviderForTarget(target)
	}
	quotaMode := in.QuotaMode
	if quotaMode != "balance" && quotaMode != "both" {
		quotaMode = "window"
	}
	currency := strings.ToUpper(strings.TrimSpace(in.BalanceCurrency))
	if currency != "CNY" {
		currency = "USD"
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
		cur.Target = target
		cur.Provider = provider
		cur.PlanLabel = strings.TrimSpace(in.PlanLabel)
		cur.BaseURL = strings.TrimSpace(in.BaseURL)
		cur.Model = strings.TrimSpace(in.Model)
		cur.ExtraEnv = in.ExtraEnv
		cur.QuotaMode = quotaMode
		cur.Quota5hPct = clampPct(in.Quota5hPct)
		cur.QuotaWeeklyPct = clampPct(in.QuotaWeeklyPct)
		cur.Reset5hAt = in.Reset5hAt
		cur.ResetWeeklyAt = in.ResetWeeklyAt
		cur.BalanceAmount = in.BalanceAmount
		cur.BalanceCurrency = currency
		cur.BalanceTotal = in.BalanceTotal
		cur.Notes = strings.TrimSpace(in.Notes)
		if sealedKey != "" {
			cur.APIKeySealed = sealedKey
			cur.APIKeyMasked = maskedKey
		}
		cur.UpdatedAt = now
		r.state.Accounts[idx] = cur
	} else {
		r.state.Accounts = append(r.state.Accounts, AccountProfile{
			ID:              "acc_" + randomHex(6),
			Name:            name,
			Target:          target,
			Provider:        provider,
			PlanLabel:       strings.TrimSpace(in.PlanLabel),
			BaseURL:         strings.TrimSpace(in.BaseURL),
			Model:           strings.TrimSpace(in.Model),
			APIKeySealed:    sealedKey,
			APIKeyMasked:    maskedKey,
			ExtraEnv:        in.ExtraEnv,
			Priority:        len(r.state.Accounts),
			QuotaMode:       quotaMode,
			Quota5hPct:      clampPct(in.Quota5hPct),
			QuotaWeeklyPct:  clampPct(in.QuotaWeeklyPct),
			Reset5hAt:       in.Reset5hAt,
			ResetWeeklyAt:   in.ResetWeeklyAt,
			BalanceAmount:   in.BalanceAmount,
			BalanceCurrency: currency,
			BalanceTotal:    in.BalanceTotal,
			ProbeStatus:     "idle",
			Notes:           strings.TrimSpace(in.Notes),
			UpdatedAt:       now,
		})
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
	filtered := make([]AccountProfile, 0, len(r.state.Accounts))
	for _, a := range r.state.Accounts {
		if a.ID != id {
			a.Priority = len(filtered)
			filtered = append(filtered, a)
		}
	}
	r.state.Accounts = filtered
	for t, activeID := range r.state.ActiveAccounts {
		if activeID == id {
			delete(r.state.ActiveAccounts, t)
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

func (r *Runtime) ReorderAccounts(ctx context.Context, orderedIDs []string) (HubSnapshot, error) {
	r.mu.Lock()
	byID := make(map[string]AccountProfile, len(r.state.Accounts))
	for _, a := range r.state.Accounts {
		byID[a.ID] = a
	}
	rebuilt := make([]AccountProfile, 0, len(r.state.Accounts))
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

// ProbeAccountQuota 实测单个账号的实时余额或端点连通性并更新遥测状态。
func (r *Runtime) ProbeAccountQuota(ctx context.Context, accountID string) (HubSnapshot, error) {
	r.mu.RLock()
	var targetAcc *AccountProfile
	for i := range r.state.Accounts {
		if r.state.Accounts[i].ID == accountID {
			cp := r.state.Accounts[i]
			targetAcc = &cp
			break
		}
	}
	r.mu.RUnlock()
	if targetAcc == nil {
		return r.Snapshot(), fmt.Errorf("未找到账号: %s", accountID)
	}

	plainKey := targetAcc.APIKeySealed
	if r.vault != nil && plainKey != "" {
		if opened, err := r.vault.Open(plainKey); err == nil {
			plainKey = opened
		}
	}

	outcome, probeErr := r.probeProviderQuota(ctx, *targetAcc, plainKey)
	now := time.Now().UnixMilli()

	r.mu.Lock()
	for i := range r.state.Accounts {
		if r.state.Accounts[i].ID == accountID {
			r.state.Accounts[i].LastProbedAt = now
			if probeErr != nil {
				r.state.Accounts[i].ProbeStatus = "error"
				r.state.Accounts[i].ProbeMessage = logging.RedactSecrets(probeErr.Error())
			} else {
				r.state.Accounts[i].ProbeStatus = "ok"
				r.state.Accounts[i].ProbeMessage = outcome.Message
				if outcome.BalanceCurrency != "" {
					r.state.Accounts[i].BalanceAmount = outcome.BalanceAmount
					r.state.Accounts[i].BalanceCurrency = outcome.BalanceCurrency
					if outcome.BalanceTotal > 0 {
						r.state.Accounts[i].BalanceTotal = outcome.BalanceTotal
					}
					if r.state.Accounts[i].QuotaMode == "window" {
						r.state.Accounts[i].QuotaMode = "both"
					}
				}
				if outcome.HasWindowPct {
					r.state.Accounts[i].Quota5hPct = outcome.Quota5hPct
				}
			}
			break
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()

	snap := r.Snapshot()
	r.broadcastSnapshot()
	return snap, probeErr
}

// ImportBackupData 从备份恢复 AIHub 账号与 MCP 配置（按 ID 智能合并，不丢弃现有条目）。
func (r *Runtime) ImportBackupData(ctx context.Context, accountsRaw, mcpsRaw json.RawMessage) (int, int, error) {
	var inAccounts []AccountProfile
	if len(accountsRaw) > 0 {
		_ = json.Unmarshal(accountsRaw, &inAccounts)
	}
	var inMCPs []MCPServerSpec
	if len(mcpsRaw) > 0 {
		_ = json.Unmarshal(mcpsRaw, &inMCPs)
	}
	r.mu.Lock()
	accIdx := make(map[string]int, len(r.state.Accounts))
	for i, a := range r.state.Accounts {
		accIdx[a.ID] = i
	}
	accAdded := 0
	for _, a := range inAccounts {
		if strings.TrimSpace(a.Name) == "" {
			continue
		}
		if a.ID == "" {
			a.ID = "acc_" + randomHex(6)
		}
		if idx, ok := accIdx[a.ID]; ok {
			r.state.Accounts[idx] = a
		} else {
			a.Priority = len(r.state.Accounts)
			accIdx[a.ID] = len(r.state.Accounts)
			r.state.Accounts = append(r.state.Accounts, a)
		}
		accAdded++
	}
	mcpIdx := make(map[string]int, len(r.state.MCPServers))
	for i, m := range r.state.MCPServers {
		mcpIdx[m.ID] = i
	}
	mcpAdded := 0
	for _, m := range inMCPs {
		if strings.TrimSpace(m.Name) == "" {
			continue
		}
		if m.ID == "" {
			m.ID = "mcp_" + randomHex(5)
		}
		if idx, ok := mcpIdx[m.ID]; ok {
			r.state.MCPServers[idx] = m
		} else {
			mcpIdx[m.ID] = len(r.state.MCPServers)
			r.state.MCPServers = append(r.state.MCPServers, m)
		}
		mcpAdded++
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return 0, 0, err
	}
	r.broadcastSnapshot()
	return accAdded, mcpAdded, nil
}

func defaultProviderForTarget(target string) string {
	switch target {
	case "claude":
		return "anthropic"
	case "codex":
		return "openai"
	case "gemini", "antigravity":
		return "google"
	default:
		return "custom"
	}
}

func maskSecret(secret string) string {
	n := len(secret)
	if n <= 8 {
		return "****"
	}
	return secret[:6] + "•••" + secret[n-4:]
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

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
