package qoder

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/store"
	"mote/backend/internal/feature/aihub/providers"
)

const (
	qoderRenewalWindowMs     = 3 * 24 * 60 * 60 * 1000
	qoderSentinelExpiresAtMs = int64(253402214400000) // 9999-12-31T00:00:00Z
)

var errQoderUnauthorized = errors.New("QODER_OPENAPI_UNAUTHORIZED")

func (d *Driver) refreshQoderAccount(ctx context.Context, accountID string) error {
	mu := d.deps.Locks.ForAccount(model.PlatformQoder, accountID)
	mu.Lock()
	defer mu.Unlock()

	acc, ok := d.deps.Repo.FindQoderAccount(accountID)
	if !ok {
		return fmt.Errorf("未找到 Qoder 账号: %s", accountID)
	}
	ctx = d.deps.Host.WithAccountProxy(ctx, model.PlatformQoder, accountID)
	ch := model.NormalizeQoderChannel(acc.Channel)
	spec := qoderSpecForChannel(ch)
	endpoint := d.qoderOpenAPIBase(ch)

	accessTok := d.deps.Env.OpenSecret(acc.AccessTokenSealed)
	refreshTok := d.deps.Env.OpenSecret(acc.RefreshTokenSealed)
	if strings.TrimSpace(accessTok) == "" {
		acc.RequiresReauth = true
		acc.ReauthReason = "Qoder 缺少 accessToken，请重新登录"
		d.persistQoderAccountUpdate(ctx, acc)
		return errors.New(acc.ReauthReason)
	}

	// 到期或剩余不足 3 天时主动续期并立刻落盘轮换后的 token
	if refreshTok != "" && (acc.ExpiresAt <= 0 || acc.ExpiresAt-time.Now().UnixMilli() <= qoderRenewalWindowMs) {
		if newAT, newRT, newExp, err := d.renewQoderDeviceToken(ctx, endpoint, accessTok, refreshTok); err == nil && newAT != "" {
			accessTok = newAT
			if newRT != "" {
				refreshTok = newRT
			}
			if newExp > 0 {
				acc.ExpiresAt = newExp
			}
			if s, e := d.deps.Env.SealSecret(accessTok); e == nil {
				acc.AccessTokenSealed = s
			}
			if s, e := d.deps.Env.SealSecret(refreshTok); e == nil {
				acc.RefreshTokenSealed = s
			}
			d.persistQoderAccountUpdate(ctx, acc)
		} else if err != nil && strings.Contains(err.Error(), "QODER_REAUTH_REQUIRED") {
			acc.RequiresReauth = true
			acc.ReauthReason = "Qoder RefreshToken 已失效，请重新登录"
			acc.QuotaError = acc.ReauthReason
			d.persistQoderAccountUpdate(ctx, acc)
			return errors.New(acc.ReauthReason)
		}
	}

	userStatus, err := d.fetchQoderJSON(ctx, endpoint, qoderUserStatusPath, accessTok, true)
	if errors.Is(err, errQoderUnauthorized) && refreshTok != "" {
		newAT, newRT, newExp, rErr := d.renewQoderDeviceToken(ctx, endpoint, accessTok, refreshTok)
		if rErr != nil {
			acc.RequiresReauth = true
			acc.ReauthReason = "Qoder 授权已过期，请重新登录"
			acc.QuotaError = rErr.Error()
			d.persistQoderAccountUpdate(ctx, acc)
			return rErr
		}
		accessTok = newAT
		if newRT != "" {
			refreshTok = newRT
		}
		if newExp > 0 {
			acc.ExpiresAt = newExp
		}
		if s, e := d.deps.Env.SealSecret(accessTok); e == nil {
			acc.AccessTokenSealed = s
		}
		if s, e := d.deps.Env.SealSecret(refreshTok); e == nil {
			acc.RefreshTokenSealed = s
		}
		d.persistQoderAccountUpdate(ctx, acc)
		userStatus, err = d.fetchQoderJSON(ctx, endpoint, qoderUserStatusPath, accessTok, true)
	}
	if err != nil {
		acc.QuotaError = err.Error()
		acc.LastRefreshedAt = time.Now().UnixMilli()
		d.persistQoderAccountUpdate(ctx, acc)
		return err
	}

	// 身份一致性校验
	if stUID := providers.FirstString(userStatus, "id", "user_id"); stUID != "" && acc.UserID != "" && !strings.EqualFold(stUID, acc.UserID) {
		return fmt.Errorf("Qoder 接口返回账号与目标不一致 (target=%s, actual=%s)", acc.UserID, stUID)
	}
	_, _ = d.fetchQoderJSON(ctx, endpoint, qoderDataPolicyPath+"?requestId="+model.RandomUUIDv4(), accessTok, true)
	userPlan, _ := d.fetchQoderJSON(ctx, endpoint, qoderUserPlanPath, accessTok, true)
	creditUsage, usageErr := d.fetchQoderJSON(ctx, endpoint, qoderCreditUsagePath, accessTok, false)

	if err := validateQoderChannelMarker(userStatus, userPlan, ch); err != nil {
		return err
	}
	info := providers.UnsealJSONMap(d.deps.Env, acc.UserInfoRawSealed)
	if info == nil {
		info = map[string]any{}
	}
	for k, v := range userStatus {
		info[k] = v
	}
	info["token"] = accessTok
	if refreshTok != "" {
		info["refreshToken"] = refreshTok
	}
	info["login_source"] = spec.Marker

	if uid := providers.FirstString(info, "id", "user_id"); uid != "" {
		acc.UserID = uid
	}
	if em := providers.FirstString(info, "email"); em != "" {
		acc.Email = strings.ToLower(em)
	}
	if nm := providers.FirstString(info, "name", "nickname"); nm != "" {
		acc.DisplayName = nm
	}
	if raw, mErr := json.Marshal(info); mErr == nil {
		if s, e := d.deps.Env.SealSecret(string(raw)); e == nil {
			acc.UserInfoRawSealed = s
		}
	}
	if userPlan != nil {
		if raw, mErr := json.Marshal(userPlan); mErr == nil {
			if s, e := d.deps.Env.SealSecret(string(raw)); e == nil {
				acc.UserPlanRawSealed = s
			}
		}
	}
	if creditUsage != nil {
		if raw, mErr := json.Marshal(creditUsage); mErr == nil {
			if s, e := d.deps.Env.SealSecret(string(raw)); e == nil {
				acc.CreditUsageRawSealed = s
			}
		}
	}

	acc.Quota = parseQoderQuota(info, userPlan, creditUsage, acc.PlanType)
	if acc.Quota != nil && acc.Quota.PlanTag != "" && acc.Quota.PlanTag != "UNKNOWN" {
		acc.PlanType = acc.Quota.PlanTag
	}
	if usageErr != nil {
		acc.QuotaError = usageErr.Error()
	} else {
		acc.QuotaError = ""
	}
	acc.RequiresReauth = false
	acc.ReauthReason = ""
	acc.LastRefreshedAt = time.Now().UnixMilli()
	d.persistQoderAccountUpdate(ctx, acc)
	if usageErr == nil {
		d.deps.Host.OnQoderQuotaUpdated(acc)
	}
	return usageErr
}

