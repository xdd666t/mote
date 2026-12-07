# CHANGELOG

本文件记录 Mote 变更与发布说明，遵循以下规则：
- 日常开发中的实质性仓库改动，交付前都必须同步登记到“下一个补丁版本”章节（多 AI 并行 `--scope <id>` 隔离分支在合入 `main` 时统一登记）。
- **版本号唯一取值方式**：执行 `go -C backend run ./cmd/mote-cli changelog next-version` 获取目标版本号（算法 = `version.properties` 的 `version` 递增并跳过任何含数字 `4` 的版本，与发布脚本一致）。**禁止自行 +1 推算，禁止以本文件顶部版本号为基准**。
- **唯一写入通道**：使用 `go -C backend run ./cmd/mote-cli changelog add "<中文条目>"` 写入；脚本负责自动递增版本、同步 `version.properties` / `mygo.config.ts` / `web/package.json`、定位或创建章节并防止重复版本标题。
- **结构校验**：提交或推送前执行 `go -C backend run ./cmd/mote-cli changelog check`（校验标题唯一、严格降序、顶部版本与 `version.properties`/`mygo.config.ts`/`web/package.json` 一致、章节非空且根文件不超过 10 节）。
- **自动归档**：根目录 `CHANGELOG.md` 仅保留最新 10 个版本记录；更早版本按 `v<major>.<minor>` 自动分卷归档在 `docs/changelog/` 目录。
- **发版联动**：`go -C backend run ./cmd/mote-cli release publish-release` 在未传 `--notes` 时会自动读取目标版本章节作为 GitHub Release 与热更新说明；若当前版本已在日常开发中通过 `changelog add` 递增完成，发版时可使用 `--no-bump` 直接发布当前版本。
- 更新日志条目必须使用中文书写，推荐三段式：功能或现象一句话 / 实现或根因一句话 / 改动文件清单；禁止修改已有的历史版本标题。

## v0.1.65 (2026-12-07)
- 大重构后全量功能与 UI 细节深度还原（保持微内核 SPI 零平台泄露与 1:1 自治分包架构不变）：补齐用量引擎未归因哨兵/cache-drop/ErrorsOnly+重试展开/促销价到期自动切回与 Frankfurter 备用汇率、7 平台用量校准与 AG 在线 Markdown 价目刷新；恢复全平台切号历史落盘、AutoGuard 权威锚点与 <= 阈值/180s 冷却、Codex/Trae 账号级代理隔离与防降级托管备份及 Cockpit 通用迁移明文导出（带强制风险确认门禁）；还原多开实例命令行存活探测、扩展目录隔离、全量合规预检、ResetProfile 保留快捷键并清理旧出口元数据及启动异常回环桥防泄漏；恢复 1 分钟自动签到巡检、Codex 定时唤醒、智能刷新漂移退避、Antigravity 三端对账/CLI 自动建目录、Codex 指定重启路径/Rollout 磁盘缓存与 WorkBuddy 冷启动解密对账；通过 TaskbarQuotaCapable SPI 还原 7 平台对称双行任务栏配额胶囊与托盘推荐二级排序，并完成刷新策略预设分平台联动与 12 项前端 UI/交互还原（OAuth 重授权直跳外部浏览器、AutoGuard 输入防抖、弹窗重开草稿刷新、代理默认绑定透传、WorkBuddy 临期预警与签到直达、过期窗口前端即时恢复、独立窗口 Store 释放等）。改动目录：backend/internal/ai/{spi,store,usage,runtime,automation,instances,transfer,tray}、backend/internal/feature/{antigravity,codex,workbuddy,trae,qoder,kiro,cursor}、web/packages/ai/{sdk,usage,workbench}、web/packages/feature/{ai-overview-ui,antigravity-ui,codex-ui,workbuddy-ui}。

## v0.1.63 (2026-12-07)
- 将 GitHub Actions Release 工作流调整为仅 `workflow_dispatch` 手动触发，移除 `push tags: v*` 自动触发，避免本机执行 `mote-cli release publish-release` 创建发布标签后误触发云端校验失败（tag 版本错配 / 未配置 `MYGO_UPDATER_PRIVATE_KEY`），并同步提交 `v0.1.63` 版本清单；改动文件：`.github/workflows/release.yml`、`version.properties`、`mygo.config.ts`、`web/package.json`、`CHANGELOG.md`、`docs/changelog/CHANGELOG-v0.1.md`

