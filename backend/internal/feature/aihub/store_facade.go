package aihub

import (
	"context"
	"time"
)

func (r *Runtime) UpdateSettings(ctx context.Context, in SettingsPatchInput) (HubSnapshot, error) {
	flags, err := r.repo.ApplySettingsPatch(ctx, in)
	if err != nil {
		return r.Snapshot(), err
	}
	if flags.ClientConfigChanged {
		r.invalidateReconcileCache()
	}
	if flags.AgyPathUpdated {
		r.invalidateAgyProbeCache()
		if r.providers.Antigravity.InspectLocalAgyCLI(ctx, true).Ready {
			r.clearStaleAgyCLIBlockedErrors(ctx)
		}
	}
	r.transferSvc.WakeAutoBackup()
	r.autoCoord.WakeSettingsChanged(flags.SmartUpdated || flags.LiveQuotaUpdated)
	if (flags.LiveQuotaUpdated || flags.SmartUpdated) && r.isLiveQuotaProjectionEnabled() {
		r.RefreshLiveQuotaProjections(time.Now().UnixMilli(), false)
	}
	var snap HubSnapshot
	if flags.ClientConfigChanged {
		snap = r.Snapshot()
	} else {
		snap = r.snapshotFast()
	}
	r.broadcastSnapshotWith(snap)
	if flags.SmartUpdated || flags.LiveQuotaUpdated {
		r.usageEngine.BroadcastUsageUpdated()
	}
	return snap, nil
}

func (r *Runtime) DeleteAccount(ctx context.Context, platformID, id string) (HubSnapshot, error) {
	return r.BatchDeleteAccounts(ctx, platformID, []string{id})
}

func (r *Runtime) BatchDeleteAccounts(ctx context.Context, platformID string, ids []string) (HubSnapshot, error) {
	moved, err := r.repo.BatchDeleteAccounts(ctx, platformID, ids)
	if err != nil {
		return r.Snapshot(), err
	}
	if moved == 0 {
		return r.Snapshot(), nil
	}
	r.invalidateReconcileCache()
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

func (r *Runtime) ReorderAccounts(ctx context.Context, platformID string, orderedIDs []string) (HubSnapshot, error) {
	if err := r.repo.ReorderAccounts(ctx, platformID, orderedIDs); err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

func (r *Runtime) UpdateAccountMeta(ctx context.Context, platformID, id, notes string, tags []string, groupID *string) (HubSnapshot, error) {
	if err := r.repo.UpdateAccountMeta(ctx, platformID, id, notes, tags, groupID); err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

func (r *Runtime) BatchUpdateTags(ctx context.Context, platformID string, ids []string, mode string, tags []string) (HubSnapshot, error) {
	if err := r.repo.BatchUpdateTags(ctx, platformID, ids, mode, tags); err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

func (r *Runtime) BatchAssignGroup(ctx context.Context, platformID string, ids []string, groupID string) (HubSnapshot, error) {
	if err := r.repo.BatchAssignGroup(ctx, platformID, ids, groupID); err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

func (r *Runtime) UpsertGroup(ctx context.Context, platformID, id, name string) (HubSnapshot, AccountGroup, error) {
	saved, err := r.repo.UpsertGroup(ctx, platformID, id, name)
	if err != nil {
		return r.Snapshot(), AccountGroup{}, err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, saved, nil
}

func (r *Runtime) DeleteGroup(ctx context.Context, id string) (HubSnapshot, error) {
	if err := r.repo.DeleteGroup(ctx, id); err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

func (r *Runtime) UpsertTag(ctx context.Context, platformID, id, name string) (HubSnapshot, AccountTag, error) {
	saved, err := r.repo.UpsertTag(ctx, platformID, id, name)
	if err != nil {
		return r.Snapshot(), AccountTag{}, err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, saved, nil
}

func (r *Runtime) DeleteTag(ctx context.Context, id string) (HubSnapshot, error) {
	found, err := r.repo.DeleteTag(ctx, id)
	if err != nil {
		return r.Snapshot(), err
	}
	if !found {
		return r.Snapshot(), nil
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

func (r *Runtime) findTraeAccount(id string) (storedTraeAccount, bool) {
	return r.repo.FindTraeAccount(id)
}
func (r *Runtime) findQoderAccount(id string) (storedQoderAccount, bool) {
	return r.repo.FindQoderAccount(id)
}
func (r *Runtime) findKiroAccount(id string) (storedKiroAccount, bool) {
	return r.repo.FindKiroAccount(id)
}
func (r *Runtime) findCursorAccount(id string) (storedCursorAccount, bool) {
	return r.repo.FindCursorAccount(id)
}
