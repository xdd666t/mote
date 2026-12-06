package aihub

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

var chromiumStaleLockFiles = []string{
	"SingletonLock",
	"SingletonCookie",
	"SingletonSocket",
	"DevToolsActivePort",
	"lockfile",
}

// cleanupStaleChromiumLockfiles 仅在确认该实例无活跃进程时清理残留的 Chromium 单实例死锁文件，避免崩溃后重启闪退。
func cleanupStaleChromiumLockfiles(profileDir string) {
	if strings.TrimSpace(profileDir) == "" {
		return
	}
	roots := []string{
		profileDir,
		filepath.Join(profileDir, "codex-app-data"),
	}
	for _, root := range roots {
		for _, name := range chromiumStaleLockFiles {
			_ = os.Remove(filepath.Join(root, name))
		}
	}
}

// reconcileInstanceCredentialsToStore 在实例停止后或重启覆写前，从实例独立目录回采客户端运行期间轮换出的更新鲜令牌，
// 防止重启时拿库内过期 refresh_token 倒灌覆写导致 refresh_token_reused 或会话被踢。
func (r *Runtime) reconcileInstanceCredentialsToStore(ctx context.Context, inst ManagedInstance) bool {
	bindID := strings.TrimSpace(inst.BindAccountID)
	if bindID == "" || strings.TrimSpace(inst.ProfileDir) == "" {
		return false
	}
	switch inst.Platform {
	case PlatformCodex:
		return r.reconcileCodexInstanceWriteback(ctx, inst.ProfileDir, bindID)
	case PlatformAntigravity:
		return r.reconcileAntigravityInstanceWriteback(ctx, inst.ProfileDir, bindID)
	case PlatformTrae:
		return r.reconcileTraeInstanceWriteback(ctx, inst.ProfileDir, bindID)
	case PlatformKiro:
		return r.reconcileKiroInstanceWriteback(ctx, inst.ProfileDir, bindID)
	case PlatformCursor:
		return r.reconcileCursorInstanceWriteback(ctx, inst.ProfileDir, bindID)
	case PlatformWorkBuddy:
		return r.reconcileWorkBuddyInstanceWriteback(ctx, inst.ProfileDir, bindID)
	default:
		return false
	}
}

func (r *Runtime) reconcileCodexInstanceWriteback(ctx context.Context, profileDir, accountID string) bool {
	acc, ok := r.findCodexAccount(accountID)
	if !ok || acc.AuthMode == "apikey" {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(profileDir, "auth.json"))
	if err != nil || len(raw) == 0 {
		return false
	}
	var af codexAuthFile
	if json.Unmarshal(raw, &af) != nil || af.Tokens == nil {
		return false
	}
	localAccTok := strings.TrimSpace(af.Tokens.AccessToken)
	localIDTok := strings.TrimSpace(af.Tokens.IDToken)
	localRefTok := strings.TrimSpace(af.Tokens.RefreshToken)
	if localAccTok == "" {
		return false
	}
	ident := extractCodexIdentity(localIDTok, localAccTok)
	localAccountID := nonEmptyOr(strings.TrimSpace(af.Tokens.AccountID), ident.AccountID)
	if !codexAccountMatchesIdentity(acc, localAccountID, ident.Email) {
		return false
	}
	curAccTok := strings.TrimSpace(r.openSecret(acc.AccessTokenSealed))
	curRefTok := strings.TrimSpace(r.openSecret(acc.RefreshTokenSealed))
	localLastRefresh := parseCodexLastRefreshUnix(af.LastRefresh)
	if !shouldAdoptLocalCodexSnapshot(localAccTok, localRefTok, localLastRefresh, curAccTok, curRefTok, acc.TokenUpdatedAt) {
		return false
	}
	_, err = r.upsertCodexFromOAuthTokensCAS(ctx, codexTokenBundle{
		IDToken:      nonEmptyOr(localIDTok, r.openSecret(acc.IDTokenSealed)),
		AccessToken:  localAccTok,
		RefreshToken: nonEmptyOr(localRefTok, curRefTok),
	}, localAccountID, acc.ID, acc.TokenGeneration)
	return err == nil
}

