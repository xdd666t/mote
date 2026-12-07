package freebies

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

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
	rt := newTestRuntime(t, nil)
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
