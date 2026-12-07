package trae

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

	"mote/backend/internal/ai/fingerprint"
	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/persistence"
)

const (
	traeAuthStoragePrefix        = "iCubeAuthInfo://"
	traeDeviceKeyStoragePrefix   = "iCubeAuthInfo://icube-dc:"
	traeUserTagStorageKey        = "iCubeAuthInfo://usertag"
	traeServerStoragePrefix      = "iCubeServerData://"
	traeEntitlementStoragePrefix = "iCubeEntitlementInfo://"
	traeDefaultProviderID        = "icube.cloudide"

	traeIDEClientID     = "ono9krqynydwx5"
	traeSoloClientID    = "en1oxy7wnw8j9n"
	traeLegacySecret    = "-"
	traeDefaultIDEVer   = "3.5.66"
	traeAPIOriginCN     = "https://api.trae.cn"
	traeAPIOriginCNAlt  = "https://api.trae.com.cn"
	traeAPIOriginNormal = "https://grow-normal.trae.ai"
	traeAPIOriginSG     = "https://growsg-normal.trae.ai"
	traeAPIOriginUSTTP  = "https://grow-normal.traeapi.us"
)

type variantSpec struct {
	Variant, DisplayName, DataDirName string
	WindowsExes                       []string
	ClientID, DefaultHost, DefaultAPI string
	AuthFrom, PlatformCode            string
	IsCN, IsSolo                      bool
}

func specForVariant(variant string) variantSpec {
	switch NormalizeVariant(variant) {
	case VariantGlobal:
		return variantSpec{
			Variant: VariantGlobal, DisplayName: "Trae", DataDirName: "Trae", WindowsExes: []string{"Trae.exe"},
			ClientID: traeIDEClientID, DefaultHost: "https://www.trae.ai", DefaultAPI: traeAPIOriginNormal, AuthFrom: "trae", PlatformCode: "IDE_PC",
		}
	case VariantSoloCN:
		return variantSpec{
			Variant: VariantSoloCN, DisplayName: "TRAE SOLO CN", DataDirName: "TRAE SOLO CN", WindowsExes: []string{"TRAE SOLO CN.exe", "Trae Solo CN.exe"},
			ClientID: traeSoloClientID, IsCN: true, IsSolo: true, DefaultHost: "https://www.trae.cn", DefaultAPI: traeAPIOriginCN, AuthFrom: "solo", PlatformCode: "SOLO_PC",
		}
	case VariantSolo:
		return variantSpec{
			Variant: VariantSolo, DisplayName: "TRAE SOLO", DataDirName: "TRAE SOLO", WindowsExes: []string{"TRAE SOLO.exe", "Trae Solo.exe"},
			ClientID: traeSoloClientID, IsSolo: true, DefaultHost: "https://www.trae.ai", DefaultAPI: traeAPIOriginNormal, AuthFrom: "solo", PlatformCode: "SOLO_PC",
		}
	default:
		return variantSpec{
			Variant: VariantCN, DisplayName: "Trae CN", DataDirName: "Trae CN", WindowsExes: []string{"Trae CN.exe"},
			ClientID: traeIDEClientID, IsCN: true, DefaultHost: "https://www.trae.cn", DefaultAPI: traeAPIOriginCN, AuthFrom: "trae", PlatformCode: "IDE_PC",
		}
	}
}

type upsertInput struct {
	Email, UserID, Nickname, Variant, Region, PlanType, TokenType, UserTagRaw string
	AccessToken, RefreshToken                                                 string
	PlanResetAt, ExpiresAt                                                    int64
	AuthRaw, ProfileRaw, EntitlementRaw, UsageRaw, ServerRaw                  map[string]any
	DeviceKeyPair                                                             *DeviceKeyPair
}

