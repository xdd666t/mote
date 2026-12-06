package aihub

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

func computeSummary(
	codex []CodexAccountRecord,
	ag []AntigravityAccountRecord,
	wb []WorkBuddyAccountRecord,
	trae []TraeAccountRecord,
	qoder []QoderAccountRecord,
	kiro []KiroAccountRecord,
	cursor []CursorAccountRecord,
	clients []PlatformClientStatus,
	recycledCount int,
) QuotaSummary {
	s := QuotaSummary{
		TotalAccounts:    len(codex) + len(ag) + len(wb),
		CodexCount:       len(codex),
		AntigravityCount: len(ag),
		WorkBuddyCount:   len(wb),
		RecycledCount:    recycledCount,
	}
	for _, c := range clients {
		if c.Detected {
			s.DetectedClients++
		}
	}
	for _, a := range codex {
		if a.RequiresReauth || a.Disabled || a.DeviceRestricted {
			s.NeedsReauthAccounts++
		}
		if a.Quota != nil && ((a.Quota.HourlyPresent && a.Quota.HourlyPercentage <= 20) || (a.Quota.WeeklyPresent && a.Quota.WeeklyPercentage <= 20)) {
			s.LowQuotaAccounts++
		} else if !a.RequiresReauth && !a.Disabled && !a.DeviceRestricted {
			s.HealthyAccounts++
		}
	}
	for _, a := range ag {
		if a.RequiresReauth || a.Disabled || (a.Quota != nil && a.Quota.IsForbidden) {
			s.NeedsReauthAccounts++
		}
		low := false
		if a.Quota != nil {
			for _, b := range a.Quota.Buckets {
				if b.Percentage <= 20 {
					low = true
					break
				}
			}
		}
		if low {
			s.LowQuotaAccounts++
		} else if !a.RequiresReauth && !a.Disabled && (a.Quota == nil || !a.Quota.IsForbidden) {
			s.HealthyAccounts++
		}
	}
	for _, a := range wb {
		if a.Checkin != nil && a.Checkin.CheckedInToday {
			s.WorkBuddyCheckedIn++
		}
		if a.RequiresReauth {
			s.NeedsReauthAccounts++
		}
		if a.Quota != nil {
			if a.Quota.HasTotalLeft {
				s.WorkBuddyTotalLeft += a.Quota.TotalLeft
			}
			s.WorkBuddyExpiring += a.Quota.Expiring24h
			if !a.Quota.Unlimited && (!a.Quota.DosageNormal || (a.Quota.HasTotalLeft && a.Quota.TotalLeft <= 10)) {
				s.LowQuotaAccounts++
				continue
			}
		}
		if !a.RequiresReauth {
			s.HealthyAccounts++
		}
	}
	computeSummaryNewPlatforms(&s, trae, qoder, kiro, cursor)
	return s
}

