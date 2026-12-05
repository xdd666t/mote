package aihub

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"mote/backend/internal/core/persistence"
)

func TestStoreMigratesLegacyAIHubFiltersViaNamespace(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy-aihub.db")
	store, err := persistence.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore failed: %v", err)
	}
	legacyRows := map[string]string{
		"aihub.active_platform": "codex",
		"aihub.sort_by":         "quota_desc",
		"aihub.search_query":    "team",
		"aihub.group_filter":    "g_codex",
		"aihub.tier_filter":     "ENTERPRISE",
		"aihub.health_filter":   "expiring",
		"aihub.tag_filter":      "主力",
	}
	for k, v := range legacyRows {
		if _, execErr := store.DB().Exec(`INSERT INTO operation_trace(key, value, updated_at) VALUES(?, ?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v, 1000); execErr != nil {
			t.Fatalf("insert legacy row %s failed: %v", k, execErr)
		}
	}
	if err = store.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	reopened, err := persistence.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("Reopen failed: %v", err)
	}
	defer reopened.Close()

	if err = reopened.RegisterTraceNamespace(*TraceNamespace()); err != nil {
		t.Fatalf("RegisterTraceNamespace failed: %v", err)
	}

	if reopened.ReadTrace("aihub.tab_filter_antigravity") != "" || reopened.ReadTrace("aihub.tab_filter_all") != "" {
		t.Fatalf("non-active tabs must remain empty after legacy migration")
	}
	raw := reopened.ReadTrace("aihub.tab_filter_codex")
	if raw == "" {
		t.Fatal("expected legacy filters to migrate into active codex tab")
	}
	var parsed map[string]string
	if err = json.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatalf("invalid migrated JSON %q: %v", raw, err)
	}
	if parsed["sortBy"] != "quota_desc" || parsed["searchQuery"] != "team" || parsed["groupFilter"] != "g_codex" || parsed["tierFilter"] != "ENTERPRISE" || parsed["tagFilter"] != "主力" {
		t.Fatalf("unexpected migrated fields: %#v", parsed)
	}
	// codex 不支持 expiring 健康筛选项，迁移时应自动规范化为 all
	if parsed["healthFilter"] != "all" {
		t.Fatalf("expected codex expiring healthFilter to normalize to all, got %q", parsed["healthFilter"])
	}
}
