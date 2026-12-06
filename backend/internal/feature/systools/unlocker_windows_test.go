//go:build windows

package systools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"mote/backend/internal/core/process"
)

func TestContextMenuHKCUSandboxLifecycle(t *testing.T) {
	base := fmt.Sprintf(`Software\MoteUnitTest_%d`, time.Now().UnixNano())
	fileKey := base + `\star\shell\MoteFileUnlocker`
	dirKey := base + `\Directory\shell\MoteFileUnlocker`
	defer func() {
		_ = uninstallContextMenuAt(registry.CURRENT_USER, fileKey, dirKey)
		_ = registry.DeleteKey(registry.CURRENT_USER, base+`\star\shell`)
		_ = registry.DeleteKey(registry.CURRENT_USER, base+`\star`)
		_ = registry.DeleteKey(registry.CURRENT_USER, base+`\Directory\shell`)
		_ = registry.DeleteKey(registry.CURRENT_USER, base+`\Directory`)
		_ = registry.DeleteKey(registry.CURRENT_USER, base)
	}()

	exeA := `C:\Tools\Mote\Mote.exe`
	exeB := `D:\Moved\Mote\Mote.exe`

	if err := installContextMenuAt(registry.CURRENT_USER, fileKey, dirKey, exeA); err != nil {
		t.Fatalf("installContextMenuAt failed: %v", err)
	}
	st := inspectContextMenuAt(registry.CURRENT_USER, fileKey, dirKey, exeA)
	if !st.Registered || !st.PathMatches {
		t.Fatalf("expected registered & matching path, got %+v", st)
	}

	stMoved := inspectContextMenuAt(registry.CURRENT_USER, fileKey, dirKey, exeB)
	if !stMoved.Registered || stMoved.PathMatches {
		t.Fatalf("expected registered but path mismatch after move, got %+v", stMoved)
	}

	if err := uninstallContextMenuAt(registry.CURRENT_USER, fileKey, dirKey); err != nil {
		t.Fatalf("uninstallContextMenuAt failed: %v", err)
	}
	stAfter := inspectContextMenuAt(registry.CURRENT_USER, fileKey, dirKey, exeA)
	if stAfter.Registered {
		t.Fatalf("expected unregistered after uninstall, got %+v", stAfter)
	}
}

// TestHelperHoldFileLock 作为子进程由 TestRealFileLockScanGentleUnlockAndPermanentDelete 启动，独占锁定指定文件。
func TestHelperHoldFileLock(t *testing.T) {
	target := os.Getenv("MOTE_TEST_HOLD_LOCK_FILE")
	if target == "" {
		return
	}
	h, err := windows.CreateFile(
		mustUTF16Ptr(target),
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		0, // shareMode=0 独占锁定
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		t.Fatalf("helper CreateFile failed: %v", err)
	}
	defer windows.CloseHandle(h)
	if flagFile := os.Getenv("MOTE_TEST_HOLD_READY_FILE"); flagFile != "" {
		_ = os.WriteFile(flagFile, []byte("ok"), 0o644)
	}
	time.Sleep(15 * time.Second)
}

func TestRealFileLockScanGentleUnlockAndPermanentDelete(t *testing.T) {
	dir := t.TempDir()
	lockedFile := filepath.Join(dir, "locked_sample.txt")
	if err := os.WriteFile(lockedFile, []byte("mote-lock-test"), 0o644); err != nil {
		t.Fatal(err)
	}

	testBin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	readyFile := filepath.Join(dir, "ready.flag")
	pid, err := process.LaunchDetachedWithEnv(
		testBin,
		[]string{"-test.run=^TestHelperHoldFileLock$"},
		[]string{
			"MOTE_TEST_HOLD_LOCK_FILE=" + lockedFile,
			"MOTE_TEST_HOLD_READY_FILE=" + readyFile,
		},
		dir,
	)
	if err != nil {
		t.Fatalf("failed to start lock holder child: %v", err)
	}
	defer func() {
		_ = process.StopProcessTreeByPIDs(context.Background(), []uint32{uint32(pid)}, true, 2*time.Second)
	}()

	// 等待子进程确认句柄已打开
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(readyFile); err == nil {
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	if _, err := os.Stat(readyFile); err != nil {
		t.Fatalf("lock holder child did not signal ready in time")
	}
	if rmErr := os.Remove(lockedFile); rmErr == nil {
		t.Fatalf("expected file to be locked and non-removable")
	}

	scan, err := ScanFileLocks(ctx, lockedFile)
	if err != nil {
		t.Fatalf("ScanFileLocks failed: %v", err)
	}
	if len(scan.Processes) == 0 {
		t.Fatalf("expected at least 1 locking process for %s (childPID=%d), got none: %+v", lockedFile, pid, scan)
	}
	foundChild := false
	for _, p := range scan.Processes {
		if p.PID == pid {
			foundChild = true
			if p.HandleCount == 0 {
				t.Fatalf("expected non-zero handle count for child PID %d, got %+v", pid, p)
			}
		}
	}
	if !foundChild {
		t.Fatalf("expected child PID %d in scan result, got %+v", pid, scan.Processes)
	}

	// 验证温和解除句柄后可直接粉碎删除（无需杀死子进程）
	actRes, err := ExecuteUnlockerAction(ctx, UnlockerActionRequest{
		TargetPath: lockedFile,
		Action:     "delete",
		DeleteMode: "permanent",
	})
	if err != nil || !actRes.Success || !actRes.Deleted || actRes.ClosedHandles == 0 {
		t.Fatalf("expected gentle unlock+delete success, got res=%+v err=%v", actRes, err)
	}
	if _, statErr := os.Stat(lockedFile); !os.IsNotExist(statErr) {
		t.Fatalf("expected file to be deleted, statErr=%v", statErr)
	}
}

func TestUnlockerValidationRejectsDotRenameAndEmptyReveal(t *testing.T) {
	if err := RevealPathInExplorer(context.Background(), "   "); err == nil {
		t.Fatalf("expected empty target path to be rejected by RevealPathInExplorer")
	}
	dir := t.TempDir()
	sample := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(sample, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{".", "..", "a/b", ""} {
		if _, err := ExecuteUnlockerAction(context.Background(), UnlockerActionRequest{
			TargetPath: sample,
			Action:     "rename",
			NewName:    bad,
		}); err == nil {
			t.Fatalf("expected rename to %q to fail", bad)
		}
	}
}
