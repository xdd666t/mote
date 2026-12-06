package codex

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

// parseCodexLastRefreshUnix 解析 auth.json 中的 last_refresh（支持 RFC3339 字符串与 Unix 秒/毫秒数字）。
func parseCodexLastRefreshUnix(raw any) int64 {
	switch v := raw.(type) {
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return 0
		}
		if t, err := time.Parse(time.RFC3339Nano, trimmed); err == nil {
			return t.Unix()
		}
		if t, err := time.Parse(time.RFC3339, trimmed); err == nil {
			return t.Unix()
		}
	case float64:
		if v <= 0 {
			return 0
		}
		if v >= 100_000_000_000 {
			return int64(v / 1000)
		}
		return int64(v)
	case int64:
		if v <= 0 {
			return 0
		}
		if v >= 100_000_000_000 {
			return v / 1000
		}
		return v
	}
	return 0
}

// shouldAdoptLocalCodexSnapshot 严格对齐 cockpit-tools/codex_account_authority_sync.rs：
// 对比 JWT exp 与 last_refresh，绝不用未过期但更旧的本地快照倒灌覆盖库内刚轮换的新 Token，从根源杜绝 refresh_token_reused。
func shouldAdoptLocalCodexSnapshot(
	localAccTok, localRefTok string,
	localLastRefresh int64,
	curAccTok, curRefTok string,
	curTokenUpdatedAt int64,
) bool {
	if localAccTok == "" {
		return false
	}
	if localAccTok == curAccTok && (localRefTok == "" || localRefTok == curRefTok) {
		return false
	}
	if curAccTok == "" {
		return true
	}

	localExp := providers.JWTExpUnix(localAccTok)
	curExp := providers.JWTExpUnix(curAccTok)
	if localExp > 0 && curExp > 0 {
		if localExp < curExp {
			return false
		}
		if localExp > curExp {
			return true
		}
	}

	if isCodexJWTExpired(localAccTok) && !isCodexJWTExpired(curAccTok) {
		return false
	}
	if localLastRefresh > 0 && curTokenUpdatedAt > 0 {
		if localLastRefresh <= curTokenUpdatedAt {
			return false
		}
		return true
	}
	if localLastRefresh > 0 && curTokenUpdatedAt == 0 {
		return true
	}
	return false
}

// syncCodexAccountFromLocalAuthority 读取本机官方 Codex auth.json/Keyring，仅当属于同一账号且快照严格更新时同步回库。
func (d *Driver) syncCodexAccountFromLocalAuthority(ctx context.Context, acc model.StoredCodexAccount) (model.StoredCodexAccount, bool) {
	raw, err := d.readCodexLocalAuthRaw()
	if err != nil {
		return acc, false
	}
	var af codexAuthFile
	if json.Unmarshal(raw, &af) != nil || af.Tokens == nil {
		return acc, false
	}
	localAccTok := strings.TrimSpace(af.Tokens.AccessToken)
	localIDTok := strings.TrimSpace(af.Tokens.IDToken)
	localRefTok := strings.TrimSpace(af.Tokens.RefreshToken)
	if localAccTok == "" {
		return acc, false
	}
	ident := extractCodexIdentity(localIDTok, localAccTok)
	localAccountID := model.NonEmptyOr(strings.TrimSpace(af.Tokens.AccountID), ident.AccountID)
	if !codexAccountMatchesIdentity(acc, localAccountID, ident.Email) {
		return acc, false
	}
	curAccTok := strings.TrimSpace(d.deps.Env.OpenSecret(acc.AccessTokenSealed))
	curRefTok := strings.TrimSpace(d.deps.Env.OpenSecret(acc.RefreshTokenSealed))
	localLastRefresh := parseCodexLastRefreshUnix(af.LastRefresh)
	if !shouldAdoptLocalCodexSnapshot(localAccTok, localRefTok, localLastRefresh, curAccTok, curRefTok, acc.TokenUpdatedAt) {
		return acc, false
	}
	updated, upErr := d.upsertCodexFromOAuthTokensCAS(ctx, codexTokenBundle{
		IDToken:      model.NonEmptyOr(localIDTok, d.deps.Env.OpenSecret(acc.IDTokenSealed)),
		AccessToken:  localAccTok,
		RefreshToken: model.NonEmptyOr(localRefTok, curRefTok),
	}, localAccountID, acc.ID, acc.TokenGeneration)
	if upErr != nil {
		return acc, false
	}
	return updated, true
}

