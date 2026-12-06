package aihub

import (
	"context"
	"encoding/json"

	"mote/backend/internal/core/contract"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/transfer"
)

// Public facade type aliases preserved for cross-package callers (app/background, desktophost, tests).
type (
	ExportDataInput      = transfer.ExportDataInput
	ExportDataResult     = transfer.ExportDataResult
	MotePortableBundle   = transfer.MotePortableBundle
	SyncModuleDiff       = transfer.SyncModuleDiff
	SyncDiffPreview      = transfer.SyncDiffPreview
	SyncCodexEntry       = transfer.SyncCodexEntry
	SyncAntigravityEntry = transfer.SyncAntigravityEntry
	SyncWorkBuddyEntry   = transfer.SyncWorkBuddyEntry
	SyncTraeEntry        = transfer.SyncTraeEntry
	SyncQoderEntry       = transfer.SyncQoderEntry
	SyncKiroEntry        = transfer.SyncKiroEntry
	SyncCursorEntry      = transfer.SyncCursorEntry
	SyncSnapshot         = transfer.SyncSnapshot
)

const (
	motePortableSchemaV1 = transfer.MotePortableSchemaV1
	moteVaultBackupFmt   = transfer.MoteVaultBackupFmt
	moteEncExportFmt     = transfer.MoteEncExportFmt
)

var _ transfer.HostPort = (*Runtime)(nil)

func (r *Runtime) BroadcastSnapshotWith(snap model.HubSnapshot) {
	r.broadcastSnapshotWith(snap)
}

func (r *Runtime) BroadcastLatestSnapshot() {
	r.broadcastSnapshot()
}

func (r *Runtime) InvalidateReconcileCache() {
	r.invalidateReconcileCache()
}

func (r *Runtime) LaunchAsyncRefreshTargets(kind string, targets []model.RefreshTarget, force bool) string {
	return r.autoCoord.LaunchAsyncRefreshTargets(kind, targets, force)
}

func (r *Runtime) UpsertCodexAPIKeyAccount(ctx context.Context, in model.CodexAPIKeyInput) (model.StoredCodexAccount, error) {
	return r.upsertCodexAPIKeyInternal(ctx, in)
}

func (r *Runtime) UpsertTraeAccount(ctx context.Context, in model.TraeUpsertInput) (model.StoredTraeAccount, error) {
	return r.upsertTraeAccount(ctx, in)
}

func (r *Runtime) UpsertQoderAccount(ctx context.Context, in model.QoderUpsertInput) (model.StoredQoderAccount, error) {
	return r.upsertQoderAccount(ctx, in)
}

func (r *Runtime) UpsertKiroAccount(ctx context.Context, in model.KiroUpsertInput) (model.StoredKiroAccount, error) {
	return r.upsertKiroAccount(ctx, in)
}

func (r *Runtime) UpsertCursorAccount(ctx context.Context, in model.CursorUpsertInput) (model.StoredCursorAccount, error) {
	return r.upsertCursorAccount(ctx, in)
}

func (r *Runtime) ExtractCodexIdentity(idToken, accessToken string) model.CodexIdentity {
	return extractCodexIdentity(idToken, accessToken)
}

func (r *Runtime) BuildWorkBuddyQuotaFromRaw(quotaRaw, profileMap map[string]any, paymentType string, nowMs int64) *model.WorkBuddyQuota {
	return buildWorkBuddyQuotaFromRaw(quotaRaw, profileMap, paymentType, nowMs)
}

func (r *Runtime) DetectTraeVariantFromMaps(hint string, maps ...map[string]any) string {
	return detectTraeVariantFromMaps(hint, maps...)
}

func (r *Runtime) DetectQoderChannelFromMaps(hint string, info, plan map[string]any) string {
	return detectQoderChannelFromMaps(hint, info, plan)
}

func (r *Runtime) ValidateQoderChannelMarker(info, plan map[string]any, expectedChannel string) error {
	return validateQoderChannelMarker(info, plan, expectedChannel)
}