func (p *Plugin) buildUpsertCmd(in upsertInput, reauthID string) spi.UpsertAccountCmd {
	variant := NormalizeVariant(in.Variant)
	marshalStr := func(v any) string {
		if v == nil {
			return ""
		}
		if b, err := json.Marshal(v); err == nil {
			return string(b)
		}
		return ""
	}
	creds := Credentials{
		AccessToken: strings.TrimSpace(in.AccessToken), RefreshToken: strings.TrimSpace(in.RefreshToken),
		AuthRaw: marshalStr(in.AuthRaw), ProfileRaw: marshalStr(in.ProfileRaw),
		EntitlementRaw: marshalStr(in.EntitlementRaw), UsageRaw: marshalStr(in.UsageRaw),
		ServerRaw: marshalStr(in.ServerRaw),
	}
	if in.DeviceKeyPair != nil && in.DeviceKeyPair.PrivateKeyPEM != "" {
		creds.DeviceKeyPair = marshalStr(in.DeviceKeyPair)
	}
	pl := Payload{
		UserID: in.UserID, Nickname: in.Nickname, Variant: variant, Region: in.Region,
		PlanType: in.PlanType, PlanResetAt: in.PlanResetAt, TokenType: in.TokenType,
		ExpiresAt: in.ExpiresAt, UserTagRaw: in.UserTagRaw,
	}
	var quotaRaw json.RawMessage
	if in.UsageRaw != nil || in.EntitlementRaw != nil || in.ServerRaw != nil {
		quotaRaw = hostenv.MustMarshalJSON(parseTraeQuota(variant, in.UsageRaw, in.EntitlementRaw, in.ServerRaw, in.PlanType, in.PlanResetAt))
	}
	seed := variant + ":" + spi.NonEmptyOr(in.UserID, spi.NonEmptyOr(in.Email, in.AccessToken))
	id := spi.NonEmptyOr(strings.TrimSpace(reauthID), spi.StableID("tr", seed))
	email := strings.ToLower(strings.TrimSpace(spi.NonEmptyOr(in.Email, "unknown")))
	return spi.UpsertAccountCmd{
		ID: id, Platform: PlatformID, Identity: email, DisplayName: in.Nickname, PartitionKey: variant,
		CredentialsSealed: p.sealCredentials(creds), Payload: hostenv.MustMarshalJSON(pl), Quota: quotaRaw, MarkUsed: true,
	}
}

func (p *Plugin) storagePathForVariant(variant string) string {
	spec := specForVariant(variant)
	baseDir := p.svc.Host.AppDataDir()
	switch runtime.GOOS {
	case "darwin":
		baseDir = filepath.Join(p.svc.Host.HomeDir(), "Library", "Application Support")
	case "linux":
		baseDir = filepath.Join(p.svc.Host.HomeDir(), ".config")
	}
	primary := filepath.Join(baseDir, spec.DataDirName, "User", "globalStorage", "storage.json")
	if hostenv.FileExistsRegular(primary) {
		return primary
	}
	// Trae 国内/工作版兼容 TraeWork 目录回退
	if spec.Variant == VariantCN {
		alt := filepath.Join(baseDir, "TraeWork", "User", "globalStorage", "storage.json")
		if hostenv.FileExistsRegular(alt) {
			return alt
		}
	}
	return primary
}

func isTraeUserAuthKey(k string) bool {
	return strings.HasPrefix(k, traeAuthStoragePrefix) && k != traeUserTagStorageKey && !strings.HasPrefix(k, traeDeviceKeyStoragePrefix)
}

