package aihub

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"mote/backend/internal/core/process"
	"mote/backend/internal/feature/aihub/hostenv"
)

func TestAntigravityConservativeHybridAndHardStop(t *testing.T) {
	rt, _ := newTestRuntime(t)
	ctx := context.Background()

	var httpHits atomic.Int32
	var fetchModelsHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpHits.Add(1)
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"status":"PERMISSION_DENIED","message":"ACCOUNT_DISABLED: account restricted"}}`))
		case "/v1internal:fetchAvailableModels":
			fetchModelsHits.Add(1)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"models":{}}`))
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()
	rt.providers.Antigravity.DailyURL = srv.URL
	rt.providers.Antigravity.TokenURL = srv.URL + "/token"

	acc, err := rt.upsertAntigravityAccount(ctx, "guard@gmail.com", "Guard User", agTokenResponse{
		AccessToken:  "ag-access-1",
		RefreshToken: "ag-refresh-1",
		ExpiresIn:    3600,
		Scope:        agRequiredAICodeScope,
	}, "")
	if err != nil {
		t.Fatalf("upsert ag failed: %v", err)
	}

	// 1. agy 返回 VALIDATION_REQUIRED / ACCOUNT_DISABLED 时严禁回退 HTTP
	rt.providers.Antigravity.AgyBinaryOverride = "mock-agy"
	rt.providers.Antigravity.AgyRunner = func(_ context.Context, _ string, args []string, _ string, _ []string, _ []string) (process.CaptureResult, error) {
		if len(args) > 0 && args[0] == "--version" {
			return process.CaptureResult{Stdout: []byte("agy 1.6.2\n"), ExitCode: 0}, nil
		}
		return process.CaptureResult{
			Stdout:   []byte(`{"status":"ERROR","error":{"code":"VALIDATION_REQUIRED","message":"account needs verification"}}`),
			ExitCode: 1,
		}, errors.New("exit 1")
	}
	if err = rt.refreshAntigravityAccountWithMode(ctx, acc.ID, true, true); err == nil {
		t.Fatal("expected VALIDATION_REQUIRED error")
	}
	if httpHits.Load() != 0 {
		t.Fatalf("expected 0 HTTP fallback hits on VALIDATION_REQUIRED, got %d", httpHits.Load())
	}

	rt.providers.Antigravity.AgyRunner = func(_ context.Context, _ string, args []string, _ string, _ []string, _ []string) (process.CaptureResult, error) {
		if len(args) > 0 && args[0] == "--version" {
			return process.CaptureResult{Stdout: []byte("agy 1.6.2\n"), ExitCode: 0}, nil
		}
		return process.CaptureResult{
			Stdout:   []byte(`{"status":"ERROR","error":{"code":"ACCOUNT_DISABLED","message":"account disabled"}}`),
			ExitCode: 1,
		}, errors.New("exit 1")
	}
	if err = rt.refreshAntigravityAccountWithMode(ctx, acc.ID, true, true); err == nil {
		t.Fatal("expected ACCOUNT_DISABLED error")
	}
	if httpHits.Load() != 0 {
		t.Fatalf("expected 0 HTTP fallback hits on ACCOUNT_DISABLED, got %d", httpHits.Load())
	}
	afterDis, _ := rt.findAntigravityAccount(acc.ID)
	if afterDis.Quota == nil || !afterDis.Quota.IsForbidden {
		t.Fatalf("expected IsForbidden=true on ACCOUNT_DISABLED, got %+v", afterDis.Quota)
	}

	// 2. agy 缺失时：后台自动刷新(isManual=false)严禁回退 HTTP；手动刷新(isManual=true)单次命中 loadCodeAssist 403 即熔断
	rt.providers.Antigravity.AgyBinaryOverride = ""
	rt.providers.Antigravity.AgyRunner = nil
	if err = rt.refreshAntigravityAccountWithMode(ctx, acc.ID, false, false); err == nil {
		t.Fatal("expected background refresh blocked when agy missing")
	}
	if httpHits.Load() != 0 {
		t.Fatalf("expected 0 HTTP hits for background refresh when agy missing, got %d", httpHits.Load())
	}
	if err = rt.refreshAntigravityAccountWithMode(ctx, acc.ID, true, true); err == nil {
		t.Fatal("expected manual HTTP fallback to fail on 403 ACCOUNT_DISABLED")
	}
	if httpHits.Load() != 1 || fetchModelsHits.Load() != 0 {
		t.Fatalf("expected loadCodeAssist 403 short-circuit (httpHits=1, fetchModelsHits=0), got %d / %d", httpHits.Load(), fetchModelsHits.Load())
	}
}

