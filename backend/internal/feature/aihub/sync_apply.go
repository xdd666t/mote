package aihub

import (
	"context"
	"encoding/json"
	"strings"
)

// ApplySyncSnapshot 执行合并或完整覆盖，全部敏感凭据均经本机 SecretVault 重新密封后原子落盘。
func (r *Runtime) ApplySyncSnapshot(ctx context.Context, incoming SyncSnapshot, mode string) (SyncDiffPreview, error) {
	diff := r.DiffSyncSnapshot(incoming, mode)
	isReplace := strings.EqualFold(strings.TrimSpace(mode), "replace")

	codexIn := make([]storedCodexAccount, 0, len(incoming.CodexAccounts))
	for _, e := range incoming.CodexAccounts {
		rec, err := r.sealCodexEntry(e)
		if err != nil {
			return SyncDiffPreview{}, err
		}
		codexIn = append(codexIn, rec)
	}
	agIn := make([]storedAntigravityAccount, 0, len(incoming.AntigravityAccounts))
	for _, e := range incoming.AntigravityAccounts {
		rec, err := r.sealAntigravityEntry(e)
		if err != nil {
			return SyncDiffPreview{}, err
		}
		agIn = append(agIn, rec)
	}
	wbIn := make([]storedWorkBuddyAccount, 0, len(incoming.WorkBuddyAccounts))
	for _, e := range incoming.WorkBuddyAccounts {
		rec, err := r.sealWorkBuddyEntry(e)
		if err != nil {
			return SyncDiffPreview{}, err
		}
		wbIn = append(wbIn, rec)
	}
	traeIn, qoderIn, kiroIn, cursorIn, err := r.sealNewPlatformSyncEntries(incoming)
	if err != nil {
		return SyncDiffPreview{}, err
	}

	r.mu.Lock()
	if incoming.Settings != nil {
		localPaths := r.state.Settings.CustomClientPaths
		localAppPath := r.state.Settings.CodexSpecifiedAppPath
		localWSLDir := r.state.Settings.CodexWSLConfigDir
		nextSettings := sanitizeSyncedAIHubSettings(*incoming.Settings)
		nextSettings.CustomClientPaths = localPaths
		nextSettings.CodexSpecifiedAppPath = localAppPath
		nextSettings.CodexWSLConfigDir = localWSLDir
		r.state.Settings = nextSettings
	}

	if isReplace {
		r.state.Groups = append([]AccountGroup(nil), incoming.Groups...)
		r.state.Tags = append([]AccountTag(nil), incoming.Tags...)
		r.state.WakeupTasks = append([]WakeupTask(nil), incoming.WakeupTasks...)
		r.state.CodexAccounts = codexIn
		r.state.AntigravityAccounts = agIn
		r.state.WorkBuddyAccounts = wbIn
		r.state.TraeAccounts = traeIn
		r.state.QoderAccounts = qoderIn
		r.state.KiroAccounts = kiroIn
		r.state.CursorAccounts = cursorIn
	} else {
		r.mergeGroupsLocked(incoming.Groups)
		r.mergeTagsLocked(incoming.Tags)
		r.mergeWakeupTasksLocked(incoming.WakeupTasks)
		r.mergeCodexLocked(codexIn)
		r.mergeAntigravityLocked(agIn)
		r.mergeWorkBuddyLocked(wbIn)
		r.mergeNewPlatformsSyncLocked(traeIn, qoderIn, kiroIn, cursorIn)
	}

	err = r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return SyncDiffPreview{}, err
	}
	r.broadcastSnapshot()
	return diff, nil
}

