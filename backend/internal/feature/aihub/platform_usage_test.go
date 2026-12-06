package aihub

import (
	"database/sql"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/feature/aihub/usage"
	_ "modernc.org/sqlite"
)

func newIsolatedUsageRuntime(t *testing.T) (*Runtime, string) {
	t.Helper()
	homeDir := t.TempDir()
	dataDir := t.TempDir()
	t.Setenv("CODEX_HOME", filepath.Join(homeDir, ".codex"))
	rt := NewRuntimeWithHome(foundation.AppPaths{DataDir: dataDir}, homeDir, nil, nil, nil, nil)
	rt.appDataDir = filepath.Join(homeDir, "AppData", "Roaming")
	t.Cleanup(func() {
		rt.Shutdown(t.Context())
	})
	return rt, homeDir
}

func TestPlatformUsage_CodexJSONLAndCalibration(t *testing.T) {
	rt, homeDir := newIsolatedUsageRuntime(t)
	nowMs := time.Now().UnixMilli()
	reset5h := nowMs + 3*3600*1000
	reset7d := nowMs + 5*24*3600*1000

	rt.repo.Lock()
	rt.repo.StateLocked().CodexAccounts = []storedCodexAccount{
		{
			ID:       "cx-plus",
			Email:    "dev@codex.test",
			PlanType: "PLUS",
			AuthMode: "oauth",
			Quota: &CodexQuota{
				HourlyPresent:    true,
				HourlyPercentage: 90,
				HourlyResetAt:    reset5h,
				WeeklyPresent:    true,
				WeeklyPercentage: 95,
				WeeklyResetAt:    reset7d,
				UpdatedAt:        nowMs,
			},
		},
		{
			ID:          "cx-key",
			DisplayName: "OpenAI-Key",
			AuthMode:    "apikey",
		},
	}
	rt.repo.StateLocked().ActiveAccountIDs[PlatformCodex] = "cx-plus"
	rt.repo.Unlock()
	rt.usageEngine.RecordPlatformTimeline(PlatformCodex, "dev@codex.test", nowMs-3600_000, 2)

	// 写入 Codex rollout JSONL：包含累计 token_count、重复快照（须跳过）、缺省 last_token_usage 的差分、以及 turn_aborted 错误
	sessDir := filepath.Join(homeDir, ".codex", "sessions", "2026", "12", "06")
	if err := os.MkdirAll(sessDir, 0o700); err != nil {
		t.Fatal(err)
	}
	t1 := time.UnixMilli(nowMs - 120_000).UTC().Format(time.RFC3339Nano)
	t2 := time.UnixMilli(nowMs - 60_000).UTC().Format(time.RFC3339Nano)
	t3 := time.UnixMilli(nowMs - 30_000).UTC().Format(time.RFC3339Nano)
	lines := []string{
		`{"timestamp":"` + t1 + `","type":"session_meta","payload":{"id":"sess-1","cwd":"D:/Develop/demo","source":"cli"}}`,
		`{"timestamp":"` + t1 + `","type":"turn_context","payload":{"model":"gpt-5.3-codex"}}`,
		// Turn 1: input=100000 (含 cached=80000 -> uncached=20000), output=5000
		`{"timestamp":"` + t1 + `","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":100000,"cached_input_tokens":80000,"output_tokens":5000},"last_token_usage":{"input_tokens":100000,"cached_input_tokens":80000,"output_tokens":5000}}}}`,
		// 重复累计快照（应忽略，不重复计费）
		`{"timestamp":"` + t1 + `","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":100000,"cached_input_tokens":80000,"output_tokens":5000}}}}`,
		// Turn 2: 无 last_token_usage，仅 total_token_usage 增量 (+200000 input 含 +180000 cached -> +20000 uncached, +10000 output)
		`{"timestamp":"` + t2 + `","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":300000,"cached_input_tokens":260000,"output_tokens":15000}}}}`,
		// Turn 3: 错误事件
		`{"timestamp":"` + t3 + `","type":"event_msg","payload":{"type":"turn_aborted","reason":"rate_limit_exceeded"}}`,
	}
	if err := os.WriteFile(filepath.Join(sessDir, "rollout-2026-12-06-abc.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	res := rt.GetPlatformUsageSummaries(PlatformCodex, true)
	if res.Platform != PlatformCodex || res.Capabilities.Mode != "token_full" {
		t.Fatalf("unexpected codex capabilities: %+v", res.Capabilities)
	}
	sum, ok := res.Summaries["cx-plus"]
	if !ok {
		t.Fatalf("missing summary for cx-plus: %+v", res.Summaries)
	}
	// 2 次 token 事件 + 1 次错误事件 = 3；未缓存输入 40,000 + 缓存 260,000 + 输出 15,000 = 315,000（不能把 cached 重复加进 input！）
	if sum.InputTokens != 40_000 || sum.CacheReadTokens != 260_000 || sum.OutputTokens != 15_000 {
		t.Fatalf("codex cache un-nesting/diff wrong: in=%d cache=%d out=%d", sum.InputTokens, sum.CacheReadTokens, sum.OutputTokens)
	}
	if sum.TotalTokens != 315_000 || sum.ErrorCount != 1 {
		t.Fatalf("codex totals wrong: total=%d err=%d", sum.TotalTokens, sum.ErrorCount)
	}
	if sum.CacheHitPercent == nil || math.Abs(*sum.CacheHitPercent-86.7) > 0.2 {
		t.Fatalf("expected ~86.7%% cache hit, got %v", sum.CacheHitPercent)
	}
	if sum.MetricMode != "usd_budget" || sum.PredictedWeeklyUsd <= 0 {
		t.Fatalf("expected usd_budget with positive prediction, got %+v", sum)
	}

	// API Key 账号仅展示已消耗费用（不虚构周限额）
	keySum, ok := res.Summaries["cx-key"]
	if !ok || keySum.MetricMode != "usd_spent_only" || keySum.PredictedWeeklyUsd != 0 {
		t.Fatalf("expected apikey usd_spent_only mode, got %+v", keySum)
	}

	// 仪表盘与错误事件分页查询验证
	dash := rt.GetPlatformUsageDashboard(PlatformUsageDashboardQuery{
		Platform: PlatformCodex,
		Preset:   "weeklyQuota",
	})
	if dash.TotalRequests != 3 || dash.ErrorCount != 1 || len(dash.BucketEstimates) == 0 {
		t.Fatalf("unexpected codex dashboard: req=%d err=%d buckets=%d", dash.TotalRequests, dash.ErrorCount, len(dash.BucketEstimates))
	}
	errPage := rt.GetPlatformUsageEvents(PlatformUsageEventsQuery{
		Platform:   PlatformCodex,
		ErrorsOnly: true,
	})
	if errPage.Total != 1 || len(errPage.Items) != 1 || !strings.Contains(errPage.Items[0].Error, "rate_limit_exceeded") {
		t.Fatalf("unexpected codex error page: %+v", errPage)
	}
}

func TestPlatformUsage_TraeCloudSyncAndArchive(t *testing.T) {
	rt, _ := newIsolatedUsageRuntime(t)
	nowMs := time.Now().UnixMilli()
	nowSec := nowMs / 1000

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != usage.TraeUsageSessionPath {
			http.NotFound(w, r)
			return
		}
		hits.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"total": 1,
			"user_usage_group_by_sessions": []map[string]any{
				{
					"session_id":   "trae-sess-1",
					"model_name":   "claude-sonnet-4",
					"usage_time":   nowSec - 120,
					"cost_money":   0.42,
					"amount_float": 2.5,
					"extra_info": map[string]any{
						"input_token":      50000,
						"cache_read_token": 40000,
						"output_token":     2000,
					},
				},
			},
		})
	}))
	defer srv.Close()

	rt.providers.Trae.GlobalAPIBase = srv.URL
	rt.httpClient = srv.Client()

	sealedTok, err := rt.sealSecret("jwt-trae-token")
	if err != nil {
		t.Fatal(err)
	}
	rt.repo.Lock()
	rt.repo.StateLocked().TraeAccounts = []storedTraeAccount{
		{
			ID:                "trae-g1",
			Variant:           TraeVariantGlobal,
			Email:             "user@trae.test",
			AccessTokenSealed: sealedTok,
			Quota: &TraeQuota{
				UsageModel:       "usd",
				PlanLabel:        "PRO",
				HasUsage:         true,
				SpentUSD:         1.50,
				TotalUSD:         10.0,
				RemainingPercent: 85,
				ResetAt:          nowMs + 15*24*3600*1000,
				UpdatedAt:        nowMs,
			},
		},
	}
	rt.repo.Unlock()

	// 未强制同步时零网络请求（cloud_unfetched）
	idle := rt.GetPlatformUsageSummaries(PlatformTrae, false)
	if hits.Load() != 0 {
		t.Fatalf("expected 0 cloud hits when forceScan=false, got %d", hits.Load())
	}
	if idle.Summaries["trae-g1"].SyncStatus != "cloud_unfetched" {
		t.Fatalf("expected cloud_unfetched before sync, got %+v", idle.Summaries["trae-g1"])
	}

	// 手动触发同步拉取云端明细并落盘
	synced := rt.TriggerPlatformUsageScan(t.Context(), PlatformTrae, "")
	if hits.Load() != 1 {
		t.Fatalf("expected 1 cloud hit on manual sync, got %d", hits.Load())
	}
	sum := synced.Summaries["trae-g1"]
	if sum.SyncStatus != "ready" || sum.InputTokens != 10_000 || sum.CacheReadTokens != 40_000 || sum.OutputTokens != 2_000 {
		t.Fatalf("trae sync token un-nesting wrong: %+v", sum)
	}
	if sum.PredictionSource != "official" || sum.OfficialLimitUsd == nil || math.Abs(*sum.OfficialLimitUsd-10.0) > 0.01 {
		t.Fatalf("expected official $10 limit for Trae Global USD, got %+v", sum)
	}
	if math.Abs(sum.CostUsd-0.42) > 0.01 {
		t.Fatalf("expected $0.42 cloud cost, got %v", sum.CostUsd)
	}
}

