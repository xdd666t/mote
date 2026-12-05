package persistence

// OperationTraceKeys 定义全仓前端/后端 1:1 严格对齐的轻量现场记忆键表。
// 修改该文件后必须同步更新 web/packages/core/persistence/src/OperationTraceKeys.ts 并通过 mote-cli arch check。
var DefaultOperationTraceValues = map[string]string{
	"shell.active_route":       "hub",
	"shell.sidebar_collapsed":  "true",
	"shell.sidebar_width":      "196",
	"settings.theme_mode":      "system",
	"settings.accent_color":    "#2563EB",
	"settings.font_size":       "14",
	"settings.ui_scale":        "100",
	"settings.close_to_tray":   "true",
	"aihub.active_platform":    "all",
	"aihub.view_mode":          "grid",
	"aihub.sort_by":            "manual",
	"engines.active_category":  "all",
	"doc.active_tool":          "pdf-pages",
	"updater.auto_check":       "true",
	"updater.skipped_version":  "",
}
