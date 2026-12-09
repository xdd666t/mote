package desktophost

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	mygoProbeDirPrefix = ".mygo-update-"
	mygoOldEntryMarker = ".old-"
)

// CleanupStaleUpdateDirs 清理当前桌面可执行文件所在目录及其父目录中遗留的 MyGo 自更新临时目录与旧文件。
// 应在进程取得单实例锁后启动阶段、每次热更新结束以及应用退出收尾时调用，避免异常中断或 Windows 文件锁留下残留目录。
func CleanupStaleUpdateDirs() int {
	exePath, err := os.Executable()
	if err != nil || strings.TrimSpace(exePath) == "" {
		return 0
	}
	return cleanupStaleUpdateDirsForExe(exePath)
}

// resolveUpdateTargetDir 归一化 MyGo 热更新的安装根目录：
// macOS `.app` bundle（如 `/Applications/Mote.app/Contents/MacOS/Mote`）的更新目标是 `.app` 目录本身，
// 其 staged 更新目录位于父目录 `/Applications/.Mote.app.update-*`；其他平台为可执行文件所在目录。
func resolveUpdateTargetDir(exePath string) string {
	clean := filepath.Clean(strings.TrimSpace(exePath))
	if clean == "" || clean == "." {
		return ""
	}
	norm := filepath.ToSlash(clean)
	lower := strings.ToLower(norm)
	if idx := strings.Index(lower, ".app/contents/macos/"); idx > 0 {
		return filepath.Clean(filepath.FromSlash(norm[:idx+4]))
	}
	return filepath.Clean(filepath.Dir(clean))
}

func cleanupStaleUpdateDirsForExe(exePath string) int {
	resolved := strings.TrimSpace(exePath)
	if resolved == "" {
		return 0
	}
	if realPath, err := filepath.EvalSymlinks(resolved); err == nil && strings.TrimSpace(realPath) != "" {
		resolved = realPath
	}
	targetDir := resolveUpdateTargetDir(resolved)
	if targetDir == "" {
		return 0
	}
	parentDir := filepath.Clean(filepath.Dir(targetDir))
	baseName := filepath.Base(targetDir)

	removed := 0
	if baseName != "" && baseName != "." && baseName != string(filepath.Separator) && parentDir != targetDir {
		updatePrefix := "." + baseName + ".update-"
		if entries, err := os.ReadDir(parentDir); err == nil {
			for _, entry := range entries {
				// 仅清理真实目录，绝不跟随符号链接或误删普通文件。
				if entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() {
					continue
				}
				name := entry.Name()
				if strings.HasPrefix(name, updatePrefix) || strings.HasPrefix(name, mygoProbeDirPrefix) {
					if removeAllWithRetry(filepath.Join(parentDir, name), 3) == nil {
						removed++
					}
				}
			}
		}
	}

	// 同步兜底清理安装目录内残留的 .*.old-* 旧二进制/目录（Windows Defender 瞬时占用可能阻止 mygo 首次删除）。
	if entries, err := os.ReadDir(targetDir); err == nil {
		for _, entry := range entries {
			if entry.Type()&os.ModeSymlink != 0 {
				continue
			}
			name := entry.Name()
			if strings.HasPrefix(name, ".") && strings.Contains(name, mygoOldEntryMarker) {
				if removeAllWithRetry(filepath.Join(targetDir, name), 3) == nil {
					removed++
				}
			}
		}
	}

	return removed
}

func removeAllWithRetry(path string, attempts int) error {
	if attempts < 1 {
		attempts = 1
	}
	var lastErr error
	for i := 0; i < attempts; i++ {
		if err := os.RemoveAll(path); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if _, statErr := os.Lstat(path); os.IsNotExist(statErr) {
			return nil
		}
		if i+1 < attempts {
			time.Sleep(time.Duration(i+1) * 50 * time.Millisecond)
		}
	}
	return lastErr
}
