//go:build windows

package process

import (
	"context"
	"fmt"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	winDetachedProcess    = 0x00000008
	winCreateNewProcGroup = 0x00000200

	procCmdlineInfoClass = 60
	statusInfoLenMismatch = 0xC0000004
	statusBufferTooSmall  = 0xC0000023

	swShow    = 5
	swRestore = 9
	gwOwner   = 4
	wmClose   = 0x0010
)

var (
	ntdllDLL                      = windows.NewLazySystemDLL("ntdll.dll")
	procNtQueryInformationProcess = ntdllDLL.NewProc("NtQueryInformationProcess")

	user32DLL                    = windows.NewLazySystemDLL("user32.dll")
	procEnumWindows              = user32DLL.NewProc("EnumWindows")
	procGetWindowThreadProcessID = user32DLL.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible          = user32DLL.NewProc("IsWindowVisible")
	procGetWindow                = user32DLL.NewProc("GetWindow")
	procIsIconic                 = user32DLL.NewProc("IsIconic")
	procShowWindow               = user32DLL.NewProc("ShowWindow")
	procBringWindowToTop         = user32DLL.NewProc("BringWindowToTop")
	procSetForegroundWindow      = user32DLL.NewProc("SetForegroundWindow")
	procGetForegroundWindow      = user32DLL.NewProc("GetForegroundWindow")
	procIsWindow                 = user32DLL.NewProc("IsWindow")
	procPostMessageW             = user32DLL.NewProc("PostMessageW")

	focusWindowMu           sync.Mutex
	focusWindowPIDs         map[uint32]struct{}
	focusWindowPrimaryHWND  uintptr
	focusWindowFallbackHWND uintptr
	focusEnumCallback       = syscall.NewCallback(focusEnumWindowsProc)

	closeWindowMu       sync.Mutex
	closeWindowPIDs     map[uint32]struct{}
	closeWindowSent     int
	closeEnumCallback   = syscall.NewCallback(closeEnumWindowsProc)
)

func closeEnumWindowsProc(hwnd uintptr, _ uintptr) uintptr {
	var pid uint32
	_, _, _ = procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if _, ok := closeWindowPIDs[pid]; !ok {
		return 1
	}
	// 仅向可见顶层无主窗口投递 WM_CLOSE，避免向隐藏消息窗/托盘辅助窗误发导致无意义的超时等待。
	vis, _, _ := procIsWindowVisible.Call(hwnd)
	if vis == 0 {
		return 1
	}
	owner, _, _ := procGetWindow.Call(hwnd, uintptr(gwOwner))
	if owner != 0 {
		return 1
	}
	_, _, _ = procPostMessageW.Call(hwnd, wmClose, 0, 0)
	closeWindowSent++
	return 1
}

func postCloseToPIDsWindows(pids []uint32) int {
	if len(pids) == 0 {
		return 0
	}
	set := make(map[uint32]struct{}, len(pids))
	for _, p := range pids {
		set[p] = struct{}{}
	}
	closeWindowMu.Lock()
	closeWindowPIDs = set
	closeWindowSent = 0
	_, _, _ = procEnumWindows.Call(closeEnumCallback, 0)
	sent := closeWindowSent
	closeWindowPIDs = nil
	closeWindowMu.Unlock()
	return sent
}

func configureDetachedCommand(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: winDetachedProcess | winCreateNewProcGroup,
	}
}

