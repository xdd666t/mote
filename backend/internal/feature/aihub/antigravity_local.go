package aihub

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"mote/backend/internal/core/persistence"
)

const (
	agWinCredTarget      = "gemini:antigravity"
	agWinCredUser        = "antigravity"
	agFallbackFileName   = "jetski-standalone-oauth-token"
	agCLISessionFileName = "antigravity-oauth-token"
	agAuthSyncSecretKey  = `secret://{"extensionId":"google.google-antigravity","key":"antigravity.authSync"}`
)

type agSystemCredentialPayload struct {
	Token struct {
		AccessToken  string `json:"access_token"`
		TokenType    string `json:"token_type"`
		RefreshToken string `json:"refresh_token"`
		Expiry       string `json:"expiry"`
	} `json:"token"`
	AuthMethod string `json:"auth_method"`
	IDToken    string `json:"id_token,omitempty"`
}

func (r *Runtime) antigravityFallbackPath() string {
	return filepath.Join(r.homeDir, ".gemini", agFallbackFileName)
}

func (r *Runtime) antigravityUserDataDirs() []string {
	candidates := []string{
		filepath.Join(r.appDataDir, "Antigravity IDE"),
		filepath.Join(r.appDataDir, "Antigravity"),
	}
	var existing []string
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			existing = append(existing, c)
		}
	}
	return existing
}

func (r *Runtime) antigravityStateDBPaths() []string {
	var paths []string
	for _, dir := range r.antigravityUserDataDirs() {
		dbPath := filepath.Join(dir, "User", "globalStorage", "state.vscdb")
		if st, err := os.Stat(dbPath); err == nil && !st.IsDir() {
			paths = append(paths, dbPath)
		}
	}
	return paths
}

func (r *Runtime) detectAntigravityLocalCredential() (bool, string) {
	if raw, found, err := r.readWinCred(agWinCredTarget); err == nil && found && len(raw) > 0 {
		return true, "Windows 凭据管理器 (" + agWinCredTarget + ")"
	}
	fb := r.antigravityFallbackPath()
	if _, err := os.Stat(fb); err == nil {
		return true, fb
	}
	if dbs := r.antigravityStateDBPaths(); len(dbs) > 0 {
		return true, dbs[0]
	}
	return false, fb
}

func (r *Runtime) extractLocalAntigravityRefreshToken() (string, error) {
	if raw, found, err := r.readWinCred(agWinCredTarget); err == nil && found {
		if rt := parseAntigravitySystemRefreshToken(raw); rt != "" {
			return rt, nil
		}
	}
	if raw, err := os.ReadFile(r.antigravityFallbackPath()); err == nil {
		if rt := parseAntigravitySystemRefreshToken(raw); rt != "" {
			return rt, nil
		}
	}
	for _, dbPath := range r.antigravityStateDBPaths() {
		if rt, err := readRefreshTokenFromAntigravityDB(dbPath); err == nil && rt != "" {
			return rt, nil
		}
	}
	return "", errors.New("未在本机 Antigravity 客户端中找到已登录凭据，请先登录或使用浏览器 OAuth 授权")
}

func parseAntigravitySystemRefreshToken(raw []byte) string {
	trimmed := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trimmed, "go-keyring-base64:") {
		if decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(trimmed, "go-keyring-base64:")); err == nil {
			trimmed = strings.TrimSpace(string(decoded))
		}
	}
	var payload agSystemCredentialPayload
	if json.Unmarshal([]byte(trimmed), &payload) != nil {
		return ""
	}
	return strings.TrimSpace(payload.Token.RefreshToken)
}

func readRefreshTokenFromAntigravityDB(dbPath string) (string, error) {
	dsn := "file:" + filepath.ToSlash(dbPath) + "?mode=ro&_busy_timeout=2000"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return "", err
	}
	defer db.Close()

	var val string
	err = db.QueryRow("SELECT value FROM ItemTable WHERE key = ?", "antigravityUnifiedStateSync.oauthToken").Scan(&val)
	if err != nil {
		return "", err
	}
	blob, err := base64.StdEncoding.DecodeString(strings.TrimSpace(val))
	if err != nil {
		return "", err
	}
	rt := agExtractRefreshTokenFromUnifiedOAuth(blob)
	if rt == "" {
		return "", errors.New("state.vscdb 中未解析出 refresh_token")
	}
	return rt, nil
}

