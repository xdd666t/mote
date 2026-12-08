package antigravity

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"mote/backend/internal/ai/fingerprint"
	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/platform"
)

const (
	agWinCredMaxPayloadBytes = 2560
	agKeyringService         = "gemini"
)

func agCredSpec() platform.CredentialSpec {
	return platform.CredentialSpec{
		Service:       agKeyringService,
		Account:       agWinCredUser,
		WindowsTarget: agWinCredTarget,
	}
}

type systemCredentialPayload struct {
	Token struct {
		AccessToken  string `json:"access_token"`
		TokenType    string `json:"token_type"`
		RefreshToken string `json:"refresh_token"`
		Expiry       string `json:"expiry"`
	} `json:"token"`
	AuthMethod string `json:"auth_method"`
	IDToken    string `json:"id_token,omitempty"`
}

func (p *Plugin) fallbackPath() string {
	return filepath.Join(p.svc.Host.HomeDir(), ".gemini", agFallbackFileName)
}

func (p *Plugin) detectLocalCredential() (bool, string) {
	if raw, found, err := p.svc.Host.Creds().Read(agCredSpec()); err == nil && found && len(raw) > 0 {
		return true, hostenv.OSCredentialStoreLabel() + " (" + agCredSpec().DisplayLabel() + ")"
	}
	fb := p.fallbackPath()
	if hostenv.FileExistsRegular(fb) {
		return true, fb
	}
	if dbs := p.stateDBPaths(); len(dbs) > 0 {
		return true, dbs[0]
	}
	return false, fb
}

func (p *Plugin) extractLocalRefreshToken() (string, error) {
	if raw, found, err := p.svc.Host.Creds().Read(agCredSpec()); err == nil && found {
		if rt := parseSystemRefreshToken(raw); rt != "" {
			return rt, nil
		}
	}
	if raw, err := os.ReadFile(p.fallbackPath()); err == nil {
		if rt := parseSystemRefreshToken(raw); rt != "" {
			return rt, nil
		}
	}
	for _, dbPath := range p.stateDBPaths() {
		if rt, err := readRefreshTokenFromStateDB(dbPath); err == nil && rt != "" {
			return rt, nil
		}
	}
	return "", errors.New("未在本机 Antigravity 客户端找到已登录凭据，请先登录或使用浏览器 OAuth 授权")
}

func parseSystemRefreshToken(raw []byte) string {
	trimmed := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trimmed, "go-keyring-base64:") {
		if dec, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(trimmed, "go-keyring-base64:")); err == nil {
			trimmed = strings.TrimSpace(string(dec))
		}
	}
	var pl systemCredentialPayload
	if json.Unmarshal([]byte(trimmed), &pl) != nil {
		return ""
	}
	return strings.TrimSpace(pl.Token.RefreshToken)
}

func readRefreshTokenFromStateDB(dbPath string) (string, error) {
	vals, err := hostenv.ReadSQLiteItemTable(dbPath, []string{"antigravityUnifiedStateSync.oauthToken"})
	if err != nil {
		return "", err
	}
	blob, err := base64.StdEncoding.DecodeString(strings.TrimSpace(vals["antigravityUnifiedStateSync.oauthToken"]))
	if err != nil {
		return "", err
	}
	rt := agExtractRefreshTokenFromUnifiedOAuth(blob)
	if rt == "" {
		return "", errors.New("state.vscdb 未解析出 refresh_token")
	}
	return rt, nil
}

func (p *Plugin) ImportLocal(ctx context.Context, _ string) ([]spi.UpsertAccountCmd, error) {
	rt, err := p.extractLocalRefreshToken()
	if err != nil {
		return nil, err
	}
	tok, _, err := p.refreshToken(ctx, rt)
	if err != nil {
		return nil, err
	}
	ui, err := p.fetchUserInfo(ctx, tok.AccessToken)
	if err != nil {
		return nil, err
	}
	cmd := p.buildOAuthUpsertCmd(ui.Email, ui.displayName(), tok, "")
	cmd.SetActive = true
	return []spi.UpsertAccountCmd{cmd}, nil
}