func readTraeLocalAuth(storagePath, variantHint string) (upsertInput, error) {
	raw, err := os.ReadFile(storagePath)
	if err != nil {
		return upsertInput{}, err
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil || root == nil {
		return upsertInput{}, errors.New("Trae storage.json 格式非法")
	}
	authKey := ""
	for k := range root {
		if isTraeUserAuthKey(k) {
			authKey = k
			break
		}
	}
	if authKey == "" {
		return upsertInput{}, errors.New("未在 Trae storage.json 找到登录凭据")
	}
	providerID := strings.TrimPrefix(authKey, traeAuthStoragePrefix)
	authRaw := parseTraeStorageObject(root[authKey])
	if authRaw == nil {
		return upsertInput{}, errors.New("解码 Trae 登录凭据失败")
	}
	serverRaw := parseTraeStorageObject(root[traeServerStoragePrefix+providerID])
	entRaw := parseTraeStorageObject(root[traeEntitlementStoragePrefix+providerID])
	accessTok := hostenv.FirstString(authRaw, "token", "accessToken", "access_token")
	if accessTok == "" {
		return upsertInput{}, errors.New("Trae 本地凭据缺少 accessToken")
	}
	accObj, _ := authRaw["account"].(map[string]any)
	uid := spi.NonEmptyOr(hostenv.FirstString(authRaw, "userId", "user_id", "uid"), hostenv.FirstString(accObj, "uid", "userId", "user_id"))
	email := spi.NonEmptyOr(hostenv.FirstString(accObj, "email"), spi.NonEmptyOr(hostenv.FirstString(authRaw, "email"), "unknown"))
	nick := spi.NonEmptyOr(hostenv.FirstString(accObj, "username", "nickname", "name"), hostenv.FirstString(authRaw, "nickname", "name"))
	region := spi.NonEmptyOr(hostenv.FirstString(accObj, "storeRegion", "aiRegion"), hostenv.FirstString(authRaw, "region", "aiRegion"))
	expAt := hostenv.ParseTimestampMs(authRaw["expiredAt"])
	if expAt == 0 {
		expAt = hostenv.ParseTimestampMs(authRaw["expiresAt"])
	}
	userTagRaw, _ := root[traeUserTagStorageKey].(string)
	var dk *DeviceKeyPair
	for k, v := range root {
		if strings.HasPrefix(k, traeDeviceKeyStoragePrefix) {
			if obj := parseTraeStorageObject(v); obj != nil {
				if priv, pub := hostenv.FirstString(obj, "privateKeyPEM"), hostenv.FirstString(obj, "publicKeyPEM"); priv != "" && pub != "" {
					dk = &DeviceKeyPair{PrivateKeyPEM: priv, PublicKeyPEM: pub}
					break
				}
			}
		}
	}
	return upsertInput{
		Email: strings.ToLower(strings.TrimSpace(email)), UserID: uid, Nickname: nick,
		Variant: detectTraeVariantFromMaps(variantHint, authRaw, serverRaw, entRaw), Region: region,
		TokenType: hostenv.FirstString(authRaw, "tokenType", "token_type"), ExpiresAt: expAt,
		AccessToken: accessTok, RefreshToken: hostenv.FirstString(authRaw, "refreshToken", "refresh_token"),
		AuthRaw: authRaw, EntitlementRaw: entRaw, ServerRaw: serverRaw, UserTagRaw: strings.TrimSpace(userTagRaw), DeviceKeyPair: dk,
	}, nil
}

func detectTraeVariantFromMaps(hint string, maps ...map[string]any) string {
	switch strings.ToLower(strings.TrimSpace(hint)) {
	case VariantCN, VariantGlobal, VariantSoloCN, VariantSolo:
		return strings.ToLower(strings.TrimSpace(hint))
	}
	var explicit, clientID, domainHint, provHint string
	for _, m := range maps {
		if m == nil {
			continue
		}
		explicit = spi.NonEmptyOr(explicit, hostenv.FirstString(m, "platformId", "platform_id", "variant"))
		clientID = spi.NonEmptyOr(clientID, hostenv.FirstString(m, "authClientId", "clientId", "ClientID"))
		domainHint = spi.NonEmptyOr(domainHint, hostenv.FirstString(m, "authDomain", "loginHost", "apiHost", "host"))
		provHint = spi.NonEmptyOr(provHint, hostenv.FirstString(m, "providerCode", "packageType", "platformName"))
	}
	switch strings.ToLower(strings.TrimSpace(explicit)) {
	case VariantCN, "traecn":
		return VariantCN
	case VariantSoloCN, "traesolocn":
		return VariantSoloCN
	case VariantSolo, "traesolo":
		return VariantSolo
	case VariantGlobal:
		return VariantGlobal
	}
	isSolo := clientID == traeSoloClientID || strings.Contains(strings.ToLower(provHint), "solo")
	dl, pl := strings.ToLower(domainHint), strings.ToLower(provHint)
	isCN := strings.Contains(dl, "trae.cn") || strings.Contains(dl, "trae.com.cn") || pl == "cn" || strings.HasSuffix(pl, "_cn")
	if isSolo && isCN {
		return VariantSoloCN
	}
	if isSolo {
		return VariantSolo
	}
	if isCN {
		return VariantCN
	}
	if clientID == traeIDEClientID {
		return VariantGlobal
	}
	return VariantCN
}

func (p *Plugin) ImportLocal(_ context.Context, target string) ([]spi.UpsertAccountCmd, error) {
	variants := allTraeVariants
	if v := strings.TrimSpace(target); v != "" && v != "all" && v != PlatformID {
		variants = []string{NormalizeVariant(v)}
	}
	var cmds []spi.UpsertAccountCmd
	var lastErr error
	for _, v := range variants {
		sp := p.storagePathForVariant(v)
		if !hostenv.FileExistsRegular(sp) {
			continue
		}
		in, err := readTraeLocalAuth(sp, v)
		if err != nil {
			lastErr = err
			continue
		}
		cmd := p.buildUpsertCmd(in, "")
		cmd.SetActive = true
		cmds = append(cmds, cmd)
	}
	if len(cmds) == 0 {
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, errors.New("未在本机检测到 Trae 登录态（已扫描 Trae CN / Trae / TRAE SOLO CN / TRAE SOLO）")
	}
	return cmds, nil
}

func (p *Plugin) ImportTokens(ctx context.Context, text, variantHint string) (int, int, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return 0, 0, errors.New("请输入 Trae Token 或导出 JSON")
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
	added, updated := 0, 0
	if len(items) > 0 {
		for _, m := range items {
			if cmd, ok, err := p.ClaimImportItem(m, spi.NonEmptyOr(variantHint, PlatformID)); err == nil && ok {
				if acc, isNew, uErr := p.svc.Store.UpsertAccount(ctx, cmd); uErr == nil {
					if isNew {
						added++
					} else {
						updated++
					}
					_ = p.svc.Events.TriggerRefreshAccount(ctx, PlatformID, acc.ID, true)
				}
			}
		}
		if added+updated == 0 {
			return 0, 0, errors.New("JSON 中未解析到有效的 Trae 凭据")
		}
		return added, updated, nil
	}
	for _, line := range strings.Split(trimmed, "\n") {
		tok := strings.TrimSpace(line)
		if tok == "" || strings.HasPrefix(tok, "#") {
			continue
		}
		cmd := p.buildUpsertCmd(upsertInput{Email: "unknown", Variant: NormalizeVariant(variantHint), AccessToken: tok}, "")
		if acc, isNew, uErr := p.svc.Store.UpsertAccount(ctx, cmd); uErr == nil {
			if isNew {
				added++
			} else {
				updated++
			}
			_ = p.svc.Events.TriggerRefreshAccount(ctx, PlatformID, acc.ID, true)
		}
	}
	if added+updated == 0 {
		return 0, 0, errors.New("未识别到有效的 Trae Token")
	}
	return added, updated, nil
}

func (p *Plugin) SwitchAccount(ctx context.Context, acc spi.StoredAccount, opts spi.SwitchOptions) (spi.SwitchResult, error) {
	pl := decodePayload(acc)
	spec := specForVariant(pl.Variant)
	storPath := p.storagePathForVariant(pl.Variant)
	label := spi.NonEmptyOr(pl.Nickname, spi.NonEmptyOr(acc.DisplayName, spi.NonEmptyOr(acc.Identity, pl.UserID)))
	restart := p.svc.Store.GetGlobalSettings(ctx).RestartOnSwitch
	if opts.RestartClient != nil {
		restart = *opts.RestartClient
	}
	taskID := "sw_" + spi.RandomHex(4)
	p.svc.SwitchSafety.EmitStage(taskID, 1, 4, label, "留存 Trae 快照")
	snapID := p.svc.SwitchSafety.CaptureSnapshot(PlatformID, []string{storPath}, nil)
	if restart {
		p.svc.SwitchSafety.EmitStage(taskID, 2, 4, label, "正在关闭 "+spec.DisplayName)
		_ = p.StopClient(ctx, pl.Variant)
	}
	p.svc.SwitchSafety.EmitStage(taskID, 3, 4, label, "正在加密注入 "+spec.DisplayName+" storage.json")
	if err := p.injectToStoragePath(storPath, acc); err != nil {
		return spi.SwitchResult{}, err
	}
	var warn string
	restarted := false
	if restart {
		p.svc.SwitchSafety.EmitStage(taskID, 4, 4, label, "正在启动 "+spec.DisplayName)
		if err := p.LaunchClient(ctx, pl.Variant); err != nil {
			warn = err.Error()
		} else {
			restarted = true
		}
	}
	p.svc.SwitchSafety.EmitDone(taskID, label, warn)
	return spi.SwitchResult{
		Platform: PlatformID, AccountID: acc.ID, AccountLabel: label,
		SnapshotID: snapID, WrittenTarget: storPath, Restarted: restarted, RestartWarn: warn,
	}, nil
}

func (p *Plugin) injectToStoragePath(storagePath string, acc spi.StoredAccount) error {
	creds := p.openCredentials(acc)
	accessTok := strings.TrimSpace(creds.AccessToken)
	if accessTok == "" {
		return errors.New("Trae 账号缺少 accessToken，无法切号")
	}
	refreshTok := strings.TrimSpace(creds.RefreshToken)
	pl := decodePayload(acc)
	authRaw := parseJSONStr(creds.AuthRaw)
	if authRaw == nil {
		authRaw = map[string]any{}
	}
	serverRaw, entRaw, dkRaw := parseJSONStr(creds.ServerRaw), parseJSONStr(creds.EntitlementRaw), parseJSONStr(creds.DeviceKeyPair)

	if hostenv.FileExistsRegular(storagePath) {
		if local, err := readTraeLocalAuth(storagePath, pl.Variant); err == nil {
			if ((pl.UserID != "" && local.UserID == pl.UserID) || (acc.Identity != "" && acc.Identity != "unknown" && strings.EqualFold(acc.Identity, local.Email))) &&
				local.ExpiresAt > pl.ExpiresAt && local.AccessToken != "" {
				accessTok = local.AccessToken
				refreshTok = spi.NonEmptyOr(local.RefreshToken, refreshTok)
			}
		}
	}

	root := map[string]any{}
	if raw, err := os.ReadFile(storagePath); err == nil {
		_ = json.Unmarshal(raw, &root)
	}
	providerID := traeDefaultProviderID
	for k := range root {
		if isTraeUserAuthKey(k) {
			providerID = strings.TrimPrefix(k, traeAuthStoragePrefix)
			break
		}
	}
	spec := specForVariant(pl.Variant)
	authRaw["token"], authRaw["accessToken"] = accessTok, accessTok
	if refreshTok != "" {
		authRaw["refreshToken"] = refreshTok
	}
	if pl.UserID != "" {
		authRaw["userId"] = pl.UserID
	}
	if pl.ExpiresAt > 0 {
		authRaw["expiredAt"] = time.UnixMilli(pl.ExpiresAt).UTC().Format(time.RFC3339Nano)
	}
	authRaw["authClientId"], authRaw["platformId"] = spec.ClientID, spec.Variant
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
	if pl.UserID != "" {
		accObj["uid"] = pl.UserID
	}
	if acc.Identity != "" && acc.Identity != "unknown" {
		accObj["email"] = acc.Identity
	}
	if pl.Nickname != "" {
		accObj["username"] = pl.Nickname
	}
	authRaw["account"] = accObj

	encodedAuth, err := encodeTraeCipherJSON(authRaw)
	if err != nil {
		return err
	}
	root[traeAuthStoragePrefix+providerID] = encodedAuth
	if dkRaw != nil {
		devID := hostenv.FirstString(authRaw, "deviceId", "device_id")
		if devInfo, ok := authRaw["deviceInfo"].(map[string]any); ok && devID == "" {
			devID = hostenv.FirstString(devInfo, "DeviceID")
		}
		if devID == "" {
			for k := range root {
				if strings.HasPrefix(k, traeDeviceKeyStoragePrefix) {
					devID = strings.TrimPrefix(k, traeDeviceKeyStoragePrefix)
					break
				}
			}
		}
		if devID != "" {
			if encDK, e := encodeTraeCipherJSON(dkRaw); e == nil {
				root[traeDeviceKeyStoragePrefix+devID] = encDK
			}
		}
	}
	if entRaw != nil {
		if b, e := json.Marshal(entRaw); e == nil {
			root[traeEntitlementStoragePrefix+providerID] = string(b)
		}
	}
	if serverRaw != nil {
		if b, e := json.Marshal(serverRaw); e == nil {
			root[traeServerStoragePrefix+providerID] = string(b)
		}
	}
	if pl.UserID != "" {
		tagMap := map[string]string{}
		if rawUT, ok := root[traeUserTagStorageKey].(string); ok {
			if dec := decodeTraeUserTagMap(rawUT); dec != nil {
				tagMap = dec
			}
		}
		tagVal := "row"
		if spec.IsCN {
			tagVal = "cn"
		}
		if pl.UserTagRaw != "" {
			if dec := decodeTraeUserTagMap(pl.UserTagRaw); dec != nil && dec[pl.UserID] != "" {
				tagVal = dec[pl.UserID]
			} else if !strings.Contains(pl.UserTagRaw, "{") && len(pl.UserTagRaw) < 32 {
				tagVal = strings.ToLower(strings.TrimSpace(pl.UserTagRaw))
			}
		}
		tagMap[pl.UserID] = tagVal
		if encUT, e := encodeTraeCipherJSON(tagMap); e == nil {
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
	return persistence.AtomicWriteFile(storagePath, out, 0o600)
}

func parseJSONStr(s string) map[string]any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var m map[string]any
	if json.Unmarshal([]byte(s), &m) != nil {
		return nil
	}
	return m
}

// --- InstanceCapable ---

func (p *Plugin) HostDataRoots() []string {
	if p.svc.Host == nil {
		return nil
	}
	var out []string
	for _, v := range allTraeVariants {
		out = append(out, filepath.Join(p.svc.Host.AppDataDir(), specForVariant(v).DataDirName))
	}
	return out
}

func (p *Plugin) HostExtensionsDirs() []string {
	if p.svc.Host == nil {
		return nil
	}
	return []string{filepath.Join(p.svc.Host.HomeDir(), ".trae-cn", "extensions"), filepath.Join(p.svc.Host.HomeDir(), ".trae", "extensions")}
}

func (p *Plugin) IsInstanceLocalStateReady(profileDir string) bool {
	_, err := readTraeLocalAuth(filepath.Join(profileDir, "User", "globalStorage", "storage.json"), VariantCN)
	return err == nil
}

func (p *Plugin) PreflightInstance(_ context.Context, _ spi.ManagedInstance, acc *spi.StoredAccount) []spi.InstancePreflightCheck {
	if acc != nil && acc.RequiresReauth {
		return []spi.InstancePreflightCheck{{Key: "trae_auth", Label: "Trae 凭据", Status: "block", Message: "账号需要重新授权"}}
	}
	return nil
}

func (p *Plugin) PrepareInstanceLaunch(_ context.Context, req spi.InstanceLaunchPrepReq) (spi.InstanceLaunchSpec, error) {
	variant := VariantCN
	if strings.TrimSpace(req.Instance.TargetVariant) != "" {
		variant = NormalizeVariant(req.Instance.TargetVariant)
	}
	if req.BoundAccount != nil && !req.UnboundBootstrap {
		variant = decodePayload(*req.BoundAccount).Variant
		sp := filepath.Join(req.Instance.ProfileDir, "User", "globalStorage", "storage.json")
		if err := p.injectToStoragePath(sp, *req.BoundAccount); err != nil {
			return spi.InstanceLaunchSpec{}, err
		}
	}
	exe := p.resolveVariantExecutable(variant, req.CustomPaths)
	if exe.ExePath == "" {
		return spi.InstanceLaunchSpec{}, fmt.Errorf("未检测到 %s 可执行程序", specForVariant(variant).DisplayName)
	}
	_ = fingerprint.ApplyVSCodeProxySettings(req.Instance.ProfileDir, req.EffectiveProxyURL, req.EffectiveProxy.Mode)
	args := append([]string{"--user-data-dir=" + req.Instance.ProfileDir}, req.ProxyFlags...)
	args = append(args, req.ExtraArgs...)
	return spi.InstanceLaunchSpec{
		ExePath: exe.ExePath, Args: args, WorkDir: req.Instance.WorkDir,
		ExtraEnv: req.ProxyEnv, RemoveEnv: req.ProxyRemoveEnv,
	}, nil
}

func (p *Plugin) ReconcileInstanceWriteback(ctx context.Context, profileDir string, acc spi.StoredAccount) bool {
	pl := decodePayload(acc)
	local, err := readTraeLocalAuth(filepath.Join(profileDir, "User", "globalStorage", "storage.json"), pl.Variant)
	if err != nil || local.AccessToken == "" || local.ExpiresAt <= pl.ExpiresAt {
		return false
	}
	if !((pl.UserID != "" && local.UserID == pl.UserID) || (acc.Identity != "" && acc.Identity != "unknown" && strings.EqualFold(acc.Identity, local.Email))) {
		return false
	}
	creds := p.openCredentials(acc)
	creds.AccessToken = local.AccessToken
	if local.RefreshToken != "" {
		creds.RefreshToken = local.RefreshToken
	}
	pl.ExpiresAt = local.ExpiresAt
	sealed := p.sealCredentials(creds)
	_, err = p.svc.Store.ApplyAccountMutation(ctx, acc.ID, spi.AccountMutation{CredentialsSealed: &sealed, Payload: hostenv.MustMarshalJSON(pl)})
	return err == nil
}
