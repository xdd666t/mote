package usage

import (
	"math"
	"regexp"
	"strings"

	"mote/backend/internal/feature/aihub/model"
)

const (
	openaiPricingURL    = "https://openai.com/api/pricing/"
	anthropicPricingURL = "https://www.anthropic.com/pricing"
	multiPricingDate    = "2026-12-01"
)

var (
	reProviderPrefix = regexp.MustCompile(`^(?i)(openai|anthropic|google|deepseek|qwen|alibaba|zhipu|moonshot|minimax|bytedance|tencent|cursor|trae|qoder)/`)
	reDateSuffix     = regexp.MustCompile(`-(?:20\d{2}[-]?\d{2}[-]?\d{2}|\d{8})$`)
	reVersionDotAll  = regexp.MustCompile(`(\d+)\.(\d+)`)
)

func defaultMultiPlatformPricingRates() []model.AGPricingRate {
	return []model.AGPricingRate{
		// OpenAI / Codex
		{Model: "gpt-5.4", Input: 2.50, Cache: 0.25, Output: 15.00, Source: openaiPricingURL, VerifiedAt: multiPricingDate},
		{Model: "gpt-5.3-codex", Input: 2.00, Cache: 0.20, Output: 12.00, Source: openaiPricingURL, VerifiedAt: multiPricingDate},
		{Model: "gpt-5.2-codex", Input: 1.75, Cache: 0.175, Output: 14.00, Source: openaiPricingURL, VerifiedAt: multiPricingDate},
		{Model: "gpt-5.1-codex", Input: 1.50, Cache: 0.15, Output: 10.00, Source: openaiPricingURL, VerifiedAt: multiPricingDate},
		{Model: "gpt-5-codex", Input: 1.25, Cache: 0.125, Output: 10.00, Source: openaiPricingURL, VerifiedAt: multiPricingDate},
		{Model: "gpt-5", Input: 1.25, Cache: 0.125, Output: 10.00, Source: openaiPricingURL, VerifiedAt: multiPricingDate},
		{Model: "gpt-5-mini", Input: 0.25, Cache: 0.025, Output: 2.00, Source: openaiPricingURL, VerifiedAt: multiPricingDate},
		{Model: "gpt-5-nano", Input: 0.05, Cache: 0.005, Output: 0.40, Source: openaiPricingURL, VerifiedAt: multiPricingDate},
		{Model: "codex-mini-latest", Input: 1.50, Cache: 0.375, Output: 6.00, Source: openaiPricingURL, VerifiedAt: multiPricingDate},
		{Model: "o3", Input: 2.00, Cache: 0.50, Output: 8.00, Source: openaiPricingURL, VerifiedAt: multiPricingDate},
		{Model: "o4-mini", Input: 1.10, Cache: 0.275, Output: 4.40, Source: openaiPricingURL, VerifiedAt: multiPricingDate},
		{Model: "gpt-4.1", Input: 2.00, Cache: 0.50, Output: 8.00, Source: openaiPricingURL, VerifiedAt: multiPricingDate},
		{Model: "gpt-4.1-mini", Input: 0.40, Cache: 0.10, Output: 1.60, Source: openaiPricingURL, VerifiedAt: multiPricingDate},
		{Model: "gpt-4o", Input: 2.50, Cache: 1.25, Output: 10.00, Source: openaiPricingURL, VerifiedAt: multiPricingDate},

		// Anthropic Claude (Cursor / Trae / Qoder / WorkBuddy 共用)
		{Model: "claude-opus-4-6", Input: 5.00, Cache: 0.50, Output: 25.00, CacheWrite: 6.25, CacheWriteTTL: "5m", Source: anthropicPricingURL, VerifiedAt: multiPricingDate},
		{Model: "claude-sonnet-4-6", Input: 3.00, Cache: 0.30, Output: 15.00, CacheWrite: 3.75, CacheWriteTTL: "5m", Source: anthropicPricingURL, VerifiedAt: multiPricingDate},
		{Model: "claude-opus-4-5", Input: 5.00, Cache: 0.50, Output: 25.00, CacheWrite: 6.25, CacheWriteTTL: "5m", Source: anthropicPricingURL, VerifiedAt: multiPricingDate},
		{Model: "claude-sonnet-4-5", Input: 3.00, Cache: 0.30, Output: 15.00, CacheWrite: 3.75, CacheWriteTTL: "5m", Source: anthropicPricingURL, VerifiedAt: multiPricingDate},
		{Model: "claude-opus-4", Input: 15.00, Cache: 1.50, Output: 75.00, CacheWrite: 18.75, CacheWriteTTL: "5m", Source: anthropicPricingURL, VerifiedAt: multiPricingDate},
		{Model: "claude-sonnet-4", Input: 3.00, Cache: 0.30, Output: 15.00, CacheWrite: 3.75, CacheWriteTTL: "5m", Source: anthropicPricingURL, VerifiedAt: multiPricingDate},
		{Model: "claude-haiku-4-5", Input: 1.00, Cache: 0.10, Output: 5.00, CacheWrite: 1.25, CacheWriteTTL: "5m", Source: anthropicPricingURL, VerifiedAt: multiPricingDate},
		{Model: "claude-3-7-sonnet", Input: 3.00, Cache: 0.30, Output: 15.00, Source: anthropicPricingURL, VerifiedAt: multiPricingDate},
		{Model: "claude-3-5-sonnet", Input: 3.00, Cache: 0.30, Output: 15.00, Source: anthropicPricingURL, VerifiedAt: multiPricingDate},

		// Google Gemini (Cursor / Trae 等三方端)
		{Model: "gemini-2.5-pro", Input: 1.25, Cache: 0.31, Output: 10.00, Source: agOfficialPricingURL, VerifiedAt: multiPricingDate},
		{Model: "gemini-2.5-flash", Input: 0.30, Cache: 0.075, Output: 2.50, Source: agOfficialPricingURL, VerifiedAt: multiPricingDate},

		// 国产编码模型 (Trae CN / Qoder / WorkBuddy)
		{Model: "deepseek-v4", Input: 0.40, Cache: 0.04, Output: 1.60, Source: "reference", VerifiedAt: multiPricingDate},
		{Model: "deepseek-v3", Input: 0.28, Cache: 0.028, Output: 0.42, Source: "reference", VerifiedAt: multiPricingDate},
		{Model: "deepseek-r1", Input: 0.55, Cache: 0.14, Output: 2.19, Source: "reference", VerifiedAt: multiPricingDate},
		{Model: "deepseek-chat", Input: 0.28, Cache: 0.028, Output: 0.42, Source: "reference", VerifiedAt: multiPricingDate},
		{Model: "deepseek-reasoner", Input: 0.55, Cache: 0.14, Output: 2.19, Source: "reference", VerifiedAt: multiPricingDate},
		{Model: "qwen3-coder", Input: 0.30, Cache: 0.06, Output: 1.20, Source: "reference", VerifiedAt: multiPricingDate},
		{Model: "qwen3-max", Input: 0.80, Cache: 0.16, Output: 3.20, Source: "reference", VerifiedAt: multiPricingDate},
		{Model: "qwen-max", Input: 0.80, Cache: 0.16, Output: 3.20, Source: "reference", VerifiedAt: multiPricingDate},
		{Model: "qwen-plus", Input: 0.25, Cache: 0.05, Output: 0.75, Source: "reference", VerifiedAt: multiPricingDate},
		{Model: "glm-5", Input: 0.60, Cache: 0.12, Output: 2.40, Source: "reference", VerifiedAt: multiPricingDate},
		{Model: "glm-4.7", Input: 0.40, Cache: 0.08, Output: 1.60, Source: "reference", VerifiedAt: multiPricingDate},
		{Model: "glm-4.5", Input: 0.35, Cache: 0.07, Output: 1.40, Source: "reference", VerifiedAt: multiPricingDate},
		{Model: "kimi-k2", Input: 0.60, Cache: 0.15, Output: 2.50, Source: "reference", VerifiedAt: multiPricingDate},
		{Model: "minimax-m2", Input: 0.30, Cache: 0.03, Output: 1.20, Source: "reference", VerifiedAt: multiPricingDate},
		{Model: "doubao-seed-code", Input: 0.30, Cache: 0.06, Output: 1.20, Source: "reference", VerifiedAt: multiPricingDate},
		{Model: "hunyuan-t1", Input: 0.35, Cache: 0.07, Output: 1.40, Source: "reference", VerifiedAt: multiPricingDate},
		{Model: "hunyuan-turbos", Input: 0.25, Cache: 0.05, Output: 0.90, Source: "reference", VerifiedAt: multiPricingDate},
		// Auto 路由模型加权估算兜底
		{Model: "auto", Input: 1.50, Cache: 0.15, Output: 7.50, Source: "weighted-estimate", VerifiedAt: multiPricingDate},
	}
}

