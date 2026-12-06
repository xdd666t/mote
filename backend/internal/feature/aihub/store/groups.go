package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"mote/backend/internal/feature/aihub/model"
)

func (r *Repository) BatchUpdateTags(ctx context.Context, platformID string, ids []string, mode string, tags []string) error {
	idSet := makeIDSet(ids)
	clean := NormalizeTags(tags)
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
			return NormalizeTags(append(append([]string(nil), cur...), clean...))
		}
	}
	return r.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		switch strings.ToLower(strings.TrimSpace(platformID)) {
		case model.PlatformCodex:
			for i := range st.CodexAccounts {
				if _, ok := idSet[st.CodexAccounts[i].ID]; ok {
					st.CodexAccounts[i].Tags = apply(st.CodexAccounts[i].Tags)
				}
			}
		case model.PlatformAntigravity:
			for i := range st.AntigravityAccounts {
				if _, ok := idSet[st.AntigravityAccounts[i].ID]; ok {
					st.AntigravityAccounts[i].Tags = apply(st.AntigravityAccounts[i].Tags)
				}
			}
		case model.PlatformWorkBuddy:
			for i := range st.WorkBuddyAccounts {
				if _, ok := idSet[st.WorkBuddyAccounts[i].ID]; ok {
					st.WorkBuddyAccounts[i].Tags = apply(st.WorkBuddyAccounts[i].Tags)
				}
			}
		case model.PlatformTrae:
			for i := range st.TraeAccounts {
				if _, ok := idSet[st.TraeAccounts[i].ID]; ok {
					st.TraeAccounts[i].Tags = apply(st.TraeAccounts[i].Tags)
				}
			}
		case model.PlatformQoder:
			for i := range st.QoderAccounts {
				if _, ok := idSet[st.QoderAccounts[i].ID]; ok {
					st.QoderAccounts[i].Tags = apply(st.QoderAccounts[i].Tags)
				}
			}
		case model.PlatformKiro:
			for i := range st.KiroAccounts {
				if _, ok := idSet[st.KiroAccounts[i].ID]; ok {
					st.KiroAccounts[i].Tags = apply(st.KiroAccounts[i].Tags)
				}
			}
		case model.PlatformCursor:
			for i := range st.CursorAccounts {
				if _, ok := idSet[st.CursorAccounts[i].ID]; ok {
					st.CursorAccounts[i].Tags = apply(st.CursorAccounts[i].Tags)
				}
			}
		default:
			return false, fmt.Errorf("不支持的平台: %s", platformID)
		}
		return true, nil
	})
}

func (r *Repository) BatchAssignGroup(ctx context.Context, platformID string, ids []string, groupID string) error {
	idSet := makeIDSet(ids)
	gid := strings.TrimSpace(groupID)
	return r.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		switch strings.ToLower(strings.TrimSpace(platformID)) {
		case model.PlatformCodex:
			for i := range st.CodexAccounts {
				if _, ok := idSet[st.CodexAccounts[i].ID]; ok {
					st.CodexAccounts[i].GroupID = gid
				}
			}
		case model.PlatformAntigravity:
			for i := range st.AntigravityAccounts {
				if _, ok := idSet[st.AntigravityAccounts[i].ID]; ok {
					st.AntigravityAccounts[i].GroupID = gid
				}
			}
		case model.PlatformWorkBuddy:
			for i := range st.WorkBuddyAccounts {
				if _, ok := idSet[st.WorkBuddyAccounts[i].ID]; ok {
					st.WorkBuddyAccounts[i].GroupID = gid
				}
			}
		case model.PlatformTrae:
			for i := range st.TraeAccounts {
				if _, ok := idSet[st.TraeAccounts[i].ID]; ok {
					st.TraeAccounts[i].GroupID = gid
				}
			}
		case model.PlatformQoder:
			for i := range st.QoderAccounts {
				if _, ok := idSet[st.QoderAccounts[i].ID]; ok {
					st.QoderAccounts[i].GroupID = gid
				}
			}
		case model.PlatformKiro:
			for i := range st.KiroAccounts {
				if _, ok := idSet[st.KiroAccounts[i].ID]; ok {
					st.KiroAccounts[i].GroupID = gid
				}
			}
		case model.PlatformCursor:
			for i := range st.CursorAccounts {
				if _, ok := idSet[st.CursorAccounts[i].ID]; ok {
					st.CursorAccounts[i].GroupID = gid
				}
			}
		default:
			return false, fmt.Errorf("不支持的平台: %s", platformID)
		}
		return true, nil
	})
}

func (r *Repository) UpsertGroup(ctx context.Context, platformID, id, name string) (model.AccountGroup, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	cleanName := strings.TrimSpace(name)
	if !IsValidPlatform(plat) {
		return model.AccountGroup{}, fmt.Errorf("不支持的平台: %s", platformID)
	}
	if cleanName == "" {
		return model.AccountGroup{}, fmt.Errorf("分组名称不能为空")
	}
	var saved model.AccountGroup
	err := r.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		found := false
		for i := range st.Groups {
			if id != "" && st.Groups[i].ID == id {
				st.Groups[i].Name = cleanName
				saved = st.Groups[i]
				found = true
				break
			}
		}
		if !found {
			order := 0
			for _, g := range st.Groups {
				if g.Platform == plat {
					order++
				}
			}
			saved = model.AccountGroup{
				ID:        model.NonEmptyOr(strings.TrimSpace(id), "grp_"+model.RandomHex(6)),
				Platform:  plat,
				Name:      cleanName,
				Order:     order,
				CreatedAt: time.Now().UnixMilli(),
			}
			st.Groups = append(st.Groups, saved)
		}
		return true, nil
	})
	return saved, err
}

func (r *Repository) DeleteGroup(ctx context.Context, id string) error {
	gid := strings.TrimSpace(id)
	return r.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		next := make([]model.AccountGroup, 0, len(st.Groups))
		for _, g := range st.Groups {
			if g.ID != gid {
				next = append(next, g)
			}
		}
		st.Groups = next
		for i := range st.CodexAccounts {
			if st.CodexAccounts[i].GroupID == gid {
				st.CodexAccounts[i].GroupID = ""
			}
		}
		for i := range st.AntigravityAccounts {
			if st.AntigravityAccounts[i].GroupID == gid {
				st.AntigravityAccounts[i].GroupID = ""
			}
		}
		for i := range st.WorkBuddyAccounts {
			if st.WorkBuddyAccounts[i].GroupID == gid {
				st.WorkBuddyAccounts[i].GroupID = ""
			}
		}
		for i := range st.TraeAccounts {
			if st.TraeAccounts[i].GroupID == gid {
				st.TraeAccounts[i].GroupID = ""
			}
		}
		for i := range st.QoderAccounts {
			if st.QoderAccounts[i].GroupID == gid {
				st.QoderAccounts[i].GroupID = ""
			}
		}
		for i := range st.KiroAccounts {
			if st.KiroAccounts[i].GroupID == gid {
				st.KiroAccounts[i].GroupID = ""
			}
		}
		for i := range st.CursorAccounts {
			if st.CursorAccounts[i].GroupID == gid {
				st.CursorAccounts[i].GroupID = ""
			}
		}
		return true, nil
	})
}
