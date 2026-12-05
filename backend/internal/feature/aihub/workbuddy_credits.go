package aihub

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	wbPkgFree        = "TCACA_code_001_PqouKr6QWV"
	wbPkgProMon      = "TCACA_code_002_AkiJS3ZHF5"
	wbPkgProYear     = "TCACA_code_003_FAnt7lcmRT"
	wbPkgProMonPlus  = "TCACA_code_005_maRGyrHhw1"
	wbPkgGift        = "TCACA_code_006_DbXS0lrypC"
	wbPkgActivity    = "TCACA_code_007_nzdH5h4Nl0"
	wbPkgFreeMon     = "TCACA_code_008_cfWoLwvjU4"
	wbPkgExtra       = "TCACA_code_009_0XmEQc2xOf"
	wbPkgYouth       = "TCACA_code_023_4xbGhMrE6q"
	wbPkgAdvanced    = "TCACA_code_026_BaESVICNoi"
	wbPkgFlagship    = "TCACA_code_027_0FCGVA6vSa"
	wbPkgBonus28     = "TCACA_code_028_NtpWi0jzXs"
	wbPkgBonus29     = "TCACA_code_029_6wCGEWquYy"
	wbPkgBonus30     = "TCACA_code_030_BjSt89qTvr"
	wbPkgFreeMonIntl = "TCACA_code_035_ArVxJcGDsm"
	wbPkgExtraIntl   = "TCACA_code_036_lupO5WgNdG"
	wbPkgBonusIntl   = "TCACA_code_037_WxOD3MpI2o"
	wbPkgExtra38     = "TCACA_code_038_OhvqZtiPKr"
	wbPkgProTrialMon = "TCACA_code_039_KRcQj7wUat"
	wbPkgProTrialYr  = "TCACA_code_040_mi9rCYg46x"
	wbPkgBuddyOneVIP = "TCACA_code_043_6oIkxT7Z0S"
	wbPkgEnterprise  = "TCACA_code_enterprise"
)

var (
	wbGroupCodes = map[string][]string{
		"planBase": {
			wbPkgProMon, wbPkgProMonPlus, wbPkgProYear, wbPkgYouth, wbPkgAdvanced,
			wbPkgFlagship, wbPkgBuddyOneVIP, wbPkgFreeMon, wbPkgFreeMonIntl,
			wbPkgProTrialMon, wbPkgProTrialYr, wbPkgFree, wbPkgGift, wbPkgEnterprise,
		},
		"planBonus": {wbPkgBonus28, wbPkgBonusIntl},
		"benefit":   {wbPkgActivity, wbPkgBonus29, wbPkgBonus30},
		"addon":     {wbPkgExtra, wbPkgExtra38, wbPkgExtraIntl},
	}
	wbGroupLabels = map[string]string{
		"planBase":  "套餐基础",
		"planBonus": "套餐赠送",
		"benefit":   "奖励权益",
		"addon":     "加量包",
	}
	wbBasePriority = map[string]int{
		wbPkgEnterprise:  6,
		wbPkgBuddyOneVIP: 5,
		wbPkgFlagship:    4,
		wbPkgAdvanced:    3,
		wbPkgProMon:      2,
		wbPkgProMonPlus:  2,
		wbPkgProYear:     2,
		wbPkgYouth:       1,
	}
)

type wbCreditRes struct {
	id        string
	code      string
	name      string
	total     float64
	left      float64
	expireAt  int64
	refreshAt int64
	unlimited bool
}