func platformPricingRatesFor(platformID string, agRates []model.AGPricingRate) []model.AGPricingRate {
	if platformID == model.PlatformAntigravity {
		return agRates
	}
	all := defaultMultiPlatformPricingRates()
	var filtered []model.AGPricingRate
	for _, r := range all {
		m := r.Model
		switch platformID {
		case model.PlatformCodex:
			if strings.HasPrefix(m, "gpt-") || strings.HasPrefix(m, "codex-") || m == "o3" || m == "o4-mini" {
				filtered = append(filtered, r)
			}
		case model.PlatformCursor:
			if strings.HasPrefix(m, "claude-") || strings.HasPrefix(m, "gpt-") || strings.HasPrefix(m, "gemini-") || m == "o3" || m == "o4-mini" || m == "auto" {
				filtered = append(filtered, r)
			}
		default:
			filtered = append(filtered, r)
		}
	}
	// 附带 Antigravity 同步下来的最新 Gemini/Claude 定价（若不重复）
	seen := make(map[string]struct{}, len(filtered))
	for _, r := range filtered {
		seen[r.Model] = struct{}{}
	}
	if platformID != model.PlatformCodex {
		for _, r := range agRates {
			if _, ok := seen[r.Model]; !ok {
				filtered = append(filtered, r)
				seen[r.Model] = struct{}{}
			}
		}
	}
	return filtered
}

