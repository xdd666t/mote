package aihub

import "strings"

// storedTraeAccount 为持久化层专属 Trae 记录（全部敏感 Token 与设备私钥均以密文落库）。
type storedTraeAccount struct {
	ID                   string            `json:"id"`
	Email                string            `json:"email"`
	UserID               string            `json:"userId,omitempty"`
	Nickname             string            `json:"nickname,omitempty"`
	Variant              string            `json:"variant"` // trae_cn | trae | trae_solo_cn | trae_solo
	Region               string            `json:"region,omitempty"`
	PlanType             string            `json:"planType,omitempty"`
	PlanResetAt          int64             `json:"planResetAt,omitempty"`
	Status               string            `json:"status,omitempty"`
	StatusReason         string            `json:"statusReason,omitempty"`
	TokenType            string            `json:"tokenType,omitempty"`
	ExpiresAt            int64             `json:"expiresAt,omitempty"`
	Quota                *TraeQuota        `json:"quota,omitempty"`
	Checkin              *TraeCheckinState `json:"checkin,omitempty"`
	QuotaError           string            `json:"quotaError,omitempty"`
	RequiresReauth       bool              `json:"requiresReauth"`
	ReauthReason         string            `json:"reauthReason,omitempty"`
	GroupID              string            `json:"groupId,omitempty"`
	Tags                 []string          `json:"tags,omitempty"`
	Notes                string            `json:"notes,omitempty"`
	Priority             int               `json:"priority"`
	CreatedAt            int64             `json:"createdAt"`
	LastUsedAt           int64             `json:"lastUsedAt"`
	LastSwitchedAt       int64             `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt      int64             `json:"lastRefreshedAt"`
	AccessTokenSealed    string            `json:"accessTokenSealed,omitempty"`
	RefreshTokenSealed   string            `json:"refreshTokenSealed,omitempty"`
	AuthRawSealed        string            `json:"authRawSealed,omitempty"`
	ProfileRawSealed     string            `json:"profileRawSealed,omitempty"`
	EntitlementRawSealed string            `json:"entitlementRawSealed,omitempty"`
	UsageRawSealed       string            `json:"usageRawSealed,omitempty"`
	ServerRawSealed      string            `json:"serverRawSealed,omitempty"`
	UserTagRaw           string            `json:"userTagRaw,omitempty"`
	DeviceKeyPairSealed  string            `json:"deviceKeyPairSealed,omitempty"`
}

func (s storedTraeAccount) toPublic() TraeAccountRecord {
	var tags []string
	if len(s.Tags) > 0 {
		tags = append([]string(nil), s.Tags...)
	}
	var quota *TraeQuota
	if s.Quota != nil {
		cp := *s.Quota
		quota = &cp
	}
	var chk *TraeCheckinState
	if s.Checkin != nil {
		cp := *s.Checkin
		chk = &cp
	}
	return TraeAccountRecord{
		ID:              s.ID,
		Email:           s.Email,
		UserID:          s.UserID,
		Nickname:        s.Nickname,
		Variant:         normalizeTraeVariant(s.Variant),
		Region:          s.Region,
		PlanType:        s.PlanType,
		PlanResetAt:     s.PlanResetAt,
		Status:          s.Status,
		StatusReason:    s.StatusReason,
		HasRefreshToken: strings.TrimSpace(s.RefreshTokenSealed) != "",
		HasAccessToken:  strings.TrimSpace(s.AccessTokenSealed) != "",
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

// storedQoderAccount 为持久化层专属 Qoder 记录。
type storedQoderAccount struct {
	ID                  string             `json:"id"`
	Email               string             `json:"email"`
	UserID              string             `json:"userId,omitempty"`
	DisplayName         string             `json:"displayName,omitempty"`
	Channel             string             `json:"channel"` // qoder_cn | qoder
	PlanType            string             `json:"planType,omitempty"`
	VerifiedOpenAPIHost string             `json:"verifiedOpenApiHost,omitempty"`
	ExpiresAt           int64              `json:"expiresAt,omitempty"`
	Quota               *QoderQuota        `json:"quota,omitempty"`
	Checkin             *QoderCheckinState `json:"checkin,omitempty"`
	QuotaError          string             `json:"quotaError,omitempty"`
	RequiresReauth      bool               `json:"requiresReauth"`
	ReauthReason        string             `json:"reauthReason,omitempty"`
	GroupID             string             `json:"groupId,omitempty"`
	Tags                []string           `json:"tags,omitempty"`
	Notes               string             `json:"notes,omitempty"`
	Priority            int                `json:"priority"`
	CreatedAt           int64              `json:"createdAt"`
	LastUsedAt          int64              `json:"lastUsedAt"`
	LastSwitchedAt      int64              `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt     int64              `json:"lastRefreshedAt"`
	AccessTokenSealed   string             `json:"accessTokenSealed,omitempty"`
	RefreshTokenSealed  string             `json:"refreshTokenSealed,omitempty"`
	UserInfoRawSealed   string             `json:"userInfoRawSealed,omitempty"`
	UserPlanRawSealed   string             `json:"userPlanRawSealed,omitempty"`
	CreditUsageRawSealed string            `json:"creditUsageRawSealed,omitempty"`
}