func (p *Plugin) buildOAuthUpsertCmd(email, displayName string, tok tokenResponse, reauthID string) spi.UpsertAccountCmd {
	cleanEmail := strings.ToLower(strings.TrimSpace(email))
	expSec := time.Now().Unix() + tok.ExpiresIn
	if tok.ExpiresIn <= 0 {
		expSec = time.Now().Unix() + 3600
	}
	targetID := strings.TrimSpace(reauthID)
	if targetID == "" {
		targetID = spi.StableID("ag", cleanEmail)
	}
	pl := Payload{TokenExpirySec: expSec, OAuthScope: strings.TrimSpace(tok.Scope)}
	return spi.UpsertAccountCmd{
		ID: targetID, Platform: PlatformID, Identity: cleanEmail, DisplayName: displayName,
		CredentialsSealed: p.sealCredentials(Credentials{AccessToken: tok.AccessToken, RefreshToken: tok.RefreshToken, IDToken: tok.IDToken}),
		Payload:           hostenv.MustMarshalJSON(pl), MarkUsed: true,
	}
}

func (p *Plugin) SwitchAccount(ctx context.Context, acc spi.StoredAccount, opts spi.SwitchOptions) (spi.SwitchResult, error) {
	pl := decodePayload(acc)
	creds := p.openCredentials(acc)
	if err := validateSwitchPreconditions(pl, creds.RefreshToken); err != nil {
		return spi.SwitchResult{}, err
	}
	taskID := "sw_" + spi.RandomHex(4)
	if p.svc.SwitchSafety != nil {
		p.svc.SwitchSafety.EmitStage(taskID, 1, 4, acc.Identity, "正在刷新并校验 Google Token")
	}
	access, refresh, idTok, expSec, err := p.ensureFreshToken(ctx, acc, pl, creds)
	var warns []string
	if err != nil {
		if !isAntigravityPermanentAuthError(err) && strings.TrimSpace(creds.AccessToken) != "" && pl.TokenExpirySec > time.Now().Unix()+60 {
			access, refresh, idTok, expSec = creds.AccessToken, creds.RefreshToken, creds.IDToken, pl.TokenExpirySec
			warns = append(warns, "刷新 Token 遇临时故障，已使用当前有效凭据继续切号")
		} else {
			return spi.SwitchResult{}, fmt.Errorf("切号前刷新 Google Token 失败: %w", err)
		}
	}

	gs := p.svc.Store.GetGlobalSettings(ctx)
	cfg := p.loadSettings(ctx)
	restartClient := gs.RestartOnSwitch
	if opts.RestartClient != nil {
		restartClient = *opts.RestartClient
	}

	fbPath := p.fallbackPath()
	cliDir := filepath.Join(p.svc.Host.HomeDir(), ".gemini", "antigravity-cli")
	cliPath := filepath.Join(cliDir, agCLISessionFileName)
	dbPaths := p.stateDBPaths()

	var snapFiles []string
	if hostenv.FileExistsRegular(fbPath) {
		snapFiles = append(snapFiles, fbPath)
	}
	if cfg.SyncCLI && hostenv.FileExistsRegular(cliPath) {
		snapFiles = append(snapFiles, cliPath)
	}
	var sqliteSpecs []spi.SQLiteKeyBackupSpec
	if cfg.SyncIDE {
		agStateKeys := []string{
			"antigravityUnifiedStateSync.oauthToken",
			"antigravityUnifiedStateSync.userStatus",
			"antigravityUnifiedStateSync.enterprisePreferences",
			agAuthSyncSecretKey,
			"antigravityOnboarding",
		}
		for _, dbPath := range dbPaths {
			sqliteSpecs = append(sqliteSpecs, spi.SQLiteKeyBackupSpec{
				DBPath: dbPath,
				Table:  "ItemTable",
				Keys:   agStateKeys,
			})
		}
	}
	snapID := ""
	if p.svc.SwitchSafety != nil {
		snapID = p.svc.SwitchSafety.CaptureSnapshotEx(PlatformID, snapFiles, []platform.CredentialSpec{agCredSpec()}, sqliteSpecs)
	}

	target := strings.ToLower(strings.TrimSpace(opts.Target))
	var debugArgs []string
	var hubsToRestart []agHubSnapshot
	if runtime.GOOS == "darwin" && p.svc.Host != nil && !p.svc.Host.IsolatedHost() && target != "cli" {
		hubTarget := spi.NonEmptyOr(target, "desktop")
		if hubs := snapshotMacSharedHubs(p.svc.Host.HomeDir(), hubTarget, cfg.SyncIDE && restartClient); len(hubs) > 0 {
			var hubWarns []string
			hubsToRestart, hubWarns = stopMacSharedHubs(ctx, hubs)
			warns = append(warns, hubWarns...)
		}
	}
	if restartClient && target != "cli" {
		debugArgs = p.captureRunningLoopbackDebugArgs(target)
		if p.svc.SwitchSafety != nil {
			p.svc.SwitchSafety.EmitStage(taskID, 2, 4, acc.Identity, "正在关闭 Antigravity 客户端进程树")
		}
		stopTarget := target
		if (stopTarget == "" || stopTarget == "desktop") && cfg.SyncIDE {
			// #3081: 同步写 IDE state.vscdb 前一并关闭 IDE，防止文件锁或退出时覆盖
			stopTarget = ""
		}
		_ = p.StopClient(ctx, stopTarget)
	}

	if p.svc.SwitchSafety != nil {
		p.svc.SwitchSafety.EmitStage(taskID, 3, 4, acc.Identity, "正在原子写入三端凭据")
	}
	var credPl systemCredentialPayload
	credPl.Token.AccessToken = access
	credPl.Token.TokenType = "Bearer"
	credPl.Token.RefreshToken = refresh
	credPl.Token.Expiry = time.Unix(expSec, 0).UTC().Format("2006-01-02T15:04:05.000000Z")
	credPl.AuthMethod = "consumer"
	credPl.IDToken = idTok
	payloadBytes, err := json.Marshal(credPl)
	if err != nil {
		return spi.SwitchResult{}, err
	}
	if runtime.GOOS == "windows" && len(payloadBytes) > agWinCredMaxPayloadBytes {
		return spi.SwitchResult{}, errors.New("Antigravity 凭据超过 Windows 凭据管理器 2560B 上限，已中止写入")
	}
	credPayload := payloadBytes
	if runtime.GOOS == "darwin" {
		// macOS Keychain 中 Antigravity / go-keyring 读取 go-keyring-base64: 封装的 JSON
		credPayload = []byte("go-keyring-base64:" + base64.StdEncoding.EncodeToString(payloadBytes))
	}
	writtenTargets := make([]string, 0, 5)
	if err = p.svc.Host.Creds().Write(agCredSpec(), credPayload); err != nil {
		if runtime.GOOS == "windows" {
			return spi.SwitchResult{}, fmt.Errorf("写入 Antigravity 系统凭据失败: %w", err)
		}
		warns = append(warns, fmt.Sprintf("写入 %s 失败（已回退磁盘凭据文件）: %v", hostenv.OSCredentialStoreLabel(), err))
	} else {
		writtenTargets = append(writtenTargets, "Keyring:"+agCredSpec().DisplayLabel())
	}
	if err = persistence.AtomicWriteFile(fbPath, payloadBytes, 0o600); err != nil {
		return spi.SwitchResult{}, fmt.Errorf("写入 Antigravity 桌面回退凭据失败: %w", err)
	}
	writtenTargets = append(writtenTargets, fbPath)

	if cfg.SyncCLI {
		if os.MkdirAll(cliDir, 0o700) == nil {
			if persistence.AtomicWriteFile(cliPath, payloadBytes, 0o600) == nil {
				writtenTargets = append(writtenTargets, cliPath)
			}
		}
	}
	if cfg.SyncIDE {
		for _, dbPath := range dbPaths {
			if dbErr := injectStateDB(ctx, dbPath, acc.Identity, pl, access, refresh, idTok, expSec); dbErr != nil {
				warns = append(warns, fmt.Sprintf("同步 IDE state.vscdb 失败: %v", dbErr))
			} else {
				writtenTargets = append(writtenTargets, dbPath)
			}
		}
	}

	restarted := false
	if restartClient {
		if p.svc.SwitchSafety != nil {
			p.svc.SwitchSafety.EmitStage(taskID, 4, 4, acc.Identity, "正在启动目标客户端")
		}
		var lErr error
		if target == "cli" {
			lErr = p.launchCLI(opts.WorkDir)
		} else {
			lErr = p.launchClientWithArgs(ctx, target, debugArgs)
		}
		if lErr != nil {
			warns = append(warns, lErr.Error())
		} else {
			restarted = true
		}
	}
	if len(hubsToRestart) > 0 {
		warns = append(warns, restartMacSharedHubs(ctx, hubsToRestart)...)
	}
	warnText := strings.Join(warns, "；")
	writtenStr := strings.Join(writtenTargets, " | ")
	if p.svc.SwitchSafety != nil {
		p.svc.SwitchSafety.EmitDone(taskID, acc.Identity, warnText)
	}
	return spi.SwitchResult{
		Platform: PlatformID, AccountID: acc.ID, AccountLabel: acc.Identity,
		SnapshotID: snapID, WrittenTarget: writtenStr, Restarted: restarted, RestartWarn: warnText,
	}, nil
}

