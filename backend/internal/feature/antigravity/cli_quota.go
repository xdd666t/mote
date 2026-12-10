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
	"sync"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/proxy"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/process"
)

const (
	agCLIMinMajor        = 1
	agCLIMinMinor        = 5
	agCLIMinPatch        = 22
	agCLIUsageTimeout    = 30 * time.Second
	agCLICreditsTimeout  = 12 * time.Second
	agCLIVersionTimeout  = 8 * time.Second
	agCLIMaxConcurrent   = 2
	agCLIRegionRejection = "your current account is not eligible for antigravity, because it is not currently available in your location"
)

var (
	agCLISemaphore  = make(chan struct{}, agCLIMaxConcurrent)
	agSemverRe      = regexp.MustCompile(`(\d+)\.(\d+)\.(\d+)`)
	agTokenRedactRe = regexp.MustCompile(`(?i)(Bearer\s+[A-Za-z0-9._~+/=-]{8,}|ya29\.[A-Za-z0-9._-]{8,}|1//[A-Za-z0-9._-]{8,}|eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{4,})`)
	agProxyRedactRe = regexp.MustCompile(`(?i)((?:https?|socks5h?)://)([^:@/\s]+:[^@/\s]+@)`)
)

type agyCLIRunner func(ctx context.Context, binary string, args []string, workDir string, extraEnv, removeEnv []string) (process.CaptureResult, error)

type agyCLIQuotaOutcome struct {
	Quota         *Quota
	RenewedAccess string
	RenewedRef    string
	RenewedIDTok  string
	RenewedExpiry int64
}

type agyCLIQuotaError struct {
	Code          string
	Message       string
	ValidationURL string
}

func (e *agyCLIQuotaError) Error() string { return e.Message }

func defaultAgyCLIRunner(ctx context.Context, binary string, args []string, workDir string, extraEnv, removeEnv []string) (process.CaptureResult, error) {
	return process.RunCaptured(ctx, process.CaptureOptions{
		Name: "agy-cli", Executable: binary, Args: args, WorkDir: workDir,
		ExtraEnv: extraEnv, RemoveEnvKeys: removeEnv, MaxOutputBytes: 256 * 1024,
	})
}

func (p *Plugin) getAgyCLIRunner() agyCLIRunner {
	if p.AgyRunner != nil {
		return p.AgyRunner
	}
	return defaultAgyCLIRunner
}

