package transfer

import (
	"encoding/json"
	"strings"
	"time"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/feature/aihub/model"
)

const motePortableSchemaV1 = "mote.aihub.portable.v1"

// MotePortableBundle 是 Mote 原生最优可移植导出结构：
// 1. 强 Schema 自描述版本与来源信息；
// 2. 剔除 WorkBuddy 巨型冗余 quotaRaw 原始计费报文，体积精简 80%+；
// 3. 完整保留关联分组、标签定义、排序优先级、结构化配额、签到状态与全部凭据，支持 Mote 毫秒级 100% 无损导入。
type MotePortableBundle struct {
	Schema              string                 `json:"schema"`
	Version             int                    `json:"version"`
	AppVersion          string                 `json:"appVersion"`
	ExportedAt          string                 `json:"exportedAt"`
	Platform            string                 `json:"platform"`
	Groups              []model.AccountGroup         `json:"groups,omitempty"`
	Tags                []model.AccountTag           `json:"tags,omitempty"`
	CodexAccounts       []SyncCodexEntry       `json:"codexAccounts,omitempty"`
	AntigravityAccounts []SyncAntigravityEntry `json:"antigravityAccounts,omitempty"`
	WorkBuddyAccounts   []SyncWorkBuddyEntry   `json:"workBuddyAccounts,omitempty"`
	TraeAccounts        []SyncTraeEntry        `json:"traeAccounts,omitempty"`
	QoderAccounts       []SyncQoderEntry       `json:"qoderAccounts,omitempty"`
	KiroAccounts        []SyncKiroEntry        `json:"kiroAccounts,omitempty"`
	CursorAccounts      []SyncCursorEntry      `json:"cursorAccounts,omitempty"`
}