func validateSwitchPreconditions(pl Payload, refreshToken string) error {
	if strings.TrimSpace(refreshToken) == "" {
		return errors.New("该 Antigravity 账号缺少有效 refresh_token，请先完成 OAuth 授权")
	}
	if strings.EqualFold(pl.ErrorReason, "INVALID_GRANT") {
		return errors.New("该账号授权已失效 (invalid_grant)，请重新 OAuth 授权")
	}
	return nil
}

func injectStateDB(ctx context.Context, dbPath, email string, pl Payload, access, refresh, idTok string, expirySec int64) error {
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath)+"?_busy_timeout=4000")
	if err != nil {
		return err
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()
	_, _ = conn.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS ItemTable (key TEXT UNIQUE ON CONFLICT REPLACE, value BLOB)")
	var currentTopic []byte
	var existingB64 string
	if conn.QueryRowContext(ctx, "SELECT value FROM ItemTable WHERE key = ?", "antigravityUnifiedStateSync.oauthToken").Scan(&existingB64) == nil {
		if dec, dErr := base64.StdEncoding.DecodeString(strings.TrimSpace(existingB64)); dErr == nil {
			currentTopic = dec
		}
	}
	topic, _ := agRemoveUnifiedTopicEntry(currentTopic, agOAuthTokenSentinelKey)
	if cleaned, rErr := agRemoveUnifiedTopicEntry(topic, agAuthContextSentinelKey); rErr == nil {
		topic = cleaned
	}
	oauthInfo := agCreateOAuthInfo(access, refresh, expirySec, pl.IsGCPTos, idTok, email)
	topic = append(topic, agCreateUnifiedTopicEntry(agOAuthTokenSentinelKey, oauthInfo)...)
	if _, err = conn.ExecContext(ctx, "INSERT OR REPLACE INTO ItemTable (key, value) VALUES (?, ?)",
		"antigravityUnifiedStateSync.oauthToken", base64.StdEncoding.EncodeToString(topic)); err != nil {
		return err
	}
	if email != "" {
		preserve := false
		var curStatusB64 string
		if conn.QueryRowContext(ctx, "SELECT value FROM ItemTable WHERE key = ?", "antigravityUnifiedStateSync.userStatus").Scan(&curStatusB64) == nil {
			if rawSt, dErr := base64.StdEncoding.DecodeString(strings.TrimSpace(curStatusB64)); dErr == nil {
				if strings.EqualFold(agExtractUserStatusEmail(rawSt), strings.TrimSpace(email)) {
					preserve = true
				}
			}
		}
		if !preserve {
			userTopic := agCreateUnifiedTopicEntry(agUserStatusSentinelKey, agCreateMinimalUserStatusPayload(email))
			_, _ = conn.ExecContext(ctx, "INSERT OR REPLACE INTO ItemTable (key, value) VALUES (?, ?)",
				"antigravityUnifiedStateSync.userStatus", base64.StdEncoding.EncodeToString(userTopic))
		}
	}
	if pid := validProjectID(pl.ProjectID); pid != "" {
		entTopic := agCreateUnifiedTopicEntry("enterpriseGcpProjectId", agCreateStringValuePayload(pid))
		_, _ = conn.ExecContext(ctx, "INSERT OR REPLACE INTO ItemTable (key, value) VALUES (?, ?)",
			"antigravityUnifiedStateSync.enterprisePreferences", base64.StdEncoding.EncodeToString(entTopic))
	} else {
		_, _ = conn.ExecContext(ctx, "DELETE FROM ItemTable WHERE key = ?", "antigravityUnifiedStateSync.enterprisePreferences")
	}
	_, _ = conn.ExecContext(ctx, "DELETE FROM ItemTable WHERE key = ?", agAuthSyncSecretKey)
	_, _ = conn.ExecContext(ctx, "INSERT OR REPLACE INTO ItemTable (key, value) VALUES (?, ?)", "antigravityOnboarding", "true")
	if _, err = conn.ExecContext(ctx, "COMMIT"); err != nil {
		return err
	}
	committed = true
	return nil
}

