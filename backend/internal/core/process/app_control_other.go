//go:build !windows && !darwin && !linux

package process

import (
	"context"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

func configureDetachedCommand(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid: true,
	}
}

func resolveLaunchCommandPlatform(opts LaunchDetachedOptions) (string, []string) {
	return strings.TrimSpace(opts.Executable), opts.Args
}

func stopProcessTreePlatform(_ context.Context, _ []string, _ []string, _ time.Duration) error {
	return nil
}

func stopProcessTreeByPIDsPlatform(_ context.Context, _ []uint32, _ bool, _ time.Duration) error {
	return nil
}

func isAnyImageRunningPlatform(_ []string) bool {
	return false
}

func isPIDRunningPlatform(_ uint32) bool {
	return false
}

func findPIDsByImageNamesPlatform(_ []string) []uint32 {
	return nil
}

func findPIDsByImageAndCmdlinePlatform(_ []string, _ string) []uint32 {
	return nil
}

func focusWindowByPIDPlatform(_ uint32) bool {
	return false
}

func detectStoreAppPlatform(_ []string, _ []string, _ []string) (StoreAppInfo, bool) {
	return StoreAppInfo{}, false
}

func launchStoreAppPlatform(_ context.Context, _ string) error {
	return nil
}

func launchCommandInTerminalPlatform(_ string, _ string, _ []string, _ []string) error {
	return nil
}
