//go:build windows

package process

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestWindowsSnapshotProcessesPopulatesCurrentProcess(t *testing.T) {
	snaps := SnapshotProcesses()
	if len(snaps) == 0 {
		t.Fatalf("expected Windows SnapshotProcesses() to return active processes, got empty")
	}
	selfPID := uint32(os.Getpid())
	found := false
	for _, s := range snaps {
		if s.PID == selfPID {
			found = true
			if s.Name == "" || s.Cmdline == "" {
				t.Fatalf("expected non-empty Name & Cmdline for self PID %d, got %+v", selfPID, s)
			}
			break
		}
	}
	if !found {
		t.Fatalf("expected SnapshotProcesses() to contain self PID %d", selfPID)
	}
}

func TestWindowsCollectStopTreeIncludesDescendantsAndProtectsIsolatedInstances(t *testing.T) {
	// 启动两个真实 Windows 子进程树（使用轻量 cmd.exe -> ping.exe，避免 CI 冷启动 PowerShell 超时）：
	// 1. 主树：cmd.exe -> 子 ping.exe（模拟 Antigravity.exe -> language_server.exe）
	// 2. 隔离多开树：命令行包含 \ai_instances\inst-1（模拟多开隔离实例，绝不能被误杀）
	mainCmd := exec.Command("cmd.exe", "/c", "ping -n 20 127.0.0.1 >nul & echo done")
	configurePlatformCommand(mainCmd)
	if err := mainCmd.Start(); err != nil {
		t.Fatalf("start main tree: %v", err)
	}
	defer func() {
		if mainCmd.Process != nil {
			_ = mainCmd.Process.Kill()
			_, _ = mainCmd.Process.Wait()
		}
	}()

	isoCmd := exec.Command("cmd.exe", "/c", `set "MOTE_TAG=C:\Users\test\AppData\Local\Mote\ai_instances\inst-1" & ping -n 20 127.0.0.1 >nul & echo done`)
	configurePlatformCommand(isoCmd)
	if err := isoCmd.Start(); err != nil {
		t.Fatalf("start isolated proc: %v", err)
	}
	defer func() {
		if isoCmd.Process != nil {
			cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = StopProcessTreeByPIDs(cleanCtx, []uint32{uint32(isoCmd.Process.Pid)}, true, time.Second)
			cleanCancel()
			_, _ = isoCmd.Process.Wait()
		}
	}()

	mainPID := uint32(mainCmd.Process.Pid)
	isoPID := uint32(isoCmd.Process.Pid)

	// 等待子 ping.exe 拉起
	var childPID uint32
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		for _, e := range snapshotWindowsProcessesFresh() {
			if e.ppid == mainPID && strings.EqualFold(e.name, "ping.exe") {
				childPID = e.pid
				break
			}
		}
		if childPID != 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if childPID == 0 {
		t.Fatalf("expected child ping.exe under mainPID=%d", mainPID)
	}

	// 验证 collectStopTreeTargetsWindows：包含 mainPID + 后代 childPID，且排除 isoPID！
	entries := snapshotWindowsProcessesFresh()
	filtered := make([]winProcEntry, 0, 8)
	for _, e := range entries {
		if e.pid == mainPID || e.pid == childPID || e.pid == isoPID || e.ppid == mainPID || e.ppid == isoPID {
			filtered = append(filtered, e)
		}
	}
	roots, all := collectStopTreeTargetsWindows(filtered, map[string]struct{}{"cmd.exe": {}}, nil)
	inAll := make(map[uint32]bool, len(all))
	for _, p := range all {
		inAll[p] = true
	}
	if !inAll[mainPID] || !inAll[childPID] {
		t.Fatalf("expected both mainPID=%d and descendant childPID=%d in stop tree, got roots=%v all=%v", mainPID, childPID, roots, all)
	}
	if inAll[isoPID] {
		t.Fatalf("expected isolated \\ai_instances\\ process isoPID=%d to be PROTECTED, got all=%v", isoPID, all)
	}

	// 实测销毁 mainPID + childPID，确保 0 孤儿存活且 isoPID 依然存活！
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	_ = StopProcessTreeByPIDs(ctx, []uint32{mainPID}, true, 3*time.Second)
	if IsPIDRunning(childPID) {
		t.Fatalf("expected descendant childPID=%d to be cleanly terminated", childPID)
	}
	if !IsPIDRunning(isoPID) {
		t.Fatalf("expected isolated isoPID=%d to remain alive", isoPID)
	}
}
