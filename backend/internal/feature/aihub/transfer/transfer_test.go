package transfer

import (
	"context"
	"sync"
	"testing"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/feature/aihub/hostenv"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/store"
)

type stubTransferHost struct{}

func (stubTransferHost) Snapshot() model.HubSnapshot                                          { return model.HubSnapshot{} }
func (stubTransferHost) BroadcastLatestSnapshot()                                             {}
func (stubTransferHost) BroadcastSnapshotWith(model.HubSnapshot)                              {}
func (stubTransferHost) InvalidateReconcileCache()                                            {}
func (stubTransferHost) LaunchAsyncRefreshTargets(string, []model.RefreshTarget, bool) string { return "" }
func (stubTransferHost) UpsertCodexAPIKeyAccount(context.Context, model.CodexAPIKeyInput) (model.StoredCodexAccount, error) {
	return model.StoredCodexAccount{}, nil
}
func (stubTransferHost) UpsertTraeAccount(context.Context, model.TraeUpsertInput) (model.StoredTraeAccount, error) {
	return model.StoredTraeAccount{}, nil
}
func (stubTransferHost) UpsertQoderAccount(context.Context, model.QoderUpsertInput) (model.StoredQoderAccount, error) {
	return model.StoredQoderAccount{}, nil
}
func (stubTransferHost) UpsertKiroAccount(context.Context, model.KiroUpsertInput) (model.StoredKiroAccount, error) {
	return model.StoredKiroAccount{}, nil
}
func (stubTransferHost) UpsertCursorAccount(context.Context, model.CursorUpsertInput) (model.StoredCursorAccount, error) {
	return model.StoredCursorAccount{}, nil
}
func (stubTransferHost) ExtractCodexIdentity(string, string) model.CodexIdentity { return model.CodexIdentity{} }
func (stubTransferHost) BuildWorkBuddyQuotaFromRaw(map[string]any, map[string]any, string, int64) *model.WorkBuddyQuota {
	return nil
}
func (stubTransferHost) DetectTraeVariantFromMaps(hint string, _ ...map[string]any) string {
	return model.NormalizeTraeVariant(hint)
}
func (stubTransferHost) DetectQoderChannelFromMaps(hint string, _, _ map[string]any) string {
	return model.NormalizeQoderChannel(hint)
}
func (stubTransferHost) ValidateQoderChannelMarker(map[string]any, map[string]any, string) error {
	return nil
}

func TestTransferSyncSnapshotExportDiffAndRecycleBin(t *testing.T) {
	dataDir := t.TempDir()
	env := &hostenv.Env{
		Paths:        foundation.AppPaths{DataDir: dataDir, BackupsDir: dataDir},
		HomeDir:      t.TempDir(),
		IsolatedHost: true,
	}
	repo := store.NewRepository(nil, nil)
	var wg sync.WaitGroup
	svc := NewService(repo, env, stubTransferHost{}, t.Context(), &wg)

	_ = repo.Mutate(t.Context(), func(st *model.PersistedHubStateV4) (bool, error) {
		st.CodexAccounts = append(st.CodexAccounts, model.StoredCodexAccount{
			ID: "cdx-1", Email: "a@example.com", AuthMode: "oauth",
		})
		st.RecycledAccounts = append(st.RecycledAccounts, model.StoredRecycledAccount{
			RecycleID: "rc-1", Platform: model.PlatformCodex, AccountID: "cdx-old", Label: "old@example.com",
		})
		return true, nil
	})

	snap := svc.ExportSyncSnapshot()
	counts := snap.PlatformAccountCounts()
	if counts[model.PlatformCodex] != 1 {
		t.Fatalf("expected 1 codex account in sync snapshot, got %+v", counts)
	}
	mods := svc.DiffSyncModules(snap, "merge")
	if len(mods) == 0 {
		t.Fatalf("expected non-empty sync module diff entries")
	}
	recycled := svc.ListRecycled("")
	if len(recycled) != 1 || recycled[0].RecycleID != "rc-1" {
		t.Fatalf("expected 1 recycled item, got %+v", recycled)
	}
	if _, err := svc.PurgeRecycled(t.Context(), []string{"rc-1"}); err != nil {
		t.Fatalf("PurgeRecycled: %v", err)
	}
	if len(svc.ListRecycled("")) != 0 {
		t.Fatalf("expected empty recycle bin after purge")
	}
}
