package aihub

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

func extractStringSliceField(m map[string]any, keys ...string) []string {
	for _, k := range keys {
		arr, ok := m[k].([]any)
		if !ok {
			continue
		}
		out := make([]string, 0, len(arr))
		for _, el := range arr {
			if s, ok := el.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return normalizeTags(out)
	}
	return nil
}

func normalizeEpochMs(v int64) int64 {
	if v <= 0 {
		return 0
	}
	if v < 100_000_000_000 {
		return v * 1000
	}
	return v
}

func parseCodexQuotaFromMap(raw any) *CodexQuota {
	m, ok := raw.(map[string]any)
	if !ok || len(m) == 0 {
		return nil
	}
	q := &CodexQuota{UpdatedAt: time.Now().UnixMilli()}
	if v, ok := jsonInt64Field(m, "hourly_percentage", "hourlyPercentage"); ok {
		q.HourlyPercentage = int(v)
		q.HourlyPresent = true
	}
	if v, ok := jsonInt64Field(m, "hourly_reset_time", "hourlyResetAt"); ok && v > 0 {
		q.HourlyResetAt = normalizeEpochMs(v)
	}
	if v, ok := jsonInt64Field(m, "hourly_window_minutes", "hourlyWindowMinutes"); ok && v > 0 {
		q.HourlyWindowMinutes = v
	}
	if _, exists := m["hourly_window_present"]; exists {
		q.HourlyPresent = parseJSONBool(m, "hourly_window_present", "hourlyPresent", q.HourlyPresent)
	}
	if v, ok := jsonInt64Field(m, "weekly_percentage", "weeklyPercentage"); ok {
		q.WeeklyPercentage = int(v)
		q.WeeklyPresent = true
	}
	if v, ok := jsonInt64Field(m, "weekly_reset_time", "weeklyResetAt"); ok && v > 0 {
		q.WeeklyResetAt = normalizeEpochMs(v)
	}
	if v, ok := jsonInt64Field(m, "weekly_window_minutes", "weeklyWindowMinutes"); ok && v > 0 {
		q.WeeklyWindowMinutes = v
	}
	if _, exists := m["weekly_window_present"]; exists {
		q.WeeklyPresent = parseJSONBool(m, "weekly_window_present", "weeklyPresent", q.WeeklyPresent)
	}
	if v, ok := jsonInt64Field(m, "reset_credits_available", "resetCreditsAvailable"); ok && v > 0 {
		q.ResetCreditsAvailable = int(v)
	}
	if !q.HourlyPresent && !q.WeeklyPresent {
		return nil
	}
	return q
}

// importCodexEntryLocal 毫秒级无损入库单条 Codex 账号（兼容 cockpit-tools codex.json 与 auth.json，不阻塞联网）。
func (r *Runtime) importCodexEntryLocal(ctx context.Context, m map[string]any, groupID string) (string, bool, error) {
	authMode := strings.ToLower(firstString(m, "auth_mode", "authMode"))
	apiKey := firstString(m, "OPENAI_API_KEY", "openai_api_key", "apiKey", "api_key")
	tags := extractStringSliceField(m, "tags")
	notes := firstString(m, "account_note", "notes", "note")
	if apiKey != "" && (authMode == "apikey" || m["tokens"] == nil) {
		rec, err := r.upsertCodexAPIKeyInternal(ctx, CodexAPIKeyInput{
			Name:    firstString(m, "account_name", "displayName", "name", "email"),
			APIKey:  apiKey,
			BaseURL: firstString(m, "api_base_url", "base_url", "baseUrl"),
			Model:   firstString(m, "model", "apiModel"),
			Notes:   notes,
		})
		if err != nil {
			return "", false, err
		}
		if len(tags) > 0 || groupID != "" {
			r.patchCodexExtraFields(ctx, rec.ID, tags, groupID, firstString(m, "api_provider_mode", "apiProviderMode"), "", "", "", nil, 0, 0)
		}
		return rec.ID, true, nil
	}

	tokObj, _ := m["tokens"].(map[string]any)
	access := firstString(m, "access_token", "accessToken", "personal_access_token")
	refresh := firstString(m, "refresh_token", "refreshToken")
	idTok := firstString(m, "id_token", "idToken")
	accHint := firstString(m, "account_id", "accountId")
	if tokObj != nil {
		access = nonEmptyOr(access, firstString(tokObj, "access_token", "accessToken"))
		refresh = nonEmptyOr(refresh, firstString(tokObj, "refresh_token", "refreshToken"))
		idTok = nonEmptyOr(idTok, firstString(tokObj, "id_token", "idToken"))
		accHint = nonEmptyOr(accHint, firstString(tokObj, "account_id", "accountId"))
	}
	if access == "" && refresh == "" {
		return "", false, errors.New("Codex 条目缺少有效 token")
	}

	ident := extractCodexIdentity(idTok, access)
	ident.Email = nonEmptyOr(ident.Email, firstString(m, "email"))
	ident.AccountID = nonEmptyOr(ident.AccountID, accHint)
	ident.OrganizationID = nonEmptyOr(ident.OrganizationID, firstString(m, "organization_id", "organizationId"))
	ident.UserID = nonEmptyOr(ident.UserID, firstString(m, "user_id", "userId"))
	ident.PlanType = nonEmptyOr(firstString(m, "plan_type", "planType"), ident.PlanType)
	if ident.Email == "" {
		if ident.AccountID != "" {
			ident.Email = ident.AccountID
		} else {
			sum := sha256.Sum256([]byte(nonEmptyOr(access, refresh)))
			ident.Email = "codex-" + hex.EncodeToString(sum[:4])
		}
	}

	accessSealed, err := r.sealSecret(access)
	if err != nil {
		return "", false, err
	}
	refreshSealed, err := r.sealSecret(refresh)
	if err != nil {
		return "", false, err
	}
	idSealed, err := r.sealSecret(idTok)
	if err != nil {
		return "", false, err
	}

	now := time.Now().UnixMilli()
	createdAt := now
	if v, ok := jsonInt64Field(m, "created_at", "createdAt"); ok && v > 0 {
		createdAt = normalizeEpochMs(v)
	}
	lastUsed := now
	if v, ok := jsonInt64Field(m, "last_used", "lastUsedAt"); ok && v > 0 {
		lastUsed = normalizeEpochMs(v)
	}
	var lastSwitched int64
	if v, ok := jsonInt64Field(m, "last_switched_at", "lastSwitchedAt"); ok && v > 0 {
		lastSwitched = normalizeEpochMs(v)
	}
	tokGen, _ := jsonInt64Field(m, "token_generation", "tokenGeneration")
	tokUpdated, _ := jsonInt64Field(m, "token_updated_at", "tokenUpdatedAt")
	if tokUpdated == 0 {
		tokUpdated = time.Now().Unix()
	}
	quota := parseCodexQuotaFromMap(m["quota"])
	var usageUpdated int64
	if v, ok := jsonInt64Field(m, "usage_updated_at", "lastRefreshedAt"); ok && v > 0 {
		usageUpdated = normalizeEpochMs(v)
	}

	targetID := stableID("codex", ident.Email+"|"+ident.AccountID+"|"+ident.OrganizationID)
	r.mu.Lock()
	var existing *storedCodexAccount
	for i := range r.state.CodexAccounts {
		a := &r.state.CodexAccounts[i]
		if a.ID == targetID || (a.AuthMode == "oauth" && strings.EqualFold(a.Email, ident.Email) && a.AccountID == ident.AccountID) {
			existing = a
			break
		}
	}
	isNew := existing == nil
	if existing != nil {
		existing.Email = ident.Email
		existing.AccountName = nonEmptyOr(firstString(m, "account_name", "accountName"), existing.AccountName)
		existing.AccountStructure = nonEmptyOr(firstString(m, "account_structure", "accountStructure"), existing.AccountStructure)
		existing.PlanType = nonEmptyOr(ident.PlanType, existing.PlanType)
		existing.SubscriptionActiveUntil = nonEmptyOr(firstString(m, "subscription_active_until", "subscriptionActiveUntil"), existing.SubscriptionActiveUntil)
		existing.AccountID = nonEmptyOr(ident.AccountID, existing.AccountID)
		existing.OrganizationID = nonEmptyOr(ident.OrganizationID, existing.OrganizationID)
		existing.UserID = nonEmptyOr(ident.UserID, existing.UserID)
		if accessSealed != "" {
			existing.AccessTokenSealed = accessSealed
		}
		if refreshSealed != "" {
			existing.RefreshTokenSealed = refreshSealed
		}
		if idSealed != "" {
			existing.IDTokenSealed = idSealed
		}
		if quota != nil {
			existing.Quota = quota
		}
		if len(tags) > 0 {
			existing.Tags = normalizeTags(append(existing.Tags, tags...))
		}
		if notes != "" {
			existing.Notes = notes
		}
		if groupID != "" {
			existing.GroupID = groupID
		}
		if tokGen > existing.TokenGeneration {
			existing.TokenGeneration = tokGen
		}
		existing.TokenUpdatedAt = tokUpdated
		if usageUpdated > existing.LastRefreshedAt {
			existing.LastRefreshedAt = usageUpdated
		}
		if lastSwitched > existing.LastSwitchedAt {
			existing.LastSwitchedAt = lastSwitched
		}
		targetID = existing.ID
	} else {
		rec := storedCodexAccount{
			ID:                      targetID,
			Email:                   ident.Email,
			AccountName:             firstString(m, "account_name", "accountName"),
			AccountStructure:        firstString(m, "account_structure", "accountStructure"),
			AuthMode:                "oauth",
			APIProviderMode:         nonEmptyOr(firstString(m, "api_provider_mode", "apiProviderMode"), "openai_builtin"),
			PlanType:                ident.PlanType,
			SubscriptionActiveUntil: firstString(m, "subscription_active_until", "subscriptionActiveUntil"),
			AccountID:               ident.AccountID,
			OrganizationID:          ident.OrganizationID,
			UserID:                  ident.UserID,
			Quota:                   quota,
			GroupID:                 groupID,
			Tags:                    tags,
			Notes:                   notes,
			CreatedAt:               createdAt,
			LastUsedAt:              lastUsed,
			LastSwitchedAt:          lastSwitched,
			LastRefreshedAt:         usageUpdated,
			TokenGeneration:         maxInt64(1, tokGen),
			TokenUpdatedAt:          tokUpdated,
			AccessTokenSealed:       accessSealed,
			RefreshTokenSealed:      refreshSealed,
			IDTokenSealed:           idSealed,
		}
		r.upsertCodexLocked(rec)
	}
	err = r.saveStateLocked(ctx)
	r.mu.Unlock()
	return targetID, isNew, err
}

func (r *Runtime) patchCodexExtraFields(ctx context.Context, id string, tags []string, groupID, provMode, accName, accStruct, subUntil string, quota *CodexQuota, gen, switched int64) {
	r.mu.Lock()
	for i := range r.state.CodexAccounts {
		a := &r.state.CodexAccounts[i]
		if a.ID == id {
			if len(tags) > 0 {
				a.Tags = normalizeTags(append(a.Tags, tags...))
			}
			if groupID != "" {
				a.GroupID = groupID
			}
			if provMode != "" {
				a.APIProviderMode = provMode
			}
			if accName != "" {
				a.AccountName = accName
			}
			if accStruct != "" {
				a.AccountStructure = accStruct
			}
			if subUntil != "" {
				a.SubscriptionActiveUntil = subUntil
			}
			if quota != nil {
				a.Quota = quota
			}
			if gen > a.TokenGeneration {
				a.TokenGeneration = gen
			}
			if switched > a.LastSwitchedAt {
				a.LastSwitchedAt = switched
			}
			break
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
}

// importAntigravityEntryLocal 毫秒级无损入库单条 Antigravity 账号（支持仅含 email+refresh_token+tags 的 cockpit-tools 导出格式）。
func (r *Runtime) importAntigravityEntryLocal(ctx context.Context, m map[string]any, groupID string) (string, bool, error) {
	email := strings.ToLower(firstString(m, "email"))
	refresh := extractRefreshTokenFromMap(m)
	access := firstString(m, "access_token", "accessToken")
	idTok := firstString(m, "id_token", "idToken")
	projectID := validAGProjectID(firstString(m, "project_id", "projectId"))
	isGCPTos := parseJSONBool(m, "is_gcp_tos", "isGcpTos", false)
	var expirySec int64
	if tokObj, ok := m["token"].(map[string]any); ok {
		access = nonEmptyOr(access, firstString(tokObj, "access_token", "accessToken"))
		idTok = nonEmptyOr(idTok, firstString(tokObj, "id_token", "idToken"))
		projectID = nonEmptyOr(projectID, validAGProjectID(firstString(tokObj, "project_id", "projectId")))
		isGCPTos = isGCPTos || parseJSONBool(tokObj, "is_gcp_tos", "isGcpTos", false)
		if v, ok := jsonInt64Field(tokObj, "expiry_timestamp", "expiryTimestamp"); ok && v > 0 {
			expirySec = v
		}
	}
	pendingOAuth := parseJSONBool(m, "pending_oauth", "pendingOAuth", false)
	if refresh == "" && access == "" && (!pendingOAuth || email == "") {
		return "", false, errors.New("Antigravity 条目缺少 refresh_token")
	}
	if email == "" {
		sum := sha256.Sum256([]byte(nonEmptyOr(refresh, access)))
		email = "ag-" + hex.EncodeToString(sum[:4]) + "@pending.local"
	}

	accessSealed, err := r.sealSecret(access)
	if err != nil {
		return "", false, err
	}
	refreshSealed, err := r.sealSecret(refresh)
	if err != nil {
		return "", false, err
	}
	idSealed, err := r.sealSecret(idTok)
	if err != nil {
		return "", false, err
	}

	tags := extractStringSliceField(m, "tags")
	notes := firstString(m, "notes", "note", "account_note", "remark")
	displayName := firstString(m, "name", "displayName")
	structuredQuota := parseStructuredAntigravityQuota(m["quota"])
	if expirySec == 0 {
		if v, ok := jsonInt64Field(m, "tokenExpirySec", "token_expiry_sec"); ok && v > 0 {
			expirySec = v
		}
	}
	now := time.Now().UnixMilli()
	targetID := stableID("ag", email)

	r.mu.Lock()
	var existing *storedAntigravityAccount
	for i := range r.state.AntigravityAccounts {
		a := &r.state.AntigravityAccounts[i]
		if a.ID == targetID || strings.EqualFold(a.Email, email) {
			existing = a
			break
		}
	}
	isNew := existing == nil
	if existing != nil {
		existing.Email = email
		existing.DisplayName = nonEmptyOr(displayName, existing.DisplayName)
		existing.ProjectID = nonEmptyOr(projectID, existing.ProjectID)
		if isGCPTos {
			existing.IsGCPTos = true
		}
		if accessSealed != "" {
			existing.AccessTokenSealed = accessSealed
		}
		if refreshSealed != "" {
			existing.RefreshTokenSealed = refreshSealed
			existing.PendingOAuth = false
		}
		if idSealed != "" {
			existing.IDTokenSealed = idSealed
		}
		if expirySec > 0 {
			existing.TokenExpirySec = expirySec
		}
		if structuredQuota != nil {
			existing.Quota = structuredQuota
		}
		if len(tags) > 0 {
			existing.Tags = normalizeTags(append(existing.Tags, tags...))
		}
		if notes != "" {
			existing.Notes = notes
		}
		if groupID != "" {
			existing.GroupID = groupID
		}
		targetID = existing.ID
	} else {
		rec := storedAntigravityAccount{
			ID:                 targetID,
			Email:              email,
			DisplayName:        displayName,
			ProjectID:          projectID,
			IsGCPTos:           isGCPTos,
			PendingOAuth:       pendingOAuth && refresh == "",
			Quota:              structuredQuota,
			GroupID:            groupID,
			Tags:               tags,
			Notes:              notes,
			CreatedAt:          now,
			LastUsedAt:         now,
			TokenExpirySec:     expirySec,
			AccessTokenSealed:  accessSealed,
			RefreshTokenSealed: refreshSealed,
			IDTokenSealed:      idSealed,
		}
		r.upsertAntigravityLocked(rec)
	}
	err = r.saveStateLocked(ctx)
	r.mu.Unlock()
	return targetID, isNew, err
}
