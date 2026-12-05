package aihub

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

func (r *Runtime) importTraeEntryLocal(ctx context.Context, m map[string]any, hint string) (string, bool, error) {
	accessTok := firstString(m, "access_token", "accessToken", "token")
	refreshTok := firstString(m, "refresh_token", "refreshToken")
	authRaw, _ := m["trae_auth_raw"].(map[string]any)
	if authRaw == nil {
		if s, ok := m["authRaw"].(string); ok && s != "" {
			_ = json.Unmarshal([]byte(s), &authRaw)
		}
	}
	if accessTok == "" && authRaw != nil {
		accessTok = firstString(authRaw, "token", "accessToken", "access_token")
	}
	if refreshTok == "" && authRaw != nil {
		refreshTok = firstString(authRaw, "refreshToken", "refresh_token")
	}
	if accessTok == "" && refreshTok == "" {
		return "", false, errors.New("Trae 记录缺少 access_token")
	}
	profRaw, _ := m["trae_profile_raw"].(map[string]any)
	entRaw, _ := m["trae_entitlement_raw"].(map[string]any)
	usageRaw, _ := m["trae_usage_raw"].(map[string]any)
	srvRaw, _ := m["trae_server_raw"].(map[string]any)

	variantHint := nonEmptyOr(firstString(m, "_mote_variant", "variant", "platform_id", "platformId"), hint)
	variant := detectTraeVariantFromMaps(variantHint, m, authRaw, profRaw, srvRaw, entRaw)
	uid := firstString(m, "user_id", "userId", "uid")
	email := strings.ToLower(nonEmptyOr(firstString(m, "email"), "unknown"))

	var existed bool
	r.mu.RLock()
	for _, a := range r.state.TraeAccounts {
		if normalizeTraeVariant(a.Variant) == variant &&
			((uid != "" && a.UserID == uid) || (uid == "" && email != "unknown" && strings.EqualFold(a.Email, email))) {
			existed = true
			break
		}
	}
	r.mu.RUnlock()

	var dk *traeDeviceKeyPair
	if dkMap, ok := m["device_key_pair"].(map[string]any); ok {
		if priv := firstString(dkMap, "privateKeyPEM"); priv != "" {
			dk = &traeDeviceKeyPair{PrivateKeyPEM: priv, PublicKeyPEM: firstString(dkMap, "publicKeyPEM")}
		}
	} else if s, ok := m["deviceKeyPair"].(string); ok && s != "" {
		var tmp traeDeviceKeyPair
		if json.Unmarshal([]byte(s), &tmp) == nil && tmp.PrivateKeyPEM != "" {
			dk = &tmp
		}
	}

	acc, err := r.upsertTraeAccount(ctx, traeUpsertInput{
		Email:          email,
		UserID:         uid,
		Nickname:       firstString(m, "nickname"),
		Variant:        variant,
		Region:         firstString(m, "region"),
		PlanType:       firstString(m, "plan_type", "planType"),
		PlanResetAt:    parseTraeTimestampMs(m["plan_reset_at"]),
		TokenType:      firstString(m, "token_type", "tokenType"),
		ExpiresAt:      parseTraeTimestampMs(m["expires_at"]),
		AccessToken:    accessTok,
		RefreshToken:   refreshTok,
		AuthRaw:        authRaw,
		ProfileRaw:     profRaw,
		EntitlementRaw: entRaw,
		UsageRaw:       usageRaw,
		ServerRaw:      srvRaw,
		UserTagRaw:     firstString(m, "trae_usertag_raw", "userTagRaw"),
		DeviceKeyPair:  dk,
	})
	if err != nil {
		return "", false, err
	}
	r.applyImportedMetaLocked(ctx, PlatformTrae, acc.ID, m)
	return acc.ID, !existed, nil
}

