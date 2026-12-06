package aihub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const wbAuthFileName = "workbuddy-desktop.info"

func (r *Runtime) workBuddyAuthFilePath() string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(r.homeDir, "Library", "Application Support", "CodeBuddyExtension", "Data", "Public", "auth", wbAuthFileName)
	case "linux":
		return filepath.Join(r.homeDir, ".local", "share", "CodeBuddyExtension", "Data", "Public", "auth", wbAuthFileName)
	default:
		return filepath.Join(r.localAppDir, "CodeBuddyExtension", "Data", "Public", "auth", wbAuthFileName)
	}
}

func workBuddyLogoutMarkerPath(authFile string) string {
	return authFile + ".logged-out"
}

func (r *Runtime) detectWorkBuddyLocalCredential() (bool, string) {
	authFile := r.workBuddyAuthFilePath()
	if fileExistsRegular(authFile) && !fileExistsRegular(workBuddyLogoutMarkerPath(authFile)) {
		return true, authFile
	}
	legacyDB := filepath.Join(r.appDataDir, "WorkBuddy", "User", "globalStorage", "state.vscdb")
	if fileExistsRegular(legacyDB) {
		return true, legacyDB
	}
	return false, authFile
}

func (r *Runtime) importWorkBuddyFromLocal(ctx context.Context) error {
	authFile := r.workBuddyAuthFilePath()
	var secret string
	if fileExistsRegular(authFile) && !fileExistsRegular(workBuddyLogoutMarkerPath(authFile)) {
		raw, err := os.ReadFile(authFile)
		if err != nil {
			return fmt.Errorf("读取本机 WorkBuddy 登录文件失败: %w", err)
		}
		secret = string(raw)
	} else {
		legacy, err := readWorkBuddyLegacyStateDB(r.appDataDir)
		if err != nil || strings.TrimSpace(legacy) == "" {
			return fmt.Errorf("未在本机检测到 WorkBuddy 登录态 (%s)", authFile)
		}
		secret = legacy
	}

	parsed, err := r.parseWBLocalSecret(ctx, secret)
	if err != nil {
		return err
	}
	// 尝试调用官方 /v2/plugin/accounts 补全资料（离线时保留本地字段）
	if prof, pErr := r.fetchWorkBuddyAccountsByToken(ctx, parsed.AccessToken); pErr == nil {
		if prof.UID != "" {
			parsed.UID = prof.UID
		}
		if prof.Nickname != "" {
			parsed.Nickname = prof.Nickname
		}
		if prof.Email != "" && prof.Email != "unknown" {
			parsed.Email = prof.Email
		}
		if prof.EnterpriseID != "" {
			parsed.EnterpriseID = prof.EnterpriseID
		}
		if prof.EnterpriseName != "" {
			parsed.EnterpriseName = prof.EnterpriseName
		}
		if parsed.ProfileRaw == nil {
			parsed.ProfileRaw = prof.ProfileRaw
		}
	}

	acc, err := r.upsertWorkBuddyAccount(ctx, parsed)
	if err != nil {
		return err
	}
	r.setActiveAccount(ctx, PlatformWorkBuddy, acc.ID)
	_ = r.refreshWorkBuddyAccount(ctx, acc.ID)
	return nil
}

