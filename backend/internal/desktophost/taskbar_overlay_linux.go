//go:build linux

package desktophost

import (
	"strings"
	"sync"

	"github.com/egoist/mygo"

	"mote/backend/internal/core/contract"
	"mote/backend/internal/core/foundation"
)

// TaskbarOverlayManager 在 Linux 上提供独立托盘实时监控摘要与可一键唤出的置顶快捷浮窗。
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
		m.reconcileIndicator()
	}
	return m.State(), nil
}

func (m *TaskbarOverlayManager) NotifyNativeReady() {
	m.mu.Lock()
	m.nativeReady = true
	headless := m.headlessSim
	m.mu.Unlock()
	if !headless {
		m.reconcileIndicator()
	}
}

func (m *TaskbarOverlayManager) PushSample(sample contract.SystemMetricsSample) {
	m.mu.Lock()
	m.sample = sample
	m.mu.Unlock()
	m.refreshIndicator()
}

func (m *TaskbarOverlayManager) PushAIQuota(snap contract.TaskbarAIQuotaSnapshot) {
	m.mu.Lock()
	m.quota = snap
	m.mu.Unlock()
	m.refreshIndicator()
}

func (m *TaskbarOverlayManager) SelectPlatform(platform string) {
	clean := strings.ToLower(strings.TrimSpace(platform))
	m.mu.Lock()
	m.selectedPlatform = clean
	m.mu.Unlock()
	m.refreshIndicator()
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

func (m *TaskbarOverlayManager) openFloatingCard(kind string) {
	m.mu.Lock()
	cb := m.onOpenPopover
	plat := m.selectedPlatform
	m.mu.Unlock()
	if cb != nil {
		cb(contract.TaskbarAnchorRect{}, contract.TaskbarPopoverTarget{Kind: kind, Platform: plat})
	}
}

func (m *TaskbarOverlayManager) reconcileIndicator() {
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
		m.refreshIndicator()
		return
	}

	tray, err := mygo.NewTray(mygo.TrayOptions{
		Icon:    foundation.BuildAppIconPNG(32),
		ToolTip: "Mote 实时监控与悬浮切号卡",
	})
	if err != nil || tray == nil {
		return
	}
	tray.OnClick(func() {
		m.openFloatingCard("ai")
	})

	m.mu.Lock()
	if !m.cfg.Enabled {
		m.mu.Unlock()
		tray.Destroy()
		return
	}
	m.tray = tray
	m.mu.Unlock()
	m.refreshIndicator()
}

func (m *TaskbarOverlayManager) refreshIndicator() {
	m.mu.Lock()
	tray := m.tray
	cfg := m.cfg
	sample := m.sample
	snap := m.quota
	plat := m.selectedPlatform
	onSettings := m.onOpenSettings
	m.mu.Unlock()
	if tray == nil {
		return
	}
	tray.SetToolTip(formatLinuxStatusTooltip(cfg, sample, snap, plat))
	items := []*mygo.MenuItem{
		{Label: formatCompactMenuBarTitle(cfg, sample, snap, plat), Disabled: true},
		mygo.Separator(),
		{Label: "唤出 AI 快捷切号悬浮卡", Click: func(_ *mygo.MenuItem, _ *mygo.Window) { go m.openFloatingCard("ai") }},
		{Label: "唤出网络雷达悬浮卡", Click: func(_ *mygo.MenuItem, _ *mygo.Window) { go m.openFloatingCard("net") }},
		{Label: "唤出性能与进程悬浮卡", Click: func(_ *mygo.MenuItem, _ *mygo.Window) { go m.openFloatingCard("perf") }},
	}
	if onSettings != nil {
		items = append(items, mygo.Separator(), &mygo.MenuItem{
			Label: "监控设置",
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) { go onSettings() },
		})
	}
	tray.SetMenu(mygo.NewMenu(items))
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
