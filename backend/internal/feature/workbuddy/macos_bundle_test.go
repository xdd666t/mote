package workbuddy

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOfficialWorkBuddyNodeExecutableForMacOSAppBundle(t *testing.T) {
	root := t.TempDir()
	appDir := filepath.Join(root, "WorkBuddy.app")
	macOSDir := filepath.Join(appDir, "Contents", "MacOS")
	if err := os.MkdirAll(macOSDir, 0o755); err != nil {
		t.Fatal(err)
	}
	macBin := filepath.Join(macOSDir, "WorkBuddy")
	if err := os.WriteFile(macBin, []byte("mach-o"), 0o755); err != nil {
		t.Fatal(err)
	}
	plist := `<plist><dict><key>CFBundleExecutable</key><string>WorkBuddy</string></dict></plist>`
	if err := os.WriteFile(filepath.Join(appDir, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}

	got := officialWorkBuddyNodeExecutableFor(appDir, PartitionCN)
	if got != macBin {
		t.Fatalf("expected macOS bundle binary %q (not .exe inside .app), got %q", macBin, got)
	}
}
