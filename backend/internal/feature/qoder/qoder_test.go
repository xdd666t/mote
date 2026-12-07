package qoder

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"mote/backend/internal/ai/runtime"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/persistence"
)

func TestQoderV10AndCLICryptoRoundtrip(t *testing.T) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	plain := []byte(`{"token":"tok_abc","user":{"id":"u1","email":"dev@qoder.cn"}}`)
	enc, err := encryptV10WithKey(key, plain)
	if err != nil {
		t.Fatalf("encryptV10WithKey failed: %v", err)
	}
	dec, err := decryptV10WithKey(key, enc)
	if err != nil || string(dec) != string(plain) {
		t.Fatalf("v10 roundtrip mismatch: got %q err=%v", string(dec), err)
	}

	cliDir := filepath.Join(t.TempDir(), ".qoder-cn", ".auth")
	encCLI, err := encryptCLIBytes(cliDir, plain)
	if err != nil {
		t.Fatalf("encryptCLIBytes failed: %v", err)
	}
	decCLI, err := decryptCLIBytes(cliDir, encCLI)
	if err != nil || string(decCLI) != string(plain) {
		t.Fatalf("cli roundtrip mismatch: got %q err=%v", string(decCLI), err)
	}
}

func TestQoderChannelMarkerIsolation(t *testing.T) {
	cnInfo := map[string]any{"login_source": "qoder_cn"}
	globalInfo := map[string]any{"login_source": "qoder"}
	if err := validateChannelMarker(cnInfo, nil, ChannelCN); err != nil {
		t.Fatalf("expected CN valid, got %v", err)
	}
	if err := validateChannelMarker(cnInfo, nil, ChannelGlobal); err == nil {
		t.Fatalf("expected CN marker rejected on Global channel")
	}
	if err := validateChannelMarker(globalInfo, nil, ChannelCN); err == nil {
		t.Fatalf("expected Global marker rejected on CN channel")
	}
}

func TestQoderParseQuotaEnvelope(t *testing.T) {
	raw := map[string]any{
		"displayMode": "personal",
		"qoderUsage": map[string]any{
			"plan_tier_name": "PRO",
			"userQuota":      map[string]any{"used": 300.0, "total": 1000.0},
			"addOnQuota":     map[string]any{"used": 50.0, "total": 200.0},
		},
	}
	q := parseQoderQuota(nil, nil, raw, "FREE")
	if q.PlanTag != "PRO" || !q.HasUsage || q.TotalUsagePercent != 30 || q.RemainingPercent != 70 {
		t.Fatalf("unexpected parsed quota: %+v", q)
	}
	if !q.AddOnQuota.Present || q.AddOnQuota.Remaining != 150 {
		t.Fatalf("unexpected addon quota: %+v", q.AddOnQuota)
	}
}

