package aihub

import "mote/backend/internal/core/contract"

// TraceNamespace 返回 AI 平台体系自声明的 OperationTrace 默认值。
// 当前活跃平台路由与侧栏固定显隐已统一归口至平台壳 shell.active_route / shell.pinned_routes。
func TraceNamespace() *contract.TraceNamespace {
	return &contract.TraceNamespace{
		Prefix: "aihub",
		Defaults: map[string]string{
			"aihub.view_mode":              "grid",
			"aihub.tab_filter_all":         "",
			"aihub.tab_filter_codex":       "",
			"aihub.tab_filter_antigravity": "",
			"aihub.tab_filter_workbuddy":   "",
			"aihub.tab_filter_trae":        "",
			"aihub.tab_filter_qoder":       "",
			"aihub.tab_filter_kiro":        "",
			"aihub.tab_filter_cursor":      "",
		},
	}
}
