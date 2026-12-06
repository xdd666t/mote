package store

import "mote/backend/internal/feature/aihub/model"

func (r *Repository) FindCodexAccount(id string) (model.StoredCodexAccount, bool) {
	var found model.StoredCodexAccount
	var ok bool
	r.Read(func(st *model.PersistedHubStateV4) {
		for _, a := range st.CodexAccounts {
			if a.ID == id {
				found = a
				ok = true
				return
			}
		}
	})
	return found, ok
}

func (r *Repository) FindAntigravityAccount(id string) (model.StoredAntigravityAccount, bool) {
	var found model.StoredAntigravityAccount
	var ok bool
	r.Read(func(st *model.PersistedHubStateV4) {
		for _, a := range st.AntigravityAccounts {
			if a.ID == id {
				found = a
				ok = true
				return
			}
		}
	})
	return found, ok
}

func (r *Repository) FindWorkBuddyAccount(id string) (model.StoredWorkBuddyAccount, bool) {
	var found model.StoredWorkBuddyAccount
	var ok bool
	r.Read(func(st *model.PersistedHubStateV4) {
		for _, a := range st.WorkBuddyAccounts {
			if a.ID == id {
				found = a
				ok = true
				return
			}
		}
	})
	return found, ok
}

func (r *Repository) FindTraeAccount(id string) (model.StoredTraeAccount, bool) {
	var found model.StoredTraeAccount
	var ok bool
	r.Read(func(st *model.PersistedHubStateV4) {
		for _, a := range st.TraeAccounts {
			if a.ID == id {
				found = a
				ok = true
				return
			}
		}
	})
	return found, ok
}

func (r *Repository) FindQoderAccount(id string) (model.StoredQoderAccount, bool) {
	var found model.StoredQoderAccount
	var ok bool
	r.Read(func(st *model.PersistedHubStateV4) {
		for _, a := range st.QoderAccounts {
			if a.ID == id {
				found = a
				ok = true
				return
			}
		}
	})
	return found, ok
}

func (r *Repository) FindKiroAccount(id string) (model.StoredKiroAccount, bool) {
	var found model.StoredKiroAccount
	var ok bool
	r.Read(func(st *model.PersistedHubStateV4) {
		for _, a := range st.KiroAccounts {
			if a.ID == id {
				found = a
				ok = true
				return
			}
		}
	})
	return found, ok
}

func (r *Repository) FindCursorAccount(id string) (model.StoredCursorAccount, bool) {
	var found model.StoredCursorAccount
	var ok bool
	r.Read(func(st *model.PersistedHubStateV4) {
		for _, a := range st.CursorAccounts {
			if a.ID == id {
				found = a
				ok = true
				return
			}
		}
	})
	return found, ok
}
