package sysgeek

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
)

const (
	sysgeekNamespace = "sysgeek"
	hostsProfilesKey = "hosts_profiles"
)

type renameUndoEntry struct {
	OldPath string `json:"oldPath"`
	NewPath string `json:"newPath"`
}

type EngineAvailability struct {
	SevenZipReady bool `json:"sevenZipReady"`
	RipgrepReady  bool `json:"ripgrepReady"`
	CzkawkaReady  bool `json:"czkawkaReady"`
}

type Runtime struct {
	mu            sync.RWMutex
	paths         foundation.AppPaths
	store         *persistence.Store
	logger        *logging.Logger
	resolveBinary func(engineID string) (string, bool)
	hostsProfiles []HostsProfile
	lastRenameLog []renameUndoEntry
	lanServer     *lanShareServer
}

func NewRuntime(paths foundation.AppPaths, store *persistence.Store, logger *logging.Logger) *Runtime {
	r := &Runtime{
		paths:         paths,
		store:         store,
		logger:        logger,
		hostsProfiles: make([]HostsProfile, 0),
		lanServer:     &lanShareServer{},
	}
	r.loadHostsProfiles()
	return r
}

func (r *Runtime) SetBinaryResolver(fn func(engineID string) (string, bool)) {
	r.mu.Lock()
	r.resolveBinary = fn
	r.mu.Unlock()
}

func (r *Runtime) lookupBinary(id string) (string, bool) {
	r.mu.RLock()
	fn := r.resolveBinary
	r.mu.RUnlock()
	if fn == nil {
		return "", false
	}
	return fn(id)
}

func (r *Runtime) Availability() EngineAvailability {
	_, sz := r.lookupBinary("7zz")
	_, rg := r.lookupBinary("ripgrep")
	_, cz := r.lookupBinary("czkawka-cli")
	return EngineAvailability{
		SevenZipReady: sz,
		RipgrepReady:  rg,
		CzkawkaReady:  cz,
	}
}

func (r *Runtime) loadHostsProfiles() {
	if r.store == nil {
		return
	}
	raw, ok, err := r.store.GetDocument(context.Background(), sysgeekNamespace, hostsProfilesKey)
	if err == nil && ok && strings.TrimSpace(raw) != "" {
		var list []HostsProfile
		if json.Unmarshal([]byte(raw), &list) == nil {
			r.hostsProfiles = list
		}
	}
}

func (r *Runtime) saveHostsProfilesLocked(ctx context.Context) error {
	if r.store == nil {
		return nil
	}
	raw, err := json.Marshal(r.hostsProfiles)
	if err != nil {
		return err
	}
	return r.store.PutDocument(ctx, sysgeekNamespace, hostsProfilesKey, string(raw), time.Now().UnixMilli())
}

func (r *Runtime) HostsSnapshot() HostsSnapshot {
	sysPath, content, _ := ReadSystemHosts()
	r.mu.RLock()
	profs := make([]HostsProfile, len(r.hostsProfiles))
	copy(profs, r.hostsProfiles)
	r.mu.RUnlock()
	return HostsSnapshot{
		SystemPath:    sysPath,
		SystemContent: content,
		Profiles:      profs,
	}
}

func (r *Runtime) UpsertHostsProfile(ctx context.Context, prof HostsProfile) (HostsSnapshot, error) {
	prof.Name = strings.TrimSpace(prof.Name)
	if prof.Name == "" {
		return r.HostsSnapshot(), fmt.Errorf("Hosts 方案名称不能为空")
	}
	prof.UpdatedAt = time.Now().UnixMilli()
	r.mu.Lock()
	idx := -1
	if prof.ID != "" {
		for i := range r.hostsProfiles {
			if r.hostsProfiles[i].ID == prof.ID {
				idx = i
				break
			}
		}
	}
	if idx >= 0 {
		r.hostsProfiles[idx] = prof
	} else {
		prof.ID = fmt.Sprintf("hosts_%d", time.Now().UnixNano())
		r.hostsProfiles = append(r.hostsProfiles, prof)
	}
	err := r.saveHostsProfilesLocked(ctx)
	r.mu.Unlock()
	return r.HostsSnapshot(), err
}

