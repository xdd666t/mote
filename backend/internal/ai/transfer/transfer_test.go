package transfer

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/store"
	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/persistence"
)

type mockTransferPlugin struct {
	id string
}

func (m *mockTransferPlugin) Descriptor() spi.PlatformDescriptor {
	return spi.PlatformDescriptor{ID: m.id, DisplayName: "Alpha", ShortName: "AL"}
}
func (m *mockTransferPlugin) Init(_ spi.RuntimeServices) {}
func (m *mockTransferPlugin) ProjectAccount(acc spi.StoredAccount, _ int64) spi.AccountProjection {
	return spi.AccountProjection{ID: acc.ID, Platform: m.id, Title: acc.DisplayName, Subtitle: acc.Identity}
}
func (m *mockTransferPlugin) ProjectSummary(accs []spi.StoredAccount, _ string, _ int64) spi.PlatformSummary {
	return spi.PlatformSummary{Platform: m.id, Total: len(accs)}
}
func (m *mockTransferPlugin) RefreshAccount(_ context.Context, _ spi.StoredAccount, _ bool) (spi.AccountMutation, error) {
	return spi.AccountMutation{}, nil
}
func (m *mockTransferPlugin) SwitchAccount(_ context.Context, _ spi.StoredAccount, _ spi.SwitchOptions) (spi.SwitchResult, error) {
	return spi.SwitchResult{}, nil
}
func (m *mockTransferPlugin) ImportLocal(_ context.Context, _ string) ([]spi.UpsertAccountCmd, error) {
	return nil, nil
}
func (m *mockTransferPlugin) ReconcileClient(_ context.Context, _ []spi.StoredAccount, _ string) (spi.ClientStatus, string) {
	return spi.ClientStatus{}, ""
}
func (m *mockTransferPlugin) ResolveExecutable(_ map[string]string) spi.ExecutableTarget {
	return spi.ExecutableTarget{}
}
func (m *mockTransferPlugin) StopClient(_ context.Context, _ string) error   { return nil }
func (m *mockTransferPlugin) LaunchClient(_ context.Context, _ string) error { return nil }

type mockTransferHost struct {
	plugins []spi.PlatformPlugin
}

func (h *mockTransferHost) AllPlugins() []spi.PlatformPlugin { return h.plugins }
func (h *mockTransferHost) Plugin(id string) (spi.PlatformPlugin, bool) {
	for _, p := range h.plugins {
		if p.Descriptor().ID == id {
			return p, true
		}
	}
	return nil, false
}
func (h *mockTransferHost) BuildOverview(_ context.Context) spi.OverviewSnapshot {
	return spi.OverviewSnapshot{}
}
func (h *mockTransferHost) TriggerRefreshAll(_ context.Context, _ string) {}
func (h *mockTransferHost) NotifyPlatformChanged(_ string)                {}

