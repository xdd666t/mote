package freebies

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"mote/backend/internal/core/contract"
)

type sessionHostIface = contract.FreebiesSessionHost
type aiCheckinIface = contract.AICheckinSummaryProvider

type mockSessionHost struct {
	mu           sync.Mutex
	captured     contract.FreebiesCapturedSession
	visitRes     contract.FreebiesPageVisitResult
	confirmRes   contract.FreebiesPageVisitResult
	openedLogin  int
	clearedNames []string
}

func (m *mockSessionHost) OpenLoginWindow(_ contract.FreebiesLoginSessionReq) error {
	m.mu.Lock()
	m.openedLogin++
	m.mu.Unlock()
	return nil
}

func (m *mockSessionHost) InspectLoginSession(_ context.Context, _ contract.FreebiesCaptureReq) (contract.FreebiesCapturedSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.captured, nil
}

func (m *mockSessionHost) CaptureSession(_ context.Context, _ contract.FreebiesCaptureReq) (contract.FreebiesCapturedSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.captured, nil
}

func (m *mockSessionHost) RunPageVisitCheckin(_ context.Context, _ contract.FreebiesPageVisitReq) (contract.FreebiesPageVisitResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.visitRes, nil
}

func (m *mockSessionHost) ConfirmHumanAction(_ context.Context, _ string, _ contract.FreebiesPageVisitReq) (contract.FreebiesPageVisitResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.confirmRes, nil
}

func (m *mockSessionHost) CloseSessionWindow(_ string) error { return nil }
func (m *mockSessionHost) ClearSessionData(name string) error {
	m.mu.Lock()
	m.clearedNames = append(m.clearedNames, name)
	m.mu.Unlock()
	return nil
}
func (m *mockSessionHost) CloseAll() {}

type mockAICheckinProvider struct {
	triggered []string
}

func (m *mockAICheckinProvider) SummarizeCheckins(_ context.Context) []contract.AICheckinPlatformSummary {
	return []contract.AICheckinPlatformSummary{
		{PlatformID: "p1", DisplayName: "Platform 1", ShortName: "P1", TotalAccounts: 2, CheckedInTodayCount: 1, PendingCount: 1},
	}
}

func (m *mockAICheckinProvider) TriggerPlatformCheckinAll(_ context.Context, platformID, _ string) (contract.AICheckinPlatformSummary, error) {
	m.triggered = append(m.triggered, platformID)
	return contract.AICheckinPlatformSummary{PlatformID: platformID, TotalAccounts: 2, CheckedInTodayCount: 2, PendingCount: 0}, nil
}