func (d *Driver) renewQoderDeviceToken(ctx context.Context, endpoint, accessTok, refreshTok string) (string, string, int64, error) {
	body, _ := json.Marshal(map[string]string{"refresh_token": refreshTok})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(endpoint, "/")+qoderDeviceRefreshPath, bytes.NewReader(body))
	if err != nil {
		return "", "", 0, err
	}
	req.Header.Set("Authorization", "Bearer "+accessTok)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	resp, err := d.deps.Host.HTTPClient().Do(req)
	if err != nil {
		return "", "", 0, err
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return "", "", 0, errors.New("QODER_REAUTH_REQUIRED")
	}
	if resp.StatusCode == http.StatusBadRequest {
		txt := string(raw)
		if strings.Contains(txt, "invalid refresh_token") || strings.Contains(txt, "invalid_grant") {
			return "", "", 0, errors.New("QODER_REAUTH_REQUIRED")
		}
		return "", "", 0, fmt.Errorf("QODER_RENEWAL_FAILED: HTTP 400")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", 0, fmt.Errorf("QODER_RENEWAL_FAILED: HTTP %d", resp.StatusCode)
	}
	var parsed struct {
		DeviceToken  string `json:"device_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresAt    string `json:"expires_at"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || strings.TrimSpace(parsed.DeviceToken) == "" {
		return "", "", 0, errors.New("QODER_RENEWAL_FAILED")
	}
	return strings.TrimSpace(parsed.DeviceToken), strings.TrimSpace(parsed.RefreshToken), parseQoderMillis(parsed.ExpiresAt), nil
}

func (d *Driver) fetchQoderJSON(ctx context.Context, endpoint, path, accessTok string, includeClientType bool) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(endpoint, "/")+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessTok)
	req.Header.Set("Accept", "application/json")
	if includeClientType {
		req.Header.Set("Cosy-ClientType", "0")
	}
	resp, err := d.deps.Host.HTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	_ = resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, errQoderUnauthorized
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Qoder OpenAPI (%s) HTTP %d", path, resp.StatusCode)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, err
	}
	return obj, nil
}

func (d *Driver) persistQoderAccountUpdate(ctx context.Context, acc model.StoredQoderAccount) {
	d.deps.Repo.Lock()
	store.UpsertQoderLocked(d.deps.Repo.StateLocked(), acc)
	_ = d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()
}

func parseQoderMillis(v any) int64 {
	ms := providers.ParseTimestampMs(v)
	if ms >= qoderSentinelExpiresAtMs {
		return 0
	}
	return ms
}

func parseQoderPercentPoints(v any) (float64, bool) {
	f, ok := providers.AnyFloat(v)
	if !ok {
		return 0, false
	}
	if f <= 1 {
		f *= 100
	}
	return providers.ClampFloat(f, 0, 100), true
}

