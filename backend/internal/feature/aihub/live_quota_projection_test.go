package aihub

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/persistence"
)

func writeMockCodexSessionJSONL(t *testing.T, homeDir, name string, entries []struct {
	tsMs      int64
	model     string
	inTok     int64
	cachedTok int64
	outTok    int64
}) {
	t.Helper()
	sessDir := filepath.Join(homeDir, ".codex", "sessions", "2026", "12", "06")
	if err := os.MkdirAll(sessDir, 0o700); err != nil {
		t.Fatalf("mkdir codex sessions failed: %v", err)
	}
	var lines []byte
	meta, _ := json.Marshal(map[string]any{
		"type":      "session_meta",
		"timestamp": time.UnixMilli(entries[0].tsMs).UTC().Format(time.RFC3339Nano),
		"payload": map[string]any{
			"id":     name,
			"cwd":    "d:/workspace/demo",
			"source": "cli",
			"model":  entries[0].model,
		},
	})
	lines = append(lines, meta...)
	lines = append(lines, '\n')

	var cumIn, cumCached, cumOut int64
	for _, e := range entries {
		cumIn += e.inTok + e.cachedTok
		cumCached += e.cachedTok
		cumOut += e.outTok
		row, _ := json.Marshal(map[string]any{
			"type":      "event_msg",
			"timestamp": time.UnixMilli(e.tsMs).UTC().Format(time.RFC3339Nano),
			"payload": map[string]any{
				"type": "token_count",
				"info": map[string]any{
					"model": e.model,
					"last_token_usage": map[string]any{
						"input_tokens":        e.inTok + e.cachedTok,
						"cached_input_tokens": e.cachedTok,
						"output_tokens":       e.outTok,
						"total_tokens":        e.inTok + e.cachedTok + e.outTok,
					},
					"total_token_usage": map[string]any{
						"input_tokens":        cumIn,
						"cached_input_tokens": cumCached,
						"output_tokens":       cumOut,
						"total_tokens":        cumIn + cumOut,
					},
				},
			},
		})
		lines = append(lines, row...)
		lines = append(lines, '\n')
	}
	if err := os.WriteFile(filepath.Join(sessDir, name+".jsonl"), lines, 0o600); err != nil {
		t.Fatalf("write codex session jsonl failed: %v", err)
	}
}