func TestAntigravityCLILogIdentityStrictVerification(t *testing.T) {
	dir := t.TempDir()
	logDir := filepath.Join(dir, ".gemini", "antigravity-cli")
	_ = os.MkdirAll(logDir, 0o755)
	logPath := filepath.Join(logDir, "cli.log")

	if verifyAgyCLIProfileIdentity(logDir, "alice@example.com") {
		t.Fatal("expected missing cli.log to fail strict identity verification")
	}
	_ = os.WriteFile(logPath, []byte("server_oauth.go: applyAuthResult: email=alice@example.com\n"), 0o600)
	if verifyAgyCLIProfileIdentity(logDir, "alice@example.com") {
		t.Fatal("expected missing file-based token storage marker to fail")
	}
	_ = os.WriteFile(logPath, []byte("composite_token_storage.go: Using file-based token storage\nserver_oauth.go: applyAuthResult: email=bob@example.com\n"), 0o600)
	if verifyAgyCLIProfileIdentity(logDir, "alice@example.com") {
		t.Fatal("expected mismatched email in cli.log to fail")
	}
	_ = os.WriteFile(logPath, []byte("composite_token_storage.go: Using file-based token storage\nserver_oauth.go: applyAuthResult: email=bob@example.com\nserver_oauth.go: applyAuthResult: email=alice@example.com\n"), 0o600)
	if !verifyAgyCLIProfileIdentity(logDir, "alice@example.com") {
		t.Fatal("expected matching last applyAuthResult email + file-based storage marker to pass")
	}
}

func TestAntigravitySwitchGuardWinCredStateDBAndDesktopIsolation(t *testing.T) {
	rt, home := newTestRuntime(t)
	ctx := context.Background()

	// Scope / Project / Preconditions / WinCred 2560B cap
	if missing, warn := checkAntigravityOAuthScope("openid email"); !missing || warn == "" {
		t.Fatalf("expected missing aicode scope warning, got missing=%v warn=%q", missing, warn)
	}
	if missing, _ := checkAntigravityOAuthScope("openid email " + agRequiredAICodeScope); missing {
		t.Fatal("expected valid aicode scope to pass")
	}
	accDirty := storedAntigravityAccount{Email: "user@gmail.com", ProjectID: "aicode-consumers", IsGCPTos: true}
	if !sanitizeAntigravityProjectMetadata(&accDirty) || accDirty.IsGCPTos || accDirty.ProjectID != "" {
		t.Fatalf("expected dirty gmail/consumer metadata sanitized, got %+v", accDirty)
	}
	if err := validateAntigravitySwitchPreconditions(storedAntigravityAccount{ErrorReason: "INVALID_GRANT"}, "rt"); err == nil {
		t.Fatal("expected INVALID_GRANT switch precondition blocked")
	}
	if _, err := agPrepareWinCredPayload(bytes.Repeat([]byte("a"), agWinCredMaxPayloadBytes+1)); err == nil || !strings.Contains(err.Error(), agWinCredTooLargeErrCode) {
		t.Fatalf("expected >2560B WinCred error, got %v", err)
	}

	// state.vscdb: strips authStateWithContextSentinelKey and preserves same-email userStatus
	dbPath := filepath.Join(t.TempDir(), "state.vscdb")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	_, _ = db.Exec(`CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)`)
	oldStatusBytes := pbEncodeString(7, "same@example.com")
	oldStatusBytes = append(oldStatusBytes, pbEncodeString(9, "preserved-custom-marker")...)
	oldTopic := agCreateUnifiedTopicEntry(agUserStatusSentinelKey, oldStatusBytes)
	oldAuth := agCreateUnifiedTopicEntry(agAuthContextSentinelKey, []byte("stale-context"))
	_, _ = db.Exec(`INSERT INTO ItemTable(key,value) VALUES(?,?),(?,?)`,
		"antigravityUnifiedStateSync.userStatus", base64.StdEncoding.EncodeToString(oldTopic),
		"antigravityUnifiedStateSync.oauthToken", base64.StdEncoding.EncodeToString(oldAuth),
	)
	_ = db.Close()

	sameAcc := storedAntigravityAccount{Email: "same@example.com", DisplayName: "Same"}
	if err = injectAntigravityStateDB(ctx, dbPath, sameAcc, "acc-1", "ref-1", "id-1", time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatalf("injectAntigravityStateDB failed: %v", err)
	}
	db, _ = sql.Open("sqlite", dbPath)
	defer db.Close()
	var oauthVal, statusVal string
	_ = db.QueryRow(`SELECT value FROM ItemTable WHERE key='antigravityUnifiedStateSync.oauthToken'`).Scan(&oauthVal)
	_ = db.QueryRow(`SELECT value FROM ItemTable WHERE key='antigravityUnifiedStateSync.userStatus'`).Scan(&statusVal)
	oauthRaw, _ := base64.StdEncoding.DecodeString(oauthVal)
	if bytes.Contains(oauthRaw, []byte(agAuthContextSentinelKey)) {
		t.Fatal("expected authStateWithContextSentinelKey removed from oauthToken topic")
	}
	statusRaw, _ := base64.StdEncoding.DecodeString(statusVal)
	if agExtractUserStatusEmail(statusRaw) != "same@example.com" || !bytes.Contains(statusRaw, []byte(base64.StdEncoding.EncodeToString(oldStatusBytes))) {
		t.Fatal("expected same-email userStatus preserved without clobbering existing fields")
	}

	// Desktop isolation env + dir overlap + language_server support probe
	envList := agDesktopIsolatedEnv(filepath.Join(home, "iso-1"))
	joined := strings.Join(envList, "\n")
	for _, want := range []string{agDesktopForceFileTokenEnv + "=1", "ANTIGRAVITY_GEMINI_DIR=", "JETSKI_OAUTH_TOKEN="} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected isolated env to contain %q", want)
		}
	}
	if err = rt.validateAntigravityInstanceDir(filepath.Join(home, ".gemini", "nested")); err == nil {
		t.Fatal("expected overlapping ~/.gemini instance dir rejected")
	}
	if err = rt.validateAntigravityInstanceDir(filepath.Join(home, "safe-instances", "inst-1")); err != nil {
		t.Fatalf("expected isolated dir allowed, got %v", err)
	}

	// verifyAntigravityDesktopIsolationSupport checks language_server marker when non-isolated
	fakeInstall := t.TempDir()
	fakeExe := filepath.Join(fakeInstall, "Antigravity.exe")
	_ = os.WriteFile(fakeExe, []byte("exe"), 0o755)
	lsBin := filepath.Join(fakeInstall, "language_server_windows_x64.exe")
	_ = os.WriteFile(lsBin, []byte("legacy binary without marker"), 0o755)
	rt.isolatedHost = false
	defer func() { rt.isolatedHost = true }()
	if err = rt.verifyAntigravityDesktopIsolationSupport(fakeExe); err == nil {
		t.Fatal("expected old language_server without AGY_CLI_FORCE_FILE_TOKEN_STORAGE marker rejected")
	}
	_ = os.WriteFile(lsBin, []byte("new binary with "+agDesktopForceFileTokenEnv+" support"), 0o755)
	if err = rt.verifyAntigravityDesktopIsolationSupport(fakeExe); err != nil {
		t.Fatalf("expected new language_server with marker accepted, got %v", err)
	}
}

