package codex

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"mote/backend/internal/ai/spi"
	netutil "mote/backend/internal/core/http"
)

const (
	codexNpmRegistryBaseURL    = "https://registry.npmjs.org"
	codexGitHubLatestAPIURL    = "https://api.github.com/repos/openai/codex/releases/latest"
	codexInstallTotalTimeout   = 15 * time.Minute
	codexDownloadIdleTimeout   = 45 * time.Second
	codexDownloadMaxRetries    = 3
	codexMetaMaxBytes          = 512 * 1024
	codexProgressReportStep    = 128 * 1024
	codexPublishRenameAttempts = 10
)

var codexAllowedInstallHosts = []string{
	"registry.npmjs.org",
	"api.github.com",
	"github.com",
	"objects.githubusercontent.com",
	"release-assets.githubusercontent.com",
}

type codexCLIInstallJob struct {
	status CodexCLIStatus
	cancel context.CancelFunc
}

type codexCLIReleaseAsset struct {
	Version    string
	URL        string
	SHA512Hex  string
	SHA1Hex    string
	SourceName string
}

func isCodexInstallBusyPhase(phase string) bool {
	return phase == "checking" || phase == "downloading" || phase == "verifying" || phase == "installing"
}

func (p *Plugin) managedCodexCLIPath() string {
	if p.svc.Host == nil || strings.TrimSpace(p.svc.Host.Paths().DataDir) == "" {
		return ""
	}
	name := "codex"
	if runtime.GOOS == "windows" {
		name = "codex.exe"
	}
	return filepath.Join(p.svc.Host.Paths().DataDir, "tools", "codex", name)
}

func codexNpmPlatformSuffix() string {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "windows/amd64":
		return "win32-x64"
	case "windows/arm64":
		return "win32-arm64"
	case "darwin/arm64":
		return "darwin-arm64"
	case "darwin/amd64":
		return "darwin-x64"
	case "linux/amd64":
		return "linux-x64"
	case "linux/arm64":
		return "linux-arm64"
	default:
		return ""
	}
}

func codexGitHubAssetName() string {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "windows/amd64":
		return "codex-x86_64-pc-windows-msvc.exe.tar.gz"
	case "windows/arm64":
		return "codex-aarch64-pc-windows-msvc.exe.tar.gz"
	case "darwin/arm64":
		return "codex-aarch64-apple-darwin.tar.gz"
	case "darwin/amd64":
		return "codex-x86_64-apple-darwin.tar.gz"
	case "linux/amd64":
		return "codex-x86_64-unknown-linux-musl.tar.gz"
	case "linux/arm64":
		return "codex-aarch64-unknown-linux-musl.tar.gz"
	default:
		return ""
	}
}

// GetCLIStatus 返回当前官方 Codex CLI 可用状态及后台安装进度快照。
func (p *Plugin) GetCLIStatus(ctx context.Context) CodexCLIStatus {
	p.cliInstallMu.Lock()
	if p.cliInstallJob != nil && isCodexInstallBusyPhase(p.cliInstallJob.status.InstallPhase) {
		cp := p.cliInstallJob.status
		p.cliInstallMu.Unlock()
		return cp
	}
	p.cliInstallMu.Unlock()

	base := p.DetectCodexCLI(ctx)
	if mp := p.managedCodexCLIPath(); mp != "" {
		base.InstallDir = filepath.Dir(mp)
	}
	if base.Available {
		base.InstallPhase = "installed"
		return base
	}
	base.InstallPhase = "idle"

	p.cliInstallMu.Lock()
	if p.cliInstallJob != nil {
		if isCodexInstallBusyPhase(p.cliInstallJob.status.InstallPhase) {
			cp := p.cliInstallJob.status
			p.cliInstallMu.Unlock()
			return cp
		}
		if p.cliInstallJob.status.InstallPhase == "failed" || p.cliInstallJob.status.InstallPhase == "cancelled" {
			base.InstallPhase = p.cliInstallJob.status.InstallPhase
			base.InstallError = p.cliInstallJob.status.InstallError
			base.TargetVersion = p.cliInstallJob.status.TargetVersion
		}
	}
	p.cliInstallMu.Unlock()
	return base
}

