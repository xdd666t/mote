package desktopipc

// RPCSchemaEntry 描述单条 JSON-RPC 方法的权威类型契约（由 mote-cli arch gen-rpc 同步生成前端强类型映射）。
type RPCSchemaEntry struct {
	Method string
	ReqTS  string
	RespTS string
}

// EventTopicEntry 描述后端 SSE / MyGo 广播事件的契约。
type EventTopicEntry struct {
	Topic     string
	PayloadTS string
}

// RPCSchemaCatalog 是 Mote 全仓 JSON-RPC 方法的唯一真相源。
var RPCSchemaCatalog = []RPCSchemaEntry{
	// 1. 宿主窗口与系统动作
	{Method: "host.windowStatus", ReqTS: "Record<string, never>", RespTS: "{ attached: boolean; nativeReady: boolean; appVersion: string; platformKey: string }"},
	{Method: "host.minimizeWindow", ReqTS: "Record<string, never>", RespTS: "{ ok: boolean }"},
	{Method: "host.maximizeWindow", ReqTS: "Record<string, never>", RespTS: "{ ok: boolean }"},
	{Method: "host.closeWindow", ReqTS: "Record<string, never>", RespTS: "{ ok: boolean }"},
	{Method: "host.openPath", ReqTS: "{ path: string }", RespTS: "{ ok: boolean }"},
	{Method: "host.showInFolder", ReqTS: "{ path: string }", RespTS: "{ ok: boolean }"},
	{Method: "host.openExternal", ReqTS: "{ url: string }", RespTS: "{ ok: boolean }"},
	{Method: "host.pickFile", ReqTS: "{ title?: string; defaultDir?: string }", RespTS: "{ path: string | null }"},
	{Method: "host.writeClipboard", ReqTS: "{ text: string }", RespTS: "{ ok: boolean }"},

	// 2. 操作轨迹与现场记忆
	{Method: "trace.snapshot", ReqTS: "Record<string, never>", RespTS: "Record<string, string>"},
	{Method: "trace.writeBatch", ReqTS: "{ updates: Record<string, string> }", RespTS: "Record<string, string>"},

	// 3. 系统设置与离线加密备份
	{Method: "settings.snapshot", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "settings.update", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "settings.exportBackup", ReqTS: "{ passphrase?: string }", RespTS: "{ backupPath: string; decryptorHtmlPath?: string }"},

	// 4. 后台异步任务队列与诊断日志
	{Method: "jobs.snapshot", ReqTS: "Record<string, never>", RespTS: "{ jobs: unknown[]; activeCount: number }"},
	{Method: "jobs.cancel", ReqTS: "{ jobId: string }", RespTS: "{ cancelled: boolean }"},
	{Method: "jobs.clearCompleted", ReqTS: "Record<string, never>", RespTS: "{ removed: number }"},
	{Method: "diagnostics.queryLogs", ReqTS: "{ level?: string; scope?: string; keyword?: string; limit?: number }", RespTS: "{ entries: unknown[] }"},
	{Method: "diagnostics.clearLogs", ReqTS: "Record<string, never>", RespTS: "{ ok: boolean }"},

	// 5. 引擎中心 (Engine Hub)
	{Method: "engines.snapshot", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "engines.rescan", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "engines.install", ReqTS: "{ engineId: string }", RespTS: "Record<string, unknown>"},
	{Method: "engines.uninstall", ReqTS: "{ engineId: string }", RespTS: "Record<string, unknown>"},
	{Method: "engines.bindCustomPath", ReqTS: "{ engineId: string; binaryPath: string }", RespTS: "Record<string, unknown>"},

	// 6. AI 额度切换与多通道调度中心 (AI Hub)
	{Method: "aihub.snapshot", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "aihub.updateConfig", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "aihub.startProxy", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "aihub.stopProxy", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "aihub.upsertAccount", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "aihub.deleteAccount", ReqTS: "{ id: string }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.reorderAccounts", ReqTS: "{ orderedIds: string[] }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.resetCooldown", ReqTS: "{ id: string }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.upsertCLIProfile", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "aihub.deleteCLIProfile", ReqTS: "{ id: string }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.applyCLIProfile", ReqTS: "{ target: string; profileId?: string; connectMoteProxy?: boolean }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.upsertMCPServer", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "aihub.deleteMCPServer", ReqTS: "{ id: string }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.syncMCPToTarget", ReqTS: "{ target: string }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.restoreSnapshot", ReqTS: "{ snapshotId: string }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.clearRequestLogs", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
}

// EventTopicCatalog 是后端广播事件主题的唯一真相源。
var EventTopicCatalog = []EventTopicEntry{
	{Topic: "host.windowState", PayloadTS: "Record<string, unknown>"},
	{Topic: "settings.updated", PayloadTS: "Record<string, unknown>"},
	{Topic: "jobs.updated", PayloadTS: "Record<string, unknown>"},
	{Topic: "jobs.snapshot", PayloadTS: "Record<string, unknown>"},
	{Topic: "engines.updated", PayloadTS: "Record<string, unknown>"},
	{Topic: "aihub.updated", PayloadTS: "Record<string, unknown>"},
}
