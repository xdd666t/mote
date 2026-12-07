package desktophost

import "testing"

func TestIsSelfUpdateBlockedForOS(t *testing.T) {
	cases := []struct {
		name     string
		goos     string
		exe      string
		appImage string
		want     bool
	}{
		{"macos normal", "darwin", "/Applications/Mote.app/Contents/MacOS/Mote", "", false},
		{"macos translocation", "darwin", "/private/var/folders/xx/AppTranslocation/ABC/d/Mote.app/Contents/MacOS/Mote", "", true},
		{"linux deb /opt/mote", "linux", "/opt/mote/mote", "", true},
		{"linux rpm /usr/bin", "linux", "/usr/bin/mote", "", true},
		{"linux snap", "linux", "/snap/mote/current/mote", "", true},
		{"linux appimage allowed", "linux", "/tmp/.mount_Mote123/usr/bin/mote", "/home/user/Apps/Mote.AppImage", false},
		{"linux portable home allowed", "linux", "/home/user/.local/mote/mote", "", false},
		{"windows normal", "windows", `C:\Users\u\AppData\Local\Programs\Mote\Mote.exe`, "", false},
	}
	for _, tc := range cases {
		if got := isSelfUpdateBlockedForOS(tc.goos, tc.exe, tc.appImage); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