func parseAgyCLIVersion(raw []byte) (string, [3]int, bool) {
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(line), "agy "), "v")
		if trimmed == "" {
			continue
		}
		if m := agSemverRe.FindStringSubmatch(trimmed); len(m) == 4 {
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

func (p *Plugin) fetchQuotaViaCLI(ctx context.Context, acc spi.StoredAccount, pl Payload, creds Credentials) (*agyCLIQuotaOutcome, *agyCLIQuotaError) {
	binary := strings.TrimSpace(p.AgyBinaryOverride)
	if binary == "" {
		binary = p.detectAgyCLIBinary()
	}
	if binary == "" {
		return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_CLI_REQUIRED", Message: "未检测到本机官方 agy CLI，Antigravity 仅支持通过 agy CLI 查额，请先安装或配置 agy 路径"}
	}
	if pl.PendingOAuth || creds.RefreshToken == "" {
		return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_AUTH_REQUIRED", Message: "该账号缺少有效 refresh_token，请重新授权"}
	}

	select {
	case agCLISemaphore <- struct{}{}:
		defer func() { <-agCLISemaphore }()
	case <-ctx.Done():
		return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_CLI_TIMEOUT", Message: ctx.Err().Error()}
	}

	tmpHome, err := os.MkdirTemp("", "mote-agy-*")
	if err != nil && p.svc.Host != nil && p.svc.Host.Paths().DataDir != "" {
		fallbackBase := filepath.Join(p.svc.Host.Paths().DataDir, "tmp")
		if mkErr := os.MkdirAll(fallbackBase, 0o700); mkErr == nil {
			tmpHome, err = os.MkdirTemp(fallbackBase, "mote-agy-*")
		}
	}
	if err != nil {
		return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_CLI_IO", Message: "创建隔离目录失败: " + err.Error()}
	}
	defer os.RemoveAll(tmpHome)
	_ = os.Chmod(tmpHome, 0o700)

	runner := p.getAgyCLIRunner()
	extraEnv := []string{
		"HOME=" + tmpHome, "USERPROFILE=" + tmpHome, "TMPDIR=" + tmpHome, "TMP=" + tmpHome, "TEMP=" + tmpHome,
		"GEMINI_HOME=" + filepath.Join(tmpHome, ".gemini"),
		agDesktopForceEnv + "=1", agCLIForceProfileEnv + "=1",
		"AGY_CLI_NONINTERACTIVE_HEADLESS=1", "AGY_CLI_DISABLE_AUTO_UPDATE=true",
	}
	removeEnv := []string{
		"GEMINI_API_KEY", "GOOGLE_API_KEY", "GOOGLE_APPLICATION_CREDENTIALS", "AGY_ADC_AUTH",
		"GOOGLE_GEMINI_BASE_URL", "CLOUD_CODE_URL", "ANTIGRAVITY_GEMINI_DIR", "ANTIGRAVITY_APP_DATA_DIR", "JETSKI_OAUTH_TOKEN",
		"GOOGLE_CLOUD_PROJECT", "GOOGLE_CLOUD_QUOTA_PROJECT", "AGY_ACP_CCPA_PROJECT",
	}

	proxySpec, hasCtxProxy := proxy.ResolvedProxyFromContext(ctx)
	if !hasCtxProxy && p.svc.Proxy != nil {
		proxySpec = p.svc.Proxy.ResolveEffectiveForAccount(PlatformID, acc.ID)
	}
	if proxySpec.FailClosed && proxySpec.Mode == spi.ProxyModeProfile && proxySpec.Host == "" {
		return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_PROXY_MISSING", Message: "已开启 Fail-Closed 但绑定代理档案不存在"}
	}
	bridgeURL := ""
	if proxySpec.NeedsLocalBridge() {
		br, brErr := proxy.StartLocalProxyBridge(proxySpec)
		if brErr != nil {
			return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_PROXY_BRIDGE", Message: brErr.Error()}
		}
		defer br.Close()
		bridgeURL = br.ProxyURL()
	}
	_, proxyEnv, proxyRemoveEnv := proxy.BuildLaunchArtifacts(proxySpec, bridgeURL)
	extraEnv = append(extraEnv, proxyEnv...)
	removeEnv = append(removeEnv, proxyRemoveEnv...)

	if verErr := p.verifyAgyCLIVersionCached(ctx, runner, binary, tmpHome, extraEnv, removeEnv); verErr != nil {
		return nil, verErr
	}

	profileDir := filepath.Join(tmpHome, ".gemini", "antigravity-cli")
	if err = os.MkdirAll(profileDir, 0o700); err != nil {
		return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_CLI_IO", Message: err.Error()}
	}
	expSec := pl.TokenExpirySec
	if expSec <= 0 {
		expSec = time.Now().Unix() + 300
	}
	credMap := map[string]any{
		"token": map[string]any{
			"access_token":  creds.AccessToken,
			"token_type":    "Bearer",
			"refresh_token": creds.RefreshToken,
			"expiry":        time.Unix(expSec, 0).UTC().Format("2006-01-02T15:04:05.000000Z"),
		},
		"auth_method":    "consumer",
		"id_token_email": acc.Identity,
	}
	if creds.IDToken != "" {
		credMap["id_token"] = creds.IDToken
	}
	credBytes, _ := json.Marshal(credMap)
	tokenFile := filepath.Join(profileDir, agCLISessionFileName)
	if err = persistence.AtomicWriteFile(tokenFile, credBytes, 0o600); err != nil {
		return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_CLI_IO", Message: err.Error()}
	}

	usageCtx, usageCancel := context.WithTimeout(ctx, agCLIUsageTimeout)
	usageRes, usageErr := runner(usageCtx, binary, []string{"usage", "--json"}, tmpHome, extraEnv, removeEnv)
	usageCancel()
	if errors.Is(usageErr, context.DeadlineExceeded) {
		return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_CLI_TIMEOUT", Message: "agy usage 超时"}
	}

	quota, parseErr := parseAgyCLIUsageOutput(usageRes.Stdout, usageRes.Stderr, usageErr == nil && usageRes.ExitCode == 0)
	if parseErr != nil {
		var cliLogBytes []byte
		if parseErr.Code == "VALIDATION_REQUIRED" || parseErr.Code == "ANTIGRAVITY_QUOTA_CLI_FAILED" || parseErr.Code == "ANTIGRAVITY_QUOTA_AUTH_REQUIRED" {
			cliLogBytes, _ = readTailBytes(filepath.Join(profileDir, "cli.log"), 64*1024)
			if parseErr.Code != "VALIDATION_REQUIRED" {
				if logErr := classifyAgyCLISpecificError(string(cliLogBytes)); logErr != nil {
					logErr.Message = parseErr.Message
					parseErr = logErr
				}
			}
		}
		if parseErr.Code == "VALIDATION_REQUIRED" {
			parseErr.ValidationURL = extractGoogleValidationURL(acc.Identity, usageRes.Stdout, usageRes.Stderr, cliLogBytes)
		}
		parseErr.Message = sanitizeAgyDiagnosticText(parseErr.Message, creds.AccessToken, creds.RefreshToken, creds.IDToken)
		return nil, parseErr
	}
	if !verifyAgyCLIProfileIdentity(profileDir, acc.Identity) {
		return nil, &agyCLIQuotaError{
			Code:    "AGY_CLI_ISOLATION_MISMATCH",
			Message: "agy CLI 未确认使用隔离文件存储或运行身份与目标账号不一致，已拒绝写入以防串号",
		}
	}

	out := &agyCLIQuotaOutcome{Quota: quota}
	if renewed, ok := readAgyCLIRenewedToken(tokenFile, creds.AccessToken, creds.RefreshToken, creds.IDToken, expSec); ok {
		out.RenewedAccess, out.RenewedRef, out.RenewedIDTok, out.RenewedExpiry = renewed.access, renewed.refresh, renewed.idToken, renewed.expirySec
	}

	// 低额/重置核验路径仅需权威配额桶，跳过耗时附加查询（旧 Credits/Tier/Models 由 preservePreviousQuota 保留）。
	if !spi.IsAutoVerifyRefresh(ctx) {
		acpCredBytes := credBytes
		if freshBytes, readErr := os.ReadFile(tokenFile); readErr == nil && len(freshBytes) > 0 {
			acpCredBytes = freshBytes
		}
		var wg sync.WaitGroup
		var creditsOut uint64
		var hasCredits bool
		var acpMeta *agyACPMetadata

		wg.Add(2)
		go func() {
			defer wg.Done()
			credCtx, credCancel := context.WithTimeout(ctx, agCLICreditsTimeout)
			credRes, credErr := runner(credCtx, binary, []string{"-p", "/credits", "--output-format", "json", "--print-timeout", "10s"}, tmpHome, extraEnv, removeEnv)
			credCancel()
			if credErr == nil && credRes.ExitCode == 0 {
				if credits, ok := parseAgyCLICreditsOutput(credRes.Stdout); ok {
					creditsOut, hasCredits = credits, true
				}
			}
		}()
		go func() {
			defer wg.Done()
			acpMeta = p.fetchACPMetadataViaCLI(ctx, binary, tmpHome, acpCredBytes, proxyEnv, removeEnv, acc.Identity)
		}()
		wg.Wait()

		if hasCredits {
			quota.Credits = append(quota.Credits, Credit{CreditType: "AI_CREDITS", Amount: strconv.FormatUint(creditsOut, 10)})
		}
		applyACPMetadataToQuota(quota, acpMeta)
	}
	return out, nil
}

func (p *Plugin) verifyAgyCLIVersionCached(ctx context.Context, runner agyCLIRunner, binary, tmpHome string, extraEnv, removeEnv []string) *agyCLIQuotaError {
	useCache := p.AgyRunner == nil
	var statSize, statModNano int64
	if useCache {
		if info, err := os.Stat(binary); err == nil {
			statSize = info.Size()
			statModNano = info.ModTime().UnixNano()
			p.agyVerMu.Lock()
			if p.agyVerChecked && p.agyVerBin == binary && p.agyVerSize == statSize && p.agyVerModNano == statModNano {
				cachedErr := p.agyVerErr
				p.agyVerMu.Unlock()
				return cachedErr
			}
			p.agyVerMu.Unlock()
		} else {
			useCache = false
		}
	}

	verCtx, verCancel := context.WithTimeout(ctx, agCLIVersionTimeout)
	verRes, verErr := runner(verCtx, binary, []string{"--version"}, tmpHome, extraEnv, removeEnv)
	verCancel()

	var resultErr *agyCLIQuotaError
	if verErr != nil || verRes.ExitCode != 0 {
		return &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_CLI_IO", Message: "探测 agy CLI 版本失败"}
	}
	if _, parsedVer, okVer := parseAgyCLIVersion(verRes.Stdout); !okVer || !isAgyCLIVersionCompatible(parsedVer) {
		resultErr = &agyCLIQuotaError{
			Code:    "ANTIGRAVITY_QUOTA_CLI_OUTDATED",
			Message: fmt.Sprintf("本机 agy CLI 版本过低（需 >= %d.%d.%d），请升级后再查额", agCLIMinMajor, agCLIMinMinor, agCLIMinPatch),
		}
	}
	if useCache {
		p.agyVerMu.Lock()
		p.agyVerBin = binary
		p.agyVerSize = statSize
		p.agyVerModNano = statModNano
		p.agyVerChecked = true
		p.agyVerErr = resultErr
		p.agyVerMu.Unlock()
	}
	return resultErr
}

func parseAgyCLIUsageOutput(stdout, stderr []byte, success bool) (*Quota, *agyCLIQuotaError) {
	var envelope struct {
		Status  string `json:"status"`
		Error   string `json:"error"`
		Command *struct {
			Name string `json:"name"`
			Data struct {
				Groups []struct {
					Buckets []struct {
						ID                string   `json:"id"`
						Window            string   `json:"window"`
						RemainingFraction *float64 `json:"remaining_fraction"`
						ResetTime         string   `json:"reset_time"`
						Disabled          bool     `json:"disabled"`
					} `json:"buckets"`
				} `json:"groups"`
			} `json:"data"`
		} `json:"command"`
	}
	if json.Unmarshal(stdout, &envelope) != nil || !success || !strings.EqualFold(envelope.Status, "SUCCESS") || envelope.Command == nil {
		combined := envelope.Error + "\n" + string(stdout) + "\n" + string(stderr)
		detail := extractSanitizedAgyStderr(envelope.Error, stdout, stderr)
		if specErr := classifyAgyCLISpecificError(combined); specErr != nil {
			specErr.Message = spi.NonEmptyOr(detail, specErr.Message)
			return nil, specErr
		}
		low := strings.ToLower(combined)
		switch {
		case strings.Contains(low, "auth required") || strings.Contains(low, "authentication required") || strings.Contains(low, "re-authenticate") || strings.Contains(low, "unauthenticated") || strings.Contains(low, "not authenticated") || strings.Contains(low, "you are not logged into antigravity") || strings.Contains(low, "please sign in"):
			return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_AUTH_REQUIRED", Message: spi.NonEmptyOr(detail, "agy CLI 提示需要重新认证，请重新授权")}
		default:
			return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_CLI_FAILED", Message: spi.NonEmptyOr(detail, "agy CLI 返回异常")}
		}
	}
	if strings.TrimPrefix(strings.TrimSpace(envelope.Command.Name), "/") != "usage" {
		return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_CLI_INVALID_RESPONSE", Message: "agy usage 响应格式不匹配"}
	}
	q := &Quota{UpdatedAt: time.Now().UnixMilli()}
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
			q.Buckets = append(q.Buckets, QuotaBucket{
				Key: canonicalKey, Group: groupKey, Period: period, Label: formatAGBucketLabel(groupKey, period),
				Percentage: int(frac * 100), RemainingFraction: &fracCopy,
				ResetAt: hostenv.ParseTimestampMs(resetRaw), ResetRaw: resetRaw, Exhausted: frac == 0,
			})
		}
	}
	if len(q.Buckets) == 0 {
		return nil, &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_CLI_INVALID_RESPONSE", Message: "agy usage 未返回有效配额桶"}
	}
	sort.Slice(q.Buckets, func(i, j int) bool { return agBucketOrder(q.Buckets[i].Key) < agBucketOrder(q.Buckets[j].Key) })
	return q, nil
}

