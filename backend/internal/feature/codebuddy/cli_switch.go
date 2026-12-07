package codebuddy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/platform"
)

const (
	codebuddyCLIAuthFileName    = "Tencent-Cloud.coding-copilot.info"
	codebuddyCLIDefaultDomainCN = "www.codebuddy.cn"
	codebuddyCLIDefaultDomainGL = "www.codebuddy.ai"
)

var cliAuthWriteMu sync.Mutex

func (p *Plugin) cliAuthDir() string {
	if p.svc.Host == nil {
		return ""
	}
	var root string
	switch runtime.GOOS {
	case "darwin":
		root = filepath.Join(p.svc.Host.HomeDir(), "Library", "Application Support")
	case "windows":
		root = p.svc.Host.LocalAppDir()
	default:
		root = filepath.Join(p.svc.Host.HomeDir(), ".local", "share")
	}
	return filepath.Join(root, "CodeBuddyExtension", "Data", "Public", "auth")
}

func (p *Plugin) cliAuthFilePath() string {
	dir := p.cliAuthDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, codebuddyCLIAuthFileName)
}

func cliLogoutMarkerPath(authFile string) string {
	return authFile + ".logged-out"
}

func defaultDomainForPartition(partition string) string {
	if NormalizePartition(partition) == PartitionGlobal {
		return codebuddyCLIDefaultDomainGL
	}
	return codebuddyCLIDefaultDomainCN
}

func remainingSecs(targetMs, nowMs int64) int64 {
	if targetMs <= 0 || targetMs <= nowMs {
		return 0
	}
	return (targetMs - nowMs) / 1000
}

func resolveRefreshExpiresAtMs(refreshToken string, fallbackExpiresAtMs int64) int64 {
	if expSec := hostenv.JWTExpUnix(refreshToken); expSec > 0 {
		return expSec * 1000
	}
	return fallbackExpiresAtMs
}

func extractSessionState(accessToken string) string {
	claims := hostenv.DecodeJWTPayload(accessToken)
	if claims == nil {
		return ""
	}
	return hostenv.FirstString(claims, "session_state", "sessionState")
}

func setDefaultField(m map[string]any, key string, val any) {
	if _, exists := m[key]; !exists {
		m[key] = val
	}
}

func buildUnifiedAccountObj(acc spi.StoredAccount, pl Payload) map[string]any {
	email := strings.TrimSpace(pl.Email)
	if email == "" {
		email = spi.NonEmptyOr(strings.TrimSpace(pl.Nickname), strings.TrimSpace(acc.DisplayName))
	}
	obj := map[string]any{
		"uid":                      pl.UID,
		"id":                       pl.UID,
		"nickname":                 spi.NonEmptyOr(pl.Nickname, acc.DisplayName),
		"label":                    spi.NonEmptyOr(pl.Nickname, acc.DisplayName),
		"email":                    email,
		"enterpriseId":             pl.EnterpriseID,
		"enterpriseName":           pl.EnterpriseName,
		"type":                     "personal",
		"accountType":              "",
		"idp":                      "",
		"oneidAccountId":           "",
		"areaInfoComplete":         false,
		"isCurrentOneIdEnterprise": pl.EnterpriseID != "",
		"isCurrentOneIdPersonal":   pl.EnterpriseID == "",
		"isFirstLogin":             false,
		"isCreator":                false,
		"isAdmin":                  false,
		"uin":                      "",
		"phoneNumber":              "",
		"lastLogin":                true,
		"pluginEnabled":            true,
		"deployStatus":             map[string]any{"statusCode": 0, "statusMsg": "", "detailMsg": ""},
		"sso":                      map[string]any{"domain": "", "domainModifiedTimes": 0},
	}
	return obj
}

