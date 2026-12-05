package aihub

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

func cleanTagName(raw string) string {
	t := strings.TrimSpace(raw)
	for strings.HasPrefix(t, "#") {
		t = strings.TrimSpace(strings.TrimPrefix(t, "#"))
	}
	return t
}

func normalizeTags(tags []string) []string {
	if len(tags) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(tags))
	out := make([]string, 0, len(tags))
	for _, raw := range tags {
		t := cleanTagName(raw)
		if t == "" {
			continue
		}
		k := strings.ToLower(t)
		if _, dup := seen[k]; !dup {
			seen[k] = struct{}{}
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return nil
	}
	sort.Strings(out)
	return out
}

func isValidPlatform(plat string) bool {
	switch plat {
	case PlatformCodex, PlatformAntigravity, PlatformWorkBuddy, PlatformTrae, PlatformQoder, PlatformKiro, PlatformCursor:
		return true
	}
	return false
}

// syncAccountTagsIntoRegistry 确保所有活跃账号上的标签均登记在一等标签注册表 s.Tags 中（平滑向前迁移与单一真相源兜底）。
func syncAccountTagsIntoRegistry(s *persistedHubStateV4) bool {
	if s.Tags == nil {
		s.Tags = make([]AccountTag, 0)
	}
	changed := false
	seen := make(map[string]struct{}, len(s.Tags))
	orderByPlat := map[string]int{}
	cleanedRegistry := make([]AccountTag, 0, len(s.Tags))
	for _, t := range s.Tags {
		plat := strings.ToLower(strings.TrimSpace(t.Platform))
		name := cleanTagName(t.Name)
		if !isValidPlatform(plat) || name == "" {
			changed = true
			continue
		}
		key := plat + ":" + strings.ToLower(name)
		if _, dup := seen[key]; dup {
			changed = true
			continue
		}
		seen[key] = struct{}{}
		t.Platform = plat
		t.Name = name
		if t.ID == "" {
			t.ID = "tag_" + randomHex(6)
			changed = true
		}
		if t.Order >= orderByPlat[plat] {
			orderByPlat[plat] = t.Order + 1
		}
		cleanedRegistry = append(cleanedRegistry, t)
	}
	if len(cleanedRegistry) != len(s.Tags) {
		changed = true
	}
	s.Tags = cleanedRegistry

	now := time.Now().UnixMilli()
	registerMissing := func(plat string, discovered []string) {
		sort.Strings(discovered)
		for _, raw := range discovered {
			name := cleanTagName(raw)
			if name == "" {
				continue
			}
			key := plat + ":" + strings.ToLower(name)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			s.Tags = append(s.Tags, AccountTag{
				ID:        "tag_" + randomHex(6),
				Platform:  plat,
				Name:      name,
				Order:     orderByPlat[plat],
				CreatedAt: now,
			})
			orderByPlat[plat]++
			changed = true
		}
	}

	var codexDiscovered, agDiscovered, wbDiscovered, traeDiscovered, qoderDiscovered, kiroDiscovered, cursorDiscovered []string
	for _, a := range s.CodexAccounts {
		codexDiscovered = append(codexDiscovered, a.Tags...)
	}
	for _, a := range s.AntigravityAccounts {
		agDiscovered = append(agDiscovered, a.Tags...)
	}
	for _, a := range s.WorkBuddyAccounts {
		wbDiscovered = append(wbDiscovered, a.Tags...)
	}
	for _, a := range s.TraeAccounts {
		traeDiscovered = append(traeDiscovered, a.Tags...)
	}
	for _, a := range s.QoderAccounts {
		qoderDiscovered = append(qoderDiscovered, a.Tags...)
	}
	for _, a := range s.KiroAccounts {
		kiroDiscovered = append(kiroDiscovered, a.Tags...)
	}
	for _, a := range s.CursorAccounts {
		cursorDiscovered = append(cursorDiscovered, a.Tags...)
	}
	registerMissing(PlatformCodex, codexDiscovered)
	registerMissing(PlatformAntigravity, agDiscovered)
	registerMissing(PlatformWorkBuddy, wbDiscovered)
	registerMissing(PlatformTrae, traeDiscovered)
	registerMissing(PlatformQoder, qoderDiscovered)
	registerMissing(PlatformKiro, kiroDiscovered)
	registerMissing(PlatformCursor, cursorDiscovered)
	return changed
}

