//go:build !windows

package desktophost

import (
	"sync"

	"mote/backend/internal/core/contract"
)

// TaskbarOverlayManager 在非 Windows 平台提供安全的无头占位实现。
type TaskbarOverlayManager struct {
	mu     sync.Mutex
	cfg    contract.TaskbarMonitorConfig
	sample contract.SystemMetricsSample
}

func NewTaskbarOverlayManager(_ bool) *TaskbarOverlayManager {
	return &TaskbarOverlayManager{
		cfg: contract.DefaultTaskbarMonitorConfig(),
	}
}

func (m *TaskbarOverlayManager) State() contract.TaskbarMonitorState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return contract.TaskbarMonitorState{
		Config:    m.cfg,
		Visible:   false,
		Supported: false,
	}
}

func (m *TaskbarOverlayManager) ApplyConfig(cfg contract.TaskbarMonitorConfig) (contract.TaskbarMonitorState, error) {
	m.mu.Lock()
	m.cfg = contract.NormalizeTaskbarMonitorConfig(cfg)
	m.cfg.Enabled = false
	m.mu.Unlock()
	return m.State(), nil
}

func (m *TaskbarOverlayManager) PushSample(sample contract.SystemMetricsSample) {
	m.mu.Lock()
	m.sample = sample
	m.mu.Unlock()
}

func (m *TaskbarOverlayManager) SetConfigChangedCallback(_ func(contract.TaskbarMonitorConfig)) {}
func (m *TaskbarOverlayManager) SetOpenSettingsCallback(_ func())                              {}
func (m *TaskbarOverlayManager) Close()                                                        {}
