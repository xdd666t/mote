# AI 平台体系前端 Workspace 子包架构速查表

> 本文档面向 AI 协作者与维护者：前端 AI 体系已彻底按**侧边栏 Tab** 拆分为 **6 个共享领域底座包（`web/packages/aihub/*`）+ 8 个一等独立侧边栏 Tab 功能包（`web/packages/feature/*-ui`）**，全部边界由 `tsc -b`（Project References）与 `mote-cli arch check` 自动硬门禁拦截。

## 1. 严格单向分层 DAG

```text
@mote/aihub-core (web/packages/aihub/core)
  ├─ src/generated/{rpcContract.ts, traceKeys.ts}  ← 由 mote-cli arch gen-contracts --feature aihub 自动生成
  ├─ src/types/{settings,accounts,platforms,instances,transfer,usage,index}.ts
  ├─ src/store/* (共享 AIHubStore Slices + 按平台独立的 platformSubTabs)
  └─ pinnedPlatforms (与主壳 shell.pinned_routes 单一真相源同步) / platformMeta / quotaEffective / accountFilters / TagSelector / ProgressBanner
        ↑
        ├── @mote/aihub-usage       (用量看板、图表、独立窗口 PlatformUsageWindowApp、PlatformUsageStrip)
        ├── @mote/aihub-instances   (多开面板、实例编辑器、代理池、指纹库、启动选项弹窗)
        ├── @mote/aihub-automation  (自动守护、定时唤醒、智能刷新策略对话框)
        └── @mote/aihub-transfer    (导入向导、备份导出、回收站、切号历史)
                  ↑
@mote/aihub-workbench (web/packages/aihub/workbench)
  ├─ AIHubRuntimeProvider / AIHubStoreBoundary (唯一根共享 Store + 唯一弹窗宿主 + 唯一前台顺手刷新)
  ├─ PlatformToolbar (最左侧固定 [账号 | 多开 | 守护] 子页签 + 平台扩展槽)
  ├─ PlatformWorkbenchPage / usePlatformWorkbench (单平台通用骨架，零跨平台分支)
  ├─ SortableAccountGrid / CompactAccountGrid / CompactAccountTable / AccountCardHeader & Footer
  └─ platformDetailRegistry (声明式平台详情体注册表) & 共享弹窗群
                  ↑
8 个平级独立侧边栏 Tab Feature 包（严禁横向互引）：
  ├─ @mote/feature-ai-overview-ui  (AI 总览 + AIHubRuntimeProvider 根出口 + taskbar-popover + platform-usage)
  ├─ @mote/feature-codex-ui        (Codex Tab：卡片 + 详情体 + 适配器 + Manifest)
  ├─ @mote/feature-antigravity-ui  (Antigravity Tab：卡片 + agy CLI 安装悬浮卡 + 详情体 + Manifest)
  ├─ @mote/feature-workbuddy-ui    (WorkBuddy Tab：卡片 + 全签顶栏扩展 + 详情体 + Manifest)
  ├─ @mote/feature-trae-ui         (Trae Tab：卡片 + 区域筛选 + CN 全签 + 详情体 + Manifest)
  ├─ @mote/feature-qoder-ui        (Qoder Tab：卡片 + 渠道筛选 + CN 全签 + 详情体 + Manifest)
  ├─ @mote/feature-kiro-ui         (Kiro Tab：卡片 + Credits 账本入口 + 详情体 + Manifest)
  └─ @mote/feature-cursor-ui       (Cursor Tab：卡片 + 计费钱包详情体 + Manifest)
```

## 2. 边界与防环约束

- **零反向依赖**：`web/packages/aihub/*` 严禁导入 `@mote/feature-*`、`@mote/app-shell` 或 `@mote/desktop-app`。
- **零横向耦合**：8 个 AI 侧边栏 Feature 包之间严禁互引；公共能力统一收口至 `@mote/aihub-core` 或 `@mote/aihub-workbench`。
- **任务栏浮窗与侧边栏单一真相源**：主窗侧边栏与任务栏快捷切号浮窗共享 `shell.pinned_routes` 排序与固定清单，通过 `trace.updated` SSE 实时双向同步。
- **单文件硬上限**：全仓前端非测试文件严格 `<= 800` 行。

## 3. 新增第 8 平台前端 3 步清单

1. 在 `web/packages/aihub/core/src/types/platforms.ts` 与 `platformMeta.tsx` 补充新平台类型与几何图标元信息，运行 `go -C backend run ./cmd/mote-cli arch gen-contracts --feature aihub`。
2. 新建独立侧边栏 Tab 包 `web/packages/feature/<new>-ui/`（包含 `<New>AccountCard.tsx`、`<New>DetailBody.tsx`、`<New>Page.tsx`、`manifest.tsx`、`index.ts` 与 `__tests__/`）。
3. 在 `web/packages/desktop-app/src/featureRegistry.ts`、`web/vite.config.ts`、`web/tsconfig.json` 及 `backend/internal/cli/arch_web_check.go` 注册新包，运行 `pnpm --dir web install`、`pnpm --dir web typecheck`、`pnpm --dir web test` 与 `go -C backend run ./cmd/mote-cli arch check`。