## v0.1.62 (2026-12-07)
- 移除全量账号池后台串行巡检（全平台）的 10s 档位及相关秒级配置、风控最小间隔参数与 Antigravity 缓存缩减逻辑，恢复为关闭 / 30m / 60m / 120m（autoRefreshMinutes），保留手动指定账号立即刷新优化；改动文件：backend/internal/ai/spi/types_settings.go、backend/internal/ai/hostenv/risk_guard.go、backend/internal/ai/automation/{coordinator,phased_refresh_test}.go、backend/internal/feature/antigravity/{quota,antigravity_test}.go、web/packages/ai/sdk/src/{types/infra,quickView}.ts、web/packages/ai/workbench/src/dialogs/{QuotaRefreshStrategyDialog,QuotaRefreshStrategySections}.tsx 及相关单测

## v0.1.61 (2026-12-07)
- 为全量账号池后台串行巡检（全平台）新增 10s 高频巡检档位，并消除手动刷新指定账号的额外延迟；实现：在 QuotaRefreshStrategySettings 新增向后兼容的 autoRefreshSeconds 字段与 AutoRefreshInterval 解析，在 RiskGuard 与 Antigravity 缓存 TTL 中按配置动态适配 10s 巡检节拍（429 风控退避仍严格生效），同时取消手动批量指定账号刷新（batch_refresh）的抖动等待、隔离强制刷新单飞键防止被后台非强制刷新吞并，并将手动单账号刷新后的次级用量同步与全平台总览广播异步化且单次构建返回平台快照；改动文件：backend/internal/ai/spi/types_settings.go、backend/internal/ai/hostenv/risk_guard.go、backend/internal/ai/automation/{coordinator,phased_refresh_test}.go、backend/internal/ai/runtime/{runtime,snapshots,rpc_handlers,runtime_test}.go、backend/internal/feature/antigravity/{quota,antigravity_test}.go、web/packages/ai/sdk/src/{types/infra,quickView}.ts、web/packages/ai/workbench/src/dialogs/{QuotaRefreshStrategyDialog,QuotaRefreshStrategySections}.tsx 及 web/packages/ai/workbench/src/__tests__/ai-workbench.test.tsx

## v0.1.60 (2026-12-07)
- 精简 AI 账号导出与本地托管备份体积，修复新架构导出文件较旧版明显膨胀问题；原因系重构后各平台凭据块内冗余原始计费/配额响应报文未在导出时剥离且加密前使用带缩进 JSON 与默认 6 级 gzip，现新增 hostenv.StripJSONKeys 并在 WorkBuddy/Trae/Qoder/Kiro/Cursor 插件 SanitizeExportAccount 中剥离 quotaRaw、usageRaw 等缓存字段，加密导出与回收站导出改用紧凑 JSON、gzip.BestCompression（9 级）与紧凑信封，同时为本机托管备份新增向后兼容的 gzip 压缩；涉及 hostenv/env.go、spi/types_infra.go、transfer/{crypto,service,import,transfer_test}.go 及 5 平台 plugin.go 与单测

