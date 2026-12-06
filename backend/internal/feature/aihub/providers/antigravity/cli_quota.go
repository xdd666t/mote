package antigravity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/process"
	"mote/backend/internal/feature/aihub/proxy"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

const (
	agCLIMinMajor         = 1
	agCLIMinMinor         = 5
	agCLIMinPatch         = 22
	agCLIForceProfileEnv  = "AGY_FORCE_PROFILE_TOKEN"
	agCLIUsageTimeout     = 30 * time.Second
	agCLICreditsTimeout   = 12 * time.Second
	agCLIVersionTimeout   = 8 * time.Second
	agCLIMaxConcurrent    = 2
	agCLIRegionRejection  = "your current account is not eligible for antigravity, because it is not currently available in your location"
)

var (
	agCLISemaphore = make(chan struct{}, agCLIMaxConcurrent)
	agSemverRe     = regexp.MustCompile(`(\d+)\.(\d+)\.(\d+)`)
)

// agyCLIRunner 抽象 `agy` 子进程调用，生产环境走 core/process.RunCaptured，单测可注入替身。
type agyCLIRunner func(ctx context.Context, binary string, args []string, workDir string, extraEnv []string, removeEnv []string) (process.CaptureResult, error)

type agyCLIQuotaOutcome struct {
	Quota         *model.AntigravityQuota
	RenewedAccess string
	RenewedRef    string
	RenewedIDTok  string
	RenewedExpiry int64
}

type agyCLIQuotaError struct {
	Code          string
	Message       string
	ValidationURL string
	FallbackOK    bool // 为 true 表示属于环境/CLI缺失类错误，非严格模式可安全回退 HTTP；明确账号拒绝(VALIDATION_REQUIRED/invalid_grant)不回退
}

func (e *agyCLIQuotaError) Error() string {
	return e.Message
}

func defaultAgyCLIRunner(ctx context.Context, binary string, args []string, workDir string, extraEnv []string, removeEnv []string) (process.CaptureResult, error) {
	return process.RunCaptured(ctx, process.CaptureOptions{
		Name:           "agy-cli",
		Executable:     binary,
		Args:           args,
		WorkDir:        workDir,
		ExtraEnv:       extraEnv,
		RemoveEnvKeys:  removeEnv,
		MaxOutputBytes: 256 * 1024,
	})
}

func (d *Driver) getAgyCLIRunner() agyCLIRunner {
	if d.AgyRunner != nil {
		return d.AgyRunner
	}
	return defaultAgyCLIRunner
}

func parseAgyCLIVersion(raw []byte) (string, [3]int, bool) {
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		trimmed = strings.TrimPrefix(trimmed, "agy ")
		trimmed = strings.TrimPrefix(trimmed, "v")
		m := agSemverRe.FindStringSubmatch(trimmed)
		if len(m) == 4 {
			maj, _ := strconv.Atoi(m[1])
			min, _ := strconv.Atoi(m[2])
			pat, _ := strconv.Atoi(m[3])
			return fmt.Sprintf("%d.%d.%d", maj, min, pat), [3]int{maj, min, pat}, true
		}
	}
	return "", [3]int{}, false
}

func isAgyCLIVersionCompatible(ver [3]int) bool {
	if ver[0] != agCLIMinMajor {
		return ver[0] > agCLIMinMajor
	}
	if ver[1] != agCLIMinMinor {
		return ver[1] > agCLIMinMinor
	}
	return ver[2] >= agCLIMinPatch
}

