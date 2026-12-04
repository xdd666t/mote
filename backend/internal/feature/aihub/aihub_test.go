package aihub

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
)

func TestGatewayFailoverOn429AndSecretEncryption(t *testing.T) {
	dir := t.TempDir()
	paths, err := foundation.ResolveAppPaths(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := persistence.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	vault, err := persistence.OpenSecretVault(paths.DataDir)
	if err != nil {
		t.Fatal(err)
	}

	// 上游 1 强制返回 429 限流，上游 2 正常返回 200
	upstream1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"message":"rate limit exceeded"}}`))
	}))
	defer upstream1.Close()

	upstream2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-backup-account-key-9999" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-ok","choices":[{"message":{"content":"failover success"}}]}`))
	}))
	defer upstream2.Close()

	rt := NewRuntimeWithHome(paths, filepath.Join(dir, "home"), store, vault, logging.NewLogger(100), nil, nil)
	defer func() { _ = rt.Shutdown(context.Background()) }()

	ctx := context.Background()
	_, err = rt.UpdateConfig(ctx, ProxyConfig{
		EngineMode:      "builtin_gateway",
		Host:            "127.0.0.1",
		Port:            18391,
		LocalAPIKey:     "mote-test-key",
		RoutingStrategy: "priority",
		FailoverOn429:   true,
		CooldownSeconds: 120,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = rt.UpsertAccount(ctx, AccountUpsertInput{
		Name:          "主力账号-限流测试",
		Provider:      "openai",
		AuthMode:      "api_key",
		BaseURL:       upstream1.URL,
		APIKey:        "sk-primary-account-key-1111",
		Models:        []string{"gpt-4o"},
		Enabled:       true,
		QuotaWindow5h: 12,
		QuotaWeekly:   40,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = rt.UpsertAccount(ctx, AccountUpsertInput{
		Name:          "备用账号-自动切号",
		Provider:      "openai",
		AuthMode:      "api_key",
		BaseURL:       upstream2.URL,
		APIKey:        "sk-backup-account-key-9999",
		Models:        []string{"gpt-4o"},
		Enabled:       true,
		QuotaWindow5h: 95,
		QuotaWeekly:   88,
	})
	if err != nil {
		t.Fatal(err)
	}

	// 验证落盘密文绝不包含明文密钥
	rawDoc, ok, err := store.GetDocument(ctx, aihubNamespace, aihubStateKey)
	if err != nil || !ok {
		t.Fatalf("expected persisted state document, err=%v", err)
	}
	if strings.Contains(rawDoc, "sk-backup-account-key-9999") {
		t.Fatal("plaintext API key leaked into persisted JSON document!")
	}

	snap, err := rt.StartProxy()
	if err != nil {
		t.Fatalf("StartProxy failed: %v", err)
	}

	reqBody := bytes.NewBufferString(`{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}]}`)
	req, _ := http.NewRequest(http.MethodPost, snap.ProxyStatus.EndpointURL+"/v1/chat/completions", reqBody)
	req.Header.Set("Authorization", "Bearer mote-test-key")
	req.Header.Set("Content-Type", "application/json")

	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("gateway request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 after 429 failover, got %d", resp.StatusCode)
	}
	if resp.Header.Get("X-Mote-Account") != "备用账号-自动切号" {
		t.Fatalf("expected failover to backup account, got header %q", resp.Header.Get("X-Mote-Account"))
	}
	if resp.Header.Get("X-Mote-Failover-From") != "主力账号-限流测试" {
		t.Fatalf("expected X-Mote-Failover-From header, got %q", resp.Header.Get("X-Mote-Failover-From"))
	}
}

func TestCLISwitchAndSnapshotRollback(t *testing.T) {
	dir := t.TempDir()
	homeDir := filepath.Join(dir, "home")
	claudePath := filepath.Join(homeDir, ".claude", "settings.json")
	originalContent := "{\n  \"env\": {\n    \"ANTHROPIC_BASE_URL\": \"https://original.example.com\"\n  }\n}\n"
	if err := persistence.AtomicWriteFile(claudePath, []byte(originalContent), 0o600); err != nil {
		t.Fatal(err)
	}

	paths, err := foundation.ResolveAppPaths(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := persistence.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	rt := NewRuntimeWithHome(paths, homeDir, store, nil, logging.NewLogger(100), nil, nil)
	ctx := context.Background()

	// 验证初始空快照中所有数组均序列化为 [] 而非 null（防止前端空数组读取崩溃）
	initJSON, err := json.Marshal(rt.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"accounts":null`, `"profiles":null`, `"mcpServers":null`, `"snapshots":null`, `"requestLogs":null`} {
		if strings.Contains(string(initJSON), field) {
			t.Fatalf("expected JSON array instead of null for %s", field)
		}
	}

	snap, err := rt.ApplyCLIProfile(ctx, "claude", "", true)
	if err != nil {
		t.Fatalf("ApplyCLIProfile failed: %v", err)
	}
	if len(snap.Snapshots) != 1 {
		t.Fatalf("expected 1 backup snapshot, got %d", len(snap.Snapshots))
	}

	updatedRaw, err := os.ReadFile(claudePath)
	if err != nil {
		t.Fatal(err)
	}
	var updatedDoc map[string]any
	if err = json.Unmarshal(updatedRaw, &updatedDoc); err != nil {
		t.Fatal(err)
	}
	envMap := updatedDoc["env"].(map[string]any)
	if envMap["ANTHROPIC_BASE_URL"] != "http://127.0.0.1:8317" {
		t.Fatalf("expected claude base url switched to local gateway, got %v", envMap["ANTHROPIC_BASE_URL"])
	}

	// 一键回滚到切换前原样
	_, err = rt.RestoreSnapshot(ctx, snap.Snapshots[0].ID)
	if err != nil {
		t.Fatalf("RestoreSnapshot failed: %v", err)
	}
	restoredRaw, err := os.ReadFile(claudePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(restoredRaw) != originalContent {
		t.Fatalf("restored content mismatch:\ngot:  %q\nwant: %q", string(restoredRaw), originalContent)
	}
}
