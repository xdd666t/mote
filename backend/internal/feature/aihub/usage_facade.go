package aihub

import (
	"context"

	"mote/backend/internal/core/contract"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
	"mote/backend/internal/feature/aihub/usage"
)

var _ usage.HostPort = (*Runtime)(nil)

func (r *Runtime) ReadStateSnapshot() usage.HostStateSnapshot {
	r.repo.RLock()
	defer r.repo.RUnlock()
	st := r.repo.StateLocked()
	activeIDs := make(map[string]string, len(st.ActiveAccountIDs))
	for k, v := range st.ActiveAccountIDs {
		activeIDs[k] = v
	}
	return usage.HostStateSnapshot{
		Settings:            st.Settings,
		SwitchHistory:       append([]model.SwitchHistoryEntry(nil), st.SwitchHistory...),
		ActiveAccountIDs:    activeIDs,
		CodexAccounts:       append([]model.StoredCodexAccount(nil), st.CodexAccounts...),
		AntigravityAccounts: append([]model.StoredAntigravityAccount(nil), st.AntigravityAccounts...),
		WorkBuddyAccounts:   append([]model.StoredWorkBuddyAccount(nil), st.WorkBuddyAccounts...),
		TraeAccounts:        append([]model.StoredTraeAccount(nil), st.TraeAccounts...),
		QoderAccounts:       append([]model.StoredQoderAccount(nil), st.QoderAccounts...),
		KiroAccounts:        append([]model.StoredKiroAccount(nil), st.KiroAccounts...),
		CursorAccounts:      append([]model.StoredCursorAccount(nil), st.CursorAccounts...),
	}
}

func (r *Runtime) CodexHomeDir() string {
	return r.codexHomeDir()
}

func (r *Runtime) CursorWebBase() string {
	return r.cursorWebBase()
}

func (r *Runtime) TraeAPIOriginForAccount(acc model.StoredTraeAccount, loginHost string) string {
	return r.providers.Trae.APIOriginForAccount(acc.Variant, loginHost, acc.Region)
}

func (r *Runtime) PostTraeJSON(ctx context.Context, endpoint, accessToken, authScheme string, payload any) (map[string]any, error) {
	return r.providers.Trae.PostJSON(ctx, endpoint, accessToken, authScheme, payload)
}

func (r *Runtime) UnsealJSONMap(sealed string) map[string]any {
	return providers.UnsealJSONMap(r.env, sealed)
}

func (r *Runtime) IsLiveQuotaProjectionEnabled() bool {
	return r.autoCoord.IsLiveQuotaProjectionEnabled()
}

func (r *Runtime) InjectLiveBucketEstimates(platformID, accountID string, anchorAtMs int64, buckets []model.AGBucketEstimate) {
	r.autoCoord.InjectLiveBucketEstimates(platformID, accountID, anchorAtMs, buckets)
}

func (r *Runtime) RecomputeCodexLiveProjections(accounts []model.StoredCodexAccount, events []model.AGUsageEvent, rates []model.AGPricingRate, pricingMode string, nowMs int64) {
	r.autoCoord.RecomputeCodexLiveProjections(accounts, events, rates, pricingMode, nowMs)
}

func (r *Runtime) ReconcileCodexLiveQuota(acc model.StoredCodexAccount, prevQuota *model.CodexQuota, prevAnchorAtMs int64, events []model.AGUsageEvent, rates []model.AGPricingRate, pricingMode string, nowMs int64, strat model.QuotaRefreshStrategySettings) (bool, bool) {
	return r.autoCoord.ReconcileCodexLiveQuota(acc, prevQuota, prevAnchorAtMs, events, rates, pricingMode, nowMs, strat)
}

func (r *Runtime) GetAGSmartRefreshStatus(cfg model.AntigravitySmartRefreshSettings, activeID, activeEmail string, nowMs int64) model.AGSmartRefreshRuntimeStatus {
	return r.autoCoord.GetAGSmartRefreshStatus(cfg, activeID, activeEmail, nowMs)
}

func (r *Runtime) resolveCurrentAGUsageConfig() (AntigravitySmartRefreshSettings, []storedAntigravityAccount, string, string) {
	return r.usageEngine.ResolveCurrentAGUsageConfig()
}

func (r *Runtime) scanAttributedAGEvents(force bool, pricingMode string) ([]AGUsageEvent, []AGPricingRate, bool) {
	return r.usageEngine.ScanAttributedAGEvents(force, pricingMode)
}

func (r *Runtime) scanAttributedAGEventsCtx(ctx context.Context, force bool, pricingMode string) ([]AGUsageEvent, []AGPricingRate, bool) {
	return r.usageEngine.ScanAttributedAGEventsCtx(ctx, force, pricingMode)
}

