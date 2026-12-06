package store

import (
	"strings"

	"mote/backend/internal/feature/aihub/model"
)

func UpsertCodexLocked(st *model.PersistedHubStateV4, rec model.StoredCodexAccount) {
	for i := range st.CodexAccounts {
		if st.CodexAccounts[i].ID == rec.ID {
			rec.Priority = st.CodexAccounts[i].Priority
			st.CodexAccounts[i] = rec
			return
		}
	}
	rec.Priority = len(st.CodexAccounts)
	st.CodexAccounts = append(st.CodexAccounts, rec)
}

func UpsertAntigravityLocked(st *model.PersistedHubStateV4, rec model.StoredAntigravityAccount) {
	for i := range st.AntigravityAccounts {
		if st.AntigravityAccounts[i].ID == rec.ID {
			rec.Priority = st.AntigravityAccounts[i].Priority
			st.AntigravityAccounts[i] = rec
			return
		}
	}
	rec.Priority = len(st.AntigravityAccounts)
	st.AntigravityAccounts = append(st.AntigravityAccounts, rec)
}

func UpsertWorkBuddyLocked(st *model.PersistedHubStateV4, rec model.StoredWorkBuddyAccount) {
	for i := range st.WorkBuddyAccounts {
		if st.WorkBuddyAccounts[i].ID == rec.ID {
			rec.Priority = st.WorkBuddyAccounts[i].Priority
			st.WorkBuddyAccounts[i] = rec
			return
		}
	}
	rec.Priority = len(st.WorkBuddyAccounts)
	st.WorkBuddyAccounts = append(st.WorkBuddyAccounts, rec)
}

func UpsertTraeLocked(st *model.PersistedHubStateV4, rec model.StoredTraeAccount) {
	for i := range st.TraeAccounts {
		if st.TraeAccounts[i].ID == rec.ID {
			rec.Priority = st.TraeAccounts[i].Priority
			st.TraeAccounts[i] = rec
			return
		}
	}
	rec.Priority = len(st.TraeAccounts)
	st.TraeAccounts = append(st.TraeAccounts, rec)
}

func UpsertQoderLocked(st *model.PersistedHubStateV4, rec model.StoredQoderAccount) {
	for i := range st.QoderAccounts {
		if st.QoderAccounts[i].ID == rec.ID {
			rec.Priority = st.QoderAccounts[i].Priority
			st.QoderAccounts[i] = rec
			return
		}
	}
	rec.Priority = len(st.QoderAccounts)
	st.QoderAccounts = append(st.QoderAccounts, rec)
}

func UpsertKiroLocked(st *model.PersistedHubStateV4, rec model.StoredKiroAccount) {
	for i := range st.KiroAccounts {
		if st.KiroAccounts[i].ID == rec.ID {
			rec.Priority = st.KiroAccounts[i].Priority
			st.KiroAccounts[i] = rec
			return
		}
	}
	rec.Priority = len(st.KiroAccounts)
	st.KiroAccounts = append(st.KiroAccounts, rec)
}

func UpsertCursorLocked(st *model.PersistedHubStateV4, rec model.StoredCursorAccount) {
	for i := range st.CursorAccounts {
		if st.CursorAccounts[i].ID == rec.ID {
			rec.Priority = st.CursorAccounts[i].Priority
			st.CursorAccounts[i] = rec
			return
		}
	}
	rec.Priority = len(st.CursorAccounts)
	st.CursorAccounts = append(st.CursorAccounts, rec)
}

func UpdateNewPlatformMetaLocked(st *model.PersistedHubStateV4, plat, id, cleanNotes string, cleanTags []string, groupID *string) bool {
	switch plat {
	case model.PlatformTrae:
		for i := range st.TraeAccounts {
			if st.TraeAccounts[i].ID == id {
				st.TraeAccounts[i].Notes = cleanNotes
				st.TraeAccounts[i].Tags = cleanTags
				if groupID != nil {
					st.TraeAccounts[i].GroupID = strings.TrimSpace(*groupID)
				}
				return true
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
				return true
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
				return true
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
				return true
			}
		}
	}
	return false
}
