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
	"runtime"
	"strings"
	"time"

	"mote/backend/internal/ai/fingerprint"
	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/persistence"
)

func (p *Plugin) authFilePath() string {
	return p.authFilePathFor(PartitionCN)
}

func (p *Plugin) authFilePathFor(partition string) string {
	fileName := specForPartition(partition).AuthFile
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(p.svc.Host.HomeDir(), "Library", "Application Support", "CodeBuddyExtension", "Data", "Public", "auth", fileName)
	case "linux":
		return filepath.Join(p.svc.Host.HomeDir(), ".local", "share", "CodeBuddyExtension", "Data", "Public", "auth", fileName)
	default:
		return filepath.Join(p.svc.Host.LocalAppDir(), "CodeBuddyExtension", "Data", "Public", "auth", fileName)
	}
}

func instanceAuthFilePathFor(profileDir, partition string) string {
	fileName := specForPartition(partition).AuthFile
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(profileDir, "Library", "Application Support", "CodeBuddyExtension", "Data", "Public", "auth", fileName)
	case "linux":
		return filepath.Join(profileDir, ".local", "share", "CodeBuddyExtension", "Data", "Public", "auth", fileName)
	default:
		return filepath.Join(profileDir, "localappdata", "CodeBuddyExtension", "Data", "Public", "auth", fileName)
	}
}

func logoutMarkerPath(authFile string) string { return authFile + ".logged-out" }

func (p *Plugin) detectLocalCredential() (bool, string) {
	for _, part := range []string{PartitionCN, PartitionGlobal} {
		authFile := p.authFilePathFor(part)
		if hostenv.FileExistsRegular(authFile) && !hostenv.FileExistsRegular(logoutMarkerPath(authFile)) {
			return true, authFile
		}
	}
	legacyDB := filepath.Join(p.svc.Host.AppDataDir(), "WorkBuddy", "User", "globalStorage", "state.vscdb")
	if hostenv.FileExistsRegular(legacyDB) {
		return true, legacyDB
	}
	return false, p.authFilePath()
}

func (p *Plugin) ImportLocal(ctx context.Context, target string) ([]spi.UpsertAccountCmd, error) {
	parts := []string{PartitionCN, PartitionGlobal}
	if strings.TrimSpace(target) != "" {
		parts = []string{NormalizePartition(target)}
	}
	var out []spi.UpsertAccountCmd
	var lastErr error
	for _, part := range parts {
		authFile := p.authFilePathFor(part)
		var secret string
		if hostenv.FileExistsRegular(authFile) && !hostenv.FileExistsRegular(logoutMarkerPath(authFile)) {
			raw, err := os.ReadFile(authFile)
			if err != nil {
				lastErr = fmt.Errorf("读取本机 %s 登录文件失败: %w", specForPartition(part).DisplayName, err)
				continue
			}
			secret = string(raw)
		} else if part == PartitionCN {
			legacy, err := readLegacyStateDB(p.svc.Host.AppDataDir())
			if err != nil || strings.TrimSpace(legacy) == "" {
				continue
			}
			secret = legacy
		} else {
			continue
		}
		parsed, err := p.parseLocalSecretFor(ctx, part, secret)
		if err != nil {
			lastErr = err
			continue
		}
		parsed.Partition = part
		if prof, pErr := p.fetchAccountsByToken(ctx, part, parsed.AccessToken); pErr == nil {
			parsed.UID = spi.NonEmptyOr(prof.UID, parsed.UID)
			parsed.Nickname = spi.NonEmptyOr(prof.Nickname, parsed.Nickname)
			if prof.Email != "" && prof.Email != "unknown" {
				parsed.Email = prof.Email
			}
			parsed.EnterpriseID = spi.NonEmptyOr(prof.EnterpriseID, parsed.EnterpriseID)
			parsed.EnterpriseName = spi.NonEmptyOr(prof.EnterpriseName, parsed.EnterpriseName)
			if parsed.ProfileRaw == nil {
				parsed.ProfileRaw = prof.ProfileRaw
			}
		}
		cmd := p.buildUpsertCmd(parsed)
		cmd.SetActive = len(out) == 0
		out = append(out, cmd)
	}
	if len(out) == 0 {
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, fmt.Errorf("未在本机检测到 WorkBuddy 登录态 (%s)", p.authFilePath())
	}
	return out, nil
}