func (r *Runtime) importAntigravityFromLocal(ctx context.Context) error {
	rt, err := r.extractLocalAntigravityRefreshToken()
	if err != nil {
		return err
	}
	acc, err := r.importAntigravityByRefreshToken(ctx, rt)
	if err != nil {
		return err
	}
	r.setActiveAccount(ctx, PlatformAntigravity, acc.ID)
	return nil
}

func extractRefreshTokenFromMap(m map[string]any) string {
	if rt := firstString(m, "refresh_token", "refreshToken"); rt != "" {
		return rt
	}
	if tok, ok := m["token"].(map[string]any); ok {
		return firstString(tok, "refresh_token", "refreshToken")
	}
	return ""
}

func (r *Runtime) importAntigravityByRefreshToken(ctx context.Context, refreshToken string) (storedAntigravityAccount, error) {
	tok, _, err := r.refreshAntigravityToken(ctx, strings.TrimSpace(refreshToken))
	if err != nil {
		return storedAntigravityAccount{}, err
	}
	userInfo, err := r.fetchAntigravityUserInfo(ctx, tok.AccessToken)
	if err != nil {
		return storedAntigravityAccount{}, err
	}
	acc, err := r.upsertAntigravityAccount(ctx, userInfo.Email, userInfo.displayName(), tok, "")
	if err != nil {
		return storedAntigravityAccount{}, err
	}
	_ = r.refreshAntigravityAccount(ctx, acc.ID, true)
	return acc, nil
}

func (r *Runtime) upsertAntigravityAccount(ctx context.Context, email, displayName string, tok agTokenResponse, reauthTargetID string) (storedAntigravityAccount, error) {
	cleanEmail := strings.ToLower(strings.TrimSpace(email))
	if cleanEmail == "" {
		return storedAntigravityAccount{}, errors.New("Antigravity 账号邮箱不能为空")
	}
	accessSealed, err := r.sealSecret(tok.AccessToken)
	if err != nil {
		return storedAntigravityAccount{}, err
	}
	refreshSealed, err := r.sealSecret(tok.RefreshToken)
	if err != nil {
		return storedAntigravityAccount{}, err
	}
	idSealed, err := r.sealSecret(tok.IDToken)
	if err != nil {
		return storedAntigravityAccount{}, err
	}
	expirySec := time.Now().Unix() + tok.ExpiresIn
	if tok.ExpiresIn <= 0 {
		expirySec = time.Now().Unix() + 3600
	}
	now := time.Now().UnixMilli()
	targetID := strings.TrimSpace(reauthTargetID)
	if targetID == "" {
		targetID = stableID("ag", cleanEmail)
	}

	r.mu.Lock()
	var existing *storedAntigravityAccount
	for i := range r.state.AntigravityAccounts {
		a := &r.state.AntigravityAccounts[i]
		if a.ID == targetID || (reauthTargetID == "" && strings.EqualFold(a.Email, cleanEmail)) {
			existing = a
			break
		}
	}
	var saved storedAntigravityAccount
	if existing != nil {
		existing.Email = cleanEmail
		existing.DisplayName = nonEmptyOr(displayName, existing.DisplayName)
		existing.AccessTokenSealed = accessSealed
		if tok.RefreshToken != "" {
			existing.RefreshTokenSealed = refreshSealed
		}
		if tok.IDToken != "" {
			existing.IDTokenSealed = idSealed
		}
		if strings.TrimSpace(tok.Scope) != "" {
			existing.OAuthScope = strings.TrimSpace(tok.Scope)
		}
		existing.TokenExpirySec = expirySec
		existing.PendingOAuth = false
		existing.Disabled = false
		existing.DisabledReason = ""
		existing.RequiresReauth = false
		existing.ReauthReason = ""
		existing.QuotaError = ""
		existing.QuotaErrorCode = 0
		existing.ErrorReason = ""
		existing.ValidationURL = ""
		if existing.Quota != nil {
			existing.Quota.IsForbidden = false
		}
		existing.LastUsedAt = now
		saved = *existing
	} else {
		saved = storedAntigravityAccount{
			ID:                 targetID,
			Email:              cleanEmail,
			DisplayName:        displayName,
			AccessTokenSealed:  accessSealed,
			RefreshTokenSealed: refreshSealed,
			IDTokenSealed:      idSealed,
			TokenExpirySec:     expirySec,
			OAuthScope:         strings.TrimSpace(tok.Scope),
			CreatedAt:          now,
			LastUsedAt:         now,
		}
		r.upsertAntigravityLocked(saved)
	}
	saveErr := r.saveStateLocked(ctx)
	r.mu.Unlock()
	return saved, saveErr
}

