package antigravity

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

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/logging"
)

const (
	agDefaultIDEVersion    = "2.25.0"
	agDefaultCloudCodeCL   = "1003475615"
	agDefaultNodeClientVer = "10.3.0"
	agDefaultNodeVer       = "22.21.1"
	agCacheTTL             = 60 * time.Second
)

type googleAPIError struct {
	Code          int
	Message       string
	Reason        string
	ValidationURL string
}

func (p *Plugin) RefreshAccount(ctx context.Context, acc spi.StoredAccount, force bool) (spi.AccountMutation, error) {
	if p.svc.Proxy != nil {
		ctx = p.svc.Proxy.WithAccountProxy(ctx, PlatformID, acc.ID)
	}
	pl := decodePayload(acc)
	prevQ := decodeQuota(acc)
	creds := p.openCredentials(acc)

	strictCLI := p.loadSettings(ctx).StrictCLIMode
	autoVerify := spi.IsAutoVerifyRefresh(ctx)

	if !force && !autoVerify && !hasPriorDenialState(acc, pl, prevQ) && acc.QuotaError == "" && (prevQ == nil || !prevQ.Stale) {
		p.cacheMu.Lock()
		cached, hit := p.qCache[acc.Identity]
		p.cacheMu.Unlock()
		if hit && time.Since(cached.UpdatedAt) < agCacheTTL && cached.Quota != nil && !cached.Quota.IsForbidden && !cached.Quota.Stale && len(cached.Quota.Buckets) > 0 && (strictCLI || strings.TrimSpace(cached.Quota.SubscriptionTier) != "") {
			return p.buildQuotaMutation(pl, prevQ, cached.Quota, "", 0, "", "", false, false, false), nil
		}
	}

	// 低额预核验/自适应守卫快速路径（未开严格 agy CLI 安全模式）：
	// 直接复用 Go HTTP/2 长连接池单次调用 retrieveUserQuotaSummary（~150~300ms），
	// 跳过 fork agy.exe 子进程（~4.8s）；任一瞬态异常或空桶自动无损回落至 agy CLI。
	if autoVerify && !strictCLI && !pl.PendingOAuth && strings.TrimSpace(creds.RefreshToken) != "" {
		if fastMut, handled, fastErr := p.fastVerifyQuotaHTTP2(ctx, acc, pl, prevQ, creds); handled {
			return fastMut, fastErr
		}
	}

	if cliOut, cliErr := p.fetchQuotaViaCLI(ctx, acc, pl, creds); cliErr == nil && cliOut != nil && cliOut.Quota != nil {
		origAccess, origRefresh, origIDTok := creds.AccessToken, creds.RefreshToken, creds.IDToken
		if cliOut.RenewedAccess != "" {
			creds.AccessToken = cliOut.RenewedAccess
			creds.RefreshToken = spi.NonEmptyOr(cliOut.RenewedRef, creds.RefreshToken)
			creds.IDToken = spi.NonEmptyOr(cliOut.RenewedIDTok, creds.IDToken)
			if cliOut.RenewedExpiry > 0 {
				pl.TokenExpirySec = cliOut.RenewedExpiry
			}
		}
		pl.AgyError = ""
		// agy CLI usage --json 不返回套餐等级；当非严格模式、非低额快核验且本地缺少套餐等级（含 unknown）或用户手动强刷时，
		// 轻量调用官方 loadCodeAssist 补齐 SubscriptionTier/TierID/ProjectID，失败不阻断 CLI 查额。
		if !strictCLI && !autoVerify && isMissingAGTier(cliOut.Quota.SubscriptionTier) &&
			(prevQ == nil || isMissingAGTier(prevQ.SubscriptionTier) || force) {
			p.enrichCLIQuotaTier(ctx, acc, &pl, &creds, cliOut.Quota)
		}
		mut := p.buildQuotaMutation(pl, prevQ, cliOut.Quota, "", 0, "", "", false, len(cliOut.Quota.Buckets) == 0, len(cliOut.Quota.Buckets) == 0)
		if cliOut.RenewedAccess != "" || creds.AccessToken != origAccess || creds.RefreshToken != origRefresh || creds.IDToken != origIDTok {
			sealed := p.sealCredentials(creds)
			mut.CredentialsSealed = &sealed
		}
		if len(cliOut.Quota.Buckets) > 0 && !cliOut.Quota.Stale {
			p.cacheMu.Lock()
			p.qCache[acc.Identity] = cachedQuota{UpdatedAt: time.Now(), Quota: cliOut.Quota}
			p.cacheMu.Unlock()
		}
		p.svc.Host.ClearAccountBackoff(PlatformID, acc.ID)
		return mut, nil
	} else if cliErr != nil {
		pl.AgyError = sanitizeAgyDiagnosticText(cliErr.Code+": "+cliErr.Message, creds.AccessToken, creds.RefreshToken, creds.IDToken)
		if !cliErr.FallbackOK {
			isForbidden := cliErr.Code == "VALIDATION_REQUIRED" || cliErr.Code == "ACCOUNT_DISABLED" || cliErr.Code == "SUBSCRIPTION_REQUIRED"
			reauth := isForbidden || cliErr.Code == "INVALID_GRANT" || cliErr.Code == "ANTIGRAVITY_QUOTA_AUTH_REQUIRED"
			errCode := 0
			if isForbidden || cliErr.Code == "INVALID_GRANT" {
				errCode = http.StatusForbidden
			}
			if cliErr.Code == "VALIDATION_REQUIRED" || cliErr.Code == "ACCOUNT_DISABLED" {
				p.svc.Host.RecordRateLimit(PlatformID, acc.ID, 0, strings.ToLower(cliErr.Code), false)
			}
			return p.buildStaleErrorMutation(pl, prevQ, cliErr.Message, errCode, cliErr.Code, cliErr.ValidationURL, reauth), cliErr
		}
		if strictCLI {
			msg := "已开启仅官方 agy CLI 安全模式：" + cliErr.Message
			return p.buildStaleErrorMutation(pl, prevQ, msg, 0, cliErr.Code, "", false), fmt.Errorf("%s", msg)
		}
	}

	access, _, _, _, err := p.ensureFreshToken(ctx, acc, pl, creds)
	if err != nil {
		lowerErr := strings.ToLower(err.Error())
		reauth := strings.Contains(lowerErr, "invalid_grant")
		reason, code := "TOKEN_REFRESH_FAILED", 401
		if reauth {
			reason = "INVALID_GRANT"
		} else if strings.Contains(err.Error(), "未自动发现") || strings.Contains(err.Error(), "未配置") {
			reason, code = "MISSING_OAUTH_CONFIG", 0
		}
		return p.buildStaleErrorMutation(pl, prevQ, logging.RedactSecrets(err.Error()), code, reason, "", reauth), err
	}

	var identityPtr, displayNamePtr *string
	email := acc.Identity
	if strings.HasSuffix(email, "@pending.local") {
		if ui, uErr := p.fetchUserInfo(ctx, access); uErr == nil && strings.TrimSpace(ui.Email) != "" {
			email = strings.ToLower(strings.TrimSpace(ui.Email))
			identityPtr = &email
			if dn := ui.displayName(); dn != "" {
				displayNamePtr = &dn
			}
		}
	}

	baseURL := p.resolveBaseURL(pl.IsGCPTos, pl.ProjectID)
	projectID, tierID, tierLabel, credits, caErr := p.loadCodeAssist(ctx, baseURL, access, pl.ProjectID, email)
	if caErr != nil {
		if caErr.Code == http.StatusUnauthorized {
			return p.buildStaleErrorMutation(pl, prevQ, caErr.Message, caErr.Code, "UNAUTHENTICATED", "", true), fmt.Errorf("%s", caErr.Message)
		}
		if caErr.Code == http.StatusTooManyRequests {
			p.svc.Host.RecordRateLimit(PlatformID, acc.ID, 0, "antigravity_429", true)
			return p.buildStaleErrorMutation(pl, prevQ, caErr.Message, caErr.Code, "RATE_LIMITED", "", false), fmt.Errorf("%s", caErr.Message)
		}
		if isExplicitDenial(caErr) {
			p.svc.Host.RecordRateLimit(PlatformID, acc.ID, 0, strings.ToLower(caErr.Reason), false)
			q := &Quota{ProjectID: validProjectID(pl.ProjectID), IsGCPTos: pl.IsGCPTos, IsForbidden: true, Stale: true, UpdatedAt: time.Now().UnixMilli()}
			preservePreviousQuota(q, prevQ, true)
			return p.buildQuotaMutation(pl, prevQ, q, caErr.Message, caErr.Code, caErr.Reason, caErr.ValidationURL, true, true, true), fmt.Errorf("%s", caErr.Message)
		}
	}
	effProj := spi.NonEmptyOr(projectID, validProjectID(pl.ProjectID))

	modelsPayload, modelsErr := p.postCloudCode(ctx, baseURL+"/v1internal:fetchAvailableModels", access, effProj, email)
	if modelsErr != nil && modelsErr.Code == http.StatusTooManyRequests {
		p.svc.Host.RecordRateLimit(PlatformID, acc.ID, 0, "antigravity_429", true)
	}
	if modelsErr != nil && isExplicitDenial(modelsErr) {
		q := &Quota{SubscriptionTier: tierLabel, TierID: tierID, ProjectID: effProj, IsGCPTos: pl.IsGCPTos, IsForbidden: true, Stale: true, Credits: credits, UpdatedAt: time.Now().UnixMilli()}
		preservePreviousQuota(q, prevQ, true)
		return p.buildQuotaMutation(pl, prevQ, q, modelsErr.Message, modelsErr.Code, modelsErr.Reason, modelsErr.ValidationURL, true, true, true), fmt.Errorf("%s", modelsErr.Message)
	}

	summaryPayload, summaryErr := p.postCloudCode(ctx, baseURL+"/v1internal:retrieveUserQuotaSummary", access, effProj, email)
	if summaryErr != nil && summaryErr.Code == http.StatusTooManyRequests {
		p.svc.Host.RecordRateLimit(PlatformID, acc.ID, 0, "antigravity_429", true)
	}
	if modelsErr != nil && summaryErr != nil {
		errObj := summaryErr
		if !isExplicitDenial(errObj) && isExplicitDenial(modelsErr) {
			errObj = modelsErr
		}
		if !isExplicitDenial(errObj) && isValidationDenial(caErr) {
			errObj = caErr
		}
		reauth := isExplicitDenial(errObj) || errObj.Code == http.StatusUnauthorized
		return p.buildStaleErrorMutation(pl, prevQ, errObj.Message, errObj.Code, errObj.Reason, errObj.ValidationURL, reauth), fmt.Errorf("%s", errObj.Message)
	}

	quota := buildQuota(modelsPayload, summaryPayload, tierLabel, tierID, effProj, pl.IsGCPTos, credits)
	summaryStale := len(quota.Buckets) == 0
	if summaryStale {
		quota.Stale = true
	}
	preservePreviousQuota(quota, prevQ, summaryStale)

	var warnMsg, warnReason, warnURL string
	var warnCode int
	var needsReauth bool
	explicitSummaryDenial := summaryErr != nil && ((modelsErr != nil && isExplicitDenial(summaryErr)) ||
		(modelsErr == nil && (isValidationDenial(summaryErr) || (isExplicitDenial(summaryErr) && !isSpuriousSubscriptionError(summaryErr, quota)))))
	switch {
	case explicitSummaryDenial:
		quota.IsForbidden, quota.Stale = true, true
		warnMsg, warnCode, warnReason, warnURL, needsReauth = summaryErr.Message, summaryErr.Code, summaryErr.Reason, summaryErr.ValidationURL, true
	case summaryStale && isValidationDenial(caErr):
		quota.IsForbidden, quota.Stale = true, true
		warnMsg, warnCode, warnReason, warnURL, needsReauth = caErr.Message, caErr.Code, caErr.Reason, caErr.ValidationURL, true
	default:
		if !summaryStale {
			p.svc.Host.ClearAccountBackoff(PlatformID, acc.ID)
			p.cacheMu.Lock()
			p.qCache[email] = cachedQuota{UpdatedAt: time.Now(), Quota: quota}
			p.cacheMu.Unlock()
		}
	}
	explicitFree := modelsErr == nil && len(quota.Models) > 0 && (tierLabel == "FREE" || isSpuriousSubscriptionError(summaryErr, quota))
	mut := p.buildQuotaMutation(pl, prevQ, quota, warnMsg, warnCode, warnReason, warnURL, needsReauth, summaryStale, summaryStale && !explicitFree)
	mut.Identity, mut.DisplayName = identityPtr, displayNamePtr
	return mut, nil
}

