package aihub

import (
	"sort"
	"strings"
)

// SyncTraeEntry / SyncQoderEntry / SyncKiroEntry / SyncCursorEntry 为跨机 E2EE 同步载荷。
type SyncTraeEntry struct {
	ID            string            `json:"id"`
	Email         string            `json:"email"`
	UserID        string            `json:"userId,omitempty"`
	Nickname      string            `json:"nickname,omitempty"`
	Variant       string            `json:"variant"`
	Region        string            `json:"region,omitempty"`
	PlanType      string            `json:"planType,omitempty"`
	PlanResetAt   int64             `json:"planResetAt,omitempty"`
	TokenType     string            `json:"tokenType,omitempty"`
	ExpiresAt     int64             `json:"expiresAt,omitempty"`
	Quota         *TraeQuota        `json:"quota,omitempty"`
	Checkin       *TraeCheckinState `json:"checkin,omitempty"`
	GroupID       string            `json:"groupId,omitempty"`
	Tags          []string          `json:"tags,omitempty"`
	Notes         string            `json:"notes,omitempty"`
	Priority      int               `json:"priority,omitempty"`
	CreatedAt     int64             `json:"createdAt,omitempty"`
	LastUsedAt    int64             `json:"lastUsedAt,omitempty"`
	LastSwitchedAt int64            `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt int64           `json:"lastRefreshedAt,omitempty"`
	AccessToken   string            `json:"accessToken,omitempty"`
	RefreshToken  string            `json:"refreshToken,omitempty"`
	AuthRaw       string            `json:"authRaw,omitempty"`
	UserTagRaw    string            `json:"userTagRaw,omitempty"`
	DeviceKeyPair string            `json:"deviceKeyPair,omitempty"`
}

type SyncQoderEntry struct {
	ID            string             `json:"id"`
	Email         string             `json:"email"`
	UserID        string             `json:"userId,omitempty"`
	DisplayName   string             `json:"displayName,omitempty"`
	Channel       string             `json:"channel"`
	PlanType      string             `json:"planType,omitempty"`
	ExpiresAt     int64              `json:"expiresAt,omitempty"`
	Quota         *QoderQuota        `json:"quota,omitempty"`
	Checkin       *QoderCheckinState `json:"checkin,omitempty"`
	GroupID       string             `json:"groupId,omitempty"`
	Tags          []string           `json:"tags,omitempty"`
	Notes         string             `json:"notes,omitempty"`
	Priority      int                `json:"priority,omitempty"`
	CreatedAt     int64              `json:"createdAt,omitempty"`
	LastUsedAt    int64              `json:"lastUsedAt,omitempty"`
	LastSwitchedAt int64             `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt int64            `json:"lastRefreshedAt,omitempty"`
	AccessToken   string             `json:"accessToken,omitempty"`
	RefreshToken  string             `json:"refreshToken,omitempty"`
	UserInfoRaw   string             `json:"userInfoRaw,omitempty"`
}

type SyncKiroEntry struct {
	ID            string     `json:"id"`
	Email         string     `json:"email"`
	UserID        string     `json:"userId,omitempty"`
	LoginProvider string     `json:"loginProvider,omitempty"`
	AuthMethod    string     `json:"authMethod,omitempty"`
	IDCRegion     string     `json:"idcRegion,omitempty"`
	IssuerURL     string     `json:"issuerUrl,omitempty"`
	ClientID      string     `json:"clientId,omitempty"`
	ClientIDHash  string     `json:"clientIdHash,omitempty"`
	Status        string     `json:"status,omitempty"`
	StatusReason  string     `json:"statusReason,omitempty"`
	TokenType     string     `json:"tokenType,omitempty"`
	ExpiresAt     int64      `json:"expiresAt,omitempty"`
	Quota         *KiroQuota `json:"quota,omitempty"`
	GroupID       string     `json:"groupId,omitempty"`
	Tags          []string   `json:"tags,omitempty"`
	Notes         string     `json:"notes,omitempty"`
	Priority      int        `json:"priority,omitempty"`
	CreatedAt     int64      `json:"createdAt,omitempty"`
	LastUsedAt    int64      `json:"lastUsedAt,omitempty"`
	LastSwitchedAt int64     `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt int64    `json:"lastRefreshedAt,omitempty"`
	AccessToken   string     `json:"accessToken,omitempty"`
	RefreshToken  string     `json:"refreshToken,omitempty"`
	ClientSecret  string     `json:"clientSecret,omitempty"`
	AuthRaw       string     `json:"authRaw,omitempty"`
}

type SyncCursorEntry struct {
	ID                 string           `json:"id"`
	Email              string           `json:"email"`
	AuthID             string           `json:"authId,omitempty"`
	Name               string           `json:"name,omitempty"`
	MembershipType     string           `json:"membershipType,omitempty"`
	SubscriptionStatus string           `json:"subscriptionStatus,omitempty"`
	SignUpType         string           `json:"signUpType,omitempty"`
	IsEnterprise       bool             `json:"isEnterprise,omitempty"`
	IsTeamMember       bool             `json:"isTeamMember,omitempty"`
	Status             string           `json:"status,omitempty"`
	StatusReason       string           `json:"statusReason,omitempty"`
	Quota              *CursorQuota     `json:"quota,omitempty"`
	SandUsage          *CursorSandUsage `json:"sandUsage,omitempty"`
	GroupID            string           `json:"groupId,omitempty"`
	Tags               []string         `json:"tags,omitempty"`
	Notes              string           `json:"notes,omitempty"`
	Priority           int              `json:"priority,omitempty"`
	CreatedAt          int64            `json:"createdAt,omitempty"`
	LastUsedAt         int64            `json:"lastUsedAt,omitempty"`
	LastSwitchedAt     int64            `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt    int64            `json:"lastRefreshedAt,omitempty"`
	AccessToken        string           `json:"accessToken,omitempty"`
	RefreshToken       string           `json:"refreshToken,omitempty"`
}

