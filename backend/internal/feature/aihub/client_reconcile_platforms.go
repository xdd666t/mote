package aihub

import (
	"path/filepath"
	"strings"
	"time"
	"mote/backend/internal/feature/aihub/usage"
)

func (r *Runtime) reconcileTraeClient(settings AIHubSettings, fallbackID string, list []storedTraeAccount) (PlatformClientStatus, string) {
	detectedAny, credPath, _ := r.detectAnyTraeLocalCredential()
	exePath := r.resolveClientExecutable(PlatformTrae, settings.CustomClientPaths)
	var runningAny bool
	var diskID, diskLabel string
	targets := make([]ClientTargetStatus, 0, len(allTraeVariants))

	for _, v := range allTraeVariants {
		spec := traeSpecForVariant(v)
		stPath := r.traeStoragePathForVariant(v)
		running := !r.isolatedHost && r.launcher().IsAnyImageRunning(spec.WindowsExes)
		if running {
			runningAny = true
		}
		var tID, tLabel string
		var tDet bool
		if in, err := readTraeLocalAuth(stPath, v); err == nil {
			tDet = true
			tID, tLabel = matchTraeAgainstList(in, list)
			if diskID == "" && tID != "" {
				diskID, diskLabel = tID, tLabel
			}
		}
		targets = append(targets, ClientTargetStatus{
			ID:              v,
			Label:           spec.DisplayName,
			Detected:        tDet,
			Running:         running,
			Path:            stPath,
			ActiveAccountID: tID,
			ActiveLabel:     tLabel,
			Synced:          !tDet || tID != "",
		})
	}

	activeID := nonEmptyOr(diskID, fallbackID)
	activeLabel := diskLabel
	if activeLabel == "" {
		activeLabel = findTraeStoredLabel(list, activeID)
	}
	exeExists := fileExistsRegular(exePath)
	installKind := "none"
	if exeExists {
		installKind = "exe"
	}
	return PlatformClientStatus{
		Platform:        PlatformTrae,
		DisplayName:     "Trae",
		Detected:        detectedAny,
		Running:         runningAny,
		CredentialPath:  credPath,
		ClientExePath:   exePath,
		ClientExeExists: exeExists,
		InstallKind:     installKind,
		ActiveAccountID: activeID,
		ActiveLabel:     activeLabel,
		DiskMatched:     diskID != "",
		Detail:          clientStatusDetail(detectedAny, exePath, ""),
		Targets:         targets,
	}, diskID
}

func matchTraeAgainstList(in traeUpsertInput, list []storedTraeAccount) (string, string) {
	v := normalizeTraeVariant(in.Variant)
	for _, a := range list {
		if normalizeTraeVariant(a.Variant) != v {
			continue
		}
		if in.UserID != "" && a.UserID != "" && a.UserID == in.UserID {
			return a.ID, nonEmptyOr(a.Nickname, nonEmptyOr(a.Email, a.UserID))
		}
		if in.Email != "" && in.Email != "unknown" && strings.EqualFold(a.Email, in.Email) {
			return a.ID, nonEmptyOr(a.Nickname, nonEmptyOr(a.Email, a.UserID))
		}
	}
	return "", nonEmptyOr(in.Nickname, nonEmptyOr(in.Email, in.UserID))
}

func findTraeStoredLabel(list []storedTraeAccount, id string) string {
	for _, a := range list {
		if a.ID == id {
			return nonEmptyOr(a.Nickname, nonEmptyOr(a.Email, a.UserID))
		}
	}
	return ""
}

func (r *Runtime) reconcileQoderClient(settings AIHubSettings, fallbackID string, list []storedQoderAccount) (PlatformClientStatus, string) {
	detectedAny, credPath, _ := r.detectAnyQoderLocalCredential()
	exePath := r.resolveClientExecutable(PlatformQoder, settings.CustomClientPaths)
	var runningAny bool
	var diskID, diskLabel string
	targets := make([]ClientTargetStatus, 0, len(allQoderChannels))

	for _, ch := range allQoderChannels {
		spec := qoderSpecForChannel(ch)
		running := !r.isolatedHost && r.launcher().IsAnyImageRunning(spec.WindowsExes)
		if running {
			runningAny = true
		}
		det, p := r.detectQoderLocalCredential(ch)
		var tID, tLabel string
		if det {
			if in, err := r.readQoderLocalForChannel(ch); err == nil {
				tID, tLabel = matchQoderAgainstList(in, list)
				if r.usageEngine != nil && tID != "" {
					chCnt := 0
					for _, qa := range list {
						if normalizeQoderChannel(qa.Channel) == ch {
							chCnt++
						}
					}
					for _, qa := range list {
						if qa.ID == tID {
							r.usageEngine.RecordPlatformTimeline(ch, usage.QoderAccountUsageKey(qa), time.Now().UnixMilli(), chCnt)
							break
						}
					}
				}
				if diskID == "" && tID != "" {
					diskID, diskLabel = tID, tLabel
				}
			}
		}
		targets = append(targets, ClientTargetStatus{
			ID:              ch,
			Label:           spec.DisplayName,
			Detected:        det,
			Running:         running,
			Path:            p,
			ActiveAccountID: tID,
			ActiveLabel:     tLabel,
			Synced:          !det || tID != "",
		})
	}
	activeID := nonEmptyOr(diskID, fallbackID)
	activeLabel := diskLabel
	if activeLabel == "" {
		for _, a := range list {
			if a.ID == activeID {
				activeLabel = nonEmptyOr(a.DisplayName, nonEmptyOr(a.Email, a.UserID))
				break
			}
		}
	}
	exeExists := fileExistsRegular(exePath)
	installKind := "none"
	if exeExists {
		installKind = "exe"
	}
	return PlatformClientStatus{
		Platform:        PlatformQoder,
		DisplayName:     "Qoder",
		Detected:        detectedAny,
		Running:         runningAny,
		CredentialPath:  credPath,
		ClientExePath:   exePath,
		ClientExeExists: exeExists,
		InstallKind:     installKind,
		ActiveAccountID: activeID,
		ActiveLabel:     activeLabel,
		DiskMatched:     diskID != "",
		Detail:          clientStatusDetail(detectedAny, exePath, ""),
		Targets:         targets,
	}, diskID
}