func (s storedQoderAccount) toPublic() QoderAccountRecord {
	var tags []string
	if len(s.Tags) > 0 {
		tags = append([]string(nil), s.Tags...)
	}
	var quota *QoderQuota
	if s.Quota != nil {
		cp := *s.Quota
		quota = &cp
	}
	var chk *QoderCheckinState
	if s.Checkin != nil {
		cp := *s.Checkin
		chk = &cp
	}
	return QoderAccountRecord{
		ID:              s.ID,
		Email:           s.Email,
		UserID:          s.UserID,
		DisplayName:     s.DisplayName,
		Channel:         normalizeQoderChannel(s.Channel),
		PlanType:        s.PlanType,
		HasRefreshToken: strings.TrimSpace(s.RefreshTokenSealed) != "",
		HasAccessToken:  strings.TrimSpace(s.AccessTokenSealed) != "",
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

// storedKiroAccount 为持久化层专属 Kiro 记录。
type storedKiroAccount struct {
	ID                 string     `json:"id"`
	Email              string     `json:"email"`
	UserID             string     `json:"userId,omitempty"`
	LoginProvider      string     `json:"loginProvider,omitempty"`
	AuthMethod         string     `json:"authMethod,omitempty"`
	IDCRegion          string     `json:"idcRegion,omitempty"`
	IssuerURL          string     `json:"issuerUrl,omitempty"`
	ClientID           string     `json:"clientId,omitempty"`
	ClientIDHash       string     `json:"clientIdHash,omitempty"`
	Scopes             string     `json:"scopes,omitempty"`
	LoginHint          string     `json:"loginHint,omitempty"`
	TokenType          string     `json:"tokenType,omitempty"`
	ExpiresAt          int64      `json:"expiresAt,omitempty"`
	Status             string     `json:"status,omitempty"`
	StatusReason       string     `json:"statusReason,omitempty"`
	Quota              *KiroQuota `json:"quota,omitempty"`
	QuotaError         string     `json:"quotaError,omitempty"`
	RequiresReauth     bool       `json:"requiresReauth"`
	ReauthReason       string     `json:"reauthReason,omitempty"`
	GroupID            string     `json:"groupId,omitempty"`
	Tags               []string   `json:"tags,omitempty"`
	Notes              string     `json:"notes,omitempty"`
	Priority           int        `json:"priority"`
	CreatedAt          int64      `json:"createdAt"`
	LastUsedAt         int64      `json:"lastUsedAt"`
	LastSwitchedAt     int64      `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt    int64      `json:"lastRefreshedAt"`
	AccessTokenSealed  string     `json:"accessTokenSealed,omitempty"`
	RefreshTokenSealed string     `json:"refreshTokenSealed,omitempty"`
	ClientSecretSealed string     `json:"clientSecretSealed,omitempty"`
	AuthRawSealed      string     `json:"authRawSealed,omitempty"`
	ProfileRawSealed   string     `json:"profileRawSealed,omitempty"`
	UsageRawSealed     string     `json:"usageRawSealed,omitempty"`
}

func isKiroStatusBanned(status, reason string) bool {
	s := strings.ToLower(strings.TrimSpace(status))
	r := strings.ToLower(strings.TrimSpace(reason))
	return s == "banned" || s == "ban" || s == "forbidden" ||
		strings.Contains(r, "banned") || strings.Contains(r, "suspended") ||
		strings.Contains(r, "forbidden") || strings.Contains(r, "封禁")
}

func (s storedKiroAccount) toPublic() KiroAccountRecord {
	var tags []string
	if len(s.Tags) > 0 {
		tags = append([]string(nil), s.Tags...)
	}
	var quota *KiroQuota
	if s.Quota != nil {
		cp := *s.Quota
		quota = &cp
	}
	return KiroAccountRecord{
		ID:              s.ID,
		Email:           s.Email,
		UserID:          s.UserID,
		LoginProvider:   s.LoginProvider,
		AuthMethod:      s.AuthMethod,
		IDCRegion:       s.IDCRegion,
		IssuerURL:       s.IssuerURL,
		ClientID:        s.ClientID,
		Status:          s.Status,
		StatusReason:    s.StatusReason,
		IsBanned:        isKiroStatusBanned(s.Status, s.StatusReason),
		HasRefreshToken: strings.TrimSpace(s.RefreshTokenSealed) != "",
		HasAccessToken:  strings.TrimSpace(s.AccessTokenSealed) != "",
		ExpiresAt:       s.ExpiresAt,
		Quota:           quota,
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

// storedCursorAccount 为持久化层专属 Cursor 记录。
type storedCursorAccount struct {
	ID                 string       `json:"id"`
	Email              string       `json:"email"`
	AuthID             string       `json:"authId,omitempty"`
	Name               string       `json:"name,omitempty"`
	MembershipType     string       `json:"membershipType,omitempty"`
	SubscriptionStatus string       `json:"subscriptionStatus,omitempty"`
	SignUpType         string       `json:"signUpType,omitempty"`
	IsEnterprise       bool         `json:"isEnterprise,omitempty"`
	IsTeamMember       bool         `json:"isTeamMember,omitempty"`
	Status             string           `json:"status,omitempty"`
	StatusReason       string           `json:"statusReason,omitempty"`
	Quota              *CursorQuota     `json:"quota,omitempty"`
	SandUsage          *CursorSandUsage `json:"sandUsage,omitempty"`
	QuotaError         string           `json:"quotaError,omitempty"`
	RequiresReauth     bool         `json:"requiresReauth"`
	ReauthReason       string       `json:"reauthReason,omitempty"`
	GroupID            string       `json:"groupId,omitempty"`
	Tags               []string     `json:"tags,omitempty"`
	Notes              string       `json:"notes,omitempty"`
	Priority           int          `json:"priority"`
	CreatedAt          int64        `json:"createdAt"`
	LastUsedAt         int64        `json:"lastUsedAt"`
	LastSwitchedAt     int64        `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt    int64        `json:"lastRefreshedAt"`
	AccessTokenSealed  string       `json:"accessTokenSealed,omitempty"`
	RefreshTokenSealed string       `json:"refreshTokenSealed,omitempty"`
	AuthRawSealed      string       `json:"authRawSealed,omitempty"`
	UsageRawSealed     string       `json:"usageRawSealed,omitempty"`
}

func (s storedCursorAccount) toPublic() CursorAccountRecord {
	var tags []string
	if len(s.Tags) > 0 {
		tags = append([]string(nil), s.Tags...)
	}
	var quota *CursorQuota
	if s.Quota != nil {
		cp := *s.Quota
		if s.Quota.Credits != nil {
			cc := *s.Quota.Credits
			cp.Credits = &cc
		}
		if s.Quota.SandUsage != nil {
			su := *s.Quota.SandUsage
			cp.SandUsage = &su
		}
		quota = &cp
	}
	return CursorAccountRecord{
		ID:                 s.ID,
		Email:              s.Email,
		AuthID:             s.AuthID,
		Name:               s.Name,
		MembershipType:     s.MembershipType,
		SubscriptionStatus: s.SubscriptionStatus,
		SignUpType:         s.SignUpType,
		IsEnterprise:       s.IsEnterprise,
		IsTeamMember:       s.IsTeamMember,
		Status:             s.Status,
		StatusReason:       s.StatusReason,
		IsBanned:           isKiroStatusBanned(s.Status, s.StatusReason),
		HasRefreshToken:    strings.TrimSpace(s.RefreshTokenSealed) != "",
		HasAccessToken:     strings.TrimSpace(s.AccessTokenSealed) != "",
		Quota:              quota,
		QuotaError:         s.QuotaError,
		RequiresReauth:     s.RequiresReauth,
		ReauthReason:       s.ReauthReason,
		GroupID:            s.GroupID,
		Tags:               tags,
		Notes:              s.Notes,
		Priority:           s.Priority,
		CreatedAt:          s.CreatedAt,
		LastUsedAt:         s.LastUsedAt,
		LastSwitchedAt:     s.LastSwitchedAt,
		LastRefreshedAt:    s.LastRefreshedAt,
	}
}

func normalizeTraeVariant(raw string) string {
	switch strings.ToLower(strings.ReplaceAll(strings.TrimSpace(raw), "-", "_")) {
	case TraeVariantCN:
		return TraeVariantCN
	case TraeVariantSoloCN:
		return TraeVariantSoloCN
	case TraeVariantSolo:
		return TraeVariantSolo
	case TraeVariantGlobal:
		return TraeVariantGlobal
	default:
		return TraeVariantCN
	}
}

func isTraeCNVariant(variant string) bool {
	v := normalizeTraeVariant(variant)
	return v == TraeVariantCN || v == TraeVariantSoloCN
}

func normalizeQoderChannel(raw string) string {
	switch strings.ToLower(strings.ReplaceAll(strings.TrimSpace(raw), "-", "_")) {
	case QoderChannelGlobal, "global", "global_ide":
		return QoderChannelGlobal
	case QoderChannelCN, "cn", "public_cn":
		return QoderChannelCN
	default:
		return QoderChannelCN
	}
}

func normalizeNewPlatformsStateV4(s *persistedHubStateV4) {
	if s.Settings.TraeAutoCheckin.StartTime == "" {
		s.Settings.TraeAutoCheckin.StartTime = "08:30"
	}
	if s.Settings.TraeAutoCheckin.EndTime == "" {
		s.Settings.TraeAutoCheckin.EndTime = "10:30"
	}
	if s.Settings.QoderAutoCheckin.StartTime == "" {
		s.Settings.QoderAutoCheckin.StartTime = "08:30"
	}
	if s.Settings.QoderAutoCheckin.EndTime == "" {
		s.Settings.QoderAutoCheckin.EndTime = "10:30"
	}
	if s.TraeAccounts == nil {
		s.TraeAccounts = make([]storedTraeAccount, 0)
	}
	if s.QoderAccounts == nil {
		s.QoderAccounts = make([]storedQoderAccount, 0)
	}
	if s.KiroAccounts == nil {
		s.KiroAccounts = make([]storedKiroAccount, 0)
	}
	if s.CursorAccounts == nil {
		s.CursorAccounts = make([]storedCursorAccount, 0)
	}
	if s.TraeCheckinLogs == nil {
		s.TraeCheckinLogs = make([]PlatformCheckinLogRecord, 0)
	}
	if s.TraeCheckinSchedules == nil {
		s.TraeCheckinSchedules = map[string]wbCheckinSchedule{}
	}
	if s.QoderCheckinLogs == nil {
		s.QoderCheckinLogs = make([]PlatformCheckinLogRecord, 0)
	}
	if s.QoderCheckinSchedules == nil {
		s.QoderCheckinSchedules = map[string]wbCheckinSchedule{}
	}
	if s.Settings.AutoGuard.Trae.ScopeMode == "" {
		s.Settings.AutoGuard.Trae = defaultPercentAutoSwitchConfig()
	}
	if s.Settings.AutoGuard.Qoder.ScopeMode == "" {
		s.Settings.AutoGuard.Qoder = defaultPercentAutoSwitchConfig()
	}
	if s.Settings.AutoGuard.Kiro.ScopeMode == "" {
		s.Settings.AutoGuard.Kiro = defaultPercentAutoSwitchConfig()
	}
	if s.Settings.AutoGuard.Cursor.ScopeMode == "" {
		s.Settings.AutoGuard.Cursor = defaultPercentAutoSwitchConfig()
	}
}
