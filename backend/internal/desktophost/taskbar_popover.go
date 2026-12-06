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
	popoverNetLogicalW  = 356
	popoverNetLogicalH  = 486
	popoverPerfLogicalW = 356
	popoverPerfLogicalH = 496
	popoverIdleCloseDur = 90 * time.Second
)

func popoverDimensionsForKind(kind string) (int, int) {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "net":
		return popoverNetLogicalW, popoverNetLogicalH
	case "perf":
		return popoverPerfLogicalW, popoverPerfLogicalH
	default:
		return popoverLogicalW, popoverLogicalH
	}
}

func popoverTitleForKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "net":
		return "Mote 网络雷达"
	case "perf":
		return "Mote 性能与进程"
	default:
		return "Mote AI 快捷切号"
	}
}

// TaskbarPopoverManager 管理点击任务栏网速 / CPU&RAM / AI 额度区时在正上方弹出的无边框 Fluent 浮层。
// 三类浮窗复用单个轻量 WebView2：首次点击懒加载、跨区 0ms 瞬切并平滑移位、失焦自动隐藏、静置 90 秒销毁释放内存。
type TaskbarPopoverManager struct {
	mu                  sync.Mutex
	win                 *mygo.Window
	headlessSim         bool
	useEmbeddedFrontend bool
	visible             bool
	activeTarget        contract.TaskbarPopoverTarget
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

func isSamePopoverTarget(a, b contract.TaskbarPopoverTarget) bool {
	if a.Kind != b.Kind {
		return false
	}
	if a.Kind == "ai" {
		return b.Platform == "" || a.Platform == b.Platform
	}
	return true
}

func (m *TaskbarPopoverManager) TogglePopover(baseURL string, anchor contract.TaskbarAnchorRect, target contract.TaskbarPopoverTarget) error {
	norm := contract.NormalizeTaskbarPopoverTarget(target)
	m.mu.Lock()
	if m.headlessSim {
		if m.visible && isSamePopoverTarget(m.activeTarget, norm) {
			m.visible = false
		} else {
			m.visible = true
			m.activeTarget = norm
			m.lastAnchor = anchor
		}
		m.mu.Unlock()
		return nil
	}

	// 若当前正在展示同一分区/同一 AI 平台，则单击视为收起（Toggle）
	isWinVisible := m.win != nil && !m.win.IsDestroyed() && m.visible && m.win.IsVisible()
	if isWinVisible && isSamePopoverTarget(m.activeTarget, norm) {
		m.mu.Unlock()
		m.HidePopover()
		return nil
	}

	m.cancelIdleTimerLocked()
	m.activeTarget = norm
	m.lastAnchor = anchor
	m.lastShownAt = time.Now()
	w, h := popoverDimensionsForKind(norm.Kind)

	if m.win != nil && !m.win.IsDestroyed() {
		win := m.win
		m.visible = true
		m.mu.Unlock()
		m.presentPopoverWindow(win, anchor, w, h)
		m.startBlurWatcher(win)
		return nil
	}

	opts := buildTaskbarPopoverWindowOptions(baseURL, norm, m.useEmbeddedFrontend)
	win := mygo.NewWindow(opts)
	win.SetAlwaysOnTop(true)
	win.OnReadyToShow(func() {
		m.mu.Lock()
		a := m.lastAnchor
		curW, curH := popoverDimensionsForKind(m.activeTarget.Kind)
		m.visible = true
		m.lastShownAt = time.Now()
		m.mu.Unlock()
		m.presentPopoverWindow(win, a, curW, curH)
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

func (m *TaskbarPopoverManager) presentPopoverWindow(win *mygo.Window, anchor contract.TaskbarAnchorRect, logicalW, logicalH int) {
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
		positionTaskbarPopoverNative(hwnd, anchor, logicalW, logicalH)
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

func buildTaskbarPopoverWindowOptions(baseURL string, target contract.TaskbarPopoverTarget, useEmbeddedFrontend bool) mygo.WindowOptions {
	norm := contract.NormalizeTaskbarPopoverTarget(target)
	query := "view=" + url.QueryEscape(norm.ViewName())
	if norm.Kind == "ai" && norm.Platform != "" {
		query += "&platform=" + url.QueryEscape(norm.Platform)
	}
	loadURL := strings.TrimRight(baseURL, "/") + "/?" + query
	if useEmbeddedFrontend {
		loadURL = "/?" + query
	}
	w, h := popoverDimensionsForKind(norm.Kind)
	return mygo.WindowOptions{
		Title:           popoverTitleForKind(norm.Kind),
		URL:             loadURL,
		Width:           w,
		Height:          h,
		MinWidth:        310,
		MinHeight:       320,
		MaxWidth:        420,
		MaxHeight:       560,
		Frameless:       true,
		Hidden:          true,
		AlwaysOnTop:     true,
		SkipTaskbar:     true,
		DisableMaximize: true,
		StateKey:        "mote_taskbar_ai_popover",
		BackgroundColor: "light-dark(#f6f7f9, #0f131b)",
		Page: mygo.PageOptions{
			TrustedOrigins: trustedLocalOrigins(baseURL),
		},
	}
}
