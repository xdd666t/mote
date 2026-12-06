# CHANGELOG

本文件记录 Mote 变更与发布说明，遵循以下规则：
- 日常开发中的实质性仓库改动，交付前都必须同步登记到“下一个补丁版本”章节（多 AI 并行 `--scope <id>` 隔离分支在合入 `main` 时统一登记）。
- **版本号唯一取值方式**：执行 `go -C backend run ./cmd/mote-cli changelog next-version` 获取目标版本号（算法 = `version.properties` 的 `version` 递增并跳过任何含数字 `4` 的版本，与发布脚本一致）。**禁止自行 +1 推算，禁止以本文件顶部版本号为基准**。
- **唯一写入通道**：使用 `go -C backend run ./cmd/mote-cli changelog add "<中文条目>"` 写入；脚本负责自动递增版本、同步 `version.properties` / `mygo.config.ts` / `web/package.json`、定位或创建章节并防止重复版本标题。
- **结构校验**：提交或推送前执行 `go -C backend run ./cmd/mote-cli changelog check`（校验标题唯一、严格降序、顶部版本与 `version.properties`/`mygo.config.ts`/`web/package.json` 一致、章节非空且根文件不超过 10 节）。
- **自动归档**：根目录 `CHANGELOG.md` 仅保留最新 10 个版本记录；更早版本按 `v<major>.<minor>` 自动分卷归档在 `docs/changelog/` 目录。
- **发版联动**：`go -C backend run ./cmd/mote-cli release publish-release` 在未传 `--notes` 时会自动读取目标版本章节作为 GitHub Release 与热更新说明；若当前版本已在日常开发中通过 `changelog add` 递增完成，发版时可使用 `--no-bump` 直接发布当前版本。
- 更新日志条目必须使用中文书写，推荐三段式：功能或现象一句话 / 实现或根因一句话 / 改动文件清单；禁止修改已有的历史版本标题。

## v0.1.26 (2026-12-06)
- 按侧边栏一级 Tab 彻底重构 AI 平台前端架构与顶栏交互：将 AI 总览与 Codex/Antigravity/WorkBuddy/Trae/Qoder/Kiro/Cursor 拆分为 8 个独立 Feature 包并接入共享工作台底座 @mote/aihub-workbench，物理移除旧单包 feature/aihub-ui 与 aihub/platforms；各平台页顶栏将「账号 / 多开 / 守护」子页签置于最左侧并实现按平台独立记忆；任务栏快捷切号浮窗与主窗侧边栏通过 shell.pinned_routes 与 trace.updated SSE 双向实时同步，支持点击打开主窗直达对应平台 Tab；同步升级 Go 后端 trace/RPC 契约与 mote-cli 架构门禁。改动涉及 backend/internal/{core/persistence,app/{desktopipc,background},feature/aihub,cli}、web/packages/{core/{foundation,navigation},app/shell,aihub/{core,workbench,usage},feature/{ai-overview,codex,antigravity,workbuddy,trae,qoder,kiro,cursor}-ui,desktop-app}、web/{tsconfig*.json,vite.config.ts} 及架构文档。

## v0.1.25 (2026-12-06)
- 体验优化：百宝箱无界工坊安装条精简为单行紧凑样式（45px 高度），移除表单输入并新增 boundless.install 零表单一键安装 RPC（优先复用本机包，否则自动拉取 GitHub Releases 对应平台扩展包及 SHA-256 校验）；右侧放置紧凑小尺寸安装/管理/卸载按钮并将高级选项与工坊开关收纳进更多菜单。改动涉及 backend/internal/feature/boundless/{installer.go,runtime.go,rpc_module.go,boundless_test.go}、web/packages/feature/boundless-ui/src/{BoundlessToolboxSection.tsx,generated/rpcContract.ts}、web/packages/app/shell/src/ToolboxPage.tsx。

## v0.1.23 (2026-12-06)
- 架构重构：彻底拆分非 AI 重型工坊（视觉、文档 Office、音视频、系统极客、引擎中心）至独立无界仓库（Boundless），并在 Mote 内新增无界融合宿主模块（boundless / feature-boundless-ui）。实现运行期热挂载本机无界包、导入 .zip 扩展包、连接远程/纯 Web 服务、动态注册侧栏与百宝箱节点（含主题实时同步、全局拖放与命令面板联动）及一键彻底卸载与进程清理；移除 367 个重型前端依赖与 5 个旧工坊前后端包。改动涉及 backend/internal/feature/boundless/、backend/internal/app/{background,desktopipc}/、backend/internal/core/persistence/、backend/internal/cli/、web/packages/feature/boundless-ui/、web/packages/{core/foundation,core/navigation,app/shell,app/desktop-ipc,domain,desktop-app}/、web/{package.json,vite.config.ts,tsconfig*.json}、AGENTS.md、README.md。

