package aihub

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type probeOutcome struct {
	BalanceAmount   float64
	BalanceCurrency string
	BalanceTotal    float64
	Quota5hPct      float64
	HasWindowPct    bool
	Message         string
}

// probeProviderQuota 根据渠道类型真实查询官方余额/额度接口（零伪造，不支持自动查余额的订阅渠道清晰返回提示）。
func (r *Runtime) probeProviderQuota(ctx context.Context, acc AccountProfile, plainKey string) (probeOutcome, error) {
	if strings.TrimSpace(plainKey) == "" {
		return probeOutcome{}, fmt.Errorf("未填写 API Key，无法自动查询接口余额（订阅窗口额度可手动校准）")
	}

	client := &http.Client{Timeout: 10 * time.Second}
	prov := strings.ToLower(strings.TrimSpace(acc.Provider))
	base := strings.TrimRight(strings.TrimSpace(acc.BaseURL), "/")

	switch {
	case prov == "openrouter" || strings.Contains(base, "openrouter.ai"):
		return probeOpenRouter(ctx, client, plainKey)
	case prov == "deepseek" || strings.Contains(base, "deepseek.com"):
		return probeDeepSeek(ctx, client, plainKey)
	case strings.Contains(base, "moonshot.cn"):
		return probeMoonshot(ctx, client, base, plainKey)
	case strings.Contains(base, "siliconflow"):
		return probeSiliconFlow(ctx, client, base, plainKey)
	default:
		// 先尝试 OneAPI / NewAPI / Veloera 兼容余额接口，再回退 /models 连通与模型清单发现
		if base != "" && prov != "anthropic" && prov != "google" {
			if out, ok := probeOneAPIBilling(ctx, client, base, plainKey); ok {
				return out, nil
			}
		}
		return probeConnectivity(ctx, client, prov, base, plainKey)
	}
}