func TestLiveQuotaProjection_AGAndCodexRealTimeAndNoDoubleDeductOnRestart(t *testing.T) {
	homeDir := t.TempDir()
	dataDir := t.TempDir()
	store, err := persistence.OpenStore(filepath.Join(dataDir, "mote.db"))
	if err != nil {
		t.Fatalf("open store failed: %v", err)
	}
	defer store.Close()

	rt := NewRuntimeWithHome(foundation.AppPaths{DataDir: dataDir}, homeDir, store, nil, nil, nil)
	nowMs := time.Now().UnixMilli()
	anchorMs := nowMs - 10*60*1000

	f5 := 0.80
	fW := 0.90
	c5 := 1.0
	rt.repo.Lock()
	rt.repo.StateLocked().Settings.LiveQuotaProjectionEnabled = true
	rt.repo.StateLocked().Settings.AntigravitySmartRefresh.Enabled = false // 关闭自动联网触发，验证纯本地实时推算独立运行
	rt.repo.StateLocked().AntigravityAccounts = []storedAntigravityAccount{
		{
			ID:              "ag-live-1",
			Email:           "pro@example.com",
			LastRefreshedAt: anchorMs,
			Quota: &AntigravityQuota{
				SubscriptionTier: "PRO", // 5h=$30, weekly=$120
				UpdatedAt:        anchorMs,
				Buckets: []AntigravityQuotaBucket{
					{Key: "gemini:5h", Group: "gemini", Period: "5h", Label: "Gemini · 5h", Percentage: 80, RemainingFraction: &f5, ResetAt: nowMs + 3*3600*1000},
					{Key: "gemini:weekly", Group: "gemini", Period: "weekly", Label: "Gemini · Weekly", Percentage: 90, RemainingFraction: &fW, ResetAt: nowMs + 5*24*3600*1000},
					{Key: "claude:5h", Group: "claude", Period: "5h", Label: "Claude · 5h", Percentage: 100, RemainingFraction: &c5, ResetAt: nowMs + 3*3600*1000},
				},
			},
		},
	}
	rt.repo.StateLocked().CodexAccounts = []storedCodexAccount{
		{
			ID:              "cdx-live-1",
			Email:           "plus@example.com",
			AuthMode:        "oauth",
			PlanType:        "PLUS", // 5h=$30, weekly=$120
			LastRefreshedAt: anchorMs,
			Quota: &CodexQuota{
				HourlyPresent:    true,
				HourlyPercentage: 85,
				HourlyResetAt:    nowMs + 3*3600*1000,
				WeeklyPresent:    true,
				WeeklyPercentage: 92,
				WeeklyResetAt:    nowMs + 5*24*3600*1000,
				UpdatedAt:        anchorMs,
			},
		},
	}
	rt.repo.StateLocked().ActiveAccountIDs[PlatformAntigravity] = "ag-live-1"
	rt.repo.StateLocked().ActiveAccountIDs[PlatformCodex] = "cdx-live-1"
	_ = rt.saveStateLocked(context.Background())
	rt.repo.Unlock()
	rt.usageEngine.RecordAGTimelineAccount("pro@example.com", anchorMs-60_000, 1)
	rt.usageEngine.RecordPlatformTimeline(PlatformCodex, "plus@example.com", anchorMs-60_000, 1)

	// 写入 AG Gemini $3.00 消费（PRO 5h=$30 -> -10%, weekly=$120 -> -2.5%；Claude 池 0 消费保持 100%）
	// Neon: 200K out * $15/M = $3.00
	dbPath := filepath.Join(homeDir, ".gemini", "antigravity", "conversations", "conv-live.db")
	writeMockConversationDB(t, dbPath, []struct {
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
		{genIdx: 0, stepIdx: 0, tsMs: anchorMs + 30_000, modelEnum: 1535, modelName: "Gemini 4 Neon (XHigh)", reqID: "live-1", outTok: 200_000},
	})

	// 写入 Codex gpt-5-codex 消费：200K out * $10/M + 800K in * $1.25/M = $2.00 + $1.00 = $3.00（PLUS 5h=$30 -> -10%, weekly=$120 -> -2.5%）
	writeMockCodexSessionJSONL(t, homeDir, "rollout-live-1", []struct {
		tsMs      int64
		model     string
		inTok     int64
		cachedTok int64
		outTok    int64
	}{
		{tsMs: anchorMs + 40_000, model: "gpt-5-codex", inTok: 800_000, outTok: 200_000},
	})

	agChg, cdxChg := rt.RefreshLiveQuotaProjections(nowMs, true)
	if !agChg || !cdxChg {
		t.Fatalf("expected both AG and Codex projections changed, got ag=%v codex=%v", agChg, cdxChg)
	}

	snap := rt.Snapshot()
	agQ := snap.AntigravityAccounts[0].Quota
	if agQ.Buckets[0].Percentage != 70 || agQ.Buckets[0].Live == nil || !agQ.Buckets[0].Live.Projected || agQ.Buckets[0].Live.AnchorPercentage != 80 {
		t.Fatalf("expected AG gemini:5h projected 80->70, got pct=%d live=%+v", agQ.Buckets[0].Percentage, agQ.Buckets[0].Live)
	}
	if agQ.Buckets[1].Percentage != 88 || agQ.Buckets[1].Live == nil || !agQ.Buckets[1].Live.Projected {
		t.Fatalf("expected AG gemini:weekly projected 90->88 (drop 2.5%%), got pct=%d live=%+v", agQ.Buckets[1].Percentage, agQ.Buckets[1].Live)
	}
	if agQ.Buckets[2].Percentage != 100 || (agQ.Buckets[2].Live != nil && agQ.Buckets[2].Live.Projected) {
		t.Fatalf("expected AG claude:5h untouched at 100%%, got pct=%d live=%+v", agQ.Buckets[2].Percentage, agQ.Buckets[2].Live)
	}

	cdxQ := snap.CodexAccounts[0].Quota
	if cdxQ.HourlyPercentage != 75 || cdxQ.HourlyLive == nil || !cdxQ.HourlyLive.Projected || cdxQ.HourlyLive.AnchorPercentage != 85 {
		t.Fatalf("expected Codex 5h projected 85->75, got pct=%d live=%+v", cdxQ.HourlyPercentage, cdxQ.HourlyLive)
	}
	if cdxQ.WeeklyPercentage != 90 || cdxQ.WeeklyLive == nil || !cdxQ.WeeklyLive.Projected {
		t.Fatalf("expected Codex weekly projected 92->90 (drop 2.5%%), got pct=%d live=%+v", cdxQ.WeeklyPercentage, cdxQ.WeeklyLive)
	}

	// 验证持久化权威源零污染
	authSnap := rt.snapshotAuthoritative()
	if authSnap.AntigravityAccounts[0].Quota.Buckets[0].Percentage != 80 || authSnap.CodexAccounts[0].Quota.HourlyPercentage != 85 {
		t.Fatalf("authoritative snapshot polluted: ag=%d codex=%d", authSnap.AntigravityAccounts[0].Quota.Buckets[0].Percentage, authSnap.CodexAccounts[0].Quota.HourlyPercentage)
	}

	// 验证关闭开关立即恢复权威基准
	off := false
	snapOff, err := rt.UpdateSettings(context.Background(), SettingsPatchInput{LiveQuotaProjectionEnabled: &off})
	if err != nil {
		t.Fatalf("UpdateSettings off failed: %v", err)
	}
	if snapOff.AntigravityAccounts[0].Quota.Buckets[0].Percentage != 80 || snapOff.CodexAccounts[0].Quota.HourlyPercentage != 85 {
		t.Fatalf("expected authoritative values when disabled, got ag=%d codex=%d", snapOff.AntigravityAccounts[0].Quota.Buckets[0].Percentage, snapOff.CodexAccounts[0].Quota.HourlyPercentage)
	}
	on := true
	_, _ = rt.UpdateSettings(context.Background(), SettingsPatchInput{LiveQuotaProjectionEnabled: &on})
	rt.Shutdown(context.Background())

	// 模拟程序重启重建 Runtime：不得重复扣减，结果与重启前完全一致
	rt2 := NewRuntimeWithHome(foundation.AppPaths{DataDir: dataDir}, homeDir, store, nil, nil, nil)
	defer rt2.Shutdown(context.Background())
	rt2.RefreshLiveQuotaProjections(nowMs, true)
	snap2 := rt2.Snapshot()
	if snap2.AntigravityAccounts[0].Quota.Buckets[0].Percentage != 70 || snap2.CodexAccounts[0].Quota.HourlyPercentage != 75 {
		t.Fatalf("expected identical projection after restart (no double deduct), got ag=%d codex=%d",
			snap2.AntigravityAccounts[0].Quota.Buckets[0].Percentage, snap2.CodexAccounts[0].Quota.HourlyPercentage)
	}
}