// --- spi.InstanceCapable 实现（带 AGY_CLI_FORCE_FILE_TOKEN_STORAGE 隔离自检）---

var (
	isoProbeMu    sync.Mutex
	isoProbeCache = make(map[string]struct {
		size, mod int64
		ok        bool
	})
)

func (p *Plugin) HostDataRoots() []string {
	var out []string
	if p.svc.Host != nil {
		out = append(out, filepath.Join(p.svc.Host.HomeDir(), ".gemini"))
		out = append(out, p.userDataDirs()...)
	}
	return out
}

func (p *Plugin) HostExtensionsDirs() []string {
	if p.svc.Host == nil {
		return nil
	}
	return []string{filepath.Join(p.svc.Host.HomeDir(), ".antigravity", "extensions")}
}

func (p *Plugin) IsInstanceLocalStateReady(profileDir string) bool {
	return hostenv.FileExistsRegular(filepath.Join(profileDir, ".gemini", agFallbackFileName)) ||
		hostenv.FileExistsRegular(filepath.Join(profileDir, "User", "globalStorage", "state.vscdb"))
}

func (p *Plugin) PreflightInstance(_ context.Context, inst spi.ManagedInstance, acc *spi.StoredAccount) []spi.InstancePreflightCheck {
	var checks []spi.InstancePreflightCheck
	if acc != nil {
		if err := validateSwitchPreconditions(decodePayload(*acc), p.openCredentials(*acc).RefreshToken); err != nil {
			checks = append(checks, spi.InstancePreflightCheck{Key: "ag_auth", Label: "Google 凭据状态", Status: "block", Message: err.Error()})
		}
	}
	return checks
}

