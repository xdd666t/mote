package workbuddy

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
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/store"
	"mote/backend/internal/feature/aihub/providers"
)

const wbAuthFileName = "workbuddy-desktop.info"

func (d *Driver) workBuddyAuthFilePath() string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(d.deps.Env.HomeDir, "Library", "Application Support", "CodeBuddyExtension", "Data", "Public", "auth", wbAuthFileName)
	case "linux":
		return filepath.Join(d.deps.Env.HomeDir, ".local", "share", "CodeBuddyExtension", "Data", "Public", "auth", wbAuthFileName)
	default:
		return filepath.Join(d.deps.Env.LocalAppDir, "CodeBuddyExtension", "Data", "Public", "auth", wbAuthFileName)
	}
}

func workBuddyLogoutMarkerPath(authFile string) string {
	return authFile + ".logged-out"
}

func (d *Driver) detectWorkBuddyLocalCredential() (bool, string) {
	authFile := d.workBuddyAuthFilePath()
	if providers.FileExistsRegular(authFile) && !providers.FileExistsRegular(workBuddyLogoutMarkerPath(authFile)) {
		return true, authFile
	}
	legacyDB := filepath.Join(d.deps.Env.AppDataDir, "WorkBuddy", "User", "globalStorage", "state.vscdb")
	if providers.FileExistsRegular(legacyDB) {
		return true, legacyDB
	}
	return false, authFile
}

