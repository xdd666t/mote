package instances

import (
	"context"
	"path/filepath"
	"testing"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/feature/aihub/fingerprint"
	"mote/backend/internal/feature/aihub/hostenv"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/proxy"
	"mote/backend/internal/feature/aihub/store"
)

type stubPlatformOps struct {
	forbidden map[string][]string
}

func (s *stubPlatformOps) Launcher() hostenv.ClientLauncher    { return hostenv.NoopClientLauncher{} }
func (s *stubPlatformOps) Snapshot() model.HubSnapshot         { return model.HubSnapshot{} }
func (s *stubPlatformOps) BroadcastSnapshot(model.HubSnapshot) {}
func (s *stubPlatformOps) ForbiddenHostRoots(p string) []string {
	return s.forbidden[p]
}
func (s *stubPlatformOps) ValidatePlatformInstanceDir(string, string) (bool, error) {
	return false, nil
}
func (s *stubPlatformOps) ValidateBoundAccountHealth(model.ManagedInstance) error  { return nil }
func (s *stubPlatformOps) CheckHostAccountConcurrency(model.ManagedInstance) error { return nil }
func (s *stubPlatformOps) ValidatePlatformPreconditions(model.ManagedInstance, map[string]string) error {
	return nil
}
func (s *stubPlatformOps) ReconcileWriteback(context.Context, model.ManagedInstance) bool {
	return false
}
func (s *stubPlatformOps) PrepareLaunchPlan(
	_ context.Context, inst model.ManagedInstance, _ *model.DeviceFingerprintProfile,
	_ map[string]string, _ []string, _ []string, _ []string, _ []string, buildIDEArgs func() []string,
) (LaunchPlan, error) {
	return LaunchPlan{Executable: "cursor.exe", Args: buildIDEArgs(), WorkDir: inst.WorkDir}, nil
}

func TestServiceUpsertCloneOverlapAndReset(t *testing.T) {
	dataDir := t.TempDir()
	homeDir := t.TempDir()
	env := &hostenv.Env{
		Paths:        foundation.AppPaths{DataDir: dataDir},
		HomeDir:      homeDir,
		IsolatedHost: true,
		Launcher:     hostenv.NoopClientLauncher{},
	}
	repo := store.NewRepository(nil, nil)
	proxySvc := proxy.NewService(repo, env, proxy.NewTransportPool(), proxy.NewBridgeManager())
	fpSvc := fingerprint.NewService(repo, nil)
	forbiddenRoot := filepath.Join(homeDir, "cursor-host-root")
	ops := &stubPlatformOps{forbidden: map[string][]string{model.PlatformCursor: {forbiddenRoot}}}

	svc := NewService(repo, env, proxySvc, fpSvc, ops)

	_, inst, err := svc.Upsert(t.Context(), model.ManagedInstanceInput{
		Platform:      model.PlatformCursor,
		Name:          "Work Cursor",
		BindAccountID: "acc-1",
	})
	if err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	if inst.InlineFingerprint == nil {
		t.Fatalf("expected auto isolated sticky fingerprint")
	}
	if !IsPathInsideDir(inst.ProfileDir, svc.ManagedRoot()) {
		t.Fatalf("expected profileDir inside managed root: %s", inst.ProfileDir)
	}

	if err := svc.ValidateManagedDir(model.PlatformCursor, filepath.Join(forbiddenRoot, "sub")); err == nil {
		t.Fatalf("expected host overlap blocked")
	}

	_, cloned, err := svc.Clone(t.Context(), inst.ID, "Work Cursor Copy")
	if err != nil {
		t.Fatalf("Clone: %v", err)
	}
	if cloned.BindAccountID != "" {
		t.Fatalf("cloned instance must clear BindAccountID")
	}
	if cloned.InlineFingerprint == nil || cloned.InlineFingerprint.MachineID == inst.InlineFingerprint.MachineID {
		t.Fatalf("cloned instance must generate fresh distinct fingerprint")
	}

	if _, err := svc.ResetProfile(t.Context(), inst.ID, true); err != nil {
		t.Fatalf("ResetProfile: %v", err)
	}
	if _, err := svc.Delete(t.Context(), inst.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if got := svc.List(model.PlatformCursor); len(got) != 1 || got[0].ID != cloned.ID {
		t.Fatalf("expected only cloned instance remaining, got %+v", got)
	}
}