## v0.1.59 (2026-12-07)
- 在严格保持 v0.1.51 微内核 SPI 与 1:1 自治分包零平台泄露架构不变的前提下，全量还原大重构后退化的 P0/P1/P2 UI 细节与核心业务逻辑：恢复右下角双层分阶段批量刷新进度条（当前筛选可见 + 已筛选隐藏双轨、真实账号名与零目标即时完成）、修复加密/脱敏导出为文件原生保存路径对话框与同目录离线解密器生成、对齐系统托盘筛选 JSON 字段与 ai.current_first 置顶排序、补齐 7 平台套餐筛选（Codex PRO/PLUS 与 Team/企业版、WorkBuddy 24h 临期与中文套餐映射、5 平台先验预算与默认变体项）、消除总览进设置/刷新策略/搜索与独立用量窗策略桥异步竞态并保留自定义策略独立存档、完整还原 Codex 后台巡检套餐过滤/消费驱动刷新卡片与双平台防叠加实时外推引擎（含 10MB 轮转 JSONL 调试日志、跨重置虚拟起点、安全封底与跨端反污染）、恢复前台切回智能刷新与视图/置顶/筛选跨窗 Trace 持久化、恢复 Antigravity 紧凑与列表视图内联操作按钮及实例编辑器内联指纹预览，并补齐前后端全量回归单测；改动文件：backend/internal/ai/{spi,usage,tray,automation,runtime}/**、backend/internal/app/{desktopipc,background}/**、backend/internal/feature/{antigravity,codex,workbuddy,trae,qoder,kiro,cursor}/**、web/packages/ai/{sdk,usage,workbench}/** 及 web/packages/feature/{ai-overview-ui,antigravity-ui,codex-ui,workbuddy-ui,trae-ui,qoder-ui,kiro-ui,cursor-ui}/**。

## v0.1.58 (2026-12-07)
- 常规体验优化与问题修复

## v0.1.57 (2026-12-07)
- 1:1 还原 2f31a4b 精调 AI 全套界面样式与布局并恢复 cockpit-tools 数据导入：保留 v0.1.51 微内核 SPI 与 1:1 自治包零平台泄露架构，完整恢复单行 PlatformToolbar（账号/多开/守护三标签、筛选预设浮层、视图切换）、7 平台卡片/紧凑/列表与详情/守护/联动视图、AI 总览双栏卡片与任务栏浮窗（含固定同步）、独立用量窗口与 Kiro Credits 账本、全套弹窗（含 BackupExportDialog 双标签与 Mote v2 加密脱敏），后端新增 cockpit-tools ZIP/JSON 多平台无损导入与分组同步（cockpit.go、7 平台 SPI 声明及 cockpit_import_test.go），改动覆盖 backend/internal/ai/**、backend/internal/feature/{antigravity,codex,workbuddy,trae,qoder,kiro,cursor}/**、web/packages/ai/{sdk,usage,workbench}/** 及 web/packages/feature/{ai-overview-ui,antigravity-ui,codex-ui,workbuddy-ui,trae-ui,qoder-ui,kiro-ui,cursor-ui}/**。

## v0.1.56 (2026-12-07)
- 修复 Antigravity 账号经 agy CLI 查额后套餐等级全部显示 FREE 的问题：因微内核重构后 DailyURL 误指向 sandbox 且 agy CLI usage --json 不返回套餐字段、CLI 成功路径又未补调 loadCodeAssist，导致新入库或重导账号缺失 subscriptionTier 并连带误判预算与智能刷新阈值；现将 DailyURL 恢复为 daily-cloudcode-pa.googleapis.com，在非严格模式下缺套餐或手动强刷时复用新鲜令牌轻量调用 loadCodeAssist 补齐 SubscriptionTier/TierID/ProjectID（失败不阻断 CLI 查额），同步补全导入层顶层 tier_id 识别归一化与投影 5X/20X ULTRA 展示（改动：backend/internal/feature/antigravity/{plugin.go,quota.go,types.go,antigravity_test.go}）

## v0.1.55 (2026-12-06)
- 全局清理「工坊」命名并移除 README 未收录的遗留功能与死代码：将百宝箱、侧边栏、命令面板、全局投递及后端/文档中的通用「工坊」统一替换为「功能」或「模块」，将「无界工坊」统一更名为「无界扩展」，同步清理已退场的文件暂存箱残留文案与 OutputActionBar、未使用的文本智能嗅探（smartSniff）、MCP 导入导出空字段、useAvailabilityQuery 及 host.moveToTrash 死 RPC，并更新设置页过时描述（改动：web/packages/{app/shell,app/desktop-ipc,core/*,domain,desktop-app,feature/{boundless-ui,settings-ui,updater-ui}}/**、backend/internal/{app,cli,core,desktophost,feature/{boundless,settings,systools}}/**、README.md、AGENTS.md、docs/architecture/multi-ai-parallel-workflow.md、.agents/skills/mote-change-delivery/SKILL.md）
