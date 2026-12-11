package desktophost

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

func TestWebViewManagerMaximizeDoesNotDeadlockWithReentrantStateCallback(t *testing.T) {
	mgr := NewWebViewManager("", false)
	var currentWin mygo.Window
	mgr.mu.Lock()
	mgr.win = &currentWin
	mgr.attached = true
	mgr.mu.Unlock()

	var notifyDone sync.WaitGroup
	var calls atomic.Int32
	mgr.SetWindowStateChangedCallback(func() {
		defer notifyDone.Done()
		_ = mgr.IsWindowAttached()
		calls.Add(1)
	})

	mgr.toggleHook = func(win *mygo.Window) {
		notifyDone.Add(1)
		// 模拟 mygo 主线程在 ToggleMaximize 期间同步触发 OnMaximize -> notifyStateIfCurrent
		mgr.notifyStateIfCurrent(win)
	}

	done := make(chan struct{})
	go func() {
		_ = mgr.MaximizeWindow()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("MaximizeWindow deadlocked when OnMaximize callback re-entered WebViewManager")
	}

	notifyDone.Wait()
	if calls.Load() != 1 {
		t.Fatalf("expected 1 reentrant window state callback, got %d", calls.Load())
	}
}

func TestWebViewManagerHeadlessMaximizeToggleAndStatus(t *testing.T) {
	mgr := NewWebViewManager("", true)
	var stateNotifications atomic.Int32
	mgr.SetWindowStateChangedCallback(func() {
		stateNotifications.Add(1)
	})
	if err := mgr.OpenWindow("http://127.0.0.1:18180"); err != nil {
		t.Fatalf("OpenWindow failed: %v", err)
	}
	if !mgr.IsWindowAttached() || mgr.IsWindowMaximized() {
		t.Fatalf("expected attached=true maximized=false initially")
	}
	if err := mgr.MaximizeWindow(); err != nil {
		t.Fatalf("MaximizeWindow failed: %v", err)
	}
	if !mgr.IsWindowMaximized() || stateNotifications.Load() != 1 {
		t.Fatalf("expected maximized=true and 1 callback, got max=%v calls=%d", mgr.IsWindowMaximized(), stateNotifications.Load())
	}
	if err := mgr.MaximizeWindow(); err != nil {
		t.Fatalf("second MaximizeWindow failed: %v", err)
	}
	if mgr.IsWindowMaximized() || stateNotifications.Load() != 2 {
		t.Fatalf("expected maximized=false and 2 callbacks, got max=%v calls=%d", mgr.IsWindowMaximized(), stateNotifications.Load())
	}
}
