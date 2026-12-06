package desktopipc

import "mote/backend/internal/core/contract"

// RPCSchemaEntry 与 EventTopicEntry 复用 core/contract 标准契约结构。
type RPCSchemaEntry = contract.RPCSchemaEntry
type EventTopicEntry = contract.EventTopicEntry

// RPCSchemaCatalog 仅声明平台壳与核心底座 JSON-RPC 契约（host / trace / settings / webdav / updater / jobs / diagnostics / engines）。
// 各独立业务工坊（aihub / vision / doc / media / sysgeek 等）在各自 internal/feature/<id>/ 中自声明。
var RPCSchemaCatalog = []RPCSchemaEntry{
	// 1. 宿主窗口与原生文件系统动作
	{Method: "host.windowStatus", ReqTS: "Record<string, never>", RespTS: "{ attached: boolean; nativeReady: boolean; appVersion: string; platformKey: string; httpBaseUrl: string; sessionToken?: string }"},
	{Method: "host.minimizeWindow", ReqTS: "Record<string, never>", RespTS: "{ ok: boolean }"},
	{Method: "host.maximizeWindow", ReqTS: "Record<string, never>", RespTS: "{ ok: boolean }"},
	{Method: "host.closeWindow", ReqTS: "Record<string, never>", RespTS: "{ ok: boolean }"},
	{Method: "host.openPath", ReqTS: "{ path: string }", RespTS: "{ ok: boolean }"},
	{Method: "host.showInFolder", ReqTS: "{ path: string }", RespTS: "{ ok: boolean }"},
	{Method: "host.openExternal", ReqTS: "{ url: string }", RespTS: "{ ok: boolean }"},
	{Method: "host.pickFile", ReqTS: "{ title?: string; defaultDir?: string }", RespTS: "{ path: string | null }"},
	{Method: "host.pickFiles", ReqTS: "{ title?: string; defaultDir?: string; extensions?: string[] }", RespTS: "{ paths: string[] }"},
	{Method: "host.pickDirectory", ReqTS: "{ title?: string; defaultDir?: string }", RespTS: "{ path: string | null }"},
	{Method: "host.saveFileAs", ReqTS: "{ sourcePath: string; title?: string; defaultName?: string }", RespTS: "{ savedPath: string | null }"},
	{Method: "host.writeClipboard", ReqTS: "{ text: string }", RespTS: "{ ok: boolean }"},
	{Method: "host.readClipboard", ReqTS: "Record<string, never>", RespTS: "{ text: string }"},
	{Method: "host.registerLocalFiles", ReqTS: "{ paths: string[] }", RespTS: "{ files: unknown[] }"},
	{Method: "host.moveToTrash", ReqTS: "{ paths: string[] }", RespTS: "{ trashed: number }"},

	// 2. 操作轨迹与现场记忆
	{Method: "trace.snapshot", ReqTS: "Record<string, never>", RespTS: "Record<string, string>"},
	{Method: "trace.writeBatch", ReqTS: "{ updates: Record<string, string> }", RespTS: "Record<string, string>"},

	// 3. 系统设置、WebDAV 同步、应用更新与离线加密备份
	{Method: "settings.snapshot", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "settings.update", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "settings.exportBackup", ReqTS: "{ passphrase?: string }", RespTS: "{ backupPath: string; decryptorHtmlPath?: string }"},
	{Method: "settings.previewBackup", ReqTS: "{ path: string; passphrase?: string }", RespTS: "Record<string, unknown>"},
	{Method: "settings.importBackup", ReqTS: "{ path: string; passphrase?: string; restoreSettings?: boolean; restoreAIHub?: boolean }", RespTS: "{ restoredSettings: boolean; restoredAccounts: number; restoredMcps: number }"},
	{Method: "webdav.snapshot", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "webdav.updateConfig", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "webdav.testConnection", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "webdav.listBackups", ReqTS: "Record<string, never>", RespTS: "{ items: unknown[] }"},
	{Method: "webdav.uploadNow", ReqTS: "{ force?: boolean }", RespTS: "Record<string, unknown>"},
	{Method: "webdav.previewRestore", ReqTS: "{ fileName: string; passphrase?: string }", RespTS: "Record<string, unknown>"},
	{Method: "webdav.applyRestore", ReqTS: "{ fileName: string; mode: string; passphrase?: string }", RespTS: "Record<string, unknown>"},
	{Method: "webdav.deleteBackup", ReqTS: "{ fileName: string }", RespTS: "{ ok: boolean }"},
	{Method: "webdav.exportDecryptor", ReqTS: "{ fileName: string }", RespTS: "{ htmlPath: string }"},
	{Method: "webdav.dismissNotice", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "updater.status", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "updater.check", ReqTS: "{ manual?: boolean }", RespTS: "Record<string, unknown>"},
	{Method: "updater.install", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "updater.skipVersion", ReqTS: "{ version?: string }", RespTS: "Record<string, unknown>"},

	// 4. 后台异步任务队列与诊断日志
	{Method: "jobs.snapshot", ReqTS: "Record<string, never>", RespTS: "{ jobs: unknown[]; activeCount: number }"},
	{Method: "jobs.cancel", ReqTS: "{ jobId: string }", RespTS: "{ cancelled: boolean }"},
	{Method: "jobs.clearCompleted", ReqTS: "Record<string, never>", RespTS: "{ removed: number }"},
	{Method: "diagnostics.queryLogs", ReqTS: "{ level?: string; scope?: string; keyword?: string; limit?: number }", RespTS: "{ entries: unknown[] }"},
	{Method: "diagnostics.clearLogs", ReqTS: "Record<string, never>", RespTS: "{ ok: boolean }"},

	// 5. 开源引擎中心 (Engine Hub)
	{Method: "engines.snapshot", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "engines.rescan", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "engines.install", ReqTS: "{ engineId: string }", RespTS: "Record<string, unknown>"},
	{Method: "engines.uninstall", ReqTS: "{ engineId: string }", RespTS: "Record<string, unknown>"},
	{Method: "engines.bindCustomPath", ReqTS: "{ engineId: string; binaryPath: string }", RespTS: "Record<string, unknown>"},
	{Method: "engines.installModel", ReqTS: "{ modelId: string }", RespTS: "Record<string, unknown>"},
	{Method: "engines.uninstallModel", ReqTS: "{ modelId: string }", RespTS: "Record<string, unknown>"},
}

// EventTopicCatalog 仅声明平台壳与核心底座广播事件主题。
var EventTopicCatalog = []EventTopicEntry{
	{Topic: "host.windowState", PayloadTS: "Record<string, unknown>"},
	{Topic: "host.appForeground", PayloadTS: "{ reason?: string }"},
	{Topic: "host.popoverRoute", PayloadTS: "{ view: string; kind: string; platform?: string }"},
	{Topic: "host.navigateRoute", PayloadTS: "{ route: string; subTab?: string }"},
	{Topic: "settings.updated", PayloadTS: "Record<string, unknown>"},
	{Topic: "webdav.updated", PayloadTS: "Record<string, unknown>"},
	{Topic: "updater.status", PayloadTS: "Record<string, unknown>"},
	{Topic: "updater.progress", PayloadTS: "Record<string, unknown>"},
	{Topic: "jobs.updated", PayloadTS: "Record<string, unknown>"},
	{Topic: "jobs.snapshot", PayloadTS: "Record<string, unknown>"},
	{Topic: "engines.updated", PayloadTS: "Record<string, unknown>"},
}
