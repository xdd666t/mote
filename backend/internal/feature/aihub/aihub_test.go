package aihub

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/feature/aihub/hostenv"
)

func newTestRuntime(t *testing.T) (*Runtime, string) {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	_ = os.MkdirAll(home, 0o755)
	paths := foundation.AppPaths{
		DataDir: filepath.Join(root, "data"),
		DBPath:  filepath.Join(root, "data", "mote.db"),
		TempDir: filepath.Join(root, "tmp"),
	}
	_ = os.MkdirAll(paths.DataDir, 0o755)
	store, err := persistence.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	vault, err := persistence.OpenSecretVault(paths.DataDir)
	if err != nil {
		_ = store.Close()
		t.Fatalf("open vault: %v", err)
	}
	logger := logging.NewLogger(100)
	rt := NewRuntimeWithHome(paths, home, store, vault, logger, nil)
	rt.providers.Codex.OAuthClientID = "test-codex-client-id"
	rt.providers.Antigravity.OAuthClientID = "test-ag-client-id"
	rt.providers.Antigravity.OAuthClientSecret = "test-ag-client-secret"
	// 测试期间关闭定时自动刷新，避免后台并发访问已关闭的 httptest.Server
	_, _ = rt.UpdateSettings(context.Background(), SettingsPatchInput{AutoRefreshMinutes: intPtr(0)})
	t.Cleanup(func() {
		rt.Shutdown(context.Background())
		_ = store.Close()
	})
	return rt, home
}

func intPtr(v int) *int       { return &v }
func boolPtr(v bool) *bool    { return &v }
func makeFakeJWT(claims map[string]any) string {
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	raw, _ := json.Marshal(claims)
	pay := base64.RawURLEncoding.EncodeToString(raw)
	return hdr + "." + pay + ".sig"
}

func TestAntigravityProtobufRoundtrip(t *testing.T) {
	exp := time.Now().Add(time.Hour).Unix()
	oauthInfo := agCreateOAuthInfo("ya29.access", "1//refresh-test-token", exp, true, "id-tok", "corp@company.com")
	unified := agCreateUnifiedTopicEntry("oauthTokenInfoSentinelKey", oauthInfo)
	gotRT := agExtractRefreshTokenFromUnifiedOAuth(unified)
	if gotRT != "1//refresh-test-token" {
		t.Fatalf("v2 protobuf refresh token mismatch: got %q", gotRT)
	}
	removed, err := agRemoveUnifiedTopicEntry(unified, "oauthTokenInfoSentinelKey")
	if err != nil || agExtractRefreshTokenFromUnifiedOAuth(removed) != "" {
		t.Fatalf("expected entry removed cleanly, err=%v", err)
	}
}

func TestWorkBuddyWBEV1FieldCryptoAndVersionDiscovery(t *testing.T) {
	var rawKey [32]byte
	for i := range rawKey {
		rawKey[i] = byte(i + 11)
	}
	key := newWBOfficialKey(rawKey)

	orig := map[string]any{
		"auth": map[string]any{
			"accessToken":  "wb-jwt-access-secret",
			"refreshToken": "wb-refresh-secret",
			"tokenType":    "Bearer",
		},
		"account": map[string]any{
			"uid":                "u_1001",
			"nickname":           "测试同学",
			"phoneNumber":        "13800138000",
			"departmentFullName": "研发部/架构组",
		},
		"accounts": []any{
			map[string]any{"uid": "u_1001", "nickname": "测试同学", "lastLogin": true},
		},
		"allAccounts": []any{
			map[string]any{"uid": "u_1001", "nickname": "测试同学", "lastLogin": true},
		},
	}

	enc, err := encodeWBSessionWithKey(orig, key)
	if err != nil {
		t.Fatalf("encode failed: %v", err)
	}
	if !containsWBEncryptedWrapper(enc) {
		t.Fatal("expected $wbEncrypted wrapper after encode")
	}
	authMap := enc["auth"].(map[string]any)
	if _, isStr := authMap["accessToken"].(string); isStr {
		t.Fatal("accessToken should be wrapped, not plaintext")
	}

	if err = decodeWBSessionWithKey(enc, key); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if containsWBEncryptedWrapper(enc) {
		t.Fatal("unexpected remaining $wbEncrypted wrapper after decode")
	}
	if enc["auth"].(map[string]any)["accessToken"] != "wb-jwt-access-secret" {
		t.Fatalf("decoded accessToken mismatch")
	}
	if enc["account"].(map[string]any)["nickname"] != "测试同学" {
		t.Fatalf("decoded nickname mismatch")
	}

	// 未知加密路径必须拒绝覆盖
	unknown := map[string]any{
		"mystery": map[string]any{"$wbEncrypted": 1, "envelope": "AAAA"},
	}
	if err = decodeWBSessionWithKey(unknown, key); err == nil {
		t.Fatal("expected error for unknown encrypted field path")
	}

	// Windows 5.12+ 最高版本号扫描
	installDir := t.TempDir()
	launcher := filepath.Join(installDir, "WorkBuddy.exe")
	_ = os.WriteFile(launcher, []byte("exe"), 0o600)
	for _, ver := range []string{"5.9.1", "5.12.0", "5.12.3", "6.0.0"} {
		d := filepath.Join(installDir, "versions", ver)
		_ = os.MkdirAll(d, 0o755)
		if ver != "6.0.0" {
			_ = os.WriteFile(filepath.Join(d, "WorkBuddy-app.exe"), []byte("app"), 0o600)
		}
	}
	gotExe := officialWorkBuddyNodeExecutable(launcher)
	wantExe := filepath.Join(installDir, "versions", "5.12.3", "WorkBuddy-app.exe")
	if gotExe != wantExe {
		t.Fatalf("expected %s, got %s", wantExe, gotExe)
	}
}

