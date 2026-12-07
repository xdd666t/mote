package workbuddy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/logging"
)

const (
	wbResourcePageSize      = 200
	wbResourceMaxPages      = 10
	wbResourceMaxRespBytes  = 2 * 1024 * 1024
	wbResourceMaxGroupBytes = 4 * 1024 * 1024
	wbResourceTotalTimeout  = 30 * time.Second
)

func (p *Plugin) RefreshAccount(ctx context.Context, acc spi.StoredAccount, _ bool) (spi.AccountMutation, error) {
	if p.svc.Proxy != nil {
		ctx = p.svc.Proxy.WithAccountProxy(ctx, PlatformID, acc.ID)
	}
	pl := decodePayload(acc)
	creds := p.openCredentials(acc)
	access, refresh, domain := strings.TrimSpace(creds.AccessToken), strings.TrimSpace(creds.RefreshToken), pl.Domain
	if access == "" {
		return spi.AccountMutation{}, errors.New("WorkBuddy 账号缺少 accessToken")
	}

	refreshedOnce, credsChanged := false, false
	var tokenRefreshErr error
	tryRefresh := func() bool {
		if refresh == "" || refreshedOnce {
			return false
		}
		refreshedOnce = true
		tokData, err := p.refreshToken(ctx, pl.Partition, access, refresh, domain)
		if err != nil {
			tokenRefreshErr = err
			return false
		}
		if na := hostenv.FirstString(tokData, "accessToken", "access_token"); na != "" {
			access, creds.AccessToken, credsChanged = na, na, true
		}
		if nr := hostenv.FirstString(tokData, "refreshToken", "refresh_token"); nr != "" {
			refresh, creds.RefreshToken, credsChanged = nr, nr, true
		}
		if nd := hostenv.FirstString(tokData, "domain"); nd != "" {
			domain, pl.Domain = nd, nd
		}
		if ne := parseWBTokenExpiryMs(tokData); ne > 0 {
			pl.ExpiresAt = ne
		}
		return credsChanged
	}
	if pl.ExpiresAt > 0 && time.Now().UnixMilli() >= pl.ExpiresAt-10*60*1000 {
		tryRefresh()
	}

	var idPtr, dnPtr *string
	if prof, pErr := p.fetchProfileStrict(ctx, pl, access, domain); pErr == nil {
		if prof.Nickname != "" {
			pl.Nickname = prof.Nickname
			dnPtr = hostenv.StrPtr(prof.Nickname)
		}
		if prof.EnterpriseName != "" {
			pl.EnterpriseName = prof.EnterpriseName
		}
		if prof.Email != "" && (!strings.Contains(acc.Identity, "@") || strings.Contains(prof.Email, "@")) {
			idPtr = hostenv.StrPtr(prof.Email)
		}
		if prof.ProfileRaw != nil {
			if b, err := json.Marshal(prof.ProfileRaw); err == nil {
				creds.ProfileRaw, credsChanged = string(b), true
			}
		}
	}

	entID := strings.TrimSpace(pl.EnterpriseID)
	queryBilling := func() (map[string]any, map[string]any, map[string]any, error) {
		var dosage, payment map[string]any
		if specForPartition(pl.Partition).IsCN {
			dosage, _ = p.postBilling(ctx, pl.Partition, "/v2/billing/meter/get-dosage-notify", map[string]any{}, access, pl.UID, entID, domain)
			payment, _ = p.postBilling(ctx, pl.Partition, "/v2/billing/meter/get-payment-type", map[string]any{}, access, pl.UID, entID, domain)
		}
		if entID != "" {
			entDoc, eErr := p.postBilling(ctx, pl.Partition, "/v2/billing/meter/get-enterprise-user-usage", map[string]any{}, access, pl.UID, entID, domain)
			if eErr != nil {
				return dosage, payment, nil, eErr
			}
			return dosage, payment, wrapWBEnterpriseUsage(entDoc), nil
		}
		res, rErr := p.fetchResourceV59(ctx, pl.Partition, access, pl.UID, domain)
		return dosage, payment, res, rErr
	}
	dosageDoc, paymentDoc, resDoc, resErr := queryBilling()
	if resErr != nil && isWBQuotaUnauthorizedError(resErr.Error()) && tryRefresh() {
		dosageDoc, paymentDoc, resDoc, resErr = queryBilling()
	} else if resErr != nil && isWBTransientBillingError(resErr) {
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
			dosageDoc, paymentDoc, resDoc, resErr = queryBilling()
		}
	}
	if resErr != nil && isWBQuotaRateLimitedError(resErr.Error()) {
		p.svc.Host.RecordRateLimit(PlatformID, acc.ID, 0, "workbuddy_429", true)
	} else if resErr == nil {
		p.svc.Host.ClearAccountBackoff(PlatformID, acc.ID)
	}
	if specForPartition(pl.Partition).IsCN {
		if chk, cErr := p.fetchCheckinStatus(ctx, access, pl.UID, entID, domain); cErr == nil {
			pl.Checkin = &chk
		}
	}

	nowMs := time.Now().UnixMilli()
	var profileMap map[string]any
	if creds.ProfileRaw != "" {
		_ = json.Unmarshal([]byte(creds.ProfileRaw), &profileMap)
	}
	quota := buildWorkBuddyQuota(resDoc, dosageDoc, paymentDoc, profileMap, nowMs)
	if resErr == nil && resDoc != nil {
		bundle := map[string]any{"userResource": resDoc}
		if dosageDoc != nil {
			bundle["dosage"] = dosageDoc
		}
		if paymentDoc != nil {
			bundle["paymentType"] = paymentDoc
		}
		if b, err := json.Marshal(bundle); err == nil {
			creds.QuotaRaw, credsChanged = string(b), true
		}
		if quota.PaymentType != "" {
			pl.PaymentType = quota.PaymentType
		}
	}

	var errMsg string
	reauth := false
	if resErr != nil {
		var classified string
		reauth, classified = classifyQuotaRefreshError(tokenRefreshErr, resErr, refresh != "")
		errMsg = logging.RedactSecrets(classified)
	}
	mut := spi.AccountMutation{
		Identity: idPtr, DisplayName: dnPtr,
		QuotaError: hostenv.StrPtr(errMsg), Payload: hostenv.MustMarshalJSON(pl), TouchedRefreshed: true,
	}
	if resErr == nil {
		mut.RequiresReauth = hostenv.BoolPtr(false)
		mut.ReauthReason = hostenv.StrPtr("")
		mut.Quota = hostenv.MustMarshalJSON(quota)
	} else {
		if reauth {
			mut.RequiresReauth = hostenv.BoolPtr(true)
			mut.ReauthReason = hostenv.StrPtr(errMsg)
		}
		if len(acc.Quota) == 0 {
			mut.Quota = hostenv.MustMarshalJSON(quota)
		}
	}
	if credsChanged {
		sealed := p.sealCredentials(creds)
		mut.CredentialsSealed = &sealed
	}
	return mut, resErr
}

