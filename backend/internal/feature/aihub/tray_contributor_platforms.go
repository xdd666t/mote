package aihub

import (
	"fmt"

	"mote/backend/internal/core/contract"
)

func appendNewPlatformTrayContributions(
	snap *HubSnapshot,
	filters map[string]trayTabFilterState,
	_ int64,
	fragments []string,
	items []contract.TrayMenuItemSpec,
) ([]string, []contract.TrayMenuItemSpec) {
	if frag, item, ok := buildTraeTraySubmenu(snap, filters[PlatformTrae]); ok {
		if frag != "" {
			fragments = append(fragments, frag)
		}
		items = append(items, item)
	}
	if frag, item, ok := buildQoderTraySubmenu(snap, filters[PlatformQoder]); ok {
		if frag != "" {
			fragments = append(fragments, frag)
		}
		items = append(items, item)
	}
	if frag, item, ok := buildKiroTraySubmenu(snap, filters[PlatformKiro]); ok {
		if frag != "" {
			fragments = append(fragments, frag)
		}
		items = append(items, item)
	}
	if frag, item, ok := buildCursorTraySubmenu(snap, filters[PlatformCursor]); ok {
		if frag != "" {
			fragments = append(fragments, frag)
		}
		items = append(items, item)
	}
	return fragments, items
}

func buildTraeTraySubmenu(snap *HubSnapshot, filter trayTabFilterState) (string, contract.TrayMenuItemSpec, bool) {
	if len(snap.TraeAccounts) == 0 {
		return "", contract.TrayMenuItemSpec{}, false
	}
	activeID := snap.ActiveAccountIDs[PlatformTrae]
	var cur *TraeAccountRecord
	for i := range snap.TraeAccounts {
		if snap.TraeAccounts[i].ID == activeID {
			cur = &snap.TraeAccounts[i]
			break
		}
	}
	frag := ""
	if cur != nil && cur.Quota != nil {
		if cur.Quota.CreditsUnlimited {
			frag = "Trae 无限"
		} else if cur.Quota.HasUsage {
			frag = fmt.Sprintf("Trae %d%%", cur.Quota.RemainingPercent)
		}
	}
	filterScoped := filter.hasActiveFilter()
	visible := filterAndSortTraeAccounts(snap.TraeAccounts, filter, activeID)

	header := formatPlatformHeaderCount("Trae", len(visible), len(snap.TraeAccounts), filterScoped)
	if cur != nil {
		lbl := shortTrayLabel(firstNonEmpty(cur.Nickname, firstNonEmpty(cur.Email, cur.UserID)), snap.Settings.PrivacyMode)
		if cur.Quota != nil && cur.Quota.CreditsUnlimited {
			header = fmt.Sprintf("Trae · %s (无限)", lbl)
		} else if cur.Quota != nil && cur.Quota.HasUsage {
			header = fmt.Sprintf("Trae · %s (余%d%%)", lbl, cur.Quota.RemainingPercent)
		} else {
			header = fmt.Sprintf("Trae · %s", lbl)
		}
	}

	var sub []contract.TrayMenuItemSpec
	if rec := pickRecommendedTrae(visible, activeID); rec != nil {
		recLabel := shortTrayLabel(firstNonEmpty(rec.Account.Nickname, firstNonEmpty(rec.Account.Email, rec.Account.UserID)), snap.Settings.PrivacyMode)
		sub = append(sub, contract.TrayMenuItemSpec{
			ID:       "tray_trae_rec_" + rec.Account.ID,
			Label:    formatRecommendedLabel(recLabel, rec.Reason, filterScoped),
			ActionID: trayActionSwitchPrefix + PlatformTrae + ":" + rec.Account.ID,
		})
	}
	sub = append(sub, contract.TrayMenuItemSpec{
		ID:       "tray_trae_refresh",
		Label:    "刷新 Trae 额度",
		ActionID: trayActionRefreshPrefix + PlatformTrae,
	})
	if len(visible) > 0 {
		sub = append(sub, contract.TrayMenuItemSpec{Separator: true})
		for i := 0; i < minInt(len(visible), trayMaxAccounts); i++ {
			a := visible[i]
			lbl := shortTrayLabel(firstNonEmpty(a.Nickname, firstNonEmpty(a.Email, a.UserID)), snap.Settings.PrivacyMode)
			if a.Quota != nil && a.Quota.CreditsUnlimited {
				lbl = fmt.Sprintf("%s  [无限积分]", lbl)
			} else if a.Quota != nil && a.Quota.HasUsage {
				lbl = fmt.Sprintf("%s  [余%d%%]", lbl, a.Quota.RemainingPercent)
			}
			sub = append(sub, contract.TrayMenuItemSpec{
				ID: "tray_trae_" + a.ID, Label: lbl, Checked: a.ID == activeID,
				ActionID: trayActionSwitchPrefix + PlatformTrae + ":" + a.ID,
			})
		}
	}
	return frag, contract.TrayMenuItemSpec{ID: "tray_group_trae", Label: header, Submenu: sub}, true
}