// StartCLIInstall 启动官方 Codex CLI 一键下载安装（直连 npm 官方源，失败自动回退 GitHub Releases，无需本机 Node/npm）。
func (p *Plugin) StartCLIInstall() (CodexCLIStatus, error) {
	if codexNpmPlatformSuffix() == "" {
		return CodexCLIStatus{}, errors.New("当前操作系统/架构暂不支持自动安装 Codex CLI")
	}
	targetPath := p.managedCodexCLIPath()
	if targetPath == "" {
		return CodexCLIStatus{}, errors.New("Mote 数据目录不可用，无法确定 Codex CLI 安装路径")
	}

	p.cliInstallMu.Lock()
	if p.cliInstallJob != nil && isCodexInstallBusyPhase(p.cliInstallJob.status.InstallPhase) {
		cp := p.cliInstallJob.status
		p.cliInstallMu.Unlock()
		return cp, nil
	}
	bgCtx := context.Background()
	if p.svc.Events != nil && p.svc.Events.BackgroundContext() != nil {
		bgCtx = p.svc.Events.BackgroundContext()
	}
	jobCtx, cancel := context.WithTimeout(bgCtx, codexInstallTotalTimeout)
	initial := CodexCLIStatus{
		Available:    false,
		InstallDir:   filepath.Dir(targetPath),
		Installing:   true,
		InstallPhase: "checking",
		Message:      "正在查询官方 Codex CLI 最新版本...",
	}
	job := &codexCLIInstallJob{status: initial, cancel: cancel}
	p.cliInstallJob = job
	p.cliInstallMu.Unlock()

	if p.svc.Events != nil && p.svc.Events.BackgroundWG() != nil {
		p.svc.Events.BackgroundWG().Add(1)
	}
	go func() {
		if p.svc.Events != nil && p.svc.Events.BackgroundWG() != nil {
			defer p.svc.Events.BackgroundWG().Done()
		}
		defer cancel()
		p.runCodexCLIInstallJob(jobCtx, job, targetPath)
	}()
	return initial, nil
}

// CancelCLIInstall 中止正在进行的官方 Codex CLI 下载安装任务。
func (p *Plugin) CancelCLIInstall(ctx context.Context) CodexCLIStatus {
	p.cliInstallMu.Lock()
	var cancelFn context.CancelFunc
	if p.cliInstallJob != nil && isCodexInstallBusyPhase(p.cliInstallJob.status.InstallPhase) {
		cancelFn = p.cliInstallJob.cancel
	}
	p.cliInstallMu.Unlock()
	if cancelFn != nil {
		cancelFn()
	}
	return p.GetCLIStatus(ctx)
}

func (p *Plugin) updateCLIInstallJob(job *codexCLIInstallJob, mutate func(s *CodexCLIStatus)) {
	p.cliInstallMu.Lock()
	var snap *CodexCLIStatus
	if p.cliInstallJob == job {
		mutate(&p.cliInstallJob.status)
		cp := p.cliInstallJob.status
		snap = &cp
	}
	p.cliInstallMu.Unlock()
	if snap != nil && p.svc.Events != nil {
		status, done := "running", 10
		switch snap.InstallPhase {
		case "downloading":
			if snap.TotalBytes > 0 {
				pct := int(snap.ReceivedBytes * 80 / snap.TotalBytes)
				if pct < 10 {
					pct = 10
				}
				if pct > 90 {
					pct = 90
				}
				done = pct
			} else {
				done = 30
			}
		case "verifying":
			done = 92
		case "installing":
			done = 96
		case "installed":
			status, done = "completed", 100
		case "failed", "cancelled":
			status = "failed"
		}
		p.svc.Events.BroadcastProgress(spi.ProgressEvent{
			TaskID:   "codex_cli_install",
			Kind:     "install_codex_cli",
			Platform: PlatformID,
			Status:   status,
			Done:     done,
			Total:    100,
			Label:    snap.TargetVersion,
			Message:  spi.NonEmptyOr(snap.InstallError, snap.Message),
		})
	}
}

func (p *Plugin) runCodexCLIInstallJob(ctx context.Context, job *codexCLIInstallJob, targetPath string) {
	ver, errMsg, cancelled := p.executeCodexCLIInstall(ctx, job, targetPath)
	if errMsg == "" && !cancelled {
		p.updateCLIInstallJob(job, func(s *CodexCLIStatus) {
			s.Available = true
			s.BinaryPath = targetPath
			s.Version = ver
			s.Source = "mote_managed"
			s.Installing = false
			s.InstallPhase = "installed"
			s.InstallError = ""
			s.Message = "官方 Codex CLI 安装完成"
		})
		if p.svc.Events != nil {
			p.svc.Events.NotifyPlatformChanged(PlatformID)
		}
		return
	}
	p.updateCLIInstallJob(job, func(s *CodexCLIStatus) {
		s.Available = false
		s.Installing = false
		if cancelled {
			s.InstallPhase = "cancelled"
			s.InstallError = ""
			s.Message = "已取消安装"
		} else {
			s.InstallPhase = "failed"
			s.InstallError = errMsg
			s.Message = errMsg
		}
	})
}