func (r *Runtime) switchAntigravityAccount(ctx context.Context, opts SwitchAccountOptions, restartClient bool) (SwitchAccountResult, error) {
	accountID := opts.AccountID
	platLock := r.lockForPlatformSwitch(PlatformAntigravity)
	platLock.Lock()
	defer platLock.Unlock()

	lock := r.lockForAccount(PlatformAntigravity, accountID)
	lock.Lock()
	defer lock.Unlock()

	started := time.Now()
	acc, ok := r.findAntigravityAccount(accountID)
	if !ok {
		return SwitchAccountResult{}, fmt.Errorf("未找到 Antigravity 账号: %s", accountID)
	}
	rawRefresh := strings.TrimSpace(r.openSecret(acc.RefreshTokenSealed))
	if err := validateAntigravitySwitchPreconditions(acc, rawRefresh); err != nil {
		return SwitchAccountResult{}, err
	}
	if sanitizeAntigravityProjectMetadata(&acc) {
		r.mu.Lock()
		for i := range r.state.AntigravityAccounts {
			if r.state.AntigravityAccounts[i].ID == acc.ID {
				r.state.AntigravityAccounts[i].IsGCPTos = acc.IsGCPTos
				r.state.AntigravityAccounts[i].ProjectID = acc.ProjectID
				break
			}
		}
		_ = r.saveStateLocked(ctx)
		r.mu.Unlock()
	}
	taskID := "sw_" + randomHex(4)
	r.emitSwitchStage(taskID, 1, 4, acc.Email, "正在刷新并校验 Google Token")
	access, refresh, idTok, expirySec, err := r.ensureAntigravityFreshToken(ctx, acc)
	if err != nil {
		return SwitchAccountResult{}, fmt.Errorf("切号前刷新 Google Token 失败: %w", err)
	}

	r.mu.RLock()
	syncIDE := r.state.Settings.AntigravitySyncIDE
	syncCLI := r.state.Settings.AntigravitySyncCLI
	r.mu.RUnlock()

	desktopRunning := !r.isolatedHost && r.launcher().IsAnyImageRunning([]string{"Antigravity.exe"})
	ideRunning := !r.isolatedHost && r.launcher().IsAnyImageRunning([]string{"Antigravity IDE.exe"})
	fbPath := r.antigravityFallbackPath()
	cliDir := filepath.Join(r.homeDir, ".gemini", "antigravity-cli")
	cliPath := filepath.Join(cliDir, agCLISessionFileName)
	dbPaths := r.antigravityStateDBPaths()

	var snapFiles []string
	if fileExistsRegular(fbPath) {
		snapFiles = append(snapFiles, fbPath)
	}
	if syncCLI && fileExistsRegular(cliPath) {
		snapFiles = append(snapFiles, cliPath)
	}
	if syncIDE {
		snapFiles = append(snapFiles, dbPaths...)
	}
	snapID := r.captureSwitchSnapshot(PlatformAntigravity, snapFiles, [][2]string{{agWinCredTarget, agWinCredUser}})

	target := strings.ToLower(strings.TrimSpace(opts.Target))
	var warns []string
	if restartClient && target != "cli" {
		r.emitSwitchStage(taskID, 2, 4, acc.Email, "正在关闭 Antigravity 客户端进程树")
		stopTarget := PlatformAntigravity
		if target == "ide" {
			stopTarget = "antigravity_ide"
		} else if target == "desktop" {
			stopTarget = "antigravity_desktop"
		}
		_ = r.stopPlatformClient(ctx, stopTarget)
	} else if !restartClient && (desktopRunning || (ideRunning && syncIDE)) {
		warns = append(warns, "检测到 Antigravity 客户端正在运行，请重启客户端以加载新账号并防止旧登录态回刷")
	}

	r.emitSwitchStage(taskID, 3, 4, acc.Email, "正在原子写入三端凭据")

	var credPayload agSystemCredentialPayload
	credPayload.Token.AccessToken = access
	credPayload.Token.TokenType = "Bearer"
	credPayload.Token.RefreshToken = refresh
	credPayload.Token.Expiry = time.Unix(expirySec, 0).UTC().Format("2006-01-02T15:04:05.000000Z")
	credPayload.AuthMethod = "consumer"
	credPayload.IDToken = idTok
	payloadBytes, err := json.Marshal(credPayload)
	if err != nil {
		return SwitchAccountResult{}, err
	}

	// 与官方 compositeTokenStorage 及 cockpit-tools/antigravity_credential.rs 对齐：
	// 全有或全无一致写入系统凭据库与桌面回退文件；超过 2560B 或 WinCred 写入失败均显式报错，绝不静默撕裂双端凭据。
	writtenTargets := make([]string, 0, 5)
	winCredBytes, sizeErr := agPrepareWinCredPayload(payloadBytes)
	if sizeErr != nil {
		return SwitchAccountResult{}, sizeErr
	}
	if wErr := r.writeWinCred(agWinCredTarget, agWinCredUser, winCredBytes); wErr != nil {
		return SwitchAccountResult{}, fmt.Errorf("写入 Antigravity 系统凭据失败（已留存快照 %s 可一键回滚）: %w", snapID, wErr)
	}
	writtenTargets = append(writtenTargets, "CredManager:"+agWinCredTarget)
	if fbErr := persistence.AtomicWriteFile(fbPath, payloadBytes, 0o600); fbErr != nil {
		return SwitchAccountResult{}, fmt.Errorf("同步写入 Antigravity 桌面回退凭据失败（已留存快照 %s 可一键回滚）: %w", snapID, fbErr)
	}
	writtenTargets = append(writtenTargets, fbPath)

	if syncCLI {
		if st, sErr := os.Stat(cliDir); sErr == nil && st.IsDir() {
			if cErr := persistence.AtomicWriteFile(cliPath, payloadBytes, 0o600); cErr == nil {
				writtenTargets = append(writtenTargets, cliPath)
			}
		}
	}

	if syncIDE {
		for _, dbPath := range dbPaths {
			if dbErr := injectAntigravityStateDB(ctx, dbPath, acc, access, refresh, idTok, expirySec); dbErr != nil {
				warns = append(warns, fmt.Sprintf("同步 IDE state.vscdb 失败: %v", dbErr))
			} else {
				writtenTargets = append(writtenTargets, dbPath)
			}
		}
	}

	r.touchLastSwitched(ctx, PlatformAntigravity, acc.ID)
	r.setActiveAccount(ctx, PlatformAntigravity, acc.ID)
	if r.agUsage != nil {
		r.mu.RLock()
		agTotal := len(r.state.AntigravityAccounts)
		r.mu.RUnlock()
		r.agUsage.timeline.RecordAccount(acc.Email, time.Now().UnixMilli(), agTotal)
		r.broadcastUsageUpdated()
	}

	restarted := false
	if restartClient {
		r.emitSwitchStage(taskID, 4, 4, acc.Email, "正在启动目标客户端")
		var launchErr error
		switch target {
		case "cli":
			launchErr = r.launchAntigravityCLI(opts.WorkDir)
		case "ide":
			launchErr = r.launchPlatformClient(ctx, "antigravity_ide")
		default:
			launchErr = r.launchPlatformClient(ctx, PlatformAntigravity)
		}
		if launchErr != nil {
			warns = append(warns, launchErr.Error())
		} else {
			restarted = true
		}
	}
	warnText := strings.Join(warns, "；")
	r.emitSwitchDone(taskID, acc.Email, warnText)
	writtenStr := strings.Join(writtenTargets, " | ")
	r.recordSwitchHistory(ctx, SwitchHistoryEntry{
		Platform:      PlatformAntigravity,
		AccountID:     acc.ID,
		AccountLabel:  acc.Email,
		SnapshotID:    snapID,
		WrittenTarget: writtenStr,
		Targets:       writtenTargets,
		Trigger:       nonEmptyOr(opts.Trigger, "manual"),
		AutoReason:    opts.AutoReason,
		Restarted:     restarted,
		Warning:       warnText,
		SwitchedAt:    time.Now().UnixMilli(),
		DurationMs:    time.Since(started).Milliseconds(),
	})

	return SwitchAccountResult{
		Platform:      PlatformAntigravity,
		AccountID:     acc.ID,
		AccountLabel:  acc.Email,
		SnapshotID:    snapID,
		Restarted:     restarted,
		RestartWarn:   warnText,
		WrittenTarget: writtenStr,
	}, nil
}

