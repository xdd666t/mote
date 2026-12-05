//go:build !windows

package process

import (
	"context"
	"os/exec"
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

func gracefulStopPlatform(_ context.Context, _ []string, _ time.Duration) error {
	return nil
}

func isAnyImageRunningPlatform(_ []string) bool {
	return false
}