// fetchAntigravityQuotaViaCLI 对齐 cockpit-tools/antigravity_cli_quota.rs：
// 在独立临时 HOME 目录中调用官方签名 agy 二进制查额，100% 复用官方 TLS 指纹与请求协议，最大程度避免 Google 风控。
func (d *Driver) fetchAntigravityQuotaViaCLI(ctx context.Context, acc model.StoredAntigravityAccount) (*agyCLIQuotaOutcome, *agyCLIQuotaError) {
	binary := d.AgyBinaryOverride
	if strings.TrimSpace(binary) == "" {
		binary = d.detectAgyCLIBinary()
	}
	if strings.TrimSpace(binary) == "" {
		return nil, &agyCLIQuotaError{
			Code:       "ANTIGRAVITY_QUOTA_CLI_REQUIRED",
			Message:    "未检测到本机官方 agy CLI",
			FallbackOK: true,
		}
	}
	refresh := strings.TrimSpace(d.deps.Env.OpenSecret(acc.RefreshTokenSealed))
	access := strings.TrimSpace(d.deps.Env.OpenSecret(acc.AccessTokenSealed))
	idTok := strings.TrimSpace(d.deps.Env.OpenSecret(acc.IDTokenSealed))
	if acc.PendingOAuth || refresh == "" {
		return nil, &agyCLIQuotaError{
			Code:       "ANTIGRAVITY_QUOTA_AUTH_REQUIRED",
			Message:    "该账号缺少有效 refresh_token，请重新授权",
			FallbackOK: false,
		}
	}

	select {
	case agCLISemaphore <- struct{}{}:
		defer func() { <-agCLISemaphore }()
	case <-ctx.Done():
		return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_CLI_TIMEOUT", Message: ctx.Err().Error(), FallbackOK: false}
	}

	tmpHome, err := os.MkdirTemp("", "mote-agy-*")
	if err != nil {
		return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_CLI_IO", Message: "创建隔离目录失败: " + err.Error(), FallbackOK: false}
	}
	defer os.RemoveAll(tmpHome)
	_ = os.Chmod(tmpHome, 0o700)

	runner := d.getAgyCLIRunner()
	extraEnv := []string{
		"HOME=" + tmpHome,
		"USERPROFILE=" + tmpHome,
		"TMPDIR=" + tmpHome,
		"TMP=" + tmpHome,
		"TEMP=" + tmpHome,
		"GEMINI_HOME=" + filepath.Join(tmpHome, ".gemini"),
		agDesktopForceFileTokenEnv + "=1",
		agCLIForceProfileEnv + "=1",
		"AGY_CLI_NONINTERACTIVE_HEADLESS=1",
		"AGY_CLI_DISABLE_AUTO_UPDATE=true",
	}
	removeEnv := []string{
		"GEMINI_API_KEY",
		"GOOGLE_API_KEY",
		"GOOGLE_APPLICATION_CREDENTIALS",
		"AGY_ADC_AUTH",
		"GOOGLE_GEMINI_BASE_URL",
		"CLOUD_CODE_URL",
		"ANTIGRAVITY_GEMINI_DIR",
		"ANTIGRAVITY_APP_DATA_DIR",
		"JETSKI_OAUTH_TOKEN",
	}
	proxySpec, hasCtxProxy := proxy.ResolvedProxyFromContext(ctx)
	if !hasCtxProxy {
		proxySpec = d.deps.Host.ResolveEffectiveProxyForAccount(model.PlatformAntigravity, acc.ID)
	}
	if proxySpec.FailClosed && proxySpec.Mode == model.ProxyModeProfile && proxySpec.Host == "" {
		return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_PROXY_MISSING", Message: "已开启 Fail-Closed 但绑定代理档案不存在", FallbackOK: false}
	}
	bridgeURL := ""
	if proxySpec.NeedsLocalBridge() {
		br, brErr := proxy.StartLocalProxyBridge(proxySpec)
		if brErr != nil {
			return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_PROXY_BRIDGE", Message: brErr.Error(), FallbackOK: false}
		}
		defer br.Close()
		bridgeURL = br.ProxyURL()
	}
	_, proxyEnv, proxyRemoveEnv := proxy.BuildLaunchArtifacts(proxySpec, bridgeURL)
	extraEnv = append(extraEnv, proxyEnv...)
	removeEnv = append(removeEnv, proxyRemoveEnv...)

	// 1. 校验 agy 版本 >= 1.5.22
	verCtx, verCancel := context.WithTimeout(ctx, agCLIVersionTimeout)
	verRes, verErr := runner(verCtx, binary, []string{"--version"}, tmpHome, extraEnv, removeEnv)
	verCancel()
	if verErr != nil || verRes.ExitCode != 0 {
		return nil, &agyCLIQuotaError{
			Code:       "ANTIGRAVITY_QUOTA_CLI_IO",
			Message:    "探测 agy CLI 版本失败",
			FallbackOK: false,
		}
	}
	_, parsedVer, okVer := parseAgyCLIVersion(verRes.Stdout)
	if !okVer || !isAgyCLIVersionCompatible(parsedVer) {
		return nil, &agyCLIQuotaError{
			Code:       "ANTIGRAVITY_QUOTA_CLI_OUTDATED",
			Message:    fmt.Sprintf("本机 agy CLI 版本过低（需 >= %d.%d.%d），请升级后再查额", agCLIMinMajor, agCLIMinMinor, agCLIMinPatch),
			FallbackOK: false,
		}
	}

	// 2. 写入账号隔离凭据文件
	profileDir := filepath.Join(tmpHome, ".gemini", "antigravity-cli")
	if err = os.MkdirAll(profileDir, 0o700); err != nil {
		return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_CLI_IO", Message: err.Error(), FallbackOK: false}
	}
	expSec := acc.TokenExpirySec
	if expSec <= 0 {
		expSec = time.Now().Unix() + 300
	}
	credMap := map[string]any{
		"token": map[string]any{
			"access_token":  access,
			"token_type":    "Bearer",
			"refresh_token": refresh,
			"expiry":        time.Unix(expSec, 0).UTC().Format("2006-01-02T15:04:05.000000Z"),
		},
		"auth_method":    "consumer",
		"id_token_email": acc.Email,
	}
	if idTok != "" {
		credMap["id_token"] = idTok
	}
	credBytes, _ := json.Marshal(credMap)
	tokenFile := filepath.Join(profileDir, agCLISessionFileName)
	if err = persistence.AtomicWriteFile(tokenFile, credBytes, 0o600); err != nil {
		return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_CLI_IO", Message: err.Error(), FallbackOK: false}
	}

	// 3. 调用官方 `agy usage --json`
	usageCtx, usageCancel := context.WithTimeout(ctx, agCLIUsageTimeout)
	usageRes, usageErr := runner(usageCtx, binary, []string{"usage", "--json"}, tmpHome, extraEnv, removeEnv)
	usageCancel()
	if errors.Is(usageErr, context.DeadlineExceeded) {
		return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_CLI_TIMEOUT", Message: "agy usage 超时", FallbackOK: false}
	}

	quota, parseErr := parseAgyCLIUsageOutput(usageRes.Stdout, usageRes.Stderr, usageErr == nil && usageRes.ExitCode == 0)
	if parseErr != nil {
		if parseErr.Code == "VALIDATION_REQUIRED" {
			var cliLogBytes []byte
			if rawLog, rErr := readTailBytes(filepath.Join(profileDir, "cli.log"), 64*1024); rErr == nil {
				cliLogBytes = rawLog
			}
			parseErr.ValidationURL = extractGoogleValidationURL(acc.Email, usageRes.Stdout, usageRes.Stderr, cliLogBytes)
		}
		return nil, parseErr
	}

	// 4. 严格校验 cli.log 确认使用了隔离文件存储且身份与目标账号一致，防止静默回退系统 Keyring 导致串号污染
	if !verifyAgyCLIProfileIdentity(profileDir, acc.Email) {
		return nil, &agyCLIQuotaError{
			Code:       "AGY_CLI_ISOLATION_MISMATCH",
			Message:    "agy CLI 未确认使用隔离文件存储或运行身份与目标账号不一致，已拒绝写入以防串号",
			FallbackOK: false,
		}
	}

	// 5. 回读 agy 可能在运行期间自动刷新的新 Token
	out := &agyCLIQuotaOutcome{Quota: quota}
	if renewed, rOK := readAgyCLIRenewedToken(tokenFile, access, refresh, idTok, expSec); rOK {
		out.RenewedAccess = renewed.access
		out.RenewedRef = renewed.refresh
		out.RenewedIDTok = renewed.idToken
		out.RenewedExpiry = renewed.expirySec
	}

	// 6. 可选查询 AI Credits（非阻断）
	credCtx, credCancel := context.WithTimeout(ctx, agCLICreditsTimeout)
	credRes, credErr := runner(credCtx, binary, []string{"-p", "/credits", "--output-format", "json", "--print-timeout", "10s"}, tmpHome, extraEnv, removeEnv)
	credCancel()
	if credErr == nil && credRes.ExitCode == 0 {
		if credits, ok := parseAgyCLICreditsOutput(credRes.Stdout); ok {
			quota.Credits = append(quota.Credits, model.AntigravityCredit{
				CreditType: "AI_CREDITS",
				Amount:     strconv.FormatUint(credits, 10),
			})
		}
	}

	return out, nil
}

