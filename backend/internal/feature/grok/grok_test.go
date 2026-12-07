package grok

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

	airuntime "mote/backend/internal/ai/runtime"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/persistence"
)

func newTestRuntime(t *testing.T, srvURL string) (*Plugin, *airuntime.Runtime) {
	t.Helper()
	dir := t.TempDir()
	vault, err := persistence.OpenSecretVault(filepath.Join(dir, "vault.key"))
	if err != nil {
		t.Fatal(err)
	}
	plug := New()
	plug.OIDCIssuerURL = srvURL
	plug.BillingBaseURL = srvURL
	plug.GrokWebBaseURL = srvURL
	rt, err := airuntime.NewRuntimeWithHome(dir, foundation.AppPaths{DataDir: dir}, nil, vault, nil, nil, plug)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		plug.ClearPendingOAuth()
		rt.Close()
	})
	return plug, rt
}

func TestGrokOAuthQuotaSwitchAPIKeyAndMultiInstance(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/billing":
			if r.Header.Get("x-xai-token-auth") != "xai-grok-cli" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"onDemandEnabled": true,
				"config": map[string]any{
					"isUnifiedBillingUser": true,
					"creditUsagePercent":   35.0,
					"currentPeriod": map[string]any{
						"type":  "USAGE_PERIOD_TYPE_WEEKLY",
						"start": "2026-04-01T00:00:00Z",
						"end":   "2026-04-08T00:00:00Z",
					},
					"prepaidBalance": map[string]any{"val": 1200},
				},
			})
		case "/v1/user":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"user": map[string]any{"subscriptionTier": "SUPERGROK"},
			})
		case "/rest/subscriptions":
			_ = json.NewEncoder(w).Encode(map[string]any{"subscriptions": []any{}})
		case "/rest/tasks/usage":
			_ = json.NewEncoder(w).Encode(map[string]any{"frequentUsage": 10, "frequentLimit": 100})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	plug, rt := newTestRuntime(t, srv.URL)
	ctx := context.Background()

	// 1. 导入官方 auth.json 格式并刷新配额
	rawAuth := `{"https://auth.x.ai::b1a00492-073a-47ea-816f-4c329264a828":{"key":"xai_tok_123","email":"dev@x.ai","user_id":"u_1","principal_id":"p_1","refresh_token":"rt_1"}}`
	added, _, err := plug.ImportTokens(ctx, rawAuth)
	if err != nil || added != 1 {
		t.Fatalf("ImportTokens failed: added=%d err=%v", added, err)
	}
	accs, _ := rt.Repo.ListAccounts(ctx, PlatformID)
	if len(accs) != 1 {
		t.Fatalf("expected 1 account, got %d", len(accs))
	}
	mut, err := plug.RefreshAccount(ctx, accs[0], true)
	if err != nil {
		t.Fatalf("RefreshAccount failed: %v", err)
	}
	updated, err := rt.Repo.ApplyAccountMutation(ctx, PlatformID, accs[0].ID, mut)
	if err != nil {
		t.Fatalf("ApplyAccountMutation: %v", err)
	}
	proj := plug.ProjectAccount(updated, time.Now().UnixMilli())
	if proj.PlanLabel != "SUPERGROK" || proj.RemainingPct == nil || *proj.RemainingPct != 65 {
		t.Fatalf("unexpected projection: %+v", proj)
	}

	// 2. OAuth 切号 + 本机导入回环
	if _, err = plug.SwitchAccount(ctx, updated, spi.SwitchOptions{}); err != nil {
		t.Fatalf("SwitchAccount: %v", err)
	}
	imported, err := plug.ImportLocal(ctx, "")
	if err != nil || len(imported) != 1 || imported[0].Identity != "dev@x.ai" {
		t.Fatalf("ImportLocal: err=%v imported=%+v", err, imported)
	}

	// 3. API Key + 第三方模型多开隔离（确保密钥绝不落盘至 config.toml）
	apiAccID, err := plug.AddAPIKeyAccount(ctx, "xai-secret-9999", "https://proxy.example.com/v1", "grok-4", "My ThirdParty")
	if err != nil {
		t.Fatalf("AddAPIKeyAccount: %v", err)
	}
	apiAcc, ok, _ := rt.Repo.GetAccount(ctx, PlatformID, apiAccID)
	if !ok {
		t.Fatal("api account missing")
	}
	profDir := filepath.Join(t.TempDir(), "grok_inst")
	spec, err := plug.PrepareInstanceLaunch(ctx, spi.InstanceLaunchPrepReq{
		Instance:     spi.ManagedInstance{ProfileDir: profDir},
		BoundAccount: &apiAcc,
	})
	if err != nil {
		t.Fatalf("PrepareInstanceLaunch: %v", err)
	}
	if !spec.UseTerminal {
		t.Fatal("expected UseTerminal=true")
	}
	cfgBytes, err := os.ReadFile(filepath.Join(profDir, "config.toml"))
	if err != nil {
		t.Fatalf("read config.toml: %v", err)
	}
	if strings.Contains(string(cfgBytes), "xai-secret-9999") {
		t.Fatal("secret API key leaked into config.toml!")
	}
	hasEnvKey := false
	for _, kv := range spec.ExtraEnv {
		if kv == "XAI_API_KEY=xai-secret-9999" {
			hasEnvKey = true
		}
	}
	if !hasEnvKey {
		t.Fatalf("expected XAI_API_KEY in ExtraEnv, got %+v", spec.ExtraEnv)
	}
}
