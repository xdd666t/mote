package aihub

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// reconcileClientsCached 在 2 秒缓存期内复用磁盘对账结果，避免前端高频拉取 Snapshot 造成反复磁盘与凭据库 I/O。
func (r *Runtime) reconcileClientsCached(
	force bool,
	allowStale bool,
	settings AIHubSettings,
	activeMap map[string]string,
	codexList []storedCodexAccount,
	agList []storedAntigravityAccount,
	wbList []storedWorkBuddyAccount,
	traeList []storedTraeAccount,
	qoderList []storedQoderAccount,
	kiroList []storedKiroAccount,
	cursorList []storedCursorAccount,
) ([]PlatformClientStatus, map[string]string) {
	if !force {
		r.reconcileMu.Lock()
		if !r.reconcileCache.at.IsZero() && (allowStale || time.Since(r.reconcileCache.at) < reconcileCacheTTL) && len(r.reconcileCache.clients) == 7 {
			clientsCopy := append([]PlatformClientStatus(nil), r.reconcileCache.clients...)
			activeCopy := make(map[string]string, len(r.reconcileCache.active)+len(activeMap))
			for k, v := range activeMap {
				if v != "" {
					activeCopy[k] = v
				}
			}
			for k, v := range r.reconcileCache.active {
				if v != "" {
					activeCopy[k] = v
				}
			}
			r.reconcileMu.Unlock()
			return clientsCopy, activeCopy
		}
		r.reconcileMu.Unlock()
	}

	resolvedActive := make(map[string]string, len(activeMap))
	for k, v := range activeMap {
		resolvedActive[k] = v
	}

	codexClient, codexDiskID := r.reconcileCodexClient(settings, activeMap[PlatformCodex], codexList)
	if codexDiskID != "" {
		resolvedActive[PlatformCodex] = codexDiskID
	}
	agClient, agDiskID := r.reconcileAntigravityClient(settings, activeMap[PlatformAntigravity], agList)
	if agDiskID != "" {
		resolvedActive[PlatformAntigravity] = agDiskID
	}
	wbClient, wbDiskID := r.reconcileWorkBuddyClient(settings, activeMap[PlatformWorkBuddy], wbList)
	if wbDiskID != "" {
		resolvedActive[PlatformWorkBuddy] = wbDiskID
	}
	traeClient, traeDiskID := r.reconcileTraeClient(settings, activeMap[PlatformTrae], traeList)
	if traeDiskID != "" {
		resolvedActive[PlatformTrae] = traeDiskID
	}
	qoderClient, qoderDiskID := r.reconcileQoderClient(settings, activeMap[PlatformQoder], qoderList)
	if qoderDiskID != "" {
		resolvedActive[PlatformQoder] = qoderDiskID
	}
	kiroClient, kiroDiskID := r.reconcileKiroClient(settings, activeMap[PlatformKiro], kiroList)
	if kiroDiskID != "" {
		resolvedActive[PlatformKiro] = kiroDiskID
	}
	cursorClient, cursorDiskID := r.reconcileCursorClient(settings, activeMap[PlatformCursor], cursorList)
	if cursorDiskID != "" {
		resolvedActive[PlatformCursor] = cursorDiskID
	}

	clients := []PlatformClientStatus{codexClient, agClient, wbClient, traeClient, qoderClient, kiroClient, cursorClient}
	r.reconcileMu.Lock()
	r.reconcileCache = cachedReconcile{
		at:      time.Now(),
		clients: append([]PlatformClientStatus(nil), clients...),
		active:  make(map[string]string, len(resolvedActive)),
	}
	for k, v := range resolvedActive {
		r.reconcileCache.active[k] = v
	}
	r.reconcileMu.Unlock()
	return clients, resolvedActive
}

