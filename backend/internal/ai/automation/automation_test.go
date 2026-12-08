package automation

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/store"
	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/platform"
)

func TestEvaluatePercentGuardPartitionIsolationAndScopes(t *testing.T) {
	low := 5
	highCN := 80
	highIntl := 95
	accs := []spi.StoredAccount{
		{ID: "a1", Platform: "demo", PartitionKey: "cn", GroupID: "g1", Tags: []string{"prod"}},
		{ID: "a2", Platform: "demo", PartitionKey: "intl", GroupID: "g1", Tags: []string{"prod"}},
		{ID: "a3", Platform: "demo", PartitionKey: "cn", GroupID: "g2", Tags: []string{"backup"}},
	}
	projs := []spi.AccountProjection{
		{ID: "a1", PartitionKey: "cn", RemainingPct: &low, Score: 5, CanSwitch: true, EligibleForAuto: true, Health: "healthy"},
		{ID: "a2", PartitionKey: "intl", RemainingPct: &highIntl, Score: 95, CanSwitch: true, EligibleForAuto: true, Health: "healthy"},
		{ID: "a3", PartitionKey: "cn", RemainingPct: &highCN, Score: 80, CanSwitch: true, EligibleForAuto: true, Health: "healthy"},
	}
	dec := EvaluatePercentGuard(spi.PercentAutoSwitchConfig{AutoSwitchEnabled: true, Threshold: 15}, accs, projs, "a1")
	if !dec.ShouldSwitch || dec.CandidateID != "a3" {
		t.Fatalf("expected partition-isolated switch to a3, got %+v", dec)
	}

	// Group scope filtering rejects a3 because a3 is in g2, not g1
	decGroup := EvaluatePercentGuard(spi.PercentAutoSwitchConfig{
		AutoSwitchEnabled: true, Threshold: 15, ScopeMode: "group", CandidateGroupID: "g1",
	}, accs, projs, "a1")
	if decGroup.ShouldSwitch {
		t.Fatalf("expected group scope g1 to exclude g2/intl candidates, got %+v", decGroup)
	}

	// Selected scope picks a3 explicitly
	decSel := EvaluatePercentGuard(spi.PercentAutoSwitchConfig{
		AutoSwitchEnabled: true, Threshold: 15, ScopeMode: "selected", CandidateAccountIDs: []string{"a3"},
	}, accs, projs, "a1")
	if !decSel.ShouldSwitch || decSel.CandidateID != "a3" {
		t.Fatalf("expected selected scope to pick a3, got %+v", decSel)
	}

	// MatchAccountScope checks group + case-insensitive tag match
	if !MatchAccountScope("g1", []string{"Prod", "VIP"}, "g1", []string{"vip"}) {
		t.Fatalf("expected MatchAccountScope true for matching group and tag")
	}
	if MatchAccountScope("g2", []string{"VIP"}, "g1", []string{"vip"}) {
		t.Fatalf("expected MatchAccountScope false on group mismatch")
	}
	if MatchAccountScope("g1", []string{"other"}, "g1", []string{"vip"}) {
		t.Fatalf("expected MatchAccountScope false on tag mismatch")
	}
}

func TestSwitchSafetyCaptureAndRollback(t *testing.T) {
	dir := t.TempDir()
	vault, err := persistence.OpenSecretVault(filepath.Join(dir, "vault.key"))
	if err != nil {
		t.Fatalf("open vault: %v", err)
	}
	repo, err := store.NewRepository(nil, nil)
	if err != nil {
		t.Fatalf("new repo: %v", err)
	}
	defer repo.Close()

	env := &hostenv.Env{
		AppPaths:    foundation.AppPaths{DataDir: dir},
		Home:        dir,
		Isolated:    true,
		SecretVault: vault,
		CredStore:   hostenv.NewMemoryCredentialStore(),
	}
	safety := NewSwitchSafety(repo, env)

	targetFile := filepath.Join(dir, "auth.json")
	if err := os.WriteFile(targetFile, []byte(`{"user":"before"}`), 0o600); err != nil {
		t.Fatalf("write before: %v", err)
	}
	specBefore := platform.CredentialSpec{Service: "demo/cred", Account: "alice", WindowsTarget: "demo/cred", ClearServiceBeforeWrite: true}
	_ = env.CredStore.Write(specBefore, []byte("secret-before"))

	snapID := safety.CaptureSnapshot("demo", []string{targetFile}, []platform.CredentialSpec{{Service: "demo/cred", WindowsTarget: "demo/cred", ClearServiceBeforeWrite: true}})
	if snapID == "" {
		t.Fatalf("expected non-empty snapshot id")
	}

	_ = os.WriteFile(targetFile, []byte(`{"user":"after"}`), 0o600)
	_ = env.CredStore.Write(platform.CredentialSpec{Service: "demo/cred", Account: "bob", WindowsTarget: "demo/cred", ClearServiceBeforeWrite: true}, []byte("secret-after"))

	plat, err := safety.RollbackSnapshot(context.Background(), snapID)
	if err != nil || plat != "demo" {
		t.Fatalf("rollback failed: plat=%s err=%v", plat, err)
	}
	afterRaw, _ := os.ReadFile(targetFile)
	if string(afterRaw) != `{"user":"before"}` {
		t.Fatalf("file not restored: %s", string(afterRaw))
	}
	userAfter, credRaw, ok, _ := env.CredStore.ReadWithUser(platform.CredentialSpec{Service: "demo/cred", WindowsTarget: "demo/cred"})
	if !ok || userAfter != "alice" || string(credRaw) != "secret-before" {
		t.Fatalf("cred not restored: ok=%v user=%s val=%s", ok, userAfter, string(credRaw))
	}
}

