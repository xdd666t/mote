package process

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// RunCaptureWithEnv 在隐藏无窗子进程中执行命令并有界采集 stdout，不将敏感输出写入共享日志环。
func RunCaptureWithEnv(
	ctx context.Context,
	executable string,
	args []string,
	extraEnv []string,
	removeEnv []string,
	maxStdout int,
) ([]byte, int, error) {
	if strings.TrimSpace(executable) == "" {
		return nil, -1, errors.New("可执行文件路径为空")
	}
	if maxStdout <= 0 {
		maxStdout = 64 * 1024
	}
	cmd := exec.Command(executable, args...)
	configurePlatformCommand(cmd)
	cmd.Env = filterAndAppendEnv(os.Environ(), removeEnv, extraEnv)
	cmd.Stdin = nil
	cmd.Stderr = io.Discard

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, -1, err
	}
	if err = cmd.Start(); err != nil {
		return nil, -1, err
	}
	job := attachProcessTreeGuard(cmd.Process)
	defer releaseProcessTreeGuard(job)

	type readResult struct {
		data []byte
		err  error
	}
	readCh := make(chan readResult, 1)
	go func() {
		var buf bytes.Buffer
		_, copyErr := io.Copy(&buf, io.LimitReader(stdoutPipe, int64(maxStdout)))
		readCh <- readResult{data: buf.Bytes(), err: copyErr}
	}()

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	var waitErr error
	select {
	case waitErr = <-waitCh:
	case <-ctx.Done():
		_ = terminateProcessTree(cmd.Process, job)
		<-waitCh
		<-readCh
		return nil, -1, ctx.Err()
	}

	rr := <-readCh
	exitCode := 0
	if waitErr != nil {
		var ee *exec.ExitError
		if errors.As(waitErr, &ee) {
			exitCode = ee.ExitCode()
		} else {
			exitCode = -1
		}
	}
	if rr.err != nil && waitErr == nil {
		return rr.data, exitCode, rr.err
	}
	return rr.data, exitCode, waitErr
}

// LaunchDetached 启动独立桌面 GUI 应用，不纳入宿主 JobObject 强杀范围。
func LaunchDetached(executable string, args []string) (int, error) {
	if strings.TrimSpace(executable) == "" {
		return 0, errors.New("目标应用可执行文件路径为空")
	}
	cmd := exec.Command(executable, args...)
	configureDetachedCommand(cmd)
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("启动应用失败: %w", err)
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Release()
	return pid, nil
}

// GracefulStopByImageNames 按进程映像名优雅关闭桌面客户端并等待其退出。
func GracefulStopByImageNames(ctx context.Context, imageNames []string, timeout time.Duration) error {
	if len(imageNames) == 0 {
		return nil
	}
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	return gracefulStopPlatform(ctx, imageNames, timeout)
}

// IsAnyImageRunning 检测给定进程映像名中是否至少有一个当前正在运行。
func IsAnyImageRunning(imageNames []string) bool {
	if len(imageNames) == 0 {
		return false
	}
	return isAnyImageRunningPlatform(imageNames)
}

// GracefulStopByExecutablePath 按指定可执行文件的映像名优雅关闭进程。
func GracefulStopByExecutablePath(ctx context.Context, exePath string, timeout time.Duration) error {
	trimmed := strings.TrimSpace(exePath)
	if trimmed == "" {
		return nil
	}
	base := trimmed
	if idx := strings.LastIndexAny(base, `/\`); idx >= 0 {
		base = base[idx+1:]
	}
	if strings.TrimSpace(base) == "" {
		return nil
	}
	return GracefulStopByImageNames(ctx, []string{base}, timeout)
}

func filterAndAppendEnv(base, removeKeys, extra []string) []string {
	removeSet := make(map[string]struct{}, len(removeKeys))
	for _, k := range removeKeys {
		key := strings.TrimSpace(k)
		if runtime.GOOS == "windows" {
			key = strings.ToUpper(key)
		}
		if key != "" {
			removeSet[key] = struct{}{}
		}
	}
	out := make([]string, 0, len(base)+len(extra))
	for _, kv := range base {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		cmp := k
		if runtime.GOOS == "windows" {
			cmp = strings.ToUpper(cmp)
		}
		if _, drop := removeSet[cmp]; drop {
			continue
		}
		out = append(out, kv)
	}
	return append(out, extra...)
}
