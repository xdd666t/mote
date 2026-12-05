package aihub

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"mote/backend/internal/core/process"
)

func clientStatusDetail(detected bool, exePath string) string {
	switch {
	case detected && exePath != "":
		return "已检测到本机凭据与客户端"
	case detected:
		return "已检测到本机凭据"
	case exePath != "":
		return "已检测到客户端（尚未登录）"
	default:
		return "未检测到本机登录态"
	}
}

func (r *Runtime) resolveClientExecutable(platformID string, customPaths map[string]string) string {
	if customPaths != nil {
		if custom := strings.TrimSpace(customPaths[platformID]); custom != "" && fileExistsRegular(custom) {
			return custom
		}
	}
	var candidates []string
	switch runtime.GOOS {
	case "windows":
		progFiles := ""
		progFiles86 := ""
		if !r.isolatedHost {
			progFiles = strings.TrimSpace(os.Getenv("PROGRAMFILES"))
			progFiles86 = strings.TrimSpace(os.Getenv("PROGRAMFILES(X86)"))
		}
		localApp := r.localAppDir
		switch platformID {
		case PlatformCodex:
			if localApp != "" {
				candidates = append(candidates,
					filepath.Join(localApp, "Programs", "Codex", "Codex.exe"),
					filepath.Join(localApp, "Programs", "ChatGPT", "ChatGPT.exe"),
				)
			}
			if progFiles != "" {
				candidates = append(candidates,
					filepath.Join(progFiles, "Codex", "Codex.exe"),
					filepath.Join(progFiles, "ChatGPT", "ChatGPT.exe"),
				)
			}
		case "antigravity_ide":
			if localApp != "" {
				candidates = append(candidates, filepath.Join(localApp, "Programs", "Antigravity IDE", "Antigravity IDE.exe"))
			}
			if progFiles != "" {
				candidates = append(candidates, filepath.Join(progFiles, "Antigravity IDE", "Antigravity IDE.exe"))
			}
		case PlatformAntigravity:
			if localApp != "" {
				candidates = append(candidates,
					filepath.Join(localApp, "Programs", "Antigravity", "Antigravity.exe"),
					filepath.Join(localApp, "Antigravity", "Antigravity.exe"),
					filepath.Join(localApp, "Programs", "Antigravity IDE", "Antigravity IDE.exe"),
				)
			}
			if progFiles != "" {
				candidates = append(candidates,
					filepath.Join(progFiles, "Antigravity", "Antigravity.exe"),
					filepath.Join(progFiles, "Antigravity IDE", "Antigravity IDE.exe"),
				)
			}
		case PlatformWorkBuddy:
			if localApp != "" {
				candidates = append(candidates,
					filepath.Join(localApp, "Programs", "WorkBuddy", "WorkBuddy.exe"),
					filepath.Join(localApp, "WorkBuddy", "WorkBuddy.exe"),
				)
			}
			if progFiles != "" {
				candidates = append(candidates, filepath.Join(progFiles, "WorkBuddy", "WorkBuddy.exe"))
			}
			if progFiles86 != "" {
				candidates = append(candidates, filepath.Join(progFiles86, "WorkBuddy", "WorkBuddy.exe"))
			}
		}
	case "darwin":
		if r.isolatedHost {
			return ""
		}
		switch platformID {
		case PlatformCodex:
			candidates = []string{"/Applications/Codex.app/Contents/MacOS/Codex"}
		case "antigravity_ide":
			candidates = []string{"/Applications/Antigravity IDE.app/Contents/MacOS/Electron"}
		case PlatformAntigravity:
			candidates = []string{
				"/Applications/Antigravity.app/Contents/MacOS/Electron",
				"/Applications/Antigravity IDE.app/Contents/MacOS/Electron",
			}
		case PlatformWorkBuddy:
			candidates = []string{
				"/Applications/WorkBuddy.app/Contents/MacOS/WorkBuddy",
				"/Applications/WorkBuddy.app/Contents/MacOS/Electron",
			}
		}
	default:
		if r.isolatedHost {
			return ""
		}
		switch platformID {
		case PlatformAntigravity, "antigravity_ide":
			candidates = []string{"/usr/bin/antigravity", "/opt/antigravity/antigravity"}
		case PlatformWorkBuddy:
			candidates = []string{"/usr/bin/workbuddy", "/usr/local/bin/workbuddy", "/opt/workbuddy/workbuddy"}
		}
	}
	for _, cand := range candidates {
		if fileExistsRegular(cand) {
			return cand
		}
	}
	return ""
}

