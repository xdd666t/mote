package antigravity

import (
	"context"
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

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	netutil "mote/backend/internal/core/http"
)

const (
	agyOfficialManifestBaseURL = "https://antigravity-cli-auto-updater-974169037036.us-central1.run.app/manifests"
	agyOfficialGuideURL        = "https://antigravity.google/download#antigravity-cli"
	agyManifestMaxBytes        = 64 * 1024
	agyInstallTotalTimeout     = 15 * time.Minute
	agyDownloadIdleTimeout     = 45 * time.Second
	agyDownloadMaxRetries      = 3
	agyColdProbeTimeout        = 15 * time.Second
	agyPostInstallTimeout      = 15 * time.Second
	agyProgressReportStepBytes = 64 * 1024
	agyPublishRenameAttempts   = 10
)

var agyAllowedInstallHosts = []string{
	"antigravity-cli-auto-updater-974169037036.us-central1.run.app",
	"storage.googleapis.com",
}

type agyReleaseManifest struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	SHA512  string `json:"sha512"`
}

type agyCLIInstallJob struct {
	status AgyCLIInstallStatus
	cancel context.CancelFunc
}

func isAgyInstallBusyPhase(phase string) bool {
	return phase == "checking" || phase == "downloading" || phase == "verifying" || phase == "installing"
}

func agyMinimumVersionString() string {
	return fmt.Sprintf("%d.%d.%d", agCLIMinMajor, agCLIMinMinor, agCLIMinPatch)
}

func agyOfficialInstallCommand() string {
	if runtime.GOOS == "windows" {
		return "irm https://antigravity.google/cli/install.ps1 | iex"
	}
	return "curl -fsSL https://antigravity.google/cli/install.sh | bash"
}

func agyPlatformManifestSlug() string {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "windows/amd64":
		return "windows_amd64"
	case "windows/arm64":
		return "windows_arm64"
	case "darwin/arm64":
		return "darwin_arm64"
	case "darwin/amd64":
		return "darwin_amd64"
	case "linux/amd64":
		return "linux_amd64"
	case "linux/arm64":
		return "linux_arm64"
	default:
		return ""
	}
}

func (p *Plugin) GetCLIInstallStatus(ctx context.Context, force bool) AgyCLIInstallStatus {
	p.agyInstallMu.Lock()
	if p.agyInstallJob != nil && isAgyInstallBusyPhase(p.agyInstallJob.status.Phase) {
		cp := p.agyInstallJob.status
		p.agyInstallMu.Unlock()
		return cp
	}
	p.agyInstallMu.Unlock()

	local := p.inspectLocalAgyCLI(ctx, force)
	base := p.buildBaseAgyInstallStatus(local)

	p.agyInstallMu.Lock()
	if p.agyInstallJob != nil {
		if isAgyInstallBusyPhase(p.agyInstallJob.status.Phase) {
			cp := p.agyInstallJob.status
			p.agyInstallMu.Unlock()
			return cp
		}
		if !base.Ready && (p.agyInstallJob.status.Phase == "failed" || p.agyInstallJob.status.Phase == "cancelled") {
			base.Phase = p.agyInstallJob.status.Phase
			base.Error = p.agyInstallJob.status.Error
			base.ErrorDetail = p.agyInstallJob.status.ErrorDetail
			base.JobID = p.agyInstallJob.status.JobID
			base.TargetVersion = p.agyInstallJob.status.TargetVersion
		}
	}
	p.agyInstallMu.Unlock()
	return base
}

func (p *Plugin) CancelCLIInstall(ctx context.Context) AgyCLIInstallStatus {
	p.agyInstallMu.Lock()
	var cancelFn context.CancelFunc
	if p.agyInstallJob != nil && isAgyInstallBusyPhase(p.agyInstallJob.status.Phase) {
		cancelFn = p.agyInstallJob.cancel
	}
	p.agyInstallMu.Unlock()
	if cancelFn != nil {
		cancelFn()
	}
	return p.GetCLIInstallStatus(ctx, false)
}

