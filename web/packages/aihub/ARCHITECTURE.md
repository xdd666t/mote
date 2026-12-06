# AIHub 前端 Workspace 子包架构速查表

> 本文档面向 AI 协作者与维护者：前端 AIHub 已按领域拆分为 6 个严格单向 DAG 的 pnpm Workspace 子包 + 1 个薄壳层 `@mote/feature-aihub-ui`，全部边界由 `tsc -b`（Project References）与 `mote-cli arch check` 自动硬门禁拦截。

## 1. 严格单向分层 DAG

```text
@mote/aihub-core (web/packages/aihub/core)
  ├─ src/generated/{rpcContract.ts, traceKeys.ts}  ← 由 mote-cli arch gen-contracts --feature aihub 自动生成
  ├─ src/types/{settings,accounts,platforms,instances,transfer,usage,index}.ts
  ├─ src/store/* (Zustand Vanilla Slices + AIHubStoreContext)
  └─ platformMeta / quotaEffective / accountFilters / accountRecommendations / TagSelector / ProgressBanner
        ↑
        ├── @mote/aihub-usage       (用量看板、图表、独立窗口 PlatformUsageWindowApp、事件/定价页签)
        ├── @mote/aihub-instances   (多开面板、实例编辑器、代理池、指纹库、启动选项弹窗)
        ├── @mote/aihub-automation  (自动守护、定时唤醒、智能刷新策略对话框)
        ├── @mote/aihub-transfer    (导入向导、备份导出、回收站、切号历史)
        └── @mote/aihub-platforms   (依赖 core + usage；7 平台卡片目录 src/<id>/ + registry.ts + AccountGridSection)
                  ↑
@mote/feature-aihub-ui (web/packages/feature/aihub-ui)
  └─ 瘦身壳层：manifest.tsx (注入 PlatformUsageWindowApp 设置插槽)、AIHubPage.tsx、工具栏、总览、弹窗宿主与任务栏浮窗
```

## 2. 边界与防环约束

- **零反向依赖**：`web/packages/aihub/*` 严禁导入 `@mote/feature-*`、`@mote/app-shell` 或 `@mote/desktop-app`。
- **独立窗口槽位解耦**：`PlatformUsageWindowApp` 位于 `@mote/aihub-usage`，不直接导入 `AIHubSettingsDialog`，由 `@mote/feature-aihub-ui/src/manifest.tsx` 通过 `renderSettingsDialog` prop 注入。
- **零深层穿透与零幽灵依赖**：跨包只能从包根 `@mote/aihub-<pkg>` 导入，禁止 `@mote/aihub-<pkg>/src/...`；每个子包必须在 `package.json` 显式声明依赖并在 `tsconfig.json` 配置 `references`。
- **单文件硬上限**：全仓前端非测试文件严格 `<= 800` 行（`.arch-line-baseline.json` 存量白名单已清零）。

## 3. 新增第 8 平台前端 4 步清单

1. 在 `web/packages/aihub/core/src/types/platforms.ts` 与 `platformMeta.tsx` 补充新平台类型与图标元信息，运行 `go -C backend run ./cmd/mote-cli arch gen-contracts --feature aihub` 同步 RPC/Trace 契约。
2. 新建 `web/packages/aihub/platforms/src/<new>/<New>AccountCard.tsx`，并在 `web/packages/aihub/platforms/src/registry.ts` 注册 `PlatformUIPlugin`、`index.ts` 导出。
3. 在 `AccountGridSection.tsx` 与 `PlatformDetailSections.tsx` 接入渲染分支，并补充对应单测。
4. 运行 `pnpm --dir web typecheck`、`pnpm --dir web test` 与 `go -C backend run ./cmd/mote-cli arch check`。