// buildCLIAuthJSON 构造 cbc 登录态 JSON（merge 既有顶层与 auth 私有键，替换 accounts[] 避免幽灵条目）。
func buildCLIAuthJSON(acc spi.StoredAccount, pl Payload, creds Credentials, existingRaw []byte) ([]byte, error) {
	root := map[string]any{}
	if len(bytes.TrimSpace(existingRaw)) > 0 {
		var parsed any
		if err := json.Unmarshal(existingRaw, &parsed); err != nil {
			return nil, fmt.Errorf("现有 CodeBuddy CLI 登录信息不是有效 JSON，已停止覆盖: %w", err)
		}
		obj, ok := parsed.(map[string]any)
		if !ok || obj == nil {
			return nil, errors.New("现有 CodeBuddy CLI 登录信息不是 JSON 对象，已停止覆盖")
		}
		root = obj
	}

	authMap := map[string]any{}
	if prevAuth, ok := root["auth"].(map[string]any); ok && prevAuth != nil {
		for k, v := range prevAuth {
			authMap[k] = v
		}
	}

	domain := spi.NonEmptyOr(strings.TrimSpace(pl.Domain), defaultDomainForPartition(pl.Partition))
	tokenType := spi.NonEmptyOr(strings.TrimSpace(pl.TokenType), "Bearer")
	nowMs := time.Now().UnixMilli()
	expiresAt := pl.ExpiresAt
	refreshExpAt := resolveRefreshExpiresAtMs(creds.RefreshToken, expiresAt)

	accountObj := buildUnifiedAccountObj(acc, pl)
	setDefaultField(accountObj, "uniqueUserId", "")
	setDefaultField(accountObj, "logOutEnable", false)

	authMap["accessToken"] = creds.AccessToken
	authMap["refreshToken"] = creds.RefreshToken
	authMap["tokenType"] = tokenType
	authMap["domain"] = domain
	authMap["expiresAt"] = expiresAt
	authMap["expiresIn"] = remainingSecs(expiresAt, nowMs)
	authMap["refreshExpiresAt"] = refreshExpAt
	authMap["refreshExpiresIn"] = remainingSecs(refreshExpAt, nowMs)
	authMap["lastRefreshTime"] = nowMs
	if ss := extractSessionState(creds.AccessToken); ss != "" {
		authMap["sessionState"] = ss
	} else {
		setDefaultField(authMap, "sessionState", "")
	}

	root["account"] = accountObj
	root["auth"] = authMap
	root["accounts"] = []any{accountObj}

	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

func (p *Plugin) writeCLIAuthFile(acc spi.StoredAccount, pl Payload, creds Credentials) (string, error) {
	authPath := p.cliAuthFilePath()
	if authPath == "" {
		return "", errors.New("无法定位 CodeBuddy CLI 登录态路径")
	}
	if err := writeCLIAuthFileAt(authPath, acc, pl, creds); err != nil {
		return "", err
	}
	return authPath, nil
}

func (p *Plugin) writeCLIAuthFileWithRetry(acc spi.StoredAccount, pl Payload, creds Credentials) error {
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		_, err = p.writeCLIAuthFile(acc, pl, creds)
		if err == nil {
			return nil
		}
		if !strings.Contains(err.Error(), "注入期间被修改") && !strings.Contains(err.Error(), "注入期间被新建") {
			return err
		}
		time.Sleep(40 * time.Millisecond)
	}
	return err
}

func writeCLIAuthFileAt(authPath string, acc spi.StoredAccount, pl Payload, creds Credentials) error {
	if strings.TrimSpace(creds.AccessToken) == "" {
		return errors.New("账号缺少访问令牌，无法注入 CodeBuddy CLI")
	}
	cliAuthWriteMu.Lock()
	defer cliAuthWriteMu.Unlock()

	var existing []byte
	var existingHash [32]byte
	hasExisting := false
	if raw, err := os.ReadFile(authPath); err == nil {
		existing = raw
		existingHash = sha256.Sum256(raw)
		hasExisting = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("读取现有 CodeBuddy CLI 登录信息失败: %w", err)
	}

	payloadBytes, err := buildCLIAuthJSON(acc, pl, creds, existing)
	if err != nil {
		return err
	}

	// 写入前做一次并发修改检测，防止覆盖 cbc 刚刚刷新的令牌。
	if hasExisting {
		curRaw, rErr := os.ReadFile(authPath)
		if rErr != nil || sha256.Sum256(curRaw) != existingHash {
			return errors.New("CodeBuddy CLI 登录信息在注入期间被修改，已停止覆盖，请重试")
		}
	} else if _, stErr := os.Stat(authPath); stErr == nil {
		return errors.New("CodeBuddy CLI 登录信息在注入期间被新建，已停止覆盖，请重试")
	}

	if err := persistence.AtomicWriteFile(authPath, payloadBytes, 0o600); err != nil {
		return fmt.Errorf("写入 CodeBuddy CLI 登录信息失败: %w", err)
	}
	_ = os.Remove(cliLogoutMarkerPath(authPath))

	// 回读校验，确保写盘内容可解析且与目标令牌一致。
	verifyRaw, err := os.ReadFile(authPath)
	if err != nil {
		return fmt.Errorf("校验 CodeBuddy CLI 登录信息失败: %w", err)
	}
	var verifyDoc map[string]any
	if err := json.Unmarshal(verifyRaw, &verifyDoc); err != nil {
		return fmt.Errorf("校验 CodeBuddy CLI JSON 失败: %w", err)
	}
	authObj, _ := verifyDoc["auth"].(map[string]any)
	if hostenv.FirstString(authObj, "accessToken") != creds.AccessToken {
		return errors.New("校验 CodeBuddy CLI 登录信息失败：写入令牌不匹配")
	}
	return nil
}