func TestCodexAntiReusedAuthoritySyncAndSwitchGuards(t *testing.T) {
	rt, home := newTestRuntime(t)
	ctx := context.Background()

	now := time.Now().Unix()
	olderJWT := makeFakeJWT(map[string]any{"email": "a@openai.com", "exp": now + 1800, "https://api.openai.com/auth": map[string]any{"chatgpt_account_id": "acct_a"}})
	newerJWT := makeFakeJWT(map[string]any{"email": "a@openai.com", "exp": now + 7200, "https://api.openai.com/auth": map[string]any{"chatgpt_account_id": "acct_a"}})

	// Older unexpired local JWT must NEVER overwrite newer DB token
	if shouldAdoptLocalCodexSnapshot(olderJWT, "rt-old", now+999, newerJWT, "rt-new", now) {
		t.Fatal("expected older local JWT exp NOT to overwrite newer DB token")
	}
	if !shouldAdoptLocalCodexSnapshot(newerJWT, "rt-new", now+10, olderJWT, "rt-old", now) {
		t.Fatal("expected strictly newer local JWT exp to be adopted")
	}

	// Pre-switch authority rescue: save A with older token, simulate local Codex rotated auth.json, then rescue before switch
	accA, err := rt.upsertCodexFromOAuthTokens(ctx, codexTokenBundle{
		IDToken:      olderJWT,
		AccessToken:  olderJWT,
		RefreshToken: "rt-old",
	}, "acct_a", "")
	if err != nil {
		t.Fatalf("upsert codex A failed: %v", err)
	}
	codexDir := filepath.Join(home, ".codex")
	_ = os.MkdirAll(codexDir, 0o755)
	rotatedAuth, _ := json.Marshal(map[string]any{
		"tokens": map[string]any{
			"id_token":      newerJWT,
			"access_token":  newerJWT,
			"refresh_token": "rt-rotated-by-client",
			"account_id":    "acct_a",
		},
		"last_refresh": time.Now().UTC().Format(time.RFC3339),
	})
	_ = os.WriteFile(filepath.Join(codexDir, "auth.json"), rotatedAuth, 0o600)
	rt.syncActiveCodexAccountBeforeSwitch(ctx)
	rescuedA, _ := rt.findCodexAccount(accA.ID)
	if rt.openSecret(rescuedA.RefreshTokenSealed) != "rt-rotated-by-client" {
		t.Fatalf("expected pre-switch sync to rescue rotated refresh_token, got %q", rt.openSecret(rescuedA.RefreshTokenSealed))
	}

	// Error classification & switch preconditions
	if cls, reauth, revoked, _ := classifyCodexAuthError("refresh_token_reused", ""); cls != codexAuthErrReused || !reauth || !revoked {
		t.Fatalf("unexpected reused classification: %v %v %v", cls, reauth, revoked)
	}
	if cls, reauth, revoked, _ := classifyCodexAuthError("token_revoked", ""); cls != codexAuthErrRevoked || !reauth || !revoked {
		t.Fatalf("unexpected revoked classification: %v %v %v", cls, reauth, revoked)
	}
	if cls, reauth, revoked, _ := classifyCodexAuthError("upstream_502", "proxy timeout 401"); cls != codexAuthErrTransient || reauth || revoked {
		t.Fatalf("expected transient error NOT to mark reauth/revoked: %v %v %v", cls, reauth, revoked)
	}
	if err = validateCodexSwitchPreconditions(storedCodexAccount{AuthMode: "oauth", TokenRevoked: true}); err == nil {
		t.Fatal("expected revoked Codex account blocked before switch")
	}
	if err = validateCodexSwitchPreconditions(storedCodexAccount{AuthMode: "oauth", DeviceRestricted: true}); err == nil {
		t.Fatal("expected device-restricted Codex account blocked before switch")
	}
	if !hostenv.IsExplicitCodexDeviceLimitMessage([]byte(`{"error":{"message":"Device limit reached"}}`)) {
		t.Fatal("expected exact Device limit reached detected")
	}
	if hostenv.IsExplicitCodexDeviceLimitMessage([]byte(`{"error":{"message":"Device limit reached for workspace"}}`)) {
		t.Fatal("expected non-exact fuzzy device message NOT to false-positive")
	}

	// config.toml cli_auth_credentials_store = ephemeral blocks switch; keyring writes WinCred
	_ = os.WriteFile(filepath.Join(codexDir, "config.toml"), []byte("cli_auth_credentials_store = \"ephemeral\"\n"), 0o600)
	if parseCodexCredStoreMode(codexDir) != codexCredStoreEphemeral {
		t.Fatalf("expected ephemeral mode parsed")
	}
	if _, err = rt.writeCodexCredStoreForSwitch(codexDir, filepath.Join(codexDir, "auth.json"), filepath.Join(codexDir, "auth.age"), map[string]any{"tokens": map[string]any{}}); err == nil {
		t.Fatal("expected ephemeral store mode to block disk switch")
	}

	// Subscription fallback endpoint
	subSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"plan_type": "team", "active_until": "2027-01-15T00:00:00Z"})
	}))
	defer subSrv.Close()
	rt.providers.Codex.SubscriptionsURL = subSrv.URL
	subMeta := rt.fetchCodexSubscriptionFallback(ctx, newerJWT, "acct_a")
	if subMeta.PlanType != "team" || subMeta.SubscriptionActiveUntil != "2027-01-15T00:00:00Z" {
		t.Fatalf("unexpected subscription fallback meta: %+v", subMeta)
	}
}