func (r *Runtime) sealCodexEntry(e SyncCodexEntry) (storedCodexAccount, error) {
	accessSealed, err := r.sealSecret(e.AccessToken)
	if err != nil {
		return storedCodexAccount{}, err
	}
	refreshSealed, err := r.sealSecret(e.RefreshToken)
	if err != nil {
		return storedCodexAccount{}, err
	}
	idSealed, err := r.sealSecret(e.IDToken)
	if err != nil {
		return storedCodexAccount{}, err
	}
	apiKeySealed, err := r.sealSecret(e.APIKey)
	if err != nil {
		return storedCodexAccount{}, err
	}
	return storedCodexAccount{
		ID: e.ID, Email: e.Email, DisplayName: e.DisplayName, AccountName: e.AccountName,
		AccountStructure: e.AccountStructure, AuthMode: e.AuthMode, APIProviderMode: e.APIProviderMode,
		PlanType: e.PlanType, SubscriptionActiveUntil: e.SubscriptionActiveUntil,
		AccountID: e.AccountID, OrganizationID: e.OrganizationID, UserID: e.UserID,
		APIBaseURL: e.APIBaseURL, APIModel: e.APIModel, APIKeyMasked: e.APIKeyMasked,
		Quota: e.Quota, RequiresReauth: e.RequiresReauth, ReauthReason: e.ReauthReason,
		Disabled: e.Disabled, DisabledReason: e.DisabledReason, GroupID: e.GroupID,
		Tags: append([]string(nil), e.Tags...), Notes: e.Notes, Priority: e.Priority,
		CreatedAt: e.CreatedAt, LastUsedAt: e.LastUsedAt, LastSwitchedAt: e.LastSwitchedAt,
		LastRefreshedAt: e.LastRefreshedAt, TokenGeneration: e.TokenGeneration, TokenUpdatedAt: e.TokenUpdatedAt,
		AccessTokenSealed: accessSealed, RefreshTokenSealed: refreshSealed,
		IDTokenSealed: idSealed, APIKeySealed: apiKeySealed,
	}, nil
}

func (r *Runtime) sealAntigravityEntry(e SyncAntigravityEntry) (storedAntigravityAccount, error) {
	accessSealed, err := r.sealSecret(e.AccessToken)
	if err != nil {
		return storedAntigravityAccount{}, err
	}
	refreshSealed, err := r.sealSecret(e.RefreshToken)
	if err != nil {
		return storedAntigravityAccount{}, err
	}
	idSealed, err := r.sealSecret(e.IDToken)
	if err != nil {
		return storedAntigravityAccount{}, err
	}
	return storedAntigravityAccount{
		ID: e.ID, Email: e.Email, DisplayName: e.DisplayName, ProjectID: e.ProjectID,
		IsGCPTos: e.IsGCPTos, PendingOAuth: e.PendingOAuth, Disabled: e.Disabled, DisabledReason: e.DisabledReason,
		Quota: e.Quota, RequiresReauth: e.RequiresReauth, ReauthReason: e.ReauthReason,
		GroupID: e.GroupID, Tags: append([]string(nil), e.Tags...), Notes: e.Notes,
		Priority: e.Priority, CreatedAt: e.CreatedAt, LastUsedAt: e.LastUsedAt,
		LastSwitchedAt: e.LastSwitchedAt, LastRefreshedAt: e.LastRefreshedAt, TokenExpirySec: e.TokenExpirySec,
		AccessTokenSealed: accessSealed, RefreshTokenSealed: refreshSealed, IDTokenSealed: idSealed,
	}, nil
}