func (r *Runtime) DeleteHostsProfile(ctx context.Context, id string) (HostsSnapshot, error) {
	r.mu.Lock()
	next := make([]HostsProfile, 0, len(r.hostsProfiles))
	for _, p := range r.hostsProfiles {
		if p.ID != id {
			next = append(next, p)
		}
	}
	r.hostsProfiles = next
	err := r.saveHostsProfilesLocked(ctx)
	r.mu.Unlock()
	return r.HostsSnapshot(), err
}

// ExecuteBatchRename 按预览计划执行批量重命名，并保存可逆撤销事务日志。
func (r *Runtime) ExecuteBatchRename(req RenamePlanRequest) (int, error) {
	items, err := PreviewBatchRename(req)
	if err != nil {
		return 0, err
	}
	for _, item := range items {
		if item.Conflict {
			return 0, fmt.Errorf("检测到目标文件名冲突 (%s)，已中止执行防止覆盖", item.NewName)
		}
	}
	undo := make([]renameUndoEntry, 0, len(items))
	renamed := 0
	for _, item := range items {
		if !item.Changed {
			continue
		}
		newPath := filepath.Join(filepath.Dir(item.OldPath), item.NewName)
		if renameErr := os.Rename(item.OldPath, newPath); renameErr != nil {
			return renamed, fmt.Errorf("重命名 %s 失败: %w", item.OldName, renameErr)
		}
		undo = append(undo, renameUndoEntry{OldPath: item.OldPath, NewPath: newPath})
		renamed++
	}
	r.mu.Lock()
	r.lastRenameLog = undo
	r.mu.Unlock()
	return renamed, nil
}

// UndoLastRename 一键完整回滚最近一次批量重命名。
func (r *Runtime) UndoLastRename() (int, error) {
	r.mu.Lock()
	undo := append([]renameUndoEntry(nil), r.lastRenameLog...)
	r.mu.Unlock()
	if len(undo) == 0 {
		return 0, fmt.Errorf("暂无可撤销的重命名记录")
	}
	restored := 0
	for i := len(undo) - 1; i >= 0; i-- {
		if err := os.Rename(undo[i].NewPath, undo[i].OldPath); err != nil {
			return restored, fmt.Errorf("回滚失败 (%s): %w", filepath.Base(undo[i].NewPath), err)
		}
		restored++
	}
	r.mu.Lock()
	r.lastRenameLog = nil
	r.mu.Unlock()
	return restored, nil
}

func (r *Runtime) StartLANShare(shareDir string, port int, allowUpload bool) (LANShareStatus, error) {
	return r.lanServer.Start(shareDir, port, allowUpload)
}

func (r *Runtime) StopLANShare(ctx context.Context) LANShareStatus {
	return r.lanServer.Stop(ctx)
}

func (r *Runtime) LANShareStatus() LANShareStatus {
	return r.lanServer.Status()
}

func (r *Runtime) SetLANSharedText(text string) LANShareStatus {
	return r.lanServer.SetSharedText(text)
}

// ComposeEnabledHosts 将所有启用状态的 Hosts 方案叠加合成为单一待写文本（SwitchHosts 风格）。
func (r *Runtime) ComposeEnabledHosts() string {
	r.mu.RLock()
	profs := append([]HostsProfile(nil), r.hostsProfiles...)
	r.mu.RUnlock()
	var b strings.Builder
	b.WriteString("# Managed by Mote Hosts Studio\n127.0.0.1 localhost\n::1 localhost\n")
	for _, p := range profs {
		if !p.Enabled {
			continue
		}
		b.WriteString("\n# >>> MOTE PROFILE: " + p.Name + "\n")
		b.WriteString(strings.TrimSpace(p.Content))
		b.WriteString("\n# <<< MOTE PROFILE: " + p.Name + "\n")
	}
	return b.String()
}

func (r *Runtime) Shutdown(ctx context.Context) error {
	r.lanServer.Stop(ctx)
	return nil
}
