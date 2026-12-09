package antigravity

import (
	"context"
	"database/sql"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/usage"
	"mote/backend/internal/core/process"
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

	sc := newConvDBScanner("", "", true)
	defer sc.CloseAllROConns()
	_, _, cur, _, _, ok := sc.readConversationDBIncremental(dbPath, "conv-bench", nil)
	if !ok || cur == nil {
		b.Fatalf("failed to warm incremental cursor")
	}

	b.Run("Incremental_WhereIdxGt", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _, _, _, _, ok := sc.readConversationDBIncremental(dbPath, "conv-bench", cur)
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

func TestAntigravityB1LastReconcileKeyAndB2FloorClampUrgent(t *testing.T) {
	p, _, _ := newTestAntigravityPlugin(t)
	ctx := context.Background()
	_ = p.svc.Store.SavePlatformSettings(ctx, hostenv.MustMarshalJSON(Settings{
		AutoSwitch: AutoSwitchConfig{
			AutoSwitchEnabled: true,
			ClaudeEnabled:     true,
			ClaudeThreshold:   15,
			GeminiEnabled:     true,
			GeminiThreshold:   15,
			ScopeMode:         "all",
		},
	}))
	nowMs := time.Now().UnixMilli()
	remRemote := 0.30
	remProj := 0.01
	remotePct := 30

	// 1. 修复 B2：FloorClampPct=1% 钳制后 Percentage=1（非 0），但 FloorClamped=true 且 rawPct=0%，必须置 Urgent=true！
	acc := spi.StoredAccount{
		ID: "ag_acc_1", Platform: PlatformID, Identity: "user1@gmail.com",
		Quota: hostenv.MustMarshalJSON(Quota{
			SubscriptionTier: "PRO",
			UpdatedAt:        nowMs - 60_000,
			Buckets: []QuotaBucket{
				{
					Key: "claude:5h", Group: "claude", Period: "5h", Label: "Claude · 5h",
					Percentage: 1, RemainingFraction: &remProj,
					RemotePercentage: &remotePct, RemoteFraction: &remRemote,
					Live: &spi.LiveQuotaWindowMeta{
						Projected:        true,
						AnchorPercentage: 30,
						AnchorFraction:   0.30,
						AnchorAtMs:       nowMs - 60_000,
						EstimatedDropPct: 30.5,
						FloorClamped:     true,
						BudgetUsd:        15,
						BudgetConfidence: "high",
					},
				},
			},
		}),
	}
	// 2. 修复 B1：使用与 live_quota.go 相同的 acc.ID+"::"+b.Key 写入 >2% 对账漂移 -> 必须阻止 HighConfidenceDirect！
	p.setReconcile(acc.ID+"::claude:5h", usage.LiveReconcileRecord{
		AtMs: nowMs - 10_000, CorrectionDeltaPct: 4.5, Kind: "aligned",
	})
	pre := p.InspectPreGuardState(ctx, acc, nowMs)
	if !pre.Needed || !pre.Urgent {
		t.Fatalf("expected FloorClamped rawPct<=0 to set Needed=true & Urgent=true, got %+v", pre)
	}
	if pre.HighConfidenceDirect {
		t.Fatalf("expected drift 4.5%% on acc.ID::bucket key to block HighConfidenceDirect, got %+v", pre)
	}

	// 将漂移修正到 <= 2% 后，HighConfidenceDirect 放行。
	p.setReconcile(acc.ID+"::claude:5h", usage.LiveReconcileRecord{
		AtMs: nowMs - 5_000, CorrectionDeltaPct: 0.8, Kind: "aligned",
	})
	pre2 := p.InspectPreGuardState(ctx, acc, nowMs)
	if !pre2.HighConfidenceDirect {
		t.Fatalf("expected low drift 0.8%% to allow HighConfidenceDirect, got %+v", pre2)
	}
}

func TestAntigravityB3ClaudePoolPriorAndFastVerifyHTTP2(t *testing.T) {
	if got := priorTierBudgetUsd("PRO", "5h", "claude"); got != 15 {
		t.Fatalf("expected PRO claude 5h prior=$15, got $%.2f", got)
	}
	if got := priorTierBudgetUsd("PRO", "weekly", "claude"); got != 60 {
		t.Fatalf("expected PRO claude weekly prior=$60, got $%.2f", got)
	}
	if got := priorTierBudgetUsd("PRO", "5h", "gemini"); got != 30 {
		t.Fatalf("expected PRO gemini 5h prior=$30, got $%.2f", got)
	}

	p, _, _ := newTestAntigravityPlugin(t)
	ctx := context.Background()

	var httpCalls atomic.Int32
	var cliCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1internal:retrieveUserQuotaSummary" {
			httpCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"groups":[{"buckets":[{"bucketId":"3p-5h","window":"5h","remainingFraction":0.42,"resetTime":"2099-01-01T00:00:00Z"}]}]}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	p.DailyURL = srv.URL
	p.AgyBinaryOverride = "mock-agy"
	p.AgyRunner = func(_ context.Context, _ string, args []string, workDir string, _ []string, _ []string) (process.CaptureResult, error) {
		cliCalls.Add(1)
		if len(args) > 0 && args[0] == "--version" {
			return process.CaptureResult{Stdout: []byte("agy 1.5.22\n"), ExitCode: 0}, nil
		}
		return process.CaptureResult{ExitCode: 1, Stderr: []byte("cli should not be called in non-strict fast verify")}, nil
	}

	acc := spi.StoredAccount{
		ID: "ag_http2", Platform: PlatformID, Identity: "fast@gmail.com",
		CredentialsSealed: p.sealCredentials(Credentials{AccessToken: "ya29.valid", RefreshToken: "1//ref"}),
		Payload:           hostenv.MustMarshalJSON(Payload{TokenExpirySec: time.Now().Unix() + 3600}),
		Quota:             hostenv.MustMarshalJSON(Quota{SubscriptionTier: "PRO", UpdatedAt: time.Now().UnixMilli() - 60_000}),
	}

	// 1. 默认未开 StrictCLIMode：WithAutoVerifyRefresh 必须直连 HTTP/2 retrieveUserQuotaSummary，零 agy CLI 调用！
	mut, err := p.RefreshAccount(spi.WithAutoVerifyRefresh(ctx), acc, false)
	if err != nil {
		t.Fatalf("fast HTTP/2 autoVerify failed: %v", err)
	}
	if httpCalls.Load() != 1 || cliCalls.Load() != 0 {
		t.Fatalf("expected 1 HTTP/2 call & 0 CLI calls, got http=%d cli=%d", httpCalls.Load(), cliCalls.Load())
	}
	gotQ, ok := hostenv.UnmarshalJSON[Quota](mut.Quota)
	if !ok || len(gotQ.Buckets) != 1 || gotQ.Buckets[0].Percentage != 42 || gotQ.SubscriptionTier != "PRO" {
		t.Fatalf("unexpected fast HTTP/2 quota result: %+v", gotQ)
	}

	// 2. 开启 StrictCLIMode 后：WithAutoVerifyRefresh 必须跳过 HTTP/2 直连，严格走 agy CLI！
	_ = p.svc.Store.SavePlatformSettings(ctx, hostenv.MustMarshalJSON(Settings{StrictCLIMode: true}))
	_, _ = p.RefreshAccount(spi.WithAutoVerifyRefresh(ctx), acc, false)
	if httpCalls.Load() != 1 || cliCalls.Load() == 0 {
		t.Fatalf("expected StrictCLIMode to bypass HTTP/2 and invoke agy CLI, got http=%d cli=%d", httpCalls.Load(), cliCalls.Load())
	}
}

func TestAntigravityStepsStatusAndErrorDetailsSniffing(t *testing.T) {
	p, _, root := newTestAntigravityPlugin(t)
	dbPath := filepath.Join(root, ".gemini", "antigravity", "conversations", "conv-status-1.db")
	if err := osMkdirParent(dbPath); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	_, _ = db.Exec(`CREATE TABLE steps (idx INTEGER PRIMARY KEY, status INTEGER, metadata BLOB, error_details TEXT);`)
	_, _ = db.Exec(`CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB);`)
	_, _ = db.Exec(`INSERT INTO steps (idx, status, metadata, error_details) VALUES (0, 2, X'', '')`)

	nowMs := time.Now().UnixMilli()
	sig1 := p.OnLocalActivity(context.Background(), []string{dbPath}, nowMs)
	if !sig1.TurnInProgress || sig1.TurnCompleted {
		t.Fatalf("expected status=2 (RUNNING) -> TurnInProgress=true, got %+v", sig1)
	}

	// 单步完成 (status: 2 -> 3) -> 黄金单步切点信号！
	_, _ = db.Exec(`UPDATE steps SET status = 3 WHERE idx = 0`)
	sig2 := p.OnLocalActivity(context.Background(), []string{dbPath}, nowMs+500)
	if sig2.TurnInProgress || !sig2.TurnCompleted {
		t.Fatalf("expected status 2->3 -> TurnCompleted=true, got %+v", sig2)
	}

	// error_details 写入 RESOURCE_EXHAUSTED -> 即使未写 gen_metadata 也立刻捕获 RateLimitHit！
	_, _ = db.Exec(`INSERT INTO steps (idx, status, metadata, error_details) VALUES (1, 4, X'', 'HTTP 429 RESOURCE_EXHAUSTED')`)
	sig3 := p.OnLocalActivity(context.Background(), []string{dbPath}, nowMs+1000)
	if !sig3.RateLimitHit {
		t.Fatalf("expected steps.error_details 429 to set RateLimitHit=true, got %+v", sig3)
	}

	// 再次触发同一 .db 变更（如客户端重启后重新打开/checkpoint WAL）且无新增报错：绝不能重复发射 RateLimitHit！
	sig4 := p.OnLocalActivity(context.Background(), []string{dbPath}, nowMs+2000)
	if sig4.RateLimitHit {
		t.Fatalf("expected repeated touch on unchanged lastStepIdx error NOT to re-emit RateLimitHit, got %+v", sig4)
	}
}

func TestAntigravityCandidateHysteresisAndLiveProjectedFilter(t *testing.T) {
	p, _, _ := newTestAntigravityPlugin(t)
	ctx := context.Background()
	_ = p.svc.Store.SavePlatformSettings(ctx, hostenv.MustMarshalJSON(Settings{
		AutoSwitch: AutoSwitchConfig{
			AutoSwitchEnabled: true,
			ClaudeEnabled:     true,
			ClaudeThreshold:   15,
			GeminiEnabled:     true,
			GeminiThreshold:   15,
			ScopeMode:         "all",
		},
	}))
	nowMs := time.Now().UnixMilli()
	remote30 := 30
	active := spi.StoredAccount{
		ID: "ag_active", Platform: PlatformID, Identity: "active@gmail.com",
		Quota: hostenv.MustMarshalJSON(Quota{
			Buckets: []QuotaBucket{
				{Key: "gemini:weekly", Group: "gemini", Period: "weekly", Percentage: 10},
				{Key: "claude:5h", Group: "claude", Period: "5h", Percentage: 80},
			},
		}),
	}
	edgeCand := spi.StoredAccount{
		ID: "ag_edge", Platform: PlatformID, Identity: "edge@gmail.com", Priority: 0,
		Quota: hostenv.MustMarshalJSON(Quota{
			Buckets: []QuotaBucket{
				{Key: "gemini:weekly", Group: "gemini", Period: "weekly", Percentage: 16},
				{Key: "claude:5h", Group: "claude", Period: "5h", Percentage: 100},
			},
		}),
	}
	liveDepletedCand := spi.StoredAccount{
		ID: "ag_live_low", Platform: PlatformID, Identity: "livelow@gmail.com", Priority: 0,
		Quota: hostenv.MustMarshalJSON(Quota{
			Buckets: []QuotaBucket{
				{
					Key: "gemini:weekly", Group: "gemini", Period: "weekly",
					Percentage: 14, RemotePercentage: &remote30,
					Live: &spi.LiveQuotaWindowMeta{Projected: true, AnchorPercentage: 30},
				},
				{Key: "claude:5h", Group: "claude", Period: "5h", Percentage: 100},
			},
		}),
	}
	healthyCand := spi.StoredAccount{
		ID: "ag_healthy", Platform: PlatformID, Identity: "healthy@gmail.com", Priority: 5,
		Quota: hostenv.MustMarshalJSON(Quota{
			Buckets: []QuotaBucket{
				{Key: "gemini:weekly", Group: "gemini", Period: "weekly", Percentage: 65},
				{Key: "claude:5h", Group: "claude", Period: "5h", Percentage: 80},
			},
		}),
	}
	insp := p.InspectAutoGuard(ctx, []spi.StoredAccount{active, edgeCand, liveDepletedCand, healthyCand}, "ag_active", nowMs)
	if !insp.Decision.ShouldSwitch || insp.Decision.CandidateID != "ag_healthy" {
		t.Fatalf("expected only ag_healthy selected (skipping razor-edge 16%% and live-depleted 14%%), got decision=%+v ranked=%+v skipped=%+v", insp.Decision, insp.RankedCandidates, insp.Skipped)
	}
	if len(insp.RankedCandidates) != 1 {
		t.Fatalf("expected exactly 1 safe candidate, got %+v", insp.RankedCandidates)
	}
}

func TestAntigravityColdStartIgnoresStaleHistorical429(t *testing.T) {
	p, _, root := newTestAntigravityPlugin(t)
	dbPath := filepath.Join(root, ".gemini", "antigravity", "conversations", "conv-cold-429.db")
	if err := osMkdirParent(dbPath); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	_, _ = db.Exec(`CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB);`)
	_, _ = db.Exec(`CREATE TABLE steps (idx INTEGER PRIMARY KEY, status INTEGER, metadata BLOB, error_details TEXT);`)
	pb429 := makeFakeGenMetadataPB("claude-sonnet-4-6", "req-old-429", "HTTP 429 RESOURCE_EXHAUSTED", 500, 0)
	_, _ = db.Exec(`INSERT INTO gen_metadata (idx, data) VALUES (0, ?)`, pb429)
	_, _ = db.Exec(`INSERT INTO steps (idx, status, metadata, error_details) VALUES (0, 4, X'', 'HTTP 429 RESOURCE_EXHAUSTED')`)

	nowMs := time.Now().UnixMilli()
	sigCold := p.OnLocalActivity(context.Background(), []string{dbPath}, nowMs)
	if sigCold.RateLimitHit {
		t.Fatalf("expected cold-start baseline on historical 429 DB NOT to fire RateLimitHit, got %+v", sigCold)
	}
	// 再次触摸旧库仍不得误报
	sigAgain := p.OnLocalActivity(context.Background(), []string{dbPath}, nowMs+1000)
	if sigAgain.RateLimitHit {
		t.Fatalf("expected subsequent touch on unchanged historical 429 step NOT to fire RateLimitHit, got %+v", sigAgain)
	}
}

func TestAntigravityVerifyNativeRestartResumeRunningVsIdle(t *testing.T) {
	p, _, root := newTestAntigravityPlugin(t)
	sumPath := filepath.Join(root, ".gemini", "antigravity", "conversation_summaries.db")
	if err := osMkdirParent(sumPath); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(sumPath))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	_, _ = db.Exec(`CREATE TABLE conversation_summaries (conversation_id TEXT PRIMARY KEY, status TEXT, step_count INTEGER, not_fully_idle INTEGER, killed INTEGER);`)
	_, _ = db.Exec(`INSERT INTO conversation_summaries VALUES ('conv-running', 'CASCADE_RUN_STATUS_RUNNING', 18, 1, 0)`)
	_, _ = db.Exec(`INSERT INTO conversation_summaries VALUES ('conv-idle', 'CASCADE_RUN_STATUS_IDLE', 12, 0, 0)`)

	resumed, idle, detail := p.verifyNativeRestartResume(context.Background(), &spi.TaskResumeContext{
		SessionID:    "conv-running",
		LastProgress: "step=15|status=CASCADE_RUN_STATUS_RUNNING",
	}, 600*time.Millisecond)
	if !resumed || idle {
		t.Fatalf("expected RUNNING conversation to confirm native resume, got resumed=%v idle=%v detail=%q", resumed, idle, detail)
	}

	resumed2, idle2, detail2 := p.verifyNativeRestartResume(context.Background(), &spi.TaskResumeContext{
		SessionID:    "conv-idle",
		LastProgress: "step=12|status=CASCADE_RUN_STATUS_RUNNING",
	}, 200*time.Millisecond)
	if resumed2 || !idle2 {
		t.Fatalf("expected IDLE conversation to report resumed=false & observedIdle=true (no fake success!), got resumed=%v idle=%v detail=%q", resumed2, idle2, detail2)
	}
}
