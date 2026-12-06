package qoder

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"mote/backend/internal/core/persistence"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

// switchQoderAccount 严格按渠道隔离切号（CN 只写 CN Desktop/CLI，国际只写 Global IDE/Desktop/CLI）。
func (d *Driver) switchQoderAccount(ctx context.Context, accountID string) error {
	acc, ok := d.deps.Repo.FindQoderAccount(accountID)
	if !ok {
		return fmt.Errorf("未找到 Qoder 账号: %s", accountID)
	}
	ch := model.NormalizeQoderChannel(acc.Channel)
	spec := qoderSpecForChannel(ch)

	info := providers.UnsealJSONMap(d.deps.Env, acc.UserInfoRawSealed)
	plan := providers.UnsealJSONMap(d.deps.Env, acc.UserPlanRawSealed)
	usage := providers.UnsealJSONMap(d.deps.Env, acc.CreditUsageRawSealed)
	if err := validateQoderChannelMarker(info, plan, ch); err != nil {
		return fmt.Errorf("渠道隔离拦截 (%s): 禁止跨区切号", err.Error())
	}

	accessTok := d.deps.Env.OpenSecret(acc.AccessTokenSealed)
	refreshTok := d.deps.Env.OpenSecret(acc.RefreshTokenSealed)
	if strings.TrimSpace(accessTok) == "" {
		return errors.New("Qoder 账号缺少 accessToken，请重新登录")
	}

	deskDir := d.qoderDesktopDir(ch)
	deskFile := filepath.Join(deskDir, qoderDesktopAuthFile)
	cliDir := d.qoderCLIDir(ch)
	cliFile := filepath.Join(cliDir, qoderCLIUserFile)

	var backupFiles []string
	backupFiles = append(backupFiles, deskFile, cliFile)
	if spec.SupportsIDE {
		backupFiles = append(backupFiles, d.qoderIDEStateDBPath())
	}
	snapID := d.deps.Host.CaptureSwitchSnapshot(model.PlatformQoder, backupFiles, nil)

	written := make([]string, 0, 3)

	// 1. 写入对应渠道 CLI .auth/user（始终可安全写入）
	cliProfile := buildQoderClientProfile(acc, info, accessTok, refreshTok, false)
	if rawCLI, err := json.Marshal(cliProfile); err == nil {
		if encCLI, err := qoderEncryptCLIBytes(cliDir, rawCLI); err == nil {
			if persistence.AtomicWriteFile(cliFile, encCLI, 0o600) == nil {
				written = append(written, "CLI")
			}
		}
	}

	// 2. 写入对应渠道 Desktop auth.v1.dat（需本机存在对应目录的 Local State）
	if providers.FileExistsRegular(filepath.Join(deskDir, "Local State")) {
		if key, kErr := qoderLoadElectronKey(deskDir); kErr == nil {
			defer clear(key)
			deskProfile := buildQoderClientProfile(acc, info, accessTok, refreshTok, true)
			if rawDesk, mErr := json.Marshal(deskProfile); mErr == nil {
				if encDesk, eErr := qoderEncryptV10WithKey(key, rawDesk); eErr == nil {
					if persistence.AtomicWriteFile(deskFile, encDesk, 0o600) == nil {
						for _, ov := range qoderDesktopOverlayFiles {
							_ = os.Remove(filepath.Join(deskDir, ov))
						}
						written = append(written, "Desktop")
					}
				}
			}
		}
	}

	// 3. 仅国际版支持写入 Qoder IDE state.vscdb（单事务 BEGIN IMMEDIATE）
	if spec.SupportsIDE && providers.FileExistsRegular(d.qoderIDEStateDBPath()) {
		if err := d.injectQoderGlobalIDEStateDB(info, plan, usage, accessTok, refreshTok); err == nil {
			written = append(written, "IDE")
		}
	}

	if len(written) == 0 {
		return fmt.Errorf("未能写入任何 %s 客户端存储", spec.DisplayName)
	}

	now := time.Now().UnixMilli()
	d.deps.Repo.Lock()
	for i := range d.deps.Repo.StateLocked().QoderAccounts {
		if d.deps.Repo.StateLocked().QoderAccounts[i].ID == acc.ID {
			d.deps.Repo.StateLocked().QoderAccounts[i].LastSwitchedAt = now
			d.deps.Repo.StateLocked().QoderAccounts[i].LastUsedAt = now
			break
		}
	}
	d.deps.Repo.StateLocked().ActiveAccountIDs[model.PlatformQoder] = acc.ID
	qoderChCnt := 0
	for _, qa := range d.deps.Repo.StateLocked().QoderAccounts {
		if model.NormalizeQoderChannel(qa.Channel) == ch {
			qoderChCnt++
		}
	}
	_ = d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()
	d.deps.Host.RecordPlatformTimeline(ch, strings.ToLower(strings.TrimSpace(model.NonEmptyOr(acc.Email, model.NonEmptyOr(acc.DisplayName, acc.UserID)))), now, qoderChCnt)

	d.deps.Host.RecordSwitchHistory(ctx, model.SwitchHistoryEntry{
		Platform:      model.PlatformQoder,
		AccountID:     acc.ID,
		AccountLabel:  model.NonEmptyOr(acc.DisplayName, model.NonEmptyOr(acc.Email, acc.UserID)),
		SnapshotID:    snapID,
		Trigger:       "manual",
		WrittenTarget: fmt.Sprintf("已写入 %s (%s)", spec.DisplayName, strings.Join(written, "+")),
	})
	d.deps.Host.InvalidateReconcileCache()
	return nil
}

