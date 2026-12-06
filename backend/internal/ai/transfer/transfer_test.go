package transfer

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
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
