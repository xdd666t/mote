package codebuddy

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
)

const (
	cbV59PageSize = 200
	cbV59MaxPages = 10
	cbV59Timeout  = 25 * time.Second
)

var (
	cbPaidPackageCodes = []string{
		"TCACA_code_002_AkiJS3ZHF5", "TCACA_code_005_maRGyrHhw1", "TCACA_code_003_FAnt7lcmRT",
		"TCACA_code_023_4xbGhMrE6q", "TCACA_code_026_BaESVICNoi", "TCACA_code_027_0FCGVA6vSa",
		"TCACA_code_043_6oIkxT7Z0S", "TCACA_code_009_0XmEQc2xOf", "TCACA_code_038_OhvqZtiPKr",
		"TCACA_code_036_lupO5WgNdG",
	}
	cbFreePackageCodes = []string{
		"TCACA_code_001_PqouKr6QWV", "TCACA_code_008_cfWoLwvjU4", "TCACA_code_035_ArVxJcGDsm",
		"TCACA_code_006_DbXS0lrypC", "TCACA_code_039_KRcQj7wUat", "TCACA_code_040_mi9rCYg46x",
		"TCACA_code_007_nzdH5h4Nl0", "TCACA_code_028_NtpWi0jzXs", "TCACA_code_037_WxOD3MpI2o",
		"TCACA_code_029_6wCGEWquYy", "TCACA_code_030_BjSt89qTvr",
	}
	cbAddonCodes = map[string]bool{
		"TCACA_code_009_0XmEQc2xOf": true, "TCACA_code_038_OhvqZtiPKr": true, "TCACA_code_036_lupO5WgNdG": true,
	}
	cbBonusCodes = map[string]bool{
		"TCACA_code_028_NtpWi0jzXs": true, "TCACA_code_037_WxOD3MpI2o": true,
		"TCACA_code_007_nzdH5h4Nl0": true, "TCACA_code_029_6wCGEWquYy": true, "TCACA_code_030_BjSt89qTvr": true,
	}
)

type localSessionInfo struct {
	AccessToken  string
	RefreshToken string
	UID          string
	Domain       string
	ExpiresAt    int64
}

func (p *Plugin) readLocalSessionFromRoot(dataRoot, partition string) (localSessionInfo, error) {
	spec := specForPartition(partition)
	raw, ok, err := hostenv.ReadVSCodeSecretStorageForApp(dataRoot, spec.SafeStorageHints, codebuddySecretExtID, spec.SecretKey)
	if err != nil || !ok || strings.TrimSpace(raw) == "" {
		return localSessionInfo{}, err
	}
	var obj map[string]any
	if json.Unmarshal([]byte(raw), &obj) == nil && obj != nil {
		rawTok := hostenv.FirstString(obj, "token", "accessToken")
		rt := hostenv.FirstString(obj, "refreshToken")
		dom := hostenv.FirstString(obj, "domain")
		expAt, _ := hostenv.JSONInt64Field(obj, "expiresAt")
		var uid string
		if authObj, aOk := obj["auth"].(map[string]any); aOk {
			if rawTok == "" {
				rawTok = hostenv.FirstString(authObj, "accessToken")
			}
			rt = spi.NonEmptyOr(rt, hostenv.FirstString(authObj, "refreshToken"))
			dom = spi.NonEmptyOr(dom, hostenv.FirstString(authObj, "domain"))
			if expAt <= 0 {
				expAt, _ = hostenv.JSONInt64Field(authObj, "expiresAt")
			}
		}
		if accObj, acOk := obj["account"].(map[string]any); acOk {
			uid = hostenv.FirstString(accObj, "uid", "id")
		}
		tokUID, cleanTok := splitUIDAndToken(rawTok)
		if uid == "" {
			uid = tokUID
		}
		return localSessionInfo{
			AccessToken:  cleanTok,
			RefreshToken: rt,
			UID:          uid,
			Domain:       dom,
			ExpiresAt:    expAt,
		}, nil
	}
	tokUID, cleanTok := splitUIDAndToken(raw)
	return localSessionInfo{AccessToken: cleanTok, UID: tokUID}, nil
}

