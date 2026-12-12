package codex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/proxy"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/process"
)

const (
	WakeupEngineCLI = "cli"
	WakeupEngineAPI = "api"

	codexCLIVersionTimeout = 8 * time.Second
	codexCLIAccountTimeout = 75 * time.Second
)

var reCodexCLIVersion = regexp.MustCompile(`(\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?)`)

// CodexCLIRunnerFunc 抽象官方 Codex CLI 进程执行器，生产环境走 core/process.RunCaptured，单测可注入桩函数。
type CodexCLIRunnerFunc func(ctx context.Context, binary string, args []string, workDir string, extraEnv, removeEnv []string) (process.CaptureResult, error)

// CodexCLIStatus 描述本机官方 Codex CLI 探测状态与一键安装进度，供前端双引擎唤醒弹窗展示。
type CodexCLIStatus struct {
	Available     bool   `json:"available"`
	BinaryPath    string `json:"binaryPath,omitempty"`
	Version       string `json:"version,omitempty"`
	Source        string `json:"source,omitempty"`
	Message       string `json:"message,omitempty"`
	InstallDir    string `json:"installDir,omitempty"`
	Installing    bool   `json:"installing,omitempty"`
	InstallPhase  string `json:"installPhase,omitempty"`
	TargetVersion string `json:"targetVersion,omitempty"`
	ReceivedBytes int64  `json:"receivedBytes,omitempty"`
	TotalBytes    int64  `json:"totalBytes,omitempty"`
	InstallError  string `json:"installError,omitempty"`
}

func defaultCodexCLIRunner(ctx context.Context, binary string, args []string, workDir string, extraEnv, removeEnv []string) (process.CaptureResult, error) {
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
		Name:           "codex-cli",
		Executable:     execBin,
		Args:           execArgs,
		WorkDir:        workDir,
		ExtraEnv:       extraEnv,
		RemoveEnvKeys:  removeEnv,
		MaxOutputBytes: 512 * 1024,
	})
}

func (p *Plugin) getCodexCLIRunner() CodexCLIRunnerFunc {
	if p.CodexCLIRunner != nil {
		return p.CodexCLIRunner
	}
	return defaultCodexCLIRunner
}

