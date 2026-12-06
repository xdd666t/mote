package aihub

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/process"
)

func setupMockAgyRunner(t *testing.T, rt *Runtime, email string, frac5hPtr, fracWeeklyPtr *float64, calls *atomic.Int32) {
	t.Helper()
	rt.providers.Antigravity.AgyBinaryOverride = "mock-agy"
	rt.providers.Antigravity.AgyRunner = func(_ context.Context, _ string, args []string, workDir string, _ []string, _ []string) (process.CaptureResult, error) {
		if len(args) > 0 && args[0] == "--version" {
			return process.CaptureResult{ExitCode: 0, Stdout: []byte("agy 1.6.0\n")}, nil
		}
		if len(args) >= 2 && args[0] == "usage" && args[1] == "--json" {
			calls.Add(1)
			profileDir := filepath.Join(workDir, ".gemini", "antigravity-cli")
			_ = os.MkdirAll(profileDir, 0o700)
			_ = os.WriteFile(filepath.Join(profileDir, "cli.log"), []byte(
				"composite_token_storage.go:12 Using file-based token storage\n"+
					"server_oauth.go:88 applyAuthResult: email="+email+"\n",
			), 0o600)
			f5 := *frac5hPtr
			fw := *fracWeeklyPtr
			now := time.Now()
			payload := map[string]any{
				"status": "SUCCESS",
				"command": map[string]any{
					"name": "usage",
					"data": map[string]any{
						"groups": []any{
							map[string]any{
								"name": "Gemini",
								"buckets": []any{
									map[string]any{"id": "gemini-5h", "window": "5h", "remaining_fraction": f5, "reset_time": now.Add(4 * time.Hour).UTC().Format(time.RFC3339)},
									map[string]any{"id": "gemini-weekly", "window": "weekly", "remaining_fraction": fw, "reset_time": now.Add(6 * 24 * time.Hour).UTC().Format(time.RFC3339)},
								},
							},
						},
					},
				},
			}
			b, _ := json.Marshal(payload)
			return process.CaptureResult{ExitCode: 0, Stdout: b}, nil
		}
		return process.CaptureResult{ExitCode: 0, Stdout: []byte(`{"status":"FAILED"}`)}, nil
	}
}

