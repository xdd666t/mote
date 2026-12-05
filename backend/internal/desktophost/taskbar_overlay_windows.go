//go:build windows

package desktophost

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"mote/backend/internal/core/contract"
	"mote/backend/internal/core/foundation"
)

var (
	ovUser32   = syscall.NewLazyDLL("user32.dll")
	ovGdi32    = syscall.NewLazyDLL("gdi32.dll")
	ovShell32  = syscall.NewLazyDLL("shell32.dll")
	ovKernel32 = syscall.NewLazyDLL("kernel32.dll")

	procRegisterClassExW              = ovUser32.NewProc("RegisterClassExW")
	procCreateWindowExW               = ovUser32.NewProc("CreateWindowExW")
	procDestroyWindow                 = ovUser32.NewProc("DestroyWindow")
	procDefWindowProcW                = ovUser32.NewProc("DefWindowProcW")
	procGetMessageW                   = ovUser32.NewProc("GetMessageW")
	procTranslateMessage              = ovUser32.NewProc("TranslateMessage")
	procDispatchMessageW              = ovUser32.NewProc("DispatchMessageW")
	procPostMessageW                  = ovUser32.NewProc("PostMessageW")
	procPostQuitMessage               = ovUser32.NewProc("PostQuitMessage")
	procShowWindow                    = ovUser32.NewProc("ShowWindow")
	procSetWindowPos                  = ovUser32.NewProc("SetWindowPos")
	procUpdateLayeredWindow           = ovUser32.NewProc("UpdateLayeredWindow")
	procGetWindowLongPtrW             = ovUser32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW             = ovUser32.NewProc("SetWindowLongPtrW")
	procFindWindowW                   = ovUser32.NewProc("FindWindowW")
	procFindWindowExW                 = ovUser32.NewProc("FindWindowExW")
	procGetWindowRect                 = ovUser32.NewProc("GetWindowRect")
	procGetForegroundWindow           = ovUser32.NewProc("GetForegroundWindow")
	procGetClassNameW                 = ovUser32.NewProc("GetClassNameW")
	procMonitorFromWindow             = ovUser32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW               = ovUser32.NewProc("GetMonitorInfoW")
	procGetDpiForWindow               = ovUser32.NewProc("GetDpiForWindow")
	procSetTimer                      = ovUser32.NewProc("SetTimer")
	procKillTimer                     = ovUser32.NewProc("KillTimer")
	procGetDC                         = ovUser32.NewProc("GetDC")
	procReleaseDC                     = ovUser32.NewProc("ReleaseDC")
	procGetCursorPos                  = ovUser32.NewProc("GetCursorPos")
	procSetCapture                    = ovUser32.NewProc("SetCapture")
	procReleaseCapture                = ovUser32.NewProc("ReleaseCapture")
	procSetForegroundWindow           = ovUser32.NewProc("SetForegroundWindow")
	procCreatePopupMenu               = ovUser32.NewProc("CreatePopupMenu")
	procAppendMenuW                   = ovUser32.NewProc("AppendMenuW")
	procTrackPopupMenuEx              = ovUser32.NewProc("TrackPopupMenuEx")
	procDestroyMenu                   = ovUser32.NewProc("DestroyMenu")
	procLoadCursorW                   = ovUser32.NewProc("LoadCursorW")
	procGetModuleHandleW              = ovKernel32.NewProc("GetModuleHandleW")
	procCreateCompatibleDC            = ovGdi32.NewProc("CreateCompatibleDC")
	procDeleteDC                      = ovGdi32.NewProc("DeleteDC")
	procCreateDIBSection              = ovGdi32.NewProc("CreateDIBSection")
	procSelectObject                  = ovGdi32.NewProc("SelectObject")
	procDeleteObject                  = ovGdi32.NewProc("DeleteObject")
	procSHAppBarMessage               = ovShell32.NewProc("SHAppBarMessage")
	procSHQueryUserNotificationState  = ovShell32.NewProc("SHQueryUserNotificationState")
)