func wrapWBEnterpriseUsage(doc map[string]any) map[string]any {
	data := doc
	if d, ok := doc["data"].(map[string]any); ok {
		data = d
		if inner, ok := d["data"].(map[string]any); ok {
			data = inner
		}
	}
	limit, hasLimit := parseJSONFloat(data, "limit_num", "limitNum")
	if !hasLimit {
		return doc
	}
	used, _ := parseJSONFloat(data, "used_num", "usedNum", "credit")
	unlimited := limit == -1
	remain := -1.0
	if !unlimited {
		remain = math.Max(0, limit-used)
	}
	acc := map[string]any{
		"PackageCode":                wbPkgEnterprise,
		"PackageName":                "企业版",
		"CycleCapacitySizePrecise":   fmt.Sprintf("%g", limit),
		"CycleCapacityRemainPrecise": fmt.Sprintf("%g", remain),
		"CycleCapacityUsedPrecise":   fmt.Sprintf("%g", used),
		"CycleStartTime":             firstString(data, "cycle_start_time", "cycleStartTime"),
		"CycleEndTime":               firstString(data, "cycle_end_time", "cycleEndTime"),
		"CycleResetTime":             firstString(data, "cycle_reset_time", "cycleResetTime"),
		"Unlimited":                  unlimited,
		"Status":                     0,
	}
	return map[string]any{
		"code": 0,
		"data": map[string]any{
			"Response": map[string]any{
				"Data": map[string]any{"Accounts": []any{acc}},
			},
		},
	}
}

// buildWorkBuddyQuotaFromRaw 从导入的 cockpit-tools quota_raw 离线重建完整积分包与剩余总量。
func buildWorkBuddyQuotaFromRaw(quotaRaw, profileMap map[string]any, paymentType string, nowMs int64) *WorkBuddyQuota {
	if quotaRaw == nil {
		return nil
	}
	resDoc, _ := quotaRaw["userResource"].(map[string]any)
	if resDoc == nil {
		resDoc = quotaRaw
	}
	dosageDoc, _ := quotaRaw["dosage"].(map[string]any)
	var paymentDoc map[string]any
	switch pt := quotaRaw["paymentType"].(type) {
	case map[string]any:
		paymentDoc = pt
	case string:
		if strings.TrimSpace(pt) != "" {
			paymentDoc = map[string]any{"data": strings.TrimSpace(pt)}
		}
	}
	if paymentDoc == nil && strings.TrimSpace(paymentType) != "" {
		paymentDoc = map[string]any{"data": strings.TrimSpace(paymentType)}
	}
	return buildWorkBuddyQuota(resDoc, dosageDoc, paymentDoc, profileMap, nowMs)
}

func extractWBResourceSummary(doc map[string]any) map[string]any {
	if doc == nil {
		return nil
	}
	if data, ok := doc["data"].(map[string]any); ok {
		if rs, ok := data["resourceSummary"].(map[string]any); ok {
			return rs
		}
		if inner, ok := data["data"].(map[string]any); ok {
			if rs, ok := inner["resourceSummary"].(map[string]any); ok {
				return rs
			}
		}
	}
	if rs, ok := doc["resourceSummary"].(map[string]any); ok {
		return rs
	}
	return nil
}

