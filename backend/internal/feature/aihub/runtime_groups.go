package aihub

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// BatchUpdateTags 为勾选的多账号批量追加、替换或移除标签。
func (r *Runtime) BatchUpdateTags(ctx context.Context, platformID string, ids []string, mode string, tags []string) (HubSnapshot, error) {
	idSet := makeIDSet(ids)
	clean := normalizeTags(tags)
	apply := func(cur []string) []string {
		switch strings.ToLower(strings.TrimSpace(mode)) {
		case "replace":
			return clean
		case "remove":
			drop := make(map[string]struct{}, len(clean))
			for _, t := range clean {
				drop[strings.ToLower(t)] = struct{}{}
			}
			var out []string
			for _, t := range cur {
				if _, ok := drop[strings.ToLower(t)]; !ok {
					out = append(out, t)
				}
			}
			return out
		default:
			return normalizeTags(append(append([]string(nil), cur...), clean...))
		}
	}
	r.mu.Lock()
	switch strings.ToLower(strings.TrimSpace(platformID)) {
	case PlatformCodex:
		for i := range r.state.CodexAccounts {
			if _, ok := idSet[r.state.CodexAccounts[i].ID]; ok {
				r.state.CodexAccounts[i].Tags = apply(r.state.CodexAccounts[i].Tags)
			}
		}
	case PlatformAntigravity:
		for i := range r.state.AntigravityAccounts {
			if _, ok := idSet[r.state.AntigravityAccounts[i].ID]; ok {
				r.state.AntigravityAccounts[i].Tags = apply(r.state.AntigravityAccounts[i].Tags)
			}
		}
	case PlatformWorkBuddy:
		for i := range r.state.WorkBuddyAccounts {
			if _, ok := idSet[r.state.WorkBuddyAccounts[i].ID]; ok {
				r.state.WorkBuddyAccounts[i].Tags = apply(r.state.WorkBuddyAccounts[i].Tags)
			}
		}
	case PlatformTrae:
		for i := range r.state.TraeAccounts {
			if _, ok := idSet[r.state.TraeAccounts[i].ID]; ok {
				r.state.TraeAccounts[i].Tags = apply(r.state.TraeAccounts[i].Tags)
			}
		}
	case PlatformQoder:
		for i := range r.state.QoderAccounts {
			if _, ok := idSet[r.state.QoderAccounts[i].ID]; ok {
				r.state.QoderAccounts[i].Tags = apply(r.state.QoderAccounts[i].Tags)
			}
		}
	case PlatformKiro:
		for i := range r.state.KiroAccounts {
			if _, ok := idSet[r.state.KiroAccounts[i].ID]; ok {
				r.state.KiroAccounts[i].Tags = apply(r.state.KiroAccounts[i].Tags)
			}
		}
	case PlatformCursor:
		for i := range r.state.CursorAccounts {
			if _, ok := idSet[r.state.CursorAccounts[i].ID]; ok {
				r.state.CursorAccounts[i].Tags = apply(r.state.CursorAccounts[i].Tags)
			}
		}
	default:
		r.mu.Unlock()
		return r.Snapshot(), fmt.Errorf("不支持的平台: %s", platformID)
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

// BatchAssignGroup 批量分配或移出账号分组。
func (r *Runtime) BatchAssignGroup(ctx context.Context, platformID string, ids []string, groupID string) (HubSnapshot, error) {
	idSet := makeIDSet(ids)
	gid := strings.TrimSpace(groupID)
	r.mu.Lock()
	switch strings.ToLower(strings.TrimSpace(platformID)) {
	case PlatformCodex:
		for i := range r.state.CodexAccounts {
			if _, ok := idSet[r.state.CodexAccounts[i].ID]; ok {
				r.state.CodexAccounts[i].GroupID = gid
			}
		}
	case PlatformAntigravity:
		for i := range r.state.AntigravityAccounts {
			if _, ok := idSet[r.state.AntigravityAccounts[i].ID]; ok {
				r.state.AntigravityAccounts[i].GroupID = gid
			}
		}
	case PlatformWorkBuddy:
		for i := range r.state.WorkBuddyAccounts {
			if _, ok := idSet[r.state.WorkBuddyAccounts[i].ID]; ok {
				r.state.WorkBuddyAccounts[i].GroupID = gid
			}
		}
	case PlatformTrae:
		for i := range r.state.TraeAccounts {
			if _, ok := idSet[r.state.TraeAccounts[i].ID]; ok {
				r.state.TraeAccounts[i].GroupID = gid
			}
		}
	case PlatformQoder:
		for i := range r.state.QoderAccounts {
			if _, ok := idSet[r.state.QoderAccounts[i].ID]; ok {
				r.state.QoderAccounts[i].GroupID = gid
			}
		}
	case PlatformKiro:
		for i := range r.state.KiroAccounts {
			if _, ok := idSet[r.state.KiroAccounts[i].ID]; ok {
				r.state.KiroAccounts[i].GroupID = gid
			}
		}
	case PlatformCursor:
		for i := range r.state.CursorAccounts {
			if _, ok := idSet[r.state.CursorAccounts[i].ID]; ok {
				r.state.CursorAccounts[i].GroupID = gid
			}
		}
	default:
		r.mu.Unlock()
		return r.Snapshot(), fmt.Errorf("不支持的平台: %s", platformID)
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

// UpsertGroup 创建或重命名指定平台的账号分组。
func (r *Runtime) UpsertGroup(ctx context.Context, platformID, id, name string) (HubSnapshot, AccountGroup, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	cleanName := strings.TrimSpace(name)
	if !isValidPlatform(plat) {
		return r.Snapshot(), AccountGroup{}, fmt.Errorf("不支持的平台: %s", platformID)
	}
	if cleanName == "" {
		return r.Snapshot(), AccountGroup{}, fmt.Errorf("分组名称不能为空")
	}
	r.mu.Lock()
	var saved AccountGroup
	found := false
	for i := range r.state.Groups {
		if id != "" && r.state.Groups[i].ID == id {
			r.state.Groups[i].Name = cleanName
			saved = r.state.Groups[i]
			found = true
			break
		}
	}
	if !found {
		order := 0
		for _, g := range r.state.Groups {
			if g.Platform == plat {
				order++
			}
		}
		saved = AccountGroup{
			ID:        nonEmptyOr(strings.TrimSpace(id), "grp_"+randomHex(6)),
			Platform:  plat,
			Name:      cleanName,
			Order:     order,
			CreatedAt: time.Now().UnixMilli(),
		}
		r.state.Groups = append(r.state.Groups, saved)
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), AccountGroup{}, err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, saved, nil
}

// DeleteGroup 删除分组并清除下属账号的分组绑定（不删除账号）。
func (r *Runtime) DeleteGroup(ctx context.Context, id string) (HubSnapshot, error) {
	gid := strings.TrimSpace(id)
	r.mu.Lock()
	next := make([]AccountGroup, 0, len(r.state.Groups))
	for _, g := range r.state.Groups {
		if g.ID != gid {
			next = append(next, g)
		}
	}
	r.state.Groups = next
	for i := range r.state.CodexAccounts {
		if r.state.CodexAccounts[i].GroupID == gid {
			r.state.CodexAccounts[i].GroupID = ""
		}
	}
	for i := range r.state.AntigravityAccounts {
		if r.state.AntigravityAccounts[i].GroupID == gid {
			r.state.AntigravityAccounts[i].GroupID = ""
		}
	}
	for i := range r.state.WorkBuddyAccounts {
		if r.state.WorkBuddyAccounts[i].GroupID == gid {
			r.state.WorkBuddyAccounts[i].GroupID = ""
		}
	}
	for i := range r.state.TraeAccounts {
		if r.state.TraeAccounts[i].GroupID == gid {
			r.state.TraeAccounts[i].GroupID = ""
		}
	}
	for i := range r.state.QoderAccounts {
		if r.state.QoderAccounts[i].GroupID == gid {
			r.state.QoderAccounts[i].GroupID = ""
		}
	}
	for i := range r.state.KiroAccounts {
		if r.state.KiroAccounts[i].GroupID == gid {
			r.state.KiroAccounts[i].GroupID = ""
		}
	}
	for i := range r.state.CursorAccounts {
		if r.state.CursorAccounts[i].GroupID == gid {
			r.state.CursorAccounts[i].GroupID = ""
		}
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}
