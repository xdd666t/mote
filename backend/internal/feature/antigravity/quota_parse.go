package antigravity

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
)

var (
	agValidationURLFieldRe  = regexp.MustCompile(`(?i)"validation_?url"\s*:\s*"((?:\\.|[^"\\])+)"`)
	agGoogleVerifyURLTextRe = regexp.MustCompile(`https://(?:accounts|myaccount|support)\.google\.com/[^\s"'<>\\\x60]+`)
)

func parseGoogleError(status int, body []byte, email string) *googleAPIError {
	out := &googleAPIError{Code: status, Message: fmt.Sprintf("Cloud Code 返回 HTTP %d", status)}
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
		if m := strings.TrimSpace(doc.Error.Message); m != "" {
			out.Message = m
		}
		for _, d := range doc.Error.Details {
			if out.Reason == "" && d.Reason != "" {
				out.Reason = d.Reason
			}
			if out.ValidationURL == "" && d.Metadata["validation_url"] != "" {
				out.ValidationURL = formatGoogleValidationURL(d.Metadata["validation_url"], email)
			}
		}
	}
	if out.Reason == "" {
		low := strings.ToLower(out.Message)
		switch {
		case strings.Contains(out.Message, "Verify your account"):
			out.Reason = "VALIDATION_REQUIRED"
		case strings.Contains(out.Message, "Subscription required"):
			out.Reason = "SUBSCRIPTION_REQUIRED"
		case strings.Contains(low, "account_disabled") || strings.Contains(low, "account has been disabled"):
			out.Reason = "ACCOUNT_DISABLED"
		}
	}
	return out
}

