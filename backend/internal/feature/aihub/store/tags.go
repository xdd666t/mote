package store

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"mote/backend/internal/feature/aihub/model"
)

func CleanTagName(raw string) string {
	t := strings.TrimSpace(raw)
	for strings.HasPrefix(t, "#") {
		t = strings.TrimSpace(strings.TrimPrefix(t, "#"))
	}
	return t
}

func NormalizeTags(tags []string) []string {
	if len(tags) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(tags))
	out := make([]string, 0, len(tags))
	for _, raw := range tags {
		t := CleanTagName(raw)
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

func IsValidPlatform(plat string) bool {
	switch plat {
	case model.PlatformCodex, model.PlatformAntigravity, model.PlatformWorkBuddy, model.PlatformTrae, model.PlatformQoder, model.PlatformKiro, model.PlatformCursor:
		return true
	}
	return false
}

// SyncAccountTagsIntoRegistry 确保所有活跃账号上的标签均登记在一等标签注册表 s.Tags 中。
func SyncAccountTagsIntoRegistry(s *model.PersistedHubStateV4) bool {
	if s.Tags == nil {
		s.Tags = make([]model.AccountTag, 0)
	}
	changed := false
	seen := make(map[string]struct{}, len(s.Tags))
	orderByPlat := map[string]int{}
	cleanedRegistry := make([]model.AccountTag, 0, len(s.Tags))
	for _, t := range s.Tags {
		plat := strings.ToLower(strings.TrimSpace(t.Platform))
		name := CleanTagName(t.Name)
		if !IsValidPlatform(plat) || name == "" {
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
			t.ID = "tag_" + model.RandomHex(6)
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
			name := CleanTagName(raw)
			if name == "" {
				continue
			}
			key := plat + ":" + strings.ToLower(name)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			s.Tags = append(s.Tags, model.AccountTag{
				ID:        "tag_" + model.RandomHex(6),
				Platform:  plat,
				Name:      name,
				Order:     orderByPlat[plat],
				CreatedAt: now,
			})
			orderByPlat[plat]++
			changed = true
		}
	}

	var codexD, agD, wbD, traeD, qoderD, kiroD, cursorD []string
	for _, a := range s.CodexAccounts {
		codexD = append(codexD, a.Tags...)
	}
	for _, a := range s.AntigravityAccounts {
		agD = append(agD, a.Tags...)
	}
	for _, a := range s.WorkBuddyAccounts {
		wbD = append(wbD, a.Tags...)
	}
	for _, a := range s.TraeAccounts {
		traeD = append(traeD, a.Tags...)
	}
	for _, a := range s.QoderAccounts {
		qoderD = append(qoderD, a.Tags...)
	}
	for _, a := range s.KiroAccounts {
		kiroD = append(kiroD, a.Tags...)
	}
	for _, a := range s.CursorAccounts {
		cursorD = append(cursorD, a.Tags...)
	}
	registerMissing(model.PlatformCodex, codexD)
	registerMissing(model.PlatformAntigravity, agD)
	registerMissing(model.PlatformWorkBuddy, wbD)
	registerMissing(model.PlatformTrae, traeD)
	registerMissing(model.PlatformQoder, qoderD)
	registerMissing(model.PlatformKiro, kiroD)
	registerMissing(model.PlatformCursor, cursorD)
	return changed
}

func renameTagInSlice(tags []string, oldName, newName string) []string {
	if len(tags) == 0 {
		return tags
	}
	hit := false
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		if strings.EqualFold(CleanTagName(t), oldName) {
			out = append(out, newName)
			hit = true
		} else {
			out = append(out, t)
		}
	}
	if !hit {
		return tags
	}
	return NormalizeTags(out)
}

func removeTagFromSlice(tags []string, targetName string) []string {
	if len(tags) == 0 {
		return tags
	}
	hit := false
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		if strings.EqualFold(CleanTagName(t), targetName) {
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

func (r *Repository) UpsertTag(ctx context.Context, platformID, id, name string) (model.AccountTag, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	cleanName := CleanTagName(name)
	if !IsValidPlatform(plat) {
		return model.AccountTag{}, fmt.Errorf("不支持的平台: %s", platformID)
	}
	if cleanName == "" {
		return model.AccountTag{}, fmt.Errorf("标签名称不能为空")
	}
	var saved model.AccountTag
	err := r.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		tid := strings.TrimSpace(id)
		foundIdx := -1
		for i, existing := range st.Tags {
			if tid != "" && existing.ID == tid {
				foundIdx = i
				plat = existing.Platform
				break
			}
		}
		for i, existing := range st.Tags {
			if i == foundIdx {
				continue
			}
			if existing.Platform == plat && strings.EqualFold(existing.Name, cleanName) {
				return false, fmt.Errorf("标签「%s」已存在", existing.Name)
			}
		}
		if foundIdx >= 0 {
			oldName := st.Tags[foundIdx].Name
			st.Tags[foundIdx].Name = cleanName
			saved = st.Tags[foundIdx]
			if !strings.EqualFold(oldName, cleanName) || oldName != cleanName {
				cascadeRenameTagLocked(st, plat, oldName, cleanName)
			}
		} else {
			order := 0
			for _, t := range st.Tags {
				if t.Platform == plat && t.Order >= order {
					order = t.Order + 1
				}
			}
			saved = model.AccountTag{
				ID:        model.NonEmptyOr(tid, "tag_"+model.RandomHex(6)),
				Platform:  plat,
				Name:      cleanName,
				Order:     order,
				CreatedAt: time.Now().UnixMilli(),
			}
			st.Tags = append(st.Tags, saved)
		}
		return true, nil
	})
	return saved, err
}

