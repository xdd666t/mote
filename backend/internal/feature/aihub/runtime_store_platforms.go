package aihub

import (
	"context"
	"encoding/json"
	"strings"
)

func computeSummaryNewPlatforms(
	s *QuotaSummary,
	trae []TraeAccountRecord,
	qoder []QoderAccountRecord,
	kiro []KiroAccountRecord,
	cursor []CursorAccountRecord,
) {
	s.TraeCount = len(trae)
	s.QoderCount = len(qoder)
	s.KiroCount = len(kiro)
	s.CursorCount = len(cursor)
	s.TotalAccounts += len(trae) + len(qoder) + len(kiro) + len(cursor)

	for _, a := range trae {
		if a.Checkin != nil && a.Checkin.CheckedInToday {
			s.TraeCheckedIn++
		}
		if a.RequiresReauth {
			s.NeedsReauthAccounts++
		}
		if a.Quota != nil && a.Quota.HasUsage && (a.Quota.UsageExhausted || a.Quota.RemainingPercent <= 20) {
			s.LowQuotaAccounts++
		} else if !a.RequiresReauth {
			s.HealthyAccounts++
		}
	}
	for _, a := range qoder {
		if a.Checkin != nil && a.Checkin.CheckedInToday {
			s.QoderCheckedIn++
		}
		if a.RequiresReauth {
			s.NeedsReauthAccounts++
		}
		if a.Quota != nil && a.Quota.HasUsage && a.Quota.RemainingPercent <= 20 {
			s.LowQuotaAccounts++
		} else if !a.RequiresReauth {
			s.HealthyAccounts++
		}
	}
	for _, a := range kiro {
		if a.RequiresReauth || a.IsBanned {
			s.NeedsReauthAccounts++
		}
		if a.Quota != nil && a.Quota.HasCredits && a.Quota.RemainingPercent <= 20 {
			s.LowQuotaAccounts++
		} else if !a.RequiresReauth && !a.IsBanned {
			s.HealthyAccounts++
		}
	}
	for _, a := range cursor {
		if a.RequiresReauth || a.IsBanned {
			s.NeedsReauthAccounts++
		}
		if a.Quota != nil && a.Quota.HasUsage && a.Quota.RemainingPercent <= 20 {
			s.LowQuotaAccounts++
		} else if !a.RequiresReauth && !a.IsBanned {
			s.HealthyAccounts++
		}
	}
}

func isValidCustomClientPathKey(key string) bool {
	switch key {
	case PlatformCodex, PlatformAntigravity, PlatformWorkBuddy,
		PlatformTrae, PlatformQoder, PlatformKiro, PlatformCursor,
		"antigravity_ide", "antigravity_cli",
		TraeVariantCN, TraeVariantSoloCN, TraeVariantSolo,
		QoderChannelCN, "qoder_cn_desktop", "qoder_cn_cli", "qoder_desktop", "qoder_ide", "qoder_cli":
		return true
	}
	return false
}

