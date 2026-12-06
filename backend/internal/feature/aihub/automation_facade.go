package aihub

import (
	"context"

	"mote/backend/internal/feature/aihub/automation"
	"mote/backend/internal/feature/aihub/model"
)

var _ automation.HostPort = (*Runtime)(nil)

func (r *Runtime) SnapshotFast() model.HubSnapshot {
	return r.snapshotFast()
}

func (r *Runtime) SnapshotAuthoritative() model.HubSnapshot {
	return r.snapshotAuthoritative()
}

func (r *Runtime) BroadcastProgress(ev model.ProgressEvent) {
	r.broadcastProgress(ev)
}

func (r *Runtime) RefreshCodexAccountWithMode(ctx context.Context, accountID string, force bool) error {
	return r.refreshCodexAccountWithMode(ctx, accountID, force)
}

func (r *Runtime) RefreshAntigravityAccountWithMode(ctx context.Context, accountID string, force, isManual bool) error {
	return r.refreshAntigravityAccountWithMode(ctx, accountID, force, isManual)
}

func (r *Runtime) RefreshWorkBuddyAccount(ctx context.Context, accountID string) error {
	return r.refreshWorkBuddyAccount(ctx, accountID)
}

func (r *Runtime) RefreshTraeAccount(ctx context.Context, accountID string) error {
	return r.refreshTraeAccount(ctx, accountID)
}

func (r *Runtime) RefreshQoderAccount(ctx context.Context, accountID string) error {
	return r.refreshQoderAccount(ctx, accountID)
}

func (r *Runtime) RefreshKiroAccount(ctx context.Context, accountID string) error {
	return r.refreshKiroAccount(ctx, accountID)
}

func (r *Runtime) RefreshCursorAccount(ctx context.Context, accountID string) error {
	return r.refreshCursorAccount(ctx, accountID)
}

func (r *Runtime) StopPlatformClient(ctx context.Context, platformID string) error {
	return r.stopPlatformClient(ctx, platformID)
}

func (r *Runtime) LaunchPlatformClient(ctx context.Context, platformID string) error {
	return r.launchPlatformClient(ctx, platformID)
}

func (r *Runtime) ReadWinCred(target string) ([]byte, bool, error) {
	return r.readWinCred(target)
}

func (r *Runtime) WriteWinCred(target, userName string, secret []byte) error {
	return r.writeWinCred(target, userName, secret)
}

func (r *Runtime) DeleteWinCred(target string) error {
	return r.deleteWinCred(target)
}

// --- Public & internal facade delegations to automation.Coordinator ---

func (r *Runtime) RefreshAccount(ctx context.Context, platformID, accountID string, force bool) (HubSnapshot, error) {
	return r.autoCoord.RefreshAccount(ctx, platformID, accountID, force)
}

func (r *Runtime) RefreshAll(ctx context.Context, scope string, force bool) (HubSnapshot, error) {
	return r.autoCoord.RefreshAll(ctx, scope, force)
}

func (r *Runtime) RefreshAllWithOrder(ctx context.Context, scope string, force bool, visibleKeys *[]string) (HubSnapshot, error) {
	return r.autoCoord.RefreshAllWithOrder(ctx, scope, force, visibleKeys)
}

func (r *Runtime) BatchRefreshAccounts(ctx context.Context, platformID string, ids []string, force bool) (HubSnapshot, error) {
	return r.autoCoord.BatchRefreshAccounts(ctx, platformID, ids, force)
}

func (r *Runtime) RefreshActiveOnForeground(ctx context.Context, scope string) (HubSnapshot, int) {
	return r.autoCoord.RefreshActiveOnForeground(ctx, scope)
}

func (r *Runtime) RecomputeLiveQuotaNow() (HubSnapshot, bool, bool) {
	return r.autoCoord.RecomputeLiveQuotaNow()
}

func (r *Runtime) RefreshLiveQuotaProjections(nowMs int64, forceScan bool) (bool, bool) {
	return r.autoCoord.RefreshLiveQuotaProjections(nowMs, forceScan)
}

func (r *Runtime) GetPlatformCheckinStatus(ctx context.Context, platformID, accountID string) (map[string]any, error) {
	return r.autoCoord.GetPlatformCheckinStatus(ctx, platformID, accountID)
}

func (r *Runtime) PerformPlatformCheckin(ctx context.Context, platformID, accountID string) (HubSnapshot, any, error) {
	return r.autoCoord.PerformPlatformCheckin(ctx, platformID, accountID)
}

func (r *Runtime) PerformPlatformCheckinAll(ctx context.Context, platformID, trigger string) (HubSnapshot, PlatformCheckinLogRecord, error) {
	return r.autoCoord.PerformPlatformCheckinAll(ctx, platformID, trigger)
}

func (r *Runtime) ListPlatformCheckinLogs(platformID string) []PlatformCheckinLogRecord {
	return r.autoCoord.ListPlatformCheckinLogs(platformID)
}

func (r *Runtime) ClearPlatformCheckinLogs(ctx context.Context, platformID string) error {
	return r.autoCoord.ClearPlatformCheckinLogs(ctx, platformID)
}

func (r *Runtime) UpsertWakeupTask(ctx context.Context, in WakeupTaskInput) (HubSnapshot, WakeupTask, error) {
	return r.autoCoord.UpsertWakeupTask(ctx, in)
}

func (r *Runtime) DeleteWakeupTask(ctx context.Context, taskID string) (HubSnapshot, error) {
	return r.autoCoord.DeleteWakeupTask(ctx, taskID)
}

func (r *Runtime) RunWakeupTaskNow(ctx context.Context, taskID string) (HubSnapshot, WakeupHistoryEntry, error) {
	return r.autoCoord.RunWakeupTaskNow(ctx, taskID)
}

func (r *Runtime) ListWakeupHistory(platformID string) []WakeupHistoryEntry {
	return r.autoCoord.ListWakeupHistory(platformID)
}

func (r *Runtime) ListSwitchHistory(platformID string) []SwitchHistoryEntry {
	return r.autoCoord.ListSwitchHistory(platformID)
}

func (r *Runtime) RollbackSwitchSnapshot(ctx context.Context, snapshotID string) (HubSnapshot, error) {
	return r.autoCoord.RollbackSwitchSnapshot(ctx, snapshotID)
}

func (r *Runtime) isLiveQuotaProjectionEnabled() bool {
	return r.autoCoord.IsLiveQuotaProjectionEnabled()
}