func TestLiveQuotaProjection_FloorClampAndCrossResetVirtualAnchor(t *testing.T) {
	nowMs := time.Now().UnixMilli()

	// 1. 远端非 0（4%）+ 本地扣减 10% => 必须安全封底至 1% 且 FloorClamped=true
	pct, frac, meta := projectWindowQuota(0.04, 4, nowMs-60_000, nowMs+3600_000, nowMs, 3.0, 2, 0, 30.0, "prior", "prior", nil, 1, true)
	if pct != 1 || frac != 0.01 || !meta.Projected || !meta.FloorClamped {
		t.Fatalf("expected 1%% floor clamp, got pct=%d frac=%.4f meta=%+v", pct, frac, meta)
	}

	// 2. 远端本就 0% => 保持 0% 且 FloorClamped=false
	pct0, frac0, meta0 := projectWindowQuota(0.0, 0, nowMs-60_000, nowMs+3600_000, nowMs, 3.0, 2, 0, 30.0, "prior", "prior", nil, 1, true)
	if pct0 != 0 || frac0 != 0 || meta0.FloorClamped {
		t.Fatalf("expected remote 0%% to remain 0%%, got pct=%d frac=%.4f meta=%+v", pct0, frac0, meta0)
	}

	// 3. 跨过 ResetAt 后新周期虚拟 100% 起点续算 + 任务栏/有效窗口不得拽回 100%
	resetAt := nowMs - 10*60*1000
	oldAnchorAt := resetAt - 3600*1000
	pctR, fracR, metaR := projectWindowQuota(0.15, 15, oldAnchorAt, resetAt, nowMs, 1.8, 3, 0, 30.0, "prior", "prior", nil, 1, true) // -6% -> 94%
	if pctR != 94 || !metaR.AnchorFromReset || !metaR.Projected || metaR.AnchorPercentage != 100 || math.Abs(fracR-0.94) > 1e-4 {
		t.Fatalf("expected cross-reset projection 100->94%%, got pct=%d frac=%.4f meta=%+v", pctR, fracR, metaR)
	}

	snap := HubSnapshot{
		ActiveAccountIDs: map[string]string{PlatformAntigravity: "ag-r", PlatformCodex: "cdx-r"},
		AntigravityAccounts: []AntigravityAccountRecord{{
			ID: "ag-r", Email: "reset@example.com",
			Quota: &AntigravityQuota{
				SubscriptionTier: "PRO",
				Buckets: []AntigravityQuotaBucket{{
					Key: "gemini:5h", Group: "gemini", Period: "5h", Label: "Gemini · 5h",
					Percentage: pctR, RemainingFraction: &fracR, ResetAt: resetAt, Live: &metaR,
				}},
			},
		}},
		CodexAccounts: []CodexAccountRecord{{
			ID: "cdx-r", Email: "reset@example.com", AuthMode: "oauth", PlanType: "PLUS",
			Quota: &CodexQuota{
				HourlyPresent: true, HourlyPercentage: pctR, HourlyResetAt: resetAt, HourlyLive: &metaR,
			},
		}},
	}
	tb := BuildTaskbarQuotaSnapshotFromHub(snap, nowMs)
	if len(tb.Platforms) != 2 || tb.Platforms[0].PrimaryPct != 94 || tb.Platforms[1].PrimaryPct != 94 {
		t.Fatalf("expected taskbar to preserve post-reset projected 94%%, got %+v", tb.Platforms)
	}
}

