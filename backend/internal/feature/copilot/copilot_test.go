package copilot

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mote/backend/internal/ai/hostenv"
	airuntime "mote/backend/internal/ai/runtime"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/contract"
	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/platform"
)

func newTestRuntime(t *testing.T, srvURL string) (*Plugin, *airuntime.Runtime) {
	t.Helper()
	dir := t.TempDir()
	vault, err := persistence.OpenSecretVault(filepath.Join(dir, "vault.key"))
	if err != nil {
		t.Fatalf("OpenSecretVault failed: %v", err)
	}
	plug := New()
	plug.APIBaseURL = srvURL
	plug.OAuthBaseURL = srvURL
	rt, err := airuntime.NewRuntimeWithHome(dir, foundation.AppPaths{DataDir: dir}, nil, vault, nil, nil, plug)
	if err != nil {
		t.Fatalf("NewRuntimeWithHome failed: %v", err)
	}
	t.Cleanup(func() { rt.Close() })
	return plug, rt
}

func TestCopilotDeviceOAuthRefreshAndCockpitRoundtrip(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login/device/code":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"device_code": "dev_123", "user_code": "ABCD-1234",
				"verification_uri": "https://github.com/login/device",
				"expires_in": 300, "interval": 1,
			})
		case "/login/oauth/access_token":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "gho_test_token_999", "token_type": "bearer", "scope": "read:user user:email",
			})
		case "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": 42, "login": "octocat", "name": "The Octocat", "email": "octocat@github.com",
			})
		case "/copilot_internal/v2/token":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"token": "tid=1;cq=2000;tq=50:sig", "sku": "copilot_individual_pro",
				"chat_enabled": true, "expires_at": time.Now().Add(time.Hour).Unix(),
			})
		case "/copilot_internal/user":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"copilot_plan":     "individual_pro",
				"quota_reset_date": "2027-01-01",
				"quota_snapshots": map[string]any{
					"premium_interactions": map[string]any{"entitlement": 300, "remaining": 240, "percent_remaining": 80.0},
					"chat":                 map[string]any{"unlimited": true},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	plug, rt := newTestRuntime(t, srv.URL)
	view, err := plug.StartOAuth(context.Background(), spi.StartOAuthReq{Platform: PlatformID})
	if err != nil {
		t.Fatalf("StartOAuth failed: %v", err)
	}
	if view.Mode != "device" || view.UserCode != "ABCD-1234" {
		t.Fatalf("unexpected oauth view: %+v", view)
	}

	deadline := time.Now().Add(5 * time.Second)
	var accs []spi.StoredAccount
	for time.Now().Before(deadline) {
		accs, _ = rt.Repo.ListAccounts(context.Background(), PlatformID)
		if len(accs) == 1 {
			break
		}
		time.Sleep(80 * time.Millisecond)
	}
	if len(accs) != 1 {
		t.Fatalf("expected 1 stored account after device flow, got %d", len(accs))
	}

	proj := plug.ProjectAccount(accs[0], time.Now().UnixMilli())
	if proj.PlanLabel != "PRO" || proj.RemainingPct == nil || *proj.RemainingPct != 80 {
		t.Fatalf("unexpected projection: %+v", proj)
	}

	// Verify RefreshAccount
	mut, err := plug.RefreshAccount(context.Background(), accs[0], true)
	if err != nil || len(mut.Quota) == 0 {
		t.Fatalf("RefreshAccount failed: err=%v", err)
	}

	// Verify Cockpit Export -> Claim roundtrip
	rawCreds, _ := json.Marshal(plug.openCredentials(accs[0]))
	exported, ok := plug.ExportCockpitItem(accs[0], rawCreds)
	if !ok || exported["github_login"] != "octocat" {
		t.Fatalf("unexpected cockpit export: ok=%v %+v", ok, exported)
	}
	claimed, okClaim, err := plug.ClaimImportItem(exported, "github_copilot")
	if err != nil || !okClaim || claimed.DisplayName != "octocat" {
		t.Fatalf("ClaimImportItem failed: ok=%v err=%v cmd=%+v", okClaim, err, claimed)
	}

	// Verify taskbar formatting
	tb := plug.FormatTaskbarQuota(contract.TaskbarAIPlatformQuota{Platform: PlatformID}, accs[0], proj, time.Now().UnixMilli())
	if tb.PrimaryText != "80%" || tb.PrimaryPct != 80 {
		t.Fatalf("unexpected taskbar quota: %+v", tb)
	}
}

func TestCopilotSwitchAndImportLocalRoundtrip(t *testing.T) {
	if !platform.SupportsDPAPI() {
		t.Skip("DPAPI only available on Windows")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 7, "login": "devuser", "email": "dev@example.com"})
		case "/copilot_internal/v2/token":
			_ = json.NewEncoder(w).Encode(map[string]any{"token": "tid=1:sig", "sku": "pro", "chat_enabled": true})
		case "/copilot_internal/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"copilot_plan": "pro"})
		}
	}))
	defer srv.Close()

	plug, rt := newTestRuntime(t, srv.URL)
	root := plug.dataRoot()
	if err := os.MkdirAll(filepath.Join(root, "User", "globalStorage"), 0o755); err != nil {
		t.Fatal(err)
	}
	rawKey := []byte("0123456789abcdef0123456789abcdef")
	dpapiBlob, err := platform.DPAPIProtect(rawKey)
	if err != nil {
		t.Fatal(err)
	}
	lsRaw, _ := json.Marshal(map[string]any{
		"os_crypt": map[string]any{"encrypted_key": base64.StdEncoding.EncodeToString(append([]byte("DPAPI"), dpapiBlob...))},
	})
	if err = os.WriteFile(filepath.Join(root, "Local State"), lsRaw, 0o600); err != nil {
		t.Fatal(err)
	}

	acc, _, err := rt.Repo.UpsertAccount(context.Background(), spi.UpsertAccountCmd{
		ID: "ghcp_devuser", Platform: PlatformID, Identity: "dev@example.com", DisplayName: "devuser",
		Payload:           hostenv.MustMarshalJSON(Payload{GitHubLogin: "devuser", GitHubID: 7, GitHubEmail: "dev@example.com"}),
		CredentialsSealed: plug.sealCredentials(Credentials{GitHubAccessToken: "gho_live_switch_token"}),
	})
	if err != nil {
		t.Fatal(err)
	}

	restart := false
	res, err := plug.SwitchAccount(context.Background(), acc, spi.SwitchOptions{RestartClient: &restart})
	if err != nil {
		t.Fatalf("SwitchAccount failed: %v", err)
	}
	if !strings.Contains(res.WrittenTarget, "state.vscdb") {
		t.Fatalf("unexpected written target: %+v", res)
	}
	imported, err := plug.ImportLocal(context.Background(), "")
	if err != nil || len(imported) != 1 || imported[0].DisplayName != "devuser" {
		t.Fatalf("ImportLocal failed: err=%v imported=%+v", err, imported)
	}
}