func (r *Runtime) scanAttributedAGEventsIncrementalCtx(ctx context.Context, bypassThrottle, forceReparseAll bool, pricingMode string) ([]AGUsageEvent, []AGPricingRate, bool) {
	return r.usageEngine.ScanAttributedAGEventsIncrementalCtx(ctx, bypassThrottle, forceReparseAll, pricingMode)
}

func (r *Runtime) scanAttributedPlatformEvents(platformID string, force bool, pricingMode string) ([]AGUsageEvent, []AGPricingRate, bool) {
	return r.usageEngine.ScanAttributedPlatformEvents(platformID, force, pricingMode)
}

func (r *Runtime) scanAttributedPlatformEventsIncrementalCtx(ctx context.Context, platformID string, bypassThrottle, forceReparseAll bool, pricingMode string) ([]AGUsageEvent, []AGPricingRate, bool) {
	return r.usageEngine.ScanAttributedPlatformEventsIncrementalCtx(ctx, platformID, bypassThrottle, forceReparseAll, pricingMode)
}

func (r *Runtime) GetAntigravityUsageSummaries(forceScan bool) AGUsageSummariesResponse {
	return r.usageEngine.GetAntigravityUsageSummaries(forceScan)
}

func (r *Runtime) GetAntigravityUsageDashboard(q AGUsageDashboardQuery) AGUsageDashboardResult {
	return r.usageEngine.GetAntigravityUsageDashboard(q)
}

func (r *Runtime) GetAntigravityUsageEvents(q AGUsageEventsQuery) AGUsageEventsPage {
	return r.usageEngine.GetAntigravityUsageEvents(q)
}

func (r *Runtime) GetAntigravityUsagePricing() AGPricingState {
	return r.usageEngine.GetAntigravityUsagePricing()
}

func (r *Runtime) RefreshAntigravityUsagePricing(ctx context.Context) (AGPricingState, error) {
	return r.usageEngine.RefreshAntigravityUsagePricing(ctx)
}

func (r *Runtime) GetPlatformUsageSummaries(platformID string, forceScan bool) PlatformUsageSummariesResponse {
	return r.usageEngine.GetPlatformUsageSummaries(platformID, forceScan)
}

func (r *Runtime) GetPlatformUsageDashboard(q PlatformUsageDashboardQuery) PlatformUsageDashboardResult {
	return r.usageEngine.GetPlatformUsageDashboard(q)
}

func (r *Runtime) GetPlatformUsageEvents(q PlatformUsageEventsQuery) PlatformUsageEventsPage {
	return r.usageEngine.GetPlatformUsageEvents(q)
}

func (r *Runtime) GetPlatformUsagePricing(platformID string) PlatformPricingState {
	return r.usageEngine.GetPlatformUsagePricing(platformID)
}

func (r *Runtime) RefreshPlatformUsagePricing(ctx context.Context, platformID string) (PlatformPricingState, error) {
	return r.usageEngine.RefreshPlatformUsagePricing(ctx, platformID)
}

func (r *Runtime) TriggerPlatformUsageScan(ctx context.Context, platformID, accountID string) PlatformUsageSummariesResponse {
	return r.usageEngine.TriggerPlatformUsageScan(ctx, platformID, accountID)
}

func (r *Runtime) NotifyUsageWindowTarget(target contract.PlatformUsageWindowTarget) {
	r.usageEngine.NotifyUsageWindowTarget(target)
}

func (r *Runtime) broadcastUsageUpdatedFor(platformID string) {
	r.usageEngine.BroadcastUsageUpdatedFor(platformID)
}

func (r *Runtime) broadcastUsageUpdated() {
	r.usageEngine.BroadcastUsageUpdated()
}

func (r *Runtime) onCodexQuotaUpdated(acc storedCodexAccount, prevQuota *CodexQuota, prevAnchorAtMs int64) {
	r.usageEngine.OnCodexQuotaUpdated(acc, prevQuota, prevAnchorAtMs)
}

func (r *Runtime) onQoderQuotaUpdated(acc storedQoderAccount) {
	r.usageEngine.OnQoderQuotaUpdated(acc)
}

func (r *Runtime) onWorkBuddyQuotaUpdated(acc storedWorkBuddyAccount) {
	r.usageEngine.OnWorkBuddyQuotaUpdated(acc)
}

func (r *Runtime) onTraeQuotaUpdated(ctx context.Context, acc storedTraeAccount) {
	r.usageEngine.OnTraeQuotaUpdated(ctx, acc)
}

func (r *Runtime) onCursorQuotaUpdated(ctx context.Context, acc storedCursorAccount) {
	r.usageEngine.OnCursorQuotaUpdated(ctx, acc)
}

func (r *Runtime) onKiroQuotaUpdated(acc storedKiroAccount) {
	r.usageEngine.OnKiroQuotaUpdated(acc)
}
