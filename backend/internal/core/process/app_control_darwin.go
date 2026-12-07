//go:build darwin

package process

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func snapshotUnixProcesses() []unixProcEntry {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	outComm, err := exec.CommandContext(ctx, "/bin/ps", "-axo", "pid=,ppid=,comm=").Output()
	if err != nil {
		return nil
	}
	outArgs, _ := exec.CommandContext(ctx, "/bin/ps", "-axo", "pid=,args=").Output()
	return parseDarwinPSOutput(string(outComm), string(outArgs))
}

func resolveDarwinBundleBinary(appBundle string) string {
	macOSDir := filepath.Join(appBundle, "Contents", "MacOS")
	// 优先读取 Info.plist 的 CFBundleExecutable
	if out, err := exec.Command("/usr/libexec/PlistBuddy", "-c", "Print :CFBundleExecutable", filepath.Join(appBundle, "Contents", "Info.plist")).Output(); err == nil {
		if binName := strings.TrimSpace(string(out)); binName != "" {
			cand := filepath.Join(macOSDir, binName)
			if info, sErr := os.Stat(cand); sErr == nil && !info.IsDir() {
				return cand
			}
		}
	}
	entries, err := os.ReadDir(macOSDir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		cand := filepath.Join(macOSDir, e.Name())
		if info, sErr := os.Stat(cand); sErr == nil && info.Mode()&0o111 != 0 {
			return cand
		}
	}
	return ""
}

func resolveLaunchCommandPlatform(opts LaunchDetachedOptions) (string, []string) {
	exe := strings.TrimSpace(opts.Executable)
	if !strings.HasSuffix(strings.ToLower(exe), ".app") {
		return exe, opts.Args
	}
	// 无自定义环境变量与工作目录时优先使用 macOS 原生 `open -n -a`，兼容 LaunchServices 与 Dock
	if len(opts.ExtraEnv) == 0 && len(opts.RemoveEnvKeys) == 0 && strings.TrimSpace(opts.WorkDir) == "" {
		openArgs := []string{"-n", "-a", exe}
		if len(opts.Args) > 0 {
			openArgs = append(openArgs, "--args")
			openArgs = append(openArgs, opts.Args...)
		}
		return "/usr/bin/open", openArgs
	}
	// 需要严格透传多开隔离环境变量时，直接拉起 .app/Contents/MacOS/<binary>
	if bin := resolveDarwinBundleBinary(exe); bin != "" {
		return bin, opts.Args
	}
	openArgs := []string{"-n", "-a", exe}
	if len(opts.Args) > 0 {
		openArgs = append(openArgs, "--args")
		openArgs = append(openArgs, opts.Args...)
	}
	return "/usr/bin/open", openArgs
}

func focusWindowByPIDPlatform(pid uint32) bool {
	if pid == 0 {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	script := fmt.Sprintf(`tell application "System Events" to set frontmost of (first process whose unix id is %d) to true`, pid)
	return exec.CommandContext(ctx, "/usr/bin/osascript", "-e", script).Run() == nil
}

func appleScriptEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}

func launchCommandInTerminalPlatform(workDir string, command string, extraEnv []string, removeEnv []string) error {
	script := buildUnixTerminalShellScript(workDir, command, extraEnv, removeEnv)
	if _, err := os.Stat("/Applications/iTerm.app"); err == nil {
		as := fmt.Sprintf(`tell application "iTerm"
	activate
	create window with default profile command "%s"
end tell`, appleScriptEscape(script))
		cmd := exec.Command("/usr/bin/osascript", "-e", as)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err == nil {
			return nil
		}
	}
	as := fmt.Sprintf(`tell application "Terminal"
	activate
	do script "%s"
end tell`, appleScriptEscape(script))
	cmd := exec.Command("/usr/bin/osascript", "-e", as)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("通过 macOS Terminal 启动命令失败: %s (%w)", strings.TrimSpace(stderr.String()), err)
	}
	return nil
}
