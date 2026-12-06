package codex

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/process"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/store"
	"mote/backend/internal/feature/aihub/providers"
)

type codexAuthFile struct {
	AuthMode            string           `json:"auth_mode,omitempty"`
	OpenAIAPIKey        any              `json:"OPENAI_API_KEY"`
	BaseURL             string           `json:"base_url,omitempty"`
	Tokens              *codexAuthTokens `json:"tokens,omitempty"`
	PersonalAccessToken string           `json:"personal_access_token,omitempty"`
	LastRefresh         any              `json:"last_refresh,omitempty"`
}

type codexAuthTokens struct {
	IDToken      string `json:"id_token"`
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	AccountID    string `json:"account_id,omitempty"`
}

func (d *Driver) codexHomeDir() string {
	if !d.deps.Env.IsolatedHost {
		if env := strings.TrimSpace(os.Getenv("CODEX_HOME")); env != "" {
			return env
		}
	}
	return filepath.Join(d.deps.Env.HomeDir, ".codex")
}

func (d *Driver) codexAuthJSONPath() string {
	return filepath.Join(d.codexHomeDir(), "auth.json")
}

func (d *Driver) codexConfigTOMLPath() string {
	return filepath.Join(d.codexHomeDir(), "config.toml")
}

func (d *Driver) detectCodexLocalCredential() (bool, string) {
	home := d.codexHomeDir()
	authPath := d.codexAuthJSONPath()
	if _, err := os.Stat(authPath); err == nil {
		return true, authPath
	}
	agePath := filepath.Join(home, "secrets", "codex_auth.age")
	if _, err := os.Stat(agePath); err == nil {
		return true, agePath
	}
	if _, err := d.readCodexWindowsDirectAuth(home); err == nil {
		return true, "Windows 凭据管理器 (Codex Auth)"
	}
	return false, authPath
}

func (d *Driver) readCodexLocalAuthRaw() ([]byte, error) {
	home := d.codexHomeDir()
	mode := parseCodexCredStoreMode(home)
	if mode == codexCredStoreKeyring || isCodexDirectKeyringStore(home) {
		if raw, err := d.readCodexWindowsDirectAuth(home); err == nil && len(raw) > 0 {
			return raw, nil
		}
		agePath := filepath.Join(home, "secrets", "codex_auth.age")
		if raw, err := d.readCodexWindowsAgeAuth(home, agePath); err == nil && len(raw) > 0 {
			return raw, nil
		}
	}
	if raw, err := os.ReadFile(d.codexAuthJSONPath()); err == nil && len(bytes.TrimSpace(raw)) > 0 {
		return raw, nil
	}
	agePath := filepath.Join(home, "secrets", "codex_auth.age")
	if raw, err := d.readCodexWindowsAgeAuth(home, agePath); err == nil && len(raw) > 0 {
		return raw, nil
	}
	if raw, err := d.readCodexWindowsDirectAuth(home); err == nil && len(raw) > 0 {
		return raw, nil
	}
	return nil, fmt.Errorf("未在本机找到 Codex 登录文件 (%s)", d.codexAuthJSONPath())
}