// platformModelIdentity 归一化跨平台模型名（用于按模型聚合与下钻筛选）。
func platformModelIdentity(platformID, raw string) string {
	if platformID == model.PlatformAntigravity {
		return agModelIdentity(raw)
	}
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = reProviderPrefix.ReplaceAllString(s, "")
	s = reParenStrip.ReplaceAllString(s, "")
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.ReplaceAll(s, "_", "-")
	s = reMultiSpace.ReplaceAllString(s, "-")
	s = reTrailingEffort.ReplaceAllString(s, "")
	s = reDateSuffix.ReplaceAllString(s, "")
	s = strings.TrimSuffix(s, "-thinking")
	s = strings.TrimSuffix(s, "-max")
	s = strings.TrimSuffix(s, "-latest")
	if strings.HasPrefix(s, "claude-") {
		s = reClaudeVerDot.ReplaceAllString(s, "$1-$2")
		// 兼容 Cursor / Trae 常见写法 claude-4.5-sonnet -> claude-sonnet-4-5
		s = normalizeClaudeAltOrder(s)
	}
	return s
}

func normalizeClaudeAltOrder(s string) string {
	parts := strings.Split(s, "-")
	// claude-4-5-sonnet -> claude-sonnet-4-5
	if len(parts) == 4 && parts[0] == "claude" && isDigits(parts[1]) && isDigits(parts[2]) && (parts[3] == "sonnet" || parts[3] == "opus" || parts[3] == "haiku") {
		return "claude-" + parts[3] + "-" + parts[1] + "-" + parts[2]
	}
	// claude-4.5-sonnet -> parts: claude, 4.5, sonnet
	if len(parts) == 3 && parts[0] == "claude" && strings.Contains(parts[1], ".") && (parts[2] == "sonnet" || parts[2] == "opus" || parts[2] == "haiku") {
		return "claude-" + parts[2] + "-" + strings.ReplaceAll(parts[1], ".", "-")
	}
	return s
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

func resolvePlatformRate(platformID string, ev model.AGUsageEvent, rates []model.AGPricingRate, pricingMode string) (agResolvedRate, bool) {
	if platformID == model.PlatformAntigravity {
		return resolveAGActiveRate(ev, rates, pricingMode)
	}
	key := platformModelIdentity(platformID, ev.Model)
	if key == "" || len(rates) == 0 {
		return agResolvedRate{}, false
	}
	candidates := []string{key}
	// 兼容版本号小数点与连字符互转（如 gpt-5-3-codex <-> gpt-5.3-codex, glm-4-7 <-> glm-4.7）
	if strings.Contains(key, ".") {
		candidates = append(candidates, strings.ReplaceAll(key, ".", "-"))
	} else if !strings.HasPrefix(key, "claude-") {
		// 如 gpt-5-2-codex -> gpt-5.2-codex
		parts := strings.Split(key, "-")
		if len(parts) >= 3 && isDigits(parts[1]) && isDigits(parts[2]) {
			dot := parts[0] + "-" + parts[1] + "." + parts[2]
			if len(parts) > 3 {
				dot += "-" + strings.Join(parts[3:], "-")
			}
			candidates = append(candidates, dot)
		}
	}

	var matched *model.AGPricingRate
	for _, cand := range candidates {
		for i := range rates {
			if rates[i].Model == cand {
				matched = &rates[i]
				break
			}
		}
		if matched != nil {
			break
		}
	}
	if matched == nil {
		// 最长前缀匹配（如 gpt-5.3-codex-spark -> gpt-5.3-codex）
		for _, cand := range candidates {
			for i := range rates {
				rm := rates[i].Model
				if rm == "auto" {
					continue
				}
				if strings.HasPrefix(cand, rm+"-") || strings.HasPrefix(cand, rm) && len(rm) >= 5 {
					if matched == nil || len(rm) > len(matched.Model) {
						matched = &rates[i]
					}
				}
			}
		}
	}
	if matched == nil {
		// 显式 auto / default / unknown 路由走 auto 参考价
		if key == "auto" || strings.HasPrefix(key, "auto-") || key == "default" || key == "composer" || key == "cursor-small" {
			for i := range rates {
				if rates[i].Model == "auto" {
					matched = &rates[i]
					break
				}
			}
		}
	}
	if matched == nil {
		return agResolvedRate{}, false
	}
	return agResolvedRate{Input: matched.Input, Cache: matched.Cache, Output: matched.Output}, true
}

func estimatePlatformEventCost(platformID string, ev model.AGUsageEvent, rates []model.AGPricingRate, pricingMode string) (float64, bool) {
	if ev.CostUsd != nil && !math.IsNaN(*ev.CostUsd) && !math.IsInf(*ev.CostUsd, 0) && *ev.CostUsd > 0 {
		return *ev.CostUsd, true
	}
	rate, ok := resolvePlatformRate(platformID, ev, rates, pricingMode)
	if !ok {
		return 0, false
	}
	cost := (float64(ev.InputTokens)*rate.Input + float64(ev.CacheReadTokens)*rate.Cache + float64(ev.OutputTokens)*rate.Output) / 1e6
	if math.IsNaN(cost) || math.IsInf(cost, 0) || cost < 0 {
		return 0, false
	}
	return cost, true
}

func estimatePlatformCacheSavings(platformID string, events []model.AGUsageEvent, rates []model.AGPricingRate, pricingMode string) float64 {
	var total float64
	for _, ev := range events {
		if ev.CacheReadTokens <= 0 {
			continue
		}
		rate, ok := resolvePlatformRate(platformID, ev, rates, pricingMode)
		if !ok {
			continue
		}
		if delta := rate.Input - rate.Cache; delta > 0 {
			total += float64(ev.CacheReadTokens) * delta / 1e6
		}
	}
	return total
}

// suppress unused regexp warning if not called elsewhere
var _ = reVersionDotAll
