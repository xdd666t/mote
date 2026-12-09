//go:build windows

package process

import (
	"strings"
	"unsafe"
)

func isMoteManagedIsolatedInstanceCmdline(cmdline string) bool {
	if cmdline == "" {
		return false
	}
	norm := strings.ToLower(strings.ReplaceAll(cmdline, "/", `\`))
	return strings.Contains(norm, `\ai_instances\`)
}

func isAnyMatchingRunningPlatform(imageNames []string, pathSubstrings []string) bool {
	if len(imageNames) > 0 && isAnyImageRunningPlatform(imageNames) {
		return true
	}
	pathFilters := make([]string, 0, len(pathSubstrings))
	for _, s := range pathSubstrings {
		if trimmed := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), "/", `\`)); trimmed != "" {
			pathFilters = append(pathFilters, trimmed)
		}
	}
	if len(pathFilters) == 0 {
		return false
	}
	for _, e := range snapshotWindowsProcesses() {
		if exe := queryWindowsProcessPath(e.pid); exe != "" {
			lowExe := strings.ToLower(strings.ReplaceAll(exe, "/", `\`))
			for _, sub := range pathFilters {
				if strings.Contains(lowExe, sub) {
					return true
				}
			}
		}
	}
	return false
}

// collectStopTreeTargetsWindows 精准收集待停启的主实例进程树：
// 1. 自动排除所有由 Mote 多开托管的 `\ai_instances\` 隔离实例及其完整后代子树，绝不误杀多开窗口；
// 2. 对匹配的非隔离主进程执行完整 PPID BFS 递归展开，将 `language_server.exe`、`codex-computer-use-swift.exe` 等伴生子进程全部纳入清零集。
func collectStopTreeTargetsWindows(entries []winProcEntry, want map[string]struct{}, pathFilters []string) (roots []uint32, all []uint32) {
	if len(entries) == 0 {
		return nil, nil
	}
	childrenByPPID := make(map[uint32][]uint32, len(entries))
	for _, e := range entries {
		childrenByPPID[e.ppid] = append(childrenByPPID[e.ppid], e.pid)
	}

	rawMatched := make(map[uint32]winProcEntry)
	for _, e := range entries {
		if _, ok := want[e.name]; ok {
			rawMatched[e.pid] = e
			continue
		}
		if len(pathFilters) > 0 {
			if exe := queryWindowsProcessPath(e.pid); exe != "" {
				lowExe := strings.ToLower(strings.ReplaceAll(exe, "/", `\`))
				for _, sub := range pathFilters {
					if strings.Contains(lowExe, sub) {
						rawMatched[e.pid] = e
						break
					}
				}
			}
		}
	}
	if len(rawMatched) == 0 {
		return nil, nil
	}

	// 识别 Mote 隔离多开根进程并沿 PPID 展开整个隔离子树予以保护。
	excluded := make(map[uint32]struct{})
	var exclQueue []uint32
	for pid := range rawMatched {
		if isMoteManagedIsolatedInstanceCmdline(queryWindowsProcessCmdline(pid)) {
			if _, seen := excluded[pid]; !seen {
				excluded[pid] = struct{}{}
				exclQueue = append(exclQueue, pid)
			}
		}
	}
	for len(exclQueue) > 0 {
		cur := exclQueue[0]
		exclQueue = exclQueue[1:]
		for _, ch := range childrenByPPID[cur] {
			if _, seen := excluded[ch]; !seen {
				excluded[ch] = struct{}{}
				exclQueue = append(exclQueue, ch)
			}
		}
	}

	// 沿 PPID 递归展开所有非隔离匹配进程的全部后代（修复孤儿 language_server.exe / helper 残留）。
	treeSet := make(map[uint32]struct{}, len(rawMatched)*2)
	var queue []uint32
	for pid := range rawMatched {
		if _, isExcl := excluded[pid]; isExcl {
			continue
		}
		if _, seen := treeSet[pid]; !seen {
			treeSet[pid] = struct{}{}
			queue = append(queue, pid)
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, ch := range childrenByPPID[cur] {
			if _, isExcl := excluded[ch]; isExcl {
				continue
			}
			if _, seen := treeSet[ch]; !seen {
				treeSet[ch] = struct{}{}
				queue = append(queue, ch)
			}
		}
	}
	if len(treeSet) == 0 {
		return nil, nil
	}

	all = make([]uint32, 0, len(treeSet))
	for pid := range treeSet {
		all = append(all, pid)
	}
	for pid, e := range rawMatched {
		if _, inTree := treeSet[pid]; !inTree {
			continue
		}
		if _, parentInTree := treeSet[e.ppid]; !parentInTree {
			roots = append(roots, pid)
		}
	}
	if len(roots) == 0 {
		roots = all
	}
	return roots, all
}

func orderChildrenBeforeRoots(all, roots []uint32) []uint32 {
	if len(all) <= 1 || len(roots) == 0 {
		return all
	}
	rootSet := make(map[uint32]struct{}, len(roots))
	for _, r := range roots {
		rootSet[r] = struct{}{}
	}
	children := make([]uint32, 0, len(all))
	orderedRoots := make([]uint32, 0, len(roots))
	for _, pid := range all {
		if _, isRoot := rootSet[pid]; isRoot {
			orderedRoots = append(orderedRoots, pid)
		} else {
			children = append(children, pid)
		}
	}
	return append(children, orderedRoots...)
}

func snapshotWindowsProcessesDetailed() []ProcessSnapshotEntry {
	entries := snapshotWindowsProcessesFresh()
	out := make([]ProcessSnapshotEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, ProcessSnapshotEntry{
			PID:     e.pid,
			PPID:    e.ppid,
			Name:    e.name,
			Exe:     queryWindowsProcessPath(e.pid),
			Cmdline: queryWindowsProcessCmdline(e.pid),
		})
	}
	return out
}

func captureForegroundWindowPlatform() (uintptr, uint32) {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return 0, 0
	}
	var pid uint32
	_, _, _ = procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return hwnd, pid
}

func restoreForegroundWindowPlatform(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	valid, _, _ := procIsWindow.Call(hwnd)
	if valid == 0 {
		return false
	}
	vis, _, _ := procIsWindowVisible.Call(hwnd)
	if vis == 0 {
		return false
	}
	r1, _, _ := procSetForegroundWindow.Call(hwnd)
	return r1 != 0
}
