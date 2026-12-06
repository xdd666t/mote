package aihub

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mote/backend/internal/core/process"
)

func TestAntigravityQuotaValidationAndStale403Preservation(t *testing.T) {
	rt, _ := newTestRuntime(t)
	ctx := context.Background()

	mode := "healthy"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":  "ya29.ag-access",
				"refresh_token": "1//ag-refresh-preserve",
				"expires_in":    3600,
			})
		case "/userinfo":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"email": "xsa666t@gmail.com",
				"name":  "Preserve User",
			})
		case "/v1internal:loadCodeAssist":
			if mode == "degraded_403" {
				// 模拟 12-04/12-05 退化态：loadCodeAssist 返回 200 但无 paidTier/currentTier
				_ = json.NewEncoder(w).Encode(map[string]any{
					"allowedTiers": []map[string]any{{"id": "standard-tier"}},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"cloudaicompanionProject": "proj-pro-1",
				"paidTier": map[string]any{
					"id": "g1-pro-tier",
					"availableCredits": []map[string]any{
						{"creditType": "GOOGLE_ONE_AI", "creditAmount": "500"},
					},
				},
			})
		case "/v1internal:fetchAvailableModels":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"models": map[string]any{
					"gemini-2.5-pro": map[string]any{"displayName": "Gemini 2.5 Pro", "quotaInfo": map[string]any{"remainingFraction": 1.0}},
				},
			})
		case "/v1internal:retrieveUserQuotaSummary":
			switch mode {
			case "healthy":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"groups": []map[string]any{{
						"buckets": []map[string]any{
							{"bucketId": "gemini:5h", "window": "5h", "remainingFraction": 1.0, "resetTime": time.Now().Add(4 * time.Hour).UTC().Format(time.RFC3339)},
							{"bucketId": "gemini:weekly", "window": "weekly", "remainingFraction": 1.0},
						},
					}},
				})
			case "validation_required":
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error": map[string]any{
						"message": "Verify your account to continue.",
						"details": []map[string]any{
							{"reason": "VALIDATION_REQUIRED", "metadata": map[string]string{"validation_url": "https://accounts.google.com/verify"}},
						},
					},
				})
			case "degraded_403":
				// 模拟普通 403（不再携带 VALIDATION_REQUIRED 详情）
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error": map[string]any{
						"message": "Permission denied",
					},
				})
			case "recovered":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"groups": []map[string]any{{
						"buckets": []map[string]any{
							{"bucketId": "gemini:5h", "window": "5h", "remainingFraction": 0.90},
						},
					}},
				})
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	rt.providers.Antigravity.TokenURL = srv.URL + "/token"
	rt.providers.Antigravity.UserURL = srv.URL + "/userinfo"
	rt.providers.Antigravity.DailyURL = srv.URL
	rt.providers.Antigravity.ProdURL = srv.URL

	// 1. 首次健康刷新：写入 PRO + 2 个配额桶 + 积分
	snap, cnt, err := rt.ImportTokens(ctx, PlatformAntigravity, "1//ag-refresh-preserve")
	if err != nil || cnt != 1 {
		t.Fatalf("import failed: cnt=%d err=%v", cnt, err)
	}
	accID := snap.AntigravityAccounts[0].ID
	if got := snap.AntigravityAccounts[0].Quota; got == nil || got.SubscriptionTier != "PRO" || len(got.Buckets) != 2 || got.Stale {
		t.Fatalf("expected fresh PRO quota with 2 buckets, got %+v", got)
	}

	// 2. 触发 retrieveUserQuotaSummary 403 VALIDATION_REQUIRED：必须保留上次成功配额桶/套餐，并记录验证链接
	mode = "validation_required"
	snap, err = rt.RefreshAccount(ctx, PlatformAntigravity, accID, true)
	if err != nil {
		t.Fatalf("refresh validation_required failed: %v", err)
	}
	ag := snap.AntigravityAccounts[0]
	if !ag.RequiresReauth || ag.ErrorReason != "VALIDATION_REQUIRED" || ag.Quota == nil || !ag.Quota.IsForbidden || !ag.Quota.Stale {
		t.Fatalf("expected validation required + forbidden + stale, got %+v (quota=%+v)", ag, ag.Quota)
	}
	if !strings.Contains(ag.ValidationURL, "authuser=xsa666t%40gmail.com") {
		t.Fatalf("expected formatted validation URL, got %q", ag.ValidationURL)
	}
	if ag.Quota.SubscriptionTier != "PRO" || len(ag.Quota.Buckets) != 2 || len(ag.Quota.Credits) != 1 {
		t.Fatalf("expected previous PRO tier, 2 buckets, and credits preserved on VALIDATION_REQUIRED, got %+v", ag.Quota)
	}

	// 2b. 60 秒内非强制刷新绝不能命中缓存把验证态洗白
	snap, err = rt.RefreshAccount(ctx, PlatformAntigravity, accID, false)
	if err != nil {
		t.Fatalf("non-force refresh failed: %v", err)
	}
	ag = snap.AntigravityAccounts[0]
	if !ag.RequiresReauth || ag.ErrorReason != "VALIDATION_REQUIRED" || ag.ValidationURL == "" || ag.Quota == nil || !ag.Quota.IsForbidden {
		t.Fatalf("non-force refresh must not wipe VALIDATION_REQUIRED via cache, got %+v", ag)
	}

	// 3. 接口退化为 loadCodeAssist 无 tier + retrieveUserQuotaSummary 普通 403：
	// 对齐 cockpit-tools，summaryStale 下绝不可清掉既有 VALIDATION_REQUIRED / ValidationURL / PRO / 历史配额桶
	mode = "degraded_403"
	snap, err = rt.RefreshAccount(ctx, PlatformAntigravity, accID, true)
	if err != nil {
		t.Fatalf("refresh degraded_403 failed: %v", err)
	}
	ag = snap.AntigravityAccounts[0]
	if !ag.RequiresReauth || ag.ErrorReason != "VALIDATION_REQUIRED" || ag.ValidationURL == "" || ag.Quota == nil || !ag.Quota.IsForbidden || !ag.Quota.Stale {
		t.Fatalf("degraded 403 must preserve prior VALIDATION_REQUIRED state, got %+v (quota=%+v)", ag, ag.Quota)
	}
	if ag.Quota.SubscriptionTier != "PRO" || len(ag.Quota.Buckets) != 2 || len(ag.Quota.Credits) != 1 {
		t.Fatalf("degraded 403 must preserve previous PRO tier, 2 buckets, and credits, got %+v", ag.Quota)
	}

	// 4. 用户完成网页验证后，retrieveUserQuotaSummary 恢复返回 200 有效配额桶：自动解除异常态
	mode = "recovered"
	snap, err = rt.RefreshAccount(ctx, PlatformAntigravity, accID, true)
	if err != nil {
		t.Fatalf("refresh recovered failed: %v", err)
	}
	ag = snap.AntigravityAccounts[0]
	if ag.RequiresReauth || ag.ErrorReason != "" || ag.QuotaError != "" || ag.ValidationURL != "" || ag.Quota == nil || ag.Quota.IsForbidden || ag.Quota.Stale {
		t.Fatalf("fresh quota summary must clear validation state, got %+v (quota=%+v)", ag, ag.Quota)
	}
	if len(ag.Quota.Buckets) != 1 || ag.Quota.Buckets[0].Percentage != 90 {
		t.Fatalf("expected updated 90%% bucket after recovery, got %+v", ag.Quota.Buckets)
	}
}

