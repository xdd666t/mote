//go:build darwin || linux

package platform

import (
	"os"
	"runtime"
	"strings"
	"syscall"
)

// ApplyProcessRuntimeHygiene 在 macOS/Linux 启动早期提升文件句柄软上限，并在 Linux 默认禁用 WebKit DMA-BUF 渲染以规避黑/白屏崩溃。
func ApplyProcessRuntimeHygiene() {
	var rl syscall.Rlimit
	if syscall.Getrlimit(syscall.RLIMIT_NOFILE, &rl) == nil {
		target := TargetNofileSoftLimit(uint64(rl.Cur), uint64(rl.Max))
		if target > uint64(rl.Cur) {
			rl.Cur = target
			_ = syscall.Setrlimit(syscall.RLIMIT_NOFILE, &rl)
		}
	}
	if runtime.GOOS == "linux" && strings.TrimSpace(os.Getenv("WEBKIT_DISABLE_DMABUF_RENDERER")) == "" {
		_ = os.Setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "1")
	}
}
