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

	"mote/backend/internal/core/contract"
	"mote/backend/internal/feature/aihub"
)

func TestTraceWriteBatchRefreshesTrayOnAIHubTabFilterUpdate(t *testing.T) {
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
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = g.Shutdown(ctx)
	}()

	client := &http.Client{Timeout: 3 * time.Second}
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
	callTraceWrite(`{"requestId":"r1","method":"trace.writeBatch","params":{"updates":{"aihub.view_mode":"list"}}}`)
	if got := trayUpdateCount.Load(); got != 0 {
		t.Fatalf("expected 0 tray updates for non-filter trace key, got %d", got)
	}

	// 写入平台筛选轨迹键应立刻触发托盘刷新
	callTraceWrite(`{"requestId":"r2","method":"trace.writeBatch","params":{"updates":{"aihub.tab_filter_antigravity":"{\"tagFilters\":[\"付费\"]}"}}}`)
	if got := trayUpdateCount.Load(); got != 1 {
		t.Fatalf("expected 1 tray update after writing aihub.tab_filter_antigravity, got %d", got)
	}
}

func TestAIHubTrayFilterAndRecommendationParity(t *testing.T) {
	nowMs := int64(2_000_000_000_000)
	snap := aihub.HubSnapshot{
		ActiveAccountIDs: map[string]string{
			aihub.PlatformCodex:       "c-active",
			aihub.PlatformAntigravity: "ag-active",
			aihub.PlatformWorkBuddy:   "wb-active",
		},
		CodexAccounts: []aihub.CodexAccountRecord{
			{ID: "c-active", Email: "xdd666tt@gmail.com", PlanType: "team", AuthMode: "oauth", Priority: 0, Quota: &aihub.CodexQuota{HourlyPresent: true, HourlyPercentage: 100, WeeklyPresent: true, WeeklyPercentage: 71}},
			{ID: "c-skewed", Email: "skewed@example.com", PlanType: "team", AuthMode: "oauth", Priority: 1, Quota: &aihub.CodexQuota{HourlyPresent: true, HourlyPercentage: 100, WeeklyPresent: true, WeeklyPercentage: 65}},
			{ID: "c-team", Email: "cure-aghast-bleep@duck.com", PlanType: "team", AuthMode: "oauth", Priority: 2, Quota: &aihub.CodexQuota{HourlyPresent: true, HourlyPercentage: 100, WeeklyPresent: true, WeeklyPercentage: 73}},
			{ID: "c-free", Email: "free-100@example.com", PlanType: "free", AuthMode: "oauth", Priority: 3, Quota: &aihub.CodexQuota{HourlyPresent: true, HourlyPercentage: 100, WeeklyPresent: true, WeeklyPercentage: 100}},
		},
		AntigravityAccounts: []aihub.AntigravityAccountRecord{
			{
				ID: "ag-active", Email: "xdd666a@outlook.com", Priority: 0,
				Quota: &aihub.AntigravityQuota{
					SubscriptionTier: "ULTRA LITE",
					Buckets: []aihub.AntigravityQuotaBucket{
						{Key: "gemini:5h", Group: "gemini", Label: "Gemini · 5h", Percentage: 46},
						{Key: "gemini:weekly", Group: "gemini", Label: "Gemini · Weekly", Percentage: 1},
					},
				},
			},
			{
				ID: "ag-filtered-out", Email: "filtered-out@gmail.com", Priority: 1,
				Quota: &aihub.AntigravityQuota{
					SubscriptionTier: "ULTRA",
					Buckets: []aihub.AntigravityQuotaBucket{
						{Key: "gemini:5h", Group: "gemini", Label: "Gemini · 5h", Percentage: 100},
					},
				},
			},
			{
				ID: "ag-paid", Email: "hds666f@gmail.com", Tags: []string{"付费"}, Priority: 2,
				Quota: &aihub.AntigravityQuota{
					SubscriptionTier: "PRO",
					Buckets: []aihub.AntigravityQuotaBucket{
						{Key: "gemini:5h", Group: "gemini", Label: "Gemini · 5h", Percentage: 0, ResetAt: nowMs - 1000},
						{Key: "gemini:weekly", Group: "gemini", Label: "Gemini · Weekly", Percentage: 100, ResetAt: nowMs + 60_000},
					},
				},
			},
		},
		WorkBuddyAccounts: []aihub.WorkBuddyAccountRecord{
			{ID: "wb-active", Nickname: "路人", Quota: &aihub.WorkBuddyQuota{HasTotalLeft: true, TotalLeft: 3500, Expiring24h: 100, DosageNormal: true}},
			{ID: "wb-rec", Nickname: "淡淡", Quota: &aihub.WorkBuddyQuota{HasTotalLeft: true, TotalLeft: 6435.19, Expiring24h: 100, DosageNormal: true}},
		},
	}

	contrib := aihub.BuildTrayContributionWithOptions(snap, aihub.TrayBuildOptions{
		NowMs: nowMs,
		TabFilters: map[string]string{
			aihub.PlatformCodex:       `{"tierFilters":["ENTERPRISE"]}`,
			aihub.PlatformAntigravity: `{"tagFilters":["付费"]}`,
		},
	})

	var codexGroup, agGroup, wbGroup *contract.TrayMenuItemSpec
	for i := range contrib.Items {
		switch contrib.Items[i].ID {
		case "tray_group_codex":
			codexGroup = &contrib.Items[i]
		case "tray_group_ag":
			agGroup = &contrib.Items[i]
		case "tray_group_wb":
			wbGroup = &contrib.Items[i]
		}
	}
	if codexGroup == nil || agGroup == nil || wbGroup == nil {
		t.Fatalf("missing platform tray groups: %+v", contrib.Items)
	}

	// Codex: free-100 被筛掉不得展示；推荐 cure-aghast-bleep@duck.com
	if len(codexGroup.Submenu) == 0 || codexGroup.Submenu[0].ID != "tray_codex_rec_c-team" || !strings.Contains(codexGroup.Submenu[0].Label, "5h 100% · 7d 73%") {
		t.Fatalf("unexpected Codex rec: %+v", codexGroup.Submenu)
	}
	for _, sub := range codexGroup.Submenu {
		if sub.ID == "tray_codex_c-free" || strings.Contains(sub.Label, "free-100@example.com") {
			t.Fatalf("filtered-out Codex account leaked: %+v", sub)
		}
	}

	// Antigravity: 仅保留 #付费 标签的 hds666f@gmail.com，且过期窗口按 100% 有效余量推荐
	if len(agGroup.Submenu) == 0 || agGroup.Submenu[0].ID != "tray_ag_rec_ag-paid" ||
		!strings.Contains(agGroup.Submenu[0].Label, "[按筛选范围]") ||
		!strings.Contains(agGroup.Submenu[0].Label, "Gemini · 5h 100% · Gemini · Weekly 100%（已重置）") {
		t.Fatalf("unexpected AG rec: %+v", agGroup.Submenu)
	}
	for _, sub := range agGroup.Submenu {
		if sub.ID == "tray_ag_ag-filtered-out" || sub.ID == "tray_ag_ag-active" {
			t.Fatalf("filtered-out AG account leaked: %+v", sub)
		}
	}

	// WorkBuddy: 推荐 淡淡 且展示格式化积分与 24h 到期
	if len(wbGroup.Submenu) == 0 || wbGroup.Submenu[0].ID != "tray_wb_rec_wb-rec" ||
		!strings.Contains(wbGroup.Submenu[0].Label, "淡淡") ||
		!strings.Contains(wbGroup.Submenu[0].Label, "剩余 6,435.19 积分 · 24h到期 100") {
		t.Fatalf("unexpected WB rec: %+v", wbGroup.Submenu)
	}
}
