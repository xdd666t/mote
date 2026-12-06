package transfer

import (
	"sort"
	"strings"

	"mote/backend/internal/core/contract"
	"mote/backend/internal/feature/aihub/model"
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
	Quota                   *model.CodexQuota `json:"quota,omitempty"`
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
	Quota           *model.AntigravityQuota `json:"quota,omitempty"`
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
	Quota           *model.WorkBuddyQuota        `json:"quota,omitempty"`
	Checkin         *model.WorkBuddyCheckinState `json:"checkin,omitempty"`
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
	Settings            *model.AIHubSettings         `json:"settings,omitempty"`
	Groups              []model.AccountGroup         `json:"groups,omitempty"`
	Tags                []model.AccountTag           `json:"tags,omitempty"`
	WakeupTasks         []model.WakeupTask           `json:"wakeupTasks,omitempty"`
	CodexAccounts       []SyncCodexEntry       `json:"codexAccounts,omitempty"`
	AntigravityAccounts []SyncAntigravityEntry `json:"antigravityAccounts,omitempty"`
	WorkBuddyAccounts   []SyncWorkBuddyEntry   `json:"workBuddyAccounts,omitempty"`
	TraeAccounts        []SyncTraeEntry        `json:"traeAccounts,omitempty"`
	QoderAccounts       []SyncQoderEntry       `json:"qoderAccounts,omitempty"`
	KiroAccounts        []SyncKiroEntry        `json:"kiroAccounts,omitempty"`
	CursorAccounts      []SyncCursorEntry      `json:"cursorAccounts,omitempty"`
}

