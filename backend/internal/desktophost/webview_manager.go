package desktophost

import (
	"net/url"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"

	"github.com/egoist/mygo"

	"mote/backend/internal/core/foundation"
)

// WebViewManager 基于 egoist/mygo 管理无边框桌面窗口，关窗时销毁 WebView 释放百兆内存并保活 Go 后台。
type WebViewManager struct {
	mu                  sync.Mutex
	runtimeDir          string
	win                 *mygo.Window
	attached            bool
	headlessSim         bool
	useEmbeddedFrontend bool
	closeHandler        func() error
	onStateChanged      func()
}

func NewWebViewManager(runtimeDir string, headlessSim bool) *WebViewManager {
	return &WebViewManager{
		runtimeDir:  runtimeDir,
		headlessSim: headlessSim,
	}
}

func (m *WebViewManager) SetCloseHandler(fn func() error) {
	m.mu.Lock()
	m.closeHandler = fn
	m.mu.Unlock()
}

func (m *WebViewManager) SetWindowStateChangedCallback(fn func()) {
	m.mu.Lock()
	m.onStateChanged = fn
	m.mu.Unlock()
}

func (m *WebViewManager) SetUseEmbeddedFrontend(enabled bool) {
	m.mu.Lock()
	m.useEmbeddedFrontend = enabled
	m.mu.Unlock()
}

var (
	iconOnce       sync.Once
	cachedIcon256  []byte
)

func (m *WebViewManager) windowIconPNG() []byte {
	iconOnce.Do(func() {
		cachedIcon256 = foundation.BuildAppIconPNG(256)
	})
	return append([]byte(nil), cachedIcon256...)
}

func trustedLocalOrigins(targetURL string) []string {
	origins := []string{"http://127.0.0.1", "http://localhost"}
	if parsed, err := url.Parse(strings.TrimSpace(targetURL)); err == nil && parsed.Scheme != "" && parsed.Host != "" {
		origins = append(origins, strings.ToLower(parsed.Scheme+"://"+parsed.Host))
	}
	return origins
}

func (m *WebViewManager) OpenWindow(targetURL string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.headlessSim {
		m.attached = true
		return nil
	}
	if m.attached && m.win != nil && !m.win.IsDestroyed() {
		_ = m.win.SetIcon(m.windowIconPNG())
		m.win.Show()
		m.win.Focus()
		return nil
	}

	loadURL := targetURL
	if m.useEmbeddedFrontend {
		loadURL = "/"
	}
	opts := mygo.WindowOptions{
		Title:           "Mote",
		URL:             loadURL,
		Width:           1280,
		Height:          820,
		MinWidth:        800,
		MinHeight:       640,
		Frameless:       runtime.GOOS != "darwin",
		Hidden:          true,
		StateKey:        "mote_main_window",
		BackgroundColor: "light-dark(#f7f8fc, #0e121b)",
		Page: mygo.PageOptions{
			TrustedOrigins: trustedLocalOrigins(targetURL),
		},
	}
	if runtime.GOOS == "darwin" {
		opts.TitleBarStyle = mygo.TitleBarHiddenInset
	}

	iconPNG := m.windowIconPNG()
	win := mygo.NewWindow(opts)
	registerActiveDesktopWindow(win)
	_ = win.SetIcon(iconPNG)
	win.OnReadyToShow(func() {
		_ = win.SetIcon(iconPNG)
		win.Show()
		win.Focus()
	})
	win.OnClosed(func() {
		m.mu.Lock()
		wasCurrent := m.win == win
		var handler func() error
		var onChanged func()
		if wasCurrent {
			m.win = nil
			m.attached = false
			handler = m.closeHandler
			onChanged = m.onStateChanged
		}
		m.mu.Unlock()
		if !wasCurrent {
			return
		}
		runtime.GC()
		debug.FreeOSMemory()
		if handler != nil {
			go func() { _ = handler() }()
			return
		}
		if onChanged != nil {
			onChanged()
		}
	})

	m.win = win
	m.attached = true
	return nil
}

func (m *WebViewManager) MinimizeWindow() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.headlessSim && m.win != nil && !m.win.IsDestroyed() {
		m.win.Minimize()
	}
	return nil
}

func (m *WebViewManager) MaximizeWindow() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.headlessSim && m.win != nil && !m.win.IsDestroyed() {
		m.win.ToggleMaximize()
	}
	return nil
}

func (m *WebViewManager) CloseWindow() error {
	m.mu.Lock()
	handler := m.closeHandler
	m.mu.Unlock()
	if handler != nil {
		return handler()
	}
	return m.UnloadWindowToBackground()
}

func (m *WebViewManager) UnloadWindowToBackground() error {
	m.mu.Lock()
	m.attached = false
	if m.headlessSim {
		m.mu.Unlock()
		return nil
	}
	winToClose := m.win
	m.win = nil
	m.mu.Unlock()

	if winToClose != nil && !winToClose.IsDestroyed() {
		winToClose.Close()
	}
	return nil
}

func (m *WebViewManager) IsWindowAttached() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.headlessSim {
		return m.attached
	}
	return m.attached && m.win != nil && !m.win.IsDestroyed()
}
