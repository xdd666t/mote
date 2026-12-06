# CHANGELOG

本文件记录 Mote 变更与发布说明，遵循以下规则：
- 日常开发中的实质性仓库改动，交付前都必须同步登记到“下一个补丁版本”章节（多 AI 并行 `--scope <id>` 隔离分支在合入 `main` 时统一登记）。
- **版本号唯一取值方式**：执行 `go -C backend run ./cmd/mote-cli changelog next-version` 获取目标版本号（算法 = `version.properties` 的 `version` 递增并跳过任何含数字 `4` 的版本，与发布脚本一致）。**禁止自行 +1 推算，禁止以本文件顶部版本号为基准**。
- **唯一写入通道**：使用 `go -C backend run ./cmd/mote-cli changelog add "<中文条目>"` 写入；脚本负责自动递增版本、同步 `version.properties` / `mygo.config.ts` / `web/package.json`、定位或创建章节并防止重复版本标题。
- **结构校验**：提交或推送前执行 `go -C backend run ./cmd/mote-cli changelog check`（校验标题唯一、严格降序、顶部版本与 `version.properties`/`mygo.config.ts`/`web/package.json` 一致、章节非空且根文件不超过 10 节）。
- **自动归档**：根目录 `CHANGELOG.md` 仅保留最新 10 个版本记录；更早版本按 `v<major>.<minor>` 自动分卷归档在 `docs/changelog/` 目录。
- **发版联动**：`go -C backend run ./cmd/mote-cli release publish-release` 在未传 `--notes` 时会自动读取目标版本章节作为 GitHub Release 与热更新说明；若当前版本已在日常开发中通过 `changelog add` 递增完成，发版时可使用 `--no-bump` 直接发布当前版本。
- 更新日志条目必须使用中文书写，推荐三段式：功能或现象一句话 / 实现或根因一句话 / 改动文件清单；禁止修改已有的历史版本标题。