func (p *Plugin) parseLocalSecretFor(ctx context.Context, partition, secret string) (wbUpsertInput, error) {
	trimmed := strings.TrimSpace(secret)
	var parsed map[string]any
	if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil && parsed != nil {
		if containsWBEncryptedWrapper(parsed) {
			key, kErr := p.getOfficialKeyFor(ctx, partition)
			if kErr != nil {
				return wbUpsertInput{}, kErr
			}
			if dErr := decodeWBSessionWithKey(parsed, key); dErr != nil {
				if dErr.Error() == wbKeyMismatchMsg {
					p.invalidateOfficialKey(partition)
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
		uid := spi.NonEmptyOr(hostenv.FirstString(parsed, "uid"), spi.NonEmptyOr(hostenv.FirstString(accObj, "uid", "id"), uidFromTok))
		nick := spi.NonEmptyOr(hostenv.FirstString(parsed, "nickname", "name"), hostenv.FirstString(accObj, "nickname", "label"))
		email := spi.NonEmptyOr(hostenv.FirstString(parsed, "email"), spi.NonEmptyOr(hostenv.FirstString(accObj, "email"), hostenv.FirstString(authObj, "email")))
		email = spi.NonEmptyOr(email, spi.NonEmptyOr(nick, spi.NonEmptyOr(uid, "unknown")))
		expAt := parseWBTokenExpiryMs(parsed)
		if expAt == 0 {
			expAt = parseWBTokenExpiryMs(authObj)
		}
		return wbUpsertInput{
			Email: email, UID: uid, Nickname: nick,
			EnterpriseID:   spi.NonEmptyOr(hostenv.FirstString(parsed, "enterpriseId", "enterprise_id"), hostenv.FirstString(accObj, "enterpriseId", "enterprise_id")),
			EnterpriseName: spi.NonEmptyOr(hostenv.FirstString(parsed, "enterpriseName", "enterprise_name"), hostenv.FirstString(accObj, "enterpriseName", "enterprise_name")),
			AccessToken:    cleanTok,
			RefreshToken:   spi.NonEmptyOr(hostenv.FirstString(parsed, "refreshToken", "refresh_token"), hostenv.FirstString(authObj, "refreshToken", "refresh_token")),
			TokenType:      spi.NonEmptyOr(hostenv.FirstString(parsed, "tokenType", "token_type"), spi.NonEmptyOr(hostenv.FirstString(authObj, "tokenType", "token_type"), "Bearer")),
			ExpiresAt:      expAt,
			Domain:         spi.NonEmptyOr(hostenv.FirstString(parsed, "domain"), hostenv.FirstString(authObj, "domain")),
			AuthRaw:        parsed, ProfileRaw: accObj,
		}, nil
	}
	uidFromTok, cleanTok := extractWBTokenParts(trimmed)
	if cleanTok == "" {
		return wbUpsertInput{}, errors.New("无法解析 WorkBuddy 登录凭据")
	}
	return wbUpsertInput{Email: spi.NonEmptyOr(uidFromTok, "unknown"), UID: uidFromTok, AccessToken: cleanTok, TokenType: "Bearer"}, nil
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
		if tok := hostenv.FirstString(obj, "token", "access_token", "accessToken"); tok != "" {
			return tok
		}
		if auth, ok := obj["auth"].(map[string]any); ok {
			if tok := hostenv.FirstString(auth, "accessToken", "access_token"); tok != "" {
				return tok
			}
		}
		for _, k := range []string{"session", "data"} {
			if sub, ok := obj[k]; ok {
				if tok := extractWBJSONAccessToken(sub); tok != "" {
					return tok
				}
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
	if prefix, suffix, ok := strings.Cut(trimmed, "+"); ok && strings.TrimSpace(suffix) != "" {
		return strings.TrimSpace(prefix), strings.TrimSpace(suffix)
	}
	if claims := hostenv.DecodeJWTPayload(trimmed); claims != nil {
		if sub, _ := claims["sub"].(string); strings.TrimSpace(sub) != "" {
			return strings.TrimSpace(sub), trimmed
		}
	}
	return "", trimmed
}

func (p *Plugin) SwitchAccount(ctx context.Context, acc spi.StoredAccount, opts spi.SwitchOptions) (spi.SwitchResult, error) {
	creds := p.openCredentials(acc)
	if strings.TrimSpace(creds.AccessToken) == "" {
		return spi.SwitchResult{}, errors.New("WorkBuddy 账号缺少有效 accessToken")
	}
	pl := decodePayload(acc)
	label := spi.NonEmptyOr(pl.Nickname, spi.NonEmptyOr(acc.DisplayName, spi.NonEmptyOr(acc.Identity, pl.UID)))
	restart := p.svc.Store.GetGlobalSettings(ctx).RestartOnSwitch
	if opts.RestartClient != nil {
		restart = *opts.RestartClient
	}
	taskID := "sw_" + spi.RandomHex(4)
	spec := specForPartition(pl.Partition)
	p.svc.SwitchSafety.EmitStage(taskID, 1, 4, label, "准备切号并留存快照")
	authFile := p.authFilePathFor(pl.Partition)
	snapID := p.svc.SwitchSafety.CaptureSnapshot(PlatformID, []string{authFile, logoutMarkerPath(authFile)}, nil)

	if restart {
		p.svc.SwitchSafety.EmitStage(taskID, 2, 4, label, "正在完整关闭 "+spec.DisplayName+" 客户端")
		_ = p.StopClient(ctx, pl.Partition)
	}
	p.svc.SwitchSafety.EmitStage(taskID, 3, 4, label, "正在原子写入 "+spec.DisplayName+" 登录态")
	if err := p.writeSessionToFile(ctx, authFile, acc, true); err != nil {
		return spi.SwitchResult{}, err
	}

	var restartWarn string
	restarted := false
	if restart {
		p.svc.SwitchSafety.EmitStage(taskID, 4, 4, label, "正在重新启动 "+spec.DisplayName)
		if err := p.LaunchClient(ctx, pl.Partition); err != nil {
			restartWarn = err.Error()
		} else {
			restarted = true
		}
	}
	p.svc.SwitchSafety.EmitDone(taskID, label, restartWarn)
	return spi.SwitchResult{
		Platform: PlatformID, AccountID: acc.ID, AccountLabel: label,
		SnapshotID: snapID, WrittenTarget: authFile, Restarted: restarted, RestartWarn: restartWarn,
	}, nil
}

func (p *Plugin) writeSessionToFile(ctx context.Context, authFile string, acc spi.StoredAccount, checkConcurrent bool) error {
	creds := p.openCredentials(acc)
	accessToken := strings.TrimSpace(creds.AccessToken)
	if accessToken == "" {
		return errors.New("WorkBuddy 账号缺少有效 accessToken")
	}
	if err := os.MkdirAll(filepath.Dir(authFile), 0o700); err != nil {
		return fmt.Errorf("准备 WorkBuddy 凭据目录失败: %w", err)
	}
	markerPath := logoutMarkerPath(authFile)
	var markerHashBefore [32]byte
	hasMarkerBefore := false
	if rawMarker, err := os.ReadFile(markerPath); err == nil {
		markerHashBefore = sha256.Sum256(rawMarker)
		hasMarkerBefore = true
	}
	var existingBytes []byte
	var existingHash [32]byte
	var existingJSON map[string]any
	hasExisting := false
	if raw, err := os.ReadFile(authFile); err == nil {
		existingBytes, existingHash, hasExisting = raw, sha256.Sum256(raw), true
		if uErr := json.Unmarshal(raw, &existingJSON); uErr != nil {
			return fmt.Errorf("现有 WorkBuddy 登录信息不是有效 JSON，已停止覆盖: %w", uErr)
		}
	}
	var authRaw, profileRaw map[string]any
	if creds.AuthRaw != "" {
		_ = json.Unmarshal([]byte(creds.AuthRaw), &authRaw)
	}
	if creds.ProfileRaw != "" {
		_ = json.Unmarshal([]byte(creds.ProfileRaw), &profileRaw)
	}

	pl := decodePayload(acc)
	encrypt := containsWBEncryptedWrapper(existingJSON) || containsWBEncryptedWrapper(authRaw) || containsWBEncryptedWrapper(profileRaw)
	var wbKey *wbOfficialKey
	if encrypt {
		var kErr error
		wbKey, kErr = p.getOfficialKeyFor(ctx, pl.Partition)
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

	session := buildWBClientSession(pl, accessToken, creds.RefreshToken, authRaw, profileRaw, existingJSON)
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
	if checkConcurrent && hasExisting {
		if curBytes, rErr := os.ReadFile(authFile); rErr == nil && !bytes.Equal(existingBytes, curBytes) && sha256.Sum256(curBytes) != existingHash {
			return errors.New("WorkBuddy 登录信息在切号期间被官方客户端更新，已停止覆盖，请重试")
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
	if hostenv.FirstString(authObj, "accessToken") != accessToken {
		return errors.New("校验 WorkBuddy 登录信息失败，未写入目标账号")
	}
	for _, reqKey := range []string{"account", "auth", "accounts", "allAccounts"} {
		if _, exists := verified[reqKey]; !exists {
			return fmt.Errorf("校验 WorkBuddy 登录信息失败，缺少官方字段 %s", reqKey)
		}
	}
	return nil
}

func buildWBClientSession(pl Payload, accessToken, refreshToken string, authRaw, profileRaw, existing map[string]any) map[string]any {
	accObj := hostenv.DeepCloneJSONMap(profileRaw)
	if accObj == nil && authRaw != nil {
		if nested, ok := authRaw["account"].(map[string]any); ok {
			accObj = hostenv.DeepCloneJSONMap(nested)
		}
	}
	if accObj == nil {
		accObj = map[string]any{}
	}
	if pl.UID != "" {
		accObj["uid"] = pl.UID
	}
	if pl.Nickname != "" {
		accObj["nickname"] = pl.Nickname
	}
	if pl.EnterpriseID != "" {
		accObj["enterpriseId"] = pl.EnterpriseID
	}
	if pl.EnterpriseName != "" {
		accObj["enterpriseName"] = pl.EnterpriseName
	}
	setDef := func(m map[string]any, k string, v any) {
		if _, ok := m[k]; !ok {
			m[k] = v
		}
	}
	setDef(accObj, "type", "personal")
	setDef(accObj, "accountType", "")
	setDef(accObj, "idp", "")
	setDef(accObj, "oneidAccountId", "")
	setDef(accObj, "areaInfoComplete", false)
	setDef(accObj, "isCurrentOneIdEnterprise", false)
	setDef(accObj, "isFirstLogin", false)
	accObj["lastLogin"], accObj["pluginEnabled"] = true, true
	setDef(accObj, "deployStatus", map[string]any{"statusCode": 0, "statusMsg": "", "detailMsg": ""})
	setDef(accObj, "sso", map[string]any{"domain": "", "domainModifiedTimes": 0})

	var authObj map[string]any
	if authRaw != nil {
		if nested, ok := authRaw["auth"].(map[string]any); ok {
			authObj = hostenv.DeepCloneJSONMap(nested)
		} else if _, hasTok := authRaw["accessToken"]; hasTok {
			authObj = hostenv.DeepCloneJSONMap(authRaw)
		}
	}
	if authObj == nil {
		authObj = map[string]any{}
	}
	nowMs := time.Now().UnixMilli()
	authObj["accessToken"], authObj["refreshToken"] = accessToken, refreshToken
	authObj["tokenType"], authObj["domain"], authObj["lastRefreshTime"] = spi.NonEmptyOr(pl.TokenType, "Bearer"), pl.Domain, nowMs
	if pl.ExpiresAt > 0 {
		authObj["expiresAt"] = pl.ExpiresAt
		authObj["expiresIn"] = max(int64(0), (pl.ExpiresAt-nowMs)/1000)
		refExp, ok := hostenv.JSONInt64Field(authObj, "refreshExpiresAt", "refresh_expires_at")
		if !ok || refExp <= 0 {
			refExp = pl.ExpiresAt
		}
		authObj["refreshExpiresAt"] = refExp
		authObj["refreshExpiresIn"] = max(int64(0), (refExp-nowMs)/1000)
	} else {
		setDef(authObj, "expiresIn", 0)
		setDef(authObj, "refreshExpiresIn", 0)
	}
	setDef(authObj, "scope", "openid profile offline_access email")

	base := existing
	if base == nil {
		base = authRaw
	}
	session := hostenv.DeepCloneJSONMap(base)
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
			if pl.UID != "" && hostenv.FirstString(m, "uid") == pl.UID {
				out = append(out, hostenv.DeepCloneJSONMap(accObj))
				found = true
			} else {
				cp := hostenv.DeepCloneJSONMap(m)
				cp["lastLogin"] = false
				out = append(out, cp)
			}
		}
		if !found {
			out = append(out, hostenv.DeepCloneJSONMap(accObj))
		}
		return out
	}
	for _, pair := range [][2]string{
		{"accessToken", "accessToken"}, {"access_token", "accessToken"}, {"token", "accessToken"},
		{"refreshToken", "refreshToken"}, {"refresh_token", "refreshToken"},
		{"tokenType", "tokenType"}, {"token_type", "tokenType"}, {"domain", "domain"}, {"scope", "scope"},
		{"expiresAt", "expiresAt"}, {"expires_at", "expiresAt"}, {"refreshExpiresAt", "refreshExpiresAt"},
		{"expiresIn", "expiresIn"}, {"refreshExpiresIn", "refreshExpiresIn"}, {"lastRefreshTime", "lastRefreshTime"},
	} {
		if _, exists := session[pair[0]]; exists {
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
	session["account"], session["auth"] = accObj, authObj
	session["accounts"], session["allAccounts"] = mergeList("accounts"), mergeList("allAccounts")
	return session
}

// --- InstanceCapable ---

func (p *Plugin) HostDataRoots() []string {
	if p.svc.Host == nil {
		return nil
	}
	return []string{filepath.Join(p.svc.Host.AppDataDir(), "WorkBuddy")}
}

func (p *Plugin) HostExtensionsDirs() []string {
	if p.svc.Host == nil {
		return nil
	}
	return []string{filepath.Join(p.svc.Host.HomeDir(), ".workbuddy", "extensions")}
}

func (p *Plugin) IsInstanceLocalStateReady(profileDir string) bool {
	for _, part := range []string{PartitionCN, PartitionGlobal} {
		af := instanceAuthFilePathFor(profileDir, part)
		if hostenv.FileExistsRegular(af) && !hostenv.FileExistsRegular(logoutMarkerPath(af)) {
			return true
		}
	}
	return false
}

func (p *Plugin) PreflightInstance(_ context.Context, _ spi.ManagedInstance, acc *spi.StoredAccount) []spi.InstancePreflightCheck {
	if acc != nil && acc.RequiresReauth {
		return []spi.InstancePreflightCheck{{Key: "wb_auth", Label: "WorkBuddy 凭据", Status: "block", Message: "账号需要重新授权"}}
	}
	return nil
}

func (p *Plugin) PrepareInstanceLaunch(ctx context.Context, req spi.InstanceLaunchPrepReq) (spi.InstanceLaunchSpec, error) {
	part := PartitionCN
	if strings.TrimSpace(req.Instance.TargetVariant) != "" {
		part = NormalizePartition(req.Instance.TargetVariant)
	} else if req.BoundAccount != nil {
		part = decodePayload(*req.BoundAccount).Partition
	}
	exe := p.resolveExecutableForPartition(req.CustomPaths, part)
	if exe.ExePath == "" {
		return spi.InstanceLaunchSpec{}, fmt.Errorf("未检测到本机 %s 可执行程序", specForPartition(part).DisplayName)
	}
	prof := req.Instance.ProfileDir
	if req.BoundAccount != nil && !req.UnboundBootstrap {
		if req.BoundAccount.RequiresReauth {
			return spi.InstanceLaunchSpec{}, errors.New("该 WorkBuddy 账号需要重新授权，已阻止启动多开实例")
		}
		accPart := decodePayload(*req.BoundAccount).Partition
		if accPart != part {
			return spi.InstanceLaunchSpec{}, fmt.Errorf("实例分区 (%s) 与绑定账号分区 (%s) 不一致，禁止跨区混写", part, accPart)
		}
		if err := p.writeSessionToFile(ctx, instanceAuthFilePathFor(prof, part), *req.BoundAccount, false); err != nil {
			return spi.InstanceLaunchSpec{}, err
		}
	}
	_ = fingerprint.ApplyVSCodeProxySettings(prof, req.EffectiveProxyURL, req.EffectiveProxy.Mode)
	extraEnv := append([]string{"HOME=" + prof, "USERPROFILE=" + prof, "LOCALAPPDATA=" + filepath.Join(prof, "localappdata")}, req.ProxyEnv...)
	args := append([]string{"--user-data-dir=" + prof}, req.ProxyFlags...)
	args = append(args, req.ExtraArgs...)
	return spi.InstanceLaunchSpec{
		ExePath: exe.ExePath, Args: args, WorkDir: req.Instance.WorkDir,
		ExtraEnv: extraEnv, RemoveEnv: req.ProxyRemoveEnv, ImageNames: specForPartition(part).ExeNames,
	}, nil
}

func (p *Plugin) ReconcileInstanceWriteback(ctx context.Context, profileDir string, acc spi.StoredAccount) bool {
	pl := decodePayload(acc)
	af := instanceAuthFilePathFor(profileDir, pl.Partition)
	if !hostenv.FileExistsRegular(af) || hostenv.FileExistsRegular(logoutMarkerPath(af)) {
		return false
	}
	raw, err := os.ReadFile(af)
	if err != nil || len(raw) == 0 {
		return false
	}
	parsed, err := p.parseLocalSecretFor(ctx, pl.Partition, string(raw))
	if err != nil || parsed.AccessToken == "" || parsed.ExpiresAt <= pl.ExpiresAt {
		return false
	}
	if pl.UID != "" && parsed.UID != "" && !strings.EqualFold(pl.UID, parsed.UID) {
		return false
	}
	creds := p.openCredentials(acc)
	creds.AccessToken = parsed.AccessToken
	if parsed.RefreshToken != "" {
		creds.RefreshToken = parsed.RefreshToken
	}
	pl.ExpiresAt = parsed.ExpiresAt
	sealed := p.sealCredentials(creds)
	_, err = p.svc.Store.ApplyAccountMutation(ctx, acc.ID, spi.AccountMutation{
		CredentialsSealed: &sealed, Payload: hostenv.MustMarshalJSON(pl),
	})
	return err == nil
}