func (r *Runtime) exportNewPlatformSyncEntries(
	traeSrc []storedTraeAccount,
	qoderSrc []storedQoderAccount,
	kiroSrc []storedKiroAccount,
	cursorSrc []storedCursorAccount,
) ([]SyncTraeEntry, []SyncQoderEntry, []SyncKiroEntry, []SyncCursorEntry) {
	trae := make([]SyncTraeEntry, 0, len(traeSrc))
	for _, a := range traeSrc {
		trae = append(trae, SyncTraeEntry{
			ID: a.ID, Email: a.Email, UserID: a.UserID, Nickname: a.Nickname, Variant: normalizeTraeVariant(a.Variant),
			Region: a.Region, PlanType: a.PlanType, PlanResetAt: a.PlanResetAt, TokenType: a.TokenType, ExpiresAt: a.ExpiresAt,
			Quota: a.Quota, Checkin: a.Checkin, GroupID: a.GroupID, Tags: append([]string(nil), a.Tags...), Notes: a.Notes,
			Priority: a.Priority, CreatedAt: a.CreatedAt, LastUsedAt: a.LastUsedAt, LastSwitchedAt: a.LastSwitchedAt, LastRefreshedAt: a.LastRefreshedAt,
			AccessToken: r.openSecret(a.AccessTokenSealed), RefreshToken: r.openSecret(a.RefreshTokenSealed),
			AuthRaw: r.openSecret(a.AuthRawSealed), UserTagRaw: a.UserTagRaw, DeviceKeyPair: r.openSecret(a.DeviceKeyPairSealed),
		})
	}
	qoder := make([]SyncQoderEntry, 0, len(qoderSrc))
	for _, a := range qoderSrc {
		qoder = append(qoder, SyncQoderEntry{
			ID: a.ID, Email: a.Email, UserID: a.UserID, DisplayName: a.DisplayName, Channel: normalizeQoderChannel(a.Channel),
			PlanType: a.PlanType, ExpiresAt: a.ExpiresAt, Quota: a.Quota, Checkin: a.Checkin, GroupID: a.GroupID,
			Tags: append([]string(nil), a.Tags...), Notes: a.Notes, Priority: a.Priority,
			CreatedAt: a.CreatedAt, LastUsedAt: a.LastUsedAt, LastSwitchedAt: a.LastSwitchedAt, LastRefreshedAt: a.LastRefreshedAt,
			AccessToken: r.openSecret(a.AccessTokenSealed), RefreshToken: r.openSecret(a.RefreshTokenSealed), UserInfoRaw: r.openSecret(a.UserInfoRawSealed),
		})
	}
	kiro := make([]SyncKiroEntry, 0, len(kiroSrc))
	for _, a := range kiroSrc {
		kiro = append(kiro, SyncKiroEntry{
			ID: a.ID, Email: a.Email, UserID: a.UserID, LoginProvider: a.LoginProvider, AuthMethod: a.AuthMethod,
			IDCRegion: a.IDCRegion, IssuerURL: a.IssuerURL, ClientID: a.ClientID, ClientIDHash: a.ClientIDHash,
			Status: a.Status, StatusReason: a.StatusReason, TokenType: a.TokenType, ExpiresAt: a.ExpiresAt, Quota: a.Quota,
			GroupID: a.GroupID, Tags: append([]string(nil), a.Tags...), Notes: a.Notes, Priority: a.Priority,
			CreatedAt: a.CreatedAt, LastUsedAt: a.LastUsedAt, LastSwitchedAt: a.LastSwitchedAt, LastRefreshedAt: a.LastRefreshedAt,
			AccessToken: r.openSecret(a.AccessTokenSealed), RefreshToken: r.openSecret(a.RefreshTokenSealed),
			ClientSecret: r.openSecret(a.ClientSecretSealed), AuthRaw: r.openSecret(a.AuthRawSealed),
		})
	}
	cursor := make([]SyncCursorEntry, 0, len(cursorSrc))
	for _, a := range cursorSrc {
		cursor = append(cursor, SyncCursorEntry{
			ID: a.ID, Email: a.Email, AuthID: a.AuthID, Name: a.Name, MembershipType: a.MembershipType,
			SubscriptionStatus: a.SubscriptionStatus, SignUpType: a.SignUpType, IsEnterprise: a.IsEnterprise, IsTeamMember: a.IsTeamMember,
			Status: a.Status, StatusReason: a.StatusReason, Quota: a.Quota, SandUsage: a.SandUsage, GroupID: a.GroupID,
			Tags: append([]string(nil), a.Tags...), Notes: a.Notes, Priority: a.Priority,
			CreatedAt: a.CreatedAt, LastUsedAt: a.LastUsedAt, LastSwitchedAt: a.LastSwitchedAt, LastRefreshedAt: a.LastRefreshedAt,
			AccessToken: r.openSecret(a.AccessTokenSealed), RefreshToken: r.openSecret(a.RefreshTokenSealed),
		})
	}
	sort.Slice(trae, func(i, j int) bool { return trae[i].ID < trae[j].ID })
	sort.Slice(qoder, func(i, j int) bool { return qoder[i].ID < qoder[j].ID })
	sort.Slice(kiro, func(i, j int) bool { return kiro[i].ID < kiro[j].ID })
	sort.Slice(cursor, func(i, j int) bool { return cursor[i].ID < cursor[j].ID })
	return trae, qoder, kiro, cursor
}