func TestCodexImportRefreshSwitchAndAPIKey(t *testing.T) {
	rt, home := newTestRuntime(t)
	ctx := context.Background()

	expiredJWT := makeFakeJWT(map[string]any{
		"email": "dev@example.com",
		"exp":   time.Now().Add(time.Hour).Unix(),
		"https://api.openai.com/auth": map[string]any{
			"chatgpt_account_id": "acct_001",
			"chatgpt_plan_type":  "plus",
			"organization_id":    "org_001",
		},
	})
	freshJWT := makeFakeJWT(map[string]any{
		"email": "dev@example.com",
		"exp":   time.Now().Add(2 * time.Hour).Unix(),
		"https://api.openai.com/auth": map[string]any{
			"chatgpt_account_id": "acct_001",
			"chatgpt_plan_type":  "pro",
			"organization_id":    "org_001",
		},
	})

	usageCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/token":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":  freshJWT,
				"refresh_token": "rt_new_123",
				"id_token":      freshJWT,
			})
		case "/wham/usage":
			usageCalls++
			if usageCalls == 1 {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"expired"}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"plan_type": "pro",
				"rate_limit": map[string]any{
					"primary_window": map[string]any{
						"used_percent":         28.0,
						"limit_window_seconds": 18000,
						"reset_at":             time.Now().Add(3 * time.Hour).Unix(),
					},
					"secondary_window": map[string]any{
						"used_percent":         55.0,
						"limit_window_seconds": 604800,
						"reset_at":             time.Now().Add(72 * time.Hour).Unix(),
					},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	rt.providers.Codex.AuthBaseURL = srv.URL
	rt.providers.Codex.UsageURL = srv.URL + "/wham/usage"

	// 写入模拟本机 ~/.codex/auth.json（包含自定义保留键）
	codexDir := filepath.Join(home, ".codex")
	_ = os.MkdirAll(codexDir, 0o755)
	localAuth := map[string]any{
		"auth_mode":      "chatgpt",
		"OPENAI_API_KEY": nil,
		"custom_keep":    "preserve-me",
		"tokens": map[string]any{
			"id_token":      expiredJWT,
			"access_token":  expiredJWT,
			"refresh_token": "rt_old_123",
			"account_id":    "acct_001",
		},
	}
	rawAuth, _ := json.Marshal(localAuth)
	_ = os.WriteFile(filepath.Join(codexDir, "auth.json"), rawAuth, 0o600)

	snap, err := rt.ImportLocal(ctx, PlatformCodex)
	if err != nil {
		t.Fatalf("import local codex failed: %v", err)
	}
	if len(snap.CodexAccounts) != 1 {
		t.Fatalf("expected 1 codex account, got %d", len(snap.CodexAccounts))
	}
	acc := snap.CodexAccounts[0]
	if acc.Email != "dev@example.com" || acc.Quota == nil || acc.Quota.HourlyPercentage != 72 || acc.Quota.WeeklyPercentage != 45 {
		t.Fatalf("unexpected codex quota after 401 auto-refresh: %+v / %+v", acc.Email, acc.Quota)
	}

	// 新增 API Key 账号并切换
	snap, err = rt.UpsertCodexAPIKey(ctx, CodexAPIKeyInput{
		Name:    "中转站 Key",
		APIKey:  "sk-proxy-secret-9999",
		BaseURL: "https://relay.example.com/v1",
		Model:   "gpt-5-codex",
	})
	if err != nil || len(snap.CodexAccounts) != 2 {
		t.Fatalf("upsert apikey failed: %v", err)
	}
	var keyID string
	for _, a := range snap.CodexAccounts {
		if a.AuthMode == "apikey" {
			keyID = a.ID
		}
	}
	res, err := rt.SwitchAccount(ctx, PlatformCodex, keyID, boolPtr(false))
	if err != nil || res.AccountID != keyID {
		t.Fatalf("switch to apikey failed: %v", err)
	}
	writtenRaw, _ := os.ReadFile(filepath.Join(codexDir, "auth.json"))
	var written map[string]any
	_ = json.Unmarshal(writtenRaw, &written)
	if written["auth_mode"] != "apikey" || written["OPENAI_API_KEY"] != "sk-proxy-secret-9999" || written["custom_keep"] != "preserve-me" {
		t.Fatalf("unexpected written auth.json: %+v", written)
	}
	tomlBytes, _ := os.ReadFile(filepath.Join(codexDir, "config.toml"))
	if !strings.Contains(string(tomlBytes), `base_url = "https://relay.example.com/v1"`) {
		t.Fatalf("expected config.toml patched, got: %s", string(tomlBytes))
	}

	// 导出脱敏检查：绝不含明文密钥
	exported, err := rt.ExportAccounts("all")
	if err != nil || strings.Contains(exported, "sk-proxy-secret-9999") || strings.Contains(exported, "rt_new_123") {
		t.Fatalf("export leaked secrets or failed: %v", err)
	}
}