func buildWorkBuddyQuota(resDoc, dosageDoc, paymentDoc, profileMap map[string]any, nowMs int64) *WorkBuddyQuota {
	q := &WorkBuddyQuota{
		PlanBadge:    "UNKNOWN",
		PlanLabel:    "未知套餐",
		DosageNormal: true,
		UpdatedAt:    nowMs,
	}
	if dosageDoc != nil {
		if d, ok := dosageDoc["data"].(map[string]any); ok {
			q.DosageCode = scalarString(d["dosageNotifyCode"])
			q.DosageMessage = nonEmptyOr(firstString(d, "dosageNotifyZh"), firstString(d, "dosageNotifyEn"))
			q.DosageNormal = q.DosageCode == "" || q.DosageCode == "0" || q.DosageCode == "USAGE_NORMAL"
		}
	}
	if paymentDoc != nil {
		if s, ok := paymentDoc["data"].(string); ok {
			q.PaymentType = strings.TrimSpace(s)
		} else if d, ok := paymentDoc["data"].(map[string]any); ok {
			q.PaymentType = firstString(d, "paymentType")
		}
	}

	rawItems := extractWBResourceItems(resDoc)
	active := make([]wbCreditRes, 0, len(rawItems))
	for _, m := range rawItems {
		if !isWBActiveResource(m) {
			continue
		}
		unlimited := parseJSONBool(m, "Unlimited", "unlimited", false)
		total := parseWBCycleTotal(m)
		left := parseWBCycleRemain(m)
		if total == -1 {
			unlimited = true
		}
		if !unlimited {
			total = math.Max(0, total)
			left = math.Max(0, left)
		}
		cycleEnd := parseWBDateMs(m["CycleEndTime"])
		expireAt := parseWBDateMs(m["DeductionEndTime"])
		if expireAt == 0 {
			expireAt = parseWBDateMs(m["ExpiredTime"])
		}
		if expireAt == 0 {
			expireAt = cycleEnd
		}
		refreshAt := parseWBDateMs(m["CycleResetTime"])
		if refreshAt == 0 && cycleEnd > 0 {
			refreshAt = cycleEnd + 1000
		}
		active = append(active, wbCreditRes{
			id:        scalarString(m["ResourceId"]),
			code:      firstString(m, "PackageCode", "package_code", "commodity_code"),
			name:      extractWBGrantName(m),
			total:     total,
			left:      left,
			expireAt:  expireAt,
			refreshAt: refreshAt,
			unlimited: unlimited,
		})
	}

	summary := extractWBResourceSummary(resDoc)
	q.PlanBadge, q.PlanLabel = resolveWBPlanBadge(active, profileMap, q.PaymentType)
	if q.PlanBadge == "UNKNOWN" && summary != nil {
		if subCode := firstString(summary, "SubscriptionPackageCode"); subCode != "" {
			q.PlanBadge, q.PlanLabel = resolveWBPlanBadge([]wbCreditRes{{code: subCode}}, profileMap, q.PaymentType)
		} else if isPaid := parseJSONBool(summary, "IsPaidUser", "isPaidUser", false); !isPaid {
			q.PlanBadge, q.PlanLabel = "FREE", "免费版"
		}
	}

	const horizon24h = int64(24 * time.Hour / time.Millisecond)
	const horizon3d = int64(72 * time.Hour / time.Millisecond)

	for _, kind := range []string{"planBase", "planBonus", "benefit", "addon"} {
		codes := wbGroupCodes[kind]
		var members []wbCreditRes
		for _, item := range active {
			if !sliceContains(codes, item.code) {
				continue
			}
			if kind != "planBase" && item.expireAt > 0 && item.expireAt <= nowMs {
				continue
			}
			members = append(members, item)
		}
		if len(members) == 0 {
			continue
		}
		if kind == "planBase" && len(members) > 1 {
			sort.Slice(members, func(i, j int) bool {
				pi, pj := wbBasePriority[members[i].code], wbBasePriority[members[j].code]
				if pi != pj {
					return pi > pj
				}
				return members[i].total > members[j].total
			})
			members = members[:1]
		}
		usesExpiry := kind == "benefit" || kind == "addon"
		var total, left, used float64
		var minTime int64
		unlimited := false
		expiring3d := false
		for _, m := range members {
			if m.unlimited {
				unlimited = true
				q.Unlimited = true
			} else {
				total += m.total
				left += m.left
				used += math.Max(0, m.total-m.left)
			}
			t := m.refreshAt
			if usesExpiry {
				t = m.expireAt
			}
			if t > 0 && (minTime == 0 || t < minTime) {
				minTime = t
			}
			if usesExpiry && m.left > 0 && m.expireAt > nowMs {
				rem := m.expireAt - nowMs
				if rem <= horizon3d {
					expiring3d = true
				}
				if q.NextExpiryAt == 0 || m.expireAt < q.NextExpiryAt {
					q.NextExpiryAt = m.expireAt
				}
				if rem <= horizon24h {
					q.Expiring24h += m.left
				}
			}
			q.Packages = append(q.Packages, WorkBuddyCreditPackage{
				ID:          nonEmptyOr(m.id, m.code),
				PackageCode: m.code,
				GroupKind:   kind,
				Name:        nonEmptyOr(m.name, wbGroupLabels[kind]),
				Total:       m.total,
				Used:        math.Max(0, m.total-m.left),
				Left:        m.left,
				ExpireAt:    m.expireAt,
				RefreshAt:   m.refreshAt,
				Unlimited:   m.unlimited,
			})
		}
		remPct, usedPct := 0, 0
		if unlimited {
			remPct = 100
		} else if total > 0 {
			remPct = int(math.Round(math.Max(0, math.Min(100, left/total*100))))
			usedPct = int(math.Round(math.Max(0, math.Min(100, used/total*100))))
		}
		q.Groups = append(q.Groups, WorkBuddyCreditGroup{
			Kind:       kind,
			Label:      wbGroupLabels[kind],
			Total:      total,
			Used:       used,
			Left:       left,
			RemainPct:  remPct,
			UsedPct:    usedPct,
			TimeMs:     minTime,
			UsesExpiry: usesExpiry,
			Expiring:   expiring3d,
			Unlimited:  unlimited,
		})
	}
	// 优先遵循官方 resourceSummary.Packages 的 CycleRemainCapacity 汇总（与 cockpit-tools workbuddyCredits.ts 对齐）
	if summary != nil {
		if pkgs, ok := summary["Packages"].([]any); ok && (len(pkgs) > 0 || len(q.Groups) == 0) {
			q.HasTotalLeft = true
			var sum float64
			for _, rawPkg := range pkgs {
				if pm, ok := rawPkg.(map[string]any); ok {
					if rem, has := parseJSONFloat(pm, "CycleRemainCapacity", "CycleCapacityRemainPrecise", "CycleCapacityRemain"); has && rem > 0 {
						sum += rem
					}
				}
			}
			q.TotalLeft = sum
		}
	}
	if !q.HasTotalLeft && len(q.Groups) > 0 {
		q.HasTotalLeft = true
		for _, g := range q.Groups {
			if !g.Unlimited {
				q.TotalLeft += g.Left
			}
		}
	}
	return q
}