func TestAntigravityFreeAccountSummary403NotFalsePositive(t *testing.T) {
	rt, _ := newTestRuntime(t)
	ctx := context.Background()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ya29.free", "refresh_token": "1//free-rt", "expires_in": 3600})
		case "/userinfo":
			_ = json.NewEncoder(w).Encode(map[string]any{"email": "free-user@gmail.com"})
		case "/v1internal:loadCodeAssist":
			_ = json.NewEncoder(w).Encode(map[string]any{"currentTier": map[string]any{"id": "free-tier"}})
		case "/v1internal:fetchAvailableModels":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"models": map[string]any{
					"gemini-2.5-pro": map[string]any{"displayName": "Gemini 2.5 Pro", "quotaInfo": map[string]any{"remainingFraction": 0.8}},
				},
			})
		case "/v1internal:retrieveUserQuotaSummary":
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": map[string]any{
					"message": "Subscription required",
					"details": []map[string]any{{"reason": "SUBSCRIPTION_REQUIRED"}},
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

	snap, cnt, err := rt.ImportTokens(ctx, PlatformAntigravity, "1//free-rt")
	if err != nil || cnt != 1 {
		t.Fatalf("import free failed: cnt=%d err=%v", cnt, err)
	}
	ag := snap.AntigravityAccounts[0]
	if ag.RequiresReauth || ag.QuotaError != "" || ag.ErrorReason != "" || ag.Quota == nil || ag.Quota.IsForbidden {
		t.Fatalf("free account without prior denial must not be falsely flagged forbidden, got %+v (quota=%+v)", ag, ag.Quota)
	}
	if ag.Quota.SubscriptionTier != "FREE" || len(ag.Quota.Models) != 1 || !ag.Quota.Stale {
		t.Fatalf("expected FREE tier, 1 model, stale=true, got %+v", ag.Quota)
	}
}

