//go:build darwin

package desktophost

import "github.com/egoist/mygo"

// ConfigureMacOSAppMenu 注册 macOS 标准应用菜单栏（App / Edit / Window），
// 确保 WKWebView 内 Cmd+C/V/X/A/Z/Shift+Z/W/M/H/Q 原生快捷键全量可用。
func ConfigureMacOSAppMenu() {
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleWindowMenu},
	})
	mygo.App.SetMenu(menu)
}

// ApplyMacOSDockVisibility 根据用户偏好切换 macOS Dock 图标显隐（常规应用 vs 纯菜单栏常驻模式）。
func ApplyMacOSDockVisibility(hideDockIcon bool) {
	if hideDockIcon {
		mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
		return
	}
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyRegular)
}