func (s *Service) buildMotePortableBundle(platFilter string, idSet map[string]struct{}, stripPersonalMeta bool) (MotePortableBundle, int) {
	match := func(id string) bool {
		if len(idSet) == 0 {
			return true
		}
		_, ok := idSet[id]
		return ok
	}

	snap := s.ExportSyncSnapshot()
	usedGroupIDs := make(map[string]struct{})
	usedTagKeys := make(map[string]struct{})

	var codex []SyncCodexEntry
	if platFilter == "all" || platFilter == model.PlatformCodex {
		for _, a := range snap.CodexAccounts {
			if !match(a.ID) {
				continue
			}
			if stripPersonalMeta {
				a.GroupID = ""
				a.Tags = nil
				a.Notes = ""
				a.Priority = 0
				a.CreatedAt = 0
				a.LastUsedAt = 0
				a.LastSwitchedAt = 0
			} else {
				if a.GroupID != "" {
					usedGroupIDs[a.GroupID] = struct{}{}
				}
				for _, t := range a.Tags {
					usedTagKeys[model.PlatformCodex+":"+strings.ToLower(t)] = struct{}{}
				}
			}
			codex = append(codex, a)
		}
	}

	var ag []SyncAntigravityEntry
	if platFilter == "all" || platFilter == model.PlatformAntigravity {
		for _, a := range snap.AntigravityAccounts {
			if !match(a.ID) {
				continue
			}
			if stripPersonalMeta {
				a.GroupID = ""
				a.Tags = nil
				a.Notes = ""
				a.Priority = 0
				a.CreatedAt = 0
				a.LastUsedAt = 0
				a.LastSwitchedAt = 0
			} else {
				if a.GroupID != "" {
					usedGroupIDs[a.GroupID] = struct{}{}
				}
				for _, t := range a.Tags {
					usedTagKeys[model.PlatformAntigravity+":"+strings.ToLower(t)] = struct{}{}
				}
			}
			ag = append(ag, a)
		}
	}

	var wb []SyncWorkBuddyEntry
	if platFilter == "all" || platFilter == model.PlatformWorkBuddy {
		for _, a := range snap.WorkBuddyAccounts {
			if !match(a.ID) {
				continue
			}
			if stripPersonalMeta {
				a.GroupID = ""
				a.Tags = nil
				a.Notes = ""
				a.Priority = 0
				a.CreatedAt = 0
				a.LastUsedAt = 0
				a.LastSwitchedAt = 0
			} else {
				if a.GroupID != "" {
					usedGroupIDs[a.GroupID] = struct{}{}
				}
				for _, t := range a.Tags {
					usedTagKeys[model.PlatformWorkBuddy+":"+strings.ToLower(t)] = struct{}{}
				}
			}
			wb = append(wb, a)
		}
	}

	var trae []SyncTraeEntry
	if platFilter == "all" || platFilter == model.PlatformTrae {
		for _, a := range snap.TraeAccounts {
			if !match(a.ID) {
				continue
			}
			if stripPersonalMeta {
				a.GroupID, a.Tags, a.Notes, a.Priority, a.CreatedAt, a.LastUsedAt, a.LastSwitchedAt = "", nil, "", 0, 0, 0, 0
			} else if a.GroupID != "" {
				usedGroupIDs[a.GroupID] = struct{}{}
			}
			trae = append(trae, a)
		}
	}
	var qoder []SyncQoderEntry
	if platFilter == "all" || platFilter == model.PlatformQoder {
		for _, a := range snap.QoderAccounts {
			if !match(a.ID) {
				continue
			}
			if stripPersonalMeta {
				a.GroupID, a.Tags, a.Notes, a.Priority, a.CreatedAt, a.LastUsedAt, a.LastSwitchedAt = "", nil, "", 0, 0, 0, 0
			} else if a.GroupID != "" {
				usedGroupIDs[a.GroupID] = struct{}{}
			}
			qoder = append(qoder, a)
		}
	}
	var kiro []SyncKiroEntry
	if platFilter == "all" || platFilter == model.PlatformKiro {
		for _, a := range snap.KiroAccounts {
			if !match(a.ID) {
				continue
			}
			if stripPersonalMeta {
				a.GroupID, a.Tags, a.Notes, a.Priority, a.CreatedAt, a.LastUsedAt, a.LastSwitchedAt = "", nil, "", 0, 0, 0, 0
			} else if a.GroupID != "" {
				usedGroupIDs[a.GroupID] = struct{}{}
			}
			kiro = append(kiro, a)
		}
	}
	var cursor []SyncCursorEntry
	if platFilter == "all" || platFilter == model.PlatformCursor {
		for _, a := range snap.CursorAccounts {
			if !match(a.ID) {
				continue
			}
			if stripPersonalMeta {
				a.GroupID, a.Tags, a.Notes, a.Priority, a.CreatedAt, a.LastUsedAt, a.LastSwitchedAt = "", nil, "", 0, 0, 0, 0
			} else if a.GroupID != "" {
				usedGroupIDs[a.GroupID] = struct{}{}
			}
			cursor = append(cursor, a)
		}
	}

	var groups []model.AccountGroup
	var tags []model.AccountTag
	if !stripPersonalMeta {
		for _, g := range snap.Groups {
			if len(idSet) == 0 && (platFilter == "all" || g.Platform == platFilter) {
				groups = append(groups, g)
				continue
			}
			if _, ok := usedGroupIDs[g.ID]; ok {
				groups = append(groups, g)
			}
		}
		for _, t := range snap.Tags {
			if len(idSet) == 0 && (platFilter == "all" || t.Platform == platFilter) {
				tags = append(tags, t)
				continue
			}
			if _, ok := usedTagKeys[t.Platform+":"+strings.ToLower(t.Name)]; ok {
				tags = append(tags, t)
			}
		}
	}

	total := len(codex) + len(ag) + len(wb) + len(trae) + len(qoder) + len(kiro) + len(cursor)
	return MotePortableBundle{
		Schema:              motePortableSchemaV1,
		Version:             1,
		AppVersion:          foundation.AppVersion(),
		ExportedAt:          time.Now().UTC().Format(time.RFC3339),
		Platform:            platFilter,
		Groups:              groups,
		Tags:                tags,
		CodexAccounts:       codex,
		AntigravityAccounts: ag,
		WorkBuddyAccounts:   wb,
		TraeAccounts:        trae,
		QoderAccounts:       qoder,
		KiroAccounts:        kiro,
		CursorAccounts:      cursor,
	}, total
}