// fastVerifyQuotaHTTP2 在自动切号预核验路径走常驻 HTTP/2 直连 retrieveUserQuotaSummary，
// 零子进程开销将低额核验从 ~4.8s 压降至 ~150~300ms；遇到 401 自动续期重试一次，遇到瞬态故障返回 handled=false 回落 CLI。
func (p *Plugin) fastVerifyQuotaHTTP2(ctx context.Context, acc spi.StoredAccount, pl Payload, prevQ *Quota, creds Credentials) (spi.AccountMutation, bool, error) {
	baseURL := p.resolveBaseURL(pl.IsGCPTos, pl.ProjectID)
	if p.svc.Host != nil && p.svc.Host.IsolatedHost() && strings.Contains(baseURL, "googleapis.com") {
		return spi.AccountMutation{}, false, nil
	}
	origAccess, origRefresh, origIDTok := creds.AccessToken, creds.RefreshToken, creds.IDToken
	access := strings.TrimSpace(creds.AccessToken)
	nowSec := time.Now().Unix()
	if access == "" || (pl.TokenExpirySec > 0 && pl.TokenExpirySec <= nowSec+60) {
		fresh, ref, idTok, expSec, err := p.ensureFreshToken(ctx, acc, pl, creds)
		if err != nil || strings.TrimSpace(fresh) == "" {
			return spi.AccountMutation{}, false, nil
		}
		access = fresh
		creds.AccessToken = fresh
		creds.RefreshToken = spi.NonEmptyOr(ref, creds.RefreshToken)
		creds.IDToken = spi.NonEmptyOr(idTok, creds.IDToken)
		if expSec > 0 {
			pl.TokenExpirySec = expSec
		}
	}
	effProj := validProjectID(pl.ProjectID)
	if effProj == "" && prevQ != nil {
		effProj = validProjectID(prevQ.ProjectID)
	}
	email := acc.Identity
	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	summaryPayload, summaryErr := p.postCloudCode(reqCtx, baseURL+"/v1internal:retrieveUserQuotaSummary", access, effProj, email)
	if summaryErr != nil && summaryErr.Code == http.StatusUnauthorized {
		if tok, _, tErr := p.refreshToken(reqCtx, creds.RefreshToken); tErr == nil && strings.TrimSpace(tok.AccessToken) != "" {
			access = tok.AccessToken
			creds.AccessToken = tok.AccessToken
			creds.RefreshToken = spi.NonEmptyOr(tok.RefreshToken, creds.RefreshToken)
			creds.IDToken = spi.NonEmptyOr(tok.IDToken, creds.IDToken)
			if tok.ExpiresIn > 0 {
				pl.TokenExpirySec = time.Now().Unix() + tok.ExpiresIn
			}
			summaryPayload, summaryErr = p.postCloudCode(reqCtx, baseURL+"/v1internal:retrieveUserQuotaSummary", access, effProj, email)
		}
	}
	if summaryErr != nil {
		if summaryErr.Code == http.StatusTooManyRequests {
			p.svc.Host.RecordRateLimit(PlatformID, acc.ID, 0, "antigravity_429", true)
			return p.buildStaleErrorMutation(pl, prevQ, summaryErr.Message, summaryErr.Code, "RATE_LIMITED", "", false), true, fmt.Errorf("%s", summaryErr.Message)
		}
		if isExplicitDenial(summaryErr) {
			p.svc.Host.RecordRateLimit(PlatformID, acc.ID, 0, strings.ToLower(summaryErr.Reason), false)
			q := &Quota{ProjectID: effProj, IsGCPTos: pl.IsGCPTos, IsForbidden: true, Stale: true, UpdatedAt: time.Now().UnixMilli()}
			preservePreviousQuota(q, prevQ, true)
			return p.buildQuotaMutation(pl, prevQ, q, summaryErr.Message, summaryErr.Code, summaryErr.Reason, summaryErr.ValidationURL, true, true, true), true, fmt.Errorf("%s", summaryErr.Message)
		}
		return spi.AccountMutation{}, false, nil
	}

	var tierLabel, tierID string
	var credits []Credit
	if prevQ != nil {
		tierLabel, tierID, credits = prevQ.SubscriptionTier, prevQ.TierID, prevQ.Credits
	}
	quota := buildQuota(nil, summaryPayload, tierLabel, tierID, effProj, pl.IsGCPTos, credits)
	if len(quota.Buckets) == 0 {
		return spi.AccountMutation{}, false, nil
	}
	pl.AgyError = ""
	mut := p.buildQuotaMutation(pl, prevQ, quota, "", 0, "", "", false, false, false)
	if creds.AccessToken != origAccess || creds.RefreshToken != origRefresh || creds.IDToken != origIDTok {
		sealed := p.sealCredentials(creds)
		mut.CredentialsSealed = &sealed
	}
	p.svc.Host.ClearAccountBackoff(PlatformID, acc.ID)
	p.cacheMu.Lock()
	p.qCache[email] = cachedQuota{UpdatedAt: time.Now(), Quota: quota}
	p.cacheMu.Unlock()
	return mut, true, nil
}