func formatGoogleValidationURL(rawURL, email string) string {
	trimmedURL, trimmedEmail := strings.TrimSpace(rawURL), strings.TrimSpace(email)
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
	if cur := strings.TrimSpace(q.Get("authuser")); cur == "" || strings.Trim(cur, "0123456789") == "" {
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

func extractGoogleValidationURL(email string, sources ...[]byte) string {
	for _, src := range sources {
		if m := agValidationURLFieldRe.FindSubmatch(src); len(m) == 2 {
			var decoded string
			if json.Unmarshal([]byte(`"`+string(m[1])+`"`), &decoded) == nil {
				if u := sanitizeValidationURL(decoded); u != "" {
					return formatGoogleValidationURL(u, email)
				}
			}
		}
	}
	for _, src := range sources {
		for _, raw := range agGoogleVerifyURLTextRe.FindAllString(string(src), 8) {
			u := sanitizeValidationURL(raw)
			if u != "" && !strings.Contains(strings.ToLower(u), "/oauth2/") {
				return formatGoogleValidationURL(u, email)
			}
		}
	}
	return ""
}

func sanitizeValidationURL(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), `.,;)]}"'`)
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

func isExplicitDenial(e *googleAPIError) bool {
	return e != nil && (e.Reason == "VALIDATION_REQUIRED" || e.Reason == "ACCOUNT_DISABLED" || e.Reason == "SUBSCRIPTION_REQUIRED" || strings.TrimSpace(e.ValidationURL) != "")
}
func isValidationDenial(e *googleAPIError) bool {
	return e != nil && (e.Reason == "VALIDATION_REQUIRED" || strings.TrimSpace(e.ValidationURL) != "" || strings.Contains(e.Message, "Verify your account"))
}
func isSpuriousSubscriptionError(e *googleAPIError, q *Quota) bool {
	return e != nil && q != nil && len(q.Models) > 0 && (e.Reason == "SUBSCRIPTION_REQUIRED" || strings.Contains(strings.ToLower(e.Message), "valid license"))
}
func hasPriorDenialState(acc spi.StoredAccount, pl Payload, q *Quota) bool {
	return acc.RequiresReauth || strings.TrimSpace(pl.ValidationURL) != "" || (q != nil && q.IsForbidden) ||
		pl.ErrorReason == "VALIDATION_REQUIRED" || pl.ErrorReason == "ACCOUNT_DISABLED" || pl.ErrorReason == "SUBSCRIPTION_REQUIRED"
}

func preservePreviousQuota(q, prev *Quota, summaryStale bool) {
	if q == nil || prev == nil {
		return
	}
	if (q.ProjectID != "" && prev.ProjectID != "" && q.ProjectID != prev.ProjectID) ||
		(q.SubscriptionTier != "" && prev.SubscriptionTier != "" && q.SubscriptionTier != prev.SubscriptionTier) {
		return
	}
	q.SubscriptionTier = spi.NonEmptyOr(q.SubscriptionTier, prev.SubscriptionTier)
	q.TierID = spi.NonEmptyOr(q.TierID, prev.TierID)
	q.ProjectID = spi.NonEmptyOr(q.ProjectID, prev.ProjectID)
	q.IsGCPTos = q.IsGCPTos || prev.IsGCPTos
	if len(q.Credits) == 0 && len(prev.Credits) > 0 {
		q.Credits = append([]Credit(nil), prev.Credits...)
	}
	if summaryStale || q.IsForbidden {
		if len(q.Buckets) == 0 && len(prev.Buckets) > 0 {
			q.Buckets = append([]QuotaBucket(nil), prev.Buckets...)
			q.Stale = true
			if prev.UpdatedAt > 0 {
				q.UpdatedAt = prev.UpdatedAt
			}
		}
		if len(q.Models) == 0 && len(prev.Models) > 0 {
			q.Models = append([]ModelQuota(nil), prev.Models...)
			q.Stale = true
		}
	}
}

func buildQuota(modelsPayload, summaryPayload map[string]any, tierLabel, tierID, projectID string, isGCPTos bool, credits []Credit) *Quota {
	q := &Quota{SubscriptionTier: tierLabel, TierID: tierID, ProjectID: projectID, IsGCPTos: isGCPTos, Credits: credits, UpdatedAt: time.Now().UnixMilli()}
	if groups, ok := summaryPayload["groups"].([]any); ok {
		for _, rg := range groups {
			gMap, _ := rg.(map[string]any)
			buckets, _ := gMap["buckets"].([]any)
			for _, rb := range buckets {
				bMap, _ := rb.(map[string]any)
				id := strings.TrimSpace(hostenv.FirstString(bMap, "bucketId"))
				frac, hasFrac := bMap["remainingFraction"].(float64)
				if id == "" || !hasFrac || isRetiredArgonBucket(id) {
					continue
				}
				period := strings.TrimSpace(hostenv.FirstString(bMap, "window"))
				if period == "" {
					if strings.HasSuffix(id, "weekly") {
						period = "weekly"
					} else if strings.HasSuffix(id, "5h") {
						period = "5h"
					}
				}
				groupKey := normalizeAGBucketGroupKey(id, period)
				key := groupKey
				if period != "" {
					key = groupKey + ":" + period
				}
				resetRaw := strings.TrimSpace(hostenv.FirstString(bMap, "resetTime"))
				fc := frac
				q.Buckets = append(q.Buckets, QuotaBucket{
					Key: key, Group: groupKey, Period: period, Label: formatAGBucketLabel(groupKey, period),
					Percentage: int(frac * 100), RemainingFraction: &fc,
					ResetAt: hostenv.ParseTimestampMs(resetRaw), ResetRaw: resetRaw, Exhausted: frac == 0,
				})
			}
		}
	}
	sort.Slice(q.Buckets, func(i, j int) bool { return agBucketOrder(q.Buckets[i].Key) < agBucketOrder(q.Buckets[j].Key) })

	if modelsMap, ok := modelsPayload["models"].(map[string]any); ok {
		for name, ri := range modelsMap {
			low := strings.ToLower(name)
			if strings.Contains(low, "argon") || (!strings.Contains(low, "gemini") && !strings.Contains(low, "claude") && !strings.Contains(low, "carbon") && !strings.Contains(low, "neon") && !strings.Contains(low, "hydrogen") && !strings.Contains(low, "orchestrator") && !strings.Contains(low, "gpt")) {
				continue
			}
			im, _ := ri.(map[string]any)
			qi, ok := im["quotaInfo"].(map[string]any)
			if !ok {
				continue
			}
			frac, _ := qi["remainingFraction"].(float64)
			resetRaw := strings.TrimSpace(hostenv.FirstString(qi, "resetTime"))
			q.Models = append(q.Models, ModelQuota{
				Name: name, DisplayName: spi.NonEmptyOr(hostenv.FirstString(im, "displayName"), name),
				Percentage: int(frac * 100), ResetAt: hostenv.ParseTimestampMs(resetRaw), ResetRaw: resetRaw,
			})
		}
	}
	sort.Slice(q.Models, func(i, j int) bool { return q.Models[i].DisplayName < q.Models[j].DisplayName })
	return q
}

func isRetiredArgonBucket(id string) bool {
	low := strings.ToLower(strings.TrimSpace(id))
	return low == "argon:weekly" || low == "argon:5h" || (strings.HasPrefix(low, "gemini-argon-") && (strings.HasSuffix(low, "-weekly") || strings.HasSuffix(low, "-5h")))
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
