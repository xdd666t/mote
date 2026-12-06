# CHANGELOG

本文件记录 Mote 变更与发布说明，遵循以下规则：
- 日常开发中的实质性仓库改动，交付前都必须同步登记到“下一个补丁版本”章节（多 AI 并行 `--scope <id>` 隔离分支在合入 `main` 时统一登记）。
- **版本号唯一取值方式**：执行 `go -C backend run ./cmd/mote-cli changelog next-version` 获取目标版本号（算法 = `version.properties` 的 `version` 递增并跳过任何含数字 `4` 的版本，与发布脚本一致）。**禁止自行 +1 推算，禁止以本文件顶部版本号为基准**。
- **唯一写入通道**：使用 `go -C backend run ./cmd/mote-cli changelog add "<中文条目>"` 写入；脚本负责自动递增版本、同步 `version.properties` / `mygo.config.ts` / `web/package.json`、定位或创建章节并防止重复版本标题。
- **结构校验**：提交或推送前执行 `go -C backend run ./cmd/mote-cli changelog check`（校验标题唯一、严格降序、顶部版本与 `version.properties`/`mygo.config.ts`/`web/package.json` 一致、章节非空且根文件不超过 10 节）。
- **自动归档**：根目录 `CHANGELOG.md` 仅保留最新 10 个版本记录；更早版本按 `v<major>.<minor>` 自动分卷归档在 `docs/changelog/` 目录。
- **发版联动**：`go -C backend run ./cmd/mote-cli release publish-release` 在未传 `--notes` 时会自动读取目标版本章节作为 GitHub Release 与热更新说明；若当前版本已在日常开发中通过 `changelog add` 递增完成，发版时可使用 `--no-bump` 直接发布当前版本。
- 更新日志条目必须使用中文书写，推荐三段式：功能或现象一句话 / 实现或根因一句话 / 改动文件清单；禁止修改已有的历史版本标题。

## v0.1.30 (2026-12-06)
- 界面优化：升级 7 大 AI 平台图标为独立官方品牌矢量 SVG（platformIcons.tsx），并在左侧边栏主工坊区与底部工具区之间新增水平分割线，将「系统工具」固定锚定于「百宝箱」正上方且支持右键/百宝箱移除与临时选中。改动文件：web/packages/aihub/core/src/{platformIcons.tsx,platformMeta.tsx,__tests__/platformIcons.test.tsx}、web/packages/core/navigation/src/{FeatureManifest.ts,index.ts}、web/packages/feature/systools-ui/src/manifest.tsx、web/packages/app/shell/src/{ShellContracts.ts,ShellPage.tsx,ShellSpecs.ts,SideNav.tsx,SideNavItemButton.tsx,index.ts,shellStore.ts,__tests__/shellSidebar.test.ts,__tests__/SideNav.test.tsx}。

## v0.1.29 (2026-12-06)
- 交互微调：将 Trae 与 Qoder 平台页顶栏的区域渠道筛选胶囊（全部 / 国内 / 国际）从「账号 / 多开 / 守护」子页签旁移至「配置」筛选按钮右侧（搜索按钮之前），保持左侧导航精简并聚焦右侧筛选控件组。改动文件：web/packages/aihub/workbench/src/{PlatformToolbar.tsx,PlatformWorkbenchPage.tsx,__tests__/PlatformToolbar.test.tsx}、web/packages/feature/trae-ui/src/TraePage.tsx、web/packages/feature/qoder-ui/src/QoderPage.tsx。

## v0.1.28 (2026-12-06)
- 完善无界（Boundless）融合模块的完整升级与生命周期能力。实现：后端新增语义化版本比对、GitHub Releases 发行说明解析（兼容下载镜像前缀与 API 限流重定向回退）、冷启延迟静默检更、跳过指定版本、活跃任务防中断守卫（支持强制确认）、零停机下载与实时进度广播、staging 安全解压与 --smoke-verify 切换前冒烟自检、受管目录 .backup 事务切换与启动失败自动回滚/崩溃自愈，并在升级时完整保留侧栏固定（InstallID）与用户工坊开关（同时自动纳入新增工坊），启动 boundlessd 时同步透传全局下载镜像前缀；新增 boundless.checkUpdate / boundless.upgrade / boundless.skipUpdate RPC 契约；前端百宝箱单行无界卡片新增更新角标按钮、更新详情弹窗（版本对比/体积/发行说明/跳过/切换托管模式）、实时下载进度条、更多菜单「检查更新 / 导入 .zip 升级」、活跃任务强制升级二次确认及同端点版本变更自动重载。改动文件：backend/internal/feature/boundless/{types.go,semver.go,release_feed.go,installer.go,mount.go,upgrade.go,runtime.go,rpc_module.go,boundless_test.go}、backend/internal/app/background/runtime_graph.go、web/packages/feature/boundless-ui/src/{fusionBridge.ts,registrySync.tsx,BoundlessWorkshopHost.tsx,BoundlessUpgradeDialog.tsx,BoundlessToolboxSection.tsx,index.ts,generated/rpcContract.ts,__tests__/boundlessHost.test.tsx}。

## v0.1.27 (2026-12-06)
- 安全与供应链加固：将 SecretVault 主密钥文件 vault.key 真正接入 Windows DPAPI 保护并补齐 GitHub Actions 公开透明构建与 SLSA 溯源验签。实现：在 core/platform 新增 DPAPIProtect/DPAPIProtectWithEntropy/DPAPIUnprotectWithEntropy（CurrentUser + CRYPTPROTECT_UI_FORBIDDEN + 应用独立熵 + 解密缓冲清零），core/persistence 将 Windows 下的 vault.key 升级为 dpapi:v1: 密封落盘、支持存量旧版明文 Base64 vault.key 启动时自动无损升级并对损坏或跨机器密钥严格 Fail-Closed 绝不静默覆盖；在 --smoke-verify 与 windows build-exe 增设 Windows DPAPI 实测硬门禁；在 mote-cli release 流水线补齐 SHA256SUMS.txt 校验清单与 GitHub Actions 公开构建溯源块；新增 .github/workflows/ci.yml 与 .github/workflows/release.yml（托管 windows-latest 公开编译、全量门禁单测、Inno Setup 打包、Ed25519 热更新签名与 actions/attest-build-provenance SLSA 证明）并同步修正 README 与发布文档中的安全边界说明。改动文件：backend/internal/core/platform/{wincred_windows.go,wincred_other.go,wincred_windows_test.go}、backend/internal/core/persistence/{crypto.go,persistence_test.go}、backend/internal/app/background/runtime_graph.go、backend/internal/cli/{windows_tasks.go,release_tasks.go,cli_release_test.go}、.github/workflows/{ci.yml,release.yml}、README.md、docs/architecture/{updater-release-pipeline.md,adr/ADR-001-unsigned-windows-desktop.md}。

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