func (p *Plugin) StartCLIInstall() (AgyCLIInstallStatus, error) {
	slug := agyPlatformManifestSlug()
	if slug == "" {
		return AgyCLIInstallStatus{}, errors.New("ANTIGRAVITY_CLI_UNSUPPORTED_PLATFORM")
	}
	targetPath := p.defaultAgyCLIInstallPath()
	if targetPath == "" {
		return AgyCLIInstallStatus{}, errors.New("ANTIGRAVITY_CLI_INSTALL_DIR_UNAVAILABLE")
	}
	p.agyInstallMu.Lock()
	if p.agyInstallJob != nil && isAgyInstallBusyPhase(p.agyInstallJob.status.Phase) {
		cp := p.agyInstallJob.status
		p.agyInstallMu.Unlock()
		return cp, nil
	}
	jobID := "agy_inst_" + spi.RandomHex(5)
	jobCtx, cancel := context.WithTimeout(p.svc.Events.BackgroundContext(), agyInstallTotalTimeout)
	initial := AgyCLIInstallStatus{
		Supported: true, MinimumVersion: agyMinimumVersionString(), State: "missing",
		DefaultInstallPath: targetPath, InstallCommand: agyOfficialInstallCommand(),
		GuideURL: agyOfficialGuideURL, JobID: jobID, Phase: "checking",
	}
	p.agyInstallJob = &agyCLIInstallJob{status: initial, cancel: cancel}
	p.agyInstallMu.Unlock()

	p.svc.Events.BackgroundWG().Add(1)
	go func() {
		defer p.svc.Events.BackgroundWG().Done()
		defer cancel()
		p.runAgyCLIInstallJob(jobCtx, jobID, slug, targetPath)
	}()
	return initial, nil
}

func (p *Plugin) buildBaseAgyInstallStatus(local agyLocalInspectResult) AgyCLIInstallStatus {
	defPath := p.defaultAgyCLIInstallPath()
	phase := "idle"
	if local.Ready {
		phase = "installed"
	}
	return AgyCLIInstallStatus{
		Supported: agyPlatformManifestSlug() != "" && defPath != "", MinimumVersion: agyMinimumVersionString(),
		Ready: local.Ready, State: local.State, ResolvedPath: local.ResolvedPath,
		ConfiguredPath: local.ConfiguredPath, UsesConfiguredPath: local.UsesConfiguredPath,
		DefaultInstallPath: defPath, InstallCommand: agyOfficialInstallCommand(),
		GuideURL: agyOfficialGuideURL, InstalledVersion: local.InstalledVersion, Phase: phase,
	}
}

func (p *Plugin) updateAgyInstallJob(jobID string, mutate func(s *AgyCLIInstallStatus)) {
	p.agyInstallMu.Lock()
	var snap *AgyCLIInstallStatus
	if p.agyInstallJob != nil && p.agyInstallJob.status.JobID == jobID {
		mutate(&p.agyInstallJob.status)
		cp := p.agyInstallJob.status
		snap = &cp
	}
	p.agyInstallMu.Unlock()
	if snap != nil {
		p.emitAgyInstallProgress(*snap)
	}
}

func (p *Plugin) emitAgyInstallProgress(s AgyCLIInstallStatus) {
	status, completed := "running", 0
	switch s.Phase {
	case "checking":
		completed = 5
	case "downloading":
		if s.TotalBytes > 0 {
			pct := int(s.ReceivedBytes * 85 / s.TotalBytes)
			if pct < 8 {
				pct = 8
			}
			if pct > 90 {
				pct = 90
			}
			completed = pct
		} else {
			completed = 25
		}
	case "verifying":
		completed = 92
	case "installing":
		completed = 96
	case "installed":
		status, completed = "completed", 100
	case "failed", "cancelled":
		status = "failed"
	}
	msg := spi.NonEmptyOr(s.ErrorDetail, s.Phase)
	p.svc.Events.BroadcastProgress(spi.ProgressEvent{
		TaskID: s.JobID, Kind: "install_agy_cli", Platform: PlatformID, Status: status,
		Done: completed, Total: 100, Label: s.TargetVersion, Message: msg,
	})
}

