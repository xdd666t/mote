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
	// 1. 宿主窗口与原生文件系统动作
	{Method: "host.windowStatus", ReqTS: "Record<string, never>", RespTS: "{ attached: boolean; nativeReady: boolean; appVersion: string; platformKey: string; httpBaseUrl: string }"},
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

	// 3. 系统设置与离线加密备份
	{Method: "settings.snapshot", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "settings.update", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "settings.exportBackup", ReqTS: "{ passphrase?: string }", RespTS: "{ backupPath: string; decryptorHtmlPath?: string }"},
	{Method: "settings.previewBackup", ReqTS: "{ path: string; passphrase?: string }", RespTS: "Record<string, unknown>"},
	{Method: "settings.importBackup", ReqTS: "{ path: string; passphrase?: string; restoreSettings?: boolean; restoreAIHub?: boolean }", RespTS: "{ restoredSettings: boolean; restoredAccounts: number; restoredMcps: number }"},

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

	// 6. AI 额度看板与三平台账号切号中心 (Codex / Antigravity / WorkBuddy)
	{Method: "aihub.snapshot", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "aihub.updateSettings", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "aihub.importLocal", ReqTS: "{ platform: string }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.importTokens", ReqTS: "{ platform: string; raw: string }", RespTS: "{ snapshot: Record<string, unknown>; importedCount: number }"},
	{Method: "aihub.startOAuth", ReqTS: "{ platform: string; mode?: string; reauthAccountId?: string }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.submitOAuthCallback", ReqTS: "{ platform: string; loginId: string; callbackUrl: string }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.cancelOAuth", ReqTS: "{ loginId?: string }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.upsertCodexApiKey", ReqTS: "{ id?: string; name?: string; apiKey: string; baseUrl?: string; model?: string; notes?: string }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.deleteAccount", ReqTS: "{ platform: string; id: string }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.reorderAccounts", ReqTS: "{ platform: string; orderedIds: string[] }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.updateAccountMeta", ReqTS: "{ platform: string; id: string; notes?: string; tags?: string[]; groupId?: string }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.refreshAccount", ReqTS: "{ platform: string; id: string; force?: boolean }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.refreshAll", ReqTS: "{ scope?: string; force?: boolean }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.switchAccount", ReqTS: "{ platform: string; id: string; restartClient?: boolean }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.reconcileLocal", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "aihub.restartClient", ReqTS: "{ platform: string; target?: string }", RespTS: "{ ok: boolean }"},
	{Method: "aihub.previewImport", ReqTS: "{ filePaths?: string[]; rawText?: string; fileName?: string; fileBytesBase64?: string; platformHint?: string; passphrase?: string }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.commitImport", ReqTS: "{ previewId: string; platforms?: string[]; importGroups?: boolean; refreshAfter?: boolean }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.exportData", ReqTS: "{ mode: string; platform?: string; accountIds?: string[]; passphrase?: string; savePath?: string }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.pickSavePath", ReqTS: "{ title?: string; defaultName?: string; extensions?: string[] }", RespTS: "{ path: string | null }"},
	{Method: "aihub.listBackups", ReqTS: "Record<string, never>", RespTS: "{ dir: string; entries: unknown[] }"},
	{Method: "aihub.createBackup", ReqTS: "{ trigger?: string; format?: string; passphrase?: string }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.deleteBackup", ReqTS: "{ fileName: string }", RespTS: "{ ok: boolean }"},
	{Method: "aihub.cleanupBackups", ReqTS: "Record<string, never>", RespTS: "{ removed: number }"},
	{Method: "aihub.openBackupDir", ReqTS: "Record<string, never>", RespTS: "{ dir: string; ok: boolean }"},
	{Method: "aihub.upsertGroup", ReqTS: "{ platform: string; id?: string; name: string }", RespTS: "{ snapshot: Record<string, unknown>; group: Record<string, unknown> }"},
	{Method: "aihub.deleteGroup", ReqTS: "{ id: string }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.batchUpdateTags", ReqTS: "{ platform: string; ids: string[]; mode: string; tags: string[] }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.batchAssignGroup", ReqTS: "{ platform: string; ids: string[]; groupId: string }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.batchDelete", ReqTS: "{ platform: string; ids: string[] }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.batchRefresh", ReqTS: "{ platform: string; ids: string[]; force?: boolean }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.listRecycled", ReqTS: "{ platform?: string }", RespTS: "{ entries: unknown[] }"},
	{Method: "aihub.restoreRecycled", ReqTS: "{ recycleId: string }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.exportRecycled", ReqTS: "{ recycleIds?: string[]; passphrase?: string }", RespTS: "{ content: string; encrypted: boolean }"},
	{Method: "aihub.purgeRecycled", ReqTS: "{ recycleIds: string[] }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.emptyRecycleBin", ReqTS: "{ platform?: string }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.listSwitchHistory", ReqTS: "{ platform?: string }", RespTS: "{ entries: unknown[] }"},
	{Method: "aihub.rollbackSwitch", ReqTS: "{ snapshotId: string }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.workbuddyCheckinStatus", ReqTS: "{ id: string }", RespTS: "Record<string, unknown>"},
	{Method: "aihub.workbuddyCheckin", ReqTS: "{ id: string }", RespTS: "{ snapshot: Record<string, unknown>; state: Record<string, unknown> }"},
	{Method: "aihub.workbuddyCheckinAll", ReqTS: "{ trigger?: string }", RespTS: "{ snapshot: Record<string, unknown>; log: Record<string, unknown> }"},
	{Method: "aihub.workbuddyCheckinLogs", ReqTS: "Record<string, never>", RespTS: "{ logs: unknown[] }"},
	{Method: "aihub.clearWorkbuddyCheckinLogs", ReqTS: "Record<string, never>", RespTS: "{ ok: boolean }"},
	{Method: "aihub.exportAccounts", ReqTS: "{ platform?: string }", RespTS: "{ content: string }"},

	// 7. Phase 2 — 视觉 AI 与图像处理工坊
	{Method: "vision.availability", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "vision.inspect", ReqTS: "{ path: string }", RespTS: "Record<string, unknown>"},
	{Method: "vision.processBatch", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "vision.scrubExif", ReqTS: "{ paths: string[] }", RespTS: "Record<string, unknown>"},
	{Method: "vision.upscaleAI", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "vision.upscaleBatch", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "vision.discoverUpscaleModels", ReqTS: "{ customDir?: string }", RespTS: "{ models: unknown[] }"},
	{Method: "vision.saveBlob", ReqTS: "{ dataBase64: string; fileName: string; outputDir?: string; sourcePath?: string }", RespTS: "{ path: string; fileName: string; sizeBytes: number }"},
	{Method: "vision.pickSavePath", ReqTS: "{ title?: string; defaultName?: string; extensions?: string[] }", RespTS: "{ path: string | null }"},
	{Method: "vision.kvGet", ReqTS: "{ key: string }", RespTS: "{ found: boolean; payload: string }"},
	{Method: "vision.kvPut", ReqTS: "{ key: string; payload: string }", RespTS: "{ ok: boolean }"},
	{Method: "vision.kvDelete", ReqTS: "{ key: string }", RespTS: "{ ok: boolean }"},
	{Method: "vision.kvList", ReqTS: "{ prefix?: string }", RespTS: "{ entries: Array<{ key: string; payload: string; updatedAt: number }> }"},
	{Method: "vision.onlineSearch", ReqTS: "{ provider: string; query: string; page?: number; sceneFilter?: string; aspectFilter?: string }", RespTS: "Record<string, unknown>"},
	{Method: "vision.onlineSuggest", ReqTS: "{ query: string }", RespTS: "{ suggestions: string[] }"},

	// 8. Phase 3 — PDF 与 Office 硬核文档工坊
	{Method: "doc.availability", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "doc.inspectPDF", ReqTS: "{ path: string }", RespTS: "Record<string, unknown>"},
	{Method: "doc.mergePDFs", ReqTS: "{ inputPaths: string[]; outputPath?: string }", RespTS: "Record<string, unknown>"},
	{Method: "doc.splitPDF", ReqTS: "{ inputPath: string; outDir?: string; span?: number }", RespTS: "Record<string, unknown>"},
	{Method: "doc.extractPages", ReqTS: "{ inputPath: string; outputPath?: string; pageRanges: string }", RespTS: "Record<string, unknown>"},
	{Method: "doc.rotatePDF", ReqTS: "{ inputPath: string; outputPath?: string; rotation: number; pageRanges?: string }", RespTS: "Record<string, unknown>"},
	{Method: "doc.watermarkPDF", ReqTS: "{ inputPath: string; outputPath?: string; text: string; opacity?: number }", RespTS: "Record<string, unknown>"},
	{Method: "doc.watermarkPDFImage", ReqTS: "{ inputPath: string; outputPath?: string; pngBase64: string; opacity?: number; scale?: number; rotation?: number; pageRanges?: string }", RespTS: "Record<string, unknown>"},
	{Method: "doc.encryptPDF", ReqTS: "{ inputPath: string; outputPath?: string; userPw: string; ownerPw?: string }", RespTS: "Record<string, unknown>"},
	{Method: "doc.decryptPDF", ReqTS: "{ inputPath: string; outputPath?: string; password: string }", RespTS: "Record<string, unknown>"},
	{Method: "doc.optimizePDF", ReqTS: "{ inputPath: string; outputPath?: string }", RespTS: "Record<string, unknown>"},
	{Method: "doc.imagesToPDF", ReqTS: "{ imagePaths: string[]; outputPath?: string }", RespTS: "Record<string, unknown>"},
	{Method: "doc.extractPDFImages", ReqTS: "{ inputPath: string; outDir?: string }", RespTS: "Record<string, unknown>"},
	{Method: "doc.inspectOfficeMeta", ReqTS: "{ path: string }", RespTS: "Record<string, unknown>"},
	{Method: "doc.scrubOfficeMeta", ReqTS: "{ path: string }", RespTS: "{ outputPath: string }"},
	{Method: "doc.runOCR", ReqTS: "{ imagePath: string }", RespTS: "Record<string, unknown>"},
	{Method: "doc.runOCRBatch", ReqTS: "{ imagePaths: string[] }", RespTS: "Record<string, unknown>"},
	{Method: "doc.convertDocument", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "doc.compileTypstPreview", ReqTS: "{ source: string }", RespTS: "{ pdfPath: string; sizeBytes: number; elapsedMs: number }"},
	{Method: "doc.saveBlob", ReqTS: "{ dataBase64: string; fileName: string; outputDir?: string; sourcePath?: string }", RespTS: "{ path: string; fileName: string; sizeBytes: number }"},

	// 9. Phase 4 — 音视频与离线转写工坊
	{Method: "media.availability", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "media.probe", ReqTS: "{ path: string }", RespTS: "Record<string, unknown>"},
	{Method: "media.extractTimeline", ReqTS: "{ path: string }", RespTS: "Record<string, unknown>"},
	{Method: "media.trimLossless", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "media.transcode", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "media.makeGIF", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "media.concatVideos", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "media.burnSubtitle", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "media.probeYTDLP", ReqTS: "{ url: string; cookiesBrowser?: string; proxyUrl?: string }", RespTS: "Record<string, unknown>"},
	{Method: "media.downloadYTDLP", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "media.transcribeOffline", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "media.readTranscript", ReqTS: "{ path: string }", RespTS: "Record<string, unknown>"},
	{Method: "media.exportTranscript", ReqTS: "{ outputPath: string; format: string; segments: unknown[] }", RespTS: "{ outputPath: string }"},

	// 10. Phase 5 — 系统高权限、隐私安全与极客工具
	{Method: "sys.availability", ReqTS: "Record<string, never>", RespTS: "{ sevenZipReady: boolean; ripgrepReady: boolean; czkawkaReady: boolean }"},
	{Method: "sys.hostsSnapshot", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "sys.upsertHostsProfile", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "sys.deleteHostsProfile", ReqTS: "{ id: string }", RespTS: "Record<string, unknown>"},
	{Method: "sys.composeHosts", ReqTS: "Record<string, never>", RespTS: "{ content: string }"},
	{Method: "sys.applyHosts", ReqTS: "{ content: string }", RespTS: "{ message: string }"},
	{Method: "sys.flushDNS", ReqTS: "Record<string, never>", RespTS: "{ message: string }"},
	{Method: "sys.listPorts", ReqTS: "Record<string, never>", RespTS: "{ ports: unknown[] }"},
	{Method: "sys.killProcess", ReqTS: "{ pid: number }", RespTS: "{ ok: boolean }"},
	{Method: "sys.inspectEnv", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "sys.saveUserPath", ReqTS: "{ entries: string[] }", RespTS: "{ backupPath: string }"},
	{Method: "sys.upsertUserEnv", ReqTS: "{ key: string; value: string }", RespTS: "{ backupPath: string }"},
	{Method: "sys.deleteUserEnv", ReqTS: "{ key: string }", RespTS: "{ backupPath: string }"},
	{Method: "sys.archiveList", ReqTS: "{ archivePath: string; password?: string }", RespTS: "Record<string, unknown>"},
	{Method: "sys.archiveExtract", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "sys.archiveCreate", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "sys.ripgrepSearch", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "sys.scanDiskCleanup", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
	{Method: "sys.trashCleanupFiles", ReqTS: "{ paths: string[] }", RespTS: "{ trashed: number }"},
	{Method: "sys.ageEncrypt", ReqTS: "{ inputPath: string; outputPath?: string; passphrase: string }", RespTS: "Record<string, unknown>"},
	{Method: "sys.ageDecrypt", ReqTS: "{ inputPath: string; outputPath?: string; passphrase: string }", RespTS: "Record<string, unknown>"},
	{Method: "sys.previewRename", ReqTS: "Record<string, unknown>", RespTS: "{ items: unknown[] }"},
	{Method: "sys.executeRename", ReqTS: "Record<string, unknown>", RespTS: "{ renamed: number }"},
	{Method: "sys.undoRename", ReqTS: "Record<string, never>", RespTS: "{ restored: number }"},
	{Method: "sys.scanDuplicates", ReqTS: "{ rootDir: string; minSizeBytes?: number }", RespTS: "Record<string, unknown>"},
	{Method: "sys.lanShareStatus", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "sys.lanShareStart", ReqTS: "{ shareDir: string; port?: number; allowUpload?: boolean }", RespTS: "Record<string, unknown>"},
	{Method: "sys.lanShareStop", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
	{Method: "sys.lanShareSetText", ReqTS: "{ text: string }", RespTS: "Record<string, unknown>"},
}

// EventTopicCatalog 是后端广播事件主题的唯一真相源。
var EventTopicCatalog = []EventTopicEntry{
	{Topic: "host.windowState", PayloadTS: "Record<string, unknown>"},
	{Topic: "settings.updated", PayloadTS: "Record<string, unknown>"},
	{Topic: "jobs.updated", PayloadTS: "Record<string, unknown>"},
	{Topic: "jobs.snapshot", PayloadTS: "Record<string, unknown>"},
	{Topic: "engines.updated", PayloadTS: "Record<string, unknown>"},
	{Topic: "aihub.updated", PayloadTS: "Record<string, unknown>"},
	{Topic: "aihub.progress", PayloadTS: "Record<string, unknown>"},
}
