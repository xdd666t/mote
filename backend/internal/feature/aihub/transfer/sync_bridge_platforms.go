package transfer

import (
	"sort"
	"strings"
	"mote/backend/internal/feature/aihub/model"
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
	Quota         *model.TraeQuota        `json:"quota,omitempty"`
	Checkin       *model.TraeCheckinState `json:"checkin,omitempty"`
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
	Quota         *model.QoderQuota        `json:"quota,omitempty"`
	Checkin       *model.QoderCheckinState `json:"checkin,omitempty"`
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
	Quota         *model.KiroQuota `json:"quota,omitempty"`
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
	Quota              *model.CursorQuota     `json:"quota,omitempty"`
	SandUsage          *model.CursorSandUsage `json:"sandUsage,omitempty"`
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

func (s *Service) exportNewPlatformSyncEntries(
	traeSrc []model.StoredTraeAccount,
	qoderSrc []model.StoredQoderAccount,
	kiroSrc []model.StoredKiroAccount,
	cursorSrc []model.StoredCursorAccount,
) ([]SyncTraeEntry, []SyncQoderEntry, []SyncKiroEntry, []SyncCursorEntry) {
	trae := make([]SyncTraeEntry, 0, len(traeSrc))
	for _, a := range traeSrc {
		trae = append(trae, SyncTraeEntry{
			ID: a.ID, Email: a.Email, UserID: a.UserID, Nickname: a.Nickname, Variant: model.NormalizeTraeVariant(a.Variant),
			Region: a.Region, PlanType: a.PlanType, PlanResetAt: a.PlanResetAt, TokenType: a.TokenType, ExpiresAt: a.ExpiresAt,
			Quota: a.Quota, Checkin: a.Checkin, GroupID: a.GroupID, Tags: append([]string(nil), a.Tags...), Notes: a.Notes,
			Priority: a.Priority, CreatedAt: a.CreatedAt, LastUsedAt: a.LastUsedAt, LastSwitchedAt: a.LastSwitchedAt, LastRefreshedAt: a.LastRefreshedAt,
			AccessToken: s.env.OpenSecret(a.AccessTokenSealed), RefreshToken: s.env.OpenSecret(a.RefreshTokenSealed),
			AuthRaw: s.env.OpenSecret(a.AuthRawSealed), UserTagRaw: a.UserTagRaw, DeviceKeyPair: s.env.OpenSecret(a.DeviceKeyPairSealed),
		})
	}
	qoder := make([]SyncQoderEntry, 0, len(qoderSrc))
	for _, a := range qoderSrc {
		qoder = append(qoder, SyncQoderEntry{
			ID: a.ID, Email: a.Email, UserID: a.UserID, DisplayName: a.DisplayName, Channel: model.NormalizeQoderChannel(a.Channel),
			PlanType: a.PlanType, ExpiresAt: a.ExpiresAt, Quota: a.Quota, Checkin: a.Checkin, GroupID: a.GroupID,
			Tags: append([]string(nil), a.Tags...), Notes: a.Notes, Priority: a.Priority,
			CreatedAt: a.CreatedAt, LastUsedAt: a.LastUsedAt, LastSwitchedAt: a.LastSwitchedAt, LastRefreshedAt: a.LastRefreshedAt,
			AccessToken: s.env.OpenSecret(a.AccessTokenSealed), RefreshToken: s.env.OpenSecret(a.RefreshTokenSealed), UserInfoRaw: s.env.OpenSecret(a.UserInfoRawSealed),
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
			AccessToken: s.env.OpenSecret(a.AccessTokenSealed), RefreshToken: s.env.OpenSecret(a.RefreshTokenSealed),
			ClientSecret: s.env.OpenSecret(a.ClientSecretSealed), AuthRaw: s.env.OpenSecret(a.AuthRawSealed),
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
			AccessToken: s.env.OpenSecret(a.AccessTokenSealed), RefreshToken: s.env.OpenSecret(a.RefreshTokenSealed),
		})
	}
	sort.Slice(trae, func(i, j int) bool { return trae[i].ID < trae[j].ID })
	sort.Slice(qoder, func(i, j int) bool { return qoder[i].ID < qoder[j].ID })
	sort.Slice(kiro, func(i, j int) bool { return kiro[i].ID < kiro[j].ID })
	sort.Slice(cursor, func(i, j int) bool { return cursor[i].ID < cursor[j].ID })
	return trae, qoder, kiro, cursor
}

func (s *Service) diffNewPlatformSync(st model.PersistedHubStateV4, inc SyncSnapshot, isReplace bool, out *SyncDiffPreview) {
	out.Trae = diffSliceByKey(st.TraeAccounts, inc.TraeAccounts, isReplace,
		func(a model.StoredTraeAccount) (string, int64) { return syncKey(a.ID, a.Variant+"|"+model.NonEmptyOr(a.UserID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) },
		func(a SyncTraeEntry) (string, int64) { return syncKey(a.ID, a.Variant+"|"+model.NonEmptyOr(a.UserID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) })
	out.Qoder = diffSliceByKey(st.QoderAccounts, inc.QoderAccounts, isReplace,
		func(a model.StoredQoderAccount) (string, int64) { return syncKey(a.ID, a.Channel+"|"+model.NonEmptyOr(a.UserID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) },
		func(a SyncQoderEntry) (string, int64) { return syncKey(a.ID, a.Channel+"|"+model.NonEmptyOr(a.UserID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) })
	out.Kiro = diffSliceByKey(st.KiroAccounts, inc.KiroAccounts, isReplace,
		func(a model.StoredKiroAccount) (string, int64) { return syncKey(a.ID, model.NonEmptyOr(a.UserID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) },
		func(a SyncKiroEntry) (string, int64) { return syncKey(a.ID, model.NonEmptyOr(a.UserID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) })
	out.Cursor = diffSliceByKey(st.CursorAccounts, inc.CursorAccounts, isReplace,
		func(a model.StoredCursorAccount) (string, int64) { return syncKey(a.ID, model.NonEmptyOr(a.AuthID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) },
		func(a SyncCursorEntry) (string, int64) { return syncKey(a.ID, model.NonEmptyOr(a.AuthID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) })
}

func syncKey(id, fallback string) string {
	if id != "" {
		return "id:" + id
	}
	return strings.ToLower(strings.TrimSpace(fallback))
}

func (s *Service) sealNewPlatformSyncEntries(inc SyncSnapshot) ([]model.StoredTraeAccount, []model.StoredQoderAccount, []model.StoredKiroAccount, []model.StoredCursorAccount, error) {
	traeIn := make([]model.StoredTraeAccount, 0, len(inc.TraeAccounts))
	for _, e := range inc.TraeAccounts {
		at, err := s.env.SealSecret(e.AccessToken)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		rt, err := s.env.SealSecret(e.RefreshToken)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		ar, err := s.env.SealSecret(e.AuthRaw)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		dk, err := s.env.SealSecret(e.DeviceKeyPair)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		traeIn = append(traeIn, model.StoredTraeAccount{
			ID: e.ID, Email: e.Email, UserID: e.UserID, Nickname: e.Nickname, Variant: model.NormalizeTraeVariant(e.Variant),
			Region: e.Region, PlanType: e.PlanType, PlanResetAt: e.PlanResetAt, TokenType: e.TokenType, ExpiresAt: e.ExpiresAt,
			Quota: e.Quota, Checkin: e.Checkin, GroupID: e.GroupID, Tags: append([]string(nil), e.Tags...), Notes: e.Notes,
			Priority: e.Priority, CreatedAt: e.CreatedAt, LastUsedAt: e.LastUsedAt, LastSwitchedAt: e.LastSwitchedAt, LastRefreshedAt: e.LastRefreshedAt,
			AccessTokenSealed: at, RefreshTokenSealed: rt, AuthRawSealed: ar, UserTagRaw: e.UserTagRaw, DeviceKeyPairSealed: dk,
		})
	}
	qoderIn := make([]model.StoredQoderAccount, 0, len(inc.QoderAccounts))
	for _, e := range inc.QoderAccounts {
		at, err := s.env.SealSecret(e.AccessToken)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		rt, err := s.env.SealSecret(e.RefreshToken)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		ui, err := s.env.SealSecret(e.UserInfoRaw)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		qoderIn = append(qoderIn, model.StoredQoderAccount{
			ID: e.ID, Email: e.Email, UserID: e.UserID, DisplayName: e.DisplayName, Channel: model.NormalizeQoderChannel(e.Channel),
			PlanType: e.PlanType, ExpiresAt: e.ExpiresAt, Quota: e.Quota, Checkin: e.Checkin, GroupID: e.GroupID,
			Tags: append([]string(nil), e.Tags...), Notes: e.Notes, Priority: e.Priority,
			CreatedAt: e.CreatedAt, LastUsedAt: e.LastUsedAt, LastSwitchedAt: e.LastSwitchedAt, LastRefreshedAt: e.LastRefreshedAt,
			AccessTokenSealed: at, RefreshTokenSealed: rt, UserInfoRawSealed: ui,
		})
	}
	kiroIn := make([]model.StoredKiroAccount, 0, len(inc.KiroAccounts))
	for _, e := range inc.KiroAccounts {
		at, err := s.env.SealSecret(e.AccessToken)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		rt, err := s.env.SealSecret(e.RefreshToken)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		cs, err := s.env.SealSecret(e.ClientSecret)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		ar, err := s.env.SealSecret(e.AuthRaw)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		kiroIn = append(kiroIn, model.StoredKiroAccount{
			ID: e.ID, Email: e.Email, UserID: e.UserID, LoginProvider: e.LoginProvider, AuthMethod: e.AuthMethod,
			IDCRegion: e.IDCRegion, IssuerURL: e.IssuerURL, ClientID: e.ClientID, ClientIDHash: e.ClientIDHash,
			Status: e.Status, StatusReason: e.StatusReason, TokenType: e.TokenType, ExpiresAt: e.ExpiresAt, Quota: e.Quota,
			GroupID: e.GroupID, Tags: append([]string(nil), e.Tags...), Notes: e.Notes, Priority: e.Priority,
			CreatedAt: e.CreatedAt, LastUsedAt: e.LastUsedAt, LastSwitchedAt: e.LastSwitchedAt, LastRefreshedAt: e.LastRefreshedAt,
			AccessTokenSealed: at, RefreshTokenSealed: rt, ClientSecretSealed: cs, AuthRawSealed: ar,
		})
	}
	cursorIn := make([]model.StoredCursorAccount, 0, len(inc.CursorAccounts))
	for _, e := range inc.CursorAccounts {
		at, err := s.env.SealSecret(e.AccessToken)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		rt, err := s.env.SealSecret(e.RefreshToken)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		cursorIn = append(cursorIn, model.StoredCursorAccount{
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

func (s *Service) mergeNewPlatformsSyncLocked(traeIn []model.StoredTraeAccount, qoderIn []model.StoredQoderAccount, kiroIn []model.StoredKiroAccount, cursorIn []model.StoredCursorAccount) {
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
		mergeSlice(len(s.repo.StateLocked().TraeAccounts),
			func(i int) (string, int64) { a := s.repo.StateLocked().TraeAccounts[i]; return syncKey(a.ID, a.Variant+"|"+model.NonEmptyOr(a.UserID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) },
			func() string { return syncKey(item.ID, item.Variant+"|"+model.NonEmptyOr(item.UserID, item.Email)) },
			maxTs(item.LastUsedAt, item.LastSwitchedAt, item.LastRefreshedAt),
			func(i int) { item.Priority = s.repo.StateLocked().TraeAccounts[i].Priority; s.repo.StateLocked().TraeAccounts[i] = item },
			func() { item.Priority = len(s.repo.StateLocked().TraeAccounts); s.repo.StateLocked().TraeAccounts = append(s.repo.StateLocked().TraeAccounts, item) })
	}
	for _, inc := range qoderIn {
		item := inc
		mergeSlice(len(s.repo.StateLocked().QoderAccounts),
			func(i int) (string, int64) { a := s.repo.StateLocked().QoderAccounts[i]; return syncKey(a.ID, a.Channel+"|"+model.NonEmptyOr(a.UserID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) },
			func() string { return syncKey(item.ID, item.Channel+"|"+model.NonEmptyOr(item.UserID, item.Email)) },
			maxTs(item.LastUsedAt, item.LastSwitchedAt, item.LastRefreshedAt),
			func(i int) { item.Priority = s.repo.StateLocked().QoderAccounts[i].Priority; s.repo.StateLocked().QoderAccounts[i] = item },
			func() { item.Priority = len(s.repo.StateLocked().QoderAccounts); s.repo.StateLocked().QoderAccounts = append(s.repo.StateLocked().QoderAccounts, item) })
	}
	for _, inc := range kiroIn {
		item := inc
		mergeSlice(len(s.repo.StateLocked().KiroAccounts),
			func(i int) (string, int64) { a := s.repo.StateLocked().KiroAccounts[i]; return syncKey(a.ID, model.NonEmptyOr(a.UserID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) },
			func() string { return syncKey(item.ID, model.NonEmptyOr(item.UserID, item.Email)) },
			maxTs(item.LastUsedAt, item.LastSwitchedAt, item.LastRefreshedAt),
			func(i int) { item.Priority = s.repo.StateLocked().KiroAccounts[i].Priority; s.repo.StateLocked().KiroAccounts[i] = item },
			func() { item.Priority = len(s.repo.StateLocked().KiroAccounts); s.repo.StateLocked().KiroAccounts = append(s.repo.StateLocked().KiroAccounts, item) })
	}
	for _, inc := range cursorIn {
		item := inc
		mergeSlice(len(s.repo.StateLocked().CursorAccounts),
			func(i int) (string, int64) { a := s.repo.StateLocked().CursorAccounts[i]; return syncKey(a.ID, model.NonEmptyOr(a.AuthID, a.Email)), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt) },
			func() string { return syncKey(item.ID, model.NonEmptyOr(item.AuthID, item.Email)) },
			maxTs(item.LastUsedAt, item.LastSwitchedAt, item.LastRefreshedAt),
			func(i int) { item.Priority = s.repo.StateLocked().CursorAccounts[i].Priority; s.repo.StateLocked().CursorAccounts[i] = item },
			func() { item.Priority = len(s.repo.StateLocked().CursorAccounts); s.repo.StateLocked().CursorAccounts = append(s.repo.StateLocked().CursorAccounts, item) })
	}
}
