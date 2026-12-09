//go:build darwin || linux

package process

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

func configureDetachedCommand(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid: true,
	}
}

func isPIDRunningPlatform(pid uint32) bool {
	if pid == 0 {
		return false
	}
	err := syscall.Kill(int(pid), 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func isAnyImageRunningPlatform(imageNames []string) bool {
	return len(findPIDsByImageNamesPlatform(imageNames)) > 0
}

func captureForegroundWindowPlatform() (uintptr, uint32) { return 0, 0 }
func restoreForegroundWindowPlatform(uintptr) bool       { return false }

func snapshotProcessesPlatform() []ProcessSnapshotEntry {
	entries := snapshotUnixProcesses()
	out := make([]ProcessSnapshotEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, ProcessSnapshotEntry{
			PID:     e.PID,
			PPID:    e.PPID,
			Name:    e.Comm,
			Exe:     e.Exe,
			Cmdline: e.Cmdline,
		})
	}
	return out
}

func findPIDsByImageNamesPlatform(imageNames []string) []uint32 {
	want := normalizeUnixImageWantSet(imageNames)
	if len(want) == 0 {
		return nil
	}
	entries := snapshotUnixProcesses()
	var out []uint32
	for _, e := range entries {
		if matchUnixProcEntry(e, want, nil) {
			out = append(out, e.PID)
		}
	}
	return out
}

func findPIDsByImageAndCmdlinePlatform(imageNames []string, cmdlineSubstr string) []uint32 {
	want := normalizeUnixImageWantSet(imageNames)
	sub := strings.ToLower(strings.TrimSpace(cmdlineSubstr))
	if sub == "" {
		return nil
	}
	entries := snapshotUnixProcesses()
	matched := make(map[uint32]unixProcEntry)
	for _, e := range entries {
		if len(want) > 0 && !matchUnixProcEntry(e, want, nil) {
			continue
		}
		if strings.Contains(strings.ToLower(e.Cmdline), sub) {
			matched[e.PID] = e
		}
	}
	if len(matched) == 0 {
		return nil
	}
	var roots, children []uint32
	for pid, e := range matched {
		if _, parentMatched := matched[e.PPID]; !parentMatched {
			roots = append(roots, pid)
		} else {
			children = append(children, pid)
		}
	}
	return append(roots, children...)
}

func stopProcessTreePlatform(ctx context.Context, imageNames []string, pathSubstrings []string, timeout time.Duration) error {
	want := normalizeUnixImageWantSet(imageNames)
	filters := normalizeUnixPathFilters(pathSubstrings)

	collectTargets := func() []uint32 {
		entries := snapshotUnixProcesses()
		var roots []uint32
		for _, e := range entries {
			if matchUnixProcEntry(e, want, filters) {
				roots = append(roots, e.PID)
			}
		}
		if len(roots) == 0 {
			return nil
		}
		return collectUnixProcessTreePIDs(entries, roots)
	}

	pids := collectTargets()
	if len(pids) == 0 {
		return nil
	}

	if gracefulQuitUnixPlatform(ctx, want, filters, collectTargets) {
		return nil
	}

	pids = collectTargets()
	if len(pids) == 0 {
		return nil
	}

	for _, pid := range pids {
		_ = syscall.Kill(int(pid), syscall.SIGTERM)
	}

	graceWindow := timeout / 2
	if graceWindow > 2500*time.Millisecond {
		graceWindow = 2500 * time.Millisecond
	}
	if graceWindow < 800*time.Millisecond {
		graceWindow = 800 * time.Millisecond
	}
	graceEnd := time.Now().Add(graceWindow)
	for time.Now().Before(graceEnd) {
		if len(collectTargets()) == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(180 * time.Millisecond):
		}
	}

	rem := collectTargets()
	for _, pid := range rem {
		_ = syscall.Kill(int(pid), syscall.SIGKILL)
	}
	forceEnd := time.Now().Add(timeout)
	for time.Now().Before(forceEnd) {
		if len(collectTargets()) == 0 {
			time.Sleep(120 * time.Millisecond)
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(180 * time.Millisecond):
		}
	}
	return nil
}

func stopProcessTreeByPIDsPlatform(ctx context.Context, pids []uint32, force bool, timeout time.Duration) error {
	entries := snapshotUnixProcesses()
	tree := collectUnixProcessTreePIDs(entries, pids)

	alive := func() []uint32 {
		var out []uint32
		for _, pid := range tree {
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
			_ = syscall.Kill(int(pid), syscall.SIGTERM)
		}
		graceWindow := timeout / 2
		if graceWindow > 2500*time.Millisecond {
			graceWindow = 2500 * time.Millisecond
		}
		graceEnd := time.Now().Add(graceWindow)
		for time.Now().Before(graceEnd) {
			if len(alive()) == 0 {
				return nil
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(180 * time.Millisecond):
			}
		}
	}

	for _, pid := range alive() {
		_ = syscall.Kill(int(pid), syscall.SIGKILL)
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if len(alive()) == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(180 * time.Millisecond):
		}
	}
	return nil
}

func detectStoreAppPlatform(_ []string, _ []string, _ []string) (StoreAppInfo, bool) {
	return StoreAppInfo{}, false
}

func launchStoreAppPlatform(_ context.Context, _ string) error {
	return nil
}