func TestAntigravityCLIValidationPreservedOnStaleHTTPFallback(t *testing.T) {
	rt, _ := newTestRuntime(t)
	ctx := context.Background()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ya29.cli", "refresh_token": "1//cli-rt", "expires_in": 3600})
		case "/userinfo":
			_ = json.NewEncoder(w).Encode(map[string]any{"email": "cli-verify@gmail.com"})
		case "/v1internal:loadCodeAssist":
			_ = json.NewEncoder(w).Encode(map[string]any{"allowedTiers": []map[string]any{{"id": "standard-tier"}}})
		case "/v1internal:fetchAvailableModels":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"models": map[string]any{
					"gemini-2.5-pro": map[string]any{"displayName": "Gemini 2.5 Pro", "quotaInfo": map[string]any{"remainingFraction": 1.0}},
				},
			})
		case "/v1internal:retrieveUserQuotaSummary":
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": "Permission denied"}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	rt.providers.Antigravity.TokenURL = srv.URL + "/token"
	rt.providers.Antigravity.UserURL = srv.URL + "/userinfo"
	rt.providers.Antigravity.DailyURL = srv.URL
	rt.providers.Antigravity.ProdURL = srv.URL
	rt.providers.Antigravity.AgyBinaryOverride = "fake-agy"
	rt.providers.Antigravity.AgyRunner = func(ctx context.Context, binary string, args []string, workDir string, extraEnv []string, removeEnv []string) (process.CaptureResult, error) {
		if len(args) > 0 && args[0] == "--version" {
			return process.CaptureResult{ExitCode: 0, Stdout: []byte("agy 1.5.25\n")}, nil
		}
		return process.CaptureResult{
			ExitCode: 1,
			Stdout:   []byte(`{"status":"ERROR","error":"VALIDATION_REQUIRED: Verify your account to continue."}`),
		}, nil
	}

	snap, cnt, err := rt.ImportTokens(ctx, PlatformAntigravity, "1//cli-rt")
	if err != nil || cnt != 1 {
		t.Fatalf("import cli-verify failed: cnt=%d err=%v", cnt, err)
	}
	ag := snap.AntigravityAccounts[0]
	if !ag.RequiresReauth || ag.ErrorReason != "VALIDATION_REQUIRED" || ag.QuotaErrorCode != http.StatusForbidden || ag.Quota == nil || !ag.Quota.IsForbidden {
		t.Fatalf("expected CLI VALIDATION_REQUIRED preserved when HTTP fallback returns stale 403, got %+v (quota=%+v)", ag, ag.Quota)
	}
}