func (p *Plugin) executeCodexCLIInstall(ctx context.Context, job *codexCLIInstallJob, targetPath string) (version, errMsg string, cancelled bool) {
	client := p.buildCodexInstallHTTPClient()
	asset, err := p.resolveCodexCLIReleaseAsset(ctx, client)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return "", "", true
		}
		return "", err.Error(), false
	}
	p.updateCLIInstallJob(job, func(s *CodexCLIStatus) {
		s.TargetVersion = asset.Version
		s.InstallPhase = "downloading"
		s.Message = fmt.Sprintf("正在从 %s 下载官方 Codex CLI v%s...", asset.SourceName, asset.Version)
	})

	tmpDir, err := os.MkdirTemp("", "mote-codex-cli-*")
	if err != nil {
		return "", "创建临时下载目录失败: " + err.Error(), false
	}
	defer os.RemoveAll(tmpDir)

	archivePath := filepath.Join(tmpDir, "codex.tar.gz")
	if dlErr, isCancelled := p.downloadCodexArchiveWithResume(ctx, client, job, asset.URL, archivePath); dlErr != "" || isCancelled {
		return "", dlErr, isCancelled
	}

	p.updateCLIInstallJob(job, func(s *CodexCLIStatus) {
		s.InstallPhase = "verifying"
		s.Message = "正在校验下载包完整性..."
	})
	if err := verifyCodexArchiveIntegrity(archivePath, asset.SHA512Hex, asset.SHA1Hex); err != nil {
		return "", err.Error(), false
	}

	p.updateCLIInstallJob(job, func(s *CodexCLIStatus) {
		s.InstallPhase = "installing"
		s.Message = "正在解压并验证 codex --version..."
	})
	targetDir := filepath.Dir(targetPath)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "", "创建安装目录失败: " + err.Error(), false
	}
	stagedExt := ""
	if runtime.GOOS == "windows" {
		stagedExt = ".exe"
	}
	stagedPath := filepath.Join(targetDir, ".codex.mote-"+spi.RandomHex(6)+stagedExt)
	cleanupStaged := true
	defer func() {
		if cleanupStaged {
			_ = os.Remove(stagedPath)
		}
	}()

	if err := extractCodexFromTarGz(archivePath, stagedPath); err != nil {
		return "", err.Error(), false
	}
	_ = os.Chmod(stagedPath, 0o755)

	verCtx, verCancel := context.WithTimeout(ctx, 15*time.Second)
	verRes, verErr := p.getCodexCLIRunner()(verCtx, stagedPath, []string{"--version"}, "", []string{"NO_COLOR=1"}, nil)
	verCancel()
	if errors.Is(ctx.Err(), context.Canceled) {
		return "", "", true
	}
	if verErr != nil || verRes.ExitCode != 0 {
		return "", "已下载的 Codex CLI 预检 --version 失败，已自动清理", false
	}
	verifiedVer := asset.Version
	combined := strings.TrimSpace(string(verRes.Stdout) + "\n" + string(verRes.Stderr))
	if m := reCodexCLIVersion.FindStringSubmatch(combined); len(m) >= 2 {
		verifiedVer = m[1]
	}

	if err := atomicPublishCodexBinary(stagedPath, targetPath); err != nil {
		return "", "写入目标目录失败（请确认没有旧版 codex.exe 正在占用）: " + err.Error(), false
	}
	cleanupStaged = false
	return verifiedVer, "", false
}

func (p *Plugin) buildCodexInstallHTTPClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			Proxy:                 netutil.ResolveProxy,
			MaxIdleConns:          4,
			IdleConnTimeout:       60 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 6 {
				return errors.New("下载重定向次数过多")
			}
			return p.validateCodexInstallURL(req.URL.String())
		},
	}
}

func (p *Plugin) validateCodexInstallURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.User != nil {
		return errors.New("下载地址格式非法")
	}
	host := u.Hostname()
	if p.CodexInstallAllowLoopback && (host == "127.0.0.1" || host == "localhost") && (u.Scheme == "http" || u.Scheme == "https") {
		return nil
	}
	if u.Scheme != "https" {
		return errors.New("仅允许通过 HTTPS 下载官方 Codex CLI")
	}
	for _, allowed := range codexAllowedInstallHosts {
		if strings.EqualFold(host, allowed) {
			return nil
		}
	}
	return fmt.Errorf("拒绝从非官方域名下载: %s", host)
}

