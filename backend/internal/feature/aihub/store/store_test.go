package store

import (
	"context"
	"path/filepath"
	"testing"

	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/feature/aihub/model"
)

func TestRepositoryPersistAndReload(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "store_test.db")
	db, err := persistence.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer db.Close()

	repo := NewRepository(db, logging.NewLogger(50))
	err = repo.Mutate(context.Background(), func(s *model.PersistedHubStateV4) (bool, error) {
		s.CodexAccounts = append(s.CodexAccounts, model.StoredCodexAccount{
			ID:    "c1",
			Email: "dev@example.com",
			Tags:  []string{"#VIP", "work"},
		})
		return true, nil
	})
	if err != nil {
		t.Fatalf("mutate failed: %v", err)
	}

	reloaded := NewRepository(db, logging.NewLogger(50))
	reloaded.LoadOrMigrate()
	reloaded.Read(func(s *model.PersistedHubStateV4) {
		if len(s.CodexAccounts) != 1 || s.CodexAccounts[0].Email != "dev@example.com" {
			t.Fatalf("unexpected reloaded codex accounts: %+v", s.CodexAccounts)
		}
		if len(s.Tags) != 2 {
			t.Fatalf("expected 2 synced tags in registry, got %+v", s.Tags)
		}
	})
}