func (r *Runtime) reconcileCodexClient(settings AIHubSettings, fallbackID string, list []storedCodexAccount) (PlatformClientStatus, string) {
	detected, credPath := r.detectCodexLocalCredential()
	inst := r.resolveCodexInstall(settings.CustomClientPaths)
	exePath := inst.ExePath
	running := !r.isolatedHost && r.launcher().IsAnyImageRunning([]string{"Codex.exe", "ChatGPT.exe"})

	var diskID, diskLabel string
	if raw, err := r.readCodexLocalAuthRaw(); err == nil {
		diskID, diskLabel = r.matchCodexRawAgainstList(raw, list)
	}
	if r.platformUsage != nil && diskID != "" {
		for _, a := range list {
			if a.ID == diskID {
				r.platformUsage.timelines.Record(PlatformCodex, codexAccountUsageKey(a), time.Now().UnixMilli(), len(list))
				break
			}
		}
	}
	activeID := nonEmptyOr(diskID, fallbackID)
	activeLabel := diskLabel
	if activeLabel == "" {
		activeLabel = findCodexStoredLabel(list, activeID)
	}

	targets := []ClientTargetStatus{
		{
			ID:              "default",
			Label:           "本机 Codex",
			Detected:        detected,
			Running:         running,
			Path:            credPath,
			ActiveAccountID: activeID,
			ActiveLabel:     activeLabel,
			Synced:          detected,
		},
	}
	var syncWarn string
	if settings.CodexSyncWSL && strings.TrimSpace(settings.CodexWSLConfigDir) != "" {
		wslAuth := filepath.Join(settings.CodexWSLConfigDir, "auth.json")
		wslID, wslLabel := "", ""
		wslDetected := false
		if raw, err := os.ReadFile(wslAuth); err == nil {
			wslDetected = true
			wslID, wslLabel = r.matchCodexRawAgainstList(raw, list)
		}
		synced := wslDetected && (activeID == "" || wslID == activeID)
		if !synced && activeID != "" {
			syncWarn = "WSL 配置目录尚未与当前本机账号同步"
		}
		targets = append(targets, ClientTargetStatus{
			ID:              "wsl",
			Label:           "WSL Codex",
			Detected:        wslDetected,
			Path:            wslAuth,
			ActiveAccountID: wslID,
			ActiveLabel:     wslLabel,
			Synced:          synced,
		})
	}

	return PlatformClientStatus{
		Platform:         PlatformCodex,
		DisplayName:      "Codex",
		Detected:         detected,
		Running:          running,
		CredentialPath:   credPath,
		ClientExePath:    exePath,
		ClientExeExists:  inst.StoreAppID != "" || fileExistsRegular(exePath),
		InstallKind:      inst.InstallKind,
		StoreAppID:       inst.StoreAppID,
		InstalledVersion: inst.Version,
		ActiveAccountID:  activeID,
		ActiveLabel:      activeLabel,
		DiskMatched:      diskID != "",
		SyncWarning:      syncWarn,
		Detail:           clientStatusDetail(detected, exePath, inst.StoreAppID),
		Targets:          targets,
	}, diskID
}

func (r *Runtime) matchCodexRawAgainstList(raw []byte, list []storedCodexAccount) (string, string) {
	var af codexAuthFile
	if json.Unmarshal(raw, &af) != nil {
		return "", ""
	}
	if apiKey, ok := af.OpenAIAPIKey.(string); ok && strings.TrimSpace(apiKey) != "" && (strings.EqualFold(af.AuthMode, "apikey") || af.Tokens == nil) {
		trimmed := strings.TrimSpace(apiKey)
		for _, a := range list {
			if a.AuthMode == "apikey" && r.openSecret(a.APIKeySealed) == trimmed {
				return a.ID, nonEmptyOr(a.DisplayName, a.Email)
			}
		}
		return "", "API Key (" + maskSecret(trimmed) + ")"
	}
	var idTok, accTok, accID string
	if af.Tokens != nil {
		idTok = strings.TrimSpace(af.Tokens.IDToken)
		accTok = strings.TrimSpace(af.Tokens.AccessToken)
		accID = strings.TrimSpace(af.Tokens.AccountID)
	}
	if accTok == "" {
		accTok = strings.TrimSpace(af.PersonalAccessToken)
	}
	if accTok == "" && idTok == "" {
		return "", ""
	}
	ident := extractCodexIdentity(idTok, accTok)
	if accID == "" {
		accID = ident.AccountID
	}
	for _, a := range list {
		if a.AuthMode == "apikey" {
			continue
		}
		if accID != "" && a.AccountID != "" && strings.EqualFold(a.AccountID, accID) && (ident.Email == "" || strings.EqualFold(a.Email, ident.Email)) {
			return a.ID, nonEmptyOr(a.DisplayName, a.Email)
		}
		if ident.Email != "" && strings.EqualFold(a.Email, ident.Email) {
			return a.ID, nonEmptyOr(a.DisplayName, a.Email)
		}
	}
	return "", nonEmptyOr(ident.Email, accID)
}

