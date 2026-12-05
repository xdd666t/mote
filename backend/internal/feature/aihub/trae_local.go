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

var allTraeVariants = []string{TraeVariantCN, TraeVariantGlobal, TraeVariantSoloCN, TraeVariantSolo}

func traeSpecForVariant(variant string) traeVariantSpec {
	switch normalizeTraeVariant(variant) {
	case TraeVariantGlobal:
		return traeVariantSpec{
			Variant: TraeVariantGlobal, DisplayName: "Trae", DataDirName: "Trae",
			WindowsExes: []string{"Trae.exe"}, ClientID: traeIDEClientID,
			IsCN: false, IsSolo: false, DefaultHost: "https://www.trae.ai",
			DefaultAPI: traeAPIOriginNormal, AuthFrom: "trae", PlatformCode: "IDE_PC",
		}
	case TraeVariantSoloCN:
		return traeVariantSpec{
			Variant: TraeVariantSoloCN, DisplayName: "TRAE SOLO CN", DataDirName: "TRAE SOLO CN",
			WindowsExes: []string{"TRAE SOLO CN.exe", "Trae Solo CN.exe"}, ClientID: traeSoloClientID,
			IsCN: true, IsSolo: true, DefaultHost: "https://www.trae.cn",
			DefaultAPI: traeAPIOriginCN, AuthFrom: "solo", PlatformCode: "SOLO_PC",
		}
	case TraeVariantSolo:
		return traeVariantSpec{
			Variant: TraeVariantSolo, DisplayName: "TRAE SOLO", DataDirName: "TRAE SOLO",
			WindowsExes: []string{"TRAE SOLO.exe", "Trae Solo.exe"}, ClientID: traeSoloClientID,
			IsCN: false, IsSolo: true, DefaultHost: "https://www.trae.ai",
			DefaultAPI: traeAPIOriginNormal, AuthFrom: "solo", PlatformCode: "SOLO_PC",
		}
	default:
		return traeVariantSpec{
			Variant: TraeVariantCN, DisplayName: "Trae CN", DataDirName: "Trae CN",
			WindowsExes: []string{"Trae CN.exe"}, ClientID: traeIDEClientID,
			IsCN: true, IsSolo: false, DefaultHost: "https://www.trae.cn",
			DefaultAPI: traeAPIOriginCN, AuthFrom: "trae", PlatformCode: "IDE_PC",
		}
	}
}

func (r *Runtime) traeStoragePathForVariant(variant string) string {
	spec := traeSpecForVariant(variant)
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(r.homeDir, "Library", "Application Support", spec.DataDirName, "User", "globalStorage", "storage.json")
	case "linux":
		return filepath.Join(r.homeDir, ".config", spec.DataDirName, "User", "globalStorage", "storage.json")
	default:
		return filepath.Join(r.appDataDir, spec.DataDirName, "User", "globalStorage", "storage.json")
	}
}

func (r *Runtime) isTraeVariantRunning(variant string) bool {
	spec := traeSpecForVariant(variant)
	return r.launcher().IsAnyImageRunning(spec.WindowsExes)
}

func (r *Runtime) detectTraeLocalCredential(variant string) (bool, string) {
	p := r.traeStoragePathForVariant(variant)
	if !fileExistsRegular(p) {
		return false, p
	}
	if _, err := readTraeLocalAuth(p, variant); err == nil {
		return true, p
	}
	return false, p
}

func (r *Runtime) detectAnyTraeLocalCredential() (bool, string, string) {
	for _, v := range allTraeVariants {
		if ok, p := r.detectTraeLocalCredential(v); ok {
			return true, p, v
		}
	}
	return false, r.traeStoragePathForVariant(TraeVariantCN), TraeVariantCN
}

type traeUpsertInput struct {
	Email          string
	UserID         string
	Nickname       string
	Variant        string
	Region         string
	PlanType       string
	PlanResetAt    int64
	TokenType      string
	ExpiresAt      int64
	AccessToken    string
	RefreshToken   string
	AuthRaw        map[string]any
	ProfileRaw     map[string]any
	EntitlementRaw map[string]any
	UsageRaw       map[string]any
	ServerRaw      map[string]any
	UserTagRaw     string
	DeviceKeyPair  *traeDeviceKeyPair
}

func isTraeUserAuthKey(k string) bool {
	return strings.HasPrefix(k, traeAuthStoragePrefix) &&
		k != traeUserTagStorageKey &&
		!strings.HasPrefix(k, traeDeviceKeyStoragePrefix)
}

