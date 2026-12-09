package qoder

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
)

const (
	qoderCNMacIDEBundleID = "com.aliyun.lingma.ide"
	qoderGLMacIDEBundleID = "com.qoder.ide"
)

var qoderPlistBundleIDRe = regexp.MustCompile(`(?s)<key>\s*CFBundleIdentifier\s*</key>\s*<string>\s*([^<\s]+)\s*</string>`)

func readQoderMacBundleID(appBundle string) string {
	raw, err := os.ReadFile(filepath.Join(appBundle, "Contents", "Info.plist"))
	if err != nil {
		return ""
	}
	m := qoderPlistBundleIDRe.FindSubmatch(raw)
	if len(m) != 2 {
		return ""
	}
	return strings.TrimSpace(string(m[1]))
}

// resolvePortableOrDefaultIDEDataRoot 按官方顺序解析 Qoder / Qoder CN IDE 数据目录：
// VSCODE_PORTABLE -> 便携目录 (qoder-portable-data / data) -> VSCODE_APPDATA -> 默认 AppData。
func resolvePortableOrDefaultIDEDataRoot(ch, exePath string, host spi.HostServices) string {
	spec := specForChannel(ch)
	isolated := host == nil || host.IsolatedHost()
	if portable := resolveQoderPortableUserData(exePath, isolated); portable != "" {
		return portable
	}
	if !isolated {
		if envAppData := strings.TrimSpace(os.Getenv("VSCODE_APPDATA")); envAppData != "" {
			return filepath.Join(envAppData, spec.IDEDataDir)
		}
	}
	if host == nil {
		return spec.IDEDataDir
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(host.HomeDir(), "Library", "Application Support", spec.IDEDataDir)
	case "linux":
		return filepath.Join(host.HomeDir(), ".config", spec.IDEDataDir)
	default:
		return filepath.Join(host.AppDataDir(), spec.IDEDataDir)
	}
}

func resolveQoderPortableUserData(exePath string, isolated bool) string {
	var portableDir string
	if !isolated {
		if envPort := strings.TrimSpace(os.Getenv("VSCODE_PORTABLE")); envPort != "" {
			portableDir = envPort
		}
	}
	var prodPath string
	trimmedExe := strings.TrimSpace(exePath)
	if trimmedExe != "" {
		if strings.HasSuffix(strings.ToLower(trimmedExe), ".app") {
			prodPath = filepath.Join(trimmedExe, "Contents", "Resources", "app", "product.json")
			if portableDir == "" {
				portableDir = filepath.Join(filepath.Dir(trimmedExe), "qoder-portable-data")
			}
		} else {
			installDir := filepath.Dir(trimmedExe)
			prodPath = filepath.Join(installDir, "resources", "app", "product.json")
			if portableDir == "" {
				portableDir = filepath.Join(installDir, "data")
			}
		}
	}
	if portableDir == "" {
		return ""
	}
	st, err := os.Stat(portableDir)
	if err != nil || !st.IsDir() {
		return ""
	}
	// product.json 含 "target" 字段时官方禁用便携目录
	if prodPath != "" {
		if raw, err := os.ReadFile(prodPath); err == nil {
			var prod map[string]any
			if json.Unmarshal(raw, &prod) == nil && prod != nil {
				if _, hasTarget := prod["target"]; hasTarget {
					return ""
				}
			}
		}
	}
	return filepath.Join(portableDir, "user-data")
}

