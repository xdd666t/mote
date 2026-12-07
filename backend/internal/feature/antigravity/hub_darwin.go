//go:build darwin

package antigravity

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"mote/backend/internal/core/process"
)

func snapshotMacSharedHubs(homeDir, target string, restartIDE bool) []agHubSnapshot {
	if strings.TrimSpace(homeDir) == "" {
		return nil
	}
	rawBin := filepath.Join(homeDir, ".gemini", "bin", "agy")
	canonBin, err := filepath.EvalSymlinks(rawBin)
	if err != nil || strings.TrimSpace(canonBin) == "" {
		canonBin = rawBin
	}
	entries := process.SnapshotProcesses()
	if len(entries) == 0 {
		return nil
	}
	byPID := make(map[uint32]process.ProcessSnapshotEntry, len(entries))
	for _, e := range entries {
		byPID[e.PID] = e
	}

	var out []agHubSnapshot
	for _, e := range entries {
		base := strings.ToLower(filepath.Base(strings.TrimSpace(e.Name)))
		if base != "agy" && strings.ToLower(filepath.Base(strings.TrimSpace(e.Exe))) != "agy" {
			continue
		}
		exeCanon := strings.TrimSpace(e.Exe)
		if resolved, rErr := filepath.EvalSymlinks(exeCanon); rErr == nil && resolved != "" {
			exeCanon = resolved
		}
		if exeCanon != "" && exeCanon != canonBin && exeCanon != rawBin {
			continue
		}
		args := splitHubCmdlineArgs(e.Cmdline)
		if !isAppDataHubArgs(args) {
			continue
		}

		owner := ""
		parent := e.PPID
		for hop := 0; hop < 16 && parent > 1; hop++ {
			anc, ok := byPID[parent]
			if !ok {
				break
			}
			owner = appBundleOwnerFromPath(anc.Exe)
			if owner == "" {
				owner = appBundleOwnerFromPath(anc.Cmdline)
			}
			if owner == "" && strings.Contains(strings.ToLower(anc.Name), "antigravity ide") {
				owner = "ide"
			}
			if owner != "" {
				break
			}
			parent = anc.PPID
		}
		if owner != "" && owner != target && !(restartIDE && owner == "ide") {
			continue
		}
		out = append(out, agHubSnapshot{
			PID:        e.PID,
			Executable: canonBin,
			Args:       args,
			IDEOwned:   owner == "ide",
		})
	}
	return out
}

func stopMacSharedHubs(ctx context.Context, hubs []agHubSnapshot) ([]agHubSnapshot, []string) {
	var toRestart []agHubSnapshot
	var warns []string
	for _, h := range hubs {
		if err := process.StopProcessTreeByPIDs(ctx, []uint32{h.PID}, false, 5*time.Second); err != nil {
			warns = append(warns, fmt.Sprintf("停止 Antigravity Hub (PID %d) 失败: %v", h.PID, err))
			continue
		}
		if !h.IDEOwned {
			toRestart = append(toRestart, h)
		}
	}
	return toRestart, warns
}

func restartMacSharedHubs(ctx context.Context, hubs []agHubSnapshot) []string {
	var warns []string
	for _, h := range hubs {
		pid, err := process.LaunchDetachedWithOptions(process.LaunchDetachedOptions{
			Executable: h.Executable,
			Args:       h.Args,
		})
		if err != nil {
			warns = append(warns, fmt.Sprintf("重启 Antigravity Hub 失败: %v", err))
			continue
		}
		if pid <= 0 {
			continue
		}
		if !waitForMacHubListener(ctx, uint32(pid), 5*time.Second) {
			warns = append(warns, fmt.Sprintf("Antigravity Hub (PID %d) 重启后未在 5s 内监听端口", pid))
		}
	}
	return warns
}

func waitForMacHubListener(ctx context.Context, pid uint32, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	pidStr := strconv.FormatUint(uint64(pid), 10)
	for time.Now().Before(deadline) {
		if !process.IsPIDRunning(pid) {
			return false
		}
		probeCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		res, err := process.RunCaptured(probeCtx, process.CaptureOptions{
			Name:           "lsof-hub-probe",
			Executable:     "/usr/sbin/lsof",
			Args:           []string{"-nP", "-a", "-p", pidStr, "-iTCP", "-sTCP:LISTEN", "-Fn"},
			MaxOutputBytes: 16 * 1024,
		})
		cancel()
		if err == nil && res.ExitCode == 0 {
			for _, line := range strings.Split(string(res.Stdout), "\n") {
				if strings.HasPrefix(line, "n") {
					return true
				}
			}
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(120 * time.Millisecond):
		}
	}
	return false
}
