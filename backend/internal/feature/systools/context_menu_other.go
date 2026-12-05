//go:build !windows

package systools

import "fmt"

type ContextMenuStatus struct {
	Supported         bool   `json:"supported"`
	Registered        bool   `json:"registered"`
	PathMatches       bool   `json:"pathMatches"`
	CurrentExePath    string `json:"currentExePath"`
	RegisteredExePath string `json:"registeredExePath"`
	Scope             string `json:"scope"`
	Win11Hint         string `json:"win11Hint"`
}

func GetContextMenuStatus() ContextMenuStatus {
	return ContextMenuStatus{
		Supported: false,
		Scope:     "UNSUPPORTED",
		Win11Hint: "仅 Windows 支持资源管理器右键菜单注册",
	}
}

func SetContextMenuEnabled(_ bool) (ContextMenuStatus, error) {
	return GetContextMenuStatus(), fmt.Errorf("仅 Windows 支持资源管理器右键菜单注册")
}