func isCBTransientError(err error) bool {
	if err == nil {
		return false
	}
	if se, ok := err.(*statusErr); ok {
		return se.status == http.StatusRequestTimeout || se.status == http.StatusTooManyRequests || se.status >= 500
	}
	low := strings.ToLower(err.Error())
	for _, kw := range []string{"timeout", "connection reset", "eof", "temporarily unavailable", "http 408", "http 429", "http 500", "http 502", "http 503", "http 504"} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

func (p *Plugin) fetchMeterV59PackageGroup(ctx context.Context, pl Payload, accessToken string, paid bool, dateStr string) ([]map[string]any, int, error) {
	path, codes := "/billing/meter/get-user-resource-free-packages", cbFreePackageCodes
	if paid {
		path, codes = "/billing/meter/get-user-resource-paid-packages", cbPaidPackageCodes
	}
	var out []map[string]any
	var totalCount int64
	hasTotal := false
	for page := 1; page <= cbV59MaxPages; page++ {
		body := map[string]any{"PageNumber": page, "PageSize": cbV59PageSize, "PackageCodes": codes, "Status": []int{0, 3}}
		if paid {
			body["NeedRenewInfo"] = true
		} else {
			body["SlicePeriodStartTime"], body["SlicePeriodEndTime"] = dateStr+" 00:00:00", dateStr+" 23:59:59"
		}
		doc, status, err := p.postBillingMeter(ctx, pl, accessToken, path, body)
		if err != nil {
			return nil, status, err
		}
		data, _ := doc["data"].(map[string]any)
		if data == nil {
			return nil, status, errors.New("empty v59 data")
		}
		var accounts []any
		if rawAccs, exists := data["Accounts"]; exists && rawAccs != nil {
			arr, ok := rawAccs.([]any)
			if !ok {
				return nil, status, errors.New("BUDDY_RESOURCE_ACCOUNTS_INVALID")
			}
			accounts = arr
		}
		if len(accounts) > cbV59PageSize {
			return nil, status, errors.New("BUDDY_RESOURCE_PAGE_LIMIT")
		}
		if tc, ok := data["TotalCount"]; ok && tc != nil && !hasTotal {
			switch v := tc.(type) {
			case float64:
				if v > 0 {
					totalCount, hasTotal = int64(v), true
				}
			case string:
				if n, e := strconv.ParseInt(strings.TrimSpace(v), 10, 64); e == nil && n > 0 {
					totalCount, hasTotal = n, true
				}
			}
		}
		if hasTotal && totalCount > int64(cbV59PageSize*cbV59MaxPages) {
			return nil, status, errors.New("BUDDY_RESOURCE_PAGE_LIMIT")
		}
		for _, el := range accounts {
			if m, ok := el.(map[string]any); ok {
				out = append(out, m)
			}
		}
		if hasTotal {
			if int64(len(out)) >= totalCount {
				return out, http.StatusOK, nil
			}
			if len(accounts) == 0 {
				return nil, status, errors.New("BUDDY_RESOURCE_INCOMPLETE")
			}
		} else if len(accounts) < cbV59PageSize {
			return out, http.StatusOK, nil
		}
	}
	if hasTotal && int64(len(out)) < totalCount {
		return nil, http.StatusOK, errors.New("BUDDY_RESOURCE_INCOMPLETE")
	}
	return out, http.StatusOK, nil
}

// fetchQuotaV59 并行拉取 CodeBuddy v5.9 三路由资源包（summary + paid + free 去重）以及 CN dosage/paymentType。
// 当上游不支持 v5.9 路由（如 404/405/501）时返回 okFallback=true 交由旧 /v2/billing/meter/get-user-resource 兜底。
func (p *Plugin) fetchQuotaV59(ctx context.Context, pl Payload, accessToken string) (Quota, bool, error) {
	reqCtx, cancel := context.WithTimeout(ctx, cbV59Timeout)
	defer cancel()
	dateStr := time.Now().Format("2006-01-02")

	var (
		wg          sync.WaitGroup
		paidItems   []map[string]any
		freeItems   []map[string]any
		dosageDoc   map[string]any
		paymentDoc  map[string]any
		errMu       sync.Mutex
		firstStatus int
		firstErr    error
	)
	recErr := func(st int, err error) {
		if err == nil {
			return
		}
		errMu.Lock()
		if firstErr == nil {
			firstStatus = st
			firstErr = err
			cancel()
		}
		errMu.Unlock()
	}

	wg.Add(3)
	go func() {
		defer wg.Done()
		_, st, err := p.postBillingMeter(reqCtx, pl, accessToken, "/billing/meter/get-user-resource-summary", map[string]any{})
		if err != nil {
			recErr(st, err)
		}
	}()
	go func() {
		defer wg.Done()
		items, st, err := p.fetchMeterV59PackageGroup(reqCtx, pl, accessToken, true, dateStr)
		if err != nil {
			recErr(st, err)
			return
		}
		paidItems = items
	}()
	go func() {
		defer wg.Done()
		items, st, err := p.fetchMeterV59PackageGroup(reqCtx, pl, accessToken, false, dateStr)
		if err != nil {
			recErr(st, err)
			return
		}
		freeItems = items
	}()
	if specForPartition(pl.Partition).IsCN {
		wg.Add(2)
		go func() {
			defer wg.Done()
			dosageDoc, _, _ = p.postBillingMeter(reqCtx, pl, accessToken, "/v2/billing/meter/get-dosage-notify", map[string]any{})
		}()
		go func() {
			defer wg.Done()
			paymentDoc, _, _ = p.postBillingMeter(reqCtx, pl, accessToken, "/v2/billing/meter/get-payment-type", map[string]any{})
		}()
	}
	wg.Wait()

	if firstErr != nil {
		if firstStatus == http.StatusNotFound || firstStatus == http.StatusMethodNotAllowed || firstStatus == http.StatusNotImplemented {
			return Quota{}, true, nil
		}
		return Quota{}, false, &statusErr{status: firstStatus, msg: "查询 CodeBuddy v5.9 资源包失败: " + firstErr.Error()}
	}

	seen := make(map[string]struct{}, len(paidItems)+len(freeItems))
	merged := make([]map[string]any, 0, len(paidItems)+len(freeItems))
	for _, list := range [][]map[string]any{paidItems, freeItems} {
		for _, item := range list {
			resID := hostenv.FirstStringOrNumber(item, "ResourceId", "resourceId")
			if resID != "" {
				if _, dup := seen[resID]; dup {
					continue
				}
				seen[resID] = struct{}{}
			}
			merged = append(merged, item)
		}
	}
	q := buildCodeBuddyQuotaFromItems(merged, pl.PlanType, dosageDoc, paymentDoc, time.Now().UnixMilli())
	return q, false, nil
}

func buildCodeBuddyQuotaFromItems(items []map[string]any, fallbackPlan string, dosageDoc, paymentDoc map[string]any, nowMs int64) Quota {
	var pkgs []ResourcePackage
	var totalSum, usedSum, remSum, exp24h float64
	var earliestReset int64
	var detectedPlan string
	unlimited := false

	groupTotals := map[string]*CreditGroup{
		"planBase": {Key: "planBase", Label: "套餐基础"},
		"bonus":    {Key: "bonus", Label: "奖励赠送"},
		"addon":    {Key: "addon", Label: "加量包"},
	}

	for _, it := range items {
		code := hostenv.FirstString(it, "PackageCode", "packageCode")
		name := spi.NonEmptyOr(hostenv.FirstString(it, "PackageName", "packageName"), code)
		tot, hasTot := firstFloat(it, "CycleCapacitySizePrecise", "CycleCapacitySize", "CapacitySize")
		rem, hasRem := firstFloat(it, "CycleCapacityRemainPrecise", "CycleCapacityRemain", "CapacityRemain")
		used, hasUsed := firstFloat(it, "CycleCapacityUsedPrecise", "CycleCapacityUsed", "CapacityUsed")
		isUnlim, _ := it["Unlimited"].(bool)
		if isUnlim || (hasTot && tot < 0) {
			unlimited = true
		}
		if hasTot && tot > 0 {
			if !hasRem && hasUsed {
				rem = math.Max(0, tot-used)
			} else if !hasUsed && hasRem {
				used = math.Max(0, tot-rem)
			}
			totalSum += tot
			usedSum += math.Max(0, used)
			remSum += math.Max(0, rem)
		}
		expMs := parseDateTimeMs(hostenv.FirstString(it, "CycleEndTime", "CycleResetTime", "PackageEndTime"))
		if expMs > nowMs {
			if earliestReset == 0 || expMs < earliestReset {
				earliestReset = expMs
			}
			if expMs-nowMs <= 24*3600*1000 && rem > 0 {
				exp24h += rem
			}
		}
		grpKey := "planBase"
		if cbAddonCodes[code] {
			grpKey = "addon"
		} else if cbBonusCodes[code] {
			grpKey = "bonus"
		}
		g := groupTotals[grpKey]
		g.Total += math.Max(0, tot)
		g.Used += math.Max(0, used)
		g.Remaining += math.Max(0, rem)
		if expMs > nowMs && (g.ExpireAt == 0 || expMs < g.ExpireAt) {
			g.ExpireAt = expMs
		}

		if detectedPlan == "" && name != "" {
			low := strings.ToLower(name)
			switch {
			case strings.Contains(low, "enterprise") || strings.Contains(low, "企业"):
				detectedPlan = "ENTERPRISE"
			case strings.Contains(low, "pro"):
				detectedPlan = "PRO"
			case strings.Contains(low, "team"):
				detectedPlan = "TEAM"
			}
		}
		pkgs = append(pkgs, ResourcePackage{
			Code: code, Name: name, Total: math.Max(0, tot), Used: math.Max(0, used),
			Remaining: math.Max(0, rem), Unlimited: isUnlim || (hasTot && tot < 0), ExpireAt: expMs,
		})
	}

	var groups []CreditGroup
	for _, k := range []string{"planBase", "bonus", "addon"} {
		g := groupTotals[k]
		if g.Total > 0 || g.Remaining > 0 {
			if g.Total > 0 {
				g.Percentage = hostenv.ClampQuotaInt(int(math.Round(g.Remaining / g.Total * 100.0)))
			}
			groups = append(groups, *g)
		}
	}

	q := Quota{
		Plan:             formatPlanLabel(spi.NonEmptyOr(detectedPlan, fallbackPlan), false),
		TotalCredits:     totalSum,
		UsedCredits:      usedSum,
		RemainingCredits: remSum,
		IsUnlimited:      unlimited,
		HasUsage:         totalSum > 0 || unlimited,
		ResetAtMs:        earliestReset,
		Packages:         pkgs,
		Groups:           groups,
		Expiring24h:      exp24h,
		DosageNormal:     true,
		UpdatedAt:        nowMs,
	}
	if unlimited {
		q.RemainingPercent = 100
	} else if totalSum > 0 {
		q.RemainingPercent = hostenv.ClampQuotaInt(int(math.Round(remSum / totalSum * 100.0)))
	}
	if dosageDoc != nil {
		data, _ := dosageDoc["data"].(map[string]any)
		if data == nil {
			data = dosageDoc
		}
		codeStr := hostenv.FirstString(data, "dosageNotifyCode", "dosage_notify_code", "code")
		msgZh := hostenv.FirstString(data, "dosageNotifyZh", "dosage_notify_zh", "message", "msg")
		if codeStr != "" && codeStr != "0" && !strings.EqualFold(codeStr, "NORMAL") {
			q.DosageNormal = false
			q.DosageMessage = spi.NonEmptyOr(msgZh, "额度状态提醒: "+codeStr)
		}
	}
	if paymentDoc != nil {
		data, _ := paymentDoc["data"].(map[string]any)
		if data == nil {
			data = paymentDoc
		}
		q.PaymentType = hostenv.FirstString(data, "paymentType", "payment_type", "type")
	}
	return q
}