func probeOpenRouter(ctx context.Context, client *http.Client, apiKey string) (probeOutcome, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://openrouter.ai/api/v1/credits", nil)
	if err != nil {
		return probeOutcome{}, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	resp, err := client.Do(req)
	if err != nil {
		return probeOutcome{}, fmt.Errorf("连接 OpenRouter 失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return probeOutcome{}, fmt.Errorf("OpenRouter 返回 HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Data struct {
			TotalCredits float64 `json:"total_credits"`
			TotalUsage   float64 `json:"total_usage"`
		} `json:"data"`
	}
	if err = json.Unmarshal(body, &payload); err != nil {
		return probeOutcome{}, err
	}
	remaining := payload.Data.TotalCredits - payload.Data.TotalUsage
	if remaining < 0 {
		remaining = 0
	}
	pct := 100.0
	if payload.Data.TotalCredits > 0 {
		pct = clampPct(remaining / payload.Data.TotalCredits * 100.0)
	}
	return probeOutcome{
		BalanceAmount:   remaining,
		BalanceCurrency: "USD",
		BalanceTotal:    payload.Data.TotalCredits,
		Quota5hPct:      pct,
		HasWindowPct:    true,
		Message:         fmt.Sprintf("已同步 OpenRouter 实时余额 ($%.2f / $%.2f)", remaining, payload.Data.TotalCredits),
	}, nil
}

func probeDeepSeek(ctx context.Context, client *http.Client, apiKey string) (probeOutcome, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.deepseek.com/user/balance", nil)
	if err != nil {
		return probeOutcome{}, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return probeOutcome{}, fmt.Errorf("连接 DeepSeek 失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return probeOutcome{}, fmt.Errorf("DeepSeek 返回 HTTP %d", resp.StatusCode)
	}
	var payload struct {
		BalanceInfos []struct {
			Currency     string `json:"currency"`
			TotalBalance string `json:"total_balance"`
		} `json:"balance_infos"`
	}
	if err = json.Unmarshal(body, &payload); err != nil || len(payload.BalanceInfos) == 0 {
		return probeOutcome{}, fmt.Errorf("解析 DeepSeek 余额响应失败")
	}
	info := payload.BalanceInfos[0]
	val, _ := strconv.ParseFloat(info.TotalBalance, 64)
	cur := info.Currency
	if cur == "" {
		cur = "CNY"
	}
	return probeOutcome{
		BalanceAmount:   val,
		BalanceCurrency: cur,
		Message:         fmt.Sprintf("已同步 DeepSeek 实时余额 (%.2f %s)", val, cur),
	}, nil
}

func probeMoonshot(ctx context.Context, client *http.Client, base, apiKey string) (probeOutcome, error) {
	endpoint := strings.TrimSuffix(base, "/v1") + "/v1/users/me/balance"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return probeOutcome{}, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	resp, err := client.Do(req)
	if err != nil {
		return probeOutcome{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return probeOutcome{}, fmt.Errorf("Moonshot 返回 HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Data struct {
			AvailableBalance float64 `json:"available_balance"`
		} `json:"data"`
	}
	if err = json.Unmarshal(body, &payload); err != nil {
		return probeOutcome{}, err
	}
	return probeOutcome{
		BalanceAmount:   payload.Data.AvailableBalance,
		BalanceCurrency: "CNY",
		Message:         fmt.Sprintf("已同步 Moonshot 实时余额 (¥%.2f)", payload.Data.AvailableBalance),
	}, nil
}

func probeSiliconFlow(ctx context.Context, client *http.Client, base, apiKey string) (probeOutcome, error) {
	endpoint := strings.TrimSuffix(base, "/v1") + "/v1/user/info"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return probeOutcome{}, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	resp, err := client.Do(req)
	if err != nil {
		return probeOutcome{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return probeOutcome{}, fmt.Errorf("SiliconFlow 返回 HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Data struct {
			TotalBalance string `json:"totalBalance"`
		} `json:"data"`
	}
	if err = json.Unmarshal(body, &payload); err != nil {
		return probeOutcome{}, err
	}
	val, _ := strconv.ParseFloat(payload.Data.TotalBalance, 64)
	return probeOutcome{
		BalanceAmount:   val,
		BalanceCurrency: "CNY",
		Message:         fmt.Sprintf("已同步 SiliconFlow 实时余额 (¥%.2f)", val),
	}, nil
}

func probeConnectivity(ctx context.Context, client *http.Client, prov, base, apiKey string) (probeOutcome, error) {
	if base == "" {
		switch prov {
		case "anthropic":
			base = "https://api.anthropic.com"
		case "google":
			base = "https://generativelanguage.googleapis.com/v1beta/openai"
		default:
			base = "https://api.openai.com/v1"
		}
	}
	targetURL := strings.TrimRight(base, "/") + "/models"
	if prov == "anthropic" && !strings.HasSuffix(base, "/v1") {
		targetURL = strings.TrimRight(base, "/") + "/v1/models"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return probeOutcome{}, err
	}
	if prov == "anthropic" {
		req.Header.Set("x-api-key", apiKey)
		req.Header.Set("anthropic-version", "2023-06-01")
	} else {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	t0 := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return probeOutcome{}, fmt.Errorf("端点连通测试失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return probeOutcome{}, fmt.Errorf("密钥鉴权失败 (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		return probeOutcome{}, fmt.Errorf("上游返回异常状态 HTTP %d", resp.StatusCode)
	}
	modelHint := ""
	var modelsResp struct {
		Data []any `json:"data"`
	}
	if json.Unmarshal(body, &modelsResp) == nil && len(modelsResp.Data) > 0 {
		modelHint = fmt.Sprintf(" · 发现 %d 个可用模型", len(modelsResp.Data))
	}
	return probeOutcome{
		Message: fmt.Sprintf("密钥有效%s · 延迟 %d ms", modelHint, time.Since(t0).Milliseconds()),
	}, nil
}

func probeOneAPIBilling(ctx context.Context, client *http.Client, base, apiKey string) (probeOutcome, bool) {
	root := strings.TrimSuffix(strings.TrimRight(base, "/"), "/v1")
	subReq, err := http.NewRequestWithContext(ctx, http.MethodGet, root+"/v1/dashboard/billing/subscription", nil)
	if err != nil {
		return probeOutcome{}, false
	}
	subReq.Header.Set("Authorization", "Bearer "+apiKey)
	subResp, err := client.Do(subReq)
	if err != nil {
		return probeOutcome{}, false
	}
	defer subResp.Body.Close()
	if subResp.StatusCode < 200 || subResp.StatusCode >= 300 {
		return probeOutcome{}, false
	}
	subBody, _ := io.ReadAll(io.LimitReader(subResp.Body, 32*1024))
	var sub struct {
		HardLimitUSD float64 `json:"hard_limit_usd"`
	}
	if json.Unmarshal(subBody, &sub) != nil || sub.HardLimitUSD <= 0 {
		return probeOutcome{}, false
	}

	now := time.Now()
	usageURL := fmt.Sprintf("%s/v1/dashboard/billing/usage?start_date=%s&end_date=%s",
		root, now.AddDate(0, 0, -90).Format("2006-01-02"), now.AddDate(0, 0, 1).Format("2006-01-02"))
	uReq, err := http.NewRequestWithContext(ctx, http.MethodGet, usageURL, nil)
	if err != nil {
		return probeOutcome{}, false
	}
	uReq.Header.Set("Authorization", "Bearer "+apiKey)
	uResp, err := client.Do(uReq)
	var usedUSD float64
	if err == nil {
		defer uResp.Body.Close()
		uBody, _ := io.ReadAll(io.LimitReader(uResp.Body, 32*1024))
		var u struct {
			TotalUsage float64 `json:"total_usage"` // cents
		}
		if json.Unmarshal(uBody, &u) == nil {
			usedUSD = u.TotalUsage / 100.0
		}
	}
	rem := sub.HardLimitUSD - usedUSD
	if rem < 0 {
		rem = 0
	}
	pct := clampPct(rem / sub.HardLimitUSD * 100.0)
	return probeOutcome{
		BalanceAmount:   rem,
		BalanceCurrency: "USD",
		BalanceTotal:    sub.HardLimitUSD,
		Quota5hPct:      pct,
		HasWindowPct:    true,
		Message:         fmt.Sprintf("已同步中转站实时余额 ($%.2f / $%.2f)", rem, sub.HardLimitUSD),
	}, true
}
