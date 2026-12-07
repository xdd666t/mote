package copilot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
)

type ghUserResp struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type ghEmailItem struct {
	Email    string `json:"email"`
	Primary  bool   `json:"primary"`
	Verified bool   `json:"verified"`
}

type copilotTokenResp struct {
	Token                string         `json:"token"`
	ExpiresAt            int64          `json:"expires_at"`
	RefreshIn            int64          `json:"refresh_in"`
	SKU                  string         `json:"sku"`
	ChatEnabled          *bool          `json:"chat_enabled"`
	LimitedUserQuotas    map[string]any `json:"limited_user_quotas"`
	LimitedUserResetDate int64          `json:"limited_user_reset_date"`
	Message              string         `json:"message"`
}

type copilotUserInfoResp struct {
	CopilotPlan       string         `json:"copilot_plan"`
	TokenBasedBilling *bool          `json:"token_based_billing"`
	QuotaSnapshots    map[string]any `json:"quota_snapshots"`
	QuotaResetDate    string         `json:"quota_reset_date"`
}

func (p *Plugin) httpClient(ctx context.Context) *http.Client {
	if p.svc.Host != nil && p.svc.Host.HTTPClient() != nil {
		return p.svc.Host.HTTPClient()
	}
	return &http.Client{Timeout: 25 * time.Second}
}

func (p *Plugin) doJSONGet(ctx context.Context, endpoint, authHeader, accept string) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("User-Agent", copilotUserAgent)
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", githubAPIVersion)
	req.Header.Set("Authorization", authHeader)
	resp, err := p.httpClient(ctx).Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, body, err
}

func (p *Plugin) fetchGitHubProfile(ctx context.Context, ghToken string) (ghUserResp, string, error) {
	status, body, err := p.doJSONGet(ctx, p.apiBase()+"/user", "Bearer "+ghToken, "application/vnd.github+json")
	if err != nil {
		return ghUserResp{}, "", fmt.Errorf("请求 GitHub 用户资料失败: %w", err)
	}
	if status == http.StatusUnauthorized {
		return ghUserResp{}, "", errors.New("REAUTH: GitHub Token 已失效 (HTTP 401)")
	}
	if status < 200 || status >= 300 {
		return ghUserResp{}, "", fmt.Errorf("请求 GitHub 用户资料失败 (HTTP %d)", status)
	}
	var user ghUserResp
	if err = json.Unmarshal(body, &user); err != nil || strings.TrimSpace(user.Login) == "" {
		return ghUserResp{}, "", errors.New("解析 GitHub 用户资料失败")
	}
	email := strings.TrimSpace(user.Email)
	if email == "" {
		eStatus, eBody, eErr := p.doJSONGet(ctx, p.apiBase()+"/user/emails", "Bearer "+ghToken, "application/vnd.github+json")
		if eErr == nil && eStatus >= 200 && eStatus < 300 {
			var list []ghEmailItem
			if json.Unmarshal(eBody, &list) == nil {
				for _, item := range list {
					if item.Primary && item.Verified && strings.TrimSpace(item.Email) != "" {
						email = strings.TrimSpace(item.Email)
						break
					}
				}
				if email == "" {
					for _, item := range list {
						if item.Verified && strings.TrimSpace(item.Email) != "" {
							email = strings.TrimSpace(item.Email)
							break
						}
					}
				}
			}
		}
	}
	return user, email, nil
}

func (p *Plugin) fetchCopilotData(ctx context.Context, ghToken string) (copilotTokenResp, copilotUserInfoResp, error) {
	status, body, err := p.doJSONGet(ctx, p.apiBase()+"/copilot_internal/v2/token", "token "+ghToken, "application/json")
	if err != nil {
		return copilotTokenResp{}, copilotUserInfoResp{}, fmt.Errorf("请求 Copilot 令牌失败: %w", err)
	}
	if status == http.StatusUnauthorized {
		return copilotTokenResp{}, copilotUserInfoResp{}, errors.New("REAUTH: GitHub 授权已失效，请重新登录")
	}
	if status == http.StatusForbidden {
		return copilotTokenResp{}, copilotUserInfoResp{}, errors.New("当前 GitHub 账号未开通 Copilot 或缺少所需权限 (HTTP 403)")
	}
	if status < 200 || status >= 300 {
		return copilotTokenResp{}, copilotUserInfoResp{}, fmt.Errorf("请求 Copilot 令牌失败 (HTTP %d)", status)
	}
	var tok copilotTokenResp
	if err = json.Unmarshal(body, &tok); err != nil {
		return copilotTokenResp{}, copilotUserInfoResp{}, fmt.Errorf("解析 Copilot 令牌响应失败: %w", err)
	}

	var uInfo copilotUserInfoResp
	uStatus, uBody, uErr := p.doJSONGet(ctx, p.apiBase()+"/copilot_internal/user", "token "+ghToken, "application/json")
	if uErr == nil && uStatus >= 200 && uStatus < 300 {
		_ = json.Unmarshal(uBody, &uInfo)
	}
	return tok, uInfo, nil
}