func parseQoderBucket(raw map[string]any) model.QoderQuotaBucket {
	if raw == nil {
		return model.QoderQuotaBucket{}
	}
	used, hasUsed := providers.AnyFloat(raw["used"])
	if !hasUsed {
		used, hasUsed = providers.AnyFloat(raw["usage"])
	}
	total, hasTotal := providers.AnyFloat(raw["total"])
	if !hasTotal {
		total, hasTotal = providers.AnyFloat(raw["quota"])
	}
	if !hasTotal {
		total, hasTotal = providers.AnyFloat(raw["limit"])
	}
	rem, hasRem := providers.AnyFloat(raw["remaining"])
	if !hasRem {
		rem, hasRem = providers.AnyFloat(raw["available"])
	}
	if !hasRem && hasTotal && hasUsed {
		rem = math.Max(total-used, 0)
		hasRem = true
	}
	pct := 0
	hasPct := false
	if hasTotal && total > 0 && hasUsed {
		pct = int(math.Round(providers.ClampFloat(used/total*100, 0, 100)))
		hasPct = true
	} else if p, ok := parseQoderPercentPoints(raw["percentage"]); ok {
		pct = int(math.Round(p))
		hasPct = true
	} else if p, ok := parseQoderPercentPoints(raw["usagePercent"]); ok {
		pct = int(math.Round(p))
		hasPct = true
	}
	return model.QoderQuotaBucket{
		Used:       used,
		Total:      total,
		Remaining:  rem,
		Percentage: pct,
		Present:    hasUsed || hasTotal || hasRem || hasPct,
	}
}

// parseQoderQuota 兼容 Qoder 1.38 Usage Envelope（displayMode / qoderUsage / enterpriseUsage）与旧平铺响应。
func parseQoderQuota(userInfo, userPlan, creditUsage map[string]any, fallbackPlan string) *model.QoderQuota {
	q := &model.QoderQuota{
		PlanTag:   model.NonEmptyOr(fallbackPlan, "UNKNOWN"),
		UpdatedAt: time.Now().UnixMilli(),
	}
	if creditUsage != nil && providers.FirstString(creditUsage, "displayMode") == "enterprise" {
		q.IsEnterpriseManaged = true
	}
	resolved := creditUsage
	if creditUsage != nil {
		if q.IsEnterpriseManaged {
			resolved = nil
		} else if inner, ok := creditUsage["qoderUsage"].(map[string]any); ok {
			resolved = inner
		}
	}
	planTag := providers.FirstString(userPlan, "plan_tier_name", "tier_name", "tierName", "planTierName", "plan")
	if planTag == "" {
		planTag = providers.FirstString(userInfo, "userTag", "user_tag")
	}
	if planTag == "" && resolved != nil {
		planTag = providers.FirstString(resolved, "plan_tier_name", "tier_name", "tierName", "planTierName")
	}
	if planTag != "" {
		q.PlanTag = planTag
	}
	q.UserType = model.NonEmptyOr(providers.FirstString(resolved, "userType", "user_type"), model.NonEmptyOr(providers.FirstString(userPlan, "userType", "user_type"), providers.FirstString(userInfo, "userType", "user_type")))
	if b, ok := resolved["isPersonalVersion"].(bool); ok {
		q.IsPersonalVersion = b
	}
	if resolved != nil {
		if uq, ok := resolved["userQuota"].(map[string]any); ok {
			q.UserQuota = parseQoderBucket(uq)
		}
		for _, k := range []string{"addOnQuota", "addonQuota", "add_on_quota"} {
			if aq, ok := resolved[k].(map[string]any); ok {
				q.AddOnQuota = parseQoderBucket(aq)
				break
			}
		}
		for _, k := range []string{"orgResourcePackage", "organizationResourcePackage", "sharedCreditPackage", "resourcePackage"} {
			if sp, ok := resolved[k].(map[string]any); ok {
				if v, ok := providers.AnyFloat(sp["used"]); ok {
					q.SharedCreditPackageUsed = v
				}
				break
			}
		}
		if p, ok := parseQoderPercentPoints(resolved["totalUsagePercentage"]); ok {
			q.TotalUsagePercent = int(math.Round(p))
			q.HasUsage = true
		} else if p, ok := parseQoderPercentPoints(resolved["total_usage_percentage"]); ok {
			q.TotalUsagePercent = int(math.Round(p))
			q.HasUsage = true
		}
		if q.UserQuota.Present {
			q.HasUsage = true
			if q.UserQuota.Percentage > 0 || q.TotalUsagePercent == 0 {
				q.TotalUsagePercent = q.UserQuota.Percentage
			}
		}
		q.RemainingPercent = int(providers.ClampFloat(float64(100-q.TotalUsagePercent), 0, 100))
		for _, k := range []string{"expiresAt", "expires_at", "resetAt", "reset_at"} {
			if ms := parseQoderMillis(resolved[k]); ms > 0 {
				q.ExpiresAt = ms
				break
			}
		}
		q.DetailURL = providers.FirstString(resolved, "creditBreakdownUrl", "usageDetailUrl", "detailUrl", "overviewUrl")
		q.UpgradeURL = providers.FirstString(resolved, "upgradeUrl")
		q.AddCreditsURL = providers.FirstString(resolved, "addCreditsUrl", "add_credits_url", "topUpUrl")
	}
	return q
}