func (p *Plugin) runAgyCLIInstallJob(ctx context.Context, jobID, slug, targetPath string) {
	ver, installedPath, errCode, errDetail := p.executeAgyCLIInstallPipeline(ctx, jobID, slug, targetPath)
	if errCode == "" {
		p.invalidateAgyProbeCache()
		p.svc.Events.InvalidateReconcileCache()
		local := p.inspectLocalAgyCLI(context.Background(), true)
		p.updateAgyInstallJob(jobID, func(s *AgyCLIInstallStatus) {
			s.Ready, s.State, s.Phase = true, "ready", "installed"
			s.InstalledVersion = spi.NonEmptyOr(local.InstalledVersion, ver)
			s.ResolvedPath = spi.NonEmptyOr(local.ResolvedPath, installedPath)
			s.ConfiguredPath, s.UsesConfiguredPath = local.ConfiguredPath, local.UsesConfiguredPath
			s.Error, s.ErrorDetail = "", ""
		})
		p.clearStaleCLIBlockedErrors(context.Background())
		p.svc.Events.NotifyPlatformChanged(PlatformID)
		return
	}
	cancelled := errCode == "ANTIGRAVITY_CLI_INSTALL_CANCELLED"
	local := p.inspectLocalAgyCLI(context.Background(), false)
	p.updateAgyInstallJob(jobID, func(s *AgyCLIInstallStatus) {
		s.Ready, s.State, s.InstalledVersion = local.Ready, local.State, local.InstalledVersion
		s.ResolvedPath, s.ConfiguredPath, s.UsesConfiguredPath = local.ResolvedPath, local.ConfiguredPath, local.UsesConfiguredPath
		if cancelled {
			s.Phase, s.Error, s.ErrorDetail = "cancelled", "", ""
		} else {
			s.Phase, s.Error, s.ErrorDetail = "failed", errCode, errDetail
		}
	})
}

func (p *Plugin) clearStaleCLIBlockedErrors(ctx context.Context) {
	if p.svc.Store == nil {
		return
	}
	accs, err := p.svc.Store.ListAccounts(ctx)
	if err != nil {
		return
	}
	for _, a := range accs {
		if a.RequiresReauth || a.Status == "disabled" {
			continue
		}
		pl := decodePayload(a)
		reason := strings.ToUpper(strings.TrimSpace(pl.ErrorReason))
		if reason == "ANTIGRAVITY_QUOTA_CLI_REQUIRED" || reason == "ANTIGRAVITY_QUOTA_CLI_OUTDATED" {
			pl.QuotaErrorCode, pl.ErrorReason = 0, ""
			_, _ = p.svc.Store.ApplyAccountMutation(ctx, a.ID, spi.AccountMutation{
				QuotaError: hostenv.StrPtr(""), Payload: hostenv.MustMarshalJSON(pl),
			})
		}
	}
}