func (p *Plugin) fetchResourceV59(ctx context.Context, partition, access, uid, domain string) (map[string]any, error) {
	reqCtx, cancel := context.WithTimeout(ctx, wbResourceTotalTimeout)
	defer cancel()
	dateStr := time.Now().Format("2006-01-02")
	var (
		wg          sync.WaitGroup
		summaryData map[string]any
		paidItems   []any
		freeItems   []any
		errMu       sync.Mutex
		firstErr    error
	)
	recErr := func(err error) {
		if err == nil {
			return
		}
		errMu.Lock()
		if firstErr == nil {
			firstErr = err
			cancel()
		}
		errMu.Unlock()
	}
	wg.Add(3)
	go func() {
		defer wg.Done()
		d, _, err := p.postMeterRoute(reqCtx, partition, "get-user-resource-summary", map[string]any{}, access, uid, domain)
		if err != nil {
			recErr(err)
			return
		}
		summaryData = d
	}()
	go func() {
		defer wg.Done()
		items, err := p.fetchMeterPackageGroup(reqCtx, partition, true, dateStr, access, uid, domain)
		if err != nil {
			recErr(err)
			return
		}
		paidItems = items
	}()
	go func() {
		defer wg.Done()
		items, err := p.fetchMeterPackageGroup(reqCtx, partition, false, dateStr, access, uid, domain)
		if err != nil {
			recErr(err)
			return
		}
		freeItems = items
	}()
	wg.Wait()
	if firstErr != nil {
		if errors.Is(reqCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
			return nil, errors.New("BUDDY_RESOURCE_TIMEOUT")
		}
		return nil, firstErr
	}
	if summaryData == nil {
		return nil, errors.New("BUDDY_RESOURCE_SUMMARY_MISSING")
	}
	if !specForPartition(partition).IsCN {
		if pkgs, ok := summaryData["Packages"].([]any); !ok || pkgs == nil {
			if pkgsAlt, okAlt := summaryData["packages"].([]any); !okAlt || pkgsAlt == nil {
				return nil, errors.New("BUDDY_RESOURCE_SUMMARY_MISSING")
			}
		}
	}
	return mergeWBResourceV59(summaryData, paidItems, freeItems), nil
}