func (p *Plugin) buildQuotaMutation(pl Payload, prevQ, q *Quota, errMsg string, errCode int, reason, valURL string, reauth, summaryStale, preserveDenial bool) spi.AccountMutation {
	preservePreviousQuota(q, prevQ, summaryStale)
	if q.ProjectID != "" {
		pl.ProjectID = q.ProjectID
	}
	keepPrior := preserveDenial && !reauth && errMsg == "" && (pl.ErrorReason == "VALIDATION_REQUIRED" || pl.ValidationURL != "" || (prevQ != nil && prevQ.IsForbidden))
	if keepPrior {
		q.IsForbidden, q.Stale = true, true
		return spi.AccountMutation{Payload: hostenv.MustMarshalJSON(pl), Quota: hostenv.MustMarshalJSON(q), TouchedRefreshed: true}
	}
	pl.QuotaErrorCode, pl.ErrorReason = errCode, reason
	if valURL != "" {
		pl.ValidationURL = valURL
	} else if !reauth || (reason != "" && reason != "VALIDATION_REQUIRED") {
		pl.ValidationURL = ""
	}
	mut := spi.AccountMutation{
		RequiresReauth: hostenv.BoolPtr(reauth),
		QuotaError:     hostenv.StrPtr(errMsg),
		Payload:        hostenv.MustMarshalJSON(pl),
		Quota:          hostenv.MustMarshalJSON(q),
		TouchedRefreshed: true,
	}
	if reauth {
		mut.ReauthReason = hostenv.StrPtr(errMsg)
	} else {
		mut.ReauthReason = hostenv.StrPtr("")
		mut.Status = hostenv.StrPtr("active")
	}
	return mut
}

