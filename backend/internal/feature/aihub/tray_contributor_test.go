package aihub

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"mote/backend/internal/core/contract"
	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/persistence"
)

func findTrayGroup(items []contract.TrayMenuItemSpec, id string) *contract.TrayMenuItemSpec {
	for i := range items {
		if items[i].ID == id {
			return &items[i]
		}
	}
	return nil
}

func TestBuildTrayContribution(t *testing.T) {
	snap := HubSnapshot{
		ActiveAccountIDs: map[string]string{
			PlatformCodex:       "c1",
			PlatformAntigravity: "a1",
			PlatformWorkBuddy:   "w1",
		},
		CodexAccounts: []CodexAccountRecord{
			{ID: "c1", Email: "cur@example.com", AuthMode: "oauth", Quota: &CodexQuota{HourlyPresent: true, HourlyPercentage: 25, WeeklyPresent: true, WeeklyPercentage: 60}},
			{ID: "c2", Email: "full@example.com", AuthMode: "oauth", Quota: &CodexQuota{HourlyPresent: true, HourlyPercentage: 100, WeeklyPresent: true, WeeklyPercentage: 95}},
		},
		AntigravityAccounts: []AntigravityAccountRecord{
			{ID: "a1", Email: "ag@example.com", Quota: &AntigravityQuota{Buckets: []AntigravityQuotaBucket{{Key: "claude:5h", Percentage: 80}}}},
		},
		WorkBuddyAccounts: []WorkBuddyAccountRecord{
			{ID: "w1", Nickname: "路人", Quota: &WorkBuddyQuota{HasTotalLeft: true, TotalLeft: 1240, DosageNormal: true}},
			{ID: "w2", Nickname: "淡淡", Quota: &WorkBuddyQuota{HasTotalLeft: true, TotalLeft: 6435.19, Expiring24h: 100, DosageNormal: true}},
		},
	}

	contrib := BuildTrayContribution(snap)
	joinedTip := strings.Join(contrib.TooltipFragments, " | ")
	if !strings.Contains(joinedTip, "Codex 25%/60%") || !strings.Contains(joinedTip, "AG 80%") || !strings.Contains(joinedTip, "WB 1240分") {
		t.Fatalf("unexpected tray tooltip fragments: %q", joinedTip)
	}

	codexGroup := findTrayGroup(contrib.Items, "tray_group_codex")
	if codexGroup == nil {
		t.Fatalf("expected tray_group_codex, got %+v", contrib.Items)
	}
	foundCodexRec := false
	for _, sub := range codexGroup.Submenu {
		if sub.ID == "tray_codex_rec_c2" &&
			strings.Contains(sub.Label, "full@example.com") &&
			strings.Contains(sub.Label, "5h 100% · 7d 95%") &&
			sub.ActionID == "aihub:switch:codex:c2" {
			foundCodexRec = true
		}
	}
	if !foundCodexRec {
		t.Fatalf("expected Codex recommended item matching overview format, got: %+v", codexGroup.Submenu)
	}

	wbGroup := findTrayGroup(contrib.Items, "tray_group_wb")
	if wbGroup == nil {
		t.Fatalf("expected tray_group_wb, got %+v", contrib.Items)
	}
	foundWBRec := false
	for _, sub := range wbGroup.Submenu {
		if sub.ID == "tray_wb_rec_w2" &&
			strings.Contains(sub.Label, "淡淡") &&
			strings.Contains(sub.Label, "剩余 6,435.19 积分 · 24h到期 100") &&
			sub.ActionID == "aihub:switch:workbuddy:w2" {
			foundWBRec = true
		}
	}
	if !foundWBRec {
		t.Fatalf("expected WorkBuddy recommended item, got: %+v", wbGroup.Submenu)
	}
}

