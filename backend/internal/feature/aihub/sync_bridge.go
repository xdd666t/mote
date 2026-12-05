package aihub

import (
	"sort"
	"strings"
)

// SyncModuleDiff 描述单一模块在恢复前的增删改预测统计。
type SyncModuleDiff struct {
	Added     int `json:"added"`
	Updated   int `json:"updated"`
	KeptLocal int `json:"keptLocal"`
	Removed   int `json:"removed"`
}

// SyncDiffPreview 描述 AIHub 各子模块的差异预测。
type SyncDiffPreview struct {
	Codex       SyncModuleDiff `json:"codex"`
	Antigravity SyncModuleDiff `json:"antigravity"`
	WorkBuddy   SyncModuleDiff `json:"workbuddy"`
	Trae        SyncModuleDiff `json:"trae"`
	Qoder       SyncModuleDiff `json:"qoder"`
	Kiro        SyncModuleDiff `json:"kiro"`
	Cursor      SyncModuleDiff `json:"cursor"`
	Groups      SyncModuleDiff `json:"groups"`
	WakeupTasks SyncModuleDiff `json:"wakeupTasks"`
}

// SyncCodexEntry 表示可跨机迁移的 Codex 账号记录（Token 已用本机 Vault 解封，由外层 E2EE 信封保护）。
type SyncCodexEntry struct {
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
	RequiresReauth          bool        `json:"requiresReauth,omitempty"`
	ReauthReason            string      `json:"reauthReason,omitempty"`
	Disabled                bool        `json:"disabled,omitempty"`
	DisabledReason          string      `json:"disabledReason,omitempty"`
	GroupID                 string      `json:"groupId,omitempty"`
	Tags                    []string    `json:"tags,omitempty"`
	Notes                   string      `json:"notes,omitempty"`
	Priority                int         `json:"priority,omitempty"`
	CreatedAt               int64       `json:"createdAt,omitempty"`
	LastUsedAt              int64       `json:"lastUsedAt,omitempty"`
	LastSwitchedAt          int64       `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt         int64       `json:"lastRefreshedAt,omitempty"`
	TokenGeneration         int64       `json:"tokenGeneration,omitempty"`
	TokenUpdatedAt          int64       `json:"tokenUpdatedAt,omitempty"`
	AccessToken             string      `json:"accessToken,omitempty"`
	RefreshToken            string      `json:"refreshToken,omitempty"`
	IDToken                 string      `json:"idToken,omitempty"`
	APIKey                  string      `json:"apiKey,omitempty"`
}

// SyncAntigravityEntry 表示可跨机迁移的 Antigravity 账号记录。
type SyncAntigravityEntry struct {
	ID              string            `json:"id"`
	Email           string            `json:"email"`
	DisplayName     string            `json:"displayName,omitempty"`
	ProjectID       string            `json:"projectId,omitempty"`
	IsGCPTos        bool              `json:"isGcpTos,omitempty"`
	PendingOAuth    bool              `json:"pendingOAuth,omitempty"`
	Disabled        bool              `json:"disabled,omitempty"`
	DisabledReason  string            `json:"disabledReason,omitempty"`
	Quota           *AntigravityQuota `json:"quota,omitempty"`
	RequiresReauth  bool              `json:"requiresReauth,omitempty"`
	ReauthReason    string            `json:"reauthReason,omitempty"`
	GroupID         string            `json:"groupId,omitempty"`
	Tags            []string          `json:"tags,omitempty"`
	Notes           string            `json:"notes,omitempty"`
	Priority        int               `json:"priority,omitempty"`
	CreatedAt       int64             `json:"createdAt,omitempty"`
	LastUsedAt      int64             `json:"lastUsedAt,omitempty"`
	LastSwitchedAt  int64             `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt int64             `json:"lastRefreshedAt,omitempty"`
	TokenExpirySec  int64             `json:"tokenExpirySec,omitempty"`
	AccessToken     string            `json:"accessToken,omitempty"`
	RefreshToken    string            `json:"refreshToken,omitempty"`
	IDToken         string            `json:"idToken,omitempty"`
}

