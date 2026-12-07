package codebuddy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
)

func (p *Plugin) postBillingMeter(ctx context.Context, pl Payload, accessToken, path string, payload map[string]any) (map[string]any, int, error) {
	base := p.apiBase(pl.Partition)
	rawBody, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, bytes.NewReader(rawBody))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", codebuddyBrowserUA)
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(accessToken))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	if pl.UID != "" {
		req.Header.Set("X-User-Id", pl.UID)
	}
	if pl.EnterpriseID != "" {
		req.Header.Set("X-Enterprise-Id", pl.EnterpriseID)
		req.Header.Set("X-Tenant-Id", pl.EnterpriseID)
	}
	if pl.Domain != "" {
		req.Header.Set("X-Domain", pl.Domain)
	}
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	var parsed map[string]any
	_ = json.Unmarshal(body, &parsed)
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return parsed, resp.StatusCode, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return parsed, resp.StatusCode, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if code, ok := hostenv.JSONInt64Field(parsed, "code"); ok && code != 0 && code != 200 {
		msg := spi.NonEmptyOr(hostenv.FirstString(parsed, "message", "msg"), fmt.Sprintf("code=%d", code))
		return parsed, resp.StatusCode, fmt.Errorf("%s", msg)
	}
	return parsed, resp.StatusCode, nil
}

func extractResourceAccounts(body map[string]any) []map[string]any {
	candidates := [][]string{
		{"data", "resources"},
		{"data", "data", "resources"},
		{"data", "Response", "Data", "Accounts"},
		{"data", "data", "Response", "Data", "Accounts"},
		{"Response", "Data", "Accounts"},
	}
	for _, path := range candidates {
		var cur any = body
		ok := true
		for _, seg := range path {
			m, isMap := cur.(map[string]any)
			if !isMap {
				ok = false
				break
			}
			cur = m[seg]
		}
		if !ok {
			continue
		}
		if arr, isArr := cur.([]any); isArr {
			var out []map[string]any
			for _, el := range arr {
				if m, isM := el.(map[string]any); isM {
					out = append(out, m)
				}
			}
			return out
		}
	}
	return nil
}

func parseDateTimeMs(raw string) int64 {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t.UnixMilli()
		}
	}
	return hostenv.ParseTimestampMs(s)
}

func (p *Plugin) fetchQuota(ctx context.Context, pl Payload, accessToken string) (Quota, error) {
	nowMs := time.Now().UnixMilli()
	if pl.EnterpriseID != "" {
		body, status, err := p.postBillingMeter(ctx, pl, accessToken, "/v2/billing/meter/get-enterprise-user-usage", map[string]any{})
		if err != nil {
			return Quota{}, &statusErr{status: status, msg: "查询 CodeBuddy 企业额度失败: " + err.Error()}
		}
		data, _ := body["data"].(map[string]any)
		if inner, ok := data["data"].(map[string]any); ok {
			data = inner
		}
		limitNum, hasLimit := hostenv.AnyFloat(data["limit_num"])
		if !hasLimit {
			limitNum, hasLimit = hostenv.AnyFloat(data["limitNum"])
		}
		usedNum, _ := hostenv.AnyFloat(data["used_num"])
		if usedNum == 0 {
			if u, ok := hostenv.AnyFloat(data["usedNum"]); ok {
				usedNum = u
			} else if u, ok := hostenv.AnyFloat(data["credit"]); ok {
				usedNum = u
			}
		}
		unlimited := hasLimit && limitNum < 0
		rem := 0.0
		pct := 0
		if unlimited {
			pct = 100
		} else if hasLimit && limitNum > 0 {
			rem = math.Max(0, limitNum-usedNum)
			pct = hostenv.ClampQuotaInt(int(math.Round(rem / limitNum * 100.0)))
		}
		resetMs := parseDateTimeMs(hostenv.FirstString(data, "cycle_reset_time", "cycleResetTime", "cycle_end_time", "cycleEndTime"))
		return Quota{
			Plan:             "ENTERPRISE",
			IsEnterprise:     true,
			TotalCredits:     math.Max(0, limitNum),
			UsedCredits:      usedNum,
			RemainingCredits: rem,
			RemainingPercent: pct,
			IsUnlimited:      unlimited,
			HasUsage:         hasLimit,
			ResetAtMs:        resetMs,
			UpdatedAt:        nowMs,
		}, nil
	}

	if qV59, fallback, vErr := p.fetchQuotaV59(ctx, pl, accessToken); vErr != nil {
		return Quota{}, vErr
	} else if !fallback {
		return qV59, nil
	}

	now := time.Now()
	reqPayload := map[string]any{
		"PageNumber":               1,
		"PageSize":                 100,
		"ProductCode":              "p_tcaca",
		"Status":                   []int{0, 3},
		"PackageEndTimeRangeBegin": now.Format("2006-01-02 15:04:05"),
		"PackageEndTimeRangeEnd":   now.AddDate(101, 0, 0).Format("2006-01-02 15:04:05"),
	}
	body, status, err := p.postBillingMeter(ctx, pl, accessToken, "/v2/billing/meter/get-user-resource", reqPayload)
	if err != nil {
		return Quota{}, &statusErr{status: status, msg: "查询 CodeBuddy 资源包额度失败: " + err.Error()}
	}
	items := extractResourceAccounts(body)
	return buildCodeBuddyQuotaFromItems(items, pl.PlanType, nil, nil, nowMs), nil
}

