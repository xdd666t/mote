package cli

import (
	"strings"
	"testing"
)

func TestUnixPackagingTemplates(t *testing.T) {
	plist := renderMacOSInfoPlist("0.1.77")
	if !strings.Contains(plist, "<string>com.mote.desktop</string>") || !strings.Contains(plist, "<string>0.1.77</string>") {
		t.Fatalf("unexpected Info.plist:\n%s", plist)
	}
	desk := renderLinuxDesktopEntry("/usr/bin/mote")
	if !strings.Contains(desk, "Exec=/usr/bin/mote") || !strings.Contains(desk, "Icon=mote") {
		t.Fatalf("unexpected .desktop:\n%s", desk)
	}
	ctrl := renderDebianControl("0.1.77", "amd64")
	if !strings.Contains(ctrl, "Package: mote") || !strings.Contains(ctrl, "Architecture: amd64") || !strings.Contains(ctrl, "libwebkit2gtk") {
		t.Fatalf("unexpected DEBIAN/control:\n%s", ctrl)
	}
	cask := renderHomebrewCask("0.1.77", "aaa", "bbb")
	if !strings.Contains(cask, `version "0.1.77"`) || !strings.Contains(cask, `binary "#{appdir}/Mote.app/Contents/MacOS/mote-cli"`) {
		t.Fatalf("unexpected Homebrew Cask:\n%s", cask)
	}
}