// SyncWorkBuddyEntry 表示可跨机迁移的 WorkBuddy 账号记录。
type SyncWorkBuddyEntry struct {
	ID              string                 `json:"id"`
	Email           string                 `json:"email"`
	UID             string                 `json:"uid,omitempty"`
	Nickname        string                 `json:"nickname,omitempty"`
	EnterpriseID    string                 `json:"enterpriseId,omitempty"`
	EnterpriseName  string                 `json:"enterpriseName,omitempty"`
	Domain          string                 `json:"domain,omitempty"`
	PaymentType     string                 `json:"paymentType,omitempty"`
	PlanType        string                 `json:"planType,omitempty"`
	Quota           *WorkBuddyQuota        `json:"quota,omitempty"`
	Checkin         *WorkBuddyCheckinState `json:"checkin,omitempty"`
	RequiresReauth  bool                   `json:"requiresReauth,omitempty"`
	ReauthReason    string                 `json:"reauthReason,omitempty"`
	GroupID         string                 `json:"groupId,omitempty"`
	Tags            []string               `json:"tags,omitempty"`
	Notes           string                 `json:"notes,omitempty"`
	Priority        int                    `json:"priority,omitempty"`
	CreatedAt       int64                  `json:"createdAt,omitempty"`
	LastUsedAt      int64                  `json:"lastUsedAt,omitempty"`
	LastSwitchedAt  int64                  `json:"lastSwitchedAt,omitempty"`
	LastRefreshedAt int64                  `json:"lastRefreshedAt,omitempty"`
	TokenType       string                 `json:"tokenType,omitempty"`
	ExpiresAt       int64                  `json:"expiresAt,omitempty"`
	AccessToken     string                 `json:"accessToken,omitempty"`
	RefreshToken    string                 `json:"refreshToken,omitempty"`
	AuthRaw         string                 `json:"authRaw,omitempty"`
	ProfileRaw      string                 `json:"profileRaw,omitempty"`
}

// SyncSnapshot 是 AIHub 的全量跨机同步载荷（不含本机绝对路径与进程实例）。
type SyncSnapshot struct {
	Settings            *AIHubSettings         `json:"settings,omitempty"`
	Groups              []AccountGroup         `json:"groups,omitempty"`
	Tags                []AccountTag           `json:"tags,omitempty"`
	WakeupTasks         []WakeupTask           `json:"wakeupTasks,omitempty"`
	CodexAccounts       []SyncCodexEntry       `json:"codexAccounts,omitempty"`
	AntigravityAccounts []SyncAntigravityEntry `json:"antigravityAccounts,omitempty"`
	WorkBuddyAccounts   []SyncWorkBuddyEntry   `json:"workBuddyAccounts,omitempty"`
	TraeAccounts        []SyncTraeEntry        `json:"traeAccounts,omitempty"`
	QoderAccounts       []SyncQoderEntry       `json:"qoderAccounts,omitempty"`
	KiroAccounts        []SyncKiroEntry        `json:"kiroAccounts,omitempty"`
	CursorAccounts      []SyncCursorEntry      `json:"cursorAccounts,omitempty"`
}

