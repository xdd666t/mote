//go:build windows

package process

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	winDetachedProcess     = 0x00000008
	winCreateNewProcGroup  = 0x00000200
)

func configureDetachedCommand(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: winDetachedProcess | winCreateNewProcGroup,
	}
}

func gracefulStopPlatform(ctx context.Context, imageNames []string, timeout time.Duration) error {
	want := make(map[string]struct{}, len(imageNames))
	for _, n := range imageNames {
		if trimmed := strings.ToLower(strings.TrimSpace(n)); trimmed != "" {
			want[trimmed] = struct{}{}
		}
	}
	pids := findWindowsPIDsByNames(want)
	if len(pids) == 0 {
		return nil
	}

	// 先发温和 WM_CLOSE（不加 /F），让 Electron / IDE 正常刷盘退出
	for _, pid := range pids {
		cmd := exec.CommandContext(ctx, "taskkill", "/PID", strconv.FormatUint(uint64(pid), 10))
		configurePlatformCommand(cmd)
		_ = cmd.Run()
	}

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if len(findWindowsPIDsByNames(want)) == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}

	// 超时仍未退出的残留进程执行强制清理
	for _, pid := range findWindowsPIDsByNames(want) {
		if h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid); err == nil {
			_ = windows.TerminateProcess(h, 1)
			_ = windows.CloseHandle(h)
		}
	}
	time.Sleep(250 * time.Millisecond)
	return nil
}

func isAnyImageRunningPlatform(imageNames []string) bool {
	want := make(map[string]struct{}, len(imageNames))
	for _, n := range imageNames {
		if trimmed := strings.ToLower(strings.TrimSpace(n)); trimmed != "" {
			want[trimmed] = struct{}{}
		}
	}
	return len(findWindowsPIDsByNames(want)) > 0
}

func findWindowsPIDsByNames(want map[string]struct{}) []uint32 {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err = windows.Process32First(snap, &entry); err != nil {
		return nil
	}
	var out []uint32
	for {
		name := strings.ToLower(windows.UTF16ToString(entry.ExeFile[:]))
		if _, ok := want[name]; ok {
			out = append(out, entry.ProcessID)
		}
		if err = windows.Process32Next(snap, &entry); err != nil {
			break
		}
	}
	return out
}