func (r *Runtime) diffNewPlatformSync(st persistedHubStateV4, inc SyncSnapshot, isReplace bool, out *SyncDiffPreview) {
	out.Trae = diffSliceByKey(st.TraeAccounts, inc.TraeAccounts, isReplace,
		func(a storedTraeAccount) (string, int64) { return syncKey(a.ID, a.Variant+"|"+nonEmptyOr(a.UserID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) },
		func(a SyncTraeEntry) (string, int64) { return syncKey(a.ID, a.Variant+"|"+nonEmptyOr(a.UserID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) })
	out.Qoder = diffSliceByKey(st.QoderAccounts, inc.QoderAccounts, isReplace,
		func(a storedQoderAccount) (string, int64) { return syncKey(a.ID, a.Channel+"|"+nonEmptyOr(a.UserID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) },
		func(a SyncQoderEntry) (string, int64) { return syncKey(a.ID, a.Channel+"|"+nonEmptyOr(a.UserID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) })
	out.Kiro = diffSliceByKey(st.KiroAccounts, inc.KiroAccounts, isReplace,
		func(a storedKiroAccount) (string, int64) { return syncKey(a.ID, nonEmptyOr(a.UserID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) },
		func(a SyncKiroEntry) (string, int64) { return syncKey(a.ID, nonEmptyOr(a.UserID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) })
	out.Cursor = diffSliceByKey(st.CursorAccounts, inc.CursorAccounts, isReplace,
		func(a storedCursorAccount) (string, int64) { return syncKey(a.ID, nonEmptyOr(a.AuthID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) },
		func(a SyncCursorEntry) (string, int64) { return syncKey(a.ID, nonEmptyOr(a.AuthID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) })
}

func syncKey(id, fallback string) string {
	if id != "" {
		return "id:" + id
	}
	return strings.ToLower(strings.TrimSpace(fallback))
}

func (r *Runtime) sealNewPlatformSyncEntries(inc SyncSnapshot) ([]storedTraeAccount, []storedQoderAccount, []storedKiroAccount, []storedCursorAccount, error) {
	traeIn := make([]storedTraeAccount, 0, len(inc.TraeAccounts))
	for _, e := range inc.TraeAccounts {
		at, err := r.sealSecret(e.AccessToken)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		rt, err := r.sealSecret(e.RefreshToken)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		ar, err := r.sealSecret(e.AuthRaw)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		dk, err := r.sealSecret(e.DeviceKeyPair)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		traeIn = append(traeIn, storedTraeAccount{
			ID: e.ID, Email: e.Email, UserID: e.UserID, Nickname: e.Nickname, Variant: normalizeTraeVariant(e.Variant),
			Region: e.Region, PlanType: e.PlanType, PlanResetAt: e.PlanResetAt, TokenType: e.TokenType, ExpiresAt: e.ExpiresAt,
			Quota: e.Quota, Checkin: e.Checkin, GroupID: e.GroupID, Tags: append([]string(nil), e.Tags...), Notes: e.Notes,
			Priority: e.Priority, CreatedAt: e.CreatedAt, LastUsedAt: e.LastUsedAt, LastSwitchedAt: e.LastSwitchedAt, LastRefreshedAt: e.LastRefreshedAt,
			AccessTokenSealed: at, RefreshTokenSealed: rt, AuthRawSealed: ar, UserTagRaw: e.UserTagRaw, DeviceKeyPairSealed: dk,
		})
	}
	qoderIn := make([]storedQoderAccount, 0, len(inc.QoderAccounts))
	for _, e := range inc.QoderAccounts {
		at, err := r.sealSecret(e.AccessToken)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		rt, err := r.sealSecret(e.RefreshToken)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		ui, err := r.sealSecret(e.UserInfoRaw)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		qoderIn = append(qoderIn, storedQoderAccount{
			ID: e.ID, Email: e.Email, UserID: e.UserID, DisplayName: e.DisplayName, Channel: normalizeQoderChannel(e.Channel),
			PlanType: e.PlanType, ExpiresAt: e.ExpiresAt, Quota: e.Quota, Checkin: e.Checkin, GroupID: e.GroupID,
			Tags: append([]string(nil), e.Tags...), Notes: e.Notes, Priority: e.Priority,
			CreatedAt: e.CreatedAt, LastUsedAt: e.LastUsedAt, LastSwitchedAt: e.LastSwitchedAt, LastRefreshedAt: e.LastRefreshedAt,
			AccessTokenSealed: at, RefreshTokenSealed: rt, UserInfoRawSealed: ui,
		})
	}
	kiroIn := make([]storedKiroAccount, 0, len(inc.KiroAccounts))
	for _, e := range inc.KiroAccounts {
		at, err := r.sealSecret(e.AccessToken)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		rt, err := r.sealSecret(e.RefreshToken)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		cs, err := r.sealSecret(e.ClientSecret)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		ar, err := r.sealSecret(e.AuthRaw)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		kiroIn = append(kiroIn, storedKiroAccount{
			ID: e.ID, Email: e.Email, UserID: e.UserID, LoginProvider: e.LoginProvider, AuthMethod: e.AuthMethod,
			IDCRegion: e.IDCRegion, IssuerURL: e.IssuerURL, ClientID: e.ClientID, ClientIDHash: e.ClientIDHash,
			Status: e.Status, StatusReason: e.StatusReason, TokenType: e.TokenType, ExpiresAt: e.ExpiresAt, Quota: e.Quota,
			GroupID: e.GroupID, Tags: append([]string(nil), e.Tags...), Notes: e.Notes, Priority: e.Priority,
			CreatedAt: e.CreatedAt, LastUsedAt: e.LastUsedAt, LastSwitchedAt: e.LastSwitchedAt, LastRefreshedAt: e.LastRefreshedAt,
			AccessTokenSealed: at, RefreshTokenSealed: rt, ClientSecretSealed: cs, AuthRawSealed: ar,
		})
	}
	cursorIn := make([]storedCursorAccount, 0, len(inc.CursorAccounts))
	for _, e := range inc.CursorAccounts {
		at, err := r.sealSecret(e.AccessToken)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		rt, err := r.sealSecret(e.RefreshToken)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		cursorIn = append(cursorIn, storedCursorAccount{
			ID: e.ID, Email: e.Email, AuthID: e.AuthID, Name: e.Name, MembershipType: e.MembershipType,
			SubscriptionStatus: e.SubscriptionStatus, SignUpType: e.SignUpType, IsEnterprise: e.IsEnterprise, IsTeamMember: e.IsTeamMember,
			Status: e.Status, StatusReason: e.StatusReason, Quota: e.Quota, SandUsage: e.SandUsage, GroupID: e.GroupID,
			Tags: append([]string(nil), e.Tags...), Notes: e.Notes, Priority: e.Priority,
			CreatedAt: e.CreatedAt, LastUsedAt: e.LastUsedAt, LastSwitchedAt: e.LastSwitchedAt, LastRefreshedAt: e.LastRefreshedAt,
			AccessTokenSealed: at, RefreshTokenSealed: rt,
		})
	}
	return traeIn, qoderIn, kiroIn, cursorIn, nil
}

func (r *Runtime) mergeNewPlatformsSyncLocked(traeIn []storedTraeAccount, qoderIn []storedQoderAccount, kiroIn []storedKiroAccount, cursorIn []storedCursorAccount) {
	mergeSlice := func(existingLen int, lookup func(int) (string, int64), incKey func() string, incTs int64, replace func(int), appendFn func()) {
		idx := -1
		k := incKey()
		for i := 0; i < existingLen; i++ {
			ek, _ := lookup(i)
			if ek == k {
				idx = i
				break
			}
		}
		if idx >= 0 {
			_, lTs := lookup(idx)
			if incTs > lTs {
				replace(idx)
			}
		} else {
			appendFn()
		}
	}
	for _, inc := range traeIn {
		item := inc
		mergeSlice(len(r.state.TraeAccounts),
			func(i int) (string, int64) { a := r.state.TraeAccounts[i]; return syncKey(a.ID, a.Variant+"|"+nonEmptyOr(a.UserID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) },
			func() string { return syncKey(item.ID, item.Variant+"|"+nonEmptyOr(item.UserID, item.Email)) },
			maxTs(item.LastUsedAt, item.LastSwitchedAt, item.LastRefreshedAt),
			func(i int) { item.Priority = r.state.TraeAccounts[i].Priority; r.state.TraeAccounts[i] = item },
			func() { item.Priority = len(r.state.TraeAccounts); r.state.TraeAccounts = append(r.state.TraeAccounts, item) })
	}
	for _, inc := range qoderIn {
		item := inc
		mergeSlice(len(r.state.QoderAccounts),
			func(i int) (string, int64) { a := r.state.QoderAccounts[i]; return syncKey(a.ID, a.Channel+"|"+nonEmptyOr(a.UserID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) },
			func() string { return syncKey(item.ID, item.Channel+"|"+nonEmptyOr(item.UserID, item.Email)) },
			maxTs(item.LastUsedAt, item.LastSwitchedAt, item.LastRefreshedAt),
			func(i int) { item.Priority = r.state.QoderAccounts[i].Priority; r.state.QoderAccounts[i] = item },
			func() { item.Priority = len(r.state.QoderAccounts); r.state.QoderAccounts = append(r.state.QoderAccounts, item) })
	}
	for _, inc := range kiroIn {
		item := inc
		mergeSlice(len(r.state.KiroAccounts),
			func(i int) (string, int64) { a := r.state.KiroAccounts[i]; return syncKey(a.ID, nonEmptyOr(a.UserID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) },
			func() string { return syncKey(item.ID, nonEmptyOr(item.UserID, item.Email)) },
			maxTs(item.LastUsedAt, item.LastSwitchedAt, item.LastRefreshedAt),
			func(i int) { item.Priority = r.state.KiroAccounts[i].Priority; r.state.KiroAccounts[i] = item },
			func() { item.Priority = len(r.state.KiroAccounts); r.state.KiroAccounts = append(r.state.KiroAccounts, item) })
	}
	for _, inc := range cursorIn {
		item := inc
		mergeSlice(len(r.state.CursorAccounts),
			func(i int) (string, int64) { a := r.state.CursorAccounts[i]; return syncKey(a.ID, nonEmptyOr(a.AuthID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) },
			func() string { return syncKey(item.ID, nonEmptyOr(item.AuthID, item.Email)) },
			maxTs(item.LastUsedAt, item.LastSwitchedAt, item.LastRefreshedAt),
			func(i int) { item.Priority = r.state.CursorAccounts[i].Priority; r.state.CursorAccounts[i] = item },
			func() { item.Priority = len(r.state.CursorAccounts); r.state.CursorAccounts = append(r.state.CursorAccounts, item) })
	}
}
