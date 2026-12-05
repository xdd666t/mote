package sysgeek

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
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
	lastRenameLog []renameUndoEntry
	lanServer     *lanShareServer
}

func NewRuntime(paths foundation.AppPaths, store *persistence.Store, logger *logging.Logger) *Runtime {
	return &Runtime{
		paths:     paths,
		store:     store,
		logger:    logger,
		lanServer: &lanShareServer{},
	}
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

func (r *Runtime) Shutdown(ctx context.Context) error {
	r.lanServer.Stop(ctx)
	return nil
}
