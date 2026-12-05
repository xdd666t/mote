package aihub

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// importWorkBuddyEntryLocal 毫秒级无损入库单条 WorkBuddy 账号，完整保留 auth_raw / profile_raw / quota_raw / 签到与标签。
func (r *Runtime) importWorkBuddyEntryLocal(ctx context.Context, m map[string]any, groupID string) (string, bool, error) {
	accessRaw := firstString(m, "access_token", "accessToken", "token")
	authRawObj, _ := m["auth_raw"].(map[string]any)
	if authRawObj == nil {
		authRawObj, _ = m["auth"].(map[string]any)
	}
	if authRawObj == nil {
		if rawStr := firstString(m, "authRaw"); rawStr != "" {
			_ = json.Unmarshal([]byte(rawStr), &authRawObj)
		}
	}
	if accessRaw == "" && authRawObj != nil {
		accessRaw = firstString(authRawObj, "accessToken", "access_token")
	}
	if accessRaw == "" {
		return "", false, errors.New("WorkBuddy 条目缺少 access_token")
	}
	uidFromTok, cleanTok := extractWBTokenParts(accessRaw)

	profileRawObj, _ := m["profile_raw"].(map[string]any)
	if profileRawObj == nil {
		profileRawObj, _ = m["account"].(map[string]any)
	}
	if profileRawObj == nil {
		if rawStr := firstString(m, "profileRaw"); rawStr != "" {
			_ = json.Unmarshal([]byte(rawStr), &profileRawObj)
		}
	}
	quotaRawObj, _ := m["quota_raw"].(map[string]any)

	uid := nonEmptyOr(firstString(m, "uid"), nonEmptyOr(firstString(profileRawObj, "uid", "id"), uidFromTok))
	nick := nonEmptyOr(firstString(m, "nickname", "name"), firstString(profileRawObj, "nickname", "label"))
	email := nonEmptyOr(firstString(m, "email"), nonEmptyOr(firstString(profileRawObj, "email"), nonEmptyOr(nick, nonEmptyOr(uid, "unknown"))))
	entID := nonEmptyOr(firstString(m, "enterprise_id", "enterpriseId"), firstString(profileRawObj, "enterpriseId", "enterprise_id"))
	entName := nonEmptyOr(firstString(m, "enterprise_name", "enterpriseName"), firstString(profileRawObj, "enterpriseName", "enterprise_name"))
	refreshTok := nonEmptyOr(firstString(m, "refresh_token", "refreshToken"), firstString(authRawObj, "refreshToken", "refresh_token"))
	tokType := nonEmptyOr(firstString(m, "token_type", "tokenType"), nonEmptyOr(firstString(authRawObj, "tokenType", "token_type"), "Bearer"))
	domain := nonEmptyOr(firstString(m, "domain"), firstString(authRawObj, "domain"))
	paymentType := firstString(m, "payment_type", "paymentType")
	planType := firstString(m, "plan_type", "planType")
	expAt := parseWBTokenExpiryMs(m)
	if expAt == 0 && authRawObj != nil {
		expAt = parseWBTokenExpiryMs(authRawObj)
	}

	nowMs := time.Now().UnixMilli()
	var offlineQuota *WorkBuddyQuota
	if quotaRawObj != nil {
		offlineQuota = buildWorkBuddyQuotaFromRaw(quotaRawObj, profileRawObj, paymentType, nowMs)
	}
	if offlineQuota == nil {
		offlineQuota = parseStructuredWorkBuddyQuota(m["quota"])
	}
	var checkin *WorkBuddyCheckinState
	if streak, hasStreak := jsonInt64Field(m, "checkin_streak", "checkinStreak"); hasStreak || m["last_checkin_time"] != nil {
		lastTs, _ := jsonInt64Field(m, "last_checkin_time", "lastCheckinTime")
		lastMs := normalizeEpochMs(lastTs)
		todayStr := time.Now().Format("2006-01-02")
		checkedToday := lastMs > 0 && time.UnixMilli(lastMs).Format("2006-01-02") == todayStr
		var todayCredit int64
		if rw, ok := m["checkin_rewards"].(map[string]any); ok {
			todayCredit, _ = jsonInt64Field(rw, "credit", "todayCredit")
		}
		checkin = &WorkBuddyCheckinState{
			CheckedInToday: checkedToday,
			Active:         true,
			StreakDays:     int(streak),
			TodayCredit:    todayCredit,
			LastCheckinAt:  lastMs,
		}
	}
	if checkin == nil {
		checkin = parseStructuredWorkBuddyCheckin(m["checkin"])
	}

	accessSealed, err := r.sealSecret(cleanTok)
	if err != nil {
		return "", false, err
	}
	refreshSealed, err := r.sealSecret(refreshTok)
	if err != nil {
		return "", false, err
	}
	var authRawSealed, profRawSealed, quotaRawSealed string
	if authRawObj != nil {
		if b, mErr := json.Marshal(authRawObj); mErr == nil {
			authRawSealed, _ = r.sealSecret(string(b))
		}
	}
	if profileRawObj != nil {
		if b, mErr := json.Marshal(profileRawObj); mErr == nil {
			profRawSealed, _ = r.sealSecret(string(b))
		}
	}
	if quotaRawObj != nil {
		if b, mErr := json.Marshal(quotaRawObj); mErr == nil {
			quotaRawSealed, _ = r.sealSecret(string(b))
		}
	}

	tags := extractStringSliceField(m, "tags")
	notes := firstString(m, "notes", "note", "account_note")
	createdAt := nowMs
	if v, ok := jsonInt64Field(m, "created_at", "createdAt"); ok && v > 0 {
		createdAt = normalizeEpochMs(v)
	}
	lastUsed := nowMs
	if v, ok := jsonInt64Field(m, "last_used", "lastUsedAt"); ok && v > 0 {
		lastUsed = normalizeEpochMs(v)
	}
	var lastSwitched int64
	if v, ok := jsonInt64Field(m, "last_switched_at", "lastSwitchedAt"); ok && v > 0 {
		lastSwitched = normalizeEpochMs(v)
	}
	var usageUpdated int64
	if v, ok := jsonInt64Field(m, "usage_updated_at", "lastRefreshedAt"); ok && v > 0 {
		usageUpdated = normalizeEpochMs(v)
	}

	seed := nonEmptyOr(uid, nonEmptyOr(email, cleanTok))
	targetID := stableID("workbuddy", seed)
	r.mu.Lock()
	var existing *storedWorkBuddyAccount
	for i := range r.state.WorkBuddyAccounts {
		a := &r.state.WorkBuddyAccounts[i]
		if a.ID == targetID || (uid != "" && strings.EqualFold(a.UID, uid)) || (strings.Contains(email, "@") && strings.EqualFold(a.Email, email)) {
			existing = a
			break
		}
	}
	isNew := existing == nil
	if existing != nil {
		existing.Email = nonEmptyOr(email, existing.Email)
		existing.UID = nonEmptyOr(uid, existing.UID)
		existing.Nickname = nonEmptyOr(nick, existing.Nickname)
		existing.EnterpriseID = nonEmptyOr(entID, existing.EnterpriseID)
		existing.EnterpriseName = nonEmptyOr(entName, existing.EnterpriseName)
		existing.Domain = nonEmptyOr(domain, existing.Domain)
		existing.PaymentType = nonEmptyOr(paymentType, existing.PaymentType)
		existing.PlanType = nonEmptyOr(planType, existing.PlanType)
		existing.TokenType = nonEmptyOr(tokType, existing.TokenType)
		if expAt > 0 {
			existing.ExpiresAt = expAt
		}
		existing.AccessTokenSealed = accessSealed
		if refreshSealed != "" {
			existing.RefreshTokenSealed = refreshSealed
		}
		if authRawSealed != "" {
			existing.AuthRawSealed = authRawSealed
		}
		if profRawSealed != "" {
			existing.ProfileRawSealed = profRawSealed
		}
		if quotaRawSealed != "" {
			existing.QuotaRawSealed = quotaRawSealed
		}
		if offlineQuota != nil {
			existing.Quota = offlineQuota
		}
		if checkin != nil {
			existing.Checkin = checkin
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
		if usageUpdated > existing.LastRefreshedAt {
			existing.LastRefreshedAt = usageUpdated
		}
		if lastSwitched > existing.LastSwitchedAt {
			existing.LastSwitchedAt = lastSwitched
		}
		existing.RequiresReauth = false
		existing.ReauthReason = ""
		targetID = existing.ID
	} else {
		rec := storedWorkBuddyAccount{
			ID:                 targetID,
			Email:              email,
			UID:                uid,
			Nickname:           nick,
			EnterpriseID:       entID,
			EnterpriseName:     entName,
			Domain:             domain,
			PaymentType:        paymentType,
			PlanType:           planType,
			Quota:              offlineQuota,
			Checkin:            checkin,
			GroupID:            groupID,
			Tags:               tags,
			Notes:              notes,
			CreatedAt:          createdAt,
			LastUsedAt:         lastUsed,
			LastSwitchedAt:     lastSwitched,
			LastRefreshedAt:    usageUpdated,
			TokenType:          tokType,
			ExpiresAt:          expAt,
			AccessTokenSealed:  accessSealed,
			RefreshTokenSealed: refreshSealed,
			AuthRawSealed:      authRawSealed,
			ProfileRawSealed:   profRawSealed,
			QuotaRawSealed:     quotaRawSealed,
		}
		r.upsertWorkBuddyLocked(rec)
	}
	err = r.saveStateLocked(ctx)
	r.mu.Unlock()
	return targetID, isNew, err
}
