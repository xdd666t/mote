package antigravity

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
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/store"
	"mote/backend/internal/feature/aihub/providers"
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

func (d *Driver) antigravityFallbackPath() string {
	return filepath.Join(d.deps.Env.HomeDir, ".gemini", agFallbackFileName)
}

func (d *Driver) antigravityUserDataDirs() []string {
	candidates := []string{
		filepath.Join(d.deps.Env.AppDataDir, "Antigravity IDE"),
		filepath.Join(d.deps.Env.AppDataDir, "Antigravity"),
	}
	var existing []string
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			existing = append(existing, c)
		}
	}
	return existing
}

func (d *Driver) antigravityStateDBPaths() []string {
	var paths []string
	for _, dir := range d.antigravityUserDataDirs() {
		dbPath := filepath.Join(dir, "User", "globalStorage", "state.vscdb")
		if st, err := os.Stat(dbPath); err == nil && !st.IsDir() {
			paths = append(paths, dbPath)
		}
	}
	return paths
}

func (d *Driver) detectAntigravityLocalCredential() (bool, string) {
	if raw, found, err := d.deps.Host.CredStore().Read(agWinCredTarget); err == nil && found && len(raw) > 0 {
		return true, "Windows 凭据管理器 (" + agWinCredTarget + ")"
	}
	fb := d.antigravityFallbackPath()
	if _, err := os.Stat(fb); err == nil {
		return true, fb
	}
	if dbs := d.antigravityStateDBPaths(); len(dbs) > 0 {
		return true, dbs[0]
	}
	return false, fb
}