func parseAgyCLIUsageOutput(stdout, stderr []byte, success bool) (*model.AntigravityQuota, *agyCLIQuotaError) {
	var envelope struct {
		Status  string `json:"status"`
		Error   string `json:"error"`
		Command *struct {
			Name string `json:"name"`
			Data struct {
				Groups []struct {
					Name        string `json:"name"`
					Description string `json:"description"`
					Buckets     []struct {
						ID                string   `json:"id"`
						Name              string   `json:"name"`
						Window            string   `json:"window"`
						RemainingFraction *float64 `json:"remaining_fraction"`
						ResetTime         string   `json:"reset_time"`
						Disabled          bool     `json:"disabled"`
					} `json:"buckets"`
				} `json:"groups"`
			} `json:"data"`
		} `json:"command"`
	}
	unmarshalErr := json.Unmarshal(stdout, &envelope)
	if unmarshalErr != nil || !success || !strings.EqualFold(envelope.Status, "SUCCESS") || envelope.Command == nil {
		combined := strings.ToLower(envelope.Error + "\n" + string(stdout) + "\n" + string(stderr))
		switch {
		case strings.Contains(combined, "invalid_grant"):
			return nil, &agyCLIQuotaError{Code: "INVALID_GRANT", Message: "Google 授权已失效 (invalid_grant)，请重新授权", FallbackOK: false}
		case strings.Contains(combined, "account_disabled") || strings.Contains(combined, "account has been disabled"):
			return nil, &agyCLIQuotaError{Code: "ACCOUNT_DISABLED", Message: "账号已被停用或受限 (ACCOUNT_DISABLED)，已熔断停刷", FallbackOK: false}
		case strings.Contains(combined, "validation_required") || strings.Contains(combined, "verify your account"):
			return nil, &agyCLIQuotaError{Code: "VALIDATION_REQUIRED", Message: "Verify your account to continue.", FallbackOK: false}
		case strings.Contains(combined, "subscription_required") || strings.Contains(combined, "subscription required"):
			return nil, &agyCLIQuotaError{Code: "SUBSCRIPTION_REQUIRED", Message: "当前账号需要有效订阅才能使用 Antigravity", FallbackOK: false}
		case strings.Contains(combined, agCLIRegionRejection):
			return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_CLI_REGION_INELIGIBLE", Message: "当前出口地区不支持 Antigravity 服务", FallbackOK: false}
		default:
			return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_CLI_FAILED", Message: model.NonEmptyOr(strings.TrimSpace(envelope.Error), "agy CLI 返回异常"), FallbackOK: false}
		}
	}

	if strings.TrimPrefix(strings.TrimSpace(envelope.Command.Name), "/") != "usage" {
		return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_CLI_INVALID_RESPONSE", Message: "agy usage 响应格式不匹配", FallbackOK: false}
	}

	q := &model.AntigravityQuota{
		UpdatedAt: time.Now().UnixMilli(),
	}
	for _, grp := range envelope.Command.Data.Groups {
		for _, b := range grp.Buckets {
			if b.Disabled || strings.TrimSpace(b.ID) == "" || b.RemainingFraction == nil || isRetiredArgonBucket(b.ID) {
				continue
			}
			frac := *b.RemainingFraction
			if frac < 0 || frac > 1 {
				continue
			}
			period := strings.TrimSpace(b.Window)
			if period == "" {
				if strings.HasSuffix(b.ID, "weekly") {
					period = "weekly"
				} else if strings.HasSuffix(b.ID, "5h") {
					period = "5h"
				}
			}
			groupKey := normalizeAGBucketGroupKey(b.ID, period)
			canonicalKey := groupKey
			if period != "" {
				canonicalKey = groupKey + ":" + period
			}
			resetRaw := strings.TrimSpace(b.ResetTime)
			fracCopy := frac
			q.Buckets = append(q.Buckets, model.AntigravityQuotaBucket{
				Key:               canonicalKey,
				Group:             groupKey,
				Period:            period,
				Label:             formatAGBucketLabel(groupKey, period),
				Percentage:        int(frac * 100),
				RemainingFraction: &fracCopy,
				ResetAt:           providers.ParseISO8601ToMillis(resetRaw),
				ResetRaw:          resetRaw,
				Exhausted:         frac == 0,
			})
		}
	}
	if len(q.Buckets) == 0 {
		return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_CLI_INVALID_RESPONSE", Message: "agy usage 未返回有效配额桶", FallbackOK: false}
	}
	sort.Slice(q.Buckets, func(i, j int) bool {
		return agBucketOrder(q.Buckets[i].Key) < agBucketOrder(q.Buckets[j].Key)
	})
	return q, nil
}