func (d *Driver) importCodexFromLocal(ctx context.Context) error {
	raw, err := d.readCodexLocalAuthRaw()
	if err != nil {
		return err
	}
	var af codexAuthFile
	if err = json.Unmarshal(raw, &af); err != nil {
		return fmt.Errorf("解析本机 Codex auth.json 失败: %w", err)
	}
	baseURL, apiModel := parseCodexConfigTOML(d.codexConfigTOMLPath())
	if strings.TrimSpace(af.BaseURL) != "" {
		baseURL = strings.TrimSpace(af.BaseURL)
	}
	apiKey, _ := af.OpenAIAPIKey.(string)
	apiKey = strings.TrimSpace(apiKey)

	if strings.EqualFold(af.AuthMode, "apikey") && apiKey != "" {
		acc, upErr := d.upsertCodexAPIKeyInternal(ctx, model.CodexAPIKeyInput{
			APIKey: apiKey, BaseURL: baseURL, Model: apiModel,
		})
		if upErr != nil {
			return upErr
		}
		d.deps.Repo.SetActiveAccount(ctx, model.PlatformCodex, acc.ID)
		return nil
	}
	if af.Tokens != nil && strings.TrimSpace(af.Tokens.AccessToken) != "" {
		acc, upErr := d.upsertCodexFromOAuthTokens(ctx, codexTokenBundle{
			IDToken:      strings.TrimSpace(af.Tokens.IDToken),
			AccessToken:  strings.TrimSpace(af.Tokens.AccessToken),
			RefreshToken: strings.TrimSpace(af.Tokens.RefreshToken),
		}, strings.TrimSpace(af.Tokens.AccountID), "")
		if upErr != nil {
			return upErr
		}
		d.deps.Repo.SetActiveAccount(ctx, model.PlatformCodex, acc.ID)
		_ = d.refreshCodexAccount(ctx, acc.ID)
		return nil
	}
	if strings.TrimSpace(af.PersonalAccessToken) != "" {
		acc, upErr := d.upsertCodexFromOAuthTokens(ctx, codexTokenBundle{
			AccessToken: strings.TrimSpace(af.PersonalAccessToken),
		}, "", "")
		if upErr != nil {
			return upErr
		}
		d.deps.Repo.SetActiveAccount(ctx, model.PlatformCodex, acc.ID)
		_ = d.refreshCodexAccount(ctx, acc.ID)
		return nil
	}
	if apiKey != "" {
		acc, upErr := d.upsertCodexAPIKeyInternal(ctx, model.CodexAPIKeyInput{
			APIKey: apiKey, BaseURL: baseURL, Model: apiModel,
		})
		if upErr != nil {
			return upErr
		}
		d.deps.Repo.SetActiveAccount(ctx, model.PlatformCodex, acc.ID)
		return nil
	}
	return errors.New("本机 Codex auth.json 中缺少有效 OAuth Token 或 API Key")
}

// UpsertCodexAPIKey 新增或编辑一个 Codex API Key 账号。
func (d *Driver) UpsertCodexAPIKey(ctx context.Context, in model.CodexAPIKeyInput) (model.HubSnapshot, error) {
	_, err := d.upsertCodexAPIKeyInternal(ctx, in)
	snap := d.deps.Host.Snapshot()
	if err == nil {
		d.deps.Host.BroadcastSnapshotWith(snap)
	}
	return snap, err
}

func maskSecret(secret string) string {
	n := len(secret)
	if n <= 8 {
		return "****"
	}
	return secret[:6] + "•••" + secret[n-4:]
}

func (d *Driver) upsertCodexAPIKeyInternal(ctx context.Context, in model.CodexAPIKeyInput) (model.StoredCodexAccount, error) {
	rawKey := strings.TrimSpace(in.APIKey)
	if rawKey == "" && strings.TrimSpace(in.ID) == "" {
		return model.StoredCodexAccount{}, errors.New("API Key 不能为空")
	}
	now := time.Now().UnixMilli()
	var sealedKey, maskedKey string
	if rawKey != "" {
		var err error
		sealedKey, err = d.deps.Env.SealSecret(rawKey)
		if err != nil {
			return model.StoredCodexAccount{}, err
		}
		maskedKey = maskSecret(rawKey)
	}

	d.deps.Repo.Lock()
	idx := -1
	if strings.TrimSpace(in.ID) != "" {
		for i := range d.deps.Repo.StateLocked().CodexAccounts {
			if d.deps.Repo.StateLocked().CodexAccounts[i].ID == in.ID {
				idx = i
				break
			}
		}
	}
	var rec model.StoredCodexAccount
	if idx >= 0 {
		rec = d.deps.Repo.StateLocked().CodexAccounts[idx]
		if strings.TrimSpace(in.Name) != "" {
			rec.DisplayName = strings.TrimSpace(in.Name)
			rec.Email = rec.DisplayName
		}
		rec.APIBaseURL = strings.TrimSpace(in.BaseURL)
		rec.APIModel = strings.TrimSpace(in.Model)
		rec.Notes = strings.TrimSpace(in.Notes)
		if sealedKey != "" {
			rec.APIKeySealed = sealedKey
			rec.APIKeyMasked = maskedKey
		}
		rec.LastUsedAt = now
		d.deps.Repo.StateLocked().CodexAccounts[idx] = rec
	} else {
		label := strings.TrimSpace(in.Name)
		if label == "" {
			label = "API Key (" + maskedKey + ")"
		}
		rec = model.StoredCodexAccount{
			ID:           model.StableID("codex_key", rawKey),
			Email:        label,
			DisplayName:  label,
			AuthMode:     "apikey",
			PlanType:     "API_KEY",
			APIBaseURL:   strings.TrimSpace(in.BaseURL),
			APIModel:     strings.TrimSpace(in.Model),
			APIKeyMasked: maskedKey,
			APIKeySealed: sealedKey,
			Notes:        strings.TrimSpace(in.Notes),
			CreatedAt:    now,
			LastUsedAt:   now,
		}
		store.UpsertCodexLocked(d.deps.Repo.StateLocked(), rec)
	}
	err := d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()
	return rec, err
}

