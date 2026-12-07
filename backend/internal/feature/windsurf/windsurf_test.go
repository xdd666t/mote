package windsurf

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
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
	plug.WebBaseURL = srvURL
	plug.RegisterBaseURL = srvURL
	plug.SelfServeBaseURL = srvURL
	plug.LegacyAPIServer = srvURL
	rt, err := airuntime.NewRuntimeWithHome(dir, foundation.AppPaths{DataDir: dir}, nil, vault, nil, nil, plug)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { rt.Close() })
	return plug, rt
}

func TestWindsurfDevinLoginRefreshSwitchAndImportLocal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/_devin-auth/password/login":
			_ = json.NewEncoder(w).Encode(map[string]any{"token": "auth1_secret_xyz", "email": "alice@windsurf.dev"})
		case "/_backend/exa.seat_management_pb.SeatManagementService/WindsurfPostAuth":
			var b []byte
			b = append(b, encodeProtoStringField(1, "devin-session-token$web123")...)
			b = append(b, encodeProtoStringField(3, "auth1_secret_xyz")...)
			b = append(b, encodeProtoStringField(4, "account-001")...)
			b = append(b, encodeProtoStringField(5, "org-001")...)
			_, _ = w.Write(b)
		case "/_backend/exa.seat_management_pb.SeatManagementService/GetOneTimeAuthToken":
			_, _ = w.Write(encodeProtoStringField(1, "ott$once_token"))
		case "/exa.seat_management_pb.SeatManagementService/RegisterUser":
			_, _ = w.Write(encodeProtoStringField(1, "devin-session-token$ide_bound_999"))
		case "/_backend/exa.seat_management_pb.SeatManagementService/GetCurrentUser":
			_, _ = w.Write([]byte{0x0a, 0x04, 't', 'e', 's', 't'})
		case "/exa.seat_management_pb.SeatManagementService/GetUserStatus":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"userStatus": map[string]any{
					"email": "alice@windsurf.dev",
					"name":  "Alice",
					"planStatus": map[string]any{
						"planInfo":               map[string]any{"planName": "Pro"},
						"availablePromptCredits": 50000,
						"usedPromptCredits":      10000,
						"availableFlexCredits":   20000,
						"usedFlexCredits":        5000,
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	plug, rt := newTestRuntime(t, srv.URL)
	accID, err := plug.LoginDevinPassword(context.Background(), "alice@windsurf.dev", "pass123")
	if err != nil {
		t.Fatalf("LoginDevinPassword failed: %v", err)
	}
	acc, ok, _ := rt.Repo.GetAccount(context.Background(), PlatformID, accID)
	if !ok {
		t.Fatal("account not stored")
	}
	proj := plug.ProjectAccount(acc, time.Now().UnixMilli())
	if proj.PlanLabel != "PRO" || proj.RemainingPct == nil || *proj.RemainingPct != 80 {
		t.Fatalf("unexpected projection: %+v", proj)
	}

	restart := false
	if _, err = plug.SwitchAccount(context.Background(), acc, spi.SwitchOptions{RestartClient: &restart}); err != nil {
		t.Fatalf("SwitchAccount failed: %v", err)
	}
	imported, err := plug.ImportLocal(context.Background(), "")
	if err != nil || len(imported) != 1 || imported[0].Identity != "alice@windsurf.dev" {
		t.Fatalf("ImportLocal failed: err=%v imported=%+v", err, imported)
	}

	rawCreds, _ := json.Marshal(plug.openCredentials(acc))
	exported, okExp := plug.ExportCockpitItem(acc, rawCreds)
	if !okExp || exported["devin_auth1_token"] != "auth1_secret_xyz" {
		t.Fatalf("unexpected cockpit export: ok=%v %+v", okExp, exported)
	}
	claimed, okClaim, err := plug.ClaimImportItem(exported, "windsurf")
	if err != nil || !okClaim || claimed.Identity != "alice@windsurf.dev" {
		t.Fatalf("ClaimImportItem failed: ok=%v err=%v", okClaim, err)
	}
}

func TestWindsurfCentiCreditPairNormalization(t *testing.T) {
	// avail=50000 (centi-credits = 500), used=1500 (centi-credits = 15) -> 97% remaining, NOT 0%
	q, _, _ := extractWindsurfQuota(map[string]any{
		"userStatus": map[string]any{
			"planStatus": map[string]any{
				"availablePromptCredits": 50000.0,
				"usedPromptCredits":      1500.0,
				"availableFlexCredits":   20000.0,
				"usedFlexCredits":        2000.0,
			},
		},
	}, time.Now().UnixMilli())
	if !q.HasUsage || q.PromptCredits.Total != 500 || q.PromptCredits.Used != 15 || q.PromptCredits.Remaining != 485 || q.RemainingPercent != 97 {
		t.Fatalf("centi-credit pair scaling broken: %+v", q)
	}
	if !q.AddOnCredits.Present || q.AddOnCredits.Total != 200 || q.AddOnCredits.Used != 20 || q.AddOnCredits.Percentage != 90 {
		t.Fatalf("centi-credit flex scaling broken: %+v", q.AddOnCredits)
	}
}

func TestWindsurfProtoTokenExtractionBoundaryNoTagPollution(t *testing.T) {
	// Field 1 = ide_token, immediately followed by Field 4 (tag 0x22 = '"', printable ASCII!) and Field 5 (tag 0x2a = '*', printable ASCII!)
	var wire []byte
	wire = append(wire, encodeProtoStringField(1, "devin-session-token$clean_abc123")...)
	wire = append(wire, encodeProtoStringField(4, "extra-field-4")...)
	wire = append(wire, encodeProtoStringField(5, "extra-field-5")...)
	got, ok := extractASCIIPrefixedToken(wire, "devin-session-token$")
	if !ok || got != "devin-session-token$clean_abc123" {
		t.Fatalf("expected exact protobuf string without trailing tag garbage, got ok=%v tok=%q", ok, got)
	}
}

func TestWindsurfAuthRetryErrorsAndQuotaMonthlyPrecedence(t *testing.T) {
	postAuthAttempts := 0
	var sawOTTOrigin, sawOTTReferer, sawIdeVersion string
	var loginStatus int

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/_devin-auth/password/login":
			w.WriteHeader(loginStatus)
		case "/_backend/exa.seat_management_pb.SeatManagementService/WindsurfPostAuth":
			postAuthAttempts++
			if postAuthAttempts == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			var b []byte
			b = append(b, encodeProtoStringField(1, "devin-session-token$web_retry")...)
			b = append(b, encodeProtoStringField(3, "auth1_retry_ok")...)
			b = append(b, encodeProtoStringField(4, "acct-r1")...)
			b = append(b, encodeProtoStringField(5, "org-r1")...)
			_, _ = w.Write(b)
		case "/_backend/exa.seat_management_pb.SeatManagementService/GetOneTimeAuthToken":
			sawOTTOrigin = r.Header.Get("Origin")
			sawOTTReferer = r.Header.Get("Referer")
			_, _ = w.Write(encodeProtoStringField(1, "ott$retry_once"))
		case "/exa.seat_management_pb.SeatManagementService/RegisterUser":
			var b []byte
			b = append(b, encodeProtoStringField(1, "devin-session-token$ide_exact")...)
			b = append(b, encodeProtoStringField(4, "trailing_printable_tag")...)
			_, _ = w.Write(b)
		case "/_backend/exa.seat_management_pb.SeatManagementService/GetCurrentUser":
			_, _ = w.Write([]byte{0x0a, 0x02, 'o', 'k'})
		case "/exa.seat_management_pb.SeatManagementService/GetUserStatus":
			var reqDoc map[string]any
			_ = json.NewDecoder(r.Body).Decode(&reqDoc)
			if meta, ok := reqDoc["metadata"].(map[string]any); ok {
				sawIdeVersion, _ = meta["ideVersion"].(string)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"userStatus": map[string]any{
					"email": "retry@windsurf.dev",
					"planStatus": map[string]any{
						"planInfo":               map[string]any{"planName": "Pro", "monthlyPromptCredits": 50000.0},
						"availablePromptCredits": 30000.0,
						"usedPromptCredits":      20000.0,
						"planEnd":                map[string]any{"seconds": 1800000000},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	plug, rt := newTestRuntime(t, srv.URL)
	plug.RetryDelay = time.Millisecond

	// Password login HTTP 404 -> "邮箱未注册", 401 -> "邮箱或密码错误", 429 -> HTTP 429
	loginStatus = http.StatusNotFound
	if _, err := plug.LoginDevinPassword(context.Background(), "nobody@windsurf.dev", "pw"); err == nil || err.Error() != "邮箱未注册" {
		t.Fatalf("expected 404 -> 邮箱未注册, got %v", err)
	}
	loginStatus = http.StatusUnauthorized
	if _, err := plug.LoginDevinPassword(context.Background(), "a@windsurf.dev", "bad"); err == nil || err.Error() != "邮箱或密码错误" {
		t.Fatalf("expected 401 -> 邮箱或密码错误, got %v", err)
	}

	// Auth1 full refresh retries transient 503 and succeeds on attempt 2
	cmd, err := plug.buildUpsertFromAuth1(context.Background(), "", "auth1_retry_ok")
	if err != nil {
		t.Fatalf("expected retryable 503 to recover, got err=%v", err)
	}
	if postAuthAttempts != 2 {
		t.Fatalf("expected 2 attempts on transient 503, got %d", postAuthAttempts)
	}
	if sawOTTOrigin != srv.URL || sawOTTReferer != srv.URL+"/editor/auth-success" {
		t.Fatalf("missing Origin/Referer on GetOneTimeAuthToken: origin=%q referer=%q", sawOTTOrigin, sawOTTReferer)
	}
	if sawIdeVersion == "" {
		t.Fatalf("expected ideVersion in GetUserStatus metadata")
	}
	acc, _, _ := rt.Repo.UpsertAccount(context.Background(), cmd)
	q := decodeQuota(acc)
	if q == nil || q.PromptCredits.Total != 500 || q.PromptCredits.Used != 200 || q.PromptCredits.Remaining != 300 || q.RemainingPercent != 60 || q.ResetAtMs != 1800000000000 {
		t.Fatalf("monthlyPromptCredits precedence / resetAt broken: %+v", q)
	}

	// Exhausted plan (used == total -> 0% remaining)
	qExh, _, _ := extractWindsurfQuota(map[string]any{
		"userStatus": map[string]any{
			"planStatus": map[string]any{
				"availablePromptCredits": 500.0,
				"usedPromptCredits":      500.0,
			},
		},
	}, time.Now().UnixMilli())
	if !qExh.HasUsage || qExh.RemainingPercent != 0 || qExh.PromptCredits.Remaining != 0 {
		t.Fatalf("expected exhausted 0%% quota, got %+v", qExh)
	}
}
