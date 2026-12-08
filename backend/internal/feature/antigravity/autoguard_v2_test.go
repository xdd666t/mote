package antigravity

import (
	"context"
	"database/sql"
	"encoding/binary"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
)

func pbVarintBytes(fieldNum uint32, val uint64) []byte {
	var out []byte
	out = binary.AppendUvarint(out, uint64(fieldNum<<3|0))
	out = binary.AppendUvarint(out, val)
	return out
}

func pbLenDelimBytes(fieldNum uint32, payload []byte) []byte {
	var out []byte
	out = binary.AppendUvarint(out, uint64(fieldNum<<3|2))
	out = binary.AppendUvarint(out, uint64(len(payload)))
	out = append(out, payload...)
	return out
}

func makeFakeGenMetadataPB(model, reqID, errStr string, inTok, outTok uint64) []byte {
	var usagePB []byte
	usagePB = append(usagePB, pbVarintBytes(2, inTok)...)
	usagePB = append(usagePB, pbVarintBytes(3, outTok)...)

	var reqEntry []byte
	reqEntry = append(reqEntry, pbLenDelimBytes(1, []byte("request_id"))...)
	reqEntry = append(reqEntry, pbLenDelimBytes(2, []byte(reqID))...)

	var chatPB []byte
	chatPB = append(chatPB, pbLenDelimBytes(4, usagePB)...)
	chatPB = append(chatPB, pbLenDelimBytes(19, []byte(model))...)
	chatPB = append(chatPB, pbLenDelimBytes(20, reqEntry)...)

	var genPB []byte
	genPB = append(genPB, pbLenDelimBytes(1, chatPB)...)
	if errStr != "" {
		genPB = append(genPB, pbLenDelimBytes(5, []byte(errStr))...)
	}
	return genPB
}

func TestAntigravityFamilyThresholdsIndependentNoDeadOverwrite(t *testing.T) {
	p, _, _ := newTestAntigravityPlugin(t)
	ctx := context.Background()

	def := DefaultSettings()
	if !def.AutoSwitch.ClaudeEnabled || !def.AutoSwitch.GeminiEnabled {
		t.Fatalf("expected ClaudeEnabled & GeminiEnabled default true, got %+v", def.AutoSwitch)
	}

	// 仅开启 Claude 监控（阈值 25%），关闭 Gemini 监控；活跃号 Gemini=5% 不应触发，Claude=20% 必须触发。
	_ = p.svc.Store.SavePlatformSettings(ctx, hostenv.MustMarshalJSON(Settings{
		AutoSwitch: AutoSwitchConfig{
			AutoSwitchEnabled: true,
			ClaudeEnabled:     true,
			ClaudeThreshold:   25,
			GeminiEnabled:     false,
			GeminiThreshold:   30,
			ScopeMode:         "all",
		},
	}))

	nowMs := time.Now().UnixMilli()
	activeGeminiLow := spi.StoredAccount{
		ID: "ag1", Platform: PlatformID, Identity: "a1@gmail.com",
		Quota: hostenv.MustMarshalJSON(Quota{
			Buckets: []QuotaBucket{
				{Key: "claude:5h", Group: "claude", Period: "5h", Percentage: 50},
				{Key: "gemini:5h", Group: "gemini", Period: "5h", Percentage: 5},
			},
		}),
	}
	standby := spi.StoredAccount{
		ID: "ag2", Platform: PlatformID, Identity: "a2@gmail.com",
		Quota: hostenv.MustMarshalJSON(Quota{
			Buckets: []QuotaBucket{
				{Key: "claude:5h", Group: "claude", Period: "5h", Percentage: 90},
				{Key: "gemini:5h", Group: "gemini", Period: "5h", Percentage: 90},
			},
		}),
	}
	if dec := p.EvaluateAutoGuard(ctx, []spi.StoredAccount{activeGeminiLow, standby}, "ag1", nowMs); dec.ShouldSwitch {
		t.Fatalf("expected disabled Gemini family NOT to trigger switch, got %+v", dec)
	}

	activeClaudeLow := spi.StoredAccount{
		ID: "ag1", Platform: PlatformID, Identity: "a1@gmail.com",
		Quota: hostenv.MustMarshalJSON(Quota{
			Buckets: []QuotaBucket{
				{Key: "claude:5h", Group: "claude", Period: "5h", Percentage: 20},
				{Key: "gemini:5h", Group: "gemini", Period: "5h", Percentage: 95},
			},
		}),
	}
	dec := p.EvaluateAutoGuard(ctx, []spi.StoredAccount{activeClaudeLow, standby}, "ag1", nowMs)
	if !dec.ShouldSwitch || dec.CandidateID != "ag2" {
		t.Fatalf("expected Claude 20%% <= 25%% to trigger switch to ag2, got %+v", dec)
	}
}