func TestBuildTrayContributionRespectsTabFiltersAndHidesFilteredOutAccounts(t *testing.T) {
	nowMs := int64(2_000_000_000_000)
	snap := HubSnapshot{
		ActiveAccountIDs: map[string]string{
			PlatformCodex:       "c-active",
			PlatformAntigravity: "ag-active",
			PlatformWorkBuddy:   "wb-active",
			PlatformCursor:      "cur-active",
		},
		CodexAccounts: []CodexAccountRecord{
			{ID: "c-active", Email: "active@gmail.com", PlanType: "team", AuthMode: "oauth", Priority: 0, Quota: &CodexQuota{HourlyPresent: true, HourlyPercentage: 100, WeeklyPresent: true, WeeklyPercentage: 71}},
			{ID: "c-free", Email: "free-100@gmail.com", PlanType: "free", AuthMode: "oauth", Priority: 1, Quota: &CodexQuota{HourlyPresent: true, HourlyPercentage: 100, WeeklyPresent: true, WeeklyPercentage: 100}},
			{ID: "c-team", Email: "cure-aghast-bleep@duck.com", PlanType: "team", AuthMode: "oauth", Priority: 2, Quota: &CodexQuota{HourlyPresent: true, HourlyPercentage: 100, WeeklyPresent: true, WeeklyPercentage: 73}},
		},
		AntigravityAccounts: []AntigravityAccountRecord{
			{
				ID: "ag-active", Email: "xdd666a@outlook.com", Priority: 0,
				Quota: &AntigravityQuota{
					SubscriptionTier: "ULTRA LITE",
					Buckets: []AntigravityQuotaBucket{
						{Key: "gemini:5h", Group: "gemini", Label: "Gemini · 5h", Percentage: 46},
						{Key: "gemini:weekly", Group: "gemini", Label: "Gemini · Weekly", Percentage: 1},
					},
				},
			},
			{
				ID: "ag-untagged", Email: "untagged-100@gmail.com", Priority: 1,
				Quota: &AntigravityQuota{
					SubscriptionTier: "ULTRA",
					Buckets: []AntigravityQuotaBucket{
						{Key: "gemini:5h", Group: "gemini", Label: "Gemini · 5h", Percentage: 100},
						{Key: "claude:5h", Group: "claude", Label: "Claude · 5h", Percentage: 100},
					},
				},
			},
			{
				ID: "ag-paid", Email: "hds666f@gmail.com", Tags: []string{"付费"}, Priority: 2,
				Quota: &AntigravityQuota{
					SubscriptionTier: "PRO",
					Buckets: []AntigravityQuotaBucket{
						{Key: "gemini:5h", Group: "gemini", Label: "Gemini · 5h", Percentage: 100},
						{Key: "gemini:weekly", Group: "gemini", Label: "Gemini · Weekly", Percentage: 100},
					},
				},
			},
		},
		WorkBuddyAccounts: []WorkBuddyAccountRecord{
			{ID: "wb-active", Nickname: "路人", Quota: &WorkBuddyQuota{HasTotalLeft: true, TotalLeft: 3500, Expiring24h: 100, DosageNormal: true}},
			{ID: "wb-noexp", Nickname: "高分无到期", Quota: &WorkBuddyQuota{HasTotalLeft: true, TotalLeft: 9999, Expiring24h: 0, DosageNormal: true}},
			{ID: "wb-exp", Nickname: "淡淡", Quota: &WorkBuddyQuota{HasTotalLeft: true, TotalLeft: 6435.19, Expiring24h: 100, DosageNormal: true}},
		},
		CursorAccounts: []CursorAccountRecord{
			{ID: "cur-active", Email: "cur-a@example.com", MembershipType: "pro", Quota: &CursorQuota{HasUsage: true, RemainingPercent: 30}},
			{ID: "cur-hidden", Email: "cur-hidden@example.com", MembershipType: "free", Quota: &CursorQuota{HasUsage: true, RemainingPercent: 100}},
			{ID: "cur-pro", Email: "cur-pro@example.com", MembershipType: "pro", Quota: &CursorQuota{HasUsage: true, RemainingPercent: 88}},
		},
	}

	contrib := BuildTrayContributionWithOptions(snap, TrayBuildOptions{
		NowMs: nowMs,
		TabFilters: map[string]string{
			PlatformCodex:       `{"tierFilters":["ENTERPRISE"]}`,
			PlatformAntigravity: `{"tagFilters":["付费"]}`,
			PlatformWorkBuddy:   `{"healthFilters":["expiring"]}`,
			PlatformCursor:      `{"tierFilters":["PRO"]}`,
		},
	})

	// 1. Codex: free-100 被筛掉，不能出现在菜单和推荐中；推荐 cure-aghast-bleep@duck.com 且标明按筛选范围
	codexGroup := findTrayGroup(contrib.Items, "tray_group_codex")
	if codexGroup == nil {
		t.Fatal("missing tray_group_codex")
	}
	foundCodexRec := false
	for _, sub := range codexGroup.Submenu {
		if sub.ID == "tray_codex_c-free" || strings.Contains(sub.Label, "free-100@gmail.com") {
			t.Fatalf("filtered-out Codex account must not appear in tray submenu: %+v", sub)
		}
		if sub.ID == "tray_codex_rec_c-team" && strings.Contains(sub.Label, "[按筛选范围]") && strings.Contains(sub.Label, "5h 100% · 7d 73%") {
			foundCodexRec = true
		}
	}
	if !foundCodexRec {
		t.Fatalf("expected filtered Codex recommendation, got %+v", codexGroup.Submenu)
	}

	// 2. Antigravity: 仅保留带 #付费 标签的 hds666f@gmail.com；未带标签的 ag-active 与 untagged-100 绝不能出现在子菜单列表中
	agGroup := findTrayGroup(contrib.Items, "tray_group_ag")
	if agGroup == nil {
		t.Fatal("missing tray_group_ag")
	}
	if !strings.Contains(agGroup.Label, "xdd666a@outlook.com") {
		t.Fatalf("expected active AG account in header, got %q", agGroup.Label)
	}
	foundAGRec := false
	foundAGPaidRow := false
	for _, sub := range agGroup.Submenu {
		if sub.ID == "tray_ag_ag-untagged" || sub.ID == "tray_ag_ag-active" || strings.Contains(sub.Label, "untagged-100@gmail.com") {
			t.Fatalf("filtered-out Antigravity account leaked into tray submenu: %+v", sub)
		}
		if sub.ID == "tray_ag_rec_ag-paid" &&
			strings.Contains(sub.Label, "[按筛选范围]") &&
			strings.Contains(sub.Label, "hds666f@gmail.com") &&
			strings.Contains(sub.Label, "Gemini · 5h 100% · Gemini · Weekly 100%") {
			foundAGRec = true
		}
		if sub.ID == "tray_ag_ag-paid" {
			foundAGPaidRow = true
		}
	}
	if !foundAGRec || !foundAGPaidRow {
		t.Fatalf("expected filtered AG recommendation and row, got %+v", agGroup.Submenu)
	}

	// 3. WorkBuddy: healthFilters=["expiring"] 排除高分无到期账号
	wbGroup := findTrayGroup(contrib.Items, "tray_group_wb")
	if wbGroup == nil {
		t.Fatal("missing tray_group_wb")
	}
	foundWBRec := false
	for _, sub := range wbGroup.Submenu {
		if sub.ID == "tray_wb_wb-noexp" || strings.Contains(sub.Label, "高分无到期") {
			t.Fatalf("filtered-out WorkBuddy account leaked into tray submenu: %+v", sub)
		}
		if sub.ID == "tray_wb_rec_wb-exp" && strings.Contains(sub.Label, "[按筛选范围]") && strings.Contains(sub.Label, "淡淡") {
			foundWBRec = true
		}
	}
	if !foundWBRec {
		t.Fatalf("expected filtered WorkBuddy recommendation, got %+v", wbGroup.Submenu)
	}

	// 4. Cursor: tierFilters=["PRO"] 排除 FREE 账号并给出推荐
	curGroup := findTrayGroup(contrib.Items, "tray_group_cursor")
	if curGroup == nil {
		t.Fatal("missing tray_group_cursor")
	}
	foundCurRec := false
	for _, sub := range curGroup.Submenu {
		if sub.ID == "tray_cursor_cur-hidden" || strings.Contains(sub.Label, "cur-hidden@example.com") {
			t.Fatalf("filtered-out Cursor account leaked into tray submenu: %+v", sub)
		}
		if sub.ID == "tray_cursor_rec_cur-pro" && strings.Contains(sub.Label, "[按筛选范围]") {
			foundCurRec = true
		}
	}
	if !foundCurRec {
		t.Fatalf("expected filtered Cursor recommendation, got %+v", curGroup.Submenu)
	}

	// 5. 全部被筛空时不展示任何账号行或推荐行
	emptyContrib := BuildTrayContributionWithOptions(snap, TrayBuildOptions{
		NowMs: nowMs,
		TabFilters: map[string]string{
			PlatformAntigravity: `{"searchQuery":"no-such-account"}`,
		},
	})
	emptyAG := findTrayGroup(emptyContrib.Items, "tray_group_ag")
	if emptyAG == nil {
		t.Fatal("missing tray_group_ag for empty filter result")
	}
	if len(emptyAG.Submenu) != 1 || emptyAG.Submenu[0].ID != "tray_ag_refresh" {
		t.Fatalf("expected only refresh item when filter matches 0 accounts, got %+v", emptyAG.Submenu)
	}
}

