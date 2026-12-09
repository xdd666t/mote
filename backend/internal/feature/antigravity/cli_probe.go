package antigravity

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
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

func (p *Plugin) defaultAgyCLIInstallPath() string {
	if p.svc.Host == nil {
		return ""
	}
	if runtime.GOOS == "windows" {
		if strings.TrimSpace(p.svc.Host.LocalAppDir()) == "" {
			return ""
		}
		return filepath.Join(p.svc.Host.LocalAppDir(), "agy", "bin", "agy.exe")
	}
	if strings.TrimSpace(p.svc.Host.HomeDir()) == "" {
		return ""
	}
	return filepath.Join(p.svc.Host.HomeDir(), ".local", "bin", "agy")
}

func (p *Plugin) configuredAgyCLIPath(ctx context.Context) string {
	if p.svc.Store == nil {
		return ""
	}
	gs := p.svc.Store.GetGlobalSettings(ctx)
	if gs.CustomClientPaths == nil {
		return ""
	}
	return strings.TrimSpace(gs.CustomClientPaths["antigravity_cli"])
}

func (p *Plugin) detectAgyCLIBinary() string {
	if configured := p.configuredAgyCLIPath(context.Background()); configured != "" && hostenv.FileExistsRegular(configured) {
		return configured
	}
	if defPath := p.defaultAgyCLIInstallPath(); defPath != "" && hostenv.FileExistsRegular(defPath) {
		return defPath
	}
	if p.svc.Host != nil && runtime.GOOS != "windows" {
		if home := strings.TrimSpace(p.svc.Host.HomeDir()); home != "" {
			if hubBin := filepath.Join(home, ".gemini", "bin", "agy"); hostenv.FileExistsRegular(hubBin) {
				return hubBin
			}
		}
	}
	if p.svc.Host != nil && p.svc.Host.IsolatedHost() {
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
				if cand := filepath.Join(trimmed, name); hostenv.FileExistsRegular(cand) {
					return cand
				}
			}
		}
	}
	if runtime.GOOS == "darwin" {
		for _, cand := range []string{"/opt/homebrew/bin/agy", "/usr/local/bin/agy"} {
			if hostenv.FileExistsRegular(cand) {
				return cand
			}
		}
	}
	for _, root := range p.installRoots(context.Background()) {
		for _, sub := range []string{filepath.Join("Contents", "Resources", "bin"), "bin", filepath.Join("resources", "bin"), ""} {
			for _, name := range names {
				if cand := filepath.Join(root, sub, name); hostenv.FileExistsRegular(cand) {
					return cand
				}
			}
		}
	}
	return ""
}

func (p *Plugin) invalidateAgyProbeCache() {
	p.agyProbeMu.Lock()
	p.agyProbeCache = nil
	p.agyProbeMu.Unlock()
}

func statAgyBinaryFingerprint(path string) *agyBinaryFingerprint {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return nil
	}
	return &agyBinaryFingerprint{path: path, size: st.Size(), modUnix: st.ModTime().UnixNano()}
}

func (p *Plugin) probeAgyBinaryVersion(ctx context.Context, binary string, timeout time.Duration) (string, [3]int, bool) {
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
		"HOME=" + tmpHome, "USERPROFILE=" + tmpHome, "TMPDIR=" + tmpHome, "TMP=" + tmpHome, "TEMP=" + tmpHome,
		"AGY_CLI_NONINTERACTIVE_HEADLESS=1", "AGY_CLI_DISABLE_AUTO_UPDATE=true",
	}
	res, runErr := p.getAgyCLIRunner()(pCtx, binary, []string{"--version"}, tmpHome, extraEnv, nil)
	if runErr != nil || res.ExitCode != 0 {
		return "", [3]int{}, false
	}
	if v, parsed, ok := parseAgyCLIVersion(res.Stdout); ok {
		return v, parsed, true
	}
	return parseAgyCLIVersion(res.Stderr)
}

func (p *Plugin) inspectLocalAgyCLI(ctx context.Context, force bool) agyLocalInspectResult {
	configured := p.configuredAgyCLIPath(ctx)
	resolved := strings.TrimSpace(p.AgyBinaryOverride)
	if resolved == "" {
		resolved = p.detectAgyCLIBinary()
	}
	fp := statAgyBinaryFingerprint(resolved)

	if !force {
		p.agyProbeMu.Lock()
		cached := p.agyProbeCache
		p.agyProbeMu.Unlock()
		if cached != nil && cached.configuredPath == configured {
			freshMissing := fp == nil && cached.fingerprint == nil && time.Since(cached.checkedAt) < 2*time.Second
			sameBin := fp != nil && cached.fingerprint != nil && *fp == *cached.fingerprint
			if freshMissing || sameBin {
				return agyLocalInspectResult{
					ConfiguredPath:     configured,
					UsesConfiguredPath: configured != "" && resolved != "" && strings.EqualFold(filepath.Clean(configured), filepath.Clean(resolved)),
					ResolvedPath:       resolved, Ready: cached.ready, State: cached.state, InstalledVersion: cached.installedVersion,
				}
			}
		}
	}

	ready, state, installedVer := false, "missing", ""
	if resolved != "" {
		if v, parsed, ok := p.probeAgyBinaryVersion(ctx, resolved, agCLIVersionTimeout); ok {
			installedVer = v
			if isAgyCLIVersionCompatible(parsed) {
				ready, state = true, "ready"
			} else {
				state = "outdated"
			}
		} else {
			state = "probe_failed"
		}
	}
	p.agyProbeMu.Lock()
	p.agyProbeCache = &agyCLIProbeCache{
		checkedAt: time.Now(), configuredPath: configured, fingerprint: fp,
		ready: ready, state: state, installedVersion: installedVer,
	}
	p.agyProbeMu.Unlock()
	return agyLocalInspectResult{
		ConfiguredPath:     configured,
		UsesConfiguredPath: configured != "" && resolved != "" && strings.EqualFold(filepath.Clean(configured), filepath.Clean(resolved)),
		ResolvedPath:       resolved, Ready: ready, State: state, InstalledVersion: installedVer,
	}
}

func (p *Plugin) detectInstalledIDEVersion() string {
	if p.svc.Host != nil && p.svc.Host.IsolatedHost() {
		return agDefaultIDEVersion
	}
	for _, root := range p.installRoots(context.Background()) {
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

func (p *Plugin) detectInstalledGoogleAuthLibVersion() string {
	if p.svc.Host != nil && p.svc.Host.IsolatedHost() {
		return agDefaultNodeClientVer
	}
	for _, root := range p.installRoots(context.Background()) {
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