func (r *Runtime) UpdateSettings(ctx context.Context, in SettingsPatchInput) (HubSnapshot, error) {
	r.mu.Lock()
	if in.ActiveRefreshMinutes != nil {
		m := *in.ActiveRefreshMinutes
		normalizeRefreshIntervals(&m, nil)
		r.state.Settings.ActiveRefreshMinutes = m
	}
	if in.AutoRefreshMinutes != nil {
		m := *in.AutoRefreshMinutes
		normalizeRefreshIntervals(nil, &m)
		r.state.Settings.AutoRefreshMinutes = m
	}
	if in.CodexRefreshPlanFilter != nil {
		r.state.Settings.CodexRefreshPlanFilter = normalizePlanFilterList(*in.CodexRefreshPlanFilter)
	}
	if in.RestartOnSwitch != nil {
		r.state.Settings.RestartOnSwitch = *in.RestartOnSwitch
	}
	if in.PrivacyMode != nil {
		r.state.Settings.PrivacyMode = *in.PrivacyMode
	}
	agyPathUpdated := false
	if in.CustomClientPaths != nil {
		if r.state.Settings.CustomClientPaths == nil {
			r.state.Settings.CustomClientPaths = map[string]string{}
		}
		for k, v := range in.CustomClientPaths {
			key := strings.ToLower(strings.TrimSpace(k))
			if isValidCustomClientPathKey(key) {
				trimmed := strings.TrimSpace(v)
				if trimmed == "" {
					delete(r.state.Settings.CustomClientPaths, key)
				} else {
					r.state.Settings.CustomClientPaths[key] = trimmed
				}
				if key == "antigravity_cli" {
					agyPathUpdated = true
				}
			}
		}
	}
	if in.CodexSyncWSL != nil {
		r.state.Settings.CodexSyncWSL = *in.CodexSyncWSL
	}
	if in.CodexWSLConfigDir != nil {
		r.state.Settings.CodexWSLConfigDir = strings.TrimSpace(*in.CodexWSLConfigDir)
	}
	if in.CodexRestartAppOnSwitch != nil {
		r.state.Settings.CodexRestartAppOnSwitch = *in.CodexRestartAppOnSwitch
	}
	if in.CodexSpecifiedAppPath != nil {
		r.state.Settings.CodexSpecifiedAppPath = strings.TrimSpace(*in.CodexSpecifiedAppPath)
	}
	if in.AntigravitySyncIDE != nil {
		r.state.Settings.AntigravitySyncIDE = *in.AntigravitySyncIDE
	}
	if in.AntigravitySyncCLI != nil {
		r.state.Settings.AntigravitySyncCLI = *in.AntigravitySyncCLI
	}
	if in.AntigravityStrictCLIMode != nil {
		r.state.Settings.AntigravityStrictCLIMode = *in.AntigravityStrictCLIMode
	}
	smartUpdated := false
	if in.AntigravitySmartRefresh != nil {
		cfg := *in.AntigravitySmartRefresh
		normalizeAntigravitySmartRefreshSettings(&cfg)
		r.state.Settings.AntigravitySmartRefresh = cfg
		smartUpdated = true
	}
	liveQuotaUpdated := false
	if in.LiveQuotaProjectionEnabled != nil {
		r.state.Settings.LiveQuotaProjectionEnabled = *in.LiveQuotaProjectionEnabled
		liveQuotaUpdated = true
	}
	if in.QuotaRefreshStrategy != nil {
		qs := *in.QuotaRefreshStrategy
		normalizeQuotaRefreshStrategySettings(&qs)
		r.state.Settings.QuotaRefreshStrategy = qs
		liveQuotaUpdated = true
	}
	if in.QuotaRefreshCustomProfile != nil {
		r.state.Settings.QuotaRefreshCustomProfile = cloneQuotaRefreshCustomProfile(in.QuotaRefreshCustomProfile)
	} else if r.state.Settings.QuotaRefreshStrategy.Mode == "custom" {
		r.state.Settings.QuotaRefreshCustomProfile = customProfileFromSettings(r.state.Settings)
	}
	if in.WorkBuddyAutoCheckin != nil {
		cfg := *in.WorkBuddyAutoCheckin
		if strings.TrimSpace(cfg.StartTime) == "" {
			cfg.StartTime = "08:30"
		}
		if strings.TrimSpace(cfg.EndTime) == "" {
			cfg.EndTime = "10:30"
		}
		r.state.Settings.WorkBuddyAutoCheckin = cfg
	}
	if in.TraeAutoCheckin != nil {
		cfg := *in.TraeAutoCheckin
		cfg.StartTime = nonEmptyOr(cfg.StartTime, "08:30")
		cfg.EndTime = nonEmptyOr(cfg.EndTime, "10:30")
		r.state.Settings.TraeAutoCheckin = cfg
	}
	if in.QoderAutoCheckin != nil {
		cfg := *in.QoderAutoCheckin
		cfg.StartTime = nonEmptyOr(cfg.StartTime, "08:30")
		cfg.EndTime = nonEmptyOr(cfg.EndTime, "10:30")
		r.state.Settings.QoderAutoCheckin = cfg
	}
	if in.AutoBackup != nil {
		ab := *in.AutoBackup
		ab.LastBackupAt = r.state.Settings.AutoBackup.LastBackupAt
		if ab.IntervalHours <= 0 {
			ab.IntervalHours = 24
		}
		if ab.RetentionDays <= 0 {
			ab.RetentionDays = 15
		}
		if ab.MaxCount <= 0 {
			ab.MaxCount = 20
		}
		if ab.Format != "encrypted" && ab.Format != "vault" {
			ab.Format = "vault"
		}
		r.state.Settings.AutoBackup = ab
	}
	if in.AutoGuard != nil {
		ag := *in.AutoGuard
		if ag.Codex.ScopeMode == "" {
			ag.Codex.ScopeMode = "all"
		}
		if ag.Antigravity.ScopeMode == "" {
			ag.Antigravity.ScopeMode = "all"
		}
		r.state.Settings.AutoGuard = ag
	}
	if in.WakeupRiskAccepted != nil {
		r.state.Settings.WakeupRiskAccepted = *in.WakeupRiskAccepted
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	clientConfigChanged := in.CustomClientPaths != nil ||
		in.CodexSyncWSL != nil ||
		in.CodexWSLConfigDir != nil ||
		in.CodexSpecifiedAppPath != nil ||
		in.AntigravitySyncIDE != nil ||
		in.AntigravitySyncCLI != nil ||
		in.AntigravityStrictCLIMode != nil
	if clientConfigChanged {
		r.invalidateReconcileCache()
	}
	if agyPathUpdated {
		r.invalidateAgyProbeCache()
		if r.inspectLocalAgyCLI(ctx, true).Ready {
			r.clearStaleAgyCLIBlockedErrors(ctx)
		}
	}
	wakeSignal(r.schedWake)
	wakeSignal(r.activeSchedWake)
	wakeSignal(r.checkinWake)
	wakeSignal(r.backupWake)
	wakeSignal(r.wakeupWake)
	if (liveQuotaUpdated || smartUpdated) && r.isLiveQuotaProjectionEnabled() {
		r.RefreshLiveQuotaProjections(time.Now().UnixMilli(), false)
	}
	var snap HubSnapshot
	if clientConfigChanged {
		snap = r.Snapshot()
	} else {
		snap = r.snapshotFast()
	}
	r.broadcastSnapshotWith(snap)
	if smartUpdated || liveQuotaUpdated {
		wakeSignal(r.smartRefreshWake)
		wakeSignal(r.liveMonitorWake)
		r.broadcastUsageUpdated()
	}
	return snap, nil
}

// DeleteAccount 软删除单个账号至加密回收站。
func (r *Runtime) DeleteAccount(ctx context.Context, platformID, id string) (HubSnapshot, error) {
	return r.BatchDeleteAccounts(ctx, platformID, []string{id})
}

// BatchDeleteAccounts 将同一平台的一个或多个账号软删除至加密回收站。
func (r *Runtime) BatchDeleteAccounts(ctx context.Context, platformID string, ids []string) (HubSnapshot, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	idSet := make(map[string]struct{}, len(ids))
	for _, raw := range ids {
		if t := strings.TrimSpace(raw); t != "" {
			idSet[t] = struct{}{}
		}
	}
	if len(idSet) == 0 {
		return r.Snapshot(), nil
	}

	r.mu.Lock()
	prevState := cloneStateForDeleteRollback(r.state)
	now := time.Now().UnixMilli()
	moved := 0
	switch plat {
	case PlatformCodex:
		next := make([]storedCodexAccount, 0, len(r.state.CodexAccounts))
		for _, a := range r.state.CodexAccounts {
			if _, drop := idSet[a.ID]; drop {
				cp := a
				r.state.RecycledAccounts = append(r.state.RecycledAccounts, storedRecycledAccount{
					RecycleID: "rc_" + randomHex(8),
					Platform:  PlatformCodex,
					AccountID: a.ID,
					Label:     nonEmptyOr(a.DisplayName, a.Email),
					PlanLabel: strings.ToUpper(nonEmptyOr(a.PlanType, a.AuthMode)),
					DeletedAt: now,
					Codex:     &cp,
				})
				moved++
			} else {
				a.Priority = len(next)
				next = append(next, a)
			}
		}
		r.state.CodexAccounts = next
	case PlatformAntigravity:
		next := make([]storedAntigravityAccount, 0, len(r.state.AntigravityAccounts))
		for _, a := range r.state.AntigravityAccounts {
			if _, drop := idSet[a.ID]; drop {
				cp := a
				plan := "FREE"
				if a.Quota != nil && a.Quota.SubscriptionTier != "" {
					plan = a.Quota.SubscriptionTier
				}
				r.state.RecycledAccounts = append(r.state.RecycledAccounts, storedRecycledAccount{
					RecycleID:   "rc_" + randomHex(8),
					Platform:    PlatformAntigravity,
					AccountID:   a.ID,
					Label:       nonEmptyOr(a.Email, a.DisplayName),
					PlanLabel:   plan,
					DeletedAt:   now,
					Antigravity: &cp,
				})
				moved++
			} else {
				a.Priority = len(next)
				next = append(next, a)
			}
		}
		r.state.AntigravityAccounts = next
	case PlatformWorkBuddy:
		next := make([]storedWorkBuddyAccount, 0, len(r.state.WorkBuddyAccounts))
		for _, a := range r.state.WorkBuddyAccounts {
			if _, drop := idSet[a.ID]; drop {
				cp := a
				plan := a.PlanType
				if a.Quota != nil && a.Quota.PlanLabel != "" {
					plan = a.Quota.PlanLabel
				}
				r.state.RecycledAccounts = append(r.state.RecycledAccounts, storedRecycledAccount{
					RecycleID: "rc_" + randomHex(8),
					Platform:  PlatformWorkBuddy,
					AccountID: a.ID,
					Label:     nonEmptyOr(a.Nickname, nonEmptyOr(a.Email, a.UID)),
					PlanLabel: plan,
					DeletedAt: now,
					WorkBuddy: &cp,
				})
				moved++
			} else {
				a.Priority = len(next)
				next = append(next, a)
			}
		}
		r.state.WorkBuddyAccounts = next
	default:
		if n, handled := r.batchDeleteNewPlatformLocked(plat, idSet, now); handled {
			moved = n
		} else {
			r.mu.Unlock()
			return r.Snapshot(), fmt.Errorf("不支持的平台: %s", platformID)
		}
	}

	if _, dropActive := idSet[r.state.ActiveAccountIDs[plat]]; dropActive {
		delete(r.state.ActiveAccountIDs, plat)
	}
	var err error
	if moved > 0 {
		err = r.saveStateLocked(ctx)
		if err != nil {
			r.state = prevState
		}
	}
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	r.invalidateReconcileCache()
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

func cloneStateForDeleteRollback(st persistedHubStateV4) persistedHubStateV4 {
	cp := st
	cp.CodexAccounts = append([]storedCodexAccount(nil), st.CodexAccounts...)
	cp.AntigravityAccounts = append([]storedAntigravityAccount(nil), st.AntigravityAccounts...)
	cp.WorkBuddyAccounts = append([]storedWorkBuddyAccount(nil), st.WorkBuddyAccounts...)
	cp.TraeAccounts = append([]storedTraeAccount(nil), st.TraeAccounts...)
	cp.QoderAccounts = append([]storedQoderAccount(nil), st.QoderAccounts...)
	cp.KiroAccounts = append([]storedKiroAccount(nil), st.KiroAccounts...)
	cp.CursorAccounts = append([]storedCursorAccount(nil), st.CursorAccounts...)
	cp.RecycledAccounts = append([]storedRecycledAccount(nil), st.RecycledAccounts...)
	cp.ActiveAccountIDs = make(map[string]string, len(st.ActiveAccountIDs))
	for k, v := range st.ActiveAccountIDs {
		cp.ActiveAccountIDs[k] = v
	}
	return cp
}

func (r *Runtime) ReorderAccounts(ctx context.Context, platformID string, orderedIDs []string) (HubSnapshot, error) {
	r.mu.Lock()
	switch strings.ToLower(strings.TrimSpace(platformID)) {
	case PlatformCodex:
		r.state.CodexAccounts = reorderSlice(r.state.CodexAccounts, orderedIDs, func(a storedCodexAccount) string { return a.ID }, func(a *storedCodexAccount, p int) { a.Priority = p })
	case PlatformAntigravity:
		r.state.AntigravityAccounts = reorderSlice(r.state.AntigravityAccounts, orderedIDs, func(a storedAntigravityAccount) string { return a.ID }, func(a *storedAntigravityAccount, p int) { a.Priority = p })
	case PlatformWorkBuddy:
		r.state.WorkBuddyAccounts = reorderSlice(r.state.WorkBuddyAccounts, orderedIDs, func(a storedWorkBuddyAccount) string { return a.ID }, func(a *storedWorkBuddyAccount, p int) { a.Priority = p })
	default:
		if !r.reorderNewPlatformLocked(strings.ToLower(strings.TrimSpace(platformID)), orderedIDs) {
			r.mu.Unlock()
			return r.Snapshot(), fmt.Errorf("不支持的平台: %s", platformID)
		}
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

func (r *Runtime) UpdateAccountMeta(ctx context.Context, platformID, id, notes string, tags []string, groupID *string) (HubSnapshot, error) {
	cleanNotes := strings.TrimSpace(notes)
	cleanTags := normalizeTags(tags)
	r.mu.Lock()
	found := false
	switch strings.ToLower(strings.TrimSpace(platformID)) {
	case PlatformCodex:
		for i := range r.state.CodexAccounts {
			if r.state.CodexAccounts[i].ID == id {
				r.state.CodexAccounts[i].Notes = cleanNotes
				r.state.CodexAccounts[i].Tags = cleanTags
				if groupID != nil {
					r.state.CodexAccounts[i].GroupID = strings.TrimSpace(*groupID)
				}
				found = true
				break
			}
		}
	case PlatformAntigravity:
		for i := range r.state.AntigravityAccounts {
			if r.state.AntigravityAccounts[i].ID == id {
				r.state.AntigravityAccounts[i].Notes = cleanNotes
				r.state.AntigravityAccounts[i].Tags = cleanTags
				if groupID != nil {
					r.state.AntigravityAccounts[i].GroupID = strings.TrimSpace(*groupID)
				}
				found = true
				break
			}
		}
	case PlatformWorkBuddy:
		for i := range r.state.WorkBuddyAccounts {
			if r.state.WorkBuddyAccounts[i].ID == id {
				r.state.WorkBuddyAccounts[i].Notes = cleanNotes
				r.state.WorkBuddyAccounts[i].Tags = cleanTags
				if groupID != nil {
					r.state.WorkBuddyAccounts[i].GroupID = strings.TrimSpace(*groupID)
				}
				found = true
				break
			}
		}
	default:
		found = r.updateNewPlatformMetaLocked(strings.ToLower(strings.TrimSpace(platformID)), id, cleanNotes, cleanTags, groupID)
	}
	if !found {
		r.mu.Unlock()
		return r.Snapshot(), fmt.Errorf("未找到目标账号: %s/%s", platformID, id)
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

func (r *Runtime) upsertCodexLocked(rec storedCodexAccount) {
	for i := range r.state.CodexAccounts {
		if r.state.CodexAccounts[i].ID == rec.ID {
			rec.Priority = r.state.CodexAccounts[i].Priority
			r.state.CodexAccounts[i] = rec
			return
		}
	}
	rec.Priority = len(r.state.CodexAccounts)
	r.state.CodexAccounts = append(r.state.CodexAccounts, rec)
}

func (r *Runtime) upsertAntigravityLocked(rec storedAntigravityAccount) {
	for i := range r.state.AntigravityAccounts {
		if r.state.AntigravityAccounts[i].ID == rec.ID {
			rec.Priority = r.state.AntigravityAccounts[i].Priority
			r.state.AntigravityAccounts[i] = rec
			return
		}
	}
	rec.Priority = len(r.state.AntigravityAccounts)
	r.state.AntigravityAccounts = append(r.state.AntigravityAccounts, rec)
}

func (r *Runtime) upsertWorkBuddyLocked(rec storedWorkBuddyAccount) {
	for i := range r.state.WorkBuddyAccounts {
		if r.state.WorkBuddyAccounts[i].ID == rec.ID {
			rec.Priority = r.state.WorkBuddyAccounts[i].Priority
			r.state.WorkBuddyAccounts[i] = rec
			return
		}
	}
	rec.Priority = len(r.state.WorkBuddyAccounts)
	r.state.WorkBuddyAccounts = append(r.state.WorkBuddyAccounts, rec)
}

func reorderSlice[T any](items []T, orderedIDs []string, getID func(T) string, setPrio func(*T, int)) []T {
	byID := make(map[string]T, len(items))
	for _, it := range items {
		byID[getID(it)] = it
	}
	rebuilt := make([]T, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, id := range orderedIDs {
		if it, ok := byID[id]; ok {
			setPrio(&it, len(rebuilt))
			rebuilt = append(rebuilt, it)
			seen[id] = struct{}{}
		}
	}
	for _, it := range items {
		if _, ok := seen[getID(it)]; !ok {
			setPrio(&it, len(rebuilt))
			rebuilt = append(rebuilt, it)
		}
	}
	return rebuilt
}

func makeIDSet(ids []string) map[string]struct{} {
	s := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if t := strings.TrimSpace(id); t != "" {
			s[t] = struct{}{}
		}
	}
	return s
}

func maskSecret(secret string) string {
	n := len(secret)
	if n <= 8 {
		return "****"
	}
	return secret[:6] + "•••" + secret[n-4:]
}

func stableID(prefix, seed string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(seed))))
	return prefix + "_" + hex.EncodeToString(sum[:8])
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
