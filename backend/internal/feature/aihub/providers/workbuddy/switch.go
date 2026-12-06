package workbuddy

import (
	"bytes"
	"context"
	"crypto/sha256"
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

func (d *Driver) switchWorkBuddyAccount(ctx context.Context, opts model.SwitchAccountOptions, restartClient bool) (model.SwitchAccountResult, error) {
	accountID := opts.AccountID
	platLock := d.deps.Locks.ForPlatformSwitch(model.PlatformWorkBuddy)
	platLock.Lock()
	defer platLock.Unlock()

	lock := d.deps.Locks.ForAccount(model.PlatformWorkBuddy, accountID)
	lock.Lock()
	defer lock.Unlock()

	started := time.Now()
	acc, ok := d.deps.Repo.FindWorkBuddyAccount(accountID)
	if !ok {
		return model.SwitchAccountResult{}, fmt.Errorf("未找到 WorkBuddy 账号: %s", accountID)
	}
	accessToken := strings.TrimSpace(d.deps.Env.OpenSecret(acc.AccessTokenSealed))
	if accessToken == "" {
		return model.SwitchAccountResult{}, errors.New("WorkBuddy 账号缺少有效 accessToken")
	}
	label := model.NonEmptyOr(acc.Nickname, model.NonEmptyOr(acc.Email, acc.UID))
	taskID := "sw_" + model.RandomHex(4)
	d.deps.Host.EmitSwitchStage(taskID, 1, 4, label, "准备切号并留存快照")

	authFile := d.workBuddyAuthFilePath()
	snapID := d.deps.Host.CaptureSwitchSnapshot(model.PlatformWorkBuddy, []string{authFile, workBuddyLogoutMarkerPath(authFile)}, nil)

	if restartClient {
		d.deps.Host.EmitSwitchStage(taskID, 2, 4, label, "正在完整关闭 WorkBuddy 客户端")
		_ = d.deps.Host.StopPlatformClient(ctx, model.PlatformWorkBuddy)
	}
	d.deps.Host.EmitSwitchStage(taskID, 3, 4, label, "正在原子写入 WorkBuddy 登录态")
	if err := d.writeWorkBuddySessionToFile(ctx, authFile, acc, true); err != nil {
		return model.SwitchAccountResult{}, err
	}

	d.deps.Repo.TouchLastSwitched(ctx, model.PlatformWorkBuddy, acc.ID)
	d.deps.Repo.SetActiveAccount(ctx, model.PlatformWorkBuddy, acc.ID)
	d.deps.Repo.RLock()
	wbCnt := len(d.deps.Repo.StateLocked().WorkBuddyAccounts)
	d.deps.Repo.RUnlock()
	d.deps.Host.RecordPlatformTimeline(model.PlatformWorkBuddy, strings.ToLower(strings.TrimSpace(model.NonEmptyOr(acc.Email, model.NonEmptyOr(acc.Nickname, acc.UID)))), time.Now().UnixMilli(), wbCnt)
	var restartWarn string
	restarted := false
	if restartClient {
		d.deps.Host.EmitSwitchStage(taskID, 4, 4, label, "正在重新启动 WorkBuddy")
		if launchErr := d.deps.Host.LaunchPlatformClient(ctx, model.PlatformWorkBuddy); launchErr != nil {
			restartWarn = launchErr.Error()
		} else {
			restarted = true
		}
	}
	d.deps.Host.EmitSwitchDone(taskID, label, restartWarn)
	d.deps.Host.RecordSwitchHistory(ctx, model.SwitchHistoryEntry{
		Platform:      model.PlatformWorkBuddy,
		AccountID:     acc.ID,
		AccountLabel:  label,
		SnapshotID:    snapID,
		WrittenTarget: authFile,
		Targets:       []string{authFile},
		Trigger:       model.NonEmptyOr(opts.Trigger, "manual"),
		AutoReason:    opts.AutoReason,
		Restarted:     restarted,
		Warning:       restartWarn,
		SwitchedAt:    time.Now().UnixMilli(),
		DurationMs:    time.Since(started).Milliseconds(),
	})
	return model.SwitchAccountResult{
		Platform:      model.PlatformWorkBuddy,
		AccountID:     acc.ID,
		AccountLabel:  label,
		SnapshotID:    snapID,
		Restarted:     restarted,
		RestartWarn:   restartWarn,
		WrittenTarget: authFile,
	}, nil
}

// writeWorkBuddySessionToFile 将 WorkBuddy 登录态原子写入指定 authFile 并回读校验（供全局切号与隔离多开共用）。
func (d *Driver) writeWorkBuddySessionToFile(ctx context.Context, authFile string, acc model.StoredWorkBuddyAccount, checkConcurrentMod bool) error {
	accessToken := strings.TrimSpace(d.deps.Env.OpenSecret(acc.AccessTokenSealed))
	if accessToken == "" {
		return errors.New("WorkBuddy 账号缺少有效 accessToken")
	}
	if err := os.MkdirAll(filepath.Dir(authFile), 0o700); err != nil {
		return fmt.Errorf("准备 WorkBuddy 凭据目录失败: %w", err)
	}
	markerPath := workBuddyLogoutMarkerPath(authFile)
	var markerHashBefore [32]byte
	hasMarkerBefore := false
	if rawMarker, mErr := os.ReadFile(markerPath); mErr == nil {
		markerHashBefore = sha256.Sum256(rawMarker)
		hasMarkerBefore = true
	}
	var existingBytes []byte
	var existingHash [32]byte
	hasExisting := false
	var existingJSON map[string]any
	if raw, err := os.ReadFile(authFile); err == nil {
		existingBytes = raw
		existingHash = sha256.Sum256(raw)
		hasExisting = true
		if uErr := json.Unmarshal(raw, &existingJSON); uErr != nil {
			return fmt.Errorf("现有 WorkBuddy 登录信息不是有效 JSON，已停止覆盖: %w", uErr)
		}
	}

	var authRaw, profileRaw map[string]any
	if s := d.deps.Env.OpenSecret(acc.AuthRawSealed); s != "" {
		_ = json.Unmarshal([]byte(s), &authRaw)
	}
	if s := d.deps.Env.OpenSecret(acc.ProfileRawSealed); s != "" {
		_ = json.Unmarshal([]byte(s), &profileRaw)
	}

	encrypt := containsWBEncryptedWrapper(existingJSON) || containsWBEncryptedWrapper(authRaw) || containsWBEncryptedWrapper(profileRaw)
	var wbKey *wbOfficialKey
	if encrypt {
		var kErr error
		wbKey, kErr = d.getWorkBuddyOfficialKey(ctx)
		if kErr != nil {
			return kErr
		}
		if existingJSON != nil {
			if err := decodeWBSessionWithKey(existingJSON, wbKey); err != nil {
				return err
			}
		}
		if authRaw != nil {
			if err := decodeWBSessionWithKey(authRaw, wbKey); err != nil {
				return err
			}
		}
		if profileRaw != nil {
			wrap := map[string]any{"account": profileRaw}
			if err := decodeWBSessionWithKey(wrap, wbKey); err != nil {
				return err
			}
			profileRaw, _ = wrap["account"].(map[string]any)
		}
	}

	session := buildWBClientSession(acc, accessToken, d.deps.Env.OpenSecret(acc.RefreshTokenSealed), authRaw, profileRaw, existingJSON)
	toWrite := session
	if encrypt {
		var eErr error
		toWrite, eErr = encodeWBSessionWithKey(session, wbKey)
		if eErr != nil {
			return eErr
		}
	}
	encoded, err := json.MarshalIndent(toWrite, "", "  ")
	if err != nil {
		return err
	}

	if checkConcurrentMod && hasExisting {
		curBytes, rErr := os.ReadFile(authFile)
		if rErr == nil && !bytes.Equal(existingBytes, curBytes) {
			curHash := sha256.Sum256(curBytes)
			if curHash != existingHash {
				return errors.New("WorkBuddy 登录信息在切号期间被官方客户端更新，已停止覆盖，请重试")
			}
		}
	}
	if err = persistence.AtomicWriteFile(authFile, append(encoded, '\n'), 0o600); err != nil {
		return fmt.Errorf("写入 WorkBuddy 登录文件失败: %w", err)
	}
	if hasMarkerBefore {
		if curMarker, mErr := os.ReadFile(markerPath); mErr == nil && sha256.Sum256(curMarker) == markerHashBefore {
			_ = os.Remove(markerPath)
		}
	}

	verifyBytes, err := os.ReadFile(authFile)
	if err != nil {
		return fmt.Errorf("回读校验 WorkBuddy 登录文件失败: %w", err)
	}
	var verified map[string]any
	if err = json.Unmarshal(verifyBytes, &verified); err != nil {
		return fmt.Errorf("回读校验 WorkBuddy JSON 失败: %w", err)
	}
	if encrypt {
		if err = decodeWBSessionWithKey(verified, wbKey); err != nil {
			return err
		}
	}
	authObj, _ := verified["auth"].(map[string]any)
	if providers.FirstString(authObj, "accessToken") != accessToken {
		return errors.New("校验 WorkBuddy 登录信息失败，未写入目标账号")
	}
	for _, rootField := range []string{"accessToken", "access_token", "token"} {
		if rawVal, exists := verified[rootField]; exists && rawVal != nil {
			if s, ok := rawVal.(string); ok {
				_, normalized := extractWBTokenParts(s)
				if strings.TrimSpace(normalized) != accessToken {
					return fmt.Errorf("校验 WorkBuddy 顶层字段 %s 失败，未与目标账号同步一致", rootField)
				}
			}
		}
	}
	for _, reqKey := range []string{"account", "auth", "accounts", "allAccounts"} {
		if _, exists := verified[reqKey]; !exists {
			return fmt.Errorf("校验 WorkBuddy 登录信息失败，缺少官方字段 %s", reqKey)
		}
	}
	return nil
}

func buildWBClientSession(
	acc model.StoredWorkBuddyAccount,
	accessToken, refreshToken string,
	authRaw, profileRaw, existing map[string]any,
) map[string]any {
	accObj := providers.DeepCloneJSONMap(profileRaw)
	if accObj == nil && authRaw != nil {
		if nested, ok := authRaw["account"].(map[string]any); ok {
			accObj = providers.DeepCloneJSONMap(nested)
		}
	}
	if accObj == nil {
		accObj = map[string]any{}
	}
	if acc.UID != "" {
		accObj["uid"] = acc.UID
	}
	if acc.Nickname != "" {
		accObj["nickname"] = acc.Nickname
	}
	if acc.EnterpriseID != "" {
		accObj["enterpriseId"] = acc.EnterpriseID
	}
	if acc.EnterpriseName != "" {
		accObj["enterpriseName"] = acc.EnterpriseName
	}
	setDefault(accObj, "type", "personal")
	setDefault(accObj, "accountType", "")
	setDefault(accObj, "idp", "")
	setDefault(accObj, "oneidAccountId", "")
	setDefault(accObj, "areaInfoComplete", false)
	setDefault(accObj, "isCurrentOneIdEnterprise", false)
	setDefault(accObj, "isFirstLogin", false)
	accObj["lastLogin"] = true
	accObj["pluginEnabled"] = true
	setDefault(accObj, "deployStatus", map[string]any{"statusCode": 0, "statusMsg": "", "detailMsg": ""})
	setDefault(accObj, "sso", map[string]any{"domain": "", "domainModifiedTimes": 0})

	var authObj map[string]any
	if authRaw != nil {
		if nested, ok := authRaw["auth"].(map[string]any); ok {
			authObj = providers.DeepCloneJSONMap(nested)
		} else if _, hasTok := authRaw["accessToken"]; hasTok {
			authObj = providers.DeepCloneJSONMap(authRaw)
		}
	}
	if authObj == nil {
		authObj = map[string]any{}
	}
	nowMs := time.Now().UnixMilli()
	authObj["accessToken"] = accessToken
	authObj["refreshToken"] = refreshToken
	authObj["tokenType"] = model.NonEmptyOr(acc.TokenType, "Bearer")
	authObj["domain"] = acc.Domain
	authObj["lastRefreshTime"] = nowMs
	if acc.ExpiresAt > 0 {
		authObj["expiresAt"] = acc.ExpiresAt
		secLeft := providers.MaxInt64(0, (acc.ExpiresAt-nowMs)/1000)
		authObj["expiresIn"] = secLeft
		refExp, ok := providers.JSONInt64Field(authObj, "refreshExpiresAt", "refresh_expires_at")
		if !ok || refExp <= 0 {
			refExp = acc.ExpiresAt
		}
		authObj["refreshExpiresAt"] = refExp
		authObj["refreshExpiresIn"] = providers.MaxInt64(0, (refExp-nowMs)/1000)
	} else {
		setDefault(authObj, "expiresIn", 0)
		setDefault(authObj, "refreshExpiresIn", 0)
	}
	setDefault(authObj, "scope", "openid profile offline_access email")

	base := existing
	if base == nil {
		base = authRaw
	}
	session := providers.DeepCloneJSONMap(base)
	if session == nil {
		session = map[string]any{}
	}
	mergeList := func(key string) []any {
		rawList, _ := session[key].([]any)
		out := make([]any, 0, len(rawList)+1)
		found := false
		for _, item := range rawList {
			m, ok := item.(map[string]any)
			if !ok {
				out = append(out, item)
				continue
			}
			if acc.UID != "" && providers.FirstString(m, "uid") == acc.UID {
				out = append(out, providers.DeepCloneJSONMap(accObj))
				found = true
			} else {
				cp := providers.DeepCloneJSONMap(m)
				cp["lastLogin"] = false
				out = append(out, cp)
			}
		}
		if !found {
			out = append(out, providers.DeepCloneJSONMap(accObj))
		}
		return out
	}
	// 对齐 cockpit-tools #3482：若原 workbuddy-desktop.info 顶层已保留登录兼容字段，
	// 同步刷新为新账号的值（不凭空新增原文件不存在的顶层字段），确保 WorkBuddy 5.12.1+ 正确加载工作空间与最近会话。
	rootSyncPairs := [][2]string{
		{"accessToken", "accessToken"},
		{"access_token", "accessToken"},
		{"token", "accessToken"},
		{"refreshToken", "refreshToken"},
		{"refresh_token", "refreshToken"},
		{"tokenType", "tokenType"},
		{"token_type", "tokenType"},
		{"domain", "domain"},
		{"scope", "scope"},
		{"expiresAt", "expiresAt"},
		{"expires_at", "expiresAt"},
		{"refreshExpiresAt", "refreshExpiresAt"},
		{"expiresIn", "expiresIn"},
		{"refreshExpiresIn", "refreshExpiresIn"},
		{"lastRefreshTime", "lastRefreshTime"},
	}
	for _, pair := range rootSyncPairs {
		if prev, exists := session[pair[0]]; exists {
			if (pair[1] == "accessToken" || pair[1] == "refreshToken") {
				if s, ok := prev.(string); ok && strings.TrimSpace(s) == "" {
					delete(session, pair[0])
					continue
				}
			}
			if val, ok := authObj[pair[1]]; ok && val != nil {
				session[pair[0]] = val
			} else {
				delete(session, pair[0])
			}
		}
	}
	for _, idKey := range []string{"uid", "nickname", "enterpriseId", "enterpriseName"} {
		if _, exists := session[idKey]; exists {
			if val, ok := accObj[idKey]; ok {
				session[idKey] = val
			}
		}
	}
	session["account"] = accObj
	session["auth"] = authObj
	session["accounts"] = mergeList("accounts")
	session["allAccounts"] = mergeList("allAccounts")
	return session
}

func setDefault(m map[string]any, k string, v any) {
	if _, exists := m[k]; !exists {
		m[k] = v
	}
}