func TestAntigravityQuota403AndSwitchInjection(t *testing.T) {
	rt, _ := newTestRuntime(t)
	ctx := context.Background()

	forbiddenMode := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":  "ya29.ag-access",
				"refresh_token": "1//ag-refresh",
				"expires_in":    3600,
			})
		case "/userinfo":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"email": "ag@example.com",
				"name":  "AG User",
			})
		case "/v1internal:loadCodeAssist":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"cloudaicompanionProject": "proj-123",
				"paidTier": map[string]any{
					"id": "g1-pro-tier",
					"availableCredits": []map[string]any{
						{"creditType": "GOOGLE_ONE_AI", "creditAmount": "1200"},
					},
				},
			})
		case "/v1internal:fetchAvailableModels":
			if forbiddenMode {
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error": map[string]any{
						"message": "Verify your account",
						"details": []map[string]any{
							{"reason": "VALIDATION_REQUIRED", "metadata": map[string]string{"validation_url": "https://accounts.google.com/verify"}},
						},
					},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"models": map[string]any{
					"gemini-2.5-pro":   map[string]any{"displayName": "Gemini 2.5 Pro", "quotaInfo": map[string]any{"remainingFraction": 0.82}},
					"claude-sonnet-4":  map[string]any{"displayName": "Claude Sonnet 4", "quotaInfo": map[string]any{"remainingFraction": 0.64}},
					"gemini-argon-old": map[string]any{"displayName": "Argon", "quotaInfo": map[string]any{"remainingFraction": 0.1}},
				},
			})
		case "/v1internal:retrieveUserQuotaSummary":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"groups": []map[string]any{
					{
						"buckets": []map[string]any{
							{"bucketId": "gemini:5h", "window": "5h", "remainingFraction": 0.85, "resetTime": time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)},
							{"bucketId": "3p:weekly", "window": "weekly", "remainingFraction": 0.40},
							{"bucketId": "argon:weekly", "window": "weekly", "remainingFraction": 0.0},
						},
					},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	rt.providers.Antigravity.TokenURL = srv.URL + "/token"
	rt.providers.Antigravity.UserURL = srv.URL + "/userinfo"
	rt.providers.Antigravity.DailyURL = srv.URL
	rt.providers.Antigravity.ProdURL = srv.URL

	// 准备临时 state.vscdb 测试 SQLite Protobuf 注入
	dbDir := filepath.Join(rt.appDataDir, "Antigravity IDE", "User", "globalStorage")
	_ = os.MkdirAll(dbDir, 0o755)
	dbPath := filepath.Join(dbDir, "state.vscdb")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("create state.vscdb: %v", err)
	}
	_, _ = db.Exec(`CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)`)
	_ = db.Close()

	snap, cnt, err := rt.ImportTokens(ctx, PlatformAntigravity, "1//ag-refresh")
	if err != nil || cnt != 1 || len(snap.AntigravityAccounts) != 1 {
		t.Fatalf("import antigravity failed: cnt=%d err=%v", cnt, err)
	}
	ag := snap.AntigravityAccounts[0]
	if ag.Quota == nil || ag.Quota.SubscriptionTier != "PRO" || len(ag.Quota.Buckets) != 2 || len(ag.Quota.Models) != 2 {
		t.Fatalf("unexpected antigravity quota: %+v", ag.Quota)
	}

	// 预置内存凭据库中的旧登录态，验证切号仅写入隔离内存库（绝不碰真实 Windows 凭据管理器）、不写明文回退文件且快照全加密
	memCreds, ok := rt.creds.(*hostenv.MemoryCredentialStore)
	if !ok {
		t.Fatalf("expected isolated memoryCredentialStore in test runtime, got %T", rt.creds)
	}
	origCred := []byte(`{"token":{"access_token":"orig-access","refresh_token":"orig-refresh"}}`)
	_ = memCreds.Write(agWinCredTarget, agWinCredUser, origCred)

	// 切号写入系统凭据库 + 桌面回退文件 + state.vscdb（与 cockpit-tools 双写策略一致，防止旧回退文件复活旧账号）
	swRes, err := rt.SwitchAccount(ctx, PlatformAntigravity, ag.ID, boolPtr(false))
	if err != nil {
		t.Fatalf("switch antigravity failed: %v", err)
	}
	fbRaw, fbErr := os.ReadFile(rt.antigravityFallbackPath())
	if fbErr != nil || !strings.Contains(string(fbRaw), "1//ag-refresh") {
		t.Fatalf("expected desktop fallback token file synced with new account, err=%v raw=%s", fbErr, string(fbRaw))
	}
	gotCred, found, _ := memCreds.Read(agWinCredTarget)
	if !found || !strings.Contains(string(gotCred), "1//ag-refresh") {
		t.Fatalf("expected isolated memory cred updated, found=%v raw=%s", found, string(gotCred))
	}
	if extracted, rErr := readRefreshTokenFromAntigravityDB(dbPath); rErr != nil || extracted != "1//ag-refresh" {
		t.Fatalf("state.vscdb injection readback failed: got=%q err=%v", extracted, rErr)
	}

	// 验证切号快照目录中不存在任何明文 Token 或裸 Base64
	snapDir := filepath.Join(rt.switchSnapshotsDir(), swRes.SnapshotID)
	snapEntries, _ := os.ReadDir(snapDir)
	if len(snapEntries) == 0 {
		t.Fatalf("expected encrypted switch snapshot files in %s", snapDir)
	}
	for _, de := range snapEntries {
		rawSnap, _ := os.ReadFile(filepath.Join(snapDir, de.Name()))
		text := string(rawSnap)
		for _, leaked := range []string{"orig-access", "orig-refresh", "1//ag-refresh", "ya29.ag-access", "blobB64"} {
			if strings.Contains(text, leaked) {
				t.Fatalf("switch snapshot %s leaked plaintext marker %q", de.Name(), leaked)
			}
		}
	}

	// 回滚切号快照：隔离内存凭据应精准恢复为切前原值
	if _, err = rt.RollbackSwitchSnapshot(ctx, swRes.SnapshotID); err != nil {
		t.Fatalf("rollback antigravity snapshot failed: %v", err)
	}
	restoredCred, found, _ := memCreds.Read(agWinCredTarget)
	if !found || string(restoredCred) != string(origCred) {
		t.Fatalf("expected original credential restored in memory store, got found=%v val=%s", found, string(restoredCred))
	}

	// 403 VALIDATION_REQUIRED 识别（自动补齐 authuser/login_hint/Email 便于复制到其他浏览器验证）
	forbiddenMode = true
	snap, _ = rt.RefreshAccount(ctx, PlatformAntigravity, ag.ID, true)
	ag2 := snap.AntigravityAccounts[0]
	if !ag2.RequiresReauth || ag2.Quota == nil || !ag2.Quota.IsForbidden ||
		!strings.HasPrefix(ag2.ValidationURL, "https://accounts.google.com/verify?") ||
		!strings.Contains(ag2.ValidationURL, "authuser=ag%40example.com") ||
		!strings.Contains(ag2.ValidationURL, "login_hint=ag%40example.com") {
		t.Fatalf("expected 403 forbidden state with email-targeted validation url, got: %+v", ag2)
	}
}

