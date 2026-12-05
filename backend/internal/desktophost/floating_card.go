package desktophost

import (
	"strings"
	"sync"

	"github.com/egoist/mygo"

	"mote/backend/internal/app/background"
	"mote/backend/internal/core/foundation"
)

// FloatingCardManager 基于 mygo 管理独立无边框置顶悬浮额度小窗（与主窗口共享本地 RPC/SSE）。
type FloatingCardManager struct {
	mu                  sync.Mutex
	win                 *mygo.Window
	headlessSim         bool
	useEmbeddedFrontend bool
	visible             bool
	alwaysOnTop         bool
	opacity             float64
}

func NewFloatingCardManager(headlessSim bool) *FloatingCardManager {
	return &FloatingCardManager{
		headlessSim: headlessSim,
		alwaysOnTop: true,
		opacity:     0.96,
	}
}

func (m *FloatingCardManager) SetUseEmbeddedFrontend(enabled bool) {
	m.mu.Lock()
	m.useEmbeddedFrontend = enabled
	m.mu.Unlock()
}

func (m *FloatingCardManager) FloatingCardState() background.FloatingCardState {
	m.mu.Lock()
	defer m.mu.Unlock()
	vis := m.visible
	if !m.headlessSim {
		vis = m.win != nil && !m.win.IsDestroyed() && m.win.IsVisible()
	}
	return background.FloatingCardState{
		Visible:     vis,
		AlwaysOnTop: m.alwaysOnTop,
		Opacity:     m.opacity,
		Supported:   m.headlessSim || foundation.IsDesktopNativeReady(),
	}
}

func (m *FloatingCardManager) ToggleFloatingCard(baseURL string, visible *bool) (background.FloatingCardState, error) {
	m.mu.Lock()
	curVisible := m.visible
	if !m.headlessSim {
		curVisible = m.win != nil && !m.win.IsDestroyed() && m.win.IsVisible()
	}
	wantVisible := !curVisible
	if visible != nil {
		wantVisible = *visible
	}

	if m.headlessSim {
		m.visible = wantVisible
		st := background.FloatingCardState{
			Visible:     m.visible,
			AlwaysOnTop: m.alwaysOnTop,
			Opacity:     m.opacity,
			Supported:   true,
		}
		m.mu.Unlock()
		return st, nil
	}

	if !wantVisible {
		win := m.win
		m.visible = false
		m.mu.Unlock()
		if win != nil && !win.IsDestroyed() {
			win.Hide()
		}
		return m.FloatingCardState(), nil
	}

	if m.win != nil && !m.win.IsDestroyed() {
		win := m.win
		top := m.alwaysOnTop
		op := m.opacity
		m.visible = true
		m.mu.Unlock()
		win.SetAlwaysOnTop(top)
		win.SetOpacity(op)
		win.Show()
		win.Focus()
		return m.FloatingCardState(), nil
	}

	loadURL := strings.TrimRight(baseURL, "/") + "/?view=floating-card"
	if m.useEmbeddedFrontend {
		loadURL = "/?view=floating-card"
	}
	top := m.alwaysOnTop
	op := m.opacity
	opts := mygo.WindowOptions{
		Title:           "Mote AI 悬浮额度卡",
		URL:             loadURL,
		Width:           336,
		Height:          248,
		MinWidth:        296,
		MinHeight:       196,
		MaxWidth:        460,
		MaxHeight:       380,
		Frameless:       true,
		Hidden:          true,
		AlwaysOnTop:     top,
		SkipTaskbar:     true,
		DisableMaximize: true,
		StateKey:        "mote_aihub_floating_card",
		BackgroundColor: "light-dark(#f7f8fc, #0e121b)",
		Page: mygo.PageOptions{
			TrustedOrigins: trustedLocalOrigins(baseURL),
		},
	}

	win := mygo.NewWindow(opts)
	win.SetAlwaysOnTop(top)
	win.SetOpacity(op)
	win.OnReadyToShow(func() {
		win.SetAlwaysOnTop(top)
		win.SetOpacity(op)
		win.Show()
	})
	win.OnClosed(func() {
		m.mu.Lock()
		if m.win == win {
			m.win = nil
			m.visible = false
		}
		m.mu.Unlock()
	})
	m.win = win
	m.visible = true
	m.mu.Unlock()
	return m.FloatingCardState(), nil
}

func (m *FloatingCardManager) SetFloatingCardOptions(alwaysOnTop *bool, opacity *float64) background.FloatingCardState {
	m.mu.Lock()
	if alwaysOnTop != nil {
		m.alwaysOnTop = *alwaysOnTop
	}
	if opacity != nil {
		v := *opacity
		if v < 0.55 {
			v = 0.55
		}
		if v > 1.0 {
			v = 1.0
		}
		m.opacity = v
	}
	win := m.win
	top := m.alwaysOnTop
	op := m.opacity
	headless := m.headlessSim
	m.mu.Unlock()

	if !headless && win != nil && !win.IsDestroyed() {
		win.SetAlwaysOnTop(top)
		win.SetOpacity(op)
	}
	return m.FloatingCardState()
}

func (m *FloatingCardManager) CloseFloatingCard() {
	m.mu.Lock()
	win := m.win
	m.win = nil
	m.visible = false
	headless := m.headlessSim
	m.mu.Unlock()
	if !headless && win != nil && !win.IsDestroyed() {
		win.Close()
	}
}
