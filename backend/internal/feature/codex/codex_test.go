package codex

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/runtime"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/persistence"
)

func TestCodexPluginAPIKeySwitchAndRolloutScanner(t *testing.T) {
	dir := t.TempDir()
	vault, err := persistence.OpenSecretVault(filepath.Join(dir, "vault.key"))
	if err != nil {
		t.Fatalf("vault: %v", err)
	}
	plug := New()
	rt, err := runtime.NewRuntimeWithHome(dir, foundation.AppPaths{DataDir: dir}, nil, vault, nil, nil, plug)
	if err != nil {
		t.Fatalf("runtime: %v", err)
	}
	defer rt.Close()

	ctx := context.Background()
	acc, err := plug.UpsertAPIKey(ctx, APIKeyInput{
		Name: "My Key", APIKey: "sk-proj-testkey1234567890", BaseURL: "https://api.example.com/v1", Model: "gpt-5.3-codex",
	})
	if err != nil {
		t.Fatalf("UpsertAPIKey: %v", err)
	}

	restart := false
	res, err := rt.SwitchAccount(ctx, PlatformID, acc.ID, spi.SwitchOptions{RestartClient: &restart})
	if err != nil {
		t.Fatalf("SwitchAccount: %v", err)
	}
	if res.AccountID != acc.ID {
		t.Fatalf("unexpected switch result: %+v", res)
	}
	raw, err := os.ReadFile(filepath.Join(dir, ".codex", "auth.json"))
	if err != nil || len(raw) == 0 {
		t.Fatalf("expected auth.json written, err=%v", err)
	}

	// Verify Rollout JSONL anti-double-counting parser
	sessDir := filepath.Join(dir, ".codex", "sessions")
	_ = os.MkdirAll(sessDir, 0o700)
	jsonl := `{"type":"session_meta","timestamp":"2026-12-06T10:00:00Z","payload":{"id":"s1","cwd":"D:\\proj","model":"gpt-5.3-codex"}}
{"type":"event_msg","timestamp":"2026-12-06T10:01:00Z","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":10000,"cached_input_tokens":8000,"output_tokens":500}}}}
{"type":"event_msg","timestamp":"2026-12-06T10:02:00Z","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":10000,"cached_input_tokens":8000,"output_tokens":500}}}}
{"type":"event_msg","timestamp":"2026-12-06T10:03:00Z","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":15000,"cached_input_tokens":12000,"output_tokens":900}}}}
`
	_ = os.WriteFile(filepath.Join(sessDir, "rollout-1.jsonl"), []byte(jsonl), 0o600)
	scanRes, err := plug.ScanOrFetchEvents(ctx, spi.UsageScanReq{ForceReparseAll: true})
	if err != nil || len(scanRes.Events) != 2 {
		t.Fatalf("expected 2 deduplicated rollout events, got %d (%v)", len(scanRes.Events), err)
	}
	if scanRes.Events[0].InputTokens != 1000 || scanRes.Events[0].CacheReadTokens != 4000 || scanRes.Events[0].OutputTokens != 400 {
		t.Fatalf("delta anti-double-count wrong: %+v", scanRes.Events[0])
	}

	// Verify AutoGuard 5h threshold
	_ = rt.Repo.SavePlatformSettings(ctx, PlatformID, hostenv.MustMarshalJSON(Settings{
		AutoSwitch: AutoSwitchConfig{AutoSwitchEnabled: true, PrimaryThreshold: 20, SecondaryThreshold: 10, ScopeMode: "all"},
	}))
	aLow := spi.StoredAccount{ID: "c1", Platform: PlatformID, Payload: hostenv.MustMarshalJSON(Payload{AuthMode: "oauth"}), Quota: hostenv.MustMarshalJSON(Quota{HourlyPresent: true, HourlyPercentage: 10, WeeklyPresent: true, WeeklyPercentage: 80})}
	aHigh := spi.StoredAccount{ID: "c2", Platform: PlatformID, Payload: hostenv.MustMarshalJSON(Payload{AuthMode: "oauth"}), Quota: hostenv.MustMarshalJSON(Quota{HourlyPresent: true, HourlyPercentage: 90, WeeklyPresent: true, WeeklyPercentage: 85})}
	dec := plug.EvaluateAutoGuard(ctx, []spi.StoredAccount{aLow, aHigh}, "c1", time.Now().UnixMilli())
	if !dec.ShouldSwitch || dec.CandidateID != "c2" {
		t.Fatalf("expected autoguard switch to c2, got %+v", dec)
	}
}

