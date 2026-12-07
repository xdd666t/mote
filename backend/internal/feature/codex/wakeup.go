package codex

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/logging"
)

const (
	DefaultResponsesURL          = "https://chatgpt.com/backend-api/codex/responses"
	DefaultWakeupPrompt          = "hi"
	DefaultWakeupModel           = "gpt-5.6-luna"
	DefaultWakeupReasoningEffort = "medium"

	codexWakeupOriginator     = "codex-tui"
	codexWakeupClientVer      = "0.153.4"
	codexWakeupAccountTimeout = 45 * time.Second
	codexWakeupMaxBodyBytes   = 2 * 1024 * 1024
)

var _ spi.WakeupCapable = (*Plugin)(nil)

// WakeupAccountsInput 是 codex.wakeupAccounts RPC 的批量一键唤醒入参。
type WakeupAccountsInput struct {
	AccountIDs      []string `json:"accountIds"`
	Prompt          string   `json:"prompt,omitempty"`
	Model           string   `json:"model,omitempty"`
	ReasoningEffort string   `json:"reasoningEffort,omitempty"`
	RefreshAfter    *bool    `json:"refreshAfter,omitempty"`
}

// WakeupAccountResult 是单个 Codex 账号的唤醒执行结果。
type WakeupAccountResult struct {
	AccountID         string `json:"accountId"`
	Email             string `json:"email"`
	WorkspaceName     string `json:"workspaceName,omitempty"`
	Success           bool   `json:"success"`
	HTTPStatus        int    `json:"httpStatus,omitempty"`
	Model             string `json:"model"`
	ReasoningEffort   string `json:"reasoningEffort"`
	Reply             string `json:"reply,omitempty"`
	Error             string `json:"error,omitempty"`
	QuotaRefreshError string `json:"quotaRefreshError,omitempty"`
	DurationMs        int64  `json:"durationMs"`
}

// WakeupAccountsResult 是 codex.wakeupAccounts RPC 的批量汇总结果。
type WakeupAccountsResult struct {
	Total        int                   `json:"total"`
	SuccessCount int                   `json:"successCount"`
	FailureCount int                   `json:"failureCount"`
	Cancelled    bool                  `json:"cancelled,omitempty"`
	Model        string                `json:"model"`
	Prompt       string                `json:"prompt"`
	DurationMs   int64                 `json:"durationMs"`
	Records      []WakeupAccountResult `json:"records"`
}

// WakeupAccount 执行 Codex 定时/单账号窗口唤醒（API 直连官方对话端点激活 5h 窗口，成功后自动刷新配额）。
func (p *Plugin) WakeupAccount(ctx context.Context, acc spi.StoredAccount, model string) error {
	rec := p.wakeupSingleAccount(ctx, acc, normalizeWakeupModel(model), DefaultWakeupReasoningEffort, DefaultWakeupPrompt, true)
	if !rec.Success {
		return errors.New(spi.NonEmptyOr(rec.Error, "Codex 唤醒失败"))
	}
	return nil
}

// CancelWakeup 中止当前正在进行的 Codex 一键唤醒批次。
func (p *Plugin) CancelWakeup() bool {
	p.wakeupMu.Lock()
	cancel := p.wakeupCancel
	p.wakeupCancel = nil
	p.wakeupMu.Unlock()
	if cancel == nil {
		return false
	}
	cancel()
	return true
}