func resolveWBPlanBadge(active []wbCreditRes, profileMap map[string]any, paymentType string) (string, string) {
	if profileMap != nil {
		t := strings.ToLower(firstString(profileMap, "type"))
		if t == "ultimate" || t == "exclusive" || t == "premise" {
			return "ENTERPRISE", "企业版"
		}
	}
	hasGift := false
	for _, it := range active {
		switch it.code {
		case wbPkgEnterprise:
			return "ENTERPRISE", "企业版"
		case wbPkgBuddyOneVIP, wbPkgFlagship, wbPkgAdvanced, wbPkgProMon, wbPkgProMonPlus, wbPkgProYear, wbPkgYouth:
			return "PRO", "专业版"
		case wbPkgProTrialMon, wbPkgProTrialYr, wbPkgGift:
			hasGift = true
		}
	}
	if hasGift {
		return "TRIAL", "体验版"
	}
	if len(active) > 0 {
		return "FREE", "免费版"
	}
	low := strings.ToLower(paymentType)
	switch {
	case strings.Contains(low, "enterprise"):
		return "ENTERPRISE", "企业版"
	case strings.Contains(low, "pro"):
		return "PRO", "专业版"
	case strings.Contains(low, "trial"):
		return "TRIAL", "体验版"
	case strings.Contains(low, "free"):
		return "FREE", "免费版"
	}
	return "UNKNOWN", "未知套餐"
}

func extractWBResourceItems(doc map[string]any) []map[string]any {
	if doc == nil {
		return nil
	}
	paths := [][]string{
		{"data", "resources"},
		{"data", "data", "resources"},
		{"data", "Response", "Data", "Accounts"},
		{"data", "data", "Response", "Data", "Accounts"},
		{"Response", "Data", "Accounts"},
	}
	for _, p := range paths {
		cur := any(doc)
		for _, k := range p {
			m, ok := cur.(map[string]any)
			if !ok {
				cur = nil
				break
			}
			cur = m[k]
		}
		if arr, ok := cur.([]any); ok {
			out := make([]map[string]any, 0, len(arr))
			for _, it := range arr {
				if m, ok := it.(map[string]any); ok {
					out = append(out, m)
				}
			}
			return out
		}
	}
	return nil
}