func parseAgyCLICreditsOutput(stdout []byte) (uint64, bool) {
	var doc struct {
		Status  string `json:"status"`
		Command *struct {
			Name string `json:"name"`
			Data struct {
				RemainingCredits uint64 `json:"remaining_credits"`
			} `json:"data"`
		} `json:"command"`
	}
	if json.Unmarshal(stdout, &doc) != nil || !strings.EqualFold(doc.Status, "SUCCESS") || doc.Command == nil {
		return 0, false
	}
	if strings.TrimPrefix(strings.TrimSpace(doc.Command.Name), "/") != "credits" {
		return 0, false
	}
	return doc.Command.Data.RemainingCredits, true
}

func readTailBytes(path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if st, sErr := f.Stat(); sErr == nil && st.Size() > maxBytes {
		_, _ = f.Seek(st.Size()-maxBytes, 0)
	}
	buf := make([]byte, maxBytes)
	n, err := f.Read(buf)
	if n <= 0 {
		return nil, err
	}
	return buf[:n], nil
}

// verifyAgyCLIProfileIdentity 对齐 cockpit-tools/antigravity_cli_quota.rs + t3code_antigravity_identity.rs：
// 必须存在 cli.log、必须明确使用 file-based token storage（未静默回退全局 Keyring），且最后一次 applyAuthResult 邮箱必须与目标账号匹配。
func verifyAgyCLIProfileIdentity(profileDir, expectedEmail string) bool {
	buf, err := readTailBytes(filepath.Join(profileDir, "cli.log"), 64*1024)
	if err != nil || len(buf) == 0 {
		return false
	}
	text := string(buf)
	lines := strings.Split(text, "\n")

	usesFileStorage := false
	for _, line := range lines {
		if strings.Contains(line, "composite_token_storage.go:") && strings.Contains(line, "Using file-based token storage") {
			usesFileStorage = true
			break
		}
	}
	if !usesFileStorage {
		return false
	}

	target := strings.ToLower(strings.TrimSpace(expectedEmail))
	if target == "" || strings.HasSuffix(target, "@pending.local") {
		return true
	}
	var observedEmail string
	for i := len(lines) - 1; i >= 0; i-- {
		line := lines[i]
		if !strings.Contains(line, "server_oauth.go:") {
			continue
		}
		_, tail, found := strings.Cut(line, "applyAuthResult: email=")
		if !found {
			continue
		}
		fields := strings.Fields(tail)
		if len(fields) == 0 {
			continue
		}
		cand := strings.ToLower(strings.Trim(fields[0], `",;`))
		if strings.Contains(cand, "@") {
			observedEmail = cand
			break
		}
	}
	if observedEmail == "" {
		return false
	}
	return observedEmail == target
}

