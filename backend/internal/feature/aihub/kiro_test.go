package aihub

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestKiroLocalImportAndSwitchSecretStripping(t *testing.T) {
	rt, _, cleanup := newFourPlatformTestRuntime(t)
	defer cleanup()
	ctx := context.Background()

	ssoDir := rt.kiroSSOCacheDir()
	if err := os.MkdirAll(ssoDir, 0o755); err != nil {
		t.Fatalf("mkdir sso cache: %v", err)
	}
	startURL := "https://view.awsapps.com/start"
	hash1 := computeKiroClientIDHash(startURL)
	reg1 := map[string]any{
		"clientId":     "idc_client_1",
		"clientSecret": "idc_secret_super_sensitive_1",
		"expiresAt":    time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339),
	}
	reg1Bytes, _ := json.Marshal(reg1)
	if err := os.WriteFile(filepath.Join(ssoDir, hash1+".json"), reg1Bytes, 0o600); err != nil {
		t.Fatalf("write reg1: %v", err)
	}
	auth1 := map[string]any{
		"accessToken":  "kiro_access_1",
		"refreshToken": "kiro_refresh_1",
		"authMethod":   "IdC",
		"provider":     "BuilderId",
		"region":       "us-east-1",
		"startUrl":     startURL,
		"clientIdHash": hash1,
		"email":        "kiro1@example.com",
	}
	auth1Bytes, _ := json.Marshal(auth1)
	if err := os.WriteFile(rt.kiroAuthTokenPath(), auth1Bytes, 0o600); err != nil {
		t.Fatalf("write kiro-auth-token.json: %v", err)
	}

	snap, err := rt.ImportLocalWithTarget(ctx, PlatformKiro, "")
	if err != nil {
		t.Fatalf("ImportLocal kiro failed: %v", err)
	}
	if len(snap.KiroAccounts) != 1 || snap.KiroAccounts[0].AuthMethod != "IdC" {
		t.Fatalf("expected 1 IdC kiro account, got %+v", snap.KiroAccounts)
	}
	snapJSON, _ := json.Marshal(snap)
	if strings.Contains(string(snapJSON), "idc_secret_super_sensitive_1") || strings.Contains(string(snapJSON), "kiro_refresh_1") {
		t.Fatalf("public snapshot leaked Kiro credentials")
	}

	startURL2 := "https://corp.awsapps.com/start"
	hash2 := computeKiroClientIDHash(startURL2)
	acc2, err := rt.upsertKiroAccount(ctx, kiroUpsertInput{
		Email:         "kiro2@example.com",
		LoginProvider: "Enterprise",
		AuthMethod:    "IdC",
		IDCRegion:     "us-west-2",
		IssuerURL:     startURL2,
		ClientID:      "idc_client_2",
		ClientIDHash:  hash2,
		ClientSecret:  "idc_secret_2_private",
		AccessToken:   "kiro_access_2",
		RefreshToken:  "kiro_refresh_2",
		ExpiresAt:     time.Now().Add(time.Hour).UnixMilli(),
	})
	if err != nil {
		t.Fatalf("upsert kiro2: %v", err)
	}

	noRestart := false
	res, err := rt.SwitchAccountWithOptions(ctx, SwitchAccountOptions{
		Platform:      PlatformKiro,
		AccountID:     acc2.ID,
		RestartClient: &noRestart,
	})
	if err != nil {
		t.Fatalf("switch kiro2 failed: %v", err)
	}
	if res.SnapshotID == "" {
		t.Fatalf("expected rollback snapshot id")
	}

	// Verify kiro-auth-token.json has accessToken=kiro_access_2 and NO clientSecret
	writtenAuth, err := os.ReadFile(rt.kiroAuthTokenPath())
	if err != nil {
		t.Fatalf("read switched kiro-auth-token.json: %v", err)
	}
	if !strings.Contains(string(writtenAuth), "kiro_access_2") {
		t.Fatalf("switched kiro-auth-token.json missing accessToken")
	}
	if strings.Contains(string(writtenAuth), "idc_secret_2_private") {
		t.Fatalf("kiro-auth-token.json must strip clientSecret")
	}
	// Verify <hash2>.json contains clientId + clientSecret
	writtenReg, err := os.ReadFile(filepath.Join(ssoDir, hash2+".json"))
	if err != nil {
		t.Fatalf("read <clientIdHash>.json: %v", err)
	}
	if !strings.Contains(string(writtenReg), "idc_client_2") || !strings.Contains(string(writtenReg), "idc_secret_2_private") {
		t.Fatalf("client registration file missing IdC fields: %s", string(writtenReg))
	}
}

func TestKiroQuotaParsingAnd403SuspendedBan(t *testing.T) {
	rt, _, cleanup := newFourPlatformTestRuntime(t)
	defer cleanup()
	ctx := context.Background()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		authz := r.Header.Get("Authorization")
		if authz == "Bearer kiro_banned_tok" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"Account TemporarilySuspended due to abuse","reason":"TEMPORARILY_SUSPENDED"}`))
			return
		}
		_, _ = w.Write([]byte(`{
			"subscriptionInfo":{"subscriptionTitle":"KIRO PRO","type":"PRO"},
			"userInfo":{"email":"good@kiro.dev","userId":"u_good"},
			"nextDateReset": 1893456000,
			"usageBreakdownList":[{
				"usageLimitWithPrecision": 500,
				"currentUsageWithPrecision": 125,
				"freeTrialInfo":{
					"usageLimitWithPrecision": 50,
					"currentUsageWithPrecision": 10,
					"freeTrialExpiry": 1893456000
				}
			}]
		}`))
	}))
	defer srv.Close()
	rt.providers.Kiro.MgmtBaseURL = srv.URL

	goodAcc, _ := rt.upsertKiroAccount(ctx, kiroUpsertInput{
		Email: "good@kiro.dev", LoginProvider: "Google", AuthMethod: "social",
		AccessToken: "kiro_good_tok", ExpiresAt: time.Now().Add(time.Hour).UnixMilli(),
	})
	bannedAcc, _ := rt.upsertKiroAccount(ctx, kiroUpsertInput{
		Email: "bad@kiro.dev", LoginProvider: "Github", AuthMethod: "social",
		AccessToken: "kiro_banned_tok", ExpiresAt: time.Now().Add(time.Hour).UnixMilli(),
	})

	snap, err := rt.RefreshAccount(ctx, PlatformKiro, goodAcc.ID, true)
	if err != nil {
		t.Fatalf("refresh good kiro failed: %v", err)
	}
	var foundGood *KiroAccountRecord
	for i := range snap.KiroAccounts {
		if snap.KiroAccounts[i].ID == goodAcc.ID {
			foundGood = &snap.KiroAccounts[i]
		}
	}
	if foundGood == nil || foundGood.Quota == nil || foundGood.Quota.RemainingPercent != 75 || !foundGood.Quota.HasBonus {
		t.Fatalf("unexpected good kiro quota: %+v", foundGood)
	}

	// Refresh banned account -> 403 TemporarilySuspended marks IsBanned=true
	_, _ = rt.RefreshAccount(ctx, PlatformKiro, bannedAcc.ID, true)
	after := rt.Snapshot()
	var foundBad *KiroAccountRecord
	for i := range after.KiroAccounts {
		if after.KiroAccounts[i].ID == bannedAcc.ID {
			foundBad = &after.KiroAccounts[i]
		}
	}
	if foundBad == nil || !foundBad.IsBanned {
		t.Fatalf("expected banned account marked IsBanned=true, got %+v", foundBad)
	}
}