func TestHostIsolationAndNoHardcodedOAuthSecrets(t *testing.T) {
	t.Setenv("APPDATA", filepath.Join(t.TempDir(), "host-roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(t.TempDir(), "host-local"))
	t.Setenv("CODEX_HOME", filepath.Join(t.TempDir(), "host-codex"))
	t.Setenv(envAntigravityOAuthClientID, "env-ag-id")
	t.Setenv(envAntigravityOAuthClientSecret, "env-ag-secret")
	t.Setenv(envCodexOAuthClientID, "env-codex-id")

	root := t.TempDir()
	home := filepath.Join(root, "sandbox-home")
	paths := foundation.AppPaths{
		DataDir:    filepath.Join(root, "data"),
		DBPath:     filepath.Join(root, "data", "mote.db"),
		BackupsDir: filepath.Join(root, "backups"),
		TempDir:    filepath.Join(root, "tmp"),
	}
	_ = os.MkdirAll(paths.DataDir, 0o755)
	store, err := persistence.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	vault, err := persistence.OpenSecretVault(paths.DataDir)
	if err != nil {
		t.Fatalf("open vault: %v", err)
	}

	rt := NewRuntimeWithHome(paths, home, store, vault, logging.NewLogger(50), nil)
	defer rt.Shutdown(context.Background())

	if _, isMem := rt.creds.(*hostenv.MemoryCredentialStore); !isMem {
		t.Fatalf("NewRuntimeWithHome must use memoryCredentialStore, got %T", rt.creds)
	}
	if !strings.HasPrefix(rt.appDataDir, home) || !strings.HasPrefix(rt.localAppDir, home) || !strings.HasPrefix(rt.codexHomeDir(), home) {
		t.Fatalf("NewRuntimeWithHome leaked host env dirs: appData=%s localApp=%s codex=%s", rt.appDataDir, rt.localAppDir, rt.codexHomeDir())
	}
	if _, err = rt.StartOAuth(context.Background(), PlatformAntigravity, "browser", ""); err == nil {
		t.Fatal("expected Antigravity OAuth to fail cleanly without hardcoded client credentials")
	}
	if _, err = rt.StartOAuth(context.Background(), PlatformCodex, "browser", ""); err == nil {
		t.Fatal("expected Codex OAuth to fail cleanly without hardcoded client_id")
	}
	if _, err = rt.ExportData(ExportDataInput{Mode: "cockpit_zip"}); err == nil {
		t.Fatal("expected plaintext cockpit_zip export to be rejected")
	}
	if _, err = rt.CreateManagedBackup(context.Background(), "manual", "cockpit_zip", ""); err == nil {
		t.Fatal("expected plaintext cockpit_zip managed backup to be rejected")
	}
	if _, err = rt.CreateManagedBackup(context.Background(), "manual", "cockpit_json", ""); err == nil {
		t.Fatal("expected plaintext cockpit_json managed backup to be rejected")
	}
	if _, err = rt.CreateManagedBackup(context.Background(), "manual", "encrypted", ""); err == nil {
		t.Fatal("expected encrypted managed backup without passphrase to fail rather than downgrade")
	}
}

func TestWorkBuddyEncryptedLocalImportCreditsCheckinAndSwitch(t *testing.T) {
	rt, _ := newTestRuntime(t)
	ctx := context.Background()

	var rawKey [32]byte
	for i := range rawKey {
		rawKey[i] = byte(70 + i)
	}
	rt.providers.WorkBuddy.WBKeyOverride = newWBOfficialKey(rawKey)

	checkedIn := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("User-Agent"), "Chrome/") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/v2/plugin/accounts":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"accounts": []map[string]any{
						{"uid": "wb_u1", "nickname": "大橘", "email": "daju@qq.com", "lastLogin": true},
					},
				},
			})
		case "/v2/plugin/auth/token/refresh":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"accessToken":  "wb_access_v2",
					"refreshToken": "wb_refresh_v2",
					"expiresIn":    7200,
				},
			})
		case "/v2/billing/meter/get-dosage-notify":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{"dosageNotifyCode": "0", "dosageNotifyZh": "正常"},
			})
		case "/v2/billing/meter/get-payment-type":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": "pro"})
		case "/billing/meter/get-user-resource-summary":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"Packages": []map[string]any{
						{"PackageCode": wbPkgProMon, "CycleRemainCapacity": 750},
						{"PackageCode": wbPkgActivity, "CycleRemainCapacity": 30},
						{"PackageCode": wbPkgExtra, "CycleRemainCapacity": 120},
					},
				},
			})
		case "/billing/meter/get-user-resource-paid-packages":
			laterExp := time.Now().Add(48 * time.Hour).UnixMilli()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"TotalCount": 2,
					"Accounts": []map[string]any{
						{
							"ResourceId":                 "r_pro",
							"PackageCode":                wbPkgProMon,
							"PackageName":                "专业版月包",
							"Status":                     0,
							"CycleCapacitySizePrecise":   "1000",
							"CycleCapacityRemainPrecise": "750",
						},
						{
							"ResourceId":                 "r_addon",
							"PackageCode":                wbPkgExtra,
							"PackageName":                "加量包",
							"Status":                     0,
							"CycleCapacitySizePrecise":   "200",
							"CycleCapacityRemainPrecise": "120",
							"DeductionEndTime":           laterExp,
						},
					},
				},
			})
		case "/billing/meter/get-user-resource-free-packages":
			soonExp := time.Now().Add(12 * time.Hour).UnixMilli()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"TotalCount": 1,
					"Accounts": []map[string]any{
						{
							"ResourceId":   "r_daily_slice",
							"PackageCode":  wbPkgActivity,
							"PackageName":  "签到活动包",
							"Status":       0,
							"CapacityType": 4,
							"SlicePeriodUsageDetails": []map[string]any{
								{"SlicePeriodCapacitySizePrecise": "50", "SlicePeriodCapacityRemainPrecise": "30"},
							},
							"DeductionEndTime": soonExp,
						},
					},
				},
			})
		case "/v2/billing/meter/checkin-activity-status":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"today_checked_in": checkedIn,
					"active":           true,
					"streak_days":      3,
					"daily_credit":     20,
				},
			})
		case "/v2/billing/meter/daily-checkin":
			checkedIn = true
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{"success": true, "streak_days": 4, "credit": 20, "message": "签到成功 +20 积分"},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	rt.providers.WorkBuddy.APIBase = srv.URL

	// 写入加密版 workbuddy-desktop.info
	authFile := rt.workBuddyAuthFilePath()
	_ = os.MkdirAll(filepath.Dir(authFile), 0o755)
	plainSession := map[string]any{
		"account": map[string]any{"uid": "wb_u1", "nickname": "大橘"},
		"auth":    map[string]any{"accessToken": "wb_u1+wb_access_v1", "refreshToken": "wb_refresh_v1"},
		"accounts": []any{
			map[string]any{"uid": "wb_u1", "nickname": "大橘", "lastLogin": true},
			map[string]any{"uid": "wb_u2", "nickname": "小号", "lastLogin": false},
		},
		"allAccounts": []any{
			map[string]any{"uid": "wb_u1", "nickname": "大橘", "lastLogin": true},
		},
	}
	encSession, err := encodeWBSessionWithKey(plainSession, rt.providers.WorkBuddy.WBKeyOverride)
	if err != nil {
		t.Fatalf("encode local wb: %v", err)
	}
	rawEnc, _ := json.MarshalIndent(encSession, "", "  ")
	_ = os.WriteFile(authFile, rawEnc, 0o600)

	snap, err := rt.ImportLocal(ctx, PlatformWorkBuddy)
	if err != nil || len(snap.WorkBuddyAccounts) != 1 {
		t.Fatalf("import local workbuddy failed: err=%v count=%d", err, len(snap.WorkBuddyAccounts))
	}
	wb := snap.WorkBuddyAccounts[0]
	if wb.Quota == nil || wb.Quota.PlanBadge != "PRO" || wb.Quota.TotalLeft != 900 || wb.Quota.Expiring24h != 30 {
		t.Fatalf("unexpected workbuddy quota aggregation: %+v", wb.Quota)
	}
	if wb.Checkin == nil || wb.Checkin.CheckedInToday || wb.Checkin.StreakDays != 3 {
		t.Fatalf("unexpected initial checkin state: %+v", wb.Checkin)
	}

	// 执行每日签到
	snap, chk, err := rt.PerformWorkBuddyCheckin(ctx, wb.ID)
	if err != nil || !chk.CheckedInToday || chk.StreakDays != 4 {
		t.Fatalf("perform checkin failed: state=%+v err=%v", chk, err)
	}

	// 制造登出标记后切号，验证加密写回 + 清理 .logged-out + 回读校验
	marker := workBuddyLogoutMarkerPath(authFile)
	_ = os.WriteFile(marker, []byte("1"), 0o600)
	if _, err = rt.SwitchAccount(ctx, PlatformWorkBuddy, wb.ID, boolPtr(false)); err != nil {
		t.Fatalf("switch workbuddy failed: %v", err)
	}
	if fileExistsRegular(marker) {
		t.Fatal("expected .logged-out marker removed after switch")
	}
	writtenBytes, _ := os.ReadFile(authFile)
	var writtenMap map[string]any
	_ = json.Unmarshal(writtenBytes, &writtenMap)
	if !containsWBEncryptedWrapper(writtenMap) {
		t.Fatal("expected switched workbuddy-desktop.info to stay encrypted")
	}
}