// DetectCodexCLI 探测本机可用的官方 Codex CLI（优先原生二进制，其次 npm/PATH 入口，并通过 --version 验真）。
func (p *Plugin) DetectCodexCLI(ctx context.Context) CodexCLIStatus {
	type candidate struct {
		path   string
		source string
	}
	var cands []candidate
	seen := make(map[string]struct{})
	add := func(raw, source string) {
		clean := strings.TrimSpace(raw)
		if clean == "" {
			return
		}
		key := strings.ToLower(filepath.Clean(clean))
		if _, dup := seen[key]; dup {
			return
		}
		if !hostenv.FileExistsRegular(clean) {
			return
		}
		seen[key] = struct{}{}
		cands = append(cands, candidate{path: clean, source: source})
	}

	if ov := strings.TrimSpace(p.CodexCLIBinaryOverride); ov != "" {
		if p.CodexCLIRunner != nil || p.DegradeCLIRunner != nil {
			// 测试注入桩路径无需强要求磁盘文件真实存在
			seen[strings.ToLower(ov)] = struct{}{}
			cands = append(cands, candidate{path: ov, source: "override"})
		} else {
			add(ov, "override")
		}
	}
	// 优先检测 Mote 托管安装的官方 Codex CLI
	if mp := p.managedCodexCLIPath(); mp != "" {
		add(mp, "mote_managed")
	}

	isolated := p.svc.Host != nil && p.svc.Host.IsolatedHost()
	if !isolated {
		if runtime.GOOS == "windows" {
			appData := ""
			localApp := ""
			homeDir := ""
			if p.svc.Host != nil {
				appData = p.svc.Host.AppDataDir()
				localApp = p.svc.Host.LocalAppDir()
				homeDir = p.svc.Host.HomeDir()
			}
			// 优先直连 @openai/codex 原生 Rust 二进制，避开 cmd.exe 包装壳
			if appData != "" {
				if runtime.GOARCH == "arm64" {
					add(filepath.Join(appData, "npm", "node_modules", "@openai", "codex", "node_modules", "@openai", "codex-win32-arm64", "vendor", "aarch64-pc-windows-msvc", "bin", "codex.exe"), "npm_native")
				}
				add(filepath.Join(appData, "npm", "node_modules", "@openai", "codex", "node_modules", "@openai", "codex-win32-x64", "vendor", "x86_64-pc-windows-msvc", "bin", "codex.exe"), "npm_native")
				add(filepath.Join(appData, "npm", "codex.exe"), "npm")
				add(filepath.Join(appData, "npm", "codex.cmd"), "npm")
			}
			if localApp != "" {
				add(filepath.Join(localApp, "pnpm", "codex.exe"), "pnpm")
				add(filepath.Join(localApp, "pnpm", "codex.cmd"), "pnpm")
			}
			if homeDir != "" {
				add(filepath.Join(homeDir, ".cargo", "bin", "codex.exe"), "cargo")
				add(filepath.Join(homeDir, "scoop", "shims", "codex.exe"), "scoop")
				add(filepath.Join(homeDir, ".local", "bin", "codex.exe"), "local_bin")
			}
		} else if p.svc.Host != nil {
			for _, dir := range hostenv.ResolveUnixCLICandidateDirs(p.svc.Host.HomeDir(), p.svc.Host.IsolatedHost()) {
				src := "unix_path"
				switch {
				case strings.Contains(dir, "homebrew"):
					src = "homebrew"
				case strings.Contains(dir, ".cargo"):
					src = "cargo"
				case strings.Contains(dir, ".local"):
					src = "local_bin"
				case strings.Contains(dir, ".npm-global"):
					src = "npm"
				case strings.Contains(dir, ".volta"):
					src = "volta"
				case strings.Contains(dir, ".bun"):
					src = "bun"
				}
				add(filepath.Join(dir, "codex"), src)
			}
		}

		// 扫描 PATH 环境变量（纯路径遍历，不绕过 core/process 调用 os/exec.LookPath）
		for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
			dir = strings.TrimSpace(dir)
			if dir == "" {
				continue
			}
			if runtime.GOOS == "windows" {
				add(filepath.Join(dir, "codex.exe"), "path")
				add(filepath.Join(dir, "codex.cmd"), "path")
			} else {
				add(filepath.Join(dir, "codex"), "path")
			}
		}
	}

	if len(cands) == 0 {
		return CodexCLIStatus{
			Available: false,
			Message:   "未检测到本机官方 Codex CLI，请先执行 npm install -g @openai/codex 安装，或切换为「API 直连」备选模式",
		}
	}

	runner := p.getCodexCLIRunner()
	if p.CodexCLIRunner == nil && p.DegradeCLIRunner != nil {
		runner = func(c context.Context, binary string, args []string, workDir string, extraEnv, removeEnv []string) (process.CaptureResult, error) {
			return p.DegradeCLIRunner(c, binary, args, workDir, nil, extraEnv, removeEnv)
		}
	}
	var lastErr string
	for _, cand := range cands {
		verCtx, cancel := context.WithTimeout(ctx, codexCLIVersionTimeout)
		res, err := runner(verCtx, cand.path, []string{"--version"}, "", []string{"NO_COLOR=1"}, nil)
		cancel()
		combined := strings.TrimSpace(string(res.Stdout) + "\n" + string(res.Stderr))
		if err != nil || res.ExitCode != 0 {
			lastErr = fmt.Sprintf("%s 探测失败", filepath.Base(cand.path))
			continue
		}
		ver := ""
		if m := reCodexCLIVersion.FindStringSubmatch(combined); len(m) >= 2 {
			ver = m[1]
		}
		return CodexCLIStatus{
			Available:  true,
			BinaryPath: cand.path,
			Version:    ver,
			Source:     cand.source,
			Message:    "官方 Codex CLI 已就绪",
		}
	}

	msg := "已发现 Codex CLI 候选路径，但无法正常运行 --version"
	if lastErr != "" {
		msg += "（" + lastErr + "）"
	}
	return CodexCLIStatus{Available: false, Message: msg}
}

