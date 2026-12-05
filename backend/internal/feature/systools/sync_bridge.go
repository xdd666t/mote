package systools

import (
	"context"
	"sort"
	"strings"
)

// ExportHostsProfiles 返回按稳定 ID 排序后的 Hosts 方案库副本，用于跨机 WebDAV 同步。
func (r *Runtime) ExportHostsProfiles() []HostsProfile {
	r.mu.RLock()
	out := make([]HostsProfile, len(r.hostsProfiles))
	copy(out, r.hostsProfiles)
	r.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func hostsProfileMatchKey(p HostsProfile) string {
	if strings.TrimSpace(p.ID) != "" {
		return "id:" + strings.TrimSpace(p.ID)
	}
	return "name:" + strings.ToLower(strings.TrimSpace(p.Name))
}

// DiffHostsProfiles 预测合并或完整覆盖模式下的 Hosts 方案变更计数。
func (r *Runtime) DiffHostsProfiles(incoming []HostsProfile, mode string) (added, updated, keptLocal, removed int) {
	r.mu.RLock()
	local := make([]HostsProfile, len(r.hostsProfiles))
	copy(local, r.hostsProfiles)
	r.mu.RUnlock()

	isReplace := strings.EqualFold(strings.TrimSpace(mode), "replace")
	localMap := make(map[string]HostsProfile, len(local))
	for _, p := range local {
		localMap[hostsProfileMatchKey(p)] = p
	}
	seenRemote := make(map[string]struct{}, len(incoming))
	for _, p := range incoming {
		k := hostsProfileMatchKey(p)
		seenRemote[k] = struct{}{}
		cur, exists := localMap[k]
		if !exists {
			added++
		} else if isReplace || p.UpdatedAt > cur.UpdatedAt {
			updated++
		} else {
			keptLocal++
		}
	}
	if isReplace {
		for k := range localMap {
			if _, ok := seenRemote[k]; !ok {
				removed++
			}
		}
	} else {
		for k := range localMap {
			if _, ok := seenRemote[k]; !ok {
				keptLocal++
			}
		}
	}
	return added, updated, keptLocal, removed
}

// ApplyHostsProfiles 执行合并或完整覆盖同步，并持久化方案库（不静默改动系统 hosts 文件）。
func (r *Runtime) ApplyHostsProfiles(ctx context.Context, incoming []HostsProfile, mode string) (added, updated, keptLocal, removed int, err error) {
	added, updated, keptLocal, removed = r.DiffHostsProfiles(incoming, mode)
	isReplace := strings.EqualFold(strings.TrimSpace(mode), "replace")

	r.mu.Lock()
	if isReplace {
		r.hostsProfiles = append([]HostsProfile(nil), incoming...)
	} else {
		idxByKey := make(map[string]int, len(r.hostsProfiles))
		for i, p := range r.hostsProfiles {
			idxByKey[hostsProfileMatchKey(p)] = i
		}
		for _, p := range incoming {
			k := hostsProfileMatchKey(p)
			if idx, ok := idxByKey[k]; ok {
				if p.UpdatedAt > r.hostsProfiles[idx].UpdatedAt {
					r.hostsProfiles[idx] = p
				}
			} else {
				idxByKey[k] = len(r.hostsProfiles)
				r.hostsProfiles = append(r.hostsProfiles, p)
			}
		}
	}
	err = r.saveHostsProfilesLocked(ctx)
	r.mu.Unlock()
	return added, updated, keptLocal, removed, err
}
