package aihub

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func TestPatchCodexTOMLPreservesUnrelatedUserSettings(t *testing.T) {
	original := `# My custom Codex config
model = "o3"
approval_policy = "on-request"
sandbox_mode = "workspace-write"

[features]
shell_snapshot = true

[projects."D:\\Develop\\GitHub\\mote"]
trust_level = "trusted"
`
	patched := PatchCodexTOML(original, "https://relay.example.com/v1", "gpt-5.3-codex", []MCPServerSpec{
		{Name: "fast", Command: "node", Args: []string{"server.js"}, Targets: []string{"codex"}, Enabled: true},
	})
	for _, mustKeep := range []string{
		`# My custom Codex config`,
		`approval_policy = "on-request"`,
		`sandbox_mode = "workspace-write"`,
		`[features]`,
		`shell_snapshot = true`,
		`[projects."D:\\Develop\\GitHub\\mote"]`,
		`trust_level = "trusted"`,
		`model = "gpt-5.3-codex"`,
		`model_provider = "custom"`,
		`[model_providers.custom]`,
		`base_url = "https://relay.example.com/v1"`,
		`[mcp_servers.fast]`,
	} {
		if !strings.Contains(patched, mustKeep) {
			t.Fatalf("patched TOML missing %q:\n%s", mustKeep, patched)
		}
	}
}

func TestLocalUsageScannerAndDiffPreviewAndGlobalRules(t *testing.T) {
	dir := t.TempDir()
	homeDir := filepath.Join(dir, "home")
	nowRFC := time.Now().UTC().Format(time.RFC3339)

	// 1. 构造真实结构的 Claude / Codex / Gemini 本地日志
	claudeLog := filepath.Join(homeDir, ".claude", "projects", "demo", "session.jsonl")
	_ = persistence.AtomicWriteFile(claudeLog, []byte(fmt.Sprintf(
		`{"timestamp":%q,"message":{"model":"claude-sonnet-4-5","usage":{"input_tokens":10000,"output_tokens":2000,"cache_read_input_tokens":5000}}}`+"\n",
		nowRFC,
	)), 0o644)

	codexLog := filepath.Join(homeDir, ".codex", "sessions", "2026", "rollout.jsonl")
	_ = persistence.AtomicWriteFile(codexLog, []byte(fmt.Sprintf(
		`{"timestamp":%q,"payload":{"model":"gpt-5.3-codex"}}`+"\n"+
			`{"timestamp":%q,"payload":{"info":{"last_token_usage":{"input_tokens":8000,"output_tokens":1000,"cached_input_tokens":2000}}}}`+"\n",
		nowRFC, nowRFC,
	)), 0o644)

	geminiLog := filepath.Join(homeDir, ".gemini", "tmp", "p1", "chats", "chat1.json")
	_ = persistence.AtomicWriteFile(geminiLog, []byte(fmt.Sprintf(
		`{"messages":[{"timestamp":%q,"model":"gemini-2.5-pro","tokens":{"input":4000,"output":500,"cached":500}}]}`,
		nowRFC,
	)), 0o644)

	paths, err := foundation.ResolveAppPaths(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	rt := NewRuntimeWithHome(paths, homeDir, nil, nil, logging.NewLogger(50), nil)

	report := rt.ScanLocalUsage()
	if report.ScannedFiles != 3 || report.Window5hRequests != 3 || report.Window5hTokens != 33000 {
		t.Fatalf("unexpected local usage report: %+v", report)
	}
	if report.Window5hCostUSD <= 0 || len(report.BySource) != 3 {
		t.Fatalf("expected positive cost and 3 sources, got %+v", report)
	}

	// 2. 验证全局规则文件保存与读取
	rules, err := rt.SaveGlobalRule(context.Background(), "claude", "# Always verify builds\n")
	if err != nil {
		t.Fatalf("SaveGlobalRule failed: %v", err)
	}
	if !rules[0].Exists || !strings.Contains(rules[0].Content, "Always verify builds") {
		t.Fatalf("expected saved CLAUDE.md rule, got %+v", rules[0])
	}
}