func (p *Plugin) executeAgyCLIInstallPipeline(ctx context.Context, jobID, slug, targetPath string) (version, installedPath, errCode, errDetail string) {
	cur := p.inspectLocalAgyCLI(ctx, true)
	if cur.Ready {
		return spi.NonEmptyOr(cur.InstalledVersion, agyMinimumVersionString()), spi.NonEmptyOr(cur.ResolvedPath, targetPath), "", ""
	}
	if hostenv.FileExistsRegular(targetPath) {
		if v, parsed, ok := p.probeAgyBinaryVersion(ctx, targetPath, agyColdProbeTimeout); ok && isAgyCLIVersionCompatible(parsed) {
			p.invalidateAgyProbeCache()
			return v, targetPath, "", ""
		}
	}
	dlClient := p.buildAgyInstallHTTPClient()
	manifest, mCode, mDetail := p.fetchAgyReleaseManifest(ctx, dlClient, slug)
	if mCode != "" {
		return "", "", mCode, mDetail
	}
	p.updateAgyInstallJob(jobID, func(s *AgyCLIInstallStatus) { s.TargetVersion, s.Phase = manifest.Version, "downloading" })

	tmpDir, err := os.MkdirTemp("", "mote-agy-inst-*")
	if err != nil {
		return "", "", "ANTIGRAVITY_CLI_INSTALL_IO", "创建临时下载目录失败: " + err.Error()
	}
	defer os.RemoveAll(tmpDir)

	lowerPath := strings.ToLower(manifest.URL)
	payloadName := "agy.bin"
	switch {
	case strings.HasSuffix(lowerPath, ".tar.gz"):
		payloadName = "agy.tar.gz"
	case strings.HasSuffix(lowerPath, ".zip"):
		payloadName = "agy.zip"
	case strings.HasSuffix(lowerPath, ".exe"):
		payloadName = "agy.exe"
	}
	payloadPath := filepath.Join(tmpDir, payloadName)
	if dCode, dDetail := p.downloadAgyPayloadWithResume(ctx, dlClient, jobID, manifest.URL, payloadPath); dCode != "" {
		return "", "", dCode, dDetail
	}

	p.updateAgyInstallJob(jobID, func(s *AgyCLIInstallStatus) { s.Phase = "verifying" })
	if err := verifyFileSHA512(payloadPath, manifest.SHA512); err != nil {
		return "", "", "ANTIGRAVITY_CLI_CHECKSUM_MISMATCH", err.Error()
	}

	p.updateAgyInstallJob(jobID, func(s *AgyCLIInstallStatus) { s.Phase = "installing" })
	targetDir := filepath.Dir(targetPath)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "", "", "ANTIGRAVITY_CLI_PERMISSION_DENIED", "无法创建目标安装目录: " + err.Error()
	}
	stagedExt := ""
	if runtime.GOOS == "windows" {
		stagedExt = ".exe"
	}
	stagedPath := filepath.Join(targetDir, ".agy.mote-"+spi.RandomHex(6)+stagedExt)
	cleanupStaged := true
	defer func() {
		if cleanupStaged {
			_ = os.Remove(stagedPath)
		}
	}()

	if eCode, eDetail := stageAgyBinaryFromPayload(payloadPath, lowerPath, stagedPath); eCode != "" {
		return "", "", eCode, eDetail
	}
	if err := prepareExecutableBinaryFile(stagedPath); err != nil {
		return "", "", "ANTIGRAVITY_CLI_PERMISSION_DENIED", err.Error()
	}
	verifiedVer, parsedVer, okVer := p.probeAgyBinaryVersion(ctx, stagedPath, agyColdProbeTimeout)
	if !okVer {
		return "", "", "ANTIGRAVITY_CLI_PROBE_FAILED", "已下载的 agy 二进制预检 --version 失败，已回滚清理"
	}
	if !isAgyCLIVersionCompatible(parsedVer) {
		return "", "", "ANTIGRAVITY_CLI_VERIFY_OUTDATED", fmt.Sprintf("下载的 agy 版本 (%s) 低于最低要求 %s", verifiedVer, agyMinimumVersionString())
	}
	if ctx.Err() != nil {
		return "", "", "ANTIGRAVITY_CLI_INSTALL_CANCELLED", "安装已取消"
	}
	if err := atomicPublishAgyBinary(stagedPath, targetPath); err != nil {
		code := "ANTIGRAVITY_CLI_INSTALL_IO"
		if os.IsPermission(err) {
			code = "ANTIGRAVITY_CLI_PERMISSION_DENIED"
		}
		return "", "", code, "写入目标路径失败（请确认没有旧版 agy.exe 正在占用文件）: " + err.Error()
	}
	cleanupStaged = false

	if p.svc.Host != nil && !p.svc.Host.IsolatedHost() {
		p.runAgyPostInstallHandoff(targetPath)
		_ = ensureUserPathContains(targetDir)
	}
	p.invalidateAgyProbeCache()
	return verifiedVer, targetPath, "", ""
}

func (p *Plugin) buildAgyInstallHTTPClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			Proxy: netutil.ResolveProxy, MaxIdleConns: 4, IdleConnTimeout: 60 * time.Second, ResponseHeaderTimeout: 30 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			return p.validateAgyDownloadURL(req.URL.String())
		},
	}
}

