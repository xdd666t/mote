//go:build darwin

package desktophost

import (
	"strings"
	"sync"

	"github.com/egoist/mygo"

	"mote/backend/internal/core/contract"
	"mote/backend/internal/core/foundation"
)

// TaskbarOverlayManager 在 macOS 上通过顶部原生菜单栏实时展示精简 AI 额度与网速，
// 左键点击状态项直接弹出复用前端的快捷切号浮窗，右键可切换展示平台或打开监控设置。
type TaskbarOverlayManager struct {
	mu                 sync.Mutex
	headlessSim        bool
	nativeReady        bool
	cfg                contract.TaskbarMonitorConfig
	sample             contract.SystemMetricsSample
	quota              contract.TaskbarAIQuotaSnapshot
	selectedPlatform   string
	tray               *mygo.Tray
	onPlatformSelected func(platform string)
	onConfigChanged    func(contract.TaskbarMonitorConfig)
	onOpenSettings     func()
	quotaMenuProvider  func() contract.TrayContribution
	trayActionHandler  func(actionID string)
	onOpenPopover      func(contract.TaskbarAnchorRect, contract.TaskbarPopoverTarget)
}

func NewTaskbarOverlayManager(headlessSim bool) *TaskbarOverlayManager {
	return &TaskbarOverlayManager{
		headlessSim: headlessSim,
		cfg:         contract.DefaultTaskbarMonitorConfig(),
	}
}

func (m *TaskbarOverlayManager) State() contract.TaskbarMonitorState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return contract.TaskbarMonitorState{
		Config:    m.cfg,
		Visible:   m.cfg.Enabled && (m.tray != nil || m.headlessSim),
		Supported: true,
	}
}

func (m *TaskbarOverlayManager) ApplyConfig(cfg contract.TaskbarMonitorConfig) (contract.TaskbarMonitorState, error) {
	norm := contract.NormalizeTaskbarMonitorConfig(cfg)
	m.mu.Lock()
	m.cfg = norm
	ready := m.nativeReady
	headless := m.headlessSim
	m.mu.Unlock()
	if ready && !headless {
		m.reconcileMenuBar()
	}
	return m.State(), nil
}

func (m *TaskbarOverlayManager) NotifyNativeReady() {
	m.mu.Lock()
	m.nativeReady = true
	headless := m.headlessSim
	m.mu.Unlock()
	if !headless {
		m.reconcileMenuBar()
	}
}

func (m *TaskbarOverlayManager) PushSample(sample contract.SystemMetricsSample) {
	m.mu.Lock()
	m.sample = sample
	m.mu.Unlock()
	m.refreshMenuBarTitle()
}

func (m *TaskbarOverlayManager) PushAIQuota(snap contract.TaskbarAIQuotaSnapshot) {
	m.mu.Lock()
	m.quota = snap
	m.mu.Unlock()
	m.refreshMenuBarTitle()
}

func (m *TaskbarOverlayManager) SelectPlatform(platform string) {
	clean := strings.ToLower(strings.TrimSpace(platform))
	m.mu.Lock()
	m.selectedPlatform = clean
	m.mu.Unlock()
	m.refreshMenuBarTitle()
}

