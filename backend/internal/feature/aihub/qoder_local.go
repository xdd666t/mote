package aihub

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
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
	"mote/backend/internal/core/platform"
)

const (
	qoderDesktopAuthFile = "auth.v1.dat"
	qoderCLIUserFile     = "user"
	qoderCLIMachineFile  = "machine_id"

	qoderIDEKeyUserInfo        = "secret://aicoding.auth.userInfo"
	qoderIDEKeyUserPlan        = "secret://aicoding.auth.userPlan"
	qoderIDEKeyCreditUsage     = "secret://aicoding.auth.creditUsage"
	qoderIDEKeyEnterpriseUsage = "secret://aicoding.auth.enterpriseUsage"
)

var qoderDesktopOverlayFiles = []string{
	"auth-profile-overlays.v1.dat",
	"channel-activation.v1.json",
}

func qoderLoadElectronKey(dataRoot string) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Join(dataRoot, "Local State"))
	if err != nil {
		return nil, fmt.Errorf("读取 Qoder Local State 失败: %w", err)
	}
	var doc struct {
		OSCrypt struct {
			EncryptedKey string `json:"encrypted_key"`
		} `json:"os_crypt"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || doc.OSCrypt.EncryptedKey == "" {
		return nil, errors.New("Qoder Local State 缺少 os_crypt.encrypted_key")
	}
	blob, err := base64.StdEncoding.DecodeString(doc.OSCrypt.EncryptedKey)
	if err != nil || len(blob) < 6 || string(blob[:5]) != "DPAPI" {
		return nil, errors.New("Qoder Local State 密钥前缀不是 DPAPI")
	}
	key, err := platform.DPAPIUnprotect(blob[5:])
	if err != nil {
		return nil, err
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("Qoder AES 密钥长度异常: %d", len(key))
	}
	return key, nil
}

func qoderEncryptV10WithKey(aesKey, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, 12)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	ct := gcm.Seal(nil, nonce, plaintext, nil)
	out := make([]byte, 0, 3+len(nonce)+len(ct))
	out = append(out, []byte("v10")...)
	out = append(out, nonce...)
	out = append(out, ct...)
	// 强制回读校验，防止写出损坏密文
	dec, err := qoderDecryptV10WithKey(aesKey, out)
	if err != nil || !bytes.Equal(dec, plaintext) {
		return nil, errors.New("QODER_NATIVE_ROUNDTRIP_FAILED")
	}
	return out, nil
}

func qoderDecryptV10WithKey(aesKey, encrypted []byte) ([]byte, error) {
	if len(encrypted) < 31 || string(encrypted[:3]) != "v10" {
		return nil, errors.New("不是有效的 Qoder v10 加密数据")
	}
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, encrypted[3:15], encrypted[15:], nil)
}

func qoderDecryptCLIBytes(cliDir string, raw []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, errors.New("Qoder CLI 凭据文件为空")
	}
	if trimmed[0] == '{' {
		return trimmed, nil
	}
	midBytes, err := os.ReadFile(filepath.Join(cliDir, qoderCLIMachineFile))
	if err != nil {
		return nil, fmt.Errorf("读取 Qoder CLI machine_id 失败: %w", err)
	}
	mid := strings.TrimSpace(string(midBytes))
	if len(mid) < 16 {
		return nil, errors.New("QODER_NATIVE_MACHINE_ID_INVALID")
	}
	key := []byte(mid[:16])
	ct, err := base64.StdEncoding.DecodeString(string(trimmed))
	if err != nil || len(ct) == 0 || len(ct)%aes.BlockSize != 0 {
		return nil, errors.New("QODER_NATIVE_ENVELOPE_INVALID")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	plain := make([]byte, len(ct))
	cipher.NewCBCDecrypter(block, key).CryptBlocks(plain, ct)
	unpadded, ok := pkcs7Unpad(plain, aes.BlockSize)
	if !ok {
		return nil, errors.New("QODER_NATIVE_DECRYPT_FAILED")
	}
	return unpadded, nil
}

func qoderEncryptCLIBytes(cliDir string, plaintext []byte) ([]byte, error) {
	if err := os.MkdirAll(cliDir, 0o700); err != nil {
		return nil, err
	}
	midPath := filepath.Join(cliDir, qoderCLIMachineFile)
	midBytes, err := os.ReadFile(midPath)
	if err != nil {
		newMid := randomUUIDv4()
		if wErr := persistence.AtomicWriteFile(midPath, []byte(newMid), 0o600); wErr != nil {
			return nil, wErr
		}
		midBytes = []byte(newMid)
	}
	mid := strings.TrimSpace(string(midBytes))
	if len(mid) < 16 {
		return nil, errors.New("QODER_NATIVE_MACHINE_ID_INVALID")
	}
	key := []byte(mid[:16])
	padded := pkcs7Pad(plaintext, aes.BlockSize)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	ct := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, key).CryptBlocks(ct, padded)
	encoded := []byte(base64.StdEncoding.EncodeToString(ct))
	// 写前回读校验
	if dec, dErr := qoderDecryptCLIBytes(cliDir, encoded); dErr != nil || !bytes.Equal(dec, plaintext) {
		return nil, errors.New("QODER_NATIVE_ROUNDTRIP_FAILED")
	}
	return encoded, nil
}

type qoderUpsertInput struct {
	Email               string
	UserID              string
	DisplayName         string
	Channel             string
	PlanType            string
	VerifiedOpenAPIHost string
	ExpiresAt           int64
	AccessToken         string
	RefreshToken        string
	UserInfoRaw         map[string]any
	UserPlanRaw         map[string]any
	CreditUsageRaw      map[string]any
}

func qoderFromClientProfile(profile map[string]any, channel string) (qoderUpsertInput, error) {
	spec := qoderSpecForChannel(channel)
	tok := firstString(profile, "token", "accessToken", "access_token", "security_oauth_token", "securityOauthToken")
	if tok == "" {
		return qoderUpsertInput{}, errors.New("QODER_NATIVE_TOKEN_MISSING")
	}
	userObj, _ := profile["user"].(map[string]any)
	if err := validateQoderChannelMarker(userObj, profile, spec.Channel); err != nil {
		return qoderUpsertInput{}, err
	}
	uid := nonEmptyOr(firstString(userObj, "id", "user_id"), firstString(profile, "uid", "user_id", "id"))
	email := nonEmptyOr(firstString(userObj, "email"), firstString(profile, "email"))
	if email == "" {
		email = "unknown@qoder.local"
	}
	name := nonEmptyOr(firstString(userObj, "name", "nickname"), firstString(profile, "name", "nickname"))
	refreshTok := firstString(profile, "refreshToken", "refresh_token")
	expiresAt := parseQoderMillis(profile["expiresAt"])
	if expiresAt == 0 {
		expiresAt = parseQoderMillis(profile["expires_at"])
	}
	if expiresAt == 0 {
		expiresAt = parseQoderMillis(profile["expire_time"])
	}
	if expiresAt == 0 {
		expiresAt = parseQoderMillis(profile["expireTime"])
	}

	info := map[string]any{
		"id":           uid,
		"email":        email,
		"name":         name,
		"token":        tok,
		"login_source": spec.Marker,
	}
	if refreshTok != "" {
		info["refreshToken"] = refreshTok
	}
	if expiresAt > 0 {
		info["expireTime"] = fmt.Sprintf("%d", expiresAt)
	}
	if userObj != nil {
		info["cockpit_native_user"] = userObj
	}
	return qoderUpsertInput{
		Email:        strings.ToLower(strings.TrimSpace(email)),
		UserID:       uid,
		DisplayName:  name,
		Channel:      spec.Channel,
		ExpiresAt:    expiresAt,
		AccessToken:  tok,
		RefreshToken: refreshTok,
		UserInfoRaw:  info,
	}, nil
}

func (r *Runtime) detectQoderLocalCredential(ch string) (bool, string) {
	spec := qoderSpecForChannel(ch)
	deskFile := filepath.Join(r.qoderDesktopDir(spec.Channel), qoderDesktopAuthFile)
	if fileExistsRegular(deskFile) {
		return true, deskFile
	}
	cliFile := filepath.Join(r.qoderCLIDir(spec.Channel), qoderCLIUserFile)
	if fileExistsRegular(cliFile) {
		return true, cliFile
	}
	if spec.SupportsIDE {
		dbPath := r.qoderIDEStateDBPath()
		if fileExistsRegular(dbPath) {
			return true, dbPath
		}
	}
	return false, deskFile
}

func (r *Runtime) detectAnyQoderLocalCredential() (bool, string, string) {
	for _, ch := range allQoderChannels {
		if ok, p := r.detectQoderLocalCredential(ch); ok {
			return true, p, ch
		}
	}
	return false, filepath.Join(r.qoderDesktopDir(QoderChannelCN), qoderDesktopAuthFile), QoderChannelCN
}

func (r *Runtime) readQoderLocalForChannel(ch string) (qoderUpsertInput, error) {
	spec := qoderSpecForChannel(ch)
	// 1. Desktop auth.v1.dat
	deskDir := r.qoderDesktopDir(spec.Channel)
	deskFile := filepath.Join(deskDir, qoderDesktopAuthFile)
	if raw, err := os.ReadFile(deskFile); err == nil && len(raw) > 0 {
		if plain, dErr := platform.DecryptElectronSafeStorage(deskDir, raw); dErr == nil {
			var obj map[string]any
			if json.Unmarshal(plain, &obj) == nil && obj != nil {
				if in, pErr := qoderFromClientProfile(obj, spec.Channel); pErr == nil {
					return in, nil
				}
			}
		}
	}
	// 2. CLI .auth/user
	cliDir := r.qoderCLIDir(spec.Channel)
	cliFile := filepath.Join(cliDir, qoderCLIUserFile)
	if raw, err := os.ReadFile(cliFile); err == nil && len(raw) > 0 {
		if plain, dErr := qoderDecryptCLIBytes(cliDir, raw); dErr == nil {
			var obj map[string]any
			if json.Unmarshal(plain, &obj) == nil && obj != nil {
				if in, pErr := qoderFromClientProfile(obj, spec.Channel); pErr == nil {
					return in, nil
				}
			}
		}
	}
	// 3. Global IDE state.vscdb（仅国际版支持）
	if spec.SupportsIDE {
		if in, err := r.readQoderGlobalIDEStateDB(); err == nil {
			return in, nil
		}
	}
	return qoderUpsertInput{}, fmt.Errorf("未在本机检测到 %s 登录态", spec.DisplayName)
}

func (r *Runtime) readQoderGlobalIDEStateDB() (qoderUpsertInput, error) {
	dbPath := r.qoderIDEStateDBPath()
	if !fileExistsRegular(dbPath) {
		return qoderUpsertInput{}, errors.New("Qoder IDE state.vscdb 不存在")
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return qoderUpsertInput{}, err
	}
	defer db.Close()

	ideRoot := r.qoderIDEDataRoot()
	readSecretJSON := func(key string) map[string]any {
		var val string
		if err := db.QueryRow(`SELECT value FROM ItemTable WHERE key = ?`, key).Scan(&val); err != nil {
			return nil
		}
		var m map[string]any
		if json.Unmarshal([]byte(val), &m) == nil && m != nil {
			if m["type"] == "Buffer" {
				if arr, ok := m["data"].([]any); ok {
					buf := make([]byte, 0, len(arr))
					for _, x := range arr {
						if f, ok := x.(float64); ok {
							buf = append(buf, byte(f))
						}
					}
					if dec, dErr := platform.DecryptElectronSafeStorage(ideRoot, buf); dErr == nil {
						var inner map[string]any
						if json.Unmarshal(dec, &inner) == nil {
							return inner
						}
					}
				}
				return nil
			}
			return m
		}
		return nil
	}
	info := readSecretJSON(qoderIDEKeyUserInfo)
	if info == nil {
		return qoderUpsertInput{}, errors.New("Qoder IDE state.vscdb 未包含有效登录凭据")
	}
	plan := readSecretJSON(qoderIDEKeyUserPlan)
	usage := readSecretJSON(qoderIDEKeyCreditUsage)
	if err := validateQoderChannelMarker(info, plan, QoderChannelGlobal); err != nil {
		return qoderUpsertInput{}, err
	}
	tok := firstString(info, "token", "securityOauthToken", "accessToken", "access_token")
	if tok == "" {
		return qoderUpsertInput{}, errors.New("QODER_NATIVE_TOKEN_MISSING")
	}
	return qoderUpsertInput{
		Email:          strings.ToLower(nonEmptyOr(firstString(info, "email"), "unknown@qoder.local")),
		UserID:         firstString(info, "id", "user_id", "uid"),
		DisplayName:    firstString(info, "name", "nickname"),
		Channel:        QoderChannelGlobal,
		ExpiresAt:      parseQoderMillis(info["expireTime"]),
		AccessToken:    tok,
		RefreshToken:   firstString(info, "refreshToken", "refresh_token"),
		UserInfoRaw:    info,
		UserPlanRaw:    plan,
		CreditUsageRaw: usage,
	}, nil
}

func (r *Runtime) importQoderFromLocal(ctx context.Context, channel string) error {
	channels := allQoderChannels
	if c := strings.TrimSpace(channel); c != "" && c != "all" && c != PlatformQoder {
		channels = []string{normalizeQoderChannel(c)}
	}
	imported := 0
	var lastErr error
	var lastID string
	for _, ch := range channels {
		in, err := r.readQoderLocalForChannel(ch)
		if err != nil {
			lastErr = err
			continue
		}
		acc, err := r.upsertQoderAccount(ctx, in)
		if err != nil {
			lastErr = err
			continue
		}
		imported++
		lastID = acc.ID
		_ = r.refreshQoderAccount(ctx, acc.ID)
	}
	if imported == 0 {
		if lastErr != nil {
			return lastErr
		}
		return errors.New("未在本机检测到 Qoder CN / Qoder 国际版登录态")
	}
	r.setActiveAccount(ctx, PlatformQoder, lastID)
	r.invalidateReconcileCache()
	return nil
}

func (r *Runtime) importQoderTokens(ctx context.Context, text, channelHint string) (int, int, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return 0, 0, errors.New("请输入 Qoder 导出 JSON 或凭据")
	}
	var items []map[string]any
	if strings.HasPrefix(trimmed, "[") {
		_ = json.Unmarshal([]byte(trimmed), &items)
	} else if strings.HasPrefix(trimmed, "{") {
		var obj map[string]any
		if json.Unmarshal([]byte(trimmed), &obj) == nil && obj != nil {
			if arr, ok := obj["accounts"].([]any); ok {
				for _, it := range arr {
					if m, ok := it.(map[string]any); ok {
						items = append(items, m)
					}
				}
			} else {
				items = []map[string]any{obj}
			}
		}
	}
	if len(items) == 0 {
		return 0, 0, errors.New("未识别到有效的 Qoder JSON 凭据")
	}
	added, updated := 0, 0
	var lastErr error
	for _, m := range items {
		_, isNew, err := r.importQoderEntryLocal(ctx, m, channelHint)
		if err != nil {
			lastErr = err
			continue
		}
		if isNew {
			added++
		} else {
			updated++
		}
	}
	if added+updated == 0 {
		if lastErr != nil {
			return 0, 0, lastErr
		}
		return 0, 0, errors.New("未能导入任何 Qoder 账号")
	}
	return added, updated, nil
}

func (r *Runtime) upsertQoderAccount(ctx context.Context, in qoderUpsertInput) (storedQoderAccount, error) {
	ch := normalizeQoderChannel(in.Channel)
	spec := qoderSpecForChannel(ch)
	if err := validateQoderChannelMarker(in.UserInfoRaw, in.UserPlanRaw, ch); err != nil {
		return storedQoderAccount{}, err
	}
	if in.UserInfoRaw == nil {
		in.UserInfoRaw = map[string]any{}
	}
	in.UserInfoRaw["login_source"] = spec.Marker
	if in.AccessToken != "" {
		in.UserInfoRaw["token"] = in.AccessToken
	}
	if in.RefreshToken != "" {
		in.UserInfoRaw["refreshToken"] = in.RefreshToken
	}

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
		return storedQoderAccount{}, err
	}
	rtSealed, err := r.sealSecret(strings.TrimSpace(in.RefreshToken))
	if err != nil {
		return storedQoderAccount{}, err
	}
	uiSealed, err := sealJSON(in.UserInfoRaw)
	if err != nil {
		return storedQoderAccount{}, err
	}
	upSealed, err := sealJSON(in.UserPlanRaw)
	if err != nil {
		return storedQoderAccount{}, err
	}
	cuSealed, err := sealJSON(in.CreditUsageRaw)
	if err != nil {
		return storedQoderAccount{}, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	var existing *storedQoderAccount
	for i := range r.state.QoderAccounts {
		a := &r.state.QoderAccounts[i]
		if normalizeQoderChannel(a.Channel) != ch {
			continue
		}
		if in.UserID != "" && a.UserID != "" && strings.EqualFold(a.UserID, in.UserID) {
			existing = a
			break
		}
		if in.UserID == "" && in.Email != "" && !strings.EqualFold(in.Email, "unknown@qoder.local") && strings.EqualFold(a.Email, in.Email) {
			existing = a
			break
		}
	}

	var rec storedQoderAccount
	if existing != nil {
		rec = *existing
		rec.LastUsedAt = now
		rec.RequiresReauth = false
		rec.ReauthReason = ""
	} else {
		rec = storedQoderAccount{
			ID:         "qd_" + randomHex(6),
			Channel:    ch,
			CreatedAt:  now,
			LastUsedAt: now,
		}
	}
	if in.Email != "" && (rec.Email == "" || strings.EqualFold(rec.Email, "unknown@qoder.local") || !strings.EqualFold(in.Email, "unknown@qoder.local")) {
		rec.Email = in.Email
	}
	if rec.Email == "" {
		rec.Email = "unknown@qoder.local"
	}
	if in.UserID != "" {
		rec.UserID = in.UserID
	}
	if in.DisplayName != "" {
		rec.DisplayName = in.DisplayName
	}
	if in.PlanType != "" {
		rec.PlanType = in.PlanType
	}
	if in.VerifiedOpenAPIHost != "" {
		rec.VerifiedOpenAPIHost = in.VerifiedOpenAPIHost
	}
	if in.ExpiresAt > 0 {
		rec.ExpiresAt = in.ExpiresAt
	}
	if atSealed != "" {
		rec.AccessTokenSealed = atSealed
	}
	if rtSealed != "" {
		rec.RefreshTokenSealed = rtSealed
	}
	if uiSealed != "" {
		rec.UserInfoRawSealed = uiSealed
	}
	if upSealed != "" {
		rec.UserPlanRawSealed = upSealed
	}
	if cuSealed != "" {
		rec.CreditUsageRawSealed = cuSealed
	}
	if in.CreditUsageRaw != nil || in.UserPlanRaw != nil {
		rec.Quota = parseQoderQuota(in.UserInfoRaw, in.UserPlanRaw, in.CreditUsageRaw, rec.PlanType)
		if rec.Quota != nil && rec.Quota.PlanTag != "" && rec.Quota.PlanTag != "UNKNOWN" {
			rec.PlanType = rec.Quota.PlanTag
		}
	}
	r.upsertQoderLocked(rec)
	if err := r.saveStateLocked(ctx); err != nil {
		return storedQoderAccount{}, err
	}
	return rec, nil
}