// WakeupAccounts 按序批量执行 Codex OAuth 账号的 API 直连唤醒（参考 cockpit-tools 唤醒实现，无需本机 Codex CLI）。
func (p *Plugin) WakeupAccounts(ctx context.Context, in WakeupAccountsInput) (WakeupAccountsResult, error) {
	model := normalizeWakeupModel(in.Model)
	effort := normalizeWakeupReasoningEffort(in.ReasoningEffort)
	prompt := strings.TrimSpace(in.Prompt)
	if prompt == "" {
		prompt = DefaultWakeupPrompt
	}
	refreshAfter := true
	if in.RefreshAfter != nil {
		refreshAfter = *in.RefreshAfter
	}

	if p.svc.Store == nil {
		return WakeupAccountsResult{}, errors.New("Codex 账号存储未就绪")
	}
	allAccs, err := p.svc.Store.ListAccounts(ctx)
	if err != nil {
		return WakeupAccountsResult{}, fmt.Errorf("读取 Codex 账号列表失败: %w", err)
	}
	byID := make(map[string]spi.StoredAccount, len(allAccs))
	for _, a := range allAccs {
		byID[a.ID] = a
	}

	seen := make(map[string]struct{}, len(in.AccountIDs))
	targets := make([]spi.StoredAccount, 0, len(in.AccountIDs))
	for _, rawID := range in.AccountIDs {
		id := strings.TrimSpace(rawID)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		if acc, ok := byID[id]; ok {
			targets = append(targets, acc)
		}
	}
	if len(targets) == 0 {
		return WakeupAccountsResult{}, errors.New("请至少选择一个有效的 Codex OAuth 账号")
	}

	batchCtx, cancel := context.WithCancel(ctx)
	p.wakeupMu.Lock()
	if prev := p.wakeupCancel; prev != nil {
		prev()
	}
	p.wakeupCancel = cancel
	p.wakeupMu.Unlock()
	defer func() {
		cancel()
		p.wakeupMu.Lock()
		p.wakeupCancel = nil
		p.wakeupMu.Unlock()
	}()

	startedAt := time.Now()
	res := WakeupAccountsResult{
		Total:   len(targets),
		Model:   model,
		Prompt:  prompt,
		Records: make([]WakeupAccountResult, 0, len(targets)),
	}

	appendCancelled := func(acc spi.StoredAccount) {
		res.Cancelled = true
		pl := decodePayload(acc)
		res.Records = append(res.Records, WakeupAccountResult{
			AccountID:       acc.ID,
			Email:           spi.NonEmptyOr(acc.Identity, acc.DisplayName),
			WorkspaceName:   pl.AccountName,
			Success:         false,
			Model:           model,
			ReasoningEffort: effort,
			Error:           "已取消唤醒",
		})
		res.FailureCount++
	}

	for idx, acc := range targets {
		if batchCtx.Err() != nil {
			appendCancelled(acc)
			continue
		}
		if idx > 0 && p.svc.Host != nil {
			if !p.svc.Host.SleepWithJitter(batchCtx, 200, 500) {
				appendCancelled(acc)
				continue
			}
		}

		accCtx, accCancel := context.WithTimeout(batchCtx, codexWakeupAccountTimeout)
		rec := p.wakeupSingleAccount(accCtx, acc, model, effort, prompt, refreshAfter)
		accCancel()
		if batchCtx.Err() != nil && !rec.Success {
			res.Cancelled = true
			rec.Error = "已取消唤醒"
		}
		if rec.Success {
			res.SuccessCount++
		} else {
			res.FailureCount++
		}
		res.Records = append(res.Records, rec)
	}

	res.DurationMs = time.Since(startedAt).Milliseconds()
	if p.svc.Events != nil {
		p.svc.Events.NotifyPlatformChanged(PlatformID)
	}
	return res, nil
}

