package antigravity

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
	"mote/backend/internal/core/process"
)

func newTestAntigravityPlugin(t *testing.T) (*Plugin, *runtime.Runtime, string) {
	t.Helper()
	root := t.TempDir()
	vault, err := persistence.OpenSecretVault(filepath.Join(root, "vault.key"))
	if err != nil {
		t.Fatalf("vault: %v", err)
	}
	p := New()
	rt, err := runtime.NewRuntimeWithHome(root, foundation.AppPaths{DataDir: root}, nil, vault, nil, nil, p)
	if err != nil {
		t.Fatalf("runtime: %v", err)
	}
	t.Cleanup(func() { rt.Close() })
	return p, rt, root
}

func TestProtobufUnifiedOAuthRoundTrip(t *testing.T) {
	info := agCreateOAuthInfo("ya29.access", "1//refresh-test", time.Now().Unix()+3600, false, "id.tok", "dev@gmail.com")
	topic := agCreateUnifiedTopicEntry(agOAuthTokenSentinelKey, info)
	got := agExtractRefreshTokenFromUnifiedOAuth(topic)
	if got != "1//refresh-test" {
		t.Fatalf("expected 1//refresh-test, got %q", got)
	}
	removed, err := agRemoveUnifiedTopicEntry(topic, agOAuthTokenSentinelKey)
	if err != nil || agExtractRefreshTokenFromUnifiedOAuth(removed) != "" {
		t.Fatalf("expected removed sentinel, err=%v", err)
	}
	userTopic := agCreateUnifiedTopicEntry(agUserStatusSentinelKey, agCreateMinimalUserStatusPayload("dev@gmail.com"))
	if email := agExtractUserStatusEmail(userTopic); email != "dev@gmail.com" {
		t.Fatalf("expected dev@gmail.com, got %q", email)
	}
}

func TestParseCLIUsageAndProjectAccount(t *testing.T) {
	raw := []byte(`{
		"status": "SUCCESS",
		"command": {
			"name": "/usage",
			"data": {
				"groups": [{
					"buckets": [
						{"id": "gemini-carbon-5h", "window": "5h", "remaining_fraction": 0.72, "reset_time": "2099-01-01T00:00:00Z"},
						{"id": "3p-weekly", "window": "weekly", "remaining_fraction": 0.45, "reset_time": "2099-01-07T00:00:00Z"}
					]
				}]
			}
		}
	}`)
	q, qErr := parseAgyCLIUsageOutput(raw, nil, true)
	if qErr != nil || q == nil || len(q.Buckets) != 2 {
		t.Fatalf("parseAgyCLIUsageOutput failed: q=%+v err=%+v", q, qErr)
	}
	p, _, _ := newTestAntigravityPlugin(t)
	q.SubscriptionTier = "PRO"
	acc := spi.StoredAccount{
		ID: "ag_1", Platform: PlatformID, Identity: "dev@gmail.com",
		Quota: hostenv.MustMarshalJSON(q),
	}
	proj := p.ProjectAccount(acc, time.Now().UnixMilli())
	if proj.PlanLabel != "PRO" || proj.RemainingPct == nil || *proj.RemainingPct != 45 || proj.PrimaryMetric != "72%/45%" {
		t.Fatalf("unexpected projection: %+v", proj)
	}
}

func TestClaimImportItemAndValidationURL(t *testing.T) {
	p, _, _ := newTestAntigravityPlugin(t)
	cmd, ok, err := p.ClaimImportItem(map[string]any{
		"email": "User@Gmail.com", "refresh_token": "1//0gABCDEF", "project_id": "proj-123",
	}, "")
	if err != nil || !ok || cmd.Identity != "user@gmail.com" {
		t.Fatalf("ClaimImportItem failed: ok=%v err=%v cmd=%+v", ok, err, cmd)
	}
	u := formatGoogleValidationURL("https://accounts.google.com/v3/signin/challenge?authuser=0", "user@gmail.com")
	if u == "" || u == "https://accounts.google.com/v3/signin/challenge?authuser=0" {
		t.Fatalf("expected authuser/login_hint injected, got %q", u)
	}
}

func TestRefreshAccountViaMockCLI(t *testing.T) {
	p, _, root := newTestAntigravityPlugin(t)
	fakeBin := filepath.Join(root, "agy.exe")
	_ = os.WriteFile(fakeBin, []byte("fake"), 0o755)
	p.AgyBinaryOverride = fakeBin
	p.AgyRunner = func(_ context.Context, _ string, args []string, workDir string, _ []string, _ []string) (process.CaptureResult, error) {
		if len(args) > 0 && args[0] == "--version" {
			return process.CaptureResult{ExitCode: 0, Stdout: []byte("agy 1.5.25\n")}, nil
		}
		if len(args) > 0 && args[0] == "usage" {
			logPath := filepath.Join(workDir, ".gemini", "antigravity-cli", "cli.log")
			_ = os.WriteFile(logPath, []byte("composite_token_storage.go:12 Using file-based token storage\nserver_oauth.go:99 applyAuthResult: email=dev@gmail.com\n"), 0o600)
			out := `{"status":"SUCCESS","command":{"name":"/usage","data":{"groups":[{"buckets":[{"id":"gemini-5h","window":"5h","remaining_fraction":0.85,"reset_time":"2099-01-01T00:00:00Z"}]}]}}}`
			return process.CaptureResult{ExitCode: 0, Stdout: []byte(out)}, nil
		}
		return process.CaptureResult{ExitCode: 1}, nil
	}
	acc := spi.StoredAccount{
		ID: "ag_1", Platform: PlatformID, Identity: "dev@gmail.com",
		CredentialsSealed: p.sealCredentials(Credentials{AccessToken: "at", RefreshToken: "1//rt"}),
	}
	mut, err := p.RefreshAccount(context.Background(), acc, true)
	if err != nil {
		t.Fatalf("RefreshAccount via mock CLI failed: %v", err)
	}
	var q Quota
	if err := json.Unmarshal(mut.Quota, &q); err != nil || len(q.Buckets) != 1 || q.Buckets[0].Percentage != 85 {
		t.Fatalf("unexpected quota: %s", string(mut.Quota))
	}
}

