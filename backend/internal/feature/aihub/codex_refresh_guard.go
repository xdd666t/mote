package aihub

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

type codexAuthErrorClass string

const (
	codexAuthErrTransient codexAuthErrorClass = "transient"
	codexAuthErrReused    codexAuthErrorClass = "reused"
	codexAuthErrRevoked   codexAuthErrorClass = "revoked"
)

// classifyCodexAuthError 精确区分终态撤销（token_revoked/invalidated）、Refresh Token 碰撞（refresh_token_reused）
// 与瞬态代理/网络 401，防止单次代理抖动误把健康账号锁死为 RequiresReauth。
func classifyCodexAuthError(errCode, errMsg string) (class codexAuthErrorClass, requiresReauth bool, tokenRevoked bool, friendlyMsg string) {
	lower := strings.ToLower(strings.TrimSpace(errCode + " " + errMsg))
	if strings.Contains(lower, "refresh_token_reused") {
		return codexAuthErrReused, true, true, "检测到官方客户端已轮换该账号的 refresh_token（refresh_token_reused），请从本机重新导入或重新 OAuth 登录"
	}
	for _, needle := range []string{
		"token_revoked",
		"token_invalidated",
		"account_suspended",
		"account_deactivated",
		"refresh_token_expired",
		"invalid_grant",
		"invalid_refresh_token",
		"invalid_client",
	} {
		if strings.Contains(lower, needle) {
			return codexAuthErrRevoked, true, true, "Codex 授权已被服务端撤销或失效（" + needle + "），已自动暂停后台刷新，请重新 OAuth 登录"
		}
	}
	return codexAuthErrTransient, false, false, errMsg
}

// validateCodexSwitchPreconditions 切号前硬拦截受限/已撤销/需重授权的 OAuth 账号，避免先杀掉客户端再写入坏凭据。
func validateCodexSwitchPreconditions(acc storedCodexAccount) error {
	if acc.AuthMode == "apikey" {
		return nil
	}
	if acc.DeviceRestricted {
		return errors.New("该 Codex 账号已触发设备限制（Device limit reached），已拦截切号以保护账号安全")
	}
	if acc.TokenRevoked {
		return errors.New("该 Codex 账号的授权已被撤销或失效，请先重新登录或从本机重新导入后再切换")
	}
	if acc.RequiresReauth {
		return errors.New("该 Codex 账号需要重新授权，请先重新登录后再切换")
	}
	return nil
}

// fetchCodexSubscriptionFallback 当 accounts/check 缺失套餐或到期日时，按需调用 /backend-api/subscriptions 兜底补全。
func (r *Runtime) fetchCodexSubscriptionFallback(ctx context.Context, accessToken, chatgptAccountID string) codexAccountCheckMeta {
	subURL := strings.TrimSpace(r.codexSubscriptionsURL)
	if subURL == "" || strings.TrimSpace(accessToken) == "" {
		return codexAccountCheckMeta{}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, subURL, nil)
	if err != nil {
		return codexAccountCheckMeta{}
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	r.applyCodexAuthIdentityHeaders(req)
	if strings.TrimSpace(chatgptAccountID) != "" {
		req.Header.Set("ChatGPT-Account-Id", strings.TrimSpace(chatgptAccountID))
	}
	resp, err := r.httpClient.Do(req)
	if err != nil {
		return codexAccountCheckMeta{}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return codexAccountCheckMeta{}
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		return codexAccountCheckMeta{}
	}
	var meta codexAccountCheckMeta
	meta.PlanType = firstString(doc, "plan_type", "subscription_plan")
	meta.SubscriptionActiveUntil = firstString(doc, "active_until", "expires_at", "current_period_end")
	if meta.PlanType == "" || meta.SubscriptionActiveUntil == "" {
		if items, ok := doc["subscriptions"].([]any); ok {
			for _, it := range items {
				if m, ok := it.(map[string]any); ok {
					if meta.PlanType == "" {
						meta.PlanType = firstString(m, "plan_type", "subscription_plan")
					}
					if meta.SubscriptionActiveUntil == "" {
						meta.SubscriptionActiveUntil = firstString(m, "active_until", "expires_at", "current_period_end")
					}
					if meta.PlanType != "" && meta.SubscriptionActiveUntil != "" {
						break
					}
				}
			}
		}
	}
	return meta
}