func classifyAgyCLISpecificError(text string) *agyCLIQuotaError {
	low := strings.ToLower(text)
	switch {
	case strings.Contains(low, "invalid_grant"):
		return &agyCLIQuotaError{Code: "INVALID_GRANT", Message: "Google 授权已失效 (invalid_grant)，请重新授权"}
	case strings.Contains(low, "account_disabled") || strings.Contains(low, "account has been disabled"):
		return &agyCLIQuotaError{Code: "ACCOUNT_DISABLED", Message: "账号已被停用或受限 (ACCOUNT_DISABLED)，已熔断停刷"}
	case strings.Contains(low, "validation_required") || strings.Contains(low, "verify your account"):
		return &agyCLIQuotaError{Code: "VALIDATION_REQUIRED", Message: "Verify your account to continue."}
	case strings.Contains(low, "subscription_required") || strings.Contains(low, "subscription required"):
		return &agyCLIQuotaError{Code: "SUBSCRIPTION_REQUIRED", Message: "当前账号需要有效订阅才能使用 Antigravity"}
	case strings.Contains(low, agCLIRegionRejection):
		return &agyCLIQuotaError{Code: "ANTIGRAVITY_QUOTA_CLI_REGION_INELIGIBLE", Message: "当前出口地区不支持 Antigravity 服务"}
	default:
		return nil
	}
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

func sanitizeAgyDiagnosticText(raw string, extraSecrets ...string) string {
	s := raw
	for _, sec := range extraSecrets {
		if trimmed := strings.TrimSpace(sec); len(trimmed) >= 8 {
			s = strings.ReplaceAll(s, trimmed, "[REDACTED]")
		}
	}
	s = agTokenRedactRe.ReplaceAllString(s, "[REDACTED]")
	s = agProxyRedactRe.ReplaceAllString(s, "${1}***:***@")
	s = strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	if len(s) > 240 {
		s = s[:240] + "…"
	}
	return s
}

func extractSanitizedAgyStderr(envelopeErr string, stdout, stderr []byte) string {
	if s := sanitizeAgyDiagnosticText(envelopeErr); s != "" {
		return s
	}
	for _, src := range [][]byte{stderr, stdout} {
		var lastNonEmpty string
		for _, line := range strings.Split(string(src), "\n") {
			t := strings.TrimSpace(line)
			if t == "" {
				continue
			}
			lastNonEmpty = t
			up := strings.ToUpper(t)
			if strings.Contains(up, "AGY_ERROR:") || strings.HasPrefix(up, "ERROR:") || strings.Contains(up, " ERROR:") {
				return sanitizeAgyDiagnosticText(t)
			}
		}
		if lastNonEmpty != "" && !strings.HasPrefix(lastNonEmpty, "{") {
			return sanitizeAgyDiagnosticText(lastNonEmpty)
		}
	}
	return ""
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

func verifyAgyCLIProfileIdentity(profileDir, expectedEmail string) bool {
	buf, err := readTailBytes(filepath.Join(profileDir, "cli.log"), 512*1024)
	if err != nil || len(buf) == 0 {
		return false
	}
	lines := strings.Split(string(buf), "\n")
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
	for i := len(lines) - 1; i >= 0; i-- {
		if !strings.Contains(lines[i], "server_oauth.go:") {
			continue
		}
		_, tail, found := strings.Cut(lines[i], "applyAuthResult: email=")
		if !found {
			continue
		}
		if fields := strings.Fields(tail); len(fields) > 0 {
			cand := strings.ToLower(strings.Trim(fields[0], `",;`))
			if strings.Contains(cand, "@") {
				return cand == target
			}
		}
	}
	return false
}

type agRenewedToken struct {
	access, refresh, idToken string
	expirySec                int64
}

func readAgyCLIRenewedToken(tokenFile, oldAccess, oldRefresh, oldID string, oldExpiry int64) (agRenewedToken, bool) {
	raw, err := os.ReadFile(tokenFile)
	if err != nil {
		return agRenewedToken{}, false
	}
	var pl systemCredentialPayload
	if json.Unmarshal(raw, &pl) != nil {
		return agRenewedToken{}, false
	}
	acc, ref, idTok := strings.TrimSpace(pl.Token.AccessToken), strings.TrimSpace(pl.Token.RefreshToken), strings.TrimSpace(pl.IDToken)
	expSec := hostenv.ParseTimestampMs(pl.Token.Expiry) / 1000
	if acc == "" || ref == "" || expSec <= time.Now().Unix() {
		return agRenewedToken{}, false
	}
	if acc == oldAccess && ref == oldRefresh && idTok == oldID && expSec == oldExpiry {
		return agRenewedToken{}, false
	}
	return agRenewedToken{access: acc, refresh: ref, idToken: idTok, expirySec: expSec}, true
}
