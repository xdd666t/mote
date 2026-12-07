package freebies

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mote/backend/internal/core/contract"
)

func TestSmartSetupNewAPIAutoProbePollLoginAndSyncVaultKeys(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/status":
			_, _ = w.Write([]byte(`{"success":true,"data":{"system_name":"极光公益站","quota_per_unit":100000,"version":"v0.5.0"}}`))
		case "/api/user/checkin":
			if r.Header.Get("New-Api-User") != "42" || !strings.Contains(r.Header.Get("Cookie"), "session=live-ok") {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"success":true,"message":"签到成功 +$1.00"}`))
		case "/api/user/self":
			_, _ = w.Write([]byte(`{"success":true,"data":{"quota":500000}}`))
		case "/api/token/":
			if !strings.Contains(r.Header.Get("Cookie"), "session=live-ok") {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"success":true,"data":{"items":[{"name":"默认免费令牌","key":"relay-token-abcdef123456","status":1}]}}`))
		case "/v1/models":
			if r.Header.Get("Authorization") != "Bearer sk-relay-token-abcdef123456" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"data":[{"id":"gpt-4o-mini"},{"id":"deepseek/deepseek-v4:free"},{"id":"qwen-free"}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	mockHost := &mockSessionHost{
		captured: contract.FreebiesCapturedSession{
			CurrentURL:   srv.URL + "/login",
			WindowOpen:   true,
			HasLoginForm: true,
		},
	}
	rt := newTestRuntime(t, mockHost, nil)
	ctx := context.Background()

	// 1. 仅输入网址，自动识别 NewAPI 协议、站名与真实除数，自动建号并拉起登录窗
	setupRes, err := rt.SmartSetupSite(ctx, SmartSetupSiteInput{Input: srv.URL})
	if err != nil {
		t.Fatalf("SmartSetupSite failed: %v", err)
	}
	if setupRes.Status != "needs_login" || setupRes.DetectedProtocol != "newapi" || setupRes.SiteName != "极光公益站" {
		t.Fatalf("unexpected setup result: %+v", setupRes)
	}
	if setupRes.Task.HTTPConfig == nil || setupRes.Task.HTTPConfig.BalanceDivisor != 100000 {
		t.Fatalf("expected auto-detected BalanceDivisor=100000, got %+v", setupRes.Task.HTTPConfig)
	}
	if mockHost.openedLogin != 1 {
		t.Fatalf("expected login window opened once, got %d", mockHost.openedLogin)
	}

	// 2. 用户尚未登录时，轮询保持 waiting
	pWait, err := rt.PollLoginCapture(ctx, setupRes.Account.ID, false)
	if err != nil || pWait.Status != "waiting" {
		t.Fatalf("expected waiting before login, got %+v err=%v", pWait, err)
	}

	// 3. 模拟用户在隔离窗登录成功 -> 自动捕获 + 关窗 + 立即试跑签到
	mockHost.mu.Lock()
	mockHost.captured = contract.FreebiesCapturedSession{
		CurrentURL:   srv.URL + "/console",
		WindowOpen:   true,
		HasLoginForm: false,
		Cookies:      []contract.FreebiesCookie{{Name: "session", Value: "live-ok", HTTPOnly: true}},
		CookieHeader: "session=live-ok",
		LocalStorage: map[string]string{"user": `{"id":42}`},
	}
	mockHost.mu.Unlock()

	pReady, err := rt.PollLoginCapture(ctx, setupRes.Account.ID, false)
	if err != nil || pReady.Status != "ready" {
		t.Fatalf("expected ready after login, got %+v err=%v", pReady, err)
	}
	if pReady.Account.Status != StatusOK || pReady.Account.LastBalanceText != "$5.00" || !pReady.CanSyncKeys {
		t.Fatalf("unexpected ready account state: %+v", pReady)
	}

	// 4. 从已登录公益站一键同步免费 API Key 进保险箱，并自动探活回填免费模型
	syncRes, err := rt.SyncVaultKeysFromTasks(ctx)
	if err != nil {
		t.Fatalf("SyncVaultKeysFromTasks failed: %v", err)
	}
	if syncRes.ScannedTasks != 1 || syncRes.Imported != 1 {
		t.Fatalf("unexpected sync result: %+v", syncRes)
	}
	snap, err := rt.Snapshot(ctx)
	if err != nil || len(snap.VaultKeys) != 1 {
		t.Fatalf("expected 1 synced vault key, got %d err=%v", len(snap.VaultKeys), err)
	}
	vk := snap.VaultKeys[0]
	if vk.Status != "healthy" || vk.LastModelsCount != 3 || len(vk.FreeModels) != 3 {
		t.Fatalf("expected probed vault key with auto-filled models, got %+v", vk)
	}
	if vk.FreeModels[0] != "deepseek/deepseek-v4:free" {
		t.Fatalf("expected free models prioritized first, got %v", vk.FreeModels)
	}

	// 5. 零表单加小号
	addRes, err := rt.QuickAddAccount(ctx, setupRes.Task.ID, "")
	if err != nil || addRes.Account.Label != "账号 2" || addRes.Status != "needs_login" {
		t.Fatalf("QuickAddAccount unexpected: %+v err=%v", addRes, err)
	}
}

