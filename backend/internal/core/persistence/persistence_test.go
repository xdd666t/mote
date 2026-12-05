package persistence

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"mote/backend/internal/core/contract"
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

	rawBig := make([]byte, 0, 8192)
	for i := 0; i < 256; i++ {
		rawBig = append(rawBig, []byte(`{"account":"demo","quota":{"remaining":100}}`)...)
	}
	gz, err := GzipCompress(rawBig)
	if err != nil || len(gz) >= len(rawBig)/5 {
		t.Fatalf("GzipCompress ineffective: raw=%d gz=%d err=%v", len(rawBig), len(gz), err)
	}
	saltB, nonceB, ctB, itersB, err := EncryptBytesWithPassphrase("mote-bin-pass", gz)
	if err != nil {
		t.Fatalf("EncryptBytesWithPassphrase failed: %v", err)
	}
	decGz, err := DecryptBytesWithPassphrase("mote-bin-pass", saltB, nonceB, ctB, itersB)
	if err != nil {
		t.Fatalf("DecryptBytesWithPassphrase failed: %v", err)
	}
	restored, err := GzipDecompress(decGz, 1024*1024)
	if err != nil || string(restored) != string(rawBig) {
		t.Fatalf("GzipDecompress mismatch: len=%d err=%v", len(restored), err)
	}
	if _, bombErr := GzipDecompress(decGz, 128); bombErr == nil {
		t.Fatal("expected gzip bomb size limit error")
	}
}

func TestStoreTraceBatchPersistence(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "mote.db")
	store, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore failed: %v", err)
	}
	snap, err := store.WriteTraceBatch(context.Background(), map[string]string{
		"shell.active_route":  "aihub",
		"settings.theme_mode": "dark",
		"unknown.ignored_key": "hack",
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

func TestStoreTraceNamespaceRegistrationAndMigration(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "ns.db")
	store, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore failed: %v", err)
	}
	if _, execErr := store.DB().Exec(`INSERT INTO operation_trace(key, value, updated_at) VALUES('demo.legacy_v1', 'hello', 1000), ('demo.saved', 'persisted', 1000)`); execErr != nil {
		t.Fatalf("seed rows failed: %v", execErr)
	}
	if err = store.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	reopened, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("Reopen failed: %v", err)
	}
	defer reopened.Close()

	// 前缀不匹配必须拒绝
	if badErr := reopened.RegisterTraceNamespace(contract.TraceNamespace{
		Prefix:   "demo",
		Defaults: map[string]string{"other.key": "1"},
	}); badErr == nil {
		t.Fatal("expected mismatched prefix registration to fail")
	}

	err = reopened.RegisterTraceNamespace(contract.TraceNamespace{
		Prefix: "demo",
		Defaults: map[string]string{
			"demo.saved":    "default",
			"demo.migrated": "",
			"demo.dir":      "",
		},
		NonPortableKeys: []string{"demo.dir"},
		Migrate: func(raw map[string]string, target map[string]string) {
			if target["demo.migrated"] == "" && raw["demo.legacy_v1"] != "" {
				target["demo.migrated"] = "v2:" + raw["demo.legacy_v1"]
			}
		},
	})
	if err != nil {
		t.Fatalf("RegisterTraceNamespace failed: %v", err)
	}

	if reopened.ReadTrace("demo.saved") != "persisted" {
		t.Fatalf("expected persisted value, got %q", reopened.ReadTrace("demo.saved"))
	}
	if reopened.ReadTrace("demo.migrated") != "v2:hello" {
		t.Fatalf("expected migrated value, got %q", reopened.ReadTrace("demo.migrated"))
	}
	if !reopened.IsNonPortableTraceKey("demo.dir") {
		t.Fatal("expected demo.dir to be marked non-portable")
	}
	if _, wErr := reopened.WriteTraceBatch(context.Background(), map[string]string{"demo.saved": "updated"}, 2000); wErr != nil {
		t.Fatalf("WriteTraceBatch on registered namespace failed: %v", wErr)
	}
	if reopened.ReadTrace("demo.saved") != "updated" {
		t.Fatalf("expected updated value, got %q", reopened.ReadTrace("demo.saved"))
	}
}
