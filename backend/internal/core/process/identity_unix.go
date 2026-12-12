//go:build !windows

package process

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func LaunchIdentity(pid uint32) string {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ps", "-p", strconv.Itoa(int(pid)), "-o", "lstart=,comm=")
	cmd.Env = append(cmd.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		return ""
	}
	return strconv.Itoa(int(pid)) + ":" + strings.TrimSpace(string(out))
}