func readTraeLocalAuth(storagePath, variantHint string) (traeUpsertInput, error) {
	raw, err := os.ReadFile(storagePath)
	if err != nil {
		return traeUpsertInput{}, err
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil || root == nil {
		return traeUpsertInput{}, errors.New("Trae storage.json 格式非法")
	}
	return extractTraeUpsertFromStorageRoot(root, variantHint)
}

func extractTraeUpsertFromStorageRoot(root map[string]any, variantHint string) (traeUpsertInput, error) {
	var authKey string
	for k := range root {
		if isTraeUserAuthKey(k) {
			authKey = k
			break
		}
	}
	if authKey == "" {
		return traeUpsertInput{}, errors.New("未在 Trae storage.json 找到登录凭据")
	}
	providerID := strings.TrimPrefix(authKey, traeAuthStoragePrefix)
	authRaw := parseTraeStorageObject(root[authKey])
	if authRaw == nil {
		return traeUpsertInput{}, errors.New("解码 Trae 登录凭据失败")
	}
	serverRaw := parseTraeStorageObject(root[traeServerStoragePrefix+providerID])
	entRaw := parseTraeStorageObject(root[traeEntitlementStoragePrefix+providerID])

	accessTok := firstString(authRaw, "token", "accessToken", "access_token")
	if accessTok == "" {
		return traeUpsertInput{}, errors.New("Trae 本地凭据缺少 accessToken")
	}
	refreshTok := firstString(authRaw, "refreshToken", "refresh_token")
	accObj, _ := authRaw["account"].(map[string]any)
	userID := nonEmptyOr(firstString(authRaw, "userId", "user_id", "uid"), firstString(accObj, "uid", "userId", "user_id"))
	email := nonEmptyOr(firstString(accObj, "email"), firstString(authRaw, "email"))
	if email == "" {
		email = "unknown"
	}
	nickname := nonEmptyOr(firstString(accObj, "username", "nickname", "name"), firstString(authRaw, "nickname", "name"))
	region := nonEmptyOr(firstString(accObj, "storeRegion", "aiRegion"), firstString(authRaw, "region", "aiRegion"))
	expiresAt := parseTraeTimestampMs(authRaw["expiredAt"])
	if expiresAt == 0 {
		expiresAt = parseTraeTimestampMs(authRaw["expiresAt"])
	}
	userTagRaw, _ := root[traeUserTagStorageKey].(string)
	var dk *traeDeviceKeyPair
	for k, v := range root {
		if !strings.HasPrefix(k, traeDeviceKeyStoragePrefix) {
			continue
		}
		if obj := parseTraeStorageObject(v); obj != nil {
			priv := firstString(obj, "privateKeyPEM")
			pub := firstString(obj, "publicKeyPEM")
			if priv != "" && pub != "" {
				dk = &traeDeviceKeyPair{PrivateKeyPEM: priv, PublicKeyPEM: pub}
				break
			}
		}
	}
	variant := detectTraeVariantFromMaps(variantHint, authRaw, serverRaw, entRaw)
	return traeUpsertInput{
		Email:          strings.ToLower(strings.TrimSpace(email)),
		UserID:         userID,
		Nickname:       nickname,
		Variant:        variant,
		Region:         region,
		TokenType:      firstString(authRaw, "tokenType", "token_type"),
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
	case TraeVariantCN, TraeVariantGlobal, TraeVariantSoloCN, TraeVariantSolo:
		return h
	}
	var explicit, clientID, domainHint, providerHint string
	for _, m := range maps {
		if m == nil {
			continue
		}
		if explicit == "" {
			explicit = firstString(m, "platformId", "platform_id", "variant")
		}
		if clientID == "" {
			clientID = firstString(m, "authClientId", "clientId", "ClientID")
		}
		if domainHint == "" {
			domainHint = firstString(m, "authDomain", "loginHost", "apiHost", "host")
		}
		if providerHint == "" {
			providerHint = firstString(m, "providerCode", "packageType", "platformName")
		}
	}
	switch strings.ToLower(strings.TrimSpace(explicit)) {
	case TraeVariantCN, "traecn":
		return TraeVariantCN
	case TraeVariantSoloCN, "traesolocn":
		return TraeVariantSoloCN
	case TraeVariantSolo, "traesolo":
		return TraeVariantSolo
	case TraeVariantGlobal:
		return TraeVariantGlobal
	}
	isSolo := clientID == traeSoloClientID || strings.Contains(strings.ToLower(providerHint), "solo")
	dl := strings.ToLower(domainHint)
	pl := strings.ToLower(providerHint)
	isCN := strings.Contains(dl, "trae.cn") || strings.Contains(dl, "trae.com.cn") ||
		pl == "cn" || strings.HasSuffix(pl, "_cn") || strings.Contains(pl, " cn")
	if isSolo && isCN {
		return TraeVariantSoloCN
	}
	if isSolo {
		return TraeVariantSolo
	}
	if isCN {
		return TraeVariantCN
	}
	if clientID == traeIDEClientID {
		return TraeVariantGlobal
	}
	return TraeVariantCN
}

func parseTraeTimestampMs(v any) int64 {
	switch x := v.(type) {
	case float64:
		n := int64(x)
		if n <= 0 {
			return 0
		}
		if n > 10_000_000_000 {
			return n
		}
		return n * 1000
	case int64:
		if x <= 0 {
			return 0
		}
		if x > 10_000_000_000 {
			return x
		}
		return x * 1000
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0
		}
		if ms := parseISO8601Ms(s); ms > 0 {
			return ms
		}
		if n, err := json.Number(s).Int64(); err == nil && n > 0 {
			if n > 10_000_000_000 {
				return n
			}
			return n * 1000
		}
	}
	return 0
}

