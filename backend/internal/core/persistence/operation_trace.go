package persistence

// DefaultOperationTraceValues 定义平台壳与核心底座的轻量现场记忆键表。
// 各业务模块（codex / antigravity / systools 等）的私有键在各自 internal/feature/<id>/ 中自声明，
// 由 mote-cli arch gen-trace 同步至对应前端包并经 arch check 强制校验。
var DefaultOperationTraceValues = map[string]string{
	"shell.active_route":   "ai-overview",
	"shell.sidebar_mode":   "expanded",
	"shell.sidebar_hidden": "false",
	"shell.sidebar_width":  "",
	"shell.pinned_routes":  "ai-overview,codex,antigravity,workbuddy,systools,freebies",
	"shell.last_file_dir":  "",
	"shell.last_save_dir":  "",
	"toolbox.search_query": "",

	"settings.theme_mode":     "system",
	"settings.accent_color":   "#2563EB",
	"settings.font_size":      "14",
	"settings.ui_scale":       "100",
	"settings.close_to_tray":  "true",
	"settings.active_tab":     "appearance",
	"settings.backup_sub_tab": "webdav",

	"updater.auto_check":      "true",
	"updater.skipped_version": "",
}

// CoreNonPortableTraceKeys 标记仅限本机生效、不参与跨机同步的平台级轨迹键（默认全部配置与操作路径均支持同步）。
var CoreNonPortableTraceKeys = []string{}