func TestAntigravityIncrementalTailReadAndRateLimitSniffing(t *testing.T) {
	p, _, root := newTestAntigravityPlugin(t)
	dbPath := filepath.Join(root, ".gemini", "antigravity", "conversations", "conv-inc-1.db")
	if err := osMkdirParent(dbPath); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()
	_, _ = db.Exec(`CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB);`)
	_, _ = db.Exec(`CREATE TABLE steps (idx INTEGER PRIMARY KEY, metadata BLOB);`)

	for i := 0; i < 200; i++ {
		pb := makeFakeGenMetadataPB("claude-sonnet-4-6", "req-"+string(rune('a'+i%26))+string(rune('0'+i/26)), "", 1200, 400)
		_, _ = db.Exec(`INSERT INTO gen_metadata (idx, data) VALUES (?, ?)`, i, pb)
	}

	// 1. 首次建立游标
	sig1 := p.OnLocalActivity(context.Background(), []string{dbPath + "-wal"}, time.Now().UnixMilli())
	if !sig1.UsageChanged || sig1.RateLimitHit {
		t.Fatalf("unexpected initial signal: %+v", sig1)
	}

	// 2. 仅插入 1 条带 429 RESOURCE_EXHAUSTED 的新行，增量读取必须仅解析该新增行并命中 RateLimitHit！
	pb429 := makeFakeGenMetadataPB("claude-sonnet-4-6", "req-429-hit", "HTTP 429 RESOURCE_EXHAUSTED: quota exceeded", 500, 0)
	_, _ = db.Exec(`INSERT INTO gen_metadata (idx, data) VALUES (?, ?)`, 200, pb429)

	sig2 := p.OnLocalActivity(context.Background(), []string{dbPath + "-wal"}, time.Now().UnixMilli())
	if !sig2.UsageChanged || !sig2.RateLimitHit {
		t.Fatalf("expected incremental tail read to detect new 429 event, got %+v", sig2)
	}
}

func osMkdirParent(path string) error {
	return hostenv.WriteSQLiteItemTable(path, map[string]*string{})
}

func BenchmarkAGIncrementalDBRead_vs_FullScan(b *testing.B) {
	dbPath := filepath.Join(b.TempDir(), "conv-bench.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		b.Fatalf("open: %v", err)
	}
	defer db.Close()
	_, _ = db.Exec(`CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB);`)
	_, _ = db.Exec(`CREATE TABLE steps (idx INTEGER PRIMARY KEY, metadata BLOB);`)
	tx, _ := db.Begin()
	for i := 0; i < 1500; i++ {
		pb := makeFakeGenMetadataPB("claude-sonnet-4-6", "req-bench-"+string(rune('A'+i%26)), "", 2000, 600)
		_, _ = tx.Exec(`INSERT INTO gen_metadata (idx, data) VALUES (?, ?)`, i, pb)
	}
	_ = tx.Commit()

	_, _, cur, _, ok := readConversationDBIncremental(dbPath, "conv-bench", nil)
	if !ok || cur == nil {
		b.Fatalf("failed to warm incremental cursor")
	}

	b.Run("Incremental_WhereIdxGt", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _, _, _, ok := readConversationDBIncremental(dbPath, "conv-bench", cur)
			if !ok {
				b.Fatalf("incremental failed")
			}
		}
	})
	b.Run("FullTableScan", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, ok := readConversationDBEvents(dbPath, "conv-bench")
			if !ok {
				b.Fatalf("full scan failed")
			}
		}
	})
}