func (r *Runtime) sealWorkBuddyEntry(e SyncWorkBuddyEntry) (storedWorkBuddyAccount, error) {
	accessSealed, err := r.sealSecret(e.AccessToken)
	if err != nil {
		return storedWorkBuddyAccount{}, err
	}
	refreshSealed, err := r.sealSecret(e.RefreshToken)
	if err != nil {
		return storedWorkBuddyAccount{}, err
	}
	authRawSealed, err := r.sealSecret(e.AuthRaw)
	if err != nil {
		return storedWorkBuddyAccount{}, err
	}
	profileRawSealed, err := r.sealSecret(e.ProfileRaw)
	if err != nil {
		return storedWorkBuddyAccount{}, err
	}
	return storedWorkBuddyAccount{
		ID: e.ID, Email: e.Email, UID: e.UID, Nickname: e.Nickname,
		EnterpriseID: e.EnterpriseID, EnterpriseName: e.EnterpriseName, Domain: e.Domain,
		PaymentType: e.PaymentType, PlanType: e.PlanType, Quota: e.Quota, Checkin: e.Checkin,
		RequiresReauth: e.RequiresReauth, ReauthReason: e.ReauthReason, GroupID: e.GroupID,
		Tags: append([]string(nil), e.Tags...), Notes: e.Notes, Priority: e.Priority,
		CreatedAt: e.CreatedAt, LastUsedAt: e.LastUsedAt, LastSwitchedAt: e.LastSwitchedAt,
		LastRefreshedAt: e.LastRefreshedAt, TokenType: e.TokenType, ExpiresAt: e.ExpiresAt,
		AccessTokenSealed: accessSealed, RefreshTokenSealed: refreshSealed,
		AuthRawSealed: authRawSealed, ProfileRawSealed: profileRawSealed,
	}, nil
}

func (r *Runtime) mergeGroupsLocked(incoming []AccountGroup) {
	idxByID := make(map[string]int, len(r.state.Groups))
	for i, g := range r.state.Groups {
		idxByID[g.ID] = i
	}
	for _, g := range incoming {
		if idx, ok := idxByID[g.ID]; ok {
			if g.Name != "" {
				r.state.Groups[idx].Name = g.Name
			}
		} else {
			idxByID[g.ID] = len(r.state.Groups)
			r.state.Groups = append(r.state.Groups, g)
		}
	}
}

func (r *Runtime) mergeTagsLocked(incoming []AccountTag) {
	idxByID := make(map[string]int, len(r.state.Tags))
	seenName := make(map[string]struct{}, len(r.state.Tags))
	for i, t := range r.state.Tags {
		idxByID[t.ID] = i
		seenName[t.Platform+":"+strings.ToLower(t.Name)] = struct{}{}
	}
	for _, t := range incoming {
		name := cleanTagName(t.Name)
		if name == "" || !isValidPlatform(t.Platform) {
			continue
		}
		t.Name = name
		if idx, ok := idxByID[t.ID]; ok {
			r.state.Tags[idx].Name = name
			continue
		}
		k := t.Platform + ":" + strings.ToLower(name)
		if _, dup := seenName[k]; dup {
			continue
		}
		seenName[k] = struct{}{}
		idxByID[t.ID] = len(r.state.Tags)
		r.state.Tags = append(r.state.Tags, t)
	}
}

func (r *Runtime) mergeWakeupTasksLocked(incoming []WakeupTask) {
	idxByID := make(map[string]int, len(r.state.WakeupTasks))
	for i, t := range r.state.WakeupTasks {
		idxByID[t.ID] = i
	}
	for _, t := range incoming {
		if idx, ok := idxByID[t.ID]; ok {
			localTs := maxTs(r.state.WakeupTasks[idx].LastRunAt, r.state.WakeupTasks[idx].CreatedAt)
			remoteTs := maxTs(t.LastRunAt, t.CreatedAt)
			if remoteTs > localTs {
				r.state.WakeupTasks[idx] = t
			}
		} else {
			idxByID[t.ID] = len(r.state.WakeupTasks)
			r.state.WakeupTasks = append(r.state.WakeupTasks, t)
		}
	}
}

