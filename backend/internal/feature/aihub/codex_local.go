package aihub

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

func (r *Runtime) codexHomeDir() string {
	if !r.isolatedHost {
		if env := strings.TrimSpace(os.Getenv("CODEX_HOME")); env != "" {
			return env
		}
	}
	return filepath.Join(r.homeDir, ".codex")
}

func (r *Runtime) codexAuthJSONPath() string {
	return filepath.Join(r.codexHomeDir(), "auth.json")
}

func (r *Runtime) codexConfigTOMLPath() string {
	return filepath.Join(r.codexHomeDir(), "config.toml")
}

func (r *Runtime) detectCodexLocalCredential() (bool, string) {
	home := r.codexHomeDir()
	authPath := r.codexAuthJSONPath()
	if _, err := os.Stat(authPath); err == nil {
		return true, authPath
	}
	agePath := filepath.Join(home, "secrets", "codex_auth.age")
	if _, err := os.Stat(agePath); err == nil {
		return true, agePath
	}
	if _, err := r.readCodexWindowsDirectAuth(home); err == nil {
		return true, "Windows 凭据管理器 (Codex Auth)"
	}
	return false, authPath
}

func (r *Runtime) readCodexLocalAuthRaw() ([]byte, error) {
	home := r.codexHomeDir()
	mode := parseCodexCredStoreMode(home)
	if mode == codexCredStoreKeyring || isCodexDirectKeyringStore(home) {
		if raw, err := r.readCodexWindowsDirectAuth(home); err == nil && len(raw) > 0 {
			return raw, nil
		}
		agePath := filepath.Join(home, "secrets", "codex_auth.age")
		if raw, err := r.readCodexWindowsAgeAuth(home, agePath); err == nil && len(raw) > 0 {
			return raw, nil
		}
	}
	if raw, err := os.ReadFile(r.codexAuthJSONPath()); err == nil && len(bytes.TrimSpace(raw)) > 0 {
		return raw, nil
	}
	agePath := filepath.Join(home, "secrets", "codex_auth.age")
	if raw, err := r.readCodexWindowsAgeAuth(home, agePath); err == nil && len(raw) > 0 {
		return raw, nil
	}
	if raw, err := r.readCodexWindowsDirectAuth(home); err == nil && len(raw) > 0 {
		return raw, nil
	}
	return nil, fmt.Errorf("未在本机找到 Codex 登录文件 (%s)", r.codexAuthJSONPath())
}

func (r *Runtime) importCodexFromLocal(ctx context.Context) error {
	raw, err := r.readCodexLocalAuthRaw()
	if err != nil {
		return err
	}
	var af codexAuthFile
	if err = json.Unmarshal(raw, &af); err != nil {
		return fmt.Errorf("解析本机 Codex auth.json 失败: %w", err)
	}
	baseURL, model := parseCodexConfigTOML(r.codexConfigTOMLPath())
	if strings.TrimSpace(af.BaseURL) != "" {
		baseURL = strings.TrimSpace(af.BaseURL)
	}
	apiKey, _ := af.OpenAIAPIKey.(string)
	apiKey = strings.TrimSpace(apiKey)

	if strings.EqualFold(af.AuthMode, "apikey") && apiKey != "" {
		acc, upErr := r.upsertCodexAPIKeyInternal(ctx, CodexAPIKeyInput{
			APIKey: apiKey, BaseURL: baseURL, Model: model,
		})
		if upErr != nil {
			return upErr
		}
		r.setActiveAccount(ctx, PlatformCodex, acc.ID)
		return nil
	}
	if af.Tokens != nil && strings.TrimSpace(af.Tokens.AccessToken) != "" {
		acc, upErr := r.upsertCodexFromOAuthTokens(ctx, codexTokenBundle{
			IDToken:      strings.TrimSpace(af.Tokens.IDToken),
			AccessToken:  strings.TrimSpace(af.Tokens.AccessToken),
			RefreshToken: strings.TrimSpace(af.Tokens.RefreshToken),
		}, strings.TrimSpace(af.Tokens.AccountID), "")
		if upErr != nil {
			return upErr
		}
		r.setActiveAccount(ctx, PlatformCodex, acc.ID)
		_ = r.refreshCodexAccount(ctx, acc.ID)
		return nil
	}
	if strings.TrimSpace(af.PersonalAccessToken) != "" {
		acc, upErr := r.upsertCodexFromOAuthTokens(ctx, codexTokenBundle{
			AccessToken: strings.TrimSpace(af.PersonalAccessToken),
		}, "", "")
		if upErr != nil {
			return upErr
		}
		r.setActiveAccount(ctx, PlatformCodex, acc.ID)
		_ = r.refreshCodexAccount(ctx, acc.ID)
		return nil
	}
	if apiKey != "" {
		acc, upErr := r.upsertCodexAPIKeyInternal(ctx, CodexAPIKeyInput{
			APIKey: apiKey, BaseURL: baseURL, Model: model,
		})
		if upErr != nil {
			return upErr
		}
		r.setActiveAccount(ctx, PlatformCodex, acc.ID)
		return nil
	}
	return errors.New("本机 Codex auth.json 中缺少有效 OAuth Token 或 API Key")
}

