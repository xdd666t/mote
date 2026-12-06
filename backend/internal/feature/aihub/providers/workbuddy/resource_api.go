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
	"mote/backend/internal/feature/aihub/providers"
)

const (
	wbResourcePageSize      = 200
	wbResourceMaxPages      = 10
	wbResourceMaxRespBytes  = 2 * 1024 * 1024
	wbResourceMaxGroupBytes = 4 * 1024 * 1024
	wbResourceTotalTimeout  = 30 * time.Second
)

var (
	wbPaidPackageCodes = []string{
		wbPkgProMon,
		wbPkgProMonPlus,
		wbPkgProYear,
		wbPkgYouth,
		wbPkgAdvanced,
		wbPkgFlagship,
		wbPkgBuddyOneVIP,
		wbPkgExtra,
		wbPkgExtra38,
		wbPkgExtraIntl,
	}
	wbFreePackageCodes = []string{
		wbPkgFree,
		wbPkgFreeMon,
		wbPkgFreeMonIntl,
		wbPkgGift,
		wbPkgProTrialMon,
		wbPkgProTrialYr,
		wbPkgActivity,
		wbPkgBonus28,
		wbPkgBonusIntl,
		wbPkgBonus29,
		wbPkgBonus30,
	}
)

// fetchWorkBuddyResourceV59 对齐 cockpit-tools/buddy_resource_api.rs（PR #2988 / WorkBuddy 5.9+ 实测协议）：
// 个人资源包三路接口路径为 /billing/meter/*（不含 /v2，带 /v2 会返回 HTTP 404）；
// 30s 总超时内并发拉取 summary + paid-packages + free-packages，有界分页（10×200）并按 ResourceId 去重；
// 任一子请求失败立即中止，绝不返回残缺余额污染历史配额。
func (d *Driver) fetchWorkBuddyResourceV59(ctx context.Context, access, uid, domain string) (map[string]any, error) {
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
	recordErr := func(err error) {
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
		data, _, err := d.postWBMeterRoute(reqCtx, "get-user-resource-summary", map[string]any{}, access, uid, domain)
		if err != nil {
			recordErr(err)
			return
		}
		summaryData = data
	}()
	go func() {
		defer wg.Done()
		items, err := d.fetchWBMeterPackageGroup(reqCtx, true, dateStr, access, uid, domain)
		if err != nil {
			recordErr(err)
			return
		}
		paidItems = items
	}()
	go func() {
		defer wg.Done()
		items, err := d.fetchWBMeterPackageGroup(reqCtx, false, dateStr, access, uid, domain)
		if err != nil {
			recordErr(err)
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
	if pkgs, exists := summaryData["Packages"]; exists && pkgs != nil {
		if _, ok := pkgs.([]any); !ok {
			return nil, errors.New("BUDDY_RESOURCE_SUMMARY_MISSING")
		}
	}

	return mergeWBResourceV59(summaryData, paidItems, freeItems), nil
}

func (d *Driver) postWBMeterRoute(ctx context.Context, route string, body map[string]any, access, uid, domain string) (map[string]any, int, error) {
	req, err := d.newWorkBuddyRequest(ctx, http.MethodPost, "/billing/meter/"+route, body, access, uid, "", domain, false)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", "zh")
	resp, err := d.deps.Host.HTTPClient().Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("BUDDY_RESOURCE_NETWORK: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, 0, fmt.Errorf("BUDDY_RESOURCE_HTTP: %s %d", route, resp.StatusCode)
	}
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, wbResourceMaxRespBytes+1))
	if readErr != nil {
		return nil, 0, fmt.Errorf("BUDDY_RESOURCE_NETWORK: %w", readErr)
	}
	if len(raw) > wbResourceMaxRespBytes {
		return nil, 0, errors.New("BUDDY_RESOURCE_RESPONSE_LIMIT")
	}
	var doc map[string]any
	if err = json.Unmarshal(raw, &doc); err != nil {
		return nil, 0, fmt.Errorf("BUDDY_RESOURCE_JSON: %w", err)
	}
	if code, ok := providers.JSONInt64Field(doc, "code"); ok && code != 0 && code != 200 {
		return nil, 0, fmt.Errorf("BUDDY_RESOURCE_API: %s %d", route, code)
	}
	data, ok := doc["data"].(map[string]any)
	if !ok || data == nil {
		return nil, 0, errors.New("BUDDY_RESOURCE_DATA_MISSING")
	}
	return data, len(raw), nil
}