func (p *Plugin) postMeterRoute(ctx context.Context, partition, route string, body map[string]any, access, uid, domain string) (map[string]any, int, error) {
	spec := specForPartition(partition)
	maxAttempts := 1
	if !spec.IsCN {
		maxAttempts = 2
	}
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			timer := time.NewTimer(150 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, 0, ctx.Err()
			case <-timer.C:
			}
		}
		req, err := p.newRequestFor(ctx, partition, http.MethodPost, "/billing/meter/"+route, body, access, uid, "", domain, false)
		if err != nil {
			return nil, 0, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Accept-Language", spec.AcceptLang)
		resp, err := p.svc.Host.HTTPClient().Do(req)
		if err != nil {
			lastErr = fmt.Errorf("BUDDY_RESOURCE_NETWORK: %w", err)
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			lastErr = fmt.Errorf("BUDDY_RESOURCE_HTTP: %s %d", route, resp.StatusCode)
			if resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests {
				continue
			}
			return nil, 0, lastErr
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, wbResourceMaxRespBytes+1))
		_ = resp.Body.Close()
		if readErr != nil || len(raw) > wbResourceMaxRespBytes {
			return nil, 0, errors.New("BUDDY_RESOURCE_RESPONSE_LIMIT")
		}
		var doc map[string]any
		if err = json.Unmarshal(raw, &doc); err != nil {
			return nil, 0, fmt.Errorf("BUDDY_RESOURCE_JSON: %w", err)
		}
		if code, ok := hostenv.JSONInt64Field(doc, "code"); ok && code != 0 && code != 200 {
			return nil, 0, fmt.Errorf("BUDDY_RESOURCE_API: %s %d", route, code)
		}
		data, ok := doc["data"].(map[string]any)
		if !ok || data == nil {
			return nil, 0, errors.New("BUDDY_RESOURCE_DATA_MISSING")
		}
		return data, len(raw), nil
	}
	return nil, 0, lastErr
}

func (p *Plugin) fetchMeterPackageGroup(ctx context.Context, partition string, paid bool, dateStr, access, uid, domain string) ([]any, error) {
	route, codes := "get-user-resource-free-packages", wbFreePackageCodes
	if paid {
		route, codes = "get-user-resource-paid-packages", wbPaidPackageCodes
	}
	var items []any
	var totalCount int64
	hasTotal, totalBytes := false, 0
	for page := 1; page <= wbResourceMaxPages; page++ {
		body := map[string]any{"PageNumber": page, "PageSize": wbResourcePageSize, "PackageCodes": codes, "Status": []int{0, 3}}
		if paid {
			body["NeedRenewInfo"] = true
		} else {
			body["SlicePeriodStartTime"], body["SlicePeriodEndTime"] = dateStr+" 00:00:00", dateStr+" 23:59:59"
		}
		data, size, err := p.postMeterRoute(ctx, partition, route, body, access, uid, domain)
		if err != nil {
			return nil, err
		}
		totalBytes += size
		if totalBytes > wbResourceMaxGroupBytes {
			return nil, errors.New("BUDDY_RESOURCE_GROUP_LIMIT")
		}
		var accounts []any
		if rawAccs, exists := data["Accounts"]; exists && rawAccs != nil {
			arr, ok := rawAccs.([]any)
			if !ok {
				return nil, errors.New("BUDDY_RESOURCE_ACCOUNTS_INVALID")
			}
			accounts = arr
		}
		if len(accounts) > wbResourcePageSize {
			return nil, errors.New("BUDDY_RESOURCE_PAGE_LIMIT")
		}
		if rt, ok := data["TotalCount"]; ok && rt != nil {
			switch v := rt.(type) {
			case float64:
				if v > 0 && !hasTotal {
					totalCount, hasTotal = int64(v), true
				}
			case string:
				if n, e := strconv.ParseInt(strings.TrimSpace(v), 10, 64); e == nil && n > 0 && !hasTotal {
					totalCount, hasTotal = n, true
				}
			}
		}
		if hasTotal && totalCount > int64(wbResourcePageSize*wbResourceMaxPages) {
			return nil, errors.New("BUDDY_RESOURCE_PAGE_LIMIT")
		}
		items = append(items, accounts...)
		if hasTotal {
			if int64(len(items)) >= totalCount {
				return items, nil
			}
			if len(accounts) == 0 {
				return nil, errors.New("BUDDY_RESOURCE_INCOMPLETE")
			}
		} else if len(accounts) < wbResourcePageSize {
			return items, nil
		}
	}
	return nil, errors.New("BUDDY_RESOURCE_INCOMPLETE")
}

