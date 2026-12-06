package aihub

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"mote/backend/internal/core/process"
	"mote/backend/internal/feature/aihub/hostenv"
)

type runningCodexMockLauncher struct {
	hostenv.NoopClientLauncher
	codexRunning bool
}

func (l *runningCodexMockLauncher) IsAnyImageRunning(names []string) bool {
	if !l.codexRunning {
		return false
	}
	for _, n := range names {
		if strings.EqualFold(n, "Codex.exe") || strings.EqualFold(n, "ChatGPT.exe") {
			return true
		}
	}
	return false
}

func TestSafetyDefaultsAndOneTimeMigration(t *testing.T) {
	def := defaultStateV4()
	if !def.Settings.RestartOnSwitch {
		t.Fatalf("expected default RestartOnSwitch=true")
	}
	if def.Settings.ActiveRefreshMinutes != 0 || def.Settings.AutoRefreshMinutes != 30 {
		t.Fatalf("expected safe refresh defaults 0/30, got %d/%d", def.Settings.ActiveRefreshMinutes, def.Settings.AutoRefreshMinutes)
	}
	if def.Settings.AutoGuard.Codex.AutoSwitchEnabled || def.Settings.AutoGuard.Codex.AlertEnabled {
		t.Fatalf("expected Codex auto-guard triggers default false, got %+v", def.Settings.AutoGuard.Codex)
	}
	if def.Settings.AutoGuard.Antigravity.AutoSwitchEnabled || def.Settings.AutoGuard.Antigravity.AlertEnabled ||
		def.Settings.AutoGuard.Antigravity.ClaudeEnabled || def.Settings.AutoGuard.Antigravity.GeminiEnabled {
		t.Fatalf("expected Antigravity auto-guard triggers default false, got %+v", def.Settings.AutoGuard.Antigravity)
	}
	if def.Settings.AutoGuard.WorkBuddy.AlertEnabled || def.Settings.AutoGuard.WorkBuddy.Expiring24hAlert {
		t.Fatalf("expected WorkBuddy alerts default false, got %+v", def.Settings.AutoGuard.WorkBuddy)
	}
	if !def.Settings.AutoGuard.Codex.RestartOnAutoSwitch || !def.Settings.AutoGuard.Antigravity.RestartOnAutoSwitch {
		t.Fatalf("expected RestartOnAutoSwitch default true")
	}

	// 旧状态一次性迁移：把历史 RestartOnSwitch=false 与激进频率(2m/15m)迁入安全默认
	legacy := persistedHubStateV4{
		Version: 4,
		Settings: AIHubSettings{
			ActiveRefreshMinutes: 2,
			AutoRefreshMinutes:   15,
			RestartOnSwitch:      false,
			AutoGuard: AutoGuardSettings{
				Codex: CodexAutoSwitchConfig{ScopeMode: "all", RestartOnAutoSwitch: false},
				Antigravity: AntigravityAutoSwitchConfig{
					ScopeMode:           "all",
					AutoSwitchEnabled:   true,
					ClaudeEnabled:       true,
					GeminiEnabled:       true,
					RestartOnAutoSwitch: false,
				},
			},
		},
	}
	normalizeLoadedStateV4(&legacy)
	if !legacy.Settings.RestartOnSwitch || !legacy.Settings.AutoGuard.Codex.RestartOnAutoSwitch || !legacy.Settings.AutoGuard.Antigravity.RestartOnAutoSwitch {
		t.Fatalf("expected one-time restart migration to true, got %+v", legacy.Settings)
	}
	if legacy.Settings.ActiveRefreshMinutes != 0 || legacy.Settings.AutoRefreshMinutes != 30 {
		t.Fatalf("expected aggressive refresh intervals migrated to 0/30, got %d/%d", legacy.Settings.ActiveRefreshMinutes, legacy.Settings.AutoRefreshMinutes)
	}
	if legacy.Settings.AutoGuard.Antigravity.AutoSwitchEnabled ||
		legacy.Settings.AutoGuard.Antigravity.ClaudeEnabled ||
		legacy.Settings.AutoGuard.Antigravity.GeminiEnabled {
		t.Fatalf("expected legacy Antigravity auto-switch/model-family toggles migrated to false, got %+v", legacy.Settings.AutoGuard.Antigravity)
	}

	// 迁移标记置位后，若用户再次主动关闭 RestartOnSwitch 或开启 Antigravity 守护开关，应尊重用户新选择
	legacy.Settings.RestartOnSwitch = false
	legacy.Settings.AutoGuard.Antigravity.AutoSwitchEnabled = true
	legacy.Settings.AutoGuard.Antigravity.ClaudeEnabled = true
	legacy.Settings.AutoGuard.Antigravity.GeminiEnabled = true
	normalizeLoadedStateV4(&legacy)
	if legacy.Settings.RestartOnSwitch {
		t.Fatalf("expected explicit user override RestartOnSwitch=false preserved after migration")
	}
	if !legacy.Settings.AutoGuard.Antigravity.AutoSwitchEnabled ||
		!legacy.Settings.AutoGuard.Antigravity.ClaudeEnabled ||
		!legacy.Settings.AutoGuard.Antigravity.GeminiEnabled {
		t.Fatalf("expected explicit user Antigravity guard overrides preserved after migration, got %+v", legacy.Settings.AutoGuard.Antigravity)
	}
}