func buildQoderTraySubmenu(snap *HubSnapshot, filter trayTabFilterState) (string, contract.TrayMenuItemSpec, bool) {
	if len(snap.QoderAccounts) == 0 {
		return "", contract.TrayMenuItemSpec{}, false
	}
	activeID := snap.ActiveAccountIDs[PlatformQoder]
	var cur *QoderAccountRecord
	for i := range snap.QoderAccounts {
		if snap.QoderAccounts[i].ID == activeID {
			cur = &snap.QoderAccounts[i]
			break
		}
	}
	frag := ""
	if cur != nil && cur.Quota != nil && cur.Quota.HasUsage {
		frag = fmt.Sprintf("Qoder %d%%", cur.Quota.RemainingPercent)
	}
	filterScoped := filter.hasActiveFilter()
	visible := filterAndSortQoderAccounts(snap.QoderAccounts, filter, activeID)

	header := formatPlatformHeaderCount("Qoder", len(visible), len(snap.QoderAccounts), filterScoped)
	if cur != nil {
		lbl := shortTrayLabel(firstNonEmpty(cur.DisplayName, firstNonEmpty(cur.Email, cur.UserID)), snap.Settings.PrivacyMode)
		if cur.Quota != nil && cur.Quota.HasUsage {
			header = fmt.Sprintf("Qoder · %s (余%d%%)", lbl, cur.Quota.RemainingPercent)
		} else {
			header = fmt.Sprintf("Qoder · %s", lbl)
		}
	}

	var sub []contract.TrayMenuItemSpec
	if rec := pickRecommendedQoder(visible, activeID); rec != nil {
		recLabel := shortTrayLabel(firstNonEmpty(rec.Account.DisplayName, firstNonEmpty(rec.Account.Email, rec.Account.UserID)), snap.Settings.PrivacyMode)
		sub = append(sub, contract.TrayMenuItemSpec{
			ID:       "tray_qoder_rec_" + rec.Account.ID,
			Label:    formatRecommendedLabel(recLabel, rec.Reason, filterScoped),
			ActionID: trayActionSwitchPrefix + PlatformQoder + ":" + rec.Account.ID,
		})
	}
	sub = append(sub, contract.TrayMenuItemSpec{
		ID:       "tray_qoder_refresh",
		Label:    "刷新 Qoder 额度",
		ActionID: trayActionRefreshPrefix + PlatformQoder,
	})
	if len(visible) > 0 {
		sub = append(sub, contract.TrayMenuItemSpec{Separator: true})
		for i := 0; i < minInt(len(visible), trayMaxAccounts); i++ {
			a := visible[i]
			lbl := shortTrayLabel(firstNonEmpty(a.DisplayName, firstNonEmpty(a.Email, a.UserID)), snap.Settings.PrivacyMode)
			if a.Quota != nil && a.Quota.HasUsage {
				lbl = fmt.Sprintf("%s  [余%d%%]", lbl, a.Quota.RemainingPercent)
			}
			sub = append(sub, contract.TrayMenuItemSpec{
				ID: "tray_qoder_" + a.ID, Label: lbl, Checked: a.ID == activeID,
				ActionID: trayActionSwitchPrefix + PlatformQoder + ":" + a.ID,
			})
		}
	}
	return frag, contract.TrayMenuItemSpec{ID: "tray_group_qoder", Label: header, Submenu: sub}, true
}

func buildKiroTraySubmenu(snap *HubSnapshot, filter trayTabFilterState) (string, contract.TrayMenuItemSpec, bool) {
	if len(snap.KiroAccounts) == 0 {
		return "", contract.TrayMenuItemSpec{}, false
	}
	activeID := snap.ActiveAccountIDs[PlatformKiro]
	var cur *KiroAccountRecord
	for i := range snap.KiroAccounts {
		if snap.KiroAccounts[i].ID == activeID {
			cur = &snap.KiroAccounts[i]
			break
		}
	}
	frag := ""
	if cur != nil && cur.Quota != nil && cur.Quota.HasCredits {
		frag = fmt.Sprintf("Kiro %d%%", cur.Quota.RemainingPercent)
	}
	filterScoped := filter.hasActiveFilter()
	visible := filterAndSortKiroAccounts(snap.KiroAccounts, filter, activeID)

	header := formatPlatformHeaderCount("Kiro", len(visible), len(snap.KiroAccounts), filterScoped)
	if cur != nil {
		lbl := shortTrayLabel(firstNonEmpty(cur.Email, cur.UserID), snap.Settings.PrivacyMode)
		if cur.Quota != nil && cur.Quota.HasCredits {
			header = fmt.Sprintf("Kiro · %s (余%d%%)", lbl, cur.Quota.RemainingPercent)
		} else {
			header = fmt.Sprintf("Kiro · %s", lbl)
		}
	}

	var sub []contract.TrayMenuItemSpec
	if rec := pickRecommendedKiro(visible, activeID); rec != nil {
		recLabel := shortTrayLabel(firstNonEmpty(rec.Account.Email, rec.Account.UserID), snap.Settings.PrivacyMode)
		sub = append(sub, contract.TrayMenuItemSpec{
			ID:       "tray_kiro_rec_" + rec.Account.ID,
			Label:    formatRecommendedLabel(recLabel, rec.Reason, filterScoped),
			ActionID: trayActionSwitchPrefix + PlatformKiro + ":" + rec.Account.ID,
		})
	}
	sub = append(sub, contract.TrayMenuItemSpec{
		ID:       "tray_kiro_refresh",
		Label:    "刷新 Kiro 额度",
		ActionID: trayActionRefreshPrefix + PlatformKiro,
	})
	if len(visible) > 0 {
		sub = append(sub, contract.TrayMenuItemSpec{Separator: true})
		for i := 0; i < minInt(len(visible), trayMaxAccounts); i++ {
			a := visible[i]
			lbl := shortTrayLabel(firstNonEmpty(a.Email, a.UserID), snap.Settings.PrivacyMode)
			if a.Quota != nil && a.Quota.HasCredits {
				lbl = fmt.Sprintf("%s  [余%d%%]", lbl, a.Quota.RemainingPercent)
			}
			sub = append(sub, contract.TrayMenuItemSpec{
				ID: "tray_kiro_" + a.ID, Label: lbl, Checked: a.ID == activeID,
				ActionID: trayActionSwitchPrefix + PlatformKiro + ":" + a.ID,
			})
		}
	}
	return frag, contract.TrayMenuItemSpec{ID: "tray_group_kiro", Label: header, Submenu: sub}, true
}

