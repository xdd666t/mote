package kiro

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mote/backend/internal/ai/runtime"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/persistence"
)

func TestKiroHashQuotaSwitchWritebackAndLedger(t *testing.T) {
	hash := computeClientIDHash("https://view.awsapps.com/start")
	if !isValidClientIDHash(hash) {
		t.Fatalf("expected 40-char lowercase hex hash, got %q", hash)
	}

	// Quota parser (credits + free trial bonus)
	q := parseKiroQuota(map[string]any{
		"subscriptionInfo": map[string]any{"subscriptionTitle": "Kiro Pro", "type": "PRO"},
		"usageBreakdownList": []any{
			map[string]any{
				"usageLimitWithPrecision":   500.0,
				"currentUsageWithPrecision": 125.0,
				"freeTrialInfo": map[string]any{
					"usageLimitWithPrecision":   100.0,
					"currentUsageWithPrecision": 20.0,
					"daysRemaining":             12.0,
				},
			},
		},
	})
	if q.PlanName != "Kiro Pro" || !q.HasCredits || q.RemainingPercent != 75 || !q.HasBonus || q.BonusRemaining != 80 {
		t.Fatalf("unexpected parsed quota: %+v", q)
	}

	dir := t.TempDir()
	vault, err := persistence.OpenSecretVault(filepath.Join(dir, "vault.key"))
	if err != nil {
		t.Fatal(err)
	}
	plug := New()
	rt, err := runtime.NewRuntimeWithHome(dir, foundation.AppPaths{DataDir: dir}, nil, vault, nil, nil, plug)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()

	ctx := context.Background()
	cmd := plug.buildUpsertCmd(upsertInput{
		Email: "builder@kiro.dev", UserID: "u_kr_1", LoginProvider: "BuilderId",
		AuthMethod: "IdC", IDCRegion: "us-east-1", IssuerURL: "https://view.awsapps.com/start",
		ClientID: "cid_123", ClientSecret: "csec_secret", AccessToken: "at_1", RefreshToken: "rt_1",
		ExpiresAt: time.Now().Add(time.Hour).UnixMilli(),
	}, "")
	acc, _, err := rt.Repo.UpsertAccount(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}

	restart := false
	res, err := rt.SwitchAccount(ctx, PlatformID, acc.ID, spi.SwitchOptions{RestartClient: &restart})
	if err != nil || res.AccountID != acc.ID {
		t.Fatalf("SwitchAccount failed: res=%+v err=%v", res, err)
	}
	// Verify IdC secret stripped from kiro-auth-token.json and written to <hash>.json
	rawMain, err := os.ReadFile(plug.authTokenPath())
	if err != nil {
		t.Fatal(err)
	}
	var mainDoc map[string]any
	if err := json.Unmarshal(rawMain, &mainDoc); err != nil {
		t.Fatal(err)
	}
	if _, leaked := mainDoc["clientSecret"]; leaked {
		t.Fatalf("expected clientSecret stripped from kiro-auth-token.json")
	}
	if _, err := os.Stat(filepath.Join(plug.ssoCacheDir(), hash+".json")); err != nil {
		t.Fatalf("expected IdC registration file <hash>.json: %v", err)
	}

	st, matched := plug.ReconcileClient(ctx, []spi.StoredAccount{acc}, acc.ID)
	if !st.Detected || matched != acc.ID || st.ActiveLabel != "builder@kiro.dev" {
		t.Fatalf("ReconcileClient mismatch: st=%+v matched=%s", st, matched)
	}
	namedAcc := acc
	namedAcc.DisplayName = "Builder Nick"
	proj := plug.ProjectAccount(namedAcc, time.Now().UnixMilli())
	if proj.Title != "builder@kiro.dev" {
		t.Fatalf("expected email-first Title=builder@kiro.dev, got %q", proj.Title)
	}
	namedRes, err := plug.SwitchAccount(ctx, namedAcc, spi.SwitchOptions{RestartClient: &restart})
	if err != nil || namedRes.AccountLabel != "builder@kiro.dev" {
		t.Fatalf("expected email-first AccountLabel=builder@kiro.dev, got res=%+v err=%v", namedRes, err)
	}
	stNamed, _ := plug.ReconcileClient(ctx, []spi.StoredAccount{namedAcc}, namedAcc.ID)
	if stNamed.ActiveLabel != "builder@kiro.dev" {
		t.Fatalf("expected email-first ActiveLabel=builder@kiro.dev, got %q", stNamed.ActiveLabel)
	}

	// Verify credits ledger delta tracking
	now := time.Now().UnixMilli()
	plug.ledger.Observe(acc.ID, acc.Identity, &Quota{HasCredits: true, CreditsTotal: 500, CreditsUsed: 100, CreditsRemaining: 400, RemainingPercent: 80}, now-24*3600*1000)
	plug.ledger.Observe(acc.ID, acc.Identity, &Quota{HasCredits: true, CreditsTotal: 500, CreditsUsed: 140, CreditsRemaining: 360, RemainingPercent: 72}, now)
	entries := plug.CreditsLedger(ctx, acc.ID)
	if len(entries) != 2 || entries[0].DeltaCredits != 40 {
		t.Fatalf("unexpected ledger entries: %+v", entries)
	}
	burn, days, ok := plug.ledger.BurnStats(acc.ID, &Quota{HasCredits: true, CreditsTotal: 500, CreditsUsed: 140, CreditsRemaining: 360}, now)
	if !ok || burn <= 0 || days <= 0 {
		t.Fatalf("expected positive burn stats, got burn=%v days=%v ok=%v", burn, days, ok)
	}

	san := plug.SanitizeExportAccount(spi.PortableAccount{
		Credentials: json.RawMessage(`{"accessToken":"at","refreshToken":"rt","clientSecret":"cs","authRaw":{"a":1},"profileRaw":{"arn":"a"},"usageRaw":{"big":1}}`),
	}, "encrypted")
	var got map[string]any
	if err := json.Unmarshal(san.Credentials, &got); err != nil {
		t.Fatalf("unmarshal sanitized creds: %v", err)
	}
	if _, leaked := got["usageRaw"]; leaked {
		t.Fatalf("expected usageRaw stripped on Kiro export")
	}
	if got["accessToken"] != "at" || got["clientSecret"] != "cs" || got["profileRaw"] == nil {
		t.Fatalf("expected essential Kiro creds preserved, got %+v", got)
	}
}