func TestPlatformUsage_QoderSQLiteAndChannelIsolation(t *testing.T) {
	rt, homeDir := newIsolatedUsageRuntime(t)
	nowMs := time.Now().UnixMilli()

	rt.repo.Lock()
	rt.repo.StateLocked().QoderAccounts = []storedQoderAccount{
		{
			ID:      "qd-cn",
			Channel: QoderChannelCN,
			Email:   "cn@qoder.test",
			Quota: &QoderQuota{
				HasUsage:         true,
				PlanTag:          "PRO",
				RemainingPercent: 80,
				UserQuota:        QoderQuotaBucket{Present: true, Total: 1000, Used: 200, Remaining: 800},
				ExpiresAt:        nowMs + 10*24*3600*1000,
			},
		},
		{
			ID:      "qd-global",
			Channel: QoderChannelGlobal,
			Email:   "global@qoder.test",
			Quota: &QoderQuota{
				HasUsage:         true,
				PlanTag:          "FREE",
				RemainingPercent: 100,
				UserQuota:        QoderQuotaBucket{Present: true, Total: 100, Used: 0, Remaining: 100},
			},
		},
	}
	rt.repo.Unlock()
	rt.usageEngine.RecordPlatformTimeline(QoderChannelCN, "cn@qoder.test", nowMs-3600_000, 1)
	rt.usageEngine.RecordPlatformTimeline(QoderChannelGlobal, "global@qoder.test", nowMs-3600_000, 1)

	// 创建 QoderCN 只读 local.db（含 chat_message.token_info 与敏感正文，验证绝不修改 DB 且隔离渠道）
	cnDBPath := filepath.Join(rt.appDataDir, "QoderCN", "SharedClientCache", "cache", "db", "local.db")
	if err := os.MkdirAll(filepath.Dir(cnDBPath), 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", cnDBPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE chat_message (
		id TEXT PRIMARY KEY,
		session_id TEXT,
		model_info TEXT,
		token_info TEXT,
		gmt_create INTEGER,
		content TEXT
	)`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO chat_message (id, session_id, model_info, token_info, gmt_create, content) VALUES (?, ?, ?, ?, ?, ?)`,
		"msg-1", "sess-cn", `{"model":"qwen3-coder-plus"}`, `{"prompt_tokens":20000,"cached_tokens":16000,"completion_tokens":1000}`, nowMs-60_000, "SECRET_USER_PROMPT")
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	// 同时写入 Global CLI JSONL
	globalCLIDir := filepath.Join(homeDir, ".qoder", "projects", "demo-global")
	if err := os.MkdirAll(globalCLIDir, 0o700); err != nil {
		t.Fatal(err)
	}
	jsonlLine := `{"id":"cli-1","timestamp":` + jsonNumberStr(nowMs-30_000) + `,"model":"claude-sonnet-4","usage":{"input_tokens":3000,"cache_read_input_tokens":7000,"output_tokens":500}}`
	if err := os.WriteFile(filepath.Join(globalCLIDir, "session.jsonl"), []byte(jsonlLine+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	res := rt.GetPlatformUsageSummaries(PlatformQoder, true)
	cnSum := res.Summaries["qd-cn"]
	glSum := res.Summaries["qd-global"]
	if cnSum.InputTokens != 4_000 || cnSum.CacheReadTokens != 16_000 || cnSum.OutputTokens != 1_000 {
		t.Fatalf("QoderCN local.db parse wrong: %+v", cnSum)
	}
	if glSum.InputTokens != 3_000 || glSum.CacheReadTokens != 7_000 || glSum.OutputTokens != 500 {
		t.Fatalf("Qoder Global CLI parse wrong or channel bleed: %+v", glSum)
	}
}

func TestPlatformUsage_CursorThreeWayFallbackAndDegrade(t *testing.T) {
	rt, _ := newIsolatedUsageRuntime(t)
	nowMs := time.Now().UnixMilli()

	mode := "csv_fallback"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch mode {
		case "csv_fallback":
			switch r.URL.Path {
			case "/api/dashboard/v2/query-billing-items":
				http.Error(w, "not found", http.StatusNotFound)
			case "/api/dashboard/get-filtered-usage-events":
				http.Error(w, "forbidden", http.StatusForbidden)
			case "/api/dashboard/export-usage-events-csv":
				w.Header().Set("Content-Type", "text/csv")
				ts := time.UnixMilli(nowMs - 120_000).UTC().Format(time.RFC3339)
				_, _ = w.Write([]byte("Date,Kind,Model,Input (w/ Cache Write),Input (w/o Cache Write),Cache Read,Output Tokens,Cost\n"))
				_, _ = w.Write([]byte(ts + ",Included,claude-4-sonnet,1000,4000,45000,2000,$0.18\n"))
			default:
				http.NotFound(w, r)
			}
		case "cf_blocked":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<!DOCTYPE html><html><title>Just a moment...</title></html>"))
		}
	}))
	defer srv.Close()

	rt.providers.Cursor.WebBaseURL = srv.URL
	rt.httpClient = srv.Client()

	// 构造满足 cursorSessionCookieHeader 格式的 JWT (sub=auth0|user_123)
	fakeJWT := "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJhdXRoMHx1c2VyXzEyMyJ9.sig"
	sealedTok, err := rt.sealSecret(fakeJWT)
	if err != nil {
		t.Fatal(err)
	}
	planUsed := int64(450)
	planLimit := int64(2000)
	rt.repo.Lock()
	rt.repo.StateLocked().CursorAccounts = []storedCursorAccount{
		{
			ID:                "cur-pro",
			Email:             "pro@cursor.test",
			MembershipType:    "pro",
			AccessTokenSealed: sealedTok,
			Quota: &CursorQuota{
				HasUsage:         true,
				PlanBadge:        "PRO",
				PlanUsedCents:    &planUsed,
				PlanLimitCents:   &planLimit,
				RemainingPercent: 78,
				AllowancePeriod:  "monthly",
				AllowanceResetAt: nowMs + 20*24*3600*1000,
			},
		},
	}
	rt.repo.Unlock()

	// 路线 1/2 失败 -> 路线 3 CSV 回退成功
	synced := rt.TriggerPlatformUsageScan(t.Context(), PlatformCursor, "")
	sum := synced.Summaries["cur-pro"]
	if sum.SyncStatus != "ready" || sum.InputTokens != 5_000 || sum.CacheReadTokens != 45_000 || sum.OutputTokens != 2_000 {
		t.Fatalf("cursor CSV fallback wrong: %+v", sum)
	}
	if sum.PredictionSource != "official" || sum.OfficialLimitUsd == nil || math.Abs(*sum.OfficialLimitUsd-20.0) > 0.01 {
		t.Fatalf("expected official $20 Cursor monthly budget, got %+v", sum)
	}

	// 验证 Cloudflare HTML 拦截时的诚实降级（新建独立 runtime 验证无缓存降级）
	rt2, _ := newIsolatedUsageRuntime(t)
	mode = "cf_blocked"
	rt2.providers.Cursor.WebBaseURL = srv.URL
	rt2.httpClient = srv.Client()
	sealedTok2, _ := rt2.sealSecret(fakeJWT)
	rt2.repo.Lock()
	rt2.repo.StateLocked().CursorAccounts = []storedCursorAccount{
		{
			ID:                "cur-cf",
			Email:             "cf@cursor.test",
			AccessTokenSealed: sealedTok2,
			Quota: &CursorQuota{
				HasUsage:       true,
				PlanBadge:      "PRO",
				PlanUsedCents:  &planUsed,
				PlanLimitCents: &planLimit,
			},
		},
	}
	rt2.repo.Unlock()
	degraded := rt2.TriggerPlatformUsageScan(t.Context(), PlatformCursor, "")
	cfSum := degraded.Summaries["cur-cf"]
	if cfSum.SyncStatus != "cloud_unavailable" || cfSum.OfficialLimitUsd == nil || math.Abs(*cfSum.OfficialLimitUsd-20.0) > 0.01 {
		t.Fatalf("expected cloud_unavailable with official fallback budget, got %+v", cfSum)
	}
}