// injectAntigravityStateDB 使用显式 BEGIN IMMEDIATE 排他写事务安全写入 IDE state.vscdb，并在提交前复核并发写入。
func injectAntigravityStateDB(ctx context.Context, dbPath string, acc storedAntigravityAccount, access, refresh, idTok string, expirySec int64) error {
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath)+"?_busy_timeout=4000")
	if err != nil {
		return err
	}
	defer db.Close()

	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	if _, err = conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()

	if _, err = conn.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS ItemTable (key TEXT UNIQUE ON CONFLICT REPLACE, value BLOB)"); err != nil {
		return err
	}
	var currentTopic []byte
	var existingB64 string
	if conn.QueryRowContext(ctx, "SELECT value FROM ItemTable WHERE key = ?", "antigravityUnifiedStateSync.oauthToken").Scan(&existingB64) == nil {
		if decoded, dErr := base64.StdEncoding.DecodeString(strings.TrimSpace(existingB64)); dErr == nil {
			currentTopic = decoded
		}
	}
	topic, err := agRemoveUnifiedTopicEntry(currentTopic, agOAuthTokenSentinelKey)
	if err != nil {
		topic = nil
	}
	if cleaned, rErr := agRemoveUnifiedTopicEntry(topic, agAuthContextSentinelKey); rErr == nil {
		topic = cleaned
	}
	oauthInfo := agCreateOAuthInfo(access, refresh, expirySec, acc.IsGCPTos, idTok, acc.Email)
	topic = append(topic, agCreateUnifiedTopicEntry(agOAuthTokenSentinelKey, oauthInfo)...)
	if _, err = conn.ExecContext(ctx, "INSERT OR REPLACE INTO ItemTable (key, value) VALUES (?, ?)",
		"antigravityUnifiedStateSync.oauthToken", base64.StdEncoding.EncodeToString(topic)); err != nil {
		return err
	}
	if acc.Email != "" {
		preserveUserStatus := false
		var curStatusB64 string
		if conn.QueryRowContext(ctx, "SELECT value FROM ItemTable WHERE key = ?", "antigravityUnifiedStateSync.userStatus").Scan(&curStatusB64) == nil {
			if rawStatus, dErr := base64.StdEncoding.DecodeString(strings.TrimSpace(curStatusB64)); dErr == nil {
				if strings.EqualFold(agExtractUserStatusEmail(rawStatus), strings.TrimSpace(acc.Email)) {
					preserveUserStatus = true
				}
			}
		}
		if !preserveUserStatus {
			userTopic := agCreateUnifiedTopicEntry(agUserStatusSentinelKey, agCreateMinimalUserStatusPayload(acc.Email))
			if _, err = conn.ExecContext(ctx, "INSERT OR REPLACE INTO ItemTable (key, value) VALUES (?, ?)",
				"antigravityUnifiedStateSync.userStatus", base64.StdEncoding.EncodeToString(userTopic)); err != nil {
				return err
			}
		}
	}
	projID := validAGProjectID(acc.ProjectID)
	if projID != "" {
		entTopic := agCreateUnifiedTopicEntry("enterpriseGcpProjectId", agCreateStringValuePayload(projID))
		_, _ = conn.ExecContext(ctx, "INSERT OR REPLACE INTO ItemTable (key, value) VALUES (?, ?)",
			"antigravityUnifiedStateSync.enterprisePreferences", base64.StdEncoding.EncodeToString(entTopic))
	} else {
		_, _ = conn.ExecContext(ctx, "DELETE FROM ItemTable WHERE key = ?", "antigravityUnifiedStateSync.enterprisePreferences")
	}
	_, _ = conn.ExecContext(ctx, "DELETE FROM ItemTable WHERE key = ?", agAuthSyncSecretKey)
	_, _ = conn.ExecContext(ctx, "INSERT OR REPLACE INTO ItemTable (key, value) VALUES (?, ?)", "antigravityOnboarding", "true")

	if _, err = conn.ExecContext(ctx, "COMMIT"); err != nil {
		return err
	}
	committed = true
	return nil
}

func (r *Runtime) findAntigravityAccount(id string) (storedAntigravityAccount, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, a := range r.state.AntigravityAccounts {
		if a.ID == id {
			return a, true
		}
	}
	return storedAntigravityAccount{}, false
}
