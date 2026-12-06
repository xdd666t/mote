# CHANGELOG

本文件记录 Mote 变更与发布说明，遵循以下规则：
- 日常开发中的实质性仓库改动，交付前都必须同步登记到“下一个补丁版本”章节（多 AI 并行 `--scope <id>` 隔离分支在合入 `main` 时统一登记）。
- **版本号唯一取值方式**：执行 `go -C backend run ./cmd/mote-cli changelog next-version` 获取目标版本号（算法 = `version.properties` 的 `version` 递增并跳过任何含数字 `4` 的版本，与发布脚本一致）。**禁止自行 +1 推算，禁止以本文件顶部版本号为基准**。
- **唯一写入通道**：使用 `go -C backend run ./cmd/mote-cli changelog add "<中文条目>"` 写入；脚本负责自动递增版本、同步 `version.properties` / `mygo.config.ts` / `web/package.json`、定位或创建章节并防止重复版本标题。
- **结构校验**：提交或推送前执行 `go -C backend run ./cmd/mote-cli changelog check`（校验标题唯一、严格降序、顶部版本与 `version.properties`/`mygo.config.ts`/`web/package.json` 一致、章节非空且根文件不超过 10 节）。
- **自动归档**：根目录 `CHANGELOG.md` 仅保留最新 10 个版本记录；更早版本按 `v<major>.<minor>` 自动分卷归档在 `docs/changelog/` 目录。
- **发版联动**：`go -C backend run ./cmd/mote-cli release publish-release` 在未传 `--notes` 时会自动读取目标版本章节作为 GitHub Release 与热更新说明；若当前版本已在日常开发中通过 `changelog add` 递增完成，发版时可使用 `--no-bump` 直接发布当前版本。
- 更新日志条目必须使用中文书写，推荐三段式：功能或现象一句话 / 实现或根因一句话 / 改动文件清单；禁止修改已有的历史版本标题。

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

## v0.1.36 (2026-12-06)
- 精修独立用量统计窗口视觉与交互体验：全页去除生硬等宽字体改用无衬线 tabular-nums 排版与紧凑计数，统一低饱和单主色与 155° 微渐变 KPI 卡片，修复热力图 53/7 方形比例、迷你折线 non-scaling-stroke 线宽与纤细双环图，新增零延迟自定义悬浮 Tooltip、居中无割裂胶囊顶栏并修复时间筛选框文案截断（改动：UsageSurfaceTokens.tsx、UsageCharts.tsx、UsageOverviewTab.tsx、PlatformUsageView.tsx、UsageEventsTab.tsx、UsageQuotaPricingTab.tsx、KiroCreditsLedgerTab.tsx、aihub-usage.test.tsx）

## v0.1.35 (2026-12-06)
- 移除顶栏文件暂存箱与后台任务队列功能（删除 FileTrayDrawer、JobQueueDrawer、backend/internal/core/jobs 及相关 RPC/事件契约与测试，同步清理 navigation/shell/domain/boundless-ui/systools-ui 引用）

## v0.1.33 (2026-12-06)
- 界面调整：将「系统工具 → 任务栏监控」预览背景切换栏的「冷浅栏」调整至最左侧并设为浅色任务栏默认选中项（顺序：冷浅栏 / 暖米栏 / 深色栏）。改动文件：web/packages/feature/systools-ui/src/studios/TaskbarPreviewStage.tsx、web/packages/feature/systools-ui/src/studios/TaskbarMonitorStudio.tsx、web/packages/feature/systools-ui/src/__tests__/SysToolsStudio.test.tsx。

## v0.1.32 (2026-12-06)
- 交互统一：将「系统工具 → 任务栏监控」预览胶囊（TaskbarPreviewStage）的鼠标悬停效果与底部真实 Win11 任务栏原生叠加层对齐，移除外框整体高亮，改为网速、CPU/内存与各 AI 额度槽三类交互分区各自独立呈现一致的 Fluent 半透明渐变高亮底板（slotHover）。改动文件：web/packages/feature/systools-ui/src/studios/TaskbarPreviewStage.tsx、web/packages/feature/systools-ui/src/__tests__/SysToolsStudio.test.tsx。

## v0.1.31 (2026-12-06)
- 视觉与交互微调：移除百宝箱无界工坊卡片底部多余水平进度条（保留文字与按钮百分比展示），并全面升级 AI 总览、系统工具（含任务栏/解除占用/端口/Hosts/环境变量子图标及任务栏预览胶囊）、百宝箱、无界工坊及 Go 桌面端任务栏悬浮窗矢量 SVG 图标渲染（新增纯 Go SVG 路径光栅化与单测）。改动文件：backend/internal/desktophost/{taskbar_overlay_glyphs.go,taskbar_overlay_svg.go,taskbar_overlay_glyphs_test.go}、web/packages/app/shell/src/NavIcons.tsx、web/packages/feature/ai-overview-ui/src/{AIOverviewIcon.tsx,manifest.tsx}、web/packages/feature/boundless-ui/src/{BoundlessIcon.tsx,BoundlessToolboxSection.tsx,__tests__/boundlessHost.test.tsx}、web/packages/feature/systools-ui/src/{SysToolsIcons.tsx,SysToolsPage.tsx,manifest.tsx,studios/TaskbarPlatformGlyph.tsx,studios/TaskbarPreviewStage.tsx}。