func TestPlatformUsage_WorkBuddyHonestDegradeAndJSONLPlus429(t *testing.T) {
	rt, homeDir := newIsolatedUsageRuntime(t)
	nowMs := time.Now().UnixMilli()

	rt.repo.Lock()
	rt.repo.StateLocked().WorkBuddyAccounts = []storedWorkBuddyAccount{
		{
			ID:    "wb-1",
			Email: "user@wb.test",
			UID:   "uid-1",
			Quota: &WorkBuddyQuota{
				PlanBadge:    "PRO",
				HasTotalLeft: true,
				TotalLeft:    800,
				Groups: []WorkBuddyCreditGroup{
					{Kind: "pro", Label: "专业版积分", Left: 800, Total: 1000, RemainPct: 80},
				},
			},
		},
	}
	rt.repo.StateLocked().ActiveAccountIDs[PlatformWorkBuddy] = "wb-1"
	rt.repo.Unlock()
	rt.usageEngine.RecordPlatformTimeline(PlatformWorkBuddy, "user@wb.test", nowMs-3600_000, 1)

	// 场景 1：无本地 JSONL 日志时诚实降级为 no_local_logs，绝不伪造 Token
	emptyRes := rt.GetPlatformUsageSummaries(PlatformWorkBuddy, true)
	emptySum := emptyRes.Summaries["wb-1"]
	if emptySum.SyncStatus != "no_local_logs" || emptySum.TotalTokens != 0 || emptySum.CacheHitPercent != nil {
		t.Fatalf("expected honest no_local_logs fallback, got %+v", emptySum)
	}

	// 场景 2：写入 ~/.workbuddy/projects JSONL（Anthropic 互斥口径）+ 429 限流日志
	projDir := filepath.Join(homeDir, ".workbuddy", "projects", "demo")
	logDir := filepath.Join(homeDir, ".workbuddy", "logs")
	if err := os.MkdirAll(projDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		t.Fatal(err)
	}
	tsStr := time.UnixMilli(nowMs - 60_000).UTC().Format(time.RFC3339)
	wbJSONL := `{"id":"wb-msg-1","timestamp":"` + tsStr + `","message":{"model":"claude-sonnet-4-5","usage":{"input_tokens":1000,"cache_read_input_tokens":9000,"cache_creation_input_tokens":500,"output_tokens":400}}}`
	if err := os.WriteFile(filepath.Join(projDir, "conv.jsonl"), []byte(wbJSONL+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	logLine := tsStr + ` [WARN] model="claude-sonnet-4-5" HTTP 429 Too Many Requests: rate_limit_exceeded` + "\n"
	if err := os.WriteFile(filepath.Join(logDir, "workbuddy.log"), []byte(logLine), 0o600); err != nil {
		t.Fatal(err)
	}

	readyRes := rt.GetPlatformUsageSummaries(PlatformWorkBuddy, true)
	sum := readyRes.Summaries["wb-1"]
	// Anthropic 互斥口径：uncached = 1000 + 500 = 1500, cacheRead = 9000, output = 400
	if sum.SyncStatus != "ready" || sum.InputTokens != 1_500 || sum.CacheReadTokens != 9_000 || sum.OutputTokens != 400 {
		t.Fatalf("workbuddy JSONL parse wrong: %+v", sum)
	}
	if sum.ErrorCount != 1 {
		t.Fatalf("expected 1 rate-limit 429 error event, got %d", sum.ErrorCount)
	}
	errPage := rt.GetPlatformUsageEvents(PlatformUsageEventsQuery{
		Platform:   PlatformWorkBuddy,
		ErrorsOnly: true,
	})
	if errPage.Total != 1 || len(errPage.Items) != 1 {
		t.Fatalf("expected 1 workbuddy 429 error in events page, got %+v", errPage)
	}
}

func TestPlatformUsage_KiroCreditsLedgerHonestyAndPricing(t *testing.T) {
	rt, _ := newIsolatedUsageRuntime(t)
	nowMs := time.Now().UnixMilli()
	resetAt := nowMs + 12*24*3600*1000

	acc1 := storedKiroAccount{
		ID:    "kiro-1",
		Email: "dev@kiro.test",
		Quota: &KiroQuota{
			HasCredits:       true,
			PlanName:         "PRO",
			CreditsUsed:      12.5,
			CreditsTotal:     500,
			CreditsRemaining: 487.5,
			RemainingPercent: 98,
			UsageResetAt:     resetAt,
		},
	}
	rt.repo.Lock()
	rt.repo.StateLocked().KiroAccounts = []storedKiroAccount{acc1}
	rt.repo.Unlock()

	// 写入两次快照：12.5 -> 30.5（增量 +18.0）
	rt.usageEngine.KiroLedger.Observe(acc1.ID, acc1.Email, acc1.Quota, nowMs-24*3600*1000)
	acc2 := acc1
	acc2.Quota = &KiroQuota{
		HasCredits:       true,
		PlanName:         "PRO",
		CreditsUsed:      30.5,
		CreditsTotal:     500,
		CreditsRemaining: 469.5,
		RemainingPercent: 94,
		UsageResetAt:     resetAt,
	}
	rt.repo.Lock()
	rt.repo.StateLocked().KiroAccounts = []storedKiroAccount{acc2}
	rt.repo.Unlock()
	rt.usageEngine.KiroLedger.Observe(acc2.ID, acc2.Email, acc2.Quota, nowMs)

	res := rt.GetPlatformUsageSummaries(PlatformKiro, false)
	if res.Capabilities.Mode != "credits_snapshot" || res.Capabilities.HasCacheMetrics || res.Capabilities.LimitationNotice == "" {
		t.Fatalf("unexpected kiro capabilities: %+v", res.Capabilities)
	}
	sum := res.Summaries["kiro-1"]
	if sum.MetricMode != "credits_ledger" || sum.TotalTokens != 0 || sum.CacheHitPercent != nil {
		t.Fatalf("kiro must not fabricate tokens or cache metrics: %+v", sum)
	}
	if sum.CreditsUsed == nil || math.Abs(*sum.CreditsUsed-30.5) > 0.01 || sum.CreditsTotal == nil || math.Abs(*sum.CreditsTotal-500) > 0.01 {
		t.Fatalf("kiro credits mismatch: %+v", sum)
	}

	dash := rt.GetPlatformUsageDashboard(PlatformUsageDashboardQuery{
		Platform: PlatformKiro,
		Preset:   "all",
	})
	if len(dash.CreditsLedger) < 2 {
		t.Fatalf("expected >=2 kiro credits ledger entries, got %d", len(dash.CreditsLedger))
	}
	if math.Abs(dash.CreditsLedger[0].DeltaCredits-18.0) > 0.01 {
		t.Fatalf("expected latest delta +18.0 credits, got %+v", dash.CreditsLedger[0])
	}

	// 验证多厂商定价目录与 Antigravity 统一入口透传
	pricing := rt.GetPlatformUsagePricing(PlatformCodex)
	if len(pricing.Rates) == 0 {
		t.Fatal("expected non-empty multi-provider pricing table for codex")
	}
	agSum := rt.GetPlatformUsageSummaries(PlatformAntigravity, false)
	if agSum.Platform != PlatformAntigravity || agSum.Capabilities.Mode != "token_full" {
		t.Fatalf("unexpected antigravity delegation summary: %+v", agSum)
	}
}

func jsonNumberStr(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}