type agRenewedToken struct {
	access    string
	refresh   string
	idToken   string
	expirySec int64
}

func readAgyCLIRenewedToken(tokenFile, oldAccess, oldRefresh, oldID string, oldExpiry int64) (agRenewedToken, bool) {
	raw, err := os.ReadFile(tokenFile)
	if err != nil {
		return agRenewedToken{}, false
	}
	var payload agSystemCredentialPayload
	if json.Unmarshal(raw, &payload) != nil {
		return agRenewedToken{}, false
	}
	acc := strings.TrimSpace(payload.Token.AccessToken)
	ref := strings.TrimSpace(payload.Token.RefreshToken)
	idTok := strings.TrimSpace(payload.IDToken)
	expMs := providers.ParseISO8601ToMillis(payload.Token.Expiry)
	expSec := expMs / 1000
	if acc == "" || ref == "" || expSec <= time.Now().Unix() {
		return agRenewedToken{}, false
	}
	if acc == oldAccess && ref == oldRefresh && idTok == oldID && expSec == oldExpiry {
		return agRenewedToken{}, false
	}
	return agRenewedToken{
		access:    acc,
		refresh:   ref,
		idToken:   idTok,
		expirySec: expSec,
	}, true
}

// detectInstalledAntigravityVersion 读取本机已安装 Antigravity 的 package.json 版本（低于默认值时回退保底值）。
func (d *Driver) detectInstalledAntigravityVersion() string {
	if d.deps.Env.IsolatedHost {
		return agDefaultIDEVersion
	}
	for _, root := range d.antigravityInstallRoots() {
		for _, rel := range []string{
			filepath.Join("resources", "app", "package.json"),
			filepath.Join("Contents", "Resources", "app", "package.json"),
			"package.json",
		} {
			if v := readJSONPackageVersion(filepath.Join(root, rel)); v != "" && semverAtLeast(v, agDefaultIDEVersion) {
				return v
			}
		}
	}
	return agDefaultIDEVersion
}

