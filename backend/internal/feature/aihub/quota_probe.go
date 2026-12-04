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
		// 兼容 OpenAI / OneAPI / NewAPI / 自定义中转站：尝试探测 /v1/models 验证密钥连通性与延迟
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
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 16*1024))
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return probeOutcome{}, fmt.Errorf("密钥鉴权失败 (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		return probeOutcome{}, fmt.Errorf("上游返回异常状态 HTTP %d", resp.StatusCode)
	}
	return probeOutcome{
		Message: fmt.Sprintf("密钥有效 · 延迟 %d ms", time.Since(t0).Milliseconds()),
	}, nil
}