## v0.1.57 (2026-12-07)
- 1:1 还原 2f31a4b 精调 AI 全套界面样式与布局并恢复 cockpit-tools 数据导入：保留 v0.1.51 微内核 SPI 与 1:1 自治包零平台泄露架构，完整恢复单行 PlatformToolbar（账号/多开/守护三标签、筛选预设浮层、视图切换）、7 平台卡片/紧凑/列表与详情/守护/联动视图、AI 总览双栏卡片与任务栏浮窗（含固定同步）、独立用量窗口与 Kiro Credits 账本、全套弹窗（含 BackupExportDialog 双标签与 Mote v2 加密脱敏），后端新增 cockpit-tools ZIP/JSON 多平台无损导入与分组同步（cockpit.go、7 平台 SPI 声明及 cockpit_import_test.go），改动覆盖 backend/internal/ai/**、backend/internal/feature/{antigravity,codex,workbuddy,trae,qoder,kiro,cursor}/**、web/packages/ai/{sdk,usage,workbench}/** 及 web/packages/feature/{ai-overview-ui,antigravity-ui,codex-ui,workbuddy-ui,trae-ui,qoder-ui,kiro-ui,cursor-ui}/**。

## v0.1.56 (2026-12-07)
- 修复 Antigravity 账号经 agy CLI 查额后套餐等级全部显示 FREE 的问题：因微内核重构后 DailyURL 误指向 sandbox 且 agy CLI usage --json 不返回套餐字段、CLI 成功路径又未补调 loadCodeAssist，导致新入库或重导账号缺失 subscriptionTier 并连带误判预算与智能刷新阈值；现将 DailyURL 恢复为 daily-cloudcode-pa.googleapis.com，在非严格模式下缺套餐或手动强刷时复用新鲜令牌轻量调用 loadCodeAssist 补齐 SubscriptionTier/TierID/ProjectID（失败不阻断 CLI 查额），同步补全导入层顶层 tier_id 识别归一化与投影 5X/20X ULTRA 展示（改动：backend/internal/feature/antigravity/{plugin.go,quota.go,types.go,antigravity_test.go}）

## v0.1.55 (2026-12-06)
- 全局清理「工坊」命名并移除 README 未收录的遗留功能与死代码：将百宝箱、侧边栏、命令面板、全局投递及后端/文档中的通用「工坊」统一替换为「功能」或「模块」，将「无界工坊」统一更名为「无界扩展」，同步清理已退场的文件暂存箱残留文案与 OutputActionBar、未使用的文本智能嗅探（smartSniff）、MCP 导入导出空字段、useAvailabilityQuery 及 host.moveToTrash 死 RPC，并更新设置页过时描述（改动：web/packages/{app/shell,app/desktop-ipc,core/*,domain,desktop-app,feature/{boundless-ui,settings-ui,updater-ui}}/**、backend/internal/{app,cli,core,desktophost,feature/{boundless,settings,systools}}/**、README.md、AGENTS.md、docs/architecture/multi-ai-parallel-workflow.md、.agents/skills/mote-change-delivery/SKILL.md）

## v0.1.53 (2026-12-06)
- 恢复迁移后独立用量统计窗口的顶栏拖拽与默认窗宽撑满并移除标题栏数据源徽标：在迁移后的 @mote/ai-usage/PlatformUsageView.tsx 中移除 sourceLabel 徽标以消除标题截断，补回顶栏左右空白区 startWindowDrag 原生拖拽与双击最大化，并将正文容器恢复为 max-w-[1280px] 齐平默认弹窗宽度（改动：web/packages/ai/usage/src/PlatformUsageView.tsx、web/packages/ai/usage/src/__tests__/ai-usage.test.tsx）

## v0.1.52 (2026-12-06)
- 优化 AI 托盘/任务栏快照热路径并并行化多平台客户端对账，修复 Windows CI 竞态单测超时：原 trace.writeBatch 刷新托盘时同步串行探测全部 7 平台客户端导致慢速 runner 超过 3s 超时，现新增零进程探测的 BuildOverviewFast 供托盘/任务栏热路径消费、并行化 BuildOverview 客户端对账，并加固 background 关停与单测超时（改动：backend/internal/ai/runtime/{snapshots.go,runtime.go}、backend/internal/ai/tray/service.go、backend/internal/app/background/tray_filter_sync_test.go）

## v0.1.51 (2026-12-06)
- 重构 AI 平台全栈微内核 SPI 与 1:1 自治包架构：彻底清退遗留 feature/aihub 与 web/packages/aihub 兼容包袱，建立零平台硬编码 Go 微内核（backend/internal/ai/{spi,hostenv,store,oauth,proxy,fingerprint,instances,transfer,tray,automation,usage,runtime}）与 16 张规范化 ai_* SQLite 表及 mote.ai.bundle.v2 导出格式，将 7 大 AI 平台后端（codex/antigravity/workbuddy/trae/qoder/kiro/cursor）拆分为完全平级自治 feature 包；前端建立 @mote/ai-{sdk,usage,workbench} 可组合积木层，将 AI 总览与 7 大平台迁移为数据驱动自治 Tab 包，升级 mote-cli arch check 静态零平台泄露门禁并清除 desktophost 硬编码残留（改动：backend/internal/ai/**、backend/internal/feature/{codex,antigravity,workbuddy,trae,qoder,kiro,cursor,webdav,settings}/**、backend/internal/{app,cli,desktophost}/**、web/packages/ai/**、web/packages/feature/{ai-overview,codex,antigravity,workbuddy,trae,qoder,kiro,cursor,settings}-ui/**、web/packages/{desktop-app,domain}/**、web/{pnpm-workspace.yaml,tsconfig.json,vite.config.ts,tailwind.config.ts}、AGENTS.md）

## v0.1.50 (2026-12-06)
- 重设计 Antigravity 消费驱动智能主动刷新三档预设与安全硬冷却底线并移除旧版兼容字段：原灵敏/均衡/保守档阈值偏低且硬冷却下限仅 60s（保守 180s/12次h、5X 8%/2%），高强度编码下仍易高频触发 agy CLI 刷新；现以稳健克制方案直接重构前后端规范字段与预设矩阵（硬冷却底线提至 >=180s；灵敏 180s/10次h、5X 10%/3%·20X 6%/2%·PRO 15%/5%·FREE 20%/8%；均衡 300s/6次h、5X 15%/5%·20X 10%/3%·PRO 20%/8%·FREE 25%/10%；保守 600s/4次h、5X 25%/8%·20X 15%/5%·PRO 30%/12%·FREE 35%/15% 且默认关闭低额自动加速），移除旧版 CooldownSec/Threshold5hPct/ThresholdWeeklyPct/responsive 兼容字段并在 Antigravity 设置区接入完整分套餐阈值矩阵卡片与单测（改动：backend/internal/feature/antigravity/{types.go,usage.go,antigravity_test.go}、web/packages/feature/antigravity-ui/src/{types.ts,AntigravitySmartRefreshCard.tsx,AntigravityAccountCard.tsx,__tests__/AntigravityFeature.test.tsx}）

## v0.1.39 (2026-12-06)
- 修复任务栏监控条 AI 平台品牌图标退化为纯色圆点的问题：由于任务栏渲染器已解耦为消费 TaskbarAIPlatformQuota.GlyphLayers/GlyphScale 矢量字段而 aihub 平台描述符未下发对应 SVG 路径与缩放比，现已为内建 7 大平台补齐 GlyphLayers 与 GlyphScale 并在任务栏配额装饰链路透传（改动：backend/internal/feature/aihub/model/platform_glyphs.go、backend/internal/feature/aihub/model/platform_descriptor.go、backend/internal/feature/aihub/tray/taskbar_quota.go、backend/internal/feature/aihub/model/model_test.go、backend/internal/feature/aihub/tray/taskbar_quota_test.go）

## v0.1.38 (2026-12-06)
- 修复独立用量统计窗口顶部空白区域无法拖动及主体内容未撑满默认窗宽问题：放宽正文最大宽度至 1280px 使其在 1080px 默认弹窗下与顶栏左右精准对齐，在顶栏接入 startWindowDrag 原生拖拽与双击最大化并将 no-drag 严格收窄至导航胶囊与右侧按钮组（改动：PlatformUsageView.tsx、PlatformUsageWindow.test.tsx）

## v0.1.37 (2026-12-06)
- 优化任务栏性能与网络浮窗反馈提示：在 PopoverChrome 新增不占位的悬浮胶囊轻提示 PopoverFloatingNotice，替换 TaskbarPerfPopover 与 TaskbarNetPopover 的内联横幅，消除内存瘦身等操作引起的布局抖动
