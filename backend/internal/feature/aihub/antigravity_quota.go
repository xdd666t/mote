package aihub

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"sort"
	"strings"
	"time"

	"mote/backend/internal/core/logging"
)

const (
	agDefaultIDEVersion    = "2.25.0"
	agDefaultCloudCodeCL   = "1003475615"
	agDefaultNodeClientVer = "10.3.0"
	agDefaultNodeVer       = "22.21.1"
	agCacheTTL             = 60 * time.Second
)

type agCachedQuota struct {
	UpdatedAt time.Time
	Quota     *AntigravityQuota
}

type agGoogleAPIError struct {
	Code          int
	Message       string
	Reason        string
	ValidationURL string
}

func (r *Runtime) refreshAntigravityAccount(ctx context.Context, accountID string, force bool) error {
	lock := r.lockForAccount(PlatformAntigravity, accountID)
	lock.Lock()
	defer lock.Unlock()

	acc, ok := r.findAntigravityAccount(accountID)
	if !ok {
		return fmt.Errorf("未找到 Antigravity 账号: %s", accountID)
	}

	if !force {
		r.agCacheMu.Lock()
		cached, hit := r.agCache[acc.Email]
		r.agCacheMu.Unlock()
		if hit && time.Since(cached.UpdatedAt) < agCacheTTL && cached.Quota != nil {
			r.applyAntigravityQuota(ctx, accountID, cached.Quota, "", 0, "", "", false)
			return nil
		}
	}

	access, _, _, _, err := r.ensureAntigravityFreshToken(ctx, acc)
	if err != nil {
		lowerErr := strings.ToLower(err.Error())
		reauth := strings.Contains(lowerErr, "invalid_grant")
		reason := "TOKEN_REFRESH_FAILED"
		code := 401
		if reauth {
			reason = "INVALID_GRANT"
		} else if strings.Contains(err.Error(), "未自动发现") || strings.Contains(err.Error(), "未配置") {
			reason = "MISSING_OAUTH_CONFIG"
			code = 0
		}
		r.markAntigravityStaleError(ctx, accountID, logging.RedactSecrets(err.Error()), code, reason, "", reauth)
		return err
	}
	if strings.HasSuffix(acc.Email, "@pending.local") {
		if ui, uErr := r.fetchAntigravityUserInfo(ctx, access); uErr == nil && strings.TrimSpace(ui.Email) != "" {
			r.mu.Lock()
			for i := range r.state.AntigravityAccounts {
				if r.state.AntigravityAccounts[i].ID == accountID {
					r.state.AntigravityAccounts[i].Email = strings.ToLower(strings.TrimSpace(ui.Email))
					if d := ui.displayName(); d != "" {
						r.state.AntigravityAccounts[i].DisplayName = d
					}
					acc.Email = r.state.AntigravityAccounts[i].Email
					break
				}
			}
			_ = r.saveStateLocked(ctx)
			r.mu.Unlock()
		}
	}

	baseURL := r.resolveAntigravityBaseURL(acc.IsGCPTos, acc.ProjectID)
	projectID, tierID, tierLabel, credits := r.loadAntigravityCodeAssist(ctx, baseURL, access, acc.ProjectID)
	effectiveProject := nonEmptyOr(projectID, validAGProjectID(acc.ProjectID))

	modelsPayload, modelsErr := r.postAntigravityCloudCode(ctx, baseURL+"/v1internal:fetchAvailableModels", access, effectiveProject)
	if modelsErr != nil && isExplicitAGDenial(modelsErr) {
		q := &AntigravityQuota{
			SubscriptionTier: tierLabel,
			TierID:           tierID,
			ProjectID:        effectiveProject,
			IsGCPTos:         acc.IsGCPTos,
			IsForbidden:      true,
			Credits:          credits,
			UpdatedAt:        time.Now().UnixMilli(),
		}
		r.applyAntigravityQuota(ctx, accountID, q, modelsErr.Message, modelsErr.Code, modelsErr.Reason, modelsErr.ValidationURL, true)
		return fmt.Errorf("%s", modelsErr.Message)
	}

	summaryPayload, summaryErr := r.postAntigravityCloudCode(ctx, baseURL+"/v1internal:retrieveUserQuotaSummary", access, effectiveProject)
	if modelsErr != nil && summaryErr != nil {
		errObj := summaryErr
		if errObj == nil {
			errObj = modelsErr
		}
		reauth := isExplicitAGDenial(errObj) || errObj.Code == http.StatusUnauthorized
		r.markAntigravityStaleError(ctx, accountID, errObj.Message, errObj.Code, errObj.Reason, errObj.ValidationURL, reauth)
		return fmt.Errorf("%s", errObj.Message)
	}

	quota := buildAntigravityQuota(modelsPayload, summaryPayload, tierLabel, tierID, effectiveProject, acc.IsGCPTos, credits)
	if quota.SubscriptionTier == "" && acc.Quota != nil {
		quota.SubscriptionTier = acc.Quota.SubscriptionTier
	}
	r.agCacheMu.Lock()
	r.agCache[acc.Email] = agCachedQuota{UpdatedAt: time.Now(), Quota: quota}
	r.agCacheMu.Unlock()

	var warnMsg, warnReason, warnURL string
	var warnCode int
	var needsReauth bool
	if summaryErr != nil && isExplicitAGDenial(summaryErr) && !isSpuriousAGSubscriptionError(summaryErr, quota) {
		quota.IsForbidden = true
		warnMsg, warnCode, warnReason, warnURL, needsReauth = summaryErr.Message, summaryErr.Code, summaryErr.Reason, summaryErr.ValidationURL, true
	}
	r.applyAntigravityQuota(ctx, accountID, quota, warnMsg, warnCode, warnReason, warnURL, needsReauth)
	return nil
}