func TestLiveQuotaProjection_CrossDeviceRemoteGapAndAntiPollution(t *testing.T) {
	homeDir := t.TempDir()
	dataDir := t.TempDir()
	rt := NewRuntimeWithHome(foundation.AppPaths{DataDir: dataDir}, homeDir, nil, nil, nil, nil)
	defer rt.Shutdown(t.Context())

	nowMs := time.Now().UnixMilli()
	anchorMs := nowMs - 20*60*1000
	resetMs := nowMs + 4*3600*1000

	// 预置已稳定校准的 EWMA 记忆（$120）
	rt.usageEngine.SetAGMemoryForTest("cross@example.com", "gemini:5h", 120.0, anchorMs, "high")

	// 场景 A：纯跨设备掉额（本机 0 请求，远端从 90% 掉到 72%）
	prevF := 0.90
	nextF := 0.72
	prevQuota := &AntigravityQuota{
		SubscriptionTier: "ULTRA LITE",
		UpdatedAt:        anchorMs,
		Buckets:          []AntigravityQuotaBucket{{Key: "gemini:5h", Group: "gemini", Period: "5h", Label: "Gemini · 5h", Percentage: 90, RemainingFraction: &prevF, ResetAt: resetMs}},
	}
	nextAcc := storedAntigravityAccount{
		ID: "ag-cross", Email: "cross@example.com", LastRefreshedAt: nowMs,
		Quota: &AntigravityQuota{
			SubscriptionTier: "ULTRA LITE",
			UpdatedAt:        nowMs,
			Buckets:          []AntigravityQuotaBucket{{Key: "gemini:5h", Group: "gemini", Period: "5h", Label: "Gemini · 5h", Percentage: 72, RemainingFraction: &nextF, ResetAt: resetMs}},
		},
	}
	rt.onAntigravityQuotaApplied(nextAcc, prevQuota, anchorMs)
	recKind, recDelta, recOK := rt.autoCoord.LastLiveReconcileForTest(PlatformAntigravity, "ag-cross", "gemini:5h")
	if !recOK || recKind != "remote_gap" || math.Abs(recDelta-(-18.0)) > 0.1 {
		t.Fatalf("expected remote_gap -18%%, got ok=%v kind=%s delta=%.2f", recOK, recKind, recDelta)
	}
	memAfterPureGap := rt.usageEngine.GetAGMemoryBudgetForTest("cross@example.com", "gemini:5h")
	if memAfterPureGap != 120.0 {
		t.Fatalf("pure remote gap polluted EWMA memory: want 120.0 got %.2f", memAfterPureGap)
	}

	// 场景 B：并发双端大跳水（本机仅消耗 $3 -> 推算掉 2.5%，远端实掉 24% -> 必须判为 suspected_remote_gap 且严禁拉低 $120 记忆）
	anchor2 := nowMs
	now2 := nowMs + 5*60*1000
	dbPath := filepath.Join(homeDir, ".gemini", "antigravity", "conversations", "conv-cross.db")
	writeMockConversationDB(t, dbPath, []struct {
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
		{genIdx: 0, stepIdx: 0, tsMs: anchor2 + 10_000, modelEnum: 1535, modelName: "Gemini 4 Neon (XHigh)", reqID: "c-1", outTok: 70_000},
		{genIdx: 1, stepIdx: 1, tsMs: anchor2 + 20_000, modelEnum: 1535, modelName: "Gemini 4 Neon (XHigh)", reqID: "c-2", outTok: 70_000},
		{genIdx: 2, stepIdx: 2, tsMs: anchor2 + 30_000, modelEnum: 1535, modelName: "Gemini 4 Neon (XHigh)", reqID: "c-3", outTok: 60_000},
	})
	rt.usageEngine.RecordAGTimelineAccount("cross@example.com", anchorMs-60_000, 1)

	nextF2 := 0.48 // 从 0.72 骤降至 0.48（真掉 24%，本机仅 $3 ≈ 2.5%）
	nextAcc2 := storedAntigravityAccount{
		ID: "ag-cross", Email: "cross@example.com", LastRefreshedAt: now2,
		Quota: &AntigravityQuota{
			SubscriptionTier: "ULTRA LITE",
			UpdatedAt:        now2,
			Buckets:          []AntigravityQuotaBucket{{Key: "gemini:5h", Group: "gemini", Period: "5h", Label: "Gemini · 5h", Percentage: 48, RemainingFraction: &nextF2, ResetAt: resetMs}},
		},
	}
	events, rates, _ := rt.scanAttributedAGEvents(true, "standard")
	sup := rt.autoCoord.ReconcileAGLiveQuota(nextAcc2, nextAcc.Quota, anchor2, events, rates, "standard", now2, defaultQuotaRefreshStrategySettings())
	if !sup["gemini:5h"] {
		t.Fatalf("expected suspected_remote_gap to suppress EWMA write")
	}
	rt.usageEngine.AGTracker.ObserveWithGuard(nextAcc2, events, rates, "standard", now2, sup)
	rec2Kind, _, rec2OK := rt.autoCoord.LastLiveReconcileForTest(PlatformAntigravity, "ag-cross", "gemini:5h")
	if !rec2OK || rec2Kind != "suspected_remote_gap" {
		t.Fatalf("expected suspected_remote_gap reconcile kind, got ok=%v kind=%s", rec2OK, rec2Kind)
	}
	memAfterSuspected := rt.usageEngine.GetAGMemoryBudgetForTest("cross@example.com", "gemini:5h")
	if memAfterSuspected != 120.0 {
		t.Fatalf("suspected concurrent remote gap polluted EWMA memory: want 120.0 got %.2f", memAfterSuspected)
	}
}

