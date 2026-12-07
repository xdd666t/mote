package automation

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
	"mote/backend/internal/core/platform"
)

func TestEvaluatePercentGuardPartitionIsolation(t *testing.T) {
	low := 5
	highCN := 80
	highIntl := 95
	accs := []spi.StoredAccount{
		{ID: "a1", Platform: "demo", PartitionKey: "cn"},
		{ID: "a2", Platform: "demo", PartitionKey: "intl"},
		{ID: "a3", Platform: "demo", PartitionKey: "cn"},
	}
	projs := []spi.AccountProjection{
		{ID: "a1", PartitionKey: "cn", RemainingPct: &low, Score: 5, CanSwitch: true, EligibleForAuto: true, Health: "low"},
		{ID: "a2", PartitionKey: "intl", RemainingPct: &highIntl, Score: 95, CanSwitch: true, EligibleForAuto: true, Health: "healthy"},
		{ID: "a3", PartitionKey: "cn", RemainingPct: &highCN, Score: 80, CanSwitch: true, EligibleForAuto: true, Health: "healthy"},
	}
	dec := EvaluatePercentGuard(spi.PercentAutoSwitchConfig{AutoSwitchEnabled: true, Threshold: 15}, accs, projs, "a1")
	if !dec.ShouldSwitch || dec.CandidateID != "a3" {
		t.Fatalf("expected partition-isolated switch to a3, got %+v", dec)
	}
}

func TestSwitchSafetyCaptureAndRollback(t *testing.T) {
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
		AppPaths:    foundation.AppPaths{DataDir: dir},
		Home:        dir,
		Isolated:    true,
		SecretVault: vault,
		CredStore:   hostenv.NewMemoryCredentialStore(),
	}
	safety := NewSwitchSafety(repo, env)

	targetFile := filepath.Join(dir, "auth.json")
	if err := os.WriteFile(targetFile, []byte(`{"user":"before"}`), 0o600); err != nil {
		t.Fatalf("write before: %v", err)
	}
	specBefore := platform.CredentialSpec{Service: "demo/cred", Account: "alice", WindowsTarget: "demo/cred", ClearServiceBeforeWrite: true}
	_ = env.CredStore.Write(specBefore, []byte("secret-before"))

	snapID := safety.CaptureSnapshot("demo", []string{targetFile}, []platform.CredentialSpec{{Service: "demo/cred", WindowsTarget: "demo/cred", ClearServiceBeforeWrite: true}})
	if snapID == "" {
		t.Fatalf("expected non-empty snapshot id")
	}

	// Mutate disk + cred (simulate switching to a different account under the same service)
	_ = os.WriteFile(targetFile, []byte(`{"user":"after"}`), 0o600)
	_ = env.CredStore.Write(platform.CredentialSpec{Service: "demo/cred", Account: "bob", WindowsTarget: "demo/cred", ClearServiceBeforeWrite: true}, []byte("secret-after"))

	plat, err := safety.RollbackSnapshot(context.Background(), snapID)
	if err != nil || plat != "demo" {
		t.Fatalf("rollback failed: plat=%s err=%v", plat, err)
	}
	afterRaw, _ := os.ReadFile(targetFile)
	if string(afterRaw) != `{"user":"before"}` {
		t.Fatalf("file not restored: %s", string(afterRaw))
	}
	userAfter, credRaw, ok, _ := env.CredStore.ReadWithUser(platform.CredentialSpec{Service: "demo/cred", WindowsTarget: "demo/cred"})
	if !ok || userAfter != "alice" || string(credRaw) != "secret-before" {
		t.Fatalf("cred not restored: ok=%v user=%s val=%s", ok, userAfter, string(credRaw))
	}
	_ = json.RawMessage{}
}
