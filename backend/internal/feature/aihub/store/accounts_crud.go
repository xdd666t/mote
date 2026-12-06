package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"mote/backend/internal/feature/aihub/model"
)

func (r *Repository) BatchDeleteAccounts(ctx context.Context, platformID string, ids []string) (int, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	idSet := makeIDSet(ids)
	if len(idSet) == 0 {
		return 0, nil
	}
	r.Lock()
	defer r.Unlock()

	prevState := cloneStateForDeleteRollback(r.state)
	now := time.Now().UnixMilli()
	moved := 0
	switch plat {
	case model.PlatformCodex:
		next := make([]model.StoredCodexAccount, 0, len(r.state.CodexAccounts))
		for _, a := range r.state.CodexAccounts {
			if _, drop := idSet[a.ID]; drop {
				cp := a
				r.state.RecycledAccounts = append(r.state.RecycledAccounts, model.StoredRecycledAccount{
					RecycleID: "rc_" + model.RandomHex(8),
					Platform:  model.PlatformCodex,
					AccountID: a.ID,
					Label:     model.NonEmptyOr(a.DisplayName, a.Email),
					PlanLabel: strings.ToUpper(model.NonEmptyOr(a.PlanType, a.AuthMode)),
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
	case model.PlatformAntigravity:
		next := make([]model.StoredAntigravityAccount, 0, len(r.state.AntigravityAccounts))
		for _, a := range r.state.AntigravityAccounts {
			if _, drop := idSet[a.ID]; drop {
				cp := a
				plan := "FREE"
				if a.Quota != nil && a.Quota.SubscriptionTier != "" {
					plan = a.Quota.SubscriptionTier
				}
				r.state.RecycledAccounts = append(r.state.RecycledAccounts, model.StoredRecycledAccount{
					RecycleID:   "rc_" + model.RandomHex(8),
					Platform:    model.PlatformAntigravity,
					AccountID:   a.ID,
					Label:       model.NonEmptyOr(a.Email, a.DisplayName),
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
	case model.PlatformWorkBuddy:
		next := make([]model.StoredWorkBuddyAccount, 0, len(r.state.WorkBuddyAccounts))
		for _, a := range r.state.WorkBuddyAccounts {
			if _, drop := idSet[a.ID]; drop {
				cp := a
				plan := a.PlanType
				if a.Quota != nil && a.Quota.PlanLabel != "" {
					plan = a.Quota.PlanLabel
				}
				r.state.RecycledAccounts = append(r.state.RecycledAccounts, model.StoredRecycledAccount{
					RecycleID: "rc_" + model.RandomHex(8),
					Platform:  model.PlatformWorkBuddy,
					AccountID: a.ID,
					Label:     model.NonEmptyOr(a.Nickname, model.NonEmptyOr(a.Email, a.UID)),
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
	case model.PlatformTrae:
		next := make([]model.StoredTraeAccount, 0, len(r.state.TraeAccounts))
		for _, a := range r.state.TraeAccounts {
			if _, drop := idSet[a.ID]; drop {
				cp := a
				plan := a.PlanType
				if a.Quota != nil && a.Quota.PlanLabel != "" {
					plan = a.Quota.PlanLabel
				}
				r.state.RecycledAccounts = append(r.state.RecycledAccounts, model.StoredRecycledAccount{
					RecycleID: "rc_" + model.RandomHex(8),
					Platform:  model.PlatformTrae,
					AccountID: a.ID,
					Label:     model.NonEmptyOr(a.Nickname, model.NonEmptyOr(a.Email, a.UserID)),
					PlanLabel: plan,
					DeletedAt: now,
					Trae:      &cp,
				})
				moved++
			} else {
				a.Priority = len(next)
				next = append(next, a)
			}
		}
		r.state.TraeAccounts = next
	case model.PlatformQoder:
		next := make([]model.StoredQoderAccount, 0, len(r.state.QoderAccounts))
		for _, a := range r.state.QoderAccounts {
			if _, drop := idSet[a.ID]; drop {
				cp := a
				plan := a.PlanType
				if a.Quota != nil && a.Quota.PlanTag != "" {
					plan = a.Quota.PlanTag
				}
				r.state.RecycledAccounts = append(r.state.RecycledAccounts, model.StoredRecycledAccount{
					RecycleID: "rc_" + model.RandomHex(8),
					Platform:  model.PlatformQoder,
					AccountID: a.ID,
					Label:     model.NonEmptyOr(a.DisplayName, model.NonEmptyOr(a.Email, a.UserID)),
					PlanLabel: plan,
					DeletedAt: now,
					Qoder:     &cp,
				})
				moved++
			} else {
				a.Priority = len(next)
				next = append(next, a)
			}
		}
		r.state.QoderAccounts = next
	case model.PlatformKiro:
		next := make([]model.StoredKiroAccount, 0, len(r.state.KiroAccounts))
		for _, a := range r.state.KiroAccounts {
			if _, drop := idSet[a.ID]; drop {
				cp := a
				plan := ""
				if a.Quota != nil {
					plan = a.Quota.PlanName
				}
				r.state.RecycledAccounts = append(r.state.RecycledAccounts, model.StoredRecycledAccount{
					RecycleID: "rc_" + model.RandomHex(8),
					Platform:  model.PlatformKiro,
					AccountID: a.ID,
					Label:     model.NonEmptyOr(a.Email, a.UserID),
					PlanLabel: plan,
					DeletedAt: now,
					Kiro:      &cp,
				})
				moved++
			} else {
				a.Priority = len(next)
				next = append(next, a)
			}
		}
		r.state.KiroAccounts = next
	case model.PlatformCursor:
		next := make([]model.StoredCursorAccount, 0, len(r.state.CursorAccounts))
		for _, a := range r.state.CursorAccounts {
			if _, drop := idSet[a.ID]; drop {
				cp := a
				plan := a.MembershipType
				if a.Quota != nil && a.Quota.PlanLabel != "" {
					plan = a.Quota.PlanLabel
				}
				r.state.RecycledAccounts = append(r.state.RecycledAccounts, model.StoredRecycledAccount{
					RecycleID: "rc_" + model.RandomHex(8),
					Platform:  model.PlatformCursor,
					AccountID: a.ID,
					Label:     model.NonEmptyOr(a.Email, a.Name),
					PlanLabel: plan,
					DeletedAt: now,
					Cursor:    &cp,
				})
				moved++
			} else {
				a.Priority = len(next)
				next = append(next, a)
			}
		}
		r.state.CursorAccounts = next
	default:
		return 0, fmt.Errorf("不支持的平台: %s", platformID)
	}

	if _, dropActive := idSet[r.state.ActiveAccountIDs[plat]]; dropActive {
		delete(r.state.ActiveAccountIDs, plat)
	}
	if moved > 0 {
		if err := r.SaveLocked(ctx); err != nil {
			r.state = prevState
			return 0, err
		}
	}
	return moved, nil
}

func (r *Repository) ReorderAccounts(ctx context.Context, platformID string, orderedIDs []string) error {
	return r.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		switch strings.ToLower(strings.TrimSpace(platformID)) {
		case model.PlatformCodex:
			st.CodexAccounts = reorderSlice(st.CodexAccounts, orderedIDs, func(a model.StoredCodexAccount) string { return a.ID }, func(a *model.StoredCodexAccount, p int) { a.Priority = p })
		case model.PlatformAntigravity:
			st.AntigravityAccounts = reorderSlice(st.AntigravityAccounts, orderedIDs, func(a model.StoredAntigravityAccount) string { return a.ID }, func(a *model.StoredAntigravityAccount, p int) { a.Priority = p })
		case model.PlatformWorkBuddy:
			st.WorkBuddyAccounts = reorderSlice(st.WorkBuddyAccounts, orderedIDs, func(a model.StoredWorkBuddyAccount) string { return a.ID }, func(a *model.StoredWorkBuddyAccount, p int) { a.Priority = p })
		case model.PlatformTrae:
			st.TraeAccounts = reorderSlice(st.TraeAccounts, orderedIDs, func(a model.StoredTraeAccount) string { return a.ID }, func(a *model.StoredTraeAccount, p int) { a.Priority = p })
		case model.PlatformQoder:
			st.QoderAccounts = reorderSlice(st.QoderAccounts, orderedIDs, func(a model.StoredQoderAccount) string { return a.ID }, func(a *model.StoredQoderAccount, p int) { a.Priority = p })
		case model.PlatformKiro:
			st.KiroAccounts = reorderSlice(st.KiroAccounts, orderedIDs, func(a model.StoredKiroAccount) string { return a.ID }, func(a *model.StoredKiroAccount, p int) { a.Priority = p })
		case model.PlatformCursor:
			st.CursorAccounts = reorderSlice(st.CursorAccounts, orderedIDs, func(a model.StoredCursorAccount) string { return a.ID }, func(a *model.StoredCursorAccount, p int) { a.Priority = p })
		default:
			return false, fmt.Errorf("不支持的平台: %s", platformID)
		}
		return true, nil
	})
}

func (r *Repository) UpdateAccountMeta(ctx context.Context, platformID, id, notes string, tags []string, groupID *string) error {
	cleanNotes := strings.TrimSpace(notes)
	cleanTags := NormalizeTags(tags)
	return r.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		found := false
		switch strings.ToLower(strings.TrimSpace(platformID)) {
		case model.PlatformCodex:
			for i := range st.CodexAccounts {
				if st.CodexAccounts[i].ID == id {
					st.CodexAccounts[i].Notes = cleanNotes
					st.CodexAccounts[i].Tags = cleanTags
					if groupID != nil {
						st.CodexAccounts[i].GroupID = strings.TrimSpace(*groupID)
					}
					found = true
					break
				}
			}
		case model.PlatformAntigravity:
			for i := range st.AntigravityAccounts {
				if st.AntigravityAccounts[i].ID == id {
					st.AntigravityAccounts[i].Notes = cleanNotes
					st.AntigravityAccounts[i].Tags = cleanTags
					if groupID != nil {
						st.AntigravityAccounts[i].GroupID = strings.TrimSpace(*groupID)
					}
					found = true
					break
				}
			}
		case model.PlatformWorkBuddy:
			for i := range st.WorkBuddyAccounts {
				if st.WorkBuddyAccounts[i].ID == id {
					st.WorkBuddyAccounts[i].Notes = cleanNotes
					st.WorkBuddyAccounts[i].Tags = cleanTags
					if groupID != nil {
						st.WorkBuddyAccounts[i].GroupID = strings.TrimSpace(*groupID)
					}
					found = true
					break
				}
			}
		case model.PlatformTrae:
			for i := range st.TraeAccounts {
				if st.TraeAccounts[i].ID == id {
					st.TraeAccounts[i].Notes = cleanNotes
					st.TraeAccounts[i].Tags = cleanTags
					if groupID != nil {
						st.TraeAccounts[i].GroupID = strings.TrimSpace(*groupID)
					}
					found = true
					break
				}
			}
		case model.PlatformQoder:
			for i := range st.QoderAccounts {
				if st.QoderAccounts[i].ID == id {
					st.QoderAccounts[i].Notes = cleanNotes
					st.QoderAccounts[i].Tags = cleanTags
					if groupID != nil {
						st.QoderAccounts[i].GroupID = strings.TrimSpace(*groupID)
					}
					found = true
					break
				}
			}
		case model.PlatformKiro:
			for i := range st.KiroAccounts {
				if st.KiroAccounts[i].ID == id {
					st.KiroAccounts[i].Notes = cleanNotes
					st.KiroAccounts[i].Tags = cleanTags
					if groupID != nil {
						st.KiroAccounts[i].GroupID = strings.TrimSpace(*groupID)
					}
					found = true
					break
				}
			}
		case model.PlatformCursor:
			for i := range st.CursorAccounts {
				if st.CursorAccounts[i].ID == id {
					st.CursorAccounts[i].Notes = cleanNotes
					st.CursorAccounts[i].Tags = cleanTags
					if groupID != nil {
						st.CursorAccounts[i].GroupID = strings.TrimSpace(*groupID)
					}
					found = true
					break
				}
			}
		}
		if !found {
			return false, fmt.Errorf("未找到目标账号: %s/%s", platformID, id)
		}
		return true, nil
	})
}

func cloneStateForDeleteRollback(st model.PersistedHubStateV4) model.PersistedHubStateV4 {
	cp := st
	cp.CodexAccounts = append([]model.StoredCodexAccount(nil), st.CodexAccounts...)
	cp.AntigravityAccounts = append([]model.StoredAntigravityAccount(nil), st.AntigravityAccounts...)
	cp.WorkBuddyAccounts = append([]model.StoredWorkBuddyAccount(nil), st.WorkBuddyAccounts...)
	cp.TraeAccounts = append([]model.StoredTraeAccount(nil), st.TraeAccounts...)
	cp.QoderAccounts = append([]model.StoredQoderAccount(nil), st.QoderAccounts...)
	cp.KiroAccounts = append([]model.StoredKiroAccount(nil), st.KiroAccounts...)
	cp.CursorAccounts = append([]model.StoredCursorAccount(nil), st.CursorAccounts...)
	cp.RecycledAccounts = append([]model.StoredRecycledAccount(nil), st.RecycledAccounts...)
	cp.ActiveAccountIDs = make(map[string]string, len(st.ActiveAccountIDs))
	for k, v := range st.ActiveAccountIDs {
		cp.ActiveAccountIDs[k] = v
	}
	return cp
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