func (r *Runtime) reconcileAntigravityInstanceWriteback(ctx context.Context, profileDir, accountID string) bool {
	acc, ok := r.findAntigravityAccount(accountID)
	if !ok {
		return false
	}
	curAccess := strings.TrimSpace(r.openSecret(acc.AccessTokenSealed))
	curRef := strings.TrimSpace(r.openSecret(acc.RefreshTokenSealed))
	curID := strings.TrimSpace(r.openSecret(acc.IDTokenSealed))
	candidates := []string{
		filepath.Join(profileDir, ".gemini", agFallbackFileName),
		filepath.Join(profileDir, ".gemini", "antigravity-cli", agCLISessionFileName),
	}
	var best agRenewedToken
	found := false
	for _, p := range candidates {
		if renewed, ok := readAgyCLIRenewedToken(p, curAccess, curRef, curID, acc.TokenExpirySec); ok {
			if !found || renewed.expirySec > best.expirySec {
				best = renewed
				found = true
			}
		}
	}
	if !found || best.expirySec <= acc.TokenExpirySec {
		return false
	}
	accessSealed, err1 := r.sealSecret(best.access)
	refSealed, err2 := r.sealSecret(best.refresh)
	idSealed, _ := r.sealSecret(best.idToken)
	if err1 != nil || err2 != nil {
		return false
	}
	r.mu.Lock()
	for i := range r.state.AntigravityAccounts {
		if r.state.AntigravityAccounts[i].ID == acc.ID {
			r.state.AntigravityAccounts[i].AccessTokenSealed = accessSealed
			if refSealed != "" {
				r.state.AntigravityAccounts[i].RefreshTokenSealed = refSealed
			}
			if idSealed != "" {
				r.state.AntigravityAccounts[i].IDTokenSealed = idSealed
			}
			r.state.AntigravityAccounts[i].TokenExpirySec = best.expirySec
			break
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
	return true
}

func (r *Runtime) reconcileTraeInstanceWriteback(ctx context.Context, profileDir, accountID string) bool {
	acc, ok := r.findTraeAccount(accountID)
	if !ok {
		return false
	}
	storagePath := filepath.Join(profileDir, "User", "globalStorage", "storage.json")
	local, err := readTraeLocalAuth(storagePath, acc.Variant)
	if err != nil || local.AccessToken == "" || local.ExpiresAt <= acc.ExpiresAt {
		return false
	}
	sameUser := (acc.UserID != "" && local.UserID == acc.UserID) ||
		(acc.Email != "" && acc.Email != "unknown" && strings.EqualFold(acc.Email, local.Email))
	if !sameUser {
		return false
	}
	atSealed, err := r.sealSecret(local.AccessToken)
	if err != nil {
		return false
	}
	var rtSealed string
	if local.RefreshToken != "" {
		rtSealed, _ = r.sealSecret(local.RefreshToken)
	}
	r.mu.Lock()
	for i := range r.state.TraeAccounts {
		if r.state.TraeAccounts[i].ID == acc.ID {
			r.state.TraeAccounts[i].AccessTokenSealed = atSealed
			if rtSealed != "" {
				r.state.TraeAccounts[i].RefreshTokenSealed = rtSealed
			}
			r.state.TraeAccounts[i].ExpiresAt = local.ExpiresAt
			break
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
	return true
}

func (r *Runtime) reconcileKiroInstanceWriteback(ctx context.Context, profileDir, accountID string) bool {
	acc, ok := r.findKiroAccount(accountID)
	if !ok {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(profileDir, ".aws", "sso", "cache", kiroLocalAuthFileName))
	if err != nil || len(raw) == 0 {
		return false
	}
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil || doc == nil {
		return false
	}
	localAT := firstString(doc, "accessToken", "access_token")
	localRT := firstString(doc, "refreshToken", "refresh_token")
	localExp := parseTraeTimestampMs(doc["expiresAt"])
	if localAT == "" || localExp <= acc.ExpiresAt {
		return false
	}
	atSealed, err := r.sealSecret(localAT)
	if err != nil {
		return false
	}
	var rtSealed string
	if localRT != "" {
		rtSealed, _ = r.sealSecret(localRT)
	}
	r.mu.Lock()
	for i := range r.state.KiroAccounts {
		if r.state.KiroAccounts[i].ID == acc.ID {
			r.state.KiroAccounts[i].AccessTokenSealed = atSealed
			if rtSealed != "" {
				r.state.KiroAccounts[i].RefreshTokenSealed = rtSealed
			}
			r.state.KiroAccounts[i].ExpiresAt = localExp
			break
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
	return true
}

func (r *Runtime) reconcileCursorInstanceWriteback(ctx context.Context, profileDir, accountID string) bool {
	acc, ok := r.findCursorAccount(accountID)
	if !ok {
		return false
	}
	dbPath := filepath.Join(profileDir, "User", "globalStorage", "state.vscdb")
	if !fileExistsRegular(dbPath) {
		return false
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath)+"?mode=ro&_busy_timeout=2000")
	if err != nil {
		return false
	}
	defer db.Close()
	var localAT, localRT, localEmail string
	_ = db.QueryRow(`SELECT value FROM ItemTable WHERE key = ?`, cursorKeyAccessToken).Scan(&localAT)
	_ = db.QueryRow(`SELECT value FROM ItemTable WHERE key = ?`, cursorKeyRefreshToken).Scan(&localRT)
	_ = db.QueryRow(`SELECT value FROM ItemTable WHERE key = ?`, cursorKeyCachedEmail).Scan(&localEmail)
	localAT, _ = normalizeCursorAccessToken(localAT)
	if localAT == "" || (acc.Email != "" && localEmail != "" && !strings.EqualFold(acc.Email, strings.TrimSpace(localEmail))) {
		return false
	}
	curAT := r.openSecret(acc.AccessTokenSealed)
	if localAT == curAT || codexJWTExpUnix(localAT) <= codexJWTExpUnix(curAT) {
		return false
	}
	atSealed, err := r.sealSecret(localAT)
	if err != nil {
		return false
	}
	var rtSealed string
	if strings.TrimSpace(localRT) != "" {
		rtSealed, _ = r.sealSecret(strings.TrimSpace(localRT))
	}
	r.mu.Lock()
	for i := range r.state.CursorAccounts {
		if r.state.CursorAccounts[i].ID == acc.ID {
			r.state.CursorAccounts[i].AccessTokenSealed = atSealed
			if rtSealed != "" {
				r.state.CursorAccounts[i].RefreshTokenSealed = rtSealed
			}
			break
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
	return true
}

func (r *Runtime) reconcileWorkBuddyInstanceWriteback(ctx context.Context, profileDir, accountID string) bool {
	acc, ok := r.findWorkBuddyAccount(accountID)
	if !ok {
		return false
	}
	authFile := workBuddyInstanceAuthFilePath(profileDir)
	if !fileExistsRegular(authFile) || fileExistsRegular(workBuddyLogoutMarkerPath(authFile)) {
		return false
	}
	raw, err := os.ReadFile(authFile)
	if err != nil || len(raw) == 0 {
		return false
	}
	parsed, err := r.parseWBLocalSecret(ctx, string(raw))
	if err != nil || parsed.AccessToken == "" || parsed.ExpiresAt <= acc.ExpiresAt {
		return false
	}
	if acc.UID != "" && parsed.UID != "" && !strings.EqualFold(acc.UID, parsed.UID) {
		return false
	}
	atSealed, err := r.sealSecret(parsed.AccessToken)
	if err != nil {
		return false
	}
	var rtSealed string
	if parsed.RefreshToken != "" {
		rtSealed, _ = r.sealSecret(parsed.RefreshToken)
	}
	r.mu.Lock()
	for i := range r.state.WorkBuddyAccounts {
		if r.state.WorkBuddyAccounts[i].ID == acc.ID {
			r.state.WorkBuddyAccounts[i].AccessTokenSealed = atSealed
			if rtSealed != "" {
				r.state.WorkBuddyAccounts[i].RefreshTokenSealed = rtSealed
			}
			r.state.WorkBuddyAccounts[i].ExpiresAt = parsed.ExpiresAt
			break
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
	return true
}

// CloneInstance 复制实例基础配置并自动分配全新目录与全新独立粘性指纹（严禁克隆旧缓存或共享指纹）。
func (r *Runtime) CloneInstance(ctx context.Context, instanceID, newName string) (HubSnapshot, ManagedInstance, error) {
	src, ok := r.findInstance(strings.TrimSpace(instanceID))
	if !ok {
		return r.Snapshot(), ManagedInstance{}, fmt.Errorf("未找到多开实例: %s", instanceID)
	}
	name := strings.TrimSpace(newName)
	if name == "" {
		name = src.Name + " 副本"
	}
	id := fmt.Sprintf("inst_%s_%s", src.Platform[:2], randomHex(5))
	profileDir := filepath.Join(r.managedInstancesRoot(), src.Platform, id)
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		return r.Snapshot(), ManagedInstance{}, fmt.Errorf("创建克隆实例目录失败: %w", err)
	}
	fp := newGeneratedFingerprintProfile(name+" 独立指纹", src.Platform)
	cloned := ManagedInstance{
		ID:                id,
		Platform:          src.Platform,
		Name:              name,
		ProfileDir:        profileDir,
		BindAccountID:     "", // 克隆实例默认清空绑定账号，防误双开同号
		LaunchMode:        src.LaunchMode,
		TargetVariant:     src.TargetVariant,
		ExtensionsMode:    src.ExtensionsMode,
		SyncEditorPrefs:   src.SyncEditorPrefs,
		WorkDir:           src.WorkDir,
		ExtraArgs:         src.ExtraArgs,
		FingerprintMode:   FingerprintModeAutoIsolated,
		InlineFingerprint: &fp,
		DisableTelemetry:  src.DisableTelemetry,
		Proxy:             src.Proxy,
		CreatedAt:         time.Now().UnixMilli(),
	}
	r.mu.Lock()
	r.state.Instances = append(r.state.Instances, cloned)
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), ManagedInstance{}, err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, r.annotateInstanceForView(cloned), nil
}

// ResetInstanceProfile 重置受管多开实例的隔离目录（仅允许停止态且严格限定在 managedInstancesRoot 内）。
func (r *Runtime) ResetInstanceProfile(ctx context.Context, instanceID string, preserveEditorPrefs bool) (HubSnapshot, error) {
	inst, ok := r.findInstance(strings.TrimSpace(instanceID))
	if !ok {
		return r.Snapshot(), fmt.Errorf("未找到多开实例: %s", instanceID)
	}
	if pid := r.resolveInstanceLivePID(inst); pid > 0 {
		return r.Snapshot(), errors.New("请先停止该多开实例后再重置其隔离目录")
	}
	if !isPathInsideDir(inst.ProfileDir, r.managedInstancesRoot()) {
		return r.Snapshot(), errors.New("拒绝重置非受管根目录内的路径")
	}
	// 先回采尚未同步的新鲜令牌，避免重置导致令牌丢失
	r.reconcileInstanceCredentialsToStore(ctx, inst)

	var savedSettings, savedKeybindings []byte
	if preserveEditorPrefs {
		savedSettings, _ = os.ReadFile(filepath.Join(inst.ProfileDir, "User", "settings.json"))
		savedKeybindings, _ = os.ReadFile(filepath.Join(inst.ProfileDir, "User", "keybindings.json"))
	}
	if err := os.RemoveAll(inst.ProfileDir); err != nil {
		return r.Snapshot(), fmt.Errorf("清理实例目录失败: %w", err)
	}
	if err := os.MkdirAll(inst.ProfileDir, 0o700); err != nil {
		return r.Snapshot(), fmt.Errorf("重建实例目录失败: %w", err)
	}
	if preserveEditorPrefs && (len(savedSettings) > 0 || len(savedKeybindings) > 0) {
		userDir := filepath.Join(inst.ProfileDir, "User")
		_ = os.MkdirAll(userDir, 0o700)
		if len(savedSettings) > 0 {
			_ = os.WriteFile(filepath.Join(userDir, "settings.json"), savedSettings, 0o600)
		}
		if len(savedKeybindings) > 0 {
			_ = os.WriteFile(filepath.Join(userDir, "keybindings.json"), savedKeybindings, 0o600)
		}
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}