func TestHTTPCheckinSuccessAlreadyChallengeAndCircuitBreaker(t *testing.T) {
	mode := "ok"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/user/self" {
			if r.Header.Get("New-Api-User") != "77" || !strings.Contains(r.Header.Get("Cookie"), "session=xyz") {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"success":true,"data":{"quota":6250000}}`))
			return
		}
		switch mode {
		case "ok":
			_, _ = w.Write([]byte(`{"success":true,"message":"签到成功，获得 $0.50"}`))
		case "already":
			_, _ = w.Write([]byte(`{"success":false,"message":"今日已签到"}`))
		case "challenge":
			w.Header().Set("Cf-Mitigated", "challenge")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`<html><title>Just a moment...</title><div class="cf-turnstile"></div></html>`))
		case "unauth":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"success":false,"message":"未登录"}`))
		}
	}))
	defer srv.Close()

	rt := newTestRuntime(t, nil, &mockAICheckinProvider{})
	ctx := context.Background()

	task, err := rt.UpsertTask(ctx, CheckinTask{
		Name:    "公益站 A",
		SiteURL: srv.URL,
		Mode:    TaskModeHTTP,
		Enabled: true,
		HTTPConfig: &HTTPCheckinConfig{
			Method:          "POST",
			URL:             srv.URL + "/api/user/checkin",
			Headers:         map[string]string{"New-Api-User": "{{userId}}"},
			BalanceURL:      srv.URL + "/api/user/self",
			BalanceJSONPath: "data.quota",
			BalanceDivisor:  500000,
			BalanceUnit:     "$",
			SuccessJSONPath: "success",
			SuccessExpected: "true",
			AlreadyKeywords: []string{"今日已签到"},
			RewardJSONPath:  "message",
		},
	})
	if err != nil {
		t.Fatalf("UpsertTask failed: %v", err)
	}
	acc, err := rt.UpsertAccount(ctx, AccountUpsertInput{
		TaskID:  task.ID,
		Label:   "主号",
		Enabled: true,
		Credentials: &AccountCredentials{
			Cookie: "session=xyz",
			UserID: "77",
		},
	})
	if err != nil {
		t.Fatalf("UpsertAccount failed: %v", err)
	}

	// Verify snapshot never exposes plaintext credentials
	snap, err := rt.Snapshot(ctx)
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	snapJSON, _ := json.Marshal(snap)
	if strings.Contains(string(snapJSON), "session=xyz") {
		t.Fatal("plaintext cookie leaked into public Snapshot JSON!")
	}

	// 1. Success + balance
	v1, _, err := rt.RunAccountCheckin(ctx, acc.ID, "manual")
	if err != nil || v1.Status != StatusOK || v1.LastBalanceText != "$12.50" || v1.StreakDays != 1 {
		t.Fatalf("unexpected ok result: %+v err=%v", v1, err)
	}

	// 2. Already checked in
	mode = "already"
	v2, _, err := rt.RunAccountCheckin(ctx, acc.ID, "manual")
	if err != nil || v2.Status != StatusAlready {
		t.Fatalf("expected already, got %+v err=%v", v2, err)
	}

	// 3. Turnstile / CAPTCHA must pause -> needs_human
	mode = "challenge"
	v3, _, err := rt.RunAccountCheckin(ctx, acc.ID, "manual")
	if err != nil || v3.Status != StatusNeedsHuman {
		t.Fatalf("expected needs_human on challenge, got %+v err=%v", v3, err)
	}

	// 4. Consecutive 401 trips circuit breaker (threshold=2 in test runtime)
	mode = "unauth"
	v4, _, _ := rt.RunAccountCheckin(ctx, acc.ID, "manual")
	if v4.CircuitOpen {
		t.Fatal("circuit should not open on first auth failure")
	}
	v5, _, _ := rt.RunAccountCheckin(ctx, acc.ID, "manual")
	if !v5.CircuitOpen || v5.Status != StatusCircuitOpen {
		t.Fatalf("expected circuit_open after 2 auth failures, got %+v", v5)
	}

	// 5. Reset circuit
	v6, err := rt.ResetAccountCircuit(ctx, acc.ID)
	if err != nil || v6.CircuitOpen || v6.Status != StatusIdle {
		t.Fatalf("ResetAccountCircuit failed: %+v err=%v", v6, err)
	}
}