func (d *Driver) upsertCodexFromOAuthTokens(ctx context.Context, tokens codexTokenBundle, accountIDHint, reauthTargetID string) (model.StoredCodexAccount, error) {
	return d.upsertCodexFromOAuthTokensCAS(ctx, tokens, accountIDHint, reauthTargetID, -1)
}

func (d *Driver) upsertCodexFromOAuthTokensCAS(ctx context.Context, tokens codexTokenBundle, accountIDHint, reauthTargetID string, expectedGen int64) (model.StoredCodexAccount, error) {
	ident := extractCodexIdentity(tokens.IDToken, tokens.AccessToken)
	if ident.AccountID == "" {
		ident.AccountID = strings.TrimSpace(accountIDHint)
	}
	email := ident.Email
	if email == "" {
		if ident.AccountID != "" {
			email = ident.AccountID
		} else {
			sum := sha256.Sum256([]byte(tokens.AccessToken))
			email = "codex-" + hex.EncodeToString(sum[:4])
		}
	}

	accessSealed, err := d.deps.Env.SealSecret(tokens.AccessToken)
	if err != nil {
		return model.StoredCodexAccount{}, err
	}
	refreshSealed, err := d.deps.Env.SealSecret(tokens.RefreshToken)
	if err != nil {
		return model.StoredCodexAccount{}, err
	}
	idSealed, err := d.deps.Env.SealSecret(tokens.IDToken)
	if err != nil {
		return model.StoredCodexAccount{}, err
	}

	seed := email + "|" + ident.AccountID + "|" + ident.OrganizationID
	targetID := strings.TrimSpace(reauthTargetID)
	if targetID == "" {
		targetID = model.StableID("codex", seed)
	}
	now := time.Now().UnixMilli()

	d.deps.Repo.Lock()
	var existing *model.StoredCodexAccount
	for i := range d.deps.Repo.StateLocked().CodexAccounts {
		a := &d.deps.Repo.StateLocked().CodexAccounts[i]
		if a.ID == targetID || (reauthTargetID == "" && a.AuthMode == "oauth" && strings.EqualFold(a.Email, email) && a.AccountID == ident.AccountID) {
			existing = a
			break
		}
	}
	var saved model.StoredCodexAccount
	if existing != nil {
		// CAS 保护：若并发 OAuth 重登已推进 TokenGeneration，则不覆盖新凭据
		if expectedGen >= 0 && existing.TokenGeneration > expectedGen {
			saved = *existing
			d.deps.Repo.Unlock()
			return saved, nil
		}
		existing.Email = email
		existing.AuthMode = "oauth"
		existing.UserID = model.NonEmptyOr(ident.UserID, existing.UserID)
		existing.PlanType = model.NonEmptyOr(ident.PlanType, existing.PlanType)
		existing.AccountID = model.NonEmptyOr(ident.AccountID, existing.AccountID)
		existing.OrganizationID = model.NonEmptyOr(ident.OrganizationID, existing.OrganizationID)
		existing.AccessTokenSealed = accessSealed
		if tokens.RefreshToken != "" {
			existing.RefreshTokenSealed = refreshSealed
		}
		if tokens.IDToken != "" {
			existing.IDTokenSealed = idSealed
		}
		existing.TokenGeneration++
		existing.TokenUpdatedAt = time.Now().Unix()
		existing.RequiresReauth = false
		existing.ReauthReason = ""
		existing.Disabled = false
		existing.DisabledReason = ""
		existing.LastUsedAt = now
		saved = *existing
	} else {
		saved = model.StoredCodexAccount{
			ID:                 targetID,
			Email:              email,
			AuthMode:           "oauth",
			UserID:             ident.UserID,
			PlanType:           ident.PlanType,
			AccountID:          ident.AccountID,
			OrganizationID:     ident.OrganizationID,
			AccessTokenSealed:  accessSealed,
			RefreshTokenSealed: refreshSealed,
			IDTokenSealed:      idSealed,
			TokenGeneration:    1,
			TokenUpdatedAt:     time.Now().Unix(),
			CreatedAt:          now,
			LastUsedAt:         now,
		}
		store.UpsertCodexLocked(d.deps.Repo.StateLocked(), saved)
	}
	saveErr := d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()
	return saved, saveErr
}