func (r *Runtime) importQoderEntryLocal(ctx context.Context, m map[string]any, hint string) (string, bool, error) {
	info, _ := m["auth_user_info_raw"].(map[string]any)
	if info == nil {
		info, _ = m["user_info_raw"].(map[string]any)
	}
	if info == nil {
		info, _ = m["userInfo"].(map[string]any)
	}
	if info == nil {
		info, _ = m["user"].(map[string]any)
	}
	if info == nil {
		if s, ok := m["userInfoRaw"].(string); ok && s != "" {
			_ = json.Unmarshal([]byte(s), &info)
		}
	}
	plan, _ := m["auth_user_plan_raw"].(map[string]any)
	if plan == nil {
		plan, _ = m["userPlan"].(map[string]any)
	}
	usage, _ := m["auth_credit_usage_raw"].(map[string]any)
	if usage == nil {
		usage, _ = m["creditUsage"].(map[string]any)
	}

	chHint := nonEmptyOr(firstString(m, "_mote_channel", "channel"), hint)
	if chHint != "" {
		if err := validateQoderChannelMarker(info, plan, chHint); err != nil {
			return "", false, err
		}
		if err := validateQoderChannelMarker(m, nil, chHint); err != nil {
			return "", false, err
		}
	}
	ch := detectQoderChannelFromMaps(chHint, info, plan)
	if info != nil {
		if err := validateQoderChannelMarker(info, plan, ch); err != nil {
			return "", false, err
		}
	}

	accessTok := nonEmptyOr(firstString(m, "access_token", "accessToken", "token"), firstString(info, "token", "securityOauthToken", "accessToken", "access_token"))
	refreshTok := nonEmptyOr(firstString(m, "refresh_token", "refreshToken"), firstString(info, "refreshToken", "refresh_token"))
	if accessTok == "" && refreshTok == "" {
		return "", false, errors.New("Qoder 记录缺少 token")
	}
	uid := nonEmptyOr(firstString(m, "user_id", "userId", "uid"), firstString(info, "id", "user_id", "uid"))
	email := strings.ToLower(nonEmptyOr(firstString(m, "email"), nonEmptyOr(firstString(info, "email"), "unknown@qoder.local")))

	var existed bool
	r.mu.RLock()
	for _, a := range r.state.QoderAccounts {
		if normalizeQoderChannel(a.Channel) == ch &&
			((uid != "" && strings.EqualFold(a.UserID, uid)) || (uid == "" && email != "unknown@qoder.local" && strings.EqualFold(a.Email, email))) {
			existed = true
			break
		}
	}
	r.mu.RUnlock()

	acc, err := r.upsertQoderAccount(ctx, qoderUpsertInput{
		Email:          email,
		UserID:         uid,
		DisplayName:    nonEmptyOr(firstString(m, "display_name", "displayName", "name"), firstString(info, "name", "nickname")),
		Channel:        ch,
		PlanType:       firstString(m, "plan_type", "planType"),
		ExpiresAt:      parseQoderMillis(firstNonNil(m["expires_at"], m["expiresAt"], info["expireTime"])),
		AccessToken:    accessTok,
		RefreshToken:   refreshTok,
		UserInfoRaw:    info,
		UserPlanRaw:    plan,
		CreditUsageRaw: usage,
	})
	if err != nil {
		return "", false, err
	}
	r.applyImportedMetaLocked(ctx, PlatformQoder, acc.ID, m)
	return acc.ID, !existed, nil
}

