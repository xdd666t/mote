package aihub

import (
	"context"
	"fmt"
	"net/http"
	"sync"

	"mote/backend/internal/feature/aihub/hostenv"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
	"mote/backend/internal/feature/aihub/providers/antigravity"
	"mote/backend/internal/feature/aihub/providers/codex"
	"mote/backend/internal/feature/aihub/providers/qoder"
	"mote/backend/internal/feature/aihub/providers/trae"
	"mote/backend/internal/feature/aihub/providers/workbuddy"
	"mote/backend/internal/feature/aihub/usage"
)

var _ providers.HostCallbacks = (*Runtime)(nil)

func (r *Runtime) HTTPClient() *http.Client                { return r.httpClient }
func (r *Runtime) ClientLauncher() hostenv.ClientLauncher  { return r.launcher() }
func (r *Runtime) CredStore() hostenv.CredentialStore      { return r.credStore() }
func (r *Runtime) BroadcastUsageUpdated()                  { r.usageEngine.BroadcastUsageUpdated() }
func (r *Runtime) CheckinWakeChan() <-chan struct{}        { return r.autoCoord.CheckinWakeChan() }
func (r *Runtime) BackgroundContext() context.Context      { return r.bgCtx }
func (r *Runtime) BackgroundWG() *sync.WaitGroup           { return &r.bgWG }
func (r *Runtime) IsProcessRunning(names []string) bool    { return r.launcher().IsAnyImageRunning(names) }
func (r *Runtime) WithAccountProxy(ctx context.Context, platformID, accountID string) context.Context {
	return r.withAccountProxy(ctx, platformID, accountID)
}
func (r *Runtime) ResolveEffectiveProxyForAccount(platformID, accountID string) model.ResolvedProxySpec {
	return r.resolveEffectiveProxyForAccount(platformID, accountID)
}
func (r *Runtime) ResolveClientExecutable(exeKey string, customPaths map[string]string) string {
	return r.resolveClientExecutable(exeKey, customPaths)
}
func (r *Runtime) OAuthBegin(parentCtx context.Context, view model.OAuthSessionView) context.Context {
	return r.oauthMgr.Begin(parentCtx, view)
}
func (r *Runtime) OAuthFinish(loginID, status, errMsg string) {
	r.oauthMgr.Finish(loginID, status, errMsg)
}
func (r *Runtime) OAuthFinishWithNotice(loginID, status, errMsg, warning, validationURL, callbackHint string) {
	r.oauthMgr.FinishWithNotice(loginID, status, errMsg, warning, validationURL, callbackHint)
	if status == "completed" {
		r.providers.ClearAllPendingOAuth()
	}
}
func (r *Runtime) OAuthUpdate(loginID string, fn func(s *model.OAuthSessionView)) {
	r.oauthMgr.Update(loginID, fn)
}
func (r *Runtime) OAuthIsActive(loginID string) bool {
	return r.oauthMgr.IsActive(loginID)
}
func (r *Runtime) CaptureSwitchSnapshot(platformID string, files []string, winCreds [][2]string) string {
	return r.autoCoord.CaptureSwitchSnapshot(platformID, files, winCreds)
}
func (r *Runtime) RecordSwitchHistory(ctx context.Context, entry model.SwitchHistoryEntry) {
	r.autoCoord.RecordSwitchHistory(ctx, entry)
}
func (r *Runtime) EmitSwitchStage(taskID string, step, total int, label, message string) {
	r.autoCoord.EmitSwitchStage(taskID, step, total, label, message)
}
func (r *Runtime) EmitSwitchDone(taskID, label, warn string) {
	r.autoCoord.EmitSwitchDone(taskID, label, warn)
}
func (r *Runtime) RecordAGTimeline(email string, tsMs int64, total int) {
	r.usageEngine.RecordAGTimelineAccount(email, tsMs, total)
}
func (r *Runtime) RecordPlatformTimeline(scope, key string, tsMs int64, total int) {
	r.usageEngine.RecordPlatformTimeline(scope, key, tsMs, total)
}
func (r *Runtime) OnCodexQuotaUpdated(acc model.StoredCodexAccount, prevQuota *model.CodexQuota, prevAnchorAtMs int64) {
	r.usageEngine.OnCodexQuotaUpdated(acc, prevQuota, prevAnchorAtMs)
}
func (r *Runtime) OnAntigravityQuotaApplied(acc model.StoredAntigravityAccount, prevQuota *model.AntigravityQuota, prevAnchorAtMs int64) {
	r.autoCoord.OnAntigravityQuotaApplied(acc, prevQuota, prevAnchorAtMs)
}
func (r *Runtime) OnWorkBuddyQuotaUpdated(acc model.StoredWorkBuddyAccount) {
	r.usageEngine.OnWorkBuddyQuotaUpdated(acc)
}
func (r *Runtime) OnTraeQuotaUpdated(ctx context.Context, acc model.StoredTraeAccount) {
	r.usageEngine.OnTraeQuotaUpdated(ctx, acc)
}
func (r *Runtime) OnQoderQuotaUpdated(acc model.StoredQoderAccount) {
	r.usageEngine.OnQoderQuotaUpdated(acc)
}
func (r *Runtime) OnKiroQuotaUpdated(acc model.StoredKiroAccount) {
	r.usageEngine.OnKiroQuotaUpdated(acc)
}
func (r *Runtime) OnCursorQuotaUpdated(ctx context.Context, acc model.StoredCursorAccount) {
	r.usageEngine.OnCursorQuotaUpdated(ctx, acc)
}
func (r *Runtime) ResolveAGQuotaAnchorAtMs(acc model.StoredAntigravityAccount) int64 {
	return usage.ResolveAGQuotaAnchorAtMs(acc)
}
func (r *Runtime) ResolveCodexQuotaAnchorAtMs(acc model.StoredCodexAccount) int64 {
	return usage.ResolveCodexQuotaAnchorAtMs(acc)
}
func (r *Runtime) ImportEntryLocal(ctx context.Context, platformID string, m map[string]any, hint string) (string, bool, error) {
	switch platformID {
	case PlatformCodex:
		return r.transferSvc.ImportCodexEntryLocal(ctx, m, hint)
	case PlatformAntigravity:
		return r.transferSvc.ImportAntigravityEntryLocal(ctx, m, hint)
	case PlatformWorkBuddy:
		return r.transferSvc.ImportWorkBuddyEntryLocal(ctx, m, hint)
	case PlatformTrae:
		return r.transferSvc.ImportTraeEntryLocal(ctx, m, hint)
	case PlatformQoder:
		return r.transferSvc.ImportQoderEntryLocal(ctx, m, hint)
	case PlatformKiro:
		return r.transferSvc.ImportKiroEntryLocal(ctx, m)
	case PlatformCursor:
		return r.transferSvc.ImportCursorEntryLocal(ctx, m)
	default:
		return "", false, fmt.Errorf("不支持的平台: %s", platformID)
	}
}