func TestAntigravityValidationUnsticksOnFreeDowngradeOrSubscriptionRequired(t *testing.T) {
	for _, tc := range []struct {
		name      string
		clearMode string
		wantTier  string
	}{
		{name: "downgraded_to_free_tier", clearMode: "free_tier", wantTier: "FREE"},
		{name: "explicit_subscription_required", clearMode: "sub_required", wantTier: "PRO"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rt, _ := newTestRuntime(t)
			ctx := context.Background()

			mode := "validation_required"
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/token":
					_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ya29.unstick", "refresh_token": "1//unstick-rt", "expires_in": 3600})
				case "/userinfo":
					_ = json.NewEncoder(w).Encode(map[string]any{"email": "unstick@gmail.com"})
				case "/v1internal:loadCodeAssist":
					switch mode {
					case "free_tier":
						_ = json.NewEncoder(w).Encode(map[string]any{"currentTier": map[string]any{"id": "free-tier"}})
					case "sub_required":
						_ = json.NewEncoder(w).Encode(map[string]any{"allowedTiers": []map[string]any{{"id": "standard-tier"}}})
					default:
						_ = json.NewEncoder(w).Encode(map[string]any{"paidTier": map[string]any{"id": "g1-pro-tier"}})
					}
				case "/v1internal:fetchAvailableModels":
					_ = json.NewEncoder(w).Encode(map[string]any{
						"models": map[string]any{
							"gemini-2.5-pro": map[string]any{"displayName": "Gemini 2.5 Pro", "quotaInfo": map[string]any{"remainingFraction": 1.0}},
						},
					})
				case "/v1internal:retrieveUserQuotaSummary":
					w.WriteHeader(http.StatusForbidden)
					switch mode {
					case "validation_required":
						_ = json.NewEncoder(w).Encode(map[string]any{
							"error": map[string]any{
								"message": "Verify your account to continue.",
								"details": []map[string]any{
									{"reason": "VALIDATION_REQUIRED", "metadata": map[string]string{"validation_url": "https://accounts.google.com/verify"}},
								},
							},
						})
					case "sub_required":
						_ = json.NewEncoder(w).Encode(map[string]any{
							"error": map[string]any{
								"message": "Subscription required",
								"details": []map[string]any{{"reason": "SUBSCRIPTION_REQUIRED"}},
							},
						})
					default:
						_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": "Permission denied"}})
					}
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer srv.Close()
			rt.providers.Antigravity.TokenURL = srv.URL + "/token"
			rt.providers.Antigravity.UserURL = srv.URL + "/userinfo"
			rt.providers.Antigravity.DailyURL = srv.URL
			rt.providers.Antigravity.ProdURL = srv.URL

			snap, cnt, err := rt.ImportTokens(ctx, PlatformAntigravity, "1//unstick-rt")
			if err != nil || cnt != 1 {
				t.Fatalf("import failed: cnt=%d err=%v", cnt, err)
			}
			accID := snap.AntigravityAccounts[0].ID
			if !snap.AntigravityAccounts[0].RequiresReauth || snap.AntigravityAccounts[0].ErrorReason != "VALIDATION_REQUIRED" {
				t.Fatalf("expected initial VALIDATION_REQUIRED, got %+v", snap.AntigravityAccounts[0])
			}

			mode = tc.clearMode
			snap, err = rt.RefreshAccount(ctx, PlatformAntigravity, accID, true)
			if err != nil {
				t.Fatalf("refresh %s failed: %v", tc.clearMode, err)
			}
			ag := snap.AntigravityAccounts[0]
			if ag.RequiresReauth || ag.ErrorReason != "" || ag.QuotaError != "" || ag.ValidationURL != "" || ag.Quota == nil || ag.Quota.IsForbidden {
				t.Fatalf("expected validation state cleared on %s, got %+v (quota=%+v)", tc.clearMode, ag, ag.Quota)
			}
			if ag.Quota.SubscriptionTier != tc.wantTier {
				t.Fatalf("expected tier %q on %s, got %q", tc.wantTier, tc.clearMode, ag.Quota.SubscriptionTier)
			}
		})
	}
}

