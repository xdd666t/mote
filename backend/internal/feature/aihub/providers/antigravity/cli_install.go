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

	netutil "mote/backend/internal/core/http"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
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

// AgyCLIInstallStatus 描述本机官方 agy CLI 的探测、安装进度与失败兜底诊断状态。
type AgyCLIInstallStatus struct {
	Supported          bool   `json:"supported"`
	MinimumVersion     string `json:"minimumVersion"`
	Ready              bool   `json:"ready"`
	State              string `json:"state"` // "ready" | "missing" | "outdated" | "probe_failed"
	ResolvedPath       string `json:"resolvedPath,omitempty"`
	ConfiguredPath     string `json:"configuredPath,omitempty"`
	UsesConfiguredPath bool   `json:"usesConfiguredPath"`
	DefaultInstallPath string `json:"defaultInstallPath,omitempty"`
	InstallCommand     string `json:"installCommand"`
	GuideURL           string `json:"guideUrl"`
	InstalledVersion   string `json:"installedVersion,omitempty"`
	TargetVersion      string `json:"targetVersion,omitempty"`
	JobID              string `json:"jobId,omitempty"`
	Phase              string `json:"phase"` // "idle" | "checking" | "downloading" | "verifying" | "installing" | "installed" | "failed" | "cancelled"
	ReceivedBytes      int64  `json:"receivedBytes"`
	TotalBytes         int64  `json:"totalBytes,omitempty"`
	Error              string `json:"error,omitempty"`
	ErrorDetail        string `json:"errorDetail,omitempty"`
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
	switch phase {
	case "checking", "downloading", "verifying", "installing":
		return true
	default:
		return false
	}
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

// GetAgyCLIInstallStatus 返回官方 agy CLI 的实时探测或进行中的安装进度。
func (d *Driver) GetAgyCLIInstallStatus(ctx context.Context, force bool) AgyCLIInstallStatus {
	d.agyInstallMu.Lock()
	if d.agyInstallJob != nil && isAgyInstallBusyPhase(d.agyInstallJob.status.Phase) {
		cp := d.agyInstallJob.status
		d.agyInstallMu.Unlock()
		return cp
	}
	d.agyInstallMu.Unlock()

	local := d.inspectLocalAgyCLI(ctx, force)
	base := d.buildBaseAgyInstallStatus(local)

	d.agyInstallMu.Lock()
	if d.agyInstallJob != nil {
		if isAgyInstallBusyPhase(d.agyInstallJob.status.Phase) {
			cp := d.agyInstallJob.status
			d.agyInstallMu.Unlock()
			return cp
		}
		if !base.Ready && (d.agyInstallJob.status.Phase == "failed" || d.agyInstallJob.status.Phase == "cancelled") {
			base.Phase = d.agyInstallJob.status.Phase
			base.Error = d.agyInstallJob.status.Error
			base.ErrorDetail = d.agyInstallJob.status.ErrorDetail
			base.JobID = d.agyInstallJob.status.JobID
			base.TargetVersion = d.agyInstallJob.status.TargetVersion
		}
	}
	d.agyInstallMu.Unlock()
	return base
}

// CancelAgyCLIInstall 取消正在进行的 agy CLI 下载安装任务。
func (d *Driver) CancelAgyCLIInstall(ctx context.Context) AgyCLIInstallStatus {
	d.agyInstallMu.Lock()
	var cancelFn context.CancelFunc
	if d.agyInstallJob != nil && isAgyInstallBusyPhase(d.agyInstallJob.status.Phase) {
		cancelFn = d.agyInstallJob.cancel
	}
	d.agyInstallMu.Unlock()
	if cancelFn != nil {
		cancelFn()
	}
	return d.GetAgyCLIInstallStatus(ctx, false)
}

// StartAgyCLIInstall 单飞启动官方 agy CLI 下载、SHA-512 强校验、冷启动自检与原子落位安装。
func (d *Driver) StartAgyCLIInstall() (AgyCLIInstallStatus, error) {
	slug := agyPlatformManifestSlug()
	if slug == "" {
		return AgyCLIInstallStatus{}, errors.New("ANTIGRAVITY_CLI_UNSUPPORTED_PLATFORM")
	}
	targetPath := d.defaultAgyCLIInstallPath()
	if targetPath == "" {
		return AgyCLIInstallStatus{}, errors.New("ANTIGRAVITY_CLI_INSTALL_DIR_UNAVAILABLE")
	}

	d.agyInstallMu.Lock()
	if d.agyInstallJob != nil && isAgyInstallBusyPhase(d.agyInstallJob.status.Phase) {
		cp := d.agyInstallJob.status
		d.agyInstallMu.Unlock()
		return cp, nil
	}

	jobID := "agy_inst_" + model.RandomHex(5)
	jobCtx, cancel := context.WithTimeout(d.deps.Host.BackgroundContext(), agyInstallTotalTimeout)
	initial := AgyCLIInstallStatus{
		Supported:          true,
		MinimumVersion:     agyMinimumVersionString(),
		Ready:              false,
		State:              "missing",
		DefaultInstallPath: targetPath,
		InstallCommand:     agyOfficialInstallCommand(),
		GuideURL:           agyOfficialGuideURL,
		JobID:              jobID,
		Phase:              "checking",
	}
	d.agyInstallJob = &agyCLIInstallJob{status: initial, cancel: cancel}
	d.agyInstallMu.Unlock()

	d.deps.Host.BackgroundWG().Add(1)
	go func() {
		defer d.deps.Host.BackgroundWG().Done()
		defer cancel()
		d.runAgyCLIInstallJob(jobCtx, jobID, slug, targetPath)
	}()
	return initial, nil
}

func (d *Driver) buildBaseAgyInstallStatus(local agyLocalInspectResult) AgyCLIInstallStatus {
	defPath := d.defaultAgyCLIInstallPath()
	phase := "idle"
	if local.Ready {
		phase = "installed"
	}
	return AgyCLIInstallStatus{
		Supported:          agyPlatformManifestSlug() != "" && defPath != "",
		MinimumVersion:     agyMinimumVersionString(),
		Ready:              local.Ready,
		State:              local.State,
		ResolvedPath:       local.ResolvedPath,
		ConfiguredPath:     local.ConfiguredPath,
		UsesConfiguredPath: local.UsesConfiguredPath,
		DefaultInstallPath: defPath,
		InstallCommand:     agyOfficialInstallCommand(),
		GuideURL:           agyOfficialGuideURL,
		InstalledVersion:   local.InstalledVersion,
		Phase:              phase,
	}
}

func (d *Driver) updateAgyInstallJob(jobID string, mutate func(s *AgyCLIInstallStatus)) {
	d.agyInstallMu.Lock()
	var snap *AgyCLIInstallStatus
	if d.agyInstallJob != nil && d.agyInstallJob.status.JobID == jobID {
		mutate(&d.agyInstallJob.status)
		cp := d.agyInstallJob.status
		snap = &cp
	}
	d.agyInstallMu.Unlock()
	if snap != nil {
		d.emitAgyInstallProgress(*snap)
	}
}

func (d *Driver) emitAgyInstallProgress(s AgyCLIInstallStatus) {
	status := "running"
	completed := 0
	total := 100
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
		status = "completed"
		completed = 100
	case "failed", "cancelled":
		status = "failed"
	}
	msg := s.Phase
	if s.ErrorDetail != "" {
		msg = s.ErrorDetail
	}
	d.deps.Host.BroadcastProgress(model.ProgressEvent{
		TaskID:       s.JobID,
		Kind:         "install_agy_cli",
		Status:       status,
		Completed:    completed,
		Total:        total,
		CurrentLabel: s.TargetVersion,
		Message:      msg,
	})
}

