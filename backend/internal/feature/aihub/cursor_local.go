package aihub

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const (
	cursorKeyAccessToken        = "cursorAuth/accessToken"
	cursorKeyRefreshToken       = "cursorAuth/refreshToken"
	cursorKeyCachedEmail        = "cursorAuth/cachedEmail"
	cursorKeyMembershipType     = "cursorAuth/stripeMembershipType"
	cursorKeyMembershipAuthID   = "cursorAuth/stripeMembershipAuthId"
	cursorKeySubscriptionStatus = "cursorAuth/stripeSubscriptionStatus"
	cursorKeyStripeCustomerID   = "cursorAuth/stripeCustomerId"
	cursorKeySignUpType         = "cursorAuth/cachedSignUpType"
	cursorKeyScopedProfile      = "cursorAuth/cachedScopedProfile"
	cursorKeyCachedTeam         = "cursorAuth/cachedTeam"
)

var cursorSwitchDeleteKeys = []string{
	cursorKeyRefreshToken,
	cursorKeyMembershipType,
	cursorKeyMembershipAuthID,
	cursorKeySubscriptionStatus,
	cursorKeyStripeCustomerID,
	cursorKeySignUpType,
	cursorKeyScopedProfile,
	cursorKeyCachedTeam,
}

func (r *Runtime) cursorDataRoot() string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(r.homeDir, "Library", "Application Support", "Cursor")
	case "linux":
		return filepath.Join(r.homeDir, ".config", "Cursor")
	default:
		return filepath.Join(r.appDataDir, "Cursor")
	}
}

func (r *Runtime) cursorStateDBPath() string {
	return filepath.Join(r.cursorDataRoot(), "User", "globalStorage", "state.vscdb")
}

func (r *Runtime) detectCursorLocalCredential() (bool, string) {
	p := r.cursorStateDBPath()
	if !fileExistsRegular(p) {
		return false, p
	}
	if in, err := r.readCursorLocalAuth(); err == nil && in.AccessToken != "" {
		return true, p
	}
	return false, p
}

// normalizeCursorAccessToken 兼容 WorkosCursorSessionToken Cookie、user_xxx::<jwt> 与裸 JWT。
func normalizeCursorAccessToken(raw string) (string, string) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", ""
	}
	if strings.Contains(s, "WorkosCursorSessionToken=") {
		for _, part := range strings.Split(s, ";") {
			p := strings.TrimSpace(part)
			if strings.HasPrefix(p, "WorkosCursorSessionToken=") {
				s = strings.TrimPrefix(p, "WorkosCursorSessionToken=")
				break
			}
		}
	}
	if dec, err := url.QueryUnescape(s); err == nil && strings.Contains(dec, "::") {
		s = dec
	}
	if idx := strings.Index(s, "::"); idx > 0 {
		return strings.TrimSpace(s[idx+2:]), strings.TrimSpace(s[:idx])
	}
	return s, ""
}

func extractCursorAuthIDFromJWT(token string) string {
	claims := decodeJWTPayload(token)
	if claims == nil {
		return ""
	}
	return firstString(claims, "sub")
}

func extractCursorUserIDFromJWT(token string) string {
	sub := extractCursorAuthIDFromJWT(token)
	if sub == "" {
		return ""
	}
	if idx := strings.LastIndex(sub, "|"); idx >= 0 && idx+1 < len(sub) {
		return sub[idx+1:]
	}
	return sub
}

type cursorUpsertInput struct {
	Email              string
	AuthID             string
	Name               string
	MembershipType     string
	SubscriptionStatus string
	SignUpType         string
	IsEnterprise       bool
	IsTeamMember       bool
	Status             string
	StatusReason       string
	AccessToken        string
	RefreshToken       string
	AuthRaw            map[string]any
	UsageRaw           map[string]any
	SandUsage          *CursorSandUsage
}

func (r *Runtime) readCursorLocalAuth() (cursorUpsertInput, error) {
	dbPath := r.cursorStateDBPath()
	if !fileExistsRegular(dbPath) {
		return cursorUpsertInput{}, fmt.Errorf("未在本机检测到 Cursor state.vscdb (%s)", dbPath)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return cursorUpsertInput{}, err
	}
	defer db.Close()

	rows, err := db.Query(`SELECT key, value FROM ItemTable WHERE key IN (
		'cursorAuth/accessToken','cursorAuth/refreshToken','cursorAuth/cachedEmail',
		'cursorAuth/stripeMembershipType','cursorAuth/stripeSubscriptionStatus',
		'cursorAuth/cachedSignUpType','cursorAuth/stripeMembershipAuthId'
	)`)
	if err != nil {
		return cursorUpsertInput{}, err
	}
	defer rows.Close()

	kv := map[string]string{}
	for rows.Next() {
		var k, v string
		if rows.Scan(&k, &v) == nil {
			kv[k] = strings.TrimSpace(v)
		}
	}
	accessTok, _ := normalizeCursorAccessToken(kv[cursorKeyAccessToken])
	if accessTok == "" {
		return cursorUpsertInput{}, errors.New("Cursor state.vscdb 未包含有效 accessToken")
	}
	authID := nonEmptyOr(kv[cursorKeyMembershipAuthID], extractCursorAuthIDFromJWT(accessTok))
	email := strings.ToLower(kv[cursorKeyCachedEmail])
	if email == "" {
		if claims := decodeJWTPayload(accessTok); claims != nil {
			email = strings.ToLower(firstString(claims, "email"))
		}
	}
	return cursorUpsertInput{
		Email:              nonEmptyOr(email, "unknown@cursor.local"),
		AuthID:             authID,
		MembershipType:     kv[cursorKeyMembershipType],
		SubscriptionStatus: kv[cursorKeySubscriptionStatus],
		SignUpType:         kv[cursorKeySignUpType],
		AccessToken:        accessTok,
		RefreshToken:       kv[cursorKeyRefreshToken],
		AuthRaw: map[string]any{
			"accessToken":  accessTok,
			"refreshToken": kv[cursorKeyRefreshToken],
			"authId":       authID,
		},
	}, nil
}

