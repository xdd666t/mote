# Changelog Archive (v0.1)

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
