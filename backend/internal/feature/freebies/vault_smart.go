package freebies

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	urlExtractRe = regexp.MustCompile(`https?://[^\s"'` + "`" + `<>)\]}]+`)
	apiKeyTokenRe = regexp.MustCompile(`\b(?:sk-or-v1-[A-Za-z0-9_-]{16,}|sk-ant-[A-Za-z0-9_-]{16,}|sk-proj-[A-Za-z0-9_-]{16,}|sk-[A-Za-z0-9_-]{16,}|AIza[0-9A-Za-z_-]{20,}|gsk_[A-Za-z0-9_-]{16,}|csk-[A-Za-z0-9_-]{16,}|nvapi-[A-Za-z0-9_-]{16,}|hf_[A-Za-z0-9]{16,}|xai-[A-Za-z0-9_-]{16,}|fw_[A-Za-z0-9_-]{16,})\b`)
	envKeyLineRe = regexp.MustCompile(`(?im)(?:OPENAI_API_KEY|ANTHROPIC_API_KEY|ANTHROPIC_AUTH_TOKEN|GEMINI_API_KEY|API_KEY|TOKEN)\s*[:=]\s*["']?([^\s"']+)["']?`)
	envURLlineRe = regexp.MustCompile(`(?im)(?:OPENAI_BASE_URL|ANTHROPIC_BASE_URL|BASE_URL|API_BASE|ENDPOINT)\s*[:=]\s*["']?(https?://[^\s"']+)["']?`)
	envModelRe   = regexp.MustCompile(`(?im)(?:OPENAI_MODEL|ANTHROPIC_MODEL|MODEL)\s*[:=]\s*["']?([A-Za-z0-9._:/-]+)["']?`)
)

// VaultProviderHint 提供通用 sk- 缺少网站地址时的快捷平台胶囊选项。
type VaultProviderHint struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	BaseURL  string `json:"baseUrl"`
	APIStyle string `json:"apiStyle"`
}

// SmartVaultImportInput 描述单框智能收纳输入（支持粘贴 Key、.env、curl 或网址+Key）。
type SmartVaultImportInput struct {
	Raw              string `json:"raw"`
	OverrideBaseURL  string `json:"overrideBaseUrl,omitempty"`
	OverrideName     string `json:"overrideName,omitempty"`
	OverrideProvider string `json:"overrideProvider,omitempty"`
	OverrideAPIStyle string `json:"overrideApiStyle,omitempty"`
	LinkedOfferID    string `json:"linkedOfferId,omitempty"`
	DailyLimitText   string `json:"dailyLimitText,omitempty"`
	ExpiresAt        int64  `json:"expiresAt,omitempty"`
	Notes            string `json:"notes,omitempty"`
}

// SmartVaultImportResult 描述智能收纳回执（仅在通用 sk- 缺少站点时返回 needs_base_url）。
type SmartVaultImportResult struct {
	Status             string              `json:"status"` // saved | needs_base_url
	Key                *VaultKeyView       `json:"key,omitempty"`
	DetectedKeyMask    string              `json:"detectedKeyMask,omitempty"`
	DetectedStyle      string              `json:"detectedStyle,omitempty"`
	Message            string              `json:"message"`
	SuggestedProviders []VaultProviderHint `json:"suggestedProviders,omitempty"`
}

// SyncTaskKeysResult 描述从已登录 NewAPI/OneAPI 公益站一键同步 API Key 的汇总结果。
type SyncTaskKeysResult struct {
	ScannedTasks int      `json:"scannedTasks"`
	Imported     int      `json:"imported"`
	Updated      int      `json:"updated"`
	Skipped      int      `json:"skipped"`
	Message      string   `json:"message"`
	Hints        []string `json:"hints,omitempty"`
}

type keyPrefixRule struct {
	Prefix   string
	Name     string
	Provider string
	BaseURL  string
	APIStyle string
}