func TestAntigravityReOAuthClearsPriorValidationState(t *testing.T) {
	rt, _ := newTestRuntime(t)
	ctx := context.Background()

	mode := "validation_required"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ya29.reoauth", "refresh_token": "1//reoauth-rt", "expires_in": 3600})
		case "/userinfo":
			_ = json.NewEncoder(w).Encode(map[string]any{"email": "reoauth@gmail.com"})
		case "/v1internal:loadCodeAssist":
			_ = json.NewEncoder(w).Encode(map[string]any{"allowedTiers": []map[string]any{{"id": "standard-tier"}}})
		case "/v1internal:fetchAvailableModels":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"models": map[string]any{
					"gemini-2.5-pro": map[string]any{"displayName": "Gemini 2.5 Pro", "quotaInfo": map[string]any{"remainingFraction": 1.0}},
				},
			})
		case "/v1internal:retrieveUserQuotaSummary":
			w.WriteHeader(http.StatusForbidden)
			if mode == "validation_required" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error": map[string]any{
						"message": "Verify your account to continue.",
						"details": []map[string]any{
							{"reason": "VALIDATION_REQUIRED", "metadata": map[string]string{"validation_url": "https://accounts.google.com/verify"}},
						},
					},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": "Permission denied"}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	rt.providers.Antigravity.TokenURL = srv.URL + "/token"
	rt.providers.Antigravity.UserURL = srv.URL + "/userinfo"
	rt.providers.Antigravity.DailyURL = srv.URL
	rt.providers.Antigravity.ProdURL = srv.URL

	snap, cnt, err := rt.ImportTokens(ctx, PlatformAntigravity, "1//reoauth-rt")
	if err != nil || cnt != 1 {
		t.Fatalf("import failed: cnt=%d err=%v", cnt, err)
	}
	accID := snap.AntigravityAccounts[0].ID
	if !snap.AntigravityAccounts[0].RequiresReauth || snap.AntigravityAccounts[0].ValidationURL == "" {
		t.Fatalf("expected initial VALIDATION_REQUIRED with URL, got %+v", snap.AntigravityAccounts[0])
	}

	// 重新 OAuth 后必须彻底清零历史拒绝字段，后续普通 403 不应复活旧验证态
	if _, err = rt.upsertAntigravityAccount(ctx, "reoauth@gmail.com", "ReOAuth", agTokenResponse{
		AccessToken:  "ya29.reoauth-new",
		RefreshToken: "1//reoauth-rt-new",
		ExpiresIn:    3600,
	}, accID); err != nil {
		t.Fatalf("re-oauth upsert failed: %v", err)
	}
	mode = "plain_403"
	snap, err = rt.RefreshAccount(ctx, PlatformAntigravity, accID, true)
	if err != nil {
		t.Fatalf("refresh after re-oauth failed: %v", err)
	}
	ag := snap.AntigravityAccounts[0]
	if ag.RequiresReauth || ag.ErrorReason != "" || ag.QuotaError != "" || ag.ValidationURL != "" || ag.Quota == nil || ag.Quota.IsForbidden {
		t.Fatalf("re-oauth must clear prior validation state so plain 403 does not deadlock, got %+v (quota=%+v)", ag, ag.Quota)
	}
}

