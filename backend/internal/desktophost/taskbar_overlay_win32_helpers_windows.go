//go:build windows

package desktophost

import (
	"image"
	"math"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"

	"mote/backend/internal/core/contract"
)

func presentLayeredBitmap(hwnd uintptr, rect OverlayRect, img *image.RGBA) {
	w := rect.Width()
	h := rect.Height()
	if w <= 0 || h <= 0 || img == nil {
		return
	}

	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return
	}
	defer procReleaseDC.Call(0, screenDC)

	memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return
	}
	defer procDeleteDC.Call(memDC)

	bmi := winBITMAPINFO{
		BmiHeader: winBITMAPINFOHEADER{
			BiSize:        uint32(unsafe.Sizeof(winBITMAPINFOHEADER{})),
			BiWidth:       int32(w),
			BiHeight:      -int32(h), // top-down DIB
			BiPlanes:      1,
			BiBitCount:    32,
			BiCompression: 0, // BI_RGB
		},
	}

	var bits unsafe.Pointer
	hBmp, _, _ := procCreateDIBSection.Call(
		memDC,
		uintptr(unsafe.Pointer(&bmi)),
		0,
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	if hBmp == 0 || bits == nil {
		return
	}
	defer procDeleteObject.Call(hBmp)

	dst := unsafe.Slice((*byte)(bits), w*h*4)
	rgbaToPremultipliedBGRA(img, dst)

	oldObj, _, _ := procSelectObject.Call(memDC, hBmp)
	defer procSelectObject.Call(memDC, oldObj)

	dstPt := winPOINT{X: int32(rect.Left), Y: int32(rect.Top)}
	srcPt := winPOINT{X: 0, Y: 0}
	sz := winSIZE{CX: int32(w), CY: int32(h)}
	blend := winBLENDFUNCTION{
		BlendOp:             0, // AC_SRC_OVER
		BlendFlags:          0,
		SourceConstantAlpha: 255,
		AlphaFormat:         1, // AC_SRC_ALPHA
	}

	_, _, _ = procUpdateLayeredWindow.Call(
		hwnd,
		screenDC,
		uintptr(unsafe.Pointer(&dstPt)),
		uintptr(unsafe.Pointer(&sz)),
		memDC,
		uintptr(unsafe.Pointer(&srcPt)),
		0,
		uintptr(unsafe.Pointer(&blend)),
		ovULW_ALPHA,
	)
}

func queryTaskbarGeometry(overlayHwnd uintptr) (tbHwnd uintptr, tbRect, trayRect, monRect OverlayRect, dpi int, autoHidden bool) {
	dpi = 96
	tbCls, _ := syscall.UTF16PtrFromString("Shell_TrayWnd")
	tbHwnd, _, _ = procFindWindowW.Call(uintptr(unsafe.Pointer(tbCls)), 0)
	if tbHwnd != 0 {
		var r winRECT
		_, _, _ = procGetWindowRect.Call(tbHwnd, uintptr(unsafe.Pointer(&r)))
		tbRect = OverlayRect{Left: int(r.Left), Top: int(r.Top), Right: int(r.Right), Bottom: int(r.Bottom)}

		trayCls, _ := syscall.UTF16PtrFromString("TrayNotifyWnd")
		trayHwnd, _, _ := procFindWindowExW.Call(tbHwnd, 0, uintptr(unsafe.Pointer(trayCls)), 0)
		if trayHwnd != 0 {
			var tr winRECT
			_, _, _ = procGetWindowRect.Call(trayHwnd, uintptr(unsafe.Pointer(&tr)))
			trayRect = OverlayRect{Left: int(tr.Left), Top: int(tr.Top), Right: int(tr.Right), Bottom: int(tr.Bottom)}
		}

		if d, _, _ := procGetDpiForWindow.Call(tbHwnd); d >= 96 && d <= 480 {
			dpi = int(d)
		}
		hMon, _, _ := procMonitorFromWindow.Call(tbHwnd, ovMON_NEAREST)
		if hMon != 0 {
			mi := winMONITORINFO{CbSize: uint32(unsafe.Sizeof(winMONITORINFO{}))}
			if ok, _, _ := procGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi))); ok != 0 {
				monRect = OverlayRect{
					Left:   int(mi.RcMonitor.Left),
					Top:    int(mi.RcMonitor.Top),
					Right:  int(mi.RcMonitor.Right),
					Bottom: int(mi.RcMonitor.Bottom),
				}
			}
		}
	} else if overlayHwnd != 0 {
		if d, _, _ := procGetDpiForWindow.Call(overlayHwnd); d >= 96 && d <= 480 {
			dpi = int(d)
		}
	}

	if monRect.Width() == 0 {
		monRect = OverlayRect{Left: 0, Top: 0, Right: 1920, Bottom: 1080}
	}
	if tbRect.Width() == 0 {
		tbRect = OverlayRect{Left: monRect.Left, Top: monRect.Bottom - 48, Right: monRect.Right, Bottom: monRect.Bottom}
	}

	// 检测任务栏自动隐藏且当前收起
	abd := winAPPBARDATA{CbSize: uint32(unsafe.Sizeof(winAPPBARDATA{})), HWnd: tbHwnd}
	state, _, _ := procSHAppBarMessage.Call(ovABM_GETSTATE, uintptr(unsafe.Pointer(&abd)))
	if (state & ovABS_AUTOHIDE) != 0 {
		if tbRect.Height() <= 4 || tbRect.Top >= monRect.Bottom-4 {
			autoHidden = true
		}
	}
	return tbHwnd, tbRect, trayRect, monRect, dpi, autoHidden
}