func (r *Runtime) importTraeFromLocal(ctx context.Context, variant string) error {
	variants := allTraeVariants
	if v := strings.TrimSpace(variant); v != "" && v != "all" && v != PlatformTrae {
		variants = []string{normalizeTraeVariant(v)}
	}
	imported := 0
	var lastErr error
	var lastID string
	for _, v := range variants {
		p := r.traeStoragePathForVariant(v)
		if !fileExistsRegular(p) {
			continue
		}
		in, err := readTraeLocalAuth(p, v)
		if err != nil {
			lastErr = err
			continue
		}
		acc, err := r.upsertTraeAccount(ctx, in)
		if err != nil {
			lastErr = err
			continue
		}
		imported++
		lastID = acc.ID
		_ = r.refreshTraeAccount(ctx, acc.ID)
	}
	if imported == 0 {
		if lastErr != nil {
			return lastErr
		}
		return fmt.Errorf("未在本机检测到 Trae 登录态（已扫描 Trae CN / Trae / TRAE SOLO CN / TRAE SOLO）")
	}
	r.setActiveAccount(ctx, PlatformTrae, lastID)
	r.invalidateReconcileCache()
	return nil
}

func (r *Runtime) importTraeTokens(ctx context.Context, text, variantHint string) (int, int, error) {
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
			if _, isNew, err := r.importTraeEntryLocal(ctx, m, variantHint); err == nil {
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
		in := traeUpsertInput{
			Email:       "unknown",
			Variant:     normalizeTraeVariant(variantHint),
			AccessToken: tok,
		}
		acc, err := r.upsertTraeAccount(ctx, in)
		if err == nil {
			added++
			_ = r.refreshTraeAccount(ctx, acc.ID)
		}
	}
	if added == 0 {
		return 0, 0, errors.New("未识别到有效的 Trae Token")
	}
	return added, 0, nil
}

func (r *Runtime) upsertTraeAccount(ctx context.Context, in traeUpsertInput) (storedTraeAccount, error) {
	variant := normalizeTraeVariant(in.Variant)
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
		return storedTraeAccount{}, err
	}
	rtSealed, err := r.sealSecret(strings.TrimSpace(in.RefreshToken))
	if err != nil {
		return storedTraeAccount{}, err
	}
	authSealed, err := sealJSON(in.AuthRaw)
	if err != nil {
		return storedTraeAccount{}, err
	}
	profSealed, err := sealJSON(in.ProfileRaw)
	if err != nil {
		return storedTraeAccount{}, err
	}
	entSealed, err := sealJSON(in.EntitlementRaw)
	if err != nil {
		return storedTraeAccount{}, err
	}
	usageSealed, err := sealJSON(in.UsageRaw)
	if err != nil {
		return storedTraeAccount{}, err
	}
	srvSealed, err := sealJSON(in.ServerRaw)
	if err != nil {
		return storedTraeAccount{}, err
	}
	var dkSealed string
	if in.DeviceKeyPair != nil && in.DeviceKeyPair.PrivateKeyPEM != "" {
		dkSealed, err = sealJSON(in.DeviceKeyPair)
		if err != nil {
			return storedTraeAccount{}, err
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	var existing *storedTraeAccount
	for i := range r.state.TraeAccounts {
		a := &r.state.TraeAccounts[i]
		if normalizeTraeVariant(a.Variant) != variant {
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

	var rec storedTraeAccount
	if existing != nil {
		rec = *existing
		rec.LastUsedAt = now
		rec.RequiresReauth = false
		rec.ReauthReason = ""
	} else {
		rec = storedTraeAccount{
			ID:         "tr_" + randomHex(6),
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
	r.upsertTraeLocked(rec)
	if err := r.saveStateLocked(ctx); err != nil {
		return storedTraeAccount{}, err
	}
	return rec, nil
}