const (
	ovClassName      = "MoteTaskbarNetSpeedOverlay"
	ovMsgSync        = 0x0400 + 41 // WM_USER + 41
	ovMsgClose       = 0x0400 + 42
	ovTimerWatchdog  = 1
	ovWatchdogMs     = 500
	ovWS_POPUP       = 0x80000000
	ovEX_TOPMOST     = 0x00000008
	ovEX_TRANSPARENT = 0x00000020
	ovEX_TOOLWINDOW  = 0x00000080
	ovEX_LAYERED     = 0x00080000
	ovEX_NOACTIVATE  = 0x08000000
	ovGWL_EXSTYLE    = ^uintptr(19) // -20
	ovSW_HIDE        = 0
	ovSW_SHOWNOACT   = 4
	ovHWND_TOPMOST   = ^uintptr(0) // -1
	ovSWP_NOSIZE     = 0x0001
	ovSWP_NOMOVE     = 0x0002
	ovSWP_NOACTIVATE = 0x0010
	ovULW_ALPHA      = 0x00000002
	ovWM_DESTROY     = 0x0002
	ovWM_SETTINGCHG  = 0x001A
	ovWM_MOUSEACT    = 0x0021
	ovWM_TIMER       = 0x0113
	ovWM_MOUSEMOVE   = 0x0200
	ovWM_LBUTTONDOWN = 0x0201
	ovWM_LBUTTONUP   = 0x0202
	ovWM_LBUTTONDBL  = 0x0203
	ovWM_RBUTTONUP   = 0x0205
	ovWM_DPICHANGED  = 0x02E0
	ovWM_NULL        = 0x0000
	ovMA_NOACTIVATE  = 3
	ovMF_STRING      = 0x0000
	ovMF_CHECKED     = 0x0008
	ovMF_SEPARATOR   = 0x0800
	ovTPM_RETURNCMD  = 0x0100
	ovTPM_RIGHTBTN   = 0x0002
	ovIDC_ARROW      = 32512
	ovABM_GETSTATE   = 0x00000004
	ovABS_AUTOHIDE   = 0x00000001
	ovMON_NEAREST    = 2
	ovCS_DBLCLKS     = 0x0008
)

const (
	menuStyleTrio = 1001 + iota
	menuStyleCapsule
	menuStyleMinimal
	menuDockLeft
	menuDockTrayLeft
	menuDockFloating
	menuToggleLock
	menuToggleClickThrough
	menuOpenSettings
	menuHideOverlay
)

type winPOINT struct{ X, Y int32 }
type winSIZE struct{ CX, CY int32 }
type winRECT struct{ Left, Top, Right, Bottom int32 }

type winWNDCLASSEXW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type winMSG struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      winPOINT
}

type winBITMAPINFOHEADER struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type winBITMAPINFO struct {
	BmiHeader winBITMAPINFOHEADER
	BmiColors [1]uint32
}

type winBLENDFUNCTION struct {
	BlendOp             byte
	BlendFlags          byte
	SourceConstantAlpha byte
	AlphaFormat         byte
}

type winMONITORINFO struct {
	CbSize    uint32
	RcMonitor winRECT
	RcWork    winRECT
	DwFlags   uint32
}

type winAPPBARDATA struct {
	CbSize           uint32
	HWnd             uintptr
	UCallbackMessage uint32
	UEdge            uint32
	Rc               winRECT
	LParam           uintptr
}

var (
	activeOverlayMu  sync.Mutex
	activeOverlayMgr *TaskbarOverlayManager
)

// TaskbarOverlayManager 管理无 Explorer 注入的 Win32 透明置顶任务栏网速/三联胶囊。
type TaskbarOverlayManager struct {
	mu                 sync.Mutex
	headlessSim        bool
	cfg                contract.TaskbarMonitorConfig
	sample             contract.SystemMetricsSample
	hwnd               uintptr
	threadRunning      bool
	visible            bool
	systemLightTheme   bool
	hiddenByFullscreen bool
	lastRect           OverlayRect
	lastDPI            int
	onConfigChanged    func(contract.TaskbarMonitorConfig)
	onOpenSettings     func()

	// 拖拽状态（仅在 Win32 UI 线程内访问）
	dragging      bool
	dragStartPt   winPOINT
	dragStartRect OverlayRect
	dragMoved     bool
}

func NewTaskbarOverlayManager(headlessSim bool) *TaskbarOverlayManager {
	return &TaskbarOverlayManager{
		headlessSim:      headlessSim,
		cfg:              contract.DefaultTaskbarMonitorConfig(),
		systemLightTheme: readSystemTaskbarLightTheme(),
		lastDPI:          96,
	}
}

func (m *TaskbarOverlayManager) SetConfigChangedCallback(fn func(contract.TaskbarMonitorConfig)) {
	m.mu.Lock()
	m.onConfigChanged = fn
	m.mu.Unlock()
}