func TestV2ToV3CodexAPIKeyMigrationAndCRUD(t *testing.T) {
	root := t.TempDir()
	paths := foundation.AppPaths{
		DataDir: filepath.Join(root, "data"),
		DBPath:  filepath.Join(root, "data", "mote.db"),
		TempDir: filepath.Join(root, "tmp"),
	}
	_ = os.MkdirAll(paths.DataDir, 0o755)
	store, err := persistence.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	vault, err := persistence.OpenSecretVault(paths.DataDir)
	if err != nil {
		t.Fatalf("open vault: %v", err)
	}

	sealedKey, _ := vault.Seal("sk-legacy-codex-123456")
	legacyDoc := map[string]any{
		"accounts": []map[string]any{
			{"id": "old_1", "name": "Legacy Codex", "target": "codex", "baseUrl": "https://api.example.com/v1", "apiKeySealed": sealedKey, "apiKeyMasked": "sk-leg•••3456"},
			{"id": "old_2", "name": "Legacy Claude", "target": "claude", "apiKeySealed": sealedKey},
		},
	}
	rawV2, _ := json.Marshal(legacyDoc)
	_ = store.PutDocument(context.Background(), aihubNamespace, aihubStateKeyV2, string(rawV2), time.Now().UnixMilli())

	rt := NewRuntimeWithHome(paths, filepath.Join(root, "home"), store, vault, logging.NewLogger(50), nil)
	defer rt.Shutdown(context.Background())

	snap := rt.Snapshot()
	if len(snap.CodexAccounts) != 1 || snap.CodexAccounts[0].DisplayName != "Legacy Codex" {
		t.Fatalf("expected 1 migrated codex api key account, got: %+v", snap.CodexAccounts)
	}
	if _, err = rt.UpdateAccountMeta(context.Background(), PlatformCodex, snap.CodexAccounts[0].ID, "主力备注", []string{"工作", "工作", "API"}, nil); err != nil {
		t.Fatalf("update meta failed: %v", err)
	}
	snap = rt.Snapshot()
	if snap.CodexAccounts[0].Notes != "主力备注" || len(snap.CodexAccounts[0].Tags) != 2 {
		t.Fatalf("unexpected meta after dedup: %+v", snap.CodexAccounts[0])
	}
	snap, err = rt.DeleteAccount(context.Background(), PlatformCodex, snap.CodexAccounts[0].ID)
	if err != nil || len(snap.CodexAccounts) != 0 {
		t.Fatalf("delete account failed: %v", err)
	}
}

