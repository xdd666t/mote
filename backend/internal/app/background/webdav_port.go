package background

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"time"

	"mote/backend/internal/feature/aihub"
	"mote/backend/internal/feature/settings"
	"mote/backend/internal/feature/systools"
	"mote/backend/internal/feature/webdav"
)

func (p *backgroundWebdavPort) filterPortableTrace(all map[string]string) map[string]string {
	out := make(map[string]string, len(all))
	for k, v := range all {
		if p.g.Store.IsNonPortableTraceKey(k) {
			continue
		}
		out[k] = v
	}
	return out
}

func decodeInto[T any](v any, dst *T) bool {
	if v == nil {
		return false
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return false
	}
	return json.Unmarshal(raw, dst) == nil
}

type backgroundWebdavPort struct {
	g *RuntimeGraph
}

func (g *RuntimeGraph) newWebdavDataPort() webdav.DataPort {
	return &backgroundWebdavPort{g: g}
}

func (p *backgroundWebdavPort) CollectPortableData() (webdav.PortableData, webdav.ManifestStats, error) {
	curSettings := p.g.SettingsRuntime.Snapshot().Settings
	aiSnap := p.g.AIHubRuntime.ExportSyncSnapshot()
	hosts := p.g.SysToolsRuntime.ExportHostsProfiles()
	trace := p.filterPortableTrace(p.g.Store.TraceSnapshot())

	stats := webdav.ManifestStats{
		HasSettings:       true,
		HasAIHubSettings:  aiSnap.Settings != nil,
		CodexCount:        len(aiSnap.CodexAccounts),
		AntigravityCount:  len(aiSnap.AntigravityAccounts),
		WorkBuddyCount:    len(aiSnap.WorkBuddyAccounts),
		TraeCount:         len(aiSnap.TraeAccounts),
		QoderCount:        len(aiSnap.QoderAccounts),
		KiroCount:         len(aiSnap.KiroAccounts),
		CursorCount:       len(aiSnap.CursorAccounts),
		GroupCount:        len(aiSnap.Groups),
		WakeupTaskCount:   len(aiSnap.WakeupTasks),
		HostsProfileCount: len(hosts),
		TraceKeyCount:     len(trace),
	}
	return webdav.PortableData{
		Settings:     curSettings,
		AIHub:        aiSnap,
		HostsProfile: hosts,
		Trace:        trace,
	}, stats, nil
}

