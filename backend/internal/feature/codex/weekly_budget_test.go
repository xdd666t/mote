package codex

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/runtime"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/usage"
	"mote/backend/internal/core/foundation"
)

func TestCodexWeeklyRatio(t *testing.T) {
	p := New()
	p.calibrator = usage.NewQuotaCalibrator("")
	now := time.Now().UnixMilli()
	for _, tc := range []struct {
		remaining         int
		cost, total, left float64
	}{
		{85, 17.24, 114.93, 97.69}, {93, 2.11, 30.14, 28.03}, {99, 0.12, 12, 11.88}, {0, 15, 15, 0},
	} {
		q := Quota{WeeklyPresent: true, WeeklyPercentage: tc.remaining, WeeklyResetAt: now + 86400000, UpdatedAt: now}
		acc := spi.StoredAccount{Identity: "test@example.test", Payload: hostenv.MustMarshalJSON(Payload{PlanType: "team"}), Quota: hostenv.MustMarshalJSON(q)}
		events := []spi.UsageEvent{
			{AccountEmail: acc.Identity, TimestampMs: now - 5000, InputTokens: 1, CostUsd: &tc.cost},
			{AccountEmail: "other", TimestampMs: now - 4000, InputTokens: 1, CostUsd: &tc.cost},
			{AccountEmail: acc.Identity, TimestampMs: now - codexSevenDaysMs, InputTokens: 1, CostUsd: &tc.cost},
		}
		s := p.BuildAccountUsageSummary(t.Context(), acc, events, p.PricingRates(), "standard", now)
		if s.PredictedWeeklyUsd != tc.total || s.RemainingWeeklyUsd != tc.left || s.MetricMode != "usd_budget" || s.EstimatedGapCostUsd != 0 || s.Buckets[0].PredictedTotalUsd != tc.total {
			t.Errorf("remaining %d: got %v / %v, mode %s, gap %v", tc.remaining, s.RemainingWeeklyUsd, s.PredictedWeeklyUsd, s.MetricMode, s.EstimatedGapCostUsd)
		}
	}
}

func TestCodexWeeklyFractionalQuota(t *testing.T) {
	p := New()
	p.calibrator = usage.NewQuotaCalibrator("")
	used := 0.25
	q := normalizeQuota(&usageResponse{RateLimit: &rateLimitInfo{SecondaryWindow: &windowInfo{UsedPercent: &used}}})
	acc := spi.StoredAccount{Identity: "test@example.test", Quota: hostenv.MustMarshalJSON(q)}
	ev := spi.UsageEvent{AccountEmail: acc.Identity, TimestampMs: q.UpdatedAt - 1, Model: "gpt-6.3-astra", OutputTokens: 6250}
	s := p.BuildAccountUsageSummary(t.Context(), acc, []spi.UsageEvent{ev}, p.PricingRates(), "standard", q.UpdatedAt)
	if s.PredictedWeeklyUsd != 100 || s.RemainingWeeklyUsd != 99.75 {
		t.Fatalf("fraction lost: %v / %v", s.RemainingWeeklyUsd, s.PredictedWeeklyUsd)
	}
}