func matchQoderAgainstList(in qoderUpsertInput, list []storedQoderAccount) (string, string) {
	ch := normalizeQoderChannel(in.Channel)
	for _, a := range list {
		if normalizeQoderChannel(a.Channel) != ch {
			continue
		}
		if in.UserID != "" && a.UserID != "" && strings.EqualFold(a.UserID, in.UserID) {
			return a.ID, nonEmptyOr(a.DisplayName, nonEmptyOr(a.Email, a.UserID))
		}
		if in.Email != "" && !strings.EqualFold(in.Email, "unknown@qoder.local") && strings.EqualFold(a.Email, in.Email) {
			return a.ID, nonEmptyOr(a.DisplayName, nonEmptyOr(a.Email, a.UserID))
		}
	}
	return "", nonEmptyOr(in.DisplayName, nonEmptyOr(in.Email, in.UserID))
}

func (r *Runtime) reconcileKiroClient(settings AIHubSettings, fallbackID string, list []storedKiroAccount) (PlatformClientStatus, string) {
	detected, credPath := r.detectKiroLocalCredential()
	exePath := r.resolveClientExecutable(PlatformKiro, settings.CustomClientPaths)
	running := !r.isolatedHost && r.launcher().IsAnyImageRunning([]string{"Kiro.exe"})
	var diskID, diskLabel string
	if detected {
		if in, err := r.readKiroLocalAuth(); err == nil {
			for _, a := range list {
				if (in.UserID != "" && a.UserID != "" && strings.EqualFold(a.UserID, in.UserID)) ||
					(in.Email != "" && !strings.EqualFold(in.Email, "unknown@kiro.local") && strings.EqualFold(a.Email, in.Email)) ||
					(in.RefreshToken != "" && r.openSecret(a.RefreshTokenSealed) == in.RefreshToken) {
					diskID = a.ID
					diskLabel = nonEmptyOr(a.Email, a.UserID)
					break
				}
			}
		}
	}
	activeID := nonEmptyOr(diskID, fallbackID)
	activeLabel := diskLabel
	if activeLabel == "" {
		for _, a := range list {
			if a.ID == activeID {
				activeLabel = nonEmptyOr(a.Email, a.UserID)
				break
			}
		}
	}
	exeExists := fileExistsRegular(exePath)
	installKind := "none"
	if exeExists {
		installKind = "exe"
	}
	return PlatformClientStatus{
		Platform:        PlatformKiro,
		DisplayName:     "Kiro",
		Detected:        detected,
		Running:         running,
		CredentialPath:  credPath,
		ClientExePath:   exePath,
		ClientExeExists: exeExists,
		InstallKind:     installKind,
		ActiveAccountID: activeID,
		ActiveLabel:     activeLabel,
		DiskMatched:     diskID != "",
		Detail:          clientStatusDetail(detected, exePath, ""),
		Targets: []ClientTargetStatus{{
			ID: "default", Label: "Kiro IDE", Detected: detected, Running: running,
			Path: credPath, ActiveAccountID: activeID, ActiveLabel: activeLabel, Synced: detected,
		}},
	}, diskID
}

func (r *Runtime) reconcileCursorClient(settings AIHubSettings, fallbackID string, list []storedCursorAccount) (PlatformClientStatus, string) {
	detected, credPath := r.detectCursorLocalCredential()
	exePath := r.resolveClientExecutable(PlatformCursor, settings.CustomClientPaths)
	running := !r.isolatedHost && r.launcher().IsAnyImageRunning([]string{"Cursor.exe"})
	var diskID, diskLabel string
	if detected {
		if in, err := r.readCursorLocalAuth(); err == nil {
			for _, a := range list {
				if (in.AuthID != "" && a.AuthID != "" && strings.EqualFold(a.AuthID, in.AuthID)) ||
					(in.Email != "" && !strings.EqualFold(in.Email, "unknown@cursor.local") && strings.EqualFold(a.Email, in.Email)) {
					diskID = a.ID
					diskLabel = nonEmptyOr(a.Email, a.Name)
					break
				}
			}
		}
	}
	activeID := nonEmptyOr(diskID, fallbackID)
	activeLabel := diskLabel
	if activeLabel == "" {
		for _, a := range list {
			if a.ID == activeID {
				activeLabel = nonEmptyOr(a.Email, a.Name)
				break
			}
		}
	}
	exeExists := fileExistsRegular(exePath)
	installKind := "none"
	if exeExists {
		installKind = "exe"
	}
	return PlatformClientStatus{
		Platform:        PlatformCursor,
		DisplayName:     "Cursor",
		Detected:        detected,
		Running:         running,
		CredentialPath:  filepath.Clean(credPath),
		ClientExePath:   exePath,
		ClientExeExists: exeExists,
		InstallKind:     installKind,
		ActiveAccountID: activeID,
		ActiveLabel:     activeLabel,
		DiskMatched:     diskID != "",
		Detail:          clientStatusDetail(detected, exePath, ""),
		Targets: []ClientTargetStatus{{
			ID: "default", Label: "Cursor IDE", Detected: detected, Running: running,
			Path: credPath, ActiveAccountID: activeID, ActiveLabel: activeLabel, Synced: detected,
		}},
	}, diskID
}