func (r *Runtime) importKiroEntryLocal(ctx context.Context, m map[string]any) (string, bool, error) {
	authRaw, _ := m["kiro_auth_token_raw"].(map[string]any)
	if authRaw == nil {
		if s, ok := m["authRaw"].(string); ok && s != "" {
			_ = json.Unmarshal([]byte(s), &authRaw)
		}
	}
	profRaw, _ := m["kiro_profile_raw"].(map[string]any)
	usageRaw, _ := m["kiro_usage_raw"].(map[string]any)

	accessTok := nonEmptyOr(firstString(m, "access_token", "accessToken"), firstString(authRaw, "accessToken", "access_token"))
	refreshTok := nonEmptyOr(firstString(m, "refresh_token", "refreshToken"), firstString(authRaw, "refreshToken", "refresh_token"))
	if accessTok == "" && refreshTok == "" {
		return "", false, errors.New("Kiro 记录缺少 access_token 或 refresh_token")
	}
	uid := firstString(m, "user_id", "userId")
	email := strings.ToLower(nonEmptyOr(firstString(m, "email"), "unknown@kiro.local"))
	var existed bool
	r.mu.RLock()
	for _, a := range r.state.KiroAccounts {
		if (uid != "" && strings.EqualFold(a.UserID, uid)) || (email != "unknown@kiro.local" && strings.EqualFold(a.Email, email)) {
			existed = true
			break
		}
	}
	r.mu.RUnlock()

	authMethod := nonEmptyOr(firstString(m, "auth_method", "authMethod"), firstString(authRaw, "authMethod"))
	if authMethod == "" {
		if firstString(m, "issuer_url", "issuerUrl", "client_id", "clientId") != "" {
			authMethod = "IdC"
		} else {
			authMethod = "social"
		}
	}
	issuerURL := nonEmptyOr(firstString(m, "issuer_url", "issuerUrl", "startUrl"), firstString(authRaw, "startUrl", "issuerUrl"))
	hash := firstString(m, "client_id_hash", "clientIdHash")
	if hash == "" && authRaw != nil {
		hash = firstString(authRaw, "clientIdHash")
	}
	if hash == "" && issuerURL != "" {
		hash = computeKiroClientIDHash(issuerURL)
	}
	clientSecret := firstString(m, "client_secret", "clientSecret")
	if clientSecret == "" && authRaw != nil {
		clientSecret = firstString(authRaw, "clientSecret")
		if clientSecret == "" {
			if reg, ok := authRaw["clientRegistration"].(map[string]any); ok {
				clientSecret = firstString(reg, "clientSecret")
			}
		}
	}

	acc, err := r.upsertKiroAccount(ctx, kiroUpsertInput{
		Email:         email,
		UserID:        uid,
		LoginProvider: firstString(m, "login_provider", "loginProvider"),
		AuthMethod:    authMethod,
		IDCRegion:     nonEmptyOr(firstString(m, "idc_region", "idcRegion"), "us-east-1"),
		IssuerURL:     issuerURL,
		ClientID:      nonEmptyOr(firstString(m, "client_id", "clientId"), firstString(authRaw, "clientId")),
		ClientIDHash:  hash,
		Scopes:        firstString(m, "scopes"),
		LoginHint:     firstString(m, "login_hint", "loginHint"),
		TokenType:     nonEmptyOr(firstString(m, "token_type", "tokenType"), "Bearer"),
		ExpiresAt:     parseTraeTimestampMs(firstNonNil(m["expires_at"], m["expiresAt"])),
		Status:        firstString(m, "status"),
		StatusReason:  firstString(m, "status_reason", "statusReason"),
		AccessToken:   accessTok,
		RefreshToken:  refreshTok,
		ClientSecret:  clientSecret,
		AuthRaw:       authRaw,
		ProfileRaw:    profRaw,
		UsageRaw:      usageRaw,
	})
	if err != nil {
		return "", false, err
	}
	r.applyImportedMetaLocked(ctx, PlatformKiro, acc.ID, m)
	return acc.ID, !existed, nil
}

func (r *Runtime) importCursorEntryLocal(ctx context.Context, m map[string]any) (string, bool, error) {
	rawTok := firstString(m, "access_token", "accessToken", "token")
	accessTok, uidFromCookie := normalizeCursorAccessToken(rawTok)
	if accessTok == "" {
		return "", false, errors.New("Cursor 记录缺少 access_token")
	}
	refreshTok := firstString(m, "refresh_token", "refreshToken")
	authID := nonEmptyOr(firstString(m, "auth_id", "authId"), nonEmptyOr(extractCursorAuthIDFromJWT(accessTok), uidFromCookie))
	email := strings.ToLower(nonEmptyOr(firstString(m, "email"), "unknown@cursor.local"))
	var existed bool
	r.mu.RLock()
	for _, a := range r.state.CursorAccounts {
		if (authID != "" && strings.EqualFold(a.AuthID, authID)) || (email != "unknown@cursor.local" && strings.EqualFold(a.Email, email)) {
			existed = true
			break
		}
	}
	r.mu.RUnlock()

	authRaw, _ := m["cursor_auth_raw"].(map[string]any)
	usageRaw, _ := m["cursor_usage_raw"].(map[string]any)
	acc, err := r.upsertCursorAccount(ctx, cursorUpsertInput{
		Email:              email,
		AuthID:             authID,
		Name:               firstString(m, "name"),
		MembershipType:     firstString(m, "membership_type", "membershipType", "plan_type"),
		SubscriptionStatus: firstString(m, "subscription_status", "subscriptionStatus"),
		SignUpType:         firstString(m, "sign_up_type", "signUpType"),
		Status:             firstString(m, "status"),
		StatusReason:       firstString(m, "status_reason", "statusReason"),
		AccessToken:        accessTok,
		RefreshToken:       refreshTok,
		AuthRaw:            authRaw,
		UsageRaw:           usageRaw,
	})
	if err != nil {
		return "", false, err
	}
	r.applyImportedMetaLocked(ctx, PlatformCursor, acc.ID, m)
	return acc.ID, !existed, nil
}