func TestCodexLiveProjectionSmartRefreshPlanFilterAndWindowBudgets(t *testing.T) {
	dir := t.TempDir()
	vault, err := persistence.OpenSecretVault(filepath.Join(dir, "vault.key"))
	if err != nil {
		t.Fatalf("vault: %v", err)
	}
	plug := New()
	rt, err := runtime.NewRuntimeWithHome(dir, foundation.AppPaths{DataDir: dir}, nil, vault, nil, nil, plug)
	if err != nil {
		t.Fatalf("runtime: %v", err)
	}
	defer rt.Close()
	ctx := context.Background()

	// 1. RefreshPlanFilter + 跳过 API Key / DeviceRestricted / TokenRevoked
	_ = rt.Repo.SavePlatformSettings(ctx, PlatformID, hostenv.MustMarshalJSON(Settings{
		RefreshPlanFilter: []string{"PRO", "PLUS"},
		SmartRefresh: CodexSmartRefreshSettings{
			Enabled: true, Drop5hPct: 10, DropWeeklyPct: 5, MinCooldownSeconds: 90, MaxHourlyRefreshes: 10,
		},
	}))
	if plug.ShouldAutoRefreshAccount(ctx, spi.StoredAccount{ID: "k1", Payload: hostenv.MustMarshalJSON(Payload{AuthMode: "apikey"})}, false) {
		t.Fatalf("expected apikey skipped")
	}
	if plug.ShouldAutoRefreshAccount(ctx, spi.StoredAccount{ID: "f1", Payload: hostenv.MustMarshalJSON(Payload{AuthMode: "oauth", PlanType: "free"})}, false) {
		t.Fatalf("expected free skipped when RefreshPlanFilter=[PRO,PLUS]")
	}
	if !plug.ShouldAutoRefreshAccount(ctx, spi.StoredAccount{ID: "p1", Payload: hostenv.MustMarshalJSON(Payload{AuthMode: "oauth", PlanType: "plus"})}, false) {
		t.Fatalf("expected plus allowed when RefreshPlanFilter=[PRO,PLUS]")
	}

	// 2. 分套餐先验预算 + 5h/7d 独立窗口统计
	nowMs := time.Now().UnixMilli()
	c5h, cOld := 12.0, 30.0
	proAcc := spi.StoredAccount{
		ID: "pro1", Platform: PlatformID, Identity: "pro@codex.dev",
		Payload: hostenv.MustMarshalJSON(Payload{AuthMode: "oauth", PlanType: "pro"}),
		Quota: hostenv.MustMarshalJSON(Quota{
			HourlyPresent: true, HourlyPercentage: 80, HourlyResetAt: nowMs + 3*3600*1000,
			WeeklyPresent: true, WeeklyPercentage: 90, WeeklyResetAt: nowMs + 5*24*3600*1000,
			UpdatedAt: nowMs - 30*60*1000,
		}),
	}
	events := []spi.UsageEvent{
		{ID: "e5h", AccountEmail: "pro@codex.dev", TimestampMs: nowMs - 10*60*1000, Model: "gpt-5.3-codex", InputTokens: 5000, OutputTokens: 1000, CostUsd: &c5h, Status: "success"},
		{ID: "e7d", AccountEmail: "pro@codex.dev", TimestampMs: nowMs - 24*3600*1000, Model: "gpt-5.3-codex", InputTokens: 9000, OutputTokens: 2000, CostUsd: &cOld, Status: "success"},
	}
	sum := plug.BuildAccountUsageSummary(ctx, proAcc, events, plug.PricingRates(), "standard", nowMs)
	if sum.PredictedWeeklyUsd < 1000 {
		t.Fatalf("expected Pro weekly prior budget ~$1200, got %.2f", sum.PredictedWeeklyUsd)
	}
	if len(sum.Buckets) < 2 {
		t.Fatalf("expected 5h and 7d bucket estimates, got %+v", sum.Buckets)
	}
	var est5h, est7d *spi.BucketEstimate
	for i := range sum.Buckets {
		if sum.Buckets[i].BucketKey == "5h" {
			est5h = &sum.Buckets[i]
		} else if sum.Buckets[i].BucketKey == "7d" {
			est7d = &sum.Buckets[i]
		}
	}
	if est5h == nil || est7d == nil || est5h.ObservedCostUsd >= est7d.ObservedCostUsd {
		t.Fatalf("expected independent 5h ($12) < 7d ($42) observed cost, got 5h=%+v 7d=%+v", est5h, est7d)
	}

	// 3. ProjectLiveQuota 幂等 + ClearLiveQuota + EvaluateSmartRefresh 触发与冷却
	savedAcc, _, err := rt.Repo.UpsertAccount(ctx, spi.UpsertAccountCmd{
		Platform: PlatformID, Identity: "plus@codex.dev",
		Payload: hostenv.MustMarshalJSON(Payload{AuthMode: "oauth", PlanType: "plus"}),
		Quota: hostenv.MustMarshalJSON(Quota{
			HourlyPresent: true, HourlyPercentage: 80, HourlyResetAt: nowMs + 3*3600*1000,
			WeeklyPresent: true, WeeklyPercentage: 90, WeeklyResetAt: nowMs + 5*24*3600*1000,
			UpdatedAt: nowMs - 30*60*1000,
		}),
		SetActive: true,
	})
	if err != nil {
		t.Fatalf("upsert plus: %v", err)
	}
	// 写入真实 rollout JSONL + 时间线归因，模拟 PLUS 账号 5h 约 $4.8 消费（20% 跌幅，超 10% 阈值）
	rt.Usage.Timeline.Record(PlatformID, "plus@codex.dev", nowMs-30*60*1000, 1)
	sessDir := filepath.Join(dir, ".codex", "sessions")
	_ = os.MkdirAll(sessDir, 0o700)
	ts1 := time.UnixMilli(nowMs - 120_000).UTC().Format(time.RFC3339)
	ts2 := time.UnixMilli(nowMs - 60_000).UTC().Format(time.RFC3339)
	// output_tokens=400_000 @ $12/M = $4.80 (PLUS 5h prior $24 -> 20% drop)
	rollout := `{"type":"session_meta","timestamp":"` + ts1 + `","payload":{"id":"s-live","model":"gpt-5.3-codex"}}` + "\n" +
		`{"type":"event_msg","timestamp":"` + ts2 + `","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":10000,"cached_input_tokens":0,"output_tokens":400000}}}}` + "\n"
	if err := os.WriteFile(filepath.Join(sessDir, "rollout-live.jsonl"), []byte(rollout), 0o600); err != nil {
		t.Fatalf("write rollout: %v", err)
	}

	q1Bytes, changed1 := plug.ProjectLiveQuota(ctx, savedAcc, nowMs)
	if !changed1 {
		t.Fatalf("first codex ProjectLiveQuota expected changed=true")
	}
	var q1 Quota
	_ = json.Unmarshal(q1Bytes, &q1)
	if q1.HourlyPercentage >= 80 || q1.HourlyRemotePercentage == nil || *q1.HourlyRemotePercentage != 80 {
		t.Fatalf("expected codex 5h projected < 80 with HourlyRemotePercentage=80, got %+v", q1)
	}
	savedAcc.Quota = q1Bytes
	q2Bytes, changed2 := plug.ProjectLiveQuota(ctx, savedAcc, nowMs+1000)
	if changed2 {
		var q2 Quota
		_ = json.Unmarshal(q2Bytes, &q2)
		if q2.HourlyPercentage != q1.HourlyPercentage {
			t.Fatalf("codex double-subtraction bug: first=%d second=%d", q1.HourlyPercentage, q2.HourlyPercentage)
		}
	}

	// EvaluateSmartRefresh 应触发并在 90s 冷却内拦截二次触发
	if ok, _ := plug.EvaluateSmartRefresh(ctx, savedAcc, nowMs); !ok {
		t.Fatalf("expected Codex EvaluateSmartRefresh trigger at ~20%% drop (threshold 10%%)")
	}
	if ok, _ := plug.EvaluateSmartRefresh(ctx, savedAcc, nowMs+30*1000); ok {
		t.Fatalf("expected Codex EvaluateSmartRefresh blocked within 90s cooldown")
	}

	// ClearLiveQuota 还原 80%
	clrBytes, clrOk := plug.ClearLiveQuota(ctx, savedAcc)
	if !clrOk {
		t.Fatalf("expected ClearLiveQuota=true")
	}
	var qClr Quota
	_ = json.Unmarshal(clrBytes, &qClr)
	if qClr.HourlyPercentage != 80 || qClr.HourlyLive != nil {
		t.Fatalf("expected restored HourlyPercentage=80, got %+v", qClr)
	}
}