func (r *Runtime) parseWBLocalSecret(ctx context.Context, secret string) (wbUpsertInput, error) {
	trimmed := strings.TrimSpace(secret)
	var parsed map[string]any
	if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil && parsed != nil {
		if containsWBEncryptedWrapper(parsed) {
			key, kErr := r.getWorkBuddyOfficialKey(ctx)
			if kErr != nil {
				return wbUpsertInput{}, kErr
			}
			if dErr := decodeWBSessionWithKey(parsed, key); dErr != nil {
				if dErr.Error() == wbKeyMismatchMsg {
					r.invalidateWorkBuddyKey()
				}
				return wbUpsertInput{}, dErr
			}
		}
		rawTok := extractWBJSONAccessToken(parsed)
		if rawTok == "" {
			return wbUpsertInput{}, errors.New("WorkBuddy 登录信息缺少 accessToken")
		}
		uidFromTok, cleanTok := extractWBTokenParts(rawTok)
		accObj, _ := parsed["account"].(map[string]any)
		authObj, _ := parsed["auth"].(map[string]any)

		uid := firstString(parsed, "uid")
		if uid == "" {
			uid = firstString(accObj, "uid", "id")
		}
		if uid == "" {
			uid = uidFromTok
		}
		nick := firstString(parsed, "nickname", "name")
		if nick == "" {
			nick = firstString(accObj, "nickname", "label")
		}
		email := firstString(parsed, "email")
		if email == "" {
			email = firstString(accObj, "email")
		}
		if email == "" {
			email = firstString(authObj, "email")
		}
		if email == "" {
			email = nonEmptyOr(nick, nonEmptyOr(uid, "unknown"))
		}
		entID := nonEmptyOr(firstString(parsed, "enterpriseId", "enterprise_id"), firstString(accObj, "enterpriseId", "enterprise_id"))
		entName := nonEmptyOr(firstString(parsed, "enterpriseName", "enterprise_name"), firstString(accObj, "enterpriseName", "enterprise_name"))
		refreshTok := nonEmptyOr(firstString(parsed, "refreshToken", "refresh_token"), firstString(authObj, "refreshToken", "refresh_token"))
		tokType := nonEmptyOr(firstString(parsed, "tokenType", "token_type"), nonEmptyOr(firstString(authObj, "tokenType", "token_type"), "Bearer"))
		domain := nonEmptyOr(firstString(parsed, "domain"), firstString(authObj, "domain"))
		expAt := parseWBTokenExpiryMs(parsed)
		if expAt == 0 {
			expAt = parseWBTokenExpiryMs(authObj)
		}
		return wbUpsertInput{
			Email:          email,
			UID:            uid,
			Nickname:       nick,
			EnterpriseID:   entID,
			EnterpriseName: entName,
			AccessToken:    cleanTok,
			RefreshToken:   refreshTok,
			TokenType:      tokType,
			ExpiresAt:      expAt,
			Domain:         domain,
			AuthRaw:        parsed,
			ProfileRaw:     accObj,
		}, nil
	}

	uidFromTok, cleanTok := extractWBTokenParts(trimmed)
	if cleanTok == "" {
		return wbUpsertInput{}, errors.New("无法解析 WorkBuddy 登录凭据")
	}
	return wbUpsertInput{
		Email:       nonEmptyOr(uidFromTok, "unknown"),
		UID:         uidFromTok,
		AccessToken: cleanTok,
		TokenType:   "Bearer",
	}, nil
}

func extractWBJSONAccessToken(v any) string {
	switch obj := v.(type) {
	case string:
		return strings.TrimSpace(obj)
	case []any:
		for _, it := range obj {
			if tok := extractWBJSONAccessToken(it); tok != "" {
				return tok
			}
		}
	case map[string]any:
		if tok := firstString(obj, "token", "access_token", "accessToken"); tok != "" {
			return tok
		}
		if auth, ok := obj["auth"].(map[string]any); ok {
			if tok := firstString(auth, "accessToken", "access_token"); tok != "" {
				return tok
			}
		}
		if sess, ok := obj["session"]; ok {
			if tok := extractWBJSONAccessToken(sess); tok != "" {
				return tok
			}
		}
		if data, ok := obj["data"]; ok {
			if tok := extractWBJSONAccessToken(data); tok != "" {
				return tok
			}
		}
	}
	return ""
}

func extractWBTokenParts(raw string) (uid, token string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ""
	}
	if prefix, suffix, ok := strings.Cut(trimmed, "+"); ok {
		suffix = strings.TrimSpace(suffix)
		if suffix != "" {
			return strings.TrimSpace(prefix), suffix
		}
	}
	if claims := decodeJWTPayload(trimmed); claims != nil {
		if sub, _ := claims["sub"].(string); strings.TrimSpace(sub) != "" {
			return strings.TrimSpace(sub), trimmed
		}
	}
	return "", trimmed
}