func TestSmartRefreshConservativePresetsAndFloor(t *testing.T) {
	def := DefaultSettings().SmartRefresh
	if def.Profile != "balanced" || def.MinCooldownSeconds != 300 || def.MaxHourlyRefreshes != 6 ||
		def.UltraLite5hDropPct != 15 || def.UltraLiteWeeklyDropPct != 5 ||
		def.Ultra5hDropPct != 10 || def.UltraWeeklyDropPct != 3 ||
		def.Pro5hDropPct != 20 || def.ProWeeklyDropPct != 8 || !def.LowQuotaAccelerate {
		t.Fatalf("unexpected balanced defaults: %+v", def)
	}

	cons := PresetSmartRefreshSettings("conservative")
	if cons.MinCooldownSeconds != 600 || cons.MaxHourlyRefreshes != 4 ||
		cons.UltraLite5hDropPct != 25 || cons.UltraLiteWeeklyDropPct != 8 ||
		cons.Ultra5hDropPct != 15 || cons.UltraWeeklyDropPct != 5 ||
		cons.Pro5hDropPct != 30 || cons.ProWeeklyDropPct != 12 || cons.LowQuotaAccelerate {
		t.Fatalf("unexpected conservative preset: %+v", cons)
	}

	sens := PresetSmartRefreshSettings("sensitive")
	if sens.MinCooldownSeconds != 180 || sens.MaxHourlyRefreshes != 10 ||
		sens.UltraLite5hDropPct != 10 || sens.UltraLiteWeeklyDropPct != 3 ||
		sens.Ultra5hDropPct != 6 || sens.UltraWeeklyDropPct != 2 ||
		sens.Pro5hDropPct != 15 || sens.ProWeeklyDropPct != 5 || !sens.LowQuotaAccelerate {
		t.Fatalf("unexpected sensitive preset: %+v", sens)
	}

	normCustom := NormalizeSettings(Settings{
		SmartRefresh: SmartRefreshSettings{
			Enabled: true, Profile: "custom", MinCooldownSeconds: 60, MaxHourlyRefreshes: 99,
		},
	}).SmartRefresh
	if normCustom.MinCooldownSeconds != 180 || normCustom.MaxHourlyRefreshes != 20 {
		t.Fatalf("expected custom cooldown clamped to 180 and hourly cap to 20, got %+v", normCustom)
	}

	// 验证 EvaluateSmartRefresh 按套餐阈值、保守关闭低额加速与冷却硬底线生效
	p, _, _ := newTestAntigravityPlugin(t)
	_ = p.svc.Store.SavePlatformSettings(context.Background(), hostenv.MustMarshalJSON(Settings{
		SmartRefresh: cons,
	}))
	nowMs := int64(1_800_000_000_000)
	lowRem := 0.15
	acc := spi.StoredAccount{
		ID: "ag_1", Platform: PlatformID, Identity: "dev@gmail.com",
		Quota: hostenv.MustMarshalJSON(Quota{
			SubscriptionTier: "ULTRA LITE",
			Buckets: []QuotaBucket{{
				Key: "gemini:5h", Group: "gemini", Period: "5h", Percentage: 15, RemainingFraction: &lowRem,
				Live: &spi.LiveQuotaWindowMeta{Projected: true, EstimatedDropPct: 20},
			}},
		}),
	}
	if ok, _ := p.EvaluateSmartRefresh(context.Background(), acc, nowMs); ok {
		t.Fatalf("conservative preset should not trigger at 20%% drop for 5X ULTRA (threshold 25%%, lowQuotaAccelerate=false)")
	}
	acc.Quota = hostenv.MustMarshalJSON(Quota{
		SubscriptionTier: "ULTRA LITE",
		Buckets: []QuotaBucket{{
			Key: "gemini:5h", Group: "gemini", Period: "5h", Percentage: 15, RemainingFraction: &lowRem,
			Live: &spi.LiveQuotaWindowMeta{Projected: true, EstimatedDropPct: 25},
		}},
	})
	if ok, reason := p.EvaluateSmartRefresh(context.Background(), acc, nowMs); !ok || reason != "5h_drop_threshold" {
		t.Fatalf("expected trigger at 25%% drop, got ok=%v reason=%q", ok, reason)
	}
	if ok, _ := p.EvaluateSmartRefresh(context.Background(), acc, nowMs+300*1000); ok {
		t.Fatalf("expected cooldown block at 300s < 600s")
	}
}