func (r *Runtime) stopPlatformClient(ctx context.Context, platformID string) error {
	var names []string
	switch platformID {
	case PlatformCodex:
		names = []string{"Codex.exe", "codex.exe"}
	case "antigravity_ide":
		names = []string{"Antigravity IDE.exe"}
	case "antigravity_desktop":
		names = []string{"Antigravity.exe"}
	case PlatformAntigravity:
		names = []string{"Antigravity IDE.exe", "Antigravity.exe"}
	case PlatformWorkBuddy:
		names = []string{"WorkBuddy.exe", "WorkBuddy-app.exe"}
	default:
		return nil
	}
	return process.GracefulStopByImageNames(ctx, names, 4*time.Second)
}

func (r *Runtime) launchPlatformClient(platformID string) error {
	r.mu.RLock()
	custom := make(map[string]string, len(r.state.Settings.CustomClientPaths))
	for k, v := range r.state.Settings.CustomClientPaths {
		custom[k] = v
	}
	r.mu.RUnlock()

	exe := r.resolveClientExecutable(platformID, custom)
	if exe == "" {
		return fmt.Errorf("未自动定位到 %s 客户端可执行文件，可在设置中手动指定路径（凭据已写入）", platformID)
	}
	_, err := process.LaunchDetached(exe, nil)
	return err
}

// RestartPlatformClient 按平台与子目标（如 desktop / ide / specified）安全关闭并拉起客户端。
func (r *Runtime) RestartPlatformClient(ctx context.Context, platformID, target string) error {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	tgt := strings.ToLower(strings.TrimSpace(target))

	r.mu.RLock()
	settings := r.state.Settings
	r.mu.RUnlock()

	switch plat {
	case PlatformCodex:
		if tgt == "specified" && strings.TrimSpace(settings.CodexSpecifiedAppPath) != "" {
			if !fileExistsRegular(settings.CodexSpecifiedAppPath) {
				return fmt.Errorf("指定客户端路径不存在: %s", settings.CodexSpecifiedAppPath)
			}
			_ = process.GracefulStopByExecutablePath(ctx, settings.CodexSpecifiedAppPath, 4*time.Second)
			_, err := process.LaunchDetached(settings.CodexSpecifiedAppPath, nil)
			return err
		}
		_ = r.stopPlatformClient(ctx, PlatformCodex)
		return r.launchPlatformClient(PlatformCodex)
	case PlatformAntigravity:
		if tgt == "ide" {
			_ = r.stopPlatformClient(ctx, "antigravity_ide")
			return r.launchPlatformClient("antigravity_ide")
		}
		if tgt == "desktop" {
			_ = r.stopPlatformClient(ctx, "antigravity_desktop")
			return r.launchPlatformClient(PlatformAntigravity)
		}
		_ = r.stopPlatformClient(ctx, PlatformAntigravity)
		return r.launchPlatformClient(PlatformAntigravity)
	case PlatformWorkBuddy:
		_ = r.stopPlatformClient(ctx, PlatformWorkBuddy)
		return r.launchPlatformClient(PlatformWorkBuddy)
	default:
		return fmt.Errorf("不支持的平台: %s", platformID)
	}
}

func fileExistsRegular(p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