func (p *Plugin) PrepareInstanceLaunch(ctx context.Context, req spi.InstanceLaunchPrepReq) (spi.InstanceLaunchSpec, error) {
	prof := req.Instance.ProfileDir
	extraEnv := []string{
		"HOME=" + prof, "USERPROFILE=" + prof, "GEMINI_HOME=" + filepath.Join(prof, ".gemini"),
		agDesktopForceEnv + "=1", agCLIForceProfileEnv + "=1",
	}
	extraEnv = append(extraEnv, req.ProxyEnv...)
	removeEnv := append([]string{
		"ANTIGRAVITY_GEMINI_DIR", "ANTIGRAVITY_APP_DATA_DIR", "JETSKI_OAUTH_TOKEN", "GOOGLE_APPLICATION_CREDENTIALS",
		"GOOGLE_CLOUD_PROJECT", "GOOGLE_CLOUD_QUOTA_PROJECT", "AGY_ACP_CCPA_PROJECT",
	}, req.ProxyRemoveEnv...)

	if req.BoundAccount != nil && !req.UnboundBootstrap {
		pl := decodePayload(*req.BoundAccount)
		creds := p.openCredentials(*req.BoundAccount)
		access, refresh, idTok, expSec, err := p.ensureFreshToken(ctx, *req.BoundAccount, pl, creds)
		if err != nil {
			if !isAntigravityPermanentAuthError(err) && strings.TrimSpace(creds.AccessToken) != "" && pl.TokenExpirySec > time.Now().Unix()+60 {
				access, refresh, idTok, expSec = creds.AccessToken, creds.RefreshToken, creds.IDToken, pl.TokenExpirySec
			} else {
				return spi.InstanceLaunchSpec{}, fmt.Errorf("刷新 Antigravity 绑定账号凭据失败: %w", err)
			}
		}
		var credPl systemCredentialPayload
		credPl.Token.AccessToken, credPl.Token.TokenType, credPl.Token.RefreshToken = access, "Bearer", refresh
		credPl.Token.Expiry = time.Unix(expSec, 0).UTC().Format("2006-01-02T15:04:05.000000Z")
		credPl.AuthMethod, credPl.IDToken = "consumer", idTok
		if raw, mErr := json.Marshal(credPl); mErr == nil {
			_ = persistence.AtomicWriteFile(filepath.Join(prof, ".gemini", agFallbackFileName), raw, 0o600)
			_ = persistence.AtomicWriteFile(filepath.Join(prof, ".gemini", "antigravity-cli", agCLISessionFileName), raw, 0o600)
		}
		dbPath := filepath.Join(prof, "User", "globalStorage", "state.vscdb")
		_ = os.MkdirAll(filepath.Dir(dbPath), 0o700)
		_ = injectStateDB(ctx, dbPath, req.BoundAccount.Identity, pl, access, refresh, idTok, expSec)
	}

	if req.Instance.LaunchMode == "cli" {
		bin := p.detectAgyCLIBinary()
		if bin == "" {
			return spi.InstanceLaunchSpec{}, errors.New("未检测到本机 agy CLI")
		}
		cmd := `"` + bin + `"`
		if len(req.ExtraArgs) > 0 {
			cmd += " " + strings.Join(req.ExtraArgs, " ")
		}
		return spi.InstanceLaunchSpec{
			UseTerminal: true, TerminalCommand: cmd, WorkDir: req.Instance.WorkDir,
			ExtraEnv: extraEnv, RemoveEnv: removeEnv, SkipEditorPrefSync: true,
		}, nil
	}

	target := p.resolveTargetExecutable(spi.NonEmptyOr(req.Instance.TargetVariant, "desktop"), req.CustomPaths)
	if target.ExePath == "" {
		return spi.InstanceLaunchSpec{}, errors.New("未检测到 Antigravity 可执行文件，请在设置中指定路径")
	}
	if !p.svc.Host.IsolatedHost() {
		if err := verifyDesktopIsolationSupport(target.ExePath); err != nil {
			return spi.InstanceLaunchSpec{}, err
		}
	}
	_ = fingerprint.ApplyVSCodeProxySettings(prof, req.EffectiveProxyURL, req.EffectiveProxy.Mode)
	args := []string{"--user-data-dir=" + prof}
	args = append(args, req.ProxyFlags...)
	args = append(args, req.ExtraArgs...)
	return spi.InstanceLaunchSpec{
		ExePath: target.ExePath, Args: args, WorkDir: req.Instance.WorkDir,
		ExtraEnv: extraEnv, RemoveEnv: removeEnv,
	}, nil
}

