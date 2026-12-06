package usage

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mote/backend/internal/feature/aihub/model"

	_ "modernc.org/sqlite"
)

func pbEncodeVarint(v uint64) []byte {
	var out []byte
	for {
		b := byte(v & 0x7f)
		v >>= 7
		if v != 0 {
			b |= 0x80
		}
		out = append(out, b)
		if v == 0 {
			break
		}
	}
	return out
}

func pbEncodeVarintField(fieldNum int, v uint64) []byte {
	tag := uint64(fieldNum<<3) | 0
	return append(pbEncodeVarint(tag), pbEncodeVarint(v)...)
}

func pbEncodeLenDelim(fieldNum int, payload []byte) []byte {
	tag := uint64(fieldNum<<3) | 2
	out := pbEncodeVarint(tag)
	out = append(out, pbEncodeVarint(uint64(len(payload)))...)
	return append(out, payload...)
}

func pbEncodeString(fieldNum int, s string) []byte {
	return pbEncodeLenDelim(fieldNum, []byte(s))
}

func pbEncodeTimestamp(ms int64) []byte {
	sec := ms / 1000
	nanos := (ms % 1000) * 1_000_000
	var out []byte
	out = append(out, pbEncodeVarintField(1, uint64(sec))...)
	if nanos != 0 {
		out = append(out, pbEncodeVarintField(2, uint64(nanos))...)
	}
	return out
}

func buildMockGenMetadata(modelEnum int64, modelName, reqID, errMsg string, stepIdx int, inTok, cacheTok, outTok int64, ttftMs, streamMs int64) []byte {
	var usageBytes []byte
	if inTok > 0 {
		usageBytes = append(usageBytes, pbEncodeVarintField(2, uint64(inTok))...)
	}
	if outTok > 0 {
		usageBytes = append(usageBytes, pbEncodeVarintField(3, uint64(outTok))...)
	}
	if cacheTok > 0 {
		usageBytes = append(usageBytes, pbEncodeVarintField(5, uint64(cacheTok))...)
	}
	var chat []byte
	if modelEnum > 0 {
		chat = append(chat, pbEncodeVarintField(3, uint64(modelEnum))...)
	}
	chat = append(chat, pbEncodeLenDelim(4, usageBytes)...)
	if ttftMs > 0 {
		chat = append(chat, pbEncodeLenDelim(11, pbEncodeTimestamp(ttftMs))...)
	}
	if streamMs > 0 {
		chat = append(chat, pbEncodeLenDelim(12, pbEncodeTimestamp(streamMs))...)
	}
	if reqID != "" {
		kv := append(pbEncodeString(1, "request_id"), pbEncodeString(2, reqID)...)
		chat = append(chat, pbEncodeLenDelim(20, kv)...)
	}
	if modelName != "" {
		chat = append(chat, pbEncodeString(21, modelName)...)
	}
	var gen []byte
	gen = append(gen, pbEncodeLenDelim(1, chat)...)
	gen = append(gen, pbEncodeVarintField(2, uint64(stepIdx))...)
	gen = append(gen, pbEncodeString(4, "exec-1")...)
	if errMsg != "" {
		gen = append(gen, pbEncodeString(5, errMsg)...)
	}
	return gen
}

type mockConvRow struct {
	genIdx    int
	stepIdx   int
	tsMs      int64
	modelEnum int64
	modelName string
	reqID     string
	errMsg    string
	inTok     int64
	cacheTok  int64
	outTok    int64
	ttftMs    int64
	streamMs  int64
}

