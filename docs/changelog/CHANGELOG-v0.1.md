# Changelog Archive (v0.1)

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

## v0.1.15 (2026-12-06)
- AI 额度中心新增 Antigravity 与 Codex 双平台「本地消费实时外推扣减 + 远端刷新校验矫正」引擎：在两次远端刷新之间基于最新远端权威锚点（修复旧桶回退覆写 UpdatedAt 隐患）与 20 秒轻量磁盘扫描（支持 ctx 取消中断），无状态实时扣减 5h 与周（7d）剩余百分比并同步推送主界面卡片、悬浮窗、任务栏快捷弹窗与 Windows 任务栏小组件（无感直显、远端非 0 时安全封底 1%、跨 ResetAt 自动切至虚拟 100% 起点续算）；远端刷新到达即无条件硬矫正，利用物理不对称性识别纯跨端消耗（remote_gap）与并发双端大跳水（suspected_remote_gap）并阻断污染 EWMA 校准记忆；AutoGuard 严守远端权威快照零误切，推算跌破阈值时仅触发受冷却与风控保护的远端核验刷新；前端同步补齐悬停明细、账号详情与「额度与价格」校准透视及设置开关（改动：backend/internal/feature/aihub/{live_quota_projection.go,live_quota_monitor.go,live_quota_projection_test.go,types.go,types_antigravity_usage.go,storage_types.go,runtime.go,runtime_store.go,antigravity_quota.go,antigravity_quota_parse.go,antigravity_smart_refresh.go,antigravity_usage_*.go,codex_quota.go,codex_usage_scanner.go,platform_usage_*.go,auto_switch.go,tray_filter.go}，web/packages/feature/aihub-ui/src/{types.ts,quotaEffective.ts,CompactAccountGrid.tsx,CompactAccountTable.tsx,DashboardOverviewActiveBodies.tsx,cards/*AccountCard.tsx,floating/FloatingCardBody.tsx,dialogs/{AIHubSettingsDialog,AccountDetailDialog}.tsx,store/types.ts,usage/{types,UsageQuotaPricingTab}.ts*,__tests__/LiveQuotaProjection.test.tsx}）

## v0.1.13 (2026-12-06)
- 更新弹窗支持 Markdown 富文本渲染：为 @mote/feature-updater-ui 接入 marked + DOMPurify 安全渲染器（支持 GFM 标题、列表、粗体、行内代码/代码块、表格、引用与安全外链），并在 web/src/index.css 补充适配浅深双主题的 .mote-markdown 排版样式，同步补齐安全渲染单测（改动：web/packages/feature/updater-ui/package.json、src/{releaseNotesMarkdown.ts,UpdatePromptStore.ts,UpdatePromptModal.tsx,__tests__/update_prompt_dialog.test.tsx}、web/src/index.css、web/vite.config.ts、web/pnpm-lock.yaml）

## v0.1.12 (2026-12-06)
- 修复 Windows 桌面端图片工坊在线原图拉取与加入队列报 Failed to fetch 的双根因：mygo 嵌入式 WebView2 页面源为 http://mygo.localhost 被本地回环 CORS 拦截，且生产桌面端 RequireToken=true 时二进制 HTTP 接口未携带 X-Mote-Token 鉴权头；补齐 *.mygo.localhost 合法回环源放行、host.windowStatus 下发会话令牌、BackendClient 单飞水合与自动鉴权头注入、Vision 桥接错误中文化及前后端回归测试（涉及 backend/internal/app/desktopipc/server.go、file_stream.go、rpc_catalog.go、file_stream_test.go、backend/internal/app/background/runtime_graph.go、backend/internal/feature/vision/rpc_module.go、web/packages/app/desktop-ipc/src/BackendClient.ts、RpcContractMap.ts、backendClient.test.ts、web/packages/app/shell/src/shellStore.ts、web/packages/feature/vision-ui/src/shared/platform/moteBridge.ts、visionCore.test.ts、web/packages/core/foundation/src/scopedStore.tsx）

## v0.1.11 (2026-12-06)
- 完成前端架构全面升级至 Zustand Vanilla Store + 统一 Radix/Sonner 设计系统 + 按需 TanStack Query v5：彻底清退 fe-smart-dialog 与手写 ObservableStateBase/ViewModel 及重复浮层实现，在 @mote/core-foundation 提供 useScopedStore/createScopedStoreContext 作用域状态底座，在 @mote/core-design-system 统一封装 Sonner Toast、Radix Popover/Select/Switch/DropdownMenu/ContextMenu/Tooltip 与 cva+tailwind-merge 原语，将 updater-ui、engines-ui、app/shell、aihub-ui（6 切片拆分并消除 AIHubViewModel.ts 行数白名单）、doc-ui 与 vision-ui 全部规范化至作用域 Zustand Vanilla Store，在 @mote/app-desktop-ipc 落地 useRpcQuery/useAvailabilityQuery 及 engines.updated 自动缓存失效桥接并迁移各工坊可用性、日志、WebDAV 列表、端口轮询与多平台用量摘要读查询，同步在 arch check 固化全仓架构门禁（改动：.arch-line-baseline.json、AGENTS.md、backend/internal/cli/arch_web_check.go、arch_check_test.go、web/packages/core/foundation/src/{scopedStore.tsx,index.ts}、web/packages/core/design-system/src/{cn.ts,controls.tsx,MoteSelect.tsx,primitives.tsx,dialog.tsx,theme.tsx,overlay/*}、web/packages/app/desktop-ipc/src/{queryClient.ts,useRpcQuery.ts,AppEnvironmentProvider.tsx,index.ts}、web/packages/app/shell/src/{shellStore.ts,ShellPage.tsx,ShellFooter.tsx,SideNavItemButton.tsx}、web/packages/desktop-app/src/App.tsx 及 feature/{aihub,doc,engines,media,settings,sysgeek,systools,updater,vision}-ui 相关文件与回归测试）

## v0.1.10 (2026-12-06)
- 优化任务栏 AI 快捷切号弹窗首开空白页体验：在 web/index.html 注入 0ms 双主题自适应流光骨架屏（主窗口同步补充极简品牌启动态），新增 TaskbarPopoverSkeleton 在快照拉取期间替代空态闪现并补齐加载失败重试态，修复未定义画布背景变量并同步原生弹窗底色（改动：web/index.html、web/src/index.css、web/packages/feature/aihub-ui/src/popover/TaskbarPopoverSkeleton.tsx、PopoverPlatformHeader.tsx、TaskbarQuickSwitcherPopover.tsx、TaskbarQuickSwitcherPopover.test.tsx、backend/internal/desktophost/taskbar_popover.go）

## v0.1.9 (2026-12-06)
- 优化 AIHub 顶栏平台显隐弹窗关闭体验并统一升级全站悬浮提示样式：将任务栏快捷切号浮层 PopoverPlatformHeader 与主窗 PlatformScopeTabs 的外部点击判定收窄为仅豁免触发按钮与面板自身，点击顶部区域空白、平台胶囊或右侧工具按钮均可直接关闭显隐弹窗；在 @mote/core-design-system 新增 MoteTooltip 声明式悬浮提示（支持紧凑暗色胶囊与结构化卡片双形态、顶层 Portal 避让防遮挡、浅深双主题与动效）与挂载在 MoteOverlayProvider 的全局原生 [title] 视觉托管宿主，同时将各平台账号卡与任务栏浮层的 PlatformUsageStrip 多行原生 title 升级为结构化用量明细悬浮卡；改动 web/src/index.css、web/packages/core/design-system/src/overlay/{MoteTooltip.tsx,index.ts,overlayStack.ts,smartDialogFacade.tsx}、web/packages/feature/aihub-ui/src/{PlatformScopeTabs.tsx,popover/PopoverPlatformHeader.tsx,usage/PlatformUsageStrip.tsx} 及对应单测。

## v0.1.8 (2026-12-06)
- 任务栏 AI 快捷切号浮层新增当前账号用量摘要条与一行式胶囊平台管理顶栏，并将全平台用量统计升级为独立原生弹窗：后端新增 PlatformUsageWindowHost 契约、UsageWindowManager 独立窗口宿主（/?view=platform-usage）及 aihub.openUsageWindow/closeUsageWindow/minimizeUsageWindow/maximizeUsageWindow RPC 与 aihub.usageWindowTarget 实时切换事件；前端将原内嵌用量弹窗重构为 PlatformUsageView + PlatformUsageWindowApp（主窗与任务栏浮层双端直开复用），删除旧内嵌弹窗壳，并新增 PopoverPlatformHeader 合并顶栏与 [⊞] 平台外露管理面板（与主窗同步）；改动 backend/internal/core/contract/desktop_ports.go、backend/internal/desktophost/usage_window*.go、taskbar_popover.go、backend/internal/feature/aihub/rpc_*.go、platform_usage_queries.go、backend/internal/app/background/runtime_graph.go、backend/cmd/mote-desktop/main.go 与 web/packages/feature/aihub-ui/src/popover/*、usage/*、AIHubPage.tsx、manifest.tsx 及相关单测。

## v0.1.7 (2026-12-06)
- 修复 WorkBuddy 个人账号配额刷新报 BUDDY_RESOURCE_HTTP 404 错误：根因为对标 cockpit-tools 早期版本时将个人资源包三路接口误拼为 /v2/billing/meter/*（腾讯网关实际仅暴露 /billing/meter/get-user-resource-{summary,paid-packages,free-packages}，企业用量/用量通知/付费类型/签到接口继续保留 /v2），同步对齐 cockpit-tools PR #2988 将空字符串/纯空白 EnterpriseID 归一化为个人账号并持久化；改动文件：backend/internal/feature/aihub/workbuddy_resource_api.go、workbuddy_quota.go、workbuddy_local.go 及回归测试 aihub_antiban_hardening_test.go、aihub_safety_test.go、aihub_test.go。

## v0.1.6 (2026-12-06)
- AI 额度与切号 7 平台多开深度隔离完善：新增底层进程原语（环境变量精确剔除、NtQueryInformationProcess 命令行匹配与窗口聚焦）、加密代理池与纯 Go 本地回环代理桥（支持 HTTP/HTTPS/SOCKS5/SOCKS5H 远端 DNS、零明文凭据注入、7 平台后台查额/刷新/签到/agy CLI 同源代理池与 Fail-Closed 出口国家门禁）、粘性设备指纹库（仅作用于实例隔离目录、绝不修改系统注册表）、Chromium WebRTC/DNS 防泄露与陈旧锁清理、停机权威 Token 回采、克隆/重置/预检/Qoder 一键初始化及前端多开隔离工作台与 3-Tab 配置弹窗。改动：backend/internal/core/process/*、backend/internal/feature/aihub/{proxy_*,fingerprint_*,instances_*,rpc_*,*_quota.go,*_checkin.go,runtime.go,types*.go,storage_types.go}、web/packages/feature/aihub-ui/src/{typesInstances.ts,AIHubInstanceActions.ts,AIHubViewModel.ts,AIHubPage.tsx,panels/InstancesPanel.tsx,dialogs/{ProxyPoolDialog,FingerprintVaultDialog,InstanceEditorDialog,AccountMetaDialog}.tsx,__tests__/AIHubMultiInstance.test.tsx}

## v0.1.5 (2026-12-06)
- 扩展 AIHub 账号卡片底部用量摘要条与多平台统计浮窗至 Codex、Trae、Qoder、Cursor、WorkBuddy、Kiro 全平台：后端新增统一多平台用量服务、多厂商定价目录、切号时间线与分段校准器及六大平台采集引擎（Codex 本地/WSL JSONL、Trae 云端会话账单归档、Qoder 只读 local.db + CLI 渠道隔离、Cursor 三路云端账单回退、WorkBuddy 本地 JSONL 与 429 日志诚实降级、Kiro Credits 刷新快照账本）并暴露 6 个统一 platformUsage RPC，同时修复 arch check 误扫 gitignored .tsbuild 目录；前端新增 PlatformUsageStrip、PlatformUsageModal、KiroCreditsLedgerTab 与 usePlatformUsage 并接入六大平台卡片与工具栏；改动 backend/internal/feature/aihub/*platform_usage*、*_usage_*.go、platform_usage_test.go、rpc_contract.go、rpc_advanced_handlers.go、runtime.go、backend/internal/cli/arch_web_check.go，以及 web/packages/feature/aihub-ui/src/usage/*、cards/*AccountCard.tsx、AccountGridSection.tsx、AIHubToolbar.tsx、AIHubPage.tsx、aihubPageHelpers.ts 与 PlatformUsage.test.tsx

## v0.1.3 (2026-12-06)
- 移除已由系统工具任务栏弹窗替代的独立置顶悬浮额度卡前后端逻辑，清理 FloatingCardHost/FloatingCardManager、托盘菜单入口、AIHub 浮窗 RPC 契约及 FloatingCardApp 组件与测试

## v0.1.2 (2026-12-06)
- 接入对齐 easy_kit 的更新日志交付闭环与推送门禁：在 AGENTS.md、CHANGELOG.md 与新建项目交付 Skill 中明确日常改动必走 mote-cli changelog next-version/add/check，增强 changelog check 校验标题唯一、严格降序、章节非空与副版本文件同步，并新增 .githooks/pre-push 推送前自动门禁；改动 AGENTS.md、CHANGELOG.md、.agents/skills/mote-change-delivery/SKILL.md、.githooks/pre-push、backend/internal/cli/versioning.go 与 cli_release_test.go

## v0.1.1 (2026-12-06)
- 新增任务栏 AI 额度快捷切号弹窗与 Antigravity 用量统计/智能刷新，优化多平台账号卡片与侧边栏默认展示

## v0.1.0 (2026-12-05)
- 初始桌面端版本发布，包含本地全能工坊、开源引擎中心与基于 MyGo 的 Windows 一键安装及自动更新闭环
