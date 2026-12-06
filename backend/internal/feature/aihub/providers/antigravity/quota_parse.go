package antigravity

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

var (
	agValidationURLFieldRe  = regexp.MustCompile(`(?i)"validation_?url"\s*:\s*"((?:\\.|[^"\\])+)"`)
	agGoogleVerifyURLTextRe = regexp.MustCompile(`https://(?:accounts|myaccount|support)\.google\.com/[^\s"'<>\\\x60]+`)
)

func parseAGGoogleError(status int, body []byte, email string) *agGoogleAPIError {
	out := &agGoogleAPIError{
		Code:    status,
		Message: fmt.Sprintf("Cloud Code 返回 HTTP %d", status),
	}
	var doc struct {
		Error struct {
			Message string `json:"message"`
			Details []struct {
				Reason   string            `json:"reason"`
				Metadata map[string]string `json:"metadata"`
			} `json:"details"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &doc) == nil {
		if strings.TrimSpace(doc.Error.Message) != "" {
			out.Message = strings.TrimSpace(doc.Error.Message)
		}
		for _, d := range doc.Error.Details {
			if out.Reason == "" && d.Reason != "" {
				out.Reason = d.Reason
			}
			if out.ValidationURL == "" && d.Metadata != nil && d.Metadata["validation_url"] != "" {
				out.ValidationURL = formatGoogleValidationURL(d.Metadata["validation_url"], email)
			}
		}
	}
	if out.Reason == "" {
		lowerMsg := strings.ToLower(out.Message)
		if strings.Contains(out.Message, "Verify your account") {
			out.Reason = "VALIDATION_REQUIRED"
		} else if strings.Contains(out.Message, "Subscription required") {
			out.Reason = "SUBSCRIPTION_REQUIRED"
		} else if strings.Contains(lowerMsg, "account_disabled") || strings.Contains(lowerMsg, "account has been disabled") {
			out.Reason = "ACCOUNT_DISABLED"
		}
	}
	return out
}

// formatGoogleValidationURL 对齐 cockpit-tools/quota.rs：为 Google 验证链接补齐 authuser/login_hint/Email，
// 方便用户直接打开或复制到其他浏览器时精准命中目标账号。
func formatGoogleValidationURL(rawURL, email string) string {
	trimmedURL := strings.TrimSpace(rawURL)
	trimmedEmail := strings.TrimSpace(email)
	if trimmedURL == "" || trimmedEmail == "" || strings.HasSuffix(strings.ToLower(trimmedEmail), "@pending.local") {
		return trimmedURL
	}
	parsed, err := url.Parse(trimmedURL)
	if err != nil {
		return trimmedURL
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "accounts.google.com" && host != "google.com" && !strings.HasSuffix(host, ".google.com") {
		return trimmedURL
	}
	q := parsed.Query()
	curAuthUser := strings.TrimSpace(q.Get("authuser"))
	isDigitOnly := curAuthUser != ""
	for _, ch := range curAuthUser {
		if ch < '0' || ch > '9' {
			isDigitOnly = false
			break
		}
	}
	if curAuthUser == "" || isDigitOnly {
		q.Set("authuser", trimmedEmail)
	}
	if strings.TrimSpace(q.Get("login_hint")) == "" {
		q.Set("login_hint", trimmedEmail)
	}
	if strings.TrimSpace(q.Get("Email")) == "" {
		q.Set("Email", trimmedEmail)
	}
	parsed.RawQuery = q.Encode()
	return parsed.String()
}

// extractGoogleValidationURL 从 agy CLI 的 stdout/stderr/cli.log 中尽力提取 Google 验证链接，
// 并自动补齐 authuser/login_hint/Email 参数，避免 CLI 熔断时丢失“去验证”入口。
func extractGoogleValidationURL(email string, sources ...[]byte) string {
	for _, src := range sources {
		if len(src) == 0 {
			continue
		}
		if m := agValidationURLFieldRe.FindSubmatch(src); len(m) == 2 {
			var decoded string
			if json.Unmarshal([]byte(`"`+string(m[1])+`"`), &decoded) == nil {
				if cleaned := sanitizeExtractedValidationURL(decoded); cleaned != "" {
					return formatGoogleValidationURL(cleaned, email)
				}
			}
		}
	}
	for _, src := range sources {
		if len(src) == 0 {
			continue
		}
		matches := agGoogleVerifyURLTextRe.FindAllString(string(src), 8)
		for _, raw := range matches {
			cleaned := sanitizeExtractedValidationURL(raw)
			if cleaned == "" {
				continue
			}
			// 排除 OAuth 授权/令牌端点自身，仅保留账号验证/挑战/继续页面链接
			lower := strings.ToLower(cleaned)
			if strings.Contains(lower, "/o/oauth2/") || strings.Contains(lower, "/oauth2/") {
				continue
			}
			return formatGoogleValidationURL(cleaned, email)
		}
	}
	return ""
}

func sanitizeExtractedValidationURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	trimmed = strings.TrimRight(trimmed, `.,;)]}"'`)
	if trimmed == "" {
		return ""
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") {
		return ""
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "accounts.google.com" && host != "myaccount.google.com" && host != "support.google.com" && !strings.HasSuffix(host, ".google.com") {
		return ""
	}
	return parsed.String()
}