func TestAGSmartRefresh_TierThresholdsCooldownAndDriftLock(t *testing.T) {
	homeDir := t.TempDir()
	dataDir := t.TempDir()
	rt := NewRuntimeWithHome(foundation.AppPaths{DataDir: dataDir}, homeDir, nil, nil, nil, nil)
	defer rt.Shutdown(t.Context())

	var calls atomic.Int32
	cur5h := 0.90
	curWeekly := 0.98
	setupMockAgyRunner(t, rt, "ultra5x@example.com", &cur5h, &curWeekly, &calls)

	nowMs := time.Now().UnixMilli()
	anchorMs := nowMs - 300_000
	init5h := 0.95
	initWeekly := 0.99

	rt.repo.Lock()
	rt.repo.StateLocked().Settings.AntigravitySmartRefresh = defaultAntigravitySmartRefreshSettings()
	rt.repo.StateLocked().AntigravityAccounts = []storedAntigravityAccount{
		{
			ID:                 "ag-5x",
			Email:              "ultra5x@example.com",
			RefreshTokenSealed: "mock-rt",
			AccessTokenSealed:  "mock-at",
			TokenExpirySec:     time.Now().Unix() + 3600,
			LastRefreshedAt:    anchorMs,
			Quota: &AntigravityQuota{
				SubscriptionTier: "ULTRA LITE",
				Buckets: []AntigravityQuotaBucket{
					{Key: "gemini:5h", Group: "gemini", Period: "5h", Label: "Gemini · 5h", Percentage: 95, RemainingFraction: &init5h, ResetAt: nowMs + 4*3600*1000},
					{Key: "gemini:weekly", Group: "gemini", Period: "weekly", Label: "Gemini · Weekly", Percentage: 99, RemainingFraction: &initWeekly, ResetAt: nowMs + 6*24*3600*1000},
				},
			},
		},
	}
	rt.repo.StateLocked().ActiveAccountIDs[PlatformAntigravity] = "ag-5x"
	rt.repo.Unlock()
	rt.usageEngine.RecordAGTimelineAccount("ultra5x@example.com", anchorMs-60_000, 1)

	// 1. 无新增消费：零网络请求
	triggered, reason := rt.evaluateAntigravitySmartRefreshOnce(t.Context(), nowMs, true)
	if triggered || calls.Load() != 0 {
		t.Fatalf("expected zero refresh when idle, got triggered=%v reason=%s calls=%d", triggered, reason, calls.Load())
	}

	// 2. 写入 $2.00 消费（5x Ultra 5h 先验 $150 -> 1.33%，周 $600 -> 0.33%，均低于 5%/1% 阈值）-> 不触发
	dbPath := filepath.Join(homeDir, ".gemini", "antigravity", "conversations", "conv-smart.db")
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
		// Neon: 200K in ($0.60) + 100K out ($1.50) = $2.10
		{genIdx: 0, stepIdx: 0, tsMs: anchorMs + 30_000, modelEnum: 1535, modelName: "Gemini 4 Neon (XHigh)", reqID: "s-1", inTok: 200_000, outTok: 100_000},
	})
	triggered, reason = rt.evaluateAntigravitySmartRefreshOnce(t.Context(), nowMs, true)
	if triggered || calls.Load() != 0 || reason != "below_threshold" {
		t.Fatalf("expected below_threshold, got triggered=%v reason=%s calls=%d", triggered, reason, calls.Load())
	}

	// 3. 再追加 $4.50 消费，累计 $6.60 => 周估算掉落 6.60/600 = 1.1% (>= 1%) => 精准触发一次官方 agy CLI 刷新！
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
		{genIdx: 0, stepIdx: 0, tsMs: anchorMs + 30_000, modelEnum: 1535, modelName: "Gemini 4 Neon (XHigh)", reqID: "s-1", inTok: 200_000, outTok: 100_000},
		{genIdx: 1, stepIdx: 1, tsMs: anchorMs + 60_000, modelEnum: 1535, modelName: "Gemini 4 Neon (XHigh)", reqID: "s-2", inTok: 500_000, outTok: 200_000}, // $1.50 + $3.00 = $4.50
	})
	triggered, reason = rt.evaluateAntigravitySmartRefreshOnce(t.Context(), nowMs, true)
	if !triggered || calls.Load() != 1 {
		t.Fatalf("expected smart refresh trigger on >=1%% weekly drop, got triggered=%v reason=%s calls=%d", triggered, reason, calls.Load())
	}

	// 4. 立刻再产生 $9 消费，但距离上次触发仅过去 20s (< 90s 硬冷却) => 必须被 cooldown 拦截！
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
		{genIdx: 2, stepIdx: 2, tsMs: nowMs + 10_000, modelEnum: 1535, modelName: "Gemini 4 Neon (XHigh)", reqID: "s-3", inTok: 1_000_000, outTok: 400_000}, // $9.00
	})
	triggered, reason = rt.evaluateAntigravitySmartRefreshOnce(t.Context(), nowMs+20_000, true)
	if triggered || reason != "cooldown" || calls.Load() != 1 {
		t.Fatalf("expected cooldown block, got triggered=%v reason=%s calls=%d", triggered, reason, calls.Load())
	}

	// 5. 冷却满 95s 后触发刷新，但服务端返回与上次相同的 fraction（模拟延迟落账）=> 防漂移死循环锁自动放大至 1.5x！
	triggered, _ = rt.evaluateAntigravitySmartRefreshOnce(t.Context(), nowMs+95_000, true)
	if !triggered || calls.Load() != 2 {
		t.Fatalf("expected second refresh after cooldown, got triggered=%v calls=%d", triggered, calls.Load())
	}
	status := rt.autoCoord.GetAGSmartRefreshStatus(rt.repo.StateLocked().Settings.AntigravitySmartRefresh, "ag-5x", "ultra5x@example.com", nowMs+96_000)
	if status.DriftMultiplier != 1.5 {
		t.Fatalf("expected drift multiplier escalated to 1.5 when fraction unchanged, got %.2f", status.DriftMultiplier)
	}
}