// --- Public & internal facade delegations to providers/registry ---

func (r *Runtime) UpsertCodexAPIKey(ctx context.Context, in CodexAPIKeyInput) (HubSnapshot, error) {
	return r.providers.Codex.UpsertAPIKey(ctx, in)
}
func (r *Runtime) upsertCodexAPIKeyInternal(ctx context.Context, in CodexAPIKeyInput) (storedCodexAccount, error) {
	return r.providers.Codex.UpsertAPIKeyInternal(ctx, in)
}
func (r *Runtime) importCodexFromLocal(ctx context.Context) error {
	return r.providers.Codex.ImportLocal(ctx, "")
}
func (r *Runtime) refreshCodexAccountWithMode(ctx context.Context, id string, force bool) error {
	return r.providers.Codex.RefreshAccount(ctx, id, force)
}
func (r *Runtime) switchCodexAccount(ctx context.Context, opts SwitchAccountOptions, restart bool) (SwitchAccountResult, error) {
	return r.providers.Codex.SwitchAccountWithOptions(ctx, opts, restart)
}
func (r *Runtime) codexHomeDir() string                 { return r.providers.Codex.HomeDir() }
func (r *Runtime) readCodexLocalAuthRaw() ([]byte, error) { return r.providers.Codex.ReadLocalAuthRaw() }
func (r *Runtime) detectCodexLocalCredential() (bool, string) {
	return r.providers.Codex.DetectLocalCredential()
}
func (r *Runtime) resolveCodexInstall(customPaths map[string]string) codex.InstallTarget {
	return r.providers.Codex.ResolveInstall(customPaths)
}

