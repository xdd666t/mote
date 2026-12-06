package runtime

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"sync"
	"testing"

	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/contract"
	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/persistence"
)

type fakePlugin struct {
	id       string
	order    int
	svc      spi.RuntimeServices
	switched string
	mu       sync.Mutex
}

func (f *fakePlugin) Descriptor() spi.PlatformDescriptor {
	return spi.PlatformDescriptor{
		ID: f.id, DisplayName: "Fake " + f.id, ShortName: f.id, MicroCode: "FK",
		BrandColorLight: "#2563EB", BrandColorDark: "#60A5FA", Order: f.order,
	}
}
func (f *fakePlugin) Init(svc spi.RuntimeServices) { f.svc = svc }
func (f *fakePlugin) ProjectAccount(acc spi.StoredAccount, _ int64) spi.AccountProjection {
	pct := 75
	return spi.AccountProjection{
		ID: acc.ID, Platform: f.id, Title: spi.NonEmptyOr(acc.DisplayName, acc.Identity),
		PlanLabel: "PRO", Health: "healthy", Score: 75, RemainingPct: &pct,
		PrimaryMetric: "75%", CanRefresh: true, CanSwitch: true, EligibleForAuto: true,
	}
}
func (f *fakePlugin) ProjectSummary(accs []spi.StoredAccount, activeID string, nowMs int64) spi.PlatformSummary {
	sum := spi.PlatformSummary{Platform: f.id, Total: len(accs), Healthy: len(accs)}
	for _, a := range accs {
		if a.ID == activeID {
			p := f.ProjectAccount(a, nowMs)
			sum.ActiveAccount = &p
		}
	}
	return sum
}
func (f *fakePlugin) RefreshAccount(_ context.Context, _ spi.StoredAccount, _ bool) (spi.AccountMutation, error) {
	return spi.AccountMutation{Quota: json.RawMessage(`{"pct":90}`), TouchedRefreshed: true}, nil
}
func (f *fakePlugin) SwitchAccount(_ context.Context, acc spi.StoredAccount, _ spi.SwitchOptions) (spi.SwitchResult, error) {
	f.mu.Lock()
	f.switched = acc.ID
	f.mu.Unlock()
	return spi.SwitchResult{Platform: f.id, AccountID: acc.ID, AccountLabel: acc.Identity}, nil
}
func (f *fakePlugin) ImportLocal(_ context.Context, _ string) ([]spi.UpsertAccountCmd, error) {
	return []spi.UpsertAccountCmd{{Platform: f.id, Identity: f.id + "@local.test", DisplayName: "Local " + f.id}}, nil
}
func (f *fakePlugin) ReconcileClient(_ context.Context, _ []spi.StoredAccount, activeID string) (spi.ClientStatus, string) {
	return spi.ClientStatus{Platform: f.id, DisplayName: f.id, Detected: true}, activeID
}
func (f *fakePlugin) ResolveExecutable(_ map[string]string) spi.ExecutableTarget {
	return spi.ExecutableTarget{}
}
func (f *fakePlugin) StopClient(_ context.Context, _ string) error   { return nil }
func (f *fakePlugin) LaunchClient(_ context.Context, _ string) error { return nil }

func (f *fakePlugin) Contract() contract.FeatureContract {
	return contract.FeatureContract{
		ID:          f.id,
		RPCPrefixes: []string{f.id + "."},
		RPCSchemas:  []contract.RPCSchemaEntry{{Method: f.id + ".ping", ReqTS: "void", RespTS: "{ pong: boolean }"}},
	}
}
func (f *fakePlugin) RegisterRPC(reg contract.RPCRegistrar) {
	reg.Register(f.id+".ping", func(_ context.Context, _ json.RawMessage) (any, error) {
		return map[string]any{"pong": true}, nil
	})
}

type fakeRegistrar struct {
	handlers map[string]contract.HandlerFunc
}

func (r *fakeRegistrar) Register(method string, fn contract.HandlerFunc) { r.handlers[method] = fn }
func (r *fakeRegistrar) RegisterHTTPHandler(_ string, _ http.HandlerFunc) {}
func (r *fakeRegistrar) CheckAuth(_ *http.Request) bool                   { return true }
func (r *fakeRegistrar) BaseURL() string                                  { return "http://127.0.0.1:0" }
func (r *fakeRegistrar) AllowCORSHeaders(_ ...string)                     {}

func TestRuntimeMicrokernelEndToEnd(t *testing.T) {
	dir := t.TempDir()
	vault, err := persistence.OpenSecretVault(filepath.Join(dir, "vault.key"))
	if err != nil {
		t.Fatalf("open vault: %v", err)
	}
	var mu sync.Mutex
	var topics []string
	pA := &fakePlugin{id: "alpha", order: 1}
	pB := &fakePlugin{id: "beta", order: 2}
	rt, err := NewRuntimeWithHome(dir, foundation.AppPaths{DataDir: dir, BackupsDir: filepath.Join(dir, "backups")}, nil, vault, nil, func(topic string, _ any) {
		mu.Lock()
		topics = append(topics, topic)
		mu.Unlock()
	}, pA, pB)
	if err != nil {
		t.Fatalf("NewRuntimeWithHome: %v", err)
	}
	defer rt.Close()

	ctx := context.Background()
	reg := &fakeRegistrar{handlers: make(map[string]contract.HandlerFunc)}
	rt.RegisterRPC(reg, RPCDeps{})

	// Custom RPC auto-mounted
	if _, ok := reg.handlers["alpha.ping"]; !ok {
		t.Fatalf("expected custom plugin RPC alpha.ping to be mounted")
	}
	if len(AllContracts(rt.AllPlugins())) != 3 {
		t.Fatalf("expected 3 contracts (core + 2 plugins), got %d", len(AllContracts(rt.AllPlugins())))
	}

	// ImportLocal + Switch + Refresh + Sharded Snapshot isolation
	accs, err := rt.ImportLocal(ctx, "alpha", "")
	if err != nil || len(accs) != 1 {
		t.Fatalf("ImportLocal alpha failed: %v", err)
	}
	if _, err := rt.SwitchAccount(ctx, "alpha", accs[0].ID, spi.SwitchOptions{}); err != nil {
		t.Fatalf("SwitchAccount failed: %v", err)
	}
	if err := rt.RefreshAccount(ctx, "alpha", accs[0].ID, true); err != nil {
		t.Fatalf("RefreshAccount failed: %v", err)
	}
	snapA, err := rt.BuildPlatformSnapshot(ctx, "alpha")
	if err != nil || len(snapA.Accounts) != 1 || snapA.ActiveAccountID != accs[0].ID {
		t.Fatalf("BuildPlatformSnapshot alpha unexpected: %+v err=%v", snapA, err)
	}
	snapB, err := rt.BuildPlatformSnapshot(ctx, "beta")
	if err != nil || len(snapB.Accounts) != 0 || snapB.Revision != 0 {
		t.Fatalf("platform isolation broken for beta: %+v err=%v", snapB, err)
	}
	ov := rt.BuildOverview(ctx)
	if ov.TotalAccounts != 1 || len(ov.Platforms) != 2 || ov.DetectedClients != 2 {
		t.Fatalf("BuildOverview unexpected: %+v", ov)
	}
	tb := rt.BuildTaskbarQuotaSnapshot()
	if len(tb.Platforms) != 1 || tb.Platforms[0].Platform != "alpha" || tb.Platforms[0].PrimaryPct != 75 {
		t.Fatalf("BuildTaskbarQuotaSnapshot unexpected: %+v", tb)
	}
}
