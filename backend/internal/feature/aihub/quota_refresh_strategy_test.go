package aihub

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
)

func TestQuotaRefreshStrategy_QuietHoursAndForegroundGate(t *testing.T) {
	// 1. 纯函数校验同日与跨午夜静默时段边界
	cross := QuotaRefreshStrategySettings{QuietHoursEnabled: true, QuietHoursStart: "23:30", QuietHoursEnd: "07:00"}
	if isTimeInQuietHours(cross, time.Date(2026, 12, 6, 23, 29, 0, 0, time.Local)) {
		t.Fatalf("23:29 should NOT be in quiet hours 23:30~07:00")
	}
	if !isTimeInQuietHours(cross, time.Date(2026, 12, 6, 23, 30, 0, 0, time.Local)) {
		t.Fatalf("23:30 SHOULD be in quiet hours 23:30~07:00")
	}
	if !isTimeInQuietHours(cross, time.Date(2026, 12, 7, 2, 15, 0, 0, time.Local)) {
		t.Fatalf("02:15 SHOULD be in quiet hours 23:30~07:00")
	}
	if isTimeInQuietHours(cross, time.Date(2026, 12, 7, 7, 0, 0, 0, time.Local)) {
		t.Fatalf("07:00 should NOT be in quiet hours 23:30~07:00")
	}
	sameDay := QuotaRefreshStrategySettings{QuietHoursEnabled: true, QuietHoursStart: "01:00", QuietHoursEnd: "06:30"}
	if !isTimeInQuietHours(sameDay, time.Date(2026, 12, 6, 3, 0, 0, 0, time.Local)) {
		t.Fatalf("03:00 SHOULD be in quiet hours 01:00~06:30")
	}
	if isTimeInQuietHours(sameDay, time.Date(2026, 12, 6, 12, 0, 0, 0, time.Local)) {
		t.Fatalf("12:00 should NOT be in quiet hours 01:00~06:30")
	}

	// 2. 真实运行时验证 ForegroundRefreshEnabled 与 QuietHoursEnabled 阻断远端请求但不阻断本地推算
	homeDir := t.TempDir()
	dataDir := t.TempDir()
	var codexCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		codexCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"plan_type":"plus","rate_limit":{"primary_window":{"used_percent":20,"reset_at":1899999999,"limit_window_seconds":18000},"secondary_window":{"used_percent":10,"reset_at":1900500000,"limit_window_seconds":604800}}}`))
	}))
	defer srv.Close()

	rt := NewRuntimeWithHome(foundation.AppPaths{DataDir: dataDir}, homeDir, nil, nil, nil, nil)
	defer rt.Shutdown(t.Context())
	rt.providers.Codex.UsageURL = srv.URL
	rt.providers.Codex.SubscriptionsURL = ""

	now := time.Now()
	nowMs := now.UnixMilli()
	anchorMs := nowMs - 10*60*1000
	rt.repo.Lock()
	rt.repo.StateLocked().Settings.LiveQuotaProjectionEnabled = true
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy = defaultQuotaRefreshStrategySettings()
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy.ForegroundRefreshEnabled = false
	rt.repo.StateLocked().CodexAccounts = []storedCodexAccount{{
		ID: "cdx-fg", Email: "fg@example.com", AuthMode: "oauth", PlanType: "PLUS",
		AccessTokenSealed: "tok-fg", LastRefreshedAt: anchorMs,
		Quota: &CodexQuota{
			HourlyPresent: true, HourlyPercentage: 80, HourlyResetAt: nowMs + 3*3600*1000,
			WeeklyPresent: true, WeeklyPercentage: 90, WeeklyResetAt: nowMs + 5*24*3600*1000,
			UpdatedAt: anchorMs,
		},
	}}
	rt.repo.StateLocked().ActiveAccountIDs[PlatformCodex] = "cdx-fg"
	rt.repo.Unlock()

	_, countOff := rt.RefreshActiveOnForeground(t.Context(), PlatformCodex)
	if countOff != 0 || codexCalls.Load() != 0 {
		t.Fatalf("ForegroundRefreshEnabled=false must block foreground refresh, got count=%d calls=%d", countOff, codexCalls.Load())
	}

	rt.repo.Lock()
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy.ForegroundRefreshEnabled = true
	rt.repo.Unlock()
	_, countOn := rt.RefreshActiveOnForeground(t.Context(), PlatformCodex)
	if countOn != 1 || codexCalls.Load() != 1 {
		t.Fatalf("ForegroundRefreshEnabled=true must trigger foreground refresh, got count=%d calls=%d", countOn, codexCalls.Load())
	}

	// 构造涵盖当前分钟的静默时段，验证 refreshActiveAccountsOnly / refreshAllBackground / CodexSmartRefresh 均被静默阻断
	startT := now.Add(-1 * time.Hour)
	endT := now.Add(2 * time.Hour)
	rt.repo.Lock()
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy.QuietHoursEnabled = true
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy.QuietHoursStart = fmt.Sprintf("%02d:%02d", startT.Hour(), startT.Minute())
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy.QuietHoursEnd = fmt.Sprintf("%02d:%02d", endT.Hour(), endT.Minute())
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy.CodexSmartRefreshEnabled = true
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy.CodexDrop5hPct = 5
	// 重置锚点到 10 分钟前，写入 $3 消费（PLUS 5h=$30 -> -10% >= 5% 阈值）
	rt.repo.StateLocked().CodexAccounts[0].LastRefreshedAt = anchorMs
	rt.repo.StateLocked().CodexAccounts[0].Quota.UpdatedAt = anchorMs
	rt.repo.StateLocked().CodexAccounts[0].Quota.HourlyPercentage = 80
	rt.repo.Unlock()
	rt.usageEngine.RecordPlatformTimeline(PlatformCodex, "fg@example.com", anchorMs-60_000, 2)
	writeMockCodexSessionJSONL(t, homeDir, "rollout-quiet-1", []struct {
		tsMs      int64
		model     string
		inTok     int64
		cachedTok int64
		outTok    int64
	}{
		{tsMs: anchorMs + 30_000, model: "gpt-5-codex", inTok: 800_000, outTok: 200_000}, // $3.00
	})

	rt.refreshActiveAccountsOnly(t.Context())
	rt.refreshAllBackground(t.Context())
	triggered, reason := rt.evaluateCodexLiveMonitorOnce(t.Context(), nowMs, true)
	if triggered || reason != "quiet_hours" || codexCalls.Load() != 1 {
		t.Fatalf("QuietHours must block all background remote refreshes while projecting locally, triggered=%v reason=%s calls=%d", triggered, reason, codexCalls.Load())
	}
	// 但本地实时推算必须仍照常扣减 80% -> 70%！
	if got := rt.Snapshot().CodexAccounts[0].Quota.HourlyPercentage; got != 70 {
		t.Fatalf("QuietHours should still allow local projection 80%%->70%%, got %d%%", got)
	}
}

func TestQuotaRefreshStrategy_PlatformTogglesFloorBudgetCrossResetAndAntiPollution(t *testing.T) {
	nowMs := time.Now().UnixMilli()

	// 1. FloorClampPct 0 / 2 / 5 精确验证
	p0, _, m0 := projectWindowQuota(0.04, 4, nowMs-60_000, nowMs+3600_000, nowMs, 3.0, 2, 0, 30.0, "prior", "prior", nil, 0, true)
	if p0 != 0 || m0.FloorClamped {
		t.Fatalf("FloorClampPct=0 should allow drop to 0%% without clamp, got pct=%d clamp=%v", p0, m0.FloorClamped)
	}
	p2, _, m2 := projectWindowQuota(0.04, 4, nowMs-60_000, nowMs+3600_000, nowMs, 3.0, 2, 0, 30.0, "prior", "prior", nil, 2, true)
	if p2 != 2 || !m2.FloorClamped {
		t.Fatalf("FloorClampPct=2 should clamp at 2%%, got pct=%d clamp=%v", p2, m2.FloorClamped)
	}
	p5, _, m5 := projectWindowQuota(0.10, 10, nowMs-60_000, nowMs+3600_000, nowMs, 3.0, 2, 0, 30.0, "prior", "prior", nil, 5, true)
	if p5 != 5 || !m5.FloorClamped {
		t.Fatalf("FloorClampPct=5 should clamp at 5%%, got pct=%d clamp=%v", p5, m5.FloorClamped)
	}

	// 2. CrossResetVirtualAnchor=false vs true
	resetAt := nowMs - 60_000
	oldAnchor := resetAt - 3600_000
	pNoReset, _, mNoReset := projectWindowQuota(0.20, 20, oldAnchor, resetAt, nowMs, 3.0, 2, 0, 30.0, "prior", "prior", nil, 1, false)
	if mNoReset.AnchorFromReset || pNoReset != 10 {
		t.Fatalf("CrossResetVirtualAnchor=false should deduct from 20%%->10%% without virtual 100%% anchor, got pct=%d fromReset=%v", pNoReset, mNoReset.AnchorFromReset)
	}
	pWithReset, _, mWithReset := projectWindowQuota(0.20, 20, oldAnchor, resetAt, nowMs, 3.0, 2, 0, 30.0, "prior", "prior", nil, 1, true)
	if !mWithReset.AnchorFromReset || pWithReset != 90 {
		t.Fatalf("CrossResetVirtualAnchor=true should deduct from virtual 100%%->90%%, got pct=%d fromReset=%v", pWithReset, mWithReset.AnchorFromReset)
	}

	// 3. BudgetSourceMode ("prior_only" vs "auto") + LocalProjectAntigravity / LocalProjectCodex 独立开关 + RemoteGapAntiPollution
	homeDir := t.TempDir()
	dataDir := t.TempDir()
	rt := NewRuntimeWithHome(foundation.AppPaths{DataDir: dataDir}, homeDir, nil, nil, nil, nil)
	defer rt.Shutdown(t.Context())

	anchorMs := nowMs - 10*60*1000
	f5 := 0.80
	rt.repo.Lock()
	rt.repo.StateLocked().Settings.LiveQuotaProjectionEnabled = true
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy = defaultQuotaRefreshStrategySettings()
	rt.repo.StateLocked().AntigravityAccounts = []storedAntigravityAccount{{
		ID: "ag-t", Email: "toggle@example.com", LastRefreshedAt: anchorMs,
		Quota: &AntigravityQuota{
			SubscriptionTier: "PRO", UpdatedAt: anchorMs, // PRO 5h 先验 $30
			Buckets: []AntigravityQuotaBucket{{Key: "gemini:5h", Group: "gemini", Period: "5h", Label: "Gemini · 5h", Percentage: 80, RemainingFraction: &f5, ResetAt: nowMs + 3*3600*1000}},
		},
	}}
	rt.repo.StateLocked().CodexAccounts = []storedCodexAccount{{
		ID: "cdx-t", Email: "toggle-cdx@example.com", AuthMode: "oauth", PlanType: "PLUS", LastRefreshedAt: anchorMs,
		Quota: &CodexQuota{
			HourlyPresent: true, HourlyPercentage: 80, HourlyResetAt: nowMs + 3*3600*1000, UpdatedAt: anchorMs,
		},
	}}
	rt.repo.Unlock()

	// 注入 $60 的 EWMA 记忆（是先验 $30 的 2 倍）
	rt.usageEngine.SetAGMemoryForTest("toggle@example.com", "gemini:5h", 60.0, nowMs-3600_000, "high")
	rt.usageEngine.RecordAGTimelineAccount("toggle@example.com", anchorMs-60_000, 1)
	rt.usageEngine.RecordPlatformTimeline(PlatformCodex, "toggle-cdx@example.com", anchorMs-60_000, 1)

	writeMockConversationDB(t, filepath.Join(homeDir, ".gemini", "antigravity", "conversations", "conv-toggle.db"), []struct {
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
		{genIdx: 0, stepIdx: 0, tsMs: anchorMs + 20_000, modelEnum: 1535, modelName: "Gemini 4 Neon (XHigh)", reqID: "t-1", outTok: 200_000}, // $3.00
	})
	writeMockCodexSessionJSONL(t, homeDir, "rollout-toggle", []struct {
		tsMs      int64
		model     string
		inTok     int64
		cachedTok int64
		outTok    int64
	}{
		{tsMs: anchorMs + 20_000, model: "gpt-5-codex", inTok: 800_000, outTok: 200_000}, // $3.00 -> -10%
	})

	// BudgetSourceMode="auto" 使用 EWMA $60 => $3 掉 5% (80% -> 75%)
	rt.RefreshLiveQuotaProjections(nowMs, true)
	if got := rt.Snapshot().AntigravityAccounts[0].Quota.Buckets[0].Percentage; got != 75 {
		t.Fatalf("auto budget mode should use $60 EWMA (80->75%%), got %d%%", got)
	}

	// BudgetSourceMode="prior_only" 强制忽略 EWMA 使用 $30 先验 => $3 掉 10% (80% -> 70%)
	rt.repo.Lock()
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy.BudgetSourceMode = "prior_only"
	rt.repo.Unlock()
	rt.RefreshLiveQuotaProjections(nowMs, true)
	if got := rt.Snapshot().AntigravityAccounts[0].Quota.Buckets[0].Percentage; got != 70 {
		t.Fatalf("prior_only budget mode should use $30 prior (80->70%%), got %d%%", got)
	}

	// 单独关闭 LocalProjectAntigravity => AG 恢复远端原值 80% 且无 Live，而 Codex 保持本地外推 70%
	rt.repo.Lock()
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy.LocalProjectAntigravity = false
	rt.repo.Unlock()
	snapAGOff := rt.Snapshot()
	if snapAGOff.AntigravityAccounts[0].Quota.Buckets[0].Percentage != 80 || snapAGOff.AntigravityAccounts[0].Quota.Buckets[0].Live != nil {
		t.Fatalf("LocalProjectAntigravity=false must hide AG live projection, got pct=%d live=%+v",
			snapAGOff.AntigravityAccounts[0].Quota.Buckets[0].Percentage, snapAGOff.AntigravityAccounts[0].Quota.Buckets[0].Live)
	}
	if snapAGOff.CodexAccounts[0].Quota.HourlyPercentage != 70 {
		t.Fatalf("Codex projection should stay active at 70%%, got %d%%", snapAGOff.CodexAccounts[0].Quota.HourlyPercentage)
	}

	// 单独关闭 LocalProjectCodex => Codex 也恢复远端 80%
	rt.repo.Lock()
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy.LocalProjectCodex = false
	rt.repo.Unlock()
	snapBothOff := rt.Snapshot()
	if snapBothOff.CodexAccounts[0].Quota.HourlyPercentage != 80 || snapBothOff.CodexAccounts[0].Quota.HourlyLive != nil {
		t.Fatalf("LocalProjectCodex=false must hide Codex live projection, got pct=%d", snapBothOff.CodexAccounts[0].Quota.HourlyPercentage)
	}

	// RemoteGapAntiPollution=false vs true
	nextF := 0.50 // 从 0.80 骤降至 0.50（无本地请求）
	nextAcc := storedAntigravityAccount{
		ID: "ag-t", Email: "toggle@example.com", LastRefreshedAt: nowMs,
		Quota: &AntigravityQuota{
			SubscriptionTier: "PRO", UpdatedAt: nowMs,
			Buckets: []AntigravityQuotaBucket{{Key: "gemini:5h", Group: "gemini", Period: "5h", Label: "Gemini · 5h", Percentage: 50, RemainingFraction: &nextF, ResetAt: nowMs + 3*3600*1000}},
		},
	}
	stratOn := defaultQuotaRefreshStrategySettings()
	stratOn.RemoteGapAntiPollution = true
	if supOn := rt.autoCoord.ReconcileAGLiveQuota(nextAcc, rt.repo.StateLocked().AntigravityAccounts[0].Quota, anchorMs, nil, nil, "standard", nowMs, stratOn); !supOn["gemini:5h"] {
		t.Fatalf("RemoteGapAntiPollution=true must suppress EWMA write on remote_gap")
	}
	stratOff := defaultQuotaRefreshStrategySettings()
	stratOff.RemoteGapAntiPollution = false
	if supOff := rt.autoCoord.ReconcileAGLiveQuota(nextAcc, rt.repo.StateLocked().AntigravityAccounts[0].Quota, anchorMs, nil, nil, "standard", nowMs, stratOff); supOff["gemini:5h"] {
		t.Fatalf("RemoteGapAntiPollution=false must NOT suppress EWMA write")
	}
}

func TestQuotaRefreshStrategy_CodexSmartRefreshCooldownResetAndPreGuard(t *testing.T) {
	homeDir := t.TempDir()
	dataDir := t.TempDir()
	var calls atomic.Int32
	var remoteUsed atomic.Int32
	remoteUsed.Store(30) // 返回 70%
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"plan_type":"plus","rate_limit":{"primary_window":{"used_percent":%d,"reset_at":1899999999,"limit_window_seconds":18000},"secondary_window":{"used_percent":10,"reset_at":1900500000,"limit_window_seconds":604800}}}`, remoteUsed.Load())
	}))
	defer srv.Close()

	rt := NewRuntimeWithHome(foundation.AppPaths{DataDir: dataDir}, homeDir, nil, nil, nil, nil)
	defer rt.Shutdown(t.Context())
	rt.providers.Codex.UsageURL = srv.URL
	rt.providers.Codex.SubscriptionsURL = ""

	nowMs := time.Now().UnixMilli()
	anchorMs := nowMs - 10*60*1000
	rt.repo.Lock()
	rt.repo.StateLocked().Settings.LiveQuotaProjectionEnabled = true
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy = defaultQuotaRefreshStrategySettings()
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy.CodexSmartRefreshEnabled = true
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy.CodexDrop5hPct = 8
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy.CodexMinCooldownSeconds = 300
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy.LowQuotaPreGuardVerify = false
	rt.repo.StateLocked().CodexAccounts = []storedCodexAccount{{
		ID: "cdx-s", Email: "smart@example.com", AuthMode: "oauth", PlanType: "PLUS",
		AccessTokenSealed: "tok-s", LastRefreshedAt: anchorMs,
		Quota: &CodexQuota{
			HourlyPresent: true, HourlyPercentage: 80, HourlyResetAt: nowMs + 3*3600*1000,
			WeeklyPresent: true, WeeklyPercentage: 90, WeeklyResetAt: nowMs + 5*24*3600*1000,
			UpdatedAt: anchorMs,
		},
	}}
	rt.repo.StateLocked().ActiveAccountIDs[PlatformCodex] = "cdx-s"
	rt.repo.Unlock()
	rt.usageEngine.RecordPlatformTimeline(PlatformCodex, "smart@example.com", anchorMs-60_000, 2)

	// 1. 消费 $3.00 (PLUS 5h=$30 -> 10% >= 8%) 触发第一次 Codex 消费驱动刷新
	writeMockCodexSessionJSONL(t, homeDir, "rollout-smart-1", []struct {
		tsMs      int64
		model     string
		inTok     int64
		cachedTok int64
		outTok    int64
	}{
		{tsMs: anchorMs + 30_000, model: "gpt-5-codex", inTok: 800_000, outTok: 200_000},
	})
	ok1, reason1 := rt.evaluateCodexLiveMonitorOnce(t.Context(), nowMs, true)
	if !ok1 || calls.Load() != 1 || !strings.Contains(reason1, "Codex 5h") {
		t.Fatalf("expected Codex smart refresh trigger, ok=%v calls=%d reason=%s", ok1, calls.Load(), reason1)
	}

	// 2. 冷却 300s 内再消费 $3.00 -> 必须被冷却拦截 (preguard_cooldown)
	t2 := nowMs + 180*1000
	writeMockCodexSessionJSONL(t, homeDir, "rollout-smart-2", []struct {
		tsMs      int64
		model     string
		inTok     int64
		cachedTok int64
		outTok    int64
	}{
		{tsMs: nowMs + 15_000, model: "gpt-5-codex", inTok: 800_000, outTok: 200_000},
	})
	ok2, reason2 := rt.evaluateCodexLiveMonitorOnce(t.Context(), t2, true)
	if ok2 || calls.Load() != 1 || reason2 != "preguard_cooldown" {
		t.Fatalf("expected cooldown block within 300s, ok=%v calls=%d reason=%s", ok2, calls.Load(), reason2)
	}

	// 3. 超过 300s 冷却后立即放行触发第二次刷新
	remoteUsed.Store(40)
	t3 := nowMs + 310*1000
	ok3, _ := rt.evaluateCodexLiveMonitorOnce(t.Context(), t3, true)
	if !ok3 || calls.Load() != 2 {
		t.Fatalf("expected Codex smart refresh after 300s cooldown, ok=%v calls=%d", ok3, calls.Load())
	}

	// 4. 验证 ResetDueAutoVerify=false 阻断重置核验，true 触发重置核验
	t4 := t3 + 400*1000
	rt.repo.Lock()
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy.CodexSmartRefreshEnabled = false
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy.ResetDueAutoVerify = false
	rt.repo.StateLocked().CodexAccounts[0].Quota.HourlyPercentage = 60
	rt.repo.StateLocked().CodexAccounts[0].Quota.HourlyResetAt = t4 - 60*1000 // 已跨过 ResetAt 60s
	rt.repo.Unlock()
	ok4, _ := rt.evaluateCodexLiveMonitorOnce(t.Context(), t4, true)
	if ok4 || calls.Load() != 2 {
		t.Fatalf("ResetDueAutoVerify=false must NOT trigger reset verify, ok=%v calls=%d", ok4, calls.Load())
	}

	rt.repo.Lock()
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy.ResetDueAutoVerify = true
	rt.repo.Unlock()
	remoteUsed.Store(0)
	ok5, reason5 := rt.evaluateCodexLiveMonitorOnce(t.Context(), t4, true)
	if !ok5 || calls.Load() != 3 || !strings.Contains(reason5, "重置窗口到期核验") {
		t.Fatalf("ResetDueAutoVerify=true must trigger reset verify, ok=%v calls=%d reason=%s", ok5, calls.Load(), reason5)
	}

	// 5. 验证 LowQuotaPreGuardVerify=false 不触发低额预检远端核验
	t5 := t4 + 400*1000
	rt.repo.Lock()
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy.LowQuotaPreGuardVerify = false
	rt.repo.StateLocked().Settings.AutoGuard.Codex = CodexAutoSwitchConfig{AlertEnabled: true, PrimaryThreshold: 20}
	rt.repo.StateLocked().CodexAccounts[0].LastRefreshedAt = t5 - 120_000
	rt.repo.StateLocked().CodexAccounts[0].Quota.UpdatedAt = t5 - 120_000
	rt.repo.StateLocked().CodexAccounts[0].Quota.HourlyPercentage = 25
	rt.repo.StateLocked().CodexAccounts[0].Quota.HourlyResetAt = t5 + 3*3600*1000
	rt.repo.Unlock()
	writeMockCodexSessionJSONL(t, homeDir, "rollout-low-no-verify", []struct {
		tsMs      int64
		model     string
		inTok     int64
		cachedTok int64
		outTok    int64
	}{
		{tsMs: t5 - 60_000, model: "gpt-5-codex", inTok: 800_000, outTok: 200_000}, // -10% => 15% <= 20%
	})
	ok6, _ := rt.evaluateCodexLiveMonitorOnce(t.Context(), t5, true)
	if ok6 || calls.Load() != 3 {
		t.Fatalf("LowQuotaPreGuardVerify=false must skip pre-guard remote verify, ok=%v calls=%d", ok6, calls.Load())
	}
}

