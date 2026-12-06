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
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/store"
	"mote/backend/internal/feature/aihub/providers"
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
	traeAuthDomainCN    = "www.trae.cn"
	traeAuthDomainIntl  = "www.trae.ai"
	traeAPIOriginCN     = "https://api.trae.cn"
	traeAPIOriginCNAlt  = "https://api.trae.com.cn"
	traeAPIOriginNormal = "https://grow-normal.trae.ai"
	traeAPIOriginSG     = "https://growsg-normal.trae.ai"
	traeAPIOriginUSTTP  = "https://grow-normal.traeapi.us"
)

type traeVariantSpec struct {
	Variant      string
	DisplayName  string
	DataDirName  string
	WindowsExes  []string
	ClientID     string
	IsCN         bool
	IsSolo       bool
	DefaultHost  string
	DefaultAPI   string
	AuthFrom     string
	PlatformCode string
}

var allTraeVariants = []string{model.TraeVariantCN, model.TraeVariantGlobal, model.TraeVariantSoloCN, model.TraeVariantSolo}

func traeSpecForVariant(variant string) traeVariantSpec {
	switch model.NormalizeTraeVariant(variant) {
	case model.TraeVariantGlobal:
		return traeVariantSpec{
			Variant: model.TraeVariantGlobal, DisplayName: "Trae", DataDirName: "Trae",
			WindowsExes: []string{"Trae.exe"}, ClientID: traeIDEClientID,
			IsCN: false, IsSolo: false, DefaultHost: "https://www.trae.ai",
			DefaultAPI: traeAPIOriginNormal, AuthFrom: "trae", PlatformCode: "IDE_PC",
		}
	case model.TraeVariantSoloCN:
		return traeVariantSpec{
			Variant: model.TraeVariantSoloCN, DisplayName: "TRAE SOLO CN", DataDirName: "TRAE SOLO CN",
			WindowsExes: []string{"TRAE SOLO CN.exe", "Trae Solo CN.exe"}, ClientID: traeSoloClientID,
			IsCN: true, IsSolo: true, DefaultHost: "https://www.trae.cn",
			DefaultAPI: traeAPIOriginCN, AuthFrom: "solo", PlatformCode: "SOLO_PC",
		}
	case model.TraeVariantSolo:
		return traeVariantSpec{
			Variant: model.TraeVariantSolo, DisplayName: "TRAE SOLO", DataDirName: "TRAE SOLO",
			WindowsExes: []string{"TRAE SOLO.exe", "Trae Solo.exe"}, ClientID: traeSoloClientID,
			IsCN: false, IsSolo: true, DefaultHost: "https://www.trae.ai",
			DefaultAPI: traeAPIOriginNormal, AuthFrom: "solo", PlatformCode: "SOLO_PC",
		}
	default:
		return traeVariantSpec{
			Variant: model.TraeVariantCN, DisplayName: "Trae CN", DataDirName: "Trae CN",
			WindowsExes: []string{"Trae CN.exe"}, ClientID: traeIDEClientID,
			IsCN: true, IsSolo: false, DefaultHost: "https://www.trae.cn",
			DefaultAPI: traeAPIOriginCN, AuthFrom: "trae", PlatformCode: "IDE_PC",
		}
	}
}

func (d *Driver) traeStoragePathForVariant(variant string) string {
	spec := traeSpecForVariant(variant)
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(d.deps.Env.HomeDir, "Library", "Application Support", spec.DataDirName, "User", "globalStorage", "storage.json")
	case "linux":
		return filepath.Join(d.deps.Env.HomeDir, ".config", spec.DataDirName, "User", "globalStorage", "storage.json")
	default:
		return filepath.Join(d.deps.Env.AppDataDir, spec.DataDirName, "User", "globalStorage", "storage.json")
	}
}

func (d *Driver) isTraeVariantRunning(variant string) bool {
	spec := traeSpecForVariant(variant)
	return d.deps.Host.ClientLauncher().IsAnyImageRunning(spec.WindowsExes)
}

func (d *Driver) detectTraeLocalCredential(variant string) (bool, string) {
	p := d.traeStoragePathForVariant(variant)
	if !providers.FileExistsRegular(p) {
		return false, p
	}
	if _, err := readTraeLocalAuth(p, variant); err == nil {
		return true, p
	}
	return false, p
}

func (d *Driver) detectAnyTraeLocalCredential() (bool, string, string) {
	for _, v := range allTraeVariants {
		if ok, p := d.detectTraeLocalCredential(v); ok {
			return true, p, v
		}
	}
	return false, d.traeStoragePathForVariant(model.TraeVariantCN), model.TraeVariantCN
}