// ExportSyncSnapshot 导出可移植且已解封凭据的 AIHub 全量配置（由调用方外层加密）。
func (r *Runtime) ExportSyncSnapshot() SyncSnapshot {
	r.mu.RLock()
	st := r.state
	codexSrc := append([]storedCodexAccount(nil), st.CodexAccounts...)
	agSrc := append([]storedAntigravityAccount(nil), st.AntigravityAccounts...)
	wbSrc := append([]storedWorkBuddyAccount(nil), st.WorkBuddyAccounts...)
	traeSrc := append([]storedTraeAccount(nil), st.TraeAccounts...)
	qoderSrc := append([]storedQoderAccount(nil), st.QoderAccounts...)
	kiroSrc := append([]storedKiroAccount(nil), st.KiroAccounts...)
	cursorSrc := append([]storedCursorAccount(nil), st.CursorAccounts...)
	groups := append([]AccountGroup(nil), st.Groups...)
	tags := append([]AccountTag(nil), st.Tags...)
	tasks := append([]WakeupTask(nil), st.WakeupTasks...)
	settingsCopy := st.Settings
	settingsCopy.CustomClientPaths = nil
	r.mu.RUnlock()

	sort.Slice(groups, func(i, j int) bool { return groups[i].ID < groups[j].ID })
	sort.Slice(tags, func(i, j int) bool { return tags[i].ID < tags[j].ID })
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].ID < tasks[j].ID })

	codex := make([]SyncCodexEntry, 0, len(codexSrc))
	for _, a := range codexSrc {
		codex = append(codex, SyncCodexEntry{
			ID: a.ID, Email: a.Email, DisplayName: a.DisplayName, AccountName: a.AccountName,
			AccountStructure: a.AccountStructure, AuthMode: a.AuthMode, APIProviderMode: a.APIProviderMode,
			PlanType: a.PlanType, SubscriptionActiveUntil: a.SubscriptionActiveUntil,
			AccountID: a.AccountID, OrganizationID: a.OrganizationID, UserID: a.UserID,
			APIBaseURL: a.APIBaseURL, APIModel: a.APIModel, APIKeyMasked: a.APIKeyMasked,
			Quota: a.Quota, RequiresReauth: a.RequiresReauth, ReauthReason: a.ReauthReason,
			Disabled: a.Disabled, DisabledReason: a.DisabledReason, GroupID: a.GroupID,
			Tags: append([]string(nil), a.Tags...), Notes: a.Notes, Priority: a.Priority,
			CreatedAt: a.CreatedAt, LastUsedAt: a.LastUsedAt, LastSwitchedAt: a.LastSwitchedAt,
			LastRefreshedAt: a.LastRefreshedAt, TokenGeneration: a.TokenGeneration, TokenUpdatedAt: a.TokenUpdatedAt,
			AccessToken:  r.openSecret(a.AccessTokenSealed),
			RefreshToken: r.openSecret(a.RefreshTokenSealed),
			IDToken:      r.openSecret(a.IDTokenSealed),
			APIKey:       r.openSecret(a.APIKeySealed),
		})
	}

	ag := make([]SyncAntigravityEntry, 0, len(agSrc))
	for _, a := range agSrc {
		ag = append(ag, SyncAntigravityEntry{
			ID: a.ID, Email: a.Email, DisplayName: a.DisplayName, ProjectID: a.ProjectID,
			IsGCPTos: a.IsGCPTos, PendingOAuth: a.PendingOAuth, Disabled: a.Disabled, DisabledReason: a.DisabledReason,
			Quota: a.Quota, RequiresReauth: a.RequiresReauth, ReauthReason: a.ReauthReason,
			GroupID: a.GroupID, Tags: append([]string(nil), a.Tags...), Notes: a.Notes,
			Priority: a.Priority, CreatedAt: a.CreatedAt, LastUsedAt: a.LastUsedAt,
			LastSwitchedAt: a.LastSwitchedAt, LastRefreshedAt: a.LastRefreshedAt, TokenExpirySec: a.TokenExpirySec,
			AccessToken:  r.openSecret(a.AccessTokenSealed),
			RefreshToken: r.openSecret(a.RefreshTokenSealed),
			IDToken:      r.openSecret(a.IDTokenSealed),
		})
	}

	wb := make([]SyncWorkBuddyEntry, 0, len(wbSrc))
	for _, a := range wbSrc {
		wb = append(wb, SyncWorkBuddyEntry{
			ID: a.ID, Email: a.Email, UID: a.UID, Nickname: a.Nickname,
			EnterpriseID: a.EnterpriseID, EnterpriseName: a.EnterpriseName, Domain: a.Domain,
			PaymentType: a.PaymentType, PlanType: a.PlanType, Quota: a.Quota, Checkin: a.Checkin,
			RequiresReauth: a.RequiresReauth, ReauthReason: a.ReauthReason, GroupID: a.GroupID,
			Tags: append([]string(nil), a.Tags...), Notes: a.Notes, Priority: a.Priority,
			CreatedAt: a.CreatedAt, LastUsedAt: a.LastUsedAt, LastSwitchedAt: a.LastSwitchedAt,
			LastRefreshedAt: a.LastRefreshedAt, TokenType: a.TokenType, ExpiresAt: a.ExpiresAt,
			AccessToken:  r.openSecret(a.AccessTokenSealed),
			RefreshToken: r.openSecret(a.RefreshTokenSealed),
			AuthRaw:      r.openSecret(a.AuthRawSealed),
			ProfileRaw:   r.openSecret(a.ProfileRawSealed),
		})
	}

	trae, qoder, kiro, cursor := r.exportNewPlatformSyncEntries(traeSrc, qoderSrc, kiroSrc, cursorSrc)
	return SyncSnapshot{
		Settings:            &settingsCopy,
		Groups:              groups,
		Tags:                tags,
		WakeupTasks:         tasks,
		CodexAccounts:       codex,
		AntigravityAccounts: ag,
		WorkBuddyAccounts:   wb,
		TraeAccounts:        trae,
		QoderAccounts:       qoder,
		KiroAccounts:        kiro,
		CursorAccounts:      cursor,
	}
}