var offlineKeyPrefixRules = []keyPrefixRule{
	{Prefix: "sk-or-v1-", Name: "OpenRouter 免费档", Provider: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1", APIStyle: "openai"},
	{Prefix: "sk-or-", Name: "OpenRouter", Provider: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1", APIStyle: "openai"},
	{Prefix: "AIza", Name: "Google Gemini", Provider: "Google AI Studio", BaseURL: "https://generativelanguage.googleapis.com/v1beta", APIStyle: "gemini"},
	{Prefix: "gsk_", Name: "Groq 免费档", Provider: "Groq", BaseURL: "https://api.groq.com/openai/v1", APIStyle: "openai"},
	{Prefix: "sk-ant-", Name: "Anthropic", Provider: "Anthropic", BaseURL: "https://api.anthropic.com/v1", APIStyle: "anthropic"},
	{Prefix: "csk-", Name: "Cerebras 免费档", Provider: "Cerebras", BaseURL: "https://api.cerebras.ai/v1", APIStyle: "openai"},
	{Prefix: "nvapi-", Name: "NVIDIA NIM", Provider: "NVIDIA NIM", BaseURL: "https://integrate.api.nvidia.com/v1", APIStyle: "openai"},
	{Prefix: "hf_", Name: "HuggingFace", Provider: "HuggingFace", BaseURL: "https://router.huggingface.co/v1", APIStyle: "openai"},
	{Prefix: "xai-", Name: "xAI", Provider: "xAI", BaseURL: "https://api.x.ai/v1", APIStyle: "openai"},
	{Prefix: "fw_", Name: "Fireworks AI", Provider: "Fireworks", BaseURL: "https://api.fireworks.ai/inference/v1", APIStyle: "openai"},
}

var commonVaultProviderHints = []VaultProviderHint{
	{ID: "siliconflow", Name: "硅基流动", BaseURL: "https://api.siliconflow.cn/v1", APIStyle: "openai"},
	{ID: "bailian", Name: "阿里云百炼", BaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1", APIStyle: "openai"},
	{ID: "modelscope", Name: "魔搭社区", BaseURL: "https://api-inference.modelscope.cn/v1", APIStyle: "openai"},
	{ID: "deepseek", Name: "DeepSeek", BaseURL: "https://api.deepseek.com/v1", APIStyle: "openai"},
	{ID: "zhipu", Name: "智谱 BigModel", BaseURL: "https://open.bigmodel.cn/api/paas/v4", APIStyle: "openai"},
	{ID: "qiniu", Name: "七牛云 AI", BaseURL: "https://api.qnaigc.com/v1", APIStyle: "openai"},
	{ID: "volc", Name: "火山方舟", BaseURL: "https://ark.cn-beijing.volces.com/api/v3", APIStyle: "openai"},
	{ID: "openrouter", Name: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1", APIStyle: "openai"},
}

type parsedSmartVault struct {
	APIKey   string
	BaseURL  string
	Name     string
	Provider string
	APIStyle string
	Models   []string
}

// ParseSmartVaultInput 离线解析任意粘贴的 API Key、.env、curl 或 URL+Key 文本（绝不外发 Key）。
func ParseSmartVaultInput(raw string) parsedSmartVault {
	text := strings.TrimSpace(raw)
	out := parsedSmartVault{APIStyle: "openai"}
	if text == "" {
		return out
	}

	if m := envKeyLineRe.FindStringSubmatch(text); len(m) >= 2 {
		out.APIKey = strings.TrimSpace(m[1])
	}
	if out.APIKey == "" {
		if m := apiKeyTokenRe.FindString(text); m != "" {
			out.APIKey = strings.TrimSpace(m)
		}
	}
	if out.APIKey == "" && !strings.ContainsAny(text, " \t\r\n") && !strings.HasPrefix(strings.ToLower(text), "http") && len(text) >= 12 {
		out.APIKey = text
	}

	if m := envURLlineRe.FindStringSubmatch(text); len(m) >= 2 {
		out.BaseURL = normalizeVaultBaseURL(m[1])
	}
	if out.BaseURL == "" {
		if m := urlExtractRe.FindString(text); m != "" {
			out.BaseURL = normalizeVaultBaseURL(m)
		}
	}

	if m := envModelRe.FindStringSubmatch(text); len(m) >= 2 {
		out.Models = []string{strings.TrimSpace(m[1])}
	}

	// 1. 优先按离线 Key 前缀指纹精确识别厂商与 Base URL
	if out.APIKey != "" {
		for _, rule := range offlineKeyPrefixRules {
			if strings.HasPrefix(out.APIKey, rule.Prefix) {
				out.APIStyle = rule.APIStyle
				if out.BaseURL == "" {
					out.BaseURL = rule.BaseURL
				}
				if out.Provider == "" {
					out.Provider = rule.Provider
				}
				if out.Name == "" {
					out.Name = rule.Name
				}
				break
			}
		}
	}

	// 2. 根据已提取的 URL 自动反推友好平台名与协议风格
	if out.BaseURL != "" {
		enrichVaultMetaFromURL(&out)
	}
	return out
}

// SmartImportVaultKey 零表单智能收纳 API Key：自动解析 -> DPAPI 加密入库 -> 立即自动探活并填充模型列表。
func (rt *Runtime) SmartImportVaultKey(ctx context.Context, in SmartVaultImportInput) (SmartVaultImportResult, error) {
	parsed := ParseSmartVaultInput(in.Raw)
	if parsed.APIKey == "" {
		return SmartVaultImportResult{}, fmt.Errorf("未识别到有效的 API Key，请直接粘贴 Key、.env 或 curl 配置")
	}

	baseURL := normalizeVaultBaseURL(firstNonEmpty(in.OverrideBaseURL, parsed.BaseURL))
	if baseURL == "" {
		return SmartVaultImportResult{
			Status:             "needs_base_url",
			DetectedKeyMask:    maskSecretKey(parsed.APIKey),
			DetectedStyle:      parsed.APIStyle,
			Message:            "已识别到 API Key，请点选所属平台或补一下网站地址即可完成收纳",
			SuggestedProviders: append([]VaultProviderHint(nil), commonVaultProviderHints...),
		}, nil
	}

	parsed.BaseURL = baseURL
	enrichVaultMetaFromURL(&parsed)

	name := firstNonEmpty(strings.TrimSpace(in.OverrideName), parsed.Name, extractHostLower(baseURL))
	provider := firstNonEmpty(strings.TrimSpace(in.OverrideProvider), parsed.Provider, extractHostLower(baseURL))
	style := firstNonEmpty(strings.TrimSpace(in.OverrideAPIStyle), parsed.APIStyle, "openai")

	// 同 BaseURL + 同掩码自动去重更新，避免反复粘贴产生重复卡
	existingID := ""
	mask := maskSecretKey(parsed.APIKey)
	if existing, err := rt.repo.listVaultKeys(ctx); err == nil {
		for _, k := range existing {
			if strings.EqualFold(strings.TrimRight(k.BaseURL, "/"), strings.TrimRight(baseURL, "/")) && k.KeyMask == mask {
				existingID = k.ID
				break
			}
		}
	}

	saved, err := rt.UpsertVaultKey(ctx, VaultKeyUpsertInput{
		ID:             existingID,
		Name:           name,
		Provider:       provider,
		APIStyle:       style,
		BaseURL:        baseURL,
		APIKey:         parsed.APIKey,
		FreeModels:     parsed.Models,
		DailyLimitText: strings.TrimSpace(in.DailyLimitText),
		ExpiresAt:      in.ExpiresAt,
		LinkedOfferID:  strings.TrimSpace(in.LinkedOfferID),
		Notes:          strings.TrimSpace(in.Notes),
	})
	if err != nil {
		return SmartVaultImportResult{}, err
	}

	// 入库后立刻自动探活并回填可用模型列表与余额
	probed, pErr := rt.ProbeVaultKey(ctx, saved.ID)
	if pErr == nil {
		saved = probed
	}

	msg := fmt.Sprintf("已加密收纳「%s」", saved.Name)
	if saved.Status == "healthy" || saved.Status == "expiring" {
		if saved.LastModelsCount > 0 {
			msg = fmt.Sprintf("已收纳「%s」，自动探测到 %d 个可用模型 (%dms)", saved.Name, saved.LastModelsCount, saved.LastLatencyMs)
		} else {
			msg = fmt.Sprintf("已收纳「%s」，探活正常 (%dms)", saved.Name, saved.LastLatencyMs)
		}
	} else if saved.LastError != "" {
		msg = fmt.Sprintf("已加密收纳「%s」（探活提示：%s）", saved.Name, saved.LastError)
	}

	return SmartVaultImportResult{
		Status:          "saved",
		Key:             &saved,
		DetectedKeyMask: saved.KeyMask,
		DetectedStyle:   saved.APIStyle,
		Message:         msg,
	}, nil
}

// SyncVaultKeysFromTasks 自动扫描「自动签到工坊」中已登录的 NewAPI/OneAPI 公益站，
// 通过加密会话调 /api/token/ 一键拉取可用 API Key 进保险箱并探活。
func (rt *Runtime) SyncVaultKeysFromTasks(ctx context.Context) (SyncTaskKeysResult, error) {
	tasks, err := rt.repo.listTasks(ctx)
	if err != nil {
		return SyncTaskKeysResult{}, err
	}
	accs, err := rt.repo.listAccounts(ctx)
	if err != nil {
		return SyncTaskKeysResult{}, err
	}
	existingKeys, _ := rt.repo.listVaultKeys(ctx)

	taskMap := make(map[string]CheckinTask, len(tasks))
	for _, t := range tasks {
		if isNewAPILikeTask(t) && strings.TrimSpace(t.SiteURL) != "" {
			taskMap[t.ID] = t
		}
	}

	res := SyncTaskKeysResult{}
	seenTask := make(map[string]bool)
	for _, acc := range accs {
		task, ok := taskMap[acc.TaskID]
		if !ok || strings.TrimSpace(acc.CredSealed) == "" {
			continue
		}
		if !seenTask[task.ID] {
			seenTask[task.ID] = true
			res.ScannedTasks++
		}
		creds, cErr := openCredentials(rt.vault, acc.CredSealed)
		if cErr != nil || (strings.TrimSpace(creds.Cookie) == "" && strings.TrimSpace(creds.Authorization) == "") {
			continue
		}

		tokens, fErr := rt.fetchNewAPITokens(ctx, task, acc, creds)
		if fErr != nil {
			res.Hints = append(res.Hints, fmt.Sprintf("%s (%s): %s", task.Name, acc.Label, fErr.Error()))
			continue
		}
		if len(tokens) == 0 {
			res.Hints = append(res.Hints, fmt.Sprintf("%s (%s) 尚未创建 API 令牌，可打开站点令牌页新建后再次同步", task.Name, acc.Label))
			continue
		}

		origin := strings.TrimRight(task.SiteURL, "/")
		baseURL := origin + "/v1"
		for _, tok := range tokens {
			rawKey := strings.TrimSpace(tok.Key)
			if rawKey == "" {
				res.Skipped++
				continue
			}
			if !strings.HasPrefix(rawKey, "sk-") {
				rawKey = "sk-" + rawKey
			}
			mask := maskSecretKey(rawKey)
			existID := ""
			for _, ek := range existingKeys {
				if strings.EqualFold(ek.BaseURL, baseURL) && ek.KeyMask == mask {
					existID = ek.ID
					break
				}
			}
			entryName := task.Name
			if tok.Name != "" {
				entryName = task.Name + " · " + tok.Name
			}
			saved, uErr := rt.UpsertVaultKey(ctx, VaultKeyUpsertInput{
				ID:       existID,
				Name:     entryName,
				Provider: task.Name,
				APIStyle: "openai",
				BaseURL:  baseURL,
				APIKey:   rawKey,
				ProxyID:  acc.ProxyID,
				Notes:    fmt.Sprintf("自动同步自签到任务「%s · %s」", task.Name, acc.Label),
			})
			if uErr != nil {
				res.Skipped++
				continue
			}
			_, _ = rt.ProbeVaultKey(ctx, saved.ID)
			if existID != "" {
				res.Updated++
			} else {
				res.Imported++
				existingKeys = append(existingKeys, VaultKeyRecord{ID: saved.ID, BaseURL: baseURL, KeyMask: mask})
			}
		}
	}

	if res.ScannedTasks == 0 {
		res.Message = "暂未发现已登录的公益站账号，先在「自动签到工坊」托管公益站即可一键同步 Key"
	} else if res.Imported+res.Updated == 0 {
		res.Message = fmt.Sprintf("已扫描 %d 个公益站，暂未找到可导入的启用令牌", res.ScannedTasks)
	} else {
		res.Message = fmt.Sprintf("同步完成：新增 %d 个 · 更新 %d 个免费 API Key 并完成探活", res.Imported, res.Updated)
	}
	return res, nil
}

type newAPITokenItem struct {
	Name   string
	Key    string
	Status int
}

func (rt *Runtime) fetchNewAPITokens(ctx context.Context, task CheckinTask, acc AccountRecord, creds AccountCredentials) ([]newAPITokenItem, error) {
	client, err := rt.buildHTTPClientForProxy(ctx, acc.ProxyID, 12*time.Second)
	if err != nil {
		return nil, err
	}
	origin := strings.TrimRight(task.SiteURL, "/")
	reqCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, origin+"/api/token/?p=0&size=20", nil)
	if err != nil {
		return nil, err
	}
	cfg := HTTPCheckinConfig{
		Headers: map[string]string{"Accept": "application/json", "New-Api-User": "{{userId}}"},
	}
	applyCheckinHeaders(req, &cfg, creds, task.ResetHour)
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("网络请求失败")
	}
	raw, readErr := readHTTPResponseBody(resp)
	_ = resp.Body.Close()
	if readErr != nil || resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("登录态已失效，请重新登录该公益站")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("令牌接口返回 HTTP %d", resp.StatusCode)
	}

	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		return nil, fmt.Errorf("令牌接口返回非 JSON")
	}
	var items []any
	switch data := doc["data"].(type) {
	case []any:
		items = data
	case map[string]any:
		if arr, ok := data["items"].([]any); ok {
			items = arr
		}
	}
	out := make([]newAPITokenItem, 0, len(items))
	for _, it := range items {
		obj, ok := it.(map[string]any)
		if !ok {
			continue
		}
		statusVal, _ := asFloat64(obj["status"])
		if statusVal != 0 && statusVal != 1 {
			continue
		}
		keyStr, _ := obj["key"].(string)
		nameStr, _ := obj["name"].(string)
		if strings.TrimSpace(keyStr) != "" {
			out = append(out, newAPITokenItem{Name: strings.TrimSpace(nameStr), Key: strings.TrimSpace(keyStr), Status: int(statusVal)})
		}
	}
	return out, nil
}

