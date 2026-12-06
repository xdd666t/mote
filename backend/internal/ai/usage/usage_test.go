package usage

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/store"
)

type mockUsagePlugin struct {
	id     string
	events []spi.UsageEvent
}

func (m *mockUsagePlugin) Descriptor() spi.PlatformDescriptor {
	return spi.PlatformDescriptor{ID: m.id, DisplayName: "Demo", SupportsUsage: true}
}
func (m *mockUsagePlugin) Init(_ spi.RuntimeServices) {}
func (m *mockUsagePlugin) ProjectAccount(acc spi.StoredAccount, _ int64) spi.AccountProjection {
	return spi.AccountProjection{ID: acc.ID, Platform: m.id, Title: acc.Identity}
}
func (m *mockUsagePlugin) ProjectSummary(accs []spi.StoredAccount, _ string, _ int64) spi.PlatformSummary {
	return spi.PlatformSummary{Platform: m.id, Total: len(accs)}
}
func (m *mockUsagePlugin) RefreshAccount(_ context.Context, _ spi.StoredAccount, _ bool) (spi.AccountMutation, error) {
	return spi.AccountMutation{}, nil
}
func (m *mockUsagePlugin) SwitchAccount(_ context.Context, _ spi.StoredAccount, _ spi.SwitchOptions) (spi.SwitchResult, error) {
	return spi.SwitchResult{}, nil
}
func (m *mockUsagePlugin) ImportLocal(_ context.Context, _ string) ([]spi.UpsertAccountCmd, error) {
	return nil, nil
}
func (m *mockUsagePlugin) ReconcileClient(_ context.Context, _ []spi.StoredAccount, _ string) (spi.ClientStatus, string) {
	return spi.ClientStatus{}, ""
}
func (m *mockUsagePlugin) ResolveExecutable(_ map[string]string) spi.ExecutableTarget {
	return spi.ExecutableTarget{}
}
func (m *mockUsagePlugin) StopClient(_ context.Context, _ string) error   { return nil }
func (m *mockUsagePlugin) LaunchClient(_ context.Context, _ string) error { return nil }

func (m *mockUsagePlugin) UsageCapabilities() spi.UsageCapabilities {
	return spi.UsageCapabilities{Platform: m.id, Mode: "token_full", SourceKind: "local", HasCacheMetrics: true}
}
func (m *mockUsagePlugin) PricingRates() []spi.PricingRate { return nil }
func (m *mockUsagePlugin) UsageAccountKey(acc spi.StoredAccount) string {
	return acc.Identity
}
func (m *mockUsagePlugin) ScanOrFetchEvents(_ context.Context, _ spi.UsageScanReq) (spi.UsageScanResult, error) {
	return spi.UsageScanResult{Events: m.events, FoundLocal: true, SyncStatus: "ok"}, nil
}
func (m *mockUsagePlugin) BuildAccountUsageSummary(_ context.Context, acc spi.StoredAccount, events []spi.UsageEvent, _ []spi.PricingRate, _ string, _ int64) spi.AccountUsageSummary {
	return spi.AccountUsageSummary{AccountID: acc.ID, AccountKey: acc.Identity, RequestCount: len(events)}
}
func (m *mockUsagePlugin) OnQuotaUpdated(_ context.Context, _ spi.StoredAccount, _ json.RawMessage, _ int64) {
}
func (m *mockUsagePlugin) CreditsLedger(_ context.Context, _ string) []spi.CreditsDeltaEntry {
	return nil
}
func (m *mockUsagePlugin) SmartRefreshTelemetry() *spi.SmartRefreshStatus { return nil }

type mockUsageHost struct {
	plug spi.PlatformPlugin
}

func (h *mockUsageHost) Plugin(id string) (spi.PlatformPlugin, bool) {
	if h.plug.Descriptor().ID == id {
		return h.plug, true
	}
	return nil, false
}
func (h *mockUsageHost) BroadcastUsageUpdated(_ string) {}

func TestUsageEngineAnalyticsAndAnomalyDetection(t *testing.T) {
	repo, err := store.NewRepository(nil, nil)
	if err != nil {
		t.Fatalf("new repo: %v", err)
	}
	defer repo.Close()
	ctx := context.Background()
	_, _, _ = repo.UpsertAccount(ctx, spi.UpsertAccountCmd{
		Platform: "nova", Identity: "u@example.com", SetActive: true,
	})

	now := time.Now().UnixMilli()
	plug := &mockUsagePlugin{
		id: "nova",
		events: []spi.UsageEvent{
			{ID: "e1", ConversationID: "c1", TimestampMs: now - 60_000, Model: "anthropic/claude-4.5-sonnet", AccountEmail: "u@example.com", InputTokens: 2000, CacheReadTokens: 18000, OutputTokens: 500, Status: "success"},
			{ID: "e2", ConversationID: "c1", TimestampMs: now - 30_000, Model: "claude-sonnet-4-5", AccountEmail: "u@example.com", InputTokens: 20000, CacheReadTokens: 0, OutputTokens: 400, Status: "success"},
		},
	}
	eng := NewEngine(repo, nil, &mockUsageHost{plug: plug})

	dash, err := eng.GetDashboard(ctx, spi.UsageDashboardQuery{Platform: "nova", Preset: "24h"})
	if err != nil {
		t.Fatalf("GetDashboard failed: %v", err)
	}
	if dash.TotalRequests != 2 || len(dash.Models) != 1 || dash.Models[0].ID != "claude-sonnet-4-5" || dash.CostUsd == nil || *dash.CostUsd <= 0 {
		t.Fatalf("unexpected dashboard: %+v", dash)
	}

	page, err := eng.GetEvents(ctx, spi.UsageEventsQuery{Platform: "nova"})
	if err != nil {
		t.Fatalf("GetEvents failed: %v", err)
	}
	if page.AnomalyCount != 1 || len(page.Items) != 2 {
		t.Fatalf("expected 1 cache cleared anomaly, got %+v", page)
	}

	tl := NewTimelineStore("")
	tl.Record("nova", "a@x.com", 1000, 2)
	tl.Record("nova", "b@x.com", 2000, 2)
	if got := tl.KeyAt("nova", 1500); got != "a@x.com" {
		t.Fatalf("timeline lookup failed: %s", got)
	}
	if got := tl.KeyAt("nova", 2500); got != "b@x.com" {
		t.Fatalf("timeline lookup failed: %s", got)
	}
}
