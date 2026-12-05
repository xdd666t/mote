//go:build !windows

package desktophost

import (
	"github.com/egoist/mygo/netproxy"

	netutil "mote/backend/internal/core/http"
	"mote/backend/internal/feature/updater"
)

// InstallDesktopNetworkHooks 将系统代理钩子注入 core/http。
func InstallDesktopNetworkHooks() {
	netutil.SetPlatformProxyProvider(netproxy.Proxy)
}

// NewMyGoUpdateProvider 在非 Windows 平台返回 nil（降级为禁用状态）。
func NewMyGoUpdateProvider(_ func() string) updater.DesktopUpdateProvider {
	return nil
}