func (r *Repository) DeleteTag(ctx context.Context, id string) (bool, error) {
	tid := strings.TrimSpace(id)
	var found bool
	err := r.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		var removed *model.AccountTag
		next := make([]model.AccountTag, 0, len(st.Tags))
		for _, t := range st.Tags {
			if t.ID == tid {
				cp := t
				removed = &cp
				continue
			}
			next = append(next, t)
		}
		if removed == nil {
			return false, nil
		}
		found = true
		st.Tags = next
		cascadeRemoveTagLocked(st, removed.Platform, removed.Name)
		return true, nil
	})
	return found, err
}

func cascadeRenameTagLocked(st *model.PersistedHubStateV4, plat, oldName, newName string) {
	switch plat {
	case model.PlatformCodex:
		for i := range st.CodexAccounts {
			st.CodexAccounts[i].Tags = renameTagInSlice(st.CodexAccounts[i].Tags, oldName, newName)
		}
	case model.PlatformAntigravity:
		for i := range st.AntigravityAccounts {
			st.AntigravityAccounts[i].Tags = renameTagInSlice(st.AntigravityAccounts[i].Tags, oldName, newName)
		}
	case model.PlatformWorkBuddy:
		for i := range st.WorkBuddyAccounts {
			st.WorkBuddyAccounts[i].Tags = renameTagInSlice(st.WorkBuddyAccounts[i].Tags, oldName, newName)
		}
	case model.PlatformTrae:
		for i := range st.TraeAccounts {
			st.TraeAccounts[i].Tags = renameTagInSlice(st.TraeAccounts[i].Tags, oldName, newName)
		}
	case model.PlatformQoder:
		for i := range st.QoderAccounts {
			st.QoderAccounts[i].Tags = renameTagInSlice(st.QoderAccounts[i].Tags, oldName, newName)
		}
	case model.PlatformKiro:
		for i := range st.KiroAccounts {
			st.KiroAccounts[i].Tags = renameTagInSlice(st.KiroAccounts[i].Tags, oldName, newName)
		}
	case model.PlatformCursor:
		for i := range st.CursorAccounts {
			st.CursorAccounts[i].Tags = renameTagInSlice(st.CursorAccounts[i].Tags, oldName, newName)
		}
	}
	for i := range st.RecycledAccounts {
		rec := &st.RecycledAccounts[i]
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

func cascadeRemoveTagLocked(st *model.PersistedHubStateV4, plat, targetName string) {
	switch plat {
	case model.PlatformCodex:
		for i := range st.CodexAccounts {
			st.CodexAccounts[i].Tags = removeTagFromSlice(st.CodexAccounts[i].Tags, targetName)
		}
	case model.PlatformAntigravity:
		for i := range st.AntigravityAccounts {
			st.AntigravityAccounts[i].Tags = removeTagFromSlice(st.AntigravityAccounts[i].Tags, targetName)
		}
	case model.PlatformWorkBuddy:
		for i := range st.WorkBuddyAccounts {
			st.WorkBuddyAccounts[i].Tags = removeTagFromSlice(st.WorkBuddyAccounts[i].Tags, targetName)
		}
	case model.PlatformTrae:
		for i := range st.TraeAccounts {
			st.TraeAccounts[i].Tags = removeTagFromSlice(st.TraeAccounts[i].Tags, targetName)
		}
	case model.PlatformQoder:
		for i := range st.QoderAccounts {
			st.QoderAccounts[i].Tags = removeTagFromSlice(st.QoderAccounts[i].Tags, targetName)
		}
	case model.PlatformKiro:
		for i := range st.KiroAccounts {
			st.KiroAccounts[i].Tags = removeTagFromSlice(st.KiroAccounts[i].Tags, targetName)
		}
	case model.PlatformCursor:
		for i := range st.CursorAccounts {
			st.CursorAccounts[i].Tags = removeTagFromSlice(st.CursorAccounts[i].Tags, targetName)
		}
	}
	for i := range st.RecycledAccounts {
		rec := &st.RecycledAccounts[i]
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