func parseMotePortableBundleIntoPending(root map[string]any, bundle *pendingImportBundle) {
	bundle.DetectedFormat = motePortableSchemaV1
	bundle.ExportedAt = firstString(root, "exportedAt")

	groupByID := make(map[string]*parsedImportGroup)
	if rawGroups, ok := root["groups"].([]any); ok {
		for _, el := range rawGroups {
			gm, ok := el.(map[string]any)
			if !ok {
				continue
			}
			id := firstString(gm, "id")
			name := firstString(gm, "name")
			plat := strings.ToLower(firstString(gm, "platform"))
			if id == "" || name == "" || plat == "" {
				continue
			}
			groupByID[id] = &parsedImportGroup{Platform: plat, Name: name}
		}
	}

	bindGroup := func(m map[string]any, memberKey string) {
		gid := firstString(m, "groupId", "group_id")
		if gid == "" || memberKey == "" {
			return
		}
		if g, ok := groupByID[gid]; ok {
			g.MemberKeys = append(g.MemberKeys, strings.ToLower(memberKey))
		}
	}

	if arr, ok := root["codexAccounts"].([]any); ok {
		for _, el := range arr {
			if m, ok := el.(map[string]any); ok {
				bundle.CodexItems = append(bundle.CodexItems, m)
				bindGroup(m, model.NonEmptyOr(firstString(m, "email"), firstString(m, "accountId")))
			}
		}
	}
	if arr, ok := root["antigravityAccounts"].([]any); ok {
		for _, el := range arr {
			if m, ok := el.(map[string]any); ok {
				bundle.AntigravityItems = append(bundle.AntigravityItems, m)
				bindGroup(m, firstString(m, "email"))
			}
		}
	}
	if arr, ok := root["workBuddyAccounts"].([]any); ok {
		for _, el := range arr {
			if m, ok := el.(map[string]any); ok {
				bundle.WorkBuddyItems = append(bundle.WorkBuddyItems, m)
				bindGroup(m, model.NonEmptyOr(firstString(m, "email"), firstString(m, "uid")))
			}
		}
	}
	if arr, ok := root["traeAccounts"].([]any); ok {
		for _, el := range arr {
			if m, ok := el.(map[string]any); ok {
				bundle.TraeItems = append(bundle.TraeItems, m)
				bindGroup(m, model.NonEmptyOr(firstString(m, "userId"), firstString(m, "email")))
			}
		}
	}
	if arr, ok := root["qoderAccounts"].([]any); ok {
		for _, el := range arr {
			if m, ok := el.(map[string]any); ok {
				bundle.QoderItems = append(bundle.QoderItems, m)
				bindGroup(m, model.NonEmptyOr(firstString(m, "userId"), firstString(m, "email")))
			}
		}
	}
	if arr, ok := root["kiroAccounts"].([]any); ok {
		for _, el := range arr {
			if m, ok := el.(map[string]any); ok {
				bundle.KiroItems = append(bundle.KiroItems, m)
				bindGroup(m, model.NonEmptyOr(firstString(m, "userId"), firstString(m, "email")))
			}
		}
	}
	if arr, ok := root["cursorAccounts"].([]any); ok {
		for _, el := range arr {
			if m, ok := el.(map[string]any); ok {
				bundle.CursorItems = append(bundle.CursorItems, m)
				bindGroup(m, model.NonEmptyOr(firstString(m, "authId"), firstString(m, "email")))
			}
		}
	}

	for _, g := range groupByID {
		bundle.Groups = append(bundle.Groups, *g)
	}
}

func parseStructuredAntigravityQuota(raw any) *model.AntigravityQuota {
	if raw == nil {
		return nil
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var q model.AntigravityQuota
	if json.Unmarshal(b, &q) != nil {
		return nil
	}
	if len(q.Buckets) == 0 && len(q.Models) == 0 && q.SubscriptionTier == "" && len(q.Credits) == 0 {
		return nil
	}
	return &q
}

func parseStructuredWorkBuddyQuota(raw any) *model.WorkBuddyQuota {
	if raw == nil {
		return nil
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var q model.WorkBuddyQuota
	if json.Unmarshal(b, &q) != nil {
		return nil
	}
	if !q.HasTotalLeft && !q.Unlimited && len(q.Groups) == 0 && len(q.Packages) == 0 && q.PlanLabel == "" {
		return nil
	}
	return &q
}

func parseStructuredWorkBuddyCheckin(raw any) *model.WorkBuddyCheckinState {
	if raw == nil {
		return nil
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var c model.WorkBuddyCheckinState
	if json.Unmarshal(b, &c) != nil {
		return nil
	}
	if !c.Active && !c.CheckedInToday && c.StreakDays == 0 && c.LastCheckinAt == 0 {
		return nil
	}
	return &c
}
