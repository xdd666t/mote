package desktophost

import (
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"mote/backend/internal/core/contract"
)

const (
	popoverLogicalW     = 338
	popoverLogicalH     = 440
	popoverIdleCloseDur = 90 * time.Second
)

// TaskbarPopoverManager 管理点击任务栏 AI 额度区时在正上方弹出的无边框 Fluent 快捷切号浮层。
// 首次点击懒加载 WebView2，失焦自动隐藏，静置 90 秒自动销毁释放渲染进程内存。
type TaskbarPopoverManager struct {
	mu                  sync.Mutex
	win                 *mygo.Window
	headlessSim         bool
	useEmbeddedFrontend bool
	visible             bool
	activePlatform      string
	lastAnchor          contract.TaskbarAnchorRect
	lastShownAt         time.Time
	idleTimer           *time.Timer
	blurWatchStop       chan struct{}
}

func NewTaskbarPopoverManager(headlessSim bool) *TaskbarPopoverManager {
	return &TaskbarPopoverManager{headlessSim: headlessSim}
}

func (m *TaskbarPopoverManager) SetUseEmbeddedFrontend(enabled bool) {
	m.mu.Lock()
	m.useEmbeddedFrontend = enabled
	m.mu.Unlock()
}

func (m *TaskbarPopoverManager) TogglePopover(baseURL string, anchor contract.TaskbarAnchorRect, platform string) error {
	cleanPlatform := strings.ToLower(strings.TrimSpace(platform))
	m.mu.Lock()
	if m.headlessSim {
		if m.visible && (cleanPlatform == "" || cleanPlatform == m.activePlatform) {
			m.visible = false
		} else {
			m.visible = true
			m.activePlatform = cleanPlatform
			m.lastAnchor = anchor
		}
		m.mu.Unlock()
		return nil
	}

	// 若当前正在展示同一平台，则单击视为收起（Toggle）
	isWinVisible := m.win != nil && !m.win.IsDestroyed() && m.visible && m.win.IsVisible()
	if isWinVisible && (cleanPlatform == "" || cleanPlatform == m.activePlatform) {
		m.mu.Unlock()
		m.HidePopover()
		return nil
	}

	m.cancelIdleTimerLocked()
	m.activePlatform = cleanPlatform
	m.lastAnchor = anchor
	m.lastShownAt = time.Now()

	if m.win != nil && !m.win.IsDestroyed() {
		win := m.win
		m.visible = true
		m.mu.Unlock()
		m.presentPopoverWindow(win, anchor)
		m.startBlurWatcher(win)
		return nil
	}

	opts := buildTaskbarPopoverWindowOptions(baseURL, cleanPlatform, m.useEmbeddedFrontend)
	win := mygo.NewWindow(opts)
	win.SetAlwaysOnTop(true)
	win.OnReadyToShow(func() {
		m.mu.Lock()
		a := m.lastAnchor
		m.visible = true
		m.lastShownAt = time.Now()
		m.mu.Unlock()
		m.presentPopoverWindow(win, a)
		m.startBlurWatcher(win)
	})
	win.OnClosed(func() {
		m.mu.Lock()
		m.stopBlurWatcherLocked()
		m.cancelIdleTimerLocked()
		if m.win == win {
			m.win = nil
			m.visible = false
		}
		m.mu.Unlock()
	})
	m.win = win
	m.visible = true
	m.mu.Unlock()
	return nil
}

func (m *TaskbarPopoverManager) HidePopover() {
	m.mu.Lock()
	m.stopBlurWatcherLocked()
	win := m.win
	wasVisible := m.visible
	m.visible = false
	headless := m.headlessSim
	if !headless && win != nil && !win.IsDestroyed() && wasVisible {
		m.scheduleIdleCloseLocked(win)
	}
	m.mu.Unlock()

	if !headless && win != nil && !win.IsDestroyed() && wasVisible {
		win.Hide()
	}
}

func (m *TaskbarPopoverManager) ClosePopover() {
	m.mu.Lock()
	m.stopBlurWatcherLocked()
	m.cancelIdleTimerLocked()
	win := m.win
	m.win = nil
	m.visible = false
	headless := m.headlessSim
	m.mu.Unlock()

	if !headless && win != nil && !win.IsDestroyed() {
		win.Close()
	}
}

func (m *TaskbarPopoverManager) cancelIdleTimerLocked() {
	if m.idleTimer != nil {
		m.idleTimer.Stop()
		m.idleTimer = nil
	}
}

func (m *TaskbarPopoverManager) scheduleIdleCloseLocked(win *mygo.Window) {
	m.cancelIdleTimerLocked()
	m.idleTimer = time.AfterFunc(popoverIdleCloseDur, func() {
		m.mu.Lock()
		if m.visible || m.win != win {
			m.mu.Unlock()
			return
		}
		m.win = nil
		m.idleTimer = nil
		m.mu.Unlock()
		if win != nil && !win.IsDestroyed() {
			win.Close()
		}
	})
}

func (m *TaskbarPopoverManager) stopBlurWatcherLocked() {
	if m.blurWatchStop != nil {
		close(m.blurWatchStop)
		m.blurWatchStop = nil
	}
}

func (m *TaskbarPopoverManager) presentPopoverWindow(win *mygo.Window, anchor contract.TaskbarAnchorRect) {
	if win == nil || win.IsDestroyed() {
		return
	}
	win.SetAlwaysOnTop(true)
	win.Show()
	win.Focus()
	mygo.RunOnMain(func() {
		if win.IsDestroyed() {
			return
		}
		hwnd := win.NativeHandle()
		positionTaskbarPopoverNative(hwnd, anchor, popoverLogicalW, popoverLogicalH)
		bringWindowToFront(hwnd, true)
	})
}

func (m *TaskbarPopoverManager) startBlurWatcher(win *mygo.Window) {
	m.mu.Lock()
	m.stopBlurWatcherLocked()
	stopCh := make(chan struct{})
	m.blurWatchStop = stopCh
	shownAt := m.lastShownAt
	m.mu.Unlock()

	go func() {
		ticker := time.NewTicker(120 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				if time.Since(shownAt) < 350*time.Millisecond {
					continue
				}
				if win == nil || win.IsDestroyed() {
					return
				}
				if !isPopoverWindowFocused(win.NativeHandle()) {
					m.HidePopover()
					return
				}
			}
		}
	}()
}

func buildTaskbarPopoverWindowOptions(baseURL string, platform string, useEmbeddedFrontend bool) mygo.WindowOptions {
	query := "view=taskbar-popover"
	if platform != "" {
		query += "&platform=" + url.QueryEscape(platform)
	}
	loadURL := strings.TrimRight(baseURL, "/") + "/?" + query
	if useEmbeddedFrontend {
		loadURL = "/?" + query
	}
	return mygo.WindowOptions{
		Title:           "Mote AI 快捷切号",
		URL:             loadURL,
		Width:           popoverLogicalW,
		Height:          popoverLogicalH,
		MinWidth:        310,
		MinHeight:       320,
		MaxWidth:        420,
		MaxHeight:       540,
		Frameless:       true,
		Hidden:          true,
		AlwaysOnTop:     true,
		SkipTaskbar:     true,
		DisableMaximize: true,
		StateKey:        "mote_taskbar_ai_popover",
		BackgroundColor: "light-dark(#f8f9fc, #121621)",
		Page: mygo.PageOptions{
			TrustedOrigins: trustedLocalOrigins(baseURL),
		},
	}
}
