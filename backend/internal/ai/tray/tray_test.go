package tray

import (
	"context"
	"strings"
	"testing"

	"mote/backend/internal/ai/spi"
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
