//go:build !windows

package desktophost

import (
	"github.com/egoist/mygo/netproxy"

	"mote/backend/internal/core/contract"
	netutil "mote/backend/internal/core/http"
)

// InstallDesktopNetworkHooks 将系统代理钩子注入 core/http。
func InstallDesktopNetworkHooks() {
	netutil.SetPlatformProxyProvider(netproxy.Proxy)
}

// NewMyGoUpdateProvider 在非 Windows 平台返回 nil（降级为禁用状态）。
func NewMyGoUpdateProvider(_ func() string) contract.DesktopUpdateProvider {
	return nil
}