func TestCodexAntiBanHeadersRunningClientProtectionAndDeviceLimit(t *testing.T) {
	rt, home := newTestRuntime(t)
	ctx := context.Background()

	var usageHits, checkHits, refreshHits atomic.Int32
	var gotUsageUA, gotOriginator string
	var returnDeviceLimit atomic.Bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/wham/usage"):
			usageHits.Add(1)
			gotUsageUA = r.Header.Get("User-Agent")
			gotOriginator = r.Header.Get("originator")
			if returnDeviceLimit.Load() {
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": "Device limit reached"}})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"account_id": "acc_safe_01",
				"plan_type":  "plus",
				"rate_limit": map[string]any{
					"primary_window": map[string]any{"used_percent": 15.0, "limit_window_seconds": 18000},
				},
			})
		case strings.HasPrefix(r.URL.Path, "/accounts/check"):
			checkHits.Add(1)
			if r.Header.Get("User-Agent") == "" || strings.Contains(r.Header.Get("User-Agent"), "Go-http-client") {
				t.Errorf("accounts/check leaked Go-http-client UA: %q", r.Header.Get("User-Agent"))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"accounts": map[string]any{
					"acc_safe_01": map[string]any{
						"account":     map[string]any{"plan_type": "plus", "name": "Safe WS"},
						"entitlement": map[string]any{"expires_at": "2027-06-01T00:00:00Z"},
					},
				},
			})
		case r.URL.Path == "/oauth/token":
			refreshHits.Add(1)
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"refresh_token_reused"}`))
		}
	}))
	defer srv.Close()

	rt.providers.Codex.UsageURL = srv.URL + "/wham/usage"
	rt.providers.Codex.CheckURL = srv.URL + "/accounts/check"
	rt.providers.Codex.AuthBaseURL = srv.URL
	rt.providers.Codex.OAuthClientID = "test-cid"

	validJWT := makeFakeJWT(map[string]any{
		"email": "safe@example.com",
		"exp":   time.Now().Add(time.Hour).Unix(),
		"https://api.openai.com/auth": map[string]any{
			"chatgpt_account_id": "acc_safe_01",
			"chatgpt_plan_type":  "plus",
		},
	})
	expiredJWT := makeFakeJWT(map[string]any{
		"email": "safe@example.com",
		"exp":   time.Now().Add(-time.Hour).Unix(),
		"https://api.openai.com/auth": map[string]any{
			"chatgpt_account_id": "acc_safe_01",
		},
	})

	acc, err := rt.upsertCodexFromOAuthTokens(ctx, codexTokenBundle{
		IDToken:      validJWT,
		AccessToken:  validJWT,
		RefreshToken: "rt_safe_01",
	}, "acc_safe_01", "")
	if err != nil {
		t.Fatalf("upsert codex failed: %v", err)
	}

	// 1. 首次刷新：验证官方头、非 Go-http-client 且记录 LastAccountCheckAt
	if err = rt.refreshCodexAccountWithMode(ctx, acc.ID, false); err != nil {
		t.Fatalf("refresh codex failed: %v", err)
	}
	if !strings.HasPrefix(gotUsageUA, "Codex Desktop/") || gotOriginator != "Codex Desktop" {
		t.Fatalf("expected Codex Desktop official headers, got UA=%q originator=%q", gotUsageUA, gotOriginator)
	}
	if checkHits.Load() != 1 {
		t.Fatalf("expected 1 accounts/check call on initial sync, got %d", checkHits.Load())
	}

	// 2. 24h 内再次后台刷新：不应重复打 accounts/check
	if err = rt.refreshCodexAccountWithMode(ctx, acc.ID, false); err != nil {
		t.Fatalf("second background refresh failed: %v", err)
	}
	if checkHits.Load() != 1 {
		t.Fatalf("expected accounts/check skipped within 24h TTL, got %d hits", checkHits.Load())
	}

	// 3. 官方 Codex 运行中且本机 auth.json 就是该账号：即便库内 access_token 过期也不私自轮换 refresh_token
	rt.procLauncher = &runningCodexMockLauncher{codexRunning: true}
	authDir := filepath.Join(home, ".codex")
	_ = os.MkdirAll(authDir, 0o700)
	localAuthBytes, _ := json.Marshal(map[string]any{
		"tokens": map[string]any{
			"id_token":      validJWT,
			"access_token":  expiredJWT,
			"refresh_token": "rt_safe_01",
			"account_id":    "acc_safe_01",
		},
	})
	_ = os.WriteFile(filepath.Join(authDir, "auth.json"), localAuthBytes, 0o600)
	rt.repo.Lock()
	rt.repo.StateLocked().CodexAccounts[0].AccessTokenSealed, _ = rt.sealSecret(expiredJWT)
	rt.repo.Unlock()

	_ = rt.refreshCodexAccountWithMode(ctx, acc.ID, false)
	if refreshHits.Load() != 0 {
		t.Fatalf("expected zero refresh_token calls while official Codex desktop is running, got %d", refreshHits.Load())
	}

	// 4. 命中 "Device limit reached" 后标记 DeviceRestricted 且后台巡检跳过
	rt.procLauncher = hostenv.NoopClientLauncher{}
	rt.repo.Lock()
	rt.repo.StateLocked().CodexAccounts[0].AccessTokenSealed, _ = rt.sealSecret(validJWT)
	rt.repo.Unlock()
	returnDeviceLimit.Store(true)
	if err = rt.refreshCodexAccountWithMode(ctx, acc.ID, true); err == nil {
		t.Fatalf("expected error on Device limit reached")
	}
	snap := rt.Snapshot()
	if !snap.CodexAccounts[0].DeviceRestricted {
		t.Fatalf("expected DeviceRestricted=true after explicit device limit response")
	}
	beforeHits := usageHits.Load()
	rt.refreshAllBackground(ctx)
	if usageHits.Load() != beforeHits {
		t.Fatalf("expected background refresh to skip DeviceRestricted account")
	}
}

func TestAntigravityCLIFirstAndStrictModeAndInstanceIsolation(t *testing.T) {
	rt, home := newTestRuntime(t)
	ctx := context.Background()

	var httpHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpHits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	rt.providers.Antigravity.DailyURL = srv.URL
	rt.providers.Antigravity.TokenURL = srv.URL + "/token"
	rt.providers.Antigravity.OAuthClientID = "test-ag-id"
	rt.providers.Antigravity.OAuthClientSecret = "test-ag-secret"

	acc, err := rt.upsertAntigravityAccount(ctx, "cliuser@example.com", "CLI User", agTokenResponse{
		AccessToken:  "ag-access-old",
		RefreshToken: "ag-refresh-1",
		ExpiresIn:    3600,
	}, "")
	if err != nil {
		t.Fatalf("upsert ag failed: %v", err)
	}

	// 1. 存在官方 agy CLI 时优先走 CLI，绝不打私有 HTTP 接口
	rt.providers.Antigravity.AgyBinaryOverride = "mock-agy"
	rt.providers.Antigravity.AgyRunner = func(_ context.Context, _ string, args []string, workDir string, _ []string, _ []string) (process.CaptureResult, error) {
		if len(args) > 0 && args[0] == "--version" {
			return process.CaptureResult{Stdout: []byte("agy 1.6.2\n"), ExitCode: 0}, nil
		}
		if len(args) > 0 && args[0] == "usage" {
			// 模拟 agy 自动刷新了 access_token
			renewed := map[string]any{
				"token": map[string]any{
					"access_token":  "ag-access-renewed",
					"token_type":    "Bearer",
					"refresh_token": "ag-refresh-1",
					"expiry":        time.Now().Add(2 * time.Hour).UTC().Format("2006-01-02T15:04:05.000000Z"),
				},
				"auth_method": "consumer",
			}
			b, _ := json.Marshal(renewed)
			_ = os.WriteFile(filepath.Join(workDir, ".gemini", "antigravity-cli", agCLISessionFileName), b, 0o600)
			_ = os.WriteFile(filepath.Join(workDir, ".gemini", "antigravity-cli", "cli.log"), []byte("composite_token_storage.go: Using file-based token storage\nserver_oauth.go: applyAuthResult: email=cliuser@example.com\n"), 0o600)
			return process.CaptureResult{
				Stdout: []byte(`{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[{"name":"Gemini","buckets":[{"id":"gemini-5h","window":"5h","remaining_fraction":0.82,"reset_time":"2026-12-05T19:00:00Z"}]}]}}}`),
				ExitCode: 0,
			}, nil
		}
		return process.CaptureResult{Stdout: []byte(`{"status":"SUCCESS","command":{"name":"credits","data":{"remaining_credits":250}}}`), ExitCode: 0}, nil
	}

	if err = rt.refreshAntigravityAccount(ctx, acc.ID, true); err != nil {
		t.Fatalf("expected agy CLI refresh success, got: %v", err)
	}
	if httpHits.Load() != 0 {
		t.Fatalf("expected 0 direct HTTP calls when agy CLI succeeds, got %d", httpHits.Load())
	}
	updatedAcc, _ := rt.findAntigravityAccount(acc.ID)
	if rt.openSecret(updatedAcc.AccessTokenSealed) != "ag-access-renewed" {
		t.Fatalf("expected renewed token persisted from agy CLI")
	}
	if updatedAcc.Quota == nil || len(updatedAcc.Quota.Buckets) != 1 || updatedAcc.Quota.Buckets[0].Percentage != 82 {
		t.Fatalf("unexpected CLI parsed quota: %+v", updatedAcc.Quota)
	}

	// 2. 开启严格 agy CLI 安全模式且无 agy 时，禁止回退直连 HTTP
	strict := true
	_, _ = rt.UpdateSettings(ctx, SettingsPatchInput{AntigravityStrictCLIMode: &strict})
	rt.providers.Antigravity.AgyBinaryOverride = ""
	rt.providers.Antigravity.AgyRunner = nil
	if err = rt.refreshAntigravityAccount(ctx, acc.ID, true); err == nil {
		t.Fatalf("expected error in strict agy mode when agy is missing")
	}
	if httpHits.Load() != 0 {
		t.Fatalf("expected strict agy mode to block HTTP fallback, got %d hits", httpHits.Load())
	}

	// 3. 多开隔离：prepareAntigravityInstanceDir 只写实例目录，绝不覆盖全局 WinCred / ~/.gemini
	origGlobal := []byte(`{"token":{"refresh_token":"global-orig"}}`)
	_ = rt.writeWinCred(agWinCredTarget, agWinCredUser, origGlobal)
	instDir := filepath.Join(home, "inst-ag-2")
	if err = rt.providers.Antigravity.PrepareInstanceDir(ctx, ManagedInstance{
		ID:            "inst-2",
		Platform:      PlatformAntigravity,
		ProfileDir:    instDir,
		BindAccountID: acc.ID,
	}); err != nil {
		t.Fatalf("prepareAntigravityInstanceDir failed: %v", err)
	}
	globalNow, found, _ := rt.readWinCred(agWinCredTarget)
	if !found || string(globalNow) != string(origGlobal) {
		t.Fatalf("multi-instance preparation polluted global credential store!")
	}
	if _, statErr := os.Stat(filepath.Join(instDir, ".gemini", agFallbackFileName)); statErr != nil {
		t.Fatalf("expected isolated instance fallback credential written: %v", statErr)
	}
}

func TestWorkBuddySkipsUnnecessaryTokenRefresh(t *testing.T) {
	rt, _ := newTestRuntime(t)
	ctx := context.Background()

	var refreshCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/plugin/auth/token/refresh":
			refreshCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{"accessToken": "wb-new", "refreshToken": "wb-rt-new", "expiresIn": 7200},
			})
		case "/billing/meter/get-user-resource-summary":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{"Packages": []any{}},
			})
		case "/billing/meter/get-user-resource-paid-packages", "/billing/meter/get-user-resource-free-packages":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{"Accounts": []any{}, "TotalCount": 0},
			})
		case "/v2/billing/meter/get-dosage-notify", "/v2/billing/meter/get-payment-type", "/v2/billing/meter/checkin-activity-status", "/v2/plugin/accounts":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	rt.providers.WorkBuddy.APIBase = srv.URL

	acc, err := rt.upsertWorkBuddyAccount(ctx, wbUpsertInput{
		UID:          "wb-uid-1",
		Email:        "wb@example.com",
		AccessToken:  "wb-fresh-token",
		RefreshToken: "wb-rt-1",
		ExpiresAt:    time.Now().Add(2 * time.Hour).UnixMilli(),
	})
	if err != nil {
		t.Fatalf("upsert wb failed: %v", err)
	}
	if err = rt.refreshWorkBuddyAccount(ctx, acc.ID); err != nil {
		t.Fatalf("refresh wb failed: %v", err)
	}
	if refreshCalls.Load() != 0 {
		t.Fatalf("expected 0 WorkBuddy token refresh calls for unexpired token, got %d", refreshCalls.Load())
	}
}
