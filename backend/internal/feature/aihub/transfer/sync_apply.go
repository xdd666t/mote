package transfer

import (
	"context"
	"encoding/json"
	"strings"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/store"
)

// ApplySyncSnapshot 执行合并或完整覆盖，全部敏感凭据均经本机 SecretVault 重新密封后原子落盘。
func (s *Service) ApplySyncSnapshot(ctx context.Context, incoming SyncSnapshot, mode string) (SyncDiffPreview, error) {
	diff := s.DiffSyncSnapshot(incoming, mode)
	isReplace := strings.EqualFold(strings.TrimSpace(mode), "replace")

	codexIn := make([]model.StoredCodexAccount, 0, len(incoming.CodexAccounts))
	for _, e := range incoming.CodexAccounts {
		rec, err := s.sealCodexEntry(e)
		if err != nil {
			return SyncDiffPreview{}, err
		}
		codexIn = append(codexIn, rec)
	}
	agIn := make([]model.StoredAntigravityAccount, 0, len(incoming.AntigravityAccounts))
	for _, e := range incoming.AntigravityAccounts {
		rec, err := s.sealAntigravityEntry(e)
		if err != nil {
			return SyncDiffPreview{}, err
		}
		agIn = append(agIn, rec)
	}
	wbIn := make([]model.StoredWorkBuddyAccount, 0, len(incoming.WorkBuddyAccounts))
	for _, e := range incoming.WorkBuddyAccounts {
		rec, err := s.sealWorkBuddyEntry(e)
		if err != nil {
			return SyncDiffPreview{}, err
		}
		wbIn = append(wbIn, rec)
	}
	traeIn, qoderIn, kiroIn, cursorIn, err := s.sealNewPlatformSyncEntries(incoming)
	if err != nil {
		return SyncDiffPreview{}, err
	}

	s.repo.Lock()
	if incoming.Settings != nil {
		localPaths := s.repo.StateLocked().Settings.CustomClientPaths
		localAppPath := s.repo.StateLocked().Settings.CodexSpecifiedAppPath
		localWSLDir := s.repo.StateLocked().Settings.CodexWSLConfigDir
		nextSettings := sanitizeSyncedAIHubSettings(*incoming.Settings)
		nextSettings.CustomClientPaths = localPaths
		nextSettings.CodexSpecifiedAppPath = localAppPath
		nextSettings.CodexWSLConfigDir = localWSLDir
		s.repo.StateLocked().Settings = nextSettings
	}

	if isReplace {
		s.repo.StateLocked().Groups = append([]model.AccountGroup(nil), incoming.Groups...)
		s.repo.StateLocked().Tags = append([]model.AccountTag(nil), incoming.Tags...)
		s.repo.StateLocked().WakeupTasks = append([]model.WakeupTask(nil), incoming.WakeupTasks...)
		s.repo.StateLocked().CodexAccounts = codexIn
		s.repo.StateLocked().AntigravityAccounts = agIn
		s.repo.StateLocked().WorkBuddyAccounts = wbIn
		s.repo.StateLocked().TraeAccounts = traeIn
		s.repo.StateLocked().QoderAccounts = qoderIn
		s.repo.StateLocked().KiroAccounts = kiroIn
		s.repo.StateLocked().CursorAccounts = cursorIn
	} else {
		s.mergeGroupsLocked(incoming.Groups)
		s.mergeTagsLocked(incoming.Tags)
		s.mergeWakeupTasksLocked(incoming.WakeupTasks)
		s.mergeCodexLocked(codexIn)
		s.mergeAntigravityLocked(agIn)
		s.mergeWorkBuddyLocked(wbIn)
		s.mergeNewPlatformsSyncLocked(traeIn, qoderIn, kiroIn, cursorIn)
	}

	err = s.repo.SaveLocked(ctx)
	s.repo.Unlock()
	if err != nil {
		return SyncDiffPreview{}, err
	}
	s.host.BroadcastLatestSnapshot()
	return diff, nil
}