// syncActiveCodexAccountBeforeSwitch 切号覆盖本地 auth.json 前，先回采当前正在生效的官方账号最新轮换 Token，
// 防止 A→B→A 来回切号时丢失官方客户端已轮换的 refresh_token。
func (d *Driver) syncActiveCodexAccountBeforeSwitch(ctx context.Context) {
	raw, err := d.readCodexLocalAuthRaw()
	if err != nil {
		return
	}
	var af codexAuthFile
	if json.Unmarshal(raw, &af) != nil || af.Tokens == nil || strings.TrimSpace(af.Tokens.AccessToken) == "" {
		return
	}
	ident := extractCodexIdentity(strings.TrimSpace(af.Tokens.IDToken), strings.TrimSpace(af.Tokens.AccessToken))
	localAccountID := model.NonEmptyOr(strings.TrimSpace(af.Tokens.AccountID), ident.AccountID)

	d.deps.Repo.RLock()
	var matched *model.StoredCodexAccount
	for i := range d.deps.Repo.StateLocked().CodexAccounts {
		a := d.deps.Repo.StateLocked().CodexAccounts[i]
		if a.AuthMode == "apikey" {
			continue
		}
		if codexAccountMatchesIdentity(a, localAccountID, ident.Email) {
			cp := a
			matched = &cp
			break
		}
	}
	d.deps.Repo.RUnlock()
	if matched != nil {
		_, _ = d.syncCodexAccountFromLocalAuthority(ctx, *matched)
	}
}

func codexAccountMatchesIdentity(acc model.StoredCodexAccount, localAccountID, localEmail string) bool {
	if acc.AccountID != "" && localAccountID != "" && strings.EqualFold(acc.AccountID, localAccountID) {
		return true
	}
	return acc.Email != "" && localEmail != "" && strings.EqualFold(acc.Email, localEmail)
}

// isCodexAccountUsedByRunningClient 全量检测正在运行的 Codex Desktop、ChatGPT、codex.exe CLI/app-server 及托管多开实例；
// 只要对应活跃进程存在且与目标账号同身份或持有相同 refresh_token，即禁止后台刷新轮换，杜绝并发顶号。
func (d *Driver) isCodexAccountUsedByRunningClient(acc model.StoredCodexAccount) bool {
	curRefTok := strings.TrimSpace(d.deps.Env.OpenSecret(acc.RefreshTokenSealed))

	// 1. 检查 Mote 已启动的运行中 Codex 托管多开实例
	d.deps.Repo.RLock()
	instances := append([]model.ManagedInstance(nil), d.deps.Repo.StateLocked().Instances...)
	d.deps.Repo.RUnlock()
	for _, inst := range instances {
		if inst.Platform != model.PlatformCodex {
			continue
		}
		isRunning := inst.Running || (inst.LastPID > 0 && d.deps.Host.ClientLauncher().IsPIDRunning(inst.LastPID))
		if !isRunning {
			continue
		}
		if inst.BindAccountID != "" && inst.BindAccountID == acc.ID {
			return true
		}
		if inst.ProfileDir != "" && codexAuthFileMatchesAccount(filepath.Join(inst.ProfileDir, "auth.json"), acc, curRefTok) {
			return true
		}
	}

	// 2. 检查本机运行的 Codex Desktop / ChatGPT / codex.exe CLI (app-server)
	if !d.deps.Host.ClientLauncher().IsAnyImageRunning([]string{"Codex.exe", "ChatGPT.exe", "codex.exe"}) {
		return false
	}
	raw, err := d.readCodexLocalAuthRaw()
	if err != nil {
		return false
	}
	return codexRawMatchesAccount(raw, acc, curRefTok)
}

func codexAuthFileMatchesAccount(path string, acc model.StoredCodexAccount, curRefTok string) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return codexRawMatchesAccount(raw, acc, curRefTok)
}

func codexRawMatchesAccount(raw []byte, acc model.StoredCodexAccount, curRefTok string) bool {
	var af codexAuthFile
	if json.Unmarshal(raw, &af) != nil || af.Tokens == nil {
		return false
	}
	if curRefTok != "" && strings.TrimSpace(af.Tokens.RefreshToken) == curRefTok {
		return true
	}
	ident := extractCodexIdentity(af.Tokens.IDToken, af.Tokens.AccessToken)
	localAccountID := model.NonEmptyOr(strings.TrimSpace(af.Tokens.AccountID), ident.AccountID)
	return codexAccountMatchesIdentity(acc, localAccountID, ident.Email)
}