func normalizeVaultBaseURL(raw string) string {
	s := strings.TrimSpace(strings.TrimRight(raw, ",.;\"'"))
	if s == "" {
		return ""
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	parsed, err := url.Parse(s)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return ""
	}
	path := strings.TrimRight(parsed.Path, "/")
	for _, suffix := range []string{"/chat/completions", "/completions", "/messages", "/models", "/embeddings"} {
		if strings.HasSuffix(strings.ToLower(path), suffix) {
			path = path[:len(path)-len(suffix)]
			break
		}
	}
	if path == "" {
		lowHost := strings.ToLower(parsed.Hostname())
		if strings.Contains(lowHost, "openrouter.ai") {
			path = "/api/v1"
		} else if strings.Contains(lowHost, "dashscope.aliyuncs.com") {
			path = "/compatible-mode/v1"
		} else if strings.Contains(lowHost, "bigmodel.cn") {
			path = "/api/paas/v4"
		} else if strings.Contains(lowHost, "generativelanguage.googleapis.com") {
			path = "/v1beta"
		} else {
			path = "/v1"
		}
	}
	return parsed.Scheme + "://" + parsed.Host + path
}

func enrichVaultMetaFromURL(v *parsedSmartVault) {
	low := strings.ToLower(v.BaseURL)
	switch {
	case strings.Contains(low, "openrouter.ai"):
		v.Provider = firstNonEmpty(v.Provider, "OpenRouter")
		v.Name = firstNonEmpty(v.Name, "OpenRouter 免费档")
	case strings.Contains(low, "siliconflow"):
		v.Provider = firstNonEmpty(v.Provider, "硅基流动")
		v.Name = firstNonEmpty(v.Name, "硅基流动")
	case strings.Contains(low, "dashscope.aliyuncs.com"):
		v.Provider = firstNonEmpty(v.Provider, "阿里云百炼")
		v.Name = firstNonEmpty(v.Name, "阿里云百炼")
	case strings.Contains(low, "modelscope.cn"):
		v.Provider = firstNonEmpty(v.Provider, "魔搭社区")
		v.Name = firstNonEmpty(v.Name, "魔搭社区免费 API")
	case strings.Contains(low, "deepseek.com"):
		v.Provider = firstNonEmpty(v.Provider, "DeepSeek")
		v.Name = firstNonEmpty(v.Name, "DeepSeek")
	case strings.Contains(low, "bigmodel.cn"):
		v.Provider = firstNonEmpty(v.Provider, "智谱 BigModel")
		v.Name = firstNonEmpty(v.Name, "智谱 BigModel")
	case strings.Contains(low, "qnaigc.com") || strings.Contains(low, "qiniu"):
		v.Provider = firstNonEmpty(v.Provider, "七牛云 AI")
		v.Name = firstNonEmpty(v.Name, "七牛云免费 API")
	case strings.Contains(low, "volces.com"):
		v.Provider = firstNonEmpty(v.Provider, "火山方舟")
		v.Name = firstNonEmpty(v.Name, "火山方舟")
	case strings.Contains(low, "generativelanguage.googleapis.com"):
		v.Provider = firstNonEmpty(v.Provider, "Google AI Studio")
		v.Name = firstNonEmpty(v.Name, "Google Gemini")
		v.APIStyle = "gemini"
	case strings.Contains(low, "api.anthropic.com"):
		v.Provider = firstNonEmpty(v.Provider, "Anthropic")
		v.Name = firstNonEmpty(v.Name, "Anthropic")
		v.APIStyle = "anthropic"
	default:
		host := extractHostLower(v.BaseURL)
		v.Provider = firstNonEmpty(v.Provider, host)
		v.Name = firstNonEmpty(v.Name, host)
	}
}