func (s *Service) sealCodexEntry(e SyncCodexEntry) (model.StoredCodexAccount, error) {
	accessSealed, err := s.env.SealSecret(e.AccessToken)
	if err != nil {
		return model.StoredCodexAccount{}, err
	}
	refreshSealed, err := s.env.SealSecret(e.RefreshToken)
	if err != nil {
		return model.StoredCodexAccount{}, err
	}
	idSealed, err := s.env.SealSecret(e.IDToken)
	if err != nil {
		return model.StoredCodexAccount{}, err
	}
	apiKeySealed, err := s.env.SealSecret(e.APIKey)
	if err != nil {
		return model.StoredCodexAccount{}, err
	}
	return model.StoredCodexAccount{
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

func (s *Service) sealAntigravityEntry(e SyncAntigravityEntry) (model.StoredAntigravityAccount, error) {
	accessSealed, err := s.env.SealSecret(e.AccessToken)
	if err != nil {
		return model.StoredAntigravityAccount{}, err
	}
	refreshSealed, err := s.env.SealSecret(e.RefreshToken)
	if err != nil {
		return model.StoredAntigravityAccount{}, err
	}
	idSealed, err := s.env.SealSecret(e.IDToken)
	if err != nil {
		return model.StoredAntigravityAccount{}, err
	}
	return model.StoredAntigravityAccount{
		ID: e.ID, Email: e.Email, DisplayName: e.DisplayName, ProjectID: e.ProjectID,
		IsGCPTos: e.IsGCPTos, PendingOAuth: e.PendingOAuth, Disabled: e.Disabled, DisabledReason: e.DisabledReason,
		Quota: e.Quota, RequiresReauth: e.RequiresReauth, ReauthReason: e.ReauthReason,
		GroupID: e.GroupID, Tags: append([]string(nil), e.Tags...), Notes: e.Notes,
		Priority: e.Priority, CreatedAt: e.CreatedAt, LastUsedAt: e.LastUsedAt,
		LastSwitchedAt: e.LastSwitchedAt, LastRefreshedAt: e.LastRefreshedAt, TokenExpirySec: e.TokenExpirySec,
		AccessTokenSealed: accessSealed, RefreshTokenSealed: refreshSealed, IDTokenSealed: idSealed,
	}, nil
}

func (s *Service) sealWorkBuddyEntry(e SyncWorkBuddyEntry) (model.StoredWorkBuddyAccount, error) {
	accessSealed, err := s.env.SealSecret(e.AccessToken)
	if err != nil {
		return model.StoredWorkBuddyAccount{}, err
	}
	refreshSealed, err := s.env.SealSecret(e.RefreshToken)
	if err != nil {
		return model.StoredWorkBuddyAccount{}, err
	}
	authRawSealed, err := s.env.SealSecret(e.AuthRaw)
	if err != nil {
		return model.StoredWorkBuddyAccount{}, err
	}
	profileRawSealed, err := s.env.SealSecret(e.ProfileRaw)
	if err != nil {
		return model.StoredWorkBuddyAccount{}, err
	}
	return model.StoredWorkBuddyAccount{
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

func (s *Service) mergeGroupsLocked(incoming []model.AccountGroup) {
	idxByID := make(map[string]int, len(s.repo.StateLocked().Groups))
	for i, g := range s.repo.StateLocked().Groups {
		idxByID[g.ID] = i
	}
	for _, g := range incoming {
		if idx, ok := idxByID[g.ID]; ok {
			if g.Name != "" {
				s.repo.StateLocked().Groups[idx].Name = g.Name
			}
		} else {
			idxByID[g.ID] = len(s.repo.StateLocked().Groups)
			s.repo.StateLocked().Groups = append(s.repo.StateLocked().Groups, g)
		}
	}
}

func (s *Service) mergeTagsLocked(incoming []model.AccountTag) {
	idxByID := make(map[string]int, len(s.repo.StateLocked().Tags))
	seenName := make(map[string]struct{}, len(s.repo.StateLocked().Tags))
	for i, t := range s.repo.StateLocked().Tags {
		idxByID[t.ID] = i
		seenName[t.Platform+":"+strings.ToLower(t.Name)] = struct{}{}
	}
	for _, t := range incoming {
		name := store.CleanTagName(t.Name)
		if name == "" || !store.IsValidPlatform(t.Platform) {
			continue
		}
		t.Name = name
		if idx, ok := idxByID[t.ID]; ok {
			s.repo.StateLocked().Tags[idx].Name = name
			continue
		}
		k := t.Platform + ":" + strings.ToLower(name)
		if _, dup := seenName[k]; dup {
			continue
		}
		seenName[k] = struct{}{}
		idxByID[t.ID] = len(s.repo.StateLocked().Tags)
		s.repo.StateLocked().Tags = append(s.repo.StateLocked().Tags, t)
	}
}

func (s *Service) mergeWakeupTasksLocked(incoming []model.WakeupTask) {
	idxByID := make(map[string]int, len(s.repo.StateLocked().WakeupTasks))
	for i, t := range s.repo.StateLocked().WakeupTasks {
		idxByID[t.ID] = i
	}
	for _, t := range incoming {
		if idx, ok := idxByID[t.ID]; ok {
			localTs := maxTs(s.repo.StateLocked().WakeupTasks[idx].LastRunAt, s.repo.StateLocked().WakeupTasks[idx].CreatedAt)
			remoteTs := maxTs(t.LastRunAt, t.CreatedAt)
			if remoteTs > localTs {
				s.repo.StateLocked().WakeupTasks[idx] = t
			}
		} else {
			idxByID[t.ID] = len(s.repo.StateLocked().WakeupTasks)
			s.repo.StateLocked().WakeupTasks = append(s.repo.StateLocked().WakeupTasks, t)
		}
	}
}

func (s *Service) mergeCodexLocked(incoming []model.StoredCodexAccount) {
	idxByKey := make(map[string]int, len(s.repo.StateLocked().CodexAccounts))
	for i, a := range s.repo.StateLocked().CodexAccounts {
		idxByKey[codexMatchKey(a.ID, a.AuthMode, a.Email, a.AccountID)] = i
	}
	for _, inc := range incoming {
		k := codexMatchKey(inc.ID, inc.AuthMode, inc.Email, inc.AccountID)
		if idx, ok := idxByKey[k]; ok {
			cur := &s.repo.StateLocked().CodexAccounts[idx]
			lTs := maxTs(cur.LastUsedAt, cur.LastSwitchedAt, cur.LastRefreshedAt, cur.TokenUpdatedAt*1000)
			rTs := maxTs(inc.LastUsedAt, inc.LastSwitchedAt, inc.LastRefreshedAt, inc.TokenUpdatedAt*1000)
			if rTs > lTs {
				inc.Priority = cur.Priority
				*cur = inc
			}
		} else {
			inc.Priority = len(s.repo.StateLocked().CodexAccounts)
			idxByKey[k] = len(s.repo.StateLocked().CodexAccounts)
			s.repo.StateLocked().CodexAccounts = append(s.repo.StateLocked().CodexAccounts, inc)
		}
	}
}

func (s *Service) mergeAntigravityLocked(incoming []model.StoredAntigravityAccount) {
	idxByKey := make(map[string]int, len(s.repo.StateLocked().AntigravityAccounts))
	for i, a := range s.repo.StateLocked().AntigravityAccounts {
		idxByKey[agMatchKey(a.ID, a.Email)] = i
	}
	for _, inc := range incoming {
		k := agMatchKey(inc.ID, inc.Email)
		if idx, ok := idxByKey[k]; ok {
			cur := &s.repo.StateLocked().AntigravityAccounts[idx]
			lTs := maxTs(cur.LastUsedAt, cur.LastSwitchedAt, cur.LastRefreshedAt)
			rTs := maxTs(inc.LastUsedAt, inc.LastSwitchedAt, inc.LastRefreshedAt)
			if rTs > lTs {
				inc.Priority = cur.Priority
				*cur = inc
			}
		} else {
			inc.Priority = len(s.repo.StateLocked().AntigravityAccounts)
			idxByKey[k] = len(s.repo.StateLocked().AntigravityAccounts)
			s.repo.StateLocked().AntigravityAccounts = append(s.repo.StateLocked().AntigravityAccounts, inc)
		}
	}
}

func (s *Service) mergeWorkBuddyLocked(incoming []model.StoredWorkBuddyAccount) {
	idxByKey := make(map[string]int, len(s.repo.StateLocked().WorkBuddyAccounts))
	for i, a := range s.repo.StateLocked().WorkBuddyAccounts {
		idxByKey[wbMatchKey(a.ID, a.UID, a.Email)] = i
	}
	for _, inc := range incoming {
		k := wbMatchKey(inc.ID, inc.UID, inc.Email)
		if idx, ok := idxByKey[k]; ok {
			cur := &s.repo.StateLocked().WorkBuddyAccounts[idx]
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
			inc.Priority = len(s.repo.StateLocked().WorkBuddyAccounts)
			idxByKey[k] = len(s.repo.StateLocked().WorkBuddyAccounts)
			s.repo.StateLocked().WorkBuddyAccounts = append(s.repo.StateLocked().WorkBuddyAccounts, inc)
		}
	}
}

func sanitizeSyncedAIHubSettings(s model.AIHubSettings) model.AIHubSettings {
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
func (s *Service) MarshalSyncSnapshotJSON() (json.RawMessage, error) {
	return json.Marshal(s.ExportSyncSnapshot())
}