func (p *Plugin) wakeupManagedHomeDir(accountID string) (string, bool, error) {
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
		dir := filepath.Join(p.svc.Host.Paths().DataDir, "codex_wakeup_homes", safeID)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", false, fmt.Errorf("创建隔离 CODEX_HOME 失败: %w", err)
		}
		return dir, false, nil
	}
	tmp, err := os.MkdirTemp("", "mote-codex-wakeup-"+safeID+"-*")
	if err != nil {
		return "", false, fmt.Errorf("创建临时 CODEX_HOME 失败: %w", err)
	}
	return tmp, true, nil
}

func (p *Plugin) wakeupSingleAccountCLI(
	ctx context.Context,
	cli CodexCLIStatus,
	acc spi.StoredAccount,
	model, effort, prompt string,
	refreshAfter bool,
) WakeupAccountResult {
	startedAt := time.Now()
	pl := decodePayload(acc)
	rec := WakeupAccountResult{
		AccountID:       acc.ID,
		Email:           spi.NonEmptyOr(acc.Identity, acc.DisplayName),
		WorkspaceName:   pl.AccountName,
		Engine:          WakeupEngineCLI,
		Model:           model,
		ReasoningEffort: effort,
	}
	finish := func(errMsg string) WakeupAccountResult {
		rec.DurationMs = time.Since(startedAt).Milliseconds()
		if errMsg != "" {
			rec.Error = logging.RedactSecrets(errMsg)
		}
		return rec
	}

	if pl.AuthMode == "apikey" {
		return finish("Codex CLI 唤醒仅支持 OAuth 账号（API Key 账号不支持）")
	}
	if acc.RequiresReauth || acc.Status == "disabled" || acc.Status == "banned" || pl.DeviceRestricted || pl.TokenRevoked {
		return finish("账号当前状态不可唤醒，请先检查或重新授权")
	}
	if !cli.Available || strings.TrimSpace(cli.BinaryPath) == "" {
		return finish(spi.NonEmptyOr(cli.Message, "未检测到本机官方 Codex CLI"))
	}
	if synced, changed := p.syncAccountFromLocalAuthority(ctx, acc); changed {
		acc = synced
		pl = decodePayload(acc)
	}

	creds := p.openCredentials(acc)
	if strings.TrimSpace(creds.AccessToken) == "" && strings.TrimSpace(creds.RefreshToken) == "" {
		return finish("账号缺少有效 OAuth 凭据，请先重新授权")
	}
	authPayload, err := buildAuthPayload(pl, creds)
	if err != nil {
		return finish("构建隔离 auth.json 失败: " + err.Error())
	}

	if _, busy := p.wakeupHomes.LoadOrStore(acc.ID, struct{}{}); busy {
		return finish("该账号正在执行 CLI 唤醒")
	}
	defer p.wakeupHomes.Delete(acc.ID)
	managedHome, cleanupHome, err := p.wakeupManagedHomeDir(acc.ID)
	if err != nil {
		return finish(err.Error())
	}
	if cleanupHome {
		defer os.RemoveAll(managedHome)
	}

	workspaceDir := filepath.Join(managedHome, "workspace")
	if err = os.MkdirAll(workspaceDir, 0o700); err != nil {
		return finish("创建唤醒沙盒工作目录失败: " + err.Error())
	}
	authPath := filepath.Join(managedHome, "auth.json")
	merged := mergeAuthJSON(authPath, authPayload)
	enc, _ := json.MarshalIndent(merged, "", "  ")
	if err = persistence.AtomicWriteFile(authPath, append(enc, '\n'), 0o600); err != nil {
		return finish("写入隔离 auth.json 失败: " + err.Error())
	}

	lastMsgPath := filepath.Join(managedHome, "last_message.txt")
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

	// 严格走账号级独立代理 + Fail-Closed 门禁，必要时拉起纯 Go 本地回环代理桥（不向子进程泄露明文代理账密）
	if p.svc.Proxy != nil {
		proxySpec := p.svc.Proxy.ResolveEffectiveForAccount(PlatformID, acc.ID)
		if proxySpec.FailClosed && proxySpec.Mode == spi.ProxyModeProfile && proxySpec.Host == "" {
			return finish("已开启 Fail-Closed 但绑定代理档案不存在")
		}
		bridgeURL := ""
		if proxySpec.NeedsLocalBridge() {
			br, brErr := proxy.StartLocalProxyBridge(proxySpec)
			if brErr != nil {
				return finish("启动本地代理桥失败: " + brErr.Error())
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
		"--skip-git-repo-check",
		"--color", "never",
		"--output-last-message", lastMsgPath,
		"-C", workspaceDir,
	}
	if model != "" {
		args = append(args, "-c", fmt.Sprintf(`model=%q`, model))
	}
	if effort != "" {
		args = append(args, "-c", fmt.Sprintf(`model_reasoning_effort=%q`, effort))
	}
	args = append(args, prompt)

	runRes, runErr := p.getCodexCLIRunner()(ctx, cli.BinaryPath, args, workspaceDir, extraEnv, removeEnv)

	// 执行完成后立刻尝试从隔离 CODEX_HOME 回采官方 CLI 可能轮换的新 Token，防 refresh_token_reused
	_ = p.ReconcileInstanceWriteback(ctx, managedHome, acc)

	if errors.Is(runErr, context.Canceled) {
		return finish("已取消唤醒")
	}
	if errors.Is(runErr, context.DeadlineExceeded) {
		return finish("官方 Codex CLI 唤醒超时")
	}

	lastMsg := ""
	if raw, rErr := os.ReadFile(lastMsgPath); rErr == nil {
		lastMsg = strings.TrimSpace(string(raw))
	}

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
			return finish(codexDeviceLimitMsg)
		}
		detail := summarizeCLIError(runRes.Stderr, runRes.Stdout, runErr, runRes.ExitCode)
		return finish("Codex CLI 唤醒失败: " + detail)
	}

	reply := lastMsg
	if reply == "" {
		reply = strings.TrimSpace(string(runRes.Stdout))
	}
	if reply == "" {
		reply = "Codex CLI 已完成唤醒"
	}
	rec.Success = true
	rec.Reply = truncateWakeupReply(reply, 240)

	if refreshAfter {
		refreshCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		var refreshErr error
		if p.svc.Events != nil {
			refreshErr = p.svc.Events.TriggerRefreshAccount(refreshCtx, PlatformID, acc.ID, true)
		} else {
			_, refreshErr = p.RefreshAccount(refreshCtx, acc, true)
		}
		cancel()
		if refreshErr != nil {
			rec.QuotaRefreshError = logging.RedactSecrets(refreshErr.Error())
		}
	}
	return finish("")
}

func summarizeCLIError(stderr, stdout []byte, runErr error, exitCode int) string {
	for _, raw := range [][]byte{stderr, stdout} {
		lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
		for i := len(lines) - 1; i >= 0; i-- {
			line := strings.TrimSpace(lines[i])
			if line != "" {
				return truncateWakeupReply(line, 240)
			}
		}
	}
	if runErr != nil {
		return truncateWakeupReply(runErr.Error(), 240)
	}
	return fmt.Sprintf("退出码 %d", exitCode)
}
