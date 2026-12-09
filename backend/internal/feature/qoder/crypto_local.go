package qoder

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

	_ "modernc.org/sqlite"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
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

type upsertInput struct {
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

func encryptQoderSafeStorage(dataRoot string, ch string, plaintext []byte) ([]byte, error) {
	hints := specForChannel(ch).SafeStorageHints
	enc, err := platform.EncryptElectronSafeStorageForApp(dataRoot, hints, plaintext)
	if err != nil {
		return nil, err
	}
	dec, err := platform.DecryptElectronSafeStorageForApp(dataRoot, hints, enc)
	if err != nil || !bytes.Equal(dec, plaintext) {
		return nil, errors.New("QODER_NATIVE_ROUNDTRIP_FAILED")
	}
	return enc, nil
}

func encryptV10WithKey(aesKey, plaintext []byte) ([]byte, error) {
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
	dec, err := decryptV10WithKey(aesKey, out)
	if err != nil || !bytes.Equal(dec, plaintext) {
		return nil, errors.New("QODER_NATIVE_ROUNDTRIP_FAILED")
	}
	return out, nil
}

func decryptV10WithKey(aesKey, encrypted []byte) ([]byte, error) {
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

func decryptCLIBytes(cliDir string, raw []byte) ([]byte, error) {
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
	unpadded, ok := hostenv.PKCS7Unpad(plain, aes.BlockSize)
	if !ok {
		return nil, errors.New("QODER_NATIVE_DECRYPT_FAILED")
	}
	return unpadded, nil
}

func encryptCLIBytes(cliDir string, plaintext []byte) ([]byte, error) {
	if err := os.MkdirAll(cliDir, 0o700); err != nil {
		return nil, err
	}
	midPath := filepath.Join(cliDir, qoderCLIMachineFile)
	midBytes, err := os.ReadFile(midPath)
	if err != nil {
		newMid := spi.RandomUUIDv4()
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
	padded := hostenv.PKCS7Pad(plaintext, aes.BlockSize)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	ct := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, key).CryptBlocks(ct, padded)
	encoded := []byte(base64.StdEncoding.EncodeToString(ct))
	if dec, dErr := decryptCLIBytes(cliDir, encoded); dErr != nil || !bytes.Equal(dec, plaintext) {
		return nil, errors.New("QODER_NATIVE_ROUNDTRIP_FAILED")
	}
	return encoded, nil
}

func fromClientProfile(profile map[string]any, channel string) (upsertInput, error) {
	spec := specForChannel(channel)
	tok := hostenv.FirstString(profile, "token", "accessToken", "access_token", "security_oauth_token", "securityOauthToken")
	if tok == "" {
		return upsertInput{}, errors.New("QODER_NATIVE_TOKEN_MISSING")
	}
	userObj, _ := profile["user"].(map[string]any)
	if err := validateChannelMarker(userObj, profile, spec.Channel); err != nil {
		return upsertInput{}, err
	}
	uid := spi.NonEmptyOr(hostenv.FirstString(userObj, "id", "user_id"), hostenv.FirstString(profile, "uid", "user_id", "id"))
	email := spi.NonEmptyOr(hostenv.FirstString(userObj, "email"), hostenv.FirstString(profile, "email"))
	if email == "" {
		email = "unknown@qoder.local"
	}
	name := spi.NonEmptyOr(hostenv.FirstString(userObj, "name", "nickname"), hostenv.FirstString(profile, "name", "nickname"))
	refreshTok := hostenv.FirstString(profile, "refreshToken", "refresh_token")
	expiresAt := parseQoderMillis(profile["expiresAt"])
	for _, k := range []string{"expires_at", "expire_time", "expireTime"} {
		if expiresAt == 0 {
			expiresAt = parseQoderMillis(profile[k])
		}
	}

	info := map[string]any{
		"id": uid, "email": email, "name": name, "token": tok, "login_source": spec.Marker,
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
	return upsertInput{
		Email: strings.ToLower(strings.TrimSpace(email)), UserID: uid, DisplayName: name,
		Channel: spec.Channel, ExpiresAt: expiresAt, AccessToken: tok, RefreshToken: refreshTok,
		UserInfoRaw: info,
	}, nil
}

func (p *Plugin) detectLocalCredential(ch string) (bool, string) {
	spec := specForChannel(ch)
	deskFile := filepath.Join(p.desktopDir(spec.Channel), qoderDesktopAuthFile)
	if hostenv.FileExistsRegular(deskFile) {
		return true, deskFile
	}
	cliFile := filepath.Join(p.cliDir(spec.Channel), qoderCLIUserFile)
	if hostenv.FileExistsRegular(cliFile) {
		return true, cliFile
	}
	if spec.SupportsIDE {
		dbPath := p.ideStateDBPathForChannel(spec.Channel, nil)
		if hostenv.FileExistsRegular(dbPath) {
			return true, dbPath
		}
	}
	return false, deskFile
}

func (p *Plugin) readLocalForChannel(ch string) (upsertInput, error) {
	spec := specForChannel(ch)
	deskDir := p.desktopDir(spec.Channel)
	if raw, err := os.ReadFile(filepath.Join(deskDir, qoderDesktopAuthFile)); err == nil && len(raw) > 0 {
		if plain, dErr := platform.DecryptElectronSafeStorage(deskDir, raw); dErr == nil {
			var obj map[string]any
			if json.Unmarshal(plain, &obj) == nil && obj != nil {
				if in, pErr := fromClientProfile(obj, spec.Channel); pErr == nil {
					return in, nil
				}
			}
		}
	}
	cliDir := p.cliDir(spec.Channel)
	if raw, err := os.ReadFile(filepath.Join(cliDir, qoderCLIUserFile)); err == nil && len(raw) > 0 {
		if plain, dErr := decryptCLIBytes(cliDir, raw); dErr == nil {
			var obj map[string]any
			if json.Unmarshal(plain, &obj) == nil && obj != nil {
				if in, pErr := fromClientProfile(obj, spec.Channel); pErr == nil {
					return in, nil
				}
			}
		}
	}
	if spec.SupportsIDE {
		if in, err := p.readIDEStateDBForChannel(spec.Channel); err == nil {
			return in, nil
		}
	}
	return upsertInput{}, fmt.Errorf("未在本机检测到 %s 登录态", spec.DisplayName)
}

func (p *Plugin) readIDEStateDBForChannel(ch string) (upsertInput, error) {
	spec := specForChannel(ch)
	ideRoot := p.ideDataRootForChannel(spec.Channel, nil)
	dbPath := filepath.Join(ideRoot, "User", "globalStorage", "state.vscdb")
	if !hostenv.FileExistsRegular(dbPath) {
		return upsertInput{}, errors.New("Qoder IDE state.vscdb 不存在")
	}
	db, err := sql.Open("sqlite", fmt.Sprintf("file:%s?mode=ro&_busy_timeout=2000", filepath.ToSlash(dbPath)))
	if err != nil {
		return upsertInput{}, err
	}
	defer db.Close()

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
		return upsertInput{}, errors.New("Qoder IDE state.vscdb 未包含有效登录凭据")
	}
	plan := readSecretJSON(qoderIDEKeyUserPlan)
	personalUsage := readSecretJSON(qoderIDEKeyCreditUsage)
	enterpriseUsage := readSecretJSON(qoderIDEKeyEnterpriseUsage)
	usage := personalUsage
	if enterpriseUsage != nil {
		mode := "enterprise"
		if personalUsage != nil {
			mode = "hybrid"
		}
		usage = map[string]any{
			"displayMode":     mode,
			"qoderUsage":      personalUsage,
			"enterpriseUsage": enterpriseUsage,
		}
	}
	if err := validateChannelMarker(info, plan, spec.Channel); err != nil {
		return upsertInput{}, err
	}
	tok := hostenv.FirstString(info, "token", "securityOauthToken", "accessToken", "access_token")
	if tok == "" {
		return upsertInput{}, errors.New("QODER_NATIVE_TOKEN_MISSING")
	}
	return upsertInput{
		Email:          strings.ToLower(spi.NonEmptyOr(hostenv.FirstString(info, "email"), "unknown@qoder.local")),
		UserID:         hostenv.FirstString(info, "id", "user_id", "uid"),
		DisplayName:    hostenv.FirstString(info, "name", "nickname"),
		Channel:        spec.Channel,
		ExpiresAt:      parseQoderMillis(info["expireTime"]),
		AccessToken:    tok,
		RefreshToken:   hostenv.FirstString(info, "refreshToken", "refresh_token"),
		UserInfoRaw:    info,
		UserPlanRaw:    plan,
		CreditUsageRaw: usage,
	}, nil
}

func (p *Plugin) buildUpsertCmd(in upsertInput, forceID string) (spi.UpsertAccountCmd, error) {
	ch := NormalizeChannel(in.Channel)
	spec := specForChannel(ch)
	if err := validateChannelMarker(in.UserInfoRaw, in.UserPlanRaw, ch); err != nil {
		return spi.UpsertAccountCmd{}, err
	}
	info := hostenv.DeepCloneJSONMap(in.UserInfoRaw)
	if info == nil {
		info = map[string]any{}
	}
	info["login_source"] = spec.Marker
	if in.AccessToken != "" {
		info["token"] = in.AccessToken
	}
	if in.RefreshToken != "" {
		info["refreshToken"] = in.RefreshToken
	}

	email := strings.ToLower(strings.TrimSpace(in.Email))
	if email == "" {
		email = "unknown@qoder.local"
	}
	pl := Payload{
		UserID: in.UserID, DisplayName: in.DisplayName, Channel: ch,
		PlanType: in.PlanType, VerifiedOpenAPIHost: in.VerifiedOpenAPIHost, ExpiresAt: in.ExpiresAt,
	}
	var quotaRaw json.RawMessage
	if in.CreditUsageRaw != nil || in.UserPlanRaw != nil {
		q := parseQoderQuota(info, in.UserPlanRaw, in.CreditUsageRaw, pl.PlanType)
		if q != nil && q.PlanTag != "" && q.PlanTag != "UNKNOWN" {
			pl.PlanType = q.PlanTag
		}
		quotaRaw = hostenv.MustMarshalJSON(q)
	}
	seed := ch + ":" + strings.ToLower(spi.NonEmptyOr(in.UserID, spi.NonEmptyOr(email, in.AccessToken)))
	id := spi.NonEmptyOr(strings.TrimSpace(forceID), spi.StableID("qd", seed))
	return spi.UpsertAccountCmd{
		ID:           id,
		Platform:     PlatformID,
		Identity:     email,
		DisplayName:  spi.NonEmptyOr(in.DisplayName, email),
		PartitionKey: ch,
		CredentialsSealed: p.sealCredentials(Credentials{
			AccessToken: strings.TrimSpace(in.AccessToken), RefreshToken: strings.TrimSpace(in.RefreshToken),
			UserInfoRaw: info, UserPlanRaw: in.UserPlanRaw, CreditUsageRaw: in.CreditUsageRaw,
		}),
		Payload:  hostenv.MustMarshalJSON(pl),
		Quota:    quotaRaw,
		MarkUsed: true,
	}, nil
}

func (p *Plugin) ImportLocal(_ context.Context, target string) ([]spi.UpsertAccountCmd, error) {
	channels := allQoderChannels
	if c := strings.TrimSpace(target); c != "" && c != "all" && c != PlatformID {
		channels = []string{NormalizeChannel(c)}
	}
	var cmds []spi.UpsertAccountCmd
	var lastErr error
	for _, ch := range channels {
		in, err := p.readLocalForChannel(ch)
		if err != nil {
			lastErr = err
			continue
		}
		cmd, err := p.buildUpsertCmd(in, "")
		if err != nil {
			lastErr = err
			continue
		}
		cmd.SetActive = true
		cmds = append(cmds, cmd)
	}
	if len(cmds) == 0 {
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, errors.New("未在本机检测到 Qoder CN / Qoder 国际版登录态")
	}
	return cmds, nil
}

func (p *Plugin) ImportTokens(ctx context.Context, text, channelHint string) (int, int, error) {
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
		cmd, ok, err := p.ClaimImportItem(m, spi.NonEmptyOr(channelHint, PlatformID))
		if err != nil {
			lastErr = err
			continue
		}
		if !ok {
			continue
		}
		acc, isNew, err := p.svc.Store.UpsertAccount(ctx, cmd)
		if err != nil {
			lastErr = err
			continue
		}
		if isNew {
			added++
		} else {
			updated++
		}
		_ = p.svc.Events.TriggerRefreshAccount(ctx, PlatformID, acc.ID, true)
	}
	if added+updated == 0 {
		if lastErr != nil {
			return 0, 0, lastErr
		}
		return 0, 0, errors.New("未能导入任何 Qoder 账号")
	}
	return added, updated, nil
}
