package aihub

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
)

func TestAccountSwitchCaptureAndRollback(t *testing.T) {
	dir := t.TempDir()
	homeDir := filepath.Join(dir, "home")
	claudePath := filepath.Join(homeDir, ".claude", "settings.json")
	originalContent := "{\n  \"env\": {\n    \"ANTHROPIC_BASE_URL\": \"https://original.example.com\",\n    \"ANTHROPIC_MODEL\": \"claude-sonnet-4-5\"\n  }\n}\n"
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
	vault, err := persistence.OpenSecretVault(paths.DataDir)
	if err != nil {
		t.Fatal(err)
	}

	rt := NewRuntimeWithHome(paths, homeDir, store, vault, logging.NewLogger(100), nil)
	ctx := context.Background()

	// 1. 确认空快照数组均序列化为 [] 而非 null
	initJSON, _ := json.Marshal(rt.Snapshot())
	for _, field := range []string{`"accounts":null`, `"mcpServers":null`, `"snapshots":null`} {
		if strings.Contains(string(initJSON), field) {
			t.Fatalf("expected [] instead of null for %s", field)
		}
	}

	// 2. 捕获本机现有 Claude 配置
	capSnap, err := rt.CaptureCurrentCLI(ctx, "claude", "本机原装配置")
	if err != nil || len(capSnap.Accounts) != 1 {
		t.Fatalf("CaptureCurrentCLI failed: %v", err)
	}

	// 3. 新建另一个账号档案并切换（确认密钥加密落盘、绝不泄露明文）
	addSnap, err := rt.UpsertAccount(ctx, AccountUpsertInput{
		Name:           "Claude Max 工作号",
		Target:         "claude",
		Provider:       "anthropic",
		PlanLabel:      "Max 5x",
		BaseURL:        "https://work-relay.example.com",
		Model:          "claude-opus-4-1",
		APIKey:         "sk-ant-secret-work-998877",
		QuotaMode:      "window",
		Quota5hPct:     82,
		QuotaWeeklyPct: 68,
	})
	if err != nil || len(addSnap.Accounts) != 2 {
		t.Fatalf("UpsertAccount failed: %v", err)
	}
	rawDoc, _, _ := store.GetDocument(ctx, aihubNamespace, aihubStateKey)
	if strings.Contains(rawDoc, "sk-ant-secret-work-998877") {
		t.Fatal("plaintext API key leaked into SQLite store!")
	}

	targetID := addSnap.Accounts[1].ID
	actSnap, err := rt.ActivateAccount(ctx, targetID)
	if err != nil {
		t.Fatalf("ActivateAccount failed: %v", err)
	}
	if len(actSnap.Snapshots) != 1 {
		t.Fatalf("expected automatic pre-write backup snapshot, got %d", len(actSnap.Snapshots))
	}
	writtenRaw, _ := os.ReadFile(claudePath)
	if !strings.Contains(string(writtenRaw), "https://work-relay.example.com") {
		t.Fatalf("expected switched base url in settings.json, got %s", string(writtenRaw))
	}

	// 4. 一键无损回滚到切换前原样
	if _, err = rt.RestoreSnapshot(ctx, actSnap.Snapshots[0].ID); err != nil {
		t.Fatalf("RestoreSnapshot failed: %v", err)
	}
	restoredRaw, _ := os.ReadFile(claudePath)
	if string(restoredRaw) != originalContent {
		t.Fatalf("rollback mismatch:\ngot:  %q\nwant: %q", string(restoredRaw), originalContent)
	}
}