func isExplicitAGDenial(err *agGoogleAPIError) bool {
	if err == nil {
		return false
	}
	return err.Reason == "VALIDATION_REQUIRED" ||
		err.Reason == "ACCOUNT_DISABLED" ||
		err.Reason == "SUBSCRIPTION_REQUIRED" ||
		strings.TrimSpace(err.ValidationURL) != ""
}

func isAGValidationDenial(err *agGoogleAPIError) bool {
	if err == nil {
		return false
	}
	return err.Reason == "VALIDATION_REQUIRED" ||
		strings.TrimSpace(err.ValidationURL) != "" ||
		strings.Contains(err.Message, "Verify your account")
}

func hasPriorAGDenialState(a *model.StoredAntigravityAccount) bool {
	if a == nil {
		return false
	}
	if a.RequiresReauth || strings.TrimSpace(a.ValidationURL) != "" || (a.Quota != nil && a.Quota.IsForbidden) {
		return true
	}
	return a.ErrorReason == "VALIDATION_REQUIRED" || a.ErrorReason == "ACCOUNT_DISABLED" || a.ErrorReason == "SUBSCRIPTION_REQUIRED"
}

// preservePreviousAGQuota 对齐 cockpit-tools preserve_failed_quota_summary：
// 当本次刷新因 403/受限/接口退化未能拿回最新分组配额桶或套餐元数据时，
// 保留上次成功的套餐、项目、积分与配额桶（「上次成功数据」），防止被空值覆盖。
func preservePreviousAGQuota(quota, prev *model.AntigravityQuota, summaryStale bool) {
	if quota == nil || prev == nil {
		return
	}
	sameProject := quota.ProjectID == "" || prev.ProjectID == "" || quota.ProjectID == prev.ProjectID
	sameTier := quota.SubscriptionTier == "" || prev.SubscriptionTier == "" || quota.SubscriptionTier == prev.SubscriptionTier
	if !sameProject || !sameTier {
		return
	}
	if quota.SubscriptionTier == "" {
		quota.SubscriptionTier = prev.SubscriptionTier
	}
	if quota.TierID == "" {
		quota.TierID = prev.TierID
	}
	if quota.ProjectID == "" {
		quota.ProjectID = prev.ProjectID
	}
	if !quota.IsGCPTos {
		quota.IsGCPTos = prev.IsGCPTos
	}
	if len(quota.Credits) == 0 && len(prev.Credits) > 0 {
		quota.Credits = append([]model.AntigravityCredit(nil), prev.Credits...)
	}
	if summaryStale || quota.IsForbidden {
		if len(quota.Buckets) == 0 && len(prev.Buckets) > 0 {
			quota.Buckets = append([]model.AntigravityQuotaBucket(nil), prev.Buckets...)
			quota.Stale = true
			if prev.UpdatedAt > 0 {
				quota.UpdatedAt = prev.UpdatedAt
			}
		}
		if len(quota.Models) == 0 && len(prev.Models) > 0 {
			quota.Models = append([]model.AntigravityModelQuota(nil), prev.Models...)
			quota.Stale = true
		}
	}
}

