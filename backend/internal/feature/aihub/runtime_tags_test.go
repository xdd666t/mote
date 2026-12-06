package aihub

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
)

func TestTagRegistryLifecycleAndCascade(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	_ = os.MkdirAll(home, 0o755)
	paths := foundation.AppPaths{
		DataDir:    filepath.Join(root, "data"),
		DBPath:     filepath.Join(root, "data", "mote.db"),
		BackupsDir: filepath.Join(root, "backups"),
		TempDir:    filepath.Join(root, "tmp"),
	}
	_ = os.MkdirAll(paths.DataDir, 0o755)
	store, err := persistence.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer store.Close()

	vault, err := persistence.OpenSecretVault(paths.DataDir)
	if err != nil {
		t.Fatalf("open vault: %v", err)
	}

	rt := NewRuntimeWithHome(paths, home, store, vault, logging.NewLogger(50), nil)
	defer rt.Shutdown(ctx)

	// 1. 预置带旧标签的账号（含不同平台同名标签），并校验自动登记
	rt.repo.Lock()
	rt.repo.StateLocked().AntigravityAccounts = []storedAntigravityAccount{
		{ID: "ag_1", Email: "a1@example.com", Tags: []string{"付费", "暂不可用"}},
		{ID: "ag_2", Email: "a2@example.com", Tags: []string{"暂不可用"}},
	}
	rt.repo.StateLocked().CodexAccounts = []storedCodexAccount{
		{ID: "cx_1", Email: "c1@example.com", AuthMode: "oauth", Tags: []string{"暂不可用"}},
	}
	if err := rt.saveStateLocked(ctx); err != nil {
		rt.repo.Unlock()
		t.Fatalf("save initial state: %v", err)
	}
	rt.repo.Unlock()

	snap := rt.Snapshot()
	if len(snap.Tags) != 3 {
		t.Fatalf("expected 3 auto-registered tags (2 ag + 1 codex), got %+v", snap.Tags)
	}

	// 2. 底层直接新增 0 账号标签（自动去前导 #），并拦截同平台重名
	snap, created, err := rt.UpsertTag(ctx, PlatformAntigravity, "", "  #主力  ")
	if err != nil {
		t.Fatalf("UpsertTag create failed: %v", err)
	}
	if created.Name != "主力" || created.Platform != PlatformAntigravity || created.ID == "" {
		t.Fatalf("unexpected created tag: %+v", created)
	}
	if _, _, dupErr := rt.UpsertTag(ctx, PlatformAntigravity, "", "主力"); dupErr == nil {
		t.Fatalf("expected duplicate tag error on same platform")
	}
	if _, _, crossErr := rt.UpsertTag(ctx, PlatformCodex, "", "主力"); crossErr != nil {
		t.Fatalf("same tag name on another platform should succeed, got %v", crossErr)
	}

	// 3. 把 ag_2 移入回收站，验证重命名与删除均能级联覆盖活跃账号和回收站副本
	if _, err := rt.DeleteAccount(ctx, PlatformAntigravity, "ag_2"); err != nil {
		t.Fatalf("delete ag_2 to recycle bin: %v", err)
	}
	var agTempTagID string
	for _, tg := range rt.Snapshot().Tags {
		if tg.Platform == PlatformAntigravity && tg.Name == "暂不可用" {
			agTempTagID = tg.ID
			break
		}
	}
	if agTempTagID == "" {
		t.Fatalf("missing antigravity tag 暂不可用")
	}

	// 重命名 暂不可用 -> 待验证
	snap, renamed, err := rt.UpsertTag(ctx, PlatformAntigravity, agTempTagID, "待验证")
	if err != nil {
		t.Fatalf("rename tag failed: %v", err)
	}
	if renamed.Name != "待验证" {
		t.Fatalf("expected renamed name 待验证, got %+v", renamed)
	}
	if len(snap.AntigravityAccounts) != 1 || len(snap.AntigravityAccounts[0].Tags) != 2 || snap.AntigravityAccounts[0].Tags[0] != "付费" || snap.AntigravityAccounts[0].Tags[1] != "待验证" {
		t.Fatalf("expected ag_1 tags cascaded to [付费 待验证], got %+v", snap.AntigravityAccounts)
	}
	// Codex 同名标签不受影响
	if len(snap.CodexAccounts[0].Tags) != 1 || snap.CodexAccounts[0].Tags[0] != "暂不可用" {
		t.Fatalf("expected codex tag untouched, got %+v", snap.CodexAccounts[0].Tags)
	}

	// 4. 删除标签：活跃账号与回收站副本上的该标签均被清除，且恢复回收站账号不会复活已删标签
	snap, err = rt.DeleteTag(ctx, agTempTagID)
	if err != nil {
		t.Fatalf("DeleteTag failed: %v", err)
	}
	for _, tg := range snap.Tags {
		if tg.ID == agTempTagID {
			t.Fatalf("deleted tag still in snapshot.Tags")
		}
	}
	if len(snap.AntigravityAccounts[0].Tags) != 1 || snap.AntigravityAccounts[0].Tags[0] != "付费" {
		t.Fatalf("expected ag_1 tag 待验证 removed, got %+v", snap.AntigravityAccounts[0].Tags)
	}
	recycled := rt.ListRecycled(PlatformAntigravity)
	if len(recycled) != 1 {
		t.Fatalf("expected 1 recycled ag account, got %d", len(recycled))
	}
	snap, err = rt.RestoreRecycled(ctx, recycled[0].RecycleID)
	if err != nil {
		t.Fatalf("restore recycled ag_2: %v", err)
	}
	for _, a := range snap.AntigravityAccounts {
		if a.ID == "ag_2" && len(a.Tags) != 0 {
			t.Fatalf("restored ag_2 should not resurrect deleted tag, got %+v", a.Tags)
		}
	}
	for _, tg := range snap.Tags {
		if tg.Platform == PlatformAntigravity && (tg.Name == "暂不可用" || tg.Name == "待验证") {
			t.Fatalf("deleted tag resurrected in snapshot.Tags: %+v", tg)
		}
	}

	// 5. 同步导出/恢复保留一等标签注册表
	exported := rt.ExportSyncSnapshot()
	if len(exported.Tags) != len(snap.Tags) {
		t.Fatalf("expected sync snapshot tags=%d, got %d", len(snap.Tags), len(exported.Tags))
	}
}
