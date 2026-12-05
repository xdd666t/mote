package desktophost

import (
	"strings"
	"sync"

	"github.com/egoist/mygo"

	"mote/backend/internal/core/contract"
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
	hoverOpaque         bool
}

func NewFloatingCardManager(headlessSim bool) *FloatingCardManager {
	return &FloatingCardManager{
		headlessSim: headlessSim,
		alwaysOnTop: true,
		opacity:     1.0,
	}
}

func (m *FloatingCardManager) effectiveOpacityLocked() float64 {
	if m.hoverOpaque {
		return 1.0
	}
	return m.opacity
}

// EffectiveOpacity 返回当前实际应用到原生窗口的不透明度（供测试与状态诊断）。
func (m *FloatingCardManager) EffectiveOpacity() float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.effectiveOpacityLocked()
}

func (m *FloatingCardManager) SetUseEmbeddedFrontend(enabled bool) {
	m.mu.Lock()
	m.useEmbeddedFrontend = enabled
	m.mu.Unlock()
}

func (m *FloatingCardManager) FloatingCardState() contract.FloatingCardState {
	m.mu.Lock()
	defer m.mu.Unlock()
	vis := m.visible
	if !m.headlessSim {
		vis = m.win != nil && !m.win.IsDestroyed() && m.win.IsVisible()
	}
	return contract.FloatingCardState{
		Visible:     vis,
		AlwaysOnTop: m.alwaysOnTop,
		Opacity:     m.opacity,
		Supported:   m.headlessSim || foundation.IsDesktopNativeReady(),
	}
}

func (m *FloatingCardManager) ToggleFloatingCard(baseURL string, visible *bool) (contract.FloatingCardState, error) {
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
		m.hoverOpaque = false
		st := contract.FloatingCardState{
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
		m.hoverOpaque = false
		m.mu.Unlock()
		if win != nil && !win.IsDestroyed() {
			win.Hide()
		}
		return m.FloatingCardState(), nil
	}

	if m.win != nil && !m.win.IsDestroyed() {
		win := m.win
		top := m.alwaysOnTop
		m.hoverOpaque = false
		op := m.effectiveOpacityLocked()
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
	m.hoverOpaque = false
	op := m.effectiveOpacityLocked()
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

func (m *FloatingCardManager) SetFloatingCardOptions(opts contract.FloatingCardOptions) contract.FloatingCardState {
	m.mu.Lock()
	if opts.AlwaysOnTop != nil {
		m.alwaysOnTop = *opts.AlwaysOnTop
	}
	if opts.Opacity != nil {
		v := *opts.Opacity
		if v < 0.50 {
			v = 0.50
		}
		if v > 1.0 {
			v = 1.0
		}
		m.opacity = v
	}
	if opts.HoverOpaque != nil {
		m.hoverOpaque = *opts.HoverOpaque
	}
	win := m.win
	top := m.alwaysOnTop
	op := m.effectiveOpacityLocked()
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
	m.hoverOpaque = false
	headless := m.headlessSim
	m.mu.Unlock()
	if !headless && win != nil && !win.IsDestroyed() {
		win.Close()
	}
}
