package aihub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	traePayStatusV1Path        = "/trae/api/v1/pay/ide_user_pay_status"
	traeEntUsageV1Path         = "/trae/api/v1/pay/ide_user_ent_usage"
	traePayStatusV2Path        = "/trae/api/v2/pay/ide_user_pay_status"
	traeEntUsageV2Path         = "/trae/api/v2/pay/ide_user_ent_usage"
	traeCNEntitlementListPath  = "/trae/api/v2/pay/user_current_entitlement_list"
	traeRefreshWindowMs        = 24 * 60 * 60 * 1000
)

var traeInvalidLoginCodes = map[string]bool{
	"20324": true, "20101": true, "20315": true, "20125": true, "20126": true,
}

func (r *Runtime) refreshTraeAccount(ctx context.Context, accountID string) error {
	mu := r.lockForAccount(PlatformTrae, accountID)
	mu.Lock()
	defer mu.Unlock()

	acc, ok := r.findTraeAccount(accountID)
	if !ok {
		return fmt.Errorf("未找到 Trae 账号: %s", accountID)
	}
	ctx = r.withAccountProxy(ctx, PlatformTrae, accountID)
	variant := normalizeTraeVariant(acc.Variant)
	spec := traeSpecForVariant(variant)
	accessTok := r.openSecret(acc.AccessTokenSealed)
	refreshTok := r.openSecret(acc.RefreshTokenSealed)
	authRaw := r.unsealJSONMap(acc.AuthRawSealed)
	dkRaw := r.unsealJSONMap(acc.DeviceKeyPairSealed)

	if strings.TrimSpace(accessTok) == "" {
		return errors.New("Trae 账号缺少 accessToken")
	}

	// 单写防顶号守卫：若目标 Trae 客户端正在运行且本机 storage 正持有该账号，禁止触发 ExchangeToken
	protectedLive := r.isTraeAccountLiveInClient(acc)
	if protectedLive {
		storagePath := r.traeStoragePathForVariant(variant)
		if local, err := readTraeLocalAuth(storagePath, variant); err == nil && local.AccessToken != "" && local.ExpiresAt > acc.ExpiresAt {
			accessTok = local.AccessToken
			if local.RefreshToken != "" {
				refreshTok = local.RefreshToken
			}
			acc.ExpiresAt = local.ExpiresAt
			if s, sErr := r.sealSecret(accessTok); sErr == nil {
				acc.AccessTokenSealed = s
			}
			if refreshTok != "" {
				if s, sErr := r.sealSecret(refreshTok); sErr == nil {
					acc.RefreshTokenSealed = s
				}
			}
		}
	}

	loginHost := firstString(authRaw, "host", "loginHost")
	origin := r.traeAPIOriginForAccount(spec, loginHost, acc.Region)

	// 按官方 24h 剩余窗口判断是否需要刷新 Token（非运行中保护时）
	if !protectedLive && refreshTok != "" && shouldRefreshTraeToken(acc.ExpiresAt) {
		if newAT, newRT, newExp, refErr := r.tryRefreshTraeToken(ctx, spec, origin, accessTok, refreshTok, authRaw, dkRaw); refErr == nil && newAT != "" {
			accessTok = newAT
			if newRT != "" {
				refreshTok = newRT
			}
			if newExp > 0 {
				acc.ExpiresAt = newExp
			}
			if s, sErr := r.sealSecret(accessTok); sErr == nil {
				acc.AccessTokenSealed = s
			}
			if refreshTok != "" {
				if s, sErr := r.sealSecret(refreshTok); sErr == nil {
					acc.RefreshTokenSealed = s
				}
			}
		}
	}

	// 1. CheckLogin 检测登录态有效性
	if chkResp, err := r.postTraeJSON(ctx, strings.TrimRight(origin, "/")+traeCheckLoginPath, accessTok, "", map[string]any{}); err == nil {
		errCode := extractTraeNestedString(chkResp, []string{"ResponseMetadata", "Error", "Code"}, []string{"code"})
		if traeInvalidLoginCodes[errCode] {
			acc.RequiresReauth = true
			acc.ReauthReason = fmt.Sprintf("Trae 登录态已失效 (code=%s)", errCode)
			acc.QuotaError = acc.ReauthReason
			r.persistTraeAccountUpdate(ctx, acc)
			return errors.New(acc.ReauthReason)
		}
	}

	// 2. GetUserInfo 补全昵称/邮箱/区域
	if profResp, err := r.postTraeJSON(ctx, strings.TrimRight(origin, "/")+traeGetUserInfoPath, accessTok, "", map[string]any{}); err == nil {
		if uid := extractTraeNestedString(profResp, []string{"Result", "UserID"}, []string{"Result", "userId"}); uid != "" {
			acc.UserID = uid
		}
		if em := extractTraeNestedString(profResp, []string{"Result", "Email"}, []string{"Result", "NonPlainTextEmail"}); em != "" {
			acc.Email = strings.ToLower(em)
		}
		if nn := extractTraeNestedString(profResp, []string{"Result", "ScreenName"}, []string{"Result", "Nickname"}); nn != "" {
			acc.Nickname = nn
		}
		if rg := extractTraeNestedString(profResp, []string{"Result", "StoreRegion"}, []string{"Result", "AIRegion"}); rg != "" {
			acc.Region = rg
		}
		if raw, mErr := json.Marshal(profResp); mErr == nil {
			if s, sErr := r.sealSecret(string(raw)); sErr == nil {
				acc.ProfileRawSealed = s
			}
		}
	}

	// 3. Pay Status + Usage（CN 优先 v2 回退 v1，国际走 v1）
	var payPaths, usagePaths []string
	var usageBody map[string]any
	if spec.IsCN {
		payPaths = []string{traePayStatusV2Path, traePayStatusV1Path}
		usagePaths = []string{traeEntUsageV2Path, traeEntUsageV1Path}
		usageBody = map[string]any{"require_usage": true, "req_source": 2}
	} else {
		payPaths = []string{traePayStatusV1Path}
		usagePaths = []string{traeEntUsageV1Path}
		usageBody = map[string]any{"require_usage": true}
	}

	var entRaw, usageRaw map[string]any
	var errs []string
	for _, p := range payPaths {
		resp, err := r.postTraeJSON(ctx, strings.TrimRight(origin, "/")+p, accessTok, "Cloud-IDE-JWT", map[string]any{})
		if err != nil {
			errs = append(errs, p+": "+err.Error())
			continue
		}
		entRaw = resp
		if raw, mErr := json.Marshal(resp); mErr == nil {
			if s, sErr := r.sealSecret(string(raw)); sErr == nil {
				acc.EntitlementRawSealed = s
			}
		}
		if pt := extractTraeNestedString(resp, []string{"data", "user_pay_identity_str"}, []string{"user_pay_identity_str"}, []string{"data", "detail", "user_pay_identity_str"}); pt != "" {
			acc.PlanType = pt
		}
		if rs := extractTraeNestedTimestampMs(resp, []string{"data", "detail", "subscription_renew_time"}, []string{"detail", "subscription_renew_time"}); rs > 0 {
			acc.PlanResetAt = rs
		}
		break
	}

	for _, p := range usagePaths {
		resp, err := r.postTraeJSON(ctx, strings.TrimRight(origin, "/")+p, accessTok, "Cloud-IDE-JWT", usageBody)
		if err != nil {
			errs = append(errs, p+": "+err.Error())
			continue
		}
		usageRaw = resp
		break
	}

	// CN 非积分制时补充拉取 user_current_entitlement_list 以解析速通 fast_request
	if spec.IsCN && !isTraeCreditsBilling(usageRaw) {
		if listResp, err := r.postTraeJSON(ctx, strings.TrimRight(origin, "/")+traeCNEntitlementListPath, accessTok, "Cloud-IDE-JWT", usageBody); err == nil {
			listResp["_cockpit_source"] = "user_current_entitlement_list"
			usageRaw = listResp
		}
	}

	now := time.Now().UnixMilli()
	if usageRaw != nil {
		if raw, mErr := json.Marshal(usageRaw); mErr == nil {
			if s, sErr := r.sealSecret(string(raw)); sErr == nil {
				acc.UsageRawSealed = s
			}
		}
		srvRaw := r.unsealJSONMap(acc.ServerRawSealed)
		acc.Quota = parseTraeQuota(variant, usageRaw, entRaw, srvRaw, acc.PlanType, acc.PlanResetAt)
		if acc.Quota != nil && acc.Quota.PlanLabel != "" && acc.Quota.PlanLabel != "UNKNOWN" {
			acc.PlanType = acc.Quota.PlanLabel
		}
		acc.QuotaError = ""
		acc.RequiresReauth = false
		acc.ReauthReason = ""
	} else if len(errs) > 0 {
		acc.QuotaError = strings.Join(errs, " | ")
	}
	acc.LastRefreshedAt = now
	r.persistTraeAccountUpdate(ctx, acc)
	if usageRaw != nil {
		r.onTraeQuotaUpdated(ctx, acc)
	}
	if usageRaw == nil && len(errs) > 0 {
		return errors.New(acc.QuotaError)
	}
	return nil
}