func TestExportImportEncryptedV2RoundTrip(t *testing.T) {
	dir := t.TempDir()
	vault, err := persistence.OpenSecretVault(filepath.Join(dir, "vault.key"))
	if err != nil {
		t.Fatalf("open vault: %v", err)
	}
	repo, err := store.NewRepository(nil, nil)
	if err != nil {
		t.Fatalf("new repo: %v", err)
	}
	defer repo.Close()

	env := &hostenv.Env{
		AppPaths:    foundation.AppPaths{DataDir: dir, BackupsDir: filepath.Join(dir, "backups")},
		Home:        dir,
		Isolated:    true,
		SecretVault: vault,
	}
	host := &mockTransferHost{plugins: []spi.PlatformPlugin{&mockTransferPlugin{id: "alpha"}}}
	svc := NewService(repo, env, host, context.Background(), nil)

	ctx := context.Background()
	sealed, err := env.SealSecret(`{"accessToken":"tok-secret-123"}`)
	if err != nil {
		t.Fatalf("seal secret: %v", err)
	}
	acc, _, err := repo.UpsertAccount(ctx, spi.UpsertAccountCmd{
		Platform:          "alpha",
		Identity:          "user@example.com",
		DisplayName:       "User Alpha",
		CredentialsSealed: sealed,
		Payload:           json.RawMessage(`{"tier":"pro"}`),
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}

	outPath := filepath.Join(dir, "backup.mote.json")
	exp, err := svc.ExportData(ctx, spi.ExportRequest{
		Mode:       "encrypted",
		Passphrase: "password123",
		SavePath:   outPath,
	})
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if !exp.Encrypted || exp.AccountCount != 1 || exp.DecryptorPath == "" {
		t.Fatalf("unexpected export result: %+v", exp)
	}
	if _, err := os.Stat(exp.DecryptorPath); err != nil {
		t.Fatalf("decryptor html missing: %v", err)
	}

	// Clean DB and re-import from encrypted file
	if _, err := repo.DeleteAccountsToRecycle(ctx, "alpha", []string{acc.ID}, nil); err != nil {
		t.Fatalf("delete: %v", err)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	needPass, err := svc.PreviewImportBytes(ctx, "backup.mote.json", raw, "", "")
	if err != nil {
		t.Fatalf("preview without pass: %v", err)
	}
	if !needPass.Encrypted || !needPass.NeedsPassphrase {
		t.Fatalf("expected needs passphrase: %+v", needPass)
	}
	prev, err := svc.PreviewImportBytes(ctx, "backup.mote.json", raw, "", "password123")
	if err != nil {
		t.Fatalf("preview with pass: %v", err)
	}
	if prev.TotalAccounts != 1 || prev.PreviewID == "" {
		t.Fatalf("expected 1 preview account, got %+v", prev)
	}
	res, err := svc.CommitImport(ctx, spi.ImportCommitInput{
		PreviewID:    prev.PreviewID,
		ImportGroups: true,
	})
	if err != nil {
		t.Fatalf("commit import: %v", err)
	}
	if res.ImportedCount != 1 {
		t.Fatalf("expected 1 imported, got %+v", res)
	}
	list, err := repo.ListAccounts(ctx, "alpha")
	if err != nil || len(list) != 1 {
		t.Fatalf("expected 1 restored account, got %d (%v)", len(list), err)
	}
	var gotCreds map[string]string
	if err := json.Unmarshal([]byte(env.OpenSecret(list[0].CredentialsSealed)), &gotCreds); err != nil || gotCreds["accessToken"] != "tok-secret-123" {
		t.Fatalf("restored credentials mismatch: %s (err=%v)", env.OpenSecret(list[0].CredentialsSealed), err)
	}
}

type mockSanitizingPlugin struct {
	mockTransferPlugin
}

func (m *mockSanitizingPlugin) ClaimImportItem(_ map[string]any, _ string) (spi.UpsertAccountCmd, bool, error) {
	return spi.UpsertAccountCmd{}, false, nil
}
func (m *mockSanitizingPlugin) SanitizeExportAccount(acc spi.PortableAccount, mode string) spi.PortableAccount {
	if mode == "sanitized" {
		acc.Credentials = nil
		return acc
	}
	acc.Credentials = hostenv.StripJSONKeys(acc.Credentials, "quotaRaw", "usageRaw")
	return acc
}

func TestExportCompactStripRawAndVaultGzipRoundTrip(t *testing.T) {
	dir := t.TempDir()
	vault, err := persistence.OpenSecretVault(filepath.Join(dir, "vault.key"))
	if err != nil {
		t.Fatalf("open vault: %v", err)
	}
	repo, err := store.NewRepository(nil, nil)
	if err != nil {
		t.Fatalf("new repo: %v", err)
	}
	defer repo.Close()

	env := &hostenv.Env{
		AppPaths:    foundation.AppPaths{DataDir: dir, BackupsDir: filepath.Join(dir, "backups")},
		Home:        dir,
		Isolated:    true,
		SecretVault: vault,
	}
	plug := &mockSanitizingPlugin{mockTransferPlugin: mockTransferPlugin{id: "alpha"}}
	svc := NewService(repo, env, &mockTransferHost{plugins: []spi.PlatformPlugin{plug}}, context.Background(), nil)

	ctx := context.Background()
	bigBlob := strings.Repeat(`{"k":"redundant-raw-billing-data"},`, 200)
	rawCreds, _ := json.Marshal(map[string]any{
		"accessToken": "tok-keep-1",
		"quotaRaw":    bigBlob,
		"usageRaw":    map[string]any{"blob": bigBlob},
	})
	sealed, err := env.SealSecret(string(rawCreds))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	acc, _, err := repo.UpsertAccount(ctx, spi.UpsertAccountCmd{
		Platform: "alpha", Identity: "slim@example.com", DisplayName: "Slim",
		CredentialsSealed: sealed,
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}

	// 1. Encrypted export must be compact (no pretty-print newlines) and strip redundant raw keys.
	exp, err := svc.ExportData(ctx, spi.ExportRequest{Mode: "encrypted", Passphrase: "password123"})
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if strings.Contains(exp.Content, "\n") {
		t.Fatalf("expected compact encrypted envelope JSON without indentation newlines")
	}
	plain, isEnc, needP, err := TryOpenEncryptedEnvelope([]byte(exp.Content), "password123")
	if err != nil || !isEnc || needP {
		t.Fatalf("open envelope failed: isEnc=%v needP=%v err=%v", isEnc, needP, err)
	}
	if bytes.Contains(plain, []byte("\n")) {
		t.Fatalf("expected compact inner bundle JSON without indentation newlines")
	}
	if bytes.Contains(plain, []byte("quotaRaw")) || bytes.Contains(plain, []byte("usageRaw")) {
		t.Fatalf("expected redundant raw fields stripped from exported bundle")
	}
	if !bytes.Contains(plain, []byte("tok-keep-1")) {
		t.Fatalf("expected essential accessToken preserved")
	}
	if bytes.Contains(plain, []byte(`"priority":0`)) {
		t.Fatalf("expected zero priority omitted from PortableAccount")
	}

	// 2. Managed vault backup must gzip-compress and round-trip cleanly.
	entry, err := svc.CreateBackup(ctx, "manual", "vault", "")
	if err != nil {
		t.Fatalf("create vault backup: %v", err)
	}
	rawBackup, err := os.ReadFile(entry.FilePath)
	if err != nil {
		t.Fatalf("read vault backup: %v", err)
	}
	var wrap map[string]any
	if err := json.Unmarshal(rawBackup, &wrap); err != nil {
		t.Fatalf("unmarshal vault backup: %v", err)
	}
	if wrap["compression"] != "gzip" {
		t.Fatalf("expected gzip compression on vault backup, got %+v", wrap["compression"])
	}
	prev, err := svc.PreviewImportBytes(ctx, entry.FileName, rawBackup, "", "")
	if err != nil || prev.TotalAccounts != 1 {
		t.Fatalf("preview gzip vault backup failed: prev=%+v err=%v", prev, err)
	}

	// 3. Legacy uncompressed mote-ai-vault-v2 backup remains backwards-compatible.
	legacyPlain, _ := json.Marshal(svc.ExportSyncBundle(ctx))
	legacySealed, err := env.SealSecret(string(legacyPlain))
	if err != nil {
		t.Fatalf("seal legacy: %v", err)
	}
	legacyRaw, _ := json.Marshal(map[string]any{"format": "mote-ai-vault-v2", "sealed": legacySealed})
	legacyPrev, err := svc.PreviewImportBytes(ctx, "legacy.json", legacyRaw, "", "")
	if err != nil || legacyPrev.TotalAccounts != 1 {
		t.Fatalf("preview legacy uncompressed vault backup failed: prev=%+v err=%v", legacyPrev, err)
	}

	// 4. ExportRecycled must also strip redundant raw keys and encode compactly.
	if _, err := repo.DeleteAccountsToRecycle(ctx, "alpha", []string{acc.ID}, nil); err != nil {
		t.Fatalf("delete to recycle: %v", err)
	}
	recycled, err := repo.ListRecycledEntries(ctx, nil)
	if err != nil || len(recycled) != 1 {
		t.Fatalf("list recycled: len=%d err=%v", len(recycled), err)
	}
	recSealed, isRecEnc, err := svc.ExportRecycled(ctx, []string{recycled[0].View.RecycleID}, "password123")
	if err != nil || !isRecEnc {
		t.Fatalf("export recycled: isEnc=%v err=%v", isRecEnc, err)
	}
	recPlain, _, _, err := TryOpenEncryptedEnvelope([]byte(recSealed), "password123")
	if err != nil {
		t.Fatalf("open recycled envelope: %v", err)
	}
	if bytes.Contains(recPlain, []byte("quotaRaw")) || bytes.Contains(recPlain, []byte("\n")) {
		t.Fatalf("expected recycled export compact and stripped of quotaRaw")
	}
}
