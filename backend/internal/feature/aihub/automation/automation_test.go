package automation

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/feature/aihub/hostenv"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/store"
	"mote/backend/internal/feature/aihub/usage"
)

type stubAutoHost struct{}

func (stubAutoHost) Snapshot() model.HubSnapshot              { return model.HubSnapshot{} }
func (stubAutoHost) SnapshotFast() model.HubSnapshot          { return model.HubSnapshot{} }
func (stubAutoHost) SnapshotAuthoritative() model.HubSnapshot { return model.HubSnapshot{} }
func (stubAutoHost) BroadcastLatestSnapshot()                 {}
func (stubAutoHost) BroadcastSnapshotWith(model.HubSnapshot)  {}
func (stubAutoHost) BroadcastProgress(model.ProgressEvent)    {}
func (stubAutoHost) InvalidateReconcileCache()                {}
func (stubAutoHost) ReconcileLocal() model.HubSnapshot        { return model.HubSnapshot{} }
func (stubAutoHost) CodexHomeDir() string                     { return "" }
func (stubAutoHost) RefreshCodexAccountWithMode(context.Context, string, bool) error {
	return nil
}
func (stubAutoHost) RefreshAntigravityAccountWithMode(context.Context, string, bool, bool) error {
	return nil
}
func (stubAutoHost) RefreshWorkBuddyAccount(context.Context, string) error { return nil }
func (stubAutoHost) RefreshTraeAccount(context.Context, string) error      { return nil }
func (stubAutoHost) RefreshQoderAccount(context.Context, string) error     { return nil }
func (stubAutoHost) RefreshKiroAccount(context.Context, string) error      { return nil }
func (stubAutoHost) RefreshCursorAccount(context.Context, string) error    { return nil }
func (stubAutoHost) SwitchAccount(context.Context, string, string, *bool) (model.SwitchAccountResult, error) {
	return model.SwitchAccountResult{}, nil
}
func (stubAutoHost) SwitchAccountWithOptions(context.Context, model.SwitchAccountOptions) (model.SwitchAccountResult, error) {
	return model.SwitchAccountResult{}, nil
}
func (stubAutoHost) StopPlatformClient(context.Context, string) error   { return nil }
func (stubAutoHost) LaunchPlatformClient(context.Context, string) error { return nil }
func (stubAutoHost) GetWorkBuddyCheckinStatus(context.Context, string) (model.WorkBuddyCheckinState, error) {
	return model.WorkBuddyCheckinState{}, nil
}
func (stubAutoHost) PerformWorkBuddyCheckin(context.Context, string) (model.HubSnapshot, model.WorkBuddyCheckinState, error) {
	return model.HubSnapshot{}, model.WorkBuddyCheckinState{}, nil
}
func (stubAutoHost) PerformWorkBuddyCheckinAll(context.Context, string) (model.HubSnapshot, model.WorkBuddyCheckinLogRecord, error) {
	return model.HubSnapshot{}, model.WorkBuddyCheckinLogRecord{}, nil
}
func (stubAutoHost) ListWorkBuddyCheckinLogs() []model.WorkBuddyCheckinLogRecord { return nil }
func (stubAutoHost) ClearWorkBuddyCheckinLogs(context.Context) error             { return nil }
func (stubAutoHost) GetTraeCheckinStatus(context.Context, string) (model.HubSnapshot, model.TraeCheckinState, error) {
	return model.HubSnapshot{}, model.TraeCheckinState{}, nil
}
func (stubAutoHost) PerformTraeCheckin(context.Context, string) (model.HubSnapshot, model.TraeCheckinState, error) {
	return model.HubSnapshot{}, model.TraeCheckinState{}, nil
}
func (stubAutoHost) PerformTraeCheckinAll(context.Context, string) (model.HubSnapshot, model.PlatformCheckinLogRecord, error) {
	return model.HubSnapshot{}, model.PlatformCheckinLogRecord{}, nil
}
func (stubAutoHost) ListTraeCheckinLogs() []model.PlatformCheckinLogRecord { return nil }
func (stubAutoHost) ClearTraeCheckinLogs(context.Context) error            { return nil }
func (stubAutoHost) GetQoderCheckinStatus(context.Context, string) (model.HubSnapshot, model.QoderCheckinState, error) {
	return model.HubSnapshot{}, model.QoderCheckinState{}, nil
}
func (stubAutoHost) PerformQoderCheckin(context.Context, string) (model.HubSnapshot, model.QoderCheckinState, error) {
	return model.HubSnapshot{}, model.QoderCheckinState{}, nil
}
func (stubAutoHost) PerformQoderCheckinAll(context.Context, string) (model.HubSnapshot, model.PlatformCheckinLogRecord, error) {
	return model.HubSnapshot{}, model.PlatformCheckinLogRecord{}, nil
}
func (stubAutoHost) ListQoderCheckinLogs() []model.PlatformCheckinLogRecord { return nil }
func (stubAutoHost) ClearQoderCheckinLogs(context.Context) error            { return nil }
func (stubAutoHost) ReadWinCred(string) ([]byte, bool, error)               { return nil, false, nil }
func (stubAutoHost) WriteWinCred(string, string, []byte) error              { return nil }
func (stubAutoHost) DeleteWinCred(string) error                             { return nil }

func TestCoordinatorSwitchSnapshotAndWakeupCRUD(t *testing.T) {
	dataDir := t.TempDir()
	vault, err := persistence.OpenSecretVault(dataDir)
	if err != nil {
		t.Fatalf("NewSecretVault: %v", err)
	}
	env := &hostenv.Env{
		Paths:         foundation.AppPaths{DataDir: dataDir},
		HomeDir:       t.TempDir(),
		IsolatedHost:  true,
		Vault:         vault,
		RiskGuard:     hostenv.NewRiskGuardState(),
		RefreshFlight: hostenv.NewAccountRefreshFlight(),
	}
	repo := store.NewRepository(nil, nil)
	var wg sync.WaitGroup
	coord := NewCoordinator(repo, env, &usage.Engine{}, stubAutoHost{}, t.Context(), &wg)

	targetFile := filepath.Join(t.TempDir(), "auth.json")
	if err := os.WriteFile(targetFile, []byte(`{"token":"old"}`), 0o600); err != nil {
		t.Fatalf("write target: %v", err)
	}
	snapID := coord.CaptureSwitchSnapshot(model.PlatformCodex, []string{targetFile}, nil)
	if snapID == "" {
		t.Fatalf("expected non-empty switch snapshot ID")
	}
	if err := os.WriteFile(targetFile, []byte(`{"token":"mutated"}`), 0o600); err != nil {
		t.Fatalf("mutate target: %v", err)
	}
	if _, err := coord.RollbackSwitchSnapshot(t.Context(), snapID); err != nil {
		t.Fatalf("RollbackSwitchSnapshot: %v", err)
	}
	restored, _ := os.ReadFile(targetFile)
	if string(restored) != `{"token":"old"}` {
		t.Fatalf("expected restored original content, got %q", string(restored))
	}

	_, task, err := coord.UpsertWakeupTask(t.Context(), model.WakeupTaskInput{
		Platform: model.PlatformCodex,
		Name:     "Morning Ping",
		Enabled:  false,
		Mode:     "daily",
		Times:    []string{"08:30"},
	})
	if err != nil {
		t.Fatalf("UpsertWakeupTask: %v", err)
	}
	if task.ID == "" {
		t.Fatalf("expected generated task ID")
	}
	if _, err := coord.DeleteWakeupTask(t.Context(), task.ID); err != nil {
		t.Fatalf("DeleteWakeupTask: %v", err)
	}
}
