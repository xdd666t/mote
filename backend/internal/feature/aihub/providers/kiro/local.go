package kiro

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
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/store"
	"mote/backend/internal/feature/aihub/providers"
)

const (
	kiroLocalAuthFileName = "kiro-auth-token.json"
	kiroLocalUsageDBKey   = "kiro.kiroAgent"
)

func (d *Driver) kiroSSOCacheDir() string {
	return filepath.Join(d.deps.Env.HomeDir, ".aws", "sso", "cache")
}

func (d *Driver) kiroAuthTokenPath() string {
	return filepath.Join(d.kiroSSOCacheDir(), kiroLocalAuthFileName)
}

func (d *Driver) kiroDataRoot() string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(d.deps.Env.HomeDir, "Library", "Application Support", "Kiro")
	case "linux":
		return filepath.Join(d.deps.Env.HomeDir, ".config", "Kiro")
	default:
		return filepath.Join(d.deps.Env.AppDataDir, "Kiro")
	}
}

func (d *Driver) kiroProfilePath() string {
	return filepath.Join(d.kiroDataRoot(), "User", "globalStorage", "kiro.kiroagent", "profile.json")
}

func (d *Driver) kiroStateDBPath() string {
	return filepath.Join(d.kiroDataRoot(), "User", "globalStorage", "state.vscdb")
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

func (d *Driver) detectKiroLocalCredential() (bool, string) {
	p := d.kiroAuthTokenPath()
	if providers.FileExistsRegular(p) {
		return true, p
	}
	return false, p
}


func (d *Driver) readKiroLocalAuth() (model.KiroUpsertInput, error) {
	authPath := d.kiroAuthTokenPath()
	raw, err := os.ReadFile(authPath)
	if err != nil {
		return model.KiroUpsertInput{}, fmt.Errorf("未在本机检测到 Kiro 登录态 (%s)", authPath)
	}
	var authRaw map[string]any
	if err := json.Unmarshal(raw, &authRaw); err != nil || authRaw == nil {
		return model.KiroUpsertInput{}, errors.New("解析 kiro-auth-token.json 失败")
	}

	var profileRaw map[string]any
	if pRaw, err := os.ReadFile(d.kiroProfilePath()); err == nil {
		_ = json.Unmarshal(pRaw, &profileRaw)
	}

	var usageRaw map[string]any
	if dbPath := d.kiroStateDBPath(); providers.FileExistsRegular(dbPath) {
		if db, err := sql.Open("sqlite", dbPath); err == nil {
			var val string
			if db.QueryRow(`SELECT value FROM ItemTable WHERE key = ?`, kiroLocalUsageDBKey).Scan(&val) == nil {
				_ = json.Unmarshal([]byte(val), &usageRaw)
			}
			_ = db.Close()
		}
	}

	// 若为 IdC 登录，补充读取 ~/.aws/sso/cache/<clientIdHash>.json 的 clientId / clientSecret
	clientIDHash := strings.ToLower(providers.FirstString(authRaw, "clientIdHash", "client_id_hash"))
	clientID := providers.FirstString(authRaw, "clientId", "client_id")
	clientSecret := providers.FirstString(authRaw, "clientSecret", "client_secret")
	if isValidKiroClientIDHash(clientIDHash) {
		regPath := filepath.Join(d.kiroSSOCacheDir(), clientIDHash+".json")
		if regBytes, err := os.ReadFile(regPath); err == nil {
			var reg map[string]any
			if json.Unmarshal(regBytes, &reg) == nil && reg != nil {
				if clientID == "" {
					clientID = providers.FirstString(reg, "clientId", "client_id")
				}
				if clientSecret == "" {
					clientSecret = providers.FirstString(reg, "clientSecret", "client_secret")
				}
				authRaw["clientRegistration"] = reg
			}
		}
	}

	accessTok := providers.FirstString(authRaw, "accessToken", "access_token", "token")
	refreshTok := providers.FirstString(authRaw, "refreshToken", "refresh_token")
	if accessTok == "" && refreshTok == "" {
		return model.KiroUpsertInput{}, errors.New("KIRO_IMPORT_MISSING_CREDENTIALS")
	}

	authMethod := providers.FirstString(authRaw, "authMethod", "auth_method")
	if authMethod == "" {
		if clientIDHash != "" || providers.FirstString(authRaw, "startUrl", "issuerUrl") != "" {
			authMethod = "IdC"
		} else {
			authMethod = "social"
		}
	}
	provider := model.NonEmptyOr(providers.FirstString(authRaw, "provider", "loginProvider"), providers.FirstString(profileRaw, "provider", "loginProvider", "name"))
	if provider == "" && authMethod == "IdC" {
		provider = "BuilderId"
	}
	email := model.NonEmptyOr(
		providers.ExtractNestedString(usageRaw, []string{"userInfo", "email"}, []string{"email"}),
		model.NonEmptyOr(providers.FirstString(profileRaw, "email", "primaryEmail"), providers.FirstString(authRaw, "email", "userEmail", "loginHint")),
	)
	if email == "" {
		if claims := providers.DecodeJWTPayload(accessTok); claims != nil {
			email = providers.FirstString(claims, "email", "preferred_username")
		}
	}
	if email == "" {
		email = "unknown@kiro.local"
	}
	userID := model.NonEmptyOr(
		providers.ExtractNestedString(usageRaw, []string{"userInfo", "userId"}, []string{"userId"}),
		model.NonEmptyOr(providers.FirstString(profileRaw, "userId", "id", "arn"), providers.FirstString(authRaw, "userId", "sub", "profileArn")),
	)
	return model.KiroUpsertInput{
		Email:         strings.ToLower(strings.TrimSpace(email)),
		UserID:        userID,
		LoginProvider: provider,
		AuthMethod:    authMethod,
		IDCRegion:     model.NonEmptyOr(providers.FirstString(authRaw, "region", "idcRegion"), "us-east-1"),
		IssuerURL:     providers.FirstString(authRaw, "startUrl", "issuerUrl", "issuer_url"),
		ClientID:      clientID,
		ClientIDHash:  clientIDHash,
		Scopes:        providers.FirstString(authRaw, "scopes"),
		LoginHint:     providers.FirstString(authRaw, "loginHint", "login_hint"),
		TokenType:     model.NonEmptyOr(providers.FirstString(authRaw, "tokenType", "token_type"), "Bearer"),
		ExpiresAt:     providers.ParseTimestampMs(authRaw["expiresAt"]),
		AccessToken:   accessTok,
		RefreshToken:  refreshTok,
		ClientSecret:  clientSecret,
		AuthRaw:       authRaw,
		ProfileRaw:    profileRaw,
		UsageRaw:      usageRaw,
	}, nil
}

func (d *Driver) importKiroFromLocal(ctx context.Context) error {
	in, err := d.readKiroLocalAuth()
	if err != nil {
		return err
	}
	acc, err := d.upsertKiroAccount(ctx, in)
	if err != nil {
		return err
	}
	d.deps.Repo.SetActiveAccount(ctx, model.PlatformKiro, acc.ID)
	_ = d.refreshKiroAccount(ctx, acc.ID)
	d.deps.Host.InvalidateReconcileCache()
	return nil
}

func (d *Driver) importKiroTokens(ctx context.Context, text string) (int, int, error) {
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
			if _, isNew, err := d.deps.Host.ImportEntryLocal(ctx, model.PlatformKiro, m, ""); err == nil {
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
		acc, err := d.upsertKiroAccount(ctx, model.KiroUpsertInput{
			Email:        "unknown@kiro.local",
			AuthMethod:   "social",
			RefreshToken: tok,
		})
		if err == nil {
			added++
			_ = d.refreshKiroAccount(ctx, acc.ID)
		}
	}
	if added == 0 {
		return 0, 0, errors.New("未识别到有效的 Kiro Token")
	}
	return added, 0, nil
}

func (d *Driver) upsertKiroAccount(ctx context.Context, in model.KiroUpsertInput) (model.StoredKiroAccount, error) {
	now := time.Now().UnixMilli()
	sealJSON := func(v any) (string, error) {
		if v == nil {
			return "", nil
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return "", err
		}
		return d.deps.Env.SealSecret(string(raw))
	}
	atSealed, err := d.deps.Env.SealSecret(strings.TrimSpace(in.AccessToken))
	if err != nil {
		return model.StoredKiroAccount{}, err
	}
	rtSealed, err := d.deps.Env.SealSecret(strings.TrimSpace(in.RefreshToken))
	if err != nil {
		return model.StoredKiroAccount{}, err
	}
	csSealed, err := d.deps.Env.SealSecret(strings.TrimSpace(in.ClientSecret))
	if err != nil {
		return model.StoredKiroAccount{}, err
	}
	authSealed, err := sealJSON(in.AuthRaw)
	if err != nil {
		return model.StoredKiroAccount{}, err
	}
	profSealed, err := sealJSON(in.ProfileRaw)
	if err != nil {
		return model.StoredKiroAccount{}, err
	}
	usageSealed, err := sealJSON(in.UsageRaw)
	if err != nil {
		return model.StoredKiroAccount{}, err
	}

	d.deps.Repo.Lock()
	defer d.deps.Repo.Unlock()

	var existing *model.StoredKiroAccount
	for i := range d.deps.Repo.StateLocked().KiroAccounts {
		a := &d.deps.Repo.StateLocked().KiroAccounts[i]
		if in.UserID != "" && a.UserID != "" && strings.EqualFold(a.UserID, in.UserID) {
			existing = a
			break
		}
		if in.Email != "" && !strings.EqualFold(in.Email, "unknown@kiro.local") && strings.EqualFold(a.Email, in.Email) {
			existing = a
			break
		}
	}

	var rec model.StoredKiroAccount
	if existing != nil {
		rec = *existing
		rec.LastUsedAt = now
		rec.RequiresReauth = false
		rec.ReauthReason = ""
	} else {
		rec = model.StoredKiroAccount{
			ID:         "kr_" + model.RandomHex(6),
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
	store.UpsertKiroLocked(d.deps.Repo.StateLocked(), rec)
	if err := d.deps.Repo.SaveLocked(ctx); err != nil {
		return model.StoredKiroAccount{}, err
	}
	return rec, nil
}

// injectKiroAccountToPaths 将 Kiro 凭据写入指定的 SSO 缓存目录与 profile.json（供全局切号与隔离多开共用）。
func (d *Driver) injectKiroAccountToPaths(ssoCacheDir, profilePath string, acc model.StoredKiroAccount) error {
	accessTok := d.deps.Env.OpenSecret(acc.AccessTokenSealed)
	refreshTok := d.deps.Env.OpenSecret(acc.RefreshTokenSealed)
	clientSecret := d.deps.Env.OpenSecret(acc.ClientSecretSealed)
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

	authDoc := providers.UnsealJSONMap(d.deps.Env, acc.AuthRawSealed)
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

	if prof := providers.UnsealJSONMap(d.deps.Env, acc.ProfileRawSealed); prof != nil && strings.TrimSpace(profilePath) != "" {
		if err := os.MkdirAll(filepath.Dir(profilePath), 0o700); err == nil {
			if rawProf, err := json.MarshalIndent(prof, "", "  "); err == nil {
				_ = persistence.AtomicWriteFile(profilePath, rawProf, 0o600)
			}
		}
	}
	return nil
}

// switchKiroAccount 注入 Kiro 登录态到 ~/.aws/sso/cache/kiro-auth-token.json（IdC 同步写入 <clientIdHash>.json 并剥离主文件 secret）。
func (d *Driver) switchKiroAccount(ctx context.Context, accountID string) error {
	acc, ok := d.deps.Repo.FindKiroAccount(accountID)
	if !ok {
		return fmt.Errorf("未找到 Kiro 账号: %s", accountID)
	}

	authPath := d.kiroAuthTokenPath()
	profilePath := d.kiroProfilePath()
	backupPaths := []string{authPath, profilePath}
	hash := strings.ToLower(strings.TrimSpace(acc.ClientIDHash))
	if hash == "" && acc.IssuerURL != "" {
		hash = computeKiroClientIDHash(acc.IssuerURL)
	}
	if isValidKiroClientIDHash(hash) {
		backupPaths = append(backupPaths, filepath.Join(d.kiroSSOCacheDir(), hash+".json"))
	}
	snapID := d.deps.Host.CaptureSwitchSnapshot(model.PlatformKiro, backupPaths, nil)

	if err := d.injectKiroAccountToPaths(d.kiroSSOCacheDir(), profilePath, acc); err != nil {
		return err
	}

	now := time.Now().UnixMilli()
	d.deps.Repo.Lock()
	for i := range d.deps.Repo.StateLocked().KiroAccounts {
		if d.deps.Repo.StateLocked().KiroAccounts[i].ID == acc.ID {
			d.deps.Repo.StateLocked().KiroAccounts[i].LastSwitchedAt = now
			d.deps.Repo.StateLocked().KiroAccounts[i].LastUsedAt = now
			break
		}
	}
	d.deps.Repo.StateLocked().ActiveAccountIDs[model.PlatformKiro] = acc.ID
	_ = d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()

	d.deps.Host.RecordSwitchHistory(ctx, model.SwitchHistoryEntry{
		Platform:      model.PlatformKiro,
		AccountID:     acc.ID,
		AccountLabel:  model.NonEmptyOr(acc.Email, acc.UserID),
		SnapshotID:    snapID,
		Trigger:       "manual",
		WrittenTarget: fmt.Sprintf("已写入 Kiro %s 凭据缓存", model.NonEmptyOr(acc.AuthMethod, "social")),
	})
	d.deps.Host.InvalidateReconcileCache()
	return nil
}