func (p *backgroundWebdavPort) DiffPortableData(incoming webdav.PortableData, mode string) (webdav.SyncDiffPreview, error) {
	if mode != "replace" {
		mode = "merge"
	}
	var modules []webdav.ModuleDiff
	addMod := func(label string, added, updated, kept, removed int) {
		if added == 0 && updated == 0 && kept == 0 && removed == 0 {
			return
		}
		modules = append(modules, webdav.ModuleDiff{
			Label:     label,
			Added:     added,
			Updated:   updated,
			KeptLocal: kept,
			Removed:   removed,
		})
	}

	var inSettings settings.AppSettings
	if decodeInto(incoming.Settings, &inSettings) {
		localSettings := p.g.SettingsRuntime.Snapshot().Settings
		if reflect.DeepEqual(localSettings, inSettings) {
			addMod("外观与系统设置", 0, 0, 1, 0)
		} else {
			addMod("外观与系统设置", 0, 1, 0, 0)
		}
	}

	var inAI aihub.SyncSnapshot
	if decodeInto(incoming.AIHub, &inAI) {
		aiDiff := p.g.AIHubRuntime.DiffSyncSnapshot(inAI, mode)
		addMod("Codex 账号", aiDiff.Codex.Added, aiDiff.Codex.Updated, aiDiff.Codex.KeptLocal, aiDiff.Codex.Removed)
		addMod("Antigravity 账号", aiDiff.Antigravity.Added, aiDiff.Antigravity.Updated, aiDiff.Antigravity.KeptLocal, aiDiff.Antigravity.Removed)
		addMod("WorkBuddy 账号", aiDiff.WorkBuddy.Added, aiDiff.WorkBuddy.Updated, aiDiff.WorkBuddy.KeptLocal, aiDiff.WorkBuddy.Removed)
		addMod("Trae 账号", aiDiff.Trae.Added, aiDiff.Trae.Updated, aiDiff.Trae.KeptLocal, aiDiff.Trae.Removed)
		addMod("Qoder 账号", aiDiff.Qoder.Added, aiDiff.Qoder.Updated, aiDiff.Qoder.KeptLocal, aiDiff.Qoder.Removed)
		addMod("Kiro 账号", aiDiff.Kiro.Added, aiDiff.Kiro.Updated, aiDiff.Kiro.KeptLocal, aiDiff.Kiro.Removed)
		addMod("Cursor 账号", aiDiff.Cursor.Added, aiDiff.Cursor.Updated, aiDiff.Cursor.KeptLocal, aiDiff.Cursor.Removed)
		addMod("账号分组", aiDiff.Groups.Added, aiDiff.Groups.Updated, aiDiff.Groups.KeptLocal, aiDiff.Groups.Removed)
		addMod("定时唤醒任务", aiDiff.WakeupTasks.Added, aiDiff.WakeupTasks.Updated, aiDiff.WakeupTasks.KeptLocal, aiDiff.WakeupTasks.Removed)
	}

	var inHosts []systools.HostsProfile
	if decodeInto(incoming.HostsProfile, &inHosts) {
		a, u, k, r := p.g.SysToolsRuntime.DiffHostsProfiles(inHosts, mode)
		addMod("Hosts 方案库", a, u, k, r)
	}

	if len(incoming.Trace) > 0 {
		localTrace := p.filterPortableTrace(p.g.Store.TraceSnapshot())
		inTrace := p.filterPortableTrace(incoming.Trace)
		added, updated, kept := 0, 0, 0
		for k, v := range inTrace {
			lv, exists := localTrace[k]
			if !exists {
				added++
			} else if lv != v {
				updated++
			} else {
				kept++
			}
		}
		addMod("操作现场记忆", added, updated, kept, 0)
	}

	out := webdav.SyncDiffPreview{Mode: mode, Modules: modules}
	for _, m := range modules {
		out.TotalAdded += m.Added
		out.TotalUpdated += m.Updated
		out.TotalKept += m.KeptLocal
		out.TotalRemoved += m.Removed
	}
	return out, nil
}

func (p *backgroundWebdavPort) ApplyPortableData(ctx context.Context, incoming webdav.PortableData, mode string) (webdav.SyncDiffPreview, error) {
	if mode != "replace" {
		mode = "merge"
	}
	diff, err := p.DiffPortableData(incoming, mode)
	if err != nil {
		return webdav.SyncDiffPreview{}, err
	}

	var inSettings settings.AppSettings
	if decodeInto(incoming.Settings, &inSettings) {
		if _, sErr := p.g.SettingsRuntime.Update(ctx, inSettings); sErr != nil {
			return webdav.SyncDiffPreview{}, sErr
		}
	}

	var inAI aihub.SyncSnapshot
	if decodeInto(incoming.AIHub, &inAI) {
		if _, aErr := p.g.AIHubRuntime.ApplySyncSnapshot(ctx, inAI, mode); aErr != nil {
			return webdav.SyncDiffPreview{}, aErr
		}
	}

	var inHosts []systools.HostsProfile
	if decodeInto(incoming.HostsProfile, &inHosts) {
		if _, _, _, _, hErr := p.g.SysToolsRuntime.ApplyHostsProfiles(ctx, inHosts, mode); hErr != nil {
			return webdav.SyncDiffPreview{}, hErr
		}
	}

	if len(incoming.Trace) > 0 {
		inTrace := p.filterPortableTrace(incoming.Trace)
		cleanUpdates := make(map[string]string, len(inTrace))
		for k, v := range inTrace {
			if strings.TrimSpace(k) != "" {
				cleanUpdates[k] = v
			}
		}
		if len(cleanUpdates) > 0 {
			if _, tErr := p.g.Store.WriteTraceBatch(ctx, cleanUpdates, time.Now().UnixMilli()); tErr != nil {
				return webdav.SyncDiffPreview{}, tErr
			}
			p.g.refreshTrayIfTraceAffected(cleanUpdates)
		}
	}

	return diff, nil
}