func codexMatchKey(id, authMode, email, accountID string) string {
	if id != "" {
		return "id:" + id
	}
	return strings.ToLower(authMode + "|" + email + "|" + accountID)
}

func agMatchKey(id, email string) string {
	if id != "" {
		return "id:" + id
	}
	return "email:" + strings.ToLower(strings.TrimSpace(email))
}

func wbMatchKey(id, uid, email string) string {
	if id != "" {
		return "id:" + id
	}
	if uid != "" {
		return "uid:" + uid
	}
	return "email:" + strings.ToLower(strings.TrimSpace(email))
}

func maxTs(vals ...int64) int64 {
	var best int64
	for _, v := range vals {
		if v > best {
			best = v
		}
	}
	return best
}

// DiffSyncSnapshot 预测合并或覆盖模式下各子模块的变更计数。
func (r *Runtime) DiffSyncSnapshot(incoming SyncSnapshot, mode string) SyncDiffPreview {
	r.mu.RLock()
	st := r.state
	r.mu.RUnlock()

	isReplace := strings.EqualFold(strings.TrimSpace(mode), "replace")
	var out SyncDiffPreview

	out.Codex = diffSliceByKey(
		st.CodexAccounts,
		incoming.CodexAccounts,
		isReplace,
		func(a storedCodexAccount) (string, int64) {
			return codexMatchKey(a.ID, a.AuthMode, a.Email, a.AccountID), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt, a.TokenUpdatedAt*1000)
		},
		func(a SyncCodexEntry) (string, int64) {
			return codexMatchKey(a.ID, a.AuthMode, a.Email, a.AccountID), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt, a.TokenUpdatedAt*1000)
		},
	)
	out.Antigravity = diffSliceByKey(
		st.AntigravityAccounts,
		incoming.AntigravityAccounts,
		isReplace,
		func(a storedAntigravityAccount) (string, int64) {
			return agMatchKey(a.ID, a.Email), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt)
		},
		func(a SyncAntigravityEntry) (string, int64) {
			return agMatchKey(a.ID, a.Email), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt)
		},
	)
	out.WorkBuddy = diffSliceByKey(
		st.WorkBuddyAccounts,
		incoming.WorkBuddyAccounts,
		isReplace,
		func(a storedWorkBuddyAccount) (string, int64) {
			return wbMatchKey(a.ID, a.UID, a.Email), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt)
		},
		func(a SyncWorkBuddyEntry) (string, int64) {
			return wbMatchKey(a.ID, a.UID, a.Email), maxTs(a.LastUsedAt, a.LastSwitchedAt, a.LastRefreshedAt)
		},
	)
	out.Groups = diffSliceByKey(
		st.Groups,
		incoming.Groups,
		isReplace,
		func(g AccountGroup) (string, int64) { return g.ID, g.CreatedAt },
		func(g AccountGroup) (string, int64) { return g.ID, g.CreatedAt },
	)
	out.WakeupTasks = diffSliceByKey(
		st.WakeupTasks,
		incoming.WakeupTasks,
		isReplace,
		func(t WakeupTask) (string, int64) { return t.ID, maxTs(t.LastRunAt, t.CreatedAt) },
		func(t WakeupTask) (string, int64) { return t.ID, maxTs(t.LastRunAt, t.CreatedAt) },
	)
	r.diffNewPlatformSync(st, incoming, isReplace, &out)
	return out
}

func diffSliceByKey[L any, R any](
	local []L,
	remote []R,
	isReplace bool,
	localKey func(L) (string, int64),
	remoteKey func(R) (string, int64),
) SyncModuleDiff {
	var d SyncModuleDiff
	localMap := make(map[string]int64, len(local))
	for _, item := range local {
		k, ts := localKey(item)
		localMap[k] = ts
	}
	seenRemote := make(map[string]struct{}, len(remote))
	for _, item := range remote {
		k, rTs := remoteKey(item)
		seenRemote[k] = struct{}{}
		lTs, exists := localMap[k]
		if !exists {
			d.Added++
		} else if isReplace || rTs > lTs {
			d.Updated++
		} else {
			d.KeptLocal++
		}
	}
	if isReplace {
		for k := range localMap {
			if _, ok := seenRemote[k]; !ok {
				d.Removed++
			}
		}
	} else {
		for k := range localMap {
			if _, ok := seenRemote[k]; !ok {
				d.KeptLocal++
			}
		}
	}
	return d
}