// ExportSyncSnapshot 导出可移植且已解封凭据的 AIHub 全量配置（由调用方外层加密）。
func (s *Service) ExportSyncSnapshot() SyncSnapshot {
	s.repo.RLock()
	st := s.repo.StateLocked()
	codexSrc := append([]model.StoredCodexAccount(nil), st.CodexAccounts...)
	agSrc := append([]model.StoredAntigravityAccount(nil), st.AntigravityAccounts...)
	wbSrc := append([]model.StoredWorkBuddyAccount(nil), st.WorkBuddyAccounts...)
	traeSrc := append([]model.StoredTraeAccount(nil), st.TraeAccounts...)
	qoderSrc := append([]model.StoredQoderAccount(nil), st.QoderAccounts...)
	kiroSrc := append([]model.StoredKiroAccount(nil), st.KiroAccounts...)
	cursorSrc := append([]model.StoredCursorAccount(nil), st.CursorAccounts...)
	groups := append([]model.AccountGroup(nil), st.Groups...)
	tags := append([]model.AccountTag(nil), st.Tags...)
	tasks := append([]model.WakeupTask(nil), st.WakeupTasks...)
	settingsCopy := st.Settings
	settingsCopy.CustomClientPaths = nil
	s.repo.RUnlock()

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
			AccessToken:  s.env.OpenSecret(a.AccessTokenSealed),
			RefreshToken: s.env.OpenSecret(a.RefreshTokenSealed),
			IDToken:      s.env.OpenSecret(a.IDTokenSealed),
			APIKey:       s.env.OpenSecret(a.APIKeySealed),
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
			AccessToken:  s.env.OpenSecret(a.AccessTokenSealed),
			RefreshToken: s.env.OpenSecret(a.RefreshTokenSealed),
			IDToken:      s.env.OpenSecret(a.IDTokenSealed),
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
			AccessToken:  s.env.OpenSecret(a.AccessTokenSealed),
			RefreshToken: s.env.OpenSecret(a.RefreshTokenSealed),
			AuthRaw:      s.env.OpenSecret(a.AuthRawSealed),
			ProfileRaw:   s.env.OpenSecret(a.ProfileRawSealed),
		})
	}

	trae, qoder, kiro, cursor := s.exportNewPlatformSyncEntries(traeSrc, qoderSrc, kiroSrc, cursorSrc)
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
func (s *Service) DiffSyncSnapshot(incoming SyncSnapshot, mode string) SyncDiffPreview {
	s.repo.RLock()
	st := s.repo.StateLocked()
	s.repo.RUnlock()

	isReplace := strings.EqualFold(strings.TrimSpace(mode), "replace")
	var out SyncDiffPreview

	out.Codex = diffSliceByKey(
		st.CodexAccounts,
		incoming.CodexAccounts,
		isReplace,
		func(a model.StoredCodexAccount) (string, int64) {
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
		func(a model.StoredAntigravityAccount) (string, int64) {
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
		func(a model.StoredWorkBuddyAccount) (string, int64) {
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
		func(g model.AccountGroup) (string, int64) { return g.ID, g.CreatedAt },
		func(g model.AccountGroup) (string, int64) { return g.ID, g.CreatedAt },
	)
	out.WakeupTasks = diffSliceByKey(
		st.WakeupTasks,
		incoming.WakeupTasks,
		isReplace,
		func(t model.WakeupTask) (string, int64) { return t.ID, maxTs(t.LastRunAt, t.CreatedAt) },
		func(t model.WakeupTask) (string, int64) { return t.ID, maxTs(t.LastRunAt, t.CreatedAt) },
	)
	s.diffNewPlatformSync(*st, incoming, isReplace, &out)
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

// PlatformAccountCounts 返回快照中各 AI 平台的账号数量映射（供 WebDAV 清单动态汇总，免底座硬编码平台名单）。
func (s SyncSnapshot) PlatformAccountCounts() map[string]int {
	return map[string]int{
		model.PlatformCodex:       len(s.CodexAccounts),
		model.PlatformAntigravity: len(s.AntigravityAccounts),
		model.PlatformWorkBuddy:   len(s.WorkBuddyAccounts),
		model.PlatformTrae:        len(s.TraeAccounts),
		model.PlatformQoder:       len(s.QoderAccounts),
		model.PlatformKiro:        len(s.KiroAccounts),
		model.PlatformCursor:      len(s.CursorAccounts),
	}
}

// DiffSyncModules 返回面向跨机同步预览的通用子模块差异列表，彻底解耦 app/background 与平台枚举。
func (s *Service) DiffSyncModules(incoming SyncSnapshot, mode string) []contract.SyncModuleDiffEntry {
	d := s.DiffSyncSnapshot(incoming, mode)
	return []contract.SyncModuleDiffEntry{
		{Label: "Codex 账号", Added: d.Codex.Added, Updated: d.Codex.Updated, KeptLocal: d.Codex.KeptLocal, Removed: d.Codex.Removed},
		{Label: "Antigravity 账号", Added: d.Antigravity.Added, Updated: d.Antigravity.Updated, KeptLocal: d.Antigravity.KeptLocal, Removed: d.Antigravity.Removed},
		{Label: "WorkBuddy 账号", Added: d.WorkBuddy.Added, Updated: d.WorkBuddy.Updated, KeptLocal: d.WorkBuddy.KeptLocal, Removed: d.WorkBuddy.Removed},
		{Label: "Trae 账号", Added: d.Trae.Added, Updated: d.Trae.Updated, KeptLocal: d.Trae.KeptLocal, Removed: d.Trae.Removed},
		{Label: "Qoder 账号", Added: d.Qoder.Added, Updated: d.Qoder.Updated, KeptLocal: d.Qoder.KeptLocal, Removed: d.Qoder.Removed},
		{Label: "Kiro 账号", Added: d.Kiro.Added, Updated: d.Kiro.Updated, KeptLocal: d.Kiro.KeptLocal, Removed: d.Kiro.Removed},
		{Label: "Cursor 账号", Added: d.Cursor.Added, Updated: d.Cursor.Updated, KeptLocal: d.Cursor.KeptLocal, Removed: d.Cursor.Removed},
		{Label: "账号分组", Added: d.Groups.Added, Updated: d.Groups.Updated, KeptLocal: d.Groups.KeptLocal, Removed: d.Groups.Removed},
		{Label: "定时唤醒任务", Added: d.WakeupTasks.Added, Updated: d.WakeupTasks.Updated, KeptLocal: d.WakeupTasks.KeptLocal, Removed: d.WakeupTasks.Removed},
	}
}

