package aihub

import (
	"context"
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"mote/backend/internal/core/persistence"
)

const (
	kiroLocalAuthFileName = "kiro-auth-token.json"
	kiroLocalUsageDBKey   = "kiro.kiroAgent"
)

func (r *Runtime) kiroSSOCacheDir() string {
	return filepath.Join(r.homeDir, ".aws", "sso", "cache")
}

func (r *Runtime) kiroAuthTokenPath() string {
	return filepath.Join(r.kiroSSOCacheDir(), kiroLocalAuthFileName)
}

func (r *Runtime) kiroDataRoot() string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(r.homeDir, "Library", "Application Support", "Kiro")
	case "linux":
		return filepath.Join(r.homeDir, ".config", "Kiro")
	default:
		return filepath.Join(r.appDataDir, "Kiro")
	}
}

func (r *Runtime) kiroProfilePath() string {
	return filepath.Join(r.kiroDataRoot(), "User", "globalStorage", "kiro.kiroagent", "profile.json")
}

func (r *Runtime) kiroStateDBPath() string {
	return filepath.Join(r.kiroDataRoot(), "User", "globalStorage", "state.vscdb")
}

func computeKiroClientIDHash(startURL string) string {
	sum := sha1.Sum([]byte(strings.TrimSpace(startURL)))
	return hex.EncodeToString(sum[:])
}

func isValidKiroClientIDHash(s string) bool {
	if len(s) != 40 {
		return false
	}
	for _, ch := range s {
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f')) {
			return false
		}
	}
	return true
}

func (r *Runtime) detectKiroLocalCredential() (bool, string) {
	p := r.kiroAuthTokenPath()
	if fileExistsRegular(p) {
		return true, p
	}
	return false, p
}

type kiroUpsertInput struct {
	Email         string
	UserID        string
	LoginProvider string
	AuthMethod    string
	IDCRegion     string
	IssuerURL     string
	ClientID      string
	ClientIDHash  string
	Scopes        string
	LoginHint     string
	TokenType     string
	ExpiresAt     int64
	Status        string
	StatusReason  string
	AccessToken   string
	RefreshToken  string
	ClientSecret  string
	AuthRaw       map[string]any
	ProfileRaw    map[string]any
	UsageRaw      map[string]any
}

func (r *Runtime) readKiroLocalAuth() (kiroUpsertInput, error) {
	authPath := r.kiroAuthTokenPath()
	raw, err := os.ReadFile(authPath)
	if err != nil {
		return kiroUpsertInput{}, fmt.Errorf("未在本机检测到 Kiro 登录态 (%s)", authPath)
	}
	var authRaw map[string]any
	if err := json.Unmarshal(raw, &authRaw); err != nil || authRaw == nil {
		return kiroUpsertInput{}, errors.New("解析 kiro-auth-token.json 失败")
	}

	var profileRaw map[string]any
	if pRaw, err := os.ReadFile(r.kiroProfilePath()); err == nil {
		_ = json.Unmarshal(pRaw, &profileRaw)
	}

	var usageRaw map[string]any
	if dbPath := r.kiroStateDBPath(); fileExistsRegular(dbPath) {
		if db, err := sql.Open("sqlite", dbPath); err == nil {
			var val string
			if db.QueryRow(`SELECT value FROM ItemTable WHERE key = ?`, kiroLocalUsageDBKey).Scan(&val) == nil {
				_ = json.Unmarshal([]byte(val), &usageRaw)
			}
			_ = db.Close()
		}
	}

	// 若为 IdC 登录，补充读取 ~/.aws/sso/cache/<clientIdHash>.json 的 clientId / clientSecret
	clientIDHash := strings.ToLower(firstString(authRaw, "clientIdHash", "client_id_hash"))
	clientID := firstString(authRaw, "clientId", "client_id")
	clientSecret := firstString(authRaw, "clientSecret", "client_secret")
	if isValidKiroClientIDHash(clientIDHash) {
		regPath := filepath.Join(r.kiroSSOCacheDir(), clientIDHash+".json")
		if regBytes, err := os.ReadFile(regPath); err == nil {
			var reg map[string]any
			if json.Unmarshal(regBytes, &reg) == nil && reg != nil {
				if clientID == "" {
					clientID = firstString(reg, "clientId", "client_id")
				}
				if clientSecret == "" {
					clientSecret = firstString(reg, "clientSecret", "client_secret")
				}
				authRaw["clientRegistration"] = reg
			}
		}
	}

	accessTok := firstString(authRaw, "accessToken", "access_token", "token")
	refreshTok := firstString(authRaw, "refreshToken", "refresh_token")
	if accessTok == "" && refreshTok == "" {
		return kiroUpsertInput{}, errors.New("KIRO_IMPORT_MISSING_CREDENTIALS")
	}

	authMethod := firstString(authRaw, "authMethod", "auth_method")
	if authMethod == "" {
		if clientIDHash != "" || firstString(authRaw, "startUrl", "issuerUrl") != "" {
			authMethod = "IdC"
		} else {
			authMethod = "social"
		}
	}
	provider := nonEmptyOr(firstString(authRaw, "provider", "loginProvider"), firstString(profileRaw, "provider", "loginProvider", "name"))
	if provider == "" && authMethod == "IdC" {
		provider = "BuilderId"
	}
	email := nonEmptyOr(
		extractTraeNestedString(usageRaw, []string{"userInfo", "email"}, []string{"email"}),
		nonEmptyOr(firstString(profileRaw, "email", "primaryEmail"), firstString(authRaw, "email", "userEmail", "loginHint")),
	)
	if email == "" {
		if claims := decodeJWTPayload(accessTok); claims != nil {
			email = firstString(claims, "email", "preferred_username")
		}
	}
	if email == "" {
		email = "unknown@kiro.local"
	}
	userID := nonEmptyOr(
		extractTraeNestedString(usageRaw, []string{"userInfo", "userId"}, []string{"userId"}),
		nonEmptyOr(firstString(profileRaw, "userId", "id", "arn"), firstString(authRaw, "userId", "sub", "profileArn")),
	)
	return kiroUpsertInput{
		Email:         strings.ToLower(strings.TrimSpace(email)),
		UserID:        userID,
		LoginProvider: provider,
		AuthMethod:    authMethod,
		IDCRegion:     nonEmptyOr(firstString(authRaw, "region", "idcRegion"), "us-east-1"),
		IssuerURL:     firstString(authRaw, "startUrl", "issuerUrl", "issuer_url"),
		ClientID:      clientID,
		ClientIDHash:  clientIDHash,
		Scopes:        firstString(authRaw, "scopes"),
		LoginHint:     firstString(authRaw, "loginHint", "login_hint"),
		TokenType:     nonEmptyOr(firstString(authRaw, "tokenType", "token_type"), "Bearer"),
		ExpiresAt:     parseTraeTimestampMs(authRaw["expiresAt"]),
		AccessToken:   accessTok,
		RefreshToken:  refreshTok,
		ClientSecret:  clientSecret,
		AuthRaw:       authRaw,
		ProfileRaw:    profileRaw,
		UsageRaw:      usageRaw,
	}, nil
}

