package geminidesktop

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProbeMacOSBundleOAuthClientSupportsUserAppsAndCustomPath(t *testing.T) {
	home := t.TempDir()
	resDir := filepath.Join(home, "Applications", "Gemini.app", "Contents", "Resources")
	if err := os.MkdirAll(resDir, 0o755); err != nil {
		t.Fatal(err)
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
  <key>CLIENT_ID</key>
  <string>1234567890-abcdef.apps.googleusercontent.com</string>
</dict></plist>`
	if err := os.WriteFile(filepath.Join(resDir, "GoogleService-Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, ok := probeMacOSBundleOAuthClient(home, true, "")
	if !ok || cfg.ClientID != "1234567890-abcdef.apps.googleusercontent.com" {
		t.Fatalf("expected ~/Applications Gemini.app plist match, got ok=%v cfg=%+v", ok, cfg)
	}

	customRoot := t.TempDir()
	customRes := filepath.Join(customRoot, "Gemini Custom.app", "Contents", "Resources")
	if err := os.MkdirAll(customRes, 0o755); err != nil {
		t.Fatal(err)
	}
	customPlist := `<plist><dict><key>CLIENT_ID</key><string>99999-custom.apps.googleusercontent.com</string></dict></plist>`
	if err := os.WriteFile(filepath.Join(customRes, "GoogleService-Info.plist"), []byte(customPlist), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg2, ok2 := probeMacOSBundleOAuthClient(home, true, filepath.Join(customRoot, "Gemini Custom.app", "Contents", "MacOS", "Gemini"))
	if !ok2 || cfg2.ClientID != "99999-custom.apps.googleusercontent.com" {
		t.Fatalf("expected custom Gemini.app plist match, got ok=%v cfg=%+v", ok2, cfg2)
	}
}
