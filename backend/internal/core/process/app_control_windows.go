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

func stopProcessTreePlatform(ctx context.Context, imageNames []string, pathSubstrings []string, timeout time.Duration) error {
	want := make(map[string]struct{}, len(imageNames))
	for _, n := range imageNames {
		if trimmed := strings.ToLower(strings.TrimSpace(n)); trimmed != "" {
			want[trimmed] = struct{}{}
		}
	}
	pathFilters := make([]string, 0, len(pathSubstrings))
	for _, s := range pathSubstrings {
		if trimmed := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), "/", `\`)); trimmed != "" {
			pathFilters = append(pathFilters, trimmed)
		}
	}

	collectTargets := func() (roots []uint32, all []uint32) {
		entries := snapshotWindowsProcesses()
		matched := make(map[uint32]winProcEntry)
		for _, e := range entries {
			if _, ok := want[e.name]; ok {
				matched[e.pid] = e
				continue
			}
			if len(pathFilters) > 0 {
				if exe := queryWindowsProcessPath(e.pid); exe != "" {
					lowExe := strings.ToLower(strings.ReplaceAll(exe, "/", `\`))
					for _, sub := range pathFilters {
						if strings.Contains(lowExe, sub) {
							matched[e.pid] = e
							break
						}
					}
				}
			}
		}
		if len(matched) == 0 {
			return nil, nil
		}
		for pid, e := range matched {
			all = append(all, pid)
			if _, parentMatched := matched[e.ppid]; !parentMatched {
				roots = append(roots, pid)
			}
		}
		if len(roots) == 0 {
			roots = all
		}
		return roots, all
	}

	roots, all := collectTargets()
	if len(all) == 0 {
		return nil
	}

	// 1. 先按根进程发送温和整树退出（taskkill /PID <pid> /T），允许 Electron / IDE 正常刷盘退出
	for _, pid := range roots {
		cmd := exec.CommandContext(ctx, "taskkill", "/PID", strconv.FormatUint(uint64(pid), 10), "/T")
		configurePlatformCommand(cmd)
		_ = cmd.Run()
	}

	graceWindow := timeout / 2
	if graceWindow > 2500*time.Millisecond {
		graceWindow = 2500 * time.Millisecond
	}
	if graceWindow < 800*time.Millisecond {
		graceWindow = 800 * time.Millisecond
	}
	graceDeadline := time.Now().Add(graceWindow)
	for time.Now().Before(graceDeadline) {
		if _, rem := collectTargets(); len(rem) == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}

	// 2. 仍存活的主进程/子进程统一按整树强制清零（taskkill /PID <pid> /T /F），彻底杜绝半死 Electron 残留
	remRoots, remAll := collectTargets()
	for _, pid := range remRoots {
		cmd := exec.CommandContext(ctx, "taskkill", "/PID", strconv.FormatUint(uint64(pid), 10), "/T", "/F")
		configurePlatformCommand(cmd)
		_ = cmd.Run()
	}
	forceDeadline := time.Now().Add(timeout)
	for time.Now().Before(forceDeadline) {
		_, remAll = collectTargets()
		if len(remAll) == 0 {
			time.Sleep(150 * time.Millisecond)
			return nil
		}
		for _, pid := range remAll {
			if h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid); err == nil {
				_ = windows.TerminateProcess(h, 1)
				_ = windows.CloseHandle(h)
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	return nil
}

func stopProcessTreeByPIDsPlatform(ctx context.Context, pids []uint32, force bool, timeout time.Duration) error {
	alive := func() []uint32 {
		out := make([]uint32, 0, len(pids))
		for _, pid := range pids {
			if pid != 0 && isPIDRunningPlatform(pid) {
				out = append(out, pid)
			}
		}
		return out
	}
	cur := alive()
	if len(cur) == 0 {
		return nil
	}
	if !force {
		for _, pid := range cur {
			cmd := exec.CommandContext(ctx, "taskkill", "/PID", strconv.FormatUint(uint64(pid), 10), "/T")
			configurePlatformCommand(cmd)
			_ = cmd.Run()
		}
		graceEnd := time.Now().Add(minDuration(timeout/2, 2500*time.Millisecond))
		for time.Now().Before(graceEnd) {
			if len(alive()) == 0 {
				return nil
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(200 * time.Millisecond):
			}
		}
	}
	for _, pid := range alive() {
		cmd := exec.CommandContext(ctx, "taskkill", "/PID", strconv.FormatUint(uint64(pid), 10), "/T", "/F")
		configurePlatformCommand(cmd)
		_ = cmd.Run()
		if h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid); err == nil {
			_ = windows.TerminateProcess(h, 1)
			_ = windows.CloseHandle(h)
		}
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if len(alive()) == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	return nil
}

func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}

func isAnyImageRunningPlatform(imageNames []string) bool {
	return len(findPIDsByImageNamesPlatform(imageNames)) > 0
}

func findPIDsByImageNamesPlatform(imageNames []string) []uint32 {
	want := make(map[string]struct{}, len(imageNames))
	for _, n := range imageNames {
		if trimmed := strings.ToLower(strings.TrimSpace(n)); trimmed != "" {
			want[trimmed] = struct{}{}
		}
	}
	entries := snapshotWindowsProcesses()
	var out []uint32
	for _, e := range entries {
		if _, ok := want[e.name]; ok {
			out = append(out, e.pid)
		}
	}
	return out
}

func isPIDRunningPlatform(pid uint32) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err = windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	const stillActive = 259
	return code == stillActive
}

type winProcEntry struct {
	pid  uint32
	ppid uint32
	name string
}

func snapshotWindowsProcesses() []winProcEntry {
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
	var out []winProcEntry
	for {
		out = append(out, winProcEntry{
			pid:  entry.ProcessID,
			ppid: entry.ParentProcessID,
			name: strings.ToLower(windows.UTF16ToString(entry.ExeFile[:])),
		})
		if err = windows.Process32Next(snap, &entry); err != nil {
			break
		}
	}
	return out
}

func queryWindowsProcessPath(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	if err = windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil || size == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:size])
}