func (r *Runtime) importAntigravityFromLocal(ctx context.Context) error {
	return r.providers.Antigravity.ImportLocal(ctx, "")
}
func (r *Runtime) refreshAntigravityAccountWithMode(ctx context.Context, id string, force, isManual bool) error {
	return r.providers.Antigravity.RefreshAccountWithMode(ctx, id, force, isManual)
}
func (r *Runtime) switchAntigravityAccount(ctx context.Context, opts SwitchAccountOptions, restart bool) (SwitchAccountResult, error) {
	return r.providers.Antigravity.SwitchAccountWithOptions(ctx, opts, restart)
}
func (r *Runtime) validateAntigravityInstanceDir(dir string) error {
	return r.providers.Antigravity.ValidateInstanceDir(dir)
}
func (r *Runtime) verifyAntigravityDesktopIsolationSupport(exe string) error {
	return r.providers.Antigravity.VerifyDesktopIsolationSupport(r.isolatedHost, exe)
}
func (r *Runtime) detectAgyCLIBinary() string      { return r.providers.Antigravity.DetectAgyCLIBinary() }
func (r *Runtime) invalidateAgyProbeCache()        { r.providers.Antigravity.InvalidateAgyProbeCache() }
func (r *Runtime) clearStaleAgyCLIBlockedErrors(ctx context.Context) {
	r.providers.Antigravity.ClearStaleAgyCLIBlockedErrors(ctx)
}
func (r *Runtime) GetAgyCLIInstallStatus(ctx context.Context, force bool) antigravity.AgyCLIInstallStatus {
	return r.providers.Antigravity.GetCLIInstallStatus(ctx, force)
}
func (r *Runtime) StartAgyCLIInstall() (antigravity.AgyCLIInstallStatus, error) {
	return r.providers.Antigravity.StartCLIInstall()
}
func (r *Runtime) CancelAgyCLIInstall(ctx context.Context) antigravity.AgyCLIInstallStatus {
	return r.providers.Antigravity.CancelAgyCLIInstall(ctx)
}
func (r *Runtime) findCodexAccount(id string) (storedCodexAccount, bool) {
	return r.repo.FindCodexAccount(id)
}
func (r *Runtime) findAntigravityAccount(id string) (storedAntigravityAccount, bool) {
	return r.repo.FindAntigravityAccount(id)
}
func (r *Runtime) findWorkBuddyAccount(id string) (storedWorkBuddyAccount, bool) {
	return r.repo.FindWorkBuddyAccount(id)
}
func (r *Runtime) detectAntigravityLocalCredential() (bool, string) {
	return r.providers.Antigravity.DetectLocalCredential()
}
func (r *Runtime) antigravityFallbackPath() string { return r.providers.Antigravity.FallbackPath() }
func (r *Runtime) antigravityStateDBPaths() []string { return r.providers.Antigravity.StateDBPaths() }

func (r *Runtime) importWorkBuddyFromLocal(ctx context.Context) error {
	return r.providers.WorkBuddy.ImportLocal(ctx, "")
}
func (r *Runtime) refreshWorkBuddyAccount(ctx context.Context, id string) error {
	return r.providers.WorkBuddy.RefreshAccount(ctx, id, false)
}
func (r *Runtime) switchWorkBuddyAccount(ctx context.Context, opts SwitchAccountOptions, restart bool) (SwitchAccountResult, error) {
	return r.providers.WorkBuddy.SwitchAccountWithOptions(ctx, opts, restart)
}
func (r *Runtime) GetWorkBuddyCheckinStatus(ctx context.Context, id string) (WorkBuddyCheckinState, error) {
	return r.providers.WorkBuddy.GetWorkBuddyCheckinStatus(ctx, id)
}
func (r *Runtime) PerformWorkBuddyCheckin(ctx context.Context, id string) (HubSnapshot, WorkBuddyCheckinState, error) {
	return r.providers.WorkBuddy.PerformWorkBuddyCheckin(ctx, id)
}
func (r *Runtime) PerformWorkBuddyCheckinAll(ctx context.Context, trigger string) (HubSnapshot, WorkBuddyCheckinLogRecord, error) {
	return r.providers.WorkBuddy.PerformWorkBuddyCheckinAll(ctx, trigger)
}
func (r *Runtime) ListWorkBuddyCheckinLogs() []WorkBuddyCheckinLogRecord {
	return r.providers.WorkBuddy.ListWorkBuddyCheckinLogs()
}
func (r *Runtime) ClearWorkBuddyCheckinLogs(ctx context.Context) error {
	return r.providers.WorkBuddy.ClearWorkBuddyCheckinLogs(ctx)
}
func (r *Runtime) workBuddyAuthFilePath() string { return r.providers.WorkBuddy.AuthFilePath() }
func (r *Runtime) detectWorkBuddyLocalCredential() (bool, string) {
	return r.providers.WorkBuddy.DetectLocalCredential()
}