func (m *TaskbarOverlayManager) SetPlatformSelectedCallback(fn func(platform string)) {
	m.mu.Lock()
	m.onPlatformSelected = fn
	m.mu.Unlock()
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

func (m *TaskbarOverlayManager) SetQuotaMenuProvider(fn func() contract.TrayContribution) {
	m.mu.Lock()
	m.quotaMenuProvider = fn
	m.mu.Unlock()
}

func (m *TaskbarOverlayManager) SetTrayActionHandler(fn func(actionID string)) {
	m.mu.Lock()
	m.trayActionHandler = fn
	m.mu.Unlock()
}

func (m *TaskbarOverlayManager) SetOpenPopoverCallback(fn func(contract.TaskbarAnchorRect, contract.TaskbarPopoverTarget)) {
	m.mu.Lock()
	m.onOpenPopover = fn
	m.mu.Unlock()
}

func (m *TaskbarOverlayManager) reconcileMenuBar() {
	m.mu.Lock()
	enabled := m.cfg.Enabled
	existing := m.tray
	if !enabled {
		m.tray = nil
	}
	m.mu.Unlock()

	if !enabled {
		if existing != nil {
			existing.Destroy()
		}
		return
	}
	if existing != nil {
		m.refreshMenuBarTitle()
		return
	}

	tray, err := mygo.NewTray(mygo.TrayOptions{
		Icon:    foundation.BuildAppIconPNG(32),
		ToolTip: "Mote 实时监控与 AI 快捷切号",
	})
	if err != nil || tray == nil {
		return
	}
	tray.OnClick(func() {
		m.openPopoverFromTray("ai")
	})
	tray.OnRightClick(func() {
		m.rebuildContextMenu(tray)
		tray.PopUpMenu()
	})

	m.mu.Lock()
	if !m.cfg.Enabled {
		m.mu.Unlock()
		tray.Destroy()
		return
	}
	m.tray = tray
	m.mu.Unlock()
	m.refreshMenuBarTitle()
}

func (m *TaskbarOverlayManager) openPopoverFromTray(kind string) {
	m.mu.Lock()
	cb := m.onOpenPopover
	tray := m.tray
	plat := m.selectedPlatform
	m.mu.Unlock()
	if cb == nil {
		return
	}
	var anchor contract.TaskbarAnchorRect
	if tray != nil {
		b := tray.Bounds()
		anchor = contract.TaskbarAnchorRect{
			Left:   b.X,
			Top:    b.Y,
			Right:  b.X + b.Width,
			Bottom: b.Y + b.Height,
		}
	}
	cb(anchor, contract.TaskbarPopoverTarget{Kind: kind, Platform: plat})
}

func (m *TaskbarOverlayManager) rebuildContextMenu(tray *mygo.Tray) {
	m.mu.Lock()
	snap := m.quota
	selected := m.selectedPlatform
	onSelect := m.onPlatformSelected
	onSettings := m.onOpenSettings
	m.mu.Unlock()

	items := []*mygo.MenuItem{
		{Label: "打开 AI 快捷切号浮窗", Click: func(_ *mygo.MenuItem, _ *mygo.Window) { go m.openPopoverFromTray("ai") }},
		{Label: "打开网络雷达", Click: func(_ *mygo.MenuItem, _ *mygo.Window) { go m.openPopoverFromTray("net") }},
		{Label: "打开性能与进程", Click: func(_ *mygo.MenuItem, _ *mygo.Window) { go m.openPopoverFromTray("perf") }},
	}
	if len(snap.Platforms) > 0 {
		items = append(items, mygo.Separator())
		sub := make([]*mygo.MenuItem, 0, len(snap.Platforms))
		for _, p := range snap.Platforms {
			platID := p.Platform
			label := strings.TrimSpace(p.ShortName)
			if label == "" {
				label = platID
			}
			if p.PrimaryText != "" {
				label += " (" + p.PrimaryText + ")"
			}
			sub = append(sub, &mygo.MenuItem{
				Label:   label,
				Checked: strings.EqualFold(platID, selected),
				Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
					m.SelectPlatform(platID)
					if onSelect != nil {
						go onSelect(platID)
					}
				},
			})
		}
		items = append(items, &mygo.MenuItem{Label: "菜单栏展示平台", Submenu: sub})
	}
	if onSettings != nil {
		items = append(items, mygo.Separator(), &mygo.MenuItem{
			Label: "监控与胶囊设置",
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) { go onSettings() },
		})
	}
	tray.SetMenu(mygo.NewMenu(items))
}

func (m *TaskbarOverlayManager) refreshMenuBarTitle() {
	m.mu.Lock()
	tray := m.tray
	cfg := m.cfg
	sample := m.sample
	snap := m.quota
	plat := m.selectedPlatform
	m.mu.Unlock()
	if tray == nil {
		return
	}
	tray.SetTitle(formatCompactMenuBarTitle(cfg, sample, snap, plat))
}

func (m *TaskbarOverlayManager) Close() {
	m.mu.Lock()
	tray := m.tray
	m.tray = nil
	m.mu.Unlock()
	if tray != nil {
		tray.Destroy()
	}
}