func isFullscreenBlockingMonitor(overlayHwnd, tbHwnd uintptr, monRect OverlayRect) bool {
	var state uint32
	if hr, _, _ := procSHQueryUserNotificationState.Call(uintptr(unsafe.Pointer(&state))); hr == 0 {
		// QUNS_BUSY=2, QUNS_RUNNING_D3D_FULL_SCREEN=3, QUNS_PRESENTATION_MODE=4
		if state == 2 || state == 3 || state == 4 {
			return true
		}
	}

	fg, _, _ := procGetForegroundWindow.Call()
	if fg == 0 || fg == overlayHwnd || fg == tbHwnd {
		return false
	}
	cls := getWindowClassName(fg)
	switch cls {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd", "NotifyIconOverflowWindow", "Windows.UI.Core.CoreWindow":
		return false
	}
	var r winRECT
	if ok, _, _ := procGetWindowRect.Call(fg, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return false
	}
	return int(r.Left) <= monRect.Left+2 &&
		int(r.Top) <= monRect.Top+2 &&
		int(r.Right) >= monRect.Right-2 &&
		int(r.Bottom) >= monRect.Bottom-2
}

func getWindowClassName(hwnd uintptr) string {
	buf := make([]uint16, 128)
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func readSystemTaskbarLightTheme() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return true
	}
	defer key.Close()
	val, _, err := key.GetIntegerValue("SystemUsesLightTheme")
	if err != nil {
		return true
	}
	return val != 0
}

func (m *TaskbarOverlayManager) handleMouseDown(hwnd uintptr) {
	m.mu.Lock()
	locked := m.cfg.Locked
	m.mu.Unlock()
	if locked {
		return
	}
	var pt winPOINT
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	m.dragging = true
	m.dragMoved = false
	m.dragStartPt = pt
	m.dragStartRect = m.lastRect
	_, _, _ = procSetCapture.Call(hwnd)
}

func (m *TaskbarOverlayManager) handleMouseMove(hwnd uintptr) {
	if !m.dragging {
		return
	}
	var pt winPOINT
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	dx := int(pt.X - m.dragStartPt.X)
	dy := int(pt.Y - m.dragStartPt.Y)
	if dx*dx+dy*dy >= 9 {
		m.dragMoved = true
	}
	if !m.dragMoved {
		return
	}

	m.mu.Lock()
	cfg := m.cfg
	sample := m.sample
	light := m.systemLightTheme
	m.mu.Unlock()

	next := m.dragStartRect
	if cfg.Dock == "floating" {
		next.Left += dx
		next.Right += dx
		next.Top += dy
		next.Bottom += dy
	} else {
		next.Left += dx
		next.Right += dx
	}
	m.lastRect = next
	img := RenderTaskbarOverlayRGBA(next.Width(), next.Height(), m.lastDPI, cfg, sample, light)
	presentLayeredBitmap(hwnd, next, img)
}