func firstFloat(m map[string]any, keys ...string) (float64, bool) {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if f, fOk := hostenv.AnyFloat(v); fOk {
				return f, true
			}
		}
	}
	return 0, false
}

type statusErr struct {
	status int
	msg    string
}

func (e *statusErr) Error() string { return e.msg }

func (p *Plugin) RefreshAccount(ctx context.Context, acc spi.StoredAccount, _ bool) (spi.AccountMutation, error) {
	if p.svc.Proxy != nil {
		ctx = p.svc.Proxy.WithAccountProxy(ctx, PlatformID, acc.ID)
	}
	pl := decodePayload(acc)
	creds := p.openCredentials(acc)
	if creds.AccessToken == "" {
		reauth := true
		reason := "缺少 CodeBuddy Access Token，请重新授权"
		return spi.AccountMutation{RequiresReauth: &reauth, ReauthReason: &reason, TouchedRefreshed: true}, nil
	}

	credsChanged := false
	if creds.RefreshToken != "" && (pl.ExpiresAt == 0 || time.Now().UnixMilli() >= pl.ExpiresAt-5*60*1000) {
		if newAT, newRT, newExp, newDom, err := p.refreshAccessToken(ctx, pl.Partition, creds.AccessToken, creds.RefreshToken, pl.Domain); err == nil {
			creds.AccessToken = newAT
			if newRT != "" {
				creds.RefreshToken = newRT
			}
			if newExp > 0 {
				pl.ExpiresAt = newExp
			}
			if newDom != "" {
				pl.Domain = newDom
			}
			credsChanged = true
		}
	}

	q, err := p.fetchQuota(ctx, pl, creds.AccessToken)
	if err != nil {
		if se, ok := err.(*statusErr); ok && se.status == http.StatusUnauthorized {
			if !credsChanged && creds.RefreshToken != "" {
				if newAT, newRT, newExp, newDom, rErr := p.refreshAccessToken(ctx, pl.Partition, creds.AccessToken, creds.RefreshToken, pl.Domain); rErr == nil {
					creds.AccessToken = newAT
					if newRT != "" {
						creds.RefreshToken = newRT
					}
					if newExp > 0 {
						pl.ExpiresAt = newExp
					}
					if newDom != "" {
						pl.Domain = newDom
					}
					credsChanged = true
					q, err = p.fetchQuota(ctx, pl, creds.AccessToken)
				}
			}
		} else if isCBTransientError(err) {
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
				q, err = p.fetchQuota(ctx, pl, creds.AccessToken)
			}
		}
	}
	if err != nil {
		if se, ok := err.(*statusErr); ok && se.status == http.StatusTooManyRequests && p.svc.Host != nil {
			p.svc.Host.RecordRateLimit(PlatformID, acc.ID, 0, "codebuddy_429", true)
		}
		errMsg := err.Error()
		mut := spi.AccountMutation{QuotaError: &errMsg, Payload: hostenv.MustMarshalJSON(pl), TouchedRefreshed: true}
		if credsChanged {
			sealed := p.sealCredentials(creds)
			mut.CredentialsSealed = &sealed
		}
		if se, ok := err.(*statusErr); ok && se.status == http.StatusUnauthorized {
			reauth := true
			reason := "CodeBuddy 登录态已过期，请重新授权"
			mut.RequiresReauth = &reauth
			mut.ReauthReason = &reason
			mut.QuotaError = &reason
			return mut, err
		}
		return mut, err
	}
	if p.svc.Host != nil {
		p.svc.Host.ClearAccountBackoff(PlatformID, acc.ID)
	}

	if specForPartition(pl.Partition).IsCN {
		if st, sErr := p.fetchCheckinStatus(ctx, pl, creds.AccessToken); sErr == nil {
			pl.Checkin = &st
		}
	}
	pl.PlanType = spi.NonEmptyOr(q.Plan, pl.PlanType)
	if q.PaymentType != "" {
		pl.PaymentType = q.PaymentType
	}
	reauthFalse := false
	empty := ""
	mut := spi.AccountMutation{
		Payload:          hostenv.MustMarshalJSON(pl),
		Quota:            hostenv.MustMarshalJSON(q),
		QuotaError:       &empty,
		RequiresReauth:   &reauthFalse,
		ReauthReason:     &empty,
		TouchedRefreshed: true,
	}
	if credsChanged {
		sealed := p.sealCredentials(creds)
		mut.CredentialsSealed = &sealed
		if p.pointerPointsTo(pl.Partition, acc.ID) {
			_ = p.writeCLIAuthFileWithRetry(acc, pl, creds)
		}
	}
	return mut, nil
}