func TestQuotaRefreshStrategy_LocalCalcDebugLogDefaultOffAndJSONLOutput(t *testing.T) {
	homeDir := t.TempDir()
	dataDir := t.TempDir()
	logsDir := filepath.Join(dataDir, "logs")
	store, err := persistence.OpenStore(filepath.Join(dataDir, "mote.db"))
	if err != nil {
		t.Fatalf("open store failed: %v", err)
	}
	defer store.Close()

	logger := logging.NewLogger(200)
	rt := NewRuntimeWithHome(foundation.AppPaths{DataDir: dataDir, LogsDir: logsDir}, homeDir, store, nil, logger, nil)
	nowMs := time.Now().UnixMilli()
	anchorMs := nowMs - 10*60*1000
	f5 := 0.80

	rt.repo.Lock()
	rt.repo.StateLocked().Settings.LiveQuotaProjectionEnabled = true
	rt.repo.StateLocked().AntigravityAccounts = []storedAntigravityAccount{{
		ID: "ag-log", Email: "log@example.com", LastRefreshedAt: anchorMs,
		Quota: &AntigravityQuota{
			SubscriptionTier: "PRO", UpdatedAt: anchorMs,
			Buckets: []AntigravityQuotaBucket{{Key: "gemini:5h", Group: "gemini", Period: "5h", Label: "Gemini · 5h", Percentage: 80, RemainingFraction: &f5, ResetAt: nowMs + 3*3600*1000}},
		},
	}}
	rt.repo.Unlock()
	rt.usageEngine.RecordAGTimelineAccount("log@example.com", anchorMs-60_000, 1)
	writeMockConversationDB(t, filepath.Join(homeDir, ".gemini", "antigravity", "conversations", "conv-log.db"), []struct {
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
		{genIdx: 0, stepIdx: 0, tsMs: anchorMs + 20_000, modelEnum: 1535, modelName: "Gemini 4 Neon (XHigh)", reqID: "log-1", outTok: 200_000}, // $3.00 -> -10%
	})

	// 1. 默认 LocalCalcDebugLog=false：执行重算与校验后不得生成日志文件，也不得写入 logger
	if rt.currentRefreshStrategy().LocalCalcDebugLog {
		t.Fatalf("expected LocalCalcDebugLog default false")
	}
	snapOff, _, _ := rt.RecomputeLiveQuotaNow()
	logPath := snapOff.LiveQuotaLogPath
	if logPath == "" {
		t.Fatalf("expected snapshot to expose LiveQuotaLogPath")
	}
	if _, statErr := os.Stat(logPath); !os.IsNotExist(statErr) {
		t.Fatalf("expected no debug log file when LocalCalcDebugLog=false, got err=%v", statErr)
	}
	if entries := logger.Query("INFO", "aihub.live_quota", "", 50); len(entries) != 0 {
		t.Fatalf("expected 0 logger entries when LocalCalcDebugLog=false, got %d", len(entries))
	}

	// 2. 通过 UpdateSettings 开启 LocalCalcDebugLog 并验证重启持久化不丢失
	nextStrat := defaultQuotaRefreshStrategySettings()
	nextStrat.LocalCalcDebugLog = true
	if _, err := rt.UpdateSettings(context.Background(), SettingsPatchInput{QuotaRefreshStrategy: &nextStrat}); err != nil {
		t.Fatalf("UpdateSettings failed: %v", err)
	}
	rt.Shutdown(context.Background())

	rt2 := NewRuntimeWithHome(foundation.AppPaths{DataDir: dataDir, LogsDir: logsDir}, homeDir, store, nil, logger, nil)
	defer rt2.Shutdown(context.Background())
	if !rt2.currentRefreshStrategy().LocalCalcDebugLog {
		t.Fatalf("expected LocalCalcDebugLog=true persisted across restart")
	}

	// 3. 触发重算与远端校验，验证 JSONL 文件与日志抽屉均记录完整字段
	_, agChanged, _ := rt2.RecomputeLiveQuotaNow()
	if !agChanged {
		t.Fatalf("expected RecomputeLiveQuotaNow to detect AG projection change")
	}
	nextF := 0.68 // 远端实际 68%（推算 70%，误差 -2%）
	nextAcc := storedAntigravityAccount{
		ID: "ag-log", Email: "log@example.com", LastRefreshedAt: nowMs,
		Quota: &AntigravityQuota{
			SubscriptionTier: "PRO", UpdatedAt: nowMs,
			Buckets: []AntigravityQuotaBucket{{Key: "gemini:5h", Group: "gemini", Period: "5h", Label: "Gemini · 5h", Percentage: 68, RemainingFraction: &nextF, ResetAt: nowMs + 3*3600*1000}},
		},
	}
	events, rates, _ := rt2.scanAttributedAGEvents(true, "standard")
	rt2.autoCoord.ReconcileAGLiveQuota(nextAcc, rt2.repo.StateLocked().AntigravityAccounts[0].Quota, anchorMs, events, rates, "standard", nowMs, rt2.currentRefreshStrategy())

	f, err := os.Open(logPath)
	if err != nil {
		t.Fatalf("expected debug JSONL log file to exist: %v", err)
	}
	defer f.Close()

	var seenProj, seenRecompute, seenReconcile bool
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var rec liveQuotaLogRecord
		if err := json.Unmarshal(sc.Bytes(), &rec); err != nil {
			t.Fatalf("invalid jsonl line: %v", err)
		}
		switch rec.Event {
		case "projection":
			if rec.Platform == PlatformAntigravity && rec.Bucket == "gemini:5h" && rec.ProjectedPct != nil && *rec.ProjectedPct == 70 && rec.DeltaCostUsd > 0 {
				seenProj = true
			}
		case "recompute":
			seenRecompute = true
		case "reconcile":
			if rec.Platform == PlatformAntigravity && rec.RemoteNextPct != nil && *rec.RemoteNextPct == 68 &&
				rec.CorrectionDeltaPct != nil && *rec.CorrectionDeltaPct == -2.0 &&
				rec.ImpliedBudgetUsd != nil && *rec.ImpliedBudgetUsd == 25.0 &&
				rec.ReconcileKind == "aligned" {
				seenReconcile = true
			}
		}
	}
	if !seenProj || !seenRecompute || !seenReconcile {
		t.Fatalf("missing expected JSONL log events: projection=%v recompute=%v reconcile=%v", seenProj, seenRecompute, seenReconcile)
	}
	if entries := logger.Query("INFO", "aihub.live_quota", "", 50); len(entries) < 3 {
		t.Fatalf("expected >=3 in-app logger entries for aihub.live_quota, got %d", len(entries))
	}
}