func buildQoderClientProfile(acc model.StoredQoderAccount, info map[string]any, accessTok, refreshTok string, desktop bool) map[string]any {
	expiryMs := acc.ExpiresAt
	if expiryMs <= 0 {
		expiryMs = time.Now().Add(7 * 24 * time.Hour).UnixMilli()
	}
	user := map[string]any{
		"id":    model.NonEmptyOr(acc.UserID, providers.FirstString(info, "id", "uid")),
		"name":  model.NonEmptyOr(acc.DisplayName, providers.FirstString(info, "name")),
		"email": acc.Email,
	}
	if desktop {
		return map[string]any{
			"schemaVersion": 1,
			"token":         accessTok,
			"refreshToken":  refreshTok,
			"expiresAt":     time.UnixMilli(expiryMs).UTC().Format(time.RFC3339),
			"user":          user,
		}
	}
	return map[string]any{
		"uid":                  user["id"],
		"security_oauth_token": accessTok,
		"access_token":         accessTok,
		"refresh_token":        refreshTok,
		"expire_time":          expiryMs / 1000,
		"name":                 user["name"],
		"login_method":         "browser",
		"login_timestamp":      time.Now().Unix(),
		"encrypt_user_info":    "",
		"key":                  "",
	}
}

func (d *Driver) injectQoderGlobalIDEStateDB(info, plan, usage map[string]any, accessTok, refreshTok string) error {
	return d.injectQoderIDEStateDBAt(d.qoderIDEDataRoot(), d.qoderIDEStateDBPath(), info, plan, usage, accessTok, refreshTok)
}

func (d *Driver) injectQoderIDEStateDBAt(ideRoot, dbPath string, info, plan, usage map[string]any, accessTok, refreshTok string) error {
	key, err := qoderLoadElectronKey(ideRoot)
	if err != nil {
		return err
	}
	defer clear(key)
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return err
	}

	infoCopy := providers.DeepCloneJSONMap(info)
	if infoCopy == nil {
		infoCopy = map[string]any{}
	}
	infoCopy["token"] = accessTok
	infoCopy["securityOauthToken"] = accessTok
	if refreshTok != "" {
		infoCopy["refreshToken"] = refreshTok
	}
	infoCopy["login_source"] = "qoder"

	encodeBuffer := func(v map[string]any) (string, error) {
		raw, err := json.Marshal(v)
		if err != nil {
			return "", err
		}
		enc, err := qoderEncryptV10WithKey(key, raw)
		if err != nil {
			return "", err
		}
		nums := make([]int, len(enc))
		for i, b := range enc {
			nums[i] = int(b)
		}
		buf, err := json.Marshal(map[string]any{"type": "Buffer", "data": nums})
		return string(buf), err
	}

	valInfo, err := encodeBuffer(infoCopy)
	if err != nil {
		return err
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	_, _ = db.Exec(`PRAGMA busy_timeout = 3000`)
	_, _ = db.Exec(`CREATE TABLE IF NOT EXISTS ItemTable (key TEXT UNIQUE ON CONFLICT REPLACE, value TEXT)`)
	if _, err := db.Exec(`BEGIN IMMEDIATE`); err != nil {
		return err
	}
	upsert := func(k, v string) error {
		_, e := db.Exec(`INSERT OR REPLACE INTO ItemTable(key, value) VALUES (?, ?)`, k, v)
		return e
	}
	if err := upsert(qoderIDEKeyUserInfo, valInfo); err != nil {
		_, _ = db.Exec(`ROLLBACK`)
		return err
	}
	if plan != nil {
		if vp, e := encodeBuffer(plan); e == nil {
			_ = upsert(qoderIDEKeyUserPlan, vp)
		}
	}
	if usage != nil {
		if vu, e := encodeBuffer(usage); e == nil {
			_ = upsert(qoderIDEKeyCreditUsage, vu)
		}
	}
	_, err = db.Exec(`COMMIT`)
	return err
}