func (p *Plugin) resolveCodexCLIReleaseAsset(ctx context.Context, client *http.Client) (codexCLIReleaseAsset, error) {
	npmBase := strings.TrimRight(spi.NonEmptyOr(p.CodexNpmRegistryBaseURL, codexNpmRegistryBaseURL), "/")
	if asset, err := p.fetchCodexAssetFromNpm(ctx, client, npmBase); err == nil {
		return asset, nil
	} else if errors.Is(ctx.Err(), context.Canceled) {
		return codexCLIReleaseAsset{}, ctx.Err()
	} else {
		ghURL := spi.NonEmptyOr(p.CodexGitHubLatestURL, codexGitHubLatestAPIURL)
		if ghAsset, ghErr := p.fetchCodexAssetFromGitHub(ctx, client, ghURL); ghErr == nil {
			return ghAsset, nil
		} else {
			return codexCLIReleaseAsset{}, fmt.Errorf("查询官方 Codex CLI 版本失败（请检查网络或系统代理）：npm=%v；GitHub=%v", err, ghErr)
		}
	}
}

func (p *Plugin) fetchCodexAssetFromNpm(ctx context.Context, client *http.Client, baseURL string) (codexCLIReleaseAsset, error) {
	suffix := codexNpmPlatformSuffix()
	latestURL := baseURL + "/@openai/codex/latest"
	if err := p.validateCodexInstallURL(latestURL); err != nil {
		return codexCLIReleaseAsset{}, err
	}
	body, err := fetchSmallJSON(ctx, client, latestURL)
	if err != nil {
		return codexCLIReleaseAsset{}, err
	}
	var root struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(body, &root) != nil || strings.TrimSpace(root.Version) == "" {
		return codexCLIReleaseAsset{}, errors.New("npm 最新版本清单缺少版本号")
	}
	ver := strings.TrimSpace(root.Version)
	platURL := fmt.Sprintf("%s/@openai/codex/%s-%s", baseURL, url.PathEscape(ver), suffix)
	if err := p.validateCodexInstallURL(platURL); err != nil {
		return codexCLIReleaseAsset{}, err
	}
	platBody, err := fetchSmallJSON(ctx, client, platURL)
	if err != nil {
		return codexCLIReleaseAsset{}, err
	}
	var plat struct {
		Dist struct {
			Tarball   string `json:"tarball"`
			Shasum    string `json:"shasum"`
			Integrity string `json:"integrity"`
		} `json:"dist"`
	}
	if json.Unmarshal(platBody, &plat) != nil || strings.TrimSpace(plat.Dist.Tarball) == "" {
		return codexCLIReleaseAsset{}, errors.New("npm 平台二进制清单缺少下载地址")
	}
	if err := p.validateCodexInstallURL(plat.Dist.Tarball); err != nil {
		return codexCLIReleaseAsset{}, err
	}
	var sha512Hex string
	if b64, ok := strings.CutPrefix(strings.TrimSpace(plat.Dist.Integrity), "sha512-"); ok {
		if raw, dErr := base64.StdEncoding.DecodeString(b64); dErr == nil && len(raw) == 64 {
			sha512Hex = hex.EncodeToString(raw)
		}
	}
	return codexCLIReleaseAsset{
		Version:    ver,
		URL:        strings.TrimSpace(plat.Dist.Tarball),
		SHA512Hex:  sha512Hex,
		SHA1Hex:    strings.ToLower(strings.TrimSpace(plat.Dist.Shasum)),
		SourceName: "npm 官方源",
	}, nil
}

func (p *Plugin) fetchCodexAssetFromGitHub(ctx context.Context, client *http.Client, apiURL string) (codexCLIReleaseAsset, error) {
	if err := p.validateCodexInstallURL(apiURL); err != nil {
		return codexCLIReleaseAsset{}, err
	}
	wantName := codexGitHubAssetName()
	body, err := fetchSmallJSON(ctx, client, apiURL)
	if err != nil {
		return codexCLIReleaseAsset{}, err
	}
	var rel struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if json.Unmarshal(body, &rel) != nil {
		return codexCLIReleaseAsset{}, errors.New("GitHub Release 清单解析失败")
	}
	ver := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(rel.TagName), "rust-v"), "v")
	for _, a := range rel.Assets {
		if strings.EqualFold(a.Name, wantName) && strings.TrimSpace(a.BrowserDownloadURL) != "" {
			if err := p.validateCodexInstallURL(a.BrowserDownloadURL); err != nil {
				return codexCLIReleaseAsset{}, err
			}
			return codexCLIReleaseAsset{
				Version:    ver,
				URL:        strings.TrimSpace(a.BrowserDownloadURL),
				SourceName: "GitHub Releases",
			}, nil
		}
	}
	return codexCLIReleaseAsset{}, fmt.Errorf("未找到适配当前平台的发布包 (%s)", wantName)
}

func fetchSmallJSON(ctx context.Context, client *http.Client, rawURL string) ([]byte, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mote-Codex-Installer/1.0")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, codexMetaMaxBytes+1))
	if err != nil || len(raw) > codexMetaMaxBytes {
		return nil, errors.New("元数据响应超限或读取失败")
	}
	return raw, nil
}
