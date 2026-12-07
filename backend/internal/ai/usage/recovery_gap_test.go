package usage

import (
	"context"
	"math"
	"testing"
	"time"

	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/store"
)

type mockRecoveryPlugin struct {
	*mockUsagePlugin
	probe      spi.UsageSourceProbe
	calibrator *QuotaCalibrator
	rebuilt    int
}

func (m *mockRecoveryPlugin) ProbeLocalUsageSources(_ context.Context) spi.UsageSourceProbe {
	return m.probe
}

func (m *mockRecoveryPlugin) ReconstructHistoricalAttribution(_ context.Context, _ []spi.StoredAccount, _ string, _ []spi.UsageEvent) spi.UsageAttributionReport {
	return spi.UsageAttributionReport{WindowAnchors: 1}
}

func (m *mockRecoveryPlugin) RebuildUsageCalibration(_ context.Context, accs []spi.StoredAccount, _ []spi.UsageEvent, _ []spi.PricingRate, _ string, _ int64) int {
	m.rebuilt++
	return len(accs)
}

func TestGapCalibrationAntiPollutionTierPoolAndReevaluation(t *testing.T) {
	cal := NewQuotaCalibrator(t.TempDir())
	now := time.Now().UnixMilli()
	winMs := int64(7 * 24 * 3600 * 1000)
	resetAt := now + 5*24*3600*1000
	tierKey := "nova::PRO::main::weekly"

	// 1. 干净基线账号：从 100% 消耗到 80%（Δ=20%），本机观测 $40 => 真实周额约 $200（先验 $120，经收缩平滑后上升）
	baseIn := QuotaBucketInput{
		HistoryID: "accA::weekly", TierPoolKey: tierKey, BucketKey: "weekly", PoolKey: "main",
		Period: "weekly", Label: "Weekly", ResetTimeMs: resetAt, WindowMs: winMs, PriorBudgetUsd: 120,
	}
	baseIn.RemainingFraction = 1.0
	cal.ObserveAndEstimate(baseIn, 0, 0, 0, 0, now-3600_000)
	baseIn.RemainingFraction = 0.80
	estA := cal.ObserveAndEstimate(baseIn, 40.0, 2_000_000, 15, 0, now-1800_000)
	if estA.Source != "calibrated" || estA.PredictedTotalUsd <= 165 || estA.PredictedTotalUsd >= 205 {
		t.Fatalf("expected shrinkage-calibrated budget near 180-190, got %+v", estA)
	}

	// 2. 并发跨端污染段：剩余额度再暴跌 50% (0.80 -> 0.30)，但本机仅新增 $2 (4 次请求) => 隐含预算 $4 << 35% 参考值，必须被过滤且不得拉低预算！
	baseIn.RemainingFraction = 0.30
	estPolluted := cal.ObserveAndEstimate(baseIn, 42.0, 2_100_000, 19, 0, now)
	if !estPolluted.HasRemoteGap {
		t.Fatalf("expected suspected remote gap flagged on concurrent huge drop, got %+v", estPolluted)
	}
	if estPolluted.PredictedTotalUsd < 160 {
		t.Fatalf("suspected remote gap polluted weekly budget downwards: %+v", estPolluted)
	}
	if estPolluted.EstimatedGapCostUsd < 50 {
		t.Fatalf("expected gap cost reconstructed for missing 50%% remote consumption, got %+v", estPolluted)
	}

	// 3. 同套餐新账号 B（重装/换机零本地记录，剩余 50%）应继承同套餐群体基准 tier_pool 并推算断层消费
	accBIn := QuotaBucketInput{
		HistoryID: "accB::weekly", TierPoolKey: tierKey, BucketKey: "weekly", PoolKey: "main",
		Period: "weekly", Label: "Weekly", RemainingFraction: 0.50, ResetTimeMs: resetAt, WindowMs: winMs, PriorBudgetUsd: 120,
	}
	estB := cal.EstimateOnly(accBIn, 0, 0, 0, 0, now)
	if estB.Source != "tier_pool" {
		t.Fatalf("expected account B to inherit tier_pool baseline, got %+v", estB)
	}
	if estB.EstimatedGapCostUsd <= 70 {
		t.Fatalf("expected account B 50%% gap cost > $70, got %+v", estB)
	}

	// 4. 重装前误锁解除：账号 C 先在未扫描本地记录时记录了 80% / 0 reqs 导致 RemoteGapLocked=true；
	// 扫描补齐本地 $36 / 15 reqs 后调用 ReevaluateCycleCheckpoints 必须解除误锁并恢复校准！
	accCIn := QuotaBucketInput{
		HistoryID: "accC::weekly", TierPoolKey: "nova::ULTRA::main::weekly", BucketKey: "weekly", PoolKey: "main",
		Period: "weekly", Label: "Weekly", RemainingFraction: 0.80, ResetTimeMs: resetAt, WindowMs: winMs, PriorBudgetUsd: 180,
	}
	cal.ObserveAndEstimate(accCIn, 0, 0, 0, 0, now-600_000)
	reEst := cal.ReevaluateCycleCheckpoints(accCIn, func(_, endMs int64) (float64, int64, int, int) {
		return 36.0, 1_500_000, 15, 0
	}, now)
	if reEst.HasRemoteGap || reEst.Source != "calibrated" {
		t.Fatalf("expected ReevaluateCycleCheckpoints to unlock false RemoteGapLocked and calibrate, got %+v", reEst)
	}
}

