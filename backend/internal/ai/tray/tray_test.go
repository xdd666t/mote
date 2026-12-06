package tray

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/store"
	"mote/backend/internal/core/contract"
	"mote/backend/internal/core/persistence"
)

type mockTrayHandler struct {
	ov           spi.OverviewSnapshot
	lastSwitched string
	lastRefresh  string
}

func (m *mockTrayHandler) BuildOverview(_ context.Context) spi.OverviewSnapshot { return m.ov }
func (m *mockTrayHandler) SwitchAccountFromTray(_ context.Context, p, id string) error {
	m.lastSwitched = p + ":" + id
	return nil
}
func (m *mockTrayHandler) RefreshFromTray(_ context.Context, scope string) error {
	m.lastRefresh = scope
	return nil
}

func TestTrayContributionAndTaskbarSnapshotGeneric(t *testing.T) {
	pctHigh := 88
	pctLow := 12
	act := spi.AccountProjection{
		ID:            "a1",
		Platform:      "nova",
		Title:         "alice@example.com",
		PlanLabel:     "PRO",
		Health:        "low",
		Score:         12,
		RemainingPct:  &pctLow,
		PrimaryMetric: "12%",
		CanSwitch:     true,
		QuotaChips: []spi.QuotaChip{
			{Label: "5h", Percentage: 12, ValueText: "12%"},
			{Label: "7d", Percentage: 65, ValueText: "65%"},
		},
	}
	rec := spi.AccountProjection{
		ID:              "a2",
		Platform:        "nova",
		Title:           "bob@example.com",
		PlanLabel:       "PRO",
		Health:          "healthy",
		Score:           88,
		RemainingPct:    &pctHigh,
		PrimaryMetric:   "88%",
		CanSwitch:       true,
		RecommendReason: "余量充沛",
	}
	ov := spi.OverviewSnapshot{
		UpdatedAtMs: 1700000000000,
		Platforms: []spi.OverviewPlatformCard{{
			Descriptor: spi.PlatformDescriptor{
				ID: "nova", DisplayName: "Nova AI", ShortName: "NV", MicroCode: "NV",
				BrandColorLight: "#2563EB", BrandColorDark: "#60A5FA", GlyphKind: "spark",
			},
			ActiveAccountID: "a1",
			Summary:         spi.PlatformSummary{Platform: "nova", Total: 2, ActiveAccount: &act},
			Accounts:        []spi.AccountProjection{act, rec},
		}},
	}

	tb := BuildTaskbarQuotaSnapshot(ov)
	if len(tb.Platforms) != 1 || tb.Platforms[0].MicroCode != "NV" || !tb.Platforms[0].HasAlert || tb.Platforms[0].PrimaryPct != 12 || tb.Platforms[0].SecondaryPct != 65 {
		t.Fatalf("unexpected taskbar snapshot: %+v", tb)
	}

	h := &mockTrayHandler{ov: ov}
	svc := NewService(nil, h)
	contrib := svc.TrayContribution()
	if len(contrib.TooltipFragments) != 1 || contrib.TooltipFragments[0] != "NV 12%" {
		t.Fatalf("unexpected tooltip fragments: %+v", contrib.TooltipFragments)
	}
	if len(contrib.Items) != 1 || len(contrib.Items[0].Submenu) < 4 {
		t.Fatalf("unexpected tray menu items: %+v", contrib.Items)
	}
	if !strings.Contains(contrib.Items[0].Submenu[0].Label, "bob") {
		t.Fatalf("expected recommended candidate bob first, got: %s", contrib.Items[0].Submenu[0].Label)
	}

	handled, err := svc.HandleTrayAction(context.Background(), ActionSwitchPrefix+"nova:a2")
	if !handled || err != nil || h.lastSwitched != "nova:a2" {
		t.Fatalf("switch action failed: handled=%v err=%v last=%s", handled, err, h.lastSwitched)
	}
}