func TestQuotaRefreshStrategy_PlatformAutoRefreshAllSevenPlatforms(t *testing.T) {
	homeDir := t.TempDir()
	dataDir := t.TempDir()
	var codexCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		codexCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"plan_type":"plus","rate_limit":{"primary_window":{"used_percent":20,"reset_at":1899999999,"limit_window_seconds":18000}}}`))
	}))
	defer srv.Close()

	rt := NewRuntimeWithHome(foundation.AppPaths{DataDir: dataDir}, homeDir, nil, nil, nil, nil)
	defer rt.Shutdown(t.Context())
	rt.providers.Codex.UsageURL = srv.URL
	rt.providers.Codex.SubscriptionsURL = ""

	// 验证默认七平台均开启自动刷新
	defStrat := rt.currentRefreshStrategy()
	for _, p := range allAIHubRefreshPlatforms {
		if !isPlatformAutoRefreshEnabled(defStrat, p) {
			t.Fatalf("expected platform %s auto refresh enabled by default", p)
		}
	}

	nowMs := time.Now().UnixMilli()
	rt.repo.Lock()
	rt.repo.StateLocked().CodexAccounts = []storedCodexAccount{{
		ID: "cdx-p", Email: "plat@example.com", AuthMode: "oauth", PlanType: "PLUS",
		AccessTokenSealed: "tok-p", LastRefreshedAt: nowMs - 60_000,
	}}
	rt.repo.StateLocked().TraeAccounts = []storedTraeAccount{{ID: "trae-1", Email: "t@example.com"}}
	rt.repo.StateLocked().QoderAccounts = []storedQoderAccount{{ID: "qoder-1", Email: "q@example.com"}}
	rt.repo.StateLocked().KiroAccounts = []storedKiroAccount{{ID: "kiro-1", Email: "k@example.com"}}
	rt.repo.StateLocked().CursorAccounts = []storedCursorAccount{{ID: "cursor-1", Email: "c@example.com"}}
	rt.repo.StateLocked().ActiveAccountIDs[PlatformCodex] = "cdx-p"
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy = defaultQuotaRefreshStrategySettings()
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy.PlatformAutoRefresh[PlatformCodex] = false
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy.PlatformAutoRefresh[PlatformTrae] = false
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy.PlatformAutoRefresh[PlatformKiro] = false
	rt.repo.Unlock()

	// 1. 先检查新四平台后台巡检列表（bgOnly=true）严格排除被禁用的 Trae/Kiro，保留 Qoder/Cursor；而手动刷新（bgOnly=false）不受阻断
	rt.repo.RLock()
	bgTargets := rt.appendNewPlatformRefreshTargetsLocked("all", nil, true)
	manualTargets := rt.appendNewPlatformRefreshTargetsLocked("all", nil, false)
	rt.repo.RUnlock()
	if len(bgTargets) != 2 {
		t.Fatalf("expected only 2 enabled background targets (qoder+cursor), got %d: %+v", len(bgTargets), bgTargets)
	}
	if len(manualTargets) != 4 {
		t.Fatalf("expected all 4 manual refresh targets unaffected by PlatformAutoRefresh, got %d", len(manualTargets))
	}

	// 2. Codex 被分平台禁用后，前台与后台自动刷新均跳过（0 次远端请求）
	_, fgCount := rt.RefreshActiveOnForeground(t.Context(), "all")
	rt.refreshActiveAccountsOnly(t.Context())
	rt.refreshAllBackground(t.Context())
	if fgCount != 0 || codexCalls.Load() != 0 {
		t.Fatalf("PlatformAutoRefresh[codex]=false must skip foreground/background refresh, fg=%d calls=%d", fgCount, codexCalls.Load())
	}

	// 3. 重新启用 Codex 分平台开关后，前台刷新立即恢复生效
	rt.repo.Lock()
	rt.repo.StateLocked().Settings.QuotaRefreshStrategy.PlatformAutoRefresh[PlatformCodex] = true
	rt.repo.Unlock()
	_, fgOn := rt.RefreshActiveOnForeground(t.Context(), PlatformCodex)
	if fgOn != 1 || codexCalls.Load() != 1 {
		t.Fatalf("re-enabling PlatformAutoRefresh[codex]=true must allow refresh, fg=%d calls=%d", fgOn, codexCalls.Load())
	}
}

func TestQuotaRefreshStrategy_CustomProfilePreservedAcrossPresetSwitch(t *testing.T) {
	homeDir := t.TempDir()
	dataDir := t.TempDir()
	dbPath := filepath.Join(dataDir, "mote.db")
	store, err := persistence.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("open store failed: %v", err)
	}
	rt := NewRuntimeWithHome(foundation.AppPaths{DataDir: dataDir, DBPath: dbPath}, homeDir, store, nil, nil, nil)

	customStrat := defaultQuotaRefreshStrategySettings()
	customStrat.Mode = "custom"
	customStrat.LocalPollSeconds = 10
	customStrat.FloorClampPct = 3
	customStrat.PlatformAutoRefresh[PlatformKiro] = false
	active15 := 15
	auto60 := 60
	planFilter := []string{"PRO"}
	if _, err := rt.UpdateSettings(context.Background(), SettingsPatchInput{
		ActiveRefreshMinutes:   &active15,
		AutoRefreshMinutes:     &auto60,
		CodexRefreshPlanFilter: &planFilter,
		QuotaRefreshStrategy:   &customStrat,
	}); err != nil {
		t.Fatalf("save custom mode failed: %v", err)
	}

	// 切换回预设 hybrid 保存，已保存的 custom profile 必须独立保留
	hybridStrat := defaultQuotaRefreshStrategySettings()
	hybridStrat.Mode = "hybrid"
	active0 := 0
	auto30 := 30
	emptyFilter := []string{}
	if _, err := rt.UpdateSettings(context.Background(), SettingsPatchInput{
		ActiveRefreshMinutes:   &active0,
		AutoRefreshMinutes:     &auto30,
		CodexRefreshPlanFilter: &emptyFilter,
		QuotaRefreshStrategy:   &hybridStrat,
	}); err != nil {
		t.Fatalf("save hybrid preset failed: %v", err)
	}
	rt.Shutdown(t.Context())
	_ = store.Close()

	// 重新加载后校验当前生效为 hybrid，同时 QuotaRefreshCustomProfile 完整保留 custom 配置
	store2, err := persistence.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("reopen store failed: %v", err)
	}
	defer func() { _ = store2.Close() }()
	rt2 := NewRuntimeWithHome(foundation.AppPaths{DataDir: dataDir, DBPath: dbPath}, homeDir, store2, nil, nil, nil)
	defer rt2.Shutdown(t.Context())
	snap := rt2.Snapshot()
	if snap.Settings.QuotaRefreshStrategy.Mode != "hybrid" {
		t.Fatalf("expected active mode hybrid, got %s", snap.Settings.QuotaRefreshStrategy.Mode)
	}
	cp := snap.Settings.QuotaRefreshCustomProfile
	if cp == nil {
		t.Fatalf("expected QuotaRefreshCustomProfile to be preserved across preset switch and reload")
	}
	if cp.ActiveRefreshMinutes != 15 || cp.AutoRefreshMinutes != 60 || cp.QuotaRefreshStrategy.LocalPollSeconds != 10 || cp.QuotaRefreshStrategy.FloorClampPct != 3 {
		t.Fatalf("unexpected custom profile values after reload: %+v", cp)
	}
	if cp.QuotaRefreshStrategy.PlatformAutoRefresh[PlatformKiro] {
		t.Fatalf("expected Kiro=false preserved in custom profile")
	}
}