func TestWebViewCaptureHumanConfirmAndVaultAndSync(t *testing.T) {
	mockHost := &mockSessionHost{
		captured: contract.FreebiesCapturedSession{
			CurrentURL:   "https://relay.example.com/console",
			Cookies:      []contract.FreebiesCookie{{Name: "session", Value: "httponly-val", HTTPOnly: true}},
			CookieHeader: "session=httponly-val",
			LocalStorage: map[string]string{"user": `{"id": 99, "access_token": "tok-abc"}`},
		},
		visitRes: contract.FreebiesPageVisitResult{
			Status: StatusNeedsHuman, HumanReason: "Turnstile 挑战", WindowKeptOpen: true, Message: "待人工确认",
		},
		confirmRes: contract.FreebiesPageVisitResult{
			Status: StatusOK, RewardText: "+200 魔粒", Message: "人工确认后巡检完成",
		},
	}
	aiMock := &mockAICheckinProvider{}
	rt := newTestRuntime(t, mockHost, aiMock)
	ctx := context.Background()

	task, _ := rt.UpsertTask(ctx, CheckinTask{
		Name: "魔搭每日登录", SiteURL: "https://modelscope.cn", Mode: TaskModeWebView, Enabled: true,
		WebViewConfig: &WebViewCheckinConfig{LoginURL: "https://modelscope.cn/login", CheckinURL: "https://modelscope.cn/my"},
	})
	acc, _ := rt.UpsertAccount(ctx, AccountUpsertInput{TaskID: task.ID, Label: "账号1", Enabled: true})

	// Login capture
	if err := rt.OpenLoginCapture(ctx, acc.ID, ""); err != nil {
		t.Fatalf("OpenLoginCapture failed: %v", err)
	}
	capAcc, cnt, err := rt.CaptureAccountSession(ctx, acc.ID, "", nil, nil, true)
	if err != nil || cnt != 1 || !capAcc.HasCredentials || !strings.Contains(capAcc.CredentialSummary, "Cookie") {
		t.Fatalf("CaptureAccountSession failed: %+v cnt=%d err=%v", capAcc, cnt, err)
	}

	// Page visit -> needs_human -> human confirm -> ok
	vWait, _, err := rt.RunAccountCheckin(ctx, acc.ID, "manual")
	if err != nil || vWait.Status != StatusNeedsHuman || !vWait.HumanWindowOpen {
		t.Fatalf("expected needs_human, got %+v err=%v", vWait, err)
	}
	vDone, err := rt.ConfirmHumanAction(ctx, acc.ID)
	if err != nil || vDone.Status != StatusOK || vDone.LastRewardText != "+200 魔粒" {
		t.Fatalf("ConfirmHumanAction failed: %+v err=%v", vDone, err)
	}

	// Vault Key probe + snippet + zero leak
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-free-1234567890" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"deepseek-free"},{"id":"qwen-free"}]}`))
	}))
	defer apiSrv.Close()

	vk, err := rt.UpsertVaultKey(ctx, VaultKeyUpsertInput{
		Name: "测试免费站", Provider: "TestProvider", APIStyle: "openai",
		BaseURL: apiSrv.URL, APIKey: "sk-free-1234567890", FreeModels: []string{"deepseek-free"},
	})
	if err != nil || strings.Contains(vk.KeyMask, "123456") {
		t.Fatalf("unexpected vault key view: %+v err=%v", vk, err)
	}
	probed, err := rt.ProbeVaultKey(ctx, vk.ID)
	if err != nil || probed.Status != "healthy" || probed.LastModelsCount != 2 {
		t.Fatalf("ProbeVaultKey failed: %+v err=%v", probed, err)
	}
	snip, err := rt.BuildVaultSnippet(ctx, vk.ID, "env")
	if err != nil || !strings.Contains(snip, "sk-free-1234567890") {
		t.Fatalf("BuildVaultSnippet failed: %q err=%v", snip, err)
	}

	// Tray contribution aggregates freebies + AI platforms
	tray := rt.TrayContribution()
	if len(tray.Items) < 2 || !strings.Contains(tray.Items[1].Label, "2/3") {
		t.Fatalf("unexpected tray contribution: %+v", tray)
	}

	// Cross-machine PortableBundle Export -> Diff -> Apply into fresh SecretVault
	bundle := rt.ExportPortableBundle(ctx)
	rt2 := newTestRuntime(t, nil, nil)
	added, updated, kept, removed := rt2.DiffPortableBundle(ctx, bundle, "merge")
	if added < 3 || updated != 0 || kept != 0 || removed != 0 {
		t.Fatalf("unexpected diff: added=%d updated=%d kept=%d removed=%d", added, updated, kept, removed)
	}
	if err = rt2.ApplyPortableBundle(ctx, bundle, "merge"); err != nil {
		t.Fatalf("ApplyPortableBundle failed: %v", err)
	}
	snip2, err := rt2.BuildVaultSnippet(ctx, vk.ID, "raw_key")
	if err != nil || snip2 != "sk-free-1234567890" {
		t.Fatalf("re-sealed vault key mismatch on target machine: %q err=%v", snip2, err)
	}
}