func TestMatchWindowStartAnchorsAndAmbiguityGuard(t *testing.T) {
	base := int64(1_796_000_000_000)
	cands := []WindowAnchorCandidate{
		{AccountKey: "alice@example.com", PoolKey: "pool_a", WindowStartMs: base},
		// bob 与 carol 的窗口起点仅相隔 30s (< 120s)，必须双双跳过以防串号
		{AccountKey: "bob@example.com", PoolKey: "pool_a", WindowStartMs: base + 600_000},
		{AccountKey: "carol@example.com", PoolKey: "pool_a", WindowStartMs: base + 630_000},
	}
	events := []spi.UsageEvent{
		{ID: "e1", TimestampMs: base + 12_000, Model: "m-a", AccountEmail: ""},
		{ID: "e2", TimestampMs: base + 610_000, Model: "m-a", AccountEmail: ""},
	}
	hints := MatchWindowStartAnchors(cands, events, func(string) string { return "pool_a" })
	if len(hints) != 1 || hints[0].AccountKey != "alice@example.com" || hints[0].Source != "window_fingerprint" {
		t.Fatalf("expected only unambiguous alice anchor, got %+v", hints)
	}
}

func TestPerAccountUsagePrefsAndSummaryLinkage(t *testing.T) {
	repo, err := store.NewRepository(nil, nil)
	if err != nil {
		t.Fatalf("new repo: %v", err)
	}
	defer repo.Close()
	ctx := context.Background()
	_, _, _ = repo.UpsertAccount(ctx, spi.UpsertAccountCmd{ID: "a1", Platform: "nova", Identity: "a@example.com", SetActive: true})
	_, _, _ = repo.UpsertAccount(ctx, spi.UpsertAccountCmd{ID: "a2", Platform: "nova", Identity: "b@example.com"})

	now := time.Now().UnixMilli()
	plug := &mockUsagePlugin{
		id: "nova",
		events: []spi.UsageEvent{
			// a@example.com: 1 条在 2h 前，1 条在 3 天前
			{ID: "a_recent", TimestampMs: now - 2*3600_000, Model: "claude-sonnet-4-5", AccountEmail: "a@example.com", InputTokens: 10000, OutputTokens: 2000, Status: "success"},
			{ID: "a_old", TimestampMs: now - 72*3600_000, Model: "claude-sonnet-4-5", AccountEmail: "a@example.com", InputTokens: 50000, OutputTokens: 10000, Status: "success"},
			// b@example.com: 1 条在 3 天前
			{ID: "b_old", TimestampMs: now - 72*3600_000, Model: "claude-sonnet-4-5", AccountEmail: "b@example.com", InputTokens: 30000, OutputTokens: 5000, Status: "success"},
		},
	}
	eng := NewEngine(repo, nil, &mockUsageHost{plug: plug})

	p24 := "24h"
	tabReq := "requests"
	saved, err := eng.SetAccountUsagePref(ctx, spi.AccountUsagePrefPatch{
		Platform: "nova", AccountKey: "a@example.com", Preset: &p24, ActiveTab: &tabReq,
	})
	if err != nil || saved.Preset != "24h" || saved.ActiveTab != "requests" {
		t.Fatalf("SetAccountUsagePref failed: err=%v saved=%+v", err, saved)
	}

	res, err := eng.GetSummaries(ctx, "nova", true)
	if err != nil {
		t.Fatalf("GetSummaries failed: %v", err)
	}
	sumA := res.Summaries["a1"]
	sumB := res.Summaries["a2"]
	if sumA.ActivePreset != "24h" || sumA.ActiveRangeLabel != "24h" || sumA.RequestCount != 1 {
		t.Fatalf("expected account A to reflect independent 24h range (1 req), got %+v", sumA)
	}
	if sumB.ActivePreset != "weeklyQuota" || sumB.ActiveRangeLabel != "本轮" || sumB.RequestCount != 3 {
		// mockUsagePlugin.BuildAccountUsageSummary counts len(events) for weeklyQuota default
		t.Fatalf("expected account B to remain on weeklyQuota, got %+v", sumB)
	}
	if math.Abs(sumA.CostUsd-sumA.ObservedCostUsd) > 1e-6 {
		t.Fatalf("expected observed cost synchronized in custom range: %+v", sumA)
	}
}