## v0.1.22 (2026-12-06)
- 修复 v0.1.21 AIHub 前端拆包后 Tailwind 样式大面积丢失及用量统计界面细节缺陷：在 web/tailwind.config.ts 补齐 packages/aihub/*/src 扫描并在 arch check 新增 Tailwind 覆盖率硬门禁，防止拆包丢样式复发；将用量窗口筛选下拉统一迁移为 MoteSelect 消除原生箭头与文字重叠及深色白底，修正模型健康时间线存在错误时四舍五入误显 100% 的问题，并修复全仓残余无效 Tailwind v3 类名（改动：web/tailwind.config.ts、backend/internal/cli/arch_web_check.go、backend/internal/cli/arch_check_test.go、web/packages/aihub/usage/*、web/packages/aihub/automation/*、web/packages/aihub/platforms/*、web/packages/feature/doc-ui/*、web/packages/feature/vision-ui/*）
- 移除用量摘要条悬停浮窗底部不可点击的「详情 >」/「诊断 >」假入口：MoteTooltip 为 pointer-events-none 纯信息浮窗，鼠标无法移入点击，清理 TooltipCardFooter 右侧强调 CTA 与箭头图标并补充单测断言（改动：web/packages/aihub/usage/src/PlatformUsageStrip.tsx、web/packages/feature/aihub-ui/src/__tests__/PlatformUsage.test.tsx）

## v0.1.21 (2026-12-06)
- 架构重构：将 AIHub 前后端深度模块化拆分为严格单向 DAG 子包与插件化驱动，显著降低 AI 维护上下文与耦合度（100% 保持单 Mote.exe、100 个 aihub.* RPC 与 SQLite hub_state_v4 数据兼容）。实现：升级 mote-cli arch check 增加 AIHub 内部 Go/Web 单向 DAG 与 --scope aihub:<subscope> 细粒度门禁并新增兼容金丝雀测试；解耦 webdav/systools_ports/desktophost/runtime_graph 中全部 7 平台硬编码；将 backend/internal/feature/aihub/ 由 140+ 平铺文件拆分为 20 个自治子包（model/hostenv/store/oauth/proxy/fingerprint/usage/instances/transfer/automation/tray/providers/{codex,antigravity,workbuddy,trae,qoder,kiro,cursor}/providers/registry）并使 store.Repository 成为唯一状态持有者、物理清零旧平铺文件与过渡转发壳；将 web/packages/feature/aihub-ui 拆分为 web/packages/aihub/{core,usage,instances,automation,transfer,platforms} 6 个 pnpm Workspace 子包 + 瘦身壳层，AIHubPage.tsx 瘦身至 283 行并清零 .arch-line-baseline.json 存量白名单，PlatformUsageWindowApp 改为 renderSettingsDialog 插槽解耦；补齐前后端 ARCHITECTURE.md 与 AGENTS.md 协作规范。改动范围：backend/internal/cli/arch_*.go、backend/internal/core/contract/*、backend/internal/app/background/*、backend/internal/desktophost/*、backend/internal/feature/webdav/*、backend/internal/feature/aihub/**、web/packages/aihub/**、web/packages/feature/aihub-ui/**、web/{pnpm-workspace.yaml,tsconfig*.json,vite.config.ts}、.arch-line-baseline.json、AGENTS.md、docs/architecture/multi-ai-parallel-workflow.md。

## v0.1.20 (2026-12-06)
- 全面升级中文 README 门面并新增 5 张 2x 高清功能视觉渲染图：围绕 Mote 的 AI 核心优势重构仓库首页，重点展示 Windows 任务栏原生三联胶囊与 0ms 秒弹 AI 快捷切号浮窗、主流 AI 编程平台支持矩阵、Antigravity/Codex 本地消费实时外推与远端硬矫正引擎、独立用量统计窗口与多平台多开深度隔离、零信任本地加密及纯 Go 零 CGO 轻量化架构，精炼收束其余内置工坊并同步更新为当前最新开发与门禁命令（改动文件：README.md、docs/assets/readme/{hero-banner,feature-taskbar-switcher,feature-aihub-cockpit,feature-usage-and-isolation,feature-zero-trust-arch}.png）

## v0.1.19 (2026-12-06)
- 移除全仓 Windows 系统原生通知弹窗：删除 desktophost.ShowDesktopNotification、AIHub 自动守护/临期提醒（含 WorkBuddy 24h 积分临期提醒）及托盘操作后的系统 Toast 弹窗，并同步清理前端自动化面板中对应的无效通知开关（backend/cmd/mote-desktop/main.go, backend/internal/desktophost/tray_renderer.go, backend/internal/core/contract/desktop_ports.go, backend/internal/app/background/runtime_graph.go, backend/internal/feature/aihub/*, backend/internal/feature/systools/runtime.go, web/packages/feature/aihub-ui/src/panels/PlatformAutoGuardSection.tsx）。

## v0.1.18 (2026-12-06)
- 修复 Windows 受限终端（RedirectionGuard）下前端打包、类型检查与 git push 报 Cannot find module .../typescript/bin/tsc 及 os error 448 的问题：根因为 pnpm 默认 isolated 布局与工作区去重链接在 web/node_modules 中生成大量 NTFS Junction，在启用重定向信任策略的子进程中无法遍历；在 web/pnpm-workspace.yaml 启用 nodeLinker=hoisted、injectWorkspacePackages=true 与 dedupeInjectedDeps=false 彻底消除所有目录联接点，并在 web/tsconfig.base.json 补齐 @mote/* paths 源码映射同步更新锁文件（改动文件：web/pnpm-workspace.yaml、web/tsconfig.base.json、web/pnpm-lock.yaml）

## v0.1.17 (2026-12-06)
- 新增任务栏「网络雷达」与「性能与进程」双专属浮窗并升级三区独立悬停/单 WebView2 复用架构：点击任务栏网速区弹出 60s 双轨波形、会话流量与峰值、网卡/单位快切、局域网 IP 复制、Windows 系统代理开关与 TUN 识别、纯 Win32 活跃连接与监听端口速杀、一键刷 DNS/三点 TCP 延迟测速及 Hosts 方案快切；点击 CPU/RAM 区弹出双轨波形、分核心实时负载微柱、按应用聚合 Top 进程榜（支持展开单 PID、定位目录与安全结束）、一键用户态内存瘦身（K32EmptyWorkingSet）、本地磁盘余量条及解除占用/任务管理器直通；三类浮窗共用单个轻量 WebView2 并保持纯净独立顶栏（改动文件：backend/internal/core/contract/systools_ports.go、backend/internal/app/{desktopipc/rpc_catalog.go,background/runtime_graph.go}、backend/internal/desktophost/{taskbar_overlay_*,taskbar_popover.go}、backend/internal/feature/systools/{metrics_windows.go,network_radar_*,perf_radar_*,radar_runtime.go,radar_test.go,rpc_module.go,runtime.go}、web/packages/app/desktop-ipc/src/RpcContractMap.ts、web/packages/desktop-app/src/App.tsx、web/packages/feature/systools-ui/src/{types.ts,formatters.ts,manifest.tsx,generated/rpcContract.ts,popover/*,__tests__/TaskbarPopovers.test.tsx}）

## v0.1.16 (2026-12-06)
- AI 额度中心统一重构全平台额度刷新与本地计算策略弹窗及算法调试日志：在三点菜单中「用量统计」正下方新增「额度刷新与本地计算」独立入口并从常规设置弹窗剥离重复刷新项；新弹窗整合 5 档策略预设、全局前台/定时/静默时段与七平台独立自动刷新开关、分平台差异化配置（Antigravity agy CLI 严格模式与消费触发、Codex 套餐过滤与消费驱动刷新、WorkBuddy/Trae/Qoder/Kiro/Cursor 机制与开关）、本地实时推算参数（扫描周期/容量基准口径/安全封底/跨重置续算/跨端防污染/低额预检/立即重算）及默认关闭的结构化 JSONL 调试日志（含 10MB 轮转、隐含容量与误差 Δ% 便于离线优化算法），全部配置均在 Go 后端真实接线生效并持久化（改动文件：backend/internal/feature/aihub/{quota_refresh_strategy.go,live_quota_debug_log.go,live_quota_projection.go,live_quota_monitor.go,antigravity_smart_refresh.go,antigravity_usage_estimate.go,platform_usage_calibration.go,platform_usage_queries.go,refresh_singleflight.go,scheduler.go,scheduler_platforms.go,runtime.go,runtime_store.go,storage_types.go,types.go,rpc_contract.go,rpc_advanced_handlers.go,quota_refresh_strategy_test.go}；web/packages/feature/aihub-ui/src/{AIHubToolbar.tsx,AIHubPage.tsx,AIHubDialogsHost.tsx,types.ts,store/*,dialogs/AIHubSettingsDialog.tsx,dialogs/QuotaRefreshStrategyDialog.tsx,dialogs/QuotaRefreshStrategySections.tsx,dialogs/QuotaRefreshLocalSection.tsx,generated/rpcContract.ts,__tests__/QuotaRefreshStrategyDialog.test.tsx}）。