func TestSmartImportVaultKeyOfflineFingerprintsAndNeedsBaseURL(t *testing.T) {
	// 1. 离线前缀指纹识别（不外发任何网络请求）
	pOR := ParseSmartVaultInput("sk-or-v1-1234567890abcdef123456")
	if pOR.Provider != "OpenRouter" || pOR.BaseURL != "https://openrouter.ai/api/v1" || pOR.APIStyle != "openai" {
		t.Fatalf("unexpected OpenRouter parse: %+v", pOR)
	}
	pGem := ParseSmartVaultInput("AIzaSyA1234567890abcdef1234567890")
	if pGem.APIStyle != "gemini" || !strings.Contains(pGem.BaseURL, "generativelanguage.googleapis.com") {
		t.Fatalf("unexpected Gemini parse: %+v", pGem)
	}
	pEnv := ParseSmartVaultInput("OPENAI_BASE_URL=https://api.siliconflow.cn/v1/chat/completions\nOPENAI_API_KEY=sk-sf1234567890abcdef")
	if pEnv.Provider != "硅基流动" || pEnv.BaseURL != "https://api.siliconflow.cn/v1" || pEnv.APIKey != "sk-sf1234567890abcdef" {
		t.Fatalf("unexpected .env parse: %+v", pEnv)
	}

	// 2. 通用 sk- 无 URL 时必须安全返回 needs_base_url，绝不盲目外发 Key
	rt := newTestRuntime(t, nil, nil)
	ctx := context.Background()
	needRes, err := rt.SmartImportVaultKey(ctx, SmartVaultImportInput{Raw: "sk-generic1234567890abcdef"})
	if err != nil {
		t.Fatalf("SmartImportVaultKey failed: %v", err)
	}
	if needRes.Status != "needs_base_url" || len(needRes.SuggestedProviders) == 0 {
		t.Fatalf("expected needs_base_url with provider hints, got %+v", needRes)
	}

	// 3. 补选 Base URL 后立即加密保存并自动探活填充模型列表
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer sk-generic1234567890abcdef" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"qwen-3-free"},{"id":"deepseek-r1"}]}`))
	}))
	defer apiSrv.Close()

	savedRes, err := rt.SmartImportVaultKey(ctx, SmartVaultImportInput{
		Raw:             "sk-generic1234567890abcdef",
		OverrideBaseURL: apiSrv.URL,
	})
	if err != nil || savedRes.Status != "saved" || savedRes.Key == nil {
		t.Fatalf("expected saved vault key, got %+v err=%v", savedRes, err)
	}
	if savedRes.Key.Status != "healthy" || len(savedRes.Key.FreeModels) != 2 || savedRes.Key.FreeModels[0] != "qwen-3-free" {
		t.Fatalf("expected healthy key with auto models, got %+v", savedRes.Key)
	}
}