func (p *Plugin) buildStaleErrorMutation(pl Payload, prevQ *Quota, errMsg string, errCode int, reason, valURL string, reauth bool) spi.AccountMutation {
	q := prevQ
	if q != nil {
		cp := *q
		cp.Stale = true
		q = &cp
	}
	if reason == "VALIDATION_REQUIRED" || reason == "ACCOUNT_DISABLED" || reason == "SUBSCRIPTION_REQUIRED" || strings.TrimSpace(valURL) != "" {
		if q == nil {
			q = &Quota{UpdatedAt: time.Now().UnixMilli()}
		}
		q.IsForbidden, q.Stale = true, true
	}
	pl.QuotaErrorCode, pl.ErrorReason = errCode, reason
	if strings.TrimSpace(valURL) != "" {
		pl.ValidationURL = valURL
	} else if reason != "" && reason != "VALIDATION_REQUIRED" && reauth {
		pl.ValidationURL = ""
	}
	mut := spi.AccountMutation{QuotaError: hostenv.StrPtr(errMsg), Payload: hostenv.MustMarshalJSON(pl)}
	if q != nil {
		mut.Quota = hostenv.MustMarshalJSON(q)
	}
	if reauth {
		mut.RequiresReauth = hostenv.BoolPtr(true)
		mut.ReauthReason = hostenv.StrPtr(errMsg)
		if reason == "INVALID_GRANT" || reason == "ACCOUNT_DISABLED" || strings.Contains(strings.ToLower(errMsg), "invalid_grant") {
			mut.Status = hostenv.StrPtr("disabled")
		}
	}
	return mut
}