func (r *Runtime) importCursorFromLocal(ctx context.Context) error {
	in, err := r.readCursorLocalAuth()
	if err != nil {
		return err
	}
	acc, err := r.upsertCursorAccount(ctx, in)
	if err != nil {
		return err
	}
	r.setActiveAccount(ctx, PlatformCursor, acc.ID)
	_ = r.refreshCursorAccount(ctx, acc.ID)
	r.invalidateReconcileCache()
	return nil
}

func (r *Runtime) importCursorTokens(ctx context.Context, text string) (int, int, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return 0, 0, errors.New("请输入 Cursor Session Token 或导出 JSON")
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
			if _, isNew, err := r.importCursorEntryLocal(ctx, m); err == nil {
				if isNew {
					added++
				} else {
					updated++
				}
			}
		}
		if added+updated == 0 {
			return 0, 0, errors.New("JSON 中未解析到有效的 Cursor 凭据")
		}
		return added, updated, nil
	}
	added := 0
	for _, line := range strings.Split(trimmed, "\n") {
		tok, uid := normalizeCursorAccessToken(line)
		if tok == "" || strings.HasPrefix(tok, "#") {
			continue
		}
		authID := nonEmptyOr(extractCursorAuthIDFromJWT(tok), uid)
		acc, err := r.upsertCursorAccount(ctx, cursorUpsertInput{
			Email:       "unknown@cursor.local",
			AuthID:      authID,
			AccessToken: tok,
		})
		if err == nil {
			added++
			_ = r.refreshCursorAccount(ctx, acc.ID)
		}
	}
	if added == 0 {
		return 0, 0, errors.New("未识别到有效的 Cursor Token")
	}
	return added, 0, nil
}

