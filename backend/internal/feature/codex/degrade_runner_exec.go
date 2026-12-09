package codex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/proxy"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/process"
)

// 对齐 Cockpit PELICAN_DELIVERY_INSTRUCTIONS：禁止外部工具与搜索，HTML/SVG 直出独立完整文档，其他题型直答格式要求。
const codexDegradeDeliveryInstructions = "Follow the output format requested by the user. For HTML or SVG creation tasks, return a complete standalone HTML document without Markdown fences or external dependencies. For other tasks, answer directly in the requested format; do not wrap plain text or JSON in HTML. Do not use external tools or search."

// DegradeCLIRunnerFunc 抽象只读沙盒模式下调用官方 Codex CLI（支持 Stdin 输入长提示词）。
type DegradeCLIRunnerFunc func(ctx context.Context, binary string, args []string, workDir string, stdin []byte, extraEnv, removeEnv []string) (process.CaptureResult, error)

// DegradeCLICapabilities 描述已安装的 Codex CLI 支持的可选安全与遥测参数。
type DegradeCLICapabilities struct {
	Ephemeral        bool
	IgnoreUserConfig bool
	IgnoreRules      bool
	JSON             bool
}

func defaultDegradeCLIRunner(ctx context.Context, binary string, args []string, workDir string, stdin []byte, extraEnv, removeEnv []string) (process.CaptureResult, error) {
	execBin := binary
	execArgs := args
	if runtime.GOOS == "windows" {
		low := strings.ToLower(binary)
		if strings.HasSuffix(low, ".cmd") || strings.HasSuffix(low, ".bat") {
			comspec := strings.TrimSpace(os.Getenv("COMSPEC"))
			if comspec == "" {
				comspec = "cmd.exe"
			}
			execBin = comspec
			execArgs = append([]string{"/d", "/c", binary}, args...)
		}
	}
	return process.RunCaptured(ctx, process.CaptureOptions{
		Name:           "codex-degrade-cli",
		Executable:     execBin,
		Args:           execArgs,
		WorkDir:        workDir,
		ExtraEnv:       extraEnv,
		RemoveEnvKeys:  removeEnv,
		Stdin:          stdin,
		MaxOutputBytes: MaxDegradeArtifactBytes,
		IdleTimeout:    codexDegradeCLIIdleTimeout,
	})
}

func (p *Plugin) getDegradeCLIRunner() DegradeCLIRunnerFunc {
	if p.DegradeCLIRunner != nil {
		return p.DegradeCLIRunner
	}
	return defaultDegradeCLIRunner
}

func (p *Plugin) probeDegradeCLICapabilities(ctx context.Context, binary string) DegradeCLICapabilities {
	if p.DegradeCLICapsOverride != nil {
		return *p.DegradeCLICapsOverride
	}
	if p.DegradeCLIRunner != nil {
		return DegradeCLICapabilities{
			Ephemeral:        true,
			IgnoreUserConfig: true,
			IgnoreRules:      true,
			JSON:             true,
		}
	}

	p.degradeCapsMu.Lock()
	if p.degradeCapsCache != nil {
		if cached, ok := p.degradeCapsCache[binary]; ok {
			p.degradeCapsMu.Unlock()
			return cached
		}
	}
	p.degradeCapsMu.Unlock()

	helpCtx, cancel := context.WithTimeout(ctx, codexCLIVersionTimeout)
	defer cancel()
	res, err := defaultDegradeCLIRunner(helpCtx, binary, []string{"exec", "--help"}, "", nil, []string{"NO_COLOR=1"}, nil)
	caps := DegradeCLICapabilities{}
	if err == nil && res.ExitCode == 0 {
		txt := string(res.Stdout) + "\n" + string(res.Stderr)
		caps.Ephemeral = strings.Contains(txt, "--ephemeral")
		caps.IgnoreUserConfig = strings.Contains(txt, "--ignore-user-config")
		caps.IgnoreRules = strings.Contains(txt, "--ignore-rules")
		caps.JSON = strings.Contains(txt, "--json")
	}

	p.degradeCapsMu.Lock()
	if p.degradeCapsCache == nil {
		p.degradeCapsCache = make(map[string]DegradeCLICapabilities)
	}
	p.degradeCapsCache[binary] = caps
	p.degradeCapsMu.Unlock()
	return caps
}

func (p *Plugin) degradeManagedHomeDir(accountID string) (string, bool, error) {
	safeID := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, strings.TrimSpace(accountID))
	if safeID == "" {
		safeID = "acc"
	}
	if p.svc.Host != nil && strings.TrimSpace(p.svc.Host.Paths().DataDir) != "" {
		dir := filepath.Join(p.svc.Host.Paths().DataDir, "codex_degrade_homes", safeID)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", false, fmt.Errorf("创建隔离检测目录失败: %w", err)
		}
		return dir, false, nil
	}
	tmp, err := os.MkdirTemp("", "mote-codex-degrade-"+safeID+"-*")
	if err != nil {
		return "", false, fmt.Errorf("创建临时检测目录失败: %w", err)
	}
	return tmp, true, nil
}