func (p *Plugin) resolveBaseURL(isGCPTos bool, projectID string) string {
	if isGCPTos && validProjectID(projectID) != "" {
		return strings.TrimRight(p.ProdURL, "/")
	}
	return strings.TrimRight(p.DailyURL, "/")
}

func validProjectID(pid string) string {
	t := strings.TrimSpace(pid)
	if t == "" || t == "aicode-consumers" {
		return ""
	}
	return t
}

func (p *Plugin) enrichCLIQuotaTier(ctx context.Context, acc spi.StoredAccount, pl *Payload, creds *Credentials, q *Quota) {
	if q == nil || pl == nil || creds == nil {
		return
	}
	baseURL := p.resolveBaseURL(pl.IsGCPTos, pl.ProjectID)
	if p.svc.Host != nil && p.svc.Host.IsolatedHost() && strings.Contains(baseURL, "googleapis.com") {
		return
	}
	access := strings.TrimSpace(creds.AccessToken)
	if access == "" || (pl.TokenExpirySec > 0 && pl.TokenExpirySec <= time.Now().Unix()+60) {
		fresh, ref, idTok, expSec, err := p.ensureFreshToken(ctx, acc, *pl, *creds)
		if err != nil || strings.TrimSpace(fresh) == "" {
			return
		}
		access = fresh
		creds.AccessToken = fresh
		creds.RefreshToken = spi.NonEmptyOr(ref, creds.RefreshToken)
		creds.IDToken = spi.NonEmptyOr(idTok, creds.IDToken)
		if expSec > 0 {
			pl.TokenExpirySec = expSec
		}
	}
	caCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	projectID, tierID, tierLabel, credits, caErr := p.loadCodeAssist(caCtx, baseURL, access, pl.ProjectID, acc.Identity)
	if caErr != nil {
		return
	}
	if projectID != "" {
		q.ProjectID = projectID
		pl.ProjectID = projectID
	}
	if tierID != "" {
		q.TierID = tierID
	}
	if tierLabel != "" {
		q.SubscriptionTier = tierLabel
	}
	if len(q.Credits) == 0 && len(credits) > 0 {
		q.Credits = credits
	}
}