func TestUsageRecoveryProbeScanDismissAndManualAssign(t *testing.T) {
	repo, err := store.NewRepository(nil, nil)
	if err != nil {
		t.Fatalf("new repo: %v", err)
	}
	defer repo.Close()
	ctx := context.Background()
	_, _, _ = repo.UpsertAccount(ctx, spi.UpsertAccountCmd{ID: "u1", Platform: "nova", Identity: "owner@example.com", SetActive: true})

	now := time.Now().UnixMilli()
	plug := &mockRecoveryPlugin{
		mockUsagePlugin: &mockUsagePlugin{
			id: "nova",
			events: []spi.UsageEvent{
				{ID: "ev1", ConversationID: "conv_orphan_1", TimestampMs: now - 3600_000, Model: "claude-sonnet-4-5", AccountEmail: "", InputTokens: 5000, OutputTokens: 1000, Status: "success"},
			},
		},
		probe: spi.UsageSourceProbe{
			HasLocalData: true, CandidateFiles: 3, TotalBytes: 4096, SourceLabel: "Local DB",
		},
	}
	eng := NewEngine(repo, nil, &mockUsageHost{plug: plug})

	st, err := eng.GetRecoveryStatus(ctx, "all")
	if err != nil || !st.ShouldPrompt || st.TotalFiles != 3 || st.PromptFingerprint == "" {
		t.Fatalf("expected cold-start shouldPrompt=true with 3 files, got err=%v st=%+v", err, st)
	}

	if err := eng.DismissRecoveryPrompt(ctx, st.PromptFingerprint); err != nil {
		t.Fatalf("DismissRecoveryPrompt: %v", err)
	}
	stDismissed, _ := eng.GetRecoveryStatus(ctx, "all")
	if stDismissed.ShouldPrompt {
		t.Fatalf("expected shouldPrompt=false after dismissing same fingerprint")
	}

	runRes, err := eng.RunRecoveryScan(ctx, spi.UsageRecoveryRunReq{Scope: "nova", ForceReparse: true})
	if err != nil || runRes.TotalUnattributed != 1 || plug.rebuilt != 1 {
		t.Fatalf("unexpected recovery scan result: err=%v res=%+v rebuilt=%d", err, runRes, plug.rebuilt)
	}

	assignedRes, err := eng.AssignUnattributedEvents(ctx, "nova", "owner@example.com")
	if err != nil || assignedRes.TotalAttributed != 1 || assignedRes.TotalUnattributed != 0 {
		t.Fatalf("expected manual assignment to attribute orphan conversation, got err=%v res=%+v", err, assignedRes)
	}
}