func (r *Runtime) upsertCursorAccount(ctx context.Context, in cursorUpsertInput) (storedCursorAccount, error) {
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
		return storedCursorAccount{}, err
	}
	rtSealed, err := r.sealSecret(strings.TrimSpace(in.RefreshToken))
	if err != nil {
		return storedCursorAccount{}, err
	}
	authSealed, err := sealJSON(in.AuthRaw)
	if err != nil {
		return storedCursorAccount{}, err
	}
	usageSealed, err := sealJSON(in.UsageRaw)
	if err != nil {
		return storedCursorAccount{}, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	var existing *storedCursorAccount
	for i := range r.state.CursorAccounts {
		a := &r.state.CursorAccounts[i]
		if in.AuthID != "" && a.AuthID != "" && strings.EqualFold(a.AuthID, in.AuthID) {
			existing = a
			break
		}
		if in.Email != "" && !strings.EqualFold(in.Email, "unknown@cursor.local") && strings.EqualFold(a.Email, in.Email) {
			existing = a
			break
		}
	}

	var rec storedCursorAccount
	if existing != nil {
		rec = *existing
		rec.LastUsedAt = now
		rec.RequiresReauth = false
		rec.ReauthReason = ""
	} else {
		rec = storedCursorAccount{
			ID:         "cur_" + randomHex(6),
			CreatedAt:  now,
			LastUsedAt: now,
		}
	}
	if in.Email != "" && (rec.Email == "" || strings.EqualFold(rec.Email, "unknown@cursor.local") || !strings.EqualFold(in.Email, "unknown@cursor.local")) {
		rec.Email = in.Email
	}
	if rec.Email == "" {
		rec.Email = "unknown@cursor.local"
	}
	if in.AuthID != "" {
		rec.AuthID = in.AuthID
	}
	if in.Name != "" {
		rec.Name = in.Name
	}
	if in.MembershipType != "" {
		rec.MembershipType = in.MembershipType
	}
	if in.SubscriptionStatus != "" {
		rec.SubscriptionStatus = in.SubscriptionStatus
	}
	if in.SignUpType != "" {
		rec.SignUpType = in.SignUpType
	}
	if in.IsEnterprise {
		rec.IsEnterprise = true
	}
	if in.IsTeamMember {
		rec.IsTeamMember = true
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
	if authSealed != "" {
		rec.AuthRawSealed = authSealed
	}
	if usageSealed != "" {
		rec.UsageRawSealed = usageSealed
	}
	if in.SandUsage != nil {
		cp := *in.SandUsage
		rec.SandUsage = &cp
	}
	if in.UsageRaw != nil {
		rec.Quota = parseCursorQuota(rec.MembershipType, rec.IsEnterprise, in.UsageRaw, rec.SandUsage)
	}
	r.upsertCursorLocked(rec)
	if err := r.saveStateLocked(ctx); err != nil {
		return storedCursorAccount{}, err
	}
	return rec, nil
}

// injectCursorStateDB 将目标 Cursor 账号凭据单事务写入指定 state.vscdb（供全局切号与隔离多开共用）。
func (r *Runtime) injectCursorStateDB(dbPath string, acc storedCursorAccount) error {
	accessTok := r.openSecret(acc.AccessTokenSealed)
	if strings.TrimSpace(accessTok) == "" {
		return errors.New("Cursor 账号缺少 accessToken，无法切号")
	}
	refreshTok := r.openSecret(acc.RefreshTokenSealed)
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return err
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	_, _ = db.Exec(`PRAGMA busy_timeout = 3000`)
	_, _ = db.Exec(`CREATE TABLE IF NOT EXISTS ItemTable (key TEXT UNIQUE ON CONFLICT REPLACE, value BLOB)`)
	if _, err := db.Exec(`BEGIN IMMEDIATE`); err != nil {
		return fmt.Errorf("开启 Cursor SQLite 事务失败: %w", err)
	}
	rollback := func(e error) error {
		_, _ = db.Exec(`ROLLBACK`)
		return e
	}
	for _, k := range cursorSwitchDeleteKeys {
		if _, err := db.Exec(`DELETE FROM ItemTable WHERE key = ?`, k); err != nil {
			return rollback(err)
		}
	}
	upsert := func(k, v string) error {
		_, e := db.Exec(`INSERT OR REPLACE INTO ItemTable (key, value) VALUES (?, ?)`, k, v)
		return e
	}
	for _, pair := range [][2]string{
		{cursorKeyAccessToken, accessTok},
		{cursorKeyCachedEmail, acc.Email},
		{"cursor.accessToken", accessTok},
		{"cursor.email", acc.Email},
	} {
		if err := upsert(pair[0], pair[1]); err != nil {
			return rollback(err)
		}
	}
	for _, pair := range [][2]string{
		{cursorKeyRefreshToken, refreshTok},
		{cursorKeyMembershipType, acc.MembershipType},
		{cursorKeySubscriptionStatus, acc.SubscriptionStatus},
		{cursorKeySignUpType, acc.SignUpType},
	} {
		if strings.TrimSpace(pair[1]) != "" {
			if err := upsert(pair[0], pair[1]); err != nil {
				return rollback(err)
			}
		}
	}
	if strings.TrimSpace(acc.MembershipType) != "" {
		if authID := nonEmptyOr(extractCursorAuthIDFromJWT(accessTok), acc.AuthID); authID != "" {
			if err := upsert(cursorKeyMembershipAuthID, authID); err != nil {
				return rollback(err)
			}
		}
	}
	if _, err := db.Exec(`COMMIT`); err != nil {
		return rollback(err)
	}
	return nil
}

// switchCursorAccount 严格对齐 cursor_auth_write.rs：在单一 BEGIN IMMEDIATE 事务中先删 8 项旧键再写入新会话。
func (r *Runtime) switchCursorAccount(ctx context.Context, accountID string) error {
	acc, ok := r.findCursorAccount(accountID)
	if !ok {
		return fmt.Errorf("未找到 Cursor 账号: %s", accountID)
	}
	dbPath := r.cursorStateDBPath()
	snapID := r.captureSwitchSnapshot(PlatformCursor, []string{dbPath}, nil)
	if err := r.injectCursorStateDB(dbPath, acc); err != nil {
		return err
	}

	now := time.Now().UnixMilli()
	r.mu.Lock()
	for i := range r.state.CursorAccounts {
		if r.state.CursorAccounts[i].ID == acc.ID {
			r.state.CursorAccounts[i].LastSwitchedAt = now
			r.state.CursorAccounts[i].LastUsedAt = now
			break
		}
	}
	r.state.ActiveAccountIDs[PlatformCursor] = acc.ID
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()

	r.recordSwitchHistory(ctx, SwitchHistoryEntry{
		Platform:      PlatformCursor,
		AccountID:     acc.ID,
		AccountLabel:  nonEmptyOr(acc.Email, acc.Name),
		SnapshotID:    snapID,
		Trigger:       "manual",
		WrittenTarget: "已单事务写入 Cursor state.vscdb",
	})
	r.invalidateReconcileCache()
	return nil
}