func TestLiveQuotaProjection_AutoGuardPreCheckVerifyNeverFalseSwitches(t *testing.T) {
	homeDir := t.TempDir()
	dataDir := t.TempDir()
	rt := NewRuntimeWithHome(foundation.AppPaths{DataDir: dataDir}, homeDir, nil, nil, nil, nil)
	defer rt.Shutdown(t.Context())

	var codexCalls atomic.Int32
	var remoteUsedPct atomic.Int32
	remoteUsedPct.Store(81) // 远端剩余 19%（仍高于 15% 阈值，不应切号）
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		codexCalls.Add(1)
		used := float64(remoteUsedPct.Load())
		_ = json.NewEncoder(w).Encode(map[string]any{
			"plan_type": "plus",
			"rate_limit": map[string]any{
				"primary_window": map[string]any{
					"used_percent":         used,
					"limit_window_seconds": 18000,
					"reset_at":             time.Now().Add(3 * time.Hour).Unix(),
				},
				"secondary_window": map[string]any{
					"used_percent":         10.0,
					"limit_window_seconds": 604800,
					"reset_at":             time.Now().Add(5 * 24 * time.Hour).Unix(),
				},
			},
		})
	}))
	defer srv.Close()
	rt.providers.Codex.UsageURL = srv.URL
	rt.providers.Codex.CheckURL = ""
	rt.providers.Codex.SubscriptionsURL = ""

	nowMs := time.Now().UnixMilli()
	anchorMs := nowMs - 10*60*1000
	rt.repo.Lock()
	rt.repo.StateLocked().Settings.LiveQuotaProjectionEnabled = true
	rt.repo.StateLocked().Settings.AutoGuard.Codex = CodexAutoSwitchConfig{
		AlertEnabled:        true,
		AutoSwitchEnabled:   true,
		PrimaryThreshold:    15,
		SecondaryThreshold:  10,
		ScopeMode:           "all",
		RestartOnAutoSwitch: false,
	}
	rt.repo.StateLocked().CodexAccounts = []storedCodexAccount{
		{
			ID: "cdx-active", Email: "active@example.com", AuthMode: "oauth", PlanType: "PLUS",
			AccessTokenSealed: "mock-at", LastRefreshedAt: anchorMs,
			Quota: &CodexQuota{
				HourlyPresent: true, HourlyPercentage: 22, HourlyResetAt: nowMs + 3*3600*1000,
				WeeklyPresent: true, WeeklyPercentage: 90, WeeklyResetAt: nowMs + 5*24*3600*1000,
				UpdatedAt: anchorMs,
			},
		},
		{
			ID: "cdx-backup", Email: "backup@example.com", AuthMode: "oauth", PlanType: "PLUS",
			AccessTokenSealed: "mock-at-2", LastRefreshedAt: anchorMs,
			Quota: &CodexQuota{
				HourlyPresent: true, HourlyPercentage: 95, HourlyResetAt: nowMs + 4*3600*1000,
				WeeklyPresent: true, WeeklyPercentage: 98, WeeklyResetAt: nowMs + 6*24*3600*1000,
				UpdatedAt: anchorMs,
			},
		},
	}
	rt.repo.StateLocked().ActiveAccountIDs[PlatformCodex] = "cdx-active"
	rt.repo.Unlock()
	rt.usageEngine.RecordPlatformTimeline(PlatformCodex, "active@example.com", anchorMs-60_000, 2)

	// 写入 $3.00 消费（PLUS 5h=$30 -> 推算掉 10%，22% -> 12% <= 15% 阈值）
	writeMockCodexSessionJSONL(t, homeDir, "rollout-guard-1", []struct {
		tsMs      int64
		model     string
		inTok     int64
		cachedTok int64
		outTok    int64
	}{
		{tsMs: anchorMs + 30_000, model: "gpt-5-codex", inTok: 800_000, outTok: 200_000},
	})

	// 1. 仅重算投影后手动调用 evaluateAutoGuard：严禁凭本地估算 12% 切号！
	rt.RefreshLiveQuotaProjections(nowMs, true)
	if got := rt.Snapshot().CodexAccounts[0].Quota.HourlyPercentage; got != 12 {
		t.Fatalf("expected projected 12%%, got %d%%", got)
	}
	rt.evaluateAutoGuard(t.Context(), PlatformCodex)
	if active := rt.Snapshot().ActiveAccountIDs[PlatformCodex]; active != "cdx-active" {
		t.Fatalf("AutoGuard falsely switched on local estimate alone! active=%s", active)
	}

	// 2. 运行监控循环：命中 A3 低额预检触发远端核验；远端返回 19% (>15%) => 平滑回弹且不切号！
	refreshed, _ := rt.evaluateCodexLiveMonitorOnce(t.Context(), nowMs, true)
	if !refreshed || codexCalls.Load() != 1 {
		t.Fatalf("expected Codex pre-guard remote verify refresh, refreshed=%v calls=%d", refreshed, codexCalls.Load())
	}
	snapAfterVerify := rt.Snapshot()
	if snapAfterVerify.ActiveAccountIDs[PlatformCodex] != "cdx-active" {
		t.Fatalf("should NOT switch when remote verified 19%% > 15%%")
	}
	if snapAfterVerify.CodexAccounts[0].Quota.HourlyPercentage != 19 {
		t.Fatalf("expected quota rebounded to remote 19%%, got %d%%", snapAfterVerify.CodexAccounts[0].Quota.HourlyPercentage)
	}

	// 3. 冷却过期后再消耗 $3.00（19% -> 9% <= 15%），此次远端确认真实剩余 12% (<= 15%) => 立即触发自动切号到 cdx-backup！
	remoteUsedPct.Store(88) // 远端剩余 12%
	laterMs := nowMs + 120*1000
	writeMockCodexSessionJSONL(t, homeDir, "rollout-guard-2", []struct {
		tsMs      int64
		model     string
		inTok     int64
		cachedTok int64
		outTok    int64
	}{
		{tsMs: nowMs + 10_000, model: "gpt-5-codex", inTok: 800_000, outTok: 200_000},
	})
	refreshed2, _ := rt.evaluateCodexLiveMonitorOnce(t.Context(), laterMs, true)
	if !refreshed2 || codexCalls.Load() != 2 {
		t.Fatalf("expected second pre-guard verify after cooldown, refreshed=%v calls=%d", refreshed2, codexCalls.Load())
	}
	if active := rt.Snapshot().ActiveAccountIDs[PlatformCodex]; active != "cdx-backup" {
		t.Fatalf("expected auto-switch to cdx-backup after remote confirmed 12%% <= 15%%, got active=%s", active)
	}
}

