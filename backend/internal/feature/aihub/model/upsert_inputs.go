package model

// RefreshTarget 描述一次异步批量刷新的单账号目标。
type RefreshTarget struct {
	Platform string
	ID       string
	Label    string
}

func (t RefreshTarget) Key() string {
	return t.Platform + ":" + t.ID
}

type CodexIdentity struct {
	Email          string
	UserID         string
	PlanType       string
	AccountID      string
	OrganizationID string
}

type TraeDeviceKeyPair struct {
	PrivateKeyPEM string `json:"privateKeyPEM"`
	PublicKeyPEM  string `json:"publicKeyPEM"`
}

type TraeUpsertInput struct {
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
	DeviceKeyPair  *TraeDeviceKeyPair
}

type QoderUpsertInput struct {
	Email               string
	UserID              string
	DisplayName         string
	Channel             string
	PlanType            string
	VerifiedOpenAPIHost string
	ExpiresAt           int64
	AccessToken         string
	RefreshToken        string
	UserInfoRaw         map[string]any
	UserPlanRaw         map[string]any
	CreditUsageRaw      map[string]any
}

type KiroUpsertInput struct {
	Email         string
	UserID        string
	LoginProvider string
	AuthMethod    string
	IDCRegion     string
	IssuerURL     string
	ClientID      string
	ClientIDHash  string
	Scopes        string
	LoginHint     string
	TokenType     string
	ExpiresAt     int64
	Status        string
	StatusReason  string
	AccessToken   string
	RefreshToken  string
	ClientSecret  string
	AuthRaw       map[string]any
	ProfileRaw    map[string]any
	UsageRaw      map[string]any
}

type CursorUpsertInput struct {
	Email              string
	AuthID             string
	Name               string
	MembershipType     string
	SubscriptionStatus string
	SignUpType         string
	IsEnterprise       bool
	IsTeamMember       bool
	Status             string
	StatusReason       string
	AccessToken        string
	RefreshToken       string
	AuthRaw            map[string]any
	UsageRaw           map[string]any
	SandUsage          *CursorSandUsage
}