func (r *Runtime) importKiroFromLocal(ctx context.Context) error {
	in, err := r.readKiroLocalAuth()
	if err != nil {
		return err
	}
	acc, err := r.upsertKiroAccount(ctx, in)
	if err != nil {
		return err
	}
	r.setActiveAccount(ctx, PlatformKiro, acc.ID)
	_ = r.refreshKiroAccount(ctx, acc.ID)
	r.invalidateReconcileCache()
	return nil
}

func (r *Runtime) importKiroTokens(ctx context.Context, text string) (int, int, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return 0, 0, errors.New("请输入 Kiro 导出 JSON 或 refreshToken")
	}
	var items []map[string]any
	if strings.HasPrefix(trimmed, "[") {
		_ = json.Unmarshal([]byte(trimmed), &items)
	} else if strings.HasPrefix(trimmed, "{") {
		var obj map[string]any
		if json.Unmarshal([]byte(trimmed), &obj) == nil && obj != nil {
			items = []map[string]any{obj}
		}
	}
	if len(items) > 0 {
		added, updated := 0, 0
		for _, m := range items {
			if _, isNew, err := r.importKiroEntryLocal(ctx, m); err == nil {
				if isNew {
					added++
				} else {
					updated++
				}
			}
		}
		if added+updated == 0 {
			return 0, 0, errors.New("JSON 中未解析到有效的 Kiro 凭据")
		}
		return added, updated, nil
	}
	// 纯 refreshToken 逐行导入
	added := 0
	for _, line := range strings.Split(trimmed, "\n") {
		tok := strings.TrimSpace(line)
		if tok == "" || strings.HasPrefix(tok, "#") {
			continue
		}
		acc, err := r.upsertKiroAccount(ctx, kiroUpsertInput{
			Email:        "unknown@kiro.local",
			AuthMethod:   "social",
			RefreshToken: tok,
		})
		if err == nil {
			added++
			_ = r.refreshKiroAccount(ctx, acc.ID)
		}
	}
	if added == 0 {
		return 0, 0, errors.New("未识别到有效的 Kiro Token")
	}
	return added, 0, nil
}