func (d *Driver) runAgyCLIInstallJob(ctx context.Context, jobID, slug, targetPath string) {
	ver, installedPath, errCode, errDetail := d.executeAgyCLIInstallPipeline(ctx, jobID, slug, targetPath)
	if errCode == "" {
		d.invalidateAgyProbeCache()
		d.deps.Host.InvalidateReconcileCache()
		local := d.inspectLocalAgyCLI(context.Background(), true)
		d.updateAgyInstallJob(jobID, func(s *AgyCLIInstallStatus) {
			s.Ready = true
			s.State = "ready"
			s.InstalledVersion = model.NonEmptyOr(local.InstalledVersion, ver)
			s.ResolvedPath = model.NonEmptyOr(local.ResolvedPath, installedPath)
			s.ConfiguredPath = local.ConfiguredPath
			s.UsesConfiguredPath = local.UsesConfiguredPath
			s.Phase = "installed"
			s.Error = ""
			s.ErrorDetail = ""
		})
		d.clearStaleAgyCLIBlockedErrors(context.Background())
		d.deps.Host.BroadcastLatestSnapshot()
		return
	}

	cancelled := errCode == "ANTIGRAVITY_CLI_INSTALL_CANCELLED"
	local := d.inspectLocalAgyCLI(context.Background(), false)
	d.updateAgyInstallJob(jobID, func(s *AgyCLIInstallStatus) {
		s.Ready = local.Ready
		s.State = local.State
		s.InstalledVersion = local.InstalledVersion
		s.ResolvedPath = local.ResolvedPath
		s.ConfiguredPath = local.ConfiguredPath
		s.UsesConfiguredPath = local.UsesConfiguredPath
		if cancelled {
			s.Phase = "cancelled"
			s.Error = ""
			s.ErrorDetail = ""
		} else {
			s.Phase = "failed"
			s.Error = errCode
			s.ErrorDetail = errDetail
		}
	})
}

