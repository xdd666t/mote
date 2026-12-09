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

	// 验证 REVERSED_CLIENT_ID 排在 CLIENT_ID 前时仍能准确解析 CLIENT_ID
	reversedFirst := `<plist><dict>
  <key>REVERSED_CLIENT_ID</key><string>com.googleusercontent.apps.11111-wrongorder</string>
  <key>CLIENT_ID</key><string>22222-exactorder.apps.googleusercontent.com</string>
</dict></plist>`
	if got := parseGoogleServicePlistXML(reversedFirst); got != "22222-exactorder.apps.googleusercontent.com" {
		t.Fatalf("expected exact CLIENT_ID when REVERSED_CLIENT_ID appears first, got %q", got)
	}

	// 验证仅存在 Info.plist REVERSED_CLIENT_ID URL Scheme 时也能反推出 CLIENT_ID
	infoOnlyRoot := t.TempDir()
	infoContents := filepath.Join(infoOnlyRoot, "Google Gemini.app", "Contents")
	if err := os.MkdirAll(infoContents, 0o755); err != nil {
		t.Fatal(err)
	}
	infoPlist := `<plist><dict><key>CFBundleURLTypes</key><array><dict><key>CFBundleURLSchemes</key><array><string>com.googleusercontent.apps.7777777777-infoparse1234567890abcdef</string></array></dict></array></dict></plist>`
	if err := os.WriteFile(filepath.Join(infoContents, "Info.plist"), []byte(infoPlist), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg3, ok3 := probeMacOSBundleOAuthClient(home, true, filepath.Join(infoOnlyRoot, "Google Gemini.app"))
	if !ok3 || cfg3.ClientID != "7777777777-infoparse1234567890abcdef.apps.googleusercontent.com" {
		t.Fatalf("expected Info.plist REVERSED_CLIENT_ID fallback match, got ok=%v cfg=%+v", ok3, cfg3)
	}
}