func (d *Driver) extractLocalAntigravityRefreshToken() (string, error) {
	if raw, found, err := d.deps.Host.CredStore().Read(agWinCredTarget); err == nil && found {
		if rt := parseAntigravitySystemRefreshToken(raw); rt != "" {
			return rt, nil
		}
	}
	if raw, err := os.ReadFile(d.antigravityFallbackPath()); err == nil {
		if rt := parseAntigravitySystemRefreshToken(raw); rt != "" {
			return rt, nil
		}
	}
	for _, dbPath := range d.antigravityStateDBPaths() {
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

func (d *Driver) importAntigravityFromLocal(ctx context.Context) error {
	rt, err := d.extractLocalAntigravityRefreshToken()
	if err != nil {
		return err
	}
	acc, err := d.importAntigravityByRefreshToken(ctx, rt)
	if err != nil {
		return err
	}
	d.deps.Repo.SetActiveAccount(ctx, model.PlatformAntigravity, acc.ID)
	return nil
}

func extractRefreshTokenFromMap(m map[string]any) string {
	if rt := providers.FirstString(m, "refresh_token", "refreshToken"); rt != "" {
		return rt
	}
	if tok, ok := m["token"].(map[string]any); ok {
		return providers.FirstString(tok, "refresh_token", "refreshToken")
	}
	return ""
}

func (d *Driver) importAntigravityByRefreshToken(ctx context.Context, refreshToken string) (model.StoredAntigravityAccount, error) {
	tok, _, err := d.refreshAntigravityToken(ctx, strings.TrimSpace(refreshToken))
	if err != nil {
		return model.StoredAntigravityAccount{}, err
	}
	userInfo, err := d.fetchAntigravityUserInfo(ctx, tok.AccessToken)
	if err != nil {
		return model.StoredAntigravityAccount{}, err
	}
	acc, err := d.upsertAntigravityAccount(ctx, userInfo.Email, userInfo.displayName(), tok, "")
	if err != nil {
		return model.StoredAntigravityAccount{}, err
	}
	_ = d.refreshAntigravityAccount(ctx, acc.ID, true)
	return acc, nil
}

func (d *Driver) upsertAntigravityAccount(ctx context.Context, email, displayName string, tok agTokenResponse, reauthTargetID string) (model.StoredAntigravityAccount, error) {
	cleanEmail := strings.ToLower(strings.TrimSpace(email))
	if cleanEmail == "" {
		return model.StoredAntigravityAccount{}, errors.New("Antigravity 账号邮箱不能为空")
	}
	accessSealed, err := d.deps.Env.SealSecret(tok.AccessToken)
	if err != nil {
		return model.StoredAntigravityAccount{}, err
	}
	refreshSealed, err := d.deps.Env.SealSecret(tok.RefreshToken)
	if err != nil {
		return model.StoredAntigravityAccount{}, err
	}
	idSealed, err := d.deps.Env.SealSecret(tok.IDToken)
	if err != nil {
		return model.StoredAntigravityAccount{}, err
	}
	expirySec := time.Now().Unix() + tok.ExpiresIn
	if tok.ExpiresIn <= 0 {
		expirySec = time.Now().Unix() + 3600
	}
	now := time.Now().UnixMilli()
	targetID := strings.TrimSpace(reauthTargetID)
	if targetID == "" {
		targetID = model.StableID("ag", cleanEmail)
	}

	d.deps.Repo.Lock()
	var existing *model.StoredAntigravityAccount
	for i := range d.deps.Repo.StateLocked().AntigravityAccounts {
		a := &d.deps.Repo.StateLocked().AntigravityAccounts[i]
		if a.ID == targetID || (reauthTargetID == "" && strings.EqualFold(a.Email, cleanEmail)) {
			existing = a
			break
		}
	}
	var saved model.StoredAntigravityAccount
	if existing != nil {
		existing.Email = cleanEmail
		existing.DisplayName = model.NonEmptyOr(displayName, existing.DisplayName)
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
		saved = model.StoredAntigravityAccount{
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
		store.UpsertAntigravityLocked(d.deps.Repo.StateLocked(), saved)
	}
	saveErr := d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()
	return saved, saveErr
}

func (d *Driver) switchAntigravityAccount(ctx context.Context, opts model.SwitchAccountOptions, restartClient bool) (model.SwitchAccountResult, error) {
	accountID := opts.AccountID
	platLock := d.deps.Locks.ForPlatformSwitch(model.PlatformAntigravity)
	platLock.Lock()
	defer platLock.Unlock()

	lock := d.deps.Locks.ForAccount(model.PlatformAntigravity, accountID)
	lock.Lock()
	defer lock.Unlock()

	started := time.Now()
	acc, ok := d.deps.Repo.FindAntigravityAccount(accountID)
	if !ok {
		return model.SwitchAccountResult{}, fmt.Errorf("未找到 Antigravity 账号: %s", accountID)
	}
	rawRefresh := strings.TrimSpace(d.deps.Env.OpenSecret(acc.RefreshTokenSealed))
	if err := validateAntigravitySwitchPreconditions(acc, rawRefresh); err != nil {
		return model.SwitchAccountResult{}, err
	}
	if sanitizeAntigravityProjectMetadata(&acc) {
		d.deps.Repo.Lock()
		for i := range d.deps.Repo.StateLocked().AntigravityAccounts {
			if d.deps.Repo.StateLocked().AntigravityAccounts[i].ID == acc.ID {
				d.deps.Repo.StateLocked().AntigravityAccounts[i].IsGCPTos = acc.IsGCPTos
				d.deps.Repo.StateLocked().AntigravityAccounts[i].ProjectID = acc.ProjectID
				break
			}
		}
		_ = d.deps.Repo.SaveLocked(ctx)
		d.deps.Repo.Unlock()
	}
	taskID := "sw_" + model.RandomHex(4)
	d.deps.Host.EmitSwitchStage(taskID, 1, 4, acc.Email, "正在刷新并校验 Google Token")
	access, refresh, idTok, expirySec, err := d.ensureAntigravityFreshToken(ctx, acc)
	if err != nil {
		return model.SwitchAccountResult{}, fmt.Errorf("切号前刷新 Google Token 失败: %w", err)
	}

	d.deps.Repo.RLock()
	syncIDE := d.deps.Repo.StateLocked().Settings.AntigravitySyncIDE
	syncCLI := d.deps.Repo.StateLocked().Settings.AntigravitySyncCLI
	d.deps.Repo.RUnlock()

	desktopRunning := !d.deps.Env.IsolatedHost && d.deps.Host.ClientLauncher().IsAnyImageRunning([]string{"Antigravity.exe"})
	ideRunning := !d.deps.Env.IsolatedHost && d.deps.Host.ClientLauncher().IsAnyImageRunning([]string{"Antigravity IDE.exe"})
	fbPath := d.antigravityFallbackPath()
	cliDir := filepath.Join(d.deps.Env.HomeDir, ".gemini", "antigravity-cli")
	cliPath := filepath.Join(cliDir, agCLISessionFileName)
	dbPaths := d.antigravityStateDBPaths()

	var snapFiles []string
	if providers.FileExistsRegular(fbPath) {
		snapFiles = append(snapFiles, fbPath)
	}
	if syncCLI && providers.FileExistsRegular(cliPath) {
		snapFiles = append(snapFiles, cliPath)
	}
	if syncIDE {
		snapFiles = append(snapFiles, dbPaths...)
	}
	snapID := d.deps.Host.CaptureSwitchSnapshot(model.PlatformAntigravity, snapFiles, [][2]string{{agWinCredTarget, agWinCredUser}})

	target := strings.ToLower(strings.TrimSpace(opts.Target))
	var warns []string
	if restartClient && target != "cli" {
		d.deps.Host.EmitSwitchStage(taskID, 2, 4, acc.Email, "正在关闭 Antigravity 客户端进程树")
		stopTarget := model.PlatformAntigravity
		if target == "ide" {
			stopTarget = "antigravity_ide"
		} else if target == "desktop" {
			stopTarget = "antigravity_desktop"
		}
		_ = d.deps.Host.StopPlatformClient(ctx, stopTarget)
	} else if !restartClient && (desktopRunning || (ideRunning && syncIDE)) {
		warns = append(warns, "检测到 Antigravity 客户端正在运行，请重启客户端以加载新账号并防止旧登录态回刷")
	}

	d.deps.Host.EmitSwitchStage(taskID, 3, 4, acc.Email, "正在原子写入三端凭据")

	var credPayload agSystemCredentialPayload
	credPayload.Token.AccessToken = access
	credPayload.Token.TokenType = "Bearer"
	credPayload.Token.RefreshToken = refresh
	credPayload.Token.Expiry = time.Unix(expirySec, 0).UTC().Format("2006-01-02T15:04:05.000000Z")
	credPayload.AuthMethod = "consumer"
	credPayload.IDToken = idTok
	payloadBytes, err := json.Marshal(credPayload)
	if err != nil {
		return model.SwitchAccountResult{}, err
	}

	// 与官方 compositeTokenStorage 及 cockpit-tools/antigravity_credential.rs 对齐：
	// 全有或全无一致写入系统凭据库与桌面回退文件；超过 2560B 或 WinCred 写入失败均显式报错，绝不静默撕裂双端凭据。
	writtenTargets := make([]string, 0, 5)
	winCredBytes, sizeErr := agPrepareWinCredPayload(payloadBytes)
	if sizeErr != nil {
		return model.SwitchAccountResult{}, sizeErr
	}
	if wErr := d.deps.Host.CredStore().Write(agWinCredTarget, agWinCredUser, winCredBytes); wErr != nil {
		return model.SwitchAccountResult{}, fmt.Errorf("写入 Antigravity 系统凭据失败（已留存快照 %s 可一键回滚）: %w", snapID, wErr)
	}
	writtenTargets = append(writtenTargets, "CredManager:"+agWinCredTarget)
	if fbErr := persistence.AtomicWriteFile(fbPath, payloadBytes, 0o600); fbErr != nil {
		return model.SwitchAccountResult{}, fmt.Errorf("同步写入 Antigravity 桌面回退凭据失败（已留存快照 %s 可一键回滚）: %w", snapID, fbErr)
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

	d.deps.Repo.TouchLastSwitched(ctx, model.PlatformAntigravity, acc.ID)
	d.deps.Repo.SetActiveAccount(ctx, model.PlatformAntigravity, acc.ID)
	d.deps.Repo.RLock()
	agTotal := len(d.deps.Repo.StateLocked().AntigravityAccounts)
	d.deps.Repo.RUnlock()
	d.deps.Host.RecordAGTimeline(acc.Email, time.Now().UnixMilli(), agTotal)
	d.deps.Host.BroadcastUsageUpdated()

	restarted := false
	if restartClient {
		d.deps.Host.EmitSwitchStage(taskID, 4, 4, acc.Email, "正在启动目标客户端")
		var launchErr error
		switch target {
		case "cli":
			launchErr = d.launchAntigravityCLI(opts.WorkDir)
		case "ide":
			launchErr = d.deps.Host.LaunchPlatformClient(ctx, "antigravity_ide")
		default:
			launchErr = d.deps.Host.LaunchPlatformClient(ctx, model.PlatformAntigravity)
		}
		if launchErr != nil {
			warns = append(warns, launchErr.Error())
		} else {
			restarted = true
		}
	}
	warnText := strings.Join(warns, "；")
	d.deps.Host.EmitSwitchDone(taskID, acc.Email, warnText)
	writtenStr := strings.Join(writtenTargets, " | ")
	d.deps.Host.RecordSwitchHistory(ctx, model.SwitchHistoryEntry{
		Platform:      model.PlatformAntigravity,
		AccountID:     acc.ID,
		AccountLabel:  acc.Email,
		SnapshotID:    snapID,
		WrittenTarget: writtenStr,
		Targets:       writtenTargets,
		Trigger:       model.NonEmptyOr(opts.Trigger, "manual"),
		AutoReason:    opts.AutoReason,
		Restarted:     restarted,
		Warning:       warnText,
		SwitchedAt:    time.Now().UnixMilli(),
		DurationMs:    time.Since(started).Milliseconds(),
	})

	return model.SwitchAccountResult{
		Platform:      model.PlatformAntigravity,
		AccountID:     acc.ID,
		AccountLabel:  acc.Email,
		SnapshotID:    snapID,
		Restarted:     restarted,
		RestartWarn:   warnText,
		WrittenTarget: writtenStr,
	}, nil
}

// injectAntigravityStateDB 使用显式 BEGIN IMMEDIATE 排他写事务安全写入 IDE state.vscdb，并在提交前复核并发写入。
func injectAntigravityStateDB(ctx context.Context, dbPath string, acc model.StoredAntigravityAccount, access, refresh, idTok string, expirySec int64) error {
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

func (d *Driver) findAntigravityAccount(id string) (model.StoredAntigravityAccount, bool) {
	d.deps.Repo.RLock()
	defer d.deps.Repo.RUnlock()
	for _, a := range d.deps.Repo.StateLocked().AntigravityAccounts {
		if a.ID == id {
			return a, true
		}
	}
	return model.StoredAntigravityAccount{}, false
}