func verifyDesktopIsolationSupport(exePath string) error {
	installDir := filepath.Dir(exePath)
	dirs := []string{
		installDir,
		filepath.Join(installDir, "resources", "app", "extensions", "antigravity", "bin"),
		filepath.Join(installDir, "resources", "app", "bin"),
		filepath.Join(installDir, "resources", "bin"),
	}
	if strings.HasSuffix(strings.ToLower(strings.TrimSpace(exePath)), ".app") {
		dirs = append(dirs,
			filepath.Join(exePath, "Contents", "Resources", "app", "extensions", "antigravity", "bin"),
			filepath.Join(exePath, "Contents", "Resources", "app", "bin"),
			filepath.Join(exePath, "Contents", "Resources", "bin"),
		)
	}
	var cands []string
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() && strings.HasPrefix(strings.ToLower(e.Name()), "language_server") {
				cands = append(cands, filepath.Join(d, e.Name()))
			}
		}
	}
	if len(cands) == 0 {
		return nil
	}
	for _, c := range cands {
		st, err := os.Stat(c)
		if err != nil {
			continue
		}
		isoProbeMu.Lock()
		ent, ok := isoProbeCache[c]
		isoProbeMu.Unlock()
		if ok && ent.size == st.Size() && ent.mod == st.ModTime().UnixNano() {
			if ent.ok {
				return nil
			}
			continue
		}
		found := fileContainsMarker(c, []byte(agDesktopForceEnv))
		isoProbeMu.Lock()
		isoProbeCache[c] = struct {
			size, mod int64
			ok        bool
		}{size: st.Size(), mod: st.ModTime().UnixNano(), ok: found}
		isoProbeMu.Unlock()
		if found {
			return nil
		}
	}
	return errors.New("当前安装的 Antigravity Desktop 不支持 AGY_CLI_FORCE_FILE_TOKEN_STORAGE 文件隔离，已阻止多开以防覆盖全局凭据")
}

func fileContainsMarker(path string, needle []byte) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 256*1024+len(needle))
	carry := 0
	for {
		n, rErr := f.Read(buf[carry : carry+256*1024])
		if n > 0 {
			win := buf[:carry+n]
			if bytes.Contains(win, needle) {
				return true
			}
			ov := min(len(needle)-1, len(win))
			copy(buf[:ov], win[len(win)-ov:])
			carry = ov
		}
		if rErr == io.EOF || rErr != nil {
			return false
		}
	}
}
