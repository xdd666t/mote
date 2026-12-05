package persistence

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestAtomicWriteAndVaultRoundtrip(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "config.json")
	if err := AtomicWriteFile(target, []byte(`{"ok":true}`), 0o600); err != nil {
		t.Fatalf("AtomicWriteFile failed: %v", err)
	}
	raw, err := os.ReadFile(target)
	if err != nil || string(raw) != `{"ok":true}` {
		t.Fatalf("unexpected content: %q, err=%v", string(raw), err)
	}

	vault, err := OpenSecretVault(dir)
	if err != nil {
		t.Fatalf("OpenSecretVault failed: %v", err)
	}
	sealed, err := vault.Seal("sk-ant-super-secret-12345")
	if err != nil {
		t.Fatalf("Seal failed: %v", err)
	}
	if sealed == "sk-ant-super-secret-12345" {
		t.Fatal("secret was not encrypted")
	}
	opened, err := vault.Open(sealed)
	if err != nil || opened != "sk-ant-super-secret-12345" {
		t.Fatalf("Open mismatch: %q, err=%v", opened, err)
	}

	salt, nonce, ct, iters, err := EncryptWithPassphrase("mote-master-pass", []byte("backup-payload"))
	if err != nil {
		t.Fatalf("EncryptWithPassphrase failed: %v", err)
	}
	plain, err := DecryptWithPassphrase("mote-master-pass", salt, nonce, ct, iters)
	if err != nil || string(plain) != "backup-payload" {
		t.Fatalf("DecryptWithPassphrase failed: %q, err=%v", string(plain), err)
	}
	if _, wrongErr := DecryptWithPassphrase("wrong-pass", salt, nonce, ct, iters); wrongErr == nil {
		t.Fatal("expected wrong passphrase to fail")
	}
}

func TestStoreTraceBatchPersistence(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "mote.db")
	store, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore failed: %v", err)
	}
	snap, err := store.WriteTraceBatch(context.Background(), map[string]string{
		"shell.active_route":   "aihub",
		"settings.theme_mode":  "dark",
		"unknown.ignored_key":  "hack",
	}, 1000)
	if err != nil {
		t.Fatalf("WriteTraceBatch failed: %v", err)
	}
	if snap["shell.active_route"] != "aihub" || snap["settings.theme_mode"] != "dark" {
		t.Fatalf("unexpected snap: %#v", snap)
	}
	if _, exists := snap["unknown.ignored_key"]; exists {
		t.Fatal("unknown key should not enter OperationTrace")
	}
	if err = store.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	reopened, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("Reopen failed: %v", err)
	}
	defer reopened.Close()
	if reopened.ReadTrace("shell.active_route") != "aihub" {
		t.Fatalf("persisted trace not restored: %q", reopened.ReadTrace("shell.active_route"))
	}
}

func TestStoreMigratesLegacyAIHubFilters(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy.db")
	store, err := OpenStore(dbPath)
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

	reopened, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("Reopen failed: %v", err)
	}
	defer reopened.Close()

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