func (r *Runtime) reconcileAntigravityClient(settings AIHubSettings, fallbackID string, list []storedAntigravityAccount) (PlatformClientStatus, string) {
	detected, credPath := r.detectAntigravityLocalCredential()
	exePath := r.resolveClientExecutable(PlatformAntigravity, settings.CustomClientPaths)
	desktopRunning := !r.isolatedHost && r.launcher().IsAnyImageRunning([]string{"Antigravity.exe"})
	ideRunning := !r.isolatedHost && r.launcher().IsAnyImageRunning([]string{"Antigravity IDE.exe"})

	// 1. Desktop (WinCred / fallback)
	desktopRT := ""
	desktopPath := r.antigravityFallbackPath()
	desktopDetected := false
	if raw, found, err := r.readWinCred(agWinCredTarget); err == nil && found {
		desktopDetected = true
		desktopPath = "WinCred:" + agWinCredTarget
		desktopRT = parseAntigravitySystemRefreshToken(raw)
	}
	if desktopRT == "" {
		if raw, err := os.ReadFile(r.antigravityFallbackPath()); err == nil {
			desktopDetected = true
			desktopRT = parseAntigravitySystemRefreshToken(raw)
		}
	}
	desktopID, desktopLabel := r.matchAGRefreshAgainstList(desktopRT, list)

	// 2. IDE (state.vscdb)
	ideDBs := r.antigravityStateDBPaths()
	ideDetected := len(ideDBs) > 0
	idePath := ""
	ideRT := ""
	if ideDetected {
		idePath = ideDBs[0]
		if rt, err := readRefreshTokenFromAntigravityDB(ideDBs[0]); err == nil {
			ideRT = rt
		}
	}
	ideID, ideLabel := r.matchAGRefreshAgainstList(ideRT, list)

	// 3. CLI (agy)
	cliBin := r.detectAgyCLIBinary()
	cliPath := filepath.Join(r.homeDir, ".gemini", "antigravity-cli", agCLISessionFileName)
	cliDetected := fileExistsRegular(cliPath) || cliBin != ""
	cliRT := ""
	if cliDetected {
		if raw, err := os.ReadFile(cliPath); err == nil {
			cliRT = parseAntigravitySystemRefreshToken(raw)
		}
	}
	cliID, cliLabel := r.matchAGRefreshAgainstList(cliRT, list)

	diskID := nonEmptyOr(desktopID, nonEmptyOr(ideID, cliID))
	activeID := nonEmptyOr(diskID, fallbackID)
	activeLabel := nonEmptyOr(desktopLabel, nonEmptyOr(ideLabel, cliLabel))
	if activeLabel == "" {
		activeLabel = findAGStoredLabel(list, activeID)
	}
	if r.agUsage != nil && diskID != "" && strings.Contains(activeLabel, "@") {
		r.agUsage.timeline.RecordAccount(activeLabel, time.Now().UnixMilli(), len(list))
	}

	var syncWarn string
	if desktopID != "" && ideID != "" && desktopID != ideID {
		syncWarn = "Desktop 与 IDE 当前登录账号不一致，建议重新切号三端对齐"
	} else if ideRunning {
		syncWarn = "检测到 Antigravity IDE 正在运行，切号时建议关闭重启以防旧态回刷"
	}

	targets := []ClientTargetStatus{
		{
			ID: "desktop", Label: "Desktop", Detected: desktopDetected, Running: desktopRunning,
			Path: desktopPath, ActiveAccountID: desktopID, ActiveLabel: desktopLabel,
			Synced: !desktopDetected || activeID == "" || desktopID == activeID,
		},
		{
			ID: "ide", Label: "IDE", Detected: ideDetected, Running: ideRunning,
			Path: idePath, ActiveAccountID: ideID, ActiveLabel: ideLabel,
			Synced: !ideDetected || activeID == "" || ideID == activeID,
		},
		{
			ID: "cli", Label: "CLI (agy)", Detected: cliDetected, Running: false,
			Path: cliPath, ActiveAccountID: cliID, ActiveLabel: cliLabel,
			Synced: !cliDetected || activeID == "" || cliID == activeID,
		},
	}

	agExeExists := fileExistsRegular(exePath)
	agInstallKind := "none"
	if agExeExists {
		agInstallKind = "exe"
	}
	return PlatformClientStatus{
		Platform:        PlatformAntigravity,
		DisplayName:     "Antigravity",
		Detected:        detected,
		Running:         desktopRunning || ideRunning,
		CredentialPath:  credPath,
		ClientExePath:   exePath,
		ClientExeExists: agExeExists,
		InstallKind:     agInstallKind,
		ActiveAccountID: activeID,
		ActiveLabel:     activeLabel,
		DiskMatched:     diskID != "",
		SyncWarning:     syncWarn,
		Detail:          clientStatusDetail(detected, exePath, ""),
		Targets:         targets,
	}, diskID
}