func (r *Runtime) resolveAntigravityBaseURL(isGCPTos bool, projectID string) string {
	if isGCPTos && validAGProjectID(projectID) != "" {
		return strings.TrimRight(r.antigravityProdURL, "/")
	}
	return strings.TrimRight(r.antigravityDailyURL, "/")
}

func validAGProjectID(pid string) string {
	t := strings.TrimSpace(pid)
	if t == "" || t == "aicode-consumers" {
		return ""
	}
	return t
}

func agCloudCodeUA() string {
	osName := runtime.GOOS
	arch := runtime.GOARCH
	return fmt.Sprintf("antigravity/%s (aidev_client; os_type=%s; arch=%s; cl=%s)", agDefaultIDEVersion, osName, arch, agDefaultCloudCodeCL)
}

func agLoadCodeAssistUA() string {
	return fmt.Sprintf("antigravity/%s %s/%s google-api-nodejs-client/%s", agDefaultIDEVersion, runtime.GOOS, runtime.GOARCH, agDefaultNodeClientVer)
}

func agPlatformEnum() string {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "windows/amd64":
		return "WINDOWS_AMD64"
	case "darwin/arm64":
		return "DARWIN_ARM64"
	case "darwin/amd64":
		return "DARWIN_AMD64"
	case "linux/amd64":
		return "LINUX_AMD64"
	case "linux/arm64":
		return "LINUX_ARM64"
	}
	return "PLATFORM_UNSPECIFIED"
}