func (p *Plugin) loadCodeAssist(ctx context.Context, baseURL, access, preferredProject, email string) (projectID, tierID, tierLabel string, credits []Credit, apiErr *googleAPIError) {
	meta := map[string]any{
		"ideName": "antigravity", "ideType": "ANTIGRAVITY", "ideVersion": p.detectInstalledIDEVersion(),
		"pluginVersion": "1.0.0", "platform": agPlatformEnum(), "updateChannel": "stable", "pluginType": "GEMINI",
	}
	payload := map[string]any{"metadata": meta, "mode": "FULL_ELIGIBILITY_CHECK"}
	if valid := validProjectID(preferredProject); valid != "" {
		meta["duetProject"] = valid
		payload["cloudaicompanionProject"] = valid
	}
	reqBytes, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v1internal:loadCodeAssist", bytes.NewReader(reqBytes))
	if err != nil {
		return "", "", "", nil, nil
	}
	req.Header.Set("Authorization", "Bearer "+access)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", fmt.Sprintf("antigravity/%s %s/%s google-api-nodejs-client/%s", p.detectInstalledIDEVersion(), runtime.GOOS, runtime.GOARCH, p.detectInstalledGoogleAuthLibVersion()))
	req.Header.Set("x-goog-api-client", "gl-node/"+agDefaultNodeVer)
	resp, err := p.svc.Host.HTTPClient().Do(req)
	if err != nil {
		return "", "", "", nil, nil
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp.StatusCode == http.StatusUnauthorized {
			return "", "", "", nil, &googleAPIError{Code: http.StatusUnauthorized, Message: "Google Cloud Code 授权已失效 (HTTP 401)", Reason: "UNAUTHENTICATED"}
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			return "", "", "", nil, &googleAPIError{Code: http.StatusTooManyRequests, Message: "Google Cloud Code 限流 (HTTP 429)", Reason: "RATE_LIMITED"}
		}
		if resp.StatusCode == http.StatusForbidden {
			if parsed := parseGoogleError(resp.StatusCode, body, email); isExplicitDenial(parsed) {
				return "", "", "", nil, parsed
			}
		}
		return "", "", "", nil, nil
	}
	var doc struct {
		Project     any       `json:"cloudaicompanionProject"`
		PaidTier    *tierRaw  `json:"paidTier"`
		CurrentTier *tierRaw  `json:"currentTier"`
	}
	if json.Unmarshal(body, &doc) != nil {
		return "", "", "", nil, nil
	}
	switch val := doc.Project.(type) {
	case string:
		projectID = validProjectID(val)
	case map[string]any:
		if id, ok := val["id"].(string); ok {
			projectID = validProjectID(id)
		}
	}
	if doc.PaidTier != nil {
		if cand := doc.PaidTier.resolvedID(); !isMissingAGTier(cand) {
			tierID = cand
		}
		for _, c := range doc.PaidTier.AvailableCredits {
			if c.CreditType != "" && c.CreditAmount != "" {
				credits = append(credits, Credit{CreditType: c.CreditType, Amount: c.CreditAmount, MinUsage: c.MinCreditAmount})
			}
		}
	}
	if isMissingAGTier(tierID) && doc.CurrentTier != nil {
		if cand := doc.CurrentTier.resolvedID(); !isMissingAGTier(cand) {
			tierID = cand
		}
	}
	return projectID, tierID, normalizeSubscriptionTier(tierID), credits, nil
}

