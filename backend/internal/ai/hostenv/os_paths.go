package hostenv

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"mote/backend/internal/core/platform"
)

// AppTargetExists 检查桌面客户端可执行文件是否存在；macOS 下同时允许 .app 应用包目录。
func AppTargetExists(p string) bool {
	clean := strings.TrimSpace(p)
	if clean == "" {
		return false
	}
	info, err := os.Stat(clean)
	if err != nil {
		return false
	}
	if runtime.GOOS == "darwin" && strings.HasSuffix(strings.ToLower(clean), ".app") {
		return info.IsDir()
	}
	return !info.IsDir()
}

// FindDesktopApp 按当前 OS 探测 macOS .app 应用包或 Linux 可执行文件（遵循 isolated 单测宿主机隔离）。
func FindDesktopApp(homeDir string, isolated bool, macAppNames []string, linuxBins []string, linuxExtraPaths []string) string {
	switch runtime.GOOS {
	case "darwin":
		var dirs []string
		if !isolated {
			dirs = append(dirs, "/Applications")
		}
		if strings.TrimSpace(homeDir) != "" {
			dirs = append(dirs, filepath.Join(homeDir, "Applications"))
		}
		for _, dir := range dirs {
			for _, app := range macAppNames {
				name := strings.TrimSpace(app)
				if name == "" {
					continue
				}
				if !strings.HasSuffix(strings.ToLower(name), ".app") {
					name += ".app"
				}
				cand := filepath.Join(dir, name)
				if AppTargetExists(cand) {
					return cand
				}
			}
		}
		return ""
	case "linux":
		var hints []string
		if strings.TrimSpace(homeDir) != "" {
			for _, bin := range linuxBins {
				b := strings.TrimSpace(bin)
				if b != "" {
					hints = append(hints, filepath.Join(homeDir, ".local", "bin", b))
				}
			}
		}
		if !isolated {
			hints = append(hints, linuxExtraPaths...)
			return platform.FindExecutable(linuxBins, hints)
		}
		for _, h := range hints {
			if AppTargetExists(h) {
				return h
			}
		}
		return ""
	default:
		return ""
	}
}

// IsElectronSafeStorageReady 判断目标 Electron 用户数据目录是否具备安全存储写回前提。
// Windows 依赖目录内 Local State DPAPI 密钥文件；macOS/Linux 使用系统 Keychain / Secret Service，目录存在即可。
func IsElectronSafeStorageReady(dataRoot string) bool {
	clean := strings.TrimSpace(dataRoot)
	if clean == "" {
		return false
	}
	if runtime.GOOS == "windows" {
		return FileExistsRegular(filepath.Join(clean, "Local State"))
	}
	info, err := os.Stat(clean)
	return err == nil && info.IsDir()
}

// OSImageNames 在非 Windows 平台自动剥离 .exe 后缀并去重，保障进程探测与停止兼容三端。
func OSImageNames(names ...string) []string {
	if runtime.GOOS == "windows" {
		return names
	}
	seen := make(map[string]struct{}, len(names))
	out := make([]string, 0, len(names))
	for _, n := range names {
		clean := strings.TrimSpace(n)
		low := strings.ToLower(clean)
		if strings.HasSuffix(low, ".exe") {
			clean = clean[:len(clean)-4]
		}
		if clean == "" {
			continue
		}
		key := strings.ToLower(clean)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, clean)
	}
	return out
}

// ResolveOSUserDataDirs 解析当前操作系统标准应用配置目录（AppData）与本地数据目录（LocalApp）。
func ResolveOSUserDataDirs(home string, isolated bool) (appData string, localApp string) {
	switch runtime.GOOS {
	case "darwin":
		if home != "" {
			appData = filepath.Join(home, "Library", "Application Support")
			localApp = filepath.Join(home, "Library", "Application Support")
		}
	case "linux":
		if !isolated {
			appData = strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME"))
			localApp = strings.TrimSpace(os.Getenv("XDG_DATA_HOME"))
		}
		if appData == "" && home != "" {
			appData = filepath.Join(home, ".config")
		}
		if localApp == "" && home != "" {
			localApp = filepath.Join(home, ".local", "share")
		}
	default:
		if !isolated {
			appData = strings.TrimSpace(os.Getenv("APPDATA"))
			localApp = strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
		}
		if appData == "" && home != "" {
			appData = filepath.Join(home, "AppData", "Roaming")
		}
		if localApp == "" && home != "" {
			localApp = filepath.Join(home, "AppData", "Local")
		}
	}
	return appData, localApp
}

// OSCredentialStoreLabel 返回当前操作系统凭据库的人类可读展示名称。
func OSCredentialStoreLabel() string {
	switch runtime.GOOS {
	case "darwin":
		return "macOS Keychain"
	case "linux":
		return "Linux Secret Service"
	default:
		return "Windows 凭据管理器"
	}
}