func (r *Runtime) applyImportedMetaLocked(ctx context.Context, plat, id string, m map[string]any) {
	tags := extractStringSliceField(m, "tags")
	notes := firstString(m, "notes", "account_note")
	gid := firstString(m, "_mote_group_id")
	if len(tags) == 0 && notes == "" && gid == "" {
		return
	}
	r.mu.Lock()
	var notesPtr *string
	if notes != "" {
		notesPtr = &notes
	}
	r.updateNewPlatformMetaLocked(plat, id, gid, tags, notesPtr)
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
}

func firstNonNil(vals ...any) any {
	for _, v := range vals {
		if v != nil {
			return v
		}
	}
	return nil
}

func (r *Runtime) toTraeCockpitExportItem(a storedTraeAccount) map[string]any {
	item := map[string]any{
		"id":           a.ID,
		"email":        a.Email,
		"user_id":      a.UserID,
		"nickname":     a.Nickname,
		"variant":      normalizeTraeVariant(a.Variant),
		"platform_id":  normalizeTraeVariant(a.Variant),
		"region":       a.Region,
		"plan_type":    a.PlanType,
		"access_token": r.openSecret(a.AccessTokenSealed),
		"token_type":   a.TokenType,
		"expires_at":   a.ExpiresAt / 1000,
		"created_at":   a.CreatedAt / 1000,
		"last_used":    a.LastUsedAt / 1000,
	}
	if rt := r.openSecret(a.RefreshTokenSealed); rt != "" {
		item["refresh_token"] = rt
	}
	if len(a.Tags) > 0 {
		item["tags"] = a.Tags
	}
	if a.Notes != "" {
		item["notes"] = a.Notes
	}
	if a.UserTagRaw != "" {
		item["trae_usertag_raw"] = a.UserTagRaw
	}
	if m := r.unsealJSONMap(a.AuthRawSealed); m != nil {
		item["trae_auth_raw"] = m
	}
	if m := r.unsealJSONMap(a.ProfileRawSealed); m != nil {
		item["trae_profile_raw"] = m
	}
	if m := r.unsealJSONMap(a.EntitlementRawSealed); m != nil {
		item["trae_entitlement_raw"] = m
	}
	if m := r.unsealJSONMap(a.UsageRawSealed); m != nil {
		item["trae_usage_raw"] = m
	}
	if m := r.unsealJSONMap(a.ServerRawSealed); m != nil {
		item["trae_server_raw"] = m
	}
	if m := r.unsealJSONMap(a.DeviceKeyPairSealed); m != nil {
		item["device_key_pair"] = m
	}
	return item
}

func (r *Runtime) toQoderCockpitExportItem(a storedQoderAccount) map[string]any {
	item := map[string]any{
		"id":           a.ID,
		"email":        a.Email,
		"user_id":      a.UserID,
		"display_name": a.DisplayName,
		"channel":      normalizeQoderChannel(a.Channel),
		"plan_type":    a.PlanType,
		"access_token": r.openSecret(a.AccessTokenSealed),
		"expires_at":   a.ExpiresAt,
		"created_at":   a.CreatedAt / 1000,
		"last_used":    a.LastUsedAt / 1000,
	}
	if rt := r.openSecret(a.RefreshTokenSealed); rt != "" {
		item["refresh_token"] = rt
	}
	if len(a.Tags) > 0 {
		item["tags"] = a.Tags
	}
	if a.Notes != "" {
		item["notes"] = a.Notes
	}
	if m := r.unsealJSONMap(a.UserInfoRawSealed); m != nil {
		item["auth_user_info_raw"] = m
	}
	if m := r.unsealJSONMap(a.UserPlanRawSealed); m != nil {
		item["auth_user_plan_raw"] = m
	}
	if m := r.unsealJSONMap(a.CreditUsageRawSealed); m != nil {
		item["auth_credit_usage_raw"] = m
	}
	return item
}