func (m *TaskbarOverlayManager) SetOpenSettingsCallback(fn func()) {
	m.mu.Lock()
	m.onOpenSettings = fn
	m.mu.Unlock()
}

func (m *TaskbarOverlayManager) State() contract.TaskbarMonitorState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return contract.TaskbarMonitorState{
		Config:             m.cfg,
		Visible:            m.visible,
		Supported:          m.headlessSim || foundation.IsDesktopNativeReady(),
		SystemLightTheme:   m.systemLightTheme,
		HiddenByFullscreen: m.hiddenByFullscreen,
	}
}

func (m *TaskbarOverlayManager) ApplyConfig(cfg contract.TaskbarMonitorConfig) (contract.TaskbarMonitorState, error) {
	norm := contract.NormalizeTaskbarMonitorConfig(cfg)
	m.mu.Lock()
	m.cfg = norm
	m.systemLightTheme = readSystemTaskbarLightTheme()
	if m.headlessSim {
		m.visible = norm.Enabled
		m.hiddenByFullscreen = false
		m.mu.Unlock()
		return m.State(), nil
	}
	if !foundation.IsDesktopNativeReady() {
		m.visible = false
		m.mu.Unlock()
		return m.State(), nil
	}
	needStart := norm.Enabled && !m.threadRunning
	hwnd := m.hwnd
	m.mu.Unlock()

	if needStart {
		if err := m.startWindowThread(); err != nil {
			return m.State(), err
		}
	} else if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, ovMsgSync, 0, 0)
	}
	return m.State(), nil
}

func (m *TaskbarOverlayManager) PushSample(sample contract.SystemMetricsSample) {
	m.mu.Lock()
	m.sample = sample
	hwnd := m.hwnd
	enabled := m.cfg.Enabled
	headless := m.headlessSim
	m.mu.Unlock()
	if !headless && enabled && hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, ovMsgSync, 0, 0)
	}
}

func (m *TaskbarOverlayManager) Close() {
	m.mu.Lock()
	hwnd := m.hwnd
	m.cfg.Enabled = false
	m.visible = false
	m.mu.Unlock()
	if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, ovMsgClose, 0, 0)
	}
}

func (m *TaskbarOverlayManager) startWindowThread() error {
	readyCh := make(chan error, 1)
	m.mu.Lock()
	if m.threadRunning {
		m.mu.Unlock()
		return nil
	}
	m.threadRunning = true
	m.mu.Unlock()

	activeOverlayMu.Lock()
	activeOverlayMgr = m
	activeOverlayMu.Unlock()

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		hInst, _, _ := procGetModuleHandleW.Call(0)
		clsName, _ := syscall.UTF16PtrFromString(ovClassName)
		cursor, _, _ := procLoadCursorW.Call(0, ovIDC_ARROW)
		wc := winWNDCLASSEXW{
			CbSize:        uint32(unsafe.Sizeof(winWNDCLASSEXW{})),
			Style:         ovCS_DBLCLKS,
			LpfnWndProc:   syscall.NewCallback(taskbarOverlayWndProc),
			HInstance:     hInst,
			HCursor:       cursor,
			LpszClassName: clsName,
		}
		_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

		exStyle := uintptr(ovEX_TOPMOST | ovEX_TOOLWINDOW | ovEX_NOACTIVATE | ovEX_LAYERED)
		title, _ := syscall.UTF16PtrFromString("Mote Taskbar Monitor")
		hwnd, _, err := procCreateWindowExW.Call(
			exStyle,
			uintptr(unsafe.Pointer(clsName)),
			uintptr(unsafe.Pointer(title)),
			ovWS_POPUP,
			0, 0, 218, 32,
			0, 0, hInst, 0,
		)
		if hwnd == 0 {
			m.mu.Lock()
			m.threadRunning = false
			m.mu.Unlock()
			readyCh <- fmt.Errorf("创建任务栏叠加窗失败: %v", err)
			return
		}

		m.mu.Lock()
		m.hwnd = hwnd
		m.mu.Unlock()

		_, _, _ = procSetTimer.Call(hwnd, ovTimerWatchdog, ovWatchdogMs, 0)
		m.syncWindowOnUIThread(hwnd, true)
		readyCh <- nil

		var msg winMSG
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}

		m.mu.Lock()
		if m.hwnd == hwnd {
			m.hwnd = 0
		}
		m.visible = false
		m.threadRunning = false
		m.mu.Unlock()
	}()

	return <-readyCh
}

func taskbarOverlayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	activeOverlayMu.Lock()
	mgr := activeOverlayMgr
	activeOverlayMu.Unlock()
	if mgr == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	}

	switch msg {
	case ovWM_MOUSEACT:
		return ovMA_NOACTIVATE
	case ovMsgSync:
		mgr.syncWindowOnUIThread(hwnd, false)
		return 0
	case ovMsgClose:
		_, _, _ = procKillTimer.Call(hwnd, ovTimerWatchdog)
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0
	case ovWM_TIMER:
		if wParam == ovTimerWatchdog {
			mgr.syncWindowOnUIThread(hwnd, true)
		}
		return 0
	case ovWM_SETTINGCHG, ovWM_DPICHANGED:
		mgr.mu.Lock()
		mgr.systemLightTheme = readSystemTaskbarLightTheme()
		mgr.mu.Unlock()
		mgr.syncWindowOnUIThread(hwnd, true)
		return 0
	case ovWM_LBUTTONDOWN:
		mgr.handleMouseDown(hwnd)
		return 0
	case ovWM_MOUSEMOVE:
		mgr.handleMouseMove(hwnd)
		return 0
	case ovWM_LBUTTONUP:
		mgr.handleMouseUp(hwnd)
		return 0
	case ovWM_LBUTTONDBL:
		mgr.triggerOpenSettings()
		return 0
	case ovWM_RBUTTONUP:
		mgr.showContextMenu(hwnd)
		return 0
	case ovWM_DESTROY:
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}

	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

func (m *TaskbarOverlayManager) syncWindowOnUIThread(hwnd uintptr, refreshGeometry bool) {
	m.mu.Lock()
	cfg := m.cfg
	sample := m.sample
	light := m.systemLightTheme
	m.mu.Unlock()

	if !cfg.Enabled {
		_, _, _ = procShowWindow.Call(hwnd, ovSW_HIDE)
		m.mu.Lock()
		m.visible = false
		m.hiddenByFullscreen = false
		m.mu.Unlock()
		return
	}

	// 更新鼠标穿透扩展样式
	exStyle, _, _ := procGetWindowLongPtrW.Call(hwnd, ovGWL_EXSTYLE)
	wantEx := exStyle
	if cfg.ClickThrough {
		wantEx |= ovEX_TRANSPARENT
	} else {
		wantEx &^= ovEX_TRANSPARENT
	}
	if wantEx != exStyle {
		_, _, _ = procSetWindowLongPtrW.Call(hwnd, ovGWL_EXSTYLE, wantEx)
	}

	tbHwnd, tbRect, trayRect, monRect, dpi, autoHidden := queryTaskbarGeometry(hwnd)
	if refreshGeometry {
		light = readSystemTaskbarLightTheme()
	}

	hideFS := false
	if cfg.HideOnFullscreen && isFullscreenBlockingMonitor(hwnd, tbHwnd, monRect) {
		hideFS = true
	}
	if cfg.Dock != "floating" && autoHidden {
		hideFS = true
	}

	if hideFS {
		_, _, _ = procShowWindow.Call(hwnd, ovSW_HIDE)
		m.mu.Lock()
		m.visible = false
		m.hiddenByFullscreen = true
		m.systemLightTheme = light
		m.mu.Unlock()
		return
	}

	rect := m.lastRect
	if !m.dragging || rect.Width() <= 0 {
		rect = ComputeTaskbarOverlayRect(cfg, dpi, tbRect, trayRect, monRect)
	}
	m.lastRect = rect
	m.lastDPI = dpi

	img := RenderTaskbarOverlayRGBA(rect.Width(), rect.Height(), dpi, cfg, sample, light)
	presentLayeredBitmap(hwnd, rect, img)

	_, _, _ = procShowWindow.Call(hwnd, ovSW_SHOWNOACT)
	_, _, _ = procSetWindowPos.Call(hwnd, ovHWND_TOPMOST, 0, 0, 0, 0, ovSWP_NOMOVE|ovSWP_NOSIZE|ovSWP_NOACTIVATE)

	m.mu.Lock()
	m.visible = true
	m.hiddenByFullscreen = false
	m.systemLightTheme = light
	m.mu.Unlock()
}