type fakeAutoPlugin struct {
	id      string
	pctByID map[string]int
}

func (p *fakeAutoPlugin) Descriptor() spi.PlatformDescriptor {
	return spi.PlatformDescriptor{ID: p.id, DisplayName: p.id}
}
func (p *fakeAutoPlugin) Init(spi.RuntimeServices) {}
func (p *fakeAutoPlugin) ProjectAccount(acc spi.StoredAccount, _ int64) spi.AccountProjection {
	pct := p.pctByID[acc.ID]
	return spi.AccountProjection{
		ID: acc.ID, Platform: p.id, Title: acc.Identity,
		RemainingPct: &pct, Score: float64(pct),
		CanRefresh: true, CanSwitch: true, EligibleForAuto: true, Health: "healthy",
	}
}
func (p *fakeAutoPlugin) ProjectSummary([]spi.StoredAccount, string, int64) spi.PlatformSummary {
	return spi.PlatformSummary{Platform: p.id}
}
func (p *fakeAutoPlugin) RefreshAccount(context.Context, spi.StoredAccount, bool) (spi.AccountMutation, error) {
	return spi.AccountMutation{}, nil
}
func (p *fakeAutoPlugin) SwitchAccount(context.Context, spi.StoredAccount, spi.SwitchOptions) (spi.SwitchResult, error) {
	return spi.SwitchResult{}, nil
}
func (p *fakeAutoPlugin) ImportLocal(context.Context, string) ([]spi.UpsertAccountCmd, error) {
	return nil, nil
}
func (p *fakeAutoPlugin) ReconcileClient(context.Context, []spi.StoredAccount, string) (spi.ClientStatus, string) {
	return spi.ClientStatus{}, ""
}
func (p *fakeAutoPlugin) ResolveExecutable(map[string]string) spi.ExecutableTarget {
	return spi.ExecutableTarget{}
}
func (p *fakeAutoPlugin) StopClient(context.Context, string) error   { return nil }
func (p *fakeAutoPlugin) LaunchClient(context.Context, string) error { return nil }

type fakeHostPort struct {
	mu           sync.Mutex
	plugins      map[string]spi.PlatformPlugin
	refreshed    []string
	failRefresh  map[string]error
	switched     []spi.SwitchOptions
	progressEvts []spi.ProgressEvent
}

func (h *fakeHostPort) AllPlugins() []spi.PlatformPlugin {
	out := make([]spi.PlatformPlugin, 0, len(h.plugins))
	for _, p := range h.plugins {
		out = append(out, p)
	}
	return out
}
func (h *fakeHostPort) Plugin(id string) (spi.PlatformPlugin, bool) {
	p, ok := h.plugins[id]
	return p, ok
}
func (h *fakeHostPort) RefreshAccount(_ context.Context, plat, accID string, _ bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	key := plat + ":" + accID
	h.refreshed = append(h.refreshed, key)
	if err, ok := h.failRefresh[key]; ok {
		return err
	}
	return nil
}
func (h *fakeHostPort) SwitchAccount(_ context.Context, _, _ string, opts spi.SwitchOptions) (spi.SwitchResult, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.switched = append(h.switched, opts)
	return spi.SwitchResult{Platform: opts.Platform, AccountID: opts.AccountID}, nil
}
func (h *fakeHostPort) NotifyPlatformChanged(string)               {}
func (h *fakeHostPort) InvalidateReconcileCache()                  {}
func (h *fakeHostPort) ReconcilePlatform(context.Context, string)  {}
func (h *fakeHostPort) BroadcastProgress(ev spi.ProgressEvent) {
	h.mu.Lock()
	h.progressEvts = append(h.progressEvts, ev)
	h.mu.Unlock()
}

