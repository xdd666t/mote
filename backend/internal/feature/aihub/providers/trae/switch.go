package trae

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
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

func (d *Driver) switchTraeAccount(ctx context.Context, accountID string) error {
	acc, ok := d.deps.Repo.FindTraeAccount(accountID)
	if !ok {
		return fmt.Errorf("未找到 Trae 账号: %s", accountID)
	}
	variant := model.NormalizeTraeVariant(acc.Variant)
	storagePath := d.traeStoragePathForVariant(variant)
	snapID := d.deps.Host.CaptureSwitchSnapshot(model.PlatformTrae, []string{storagePath}, nil)

	if err := d.injectTraeToStoragePath(ctx, storagePath, acc); err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	d.deps.Repo.Lock()
	for i := range d.deps.Repo.StateLocked().TraeAccounts {
		if d.deps.Repo.StateLocked().TraeAccounts[i].ID == acc.ID {
			d.deps.Repo.StateLocked().TraeAccounts[i].LastSwitchedAt = now
			d.deps.Repo.StateLocked().TraeAccounts[i].LastUsedAt = now
			break
		}
	}
	d.deps.Repo.StateLocked().ActiveAccountIDs[model.PlatformTrae] = acc.ID
	_ = d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()

	d.deps.Host.RecordSwitchHistory(ctx, model.SwitchHistoryEntry{
		Platform:      model.PlatformTrae,
		AccountID:     acc.ID,
		AccountLabel:  model.NonEmptyOr(acc.Nickname, model.NonEmptyOr(acc.Email, acc.UserID)),
		SnapshotID:    snapID,
		Trigger:       "manual",
		WrittenTarget: fmt.Sprintf("已写入 %s 本地 storage.json", traeSpecForVariant(variant).DisplayName),
	})
	d.deps.Host.InvalidateReconcileCache()
	return nil
}

func (d *Driver) injectTraeToStoragePath(ctx context.Context, storagePath string, acc model.StoredTraeAccount) error {
	accessTok := d.deps.Env.OpenSecret(acc.AccessTokenSealed)
	if strings.TrimSpace(accessTok) == "" {
		return errors.New("Trae 账号缺少 accessToken，无法切号")
	}
	refreshTok := d.deps.Env.OpenSecret(acc.RefreshTokenSealed)
	authRaw := providers.UnsealJSONMap(d.deps.Env, acc.AuthRawSealed)
	if authRaw == nil {
		authRaw = map[string]any{}
	}
	serverRaw := providers.UnsealJSONMap(d.deps.Env, acc.ServerRawSealed)
	entRaw := providers.UnsealJSONMap(d.deps.Env, acc.EntitlementRawSealed)
	dkRaw := providers.UnsealJSONMap(d.deps.Env, acc.DeviceKeyPairSealed)

	// 注入前若磁盘上是同一账号且持有更新鲜的 token，优先采用磁盘 token 避免回退会话
	if providers.FileExistsRegular(storagePath) {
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
		deviceID := providers.FirstString(authRaw, "deviceId", "device_id")
		if devInfo, ok := authRaw["deviceInfo"].(map[string]any); ok && deviceID == "" {
			deviceID = providers.FirstString(devInfo, "DeviceID")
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

func (d *Driver) unsealJSONMap(sealed string) map[string]any {
	plain := d.deps.Env.OpenSecret(sealed)
	if strings.TrimSpace(plain) == "" {
		return nil
	}
	var m map[string]any
	if json.Unmarshal([]byte(plain), &m) != nil {
		return nil
	}
	return m
}
