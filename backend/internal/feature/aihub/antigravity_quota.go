package aihub

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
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
	return r.refreshAntigravityAccountWithMode(ctx, accountID, force, true)
}

func (r *Runtime) refreshAntigravityAccountWithMode(ctx context.Context, accountID string, force, isManual bool) error {
	lock := r.lockForAccount(PlatformAntigravity, accountID)
	lock.Lock()
	defer lock.Unlock()

	acc, ok := r.findAntigravityAccount(accountID)
	if !ok {
		return fmt.Errorf("未找到 Antigravity 账号: %s", accountID)
	}
	ctx = r.withAccountProxy(ctx, PlatformAntigravity, accountID)

	if !force && !hasPriorAGDenialState(&acc) && acc.QuotaError == "" && (acc.Quota == nil || !acc.Quota.Stale) {
		r.agCacheMu.Lock()
		cached, hit := r.agCache[acc.Email]
		r.agCacheMu.Unlock()
		if hit && time.Since(cached.UpdatedAt) < agCacheTTL && cached.Quota != nil &&
			!cached.Quota.IsForbidden && !cached.Quota.Stale && len(cached.Quota.Buckets) > 0 {
			r.applyAntigravityQuota(ctx, accountID, cached.Quota, "", 0, "", "", false, false, false)
			return nil
		}
	}

	r.mu.RLock()
	strictCLI := r.state.Settings.AntigravityStrictCLIMode
	r.mu.RUnlock()

	// 保守混合查额：始终优先走本机官方签名 agy CLI；明确拒绝/风控/隔离异常立刻硬熔断，
	// 后台自动巡检彻底禁止回退直连 Go HTTP，仅在手动单刷且本机确无 agy 时允许单次 HTTP 查额。
	if cliOut, cliErr := r.fetchAntigravityQuotaViaCLI(ctx, acc); cliErr == nil && cliOut != nil && cliOut.Quota != nil {
		if cliOut.RenewedAccess != "" {
			r.persistAntigravityRenewedToken(ctx, accountID, cliOut)
		}
		quota := cliOut.Quota
		preservePreviousAGQuota(quota, acc.Quota, len(quota.Buckets) == 0)
		if len(quota.Buckets) > 0 && !quota.Stale {
			r.agCacheMu.Lock()
			r.agCache[acc.Email] = agCachedQuota{UpdatedAt: time.Now(), Quota: quota}
			r.agCacheMu.Unlock()
		}
		r.riskGuard.clearAccountBackoff(PlatformAntigravity, accountID)
		cliStale := len(quota.Buckets) == 0
		r.applyAntigravityQuota(ctx, accountID, quota, "", 0, "", "", false, cliStale, cliStale)
		return nil
	} else if cliErr != nil {
		if !cliErr.FallbackOK {
			isForbidden := cliErr.Code == "VALIDATION_REQUIRED" || cliErr.Code == "ACCOUNT_DISABLED" || cliErr.Code == "SUBSCRIPTION_REQUIRED"
			reauth := isForbidden || cliErr.Code == "INVALID_GRANT" || cliErr.Code == "ANTIGRAVITY_QUOTA_AUTH_REQUIRED"
			errCode := 0
			if isForbidden || cliErr.Code == "INVALID_GRANT" {
				errCode = http.StatusForbidden
			}
			if cliErr.Code == "VALIDATION_REQUIRED" || cliErr.Code == "ACCOUNT_DISABLED" {
				r.riskGuard.recordRateLimitOrRisk(PlatformAntigravity, accountID, 0, strings.ToLower(cliErr.Code), false)
			}
			r.markAntigravityStaleError(ctx, accountID, cliErr.Message, errCode, cliErr.Code, cliErr.ValidationURL, reauth)
			return cliErr
		}
		if !isManual {
			msg := "后台巡检仅允许官方 agy CLI 查额：未检测到本机 agy CLI，已跳过 HTTP 回退以防风控"
			r.markAntigravityStaleError(ctx, accountID, msg, 0, cliErr.Code, "", false)
			return fmt.Errorf("%s", msg)
		}
		if strictCLI {
			msg := "已开启仅官方 agy CLI 安全模式：" + cliErr.Message + "（已禁止回退直连私有 HTTP 接口）"
			r.markAntigravityStaleError(ctx, accountID, msg, 0, cliErr.Code, "", false)
			return fmt.Errorf("%s", msg)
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
	projectID, tierID, tierLabel, credits, codeAssistErr := r.loadAntigravityCodeAssist(ctx, baseURL, access, acc.ProjectID, acc.Email)
	if codeAssistErr != nil {
		if codeAssistErr.Code == http.StatusTooManyRequests {
			r.riskGuard.recordRateLimitOrRisk(PlatformAntigravity, accountID, 0, "antigravity_429", true)
			r.markAntigravityStaleError(ctx, accountID, codeAssistErr.Message, codeAssistErr.Code, "RATE_LIMITED", "", false)
			return fmt.Errorf("%s", codeAssistErr.Message)
		}
		if isExplicitAGDenial(codeAssistErr) {
			r.riskGuard.recordRateLimitOrRisk(PlatformAntigravity, accountID, 0, strings.ToLower(codeAssistErr.Reason), false)
			q := &AntigravityQuota{
				ProjectID:   validAGProjectID(acc.ProjectID),
				IsGCPTos:    acc.IsGCPTos,
				IsForbidden: true,
				Stale:       true,
				UpdatedAt:   time.Now().UnixMilli(),
			}
			preservePreviousAGQuota(q, acc.Quota, true)
			r.applyAntigravityQuota(ctx, accountID, q, codeAssistErr.Message, codeAssistErr.Code, codeAssistErr.Reason, codeAssistErr.ValidationURL, true, true, true)
			return fmt.Errorf("%s", codeAssistErr.Message)
		}
	}
	effectiveProject := nonEmptyOr(projectID, validAGProjectID(acc.ProjectID))

	modelsPayload, modelsErr := r.postAntigravityCloudCode(ctx, baseURL+"/v1internal:fetchAvailableModels", access, effectiveProject, acc.Email)
	if modelsErr != nil && modelsErr.Code == http.StatusTooManyRequests {
		r.riskGuard.recordRateLimitOrRisk(PlatformAntigravity, accountID, 0, "antigravity_429", true)
	}
	if modelsErr != nil && isExplicitAGDenial(modelsErr) {
		q := &AntigravityQuota{
			SubscriptionTier: tierLabel,
			TierID:           tierID,
			ProjectID:        effectiveProject,
			IsGCPTos:         acc.IsGCPTos,
			IsForbidden:      true,
			Stale:            true,
			Credits:          credits,
			UpdatedAt:        time.Now().UnixMilli(),
		}
		preservePreviousAGQuota(q, acc.Quota, true)
		r.applyAntigravityQuota(ctx, accountID, q, modelsErr.Message, modelsErr.Code, modelsErr.Reason, modelsErr.ValidationURL, true, true, true)
		return fmt.Errorf("%s", modelsErr.Message)
	}

	summaryPayload, summaryErr := r.postAntigravityCloudCode(ctx, baseURL+"/v1internal:retrieveUserQuotaSummary", access, effectiveProject, acc.Email)
	if summaryErr != nil && summaryErr.Code == http.StatusTooManyRequests {
		r.riskGuard.recordRateLimitOrRisk(PlatformAntigravity, accountID, 0, "antigravity_429", true)
	}
	if modelsErr != nil && summaryErr != nil {
		errObj := summaryErr
		if !isExplicitAGDenial(errObj) && isExplicitAGDenial(modelsErr) {
			errObj = modelsErr
		}
		if !isExplicitAGDenial(errObj) && isAGValidationDenial(codeAssistErr) {
			errObj = codeAssistErr
		}
		reauth := isExplicitAGDenial(errObj) || errObj.Code == http.StatusUnauthorized
		r.markAntigravityStaleError(ctx, accountID, errObj.Message, errObj.Code, errObj.Reason, errObj.ValidationURL, reauth)
		return fmt.Errorf("%s", errObj.Message)
	}

	quota := buildAntigravityQuota(modelsPayload, summaryPayload, tierLabel, tierID, effectiveProject, acc.IsGCPTos, credits)
	// 对齐 cockpit-tools：只要 retrieveUserQuotaSummary 未返回有效分组配额桶，就标为 summaryStale，
	// 保留上次成功数据与历史验证告警，避免被旧接口 403/空桶洗白。
	summaryStale := len(quota.Buckets) == 0
	if summaryStale {
		quota.Stale = true
	}
	preservePreviousAGQuota(quota, acc.Quota, summaryStale)

	var warnMsg, warnReason, warnURL string
	var warnCode int
	var needsReauth bool

	explicitSummaryDenial := false
	if summaryErr != nil {
		if modelsErr != nil {
			explicitSummaryDenial = isExplicitAGDenial(summaryErr)
		} else {
			explicitSummaryDenial = isAGValidationDenial(summaryErr) ||
				(isExplicitAGDenial(summaryErr) && !isSpuriousAGSubscriptionError(summaryErr, quota))
		}
	}

	switch {
	case explicitSummaryDenial:
		quota.IsForbidden = true
		quota.Stale = true
		warnMsg, warnCode, warnReason, warnURL, needsReauth = summaryErr.Message, summaryErr.Code, summaryErr.Reason, summaryErr.ValidationURL, true
	case summaryStale && isAGValidationDenial(codeAssistErr):
		quota.IsForbidden = true
		quota.Stale = true
		warnMsg, warnCode, warnReason, warnURL, needsReauth = codeAssistErr.Message, codeAssistErr.Code, codeAssistErr.Reason, codeAssistErr.ValidationURL, true
	default:
		if !summaryStale {
			r.riskGuard.clearAccountBackoff(PlatformAntigravity, accountID)
			r.agCacheMu.Lock()
			r.agCache[acc.Email] = agCachedQuota{UpdatedAt: time.Now(), Quota: quota}
			r.agCacheMu.Unlock()
		}
	}
	// 防卡死脱困：当 fetchAvailableModels 正常返回有效模型且无新的验证拒绝，
	// 同时 loadCodeAssist 明确识别为 FREE 或 retrieveUserQuotaSummary 明确改报 SUBSCRIPTION_REQUIRED 时，
	// 允许解除历史 VALIDATION_REQUIRED，避免掉订阅的免费号永久卡死在旧验证态。
	explicitNonValidationFree := modelsErr == nil && len(quota.Models) > 0 &&
		(tierLabel == "FREE" || isSpuriousAGSubscriptionError(summaryErr, quota))
	preserveDenialOnStale := summaryStale && !explicitNonValidationFree
	r.applyAntigravityQuota(ctx, accountID, quota, warnMsg, warnCode, warnReason, warnURL, needsReauth, summaryStale, preserveDenialOnStale)
	return nil
}

func (r *Runtime) persistAntigravityRenewedToken(ctx context.Context, accountID string, out *agyCLIQuotaOutcome) {
	if out == nil || strings.TrimSpace(out.RenewedAccess) == "" {
		return
	}
	accSealed, err := r.sealSecret(out.RenewedAccess)
	if err != nil {
		return
	}
	refSealed, _ := r.sealSecret(out.RenewedRef)
	idSealed, _ := r.sealSecret(out.RenewedIDTok)
	r.mu.Lock()
	for i := range r.state.AntigravityAccounts {
		a := &r.state.AntigravityAccounts[i]
		if a.ID == accountID {
			a.AccessTokenSealed = accSealed
			if refSealed != "" {
				a.RefreshTokenSealed = refSealed
			}
			if idSealed != "" {
				a.IDTokenSealed = idSealed
			}
			if out.RenewedExpiry > 0 {
				a.TokenExpirySec = out.RenewedExpiry
			}
			break
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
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

func (r *Runtime) agCloudCodeUA() string {
	osName := runtime.GOOS
	arch := runtime.GOARCH
	return fmt.Sprintf("antigravity/%s (aidev_client; os_type=%s; arch=%s; cl=%s)", r.detectInstalledAntigravityVersion(), osName, arch, agDefaultCloudCodeCL)
}

func (r *Runtime) agLoadCodeAssistUA() string {
	return fmt.Sprintf("antigravity/%s %s/%s google-api-nodejs-client/%s", r.detectInstalledAntigravityVersion(), runtime.GOOS, runtime.GOARCH, r.detectInstalledGoogleAuthLibVersion())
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

func (r *Runtime) loadAntigravityCodeAssist(ctx context.Context, baseURL, accessToken, preferredProject, email string) (projectID, tierID, tierLabel string, credits []AntigravityCredit, apiErr *agGoogleAPIError) {
	meta := map[string]any{
		"ideName":       "antigravity",
		"ideType":       "ANTIGRAVITY",
		"ideVersion":    r.detectInstalledAntigravityVersion(),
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
		return "", "", "", nil, nil
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", r.agLoadCodeAssistUA())
	req.Header.Set("x-goog-api-client", "gl-node/"+agDefaultNodeVer)

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return "", "", "", nil, nil
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp.StatusCode == http.StatusTooManyRequests {
			return "", "", "", nil, &agGoogleAPIError{Code: http.StatusTooManyRequests, Message: "Google Cloud Code 限流 (HTTP 429)，已进入指数退避冷却", Reason: "RATE_LIMITED"}
		}
		if resp.StatusCode == http.StatusForbidden {
			if parsed := parseAGGoogleError(resp.StatusCode, body, email); isExplicitAGDenial(parsed) {
				return "", "", "", nil, parsed
			}
		}
		return "", "", "", nil, nil
	}

	var doc struct {
		Project     any        `json:"cloudaicompanionProject"`
		PaidTier    *agTierRaw `json:"paidTier"`
		CurrentTier *agTierRaw `json:"currentTier"`
	}
	if json.Unmarshal(body, &doc) != nil {
		return "", "", "", nil, nil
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
	return projectID, tierID, tierLabel, credits, nil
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

func (r *Runtime) postAntigravityCloudCode(ctx context.Context, endpoint, accessToken, projectID, email string) (map[string]any, *agGoogleAPIError) {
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
	req.Header.Set("User-Agent", r.agCloudCodeUA())

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, &agGoogleAPIError{Message: "请求 Antigravity Cloud Code 失败: " + err.Error()}
	}
	defer resp.Body.Close()
	rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, parseAGGoogleError(resp.StatusCode, rawResp, email)
	}
	var out map[string]any
	if err = json.Unmarshal(rawResp, &out); err != nil {
		return nil, &agGoogleAPIError{Code: resp.StatusCode, Message: "解析 Cloud Code 响应失败: " + err.Error()}
	}
	return out, nil
}

func (r *Runtime) applyAntigravityQuota(ctx context.Context, accountID string, quota *AntigravityQuota, errMsg string, errCode int, reason, validationURL string, reauth, summaryStale, preserveDenialOnStale bool) {
	now := time.Now().UnixMilli()
	var updatedCopy storedAntigravityAccount
	var prevQuotaCopy *AntigravityQuota
	var prevAnchorAt int64
	matched := false
	r.mu.Lock()
	for i := range r.state.AntigravityAccounts {
		a := &r.state.AntigravityAccounts[i]
		if a.ID == accountID {
			prevQuota := a.Quota
			prevQuotaCopy = prevQuota
			prevAnchorAt = resolveAGQuotaAnchorAtMs(*a)
			preservePreviousAGQuota(quota, prevQuota, summaryStale)
			preservePriorDenial := preserveDenialOnStale && !reauth && errMsg == "" && hasPriorAGDenialState(a)
			if preservePriorDenial {
				if (prevQuota != nil && prevQuota.IsForbidden) || a.ErrorReason == "VALIDATION_REQUIRED" || strings.TrimSpace(a.ValidationURL) != "" {
					quota.IsForbidden = true
				}
				quota.Stale = true
			}
			a.Quota = quota
			if quota.ProjectID != "" {
				a.ProjectID = quota.ProjectID
			}
			if !preservePriorDenial {
				a.QuotaError = errMsg
				a.QuotaErrorCode = errCode
				a.ErrorReason = reason
				if validationURL != "" {
					a.ValidationURL = validationURL
				} else if !reauth || (reason != "" && reason != "VALIDATION_REQUIRED") {
					a.ValidationURL = ""
				}
				a.RequiresReauth = reauth
				if reauth {
					a.ReauthReason = errMsg
				} else {
					a.ReauthReason = ""
					a.Disabled = false
					a.DisabledReason = ""
				}
			}
			a.LastRefreshedAt = now
			updatedCopy = *a
			matched = true
			break
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
	if matched && !summaryStale && errMsg == "" {
		r.onAntigravityQuotaApplied(updatedCopy, prevQuotaCopy, prevAnchorAt)
	}
}

func (r *Runtime) markAntigravityStaleError(ctx context.Context, accountID, errMsg string, errCode int, reason, validationURL string, reauth bool) {
	r.mu.Lock()
	for i := range r.state.AntigravityAccounts {
		a := &r.state.AntigravityAccounts[i]
		if a.ID == accountID {
			if a.Quota != nil {
				a.Quota.Stale = true
			}
			if reason == "VALIDATION_REQUIRED" || reason == "ACCOUNT_DISABLED" || reason == "SUBSCRIPTION_REQUIRED" || strings.TrimSpace(validationURL) != "" {
				if a.Quota == nil {
					a.Quota = &AntigravityQuota{UpdatedAt: time.Now().UnixMilli()}
				}
				a.Quota.IsForbidden = true
				a.Quota.Stale = true
			}
			a.QuotaError = errMsg
			a.QuotaErrorCode = errCode
			a.ErrorReason = reason
			if strings.TrimSpace(validationURL) != "" {
				a.ValidationURL = validationURL
			} else if reason != "" && reason != "VALIDATION_REQUIRED" && reauth {
				a.ValidationURL = ""
			}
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
