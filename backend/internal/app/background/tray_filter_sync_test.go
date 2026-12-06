package background

import (
	"bytes"
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/tray"
	"mote/backend/internal/core/contract"
)

func TestTraceWriteBatchRefreshesTrayOnAITabFilterUpdate(t *testing.T) {
	dir := t.TempDir()
	var trayUpdateCount atomic.Int32
	g, err := NewRuntimeGraph(Config{
		CustomDataRoot: filepath.Join(dir, "mote-data"),
		ListenAddr:     "127.0.0.1:0",
		SessionToken:   "tray-trace-token",
		RequireToken:   true,
		OnTrayUpdated: func(_ contract.TrayContribution) {
			trayUpdateCount.Add(1)
		},
	})
	if err != nil {
		t.Fatalf("NewRuntimeGraph failed: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = g.Shutdown(ctx)
	}()

	client := &http.Client{
		Timeout:   10 * time.Second,
		Transport: &http.Transport{DisableKeepAlives: true},
	}
	defer client.CloseIdleConnections()
	rpcURL := g.RPCServer.BaseURL() + "/api/rpc"

	callTraceWrite := func(body string) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, rpcURL, bytes.NewBufferString(body))
		req.Header.Set("X-Mote-Token", "tray-trace-token")
		resp, reqErr := client.Do(req)
		if reqErr != nil {
			t.Fatalf("rpc call failed: %v", reqErr)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}
	}

	// 非筛选轨迹键不触发托盘刷新
	callTraceWrite(`{"requestId":"r1","method":"trace.writeBatch","params":{"updates":{"ai.overview_layout":"list"}}}`)
	if got := trayUpdateCount.Load(); got != 0 {
		t.Fatalf("expected 0 tray updates for non-filter trace key, got %d", got)
	}

	// 写入平台筛选轨迹键应立刻触发托盘刷新
	callTraceWrite(`{"requestId":"r2","method":"trace.writeBatch","params":{"updates":{"ai.tab_filter_antigravity":"{\"tagFilters\":[\"付费\"]}"}}}`)
	if got := trayUpdateCount.Load(); got != 1 {
		t.Fatalf("expected 1 tray update after writing ai.tab_filter_antigravity, got %d", got)
	}
}

func TestAITrayFilterAndRecommendationParity(t *testing.T) {
	ov := spi.OverviewSnapshot{
		Platforms: []spi.OverviewPlatformCard{
			{
				Descriptor: spi.PlatformDescriptor{ID: "codex", DisplayName: "Codex", ShortName: "CX"},
				Summary:    spi.PlatformSummary{Platform: "codex", Total: 3},
				Accounts: []spi.AccountProjection{
					{ID: "c-active", Platform: "codex", Title: "active@example.com", TierKey: "TEAM", Health: "healthy", Score: 71, PrimaryMetric: "71%", CanSwitch: true},
					{ID: "c-team", Platform: "codex", Title: "team-best@example.com", TierKey: "TEAM", Health: "healthy", Score: 85, PrimaryMetric: "85%", CanSwitch: true},
					{ID: "c-free", Platform: "codex", Title: "free-100@example.com", TierKey: "FREE", Health: "healthy", Score: 100, PrimaryMetric: "100%", CanSwitch: true},
				},
				ActiveAccountID: "c-active",
			},
			{
				Descriptor: spi.PlatformDescriptor{ID: "antigravity", DisplayName: "Antigravity", ShortName: "AG"},
				Summary:    spi.PlatformSummary{Platform: "antigravity", Total: 2},
				Accounts: []spi.AccountProjection{
					{ID: "ag-other", Platform: "antigravity", Title: "other@gmail.com", TierKey: "ULTRA", Health: "healthy", Score: 99, PrimaryMetric: "99%", CanSwitch: true, SearchHaystack: "other@gmail.com"},
					{ID: "ag-paid", Platform: "antigravity", Title: "paid@gmail.com", TierKey: "PRO", Health: "healthy", Score: 90, PrimaryMetric: "90%", CanSwitch: true, SearchHaystack: "paid@gmail.com 付费"},
				},
				ActiveAccountID: "ag-other",
			},
		},
	}

	contrib := tray.BuildTrayContribution(ov, map[string]string{
		"codex":       `{"tierFilters":["TEAM"]}`,
		"antigravity": `{"query":"付费"}`,
	})
	var codexGroup, agGroup *contract.TrayMenuItemSpec
	for i := range contrib.Items {
		switch contrib.Items[i].ID {
		case "tray_group_codex":
			codexGroup = &contrib.Items[i]
		case "tray_group_antigravity":
			agGroup = &contrib.Items[i]
		}
	}
	if codexGroup == nil || agGroup == nil {
		t.Fatalf("missing platform tray groups: %+v", contrib.Items)
	}
	for _, sub := range codexGroup.Submenu {
		if strings.Contains(sub.Label, "free-100@example.com") {
			t.Fatalf("filtered-out FREE account leaked into tray: %+v", sub)
		}
	}
	foundPaid := false
	for _, sub := range agGroup.Submenu {
		if sub.ID == "tray_antigravity_ag-paid" && strings.Contains(sub.Label, "paid") {
			foundPaid = true
		}
		if sub.ID == "tray_antigravity_ag-other" {
			t.Fatalf("filtered-out account leaked into antigravity tray submenu: %+v", sub)
		}
	}
	if !foundPaid {
		t.Fatalf("expected filtered paid account in antigravity tray submenu: %+v", agGroup.Submenu)
	}
}
