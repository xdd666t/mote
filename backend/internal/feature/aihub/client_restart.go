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

type codexInstallTarget struct {
	InstallKind string // "msix" | "exe" | "none"
	StoreAppID  string
	ExePath     string
	Version     string
}

func clientStatusDetail(detected bool, exePath string, storeAppID string) string {
	hasClient := exePath != "" || storeAppID != ""
	switch {
	case detected && storeAppID != "":
		return "已检测到本机凭据与 Store MSIX 客户端"
	case detected && hasClient:
		return "已检测到本机凭据与客户端"
	case detected:
		return "已检测到本机凭据"
	case storeAppID != "":
		return "已检测到 Store MSIX 客户端（尚未登录）"
	case hasClient:
		return "已检测到客户端（尚未登录）"
	default:
		return "未检测到本机登录态"
	}
}

func (r *Runtime) resolveCodexInstall(customPaths map[string]string) codexInstallTarget {
	custom := ""
	if customPaths != nil {
		custom = strings.TrimSpace(customPaths[PlatformCodex])
	}
	storeInfo, hasStore := r.launcher().DetectCodexStoreApp()

	// 若用户手工填写了非 WindowsApps 路径且文件存在，优先采用该独立可执行文件；
	// 若手工指向了受保护的 WindowsApps\...，自动改走 Store AppUserModelId 激活，彻底规避裸启崩溃。
	if custom != "" && fileExistsRegular(custom) {
		if process.IsWindowsAppsPath(custom) {
			if hasStore && storeInfo.AppUserModelID != "" {
				return codexInstallTarget{
					InstallKind: "msix",
					StoreAppID:  storeInfo.AppUserModelID,
					ExePath:     custom,
					Version:     storeInfo.Version,
				}
			}
		} else {
			return codexInstallTarget{
				InstallKind: "exe",
				ExePath:     custom,
			}
		}
	}

	if hasStore && storeInfo.AppUserModelID != "" {
		return codexInstallTarget{
			InstallKind: "msix",
			StoreAppID:  storeInfo.AppUserModelID,
			ExePath:     storeInfo.MainExePath,
			Version:     storeInfo.Version,
		}
	}

	if exe := r.resolveClientExecutable(PlatformCodex, customPaths); exe != "" {
		if process.IsWindowsAppsPath(exe) && hasStore && storeInfo.AppUserModelID != "" {
			return codexInstallTarget{
				InstallKind: "msix",
				StoreAppID:  storeInfo.AppUserModelID,
				ExePath:     exe,
				Version:     storeInfo.Version,
			}
		}
		return codexInstallTarget{
			InstallKind: "exe",
			ExePath:     exe,
		}
	}
	return codexInstallTarget{InstallKind: "none"}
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
		default:
			candidates = append(candidates, r.resolveNewPlatformExecutableCandidates(platformID, localApp, progFiles, progFiles86)...)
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
		default:
			candidates = append(candidates, r.resolveNewPlatformExecutableCandidates(platformID, "", "", "")...)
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
		default:
			candidates = append(candidates, r.resolveNewPlatformExecutableCandidates(platformID, "", "", "")...)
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
	var pathSubs []string
	switch platformID {
	case PlatformCodex:
		// 仅整树停掉 Codex Desktop 主进程及其位于 WindowsApps 包内的内嵌 codex app-server 子进程，
		// 避免像旧版那样单杀 codex.exe 导致 Electron 主进程爆出 Connection for host ID local not found，
		// 同时不误杀用户在外部终端单独运行的独立 codex CLI。
		names = []string{"Codex.exe", "ChatGPT.exe"}
		pathSubs = []string{`\windowsapps\openai.codex`, `\windowsapps\openai.chatgpt`}
	case "antigravity_ide":
		names = []string{"Antigravity IDE.exe"}
	case "antigravity_desktop":
		names = []string{"Antigravity.exe"}
	case PlatformAntigravity:
		names = []string{"Antigravity IDE.exe", "Antigravity.exe"}
	case PlatformWorkBuddy:
		names = []string{"WorkBuddy.exe", "WorkBuddy-app.exe"}
	default:
		return r.stopNewPlatformClient(ctx, platformID)
	}
	return r.launcher().StopProcessTree(ctx, names, pathSubs, 8*time.Second)
}

