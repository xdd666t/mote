package model

import (
	"strings"
)

const (
	AIHubNamespace  = "aihub"
	AIHubStateKeyV4 = "hub_state_v4"
	AIHubStateKeyV3 = "hub_state_v3"
	AIHubStateKeyV2 = "hub_state_v2"
)

// StoredCodexAccount 为持久化层专属结构：密文字段显式序列化进 SQLite，绝不直返前端。
type StoredCodexAccount struct {
	ID                      string      `json:"id"`
	Email                   string      `json:"email"`
	DisplayName             string      `json:"displayName,omitempty"`
	AccountName             string      `json:"accountName,omitempty"`
	AccountStructure        string      `json:"accountStructure,omitempty"`
	AuthMode                string      `json:"authMode"`
	APIProviderMode         string      `json:"apiProviderMode,omitempty"`
	PlanType                string      `json:"planType,omitempty"`
	SubscriptionActiveUntil string      `json:"subscriptionActiveUntil,omitempty"`
	AccountID               string      `json:"accountId,omitempty"`
	OrganizationID          string      `json:"organizationId,omitempty"`
	UserID                  string      `json:"userId,omitempty"`
	APIBaseURL              string      `json:"apiBaseUrl,omitempty"`
	APIModel                string      `json:"apiModel,omitempty"`
	APIKeyMasked            string      `json:"apiKeyMasked,omitempty"`
	Quota                   *CodexQuota `json:"quota,omitempty"`
	QuotaError              string      `json:"quotaError,omitempty"`
	RequiresReauth          bool        `json:"requiresReauth"`
	ReauthReason            string      `json:"reauthReason,omitempty"`
	TokenRevoked            bool        `json:"tokenRevoked,omitempty"`
	Disabled                bool        `json:"disabled"`
	DisabledReason          string      `json:"disabledReason,omitempty"`
	DeviceRestricted        bool        `json:"deviceRestricted,omitempty"`
	DeviceRestrictedReason  string      `json:"deviceRestrictedReason,omitempty"`
	LastAccountCheckAt      int64       `json:"lastAccountCheckAt,omitempty"`
	GroupID                 string      `json:"groupId,omitempty"`
	Tags                    []string    `json:"tags,omitempty"`
	Notes                   string      `json:"notes,omitempty"`
	Priority                int         `json:"priority"`
	CreatedAt               int64       `json:"createdAt"`
	LastUsedAt              int64       `json:"lastUsedAt"`
	LastSwitchedAt          int64       `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt         int64       `json:"lastRefreshedAt"`
	TokenGeneration         int64       `json:"tokenGeneration,omitempty"`
	TokenUpdatedAt          int64       `json:"tokenUpdatedAt,omitempty"`
	AccessTokenSealed       string      `json:"accessTokenSealed,omitempty"`
	RefreshTokenSealed      string      `json:"refreshTokenSealed,omitempty"`
	IDTokenSealed           string      `json:"idTokenSealed,omitempty"`
	APIKeySealed            string      `json:"apiKeySealed,omitempty"`
}

func (s StoredCodexAccount) ToPublic() CodexAccountRecord {
	var tags []string
	if len(s.Tags) > 0 {
		tags = append([]string(nil), s.Tags...)
	}
	var quota *CodexQuota
	if s.Quota != nil {
		cp := *s.Quota
		quota = &cp
	}
	return CodexAccountRecord{
		ID:                      s.ID,
		Email:                   s.Email,
		DisplayName:             s.DisplayName,
		AccountName:             s.AccountName,
		AccountStructure:        s.AccountStructure,
		AuthMode:                s.AuthMode,
		APIProviderMode:         s.APIProviderMode,
		PlanType:                s.PlanType,
		SubscriptionActiveUntil: s.SubscriptionActiveUntil,
		AccountID:               s.AccountID,
		OrganizationID:          s.OrganizationID,
		UserID:                  s.UserID,
		APIBaseURL:              s.APIBaseURL,
		APIModel:                s.APIModel,
		APIKeyMasked:            s.APIKeyMasked,
		HasRefreshToken:         strings.TrimSpace(s.RefreshTokenSealed) != "",
		HasAccessToken:          strings.TrimSpace(s.AccessTokenSealed) != "",
		TokenGeneration:         s.TokenGeneration,
		TokenUpdatedAt:          s.TokenUpdatedAt,
		Quota:                   quota,
		QuotaError:              s.QuotaError,
		RequiresReauth:          s.RequiresReauth,
		ReauthReason:            s.ReauthReason,
		TokenRevoked:            s.TokenRevoked,
		Disabled:                s.Disabled,
		DisabledReason:          s.DisabledReason,
		DeviceRestricted:        s.DeviceRestricted,
		DeviceRestrictedReason:  s.DeviceRestrictedReason,
		GroupID:                 s.GroupID,
		Tags:                    tags,
		Notes:                   s.Notes,
		Priority:                s.Priority,
		CreatedAt:               s.CreatedAt,
		LastUsedAt:              s.LastUsedAt,
		LastSwitchedAt:          s.LastSwitchedAt,
		LastRefreshedAt:         s.LastRefreshedAt,
	}
}

// StoredAntigravityAccount 为持久化层专属 Antigravity 记录。
type StoredAntigravityAccount struct {
	ID                 string            `json:"id"`
	Email              string            `json:"email"`
	DisplayName        string            `json:"displayName,omitempty"`
	ProjectID          string            `json:"projectId,omitempty"`
	IsGCPTos           bool              `json:"isGcpTos"`
	PendingOAuth       bool              `json:"pendingOAuth"`
	Disabled           bool              `json:"disabled"`
	DisabledReason     string            `json:"disabledReason,omitempty"`
	Quota              *AntigravityQuota `json:"quota,omitempty"`
	QuotaError         string            `json:"quotaError,omitempty"`
	QuotaErrorCode     int               `json:"quotaErrorCode,omitempty"`
	ErrorReason        string            `json:"errorReason,omitempty"`
	ValidationURL      string            `json:"validationUrl,omitempty"`
	RequiresReauth     bool              `json:"requiresReauth"`
	ReauthReason       string            `json:"reauthReason,omitempty"`
	GroupID            string            `json:"groupId,omitempty"`
	Tags               []string          `json:"tags,omitempty"`
	Notes              string            `json:"notes,omitempty"`
	Priority           int               `json:"priority"`
	CreatedAt          int64             `json:"createdAt"`
	LastUsedAt         int64             `json:"lastUsedAt"`
	LastSwitchedAt     int64             `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt    int64             `json:"lastRefreshedAt"`
	TokenExpirySec     int64             `json:"tokenExpirySec,omitempty"`
	OAuthScope         string            `json:"oauthScope,omitempty"`
	AccessTokenSealed  string            `json:"accessTokenSealed,omitempty"`
	RefreshTokenSealed string            `json:"refreshTokenSealed,omitempty"`
	IDTokenSealed      string            `json:"idTokenSealed,omitempty"`
}

