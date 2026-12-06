package aihub

import (
	"database/sql"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mote/backend/internal/core/foundation"
	_ "modernc.org/sqlite"
)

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
	var usage []byte
	if inTok > 0 {
		usage = append(usage, pbEncodeVarintField(2, uint64(inTok))...)
	}
	if outTok > 0 {
		usage = append(usage, pbEncodeVarintField(3, uint64(outTok))...)
	}
	if cacheTok > 0 {
		usage = append(usage, pbEncodeVarintField(5, uint64(cacheTok))...)
	}
	var chat []byte
	if modelEnum > 0 {
		chat = append(chat, pbEncodeVarintField(3, uint64(modelEnum))...)
	}
	chat = append(chat, pbEncodeLenDelim(4, usage)...)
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

func writeMockConversationDB(t *testing.T, dbPath string, rows []struct {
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
}) {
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

func TestAGUsage_ParseAggregateAndPredictWeekly(t *testing.T) {
	homeDir := t.TempDir()
	dataDir := t.TempDir()
	rt := NewRuntimeWithHome(foundation.AppPaths{DataDir: dataDir}, homeDir, nil, nil, nil, nil)
	defer rt.Shutdown(t.Context())

	nowMs := time.Now().UnixMilli()
	reset5h := nowMs + 4*3600*1000
	resetWeekly := nowMs + 6*24*3600*1000
	frac5h := 0.84
	fracWeekly := 0.96

	rt.repo.Lock()
	rt.repo.StateLocked().AntigravityAccounts = []storedAntigravityAccount{
		{
			ID:    "ag-ultra",
			Email: "ultra@example.com",
			Quota: &AntigravityQuota{
				SubscriptionTier: "ULTRA LITE",
				Buckets: []AntigravityQuotaBucket{
					{Key: "gemini:5h", Group: "gemini", Period: "5h", Label: "Gemini · 5h", Percentage: 84, RemainingFraction: &frac5h, ResetAt: reset5h},
					{Key: "gemini:weekly", Group: "gemini", Period: "weekly", Label: "Gemini · Weekly", Percentage: 96, RemainingFraction: &fracWeekly, ResetAt: resetWeekly},
				},
			},
		},
		{
			ID:    "ag-pro",
			Email: "pro@example.com",
			Quota: &AntigravityQuota{
				SubscriptionTier: "PRO",
				Buckets: []AntigravityQuotaBucket{
					{Key: "gemini:5h", Group: "gemini", Period: "5h", Label: "Gemini · 5h", Percentage: 100, ResetAt: reset5h},
					{Key: "gemini:weekly", Group: "gemini", Period: "weekly", Label: "Gemini · Weekly", Percentage: 100, ResetAt: resetWeekly},
				},
			},
		},
	}
	rt.repo.StateLocked().ActiveAccountIDs[PlatformAntigravity] = "ag-ultra"
	rt.repo.Unlock()

	rt.usageEngine.RecordAGTimelineAccount("ultra@example.com", nowMs-3600_000, 2)

	dbPath := filepath.Join(homeDir, ".gemini", "antigravity", "conversations", "conv-001.db")
	// 写 10 次 Gemini 4 Neon 调用：每次 200K input ($0.60) + 1.8M cacheRead ($0.27) + 100K output ($1.50) = $2.37，总计 $23.70
	// 周剩余 96% (消耗 4%) => 实测校准预测周额度 = 23.70 / 0.04 = $592.50
	var rows []struct {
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
	for i := 0; i < 10; i++ {
		rows = append(rows, struct {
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
		}{
			genIdx:    i,
			stepIdx:   i,
			tsMs:      nowMs - int64((10-i)*60_000),
			modelEnum: 1535,
			modelName: "Gemini 4 Neon (XHigh)",
			reqID:     "req-" + string(rune('a'+i)),
			inTok:     200_000,
			cacheTok:  1_800_000,
			outTok:    100_000,
			ttftMs:    1200,
			streamMs:  2000,
		})
	}
	// 追加一条短间隔缓存清空异常事件（40s 后，input 1.5M, cacheRead 0）
	rows = append(rows, struct {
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
	}{
		genIdx:    10,
		stepIdx:   10,
		tsMs:      nowMs - 20_000,
		modelEnum: 1535,
		modelName: "Gemini 4 Neon (XHigh)",
		reqID:     "req-anomaly",
		inTok:     1_500_000,
		cacheTok:  0,
		outTok:    10_000,
		ttftMs:    900,
		streamMs:  1000,
	})
	writeMockConversationDB(t, dbPath, rows)

	summaries := rt.GetAntigravityUsageSummaries(true)
	ultraSum, ok := summaries.Summaries["ag-ultra"]
	if !ok {
		t.Fatalf("missing ag-ultra summary")
	}
	if ultraSum.RequestCount != 11 {
		t.Fatalf("expected 11 requests, got %d", ultraSum.RequestCount)
	}
	if ultraSum.CostUsd < 27.0 || ultraSum.CostUsd > 29.0 {
		t.Fatalf("unexpected weekly cost: %.4f", ultraSum.CostUsd)
	}
	if ultraSum.PredictionSource != "calibrated" {
		t.Fatalf("expected calibrated prediction, got %s", ultraSum.PredictionSource)
	}
	if math.Abs(ultraSum.PredictedWeeklyUsd-(ultraSum.CostUsd/0.04)) > 2.0 {
		t.Fatalf("expected predicted weekly near cost/0.04, got %.2f (cost=%.2f)", ultraSum.PredictedWeeklyUsd, ultraSum.CostUsd)
	}
	if ultraSum.CacheHitPercent == nil || *ultraSum.CacheHitPercent < 80 || *ultraSum.CacheHitPercent > 90 {
		t.Fatalf("unexpected cache hit percent: %v", ultraSum.CacheHitPercent)
	}

	// 未消耗的 PRO 账号应回退到 $120 套餐先验周额度
	proSum := summaries.Summaries["ag-pro"]
	if proSum.PredictionSource != "prior" || proSum.PredictedWeeklyUsd != 120.0 {
		t.Fatalf("expected PRO prior $120, got source=%s usd=%.2f", proSum.PredictionSource, proSum.PredictedWeeklyUsd)
	}

	// 验证概览面板数据与 371 格热力图、32 格健康轨
	dash := rt.GetAntigravityUsageDashboard(AGUsageDashboardQuery{Preset: "weeklyQuota", AccountEmail: "ultra@example.com"})
	if dash.TotalRequests != 11 || len(dash.Series) != 32 || len(dash.Heatmap) != 371 || len(dash.Models) != 1 {
		t.Fatalf("unexpected dashboard shape: reqs=%d series=%d heat=%d models=%d", dash.TotalRequests, len(dash.Series), len(dash.Heatmap), len(dash.Models))
	}

	// 验证缓存异常检测与分页查询
	evPage := rt.GetAntigravityUsageEvents(AGUsageEventsQuery{AccountEmail: "ultra@example.com", Status: "cache-drop"})
	if evPage.Total != 1 || evPage.Items[0].ID != "req-anomaly" || evPage.Items[0].CacheAnomaly == nil || evPage.Items[0].CacheAnomaly.Kind != "cleared" {
		b, _ := json.Marshal(evPage)
		t.Fatalf("expected 1 cleared cache anomaly, got %s", string(b))
	}
}