// detectInstalledGoogleAuthLibVersion 读取本机 Antigravity 内置的 google-auth-library 版本。
func (d *Driver) detectInstalledGoogleAuthLibVersion() string {
	if d.deps.Env.IsolatedHost {
		return agDefaultNodeClientVer
	}
	for _, root := range d.antigravityInstallRoots() {
		for _, rel := range []string{
			filepath.Join("resources", "app", "node_modules", "google-auth-library", "package.json"),
			filepath.Join("Contents", "Resources", "app", "node_modules", "google-auth-library", "package.json"),
			filepath.Join("node_modules", "google-auth-library", "package.json"),
		} {
			if v := readJSONPackageVersion(filepath.Join(root, rel)); v != "" {
				return v
			}
		}
	}
	return agDefaultNodeClientVer
}

func readJSONPackageVersion(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var doc struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return ""
	}
	return strings.TrimSpace(doc.Version)
}

func semverAtLeast(candidate, minimum string) bool {
	_, cVer, cOK := parseAgyCLIVersion([]byte(candidate))
	_, mVer, mOK := parseAgyCLIVersion([]byte(minimum))
	if !cOK || !mOK {
		return false
	}
	for i := 0; i < 3; i++ {
		if cVer[i] != mVer[i] {
			return cVer[i] > mVer[i]
		}
	}
	return true
}