func TestWorkBuddyV59ThreeEndpointAndReauthClassification(t *testing.T) {
	rt, _ := newTestRuntime(t)
	ctx := context.Background()

	var failFree atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/billing/meter/get-user-resource-summary":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{"Packages": []map[string]any{{"PackageCode": wbPkgProMon, "CycleRemainCapacity": 500}}},
			})
		case "/billing/meter/get-user-resource-paid-packages":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"TotalCount": 2,
					"Accounts": []map[string]any{
						{"ResourceId": "dup_1", "PackageCode": wbPkgProMon, "Status": 0, "CycleCapacitySizePrecise": "500", "CycleCapacityRemainPrecise": "500"},
						{"ResourceId": "dup_1", "PackageCode": wbPkgProMon, "Status": 0, "CycleCapacitySizePrecise": "500", "CycleCapacityRemainPrecise": "500"},
					},
				},
			})
		case "/billing/meter/get-user-resource-free-packages":
			if failFree.Load() {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"TotalCount": 1,
					"Accounts": []map[string]any{
						{"ResourceId": "free_1", "PackageCode": wbPkgActivity, "Status": 0, "CycleCapacitySizePrecise": "100", "CycleCapacityRemainPrecise": "40"},
					},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	rt.providers.WorkBuddy.APIBase = srv.URL

	merged, err := rt.fetchWorkBuddyResourceV59(ctx, "wb-tok", "u1", "copilot.tencent.com")
	if err != nil {
		t.Fatalf("fetchWorkBuddyResourceV59 failed: %v", err)
	}
	data := merged["data"].(map[string]any)
	resources := data["resources"].([]any)
	if len(resources) != 2 {
		t.Fatalf("expected ResourceId dedup to yield 2 items, got %d", len(resources))
	}

	// Partial failure must fail atomically (no partial merge)
	failFree.Store(true)
	if _, err = rt.fetchWorkBuddyResourceV59(ctx, "wb-tok", "u1", "copilot.tencent.com"); err == nil {
		t.Fatal("expected partial sub-endpoint 500 to fail atomically")
	}

	// Reauth classification accuracy
	if reauth, _ := classifyWorkBuddyQuotaRefreshError(nil, errors.New("BUDDY_RESOURCE_TIMEOUT"), true); reauth {
		t.Fatal("expected timeout NOT to mark RequiresReauth")
	}
	if reauth, _ := classifyWorkBuddyQuotaRefreshError(errors.New("network timeout"), errors.New("BUDDY_RESOURCE_HTTP: get-user-resource-summary 401"), true); reauth {
		t.Fatal("expected transient refresh error + 401 NOT to mark RequiresReauth")
	}
	if reauth, _ := classifyWorkBuddyQuotaRefreshError(errors.New("invalid_grant"), errors.New("BUDDY_RESOURCE_HTTP: get-user-resource-summary 401"), true); !reauth {
		t.Fatal("expected revoked refresh + 401 to mark RequiresReauth")
	}
	if reauth, _ := classifyWorkBuddyQuotaRefreshError(nil, errors.New("BUDDY_RESOURCE_HTTP: get-user-resource-summary 401"), false); !reauth {
		t.Fatal("expected 401 without refresh token to mark RequiresReauth")
	}
}