func TestAGSmartRefresh_ProThresholdAndRiskGuardBlock(t *testing.T) {
	homeDir := t.TempDir()
	dataDir := t.TempDir()
	rt := NewRuntimeWithHome(foundation.AppPaths{DataDir: dataDir}, homeDir, nil, nil, nil, nil)
	defer rt.Shutdown(t.Context())

	var calls atomic.Int32
	cur5h := 0.85
	curWeekly := 0.95
	setupMockAgyRunner(t, rt, "prouser@example.com", &cur5h, &curWeekly, &calls)

	nowMs := time.Now().UnixMilli()
	anchorMs := nowMs - 300_000
	init5h := 1.0
	initWeekly := 1.0

	rt.repo.Lock()
	rt.repo.StateLocked().Settings.AntigravitySmartRefresh = defaultAntigravitySmartRefreshSettings()
	rt.repo.StateLocked().AntigravityAccounts = []storedAntigravityAccount{
		{
			ID:                 "ag-pro",
			Email:              "prouser@example.com",
			RefreshTokenSealed: "mock-rt",
			AccessTokenSealed:  "mock-at",
			TokenExpirySec:     time.Now().Unix() + 3600,
			LastRefreshedAt:    anchorMs,
			Quota: &AntigravityQuota{
				SubscriptionTier: "PRO",
				Buckets: []AntigravityQuotaBucket{
					{Key: "gemini:5h", Group: "gemini", Period: "5h", Label: "Gemini · 5h", Percentage: 100, RemainingFraction: &init5h, ResetAt: nowMs + 4*3600*1000},
					{Key: "gemini:weekly", Group: "gemini", Period: "weekly", Label: "Gemini · Weekly", Percentage: 100, RemainingFraction: &initWeekly, ResetAt: nowMs + 6*24*3600*1000},
				},
			},
		},
	}
	rt.repo.StateLocked().ActiveAccountIDs[PlatformAntigravity] = "ag-pro"
	rt.repo.Unlock()
	rt.usageEngine.RecordAGTimelineAccount("prouser@example.com", anchorMs-60_000, 1)

	// 写入 $3.30 消费（PRO 5h 先验 $30 => 11% >= 10%），但先设置 riskGuard 429 平台退避 => 必须阻断！
	dbPath := filepath.Join(homeDir, ".gemini", "antigravity", "conversations", "conv-pro.db")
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
		{genIdx: 0, stepIdx: 0, tsMs: anchorMs + 20_000, modelEnum: 1535, modelName: "Gemini 4 Neon (XHigh)", reqID: "p-1", inTok: 100_000, outTok: 200_000}, // $0.30 + $3.00 = $3.30
	})
	rt.riskGuard.RecordRateLimitOrRisk(PlatformAntigravity, "ag-pro", 5*time.Minute, "antigravity_429", true)

	triggered, reason := rt.evaluateAntigravitySmartRefreshOnce(t.Context(), nowMs, true)
	if triggered || calls.Load() != 0 || reason != "risk_guard:antigravity_429" {
		t.Fatalf("expected riskGuard block, got triggered=%v reason=%s calls=%d", triggered, reason, calls.Load())
	}

	// 解除风控退避后，PRO 5h 掉 11% 精准触发一次刷新
	rt.riskGuard.ClearAccountBackoff(PlatformAntigravity, "ag-pro")
	triggered, reason = rt.evaluateAntigravitySmartRefreshOnce(t.Context(), nowMs+5_000, true)
	if !triggered || calls.Load() != 1 {
		t.Fatalf("expected PRO 5h>=10%% refresh trigger, got triggered=%v reason=%s calls=%d", triggered, reason, calls.Load())
	}
}

func TestAntigravitySmartRefreshStartupFallbackAndCurrencyUpdate(t *testing.T) {
	homeDir := t.TempDir()
	dataDir := t.TempDir()
	rt := NewRuntimeWithHome(foundation.AppPaths{DataDir: dataDir}, homeDir, nil, nil, nil, nil)
	defer rt.Shutdown(t.Context())

	nowMs := time.Now().UnixMilli()
	rt.repo.Lock()
	rt.repo.StateLocked().Settings.AntigravitySmartRefresh = defaultAntigravitySmartRefreshSettings()
	rt.repo.StateLocked().AntigravityAccounts = []storedAntigravityAccount{
		{
			ID:        "ag-5x",
			Email:     "ultra5x@example.com",
			CreatedAt: nowMs - 86_400_000,
			Quota: &AntigravityQuota{
				SubscriptionTier: "ULTRA LITE",
				UpdatedAt:        nowMs,
			},
		},
	}
	rt.repo.StateLocked().ActiveAccountIDs[PlatformAntigravity] = "ag-5x"
	rt.repo.Unlock()

	// 启动首秒尚未执行 evaluateAntigravitySmartRefreshOnce 前，仍应显示 ULTRA LITE 基准预算与阈值
	sum := rt.GetAntigravityUsageSummaries(false)
	if sum.SmartRefresh.Budget5hUsd != 150 || sum.SmartRefresh.BudgetWeeklyUsd != 600 {
		t.Fatalf("expected ULTRA LITE startup prior budgets 150/600, got %.2f/%.2f", sum.SmartRefresh.Budget5hUsd, sum.SmartRefresh.BudgetWeeklyUsd)
	}
	if sum.SmartRefresh.Threshold5hPct != 5 || sum.SmartRefresh.ThresholdWeeklyPct != 1 {
		t.Fatalf("expected ULTRA LITE thresholds 5/1, got %.2f/%.2f", sum.SmartRefresh.Threshold5hPct, sum.SmartRefresh.ThresholdWeeklyPct)
	}

	// 切换币种到 CNY 后应立刻生效并返回 CNY 汇率
	cfg := defaultAntigravitySmartRefreshSettings()
	cfg.DisplayCurrency = "CNY"
	snap, err := rt.UpdateSettings(t.Context(), SettingsPatchInput{AntigravitySmartRefresh: &cfg})
	if err != nil {
		t.Fatalf("UpdateSettings failed: %v", err)
	}
	if snap.Settings.AntigravitySmartRefresh.DisplayCurrency != "CNY" {
		t.Fatalf("expected snapshot DisplayCurrency=CNY, got %q", snap.Settings.AntigravitySmartRefresh.DisplayCurrency)
	}
	sumCNY := rt.GetAntigravityUsageSummaries(false)
	if sumCNY.Currency != "CNY" || sumCNY.FxRate <= 1 {
		t.Fatalf("expected CNY summary with fxRate>1, got currency=%s fxRate=%.2f", sumCNY.Currency, sumCNY.FxRate)
	}
}