func (r *Runtime) loadAntigravityCodeAssist(ctx context.Context, baseURL, accessToken, preferredProject string) (projectID, tierID, tierLabel string, credits []AntigravityCredit) {
	meta := map[string]any{
		"ideName":       "antigravity",
		"ideType":       "ANTIGRAVITY",
		"ideVersion":    agDefaultIDEVersion,
		"pluginVersion": "1.0.0",
		"platform":      agPlatformEnum(),
		"updateChannel": "stable",
		"pluginType":    "GEMINI",
	}
	if valid := validAGProjectID(preferredProject); valid != "" {
		meta["duetProject"] = valid
	}
	payload := map[string]any{
		"metadata": meta,
		"mode":     "FULL_ELIGIBILITY_CHECK",
	}
	if valid := validAGProjectID(preferredProject); valid != "" {
		payload["cloudaicompanionProject"] = valid
	}
	reqBytes, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v1internal:loadCodeAssist", bytes.NewReader(reqBytes))
	if err != nil {
		return "", "", "", nil
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", agLoadCodeAssistUA())
	req.Header.Set("x-goog-api-client", "gl-node/"+agDefaultNodeVer)

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return "", "", "", nil
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", "", nil
	}

	var doc struct {
		Project      any `json:"cloudaicompanionProject"`
		PaidTier     *agTierRaw `json:"paidTier"`
		CurrentTier  *agTierRaw `json:"currentTier"`
	}
	if json.Unmarshal(body, &doc) != nil {
		return "", "", "", nil
	}
	projectID = extractAGProjectID(doc.Project)
	if doc.PaidTier != nil {
		tierID = doc.PaidTier.resolvedID()
		for _, c := range doc.PaidTier.AvailableCredits {
			if c.CreditType != "" && c.CreditAmount != "" {
				credits = append(credits, AntigravityCredit{
					CreditType: c.CreditType,
					Amount:     c.CreditAmount,
					MinUsage:   c.MinCreditAmount,
				})
			}
		}
	}
	if tierID == "" && doc.CurrentTier != nil {
		tierID = doc.CurrentTier.resolvedID()
	}
	tierLabel = normalizeAGSubscriptionTier(tierID)
	return projectID, tierID, tierLabel, credits
}

type agTierRaw struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Tag              string `json:"clientExperienceTag"`
	Description      string `json:"description"`
	AvailableCredits []struct {
		CreditType      string `json:"creditType"`
		CreditAmount    string `json:"creditAmount"`
		MinCreditAmount string `json:"minimumCreditAmountForUsage"`
	} `json:"availableCredits"`
}

func (t *agTierRaw) resolvedID() string {
	for _, s := range []string{t.ID, t.Tag, t.Name, t.Description} {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func extractAGProjectID(v any) string {
	switch val := v.(type) {
	case string:
		return validAGProjectID(val)
	case map[string]any:
		if id, ok := val["id"].(string); ok {
			return validAGProjectID(id)
		}
	}
	return ""
}

func normalizeAGSubscriptionTier(raw string) string {
	u := strings.ToUpper(strings.TrimSpace(raw))
	switch {
	case u == "":
		return ""
	case strings.Contains(u, "ULTRA") && strings.Contains(u, "LITE"):
		return "ULTRA LITE"
	case strings.Contains(u, "ULTRA"):
		return "ULTRA"
	case strings.Contains(u, "PRO"):
		return "PRO"
	case strings.Contains(u, "FREE") || strings.Contains(u, "LEGACY"):
		return "FREE"
	default:
		return u
	}
}

func (r *Runtime) postAntigravityCloudCode(ctx context.Context, endpoint, accessToken, projectID string) (map[string]any, *agGoogleAPIError) {
	bodyObj := map[string]any{}
	if projectID != "" {
		bodyObj["project"] = projectID
	}
	rawReq, _ := json.Marshal(bodyObj)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawReq))
	if err != nil {
		return nil, &agGoogleAPIError{Message: err.Error()}
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", agCloudCodeUA())

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, &agGoogleAPIError{Message: "请求 Antigravity Cloud Code 失败: " + err.Error()}
	}
	defer resp.Body.Close()
	rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, parseAGGoogleError(resp.StatusCode, rawResp)
	}
	var out map[string]any
	if err = json.Unmarshal(rawResp, &out); err != nil {
		return nil, &agGoogleAPIError{Code: resp.StatusCode, Message: "解析 Cloud Code 响应失败: " + err.Error()}
	}
	return out, nil
}