func TestWorkBuddyPersonalWhitespaceEnterpriseIDUsesNonV2ResourceRoutes(t *testing.T) {
	rt, _ := newTestRuntime(t)
	ctx := context.Background()

	var enterpriseHits atomic.Int32
	var personalSummaryHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/billing/meter/get-dosage-notify":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"dosageNotifyCode": "0"}})
		case "/v2/billing/meter/get-payment-type":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": "free"})
		case "/v2/billing/meter/get-enterprise-user-usage":
			enterpriseHits.Add(1)
			if r.Header.Get("X-Enterprise-Id") == "" {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]any{"code": 10001, "message": "uid or enterpriseID is empty"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"limit_num": 1000, "used_num": 200}})
		case "/billing/meter/get-user-resource-summary":
			personalSummaryHits.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{"Packages": []map[string]any{{"PackageCode": wbPkgFreeMon, "CycleRemainCapacity": 500}}},
			})
		case "/billing/meter/get-user-resource-paid-packages":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"TotalCount": 0, "Accounts": []any{}}})
		case "/billing/meter/get-user-resource-free-packages":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"TotalCount": 1,
					"Accounts": []map[string]any{
						{"ResourceId": "free_mon_1", "PackageCode": wbPkgFreeMon, "Status": 0, "CycleCapacitySizePrecise": "500", "CycleCapacityRemainPrecise": "500"},
					},
				},
			})
		case "/v2/billing/meter/checkin-activity-status":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"today_checked_in": false, "active": true}})
		case "/v2/plugin/accounts":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"accounts": []any{}}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	rt.providers.WorkBuddy.APIBase = srv.URL

	acc, err := rt.upsertWorkBuddyAccount(ctx, wbUpsertInput{
		UID: "wb-personal-1", Email: "p@example.com", AccessToken: "tok-p1",
		ExpiresAt: time.Now().Add(2 * time.Hour).UnixMilli(),
	})
	if err != nil {
		t.Fatalf("upsert personal wb failed: %v", err)
	}
	// Simulate legacy stored whitespace-only enterpriseId
	rt.repo.Lock()
	for i := range rt.repo.StateLocked().WorkBuddyAccounts {
		if rt.repo.StateLocked().WorkBuddyAccounts[i].ID == acc.ID {
			rt.repo.StateLocked().WorkBuddyAccounts[i].EnterpriseID = "   "
		}
	}
	rt.repo.Unlock()

	if err = rt.refreshWorkBuddyAccount(ctx, acc.ID); err != nil {
		t.Fatalf("refreshWorkBuddyAccount failed: %v", err)
	}
	if personalSummaryHits.Load() != 1 || enterpriseHits.Load() != 0 {
		t.Fatalf("expected personal /billing/meter route (1) and 0 enterprise hits, got personal=%d enterprise=%d", personalSummaryHits.Load(), enterpriseHits.Load())
	}
	updated, ok := rt.findWorkBuddyAccount(acc.ID)
	if !ok {
		t.Fatal("account missing after refresh")
	}
	if updated.EnterpriseID != "" {
		t.Fatalf("expected whitespace enterpriseId normalized to empty, got %q", updated.EnterpriseID)
	}
	if updated.QuotaError != "" || updated.Quota == nil || updated.Quota.TotalLeft != 500 {
		t.Fatalf("expected clean quota 500 without error, got err=%q quota=%+v", updated.QuotaError, updated.Quota)
	}

	// Enterprise account must continue using /v2/billing/meter/get-enterprise-user-usage
	entAcc, err := rt.upsertWorkBuddyAccount(ctx, wbUpsertInput{
		UID: "wb-ent-1", Email: "e@example.com", EnterpriseID: " ent-42 ", AccessToken: "tok-e1",
		ExpiresAt: time.Now().Add(2 * time.Hour).UnixMilli(),
	})
	if err != nil {
		t.Fatalf("upsert enterprise wb failed: %v", err)
	}
	if err = rt.refreshWorkBuddyAccount(ctx, entAcc.ID); err != nil {
		t.Fatalf("refreshWorkBuddyAccount enterprise failed: %v", err)
	}
	if enterpriseHits.Load() != 1 {
		t.Fatalf("expected 1 enterprise /v2 hit, got %d", enterpriseHits.Load())
	}
	updatedEnt, _ := rt.findWorkBuddyAccount(entAcc.ID)
	if updatedEnt.EnterpriseID != "ent-42" || updatedEnt.Quota == nil || updatedEnt.Quota.TotalLeft != 800 {
		t.Fatalf("expected normalized enterpriseId 'ent-42' with left=800, got id=%q quota=%+v", updatedEnt.EnterpriseID, updatedEnt.Quota)
	}
}

