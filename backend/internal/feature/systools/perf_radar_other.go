//go:build !windows

package systools

import "fmt"

type perfCollector struct{}

func newPerfCollector() *perfCollector { return &perfCollector{} }

func (c *perfCollector) Sample(_ string) ([]float64, int, []ProcessGroupEntry, []DiskSpaceEntry) {
	return []float64{}, 0, []ProcessGroupEntry{}, []DiskSpaceEntry{}
}

func TrimUserWorkingSets() MemoryTrimResult {
	return MemoryTrimResult{}
}

func OpenDriveInExplorer(_ string) error {
	return fmt.Errorf("当前平台不支持打开 Windows 盘符")
}

func LaunchTaskManager() error {
	return fmt.Errorf("当前平台不支持启动 Windows 任务管理器")
}