func (p *Plugin) wakeupSingleAccount(
	ctx context.Context,
	acc spi.StoredAccount,
	model, effort, prompt string,
	refreshAfter bool,
) WakeupAccountResult {
	startedAt := time.Now()
	pl := decodePayload(acc)
	rec := WakeupAccountResult{
		AccountID:       acc.ID,
		Email:           spi.NonEmptyOr(acc.Identity, acc.DisplayName),
		WorkspaceName:   pl.AccountName,
		Model:           model,
		ReasoningEffort: effort,
	}
	finish := func(errMsg string) WakeupAccountResult {
		rec.DurationMs = time.Since(startedAt).Milliseconds()
		if errMsg != "" {
			rec.Error = logging.RedactSecrets(errMsg)
		}
		return rec
	}

	if pl.AuthMode == "apikey" {
		return finish("Codex API 直连唤醒仅支持 OAuth 账号（API Key 账号不支持）")
	}
	if acc.RequiresReauth || acc.Status == "disabled" || acc.Status == "banned" || pl.DeviceRestricted || pl.TokenRevoked {
		return finish("账号当前状态不可唤醒，请先检查或重新授权")
	}
	if p.svc.Proxy != nil {
		ctx = p.svc.Proxy.WithAccountProxy(ctx, PlatformID, acc.ID)
	}
	if synced, changed := p.syncAccountFromLocalAuthority(ctx, acc); changed {
		acc = synced
		pl = decodePayload(acc)
	}

	officialUsing := p.isUsedByRunningClient(acc, pl)
	creds := p.openCredentials(acc)
	credsDirty := false

	if (creds.AccessToken == "" || isJWTExpired(creds.AccessToken)) && creds.RefreshToken != "" && !officialUsing {
		refreshed, errCode, err := p.refreshToken(ctx, creds.RefreshToken, creds.IDToken)
		if err != nil {
			class, reauth, revoked, friendly := classifyAuthError(errCode, err.Error())
			if class == authErrReused {
				if synced, changed := p.syncAccountFromLocalAuthority(ctx, acc); changed {
					acc = synced
					pl = decodePayload(acc)
					creds = p.openCredentials(acc)
					err = nil
				}
			}
			if err != nil && (reauth || creds.AccessToken == "") {
				p.recordAuthError(ctx, acc, pl, logging.RedactSecrets(friendly), reauth, revoked)
				return finish(friendly)
			}
		} else {
			creds.AccessToken, creds.RefreshToken, creds.IDToken = refreshed.AccessToken, refreshed.RefreshToken, refreshed.IDToken
			pl.TokenGeneration++
			pl.TokenUpdatedAt = time.Now().Unix()
			credsDirty = true
		}
	}
	if strings.TrimSpace(creds.AccessToken) == "" {
		return finish("账号缺少有效的 access_token，请先刷新或重新授权")
	}

	accountHeader := spi.NonEmptyOr(pl.AccountID, ExtractIdentity(creds.IDToken, creds.AccessToken).AccountID)
	reply, statusCode, retryAfter, err := p.sendWakeupResponsesRequest(ctx, acc.ID, creds.AccessToken, accountHeader, model, effort, prompt)

	if err != nil && statusCode == http.StatusUnauthorized && creds.RefreshToken != "" {
		if synced, changed := p.syncAccountFromLocalAuthority(ctx, acc); changed {
			acc = synced
			pl = decodePayload(acc)
			creds = p.openCredentials(acc)
			accountHeader = spi.NonEmptyOr(pl.AccountID, ExtractIdentity(creds.IDToken, creds.AccessToken).AccountID)
			reply, statusCode, retryAfter, err = p.sendWakeupResponsesRequest(ctx, acc.ID, creds.AccessToken, accountHeader, model, effort, prompt)
		}
		if err != nil && statusCode == http.StatusUnauthorized && !officialUsing {
			refreshed, errCode, refErr := p.refreshToken(ctx, creds.RefreshToken, creds.IDToken)
			if refErr != nil {
				_, reauth, revoked, friendly := classifyAuthError(errCode, refErr.Error())
				p.recordAuthError(ctx, acc, pl, logging.RedactSecrets(friendly), reauth, revoked)
				return finish(friendly)
			}
			creds.AccessToken, creds.RefreshToken, creds.IDToken = refreshed.AccessToken, refreshed.RefreshToken, refreshed.IDToken
			pl.TokenGeneration++
			pl.TokenUpdatedAt = time.Now().Unix()
			credsDirty = true
			accountHeader = spi.NonEmptyOr(pl.AccountID, ExtractIdentity(creds.IDToken, creds.AccessToken).AccountID)
			reply, statusCode, retryAfter, err = p.sendWakeupResponsesRequest(ctx, acc.ID, creds.AccessToken, accountHeader, model, effort, prompt)
		}
	}

	if credsDirty && p.svc.Store != nil {
		sealed := p.sealCredentials(creds)
		_, _ = p.svc.Store.ApplyAccountMutation(ctx, acc.ID, spi.AccountMutation{
			CredentialsSealed: &sealed,
			Payload:           hostenv.MustMarshalJSON(pl),
		})
	}

	rec.HTTPStatus = statusCode
	if errors.Is(err, errDeviceRestricted) {
		pl.DeviceRestricted = true
		pl.DeviceRestrictedReason = codexDeviceLimitMsg
		if p.svc.Store != nil {
			_, _ = p.svc.Store.ApplyAccountMutation(ctx, acc.ID, spi.AccountMutation{
				Payload:    hostenv.MustMarshalJSON(pl),
				QuotaError: hostenv.StrPtr(codexDeviceLimitMsg),
			})
		}
		return finish(codexDeviceLimitMsg)
	}
	if err != nil {
		if statusCode == http.StatusTooManyRequests && p.svc.Host != nil {
			p.svc.Host.RecordRateLimit(PlatformID, acc.ID, retryAfter, "codex_wakeup_429", false)
		}
		return finish(err.Error())
	}

	rec.Success = true
	rec.Reply = truncateWakeupReply(reply, 240)
	if refreshAfter {
		refreshCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		var refreshErr error
		if p.svc.Events != nil {
			refreshErr = p.svc.Events.TriggerRefreshAccount(refreshCtx, PlatformID, acc.ID, true)
		} else {
			_, refreshErr = p.RefreshAccount(refreshCtx, acc, true)
		}
		cancel()
		if refreshErr != nil {
			rec.QuotaRefreshError = logging.RedactSecrets(refreshErr.Error())
		}
	}
	return finish("")
}
