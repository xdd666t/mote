package aihub

import (
	"path/filepath"
	"testing"

	"mote/backend/internal/core/persistence"
)

func TestTraceNamespaceRegistersScopedFilterDefaultsOnly(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "aihub-trace.db")
	store, err := persistence.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore failed: %v", err)
	}
	defer store.Close()

	ns := TraceNamespace()
	if err = store.RegisterTraceNamespace(*ns); err != nil {
		t.Fatalf("RegisterTraceNamespace failed: %v", err)
	}

	if got := store.ReadTrace("aihub.view_mode"); got != "grid" {
		t.Fatalf("expected default aihub.view_mode=grid, got %q", got)
	}
	if _, legacyActive := ns.Defaults["aihub.active_platform"]; legacyActive {
		t.Fatal("aihub.active_platform must be removed after sidebar-tab split")
	}
	if _, legacyHidden := ns.Defaults["aihub.hidden_platforms"]; legacyHidden {
		t.Fatal("aihub.hidden_platforms must be removed after sidebar-tab split")
	}
	for _, key := range []string{
		"aihub.tab_filter_all",
		"aihub.tab_filter_codex",
		"aihub.tab_filter_antigravity",
		"aihub.tab_filter_workbuddy",
		"aihub.tab_filter_trae",
		"aihub.tab_filter_qoder",
		"aihub.tab_filter_kiro",
		"aihub.tab_filter_cursor",
	} {
		if _, ok := ns.Defaults[key]; !ok {
			t.Fatalf("expected trace default key %s", key)
		}
	}
}