func (p *Plugin) resolveIDEExecutableForChannel(ch string, customPaths map[string]string) spi.ExecutableTarget {
	spec := specForChannel(ch)
	if !spec.IsCN {
		return p.resolveChannelExecutable(ChannelGlobal, customPaths)
	}
	if customPaths != nil {
		if c := strings.TrimSpace(customPaths["qoder_cn_ide"]); c != "" && hostenv.AppTargetExists(c) {
			return spi.ExecutableTarget{InstallKind: "exe", ExePath: c}
		}
	}
	if p.svc.Host == nil {
		return spi.ExecutableTarget{InstallKind: "none"}
	}
	if runtime.GOOS == "darwin" {
		roots := []string{filepath.Join(p.svc.Host.HomeDir(), "Applications")}
		if !p.svc.Host.IsolatedHost() {
			roots = append([]string{"/Applications"}, roots...)
		}
		for _, root := range roots {
			cand := filepath.Join(root, "Qoder CN IDE.app")
			if hostenv.AppTargetExists(cand) {
				bid := readQoderMacBundleID(cand)
				if bid == "" || strings.EqualFold(bid, qoderCNMacIDEBundleID) {
					return spi.ExecutableTarget{InstallKind: "exe", ExePath: cand}
				}
			}
		}
		return spi.ExecutableTarget{InstallKind: "none"}
	}
	if runtime.GOOS == "windows" {
		local := p.svc.Host.LocalAppDir()
		for _, cand := range []string{
			filepath.Join(local, "Programs", "Qoder CN IDE", "Qoder CN IDE.exe"),
			filepath.Join(local, "Programs", "Qoder CN", "Qoder CN IDE.exe"),
			filepath.Join(local, "Qoder CN IDE", "Qoder CN IDE.exe"),
		} {
			if hostenv.FileExistsRegular(cand) {
				return spi.ExecutableTarget{InstallKind: "exe", ExePath: cand}
			}
		}
	}
	return p.resolveChannelExecutable(ChannelCN, customPaths)
}

func (p *Plugin) detectCLIBinaryForChannel(ch string, customPaths map[string]string) string {
	spec := specForChannel(ch)
	key := "qoder_cli"
	if spec.IsCN {
		key = "qoder_cn_cli"
	}
	if customPaths != nil {
		if c := strings.TrimSpace(customPaths[key]); c != "" && hostenv.FileExistsRegular(c) {
			return c
		}
	}
	var names []string
	switch {
	case spec.IsCN && runtime.GOOS == "windows":
		names = []string{"qoderclicn.exe", "qoderclicn.cmd"}
	case spec.IsCN:
		names = []string{"qoderclicn", "qodercn"}
	case runtime.GOOS == "windows":
		names = []string{"qodercli.exe", "qodercli.cmd"}
	default:
		names = []string{"qodercli", "qoder"}
	}
	var dirs []string
	if p.svc.Host != nil && p.svc.Host.HomeDir() != "" {
		home := p.svc.Host.HomeDir()
		dirs = append(dirs,
			filepath.Join(home, spec.CLIDir, "entry"),
			filepath.Join(home, spec.CLIDir, "bin"),
		)
		// #3352: 扫描 ~/.qoder-versions/<ver> 与 ~/.qoder-cn-versions/<ver>（按版本倒序优先最新）
		verRootName := ".qoder-versions"
		if spec.IsCN {
			verRootName = ".qoder-cn-versions"
		}
		if entries, err := os.ReadDir(filepath.Join(home, verRootName)); err == nil && len(entries) > 0 {
			var vers []string
			for _, e := range entries {
				if e.IsDir() {
					vers = append(vers, e.Name())
				}
			}
			sort.Slice(vers, func(i, j int) bool { return vers[i] > vers[j] })
			for _, v := range vers {
				dirs = append(dirs,
					filepath.Join(home, verRootName, v, "bin"),
					filepath.Join(home, verRootName, v),
				)
			}
		}
		dirs = append(dirs, filepath.Join(home, ".local", "bin"))
	}
	if runtime.GOOS != "windows" {
		home := ""
		isolated := false
		if p.svc.Host != nil {
			home = p.svc.Host.HomeDir()
			isolated = p.svc.Host.IsolatedHost()
		}
		dirs = append(dirs, hostenv.ResolveUnixCLICandidateDirs(home, isolated)...)
	} else if p.svc.Host == nil || !p.svc.Host.IsolatedHost() {
		dirs = append(dirs, filepath.SplitList(os.Getenv("PATH"))...)
	}
	for _, d := range dirs {
		if strings.TrimSpace(d) == "" {
			continue
		}
		for _, n := range names {
			cand := filepath.Join(d, n)
			if hostenv.FileExistsRegular(cand) {
				return cand
			}
		}
	}
	return ""
}

func (p *Plugin) launchCLIChannel(ch string, customPaths map[string]string, workDir string) error {
	bin := p.detectCLIBinaryForChannel(ch, customPaths)
	if bin == "" {
		return fmt.Errorf("未检测到 %s CLI（请在设置中配置 CLI 路径）", specForChannel(ch).DisplayName)
	}
	return p.svc.Host.Launcher().LaunchInTerminal(workDir, `"`+bin+`"`, nil)
}
