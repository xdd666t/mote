package codex

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"mote/backend/internal/core/persistence"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

func (d *Driver) IsAccountUsedByHostClient(acc model.StoredCodexAccount) bool {
	if !d.deps.Host.ClientLauncher().IsAnyImageRunning([]string{"Codex.exe", "ChatGPT.exe", "codex.exe"}) {
		return false
	}
	raw, err := d.readCodexLocalAuthRaw()
	if err != nil {
		return false
	}
	curRefTok := strings.TrimSpace(d.deps.Env.OpenSecret(acc.RefreshTokenSealed))
	return codexRawMatchesAccount(raw, acc, curRefTok)
}

func (d *Driver) PrepareInstanceDir(inst model.ManagedInstance) error {
	d.syncCodexSharedAssets(inst.ProfileDir)
	if inst.BindAccountID == "" {
		return nil
	}
	acc, ok := d.deps.Repo.FindCodexAccount(inst.BindAccountID)
	if !ok {
		return fmt.Errorf("实例绑定的 Codex 账号不存在: %s", inst.BindAccountID)
	}
	if err := validateCodexSwitchPreconditions(acc); err != nil {
		return err
	}
	payload, err := d.buildCodexAuthPayload(acc)
	if err != nil {
		return err
	}
	authPath := filepath.Join(inst.ProfileDir, "auth.json")
	merged := mergeCodexAuthJSON(authPath, payload)
	enc, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return err
	}
	if err = persistence.AtomicWriteFile(authPath, append(enc, '\n'), 0o600); err != nil {
		return fmt.Errorf("写入 Codex 实例 auth.json 失败: %w", err)
	}
	if acc.AuthMode == "apikey" && (acc.APIBaseURL != "" || acc.APIModel != "") {
		_ = patchCodexConfigTOML(filepath.Join(inst.ProfileDir, "config.toml"), acc.APIBaseURL, acc.APIModel)
	}
	return nil
}

func (d *Driver) syncCodexSharedAssets(profileDir string) {
	defaultHome := d.codexHomeDir()
	if strings.EqualFold(filepath.Clean(defaultHome), filepath.Clean(profileDir)) {
		return
	}
	for _, sub := range []string{"skills", "rules"} {
		srcDir := filepath.Join(defaultHome, sub)
		if st, err := os.Stat(srcDir); err == nil && st.IsDir() {
			_ = providers.CopyDirIfMissing(srcDir, filepath.Join(profileDir, sub))
		}
	}
	agentsSrc := filepath.Join(defaultHome, "AGENTS.md")
	agentsDst := filepath.Join(profileDir, "AGENTS.md")
	if providers.FileExistsRegular(agentsSrc) && !providers.FileExistsRegular(agentsDst) {
		_ = providers.CopyFileSimple(agentsSrc, agentsDst)
	}
}

func (d *Driver) ReconcileInstanceWriteback(ctx context.Context, profileDir, accountID string) bool {
	acc, ok := d.deps.Repo.FindCodexAccount(accountID)
	if !ok || acc.AuthMode == "apikey" {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(profileDir, "auth.json"))
	if err != nil || len(raw) == 0 {
		return false
	}
	var af codexAuthFile
	if json.Unmarshal(raw, &af) != nil || af.Tokens == nil {
		return false
	}
	localAccTok := strings.TrimSpace(af.Tokens.AccessToken)
	localIDTok := strings.TrimSpace(af.Tokens.IDToken)
	localRefTok := strings.TrimSpace(af.Tokens.RefreshToken)
	if localAccTok == "" {
		return false
	}
	ident := extractCodexIdentity(localIDTok, localAccTok)
	localAccountID := model.NonEmptyOr(strings.TrimSpace(af.Tokens.AccountID), ident.AccountID)
	if !codexAccountMatchesIdentity(acc, localAccountID, ident.Email) {
		return false
	}
	curAccTok := strings.TrimSpace(d.deps.Env.OpenSecret(acc.AccessTokenSealed))
	curRefTok := strings.TrimSpace(d.deps.Env.OpenSecret(acc.RefreshTokenSealed))
	localLastRefresh := parseCodexLastRefreshUnix(af.LastRefresh)
	if !shouldAdoptLocalCodexSnapshot(localAccTok, localRefTok, localLastRefresh, curAccTok, curRefTok, acc.TokenUpdatedAt) {
		return false
	}
	_, err = d.upsertCodexFromOAuthTokensCAS(ctx, codexTokenBundle{
		IDToken:      model.NonEmptyOr(localIDTok, d.deps.Env.OpenSecret(acc.IDTokenSealed)),
		AccessToken:  localAccTok,
		RefreshToken: model.NonEmptyOr(localRefTok, curRefTok),
	}, localAccountID, acc.ID, acc.TokenGeneration)
	return err == nil
}
