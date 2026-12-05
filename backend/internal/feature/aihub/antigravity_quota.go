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

	r.mu.RLock()
	strictCLI := r.state.Settings.AntigravityStrictCLIMode
	r.mu.RUnlock()

	// 优先使用本机官方签名的 agy CLI 隔离查额（对齐 cockpit-tools，最大程度避免私有 HTTP 指纹风控）
	if cliOut, cliErr := r.fetchAntigravityQuotaViaCLI(ctx, acc); cliErr == nil && cliOut != nil && cliOut.Quota != nil {
		if cliOut.RenewedAccess != "" {
			r.persistAntigravityRenewedToken(ctx, accountID, cliOut)
		}
		quota := cliOut.Quota
		if acc.Quota != nil {
			if quota.SubscriptionTier == "" {
				quota.SubscriptionTier = acc.Quota.SubscriptionTier
			}
			if quota.TierID == "" {
				quota.TierID = acc.Quota.TierID
			}
			if quota.ProjectID == "" {
				quota.ProjectID = nonEmptyOr(acc.ProjectID, acc.Quota.ProjectID)
			}
			if !quota.IsGCPTos {
				quota.IsGCPTos = acc.IsGCPTos || acc.Quota.IsGCPTos
			}
			if len(quota.Models) == 0 && len(acc.Quota.Models) > 0 {
				quota.Models = append([]AntigravityModelQuota(nil), acc.Quota.Models...)
			}
			if len(quota.Credits) == 0 && len(acc.Quota.Credits) > 0 {
				quota.Credits = append([]AntigravityCredit(nil), acc.Quota.Credits...)
			}
		}
		r.agCacheMu.Lock()
		r.agCache[acc.Email] = agCachedQuota{UpdatedAt: time.Now(), Quota: quota}
		r.agCacheMu.Unlock()
		r.riskGuard.clearAccountBackoff(PlatformAntigravity, accountID)
		r.applyAntigravityQuota(ctx, accountID, quota, "", 0, "", "", false)
		return nil
	} else if cliErr != nil {
		if !cliErr.FallbackOK {
			reauth := cliErr.Code == "INVALID_GRANT" || cliErr.Code == "SUBSCRIPTION_REQUIRED" || cliErr.Code == "ANTIGRAVITY_QUOTA_AUTH_REQUIRED"
			r.markAntigravityStaleError(ctx, accountID, cliErr.Message, 403, cliErr.Code, "", reauth)
			return cliErr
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
	projectID, tierID, tierLabel, credits := r.loadAntigravityCodeAssist(ctx, baseURL, access, acc.ProjectID)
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
			Credits:          credits,
			UpdatedAt:        time.Now().UnixMilli(),
		}
		r.applyAntigravityQuota(ctx, accountID, q, modelsErr.Message, modelsErr.Code, modelsErr.Reason, modelsErr.ValidationURL, true)
		return fmt.Errorf("%s", modelsErr.Message)
	}

	summaryPayload, summaryErr := r.postAntigravityCloudCode(ctx, baseURL+"/v1internal:retrieveUserQuotaSummary", access, effectiveProject, acc.Email)
	if summaryErr != nil && summaryErr.Code == http.StatusTooManyRequests {
		r.riskGuard.recordRateLimitOrRisk(PlatformAntigravity, accountID, 0, "antigravity_429", true)
	}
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
	} else {
		r.riskGuard.clearAccountBackoff(PlatformAntigravity, accountID)
	}
	r.applyAntigravityQuota(ctx, accountID, quota, warnMsg, warnCode, warnReason, warnURL, needsReauth)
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

func (r *Runtime) loadAntigravityCodeAssist(ctx context.Context, baseURL, accessToken, preferredProject string) (projectID, tierID, tierLabel string, credits []AntigravityCredit) {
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
		return "", "", "", nil
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", r.agLoadCodeAssistUA())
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