func TestBuildTrayContributionRecommendationParityAndEffectiveQuota(t *testing.T) {
	nowMs := int64(2_000_000_000_000)

	// 1. Codex: 按 min(5h, 7d) 评分而非均值，且支持到期窗口 100% 预测
	snap := HubSnapshot{
		ActiveAccountIDs: map[string]string{
			PlatformCodex:       "c-active",
			PlatformAntigravity: "ag-active",
		},
		CodexAccounts: []CodexAccountRecord{
			{ID: "c-active", Email: "active@example.com", AuthMode: "oauth", Quota: &CodexQuota{HourlyPresent: true, HourlyPercentage: 10, WeeklyPresent: true, WeeklyPercentage: 10}},
			// 旧逻辑均值 85，但 min=70
			{ID: "c-skewed", Email: "skewed@example.com", AuthMode: "oauth", Priority: 1, Quota: &CodexQuota{HourlyPresent: true, HourlyPercentage: 100, WeeklyPresent: true, WeeklyPercentage: 70}},
			// 均衡 min=80，应胜过 skewed
			{ID: "c-balanced", Email: "balanced@example.com", AuthMode: "oauth", Priority: 2, Quota: &CodexQuota{HourlyPresent: true, HourlyPercentage: 80, WeeklyPresent: true, WeeklyPercentage: 80}},
			// 5h 已过重置点（0% -> 预测 100%），7d 90% -> min=90，应成为最终推荐
			{ID: "c-expired", Email: "expired@example.com", AuthMode: "oauth", Priority: 3, Quota: &CodexQuota{
				HourlyPresent: true, HourlyPercentage: 0, HourlyResetAt: nowMs - 1000,
				WeeklyPresent: true, WeeklyPercentage: 90, WeeklyResetAt: nowMs + 60_000,
			}},
		},
		AntigravityAccounts: []AntigravityAccountRecord{
			{ID: "ag-active", Email: "ag-active@example.com", Quota: &AntigravityQuota{
				Buckets: []AntigravityQuotaBucket{{Key: "gemini:5h", Group: "gemini", Label: "Gemini · 5h", Percentage: 5}},
			}},
			// Claude 更高、Tier 更高且 ResetAt 已过（0% -> 预测 100%）
			{ID: "ag-pro", Email: "ag-pro@example.com", Priority: 2, Quota: &AntigravityQuota{
				SubscriptionTier: "PRO",
				Buckets: []AntigravityQuotaBucket{
					{Key: "gemini:5h", Group: "gemini", Label: "Gemini · 5h", Percentage: 0, ResetAt: nowMs - 5000},
					{Key: "claude:5h", Group: "claude", Label: "Claude · 5h", Percentage: 100, ResetAt: nowMs + 60_000},
				},
			}},
			{ID: "ag-free", Email: "ag-free@example.com", Priority: 1, Quota: &AntigravityQuota{
				SubscriptionTier: "FREE",
				Buckets: []AntigravityQuotaBucket{
					{Key: "gemini:5h", Group: "gemini", Label: "Gemini · 5h", Percentage: 100},
					{Key: "claude:5h", Group: "claude", Label: "Claude · 5h", Percentage: 100},
				},
			}},
		},
	}

	contrib := BuildTrayContributionWithOptions(snap, TrayBuildOptions{NowMs: nowMs})
	codexGroup := findTrayGroup(contrib.Items, "tray_group_codex")
	if codexGroup == nil || len(codexGroup.Submenu) == 0 || codexGroup.Submenu[0].ID != "tray_codex_rec_c-expired" {
		t.Fatalf("expected expired-restored Codex account to win, got %+v", codexGroup)
	}
	if !strings.Contains(codexGroup.Submenu[0].Label, "5h 100% · 7d 90%（窗口已刷新）") {
		t.Fatalf("unexpected Codex expired recommendation label: %q", codexGroup.Submenu[0].Label)
	}

	// 去掉 c-expired 后应由 c-balanced（min=80）胜过 c-skewed（min=70, avg=85）
	snap.CodexAccounts = snap.CodexAccounts[:3]
	contrib2 := BuildTrayContributionWithOptions(snap, TrayBuildOptions{NowMs: nowMs})
	codexGroup2 := findTrayGroup(contrib2.Items, "tray_group_codex")
	if codexGroup2 == nil || len(codexGroup2.Submenu) == 0 || codexGroup2.Submenu[0].ID != "tray_codex_rec_c-balanced" {
		t.Fatalf("expected balanced min=80 Codex account to beat skewed avg=85, got %+v", codexGroup2)
	}

	// Antigravity: 同为有效 100% 且 Claude 100%，PRO (tier=3) 应胜过 FREE (tier=0)
	agGroup := findTrayGroup(contrib.Items, "tray_group_ag")
	if agGroup == nil || len(agGroup.Submenu) == 0 || agGroup.Submenu[0].ID != "tray_ag_rec_ag-pro" {
		t.Fatalf("expected PRO AG account with expired reset window to beat FREE, got %+v", agGroup)
	}
	if !strings.Contains(agGroup.Submenu[0].Label, "（已重置）") {
		t.Fatalf("expected AG expired reset hint in label, got %q", agGroup.Submenu[0].Label)
	}
}