type tierRaw struct {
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

func (t *tierRaw) resolvedID() string {
	for _, s := range []string{t.ID, t.Tag, t.Name, t.Description} {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func (p *Plugin) postCloudCode(ctx context.Context, endpoint, access, projectID, email string) (map[string]any, *googleAPIError) {
	bodyObj := map[string]any{}
	if projectID != "" {
		bodyObj["project"] = projectID
	}
	rawReq, _ := json.Marshal(bodyObj)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawReq))
	if err != nil {
		return nil, &googleAPIError{Message: err.Error()}
	}
	req.Header.Set("Authorization", "Bearer "+access)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", fmt.Sprintf("antigravity/%s (aidev_client; os_type=%s; arch=%s; cl=%s)", p.detectInstalledIDEVersion(), runtime.GOOS, runtime.GOARCH, agDefaultCloudCodeCL))
	resp, err := p.svc.Host.HTTPClient().Do(req)
	if err != nil {
		return nil, &googleAPIError{Message: "请求 Antigravity Cloud Code 失败: " + err.Error()}
	}
	defer resp.Body.Close()
	rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, parseGoogleError(resp.StatusCode, rawResp, email)
	}
	var out map[string]any
	if err = json.Unmarshal(rawResp, &out); err != nil {
		return nil, &googleAPIError{Code: resp.StatusCode, Message: "解析 Cloud Code 响应失败: " + err.Error()}
	}
	return out, nil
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
	default:
		return "PLATFORM_UNSPECIFIED"
	}
}

func isMissingAGTier(raw string) bool {
	u := strings.ToUpper(strings.TrimSpace(raw))
	return u == "" || u == "UNKNOWN"
}

func normalizeSubscriptionTier(raw string) string {
	u := strings.ToUpper(strings.TrimSpace(raw))
	switch {
	case u == "" || u == "UNKNOWN":
		return ""
	case strings.Contains(u, "ULTRA") && (strings.Contains(u, "LITE") || strings.Contains(u, "5X")):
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