func TestCodexWeeklyRollout(t *testing.T) {
	home := t.TempDir()
	p := New()
	rt, err := runtime.NewRuntimeWithHome(home, foundation.AppPaths{DataDir: home}, nil, nil, nil, nil, p)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	now := time.Now().Truncate(time.Second)
	reset := now.Add(72 * time.Hour).Unix()
	q := Quota{WeeklyPresent: true, WeeklyPercentage: 90, WeeklyResetAt: reset * 1000, UpdatedAt: now.Add(-time.Minute).UnixMilli()}
	acc, _, err := rt.Repo.UpsertAccount(t.Context(), spi.UpsertAccountCmd{Platform: PlatformID, Identity: "test@example.test", Payload: hostenv.MustMarshalJSON(Payload{PlanType: "team"}), Quota: hostenv.MustMarshalJSON(q), SetActive: true})
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, ".codex", "sessions")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name string, seconds, tokens, used int, resetAt int64) {
		ts := now.Add(-time.Duration(seconds) * time.Second).Format(time.RFC3339)
		data := fmt.Sprintf(`{"type":"session_meta","timestamp":"%s","payload":{"id":"%s","model":"gpt-6.3-astra"}}
{"type":"event_msg","timestamp":"%s","payload":{"type":"token_count","info":{"total_token_usage":{"output_tokens":%d}},"rate_limits":{"limit_id":"codex","secondary":{"used_percent":%d,"window_minutes":10080,"resets_at":%d}}}}
`, ts, name, ts, tokens, used, resetAt)
		if err := os.WriteFile(filepath.Join(dir, "rollout-"+name+".jsonl"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("old", 120, 200000, 8, reset)
	write("latest", 30, 175000, 15, reset)
	write("later", 10, 25000, 60, reset+86400)
	// $15 / 15% = $100. The last request adds $1 but its percentage belongs to a different reset.
	raw, changed := p.ProjectLiveQuota(t.Context(), acc, now.UnixMilli())
	if !changed {
		t.Fatal("missing live estimate")
	}
	acc.Quota = raw
	live := decodeQuota(acc)
	if live.WeeklyLive == nil || live.WeeklyLive.BudgetUsd != 100 || live.WeeklyPercentage != 84 || live.WeeklyRemotePercentage == nil || *live.WeeklyRemotePercentage != 90 {
		t.Errorf("projected %d, live %+v", live.WeeklyPercentage, live.WeeklyLive)
	}
	result, err := p.ScanOrFetchEvents(t.Context(), spi.UsageScanReq{})
	if err != nil {
		t.Fatal(err)
	}
	summary := p.BuildAccountUsageSummary(t.Context(), acc, result.Events, p.PricingRates(), "standard", now.UnixMilli())
	if summary.PredictedWeeklyUsd != 100 || summary.RemainingWeeklyUsd != 84 || summary.ObservedCostUsd != 16 {
		t.Errorf("summary %v / %v, spent %v", summary.RemainingWeeklyUsd, summary.PredictedWeeklyUsd, summary.ObservedCostUsd)
	}
	// 用旧格式缓存模拟升级，补读周窗后再次从磁盘加载，账号归属按每次扫描结果判定。
	cache := filepath.Dir(p.scanner.cachePath)
	scanner := newRolloutScanner(cache)
	if len(scanner.files) != 3 {
		t.Fatalf("expected 3 persisted sessions, got %d", len(scanner.files))
	}
	for k, file := range scanner.files {
		file.WeeklyScanned, file.Weekly = false, nil
		scanner.files[k] = file
	}
	scanner.saveCacheSnapshot(scanner.files)
	for range 2 {
		check := New()
		check.scanner = newRolloutScanner(cache)
		events := check.scanner.ScanWithBoundRoots(t.Context(), nil, []boundRolloutRoot{{Dir: filepath.Dir(dir), AccountKey: acc.Identity}}, false)
		if _, used := check.weeklyReading(&q, acc.Identity, events, q.UpdatedAt, now.UnixMilli()); used != 15 {
			t.Errorf("weekly sample not restored: %v", used)
		}
		if _, used := check.weeklyReading(&q, "other", events, q.UpdatedAt, now.UnixMilli()); used != 10 {
			t.Errorf("weekly sample leaked across accounts: %v", used)
		}
	}
}

func TestCodexWeeklyResetAndNoDrop(t *testing.T) {
	p := New()
	p.calibrator = usage.NewQuotaCalibrator("")
	now := time.Now().UnixMilli()
	acc := spi.StoredAccount{Identity: "test@example.test"}
	cost := 5.0
	events := []spi.UsageEvent{
		{AccountEmail: acc.Identity, TimestampMs: now - 5000, InputTokens: 1, CostUsd: &cost},
		{AccountEmail: acc.Identity, TimestampMs: now - 100, InputTokens: 1, CostUsd: &cost},
	}
	for _, q := range []Quota{
		{WeeklyPresent: true, WeeklyPercentage: 70, WeeklyResetAt: now - 1000, UpdatedAt: now - 2000},
		{WeeklyPresent: true, WeeklyPercentage: 100, WeeklyResetAt: now + codexSevenDaysMs - 1000, UpdatedAt: now},
	} {
		acc.Quota = hostenv.MustMarshalJSON(q)
		s := p.BuildAccountUsageSummary(t.Context(), acc, events, p.PricingRates(), "standard", now)
		if s.MetricMode != "usd_spent_only" || s.EstimatedTotalCostUsd != 5 || s.PredictionSource == "calibrated" {
			t.Fatalf("stale or zero denominator: %+v", s)
		}
	}
}

func TestCodexWeeklyMissingHistory(t *testing.T) {
	p := New()
	p.calibrator = usage.NewQuotaCalibrator("")
	now := time.Now().UnixMilli()
	in := usage.QuotaBucketInput{HistoryID: "codex:7d:test", RemainingFraction: 0.9, ResetTimeMs: now + 86400000, WindowMs: codexSevenDaysMs, PriorBudgetUsd: 240}
	p.calibrator.ObserveAndEstimate(in, 0, 0, 0, 0, now-10000)
	in.RemainingFraction = 0.8
	b := p.estimateWeekly(in, 20, 10000, 10, 0, now)
	if b.PredictedTotalUsd != 200 || b.CleanSegmentCount != 1 || b.EstimatedGapCostUsd != 20 || b.ObservedCostUsd != 20 {
		t.Fatalf("expected $20 / 10%% from the measured interval, got %+v", b)
	}
}