func TestQoderSwitchReconcileAndUsageScanner(t *testing.T) {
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
	cmd, err := plug.buildUpsertCmd(upsertInput{
		Email: "alice@qoder.cn", UserID: "u_cn_1", DisplayName: "Alice CN",
		Channel: ChannelCN, AccessToken: "at_cn_123", RefreshToken: "rt_cn_456",
		PlanType: "PRO",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	acc, _, err := plug.svc.Store.UpsertAccount(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}

	restartFalse := false
	res, err := plug.SwitchAccount(ctx, acc, spi.SwitchOptions{RestartClient: &restartFalse})
	if err != nil {
		t.Fatalf("SwitchAccount failed: %v", err)
	}
	if res.AccountID != acc.ID {
		t.Fatalf("unexpected switch result: %+v", res)
	}
	st, matched := plug.ReconcileClient(ctx, []spi.StoredAccount{acc}, acc.ID)
	if !st.Detected || matched != acc.ID {
		t.Fatalf("expected local CLI credential matched, got st=%+v matched=%s", st, matched)
	}

	// Verify local.db metadata-only scanner & CLI JSONL scanner
	dbPath := filepath.Join(dir, "local.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		CREATE TABLE chat_session (id TEXT, title TEXT);
		CREATE TABLE chat_message (id TEXT, session_id TEXT, gmt_create INTEGER, model_info TEXT, token_info TEXT, content TEXT);
		INSERT INTO chat_session VALUES ('s1', 'Mote Refactor');
		INSERT INTO chat_message VALUES ('m1', 's1', ?, '{"model":"claude-3-7-sonnet"}', '{"prompt_tokens":1000,"cached_tokens":400,"completion_tokens":200}', 'SECRET_BODY');
	`, time.Now().UnixMilli())
	_ = db.Close()
	if err != nil {
		t.Fatal(err)
	}

	cliProj := filepath.Join(dir, ".qoder-cn", "projects", "demo")
	if err := os.MkdirAll(cliProj, 0o700); err != nil {
		t.Fatal(err)
	}
	line, _ := json.Marshal(map[string]any{
		"timestamp": time.Now().UnixMilli(),
		"model":     "qwen-coder",
		"usage":     map[string]any{"input_tokens": 500, "output_tokens": 120},
	})
	if err := os.WriteFile(filepath.Join(cliProj, "sess1.jsonl"), append(line, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}

	evs := plug.scanner.Scan([]qoderLocalSource{{Channel: ChannelCN, DBPath: dbPath, CLIDir: filepath.Join(dir, ".qoder-cn", "projects")}}, true)
	if len(evs) != 2 {
		t.Fatalf("expected 2 scanned events (1 db + 1 jsonl), got %d: %+v", len(evs), evs)
	}
	desc := plug.Descriptor()
	if desc.ID != PlatformID || len(desc.GlyphLayers) != 2 || len(desc.Partitions) != 2 {
		t.Fatalf("unexpected descriptor: %+v", desc)
	}

	san := plug.SanitizeExportAccount(spi.PortableAccount{
		Credentials: json.RawMessage(`{"accessToken":"at","refreshToken":"rt","userInfoRaw":{"id":"u1"},"userPlanRaw":{"plan":"pro"},"creditUsageRaw":{"used":10}}`),
	}, "encrypted")
	var got map[string]any
	if err := json.Unmarshal(san.Credentials, &got); err != nil {
		t.Fatalf("unmarshal sanitized creds: %v", err)
	}
	for _, stripped := range []string{"userPlanRaw", "creditUsageRaw"} {
		if _, leaked := got[stripped]; leaked {
			t.Fatalf("expected %s stripped on Qoder export", stripped)
		}
	}
	if got["accessToken"] != "at" || got["userInfoRaw"] == nil {
		t.Fatalf("expected essential Qoder creds preserved, got %+v", got)
	}
}

func TestQoderRefreshPreservesQuotaOnUsageErrorAndTransientRenew(t *testing.T) {
	failRenew5xx := false
	failUsage500 := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case qoderUserStatusPath:
			if failRenew5xx {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "u_q1", "email": "dev@qoder.cn", "login_source": "qoder_cn"})
		case qoderDeviceRefreshPath:
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte("upstream 502"))
		case qoderUserPlanPath:
			_ = json.NewEncoder(w).Encode(map[string]any{"plan": "PRO", "login_source": "qoder_cn"})
		case qoderCreditUsagePath:
			if failUsage500 {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte("temporary usage failure"))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"displayMode": "personal",
				"qoderUsage":  map[string]any{"plan_tier_name": "PRO", "userQuota": map[string]any{"used": 100.0, "total": 1000.0}},
			})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	vault, err := persistence.OpenSecretVault(filepath.Join(dir, "vault.key"))
	if err != nil {
		t.Fatal(err)
	}
	plug := New()
	plug.CNAPIBase = srv.URL
	rt, err := runtime.NewRuntimeWithHome(dir, foundation.AppPaths{DataDir: dir}, nil, vault, nil, nil, plug)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()

	ctx := context.Background()
	acc, _, err := rt.Repo.UpsertAccount(ctx, spi.UpsertAccountCmd{
		ID: "qd_test_1", Platform: PlatformID, PartitionKey: ChannelCN, Identity: "dev@qoder.cn",
		CredentialsSealed: plug.sealCredentials(Credentials{AccessToken: "at_1", RefreshToken: "rt_1"}),
		Payload:           json.RawMessage(`{"channel":"cn","userId":"u_q1","expiresAt":` + jsonNumber(time.Now().Add(10*24*time.Hour).UnixMilli()) + `}`),
		Quota:             json.RawMessage(`{"planTag":"PRO","hasUsage":true,"remainingPercent":90}`),
	})
	if err != nil {
		t.Fatal(err)
	}

	// 1. creditUsage 失败时 mut.Quota 必须为 nil，避免把旧配额覆盖清零
	mut, err := plug.RefreshAccount(ctx, acc, true)
	if err == nil {
		t.Fatalf("expected creditUsage error")
	}
	if len(mut.Quota) != 0 {
		t.Fatalf("expected nil Quota on creditUsage failure, got %s", string(mut.Quota))
	}

	// 2. 401 触发续期遇到 502 临时故障时不得误标 RequiresReauth=true
	failRenew5xx = true
	mut, err = plug.RefreshAccount(ctx, acc, true)
	if err == nil {
		t.Fatalf("expected 502 renew error")
	}
	if mut.RequiresReauth != nil && *mut.RequiresReauth {
		t.Fatalf("expected transient 502 renew error NOT to mark RequiresReauth=true")
	}
}

func jsonNumber(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}