func (d *Driver) importWorkBuddyFromLocal(ctx context.Context) error {
	authFile := d.workBuddyAuthFilePath()
	var secret string
	if providers.FileExistsRegular(authFile) && !providers.FileExistsRegular(workBuddyLogoutMarkerPath(authFile)) {
		raw, err := os.ReadFile(authFile)
		if err != nil {
			return fmt.Errorf("读取本机 WorkBuddy 登录文件失败: %w", err)
		}
		secret = string(raw)
	} else {
		legacy, err := readWorkBuddyLegacyStateDB(d.deps.Env.AppDataDir)
		if err != nil || strings.TrimSpace(legacy) == "" {
			return fmt.Errorf("未在本机检测到 WorkBuddy 登录态 (%s)", authFile)
		}
		secret = legacy
	}

	parsed, err := d.parseWBLocalSecret(ctx, secret)
	if err != nil {
		return err
	}
	// 尝试调用官方 /v2/plugin/accounts 补全资料（离线时保留本地字段）
	if prof, pErr := d.fetchWorkBuddyAccountsByToken(ctx, parsed.AccessToken); pErr == nil {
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

	acc, err := d.upsertWorkBuddyAccount(ctx, parsed)
	if err != nil {
		return err
	}
	d.deps.Repo.SetActiveAccount(ctx, model.PlatformWorkBuddy, acc.ID)
	_ = d.refreshWorkBuddyAccount(ctx, acc.ID)
	return nil
}

func (d *Driver) parseWBLocalSecret(ctx context.Context, secret string) (wbUpsertInput, error) {
	trimmed := strings.TrimSpace(secret)
	var parsed map[string]any
	if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil && parsed != nil {
		if containsWBEncryptedWrapper(parsed) {
			key, kErr := d.getWorkBuddyOfficialKey(ctx)
			if kErr != nil {
				return wbUpsertInput{}, kErr
			}
			if dErr := decodeWBSessionWithKey(parsed, key); dErr != nil {
				if dErr.Error() == wbKeyMismatchMsg {
					d.invalidateWorkBuddyKey()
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

		uid := providers.FirstString(parsed, "uid")
		if uid == "" {
			uid = providers.FirstString(accObj, "uid", "id")
		}
		if uid == "" {
			uid = uidFromTok
		}
		nick := providers.FirstString(parsed, "nickname", "name")
		if nick == "" {
			nick = providers.FirstString(accObj, "nickname", "label")
		}
		email := providers.FirstString(parsed, "email")
		if email == "" {
			email = providers.FirstString(accObj, "email")
		}
		if email == "" {
			email = providers.FirstString(authObj, "email")
		}
		if email == "" {
			email = model.NonEmptyOr(nick, model.NonEmptyOr(uid, "unknown"))
		}
		entID := model.NonEmptyOr(providers.FirstString(parsed, "enterpriseId", "enterprise_id"), providers.FirstString(accObj, "enterpriseId", "enterprise_id"))
		entName := model.NonEmptyOr(providers.FirstString(parsed, "enterpriseName", "enterprise_name"), providers.FirstString(accObj, "enterpriseName", "enterprise_name"))
		refreshTok := model.NonEmptyOr(providers.FirstString(parsed, "refreshToken", "refresh_token"), providers.FirstString(authObj, "refreshToken", "refresh_token"))
		tokType := model.NonEmptyOr(providers.FirstString(parsed, "tokenType", "token_type"), model.NonEmptyOr(providers.FirstString(authObj, "tokenType", "token_type"), "Bearer"))
		domain := model.NonEmptyOr(providers.FirstString(parsed, "domain"), providers.FirstString(authObj, "domain"))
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
		Email:       model.NonEmptyOr(uidFromTok, "unknown"),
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
		if tok := providers.FirstString(obj, "token", "access_token", "accessToken"); tok != "" {
			return tok
		}
		if auth, ok := obj["auth"].(map[string]any); ok {
			if tok := providers.FirstString(auth, "accessToken", "access_token"); tok != "" {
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
	if claims := providers.DecodeJWTPayload(trimmed); claims != nil {
		if sub, _ := claims["sub"].(string); strings.TrimSpace(sub) != "" {
			return strings.TrimSpace(sub), trimmed
		}
	}
	return "", trimmed
}

func (d *Driver) upsertWorkBuddyAccount(ctx context.Context, in wbUpsertInput) (model.StoredWorkBuddyAccount, error) {
	accessSealed, err := d.deps.Env.SealSecret(in.AccessToken)
	if err != nil {
		return model.StoredWorkBuddyAccount{}, err
	}
	refreshSealed, err := d.deps.Env.SealSecret(in.RefreshToken)
	if err != nil {
		return model.StoredWorkBuddyAccount{}, err
	}
	var authRawSealed, profRawSealed string
	if in.AuthRaw != nil {
		if b, mErr := json.Marshal(in.AuthRaw); mErr == nil {
			authRawSealed, _ = d.deps.Env.SealSecret(string(b))
		}
	}
	if in.ProfileRaw != nil {
		if b, mErr := json.Marshal(in.ProfileRaw); mErr == nil {
			profRawSealed, _ = d.deps.Env.SealSecret(string(b))
		}
	}

	in.EnterpriseID = strings.TrimSpace(in.EnterpriseID)
	seed := model.NonEmptyOr(in.UID, model.NonEmptyOr(in.Email, in.AccessToken))
	targetID := strings.TrimSpace(in.ReauthTargetID)
	if targetID == "" {
		targetID = model.StableID("workbuddy", seed)
	}
	now := time.Now().UnixMilli()

	d.deps.Repo.Lock()
	var existing *model.StoredWorkBuddyAccount
	for i := range d.deps.Repo.StateLocked().WorkBuddyAccounts {
		a := &d.deps.Repo.StateLocked().WorkBuddyAccounts[i]
		if a.ID == targetID ||
			(in.UID != "" && strings.EqualFold(a.UID, in.UID)) ||
			(in.Email != "" && strings.Contains(in.Email, "@") && strings.EqualFold(a.Email, in.Email)) {
			existing = a
			break
		}
	}
	var saved model.StoredWorkBuddyAccount
	if existing != nil {
		existing.Email = model.NonEmptyOr(in.Email, existing.Email)
		existing.UID = model.NonEmptyOr(in.UID, existing.UID)
		existing.Nickname = model.NonEmptyOr(in.Nickname, existing.Nickname)
		existing.EnterpriseID = model.NonEmptyOr(in.EnterpriseID, strings.TrimSpace(existing.EnterpriseID))
		existing.EnterpriseName = model.NonEmptyOr(in.EnterpriseName, existing.EnterpriseName)
		existing.Domain = model.NonEmptyOr(in.Domain, existing.Domain)
		existing.TokenType = model.NonEmptyOr(in.TokenType, existing.TokenType)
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
		saved = model.StoredWorkBuddyAccount{
			ID:                 targetID,
			Email:              model.NonEmptyOr(in.Email, model.NonEmptyOr(in.Nickname, model.NonEmptyOr(in.UID, "unknown"))),
			UID:                in.UID,
			Nickname:           in.Nickname,
			EnterpriseID:       in.EnterpriseID,
			EnterpriseName:     in.EnterpriseName,
			Domain:             in.Domain,
			TokenType:          model.NonEmptyOr(in.TokenType, "Bearer"),
			ExpiresAt:          in.ExpiresAt,
			AccessTokenSealed:  accessSealed,
			RefreshTokenSealed: refreshSealed,
			AuthRawSealed:      authRawSealed,
			ProfileRawSealed:   profRawSealed,
			CreatedAt:          now,
			LastUsedAt:         now,
		}
		store.UpsertWorkBuddyLocked(d.deps.Repo.StateLocked(), saved)
	}
	saveErr := d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()
	return saved, saveErr
}

func (d *Driver) findWorkBuddyAccount(id string) (model.StoredWorkBuddyAccount, bool) {
	d.deps.Repo.RLock()
	defer d.deps.Repo.RUnlock()
	for _, a := range d.deps.Repo.StateLocked().WorkBuddyAccounts {
		if a.ID == id {
			return a, true
		}
	}
	return model.StoredWorkBuddyAccount{}, false
}