func (r *Runtime) matchAGRefreshAgainstList(rt string, list []storedAntigravityAccount) (string, string) {
	trimmed := strings.TrimSpace(rt)
	if trimmed == "" {
		return "", ""
	}
	for _, a := range list {
		if r.openSecret(a.RefreshTokenSealed) == trimmed {
			return a.ID, nonEmptyOr(a.Email, a.DisplayName)
		}
	}
	return "", ""
}

func (r *Runtime) reconcileWorkBuddyClient(settings AIHubSettings, fallbackID string, list []storedWorkBuddyAccount) (PlatformClientStatus, string) {
	detected, credPath := r.detectWorkBuddyLocalCredential()
	exePath := r.resolveClientExecutable(PlatformWorkBuddy, settings.CustomClientPaths)
	running := !r.isolatedHost && r.launcher().IsAnyImageRunning([]string{"WorkBuddy.exe", "WorkBuddy-app.exe"})

	var diskID, diskLabel string
	authFile := r.workBuddyAuthFilePath()
	if fileExistsRegular(authFile) && !fileExistsRegular(workBuddyLogoutMarkerPath(authFile)) {
		if raw, err := os.ReadFile(authFile); err == nil {
			var doc map[string]any
			if json.Unmarshal(raw, &doc) == nil {
				if containsWBEncryptedWrapper(doc) {
					r.wbKeyMu.Lock()
					cachedKey := r.wbKeyCache.key
					r.wbKeyMu.Unlock()
					if cachedKey != nil {
						_ = decodeWBSessionWithKey(doc, cachedKey)
					}
				}
				accObj, _ := doc["account"].(map[string]any)
				uid := nonEmptyOr(firstString(doc, "uid"), firstString(accObj, "uid", "id"))
				email := nonEmptyOr(firstString(doc, "email"), firstString(accObj, "email"))
				if uid == "" {
					if tok := extractWBJSONAccessToken(doc); tok != "" {
						u, _ := extractWBTokenParts(tok)
						uid = u
					}
				}
				for _, a := range list {
					if (uid != "" && strings.EqualFold(a.UID, uid)) || (strings.Contains(email, "@") && strings.EqualFold(a.Email, email)) {
						diskID = a.ID
						diskLabel = nonEmptyOr(a.Nickname, nonEmptyOr(a.Email, a.UID))
						break
					}
				}
			}
		}
	}

	activeID := nonEmptyOr(diskID, fallbackID)
	if r.platformUsage != nil && diskID != "" {
		for _, a := range list {
			if a.ID == diskID {
				r.platformUsage.timelines.Record(PlatformWorkBuddy, workBuddyAccountUsageKey(a), time.Now().UnixMilli(), len(list))
				break
			}
		}
	}
	activeLabel := diskLabel
	if activeLabel == "" {
		activeLabel = findWBStoredLabel(list, activeID)
	}
	targets := []ClientTargetStatus{
		{
			ID: "desktop", Label: "WorkBuddy 国内版", Detected: detected, Running: running,
			Path: credPath, ActiveAccountID: activeID, ActiveLabel: activeLabel, Synced: detected,
		},
	}

	wbExeExists := fileExistsRegular(exePath)
	wbInstallKind := "none"
	if wbExeExists {
		wbInstallKind = "exe"
	}
	return PlatformClientStatus{
		Platform:        PlatformWorkBuddy,
		DisplayName:     "WorkBuddy",
		Detected:        detected,
		Running:         running,
		CredentialPath:  credPath,
		ClientExePath:   exePath,
		ClientExeExists: wbExeExists,
		InstallKind:     wbInstallKind,
		ActiveAccountID: activeID,
		ActiveLabel:     activeLabel,
		DiskMatched:     diskID != "",
		Detail:          clientStatusDetail(detected, exePath, ""),
		Targets:         targets,
	}, diskID
}

func findCodexStoredLabel(list []storedCodexAccount, id string) string {
	for _, a := range list {
		if a.ID == id {
			return nonEmptyOr(a.DisplayName, a.Email)
		}
	}
	return ""
}

func findAGStoredLabel(list []storedAntigravityAccount, id string) string {
	for _, a := range list {
		if a.ID == id {
			return nonEmptyOr(a.Email, a.DisplayName)
		}
	}
	return ""
}

func findWBStoredLabel(list []storedWorkBuddyAccount, id string) string {
	for _, a := range list {
		if a.ID == id {
			return nonEmptyOr(a.Nickname, nonEmptyOr(a.Email, a.UID))
		}
	}
	return ""
}
