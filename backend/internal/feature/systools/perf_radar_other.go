//go:build !windows

package systools

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"time"

	"mote/backend/internal/core/platform"
	"mote/backend/internal/core/process"
)

type perfCollector struct{}

func newPerfCollector() *perfCollector { return &perfCollector{} }

func (c *perfCollector) Sample(sortBy string) ([]float64, int, []ProcessGroupEntry, []DiskSpaceEntry) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var groups []ProcessGroupEntry
	totalProcs := 0
	if psOut, err := process.RunOneShot(ctx, process.StartOptions{
		Name:       "ps-top",
		Executable: "ps",
		Args:       []string{"-axo", "pid=,pcpu=,rss=,comm="},
	}); err == nil && strings.TrimSpace(psOut) != "" {
		groups, totalProcs = parseUnixPSProcessGroups(psOut, sortBy)
	}

	var disks []DiskSpaceEntry
	if dfOut, err := process.RunOneShot(ctx, process.StartOptions{
		Name:       "df-kp",
		Executable: "df",
		Args:       []string{"-kP"},
	}); err == nil && strings.TrimSpace(dfOut) != "" {
		disks = parseUnixDFDisks(dfOut)
	}

	return []float64{}, totalProcs, groups, disks
}

func TrimUserWorkingSets() MemoryTrimResult {
	return MemoryTrimResult{}
}

func OpenDriveInExplorer(mountPath string) error {
	target := strings.TrimSpace(mountPath)
	if target == "" {
		target = "/"
	}
	if runtime.GOOS == "darwin" {
		_, err := process.LaunchDetached("/usr/bin/open", []string{target})
		return err
	}
	if xdg := platform.FindExecutable([]string{"xdg-open"}, nil); xdg != "" {
		_, err := process.LaunchDetached(xdg, []string{target})
		return err
	}
	return fmt.Errorf("未找到系统文件管理器命令以打开 %s", target)
}

func LaunchTaskManager() error {
	if runtime.GOOS == "darwin" {
		_, err := process.LaunchDetached("/usr/bin/open", []string{"-a", "Activity Monitor"})
		return err
	}
	if bin := platform.FindExecutable([]string{"gnome-system-monitor", "plasma-systemmonitor", "ksysguard", "xfce4-taskmanager"}, nil); bin != "" {
		_, err := process.LaunchDetached(bin, nil)
		return err
	}
	return fmt.Errorf("未检测到系统监视器程序，可在终端运行 top 或 htop")
}