func (d *Driver) fetchWBMeterPackageGroup(ctx context.Context, paid bool, dateStr, access, uid, domain string) ([]any, error) {
	route := "get-user-resource-free-packages"
	codes := wbFreePackageCodes
	if paid {
		route = "get-user-resource-paid-packages"
		codes = wbPaidPackageCodes
	}

	var items []any
	var totalCount int64
	hasTotal := false
	totalBytes := 0

	for page := 1; page <= wbResourceMaxPages; page++ {
		body := map[string]any{
			"PageNumber":   page,
			"PageSize":     wbResourcePageSize,
			"PackageCodes": codes,
			"Status":       []int{0, 3},
		}
		if paid {
			body["NeedRenewInfo"] = true
		} else {
			body["SlicePeriodStartTime"] = dateStr + " 00:00:00"
			body["SlicePeriodEndTime"] = dateStr + " 23:59:59"
		}
		data, size, err := d.postWBMeterRoute(ctx, route, body, access, uid, domain)
		if err != nil {
			return nil, err
		}
		totalBytes += size
		if totalBytes > wbResourceMaxGroupBytes {
			return nil, errors.New("BUDDY_RESOURCE_GROUP_LIMIT")
		}

		accounts, pageTotal, parseErr := parseWBPackagePage(data)
		if parseErr != nil {
			return nil, parseErr
		}
		if pageTotal > 0 && !hasTotal {
			totalCount = pageTotal
			hasTotal = true
		}
		if len(accounts) > wbResourcePageSize || (hasTotal && totalCount > int64(wbResourcePageSize*wbResourceMaxPages)) {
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

func parseWBPackagePage(data map[string]any) ([]any, int64, error) {
	var accounts []any
	if rawAcc, exists := data["Accounts"]; exists && rawAcc != nil {
		arr, ok := rawAcc.([]any)
		if !ok {
			return nil, 0, errors.New("BUDDY_RESOURCE_ACCOUNTS_INVALID")
		}
		accounts = arr
	}
	var total int64
	if rawTotal, exists := data["TotalCount"]; exists && rawTotal != nil {
		switch v := rawTotal.(type) {
		case float64:
			if v > 0 {
				total = int64(v)
			}
		case string:
			if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil && n > 0 {
				total = n
			}
		}
	}
	return accounts, total, nil
}

func mergeWBResourceV59(summary map[string]any, paid, free []any) map[string]any {
	seen := make(map[string]struct{}, len(paid)+len(free))
	resources := make([]any, 0, len(paid)+len(free))
	appendUnique := func(list []any) {
		for _, item := range list {
			m, ok := item.(map[string]any)
			if ok {
				resID := strings.TrimSpace(scalarString(m["ResourceId"]))
				if resID != "" {
					if _, dup := seen[resID]; dup {
						continue
					}
					seen[resID] = struct{}{}
				}
			}
			resources = append(resources, item)
		}
	}
	appendUnique(paid)
	appendUnique(free)

	return map[string]any{
		"code": 0,
		"data": map[string]any{
			"resources":       resources,
			"resourceSummary": summary,
		},
	}
}

// classifyWorkBuddyQuotaRefreshError 对齐 cockpit-tools/workbuddy_oauth.rs:1040-1056：
// 仅当额度接口返回 HTTP 401 且（refresh 明确返回 invalid_grant/revoked 或账号无 refresh_token）时才判定需要重新登录，
// 避免普通网关超时或含 "token" 字样的瞬态错误误标 RequiresReauth。
func classifyWorkBuddyQuotaRefreshError(tokenRefreshErr, quotaErr error, hasRefreshToken bool) (requiresReauth bool, errMsg string) {
	if quotaErr == nil {
		return false, ""
	}
	qText := quotaErr.Error()
	accessRejected := isWBQuotaUnauthorizedError(qText)
	if !accessRejected {
		return false, qText
	}
	if !hasRefreshToken {
		return true, "WORKBUDDY_REAUTH_REQUIRED: 登录凭据已失效且无刷新令牌，请重新登录"
	}
	if tokenRefreshErr != nil {
		refLower := strings.ToLower(tokenRefreshErr.Error())
		if strings.Contains(refLower, "invalid_grant") || strings.Contains(refLower, "refresh token revoked") || strings.Contains(refLower, "code=12153") {
			return true, "WORKBUDDY_REAUTH_REQUIRED: WorkBuddy 刷新令牌已撤销，请重新登录"
		}
	}
	return false, qText
}

func isWBQuotaUnauthorizedError(errText string) bool {
	if strings.HasPrefix(errText, "BUDDY_RESOURCE_HTTP: ") && strings.HasSuffix(strings.TrimSpace(errText), " 401") {
		return true
	}
	lower := strings.ToLower(errText)
	return strings.Contains(lower, "http=401") || strings.Contains(lower, "(http=401)")
}

func isWBQuotaRateLimitedError(errText string) bool {
	if strings.HasPrefix(errText, "BUDDY_RESOURCE_HTTP: ") && strings.HasSuffix(strings.TrimSpace(errText), " 429") {
		return true
	}
	return strings.Contains(strings.ToLower(errText), "http=429")
}