func (s StoredAntigravityAccount) ToPublic() AntigravityAccountRecord {
	var tags []string
	if len(s.Tags) > 0 {
		tags = append([]string(nil), s.Tags...)
	}
	var quota *AntigravityQuota
	if s.Quota != nil {
		cp := *s.Quota
		if len(s.Quota.Credits) > 0 {
			cp.Credits = append([]AntigravityCredit(nil), s.Quota.Credits...)
		}
		if len(s.Quota.Buckets) > 0 {
			cp.Buckets = append([]AntigravityQuotaBucket(nil), s.Quota.Buckets...)
		}
		if len(s.Quota.Models) > 0 {
			cp.Models = append([]AntigravityModelQuota(nil), s.Quota.Models...)
		}
		quota = &cp
	}
	_, scopeWarn := CheckAntigravityOAuthScope(s.OAuthScope)
	return AntigravityAccountRecord{
		ID:              s.ID,
		Email:           s.Email,
		DisplayName:     s.DisplayName,
		ProjectID:       s.ProjectID,
		IsGCPTos:        s.IsGCPTos,
		PendingOAuth:    s.PendingOAuth,
		Disabled:        s.Disabled,
		DisabledReason:  s.DisabledReason,
		HasRefreshToken: strings.TrimSpace(s.RefreshTokenSealed) != "",
		HasAccessToken:  strings.TrimSpace(s.AccessTokenSealed) != "",
		TokenExpirySec:  s.TokenExpirySec,
		ScopeWarning:    scopeWarn,
		Quota:           quota,
		QuotaError:      s.QuotaError,
		QuotaErrorCode:  s.QuotaErrorCode,
		ErrorReason:     s.ErrorReason,
		ValidationURL:   s.ValidationURL,
		RequiresReauth:  s.RequiresReauth,
		ReauthReason:    s.ReauthReason,
		GroupID:         s.GroupID,
		Tags:            tags,
		Notes:           s.Notes,
		Priority:        s.Priority,
		CreatedAt:       s.CreatedAt,
		LastUsedAt:      s.LastUsedAt,
		LastSwitchedAt:  s.LastSwitchedAt,
		LastRefreshedAt: s.LastRefreshedAt,
	}
}

