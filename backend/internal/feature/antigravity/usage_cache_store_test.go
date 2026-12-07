package antigravity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"mote/backend/internal/ai/spi"
)

func TestConvCacheStoreLegacyMigrationAndIncrementalDelta(t *testing.T) {
	dir := t.TempDir()
	nowMs := int64(1_800_000_000_000)

	// 1. 构造旧版双 JSON 缓存与 90 天归档文件
	legacyCache := map[string]any{
		"files": map[string]convFileEntry{
			"conv-a": {
				Stamp: "123456:4096",
				Events: []spi.UsageEvent{
					{ID: "ev-a1", ConversationID: "conv-a", TimestampMs: nowMs - 1000, Model: "claude-sonnet-4-6", InputTokens: 100, OutputTokens: 50, Status: "success"},
				},
			},
		},
	}
	legacyArchive := []spi.UsageEvent{
		{ID: "ev-arch-1", ConversationID: "conv-deleted", TimestampMs: nowMs - 2000, Model: "gemini-2.5-pro", InputTokens: 200, OutputTokens: 80, Status: "success"},
	}
	rawC, _ := json.Marshal(legacyCache)
	rawA, _ := json.Marshal(legacyArchive)
	legacyCachePath := filepath.Join(dir, legacyFileCacheJSON)
	legacyArchivePath := filepath.Join(dir, legacyArchiveJSON)
	if err := os.WriteFile(legacyCachePath, rawC, 0o600); err != nil {
		t.Fatalf("write legacy cache: %v", err)
	}
	if err := os.WriteFile(legacyArchivePath, rawA, 0o600); err != nil {
		t.Fatalf("write legacy archive: %v", err)
	}

	// 2. 加载应自动迁移至 conv_cache_v2.db 并保留全部缓存与归档记录，同时清理旧 JSON
	store := newConvCacheStore(dir)
	files, arch := store.LoadAll()
	if len(files) != 1 || len(files["conv-a"].Events) != 1 {
		t.Fatalf("expected migrated conv-a file cache, got %+v", files)
	}
	if len(arch["conv-deleted"]) != 1 || arch["conv-deleted"][0].ID != "ev-arch-1" {
		t.Fatalf("expected migrated archive event, got %+v", arch)
	}
	if _, err := os.Stat(legacyCachePath); !os.IsNotExist(err) {
		t.Fatalf("expected legacy cache JSON removed after migration")
	}
	if _, err := os.Stat(legacyArchivePath); !os.IsNotExist(err) {
		t.Fatalf("expected legacy archive JSON removed after migration")
	}

	// 3. 增量写入新会话并删除旧会话，重新打开 SQLite 验证持久化与剪枝
	store.SaveDelta(convCacheDelta{
		Upserts: map[string]convFileEntry{
			"conv-b": {
				Stamp:  "999999:8192",
				Events: []spi.UsageEvent{{ID: "ev-b1", ConversationID: "conv-b", TimestampMs: nowMs, Model: "claude-opus-4-6", InputTokens: 300, OutputTokens: 100, Status: "success"}},
			},
		},
		DeletedKeys: []string{"conv-a"},
		ArchiveUpserts: map[string][]spi.UsageEvent{
			"conv-b": {{ID: "ev-b1", ConversationID: "conv-b", TimestampMs: nowMs, Model: "claude-opus-4-6", InputTokens: 300, OutputTokens: 100, Status: "success"}},
		},
		ArchivePruneMin: nowMs - 86_400_000,
	})

	files2, arch2 := newConvCacheStore(dir).LoadAll()
	if len(files2) != 1 || files2["conv-b"].Stamp != "999999:8192" {
		t.Fatalf("expected only conv-b after delta, got %+v", files2)
	}
	if len(arch2["conv-deleted"]) != 1 || len(arch2["conv-b"]) != 1 {
		t.Fatalf("expected both archive convs preserved, got %+v", arch2)
	}
}