// --- Public & internal facade delegations to transfer.Service ---

func (r *Runtime) BackupDir() string {
	return r.transferSvc.BackupDir()
}

func (r *Runtime) CreateManagedBackup(ctx context.Context, trigger, format, passphrase string) (AutoBackupEntry, error) {
	return r.transferSvc.CreateManagedBackup(ctx, trigger, format, passphrase)
}

func (r *Runtime) ListManagedBackups() ([]AutoBackupEntry, error) {
	return r.transferSvc.ListManagedBackups()
}

func (r *Runtime) DeleteManagedBackup(fileName string) error {
	return r.transferSvc.DeleteManagedBackup(fileName)
}

func (r *Runtime) CleanupManagedBackups() (int, error) {
	return r.transferSvc.CleanupManagedBackups()
}

func (r *Runtime) ListRecycled(platformID string) []RecycledAccountView {
	return r.transferSvc.ListRecycled(platformID)
}

func (r *Runtime) RestoreRecycled(ctx context.Context, recycleID string) (HubSnapshot, error) {
	return r.transferSvc.RestoreRecycled(ctx, recycleID)
}

func (r *Runtime) ExportRecycled(recycleIDs []string, passphrase string) (string, bool, error) {
	return r.transferSvc.ExportRecycled(recycleIDs, passphrase)
}

func (r *Runtime) PurgeRecycled(ctx context.Context, recycleIDs []string) (HubSnapshot, error) {
	return r.transferSvc.PurgeRecycled(ctx, recycleIDs)
}

func (r *Runtime) EmptyRecycleBin(ctx context.Context, platformID string) (HubSnapshot, error) {
	return r.transferSvc.EmptyRecycleBin(ctx, platformID)
}

func (r *Runtime) ExportSyncSnapshot() SyncSnapshot {
	return r.transferSvc.ExportSyncSnapshot()
}

func (r *Runtime) MarshalSyncSnapshotJSON() (json.RawMessage, error) {
	return r.transferSvc.MarshalSyncSnapshotJSON()
}

func (r *Runtime) DiffSyncSnapshot(incoming SyncSnapshot, mode string) SyncDiffPreview {
	return r.transferSvc.DiffSyncSnapshot(incoming, mode)
}

func (r *Runtime) DiffSyncModules(incoming SyncSnapshot, mode string) []contract.SyncModuleDiffEntry {
	return r.transferSvc.DiffSyncModules(incoming, mode)
}

func (r *Runtime) ApplySyncSnapshot(ctx context.Context, incoming SyncSnapshot, mode string) (SyncDiffPreview, error) {
	return r.transferSvc.ApplySyncSnapshot(ctx, incoming, mode)
}

func (r *Runtime) ExportAccounts(platformID string) (string, error) {
	return r.transferSvc.ExportAccounts(platformID)
}

func (r *Runtime) ExportData(in ExportDataInput) (ExportDataResult, error) {
	return r.transferSvc.ExportData(in)
}

func (r *Runtime) PreviewImport(filePaths []string, rawText, platformHint, passphrase string) (ImportPreviewResult, error) {
	return r.transferSvc.PreviewImport(filePaths, rawText, platformHint, passphrase)
}

func (r *Runtime) PreviewImportBytes(fileName string, data []byte, platformHint, passphrase string) (ImportPreviewResult, error) {
	return r.transferSvc.PreviewImportBytes(fileName, data, platformHint, passphrase)
}

func (r *Runtime) CommitImport(ctx context.Context, in ImportCommitInput) (ImportCommitResult, error) {
	return r.transferSvc.CommitImport(ctx, in)
}

func (r *Runtime) ExportBackupAccounts() []any {
	return r.transferSvc.ExportBackupAccounts()
}

func (r *Runtime) ImportBackupData(ctx context.Context, accountsRaw, meta json.RawMessage) (int, int, error) {
	return r.transferSvc.ImportBackupData(ctx, accountsRaw, meta)
}