func isWBActiveResource(m map[string]any) bool {
	if parseJSONBool(m, "Unlimited", "unlimited", false) {
		return true
	}
	st, ok := jsonInt64Field(m, "Status", "status")
	return !ok || st == 0 || st == 3
}

func wbCurrentSlice(m map[string]any) map[string]any {
	if ct, ok := jsonInt64Field(m, "CapacityType"); !ok || ct != 4 {
		return nil
	}
	arr, _ := m["SlicePeriodUsageDetails"].([]any)
	if len(arr) == 0 {
		return nil
	}
	s, _ := arr[0].(map[string]any)
	return s
}

func parseWBCycleTotal(m map[string]any) float64 {
	if sl := wbCurrentSlice(m); sl != nil {
		v, _ := parseJSONFloat(sl, "SlicePeriodCapacitySizePrecise")
		return v
	}
	v, _ := parseJSONFloat(m, "CycleCapacitySizePrecise", "CycleCapacitySize", "CapacitySizePrecise", "CapacitySize", "total", "limit_num")
	return v
}

func parseWBCycleRemain(m map[string]any) float64 {
	if sl := wbCurrentSlice(m); sl != nil {
		v, _ := parseJSONFloat(sl, "SlicePeriodCapacityRemainPrecise")
		return v
	}
	v, _ := parseJSONFloat(m, "CycleCapacityRemainPrecise", "CycleCapacityRemain", "CapacityRemainPrecise", "CapacityRemain", "remaining", "remain")
	return v
}

func extractWBGrantName(m map[string]any) string {
	if attrs, ok := m["AccountAttributes"].([]any); ok {
		for _, a := range attrs {
			if am, ok := a.(map[string]any); ok && firstString(am, "Key") == "grantReason" {
				if val := firstString(am, "Value"); val != "" {
					return val
				}
			}
		}
	}
	return firstString(m, "PackageName", "name", "package_name")
}

func parseWBDateMs(v any) int64 {
	if v == nil {
		return 0
	}
	if f, ok := toFloat(v); ok && f > 0 {
		if f < 1_000_000_000_000 {
			return int64(f * 1000)
		}
		return int64(f)
	}
	s, ok := v.(string)
	if !ok {
		return 0
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if ms := parseISO8601Ms(s); ms > 0 {
		return ms
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t.UnixMilli()
		}
	}
	return 0
}

func parseJSONFloat(m map[string]any, keys ...string) (float64, bool) {
	for _, k := range keys {
		if v, exists := m[k]; exists && v != nil {
			if f, ok := toFloat(v); ok {
				return f, true
			}
		}
	}
	return 0, false
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, !math.IsNaN(n) && !math.IsInf(n, 0)
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	}
	return 0, false
}

func parseJSONBool(m map[string]any, snake, camel string, fallback bool) bool {
	for _, k := range []string{snake, camel} {
		raw, exists := m[k]
		if !exists || raw == nil {
			continue
		}
		switch v := raw.(type) {
		case bool:
			return v
		case float64:
			return v != 0
		case int:
			return v != 0
		case string:
			low := strings.ToLower(strings.TrimSpace(v))
			if low == "true" || low == "1" {
				return true
			}
			if low == "false" || low == "0" {
				return false
			}
		}
	}
	return fallback
}

func scalarString(v any) string {
	switch s := v.(type) {
	case string:
		return strings.TrimSpace(s)
	case float64:
		return strconv.FormatInt(int64(s), 10)
	case int64:
		return strconv.FormatInt(s, 10)
	case int:
		return strconv.Itoa(s)
	}
	return ""
}

func sliceContains(arr []string, target string) bool {
	for _, s := range arr {
		if s == target {
			return true
		}
	}
	return false
}