type degradeCLISingleRun struct {
	Reply         string
	ResponseModel string
	Usage         *DegradeTokenUsage
	DeviceLimited bool
	Error         string
}

func (p *Plugin) runDegradeCLISinglePrompt(
	ctx context.Context,
	cli CodexCLIStatus,
	caps DegradeCLICapabilities,
	acc spi.StoredAccount,
	model, effort, prompt string,
) degradeCLISingleRun {
	if p.svc.Host != nil {
		lk := p.svc.Host.LockForAccount(PlatformID, acc.ID)
		lk.Lock()
		defer lk.Unlock()
	}

	if synced, changed := p.syncAccountFromLocalAuthority(ctx, acc); changed {
		acc = synced
	}
	pl := decodePayload(acc)
	if pl.AuthMode == "apikey" {
		return degradeCLISingleRun{Error: "降智检测仅支持 OAuth 账号（API Key 账号不参与）"}
	}
	if acc.RequiresReauth || acc.Status == "disabled" || acc.Status == "banned" || pl.DeviceRestricted || pl.TokenRevoked {
		return degradeCLISingleRun{Error: "账号当前状态不可检测，请先检查或重新授权"}
	}

	creds := p.openCredentials(acc)
	if strings.TrimSpace(creds.AccessToken) == "" && strings.TrimSpace(creds.RefreshToken) == "" {
		return degradeCLISingleRun{Error: "账号缺少有效 OAuth 凭据，请先重新授权"}
	}
	authPayload, err := buildAuthPayload(pl, creds)
	if err != nil {
		return degradeCLISingleRun{Error: redactDegradeError(creds, "构建隔离 auth.json 失败: "+err.Error())}
	}

	managedHome, cleanupHome, err := p.degradeManagedHomeDir(acc.ID)
	if err != nil {
		return degradeCLISingleRun{Error: redactDegradeError(creds, err.Error())}
	}
	if cleanupHome {
		defer os.RemoveAll(managedHome)
	}

	workspaceDir := filepath.Join(managedHome, "workspace")
	if err = os.MkdirAll(workspaceDir, 0o700); err != nil {
		return degradeCLISingleRun{Error: redactDegradeError(creds, "创建只读沙盒工作区失败: "+err.Error())}
	}
	authPath := filepath.Join(managedHome, "auth.json")
	merged := mergeAuthJSON(authPath, authPayload)
	enc, _ := json.MarshalIndent(merged, "", "  ")
	if err = persistence.AtomicWriteFile(authPath, append(enc, '\n'), 0o600); err != nil {
		return degradeCLISingleRun{Error: redactDegradeError(creds, "写入隔离 auth.json 失败: "+err.Error())}
	}

	lastMsgPath := filepath.Join(managedHome, "last_degrade_message.txt")
	_ = os.Remove(lastMsgPath)
	defer os.Remove(lastMsgPath)

	extraEnv := []string{
		"CODEX_HOME=" + managedHome,
		"NO_COLOR=1",
	}
	removeEnv := []string{
		"OPENAI_API_KEY",
		"OPENAI_BASE_URL",
		"OPENAI_ORG_ID",
		"OPENAI_PROJECT_ID",
	}

	if p.svc.Proxy != nil {
		proxySpec := p.svc.Proxy.ResolveEffectiveForAccount(PlatformID, acc.ID)
		if proxySpec.FailClosed && proxySpec.Mode == spi.ProxyModeProfile && proxySpec.Host == "" {
			return degradeCLISingleRun{Error: "已开启 Fail-Closed 但绑定代理档案不存在"}
		}
		bridgeURL := ""
		if proxySpec.NeedsLocalBridge() {
			br, brErr := proxy.StartLocalProxyBridge(proxySpec)
			if brErr != nil {
				return degradeCLISingleRun{Error: redactDegradeError(creds, "启动本地代理桥失败: "+brErr.Error())}
			}
			defer br.Close()
			bridgeURL = br.ProxyURL()
		}
		_, proxyEnv, proxyRemoveEnv := proxy.BuildLaunchArtifacts(proxySpec, bridgeURL)
		extraEnv = append(extraEnv, proxyEnv...)
		removeEnv = append(removeEnv, proxyRemoveEnv...)
	}

	args := []string{
		"exec",
		"--sandbox", "read-only",
		"--skip-git-repo-check",
		"--color", "never",
		"--output-last-message", lastMsgPath,
		"-C", workspaceDir,
	}
	if caps.Ephemeral {
		args = append(args, "--ephemeral")
	}
	if caps.IgnoreUserConfig {
		args = append(args, "--ignore-user-config")
	}
	if caps.IgnoreRules {
		args = append(args, "--ignore-rules")
	}
	if caps.JSON {
		args = append(args, "--json")
	}
	args = append(args, "-c", `web_search="disabled"`)
	args = append(args, "-c", fmt.Sprintf(`developer_instructions=%q`, codexDegradeDeliveryInstructions))
	if model != "" {
		args = append(args, "-c", fmt.Sprintf(`model=%q`, model))
	}
	if effort != "" {
		args = append(args, "-c", fmt.Sprintf(`model_reasoning_effort=%q`, effort))
	}
	// 通过 stdin 传递提示词，彻底规避 Windows CreateProcess 命令行长度限制及进程列表泄露。
	args = append(args, "-")

	runRes, runErr := p.getDegradeCLIRunner()(ctx, cli.BinaryPath, args, workspaceDir, []byte(prompt), extraEnv, removeEnv)

	// 立即从隔离 CODEX_HOME 回采可能轮换的新 Token，防 refresh_token_reused；超时/取消后改用独立短上下文完成回采。
	reconcileCtx := ctx
	if reconcileCtx.Err() != nil {
		var cancelReconcile context.CancelFunc
		reconcileCtx, cancelReconcile = context.WithTimeout(p.backgroundContext(), 5*time.Second)
		defer cancelReconcile()
	}
	_ = p.ReconcileInstanceWriteback(reconcileCtx, managedHome, acc)

	if errors.Is(runErr, context.Canceled) {
		return degradeCLISingleRun{Error: "已取消检测"}
	}
	if errors.Is(runErr, context.DeadlineExceeded) || errors.Is(runErr, process.ErrIdleTimeout) {
		combined := strings.TrimSpace(string(runRes.Stderr) + "\n" + string(runRes.Stdout))
		if isDeviceLimitMessage([]byte(combined)) {
			pl.DeviceRestricted = true
			pl.DeviceRestrictedReason = codexDeviceLimitMsg
			if p.svc.Store != nil {
				_, _ = p.svc.Store.ApplyAccountMutation(reconcileCtx, acc.ID, spi.AccountMutation{
					Payload:    hostenv.MustMarshalJSON(pl),
					QuotaError: hostenv.StrPtr(codexDeviceLimitMsg),
				})
			}
			return degradeCLISingleRun{DeviceLimited: true, Error: codexDeviceLimitMsg}
		}
		summary := summarizeDegradeCLITimeout(runRes.Stdout, runRes.Stderr, errors.Is(runErr, process.ErrIdleTimeout))
		return degradeCLISingleRun{Error: redactDegradeError(creds, summary)}
	}

	lastMsg := ""
	if raw, rErr := os.ReadFile(lastMsgPath); rErr == nil {
		lastMsg = strings.TrimSpace(string(raw))
	}
	jsonReply, respModel, usage := parseDegradeCLIJSONL(runRes.Stdout)

	if runErr != nil || runRes.ExitCode != 0 {
		combined := strings.TrimSpace(string(runRes.Stderr) + "\n" + string(runRes.Stdout))
		if isDeviceLimitMessage([]byte(combined)) {
			pl.DeviceRestricted = true
			pl.DeviceRestrictedReason = codexDeviceLimitMsg
			if p.svc.Store != nil {
				_, _ = p.svc.Store.ApplyAccountMutation(ctx, acc.ID, spi.AccountMutation{
					Payload:    hostenv.MustMarshalJSON(pl),
					QuotaError: hostenv.StrPtr(codexDeviceLimitMsg),
				})
			}
			return degradeCLISingleRun{DeviceLimited: true, Error: codexDeviceLimitMsg}
		}
		detail := summarizeCLIError(runRes.Stderr, runRes.Stdout, runErr, runRes.ExitCode)
		return degradeCLISingleRun{Error: redactDegradeError(creds, "Codex CLI 执行失败: "+detail)}
	}

	reply := lastMsg
	if reply == "" {
		reply = jsonReply
	}
	if reply == "" && !caps.JSON {
		reply = strings.TrimSpace(string(runRes.Stdout))
	}
	if reply == "" {
		return degradeCLISingleRun{
			ResponseModel: respModel,
			Usage:         usage,
			Error:         "官方 Codex CLI 未返回有效正文",
		}
	}
	return degradeCLISingleRun{
		Reply:         reply,
		ResponseModel: respModel,
		Usage:         usage,
	}
}

func decodeAccountQuota(acc spi.StoredAccount) *Quota {
	if len(acc.Quota) == 0 || string(acc.Quota) == "null" {
		return nil
	}
	var q Quota
	if json.Unmarshal(acc.Quota, &q) != nil {
		return nil
	}
	return &q
}

func (p *Plugin) snapshotItemQuotaAfterRun(ctx context.Context, acc spi.StoredAccount, before *Quota) *DegradeQuotaSnapshot {
	refreshCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if p.svc.Events != nil {
		_ = p.svc.Events.TriggerRefreshAccount(refreshCtx, PlatformID, acc.ID, true)
	} else {
		_, _ = p.RefreshAccount(refreshCtx, acc, true)
	}
	if p.svc.Store == nil {
		return buildDegradeQuotaSnapshot(before, nil)
	}
	latest, ok, err := p.svc.Store.GetAccount(ctx, acc.ID)
	if err != nil || !ok {
		return buildDegradeQuotaSnapshot(before, nil)
	}
	return buildDegradeQuotaSnapshot(before, decodeAccountQuota(latest))
}