func resolveLaunchCommandPlatform(opts LaunchDetachedOptions) (string, []string) {
	return strings.TrimSpace(opts.Executable), opts.Args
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
		return collectStopTreeTargetsWindows(snapshotWindowsProcessesFresh(), want, pathFilters)
	}

	roots, all := collectTargets()
	if len(all) == 0 {
		return nil
	}
	defer InvalidateProcessSnapshotCache()

	// 1. 仅向非隔离根进程的可见顶层主窗口投递 WM_CLOSE（零 taskkill 子进程），紧凑 900ms 宽限让 Electron 优雅刷盘；
	// 若客户端已最小化至托盘无可见主窗（sentClose == 0），立刻跳入整树清零，节省整段空等时间。
	sentClose := postCloseToPIDsWindows(roots)
	if sentClose > 0 {
		graceWindow := timeout / 3
		if graceWindow > 900*time.Millisecond {
			graceWindow = 900 * time.Millisecond
		}
		if graceWindow < 400*time.Millisecond {
			graceWindow = 400 * time.Millisecond
		}
		graceDeadline := time.Now().Add(graceWindow)
		for time.Now().Before(graceDeadline) {
			_, rem := collectTargets()
			if len(rem) == 0 {
				return nil
			}
			if err := waitPIDsExitWindows(ctx, rem, graceDeadline); err != nil {
				return err
			}
		}
	}

	// 2. 对仍存活的主进程与全部递归后代（含 language_server.exe 等伴生子进程）先子后父整树清零，确保 0 孤儿残留。
	remRoots, remAll := collectTargets()
	forceDeadline := time.Now().Add(timeout)
	for time.Now().Before(forceDeadline) {
		if len(remAll) == 0 {
			time.Sleep(15 * time.Millisecond)
			return nil
		}
		ordered := orderChildrenBeforeRoots(remAll, remRoots)
		for _, pid := range ordered {
			if h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid); err == nil {
				_ = windows.TerminateProcess(h, 1)
				_ = windows.CloseHandle(h)
			}
		}
		if err := waitPIDsExitWindows(ctx, remAll, forceDeadline); err != nil {
			return err
		}
		remRoots, remAll = collectTargets()
	}
	if _, rem := collectTargets(); len(rem) > 0 {
		return fmt.Errorf("部分进程未能退出 (PID: %v)", rem)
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
	defer InvalidateProcessSnapshotCache()
	if !force {
		for _, pid := range cur {
			cmd := exec.CommandContext(ctx, "taskkill", "/PID", strconv.FormatUint(uint64(pid), 10), "/T")
			configurePlatformCommand(cmd)
			_ = cmd.Run()
		}
		graceEnd := time.Now().Add(minDuration(timeout/2, 2500*time.Millisecond))
		for time.Now().Before(graceEnd) {
			rem := alive()
			if len(rem) == 0 {
				return nil
			}
			if err := waitPIDsExitWindows(ctx, rem, graceEnd); err != nil {
				return err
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
		rem := alive()
		if len(rem) == 0 {
			return nil
		}
		if err := waitPIDsExitWindows(ctx, rem, deadline); err != nil {
			return err
		}
	}
	if rem := alive(); len(rem) > 0 {
		return fmt.Errorf("进程未能退出 (PID: %v)", rem)
	}
	return nil
}

// waitPIDsExitWindows 使用 Win32 SYNCHRONIZE 句柄 + WaitForMultipleObjects 实现内核事件驱动退出等待，
// 进程退出时可在 <1ms 内立刻唤醒返回，消除固定 200ms 轮询浪费；无法打开句柄时回退为短睡眠。
func waitPIDsExitWindows(ctx context.Context, pids []uint32, deadline time.Time) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	remTime := time.Until(deadline)
	if remTime <= 0 {
		return nil
	}

	handles := make([]windows.Handle, 0, len(pids))
	seen := make(map[uint32]struct{}, len(pids))
	unopened := 0
	for _, pid := range pids {
		if pid == 0 {
			continue
		}
		if _, dup := seen[pid]; dup {
			continue
		}
		seen[pid] = struct{}{}
		h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
		if err != nil {
			if err != windows.ERROR_INVALID_PARAMETER {
				unopened++
			}
			continue
		}
		handles = append(handles, h)
	}
	defer func() {
		for _, h := range handles {
			_ = windows.CloseHandle(h)
		}
	}()

	if len(handles) == 0 {
		if unopened == 0 {
			return nil
		}
		sleep := minDuration(remTime, 50*time.Millisecond)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(sleep):
			return nil
		}
	}

	const maxBatch = 64 // MAXIMUM_WAIT_OBJECTS
	for start := 0; start < len(handles); start += maxBatch {
		end := start + maxBatch
		if end > len(handles) {
			end = len(handles)
		}
		batch := handles[start:end]
		for {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			left := time.Until(deadline)
			if left <= 0 {
				return nil
			}
			slice := minDuration(left, 200*time.Millisecond)
			ms := uint32(slice / time.Millisecond)
			if ms == 0 {
				ms = 1
			}
			ev, err := windows.WaitForMultipleObjects(batch, true, ms)
			if err == nil && ev < uint32(len(batch)) {
				break
			}
			if ev == uint32(windows.WAIT_TIMEOUT) {
				continue
			}
			break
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
	return toWinProcEntries(SnapshotProcessMetrics(defaultProcessCacheTTL))
}

func snapshotWindowsProcessesFresh() []winProcEntry {
	return toWinProcEntries(SnapshotProcessMetrics(0))
}

func toWinProcEntries(metrics []ProcessMetricsEntry) []winProcEntry {
	out := make([]winProcEntry, len(metrics))
	for i, m := range metrics {
		out[i] = winProcEntry{
			pid:  m.PID,
			ppid: m.PPID,
			name: m.LowerName,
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

func queryWindowsProcessCmdline(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)

	bufLen := uint32(2048)
	for attempt := 0; attempt < 3; attempt++ {
		buf := make([]byte, bufLen)
		var retLen uint32
		r1, _, _ := procNtQueryInformationProcess.Call(
			uintptr(h),
			uintptr(procCmdlineInfoClass),
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(len(buf)),
			uintptr(unsafe.Pointer(&retLen)),
		)
		status := uint32(r1)
		if status == statusInfoLenMismatch || status == statusBufferTooSmall {
			if retLen > bufLen && retLen <= 64*1024 {
				bufLen = retLen + 64
				continue
			}
			return ""
		}
		if status != 0 {
			return ""
		}
		if len(buf) < int(unsafe.Sizeof(windows.NTUnicodeString{})) {
			return ""
		}
		us := (*windows.NTUnicodeString)(unsafe.Pointer(&buf[0]))
		if us.Length == 0 || us.Buffer == nil {
			return ""
		}
		charCount := int(us.Length / 2)
		if charCount <= 0 || charCount > 32768 {
			return ""
		}
		return windows.UTF16ToString(unsafe.Slice(us.Buffer, charCount))
	}
	return ""
}

func findPIDsByImageAndCmdlinePlatform(imageNames []string, cmdlineSubstr string) []uint32 {
	needle := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(cmdlineSubstr), "/", `\`))
	if needle == "" {
		return nil
	}
	want := make(map[string]struct{}, len(imageNames))
	for _, n := range imageNames {
		if trimmed := strings.ToLower(strings.TrimSpace(n)); trimmed != "" {
			want[trimmed] = struct{}{}
		}
	}
	entries := snapshotWindowsProcesses()
	matched := make(map[uint32]winProcEntry)
	for _, e := range entries {
		if len(want) > 0 {
			if _, ok := want[e.name]; !ok {
				continue
			}
		}
		cmd := queryWindowsProcessCmdline(e.pid)
		if cmd == "" {
			continue
		}
		norm := strings.ToLower(strings.ReplaceAll(cmd, "/", `\`))
		if strings.Contains(norm, needle) {
			matched[e.pid] = e
		}
	}
	if len(matched) == 0 {
		return nil
	}
	// 根进程优先（父进程不在 matched 中者排前），确保优先返回 Electron 主进程而非渲染器/GPU 子进程
	roots := make([]uint32, 0, len(matched))
	children := make([]uint32, 0, len(matched))
	for pid, e := range matched {
		if _, parentMatched := matched[e.ppid]; !parentMatched {
			roots = append(roots, pid)
		} else {
			children = append(children, pid)
		}
	}
	sort.Slice(roots, func(i, j int) bool { return roots[i] < roots[j] })
	sort.Slice(children, func(i, j int) bool { return children[i] < children[j] })
	return append(roots, children...)
}

func collectProcessTreePIDs(rootPID uint32) map[uint32]struct{} {
	entries := snapshotWindowsProcesses()
	childrenByPPID := make(map[uint32][]uint32, len(entries))
	for _, e := range entries {
		childrenByPPID[e.ppid] = append(childrenByPPID[e.ppid], e.pid)
	}
	tree := map[uint32]struct{}{rootPID: {}}
	queue := []uint32{rootPID}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, ch := range childrenByPPID[cur] {
			if _, seen := tree[ch]; !seen {
				tree[ch] = struct{}{}
				queue = append(queue, ch)
			}
		}
	}
	return tree
}

func focusEnumWindowsProc(hwnd uintptr, _ uintptr) uintptr {
	var winPID uint32
	_, _, _ = procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&winPID)))
	if _, ok := focusWindowPIDs[winPID]; !ok {
		return 1
	}
	vis, _, _ := procIsWindowVisible.Call(hwnd)
	if vis == 0 {
		return 1
	}
	owner, _, _ := procGetWindow.Call(hwnd, uintptr(gwOwner))
	if owner == 0 && focusWindowPrimaryHWND == 0 {
		focusWindowPrimaryHWND = hwnd
		return 0 // 找到顶层主窗立即终止枚举
	}
	if focusWindowFallbackHWND == 0 {
		focusWindowFallbackHWND = hwnd
	}
	return 1
}

func focusWindowByPIDPlatform(pid uint32) bool {
	tree := collectProcessTreePIDs(pid)
	focusWindowMu.Lock()
	focusWindowPIDs = tree
	focusWindowPrimaryHWND = 0
	focusWindowFallbackHWND = 0
	_, _, _ = procEnumWindows.Call(focusEnumCallback, 0)
	target := focusWindowPrimaryHWND
	if target == 0 {
		target = focusWindowFallbackHWND
	}
	focusWindowPIDs = nil
	focusWindowMu.Unlock()

	if target == 0 {
		return false
	}
	iconic, _, _ := procIsIconic.Call(target)
	if iconic != 0 {
		_, _, _ = procShowWindow.Call(target, uintptr(swRestore))
	} else {
		_, _, _ = procShowWindow.Call(target, uintptr(swShow))
	}
	_, _, _ = procBringWindowToTop.Call(target)
	_, _, _ = procSetForegroundWindow.Call(target)
	return true
}

func prepareLaunchPIDTrackPlatform(_ LaunchDetachedOptions, _ string) map[uint32]struct{} {
	return nil
}

func resolveLaunchedPIDPlatform(_ LaunchDetachedOptions, _ string, rawPID int, _ map[uint32]struct{}) int {
	return rawPID
}

func snapshotProcessesPlatform() []ProcessSnapshotEntry {
	return snapshotWindowsProcessesDetailed()
}