func TestOAuthExternalFileAndLocalClientDiscovery(t *testing.T) {
	ctx := context.Background()

	// 1. 验证从隔离目录中模拟的本机 Antigravity 客户端 (app.asar + language_server.exe) 自动发现并多密钥配对
	rt, _ := newTestRuntime(t)
	rt.providers.Antigravity.OAuthClientID = ""
	rt.providers.Antigravity.OAuthClientSecret = ""
	rt.providers.Codex.OAuthClientID = ""

	agResDir := filepath.Join(rt.localAppDir, "Programs", "Antigravity", "resources")
	agBinDir := filepath.Join(agResDir, "bin")
	_ = os.MkdirAll(agBinDir, 0o755)

	fakeOtherCID := "888888888888-aaaaaaaaaaaaaaaaaaaaaaaaaaaa.apps.googleusercontent.com"
	fakeTargetCID := "107100600001-bbbbbbbbbbbbbbbbbbbbbbbbbbbb.apps.googleusercontent.com"
	fakeSecPrefix := "GOC" + "SPX-"
	fakeWrongSec1 := fakeSecPrefix + "WrongSecretOne11111111111111"
	fakeRightSec := fakeSecPrefix + "RightSecretTwo22222222222222"
	fakeWrongSec3 := fakeSecPrefix + "WrongSecretThr33333333333333"

	mockAsar := `other_config: { clientId: '` + fakeOtherCID + `', scopes: ['openid'] } ` +
		`desktop_config: { clientId: '` + fakeTargetCID + `', scopes: ['openid', 'https://www.googleapis.com/auth/aicode'] }`
	if err := os.WriteFile(filepath.Join(agResDir, "app.asar"), []byte(mockAsar), 0o600); err != nil {
		t.Fatalf("write mock app.asar: %v", err)
	}
	mockLS := "header..." + fakeWrongSec1 + "mid..." + fakeRightSec + "tail..." + fakeWrongSec3 + "cid:" + fakeOtherCID
	if err := os.WriteFile(filepath.Join(agBinDir, "language_server.exe"), []byte(mockLS), 0o600); err != nil {
		t.Fatalf("write mock language_server.exe: %v", err)
	}

	var tokenHits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokenHits++
		_ = r.ParseForm()
		gotCID := r.FormValue("client_id")
		gotSec := r.FormValue("client_secret")
		gotRT := r.FormValue("refresh_token")
		if gotCID != fakeTargetCID || gotSec != fakeRightSec {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "invalid_client"})
			return
		}
		if gotRT == "mote_oauth_client_pair_probe" {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "invalid_grant"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":  "ya29.discovered-access",
			"refresh_token": gotRT,
			"expires_in":    3600,
		})
	}))
	defer srv.Close()
	rt.providers.Antigravity.TokenURL = srv.URL

	tok, errCode, err := rt.refreshAntigravityToken(ctx, "1//test-refresh-discovered")
	if err != nil || errCode != "" || tok.AccessToken != "ya29.discovered-access" {
		t.Fatalf("expected auto-discovered Antigravity OAuth refresh to succeed, got tok=%+v errCode=%q err=%v", tok, errCode, err)
	}
	hitsAfterFirst := tokenHits
	// 二次刷新必须命中内存/密文缓存，不再重复探测
	tok2, _, err := rt.refreshAntigravityToken(ctx, "1//test-refresh-discovered")
	if err != nil || tok2.AccessToken != "ya29.discovered-access" || tokenHits != hitsAfterFirst+1 {
		t.Fatalf("expected cached verified pair on second refresh (hits=%d -> %d), err=%v", hitsAfterFirst, tokenHits, err)
	}

	// 2. 验证 Codex 从 id_token 的 aud 声明自动发现 client_id
	codexJWT := makeFakeJWT(map[string]any{
		"email": "aud-test@openai.com",
		"aud":   []string{"app_TestDiscoveredCodex123456"},
		"exp":   time.Now().Add(time.Hour).Unix(),
	})
	gotCodexCID, err := rt.resolveCodexOAuthClientID(codexJWT)
	if err != nil || gotCodexCID != "app_TestDiscoveredCodex123456" {
		t.Fatalf("expected Codex client_id from JWT aud, got %q err=%v", gotCodexCID, err)
	}

	// 3. 验证外部配置文件 <DataDir>/oauth_clients.json 优先于本机扫描
	extPayload := `{"antigravity":{"client_id":"ext-ag-cid","client_secret":"ext-ag-sec"},"codex":{"client_id":"app_ExternalFileCodex999999"}}`
	if err := os.WriteFile(rt.externalOAuthClientsPath(), []byte(extPayload), 0o600); err != nil {
		t.Fatalf("write oauth_clients.json: %v", err)
	}
	extCID, extSec, err := rt.resolveAntigravityOAuthClient()
	if err != nil || extCID != "ext-ag-cid" || extSec != "ext-ag-sec" {
		t.Fatalf("expected external oauth_clients.json to override local scan, got cid=%q sec=%q err=%v", extCID, extSec, err)
	}
	extCodexCID, err := rt.resolveCodexOAuthClientID()
	if err != nil || extCodexCID != "app_ExternalFileCodex999999" {
		t.Fatalf("expected external codex client_id, got %q err=%v", extCodexCID, err)
	}
}