func (r *Runtime) upsertKiroAccount(ctx context.Context, in kiroUpsertInput) (storedKiroAccount, error) {
	now := time.Now().UnixMilli()
	sealJSON := func(v any) (string, error) {
		if v == nil {
			return "", nil
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return "", err
		}
		return r.sealSecret(string(raw))
	}
	atSealed, err := r.sealSecret(strings.TrimSpace(in.AccessToken))
	if err != nil {
		return storedKiroAccount{}, err
	}
	rtSealed, err := r.sealSecret(strings.TrimSpace(in.RefreshToken))
	if err != nil {
		return storedKiroAccount{}, err
	}
	csSealed, err := r.sealSecret(strings.TrimSpace(in.ClientSecret))
	if err != nil {
		return storedKiroAccount{}, err
	}
	authSealed, err := sealJSON(in.AuthRaw)
	if err != nil {
		return storedKiroAccount{}, err
	}
	profSealed, err := sealJSON(in.ProfileRaw)
	if err != nil {
		return storedKiroAccount{}, err
	}
	usageSealed, err := sealJSON(in.UsageRaw)
	if err != nil {
		return storedKiroAccount{}, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	var existing *storedKiroAccount
	for i := range r.state.KiroAccounts {
		a := &r.state.KiroAccounts[i]
		if in.UserID != "" && a.UserID != "" && strings.EqualFold(a.UserID, in.UserID) {
			existing = a
			break
		}
		if in.Email != "" && !strings.EqualFold(in.Email, "unknown@kiro.local") && strings.EqualFold(a.Email, in.Email) {
			existing = a
			break
		}
	}

	var rec storedKiroAccount
	if existing != nil {
		rec = *existing
		rec.LastUsedAt = now
		rec.RequiresReauth = false
		rec.ReauthReason = ""
	} else {
		rec = storedKiroAccount{
			ID:         "kr_" + randomHex(6),
			CreatedAt:  now,
			LastUsedAt: now,
		}
	}
	if in.Email != "" && (rec.Email == "" || strings.EqualFold(rec.Email, "unknown@kiro.local") || !strings.EqualFold(in.Email, "unknown@kiro.local")) {
		rec.Email = in.Email
	}
	if rec.Email == "" {
		rec.Email = "unknown@kiro.local"
	}
	if in.UserID != "" {
		rec.UserID = in.UserID
	}
	if in.LoginProvider != "" {
		rec.LoginProvider = in.LoginProvider
	}
	if in.AuthMethod != "" {
		rec.AuthMethod = in.AuthMethod
	}
	if in.IDCRegion != "" {
		rec.IDCRegion = in.IDCRegion
	}
	if in.IssuerURL != "" {
		rec.IssuerURL = in.IssuerURL
	}
	if in.ClientID != "" {
		rec.ClientID = in.ClientID
	}
	if in.ClientIDHash != "" {
		rec.ClientIDHash = in.ClientIDHash
	}
	if in.Scopes != "" {
		rec.Scopes = in.Scopes
	}
	if in.LoginHint != "" {
		rec.LoginHint = in.LoginHint
	}
	if in.TokenType != "" {
		rec.TokenType = in.TokenType
	}
	if in.ExpiresAt > 0 {
		rec.ExpiresAt = in.ExpiresAt
	}
	if in.Status != "" {
		rec.Status = in.Status
	}
	if in.StatusReason != "" {
		rec.StatusReason = in.StatusReason
	}
	if atSealed != "" {
		rec.AccessTokenSealed = atSealed
	}
	if rtSealed != "" {
		rec.RefreshTokenSealed = rtSealed
	}
	if csSealed != "" {
		rec.ClientSecretSealed = csSealed
	}
	if authSealed != "" {
		rec.AuthRawSealed = authSealed
	}
	if profSealed != "" {
		rec.ProfileRawSealed = profSealed
	}
	if usageSealed != "" {
		rec.UsageRawSealed = usageSealed
	}
	if in.UsageRaw != nil {
		rec.Quota = parseKiroQuota(in.UsageRaw)
	}
	r.upsertKiroLocked(rec)
	if err := r.saveStateLocked(ctx); err != nil {
		return storedKiroAccount{}, err
	}
	return rec, nil
}

// injectKiroAccountToPaths 将 Kiro 凭据写入指定的 SSO 缓存目录与 profile.json（供全局切号与隔离多开共用）。
func (r *Runtime) injectKiroAccountToPaths(ssoCacheDir, profilePath string, acc storedKiroAccount) error {
	accessTok := r.openSecret(acc.AccessTokenSealed)
	refreshTok := r.openSecret(acc.RefreshTokenSealed)
	clientSecret := r.openSecret(acc.ClientSecretSealed)
	if strings.TrimSpace(accessTok) == "" && strings.TrimSpace(refreshTok) == "" {
		return errors.New("Kiro 账号缺少可用凭据，无法切号")
	}
	if err := os.MkdirAll(ssoCacheDir, 0o700); err != nil {
		return err
	}
	hash := strings.ToLower(strings.TrimSpace(acc.ClientIDHash))
	if hash == "" && acc.IssuerURL != "" {
		hash = computeKiroClientIDHash(acc.IssuerURL)
	}

	authDoc := r.unsealJSONMap(acc.AuthRawSealed)
	if authDoc == nil {
		authDoc = map[string]any{}
	}
	authDoc["accessToken"] = accessTok
	if refreshTok != "" {
		authDoc["refreshToken"] = refreshTok
	}
	if acc.ExpiresAt > 0 {
		authDoc["expiresAt"] = time.UnixMilli(acc.ExpiresAt).UTC().Format(time.RFC3339)
	}
	if acc.AuthMethod != "" {
		authDoc["authMethod"] = acc.AuthMethod
	}
	if acc.LoginProvider != "" {
		authDoc["provider"] = acc.LoginProvider
	}
	if acc.IDCRegion != "" {
		authDoc["region"] = acc.IDCRegion
	}
	if acc.IssuerURL != "" {
		authDoc["startUrl"] = acc.IssuerURL
	}

	if strings.EqualFold(acc.AuthMethod, "IdC") && isValidKiroClientIDHash(hash) {
		authDoc["clientIdHash"] = hash
		delete(authDoc, "clientSecret")
		delete(authDoc, "clientRegistration")
		reg := map[string]any{
			"clientId":     acc.ClientID,
			"clientSecret": clientSecret,
			"expiresAt":    time.Now().Add(90 * 24 * time.Hour).UTC().Format(time.RFC3339),
		}
		if rawReg, err := json.MarshalIndent(reg, "", "  "); err == nil {
			if err := persistence.AtomicWriteFile(filepath.Join(ssoCacheDir, hash+".json"), rawReg, 0o600); err != nil {
				return err
			}
		}
	}

	rawAuth, err := json.MarshalIndent(authDoc, "", "  ")
	if err != nil {
		return err
	}
	if err := persistence.AtomicWriteFile(filepath.Join(ssoCacheDir, kiroLocalAuthFileName), rawAuth, 0o600); err != nil {
		return err
	}

	if prof := r.unsealJSONMap(acc.ProfileRawSealed); prof != nil && strings.TrimSpace(profilePath) != "" {
		if err := os.MkdirAll(filepath.Dir(profilePath), 0o700); err == nil {
			if rawProf, err := json.MarshalIndent(prof, "", "  "); err == nil {
				_ = persistence.AtomicWriteFile(profilePath, rawProf, 0o600)
			}
		}
	}
	return nil
}

// switchKiroAccount 注入 Kiro 登录态到 ~/.aws/sso/cache/kiro-auth-token.json（IdC 同步写入 <clientIdHash>.json 并剥离主文件 secret）。
func (r *Runtime) switchKiroAccount(ctx context.Context, accountID string) error {
	acc, ok := r.findKiroAccount(accountID)
	if !ok {
		return fmt.Errorf("未找到 Kiro 账号: %s", accountID)
	}

	authPath := r.kiroAuthTokenPath()
	profilePath := r.kiroProfilePath()
	backupPaths := []string{authPath, profilePath}
	hash := strings.ToLower(strings.TrimSpace(acc.ClientIDHash))
	if hash == "" && acc.IssuerURL != "" {
		hash = computeKiroClientIDHash(acc.IssuerURL)
	}
	if isValidKiroClientIDHash(hash) {
		backupPaths = append(backupPaths, filepath.Join(r.kiroSSOCacheDir(), hash+".json"))
	}
	snapID := r.captureSwitchSnapshot(PlatformKiro, backupPaths, nil)

	if err := r.injectKiroAccountToPaths(r.kiroSSOCacheDir(), profilePath, acc); err != nil {
		return err
	}

	now := time.Now().UnixMilli()
	r.mu.Lock()
	for i := range r.state.KiroAccounts {
		if r.state.KiroAccounts[i].ID == acc.ID {
			r.state.KiroAccounts[i].LastSwitchedAt = now
			r.state.KiroAccounts[i].LastUsedAt = now
			break
		}
	}
	r.state.ActiveAccountIDs[PlatformKiro] = acc.ID
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()

	r.recordSwitchHistory(ctx, SwitchHistoryEntry{
		Platform:      PlatformKiro,
		AccountID:     acc.ID,
		AccountLabel:  nonEmptyOr(acc.Email, acc.UserID),
		SnapshotID:    snapID,
		Trigger:       "manual",
		WrittenTarget: fmt.Sprintf("已写入 Kiro %s 凭据缓存", nonEmptyOr(acc.AuthMethod, "social")),
	})
	r.invalidateReconcileCache()
	return nil
}
