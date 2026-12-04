// 与 backend/internal/core/persistence/operation_trace.go 保持 1:1 严格一致（由 mote-cli arch check 强制校验）。

export const DefaultOperationTraceValues = {
  "shell.active_route": "hub",
  "shell.sidebar_collapsed": "true",
  "shell.sidebar_width": "196",
  "settings.theme_mode": "system",
  "settings.accent_color": "#2563EB",
  "settings.font_size": "14",
  "settings.ui_scale": "100",
  "settings.close_to_tray": "true",
  "aihub.active_tab": "quota",
  "aihub.selected_cli": "claude",
  "engines.active_category": "all",
  "doc.active_tool": "pdf-pages",
} as const;

export type OperationTraceKey = keyof typeof DefaultOperationTraceValues;

export const OperationTraceKeys = {
  shellActiveRoute: "shell.active_route",
  shellSidebarCollapsed: "shell.sidebar_collapsed",
  shellSidebarWidth: "shell.sidebar_width",
  settingsThemeMode: "settings.theme_mode",
  settingsAccentColor: "settings.accent_color",
  settingsFontSize: "settings.font_size",
  settingsUIScale: "settings.ui_scale",
  settingsCloseToTray: "settings.close_to_tray",
  aihubActiveTab: "aihub.active_tab",
  aihubSelectedCLI: "aihub.selected_cli",
  enginesActiveCategory: "engines.active_category",
  docActiveTool: "doc.active_tool",
} as const satisfies Record<string, OperationTraceKey>;