func parseAGGoogleError(status int, body []byte) *agGoogleAPIError {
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
				out.ValidationURL = d.Metadata["validation_url"]
			}
		}
	}
	if out.Reason == "" {
		if strings.Contains(out.Message, "Verify your account") {
			out.Reason = "VALIDATION_REQUIRED"
		} else if strings.Contains(out.Message, "Subscription required") {
			out.Reason = "SUBSCRIPTION_REQUIRED"
		}
	}
	return out
}

func isExplicitAGDenial(err *agGoogleAPIError) bool {
	if err == nil {
		return false
	}
	return err.Reason == "VALIDATION_REQUIRED" || err.Reason == "SUBSCRIPTION_REQUIRED" || strings.TrimSpace(err.ValidationURL) != ""
}

func buildAntigravityQuota(
	modelsPayload, summaryPayload map[string]any,
	tierLabel, tierID, projectID string,
	isGCPTos bool,
	credits []AntigravityCredit,
) *AntigravityQuota {
	q := &AntigravityQuota{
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
				bucketID := strings.TrimSpace(firstString(bMap, "bucketId"))
				if bucketID == "" || isRetiredArgonBucket(bucketID) {
					continue
				}
				frac, hasFrac := bMap["remainingFraction"].(float64)
				if !hasFrac {
					continue
				}
				period := strings.TrimSpace(firstString(bMap, "window"))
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
				resetRaw := strings.TrimSpace(firstString(bMap, "resetTime"))
				q.Buckets = append(q.Buckets, AntigravityQuotaBucket{
					Key:        canonicalKey,
					Group:      groupKey,
					Period:     period,
					Label:      formatAGBucketLabel(groupKey, period),
					Percentage: int(frac * 100),
					ResetAt:    parseISO8601Ms(resetRaw),
					ResetRaw:   resetRaw,
					Exhausted:  frac == 0,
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
			resetRaw := strings.TrimSpace(firstString(qInfo, "resetTime"))
			disp := strings.TrimSpace(firstString(infoMap, "displayName"))
			if disp == "" {
				disp = name
			}
			q.Models = append(q.Models, AntigravityModelQuota{
				Name:        name,
				DisplayName: disp,
				Percentage:  int(frac * 100),
				ResetAt:     parseISO8601Ms(resetRaw),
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

func (r *Runtime) applyAntigravityQuota(ctx context.Context, accountID string, quota *AntigravityQuota, errMsg string, errCode int, reason, validationURL string, reauth bool) {
	now := time.Now().UnixMilli()
	r.mu.Lock()
	for i := range r.state.AntigravityAccounts {
		a := &r.state.AntigravityAccounts[i]
		if a.ID == accountID {
			a.Quota = quota
			if quota.ProjectID != "" {
				a.ProjectID = quota.ProjectID
			}
			a.QuotaError = errMsg
			a.QuotaErrorCode = errCode
			a.ErrorReason = reason
			a.ValidationURL = validationURL
			a.RequiresReauth = reauth
			if reauth {
				a.ReauthReason = errMsg
			} else {
				a.ReauthReason = ""
				a.Disabled = false
				a.DisabledReason = ""
			}
			a.LastRefreshedAt = now
			break
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
}

func (r *Runtime) markAntigravityStaleError(ctx context.Context, accountID, errMsg string, errCode int, reason, validationURL string, reauth bool) {
	r.mu.Lock()
	for i := range r.state.AntigravityAccounts {
		a := &r.state.AntigravityAccounts[i]
		if a.ID == accountID {
			if a.Quota != nil {
				a.Quota.Stale = true
			}
			a.QuotaError = errMsg
			a.QuotaErrorCode = errCode
			a.ErrorReason = reason
			a.ValidationURL = validationURL
			if reauth {
				a.RequiresReauth = true
				a.ReauthReason = errMsg
				if reason == "INVALID_GRANT" || strings.Contains(strings.ToLower(errMsg), "invalid_grant") {
					a.Disabled = true
					a.DisabledReason = errMsg
				}
			}
			break
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
}
