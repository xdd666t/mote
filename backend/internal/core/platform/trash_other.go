//go:build !windows

package platform

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// MoveToTrash 在 macOS 使用 ~/.Trash，在 Linux 按 FreeDesktop Trash 规范移至 $XDG_DATA_HOME/Trash（含 .trashinfo 元数据）。
func MoveToTrash(paths []string) error {
	home := UserHomeDir()
	if home == "" {
		return fmt.Errorf("无法定位用户目录以执行回收站移动")
	}

	var filesDir, infoDir string
	if runtime.GOOS == "darwin" {
		filesDir = filepath.Join(home, ".Trash")
	} else {
		xdgData := strings.TrimSpace(os.Getenv("XDG_DATA_HOME"))
		if xdgData == "" {
			xdgData = filepath.Join(home, ".local", "share")
		}
		filesDir = filepath.Join(xdgData, "Trash", "files")
		infoDir = filepath.Join(xdgData, "Trash", "info")
	}
	if err := os.MkdirAll(filesDir, 0o755); err != nil {
		return err
	}
	if infoDir != "" {
		if err := os.MkdirAll(infoDir, 0o755); err != nil {
			return err
		}
	}

	for _, raw := range paths {
		clean := filepath.Clean(strings.TrimSpace(raw))
		if clean == "" || clean == "." {
			continue
		}
		absPath, err := filepath.Abs(clean)
		if err == nil {
			clean = absPath
		}
		if _, err := os.Stat(clean); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return err
		}
		baseName := filepath.Base(clean)
		destName := baseName
		dest := filepath.Join(filesDir, destName)
		if _, existsErr := os.Stat(dest); existsErr == nil {
			destName = fmt.Sprintf("%d_%s", time.Now().UnixNano(), baseName)
			dest = filepath.Join(filesDir, destName)
		}
		if err := os.Rename(clean, dest); err != nil {
			return fmt.Errorf("移入回收站失败 (%s): %w", baseName, err)
		}
		if infoDir != "" {
			escapedPath := strings.ReplaceAll(url.PathEscape(clean), "%2F", "/")
			infoBody := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n", escapedPath, time.Now().Format("2006-01-02T15:04:05"))
			_ = os.WriteFile(filepath.Join(infoDir, destName+".trashinfo"), []byte(infoBody), 0o600)
		}
	}
	return nil
}

// BroadcastEnvironmentChange 在非 Windows 平台为空操作。
func BroadcastEnvironmentChange() {}