func (r *Runtime) launchPlatformClient(ctx context.Context, platformID string) error {
	r.mu.RLock()
	custom := make(map[string]string, len(r.state.Settings.CustomClientPaths))
	for k, v := range r.state.Settings.CustomClientPaths {
		custom[k] = v
	}
	r.mu.RUnlock()

	if platformID == PlatformCodex {
		inst := r.resolveCodexInstall(custom)
		if inst.InstallKind == "msix" && inst.StoreAppID != "" {
			before := make(map[uint32]struct{})
			for _, pid := range r.launcher().FindPIDsByImageNames([]string{"Codex.exe", "ChatGPT.exe"}) {
				before[pid] = struct{}{}
			}
			if err := r.launcher().LaunchStoreApp(ctx, inst.StoreAppID); err != nil {
				return err
			}
			_, _ = r.launcher().WaitForNewProcess(ctx, []string{"Codex.exe", "ChatGPT.exe"}, before, 10*time.Second)
			return nil
		}
		if inst.ExePath == "" {
			return fmt.Errorf("未自动定位到 Codex 客户端（Store MSIX 或可执行文件），可在启动弹框或设置中指定路径（凭据已写入）")
		}
		if process.IsWindowsAppsPath(inst.ExePath) {
			return fmt.Errorf("检测到受保护的 WindowsApps 路径，但未获取到 Store AppUserModelId，请确认 PowerShell 可用后重试（凭据已写入）")
		}
		_, err := r.launcher().LaunchDetachedWithEnv(inst.ExePath, nil, nil, "")
		return err
	}

	exe := r.resolveClientExecutable(platformID, custom)
	if exe == "" {
		return fmt.Errorf("未自动定位到 %s 客户端可执行文件，可在启动弹框或设置中手动指定路径（凭据已写入）", platformID)
	}
	_, err := r.launcher().LaunchDetachedWithEnv(exe, nil, nil, "")
	return err
}

// RestartPlatformClient 按平台与子目标（如 desktop / ide / cli / specified）安全关闭并拉起客户端。
func (r *Runtime) RestartPlatformClient(ctx context.Context, platformID, target string) error {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	tgt := strings.ToLower(strings.TrimSpace(target))

	r.mu.RLock()
	settings := r.state.Settings
	r.mu.RUnlock()

	switch plat {
	case PlatformCodex:
		if tgt == "specified" && strings.TrimSpace(settings.CodexSpecifiedAppPath) != "" {
			specPath := strings.TrimSpace(settings.CodexSpecifiedAppPath)
			if !fileExistsRegular(specPath) {
				return fmt.Errorf("指定客户端路径不存在: %s", specPath)
			}
			if process.IsWindowsAppsPath(specPath) {
				_ = r.stopPlatformClient(ctx, PlatformCodex)
				return r.launchPlatformClient(ctx, PlatformCodex)
			}
			_ = r.launcher().StopProcessTree(ctx, []string{filepath.Base(specPath)}, nil, 6*time.Second)
			_, err := r.launcher().LaunchDetachedWithEnv(specPath, nil, nil, "")
			return err
		}
		_ = r.stopPlatformClient(ctx, PlatformCodex)
		return r.launchPlatformClient(ctx, PlatformCodex)
	case PlatformAntigravity:
		if tgt == "ide" {
			_ = r.stopPlatformClient(ctx, "antigravity_ide")
			return r.launchPlatformClient(ctx, "antigravity_ide")
		}
		if tgt == "desktop" {
			_ = r.stopPlatformClient(ctx, "antigravity_desktop")
			return r.launchPlatformClient(ctx, PlatformAntigravity)
		}
		if tgt == "cli" {
			return r.launchAntigravityCLI("")
		}
		_ = r.stopPlatformClient(ctx, PlatformAntigravity)
		return r.launchPlatformClient(ctx, PlatformAntigravity)
	case PlatformWorkBuddy:
		_ = r.stopPlatformClient(ctx, PlatformWorkBuddy)
		return r.launchPlatformClient(ctx, PlatformWorkBuddy)
	case PlatformTrae:
		key := nonEmptyOr(tgt, PlatformTrae)
		_ = r.stopPlatformClient(ctx, key)
		return r.launchPlatformClient(ctx, key)
	case PlatformQoder:
		key := nonEmptyOr(tgt, PlatformQoder)
		_ = r.stopPlatformClient(ctx, key)
		return r.launchPlatformClient(ctx, key)
	case PlatformKiro:
		_ = r.stopPlatformClient(ctx, PlatformKiro)
		return r.launchPlatformClient(ctx, PlatformKiro)
	case PlatformCursor:
		_ = r.stopPlatformClient(ctx, PlatformCursor)
		return r.launchPlatformClient(ctx, PlatformCursor)
	default:
		return fmt.Errorf("不支持的平台: %s", platformID)
	}
}

func (r *Runtime) launchAntigravityCLI(workDir string) error {
	cliCmd := "agy"
	if bin := r.detectAgyCLIBinary(); bin != "" {
		cliCmd = "& " + "'" + strings.ReplaceAll(bin, "'", "''") + "'"
	}
	return r.launcher().LaunchInTerminal(workDir, cliCmd, nil)
}

func fileExistsRegular(p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
