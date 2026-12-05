package aihub

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
)

func isTraeCreditsBilling(raw map[string]any) bool {
	for _, root := range collectTraeUsageRoots(raw) {
		if b, ok := root["is_credits_billing"].(bool); ok && b {
			return true
		}
	}
	return false
}

func collectTraeUsageRoots(raw map[string]any) []map[string]any {
	if raw == nil {
		return nil
	}
	out := []map[string]any{raw}
	for _, k := range []string{"data", "Result", "result", "payload", "user_current_entitlement_list", "ide_user_ent_usage"} {
		if m, ok := raw[k].(map[string]any); ok && m != nil {
			out = append(out, m)
		}
	}
	return out
}

func extractTraePacks(raw map[string]any) []map[string]any {
	for _, root := range collectTraeUsageRoots(raw) {
		arr, ok := root["user_entitlement_pack_list"].([]any)
		if !ok {
			continue
		}
		out := make([]map[string]any, 0, len(arr))
		for _, it := range arr {
			if m, ok := it.(map[string]any); ok && m != nil {
				out = append(out, m)
			}
		}
		return out
	}
	return nil
}

func traePackProductType(pack map[string]any) int {
	if base, ok := pack["entitlement_base_info"].(map[string]any); ok {
		if v, ok := anyFloat(base["product_type"]); ok {
			return int(v)
		}
	}
	if v, ok := anyFloat(pack["product_type"]); ok {
		return int(v)
	}
	return -1
}

func traePackQuotaObj(pack map[string]any) map[string]any {
	base, _ := pack["entitlement_base_info"].(map[string]any)
	if base == nil {
		return nil
	}
	if q, ok := base["quota"].(map[string]any); ok {
		return q
	}
	if pe, ok := base["product_extra"].(map[string]any); ok {
		if se, ok := pe["subscription_extra"].(map[string]any); ok {
			if q, ok := se["quota"].(map[string]any); ok {
				return q
			}
		}
		if pkg, ok := pe["package_extra"].(map[string]any); ok {
			if q, ok := pkg["quota"].(map[string]any); ok {
				return q
			}
		}
	}
	return nil
}

func traeIdentityFromProductType(pt int) string {
	switch pt {
	case 100:
		return "CNExpress"
	case 6:
		return "Ultra"
	case 4, 5:
		return "Pro+"
	case 1, 9:
		return "Pro"
	case 8:
		return "Lite"
	case 0:
		return "Free"
	default:
		return ""
	}
}