func TestGlobalSingleflightAndForegroundActiveRefresh(t *testing.T) {
	rt, _ := newTestRuntime(t)
	ctx := context.Background()

	// 1. Singleflight deduplicates concurrent calls
	var upstreamHits atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = rt.refreshFlight.Do(ctx, "codex:same", func() error {
				upstreamHits.Add(1)
				time.Sleep(40 * time.Millisecond)
				return nil
			})
		}()
	}
	wg.Wait()
	if upstreamHits.Load() != 1 {
		t.Fatalf("expected singleflight to deduplicate 4 concurrent calls into 1, got %d", upstreamHits.Load())
	}

	// 2. Settings cadence clamps aggressive inputs while permitting 0 (off)
	snap, err := rt.UpdateSettings(ctx, SettingsPatchInput{
		ActiveRefreshMinutes: intPtr(2),
		AutoRefreshMinutes:   intPtr(10),
	})
	if err != nil {
		t.Fatalf("UpdateSettings failed: %v", err)
	}
	if snap.Settings.ActiveRefreshMinutes != 15 || snap.Settings.AutoRefreshMinutes != 30 {
		t.Fatalf("expected cadence clamped to 15/30, got %d/%d", snap.Settings.ActiveRefreshMinutes, snap.Settings.AutoRefreshMinutes)
	}
	snap, _ = rt.UpdateSettings(ctx, SettingsPatchInput{ActiveRefreshMinutes: intPtr(0)})
	if snap.Settings.ActiveRefreshMinutes != 0 {
		t.Fatalf("expected ActiveRefreshMinutes=0 preserved, got %d", snap.Settings.ActiveRefreshMinutes)
	}

	// 3. Foreground active refresh: refreshes active WorkBuddy account once, second immediate call hits 60s cooldown
	var wbCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/billing/meter/get-user-resource-summary":
			wbCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"Packages": []any{}}})
		case "/billing/meter/get-user-resource-paid-packages", "/billing/meter/get-user-resource-free-packages":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"Accounts": []any{}, "TotalCount": 0}})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{}})
		}
	}))
	defer srv.Close()
	rt.providers.WorkBuddy.APIBase = srv.URL

	wbAcc, err := rt.upsertWorkBuddyAccount(ctx, wbUpsertInput{
		UID: "fg-u1", Email: "fg@qq.com", AccessToken: "wb-fg-tok", RefreshToken: "wb-fg-rt",
		ExpiresAt: time.Now().Add(2 * time.Hour).UnixMilli(),
	})
	if err != nil {
		t.Fatalf("upsert wb failed: %v", err)
	}
	rt.repo.Lock()
	rt.repo.StateLocked().ActiveAccountIDs[PlatformWorkBuddy] = wbAcc.ID
	rt.repo.Unlock()

	// Scoped to codex should NOT touch workbuddy
	if _, n := rt.RefreshActiveOnForeground(ctx, PlatformCodex); n != 0 || wbCalls.Load() != 0 {
		t.Fatalf("expected codex scope not to refresh workbuddy, got n=%d calls=%d", n, wbCalls.Load())
	}
	// First workbuddy foreground refresh runs
	if _, n := rt.RefreshActiveOnForeground(ctx, PlatformWorkBuddy); n != 1 || wbCalls.Load() != 1 {
		t.Fatalf("expected first foreground refresh to hit once, got n=%d calls=%d", n, wbCalls.Load())
	}
	// Immediate second foreground refresh hits 60s cooldown
	if _, n := rt.RefreshActiveOnForeground(ctx, PlatformWorkBuddy); n != 0 || wbCalls.Load() != 1 {
		t.Fatalf("expected second immediate foreground refresh skipped by 60s cooldown, got n=%d calls=%d", n, wbCalls.Load())
	}
}

