//go:build !windows

package systools

import "fmt"

func readActiveAdapterDetail(selectedName string, adapters []NetworkAdapterInfo) ActiveAdapterDetail {
	name := selectedName
	if name == "" && len(adapters) > 0 {
		name = adapters[0].Name
	}
	if name == "" {
		name = "自动聚合"
	}
	return ActiveAdapterDetail{Name: name}
}

func readSystemProxyStatus(adapters []NetworkAdapterInfo) SystemProxyStatus {
	return SystemProxyStatus{ActiveTunName: DetectTunAdapterName(adapters)}
}

func SetSystemProxyEnabled(_ bool, adapters []NetworkAdapterInfo) (SystemProxyStatus, error) {
	return readSystemProxyStatus(adapters), fmt.Errorf("当前平台不支持一键切换 Windows 系统代理")
}

func collectFastTCPRadar() ([]ProcessConnSummary, []PortEntry) {
	return []ProcessConnSummary{}, []PortEntry{}
}