func (r *Runtime) mergeCodexLocked(incoming []storedCodexAccount) {
	idxByKey := make(map[string]int, len(r.state.CodexAccounts))
	for i, a := range r.state.CodexAccounts {
		idxByKey[codexMatchKey(a.ID, a.AuthMode, a.Email, a.AccountID)] = i
	}
	for _, inc := range incoming {
		k := codexMatchKey(inc.ID, inc.AuthMode, inc.Email, inc.AccountID)
		if idx, ok := idxByKey[k]; ok {
			cur := &r.state.CodexAccounts[idx]
			lTs := maxTs(cur.LastUsedAt, cur.LastSwitchedAt, cur.LastRefreshedAt, cur.TokenUpdatedAt*1000)
			rTs := maxTs(inc.LastUsedAt, inc.LastSwitchedAt, inc.LastRefreshedAt, inc.TokenUpdatedAt*1000)
			if rTs > lTs {
				inc.Priority = cur.Priority
				*cur = inc
			}
		} else {
			inc.Priority = len(r.state.CodexAccounts)
			idxByKey[k] = len(r.state.CodexAccounts)
			r.state.CodexAccounts = append(r.state.CodexAccounts, inc)
		}
	}
}

func (r *Runtime) mergeAntigravityLocked(incoming []storedAntigravityAccount) {
	idxByKey := make(map[string]int, len(r.state.AntigravityAccounts))
	for i, a := range r.state.AntigravityAccounts {
		idxByKey[agMatchKey(a.ID, a.Email)] = i
	}
	for _, inc := range incoming {
		k := agMatchKey(inc.ID, inc.Email)
		if idx, ok := idxByKey[k]; ok {
			cur := &r.state.AntigravityAccounts[idx]
			lTs := maxTs(cur.LastUsedAt, cur.LastSwitchedAt, cur.LastRefreshedAt)
			rTs := maxTs(inc.LastUsedAt, inc.LastSwitchedAt, inc.LastRefreshedAt)
			if rTs > lTs {
				inc.Priority = cur.Priority
				*cur = inc
			}
		} else {
			inc.Priority = len(r.state.AntigravityAccounts)
			idxByKey[k] = len(r.state.AntigravityAccounts)
			r.state.AntigravityAccounts = append(r.state.AntigravityAccounts, inc)
		}
	}
}

func (r *Runtime) mergeWorkBuddyLocked(incoming []storedWorkBuddyAccount) {
	idxByKey := make(map[string]int, len(r.state.WorkBuddyAccounts))
	for i, a := range r.state.WorkBuddyAccounts {
		idxByKey[wbMatchKey(a.ID, a.UID, a.Email)] = i
	}
	for _, inc := range incoming {
		k := wbMatchKey(inc.ID, inc.UID, inc.Email)
		if idx, ok := idxByKey[k]; ok {
			cur := &r.state.WorkBuddyAccounts[idx]
			lTs := maxTs(cur.LastUsedAt, cur.LastSwitchedAt, cur.LastRefreshedAt)
			rTs := maxTs(inc.LastUsedAt, inc.LastSwitchedAt, inc.LastRefreshedAt)
			if rTs > lTs {
				inc.Priority = cur.Priority
				if inc.QuotaRawSealed == "" {
					inc.QuotaRawSealed = cur.QuotaRawSealed
				}
				*cur = inc
			}
		} else {
			inc.Priority = len(r.state.WorkBuddyAccounts)
			idxByKey[k] = len(r.state.WorkBuddyAccounts)
			r.state.WorkBuddyAccounts = append(r.state.WorkBuddyAccounts, inc)
		}
	}
}

func sanitizeSyncedAIHubSettings(s AIHubSettings) AIHubSettings {
	if s.ActiveRefreshMinutes < 0 {
		s.ActiveRefreshMinutes = 0
	} else if s.ActiveRefreshMinutes > 60 {
		s.ActiveRefreshMinutes = 60
	}
	if s.AutoRefreshMinutes < 0 {
		s.AutoRefreshMinutes = 0
	} else if s.AutoRefreshMinutes > 120 {
		s.AutoRefreshMinutes = 120
	}
	return s
}

// MarshalSyncSnapshotJSON 将 SyncSnapshot 编码为规范化 JSON 供跨包传递。
func (r *Runtime) MarshalSyncSnapshotJSON() (json.RawMessage, error) {
	return json.Marshal(r.ExportSyncSnapshot())
}