func (r *Runtime) importTraeFromLocal(ctx context.Context, v string) error {
	return r.providers.Trae.ImportLocal(ctx, v)
}
func (r *Runtime) refreshTraeAccount(ctx context.Context, id string) error {
	return r.providers.Trae.RefreshAccount(ctx, id, false)
}
func (r *Runtime) switchTraeAccount(ctx context.Context, id string) error {
	return r.providers.Trae.SwitchAccount(ctx, id)
}
func (r *Runtime) upsertTraeAccount(ctx context.Context, in traeUpsertInput) (storedTraeAccount, error) {
	return r.providers.Trae.UpsertAccount(ctx, in)
}
func (r *Runtime) GetTraeCheckinStatus(ctx context.Context, id string) (HubSnapshot, TraeCheckinState, error) {
	return r.providers.Trae.GetTraeCheckinStatus(ctx, id)
}
func (r *Runtime) PerformTraeCheckin(ctx context.Context, id string) (HubSnapshot, TraeCheckinState, error) {
	return r.providers.Trae.PerformTraeCheckin(ctx, id)
}
func (r *Runtime) PerformTraeCheckinAll(ctx context.Context, trigger string) (HubSnapshot, PlatformCheckinLogRecord, error) {
	return r.providers.Trae.PerformTraeCheckinAll(ctx, trigger)
}
func (r *Runtime) ListTraeCheckinLogs() []PlatformCheckinLogRecord {
	return r.providers.Trae.ListTraeCheckinLogs()
}
func (r *Runtime) ClearTraeCheckinLogs(ctx context.Context) error {
	return r.providers.Trae.ClearTraeCheckinLogs(ctx)
}
func (r *Runtime) traeStoragePathForVariant(v string) string {
	return r.providers.Trae.StoragePathForVariant(v)
}
func (r *Runtime) detectAnyTraeLocalCredential() (bool, string, string) {
	return r.providers.Trae.DetectAnyLocalCredential()
}

func (r *Runtime) importQoderFromLocal(ctx context.Context, ch string) error {
	return r.providers.Qoder.ImportLocal(ctx, ch)
}
func (r *Runtime) refreshQoderAccount(ctx context.Context, id string) error {
	return r.providers.Qoder.RefreshAccount(ctx, id, false)
}
func (r *Runtime) switchQoderAccount(ctx context.Context, id string) error {
	return r.providers.Qoder.SwitchAccount(ctx, id)
}
func (r *Runtime) upsertQoderAccount(ctx context.Context, in qoderUpsertInput) (storedQoderAccount, error) {
	return r.providers.Qoder.UpsertAccount(ctx, in)
}
func (r *Runtime) GetQoderCheckinStatus(ctx context.Context, id string) (HubSnapshot, QoderCheckinState, error) {
	return r.providers.Qoder.GetQoderCheckinStatus(ctx, id)
}
func (r *Runtime) PerformQoderCheckin(ctx context.Context, id string) (HubSnapshot, QoderCheckinState, error) {
	return r.providers.Qoder.PerformQoderCheckin(ctx, id)
}
func (r *Runtime) PerformQoderCheckinAll(ctx context.Context, trigger string) (HubSnapshot, PlatformCheckinLogRecord, error) {
	return r.providers.Qoder.PerformQoderCheckinAll(ctx, trigger)
}
func (r *Runtime) ListQoderCheckinLogs() []PlatformCheckinLogRecord {
	return r.providers.Qoder.ListQoderCheckinLogs()
}
func (r *Runtime) ClearQoderCheckinLogs(ctx context.Context) error {
	return r.providers.Qoder.ClearQoderCheckinLogs(ctx)
}
func (r *Runtime) qoderDesktopDir(ch string) string { return r.providers.Qoder.DesktopDir(ch) }
func (r *Runtime) qoderIDEDataRoot() string         { return r.providers.Qoder.IDEDataRoot() }
func (r *Runtime) qoderCLIDir(ch string) string     { return r.providers.Qoder.CLIDir(ch) }
func (r *Runtime) detectAnyQoderLocalCredential() (bool, string, string) {
	return r.providers.Qoder.DetectAnyLocalCredential()
}
func (r *Runtime) detectQoderLocalCredential(ch string) (bool, string) {
	return r.providers.Qoder.DetectLocalCredential(ch)
}
func (r *Runtime) readQoderLocalForChannel(ch string) (qoderUpsertInput, error) {
	return r.providers.Qoder.ReadLocalAuthForChannel(ch)
}

