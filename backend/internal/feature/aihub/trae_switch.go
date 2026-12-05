package aihub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mote/backend/internal/core/persistence"
)

func (r *Runtime) switchTraeAccount(ctx context.Context, accountID string) error {
	acc, ok := r.findTraeAccount(accountID)
	if !ok {
		return fmt.Errorf("未找到 Trae 账号: %s", accountID)
	}
	variant := normalizeTraeVariant(acc.Variant)
	storagePath := r.traeStoragePathForVariant(variant)
	snapID := r.captureSwitchSnapshot(PlatformTrae, []string{storagePath}, nil)

	if err := r.injectTraeToStoragePath(ctx, storagePath, acc); err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	r.mu.Lock()
	for i := range r.state.TraeAccounts {
		if r.state.TraeAccounts[i].ID == acc.ID {
			r.state.TraeAccounts[i].LastSwitchedAt = now
			r.state.TraeAccounts[i].LastUsedAt = now
			break
		}
	}
	r.state.ActiveAccountIDs[PlatformTrae] = acc.ID
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()

	r.recordSwitchHistory(ctx, SwitchHistoryEntry{
		Platform:      PlatformTrae,
		AccountID:     acc.ID,
		AccountLabel:  nonEmptyOr(acc.Nickname, nonEmptyOr(acc.Email, acc.UserID)),
		SnapshotID:    snapID,
		Trigger:       "manual",
		WrittenTarget: fmt.Sprintf("已写入 %s 本地 storage.json", traeSpecForVariant(variant).DisplayName),
	})
	r.invalidateReconcileCache()
	return nil
}

func (r *Runtime) injectTraeToStoragePath(ctx context.Context, storagePath string, acc storedTraeAccount) error {
	accessTok := r.openSecret(acc.AccessTokenSealed)
	if strings.TrimSpace(accessTok) == "" {
		return errors.New("Trae 账号缺少 accessToken，无法切号")
	}
	refreshTok := r.openSecret(acc.RefreshTokenSealed)
	authRaw := r.unsealJSONMap(acc.AuthRawSealed)
	if authRaw == nil {
		authRaw = map[string]any{}
	}
	serverRaw := r.unsealJSONMap(acc.ServerRawSealed)
	entRaw := r.unsealJSONMap(acc.EntitlementRawSealed)
	dkRaw := r.unsealJSONMap(acc.DeviceKeyPairSealed)

	// 注入前若磁盘上是同一账号且持有更新鲜的 token，优先采用磁盘 token 避免回退会话
	if fileExistsRegular(storagePath) {
		if local, err := readTraeLocalAuth(storagePath, acc.Variant); err == nil {
			if (acc.UserID != "" && local.UserID == acc.UserID) || (acc.Email != "" && acc.Email != "unknown" && strings.EqualFold(acc.Email, local.Email)) {
				if local.ExpiresAt > acc.ExpiresAt && local.AccessToken != "" {
					accessTok = local.AccessToken
					if local.RefreshToken != "" {
						refreshTok = local.RefreshToken
					}
				}
			}
		}
	}

	root := map[string]any{}
	if raw, err := os.ReadFile(storagePath); err == nil {
		_ = json.Unmarshal(raw, &root)
	}
	if root == nil {
		root = map[string]any{}
	}
	providerID := traeDefaultProviderID
	for k := range root {
		if isTraeUserAuthKey(k) {
			providerID = strings.TrimPrefix(k, traeAuthStoragePrefix)
			break
		}
	}
	spec := traeSpecForVariant(acc.Variant)
	authRaw["token"] = accessTok
	authRaw["accessToken"] = accessTok
	if refreshTok != "" {
		authRaw["refreshToken"] = refreshTok
	}
	if acc.UserID != "" {
		authRaw["userId"] = acc.UserID
	}
	if acc.ExpiresAt > 0 {
		authRaw["expiredAt"] = time.UnixMilli(acc.ExpiresAt).UTC().Format(time.RFC3339Nano)
	}
	authRaw["authClientId"] = spec.ClientID
	authRaw["platformId"] = spec.Variant
	if _, ok := authRaw["host"]; !ok {
		authRaw["host"] = spec.DefaultAPI
	}
	if _, ok := authRaw["loginHost"]; !ok {
		authRaw["loginHost"] = spec.DefaultAPI
	}
	accObj, _ := authRaw["account"].(map[string]any)
	if accObj == nil {
		accObj = map[string]any{}
	}
	if acc.UserID != "" {
		accObj["uid"] = acc.UserID
	}
	if acc.Email != "" && acc.Email != "unknown" {
		accObj["email"] = acc.Email
	}
	if acc.Nickname != "" {
		accObj["username"] = acc.Nickname
	}
	authRaw["account"] = accObj

	encodedAuth, err := encodeTraeCipherJSON(authRaw)
	if err != nil {
		return err
	}
	root[traeAuthStoragePrefix+providerID] = encodedAuth

	if dkRaw != nil {
		deviceID := firstString(authRaw, "deviceId", "device_id")
		if devInfo, ok := authRaw["deviceInfo"].(map[string]any); ok && deviceID == "" {
			deviceID = firstString(devInfo, "DeviceID")
		}
		if deviceID == "" {
			for k := range root {
				if strings.HasPrefix(k, traeDeviceKeyStoragePrefix) {
					deviceID = strings.TrimPrefix(k, traeDeviceKeyStoragePrefix)
					break
				}
			}
		}
		if deviceID != "" {
			if encDK, dkErr := encodeTraeCipherJSON(dkRaw); dkErr == nil {
				root[traeDeviceKeyStoragePrefix+deviceID] = encDK
			}
		}
	}
	if entRaw != nil {
		if rawEnt, mErr := json.Marshal(entRaw); mErr == nil {
			root[traeEntitlementStoragePrefix+providerID] = string(rawEnt)
		}
	}
	if serverRaw != nil {
		if rawSrv, mErr := json.Marshal(serverRaw); mErr == nil {
			root[traeServerStoragePrefix+providerID] = string(rawSrv)
		}
	}
	if acc.UserID != "" {
		tagMap := map[string]string{}
		if rawUT, ok := root[traeUserTagStorageKey].(string); ok {
			if decoded := decodeTraeUserTagMap(rawUT); decoded != nil {
				tagMap = decoded
			}
		}
		tagVal := "row"
		if acc.UserTagRaw != "" {
			if decoded := decodeTraeUserTagMap(acc.UserTagRaw); decoded != nil {
				if v := decoded[acc.UserID]; v != "" {
					tagVal = v
				}
			} else if !strings.Contains(acc.UserTagRaw, "{") && len(acc.UserTagRaw) < 32 {
				tagVal = strings.ToLower(strings.TrimSpace(acc.UserTagRaw))
			}
		} else if spec.IsCN {
			tagVal = "cn"
		}
		tagMap[acc.UserID] = tagVal
		if encUT, utErr := encodeTraeUserTagMap(tagMap); utErr == nil {
			root[traeUserTagStorageKey] = encUT
		}
	}

	if err := os.MkdirAll(filepath.Dir(storagePath), 0o700); err != nil {
		return err
	}
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	_ = ctx
	return persistence.AtomicWriteFile(storagePath, out, 0o600)
}

func (r *Runtime) unsealJSONMap(sealed string) map[string]any {
	plain := r.openSecret(sealed)
	if strings.TrimSpace(plain) == "" {
		return nil
	}
	var m map[string]any
	if json.Unmarshal([]byte(plain), &m) != nil {
		return nil
	}
	return m
}
