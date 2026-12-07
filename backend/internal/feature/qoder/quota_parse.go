package qoder

import (
	"math"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
)

func parseQoderPercentPoints(v any) (float64, bool) {
	f, ok := hostenv.AnyFloat(v)
	if !ok {
		return 0, false
	}
	if f <= 1 {
		f *= 100
	}
	return hostenv.ClampFloat(f, 0, 100), true
}

func parseQoderBucket(raw map[string]any) QuotaBucket {
	if raw == nil {
		return QuotaBucket{}
	}
	used, hasUsed := hostenv.AnyFloat(raw["used"])
	if !hasUsed {
		used, hasUsed = hostenv.AnyFloat(raw["usage"])
	}
	total, hasTotal := hostenv.AnyFloat(raw["total"])
	if !hasTotal {
		total, hasTotal = hostenv.AnyFloat(raw["quota"])
	}
	if !hasTotal {
		total, hasTotal = hostenv.AnyFloat(raw["limit"])
	}
	rem, hasRem := hostenv.AnyFloat(raw["remaining"])
	if !hasRem {
		rem, hasRem = hostenv.AnyFloat(raw["available"])
	}
	if !hasRem && hasTotal && hasUsed {
		rem = math.Max(total-used, 0)
		hasRem = true
	}
	pct := 0
	hasPct := false
	if hasTotal && total > 0 && hasUsed {
		pct = int(math.Round(hostenv.ClampFloat(used/total*100, 0, 100)))
		hasPct = true
	} else if p, ok := parseQoderPercentPoints(raw["percentage"]); ok {
		pct = int(math.Round(p))
		hasPct = true
	} else if p, ok := parseQoderPercentPoints(raw["usagePercent"]); ok {
		pct = int(math.Round(p))
		hasPct = true
	}
	return QuotaBucket{Used: used, Total: total, Remaining: rem, Percentage: pct, Present: hasUsed || hasTotal || hasRem || hasPct}
}

// parseQoderQuota 兼容 Qoder 1.38 Usage Envelope（displayMode / qoderUsage / enterpriseUsage）与旧平铺响应。
func parseQoderQuota(userInfo, userPlan, creditUsage map[string]any, fallbackPlan string) *Quota {
	q := &Quota{PlanTag: spi.NonEmptyOr(fallbackPlan, "UNKNOWN"), UpdatedAt: time.Now().UnixMilli()}
	displayMode := strings.ToLower(strings.TrimSpace(hostenv.FirstString(creditUsage, "displayMode")))
	if displayMode == "enterprise" {
		q.IsEnterpriseManaged = true
	}
	resolved := creditUsage
	if creditUsage != nil {
		entObj, _ := creditUsage["enterpriseUsage"].(map[string]any)
		if entObj == nil {
			entObj, _ = creditUsage["enterprise_usage"].(map[string]any)
		}
		persObj, _ := creditUsage["qoderUsage"].(map[string]any)
		switch displayMode {
		case "enterprise":
			if entObj != nil {
				resolved = entObj
			}
		case "hybrid":
			if entObj != nil {
				q.IsEnterpriseManaged = true
			}
			if persObj != nil {
				resolved = persObj
			} else if entObj != nil {
				resolved = entObj
			}
		default:
			if persObj != nil {
				resolved = persObj
			}
		}
	}
	planTag := hostenv.FirstString(userPlan, "plan_tier_name", "tier_name", "tierName", "planTierName", "plan")
	if planTag == "" {
		planTag = hostenv.FirstString(userInfo, "userTag", "user_tag")
	}
	if planTag == "" && resolved != nil {
		planTag = hostenv.FirstString(resolved, "plan_tier_name", "tier_name", "tierName", "planTierName")
	}
	if planTag != "" {
		q.PlanTag = planTag
	}
	q.UserType = spi.NonEmptyOr(hostenv.FirstString(resolved, "userType", "user_type"), spi.NonEmptyOr(hostenv.FirstString(userPlan, "userType", "user_type"), hostenv.FirstString(userInfo, "userType", "user_type")))
	if b, ok := resolved["isPersonalVersion"].(bool); ok {
		q.IsPersonalVersion = b
	}
	if resolved != nil {
		if uq, ok := resolved["userQuota"].(map[string]any); ok {
			q.UserQuota = parseQoderBucket(uq)
		}
		for _, k := range []string{"addOnQuota", "addonQuota", "add_on_quota"} {
			if aq, ok := resolved[k].(map[string]any); ok {
				q.AddOnQuota = parseQoderBucket(aq)
				break
			}
		}
		for _, k := range []string{"orgResourcePackage", "organizationResourcePackage", "sharedCreditPackage", "resourcePackage"} {
			if sp, ok := resolved[k].(map[string]any); ok {
				if v, ok := hostenv.AnyFloat(sp["used"]); ok {
					q.SharedCreditPackageUsed = v
				}
				break
			}
		}
		if p, ok := parseQoderPercentPoints(resolved["totalUsagePercentage"]); ok {
			q.TotalUsagePercent, q.HasUsage = int(math.Round(p)), true
		} else if p, ok := parseQoderPercentPoints(resolved["total_usage_percentage"]); ok {
			q.TotalUsagePercent, q.HasUsage = int(math.Round(p)), true
		}
		if q.UserQuota.Present {
			q.HasUsage = true
			if q.UserQuota.Total > 0 || q.UserQuota.Percentage > 0 || q.TotalUsagePercent == 0 {
				q.TotalUsagePercent = q.UserQuota.Percentage
			}
		}
		q.RemainingPercent = int(hostenv.ClampFloat(float64(100-q.TotalUsagePercent), 0, 100))
		for _, k := range []string{"expiresAt", "expires_at", "resetAt", "reset_at"} {
			if ms := parseQoderMillis(resolved[k]); ms > 0 {
				q.ExpiresAt = ms
				break
			}
		}
		q.DetailURL = hostenv.FirstString(resolved, "creditBreakdownUrl", "usageDetailUrl", "detailUrl", "overviewUrl")
		q.UpgradeURL = hostenv.FirstString(resolved, "upgradeUrl")
		q.AddCreditsURL = hostenv.FirstString(resolved, "addCreditsUrl", "add_credits_url", "topUpUrl")
	}
	return q
}