func (r *Runtime) isTraeAccountLiveInClient(acc storedTraeAccount) bool {
	variant := normalizeTraeVariant(acc.Variant)
	if !r.isTraeVariantRunning(variant) {
		return false
	}
	local, err := readTraeLocalAuth(r.traeStoragePathForVariant(variant), variant)
	if err != nil {
		return false
	}
	if acc.UserID != "" && local.UserID != "" {
		return acc.UserID == local.UserID
	}
	return acc.Email != "" && acc.Email != "unknown" && strings.EqualFold(acc.Email, local.Email)
}

func shouldRefreshTraeToken(expiresAtMs int64) bool {
	if expiresAtMs <= 0 {
		return true
	}
	return expiresAtMs-time.Now().UnixMilli() <= traeRefreshWindowMs
}

func (r *Runtime) tryRefreshTraeToken(
	ctx context.Context,
	spec traeVariantSpec,
	origin, accessTok, refreshTok string,
	authRaw, dkRaw map[string]any,
) (string, string, int64, error) {
	if dkRaw != nil {
		privPEM := firstString(dkRaw, "privateKeyPEM")
		pubPEM := firstString(dkRaw, "publicKeyPEM")
		if privPEM != "" && pubPEM != "" {
			proof, pErr := traeSignDeviceProof(refreshTok, privPEM, spec.ClientID)
			if pErr == nil {
				devInfo, _ := authRaw["deviceInfo"].(map[string]any)
				if devInfo == nil {
					devInfo = map[string]any{}
				}
				devInfo["DevicePublicKey"] = pubPEM
				if _, ok := devInfo["PlatformCode"]; !ok {
					devInfo["PlatformCode"] = spec.PlatformCode
				}
				if _, ok := devInfo["DeviceType"]; !ok {
					devInfo["DeviceType"] = "PC"
				}
				if _, ok := devInfo["ClientVersion"]; !ok {
					devInfo["ClientVersion"] = traeDefaultIDEVer
				}
				body := map[string]any{
					"ClientID":     spec.ClientID,
					"ClientSecret": "",
					"RefreshToken": refreshTok,
					"DeviceInfo":   devInfo,
					"DeviceProof":  proof,
					"IDEVersion":   traeDefaultIDEVer,
				}
				if resp, err := r.postTraeJSON(ctx, strings.TrimRight(origin, "/")+traeAuthCodeExchangePath, accessTok, "", body); err == nil {
					at := extractTraeNestedString(resp, []string{"Result", "Token"}, []string{"Result", "AccessToken"}, []string{"Token"}, []string{"accessToken"})
					rt := extractTraeNestedString(resp, []string{"Result", "RefreshToken"}, []string{"refreshToken"})
					exp := extractTraeNestedTimestampMs(resp, []string{"Result", "TokenExpireAt"}, []string{"Result", "ExpiresAt"}, []string{"expiresAt"})
					if at != "" {
						return at, rt, exp, nil
					}
				}
			}
		}
	}
	resp, err := r.exchangeTraeLegacyRefresh(ctx, spec, origin, refreshTok, accessTok)
	if err != nil {
		return "", "", 0, err
	}
	at := extractTraeNestedString(resp, []string{"Result", "Token"}, []string{"Result", "AccessToken"}, []string{"Token"}, []string{"accessToken"})
	rt := extractTraeNestedString(resp, []string{"Result", "RefreshToken"}, []string{"refreshToken"})
	exp := extractTraeNestedTimestampMs(resp, []string{"Result", "TokenExpireAt"}, []string{"Result", "ExpiresAt"}, []string{"expiresAt"})
	return at, rt, exp, nil
}

func (r *Runtime) persistTraeAccountUpdate(ctx context.Context, acc storedTraeAccount) {
	r.mu.Lock()
	r.upsertTraeLocked(acc)
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
}

