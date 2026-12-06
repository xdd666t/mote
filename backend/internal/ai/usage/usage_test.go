package usage

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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

type mockCycleAndGroupPlugin struct {
	*mockUsagePlugin
	cycleStartMs int64
	cycleEndMs   int64
	cycleResetMs int64
}

func (m *mockCycleAndGroupPlugin) ResolveActiveQuotaCycle(_ context.Context, _ spi.StoredAccount, _ int64) (int64, int64, int64, bool) {
	return m.cycleStartMs, m.cycleEndMs, m.cycleResetMs, true
}

func (m *mockCycleAndGroupPlugin) ResolveEventModelGroup(model string) string {
	if strings.Contains(strings.ToLower(model), "alpha") {
		return "alpha_grp"
	}
	return "beta_grp"
}

func TestProjectWindowQuotaReconcileDebugLogAndModelGroup(t *testing.T) {
	nowMs := int64(1_800_000_000_000)

	// 1. 远端锚点扣减 + 安全封底（正余量封底到 floorClampPct=2，0% 远端保持 0%）
	pct, frac, meta := ProjectWindowQuota(0.50, 50, nowMs-60_000, nowMs+3600_000, nowMs, 60.0, 4, 0, 100.0, "prior", "medium", nil, 2, true)
	if pct != 2 || !meta.Projected || !meta.FloorClamped || frac < 0.019 {
		t.Fatalf("expected floor clamp to 2%%, got pct=%d frac=%.4f meta=%+v", pct, frac, meta)
	}
	zeroPct, _, zeroMeta := ProjectWindowQuota(0.0, 0, nowMs-60_000, nowMs+3600_000, nowMs, 10.0, 1, 0, 100.0, "prior", "medium", nil, 2, true)
	if zeroPct != 0 || zeroMeta.FloorClamped {
		t.Fatalf("expected 0%% anchor to stay 0%% without floor clamp, got pct=%d meta=%+v", zeroPct, zeroMeta)
	}

	// 2. 跨过 ResetAt 时虚拟 100% 起点生效
	resetPct, _, resetMeta := ProjectWindowQuota(0.10, 10, nowMs-3600_000, nowMs-60_000, nowMs, 20.0, 2, 0, 100.0, "prior", "medium", nil, 1, true)
	if resetPct != 80 || !resetMeta.AnchorFromReset || !resetMeta.Projected {
		t.Fatalf("expected cross-reset virtual 100%% -> 80%%, got pct=%d meta=%+v", resetPct, resetMeta)
	}

	// 3. ClassifyReconcileOutcome 跨端断层识别
	kind, _, suppress := ClassifyReconcileOutcome(0.80, 0.80, 0.50, nowMs+3600_000, nowMs+3600_000, 0)
	if kind != "remote_gap" || !suppress {
		t.Fatalf("expected remote_gap + suppress=true, got kind=%s suppress=%v", kind, suppress)
	}
	kind2, _, suppress2 := ClassifyReconcileOutcome(0.80, 0.78, 0.40, nowMs+3600_000, nowMs+3600_000, 1)
	if kind2 != "suspected_remote_gap" || !suppress2 {
		t.Fatalf("expected suspected_remote_gap + suppress=true, got kind=%s suppress=%v", kind2, suppress2)
	}
	kind3, _, suppress3 := ClassifyReconcileOutcome(0.40, 0.35, 0.95, nowMs-1000, nowMs+3600_000, 1)
	if kind3 != "reset_aligned" || suppress3 {
		t.Fatalf("expected reset_aligned + suppress=false, got kind=%s suppress=%v", kind3, suppress3)
	}

	// 4. LiveQuotaDebugLogger 关闭零落盘 / 开启写 JSONL
	logPath := filepath.Join(t.TempDir(), LiveQuotaLogFileName)
	dbg := NewLiveQuotaDebugLoggerWithPath(logPath, nil)
	dbg.EmitDebugLog(false, LiveQuotaLogRecord{Event: "projection", Platform: "nova"}, "disabled")
	if _, err := os.Stat(logPath); !os.IsNotExist(err) {
		t.Fatalf("expected no log file when disabled, err=%v", err)
	}
	dbg.EmitDebugLog(true, LiveQuotaLogRecord{Event: "projection", Platform: "nova", Bucket: "5h"}, "enabled")
	raw, err := os.ReadFile(logPath)
	if err != nil || !strings.Contains(string(raw), `"event":"projection"`) {
		t.Fatalf("expected JSONL line written, err=%v raw=%q", err, string(raw))
	}

	// 5. GetEvents ModelGroup 过滤与 GetDashboard UsageCycleCapable
	repo, err := store.NewRepository(nil, nil)
	if err != nil {
		t.Fatalf("new repo: %v", err)
	}
	defer repo.Close()
	ctx := context.Background()
	_, _, _ = repo.UpsertAccount(ctx, spi.UpsertAccountCmd{Platform: "nova", Identity: "u@nova.dev", SetActive: true})
	now := time.Now().UnixMilli()
	plug := &mockCycleAndGroupPlugin{
		mockUsagePlugin: &mockUsagePlugin{
			id: "nova",
			events: []spi.UsageEvent{
				{ID: "e1", TimestampMs: now - 30_000, Model: "alpha-pro", AccountEmail: "u@nova.dev", InputTokens: 500, OutputTokens: 100, Status: "success"},
				{ID: "e2", TimestampMs: now - 20_000, Model: "beta-mini", AccountEmail: "u@nova.dev", InputTokens: 500, OutputTokens: 100, Status: "success"},
				{ID: "e3", TimestampMs: now - 48*3600*1000, Model: "alpha-pro", AccountEmail: "u@nova.dev", InputTokens: 500, OutputTokens: 100, Status: "success"},
			},
		},
		cycleStartMs: now - 3600_000,
		cycleEndMs:   now,
		cycleResetMs: now + 6*24*3600_000,
	}
	eng := NewEngine(repo, nil, &mockUsageHost{plug: plug})
	page, err := eng.GetEvents(ctx, spi.UsageEventsQuery{Platform: "nova", ModelGroup: "alpha_grp"})
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("expected 2 alpha_grp events, got err=%v len=%d", err, len(page.Items))
	}
	dash, err := eng.GetDashboard(ctx, spi.UsageDashboardQuery{Platform: "nova", Preset: "weeklyQuota"})
	if err != nil || dash.TotalRequests != 2 {
		t.Fatalf("expected 2 events inside custom weeklyQuota cycle (excluding 48h old), got err=%v reqs=%d", err, dash.TotalRequests)
	}
}