func buildAntigravityQuota(
	modelsPayload, summaryPayload map[string]any,
	tierLabel, tierID, projectID string,
	isGCPTos bool,
	credits []model.AntigravityCredit,
) *model.AntigravityQuota {
	q := &model.AntigravityQuota{
		SubscriptionTier: tierLabel,
		TierID:           tierID,
		ProjectID:        projectID,
		IsGCPTos:         isGCPTos,
		Credits:          credits,
		UpdatedAt:        time.Now().UnixMilli(),
	}

	// 1. 解析 retrieveUserQuotaSummary 分组配额桶（Gemini/Claude 5h & Weekly）
	if groups, ok := summaryPayload["groups"].([]any); ok {
		for _, rawGroup := range groups {
			gMap, ok := rawGroup.(map[string]any)
			if !ok {
				continue
			}
			buckets, _ := gMap["buckets"].([]any)
			for _, rawBucket := range buckets {
				bMap, ok := rawBucket.(map[string]any)
				if !ok {
					continue
				}
				bucketID := strings.TrimSpace(providers.FirstString(bMap, "bucketId"))
				if bucketID == "" || isRetiredArgonBucket(bucketID) {
					continue
				}
				frac, hasFrac := bMap["remainingFraction"].(float64)
				if !hasFrac {
					continue
				}
				period := strings.TrimSpace(providers.FirstString(bMap, "window"))
				if period == "" {
					if strings.HasSuffix(bucketID, "weekly") {
						period = "weekly"
					} else if strings.HasSuffix(bucketID, "5h") {
						period = "5h"
					}
				}
				groupKey := normalizeAGBucketGroupKey(bucketID, period)
				canonicalKey := groupKey
				if period != "" {
					canonicalKey = groupKey + ":" + period
				}
				resetRaw := strings.TrimSpace(providers.FirstString(bMap, "resetTime"))
				fracCopy := frac
				q.Buckets = append(q.Buckets, model.AntigravityQuotaBucket{
					Key:               canonicalKey,
					Group:             groupKey,
					Period:            period,
					Label:             formatAGBucketLabel(groupKey, period),
					Percentage:        int(frac * 100),
					RemainingFraction: &fracCopy,
					ResetAt:           providers.ParseISO8601ToMillis(resetRaw),
					ResetRaw:          resetRaw,
					Exhausted:         frac == 0,
				})
			}
		}
	}
	sort.Slice(q.Buckets, func(i, j int) bool {
		return agBucketOrder(q.Buckets[i].Key) < agBucketOrder(q.Buckets[j].Key)
	})

	// 2. 解析 fetchAvailableModels 单模型配额明细
	if modelsMap, ok := modelsPayload["models"].(map[string]any); ok {
		for name, rawInfo := range modelsMap {
			lower := strings.ToLower(name)
			if strings.Contains(lower, "argon") {
				continue
			}
			if !strings.Contains(lower, "gemini") && !strings.Contains(lower, "claude") && !strings.Contains(lower, "carbon") && !strings.Contains(lower, "gpt") {
				continue
			}
			infoMap, ok := rawInfo.(map[string]any)
			if !ok {
				continue
			}
			qInfo, ok := infoMap["quotaInfo"].(map[string]any)
			if !ok {
				continue
			}
			frac, _ := qInfo["remainingFraction"].(float64)
			resetRaw := strings.TrimSpace(providers.FirstString(qInfo, "resetTime"))
			disp := strings.TrimSpace(providers.FirstString(infoMap, "displayName"))
			if disp == "" {
				disp = name
			}
			q.Models = append(q.Models, model.AntigravityModelQuota{
				Name:        name,
				DisplayName: disp,
				Percentage:  int(frac * 100),
				ResetAt:     providers.ParseISO8601ToMillis(resetRaw),
				ResetRaw:    resetRaw,
			})
		}
	}
	sort.Slice(q.Models, func(i, j int) bool {
		return q.Models[i].DisplayName < q.Models[j].DisplayName
	})
	return q
}

func isRetiredArgonBucket(id string) bool {
	lower := strings.ToLower(strings.TrimSpace(id))
	return lower == "argon:weekly" || lower == "argon:5h" ||
		(strings.HasPrefix(lower, "gemini-argon-") && (strings.HasSuffix(lower, "-weekly") || strings.HasSuffix(lower, "-5h")))
}

func normalizeAGBucketGroupKey(id, period string) string {
	key := strings.TrimSpace(id)
	if period != "" && strings.HasSuffix(key, period) {
		key = strings.TrimRight(strings.TrimSuffix(key, period), ":-")
	}
	switch strings.ToLower(key) {
	case "3p":
		return "claude"
	case "gemini-carbon-wtu", "gemini-carbon":
		return "carbon"
	default:
		return strings.ToLower(key)
	}
}

func formatAGBucketLabel(group, period string) string {
	gName := strings.ToUpper(group[:1]) + group[1:]
	if group == "claude" {
		gName = "Claude"
	} else if group == "gemini" {
		gName = "Gemini"
	}
	pName := period
	if period == "weekly" {
		pName = "Weekly"
	}
	if pName == "" {
		return gName
	}
	return gName + " · " + pName
}

func agBucketOrder(key string) int {
	orders := map[string]int{"gemini:5h": 1, "gemini:weekly": 2, "claude:5h": 3, "claude:weekly": 4}
	if n, ok := orders[key]; ok {
		return n
	}
	return 99
}