func isTraeUserAuthKey(k string) bool {
	return strings.HasPrefix(k, traeAuthStoragePrefix) &&
		k != traeUserTagStorageKey &&
		!strings.HasPrefix(k, traeDeviceKeyStoragePrefix)
}

func readTraeLocalAuth(storagePath, variantHint string) (model.TraeUpsertInput, error) {
	raw, err := os.ReadFile(storagePath)
	if err != nil {
		return model.TraeUpsertInput{}, err
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil || root == nil {
		return model.TraeUpsertInput{}, errors.New("Trae storage.json 格式非法")
	}
	return extractTraeUpsertFromStorageRoot(root, variantHint)
}

func extractTraeUpsertFromStorageRoot(root map[string]any, variantHint string) (model.TraeUpsertInput, error) {
	var authKey string
	for k := range root {
		if isTraeUserAuthKey(k) {
			authKey = k
			break
		}
	}
	if authKey == "" {
		return model.TraeUpsertInput{}, errors.New("未在 Trae storage.json 找到登录凭据")
	}
	providerID := strings.TrimPrefix(authKey, traeAuthStoragePrefix)
	authRaw := parseTraeStorageObject(root[authKey])
	if authRaw == nil {
		return model.TraeUpsertInput{}, errors.New("解码 Trae 登录凭据失败")
	}
	serverRaw := parseTraeStorageObject(root[traeServerStoragePrefix+providerID])
	entRaw := parseTraeStorageObject(root[traeEntitlementStoragePrefix+providerID])

	accessTok := providers.FirstString(authRaw, "token", "accessToken", "access_token")
	if accessTok == "" {
		return model.TraeUpsertInput{}, errors.New("Trae 本地凭据缺少 accessToken")
	}
	refreshTok := providers.FirstString(authRaw, "refreshToken", "refresh_token")
	accObj, _ := authRaw["account"].(map[string]any)
	userID := model.NonEmptyOr(providers.FirstString(authRaw, "userId", "user_id", "uid"), providers.FirstString(accObj, "uid", "userId", "user_id"))
	email := model.NonEmptyOr(providers.FirstString(accObj, "email"), providers.FirstString(authRaw, "email"))
	if email == "" {
		email = "unknown"
	}
	nickname := model.NonEmptyOr(providers.FirstString(accObj, "username", "nickname", "name"), providers.FirstString(authRaw, "nickname", "name"))
	region := model.NonEmptyOr(providers.FirstString(accObj, "storeRegion", "aiRegion"), providers.FirstString(authRaw, "region", "aiRegion"))
	expiresAt := providers.ParseTimestampMs(authRaw["expiredAt"])
	if expiresAt == 0 {
		expiresAt = providers.ParseTimestampMs(authRaw["expiresAt"])
	}
	userTagRaw, _ := root[traeUserTagStorageKey].(string)
	var dk *model.TraeDeviceKeyPair
	for k, v := range root {
		if !strings.HasPrefix(k, traeDeviceKeyStoragePrefix) {
			continue
		}
		if obj := parseTraeStorageObject(v); obj != nil {
			priv := providers.FirstString(obj, "privateKeyPEM")
			pub := providers.FirstString(obj, "publicKeyPEM")
			if priv != "" && pub != "" {
				dk = &model.TraeDeviceKeyPair{PrivateKeyPEM: priv, PublicKeyPEM: pub}
				break
			}
		}
	}
	variant := detectTraeVariantFromMaps(variantHint, authRaw, serverRaw, entRaw)
	return model.TraeUpsertInput{
		Email:          strings.ToLower(strings.TrimSpace(email)),
		UserID:         userID,
		Nickname:       nickname,
		Variant:        variant,
		Region:         region,
		TokenType:      providers.FirstString(authRaw, "tokenType", "token_type"),
		ExpiresAt:      expiresAt,
		AccessToken:    accessTok,
		RefreshToken:   refreshTok,
		AuthRaw:        authRaw,
		EntitlementRaw: entRaw,
		ServerRaw:      serverRaw,
		UserTagRaw:     strings.TrimSpace(userTagRaw),
		DeviceKeyPair:  dk,
	}, nil
}

func detectTraeVariantFromMaps(hint string, maps ...map[string]any) string {
	h := strings.ToLower(strings.TrimSpace(hint))
	switch h {
	case model.TraeVariantCN, model.TraeVariantGlobal, model.TraeVariantSoloCN, model.TraeVariantSolo:
		return h
	}
	var explicit, clientID, domainHint, providerHint string
	for _, m := range maps {
		if m == nil {
			continue
		}
		if explicit == "" {
			explicit = providers.FirstString(m, "platformId", "platform_id", "variant")
		}
		if clientID == "" {
			clientID = providers.FirstString(m, "authClientId", "clientId", "ClientID")
		}
		if domainHint == "" {
			domainHint = providers.FirstString(m, "authDomain", "loginHost", "apiHost", "host")
		}
		if providerHint == "" {
			providerHint = providers.FirstString(m, "providerCode", "packageType", "platformName")
		}
	}
	switch strings.ToLower(strings.TrimSpace(explicit)) {
	case model.TraeVariantCN, "traecn":
		return model.TraeVariantCN
	case model.TraeVariantSoloCN, "traesolocn":
		return model.TraeVariantSoloCN
	case model.TraeVariantSolo, "traesolo":
		return model.TraeVariantSolo
	case model.TraeVariantGlobal:
		return model.TraeVariantGlobal
	}
	isSolo := clientID == traeSoloClientID || strings.Contains(strings.ToLower(providerHint), "solo")
	dl := strings.ToLower(domainHint)
	pl := strings.ToLower(providerHint)
	isCN := strings.Contains(dl, "trae.cn") || strings.Contains(dl, "trae.com.cn") ||
		pl == "cn" || strings.HasSuffix(pl, "_cn") || strings.Contains(pl, " cn")
	if isSolo && isCN {
		return model.TraeVariantSoloCN
	}
	if isSolo {
		return model.TraeVariantSolo
	}
	if isCN {
		return model.TraeVariantCN
	}
	if clientID == traeIDEClientID {
		return model.TraeVariantGlobal
	}
	return model.TraeVariantCN
}

func (d *Driver) importTraeFromLocal(ctx context.Context, variant string) error {
	variants := allTraeVariants
	if v := strings.TrimSpace(variant); v != "" && v != "all" && v != model.PlatformTrae {
		variants = []string{model.NormalizeTraeVariant(v)}
	}
	imported := 0
	var lastErr error
	var lastID string
	for _, v := range variants {
		p := d.traeStoragePathForVariant(v)
		if !providers.FileExistsRegular(p) {
			continue
		}
		in, err := readTraeLocalAuth(p, v)
		if err != nil {
			lastErr = err
			continue
		}
		acc, err := d.upsertTraeAccount(ctx, in)
		if err != nil {
			lastErr = err
			continue
		}
		imported++
		lastID = acc.ID
		_ = d.refreshTraeAccount(ctx, acc.ID)
	}
	if imported == 0 {
		if lastErr != nil {
			return lastErr
		}
		return fmt.Errorf("未在本机检测到 Trae 登录态（已扫描 Trae CN / Trae / TRAE SOLO CN / TRAE SOLO）")
	}
	d.deps.Repo.SetActiveAccount(ctx, model.PlatformTrae, lastID)
	d.deps.Host.InvalidateReconcileCache()
	return nil
}

func (d *Driver) importTraeTokens(ctx context.Context, text, variantHint string) (int, int, error) {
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
	if len(items) > 0 {
		added, updated := 0, 0
		for _, m := range items {
			if _, isNew, err := d.deps.Host.ImportEntryLocal(ctx, model.PlatformTrae, m, variantHint); err == nil {
				if isNew {
					added++
				} else {
					updated++
				}
			}
		}
		if added+updated == 0 {
			return 0, 0, errors.New("JSON 中未解析到有效的 Trae 凭据")
		}
		return added, updated, nil
	}
	// 逐行纯 token 粘贴
	added := 0
	for _, line := range strings.Split(trimmed, "\n") {
		tok := strings.TrimSpace(line)
		if tok == "" || strings.HasPrefix(tok, "#") {
			continue
		}
		in := model.TraeUpsertInput{
			Email:       "unknown",
			Variant:     model.NormalizeTraeVariant(variantHint),
			AccessToken: tok,
		}
		acc, err := d.upsertTraeAccount(ctx, in)
		if err == nil {
			added++
			_ = d.refreshTraeAccount(ctx, acc.ID)
		}
	}
	if added == 0 {
		return 0, 0, errors.New("未识别到有效的 Trae Token")
	}
	return added, 0, nil
}

func (d *Driver) upsertTraeAccount(ctx context.Context, in model.TraeUpsertInput) (model.StoredTraeAccount, error) {
	variant := model.NormalizeTraeVariant(in.Variant)
	now := time.Now().UnixMilli()

	sealJSON := func(v any) (string, error) {
		if v == nil {
			return "", nil
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return "", err
		}
		return d.deps.Env.SealSecret(string(raw))
	}

	atSealed, err := d.deps.Env.SealSecret(strings.TrimSpace(in.AccessToken))
	if err != nil {
		return model.StoredTraeAccount{}, err
	}
	rtSealed, err := d.deps.Env.SealSecret(strings.TrimSpace(in.RefreshToken))
	if err != nil {
		return model.StoredTraeAccount{}, err
	}
	authSealed, err := sealJSON(in.AuthRaw)
	if err != nil {
		return model.StoredTraeAccount{}, err
	}
	profSealed, err := sealJSON(in.ProfileRaw)
	if err != nil {
		return model.StoredTraeAccount{}, err
	}
	entSealed, err := sealJSON(in.EntitlementRaw)
	if err != nil {
		return model.StoredTraeAccount{}, err
	}
	usageSealed, err := sealJSON(in.UsageRaw)
	if err != nil {
		return model.StoredTraeAccount{}, err
	}
	srvSealed, err := sealJSON(in.ServerRaw)
	if err != nil {
		return model.StoredTraeAccount{}, err
	}
	var dkSealed string
	if in.DeviceKeyPair != nil && in.DeviceKeyPair.PrivateKeyPEM != "" {
		dkSealed, err = sealJSON(in.DeviceKeyPair)
		if err != nil {
			return model.StoredTraeAccount{}, err
		}
	}

	d.deps.Repo.Lock()
	defer d.deps.Repo.Unlock()

	var existing *model.StoredTraeAccount
	for i := range d.deps.Repo.StateLocked().TraeAccounts {
		a := &d.deps.Repo.StateLocked().TraeAccounts[i]
		if model.NormalizeTraeVariant(a.Variant) != variant {
			continue
		}
		if in.UserID != "" && a.UserID != "" && a.UserID == in.UserID {
			existing = a
			break
		}
		if in.UserID == "" && in.Email != "" && in.Email != "unknown" && strings.EqualFold(a.Email, in.Email) {
			existing = a
			break
		}
	}

	var rec model.StoredTraeAccount
	if existing != nil {
		rec = *existing
		rec.LastUsedAt = now
		rec.RequiresReauth = false
		rec.ReauthReason = ""
	} else {
		rec = model.StoredTraeAccount{
			ID:         "tr_" + model.RandomHex(6),
			Variant:    variant,
			CreatedAt:  now,
			LastUsedAt: now,
		}
	}
	if in.Email != "" && (rec.Email == "" || rec.Email == "unknown" || in.Email != "unknown") {
		rec.Email = in.Email
	}
	if rec.Email == "" {
		rec.Email = "unknown"
	}
	if in.UserID != "" {
		rec.UserID = in.UserID
	}
	if in.Nickname != "" {
		rec.Nickname = in.Nickname
	}
	if in.Region != "" {
		rec.Region = in.Region
	}
	if in.PlanType != "" {
		rec.PlanType = in.PlanType
	}
	if in.PlanResetAt > 0 {
		rec.PlanResetAt = in.PlanResetAt
	}
	if in.TokenType != "" {
		rec.TokenType = in.TokenType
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
	if authSealed != "" {
		rec.AuthRawSealed = authSealed
	}
	if profSealed != "" {
		rec.ProfileRawSealed = profSealed
	}
	if entSealed != "" {
		rec.EntitlementRawSealed = entSealed
	}
	if usageSealed != "" {
		rec.UsageRawSealed = usageSealed
	}
	if srvSealed != "" {
		rec.ServerRawSealed = srvSealed
	}
	if in.UserTagRaw != "" {
		rec.UserTagRaw = in.UserTagRaw
	}
	if dkSealed != "" {
		rec.DeviceKeyPairSealed = dkSealed
	}
	if in.UsageRaw != nil || in.EntitlementRaw != nil || in.ServerRaw != nil {
		rec.Quota = parseTraeQuota(variant, in.UsageRaw, in.EntitlementRaw, in.ServerRaw, rec.PlanType, rec.PlanResetAt)
	}
	store.UpsertTraeLocked(d.deps.Repo.StateLocked(), rec)
	if err := d.deps.Repo.SaveLocked(ctx); err != nil {
		return model.StoredTraeAccount{}, err
	}
	return rec, nil
}