func (p *Plugin) readLocalCLIToken() (token, uid, partition string, err error) {
	authPath := p.cliAuthFilePath()
	if authPath == "" || !hostenv.FileExistsRegular(authPath) {
		return "", "", "", nil
	}
	if hostenv.FileExistsRegular(cliLogoutMarkerPath(authPath)) {
		return "", "", "", nil
	}
	return readCLITokenFromFile(authPath)
}

func readCLITokenFromFile(authPath string) (token, uid, partition string, err error) {
	raw, err := os.ReadFile(authPath)
	if err != nil {
		return "", "", "", err
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil || doc == nil {
		return "", "", "", fmt.Errorf("解析 CodeBuddy CLI 登录文件失败: %w", err)
	}
	authObj, _ := doc["auth"].(map[string]any)
	accObj, _ := doc["account"].(map[string]any)
	rawTok := spi.NonEmptyOr(hostenv.FirstString(authObj, "accessToken"), hostenv.FirstString(doc, "token", "accessToken"))
	uid = hostenv.FirstString(accObj, "uid", "id")
	tokUID, cleanTok := splitUIDAndToken(rawTok)
	if uid == "" {
		uid = tokUID
	}
	domain := strings.ToLower(spi.NonEmptyOr(hostenv.FirstString(authObj, "domain"), hostenv.FirstString(doc, "domain")))
	partition = PartitionCN
	if strings.Contains(domain, "codebuddy.ai") {
		partition = PartitionGlobal
	}
	return cleanTok, uid, partition, nil
}

func (p *Plugin) detectCLIBinary(customPaths map[string]string) string {
	if customPaths != nil {
		if c := strings.TrimSpace(customPaths["codebuddy_cli"]); c != "" && hostenv.FileExistsRegular(c) {
			return c
		}
	}
	if p.svc.Host != nil && p.svc.Host.IsolatedHost() {
		return ""
	}
	var cands []string
	if p.svc.Host != nil {
		switch runtime.GOOS {
		case "windows":
			appData := p.svc.Host.AppDataDir()
			local := p.svc.Host.LocalAppDir()
			cands = append(cands,
				filepath.Join(appData, "npm", "codebuddy.cmd"),
				filepath.Join(appData, "npm", "cbc.cmd"),
				filepath.Join(local, "Programs", "codebuddy", "codebuddy.exe"),
			)
		case "darwin":
			home := p.svc.Host.HomeDir()
			cands = append(cands,
				"/opt/homebrew/bin/codebuddy",
				"/usr/local/bin/codebuddy",
				filepath.Join(home, ".local", "bin", "codebuddy"),
				filepath.Join(home, ".npm-global", "bin", "codebuddy"),
			)
		default:
			home := p.svc.Host.HomeDir()
			cands = append(cands,
				filepath.Join(home, ".local", "bin", "codebuddy"),
				"/usr/local/bin/codebuddy",
				"/usr/bin/codebuddy",
			)
		}
	}
	return platform.FindExecutable([]string{"codebuddy", "cbc"}, cands)
}

func (p *Plugin) LaunchCLI(ctx context.Context, accountID, workDir string) (string, error) {
	var custom map[string]string
	if p.svc.Store != nil {
		custom = p.svc.Store.GetGlobalSettings(ctx).CustomClientPaths
	}
	bin := p.detectCLIBinary(custom)
	if bin == "" {
		return "", errors.New("未检测到本机 CodeBuddy Code CLI (codebuddy/cbc)，请先安装或在设置中指定路径")
	}
	authPath := p.cliAuthFilePath()
	if strings.TrimSpace(accountID) != "" && p.svc.Store != nil {
		acc, found, err := p.svc.Store.GetAccount(ctx, strings.TrimSpace(accountID))
		if err != nil {
			return "", err
		}
		if !found {
			return "", fmt.Errorf("未找到 CodeBuddy 账号: %s", accountID)
		}
		pl := decodePayload(acc)
		creds := p.openCredentials(acc)
		written, err := p.writeCLIAuthFile(acc, pl, creds)
		if err != nil {
			return "", err
		}
		authPath = written
	}
	if err := p.svc.Host.Launcher().LaunchInTerminal(strings.TrimSpace(workDir), `"`+bin+`"`, nil); err != nil {
		return authPath, fmt.Errorf("拉起 CodeBuddy CLI 终端失败: %w", err)
	}
	return authPath, nil
}