func (d *Driver) switchCodexAccount(ctx context.Context, opts model.SwitchAccountOptions, restartClient bool) (model.SwitchAccountResult, error) {
	accountID := opts.AccountID
	platLock := d.deps.Locks.ForPlatformSwitch(model.PlatformCodex)
	platLock.Lock()
	defer platLock.Unlock()

	lock := d.deps.Locks.ForAccount(model.PlatformCodex, accountID)
	lock.Lock()
	defer lock.Unlock()

	started := time.Now()
	acc, ok := d.deps.Repo.FindCodexAccount(accountID)
	if !ok {
		return model.SwitchAccountResult{}, fmt.Errorf("未找到 Codex 账号: %s", accountID)
	}
	if err := validateCodexSwitchPreconditions(acc); err != nil {
		return model.SwitchAccountResult{}, err
	}
	// 切号覆盖本地 auth.json 前，先回采当前正在生效的官方账号最新轮换 Token，避免 A→B→A 丢失 A 的 refresh_token。
	d.syncActiveCodexAccountBeforeSwitch(ctx)
	if latest, found := d.deps.Repo.FindCodexAccount(accountID); found {
		acc = latest
	}
	label := model.NonEmptyOr(acc.DisplayName, acc.Email)
	taskID := "sw_" + model.RandomHex(4)
	d.deps.Host.EmitSwitchStage(taskID, 1, 4, label, "正在校验凭据与留存切前快照")
	if acc.AuthMode != "apikey" {
		access := d.deps.Env.OpenSecret(acc.AccessTokenSealed)
		refresh := d.deps.Env.OpenSecret(acc.RefreshTokenSealed)
		if isCodexJWTExpired(access) && refresh != "" {
			refreshed, errCode, err := d.refreshCodexToken(ctx, refresh, d.deps.Env.OpenSecret(acc.IDTokenSealed))
			if err != nil {
				_, reauth, revoked, friendly := classifyCodexAuthError(errCode, err.Error())
				d.recordCodexErrorWithRevoked(ctx, accountID, logging.RedactSecrets(friendly), reauth, revoked)
				return model.SwitchAccountResult{}, fmt.Errorf("切号前刷新过期 Codex Token 失败（已中止切号，未关闭客户端）: %s", logging.RedactSecrets(friendly))
			}
			if updated, upErr := d.upsertCodexFromOAuthTokensCAS(ctx, refreshed, acc.AccountID, acc.ID, acc.TokenGeneration); upErr == nil {
				acc = updated
			}
		}
	}

	d.deps.Repo.RLock()
	settings := d.deps.Repo.StateLocked().Settings
	d.deps.Repo.RUnlock()

	home := d.codexHomeDir()
	authPath := d.codexAuthJSONPath()
	cfgPath := d.codexConfigTOMLPath()
	agePath := filepath.Join(home, "secrets", "codex_auth.age")
	snapFiles := []string{authPath, agePath, cfgPath}
	var wslAuthPath string
	if settings.CodexSyncWSL && strings.TrimSpace(settings.CodexWSLConfigDir) != "" {
		wslAuthPath = filepath.Join(settings.CodexWSLConfigDir, "auth.json")
		snapFiles = append(snapFiles, wslAuthPath)
	}
	ageTarget, ageUser := codexKeyringTargetNames(home, "codex", "secrets")
	dirTarget, dirUser := codexKeyringTargetNames(home, "Codex Auth", "cli")
	snapID := d.deps.Host.CaptureSwitchSnapshot(model.PlatformCodex, snapFiles, [][2]string{{ageTarget, ageUser}, {dirTarget, dirUser}})

	var warns []string
	restarted := false
	target := strings.ToLower(strings.TrimSpace(opts.Target))
	useSpecified := (target == "specified" || (target == "" && settings.CodexRestartAppOnSwitch)) && strings.TrimSpace(settings.CodexSpecifiedAppPath) != ""
	if restartClient {
		d.deps.Host.EmitSwitchStage(taskID, 2, 4, label, "正在完整关闭 Codex 客户端进程树")
		if useSpecified && !process.IsWindowsAppsPath(settings.CodexSpecifiedAppPath) {
			_ = d.deps.Host.ClientLauncher().StopProcessTree(ctx, []string{filepath.Base(settings.CodexSpecifiedAppPath)}, nil, 6*time.Second)
		} else {
			_ = d.deps.Host.StopPlatformClient(ctx, model.PlatformCodex)
		}
	}

	d.deps.Host.EmitSwitchStage(taskID, 3, 4, label, "正在原子写入 Codex 登录凭据")
	nextPayload, err := d.buildCodexAuthPayload(acc)
	if err != nil {
		return model.SwitchAccountResult{}, err
	}
	merged := mergeCodexAuthJSON(authPath, nextPayload)
	writtenTargets, err := d.writeCodexCredStoreForSwitch(home, authPath, agePath, merged)
	if err != nil {
		return model.SwitchAccountResult{}, err
	}
	if acc.AuthMode == "apikey" && (acc.APIBaseURL != "" || acc.APIModel != "") {
		_ = patchCodexConfigTOML(cfgPath, acc.APIBaseURL, acc.APIModel)
	}

	wslSynced := false
	if wslAuthPath != "" {
		wslMerged := mergeCodexAuthJSON(wslAuthPath, nextPayload)
		if wslEnc, mErr := json.MarshalIndent(wslMerged, "", "  "); mErr == nil {
			if wErr := persistence.AtomicWriteFile(wslAuthPath, append(wslEnc, '\n'), 0o600); wErr != nil {
				warns = append(warns, "同步 WSL auth.json 失败: "+wErr.Error())
			} else {
				wslSynced = true
				writtenTargets = append(writtenTargets, wslAuthPath)
				if acc.AuthMode == "apikey" && (acc.APIBaseURL != "" || acc.APIModel != "") {
					_ = patchCodexConfigTOML(filepath.Join(settings.CodexWSLConfigDir, "config.toml"), acc.APIBaseURL, acc.APIModel)
				}
			}
		}
	}

	d.deps.Repo.TouchLastSwitched(ctx, model.PlatformCodex, acc.ID)
	d.deps.Repo.SetActiveAccount(ctx, model.PlatformCodex, acc.ID)
	d.deps.Repo.RLock()
	codexCnt := len(d.deps.Repo.StateLocked().CodexAccounts)
	d.deps.Repo.RUnlock()
	d.deps.Host.RecordPlatformTimeline(model.PlatformCodex, strings.ToLower(strings.TrimSpace(model.NonEmptyOr(acc.Email, model.NonEmptyOr(acc.AccountID, acc.ID)))), time.Now().UnixMilli(), codexCnt)

	if restartClient {
		d.deps.Host.EmitSwitchStage(taskID, 4, 4, label, "正在重启 Codex 客户端并确认进程上线")
		if useSpecified && !process.IsWindowsAppsPath(settings.CodexSpecifiedAppPath) {
			if !providers.FileExistsRegular(settings.CodexSpecifiedAppPath) {
				warns = append(warns, "指定重启应用路径不存在: "+settings.CodexSpecifiedAppPath)
			} else if _, lErr := d.deps.Host.ClientLauncher().LaunchDetachedWithEnv(settings.CodexSpecifiedAppPath, nil, nil, ""); lErr != nil {
				warns = append(warns, "重启指定应用失败: "+lErr.Error())
			} else {
				restarted = true
			}
		} else {
			if launchErr := d.deps.Host.LaunchPlatformClient(ctx, model.PlatformCodex); launchErr != nil {
				warns = append(warns, launchErr.Error())
			} else {
				restarted = true
			}
		}
	}
	warnText := strings.Join(warns, "；")
	d.deps.Host.EmitSwitchDone(taskID, label, warnText)
	writtenStr := strings.Join(writtenTargets, " | ")
	d.deps.Host.RecordSwitchHistory(ctx, model.SwitchHistoryEntry{
		Platform:      model.PlatformCodex,
		AccountID:     acc.ID,
		AccountLabel:  label,
		SnapshotID:    snapID,
		WrittenTarget: writtenStr,
		Targets:       writtenTargets,
		Trigger:       model.NonEmptyOr(opts.Trigger, "manual"),
		AutoReason:    opts.AutoReason,
		Restarted:     restarted,
		WSLSynced:     wslSynced,
		Warning:       warnText,
		SwitchedAt:    time.Now().UnixMilli(),
		DurationMs:    time.Since(started).Milliseconds(),
	})

	return model.SwitchAccountResult{
		Platform:      model.PlatformCodex,
		AccountID:     acc.ID,
		AccountLabel:  label,
		SnapshotID:    snapID,
		Restarted:     restarted,
		WSLSynced:     wslSynced,
		RestartWarn:   warnText,
		WrittenTarget: writtenStr,
	}, nil
}