func (r *Runtime) batchDeleteNewPlatformLocked(plat string, idSet map[string]struct{}, now int64) (int, bool) {
	moved := 0
	switch plat {
	case PlatformTrae:
		next := make([]storedTraeAccount, 0, len(r.state.TraeAccounts))
		for _, a := range r.state.TraeAccounts {
			if _, drop := idSet[a.ID]; drop {
				cp := a
				plan := a.PlanType
				if a.Quota != nil && a.Quota.PlanLabel != "" {
					plan = a.Quota.PlanLabel
				}
				r.state.RecycledAccounts = append(r.state.RecycledAccounts, storedRecycledAccount{
					RecycleID: "rc_" + randomHex(8),
					Platform:  PlatformTrae,
					AccountID: a.ID,
					Label:     nonEmptyOr(a.Nickname, nonEmptyOr(a.Email, a.UserID)),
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
		return moved, true
	case PlatformQoder:
		next := make([]storedQoderAccount, 0, len(r.state.QoderAccounts))
		for _, a := range r.state.QoderAccounts {
			if _, drop := idSet[a.ID]; drop {
				cp := a
				plan := a.PlanType
				if a.Quota != nil && a.Quota.PlanTag != "" {
					plan = a.Quota.PlanTag
				}
				r.state.RecycledAccounts = append(r.state.RecycledAccounts, storedRecycledAccount{
					RecycleID: "rc_" + randomHex(8),
					Platform:  PlatformQoder,
					AccountID: a.ID,
					Label:     nonEmptyOr(a.DisplayName, nonEmptyOr(a.Email, a.UserID)),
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
		return moved, true
	case PlatformKiro:
		next := make([]storedKiroAccount, 0, len(r.state.KiroAccounts))
		for _, a := range r.state.KiroAccounts {
			if _, drop := idSet[a.ID]; drop {
				cp := a
				plan := ""
				if a.Quota != nil {
					plan = a.Quota.PlanName
				}
				r.state.RecycledAccounts = append(r.state.RecycledAccounts, storedRecycledAccount{
					RecycleID: "rc_" + randomHex(8),
					Platform:  PlatformKiro,
					AccountID: a.ID,
					Label:     nonEmptyOr(a.Email, a.UserID),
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
		return moved, true
	case PlatformCursor:
		next := make([]storedCursorAccount, 0, len(r.state.CursorAccounts))
		for _, a := range r.state.CursorAccounts {
			if _, drop := idSet[a.ID]; drop {
				cp := a
				plan := a.MembershipType
				if a.Quota != nil && a.Quota.PlanLabel != "" {
					plan = a.Quota.PlanLabel
				}
				r.state.RecycledAccounts = append(r.state.RecycledAccounts, storedRecycledAccount{
					RecycleID: "rc_" + randomHex(8),
					Platform:  PlatformCursor,
					AccountID: a.ID,
					Label:     nonEmptyOr(a.Email, a.Name),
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
		return moved, true
	default:
		return 0, false
	}
}

func (r *Runtime) reorderNewPlatformLocked(plat string, orderedIDs []string) bool {
	switch plat {
	case PlatformTrae:
		r.state.TraeAccounts = reorderSlice(r.state.TraeAccounts, orderedIDs, func(a storedTraeAccount) string { return a.ID }, func(a *storedTraeAccount, p int) { a.Priority = p })
		return true
	case PlatformQoder:
		r.state.QoderAccounts = reorderSlice(r.state.QoderAccounts, orderedIDs, func(a storedQoderAccount) string { return a.ID }, func(a *storedQoderAccount, p int) { a.Priority = p })
		return true
	case PlatformKiro:
		r.state.KiroAccounts = reorderSlice(r.state.KiroAccounts, orderedIDs, func(a storedKiroAccount) string { return a.ID }, func(a *storedKiroAccount, p int) { a.Priority = p })
		return true
	case PlatformCursor:
		r.state.CursorAccounts = reorderSlice(r.state.CursorAccounts, orderedIDs, func(a storedCursorAccount) string { return a.ID }, func(a *storedCursorAccount, p int) { a.Priority = p })
		return true
	default:
		return false
	}
}

func (r *Runtime) updateNewPlatformMetaLocked(plat, id, cleanNotes string, cleanTags []string, groupID *string) bool {
	switch plat {
	case PlatformTrae:
		for i := range r.state.TraeAccounts {
			if r.state.TraeAccounts[i].ID == id {
				r.state.TraeAccounts[i].Notes = cleanNotes
				r.state.TraeAccounts[i].Tags = cleanTags
				if groupID != nil {
					r.state.TraeAccounts[i].GroupID = strings.TrimSpace(*groupID)
				}
				return true
			}
		}
	case PlatformQoder:
		for i := range r.state.QoderAccounts {
			if r.state.QoderAccounts[i].ID == id {
				r.state.QoderAccounts[i].Notes = cleanNotes
				r.state.QoderAccounts[i].Tags = cleanTags
				if groupID != nil {
					r.state.QoderAccounts[i].GroupID = strings.TrimSpace(*groupID)
				}
				return true
			}
		}
	case PlatformKiro:
		for i := range r.state.KiroAccounts {
			if r.state.KiroAccounts[i].ID == id {
				r.state.KiroAccounts[i].Notes = cleanNotes
				r.state.KiroAccounts[i].Tags = cleanTags
				if groupID != nil {
					r.state.KiroAccounts[i].GroupID = strings.TrimSpace(*groupID)
				}
				return true
			}
		}
	case PlatformCursor:
		for i := range r.state.CursorAccounts {
			if r.state.CursorAccounts[i].ID == id {
				r.state.CursorAccounts[i].Notes = cleanNotes
				r.state.CursorAccounts[i].Tags = cleanTags
				if groupID != nil {
					r.state.CursorAccounts[i].GroupID = strings.TrimSpace(*groupID)
				}
				return true
			}
		}
	}
	return false
}

// ExportBackupAccounts 返回供 Mote 整机加密备份打包的全平台凭据集合（外层受主密码 AES-256-GCM 保护）。
func (r *Runtime) ExportBackupAccounts() []any {
	r.mu.RLock()
	codex := append([]storedCodexAccount(nil), r.state.CodexAccounts...)
	ag := append([]storedAntigravityAccount(nil), r.state.AntigravityAccounts...)
	wb := append([]storedWorkBuddyAccount(nil), r.state.WorkBuddyAccounts...)
	trae := append([]storedTraeAccount(nil), r.state.TraeAccounts...)
	qoder := append([]storedQoderAccount(nil), r.state.QoderAccounts...)
	kiro := append([]storedKiroAccount(nil), r.state.KiroAccounts...)
	cursor := append([]storedCursorAccount(nil), r.state.CursorAccounts...)
	r.mu.RUnlock()

	out := make([]any, 0, len(codex)+len(ag)+len(wb)+len(trae)+len(qoder)+len(kiro)+len(cursor))
	for _, a := range codex {
		out = append(out, map[string]any{"platform": PlatformCodex, "record": r.toCodexCockpitExportItem(a)})
	}
	for _, a := range ag {
		out = append(out, map[string]any{"platform": PlatformAntigravity, "record": r.toAntigravityCockpitExportItem(a)})
	}
	for _, a := range wb {
		out = append(out, map[string]any{"platform": PlatformWorkBuddy, "record": r.toWorkBuddyCockpitExportItem(a)})
	}
	for _, a := range trae {
		out = append(out, map[string]any{"platform": PlatformTrae, "record": r.toTraeCockpitExportItem(a)})
	}
	for _, a := range qoder {
		out = append(out, map[string]any{"platform": PlatformQoder, "record": r.toQoderCockpitExportItem(a)})
	}
	for _, a := range kiro {
		out = append(out, map[string]any{"platform": PlatformKiro, "record": r.toKiroCockpitExportItem(a)})
	}
	for _, a := range cursor {
		out = append(out, map[string]any{"platform": PlatformCursor, "record": r.toCursorCockpitExportItem(a)})
	}
	return out
}

// ImportBackupData 兼容 Mote 整机备份恢复，完整解封并合并全平台凭据与元数据。
func (r *Runtime) ImportBackupData(ctx context.Context, accountsRaw, _ json.RawMessage) (int, int, error) {
	if len(accountsRaw) == 0 {
		return 0, 0, nil
	}
	var items []struct {
		Platform string          `json:"platform"`
		Record   json.RawMessage `json:"record"`
	}
	if err := json.Unmarshal(accountsRaw, &items); err != nil {
		return 0, 0, nil
	}
	added := 0
	for _, it := range items {
		var m map[string]any
		if json.Unmarshal(it.Record, &m) != nil {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(it.Platform)) {
		case PlatformCodex:
			if _, _, err := r.importCodexEntryLocal(ctx, m, ""); err == nil {
				added++
			}
		case PlatformAntigravity:
			if _, _, err := r.importAntigravityEntryLocal(ctx, m, ""); err == nil {
				added++
			}
		case PlatformWorkBuddy:
			if _, _, err := r.importWorkBuddyEntryLocal(ctx, m, ""); err == nil {
				added++
			}
		case PlatformTrae, TraeVariantCN, TraeVariantSolo, TraeVariantSoloCN:
			if _, _, err := r.importTraeEntryLocal(ctx, m, strings.ToLower(strings.TrimSpace(it.Platform))); err == nil {
				added++
			}
		case PlatformQoder, QoderChannelCN:
			if _, _, err := r.importQoderEntryLocal(ctx, m, strings.ToLower(strings.TrimSpace(it.Platform))); err == nil {
				added++
			}
		case PlatformKiro:
			if _, _, err := r.importKiroEntryLocal(ctx, m); err == nil {
				added++
			}
		case PlatformCursor:
			if _, _, err := r.importCursorEntryLocal(ctx, m); err == nil {
				added++
			}
		}
	}
	if added > 0 {
		r.broadcastSnapshot()
	}
	return added, 0, nil
}

func (r *Runtime) upsertTraeLocked(rec storedTraeAccount) {
	for i := range r.state.TraeAccounts {
		if r.state.TraeAccounts[i].ID == rec.ID {
			rec.Priority = r.state.TraeAccounts[i].Priority
			r.state.TraeAccounts[i] = rec
			return
		}
	}
	rec.Priority = len(r.state.TraeAccounts)
	r.state.TraeAccounts = append(r.state.TraeAccounts, rec)
}

func (r *Runtime) upsertQoderLocked(rec storedQoderAccount) {
	for i := range r.state.QoderAccounts {
		if r.state.QoderAccounts[i].ID == rec.ID {
			rec.Priority = r.state.QoderAccounts[i].Priority
			r.state.QoderAccounts[i] = rec
			return
		}
	}
	rec.Priority = len(r.state.QoderAccounts)
	r.state.QoderAccounts = append(r.state.QoderAccounts, rec)
}

func (r *Runtime) upsertKiroLocked(rec storedKiroAccount) {
	for i := range r.state.KiroAccounts {
		if r.state.KiroAccounts[i].ID == rec.ID {
			rec.Priority = r.state.KiroAccounts[i].Priority
			r.state.KiroAccounts[i] = rec
			return
		}
	}
	rec.Priority = len(r.state.KiroAccounts)
	r.state.KiroAccounts = append(r.state.KiroAccounts, rec)
}

func (r *Runtime) upsertCursorLocked(rec storedCursorAccount) {
	for i := range r.state.CursorAccounts {
		if r.state.CursorAccounts[i].ID == rec.ID {
			rec.Priority = r.state.CursorAccounts[i].Priority
			r.state.CursorAccounts[i] = rec
			return
		}
	}
	rec.Priority = len(r.state.CursorAccounts)
	r.state.CursorAccounts = append(r.state.CursorAccounts, rec)
}

func (r *Runtime) findTraeAccount(id string) (storedTraeAccount, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, a := range r.state.TraeAccounts {
		if a.ID == id {
			return a, true
		}
	}
	return storedTraeAccount{}, false
}

func (r *Runtime) findQoderAccount(id string) (storedQoderAccount, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, a := range r.state.QoderAccounts {
		if a.ID == id {
			return a, true
		}
	}
	return storedQoderAccount{}, false
}

func (r *Runtime) findKiroAccount(id string) (storedKiroAccount, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, a := range r.state.KiroAccounts {
		if a.ID == id {
			return a, true
		}
	}
	return storedKiroAccount{}, false
}

func (r *Runtime) findCursorAccount(id string) (storedCursorAccount, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, a := range r.state.CursorAccounts {
		if a.ID == id {
			return a, true
		}
	}
	return storedCursorAccount{}, false
}