// UpsertCodexAPIKey 新增或编辑一个 Codex API Key 账号。
func (r *Runtime) UpsertCodexAPIKey(ctx context.Context, in CodexAPIKeyInput) (HubSnapshot, error) {
	_, err := r.upsertCodexAPIKeyInternal(ctx, in)
	snap := r.Snapshot()
	if err == nil {
		r.broadcastSnapshotWith(snap)
	}
	return snap, err
}

func (r *Runtime) upsertCodexAPIKeyInternal(ctx context.Context, in CodexAPIKeyInput) (storedCodexAccount, error) {
	rawKey := strings.TrimSpace(in.APIKey)
	if rawKey == "" && strings.TrimSpace(in.ID) == "" {
		return storedCodexAccount{}, errors.New("API Key 不能为空")
	}
	now := time.Now().UnixMilli()
	var sealedKey, maskedKey string
	if rawKey != "" {
		var err error
		sealedKey, err = r.sealSecret(rawKey)
		if err != nil {
			return storedCodexAccount{}, err
		}
		maskedKey = maskSecret(rawKey)
	}

	r.mu.Lock()
	idx := -1
	if strings.TrimSpace(in.ID) != "" {
		for i := range r.state.CodexAccounts {
			if r.state.CodexAccounts[i].ID == in.ID {
				idx = i
				break
			}
		}
	}
	var rec storedCodexAccount
	if idx >= 0 {
		rec = r.state.CodexAccounts[idx]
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
		r.state.CodexAccounts[idx] = rec
	} else {
		label := strings.TrimSpace(in.Name)
		if label == "" {
			label = "API Key (" + maskedKey + ")"
		}
		rec = storedCodexAccount{
			ID:           stableID("codex_key", rawKey),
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
		r.upsertCodexLocked(rec)
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	return rec, err
}

func (r *Runtime) upsertCodexFromOAuthTokens(ctx context.Context, tokens codexTokenBundle, accountIDHint, reauthTargetID string) (storedCodexAccount, error) {
	return r.upsertCodexFromOAuthTokensCAS(ctx, tokens, accountIDHint, reauthTargetID, -1)
}

func (r *Runtime) upsertCodexFromOAuthTokensCAS(ctx context.Context, tokens codexTokenBundle, accountIDHint, reauthTargetID string, expectedGen int64) (storedCodexAccount, error) {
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

	accessSealed, err := r.sealSecret(tokens.AccessToken)
	if err != nil {
		return storedCodexAccount{}, err
	}
	refreshSealed, err := r.sealSecret(tokens.RefreshToken)
	if err != nil {
		return storedCodexAccount{}, err
	}
	idSealed, err := r.sealSecret(tokens.IDToken)
	if err != nil {
		return storedCodexAccount{}, err
	}

	seed := email + "|" + ident.AccountID + "|" + ident.OrganizationID
	targetID := strings.TrimSpace(reauthTargetID)
	if targetID == "" {
		targetID = stableID("codex", seed)
	}
	now := time.Now().UnixMilli()

	r.mu.Lock()
	var existing *storedCodexAccount
	for i := range r.state.CodexAccounts {
		a := &r.state.CodexAccounts[i]
		if a.ID == targetID || (reauthTargetID == "" && a.AuthMode == "oauth" && strings.EqualFold(a.Email, email) && a.AccountID == ident.AccountID) {
			existing = a
			break
		}
	}
	var saved storedCodexAccount
	if existing != nil {
		// CAS 保护：若并发 OAuth 重登已推进 TokenGeneration，则不覆盖新凭据
		if expectedGen >= 0 && existing.TokenGeneration > expectedGen {
			saved = *existing
			r.mu.Unlock()
			return saved, nil
		}
		existing.Email = email
		existing.AuthMode = "oauth"
		existing.UserID = nonEmptyOr(ident.UserID, existing.UserID)
		existing.PlanType = nonEmptyOr(ident.PlanType, existing.PlanType)
		existing.AccountID = nonEmptyOr(ident.AccountID, existing.AccountID)
		existing.OrganizationID = nonEmptyOr(ident.OrganizationID, existing.OrganizationID)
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
		saved = storedCodexAccount{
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
		r.upsertCodexLocked(saved)
	}
	saveErr := r.saveStateLocked(ctx)
	r.mu.Unlock()
	return saved, saveErr
}

func (r *Runtime) switchCodexAccount(ctx context.Context, opts SwitchAccountOptions, restartClient bool) (SwitchAccountResult, error) {
	accountID := opts.AccountID
	platLock := r.lockForPlatformSwitch(PlatformCodex)
	platLock.Lock()
	defer platLock.Unlock()

	lock := r.lockForAccount(PlatformCodex, accountID)
	lock.Lock()
	defer lock.Unlock()

	started := time.Now()
	acc, ok := r.findCodexAccount(accountID)
	if !ok {
		return SwitchAccountResult{}, fmt.Errorf("未找到 Codex 账号: %s", accountID)
	}
	if err := validateCodexSwitchPreconditions(acc); err != nil {
		return SwitchAccountResult{}, err
	}
	// 切号覆盖本地 auth.json 前，先回采当前正在生效的官方账号最新轮换 Token，避免 A→B→A 丢失 A 的 refresh_token。
	r.syncActiveCodexAccountBeforeSwitch(ctx)
	if latest, found := r.findCodexAccount(accountID); found {
		acc = latest
	}
	label := nonEmptyOr(acc.DisplayName, acc.Email)
	taskID := "sw_" + randomHex(4)
	r.emitSwitchStage(taskID, 1, 4, label, "正在校验凭据与留存切前快照")
	if acc.AuthMode != "apikey" {
		access := r.openSecret(acc.AccessTokenSealed)
		refresh := r.openSecret(acc.RefreshTokenSealed)
		if isCodexJWTExpired(access) && refresh != "" {
			refreshed, errCode, err := r.refreshCodexToken(ctx, refresh, r.openSecret(acc.IDTokenSealed))
			if err != nil {
				_, reauth, revoked, friendly := classifyCodexAuthError(errCode, err.Error())
				r.recordCodexErrorWithRevoked(ctx, accountID, logging.RedactSecrets(friendly), reauth, revoked)
				return SwitchAccountResult{}, fmt.Errorf("切号前刷新过期 Codex Token 失败（已中止切号，未关闭客户端）: %s", logging.RedactSecrets(friendly))
			}
			if updated, upErr := r.upsertCodexFromOAuthTokensCAS(ctx, refreshed, acc.AccountID, acc.ID, acc.TokenGeneration); upErr == nil {
				acc = updated
			}
		}
	}

	r.mu.RLock()
	settings := r.state.Settings
	r.mu.RUnlock()

	home := r.codexHomeDir()
	authPath := r.codexAuthJSONPath()
	cfgPath := r.codexConfigTOMLPath()
	agePath := filepath.Join(home, "secrets", "codex_auth.age")
	snapFiles := []string{authPath, agePath, cfgPath}
	var wslAuthPath string
	if settings.CodexSyncWSL && strings.TrimSpace(settings.CodexWSLConfigDir) != "" {
		wslAuthPath = filepath.Join(settings.CodexWSLConfigDir, "auth.json")
		snapFiles = append(snapFiles, wslAuthPath)
	}
	ageTarget, ageUser := codexKeyringTargetNames(home, "codex", "secrets")
	dirTarget, dirUser := codexKeyringTargetNames(home, "Codex Auth", "cli")
	snapID := r.captureSwitchSnapshot(PlatformCodex, snapFiles, [][2]string{{ageTarget, ageUser}, {dirTarget, dirUser}})

	var warns []string
	restarted := false
	target := strings.ToLower(strings.TrimSpace(opts.Target))
	useSpecified := (target == "specified" || (target == "" && settings.CodexRestartAppOnSwitch)) && strings.TrimSpace(settings.CodexSpecifiedAppPath) != ""
	if restartClient {
		r.emitSwitchStage(taskID, 2, 4, label, "正在完整关闭 Codex 客户端进程树")
		if useSpecified && !process.IsWindowsAppsPath(settings.CodexSpecifiedAppPath) {
			_ = r.launcher().StopProcessTree(ctx, []string{filepath.Base(settings.CodexSpecifiedAppPath)}, nil, 6*time.Second)
		} else {
			_ = r.stopPlatformClient(ctx, PlatformCodex)
		}
	}

	r.emitSwitchStage(taskID, 3, 4, label, "正在原子写入 Codex 登录凭据")
	nextPayload, err := r.buildCodexAuthPayload(acc)
	if err != nil {
		return SwitchAccountResult{}, err
	}
	merged := mergeCodexAuthJSON(authPath, nextPayload)
	writtenTargets, err := r.writeCodexCredStoreForSwitch(home, authPath, agePath, merged)
	if err != nil {
		return SwitchAccountResult{}, err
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

	r.touchLastSwitched(ctx, PlatformCodex, acc.ID)
	r.setActiveAccount(ctx, PlatformCodex, acc.ID)
	if r.platformUsage != nil {
		r.mu.RLock()
		codexCnt := len(r.state.CodexAccounts)
		r.mu.RUnlock()
		r.platformUsage.timelines.Record(PlatformCodex, codexAccountUsageKey(acc), time.Now().UnixMilli(), codexCnt)
	}

	if restartClient {
		r.emitSwitchStage(taskID, 4, 4, label, "正在重启 Codex 客户端并确认进程上线")
		if useSpecified && !process.IsWindowsAppsPath(settings.CodexSpecifiedAppPath) {
			if !fileExistsRegular(settings.CodexSpecifiedAppPath) {
				warns = append(warns, "指定重启应用路径不存在: "+settings.CodexSpecifiedAppPath)
			} else if _, lErr := r.launcher().LaunchDetachedWithEnv(settings.CodexSpecifiedAppPath, nil, nil, ""); lErr != nil {
				warns = append(warns, "重启指定应用失败: "+lErr.Error())
			} else {
				restarted = true
			}
		} else {
			if launchErr := r.launchPlatformClient(ctx, PlatformCodex); launchErr != nil {
				warns = append(warns, launchErr.Error())
			} else {
				restarted = true
			}
		}
	}
	warnText := strings.Join(warns, "；")
	r.emitSwitchDone(taskID, label, warnText)
	writtenStr := strings.Join(writtenTargets, " | ")
	r.recordSwitchHistory(ctx, SwitchHistoryEntry{
		Platform:      PlatformCodex,
		AccountID:     acc.ID,
		AccountLabel:  label,
		SnapshotID:    snapID,
		WrittenTarget: writtenStr,
		Targets:       writtenTargets,
		Trigger:       nonEmptyOr(opts.Trigger, "manual"),
		AutoReason:    opts.AutoReason,
		Restarted:     restarted,
		WSLSynced:     wslSynced,
		Warning:       warnText,
		SwitchedAt:    time.Now().UnixMilli(),
		DurationMs:    time.Since(started).Milliseconds(),
	})

	return SwitchAccountResult{
		Platform:      PlatformCodex,
		AccountID:     acc.ID,
		AccountLabel:  label,
		SnapshotID:    snapID,
		Restarted:     restarted,
		WSLSynced:     wslSynced,
		RestartWarn:   warnText,
		WrittenTarget: writtenStr,
	}, nil
}

func (r *Runtime) buildCodexAuthPayload(acc storedCodexAccount) (map[string]any, error) {
	if acc.AuthMode == "apikey" {
		key := strings.TrimSpace(r.openSecret(acc.APIKeySealed))
		if key == "" {
			return nil, errors.New("API Key 账号缺少有效密钥")
		}
		return map[string]any{
			"auth_mode":      "apikey",
			"OPENAI_API_KEY": key,
		}, nil
	}
	access := strings.TrimSpace(r.openSecret(acc.AccessTokenSealed))
	if access == "" {
		return nil, errors.New("Codex OAuth 账号缺少 access_token")
	}
	refresh := strings.TrimSpace(r.openSecret(acc.RefreshTokenSealed))
	idTok := strings.TrimSpace(r.openSecret(acc.IDTokenSealed))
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

func (r *Runtime) findCodexAccount(id string) (storedCodexAccount, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, a := range r.state.CodexAccounts {
		if a.ID == id {
			return a, true
		}
	}
	return storedCodexAccount{}, false
}

func (r *Runtime) touchLastSwitched(ctx context.Context, platformID, accountID string) {
	now := time.Now().UnixMilli()
	r.mu.Lock()
	switch platformID {
	case PlatformCodex:
		for i := range r.state.CodexAccounts {
			if r.state.CodexAccounts[i].ID == accountID {
				r.state.CodexAccounts[i].LastSwitchedAt = now
				r.state.CodexAccounts[i].LastUsedAt = now
				break
			}
		}
	case PlatformAntigravity:
		for i := range r.state.AntigravityAccounts {
			if r.state.AntigravityAccounts[i].ID == accountID {
				r.state.AntigravityAccounts[i].LastSwitchedAt = now
				r.state.AntigravityAccounts[i].LastUsedAt = now
				break
			}
		}
	case PlatformWorkBuddy:
		for i := range r.state.WorkBuddyAccounts {
			if r.state.WorkBuddyAccounts[i].ID == accountID {
				r.state.WorkBuddyAccounts[i].LastSwitchedAt = now
				r.state.WorkBuddyAccounts[i].LastUsedAt = now
				break
			}
		}
	}
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
}