func (r *Runtime) toKiroCockpitExportItem(a storedKiroAccount) map[string]any {
	item := map[string]any{
		"id":             a.ID,
		"email":          a.Email,
		"user_id":        a.UserID,
		"login_provider": a.LoginProvider,
		"auth_method":    a.AuthMethod,
		"idc_region":     a.IDCRegion,
		"issuer_url":     a.IssuerURL,
		"client_id":      a.ClientID,
		"client_id_hash": a.ClientIDHash,
		"token_type":     a.TokenType,
		"expires_at":     a.ExpiresAt / 1000,
		"status":         a.Status,
		"status_reason":  a.StatusReason,
		"access_token":   r.openSecret(a.AccessTokenSealed),
		"created_at":     a.CreatedAt / 1000,
		"last_used":      a.LastUsedAt / 1000,
	}
	if rt := r.openSecret(a.RefreshTokenSealed); rt != "" {
		item["refresh_token"] = rt
	}
	if cs := r.openSecret(a.ClientSecretSealed); cs != "" {
		item["client_secret"] = cs
	}
	if len(a.Tags) > 0 {
		item["tags"] = a.Tags
	}
	if a.Notes != "" {
		item["notes"] = a.Notes
	}
	if m := r.unsealJSONMap(a.AuthRawSealed); m != nil {
		item["kiro_auth_token_raw"] = m
	}
	if m := r.unsealJSONMap(a.ProfileRawSealed); m != nil {
		item["kiro_profile_raw"] = m
	}
	if m := r.unsealJSONMap(a.UsageRawSealed); m != nil {
		item["kiro_usage_raw"] = m
	}
	return item
}

func (r *Runtime) toCursorCockpitExportItem(a storedCursorAccount) map[string]any {
	item := map[string]any{
		"id":                  a.ID,
		"email":               a.Email,
		"auth_id":             a.AuthID,
		"name":                a.Name,
		"membership_type":     a.MembershipType,
		"subscription_status": a.SubscriptionStatus,
		"sign_up_type":        a.SignUpType,
		"status":              a.Status,
		"status_reason":       a.StatusReason,
		"access_token":        r.openSecret(a.AccessTokenSealed),
		"created_at":          a.CreatedAt / 1000,
		"last_used":           a.LastUsedAt / 1000,
	}
	if rt := r.openSecret(a.RefreshTokenSealed); rt != "" {
		item["refresh_token"] = rt
	}
	if len(a.Tags) > 0 {
		item["tags"] = a.Tags
	}
	if a.Notes != "" {
		item["notes"] = a.Notes
	}
	if m := r.unsealJSONMap(a.AuthRawSealed); m != nil {
		item["cursor_auth_raw"] = m
	}
	if m := r.unsealJSONMap(a.UsageRawSealed); m != nil {
		item["cursor_usage_raw"] = m
	}
	return item
}

func (r *Runtime) buildCockpitAccountTransferBundleAll(codex, ag, wb, trae, qoder, kiro, cursor []any) map[string]any {
	platforms := map[string]any{
		"codex":       map[string]any{"account_count": len(codex), "exported_data": codex},
		"antigravity": map[string]any{"account_count": len(ag), "exported_data": ag},
		"workbuddy":   map[string]any{"account_count": len(wb), "exported_data": wb},
	}
	if len(trae) > 0 {
		byVar := map[string][]any{}
		for _, el := range trae {
			if m, ok := el.(map[string]any); ok {
				v := normalizeTraeVariant(firstString(m, "variant", "platform_id"))
				byVar[v] = append(byVar[v], m)
			}
		}
		for k, list := range byVar {
			platforms[k] = map[string]any{"account_count": len(list), "exported_data": list}
		}
	}
	if len(qoder) > 0 {
		byCh := map[string][]any{}
		for _, el := range qoder {
			if m, ok := el.(map[string]any); ok {
				c := normalizeQoderChannel(firstString(m, "channel"))
				byCh[c] = append(byCh[c], m)
			}
		}
		for k, list := range byCh {
			platforms[k] = map[string]any{"account_count": len(list), "exported_data": list}
		}
	}
	if len(kiro) > 0 {
		platforms["kiro"] = map[string]any{"account_count": len(kiro), "exported_data": kiro}
	}
	if len(cursor) > 0 {
		platforms["cursor"] = map[string]any{"account_count": len(cursor), "exported_data": cursor}
	}
	return map[string]any{
		"schema":      "cockpit-tools.account-transfer",
		"version":     1,
		"exported_at": time.Now().UTC().Format(time.RFC3339Nano),
		"platforms":   platforms,
	}
}
