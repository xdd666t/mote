package antigravity

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

type agyBinaryFingerprint struct {
	path    string
	size    int64
	modUnix int64
}

type agyCLIProbeCache struct {
	checkedAt        time.Time
	configuredPath   string
	fingerprint      *agyBinaryFingerprint
	ready            bool
	state            string
	installedVersion string
}

type agyLocalInspectResult struct {
	ConfiguredPath     string
	UsesConfiguredPath bool
	ResolvedPath       string
	Ready              bool
	State              string
	InstalledVersion   string
}

func (d *Driver) defaultAgyCLIInstallPath() string {
	if runtime.GOOS == "windows" {
		if strings.TrimSpace(d.deps.Env.LocalAppDir) == "" {
			return ""
		}
		return filepath.Join(d.deps.Env.LocalAppDir, "agy", "bin", "agy.exe")
	}
	if strings.TrimSpace(d.deps.Env.HomeDir) == "" {
		return ""
	}
	return filepath.Join(d.deps.Env.HomeDir, ".local", "bin", "agy")
}

// detectAgyCLIBinary 按优先级定位本机官方 agy CLI：
// 1. 用户自定义 antigravity_cli 路径 -> 2. 官方默认安装路径 (%LOCALAPPDATA%\agy\bin\agy.exe) -> 3. PATH -> 4. Antigravity 安装目录。
func (d *Driver) detectAgyCLIBinary() string {
	d.deps.Repo.RLock()
	configured := ""
	if d.deps.Repo.StateLocked().Settings.CustomClientPaths != nil {
		configured = strings.TrimSpace(d.deps.Repo.StateLocked().Settings.CustomClientPaths["antigravity_cli"])
	}
	d.deps.Repo.RUnlock()
	if configured != "" && providers.FileExistsRegular(configured) {
		return configured
	}
	if defPath := d.defaultAgyCLIInstallPath(); defPath != "" && providers.FileExistsRegular(defPath) {
		return defPath
	}
	if d.deps.Env.IsolatedHost {
		return ""
	}
	names := []string{"agy"}
	if runtime.GOOS == "windows" {
		names = []string{"agy.exe", "agy.cmd", "agy.bat"}
	}
	if envPath := os.Getenv("PATH"); envPath != "" {
		for _, dir := range filepath.SplitList(envPath) {
			trimmed := strings.TrimSpace(dir)
			if trimmed == "" {
				continue
			}
			for _, name := range names {
				cand := filepath.Join(trimmed, name)
				if providers.FileExistsRegular(cand) {
					return cand
				}
			}
		}
	}
	for _, root := range d.antigravityInstallRoots() {
		for _, sub := range []string{"bin", filepath.Join("resources", "bin"), ""} {
			for _, name := range names {
				cand := filepath.Join(root, sub, name)
				if providers.FileExistsRegular(cand) {
					return cand
				}
			}
		}
	}
	return ""
}

func (d *Driver) invalidateAgyProbeCache() {
	d.agyProbeMu.Lock()
	d.agyProbeCache = nil
	d.agyProbeMu.Unlock()
}

func statAgyBinaryFingerprint(path string) *agyBinaryFingerprint {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return nil
	}
	return &agyBinaryFingerprint{
		path:    path,
		size:    st.Size(),
		modUnix: st.ModTime().UnixNano(),
	}
}

func (d *Driver) probeAgyBinaryVersion(ctx context.Context, binary string, timeout time.Duration) (string, [3]int, bool) {
	tmpHome, err := os.MkdirTemp("", "mote-agy-probe-*")
	if err != nil {
		return "", [3]int{}, false
	}
	defer os.RemoveAll(tmpHome)
	if timeout <= 0 {
		timeout = agCLIVersionTimeout
	}
	pCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	extraEnv := []string{
		"HOME=" + tmpHome,
		"USERPROFILE=" + tmpHome,
		"TMPDIR=" + tmpHome,
		"TMP=" + tmpHome,
		"TEMP=" + tmpHome,
		"AGY_CLI_NONINTERACTIVE_HEADLESS=1",
		"AGY_CLI_DISABLE_AUTO_UPDATE=true",
	}
	res, runErr := d.getAgyCLIRunner()(pCtx, binary, []string{"--version"}, tmpHome, extraEnv, nil)
	if runErr != nil || res.ExitCode != 0 {
		return "", [3]int{}, false
	}
	if v, parsed, ok := parseAgyCLIVersion(res.Stdout); ok {
		return v, parsed, true
	}
	return parseAgyCLIVersion(res.Stderr)
}

func (d *Driver) inspectLocalAgyCLI(ctx context.Context, force bool) agyLocalInspectResult {
	d.deps.Repo.RLock()
	configured := ""
	if d.deps.Repo.StateLocked().Settings.CustomClientPaths != nil {
		configured = strings.TrimSpace(d.deps.Repo.StateLocked().Settings.CustomClientPaths["antigravity_cli"])
	}
	d.deps.Repo.RUnlock()

	resolved := strings.TrimSpace(d.AgyBinaryOverride)
	if resolved == "" {
		resolved = d.detectAgyCLIBinary()
	}
	fp := statAgyBinaryFingerprint(resolved)

	if !force {
		d.agyProbeMu.Lock()
		cached := d.agyProbeCache
		d.agyProbeMu.Unlock()
		if cached != nil && cached.configuredPath == configured {
			freshMissing := fp == nil && cached.fingerprint == nil && time.Since(cached.checkedAt) < 2*time.Second
			sameBin := fp != nil && cached.fingerprint != nil && *fp == *cached.fingerprint
			if freshMissing || sameBin {
				return agyLocalInspectResult{
					ConfiguredPath:     configured,
					UsesConfiguredPath: configured != "" && resolved != "" && strings.EqualFold(filepath.Clean(configured), filepath.Clean(resolved)),
					ResolvedPath:       resolved,
					Ready:              cached.ready,
					State:              cached.state,
					InstalledVersion:   cached.installedVersion,
				}
			}
		}
	}

	ready := false
	state := "missing"
	installedVer := ""
	if resolved != "" {
		if v, parsed, ok := d.probeAgyBinaryVersion(ctx, resolved, agCLIVersionTimeout); ok {
			installedVer = v
			if isAgyCLIVersionCompatible(parsed) {
				ready = true
				state = "ready"
			} else {
				state = "outdated"
			}
		} else {
			state = "probe_failed"
		}
	}

	d.agyProbeMu.Lock()
	d.agyProbeCache = &agyCLIProbeCache{
		checkedAt:        time.Now(),
		configuredPath:   configured,
		fingerprint:      fp,
		ready:            ready,
		state:            state,
		installedVersion: installedVer,
	}
	d.agyProbeMu.Unlock()

	return agyLocalInspectResult{
		ConfiguredPath:     configured,
		UsesConfiguredPath: configured != "" && resolved != "" && strings.EqualFold(filepath.Clean(configured), filepath.Clean(resolved)),
		ResolvedPath:       resolved,
		Ready:              ready,
		State:              state,
		InstalledVersion:   installedVer,
	}
}

// isSpuriousAGSubscriptionError 对齐 cockpit-tools：当账号已成功拉回有效模型配额时，过滤旧接口偶发返回的假 SUBSCRIPTION_REQUIRED 误报。
func isSpuriousAGSubscriptionError(err *agGoogleAPIError, quota *model.AntigravityQuota) bool {
	if err == nil || quota == nil || len(quota.Models) == 0 {
		return false
	}
	if err.Reason == "SUBSCRIPTION_REQUIRED" {
		return true
	}
	return strings.Contains(strings.ToLower(err.Message), "valid license")
}
