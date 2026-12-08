package freebies

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

func (rt *Runtime) UpsertVaultKey(ctx context.Context, in VaultKeyUpsertInput) (VaultKeyView, error) {
	if strings.TrimSpace(in.Name) == "" {
		return VaultKeyView{}, fmt.Errorf("条目名称不能为空")
	}
	if strings.TrimSpace(in.BaseURL) == "" {
		return VaultKeyView{}, fmt.Errorf("Base URL 不能为空")
	}
	parsed, err := url.Parse(strings.TrimSpace(in.BaseURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return VaultKeyView{}, fmt.Errorf("Base URL 必须为有效的 http:// 或 https:// 地址")
	}

	rec := VaultKeyRecord{
		ID:             strings.TrimSpace(in.ID),
		Name:           strings.TrimSpace(in.Name),
		Provider:       strings.TrimSpace(in.Provider),
		APIStyle:       firstNonEmpty(strings.ToLower(strings.TrimSpace(in.APIStyle)), "openai"),
		BaseURL:        strings.TrimRight(strings.TrimSpace(in.BaseURL), "/"),
		FreeModels:     cleanStringSlice(in.FreeModels),
		DailyLimitText: strings.TrimSpace(in.DailyLimitText),
		ExpiresAt:      in.ExpiresAt,
		ProxyID:        strings.TrimSpace(in.ProxyID),
		LinkedOfferID:  strings.TrimSpace(in.LinkedOfferID),
		ProbeURL:       strings.TrimSpace(in.ProbeURL),
		Notes:          strings.TrimSpace(in.Notes),
		Status:         "unknown",
	}
	if rec.ID != "" {
		if old, ok, gErr := rt.repo.getVaultKey(ctx, rec.ID); gErr == nil && ok {
			rec.CreatedAt = old.CreatedAt
			rec.KeySealed = old.KeySealed
			rec.KeyMask = old.KeyMask
			rec.Status = old.Status
			rec.LastProbeAt = old.LastProbeAt
			rec.LastLatencyMs = old.LastLatencyMs
			rec.LastBalanceText = old.LastBalanceText
			rec.LastModelsCount = old.LastModelsCount
			rec.LastError = old.LastError
		}
	}
	if rawKey := strings.TrimSpace(in.APIKey); rawKey != "" {
		sealed, sErr := sealString(rt.vault, rawKey)
		if sErr != nil {
			return VaultKeyView{}, sErr
		}
		rec.KeySealed = sealed
		rec.KeyMask = maskSecretKey(rawKey)
	}

	saved, err := rt.repo.saveVaultKey(ctx, rec)
	if err != nil {
		return VaultKeyView{}, err
	}
	rt.notifyUpdated()
	return toVaultKeyView(saved), nil
}

func (rt *Runtime) DeleteVaultKey(ctx context.Context, id string) error {
	if err := rt.repo.deleteVaultKey(ctx, strings.TrimSpace(id)); err != nil {
		return err
	}
	rt.notifyUpdated()
	return nil
}

// ProbeVaultKey 对单条免费 API Key 执行受控轻量探活（/v1/models 或自定义探活地址，12s 超时）。
func (rt *Runtime) ProbeVaultKey(ctx context.Context, id string) (VaultKeyView, error) {
	return rt.probeVaultKeyInternal(ctx, id, true)
}

func (rt *Runtime) probeVaultKeyInternal(ctx context.Context, id string, notify bool) (VaultKeyView, error) {
	rec, ok, err := rt.repo.getVaultKey(ctx, strings.TrimSpace(id))
	if err != nil {
		return VaultKeyView{}, err
	}
	if !ok {
		return VaultKeyView{}, fmt.Errorf("未找到目标 API Key 记录")
	}
	nowMs := time.Now().UnixMilli()
	if rec.ExpiresAt > 0 && rec.ExpiresAt <= nowMs {
		rec.Status = "expired"
		rec.LastProbeAt = nowMs
		rec.LastError = "该免费额度已过设定到期时间"
		saved, _ := rt.repo.saveVaultKey(ctx, rec)
		if notify {
			rt.notifyUpdated()
		}
		return toVaultKeyView(saved), nil
	}

	apiKey, err := openString(rt.vault, rec.KeySealed)
	if err != nil {
		return toVaultKeyView(rec), fmt.Errorf("解密 API Key 失败: %w", err)
	}
	client, err := rt.buildHTTPClientForProxy(ctx, rec.ProxyID, 12*time.Second)
	if err != nil {
		return toVaultKeyView(rec), err
	}

	probeURL := resolveVaultProbeURL(rec)
	reqCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, probeURL, nil)
	if err != nil {
		return toVaultKeyView(rec), err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("User-Agent", "Mote-FreebiesVaultProbe/1.0")
	if apiKey != "" {
		switch rec.APIStyle {
		case "anthropic":
			req.Header.Set("x-api-key", apiKey)
			req.Header.Set("anthropic-version", "2023-06-01")
		case "gemini":
			req.Header.Set("x-goog-api-key", apiKey)
		default:
			req.Header.Set("Authorization", "Bearer "+apiKey)
		}
	}

	start := time.Now()
	resp, err := client.Do(req)
	rec.LastProbeAt = nowMs
	if err != nil {
		if ctx.Err() != nil {
			return toVaultKeyView(rec), ctx.Err() // 被终止的探测不计入失败、不落盘
		}
		rec.Status = "error"
		rec.LastLatencyMs = 0
		rec.LastError = scrubLogMessage(err.Error())
		saved, _ := rt.repo.saveVaultKey(ctx, rec)
		if notify {
			rt.notifyUpdated()
		}
		return toVaultKeyView(saved), nil
	}
	raw, readErr := readHTTPResponseBody(resp)
	_ = resp.Body.Close()
	rec.LastLatencyMs = time.Since(start).Milliseconds()

	if readErr != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
		rec.Status = "error"
		if readErr != nil {
			rec.LastError = readErr.Error()
		} else {
			rec.LastError = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, truncateSnippet(string(raw), 100))
		}
		saved, _ := rt.repo.saveVaultKey(ctx, rec)
		if notify {
			rt.notifyUpdated()
		}
		return toVaultKeyView(saved), nil
	}

	var doc any
	if json.Unmarshal(raw, &doc) == nil {
		// 提取 OpenAI /v1/models 列表数量与代表模型名，或 OpenRouter /auth/key 限额摘要
		if dataVal, okD := extractJSONPathValue(doc, "data"); okD {
			if arr, okArr := dataVal.([]any); okArr {
				rec.LastModelsCount = len(arr)
				if len(rec.FreeModels) == 0 {
					rec.FreeModels = pickRepresentativeModels(arr, "id", 12)
				}
			} else if obj, okObj := dataVal.(map[string]any); okObj {
				if lim, okL := asFloat64(obj["limit_remaining"]); okL {
					rec.LastBalanceText = fmt.Sprintf("剩余 $%.2f", lim)
				} else if quota, okQ := asFloat64(obj["quota"]); okQ {
					rec.LastBalanceText = fmt.Sprintf("$%.2f", quota/500000.0)
				}
			}
		} else if modelsVal, okM := extractJSONPathValue(doc, "models"); okM {
			if arr, okArr := modelsVal.([]any); okArr {
				rec.LastModelsCount = len(arr)
				if len(rec.FreeModels) == 0 {
					rec.FreeModels = pickRepresentativeModels(arr, "name", 12)
				}
			}
		}
	}

	rec.Status = "healthy"
	rec.LastError = ""
	if rec.ExpiresAt > 0 && rec.ExpiresAt-nowMs <= int64(7*24*time.Hour/time.Millisecond) {
		rec.Status = "expiring"
	}
	saved, err := rt.repo.saveVaultKey(ctx, rec)
	if err != nil {
		return VaultKeyView{}, err
	}
	if notify {
		rt.notifyUpdated()
	}
	return toVaultKeyView(saved), nil
}