func (d *Driver) clearStaleAgyCLIBlockedErrors(ctx context.Context) {
	d.deps.Repo.Lock()
	changed := false
	for i := range d.deps.Repo.StateLocked().AntigravityAccounts {
		a := &d.deps.Repo.StateLocked().AntigravityAccounts[i]
		if a.RequiresReauth || a.Disabled {
			continue
		}
		reason := strings.ToUpper(strings.TrimSpace(a.ErrorReason))
		if reason == "ANTIGRAVITY_QUOTA_CLI_REQUIRED" || reason == "ANTIGRAVITY_QUOTA_CLI_OUTDATED" {
			a.QuotaError = ""
			a.QuotaErrorCode = 0
			a.ErrorReason = ""
			changed = true
		}
	}
	if changed {
		_ = d.deps.Repo.SaveLocked(ctx)
	}
	d.deps.Repo.Unlock()
}

func (d *Driver) executeAgyCLIInstallPipeline(ctx context.Context, jobID, slug, targetPath string) (version, installedPath, errCode, errDetail string) {
	// 1. 先二次检查本地与目标位置，已就绪则直接激活不重复下载
	cur := d.inspectLocalAgyCLI(ctx, true)
	if cur.Ready {
		return model.NonEmptyOr(cur.InstalledVersion, agyMinimumVersionString()), model.NonEmptyOr(cur.ResolvedPath, targetPath), "", ""
	}
	if providers.FileExistsRegular(targetPath) {
		if v, parsed, ok := d.probeAgyBinaryVersion(ctx, targetPath, agyColdProbeTimeout); ok && isAgyCLIVersionCompatible(parsed) {
			d.ensureAgyPathResolved(ctx, targetPath)
			return v, targetPath, "", ""
		}
	}

	// 2. 构建支持系统代理（WinHTTP/WinINET/PAC）且强校验重定向白名单的专用下载客户端
	dlClient := d.buildAgyInstallHTTPClient()

	// 3. 拉取并严格校验官方 Manifest
	manifest, mCode, mDetail := d.fetchAgyReleaseManifest(ctx, dlClient, slug)
	if mCode != "" {
		return "", "", mCode, mDetail
	}
	d.updateAgyInstallJob(jobID, func(s *AgyCLIInstallStatus) {
		s.TargetVersion = manifest.Version
		s.Phase = "downloading"
	})

	// 4. 在独立临时目录完成带 HTTP Range 断点续传重试的流式下载（无固定体积硬上限）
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

	if dCode, dDetail := d.downloadAgyPayloadWithResume(ctx, dlClient, jobID, manifest.URL, payloadPath); dCode != "" {
		return "", "", dCode, dDetail
	}

	// 5. 完整文件流式 SHA-512 强校验
	d.updateAgyInstallJob(jobID, func(s *AgyCLIInstallStatus) {
		s.Phase = "verifying"
	})
	if err := verifyFileSHA512(payloadPath, manifest.SHA512); err != nil {
		return "", "", "ANTIGRAVITY_CLI_CHECKSUM_MISMATCH", err.Error()
	}

	// 6. 同目录暂存（Windows 显式 .exe 后缀，防止 SmartScreen/CreateProcess 异常）并实跑 --version 冷启动自检
	d.updateAgyInstallJob(jobID, func(s *AgyCLIInstallStatus) {
		s.Phase = "installing"
	})
	targetDir := filepath.Dir(targetPath)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "", "", "ANTIGRAVITY_CLI_PERMISSION_DENIED", "无法创建目标安装目录: " + err.Error()
	}
	stagedExt := ""
	if runtime.GOOS == "windows" {
		stagedExt = ".exe"
	}
	stagedPath := filepath.Join(targetDir, ".agy.mote-"+model.RandomHex(6)+stagedExt)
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

	verifiedVer, parsedVer, okVer := d.probeAgyBinaryVersion(ctx, stagedPath, agyColdProbeTimeout)
	if !okVer {
		return "", "", "ANTIGRAVITY_CLI_PROBE_FAILED", "已下载的 agy 二进制预检 --version 失败，已回滚清理"
	}
	if !isAgyCLIVersionCompatible(parsedVer) {
		return "", "", "ANTIGRAVITY_CLI_VERIFY_OUTDATED", fmt.Sprintf("下载的 agy 版本 (%s) 低于最低要求 %s", verifiedVer, agyMinimumVersionString())
	}
	if ctx.Err() != nil {
		return "", "", "ANTIGRAVITY_CLI_INSTALL_CANCELLED", "安装已取消"
	}

	// 7. 原子发布（带 Windows 杀软占用指数退避重试）
	if err := atomicPublishAgyBinary(stagedPath, targetPath); err != nil {
		code := "ANTIGRAVITY_CLI_INSTALL_IO"
		if os.IsPermission(err) {
			code = "ANTIGRAVITY_CLI_PERMISSION_DENIED"
		}
		return "", "", code, "写入目标路径失败（请确认没有旧版 agy.exe 正在占用文件）: " + err.Error()
	}
	cleanupStaged = false

	// 8. 非隔离环境下执行官方 `agy.exe install` 环境收尾与用户 PATH 同步（吸收非致命告警，不破坏已就绪二进制）
	if !d.deps.Env.IsolatedHost {
		d.runAgyPostInstallHandoff(targetPath)
		_ = ensureUserPathContains(targetDir)
	}
	d.ensureAgyPathResolved(ctx, targetPath)
	return verifiedVer, targetPath, "", ""
}