func TestRuntimeTrayContributionReadsPersistedTabFilters(t *testing.T) {
	dir := t.TempDir()
	store, err := persistence.OpenStore(filepath.Join(dir, "mote.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = store.Close() }()
	if err = store.RegisterTraceNamespace(*TraceNamespace()); err != nil {
		t.Fatalf("register trace namespace: %v", err)
	}
	if _, err = store.WriteTraceBatch(context.Background(), map[string]string{
		"aihub.tab_filter_antigravity": `{"tagFilters":["付费"]}`,
	}, 1000); err != nil {
		t.Fatalf("write trace batch: %v", err)
	}

	paths := foundation.AppPaths{DataDir: dir, TempDir: dir, RuntimeDir: dir, DBPath: filepath.Join(dir, "mote.db")}
	rt := NewRuntimeWithHome(paths, dir, store, nil, nil, nil)
	defer rt.Shutdown(context.Background())

	rt.repo.Lock()
	rt.repo.StateLocked().ActiveAccountIDs[PlatformAntigravity] = "ag-active"
	rt.repo.StateLocked().AntigravityAccounts = []storedAntigravityAccount{
		{ID: "ag-active", Email: "active@outlook.com", Quota: &AntigravityQuota{SubscriptionTier: "ULTRA LITE", Buckets: []AntigravityQuotaBucket{{Key: "gemini:5h", Group: "gemini", Label: "Gemini · 5h", Percentage: 20}}}},
		{ID: "ag-untagged", Email: "skip@gmail.com", Quota: &AntigravityQuota{SubscriptionTier: "PRO", Buckets: []AntigravityQuotaBucket{{Key: "gemini:5h", Group: "gemini", Label: "Gemini · 5h", Percentage: 100}}}},
		{ID: "ag-paid", Email: "keep@gmail.com", Tags: []string{"付费"}, Quota: &AntigravityQuota{SubscriptionTier: "PRO", Buckets: []AntigravityQuotaBucket{{Key: "gemini:5h", Group: "gemini", Label: "Gemini · 5h", Percentage: 95}}}},
	}
	rt.repo.Unlock()

	contrib := rt.TrayContribution()
	agGroup := findTrayGroup(contrib.Items, "tray_group_ag")
	if agGroup == nil {
		t.Fatal("expected tray_group_ag")
	}
	foundKeepRec := false
	for _, sub := range agGroup.Submenu {
		if sub.ID == "tray_ag_ag-untagged" || strings.Contains(sub.Label, "skip@gmail.com") {
			t.Fatalf("filtered-out account should not appear in Runtime.TrayContribution: %+v", sub)
		}
		if sub.ID == "tray_ag_rec_ag-paid" && strings.Contains(sub.Label, "[按筛选范围]") {
			foundKeepRec = true
		}
	}
	if !foundKeepRec {
		t.Fatalf("expected persisted filter recommendation in Runtime.TrayContribution, got %+v", agGroup.Submenu)
	}
}