// parseTraeQuota 完整实现 cockpit-tools 三模型（credits / fast_request / usd）额度聚合解析。
func parseTraeQuota(variant string, usageRaw, entRaw, serverRaw map[string]any, fallbackPlan string, fallbackReset int64) *TraeQuota {
	isCN := isTraeCNVariant(variant)
	now := time.Now().UnixMilli()
	q := &TraeQuota{
		PlanLabel:  nonEmptyOr(fallbackPlan, "UNKNOWN"),
		UsageModel: "usd",
		ResetAt:    fallbackReset,
		UpdatedAt:  now,
	}
	if isCN {
		q.UsageModel = "unknown"
	}
	if entRaw != nil {
		if p := extractTraeNestedString(entRaw, []string{"data", "user_pay_identity_str"}, []string{"user_pay_identity_str"}, []string{"entitlementInfo", "identityStr"}); p != "" {
			q.PlanLabel = p
		}
	}
	if q.PlanLabel == "UNKNOWN" && serverRaw != nil {
		if p := extractTraeNestedString(serverRaw, []string{"entitlementInfo", "identityStr"}, []string{"identityStr"}); p != "" {
			q.PlanLabel = p
		}
	}

	packs := extractTraePacks(usageRaw)
	if len(packs) == 0 {
		return q
	}

	// 1. 优先识别 TRAE 3.6 / CN 3.4 积分制（is_credits_billing === true）
	if isTraeCreditsBilling(usageRaw) {
		var used, limit, rem float64
		known, unlimited := false, false
		for _, pack := range packs {
			pq := traePackQuotaObj(pack)
			pu, _ := pack["usage"].(map[string]any)
			capVal, hasCap := anyFloat(pq["credits_limit"])
			spent, _ := anyFloat(pu["credits_amount"])
			if hasCap && capVal == -1 {
				known, unlimited = true, true
			} else if hasCap && capVal > 0 {
				known = true
				limit += capVal
				rem += math.Max(capVal-spent, 0)
			}
			if hasCap && capVal != 0 {
				used += spent
			}
		}
		q.UsageModel = "credits"
		q.CreditsUsed = used
		q.CreditsLimit = limit
		q.CreditsRemaining = rem
		q.CreditsUnlimited = unlimited
		q.HasUsage = known
		if unlimited {
			q.UsedPercent = 0
			q.RemainingPercent = 100
		} else if limit > 0 {
			pct := int(math.Round(clampFloat(used/limit*100, 0, 100)))
			q.UsedPercent = pct
			q.RemainingPercent = 100 - pct
			q.UsageExhausted = rem <= 0
		}
		if sel := selectTraePrimaryPack(packs, isCN); sel != nil {
			if desc := firstString(sel, "display_desc"); desc != "" && isCN {
				q.PlanLabel = desc
				q.IdentityStr = desc
			} else if id := traeIdentityFromProductType(traePackProductType(sel)); id != "" {
				q.PlanLabel = id
				q.IdentityStr = id
			}
		}
		return q
	}

	// 2. CN 速通 fast_request 模型
	if isCN {
		var totalLimit, totalUsed float64
		hasFast, unlimited := false, false
		for _, pack := range packs {
			if hide, _ := pack["is_hide"].(bool); hide {
				continue
			}
			pq := traePackQuotaObj(pack)
			pu, _ := pack["usage"].(map[string]any)
			if lim, ok := anyFloat(pq["premium_model_fast_request_limit"]); ok {
				hasFast = true
				if lim == -1 {
					unlimited = true
				} else if lim > 0 {
					totalLimit += lim
				}
			}
			if u, ok := anyFloat(pu["premium_model_fast_amount"]); ok {
				hasFast = true
				totalUsed += u
			}
		}
		if hasFast {
			q.UsageModel = "fast_request"
			q.FastRequestUsed = totalUsed
			q.HasUsage = true
			if unlimited {
				q.FastRequestLimit = -1
				q.FastRequestAvailable = -1
				q.UsedPercent = 0
				q.RemainingPercent = 100
			} else {
				q.FastRequestLimit = totalLimit
				q.FastRequestAvailable = math.Max(totalLimit-totalUsed, 0)
				if totalLimit > 0 {
					pct := int(math.Round(clampFloat(totalUsed/totalLimit*100, 0, 100)))
					q.UsedPercent = pct
					q.RemainingPercent = 100 - pct
					q.UsageExhausted = q.FastRequestAvailable <= 0
				}
			}
		}
	}

	// 3. 国际 USD / 通用主包解析
	sel := selectTraePrimaryPack(packs, isCN)
	if sel != nil {
		pt := traePackProductType(sel)
		if isCN {
			if desc := firstString(sel, "display_desc"); desc != "" {
				q.PlanLabel = desc
				q.IdentityStr = desc
			}
		}
		if q.IdentityStr == "" {
			if id := traeIdentityFromProductType(pt); id != "" {
				q.PlanLabel = id
				q.IdentityStr = id
			}
		}
		pq := traePackQuotaObj(sel)
		pu, _ := sel["usage"].(map[string]any)
		basicQuota, _ := anyFloat(pq["basic_usage_limit"])
		basicUsage, _ := anyFloat(pu["basic_usage_amount"])
		bonusQuota, _ := anyFloat(pq["bonus_usage_limit"])
		bonusUsage, _ := anyFloat(pu["bonus_usage_amount"])
		q.BasicQuota = basicQuota
		q.BasicUsage = basicUsage
		q.BonusQuota = bonusQuota
		q.BonusUsage = bonusUsage
		if rs := parseTraeTimestampMs(sel["next_billing_time"]); rs > 0 {
			q.NextBillingAt = rs
		}
		if base, ok := sel["entitlement_base_info"].(map[string]any); ok {
			if end := parseTraeTimestampMs(base["end_time"]); end > 0 {
				q.ResetAt = end
			}
		}
		if q.UsageModel != "fast_request" && basicQuota > 0 {
			q.UsageModel = "usd"
			q.SpentUSD = basicUsage
			q.TotalUSD = basicQuota
			pct := int(math.Round(clampFloat(basicUsage/basicQuota*100, 0, 100)))
			q.UsedPercent = pct
			q.RemainingPercent = 100 - pct
			q.HasUsage = true
			q.UsageExhausted = basicUsage >= basicQuota && (bonusQuota <= 0 || bonusUsage >= bonusQuota)
		}
	}
	for _, pack := range packs {
		if traePackProductType(pack) == 7 {
			q.PayAsYouGoOpen = true
			if pu, ok := pack["usage"].(map[string]any); ok {
				if usd, ok := anyFloat(pu["basic_usage_amount"]); ok {
					q.PayAsYouGoUSD = usd
				}
			}
		}
	}
	return q
}

func selectTraePrimaryPack(packs []map[string]any, isCN bool) map[string]any {
	order := []int{6, 4, 1, 9, 8, 0}
	if isCN {
		order = []int{100, 6, 5, 4, 1, 9, 8, 0}
	}
	for _, want := range order {
		for _, p := range packs {
			if traePackProductType(p) == want {
				return p
			}
		}
	}
	return nil
}

func extractTraeNestedString(root map[string]any, paths ...[]string) string {
	if root == nil {
		return ""
	}
	for _, path := range paths {
		var cur any = root
		for _, seg := range path {
			m, ok := cur.(map[string]any)
			if !ok || m == nil {
				cur = nil
				break
			}
			cur = m[seg]
		}
		switch v := cur.(type) {
		case string:
			if strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		case float64:
			return fmt.Sprintf("%.0f", v)
		}
	}
	return ""
}

func extractTraeNestedTimestampMs(root map[string]any, paths ...[]string) int64 {
	if root == nil {
		return 0
	}
	for _, path := range paths {
		var cur any = root
		for _, seg := range path {
			m, ok := cur.(map[string]any)
			if !ok || m == nil {
				cur = nil
				break
			}
			cur = m[seg]
		}
		if ms := parseTraeTimestampMs(cur); ms > 0 {
			return ms
		}
	}
	return 0
}

func anyFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	}
	return 0, false
}

func clampFloat(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}