func TestTrayFilterMatchesFrontendAccountTabFilterSchema(t *testing.T) {
	coreStore, err := persistence.OpenStore(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatalf("open core store: %v", err)
	}
	defer coreStore.Close()
	if err := coreStore.RegisterTraceNamespace(contract.TraceNamespace{
		Prefix: "ai",
		Defaults: map[string]string{
			TabFilterTracePfx + "nova": "",
			CurrentFirstTraceKey:       "true",
		},
	}); err != nil {
		t.Fatalf("register trace namespace: %v", err)
	}
	repo, err := store.NewRepository(coreStore, nil)
	if err != nil {
		t.Fatalf("new repo: %v", err)
	}
	defer repo.Close()

	// 写入与前端 AccountTabFilterState 完全一致的 JSON 字段 + ai.current_first=false
	filterJSON := `{"query":"team","groupFilters":["g1"],"tierFilters":["PRO"],"healthFilters":["expiring"],"tagFilters":["vip"],"checkinFilter":"unchecked","sortBy":"recent"}`
	if _, err := coreStore.WriteTraceBatch(context.Background(), map[string]string{
		TabFilterTracePfx + "nova": filterJSON,
		CurrentFirstTraceKey:       "false",
	}, 1700000000000); err != nil {
		t.Fatalf("update traces: %v", err)
	}

	pctA, pctB, pctC := 60, 80, 95
	a1 := spi.AccountProjection{
		ID: "a1", Platform: "nova", Title: "team-active@nova.dev", PlanLabel: "PRO", TierKey: "PRO",
		GroupID: "g1", Tags: []string{"vip"}, Health: "healthy", ExpiringSoon: true,
		CanSwitch: true, CanCheckin: true, CheckedInToday: false,
		RemainingPct: &pctA, PrimaryMetric: "60%", LastUsedAt: 1000,
		SearchHaystack: "team-active@nova.dev",
	}
	a2 := spi.AccountProjection{
		ID: "a2", Platform: "nova", Title: "team-recent@nova.dev", PlanLabel: "PRO", TierKey: "PRO",
		GroupID: "g1", Tags: []string{"vip"}, Health: "healthy", ExpiringSoon: true,
		CanSwitch: true, CanCheckin: true, CheckedInToday: false,
		RemainingPct: &pctB, PrimaryMetric: "80%", LastUsedAt: 9000,
		SearchHaystack: "team-recent@nova.dev",
	}
	a3 := spi.AccountProjection{
		ID: "a3", Platform: "nova", Title: "team-other@nova.dev", PlanLabel: "FREE", TierKey: "FREE",
		GroupID: "g2", Tags: []string{"other"}, Health: "healthy", ExpiringSoon: false,
		CanSwitch: true, CanCheckin: true, CheckedInToday: true,
		RemainingPct: &pctC, PrimaryMetric: "95%", LastUsedAt: 9999,
		SearchHaystack: "team-other@nova.dev",
	}
	ov := spi.OverviewSnapshot{
		UpdatedAtMs: 1700000000000,
		Platforms: []spi.OverviewPlatformCard{{
			Descriptor: spi.PlatformDescriptor{
				ID: "nova", DisplayName: "Nova AI", ShortName: "NV", MicroCode: "NV",
			},
			ActiveAccountID: "a1",
			Summary:         spi.PlatformSummary{Platform: "nova", Total: 3, ActiveAccount: &a1},
			Accounts:        []spi.AccountProjection{a1, a2, a3},
		}},
	}

	svc := NewService(repo, &mockTrayHandler{ov: ov})
	contrib := svc.TrayContribution()
	if len(contrib.Items) != 1 {
		t.Fatalf("expected 1 platform submenu, got %+v", contrib.Items)
	}
	var accountLabels []string
	for _, it := range contrib.Items[0].Submenu {
		if strings.HasPrefix(it.ID, "tray_nova_") && strings.HasPrefix(it.ActionID, ActionSwitchPrefix) {
			accountLabels = append(accountLabels, it.Label)
		}
	}
	// a3 应被过滤掉；因 sortBy=recent 且 current_first=false，a2(LastUsedAt=9000) 应排在 a1(1000) 之前
	if len(accountLabels) < 2 {
		t.Fatalf("expected filtered switch items, got %v", accountLabels)
	}
	for _, lbl := range accountLabels {
		if strings.Contains(lbl, "team-other") {
			t.Fatalf("expected team-other filtered out, got %v", accountLabels)
		}
	}
	if !strings.Contains(accountLabels[0], "team-recent") {
		t.Fatalf("expected team-recent first when sortBy=recent & currentFirst=false, got %v", accountLabels)
	}
}