func TestCoordinatorAutoGuardCooldownAndRefreshStrategies(t *testing.T) {
	ctx := context.Background()
	repo, err := store.NewRepository(nil, nil)
	if err != nil {
		t.Fatalf("NewRepository: %v", err)
	}
	defer repo.Close()

	plug := &fakeAutoPlugin{
		id:      "alpha",
		pctByID: map[string]int{"a1": 8, "a2": 90},
	}
	host := &fakeHostPort{
		plugins:     map[string]spi.PlatformPlugin{"alpha": plug},
		failRefresh: map[string]error{},
	}
	env := &hostenv.Env{
		Isolated:  true,
		RiskGuard: hostenv.NewRiskGuardState(),
	}
	var bgWG sync.WaitGroup
	coord := NewCoordinator(repo, env, host, ctx, &bgWG)

	// Seed 2 accounts and enable auto-switch threshold=15
	_, _, _ = repo.UpsertAccount(ctx, spi.UpsertAccountCmd{ID: "a1", Platform: "alpha", Identity: "a1@test"})
	_, _, _ = repo.UpsertAccount(ctx, spi.UpsertAccountCmd{ID: "a2", Platform: "alpha", Identity: "a2@test"})
	_ = repo.SetActiveAccountID(ctx, "alpha", "a1")
	_ = repo.SavePlatformSettings(ctx, "alpha", json.RawMessage(`{"autoSwitch":{"autoSwitchEnabled":true,"threshold":15,"restartOnAutoSwitch":true}}`))

	// First EvaluateAutoGuard triggers switch to a2; second call within cooldown must NOT trigger again
	coord.EvaluateAutoGuard(ctx, "alpha")
	coord.EvaluateAutoGuard(ctx, "alpha")
	if len(host.switched) != 1 || host.switched[0].AccountID != "a2" || host.switched[0].Trigger != "auto" {
		t.Fatalf("expected exactly 1 auto-switch to a2 (second blocked by cooldown), got %+v", host.switched)
	}

	// manual_only mode skips RefreshAllBackground
	gs := spi.DefaultGlobalAISettings()
	gs.RefreshStrategy.Mode = "manual_only"
	_ = repo.SaveGlobalSettings(ctx, gs)
	coord.RefreshAllBackground(ctx)
	if len(host.refreshed) != 0 {
		t.Fatalf("manual_only should skip background refresh, got %v", host.refreshed)
	}

	// local_first mode with ActiveRefreshMinutes > 0 refreshes ONLY active account (a1)
	gs.RefreshStrategy.Mode = "local_first"
	gs.RefreshStrategy.ActiveRefreshMinutes = 15
	_ = repo.SaveGlobalSettings(ctx, gs)
	coord.RefreshAllBackground(ctx)
	if len(host.refreshed) != 1 || host.refreshed[0] != "alpha:a1" {
		t.Fatalf("local_first should refresh active account a1 only, got %v", host.refreshed)
	}

	// RiskGuard cooldown should block immediate re-refresh of a1, but hybrid mode still refreshes a2
	gs.RefreshStrategy.Mode = "hybrid"
	_ = repo.SaveGlobalSettings(ctx, gs)
	coord.RefreshAllBackground(ctx)
	if len(host.refreshed) != 2 || host.refreshed[1] != "alpha:a2" {
		t.Fatalf("expected RiskGuard to skip a1 and refresh a2, got %v", host.refreshed)
	}

	// Quiet hours skips RefreshActiveAccountsOnly even after clearing RiskGuard
	env.RiskGuard = hostenv.NewRiskGuardState()
	now := time.Now()
	gs.RefreshStrategy.QuietHoursEnabled = true
	gs.RefreshStrategy.QuietHoursStart = now.Add(-1 * time.Hour).Format("15:04")
	gs.RefreshStrategy.QuietHoursEnd = now.Add(1 * time.Hour).Format("15:04")
	_ = repo.SaveGlobalSettings(ctx, gs)
	prevLen := len(host.refreshed)
	coord.RefreshActiveAccountsOnly(ctx)
	if len(host.refreshed) != prevLen {
		t.Fatalf("quiet hours should skip RefreshActiveAccountsOnly")
	}

	// LaunchAsyncRefreshTargets batch_refresh runs concurrently and broadcasts final completed progress
	host.failRefresh["alpha:a2"] = errors.New("quota 500")
	taskID := coord.LaunchAsyncRefreshTargets("batch_refresh", []RefreshTarget{
		{Platform: "alpha", AccountID: "a1", Label: "A1"},
		{Platform: "alpha", AccountID: "a2", Label: "A2"},
	}, true)
	bgWG.Wait()
	if taskID == "" || len(host.progressEvts) == 0 {
		t.Fatalf("expected progress events for batch_refresh")
	}
	last := host.progressEvts[len(host.progressEvts)-1]
	if last.Status != "completed" || last.Total != 2 || last.Succeeded != 1 || last.Failed != 1 {
		t.Fatalf("unexpected final batch_refresh progress: %+v", last)
	}
}
