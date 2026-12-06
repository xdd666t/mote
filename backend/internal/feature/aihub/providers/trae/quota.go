package trae

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/store"
	"mote/backend/internal/feature/aihub/providers"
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

func (d *Driver) refreshTraeAccount(ctx context.Context, accountID string) error {
	mu := d.deps.Locks.ForAccount(model.PlatformTrae, accountID)
	mu.Lock()
	defer mu.Unlock()

	acc, ok := d.deps.Repo.FindTraeAccount(accountID)
	if !ok {
		return fmt.Errorf("未找到 Trae 账号: %s", accountID)
	}
	ctx = d.deps.Host.WithAccountProxy(ctx, model.PlatformTrae, accountID)
	variant := model.NormalizeTraeVariant(acc.Variant)
	spec := traeSpecForVariant(variant)
	accessTok := d.deps.Env.OpenSecret(acc.AccessTokenSealed)
	refreshTok := d.deps.Env.OpenSecret(acc.RefreshTokenSealed)
	authRaw := providers.UnsealJSONMap(d.deps.Env, acc.AuthRawSealed)
	dkRaw := providers.UnsealJSONMap(d.deps.Env, acc.DeviceKeyPairSealed)

	if strings.TrimSpace(accessTok) == "" {
		return errors.New("Trae 账号缺少 accessToken")
	}

	// 单写防顶号守卫：若目标 Trae 客户端正在运行且本机 storage 正持有该账号，禁止触发 ExchangeToken
	protectedLive := d.isTraeAccountLiveInClient(acc)
	if protectedLive {
		storagePath := d.traeStoragePathForVariant(variant)
		if local, err := readTraeLocalAuth(storagePath, variant); err == nil && local.AccessToken != "" && local.ExpiresAt > acc.ExpiresAt {
			accessTok = local.AccessToken
			if local.RefreshToken != "" {
				refreshTok = local.RefreshToken
			}
			acc.ExpiresAt = local.ExpiresAt
			if s, sErr := d.deps.Env.SealSecret(accessTok); sErr == nil {
				acc.AccessTokenSealed = s
			}
			if refreshTok != "" {
				if s, sErr := d.deps.Env.SealSecret(refreshTok); sErr == nil {
					acc.RefreshTokenSealed = s
				}
			}
		}
	}

	loginHost := providers.FirstString(authRaw, "host", "loginHost")
	origin := d.traeAPIOriginForAccount(spec, loginHost, acc.Region)

	// 按官方 24h 剩余窗口判断是否需要刷新 Token（非运行中保护时）
	if !protectedLive && refreshTok != "" && shouldRefreshTraeToken(acc.ExpiresAt) {
		if newAT, newRT, newExp, refErr := d.tryRefreshTraeToken(ctx, spec, origin, accessTok, refreshTok, authRaw, dkRaw); refErr == nil && newAT != "" {
			accessTok = newAT
			if newRT != "" {
				refreshTok = newRT
			}
			if newExp > 0 {
				acc.ExpiresAt = newExp
			}
			if s, sErr := d.deps.Env.SealSecret(accessTok); sErr == nil {
				acc.AccessTokenSealed = s
			}
			if refreshTok != "" {
				if s, sErr := d.deps.Env.SealSecret(refreshTok); sErr == nil {
					acc.RefreshTokenSealed = s
				}
			}
		}
	}

	// 1. CheckLogin 检测登录态有效性
	if chkResp, err := d.postTraeJSON(ctx, strings.TrimRight(origin, "/")+traeCheckLoginPath, accessTok, "", map[string]any{}); err == nil {
		errCode := providers.ExtractNestedString(chkResp, []string{"ResponseMetadata", "Error", "Code"}, []string{"code"})
		if traeInvalidLoginCodes[errCode] {
			acc.RequiresReauth = true
			acc.ReauthReason = fmt.Sprintf("Trae 登录态已失效 (code=%s)", errCode)
			acc.QuotaError = acc.ReauthReason
			d.persistTraeAccountUpdate(ctx, acc)
			return errors.New(acc.ReauthReason)
		}
	}

	// 2. GetUserInfo 补全昵称/邮箱/区域
	if profResp, err := d.postTraeJSON(ctx, strings.TrimRight(origin, "/")+traeGetUserInfoPath, accessTok, "", map[string]any{}); err == nil {
		if uid := providers.ExtractNestedString(profResp, []string{"Result", "UserID"}, []string{"Result", "userId"}); uid != "" {
			acc.UserID = uid
		}
		if em := providers.ExtractNestedString(profResp, []string{"Result", "Email"}, []string{"Result", "NonPlainTextEmail"}); em != "" {
			acc.Email = strings.ToLower(em)
		}
		if nn := providers.ExtractNestedString(profResp, []string{"Result", "ScreenName"}, []string{"Result", "Nickname"}); nn != "" {
			acc.Nickname = nn
		}
		if rg := providers.ExtractNestedString(profResp, []string{"Result", "StoreRegion"}, []string{"Result", "AIRegion"}); rg != "" {
			acc.Region = rg
		}
		if raw, mErr := json.Marshal(profResp); mErr == nil {
			if s, sErr := d.deps.Env.SealSecret(string(raw)); sErr == nil {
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
		resp, err := d.postTraeJSON(ctx, strings.TrimRight(origin, "/")+p, accessTok, "Cloud-IDE-JWT", map[string]any{})
		if err != nil {
			errs = append(errs, p+": "+err.Error())
			continue
		}
		entRaw = resp
		if raw, mErr := json.Marshal(resp); mErr == nil {
			if s, sErr := d.deps.Env.SealSecret(string(raw)); sErr == nil {
				acc.EntitlementRawSealed = s
			}
		}
		if pt := providers.ExtractNestedString(resp, []string{"data", "user_pay_identity_str"}, []string{"user_pay_identity_str"}, []string{"data", "detail", "user_pay_identity_str"}); pt != "" {
			acc.PlanType = pt
		}
		if rs := providers.ExtractNestedTimestampMs(resp, []string{"data", "detail", "subscription_renew_time"}, []string{"detail", "subscription_renew_time"}); rs > 0 {
			acc.PlanResetAt = rs
		}
		break
	}

	for _, p := range usagePaths {
		resp, err := d.postTraeJSON(ctx, strings.TrimRight(origin, "/")+p, accessTok, "Cloud-IDE-JWT", usageBody)
		if err != nil {
			errs = append(errs, p+": "+err.Error())
			continue
		}
		usageRaw = resp
		break
	}

	// CN 非积分制时补充拉取 user_current_entitlement_list 以解析速通 fast_request
	if spec.IsCN && !isTraeCreditsBilling(usageRaw) {
		if listResp, err := d.postTraeJSON(ctx, strings.TrimRight(origin, "/")+traeCNEntitlementListPath, accessTok, "Cloud-IDE-JWT", usageBody); err == nil {
			listResp["_cockpit_source"] = "user_current_entitlement_list"
			usageRaw = listResp
		}
	}

	now := time.Now().UnixMilli()
	if usageRaw != nil {
		if raw, mErr := json.Marshal(usageRaw); mErr == nil {
			if s, sErr := d.deps.Env.SealSecret(string(raw)); sErr == nil {
				acc.UsageRawSealed = s
			}
		}
		srvRaw := providers.UnsealJSONMap(d.deps.Env, acc.ServerRawSealed)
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
	d.persistTraeAccountUpdate(ctx, acc)
	if usageRaw != nil {
		d.deps.Host.OnTraeQuotaUpdated(ctx, acc)
	}
	if usageRaw == nil && len(errs) > 0 {
		return errors.New(acc.QuotaError)
	}
	return nil
}

func (d *Driver) isTraeAccountLiveInClient(acc model.StoredTraeAccount) bool {
	variant := model.NormalizeTraeVariant(acc.Variant)
	if !d.isTraeVariantRunning(variant) {
		return false
	}
	local, err := readTraeLocalAuth(d.traeStoragePathForVariant(variant), variant)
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

func (d *Driver) tryRefreshTraeToken(
	ctx context.Context,
	spec traeVariantSpec,
	origin, accessTok, refreshTok string,
	authRaw, dkRaw map[string]any,
) (string, string, int64, error) {
	if dkRaw != nil {
		privPEM := providers.FirstString(dkRaw, "privateKeyPEM")
		pubPEM := providers.FirstString(dkRaw, "publicKeyPEM")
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
				if resp, err := d.postTraeJSON(ctx, strings.TrimRight(origin, "/")+traeAuthCodeExchangePath, accessTok, "", body); err == nil {
					at := providers.ExtractNestedString(resp, []string{"Result", "Token"}, []string{"Result", "AccessToken"}, []string{"Token"}, []string{"accessToken"})
					rt := providers.ExtractNestedString(resp, []string{"Result", "RefreshToken"}, []string{"refreshToken"})
					exp := providers.ExtractNestedTimestampMs(resp, []string{"Result", "TokenExpireAt"}, []string{"Result", "ExpiresAt"}, []string{"expiresAt"})
					if at != "" {
						return at, rt, exp, nil
					}
				}
			}
		}
	}
	resp, err := d.exchangeTraeLegacyRefresh(ctx, spec, origin, refreshTok, accessTok)
	if err != nil {
		return "", "", 0, err
	}
	at := providers.ExtractNestedString(resp, []string{"Result", "Token"}, []string{"Result", "AccessToken"}, []string{"Token"}, []string{"accessToken"})
	rt := providers.ExtractNestedString(resp, []string{"Result", "RefreshToken"}, []string{"refreshToken"})
	exp := providers.ExtractNestedTimestampMs(resp, []string{"Result", "TokenExpireAt"}, []string{"Result", "ExpiresAt"}, []string{"expiresAt"})
	return at, rt, exp, nil
}

func (d *Driver) persistTraeAccountUpdate(ctx context.Context, acc model.StoredTraeAccount) {
	d.deps.Repo.Lock()
	store.UpsertTraeLocked(d.deps.Repo.StateLocked(), acc)
	_ = d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()
}