func (p *Plugin) validateAgyDownloadURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.User != nil {
		return errors.New("ANTIGRAVITY_CLI_MANIFEST_INVALID")
	}
	host := u.Hostname()
	if p.AgyAllowLoopbackTest && (host == "127.0.0.1" || host == "localhost") && (u.Scheme == "http" || u.Scheme == "https") {
		return nil
	}
	if u.Scheme != "https" {
		return errors.New("ANTIGRAVITY_CLI_MANIFEST_INVALID")
	}
	for _, allowed := range agyAllowedInstallHosts {
		if strings.EqualFold(host, allowed) {
			return nil
		}
	}
	return errors.New("ANTIGRAVITY_CLI_UNTRUSTED_DOWNLOAD_HOST")
}

func (p *Plugin) validateAgyManifest(m agyReleaseManifest) (agyReleaseManifest, string, string) {
	normVer, parsed, ok := parseAgyCLIVersion([]byte(m.Version))
	if !ok {
		return agyReleaseManifest{}, "ANTIGRAVITY_CLI_MANIFEST_INVALID", "官方清单版本号格式无效"
	}
	if !isAgyCLIVersionCompatible(parsed) {
		return agyReleaseManifest{}, "ANTIGRAVITY_CLI_MANIFEST_OUTDATED", fmt.Sprintf("清单版本 %s 低于最低要求 %s", normVer, agyMinimumVersionString())
	}
	sha := strings.ToLower(strings.TrimSpace(m.SHA512))
	if len(sha) != 128 {
		return agyReleaseManifest{}, "ANTIGRAVITY_CLI_MANIFEST_INVALID", "官方清单缺少有效 128 位 SHA-512 校验值"
	}
	if _, err := hex.DecodeString(sha); err != nil {
		return agyReleaseManifest{}, "ANTIGRAVITY_CLI_MANIFEST_INVALID", "官方清单 SHA-512 格式非法"
	}
	if err := p.validateAgyDownloadURL(m.URL); err != nil {
		return agyReleaseManifest{}, err.Error(), "官方清单下载地址未通过 HTTPS/域名白名单校验"
	}
	return agyReleaseManifest{Version: normVer, URL: strings.TrimSpace(m.URL), SHA512: sha}, "", ""
}

func (p *Plugin) fetchAgyReleaseManifest(ctx context.Context, client *http.Client, slug string) (agyReleaseManifest, string, string) {
	base := strings.TrimRight(spi.NonEmptyOr(p.AgyManifestBaseURL, agyOfficialManifestBaseURL), "/")
	manifestURL := base + "/" + slug + ".json"
	if err := p.validateAgyDownloadURL(manifestURL); err != nil {
		return agyReleaseManifest{}, err.Error(), "官方清单地址不合法"
	}
	reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return agyReleaseManifest{}, "ANTIGRAVITY_CLI_MANIFEST_DOWNLOAD_FAILED", err.Error()
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return agyReleaseManifest{}, "ANTIGRAVITY_CLI_INSTALL_CANCELLED", "安装已取消"
		}
		return agyReleaseManifest{}, "ANTIGRAVITY_CLI_MANIFEST_DOWNLOAD_FAILED", "拉取官方 agy 清单失败（请检查网络或系统代理）: " + err.Error()
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return agyReleaseManifest{}, "ANTIGRAVITY_CLI_MANIFEST_DOWNLOAD_FAILED", fmt.Sprintf("拉取官方清单返回 HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, agyManifestMaxBytes+1))
	if err != nil || len(raw) > agyManifestMaxBytes {
		return agyReleaseManifest{}, "ANTIGRAVITY_CLI_MANIFEST_INVALID", "官方清单内容异常或超限"
	}
	var parsed agyReleaseManifest
	if json.Unmarshal(raw, &parsed) != nil {
		return agyReleaseManifest{}, "ANTIGRAVITY_CLI_MANIFEST_INVALID", "解析官方清单 JSON 失败"
	}
	return p.validateAgyManifest(parsed)
}