func (m *TaskbarOverlayManager) handleMouseUp(hwnd uintptr) {
	if !m.dragging {
		return
	}
	_, _, _ = procReleaseCapture.Call()
	m.dragging = false
	if !m.dragMoved {
		return
	}

	_, tbRect, trayRect, _, dpi, _ := queryTaskbarGeometry(hwnd)
	scale := float64(dpi) / 96.0
	if scale <= 0 {
		scale = 1
	}

	m.mu.Lock()
	cfg := m.cfg
	switch cfg.Dock {
	case "floating":
		cfg.FloatX = m.lastRect.Left
		cfg.FloatY = m.lastRect.Top
	case "tray-left":
		if trayRect.Left > m.lastRect.Right {
			cfg.OffsetX = int(math.Round(float64(trayRect.Left-m.lastRect.Right) / scale))
		}
	default:
		if m.lastRect.Left >= tbRect.Left {
			cfg.OffsetX = int(math.Round(float64(m.lastRect.Left-tbRect.Left) / scale))
		}
	}
	cfg = contract.NormalizeTaskbarMonitorConfig(cfg)
	m.cfg = cfg
	cb := m.onConfigChanged
	m.mu.Unlock()

	if cb != nil {
		go cb(cfg)
	}
}

func (m *TaskbarOverlayManager) triggerOpenSettings() {
	m.mu.Lock()
	cb := m.onOpenSettings
	m.mu.Unlock()
	if cb != nil {
		go cb()
	}
}

func (m *TaskbarOverlayManager) showContextMenu(hwnd uintptr) {
	m.mu.Lock()
	cfg := m.cfg
	m.mu.Unlock()

	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hMenu)

	addItem := func(id uintptr, label string, checked bool) {
		flags := uintptr(ovMF_STRING)
		if checked {
			flags |= ovMF_CHECKED
		}
		ptr, _ := syscall.UTF16PtrFromString(label)
		_, _, _ = procAppendMenuW.Call(hMenu, flags, id, uintptr(unsafe.Pointer(ptr)))
	}
	addSep := func() {
		_, _, _ = procAppendMenuW.Call(hMenu, ovMF_SEPARATOR, 0, 0)
	}

	addItem(menuStyleTrio, "三联状态胶囊（网速 + CPU + 内存）", cfg.Style == "trio")
	addItem(menuStyleCapsule, "精致网速胶囊", cfg.Style == "capsule")
	addItem(menuStyleMinimal, "极简原生文字", cfg.Style == "minimal")
	addSep()
	addItem(menuDockLeft, "停靠：任务栏左下角", cfg.Dock == "left")
	addItem(menuDockTrayLeft, "停靠：系统托盘左侧", cfg.Dock == "tray-left")
	addItem(menuDockFloating, "停靠：桌面自由悬浮", cfg.Dock == "floating")
	addSep()
	addItem(menuToggleLock, "锁定位置（防误拖）", cfg.Locked)
	addItem(menuToggleClickThrough, "鼠标穿透", cfg.ClickThrough)
	addSep()
	addItem(menuOpenSettings, "打开「系统工具」设置...", false)
	addItem(menuHideOverlay, "隐藏任务栏网速条", false)

	var pt winPOINT
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWindow.Call(hwnd)
	cmd, _, _ := procTrackPopupMenuEx.Call(
		hMenu,
		ovTPM_RETURNCMD|ovTPM_RIGHTBTN,
		uintptr(pt.X),
		uintptr(pt.Y),
		hwnd,
		0,
	)
	_, _, _ = procPostMessageW.Call(hwnd, ovWM_NULL, 0, 0)

	if cmd == 0 {
		return
	}
	if cmd == menuOpenSettings {
		m.triggerOpenSettings()
		return
	}

	changed := true
	switch cmd {
	case menuStyleTrio:
		cfg.Style = "trio"
	case menuStyleCapsule:
		cfg.Style = "capsule"
	case menuStyleMinimal:
		cfg.Style = "minimal"
	case menuDockLeft:
		cfg.Dock = "left"
	case menuDockTrayLeft:
		cfg.Dock = "tray-left"
	case menuDockFloating:
		cfg.Dock = "floating"
	case menuToggleLock:
		cfg.Locked = !cfg.Locked
	case menuToggleClickThrough:
		cfg.ClickThrough = !cfg.ClickThrough
	case menuHideOverlay:
		cfg.Enabled = false
	default:
		changed = false
	}
	if !changed {
		return
	}
	cfg = contract.NormalizeTaskbarMonitorConfig(cfg)
	m.mu.Lock()
	m.cfg = cfg
	cb := m.onConfigChanged
	m.mu.Unlock()
	m.syncWindowOnUIThread(hwnd, true)
	if cb != nil {
		go cb(cfg)
	}
}

// suppress unused strings import warning if refactored
var _ = strings.TrimSpace