func (rt *Runtime) ProbeAllVaultKeys(ctx context.Context) (int, int, error) {
	keys, err := rt.repo.listVaultKeys(ctx)
	if err != nil {
		return 0, 0, err
	}
	if len(keys) == 0 {
		return 0, 0, nil
	}
	workers := 4
	if len(keys) < workers {
		workers = len(keys)
	}
	runCtx, finish := rt.tasks.Register(ctx, TaskProbeAllVaultKeys)
	defer finish()
	jobs := make(chan string, len(keys))
	for _, k := range keys {
		jobs <- k.ID
	}
	close(jobs)

	var healthy atomic.Int64
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func() {
			defer wg.Done()
			for id := range jobs {
				if runCtx.Err() != nil {
					return
				}
				v, _ := rt.probeVaultKeyInternal(runCtx, id, false)
				if v.Status == "healthy" || v.Status == "expiring" {
					healthy.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	rt.notifyUpdated()
	return len(keys), int(healthy.Load()), nil
}

// BuildVaultSnippet 按显式格式生成接入片段（仅在用户主动点击复制时解密一次）。
func (rt *Runtime) BuildVaultSnippet(ctx context.Context, id string, format string) (string, error) {
	rec, ok, err := rt.repo.getVaultKey(ctx, strings.TrimSpace(id))
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("未找到目标 API Key 记录")
	}
	apiKey, err := openString(rt.vault, rec.KeySealed)
	if err != nil {
		return "", fmt.Errorf("解密 API Key 失败: %w", err)
	}
	model := "gpt-4o-mini"
	if len(rec.FreeModels) > 0 && strings.TrimSpace(rec.FreeModels[0]) != "" {
		model = rec.FreeModels[0]
	}

	switch strings.ToLower(strings.TrimSpace(format)) {
	case "raw_key":
		return apiKey, nil
	case "env":
		if rec.APIStyle == "anthropic" {
			return fmt.Sprintf("ANTHROPIC_BASE_URL=%s\nANTHROPIC_API_KEY=%s\nANTHROPIC_MODEL=%s", rec.BaseURL, apiKey, model), nil
		}
		return fmt.Sprintf("OPENAI_BASE_URL=%s\nOPENAI_API_KEY=%s\nOPENAI_MODEL=%s", rec.BaseURL, apiKey, model), nil
	case "claude_code":
		return fmt.Sprintf(`export ANTHROPIC_BASE_URL="%s"`+"\n"+`export ANTHROPIC_AUTH_TOKEN="%s"`+"\n"+`export ANTHROPIC_MODEL="%s"`, rec.BaseURL, apiKey, model), nil
	case "curl":
		return fmt.Sprintf(`curl -sS "%s/chat/completions" -H "Authorization: Bearer %s" -H "Content-Type: application/json" -d '{"model":"%s","messages":[{"role":"user","content":"ping"}]}'`, rec.BaseURL, apiKey, model), nil
	default:
		return fmt.Sprintf("Base URL: %s\nAPI Key: %s\nModel: %s", rec.BaseURL, apiKey, model), nil
	}
}

func resolveVaultProbeURL(rec VaultKeyRecord) string {
	if strings.TrimSpace(rec.ProbeURL) != "" {
		return strings.TrimSpace(rec.ProbeURL)
	}
	base := strings.TrimRight(rec.BaseURL, "/")
	low := strings.ToLower(base)
	if strings.Contains(low, "openrouter.ai") {
		return "https://openrouter.ai/api/v1/auth/key"
	}
	if rec.APIStyle == "gemini" {
		if strings.HasSuffix(low, "/v1beta") || strings.HasSuffix(low, "/v1") {
			return base + "/models"
		}
		return base + "/v1beta/models"
	}
	if strings.HasSuffix(low, "/v1") {
		return base + "/models"
	}
	return base + "/v1/models"
}

func toVaultKeyView(k VaultKeyRecord) VaultKeyView {
	nowMs := time.Now().UnixMilli()
	expSoon := k.ExpiresAt > nowMs && k.ExpiresAt-nowMs <= int64(7*24*time.Hour/time.Millisecond)
	status := k.Status
	if k.ExpiresAt > 0 && k.ExpiresAt <= nowMs {
		status = "expired"
	} else if expSoon && status == "healthy" {
		status = "expiring"
	}
	models := k.FreeModels
	if models == nil {
		models = []string{}
	}
	return VaultKeyView{
		ID:              k.ID,
		Name:            k.Name,
		Provider:        k.Provider,
		APIStyle:        k.APIStyle,
		BaseURL:         k.BaseURL,
		KeyMask:         k.KeyMask,
		HasKey:          strings.TrimSpace(k.KeySealed) != "",
		FreeModels:      models,
		DailyLimitText:  k.DailyLimitText,
		ExpiresAt:       k.ExpiresAt,
		ExpiringSoon:    expSoon,
		ProxyID:         k.ProxyID,
		LinkedOfferID:   k.LinkedOfferID,
		ProbeURL:        k.ProbeURL,
		Status:          status,
		LastProbeAt:     k.LastProbeAt,
		LastLatencyMs:   k.LastLatencyMs,
		LastBalanceText: k.LastBalanceText,
		LastModelsCount: k.LastModelsCount,
		LastError:       k.LastError,
		Notes:           k.Notes,
		CreatedAt:       k.CreatedAt,
		UpdatedAt:       k.UpdatedAt,
	}
}

func cleanStringSlice(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, s := range in {
		c := strings.TrimSpace(s)
		if c == "" {
			continue
		}
		if _, dup := seen[c]; dup {
			continue
		}
		seen[c] = struct{}{}
		out = append(out, c)
	}
	return out
}

func pickRepresentativeModels(arr []any, field string, limit int) []string {
	freeList := make([]string, 0, limit)
	others := make([]string, 0, limit)
	seen := make(map[string]struct{}, len(arr))
	for _, item := range arr {
		obj, ok := item.(map[string]any)
		if !ok {
			continue
		}
		id, _ := obj[field].(string)
		id = strings.TrimSpace(strings.TrimPrefix(id, "models/"))
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		if strings.Contains(strings.ToLower(id), "free") {
			if len(freeList) < limit {
				freeList = append(freeList, id)
			}
		} else if len(others) < limit {
			others = append(others, id)
		}
	}
	out := append(freeList, others...)
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}