func (p *Plugin) postBilling(ctx context.Context, partition, path string, body any, access, uid, entID, domain string) (map[string]any, error) {
	req, err := p.newRequestFor(ctx, partition, http.MethodPost, path, body, access, uid, entID, domain, false)
	if err != nil {
		return nil, err
	}
	resp, err := p.svc.Host.HTTPClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 %s 失败: %w", path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	var doc map[string]any
	if err = json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("解析 %s 响应失败 (http=%d): %w", path, resp.StatusCode, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("请求 %s 失败 (http=%d): %s", path, resp.StatusCode, spi.NonEmptyOr(hostenv.FirstString(doc, "message", "msg"), "unknown"))
	}
	if code, ok := hostenv.JSONInt64Field(doc, "code"); ok && code != 0 && code != 200 {
		return nil, fmt.Errorf("请求 %s 失败 (code=%d): %s", path, code, spi.NonEmptyOr(hostenv.FirstString(doc, "message", "msg"), "unknown"))
	}
	return doc, nil
}

func classifyQuotaRefreshError(tokenRefreshErr, quotaErr error, hasRefreshToken bool) (bool, string) {
	if quotaErr == nil {
		return false, ""
	}
	qText := quotaErr.Error()
	if !isWBQuotaUnauthorizedError(qText) {
		return false, qText
	}
	if !hasRefreshToken {
		return true, "WORKBUDDY_REAUTH_REQUIRED: 登录凭据已失效且无刷新令牌，请重新登录"
	}
	if tokenRefreshErr != nil {
		low := strings.ToLower(tokenRefreshErr.Error())
		if strings.Contains(low, "invalid_grant") || strings.Contains(low, "refresh token revoked") || strings.Contains(low, "code=12153") {
			return true, "WORKBUDDY_REAUTH_REQUIRED: WorkBuddy 刷新令牌已撤销，请重新登录"
		}
	}
	return false, qText
}

func isWBQuotaUnauthorizedError(errText string) bool {
	return (strings.HasPrefix(errText, "BUDDY_RESOURCE_HTTP: ") && strings.HasSuffix(strings.TrimSpace(errText), " 401")) ||
		strings.Contains(strings.ToLower(errText), "http=401")
}

func isWBQuotaRateLimitedError(errText string) bool {
	return (strings.HasPrefix(errText, "BUDDY_RESOURCE_HTTP: ") && strings.HasSuffix(strings.TrimSpace(errText), " 429")) ||
		strings.Contains(strings.ToLower(errText), "http=429")
}

func isWBTransientBillingError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	if isWBQuotaUnauthorizedError(msg) {
		return false
	}
	low := strings.ToLower(msg)
	for _, kw := range []string{
		"buddy_resource_network", "buddy_resource_timeout", " 408", " 429", " 500", " 502", " 503", " 504",
		"http=408", "http=429", "http=500", "http=502", "http=503", "http=504",
		"timeout", "connection reset", "eof", "temporarily unavailable",
	} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}