func (d *Driver) buildCodexAuthPayload(acc model.StoredCodexAccount) (map[string]any, error) {
	if acc.AuthMode == "apikey" {
		key := strings.TrimSpace(d.deps.Env.OpenSecret(acc.APIKeySealed))
		if key == "" {
			return nil, errors.New("API Key 账号缺少有效密钥")
		}
		return map[string]any{
			"auth_mode":      "apikey",
			"OPENAI_API_KEY": key,
		}, nil
	}
	access := strings.TrimSpace(d.deps.Env.OpenSecret(acc.AccessTokenSealed))
	if access == "" {
		return nil, errors.New("Codex OAuth 账号缺少 access_token")
	}
	refresh := strings.TrimSpace(d.deps.Env.OpenSecret(acc.RefreshTokenSealed))
	idTok := strings.TrimSpace(d.deps.Env.OpenSecret(acc.IDTokenSealed))
	if idTok == "" && refresh == "" {
		return map[string]any{
			"OPENAI_API_KEY":        nil,
			"personal_access_token": access,
		}, nil
	}
	tokObj := map[string]any{
		"id_token":      idTok,
		"access_token":  access,
		"refresh_token": refresh,
	}
	if acc.AccountID != "" {
		tokObj["account_id"] = acc.AccountID
	}
	out := map[string]any{
		"auth_mode":      "chatgpt",
		"OPENAI_API_KEY": nil,
		"tokens":         tokObj,
	}
	if acc.TokenUpdatedAt > 0 {
		out["last_refresh"] = time.Unix(acc.TokenUpdatedAt, 0).UTC().Format(time.RFC3339)
	}
	return out, nil
}

func (d *Driver) findCodexAccount(id string) (model.StoredCodexAccount, bool) {
	d.deps.Repo.RLock()
	defer d.deps.Repo.RUnlock()
	for _, a := range d.deps.Repo.StateLocked().CodexAccounts {
		if a.ID == id {
			return a, true
		}
	}
	return model.StoredCodexAccount{}, false
}