func (d *Driver) buildAgyInstallHTTPClient() *http.Client {
	transport := &http.Transport{
		Proxy:                 netutil.ResolveProxy,
		MaxIdleConns:          4,
		IdleConnTimeout:       60 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	}
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			return d.validateAgyDownloadURL(req.URL.String())
		},
	}
}

func (d *Driver) validateAgyDownloadURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return errors.New("ANTIGRAVITY_CLI_MANIFEST_INVALID")
	}
	if u.User != nil {
		return errors.New("ANTIGRAVITY_CLI_MANIFEST_INVALID")
	}
	host := u.Hostname()
	if d.AgyAllowLoopbackTest && (host == "127.0.0.1" || host == "localhost") && (u.Scheme == "http" || u.Scheme == "https") {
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

func (d *Driver) validateAgyManifest(m agyReleaseManifest) (agyReleaseManifest, string, string) {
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
	if err := d.validateAgyDownloadURL(m.URL); err != nil {
		return agyReleaseManifest{}, err.Error(), "官方清单下载地址未通过 HTTPS/域名白名单校验"
	}
	return agyReleaseManifest{Version: normVer, URL: strings.TrimSpace(m.URL), SHA512: sha}, "", ""
}

func (d *Driver) fetchAgyReleaseManifest(ctx context.Context, client *http.Client, slug string) (agyReleaseManifest, string, string) {
	base := strings.TrimRight(model.NonEmptyOr(d.AgyManifestBaseURL, agyOfficialManifestBaseURL), "/")
	manifestURL := base + "/" + slug + ".json"
	if err := d.validateAgyDownloadURL(manifestURL); err != nil {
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
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return agyReleaseManifest{}, "ANTIGRAVITY_CLI_MANIFEST_INVALID", "解析官方清单 JSON 失败"
	}
	return d.validateAgyManifest(parsed)
}
