//go:build windows

package desktophost

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractExePathFromRunCommand(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{
			in:   `"D:\MySoftware\Tool\Mote\Mote.exe" --mygo-opened-at-login`,
			want: filepath.Clean(`D:\MySoftware\Tool\Mote\Mote.exe`),
		},
		{
			in:   `"C:\Program Files\Mote App\Mote.exe" --mygo-opened-at-login`,
			want: filepath.Clean(`C:\Program Files\Mote App\Mote.exe`),
		},
		{
			in:   `D:\Mote\Mote.exe --silent`,
			want: filepath.Clean(`D:\Mote\Mote.exe`),
		},
		{
			in:   ``,
			want: ``,
		},
	}

	for _, tc := range cases {
		got := extractExePathFromRunCommand(tc.in)
		if !strings.EqualFold(got, tc.want) {
			t.Fatalf("extractExePathFromRunCommand(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