func TestAntigravityCLIValidationURLExtractionAndOAuthCompletionNotice(t *testing.T) {
	t.Setenv(envAntigravityOAuthClientID, "test-ag-client-id")
	t.Setenv(envAntigravityOAuthClientSecret, "test-ag-client-secret")

	rt, _ := newTestRuntime(t)
	ctx := context.Background()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":  "ya29.oauth-fresh",
				"refresh_token": "1//oauth-fresh-rt",
				"expires_in":    3600,
				"scope":         agRequiredAICodeScope,
			})
		case "/userinfo":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"email": "hds666g@gmail.com",
				"name":  "HDS User",
			})
		default:
			t.Errorf("unexpected HTTP fallback path on CLI VALIDATION_REQUIRED: %s", r.URL.Path)
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer srv.Close()
	rt.providers.Antigravity.TokenURL = srv.URL + "/token"
	rt.providers.Antigravity.UserURL = srv.URL + "/userinfo"
	rt.providers.Antigravity.DailyURL = srv.URL
	rt.providers.Antigravity.ProdURL = srv.URL

	// 1. CLI 报错 VALIDATION_REQUIRED 且 validation_url 仅出现在 cli.log 中时，应提取并补齐 authuser/login_hint，
	// 同时 OAuth 完成后在 OAuthSessionView 中如实返回 warning 与 validationUrl（而不是静默绿色成功）。
	rt.providers.Antigravity.AgyBinaryOverride = "mock-agy"
	cliLogWithURL := true
	rt.providers.Antigravity.AgyRunner = func(_ context.Context, _ string, args []string, workDir string, _ []string, _ []string) (process.CaptureResult, error) {
		if len(args) > 0 && args[0] == "--version" {
			return process.CaptureResult{Stdout: []byte("agy 1.6.5\n"), ExitCode: 0}, nil
		}
		if cliLogWithURL {
			profileDir := filepath.Join(workDir, ".gemini", "antigravity-cli")
			_ = os.MkdirAll(profileDir, 0o700)
			_ = os.WriteFile(
				filepath.Join(profileDir, "cli.log"),
				[]byte(`{"error":{"details":[{"reason":"VALIDATION_REQUIRED","metadata":{"validation_url":"https://accounts.google.com/signin/continue?sarp=1\u0026scc=1"}}]}}`+"\n"),
				0o600,
			)
		}
		return process.CaptureResult{
			Stdout:   []byte(`{"status":"ERROR","error":"VALIDATION_REQUIRED: Verify your account to continue."}`),
			ExitCode: 1,
		}, errors.New("exit 1")
	}

	view, err := rt.StartOAuth(ctx, PlatformAntigravity, "browser", "")
	if err != nil {
		t.Fatalf("StartOAuth failed: %v", err)
	}
	parsedAuth, err := url.Parse(view.AuthURL)
	if err != nil {
		t.Fatalf("parse auth url failed: %v", err)
	}
	state := parsedAuth.Query().Get("state")
	if _, err = rt.SubmitOAuthCallback(ctx, PlatformAntigravity, view.LoginID, "http://127.0.0.1/oauth/callback?code=auth-code-1&state="+url.QueryEscape(state)); err != nil {
		t.Fatalf("SubmitOAuthCallback failed: %v", err)
	}

	snap := rt.Snapshot()
	if snap.OAuthSession == nil || snap.OAuthSession.Status != "completed" {
		t.Fatalf("expected completed oauth session, got %+v", snap.OAuthSession)
	}
	if !strings.Contains(snap.OAuthSession.Warning, "VALIDATION_REQUIRED") || !strings.Contains(snap.OAuthSession.Warning, "重复授权无法解除") {
		t.Fatalf("expected VALIDATION_REQUIRED warning on oauth session, got %+v", snap.OAuthSession)
	}
	if snap.OAuthSession.CallbackHint != "" {
		t.Fatalf("expected stale pre-auth callbackHint cleared after completion, got %q", snap.OAuthSession.CallbackHint)
	}
	if !strings.HasPrefix(snap.OAuthSession.ValidationURL, "https://accounts.google.com/signin/continue?") ||
		!strings.Contains(snap.OAuthSession.ValidationURL, "authuser=hds666g%40gmail.com") ||
		!strings.Contains(snap.OAuthSession.ValidationURL, "login_hint=hds666g%40gmail.com") {
		t.Fatalf("expected extracted & formatted validation URL on oauth session, got %q", snap.OAuthSession.ValidationURL)
	}
	if len(snap.AntigravityAccounts) != 1 || snap.AntigravityAccounts[0].ValidationURL != snap.OAuthSession.ValidationURL {
		t.Fatalf("expected account ValidationURL synced from CLI cli.log, got %+v", snap.AntigravityAccounts)
	}

	// 2. CLI 未输出任何 validation_url 时，同样给出清晰 warning（提示重走 OAuth 无法解除）且不崩溃。
	cliLogWithURL = false
	view2, err := rt.StartOAuth(ctx, PlatformAntigravity, "browser", snap.AntigravityAccounts[0].ID)
	if err != nil {
		t.Fatalf("StartOAuth #2 failed: %v", err)
	}
	parsedAuth2, _ := url.Parse(view2.AuthURL)
	if _, err = rt.SubmitOAuthCallback(ctx, PlatformAntigravity, view2.LoginID, "http://127.0.0.1/oauth/callback?code=auth-code-2&state="+url.QueryEscape(parsedAuth2.Query().Get("state"))); err != nil {
		t.Fatalf("SubmitOAuthCallback #2 failed: %v", err)
	}
	snap2 := rt.Snapshot()
	if snap2.OAuthSession == nil || snap2.OAuthSession.Warning == "" || snap2.OAuthSession.ValidationURL != "" {
		t.Fatalf("expected warning without validationUrl when CLI omits URL, got %+v", snap2.OAuthSession)
	}
}