func buildCursorTraySubmenu(snap *HubSnapshot, filter trayTabFilterState) (string, contract.TrayMenuItemSpec, bool) {
	if len(snap.CursorAccounts) == 0 {
		return "", contract.TrayMenuItemSpec{}, false
	}
	activeID := snap.ActiveAccountIDs[PlatformCursor]
	var cur *CursorAccountRecord
	for i := range snap.CursorAccounts {
		if snap.CursorAccounts[i].ID == activeID {
			cur = &snap.CursorAccounts[i]
			break
		}
	}
	frag := ""
	if cur != nil && cur.Quota != nil {
		if cur.Quota.IsUnlimited {
			frag = "Cursor 无限"
		} else if cur.Quota.HasUsage {
			frag = fmt.Sprintf("Cursor %d%%", cur.Quota.RemainingPercent)
		}
	}
	filterScoped := filter.hasActiveFilter()
	visible := filterAndSortCursorAccounts(snap.CursorAccounts, filter, activeID)

	header := formatPlatformHeaderCount("Cursor", len(visible), len(snap.CursorAccounts), filterScoped)
	if cur != nil {
		lbl := shortTrayLabel(firstNonEmpty(cur.Email, firstNonEmpty(cur.Name, cur.AuthID)), snap.Settings.PrivacyMode)
		if cur.Quota != nil && cur.Quota.IsUnlimited {
			header = fmt.Sprintf("Cursor · %s (无限制)", lbl)
		} else if cur.Quota != nil && cur.Quota.HasUsage {
			header = fmt.Sprintf("Cursor · %s (余%d%%)", lbl, cur.Quota.RemainingPercent)
		} else {
			header = fmt.Sprintf("Cursor · %s", lbl)
		}
	}

	var sub []contract.TrayMenuItemSpec
	if rec := pickRecommendedCursor(visible, activeID); rec != nil {
		recLabel := shortTrayLabel(firstNonEmpty(rec.Account.Email, firstNonEmpty(rec.Account.Name, rec.Account.AuthID)), snap.Settings.PrivacyMode)
		sub = append(sub, contract.TrayMenuItemSpec{
			ID:       "tray_cursor_rec_" + rec.Account.ID,
			Label:    formatRecommendedLabel(recLabel, rec.Reason, filterScoped),
			ActionID: trayActionSwitchPrefix + PlatformCursor + ":" + rec.Account.ID,
		})
	}
	sub = append(sub, contract.TrayMenuItemSpec{
		ID:       "tray_cursor_refresh",
		Label:    "刷新 Cursor 额度",
		ActionID: trayActionRefreshPrefix + PlatformCursor,
	})
	if len(visible) > 0 {
		sub = append(sub, contract.TrayMenuItemSpec{Separator: true})
		for i := 0; i < minInt(len(visible), trayMaxAccounts); i++ {
			a := visible[i]
			lbl := shortTrayLabel(firstNonEmpty(a.Email, firstNonEmpty(a.Name, a.AuthID)), snap.Settings.PrivacyMode)
			if a.Quota != nil && a.Quota.IsUnlimited {
				lbl = fmt.Sprintf("%s  [无限制]", lbl)
			} else if a.Quota != nil && a.Quota.HasUsage {
				lbl = fmt.Sprintf("%s  [余%d%%]", lbl, a.Quota.RemainingPercent)
			}
			sub = append(sub, contract.TrayMenuItemSpec{
				ID: "tray_cursor_" + a.ID, Label: lbl, Checked: a.ID == activeID,
				ActionID: trayActionSwitchPrefix + PlatformCursor + ":" + a.ID,
			})
		}
	}
	return frag, contract.TrayMenuItemSpec{ID: "tray_group_cursor", Label: header, Submenu: sub}, true
}
