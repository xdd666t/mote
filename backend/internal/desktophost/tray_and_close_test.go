package desktophost

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
)

func TestShouldStartSilently(t *testing.T) {
	cases := []struct {
		name                 string
		flagSilent           bool
		noWindow             bool
		openedAtLogin        bool
		startMinimizedToTray bool
		args                 []string
		want                 bool
	}{
		{name: "manual launch shows window", startMinimizedToTray: true, want: false},
		{name: "explicit silent flag always silent", flagSilent: true, startMinimizedToTray: false, want: true},
		{name: "no-window always silent", noWindow: true, startMinimizedToTray: false, want: true},
		{name: "cli startup arg always silent", args: []string{"--startup"}, startMinimizedToTray: false, want: true},
		{name: "opened at login silent by default", openedAtLogin: true, startMinimizedToTray: true, want: true},
		{name: "opened at login shows window when disabled", openedAtLogin: true, startMinimizedToTray: false, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ShouldStartSilently(tc.flagSilent, tc.noWindow, tc.openedAtLogin, tc.startMinimizedToTray, tc.args)
			if got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestTrayControllerCloseStopsRetryCleanly(t *testing.T) {
	ctrl := NewTrayController(nil, TrayCallbacks{})
	ctrl.StartAttachRetry(func() (*mygo.Tray, error) {
		return nil, nil
	}, []time.Duration{5 * time.Second})
	// Close 应立即终止后台等待协程，不泄漏、不竞态
	ctrl.Close()
	ctrl.Close()
}
