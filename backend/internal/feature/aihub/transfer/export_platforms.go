package transfer


import (
	"mote/backend/internal/feature/aihub/model"
)
func (s *Service) collectNewPlatformCockpitItems(platFilter string, idSet map[string]struct{}) (traeItems, qoderItems, kiroItems, cursorItems []any) {
	match := func(id string) bool {
		if len(idSet) == 0 {
			return true
		}
		_, ok := idSet[id]
		return ok
	}
	s.repo.RLock()
	traeSrc := append([]model.StoredTraeAccount(nil), s.repo.StateLocked().TraeAccounts...)
	qoderSrc := append([]model.StoredQoderAccount(nil), s.repo.StateLocked().QoderAccounts...)
	kiroSrc := append([]model.StoredKiroAccount(nil), s.repo.StateLocked().KiroAccounts...)
	cursorSrc := append([]model.StoredCursorAccount(nil), s.repo.StateLocked().CursorAccounts...)
	s.repo.RUnlock()

	if platFilter == "all" || platFilter == model.PlatformTrae {
		for _, a := range traeSrc {
			if match(a.ID) {
				traeItems = append(traeItems, s.toTraeCockpitExportItem(a))
			}
		}
	}
	if platFilter == "all" || platFilter == model.PlatformQoder {
		for _, a := range qoderSrc {
			if match(a.ID) {
				qoderItems = append(qoderItems, s.toQoderCockpitExportItem(a))
			}
		}
	}
	if platFilter == "all" || platFilter == model.PlatformKiro {
		for _, a := range kiroSrc {
			if match(a.ID) {
				kiroItems = append(kiroItems, s.toKiroCockpitExportItem(a))
			}
		}
	}
	if platFilter == "all" || platFilter == model.PlatformCursor {
		for _, a := range cursorSrc {
			if match(a.ID) {
				cursorItems = append(cursorItems, s.toCursorCockpitExportItem(a))
			}
		}
	}
	return traeItems, qoderItems, kiroItems, cursorItems
}

func filterSanitizedNewPlatforms(snap model.HubSnapshot, plat string, idSet map[string]struct{}, stripPersonal bool) (
	[]model.TraeAccountRecord, []model.QoderAccountRecord, []model.KiroAccountRecord, []model.CursorAccountRecord,
) {
	match := func(id string) bool {
		if len(idSet) == 0 {
			return true
		}
		_, ok := idSet[id]
		return ok
	}
	var trae []model.TraeAccountRecord
	if plat == "all" || plat == model.PlatformTrae {
		for _, a := range snap.TraeAccounts {
			if match(a.ID) {
				if stripPersonal {
					a.GroupID, a.Tags, a.Notes, a.Priority, a.LastSwitchedAt = "", nil, "", 0, 0
				}
				trae = append(trae, a)
			}
		}
	}
	var qoder []model.QoderAccountRecord
	if plat == "all" || plat == model.PlatformQoder {
		for _, a := range snap.QoderAccounts {
			if match(a.ID) {
				if stripPersonal {
					a.GroupID, a.Tags, a.Notes, a.Priority, a.LastSwitchedAt = "", nil, "", 0, 0
				}
				qoder = append(qoder, a)
			}
		}
	}
	var kiro []model.KiroAccountRecord
	if plat == "all" || plat == model.PlatformKiro {
		for _, a := range snap.KiroAccounts {
			if match(a.ID) {
				if stripPersonal {
					a.GroupID, a.Tags, a.Notes, a.Priority, a.LastSwitchedAt = "", nil, "", 0, 0
				}
				kiro = append(kiro, a)
			}
		}
	}
	var cursor []model.CursorAccountRecord
	if plat == "all" || plat == model.PlatformCursor {
		for _, a := range snap.CursorAccounts {
			if match(a.ID) {
				if stripPersonal {
					a.GroupID, a.Tags, a.Notes, a.Priority, a.LastSwitchedAt = "", nil, "", 0, 0
				}
				cursor = append(cursor, a)
			}
		}
	}
	return trae, qoder, kiro, cursor
}