func renameTagInSlice(tags []string, oldName, newName string) []string {
	if len(tags) == 0 {
		return tags
	}
	hit := false
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		if strings.EqualFold(cleanTagName(t), oldName) {
			out = append(out, newName)
			hit = true
		} else {
			out = append(out, t)
		}
	}
	if !hit {
		return tags
	}
	return normalizeTags(out)
}

func removeTagFromSlice(tags []string, targetName string) []string {
	if len(tags) == 0 {
		return tags
	}
	hit := false
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		if strings.EqualFold(cleanTagName(t), targetName) {
			hit = true
			continue
		}
		out = append(out, t)
	}
	if !hit {
		return tags
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// UpsertTag 创建或重命名指定平台的一等自定义标签；重命名时自动级联更新该平台全部账号（含回收站副本）。
func (r *Runtime) UpsertTag(ctx context.Context, platformID, id, name string) (HubSnapshot, AccountTag, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	cleanName := cleanTagName(name)
	if !isValidPlatform(plat) {
		return r.Snapshot(), AccountTag{}, fmt.Errorf("不支持的平台: %s", platformID)
	}
	if cleanName == "" {
		return r.Snapshot(), AccountTag{}, fmt.Errorf("标签名称不能为空")
	}

	r.mu.Lock()
	tid := strings.TrimSpace(id)
	foundIdx := -1
	for i, existing := range r.state.Tags {
		if tid != "" && existing.ID == tid {
			foundIdx = i
			plat = existing.Platform
			break
		}
	}
	for i, existing := range r.state.Tags {
		if i == foundIdx {
			continue
		}
		if existing.Platform == plat && strings.EqualFold(existing.Name, cleanName) {
			r.mu.Unlock()
			return r.Snapshot(), AccountTag{}, fmt.Errorf("标签「%s」已存在", existing.Name)
		}
	}

	var saved AccountTag
	if foundIdx >= 0 {
		oldName := r.state.Tags[foundIdx].Name
		r.state.Tags[foundIdx].Name = cleanName
		saved = r.state.Tags[foundIdx]
		if !strings.EqualFold(oldName, cleanName) || oldName != cleanName {
			r.cascadeRenameTagLocked(plat, oldName, cleanName)
		}
	} else {
		order := 0
		for _, t := range r.state.Tags {
			if t.Platform == plat && t.Order >= order {
				order = t.Order + 1
			}
		}
		saved = AccountTag{
			ID:        nonEmptyOr(tid, "tag_"+randomHex(6)),
			Platform:  plat,
			Name:      cleanName,
			Order:     order,
			CreatedAt: time.Now().UnixMilli(),
		}
		r.state.Tags = append(r.state.Tags, saved)
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), AccountTag{}, err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, saved, nil
}

// DeleteTag 删除标签并级联清除该平台全部账号（含回收站）上的该标签绑定（不删除账号）。
func (r *Runtime) DeleteTag(ctx context.Context, id string) (HubSnapshot, error) {
	tid := strings.TrimSpace(id)
	r.mu.Lock()
	var removed *AccountTag
	next := make([]AccountTag, 0, len(r.state.Tags))
	for _, t := range r.state.Tags {
		if t.ID == tid {
			cp := t
			removed = &cp
			continue
		}
		next = append(next, t)
	}
	if removed == nil {
		r.mu.Unlock()
		return r.Snapshot(), nil
	}
	r.state.Tags = next
	r.cascadeRemoveTagLocked(removed.Platform, removed.Name)
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

func (r *Runtime) cascadeRenameTagLocked(plat, oldName, newName string) {
	switch plat {
	case PlatformCodex:
		for i := range r.state.CodexAccounts {
			r.state.CodexAccounts[i].Tags = renameTagInSlice(r.state.CodexAccounts[i].Tags, oldName, newName)
		}
	case PlatformAntigravity:
		for i := range r.state.AntigravityAccounts {
			r.state.AntigravityAccounts[i].Tags = renameTagInSlice(r.state.AntigravityAccounts[i].Tags, oldName, newName)
		}
	case PlatformWorkBuddy:
		for i := range r.state.WorkBuddyAccounts {
			r.state.WorkBuddyAccounts[i].Tags = renameTagInSlice(r.state.WorkBuddyAccounts[i].Tags, oldName, newName)
		}
	case PlatformTrae:
		for i := range r.state.TraeAccounts {
			r.state.TraeAccounts[i].Tags = renameTagInSlice(r.state.TraeAccounts[i].Tags, oldName, newName)
		}
	case PlatformQoder:
		for i := range r.state.QoderAccounts {
			r.state.QoderAccounts[i].Tags = renameTagInSlice(r.state.QoderAccounts[i].Tags, oldName, newName)
		}
	case PlatformKiro:
		for i := range r.state.KiroAccounts {
			r.state.KiroAccounts[i].Tags = renameTagInSlice(r.state.KiroAccounts[i].Tags, oldName, newName)
		}
	case PlatformCursor:
		for i := range r.state.CursorAccounts {
			r.state.CursorAccounts[i].Tags = renameTagInSlice(r.state.CursorAccounts[i].Tags, oldName, newName)
		}
	}
	for i := range r.state.RecycledAccounts {
		rec := &r.state.RecycledAccounts[i]
		if rec.Platform != plat {
			continue
		}
		if rec.Codex != nil {
			rec.Codex.Tags = renameTagInSlice(rec.Codex.Tags, oldName, newName)
		}
		if rec.Antigravity != nil {
			rec.Antigravity.Tags = renameTagInSlice(rec.Antigravity.Tags, oldName, newName)
		}
		if rec.WorkBuddy != nil {
			rec.WorkBuddy.Tags = renameTagInSlice(rec.WorkBuddy.Tags, oldName, newName)
		}
		if rec.Trae != nil {
			rec.Trae.Tags = renameTagInSlice(rec.Trae.Tags, oldName, newName)
		}
		if rec.Qoder != nil {
			rec.Qoder.Tags = renameTagInSlice(rec.Qoder.Tags, oldName, newName)
		}
		if rec.Kiro != nil {
			rec.Kiro.Tags = renameTagInSlice(rec.Kiro.Tags, oldName, newName)
		}
		if rec.Cursor != nil {
			rec.Cursor.Tags = renameTagInSlice(rec.Cursor.Tags, oldName, newName)
		}
	}
}

func (r *Runtime) cascadeRemoveTagLocked(plat, targetName string) {
	switch plat {
	case PlatformCodex:
		for i := range r.state.CodexAccounts {
			r.state.CodexAccounts[i].Tags = removeTagFromSlice(r.state.CodexAccounts[i].Tags, targetName)
		}
	case PlatformAntigravity:
		for i := range r.state.AntigravityAccounts {
			r.state.AntigravityAccounts[i].Tags = removeTagFromSlice(r.state.AntigravityAccounts[i].Tags, targetName)
		}
	case PlatformWorkBuddy:
		for i := range r.state.WorkBuddyAccounts {
			r.state.WorkBuddyAccounts[i].Tags = removeTagFromSlice(r.state.WorkBuddyAccounts[i].Tags, targetName)
		}
	case PlatformTrae:
		for i := range r.state.TraeAccounts {
			r.state.TraeAccounts[i].Tags = removeTagFromSlice(r.state.TraeAccounts[i].Tags, targetName)
		}
	case PlatformQoder:
		for i := range r.state.QoderAccounts {
			r.state.QoderAccounts[i].Tags = removeTagFromSlice(r.state.QoderAccounts[i].Tags, targetName)
		}
	case PlatformKiro:
		for i := range r.state.KiroAccounts {
			r.state.KiroAccounts[i].Tags = removeTagFromSlice(r.state.KiroAccounts[i].Tags, targetName)
		}
	case PlatformCursor:
		for i := range r.state.CursorAccounts {
			r.state.CursorAccounts[i].Tags = removeTagFromSlice(r.state.CursorAccounts[i].Tags, targetName)
		}
	}
	for i := range r.state.RecycledAccounts {
		rec := &r.state.RecycledAccounts[i]
		if rec.Platform != plat {
			continue
		}
		if rec.Codex != nil {
			rec.Codex.Tags = removeTagFromSlice(rec.Codex.Tags, targetName)
		}
		if rec.Antigravity != nil {
			rec.Antigravity.Tags = removeTagFromSlice(rec.Antigravity.Tags, targetName)
		}
		if rec.WorkBuddy != nil {
			rec.WorkBuddy.Tags = removeTagFromSlice(rec.WorkBuddy.Tags, targetName)
		}
		if rec.Trae != nil {
			rec.Trae.Tags = removeTagFromSlice(rec.Trae.Tags, targetName)
		}
		if rec.Qoder != nil {
			rec.Qoder.Tags = removeTagFromSlice(rec.Qoder.Tags, targetName)
		}
		if rec.Kiro != nil {
			rec.Kiro.Tags = removeTagFromSlice(rec.Kiro.Tags, targetName)
		}
		if rec.Cursor != nil {
			rec.Cursor.Tags = removeTagFromSlice(rec.Cursor.Tags, targetName)
		}
	}
}