func (r *Runtime) upsertWorkBuddyAccount(ctx context.Context, in wbUpsertInput) (storedWorkBuddyAccount, error) {
	accessSealed, err := r.sealSecret(in.AccessToken)
	if err != nil {
		return storedWorkBuddyAccount{}, err
	}
	refreshSealed, err := r.sealSecret(in.RefreshToken)
	if err != nil {
		return storedWorkBuddyAccount{}, err
	}
	var authRawSealed, profRawSealed string
	if in.AuthRaw != nil {
		if b, mErr := json.Marshal(in.AuthRaw); mErr == nil {
			authRawSealed, _ = r.sealSecret(string(b))
		}
	}
	if in.ProfileRaw != nil {
		if b, mErr := json.Marshal(in.ProfileRaw); mErr == nil {
			profRawSealed, _ = r.sealSecret(string(b))
		}
	}

	in.EnterpriseID = strings.TrimSpace(in.EnterpriseID)
	seed := nonEmptyOr(in.UID, nonEmptyOr(in.Email, in.AccessToken))
	targetID := strings.TrimSpace(in.ReauthTargetID)
	if targetID == "" {
		targetID = stableID("workbuddy", seed)
	}
	now := time.Now().UnixMilli()

	r.mu.Lock()
	var existing *storedWorkBuddyAccount
	for i := range r.state.WorkBuddyAccounts {
		a := &r.state.WorkBuddyAccounts[i]
		if a.ID == targetID ||
			(in.UID != "" && strings.EqualFold(a.UID, in.UID)) ||
			(in.Email != "" && strings.Contains(in.Email, "@") && strings.EqualFold(a.Email, in.Email)) {
			existing = a
			break
		}
	}
	var saved storedWorkBuddyAccount
	if existing != nil {
		existing.Email = nonEmptyOr(in.Email, existing.Email)
		existing.UID = nonEmptyOr(in.UID, existing.UID)
		existing.Nickname = nonEmptyOr(in.Nickname, existing.Nickname)
		existing.EnterpriseID = nonEmptyOr(in.EnterpriseID, strings.TrimSpace(existing.EnterpriseID))
		existing.EnterpriseName = nonEmptyOr(in.EnterpriseName, existing.EnterpriseName)
		existing.Domain = nonEmptyOr(in.Domain, existing.Domain)
		existing.TokenType = nonEmptyOr(in.TokenType, existing.TokenType)
		if in.ExpiresAt > 0 {
			existing.ExpiresAt = in.ExpiresAt
		}
		existing.AccessTokenSealed = accessSealed
		if in.RefreshToken != "" {
			existing.RefreshTokenSealed = refreshSealed
		}
		if authRawSealed != "" {
			existing.AuthRawSealed = authRawSealed
		}
		if profRawSealed != "" {
			existing.ProfileRawSealed = profRawSealed
		}
		existing.RequiresReauth = false
		existing.ReauthReason = ""
		existing.LastUsedAt = now
		saved = *existing
	} else {
		saved = storedWorkBuddyAccount{
			ID:                 targetID,
			Email:              nonEmptyOr(in.Email, nonEmptyOr(in.Nickname, nonEmptyOr(in.UID, "unknown"))),
			UID:                in.UID,
			Nickname:           in.Nickname,
			EnterpriseID:       in.EnterpriseID,
			EnterpriseName:     in.EnterpriseName,
			Domain:             in.Domain,
			TokenType:          nonEmptyOr(in.TokenType, "Bearer"),
			ExpiresAt:          in.ExpiresAt,
			AccessTokenSealed:  accessSealed,
			RefreshTokenSealed: refreshSealed,
			AuthRawSealed:      authRawSealed,
			ProfileRawSealed:   profRawSealed,
			CreatedAt:          now,
			LastUsedAt:         now,
		}
		r.upsertWorkBuddyLocked(saved)
	}
	saveErr := r.saveStateLocked(ctx)
	r.mu.Unlock()
	return saved, saveErr
}

func (r *Runtime) findWorkBuddyAccount(id string) (storedWorkBuddyAccount, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, a := range r.state.WorkBuddyAccounts {
		if a.ID == id {
			return a, true
		}
	}
	return storedWorkBuddyAccount{}, false
}