// StoredWorkBuddyAccount 为持久化层专属 WorkBuddy 记录。
type StoredWorkBuddyAccount struct {
	ID                 string                 `json:"id"`
	Email              string                 `json:"email"`
	UID                string                 `json:"uid,omitempty"`
	Nickname           string                 `json:"nickname,omitempty"`
	EnterpriseID       string                 `json:"enterpriseId,omitempty"`
	EnterpriseName     string                 `json:"enterpriseName,omitempty"`
	Domain             string                 `json:"domain,omitempty"`
	PaymentType        string                 `json:"paymentType,omitempty"`
	PlanType           string                 `json:"planType,omitempty"`
	Quota              *WorkBuddyQuota        `json:"quota,omitempty"`
	Checkin            *WorkBuddyCheckinState `json:"checkin,omitempty"`
	QuotaError         string                 `json:"quotaError,omitempty"`
	RequiresReauth     bool                   `json:"requiresReauth"`
	ReauthReason       string                 `json:"reauthReason,omitempty"`
	GroupID            string                 `json:"groupId,omitempty"`
	Tags               []string               `json:"tags,omitempty"`
	Notes              string                 `json:"notes,omitempty"`
	Priority           int                    `json:"priority"`
	CreatedAt          int64                  `json:"createdAt"`
	LastUsedAt         int64                  `json:"lastUsedAt"`
	LastSwitchedAt     int64                  `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt    int64                  `json:"lastRefreshedAt"`
	TokenType          string                 `json:"tokenType,omitempty"`
	ExpiresAt          int64                  `json:"expiresAt,omitempty"`
	AccessTokenSealed  string                 `json:"accessTokenSealed,omitempty"`
	RefreshTokenSealed string                 `json:"refreshTokenSealed,omitempty"`
	AuthRawSealed      string                 `json:"authRawSealed,omitempty"`
	ProfileRawSealed   string                 `json:"profileRawSealed,omitempty"`
	QuotaRawSealed     string                 `json:"quotaRawSealed,omitempty"`
}

func (s StoredWorkBuddyAccount) ToPublic() WorkBuddyAccountRecord {
	var tags []string
	if len(s.Tags) > 0 {
		tags = append([]string(nil), s.Tags...)
	}
	var quota *WorkBuddyQuota
	if s.Quota != nil {
		cp := *s.Quota
		if len(s.Quota.Groups) > 0 {
			cp.Groups = append([]WorkBuddyCreditGroup(nil), s.Quota.Groups...)
		}
		if len(s.Quota.Packages) > 0 {
			cp.Packages = append([]WorkBuddyCreditPackage(nil), s.Quota.Packages...)
		}
		quota = &cp
	}
	var chk *WorkBuddyCheckinState
	if s.Checkin != nil {
		cp := *s.Checkin
		chk = &cp
	}
	return WorkBuddyAccountRecord{
		ID:              s.ID,
		Email:           s.Email,
		UID:             s.UID,
		Nickname:        s.Nickname,
		EnterpriseID:    s.EnterpriseID,
		EnterpriseName:  s.EnterpriseName,
		Domain:          s.Domain,
		PaymentType:     s.PaymentType,
		PlanType:        s.PlanType,
		HasRefreshToken: strings.TrimSpace(s.RefreshTokenSealed) != "",
		HasAccessToken:  strings.TrimSpace(s.AccessTokenSealed) != "",
		TokenType:       s.TokenType,
		ExpiresAt:       s.ExpiresAt,
		Quota:           quota,
		Checkin:         chk,
		QuotaError:      s.QuotaError,
		RequiresReauth:  s.RequiresReauth,
		ReauthReason:    s.ReauthReason,
		GroupID:         s.GroupID,
		Tags:            tags,
		Notes:           s.Notes,
		Priority:        s.Priority,
		CreatedAt:       s.CreatedAt,
		LastUsedAt:      s.LastUsedAt,
		LastSwitchedAt:  s.LastSwitchedAt,
		LastRefreshedAt: s.LastRefreshedAt,
	}
}

// StoredRecycledAccount 保存移入回收站的完整加密账号快照。
type StoredRecycledAccount struct {
	RecycleID     string                    `json:"recycleId"`
	Platform      string                    `json:"platform"`
	AccountID     string                    `json:"accountId"`
	Label         string                    `json:"label"`
	PlanLabel     string                    `json:"planLabel,omitempty"`
	DeletedAt     int64                     `json:"deletedAt"`
	Codex         *StoredCodexAccount       `json:"codex,omitempty"`
	Antigravity   *StoredAntigravityAccount `json:"antigravity,omitempty"`
	WorkBuddy     *StoredWorkBuddyAccount   `json:"workBuddy,omitempty"`
	Trae          *StoredTraeAccount        `json:"trae,omitempty"`
	Qoder         *StoredQoderAccount       `json:"qoder,omitempty"`
	Kiro          *StoredKiroAccount        `json:"kiro,omitempty"`
	Cursor        *StoredCursorAccount      `json:"cursor,omitempty"`
}

func (r StoredRecycledAccount) ToView() RecycledAccountView {
	return RecycledAccountView{
		RecycleID: r.RecycleID,
		Platform:  r.Platform,
		AccountID: r.AccountID,
		Label:     r.Label,
		PlanLabel: r.PlanLabel,
		DeletedAt: r.DeletedAt,
	}
}