func (r *Runtime) importKiroFromLocal(ctx context.Context) error {
	return r.providers.Kiro.ImportLocal(ctx, "")
}
func (r *Runtime) refreshKiroAccount(ctx context.Context, id string) error {
	return r.providers.Kiro.RefreshAccount(ctx, id, false)
}
func (r *Runtime) switchKiroAccount(ctx context.Context, id string) error {
	return r.providers.Kiro.SwitchAccount(ctx, id)
}
func (r *Runtime) upsertKiroAccount(ctx context.Context, in kiroUpsertInput) (storedKiroAccount, error) {
	return r.providers.Kiro.UpsertAccount(ctx, in)
}
func (r *Runtime) kiroDataRoot() string    { return r.providers.Kiro.DataRoot() }
func (r *Runtime) kiroSSOCacheDir() string { return r.providers.Kiro.SSOCacheDir() }
func (r *Runtime) detectKiroLocalCredential() (bool, string) {
	return r.providers.Kiro.DetectLocalCredential()
}
func (r *Runtime) readKiroLocalAuth() (kiroUpsertInput, error) {
	return r.providers.Kiro.ReadLocalAuth()
}

func (r *Runtime) importCursorFromLocal(ctx context.Context) error {
	return r.providers.Cursor.ImportLocal(ctx, "")
}
func (r *Runtime) refreshCursorAccount(ctx context.Context, id string) error {
	return r.providers.Cursor.RefreshAccount(ctx, id, false)
}
func (r *Runtime) switchCursorAccount(ctx context.Context, id string) error {
	return r.providers.Cursor.SwitchAccount(ctx, id)
}
func (r *Runtime) upsertCursorAccount(ctx context.Context, in cursorUpsertInput) (storedCursorAccount, error) {
	return r.providers.Cursor.UpsertAccount(ctx, in)
}
func (r *Runtime) cursorDataRoot() string { return r.providers.Cursor.DataRoot() }
func (r *Runtime) cursorWebBase() string  { return r.providers.Cursor.WebBase() }
func (r *Runtime) detectCursorLocalCredential() (bool, string) {
	return r.providers.Cursor.DetectLocalCredential()
}
func (r *Runtime) readCursorLocalAuth() (cursorUpsertInput, error) {
	return r.providers.Cursor.ReadLocalAuth()
}

// Root orchestration bridges actively used by client_reconcile / instances_facade / transfer_facade.
var (
	extractCodexIdentity               = codex.ExtractIdentity
	validateCodexSwitchPreconditions   = codex.ValidateSwitchPreconditions
	agDesktopIsolatedEnv               = antigravity.DesktopIsolatedEnv
	parseAntigravitySystemRefreshToken = antigravity.ParseSystemRefreshToken
	readRefreshTokenFromAntigravityDB  = antigravity.ReadRefreshTokenFromDB
	buildWorkBuddyQuotaFromRaw         = workbuddy.BuildQuotaFromRaw
	allTraeVariants                    = trae.AllVariants
	traeSpecForVariant                 = trae.SpecForVariant
	readTraeLocalAuth                  = trae.ReadLocalAuth
	detectTraeVariantFromMaps          = trae.DetectVariantFromMaps
	allQoderChannels                   = qoder.AllChannels
	qoderSpecForChannel                = qoder.SpecForChannel
	validateQoderChannelMarker         = qoder.ValidateChannelMarker
	detectQoderChannelFromMaps         = qoder.DetectChannelFromMaps
	nonEmptyOr                         = model.NonEmptyOr
)

type codexAuthFile = codex.AuthFile

const (
	agCLISessionFileName = antigravity.CLISessionFileName
	agWinCredTarget      = antigravity.WinCredTarget
)