func parseTokenKVMap(tok string) map[string]string {
	out := map[string]string{}
	prefix := strings.SplitN(tok, ":", 2)[0]
	for _, seg := range strings.Split(prefix, ";") {
		k, v, ok := strings.Cut(seg, "=")
		if ok && strings.TrimSpace(k) != "" {
			out[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return out
}

func parseSnapshotMetric(raw map[string]any, key, label string) QuotaMetric {
	m := QuotaMetric{Key: key, Label: label}
	if raw == nil {
		return m
	}
	if unl, ok := hostenv.ParseJSONBool(raw, "unlimited"); ok && unl {
		m.Unlimited = true
		m.Percentage = 100
		m.HasData = true
		return m
	}
	ent, hasEnt := hostenv.AnyFloat(raw["entitlement"])
	rem, hasRem := hostenv.AnyFloat(raw["remaining"])
	pct, hasPct := hostenv.AnyFloat(raw["percent_remaining"])
	if !hasPct && hasEnt && ent > 0 && hasRem {
		pct = (math.Max(0, rem) / ent) * 100
		hasPct = true
	}
	if hasPct {
		m.Total = ent
		m.Remaining = math.Max(0, rem)
		m.Percentage = hostenv.ClampQuotaInt(int(math.Round(pct)))
		m.HasData = true
	}
	return m
}

func buildCopilotQuota(tok copilotTokenResp, uInfo copilotUserInfoResp, nowMs int64) Quota {
	q := Quota{
		Plan:         spi.NonEmptyOr(strings.TrimSpace(uInfo.CopilotPlan), strings.TrimSpace(tok.SKU)),
		ChatEnabled:  tok.ChatEnabled == nil || *tok.ChatEnabled,
		ResetDateRaw: strings.TrimSpace(uInfo.QuotaResetDate),
		UpdatedAt:    nowMs,
	}
	if uInfo.TokenBasedBilling != nil {
		q.TokenBasedBilling = *uInfo.TokenBasedBilling
	}
	if q.ResetDateRaw != "" {
		q.ResetAtMs = hostenv.ParseTimestampMs(q.ResetDateRaw)
	}
	if q.ResetAtMs <= 0 && tok.LimitedUserResetDate > 0 {
		q.ResetAtMs = hostenv.ParseTimestampMs(tok.LimitedUserResetDate)
	}

	if len(uInfo.QuotaSnapshots) > 0 {
		if pm, ok := uInfo.QuotaSnapshots["premium_interactions"].(map[string]any); ok {
			q.Premium = parseSnapshotMetric(pm, "premium", "高级模型")
		} else if pm, ok := uInfo.QuotaSnapshots["premium_models"].(map[string]any); ok {
			q.Premium = parseSnapshotMetric(pm, "premium", "高级模型")
		}
		if cm, ok := uInfo.QuotaSnapshots["chat"].(map[string]any); ok {
			q.Chat = parseSnapshotMetric(cm, "chat", "Chat")
		}
		if im, ok := uInfo.QuotaSnapshots["completions"].(map[string]any); ok {
			q.Inline = parseSnapshotMetric(im, "inline", "补全")
		}
	}

	if len(tok.LimitedUserQuotas) > 0 {
		kv := parseTokenKVMap(tok.Token)
		if !q.Inline.HasData {
			if rem, ok := hostenv.AnyFloat(tok.LimitedUserQuotas["completions"]); ok {
				tot := rem
				if s, ok := kv["cq"]; ok {
					if parsed, err := strconv.ParseFloat(s, 64); err == nil && parsed > 0 {
						tot = parsed
					}
				}
				if tot > 0 {
					q.Inline = QuotaMetric{
						Key: "inline", Label: "补全", Remaining: math.Max(0, rem), Total: tot,
						Percentage: hostenv.ClampQuotaInt(int(math.Round(math.Max(0, rem) / tot * 100))), HasData: true,
					}
				}
			}
		}
		if !q.Chat.HasData {
			if rem, ok := hostenv.AnyFloat(tok.LimitedUserQuotas["chat"]); ok {
				tot := rem
				if s, ok := kv["tq"]; ok {
					if parsed, err := strconv.ParseFloat(s, 64); err == nil && parsed > 0 {
						tot = parsed
					}
				}
				if tot > 0 {
					q.Chat = QuotaMetric{
						Key: "chat", Label: "Chat", Remaining: math.Max(0, rem), Total: tot,
						Percentage: hostenv.ClampQuotaInt(int(math.Round(math.Max(0, rem) / tot * 100))), HasData: true,
					}
				}
			}
		}
	}

	metrics := []QuotaMetric{q.Premium, q.Chat, q.Inline}
	hasAny := false
	allUnlimited := true
	minPct := 100
	for _, m := range metrics {
		if !m.HasData {
			continue
		}
		hasAny = true
		if !m.Unlimited {
			allUnlimited = false
			if m.Percentage < minPct {
				minPct = m.Percentage
			}
		}
	}
	if hasAny {
		q.HasUsage = true
		if allUnlimited {
			q.IsUnlimited = true
			q.RemainingPercent = 100
		} else {
			q.RemainingPercent = minPct
		}
	}
	return q
}

func (p *Plugin) buildUpsertFromGitHubToken(ctx context.Context, ghToken, tokenType, scope string) (spi.UpsertAccountCmd, error) {
	ghToken = strings.TrimSpace(ghToken)
	if ghToken == "" {
		return spi.UpsertAccountCmd{}, errors.New("GitHub Access Token 不能为空")
	}
	user, email, err := p.fetchGitHubProfile(ctx, ghToken)
	if err != nil {
		return spi.UpsertAccountCmd{}, err
	}
	tokResp, uInfo, copErr := p.fetchCopilotData(ctx, ghToken)
	nowMs := time.Now().UnixMilli()

	pl := Payload{
		GitHubLogin:       user.Login,
		GitHubID:          user.ID,
		GitHubName:        strings.TrimSpace(user.Name),
		GitHubEmail:       email,
		TokenType:         spi.NonEmptyOr(strings.TrimSpace(tokenType), "bearer"),
		Scope:             strings.TrimSpace(scope),
		CopilotPlan:       spi.NonEmptyOr(strings.TrimSpace(uInfo.CopilotPlan), strings.TrimSpace(tokResp.SKU)),
		ChatEnabled:       tokResp.ChatEnabled,
		TokenBasedBilling: uInfo.TokenBasedBilling,
	}
	creds := Credentials{
		GitHubAccessToken: ghToken,
		CopilotToken:      tokResp.Token,
		CopilotExpiresAt:  tokResp.ExpiresAt,
		CopilotRefreshIn:  tokResp.RefreshIn,
		QuotaSnapshotsRaw: uInfo.QuotaSnapshots,
		LimitedQuotasRaw:  tokResp.LimitedUserQuotas,
		QuotaResetDateRaw: uInfo.QuotaResetDate,
		LimitedResetDate:  tokResp.LimitedUserResetDate,
	}
	cmd := spi.UpsertAccountCmd{
		ID:                "ghcp_" + strings.ToLower(user.Login),
		Platform:          PlatformID,
		Identity:          spi.NonEmptyOr(email, user.Login),
		DisplayName:       user.Login,
		CredentialsSealed: p.sealCredentials(creds),
		Payload:           hostenv.MustMarshalJSON(pl),
		MarkRefreshed:     true,
		LastRefreshedAt:   nowMs,
	}
	if copErr != nil {
		cmd.QuotaError = copErr.Error()
	} else {
		q := buildCopilotQuota(tokResp, uInfo, nowMs)
		cmd.Quota = hostenv.MustMarshalJSON(q)
	}
	return cmd, nil
}

func (p *Plugin) RefreshAccount(ctx context.Context, acc spi.StoredAccount, _ bool) (spi.AccountMutation, error) {
	creds := p.openCredentials(acc)
	if strings.TrimSpace(creds.GitHubAccessToken) == "" {
		reauth := true
		reason := "缺少 GitHub Access Token，请重新授权"
		return spi.AccountMutation{RequiresReauth: &reauth, ReauthReason: &reason}, errors.New(reason)
	}
	ctx = p.svc.Proxy.WithAccountProxy(ctx, PlatformID, acc.ID)
	user, email, profErr := p.fetchGitHubProfile(ctx, creds.GitHubAccessToken)
	if profErr != nil {
		if strings.HasPrefix(profErr.Error(), "REAUTH:") {
			reauth := true
			reason := strings.TrimSpace(strings.TrimPrefix(profErr.Error(), "REAUTH:"))
			return spi.AccountMutation{RequiresReauth: &reauth, ReauthReason: &reason}, errors.New(reason)
		}
		return spi.AccountMutation{}, profErr
	}
	tokResp, uInfo, err := p.fetchCopilotData(ctx, creds.GitHubAccessToken)
	if err != nil {
		if strings.HasPrefix(err.Error(), "REAUTH:") {
			reauth := true
			reason := strings.TrimSpace(strings.TrimPrefix(err.Error(), "REAUTH:"))
			return spi.AccountMutation{RequiresReauth: &reauth, ReauthReason: &reason}, errors.New(reason)
		}
		return spi.AccountMutation{}, err
	}

	nowMs := time.Now().UnixMilli()
	pl := decodePayload(acc)
	pl.GitHubLogin = spi.NonEmptyOr(user.Login, pl.GitHubLogin)
	if user.ID > 0 {
		pl.GitHubID = user.ID
	}
	pl.GitHubName = spi.NonEmptyOr(strings.TrimSpace(user.Name), pl.GitHubName)
	pl.GitHubEmail = spi.NonEmptyOr(email, pl.GitHubEmail)
	pl.CopilotPlan = spi.NonEmptyOr(strings.TrimSpace(uInfo.CopilotPlan), spi.NonEmptyOr(strings.TrimSpace(tokResp.SKU), pl.CopilotPlan))
	pl.ChatEnabled = tokResp.ChatEnabled
	pl.TokenBasedBilling = uInfo.TokenBasedBilling

	creds.CopilotToken = tokResp.Token
	creds.CopilotExpiresAt = tokResp.ExpiresAt
	creds.CopilotRefreshIn = tokResp.RefreshIn
	creds.QuotaSnapshotsRaw = uInfo.QuotaSnapshots
	creds.LimitedQuotasRaw = tokResp.LimitedUserQuotas
	creds.QuotaResetDateRaw = uInfo.QuotaResetDate
	creds.LimitedResetDate = tokResp.LimitedUserResetDate

	q := buildCopilotQuota(tokResp, uInfo, nowMs)
	sealed := p.sealCredentials(creds)
	reauthFalse := false
	empty := ""
	ident := spi.NonEmptyOr(pl.GitHubEmail, pl.GitHubLogin)
	disp := pl.GitHubLogin
	return spi.AccountMutation{
		Identity:          &ident,
		DisplayName:       &disp,
		RequiresReauth:    &reauthFalse,
		ReauthReason:      &empty,
		QuotaError:        &empty,
		CredentialsSealed: &sealed,
		Payload:           hostenv.MustMarshalJSON(pl),
		Quota:             hostenv.MustMarshalJSON(q),
		TouchedRefreshed:  true,
	}, nil
}

func (p *Plugin) ImportTokens(ctx context.Context, text string) (int, int, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return 0, 0, errors.New("请输入 GitHub OAuth Token 或 JSON 内容")
	}
	var cmds []spi.UpsertAccountCmd
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		var arr []map[string]any
		if strings.HasPrefix(trimmed, "[") {
			if err := json.Unmarshal([]byte(trimmed), &arr); err != nil {
				return 0, 0, fmt.Errorf("JSON 数组解析失败: %w", err)
			}
		} else {
			var obj map[string]any
			if err := json.Unmarshal([]byte(trimmed), &obj); err != nil {
				return 0, 0, fmt.Errorf("JSON 对象解析失败: %w", err)
			}
			arr = []map[string]any{obj}
		}
		for _, item := range arr {
			cmd, claimed, err := p.ClaimImportItem(item, PlatformID)
			if err == nil && claimed {
				cmds = append(cmds, cmd)
			}
		}
	} else {
		for _, line := range strings.Split(trimmed, "\n") {
			tok := strings.TrimSpace(line)
			if tok == "" {
				continue
			}
			cmd, err := p.buildUpsertFromGitHubToken(ctx, tok, "bearer", "")
			if err != nil {
				return 0, 0, err
			}
			cmds = append(cmds, cmd)
		}
	}
	if len(cmds) == 0 {
		return 0, 0, errors.New("未识别到有效的 GitHub Copilot 凭据")
	}
	added, updated := 0, 0
	for _, cmd := range cmds {
		_, isNew, err := p.svc.Store.UpsertAccount(ctx, cmd)
		if err != nil {
			return added, updated, err
		}
		if isNew {
			added++
		} else {
			updated++
		}
	}
	return added, updated, nil
}
