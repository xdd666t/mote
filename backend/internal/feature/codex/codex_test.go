package codex

import (
	"context"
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
