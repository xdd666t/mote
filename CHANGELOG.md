# CHANGELOG

本文件记录 Mote 变更与发布说明，遵循以下规则：
- 日常开发中的实质性仓库改动，交付前都必须同步登记到“下一个补丁版本”章节（多 AI 并行 `--scope <id>` 隔离分支在合入 `main` 时统一登记）。
- **版本号唯一取值方式**：执行 `go -C backend run ./cmd/mote-cli changelog next-version` 获取目标版本号（算法 = `version.properties` 的 `version` 递增并跳过任何含数字 `4` 的版本，与发布脚本一致）。**禁止自行 +1 推算，禁止以本文件顶部版本号为基准**。
- **唯一写入通道**：使用 `go -C backend run ./cmd/mote-cli changelog add "<中文条目>"` 写入；脚本负责自动递增版本、同步 `version.properties` / `mygo.config.ts` / `web/package.json`、定位或创建章节并防止重复版本标题。
- **结构校验**：提交或推送前执行 `go -C backend run ./cmd/mote-cli changelog check`（校验标题唯一、严格降序、顶部版本与 `version.properties`/`mygo.config.ts`/`web/package.json` 一致、章节非空且根文件不超过 10 节）。
- **自动归档**：根目录 `CHANGELOG.md` 仅保留最新 10 个版本记录；更早版本按 `v<major>.<minor>` 自动分卷归档在 `docs/changelog/` 目录。
- **发版联动**：`go -C backend run ./cmd/mote-cli release publish-release` 在未传 `--notes` 时会自动读取目标版本章节作为 GitHub Release 与热更新说明；若当前版本已在日常开发中通过 `changelog add` 递增完成，发版时可使用 `--no-bump` 直接发布当前版本。
- 更新日志条目必须使用中文书写，推荐三段式：功能或现象一句话 / 实现或根因一句话 / 改动文件清单；禁止修改已有的历史版本标题。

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