func writeMockConversationDB(t *testing.T, dbPath string, rows []mockConvRow) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		t.Fatalf("mkdir conv dir: %v", err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS gen_metadata (idx INTEGER PRIMARY KEY, data BLOB);
		CREATE TABLE IF NOT EXISTS steps (idx INTEGER PRIMARY KEY, step_type INTEGER, status INTEGER, metadata BLOB, step_payload BLOB);
		CREATE TABLE IF NOT EXISTS trajectory_metadata_blob (id TEXT PRIMARY KEY, data BLOB);
	`)
	if err != nil {
		t.Fatalf("create tables: %v", err)
	}
	wsEntry := pbEncodeString(1, "file:///D:/Develop/GitHub/mote")
	wsRoot := pbEncodeLenDelim(1, wsEntry)
	_, _ = db.Exec(`INSERT OR REPLACE INTO trajectory_metadata_blob(id, data) VALUES ('main', ?)`, wsRoot)

	for _, r := range rows {
		genBlob := buildMockGenMetadata(r.modelEnum, r.modelName, r.reqID, r.errMsg, r.stepIdx, r.inTok, r.cacheTok, r.outTok, r.ttftMs, r.streamMs)
		if _, err := db.Exec(`INSERT OR REPLACE INTO gen_metadata(idx, data) VALUES (?, ?)`, r.genIdx, genBlob); err != nil {
			t.Fatalf("insert gen: %v", err)
		}
		meta := pbEncodeLenDelim(1, pbEncodeTimestamp(r.tsMs))
		if _, err := db.Exec(`INSERT OR REPLACE INTO steps(idx, step_type, status, metadata) VALUES (?, 1, 3, ?)`, r.stepIdx, meta); err != nil {
			t.Fatalf("insert step: %v", err)
		}
	}
}

func TestAGUsage_SnapshotReadReadsActiveWALWithoutTouchingSourceSHM(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "active-wal.db")
	writer, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatalf("open writer sqlite: %v", err)
	}
	defer writer.Close()
	if _, err := writer.Exec(`
		PRAGMA journal_mode=WAL;
		PRAGMA wal_autocheckpoint=0;
		CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB);
		CREATE TABLE steps (idx INTEGER PRIMARY KEY, step_type INTEGER, status INTEGER, metadata BLOB, step_payload BLOB);
		CREATE TABLE trajectory_metadata_blob (id TEXT PRIMARY KEY, data BLOB);
	`); err != nil {
		t.Fatalf("init wal schema: %v", err)
	}
	nowMs := time.Now().UnixMilli()
	genBlob := buildMockGenMetadata(1535, "Gemini 4 Neon (High)", "req-wal-1", "", 0, 100_000, 500_000, 50_000, 800, 1200)
	meta := pbEncodeLenDelim(1, pbEncodeTimestamp(nowMs))
	if _, err := writer.Exec(`INSERT INTO gen_metadata(idx, data) VALUES (0, ?)`, genBlob); err != nil {
		t.Fatalf("insert wal gen: %v", err)
	}
	if _, err := writer.Exec(`INSERT INTO steps(idx, step_type, status, metadata) VALUES (0, 1, 3, ?)`, meta); err != nil {
		t.Fatalf("insert wal step: %v", err)
	}

	shmPath := dbPath + "-shm"
	shmBefore, shmBeforeErr := os.Stat(shmPath)

	evs, ok := readAGConversationEvents(dbPath, "active-wal")
	if !ok || len(evs) != 1 || evs[0].ID != "req-wal-1" {
		t.Fatalf("expected 1 event from active WAL snapshot, got ok=%v evs=%+v", ok, evs)
	}
	if shmBeforeErr == nil {
		if shmAfter, err := os.Stat(shmPath); err == nil && !shmAfter.ModTime().Equal(shmBefore.ModTime()) {
			t.Fatalf("expected source -shm mtime untouched: before=%v after=%v", shmBefore.ModTime(), shmAfter.ModTime())
		}
	}
}

func TestAGUsage_IncrementalScanPreservesUnchangedFileCache(t *testing.T) {
	homeDir := t.TempDir()
	cacheDir := t.TempDir()
	scanner := newAGUsageDBScanner(homeDir, cacheDir, true)
	nowMs := time.Now().UnixMilli()

	oldPath := filepath.Join(homeDir, ".gemini", "antigravity", "conversations", "conv-old.db")
	activePath := filepath.Join(homeDir, ".gemini", "antigravity", "conversations", "conv-active.db")
	writeMockConversationDB(t, oldPath, []mockConvRow{
		{genIdx: 0, stepIdx: 0, tsMs: nowMs - 120_000, modelEnum: 1535, modelName: "Gemini 4 Neon (High)", reqID: "req-old-1", outTok: 1000},
	})
	writeMockConversationDB(t, activePath, []mockConvRow{
		{genIdx: 0, stepIdx: 0, tsMs: nowMs - 60_000, modelEnum: 1535, modelName: "Gemini 4 Neon (High)", reqID: "req-act-1", outTok: 1000},
	})

	evs, changed := scanner.ScanIncrementalCtx(t.Context(), true)
	if !changed || len(evs) != 2 {
		t.Fatalf("initial scan expected changed=true len=2, got changed=%v len=%d", changed, len(evs))
	}

	oldKey := filepath.ToSlash(oldPath)
	scanner.mu.Lock()
	for k, entry := range scanner.fileCache {
		if len(k) == len(oldKey) && filepath.Base(k) == "conv-old.db" {
			entry.Events = []model.AGUsageEvent{{ID: "sentinel-cached-old", ConversationID: "conv-old", TimestampMs: nowMs - 120_000}}
			scanner.fileCache[k] = entry
		}
	}
	scanner.mu.Unlock()

	writeMockConversationDB(t, activePath, []mockConvRow{
		{genIdx: 0, stepIdx: 0, tsMs: nowMs - 60_000, modelEnum: 1535, modelName: "Gemini 4 Neon (High)", reqID: "req-act-1", outTok: 1000},
		{genIdx: 1, stepIdx: 1, tsMs: nowMs - 10_000, modelEnum: 1535, modelName: "Gemini 4 Neon (High)", reqID: "req-act-2", outTok: 2000},
	})
	if !scanner.HasQuickChanges() {
		t.Fatalf("expected HasQuickChanges=true after active db update")
	}

	evs2, changed2 := scanner.ScanIncrementalCtx(t.Context(), true)
	if !changed2 {
		t.Fatalf("expected incremental scan to detect conv-active change")
	}
	var sawSentinel, sawAct2 bool
	for _, ev := range evs2 {
		if ev.ID == "sentinel-cached-old" {
			sawSentinel = true
		}
		if ev.ID == "req-act-2" {
			sawAct2 = true
		}
	}
	if !sawSentinel || !sawAct2 {
		t.Fatalf("expected cached sentinel and new event, got sawSentinel=%v sawAct2=%v", sawSentinel, sawAct2)
	}
}
