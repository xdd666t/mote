package aihub

func (r *Runtime) collectNewPlatformCockpitItems(platFilter string, idSet map[string]struct{}) (traeItems, qoderItems, kiroItems, cursorItems []any) {
	match := func(id string) bool {
		if len(idSet) == 0 {
			return true
		}
		_, ok := idSet[id]
		return ok
	}
	r.mu.RLock()
	traeSrc := append([]storedTraeAccount(nil), r.state.TraeAccounts...)
	qoderSrc := append([]storedQoderAccount(nil), r.state.QoderAccounts...)
	kiroSrc := append([]storedKiroAccount(nil), r.state.KiroAccounts...)
	cursorSrc := append([]storedCursorAccount(nil), r.state.CursorAccounts...)
	r.mu.RUnlock()

	if platFilter == "all" || platFilter == PlatformTrae {
		for _, a := range traeSrc {
			if match(a.ID) {
				traeItems = append(traeItems, r.toTraeCockpitExportItem(a))
			}
		}
	}
	if platFilter == "all" || platFilter == PlatformQoder {
		for _, a := range qoderSrc {
			if match(a.ID) {
				qoderItems = append(qoderItems, r.toQoderCockpitExportItem(a))
			}
		}
	}
	if platFilter == "all" || platFilter == PlatformKiro {
		for _, a := range kiroSrc {
			if match(a.ID) {
				kiroItems = append(kiroItems, r.toKiroCockpitExportItem(a))
			}
		}
	}
	if platFilter == "all" || platFilter == PlatformCursor {
		for _, a := range cursorSrc {
			if match(a.ID) {
				cursorItems = append(cursorItems, r.toCursorCockpitExportItem(a))
			}
		}
	}
	return traeItems, qoderItems, kiroItems, cursorItems
}

func filterSanitizedNewPlatforms(snap HubSnapshot, plat string, idSet map[string]struct{}, stripPersonal bool) (
	[]TraeAccountRecord, []QoderAccountRecord, []KiroAccountRecord, []CursorAccountRecord,
) {
	match := func(id string) bool {
		if len(idSet) == 0 {
			return true
		}
		_, ok := idSet[id]
		return ok
	}
	var trae []TraeAccountRecord
	if plat == "all" || plat == PlatformTrae {
		for _, a := range snap.TraeAccounts {
			if match(a.ID) {
				if stripPersonal {
					a.GroupID, a.Tags, a.Notes, a.Priority, a.LastSwitchedAt = "", nil, "", 0, 0
				}
				trae = append(trae, a)
			}
		}
	}
	var qoder []QoderAccountRecord
	if plat == "all" || plat == PlatformQoder {
		for _, a := range snap.QoderAccounts {
			if match(a.ID) {
				if stripPersonal {
					a.GroupID, a.Tags, a.Notes, a.Priority, a.LastSwitchedAt = "", nil, "", 0, 0
				}
				qoder = append(qoder, a)
			}
		}
	}
	var kiro []KiroAccountRecord
	if plat == "all" || plat == PlatformKiro {
		for _, a := range snap.KiroAccounts {
			if match(a.ID) {
				if stripPersonal {
					a.GroupID, a.Tags, a.Notes, a.Priority, a.LastSwitchedAt = "", nil, "", 0, 0
				}
				kiro = append(kiro, a)
			}
		}
	}
	var cursor []CursorAccountRecord
	if plat == "all" || plat == PlatformCursor {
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
