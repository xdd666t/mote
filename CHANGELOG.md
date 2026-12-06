# CHANGELOG

本文件记录 Mote 变更与发布说明，遵循以下规则：
- 日常开发中的实质性仓库改动，交付前都必须同步登记到“下一个补丁版本”章节（多 AI 并行 `--scope <id>` 隔离分支在合入 `main` 时统一登记）。
- **版本号唯一取值方式**：执行 `go -C backend run ./cmd/mote-cli changelog next-version` 获取目标版本号（算法 = `version.properties` 的 `version` 递增并跳过任何含数字 `4` 的版本，与发布脚本一致）。**禁止自行 +1 推算，禁止以本文件顶部版本号为基准**。
- **唯一写入通道**：使用 `go -C backend run ./cmd/mote-cli changelog add "<中文条目>"` 写入；脚本负责自动递增版本、同步 `version.properties` / `mygo.config.ts` / `web/package.json`、定位或创建章节并防止重复版本标题。
- **结构校验**：提交或推送前执行 `go -C backend run ./cmd/mote-cli changelog check`（校验标题唯一、严格降序、顶部版本与 `version.properties`/`mygo.config.ts`/`web/package.json` 一致、章节非空且根文件不超过 10 节）。
- **自动归档**：根目录 `CHANGELOG.md` 仅保留最新 10 个版本记录；更早版本按 `v<major>.<minor>` 自动分卷归档在 `docs/changelog/` 目录。
- **发版联动**：`go -C backend run ./cmd/mote-cli release publish-release` 在未传 `--notes` 时会自动读取目标版本章节作为 GitHub Release 与热更新说明；若当前版本已在日常开发中通过 `changelog add` 递增完成，发版时可使用 `--no-bump` 直接发布当前版本。
- 更新日志条目必须使用中文书写，推荐三段式：功能或现象一句话 / 实现或根因一句话 / 改动文件清单；禁止修改已有的历史版本标题。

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