func TestAgyCLIInstallerResumeVerifyExtractAndCancel(t *testing.T) {
	rt, _ := newTestRuntime(t)
	ctx := context.Background()

	// 1. Manifest & URL security validation (without loopback override)
	validSHA := strings.Repeat("a", 128)
	if _, code, _ := rt.validateAgyManifest(agyReleaseManifest{Version: "1.5.21", URL: "https://storage.googleapis.com/agy.exe", SHA512: validSHA}); code != "ANTIGRAVITY_CLI_MANIFEST_OUTDATED" {
		t.Fatalf("expected outdated manifest rejected, got %q", code)
	}
	if _, code, _ := rt.validateAgyManifest(agyReleaseManifest{Version: "1.6.5", URL: "https://evil.example.com/agy.exe", SHA512: validSHA}); code != "ANTIGRAVITY_CLI_UNTRUSTED_DOWNLOAD_HOST" {
		t.Fatalf("expected untrusted host rejected, got %q", code)
	}
	if _, code, _ := rt.validateAgyManifest(agyReleaseManifest{Version: "1.6.5", URL: "http://storage.googleapis.com/agy.exe", SHA512: validSHA}); code != "ANTIGRAVITY_CLI_MANIFEST_INVALID" {
		t.Fatalf("expected non-HTTPS rejected, got %q", code)
	}

	// 2. Zip-Slip in .tar.gz rejected
	slipPath := filepath.Join(t.TempDir(), "slip.tar.gz")
	var slipBuf bytes.Buffer
	gw := gzip.NewWriter(&slipBuf)
	tw := tar.NewWriter(gw)
	_ = tw.WriteHeader(&tar.Header{Name: "../../evil/agy.exe", Mode: 0o755, Size: 3})
	_, _ = tw.Write([]byte("bad"))
	_ = tw.Close()
	_ = gw.Close()
	_ = os.WriteFile(slipPath, slipBuf.Bytes(), 0o600)
	if code, _ := extractAgyFromTarGz(slipPath, filepath.Join(t.TempDir(), "out.exe")); code != "ANTIGRAVITY_CLI_ARCHIVE_INVALID" {
		t.Fatalf("expected Zip-Slip rejected with ANTIGRAVITY_CLI_ARCHIVE_INVALID, got %q", code)
	}

	// 3. Full isolated end-to-end install with HTTP 206 Range resume + SHA-512 verification + --version probe
	payload := bytes.Repeat([]byte("MZ-FAKE-AGY-CLI-PAYLOAD-"), 4096) // ~96KB
	sum := sha512.Sum512(payload)
	payloadSHA := hex.EncodeToString(sum[:])

	var dlAttempts atomic.Int32
	var sawRangeHeader atomic.Bool
	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/manifests/") {
			_ = json.NewEncoder(w).Encode(agyReleaseManifest{
				Version: "1.6.5",
				URL:     srvURL + "/bin/cli_windows_x64.exe",
				SHA512:  payloadSHA,
			})
			return
		}
		if r.URL.Path == "/bin/cli_windows_x64.exe" {
			attempt := dlAttempts.Add(1)
			if attempt == 1 {
				// Simulate abrupt connection drop mid-transfer after sending half
				half := len(payload) / 2
				w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(payload[:half])
				if fl, ok := w.(http.Flusher); ok {
					fl.Flush()
				}
				if hj, ok := w.(http.Hijacker); ok {
					if conn, _, err := hj.Hijack(); err == nil {
						_ = conn.Close()
					}
				}
				return
			}
			rng := r.Header.Get("Range")
			if strings.HasPrefix(rng, "bytes=") {
				sawRangeHeader.Store(true)
				var start int
				_, _ = fmt.Sscanf(strings.TrimPrefix(rng, "bytes="), "%d-", &start)
				if start < 0 || start > len(payload) {
					start = 0
				}
				rest := payload[start:]
				w.Header().Set("Content-Length", fmt.Sprintf("%d", len(rest)))
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(payload)-1, len(payload)))
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write(rest)
				return
			}
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))
			_, _ = w.Write(payload)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	srvURL = srv.URL

	rt.providers.Antigravity.AgyAllowLoopbackTest = true
	rt.providers.Antigravity.AgyManifestBaseURL = srvURL + "/manifests"
	rt.providers.Antigravity.AgyRunner = func(_ context.Context, binPath string, args []string, _ string, _ []string, _ []string) (process.CaptureResult, error) {
		if len(args) > 0 && args[0] == "--version" {
			if _, err := os.Stat(binPath); err != nil {
				return process.CaptureResult{ExitCode: 1}, err
			}
			return process.CaptureResult{Stdout: []byte("agy 1.6.5\n"), ExitCode: 0}, nil
		}
		return process.CaptureResult{ExitCode: 0}, nil
	}

	cliBlockedAcc, err := rt.upsertAntigravityAccount(ctx, "cli-blocked@example.com", "CLI Blocked", agTokenResponse{
		AccessToken:  "acc-cli",
		RefreshToken: "ref-cli",
		ExpiresIn:    3600,
	}, "")
	if err != nil {
		t.Fatalf("upsert cli-blocked failed: %v", err)
	}
	rt.markAntigravityStaleError(ctx, cliBlockedAcc.ID, "后台巡检仅允许官方 agy CLI 查额：未检测到本机 agy CLI，已跳过 HTTP 回退以防风控", 0, "ANTIGRAVITY_QUOTA_CLI_REQUIRED", "", false)

	realReauthAcc, err := rt.upsertAntigravityAccount(ctx, "real-reauth@example.com", "Real Reauth", agTokenResponse{
		AccessToken:  "acc-reauth",
		RefreshToken: "ref-reauth",
		ExpiresIn:    3600,
	}, "")
	if err != nil {
		t.Fatalf("upsert real-reauth failed: %v", err)
	}
	rt.markAntigravityStaleError(ctx, realReauthAcc.ID, "Verify your account to continue.", http.StatusForbidden, "VALIDATION_REQUIRED", "https://accounts.google.com/verify", true)

	st, err := rt.StartAgyCLIInstall()
	if err != nil {
		t.Fatalf("StartAgyCLIInstall failed: %v", err)
	}
	if st.JobID == "" {
		t.Fatal("expected non-empty install jobId")
	}

	deadline := time.Now().Add(10 * time.Second)
	var finalSt AgyCLIInstallStatus
	for time.Now().Before(deadline) {
		finalSt = rt.GetAgyCLIInstallStatus(ctx, false)
		if !isAgyInstallBusyPhase(finalSt.Phase) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !finalSt.Ready || finalSt.InstalledVersion != "1.6.5" {
		t.Fatalf("expected installer to finish ready v1.6.5, got %+v", finalSt)
	}
	if !sawRangeHeader.Load() || dlAttempts.Load() < 2 {
		t.Fatalf("expected Range resume retry (sawRange=%v attempts=%d)", sawRangeHeader.Load(), dlAttempts.Load())
	}
	if _, err := os.Stat(finalSt.ResolvedPath); err != nil {
		t.Fatalf("expected published agy binary at %s: %v", finalSt.ResolvedPath, err)
	}
	clearedAcc, _ := rt.findAntigravityAccount(cliBlockedAcc.ID)
	if clearedAcc.QuotaError != "" || clearedAcc.ErrorReason != "" || clearedAcc.RequiresReauth {
		t.Fatalf("expected stale ANTIGRAVITY_QUOTA_CLI_REQUIRED error cleared after install, got %+v", clearedAcc)
	}
	keptReauthAcc, _ := rt.findAntigravityAccount(realReauthAcc.ID)
	if !keptReauthAcc.RequiresReauth || keptReauthAcc.ErrorReason != "VALIDATION_REQUIRED" || keptReauthAcc.QuotaError == "" {
		t.Fatalf("expected real VALIDATION_REQUIRED reauth preserved after install, got %+v", keptReauthAcc)
	}

	// Custom antigravity_cli path saved via UpdateSettings clears ANTIGRAVITY_QUOTA_CLI_OUTDATED when ready
	rt.markAntigravityStaleError(ctx, cliBlockedAcc.ID, "本机 agy CLI 版本过低（需 >= 1.5.22），请升级后再查额", 0, "ANTIGRAVITY_QUOTA_CLI_OUTDATED", "", false)
	snapAfterSet, err := rt.UpdateSettings(ctx, SettingsPatchInput{
		CustomClientPaths: map[string]string{"antigravity_cli": finalSt.ResolvedPath},
	})
	if err != nil {
		t.Fatalf("UpdateSettings with antigravity_cli failed: %v", err)
	}
	if snapAfterSet.Settings.CustomClientPaths["antigravity_cli"] != finalSt.ResolvedPath {
		t.Fatalf("expected antigravity_cli path persisted, got %+v", snapAfterSet.Settings.CustomClientPaths)
	}
	clearedOutdated, _ := rt.findAntigravityAccount(cliBlockedAcc.ID)
	if clearedOutdated.QuotaError != "" || clearedOutdated.ErrorReason != "" {
		t.Fatalf("expected ANTIGRAVITY_QUOTA_CLI_OUTDATED cleared after UpdateSettings, got %+v", clearedOutdated)
	}

	// 4. Tampered SHA-512 must fail with ANTIGRAVITY_CLI_CHECKSUM_MISMATCH
	tamperPath := filepath.Join(t.TempDir(), "tampered.bin")
	_ = os.WriteFile(tamperPath, []byte("tampered"), 0o600)
	if err := verifyFileSHA512(tamperPath, validSHA); err == nil {
		t.Fatal("expected tampered SHA-512 verification to fail")
	}
}