func TestPreservePreviousAGQuotaRetainsUpdatedAtOnStaleFallback(t *testing.T) {
	oldTs := int64(1700000000000)
	newTs := int64(1700003600000)
	f := 0.85
	prev := &AntigravityQuota{
		SubscriptionTier: "PRO",
		ProjectID:        "p1",
		UpdatedAt:        oldTs,
		Buckets:          []AntigravityQuotaBucket{{Key: "gemini:5h", Group: "gemini", Period: "5h", Percentage: 85, RemainingFraction: &f}},
	}
	next := &AntigravityQuota{
		SubscriptionTier: "PRO",
		ProjectID:        "p1",
		UpdatedAt:        newTs,
	}
	preservePreviousAGQuota(next, prev, true)
	if !next.Stale || len(next.Buckets) != 1 || next.UpdatedAt != oldTs {
		t.Fatalf("expected stale fallback to retain prev UpdatedAt=%d, got stale=%v buckets=%d updatedAt=%d", oldTs, next.Stale, len(next.Buckets), next.UpdatedAt)
	}
}

func TestLiveQuotaProjection_AGPreGuardVerifyWhenSmartRefreshOff(t *testing.T) {
	homeDir := t.TempDir()
	dataDir := t.TempDir()
	rt := NewRuntimeWithHome(foundation.AppPaths{DataDir: dataDir}, homeDir, nil, nil, nil, nil)
	defer rt.Shutdown(t.Context())

	var calls atomic.Int32
	cur5h := 0.12 // 远端核验确认为 12% <= 15%
	curW := 0.80
	setupMockAgyRunner(t, rt, "ag-guard@example.com", &cur5h, &curW, &calls)

	nowMs := time.Now().UnixMilli()
	anchorMs := nowMs - 10*60*1000
	init5h := 0.22
	initW := 0.85
	bk5h := 0.92
	bkW := 0.96

	rt.repo.Lock()
	rt.repo.StateLocked().Settings.LiveQuotaProjectionEnabled = true
	rt.repo.StateLocked().Settings.AntigravitySmartRefresh = defaultAntigravitySmartRefreshSettings()
	rt.repo.StateLocked().Settings.AntigravitySmartRefresh.Enabled = false // 刻意关闭常规消费触发，验证仅靠实时推算 + A3 预检核验也能触发官方 agy CLI 核验
	rt.repo.StateLocked().Settings.AutoGuard.Antigravity = AntigravityAutoSwitchConfig{
		AlertEnabled:        true,
		AutoSwitchEnabled:   true,
		GeminiEnabled:       true,
		GeminiThreshold:     15,
		FiveHourThreshold:   15,
		WeeklyThreshold:     10,
		ScopeMode:           "all",
		RestartOnAutoSwitch: false,
	}
	rt.repo.StateLocked().AntigravityAccounts = []storedAntigravityAccount{
		{
			ID: "ag-active", Email: "ag-guard@example.com",
			RefreshTokenSealed: "mock-rt", AccessTokenSealed: "mock-at", TokenExpirySec: time.Now().Unix() + 3600,
			LastRefreshedAt: anchorMs,
			Quota: &AntigravityQuota{
				SubscriptionTier: "PRO", UpdatedAt: anchorMs,
				Buckets: []AntigravityQuotaBucket{
					{Key: "gemini:5h", Group: "gemini", Period: "5h", Label: "Gemini · 5h", Percentage: 22, RemainingFraction: &init5h, ResetAt: nowMs + 3*3600*1000},
					{Key: "gemini:weekly", Group: "gemini", Period: "weekly", Label: "Gemini · Weekly", Percentage: 85, RemainingFraction: &initW, ResetAt: nowMs + 5*24*3600*1000},
				},
			},
		},
		{
			ID: "ag-backup", Email: "ag-backup@example.com",
			RefreshTokenSealed: "mock-rt-2", AccessTokenSealed: "mock-at-2", TokenExpirySec: time.Now().Unix() + 3600,
			LastRefreshedAt: anchorMs,
			Quota: &AntigravityQuota{
				SubscriptionTier: "PRO", UpdatedAt: anchorMs,
				Buckets: []AntigravityQuotaBucket{
					{Key: "gemini:5h", Group: "gemini", Period: "5h", Label: "Gemini · 5h", Percentage: 92, RemainingFraction: &bk5h, ResetAt: nowMs + 4*3600*1000},
					{Key: "gemini:weekly", Group: "gemini", Period: "weekly", Label: "Gemini · Weekly", Percentage: 96, RemainingFraction: &bkW, ResetAt: nowMs + 6*24*3600*1000},
				},
			},
		},
	}
	rt.repo.StateLocked().ActiveAccountIDs[PlatformAntigravity] = "ag-active"
	rt.repo.Unlock()
	rt.usageEngine.RecordAGTimelineAccount("ag-guard@example.com", anchorMs-60_000, 2)

	dbPath := filepath.Join(homeDir, ".gemini", "antigravity", "conversations", "conv-ag-guard.db")
	writeMockConversationDB(t, dbPath, []struct {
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
		{genIdx: 0, stepIdx: 0, tsMs: anchorMs + 20_000, modelEnum: 1535, modelName: "Gemini 4 Neon (XHigh)", reqID: "ag-g-1", outTok: 200_000}, // $3.00 -> PRO 5h -10% (22% -> 12%)
	})

	triggered, _ := rt.evaluateAntigravitySmartRefreshOnce(t.Context(), nowMs, true)
	if !triggered || calls.Load() != 1 {
		t.Fatalf("expected AG A3 pre-guard verify via agy CLI even when smartRefresh disabled, triggered=%v calls=%d", triggered, calls.Load())
	}
	if active := rt.Snapshot().ActiveAccountIDs[PlatformAntigravity]; active != "ag-backup" {
		t.Fatalf("expected auto-switch to ag-backup after remote confirmed 12%% <= 15%%, got active=%s", active)
	}
}
