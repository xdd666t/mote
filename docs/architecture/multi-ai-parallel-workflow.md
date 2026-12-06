# Mote 多 AI 并行功能模块开发协作规范

## 1. 模块所有权矩阵

每个独立业务工坊由**严格一一对应的前后端双包**构成，分配给不同 AI 并行开发时物理零重叠：

| 角色 / Scope | 独占后端包 | 独占前端包 | RPC / Trace 前缀 |
| --- | --- | --- | --- |
| `aihub` | `backend/internal/feature/aihub/` | `web/packages/aihub/*` + `web/packages/feature/{ai-overview,codex,antigravity,workbuddy,trae,qoder,kiro,cursor}-ui/` | `aihub.*` / `aihub.*` |
| `vision` | `backend/internal/feature/vision/` | `web/packages/feature/vision-ui/` | `vision.*` / `vision.*`（或 KV） |
| `doc` | `backend/internal/feature/doc/` | `web/packages/feature/doc-ui/` | `doc.*` / `doc.*` |
| `media` | `backend/internal/feature/media/` | `web/packages/feature/media-ui/` | `media.*` / `media.*` |
| `sysgeek` | `backend/internal/feature/sysgeek/` | `web/packages/feature/sysgeek-ui/` | `sys.*` / `sysgeek.*` |
| `platform` | `backend/internal/{core,app,desktophost,cli}/`、`backend/cmd/` | `web/packages/{core,app,domain,desktop-app}/`、`web/src/` | `host.*` / `trace.*` / `jobs.*` / `diagnostics.*` / `engines.*` / `settings.*` / `updater.*` / `webdav.*` |

## 2. 推荐并行开发流程（Git Worktree）

假设同时派出 3 个 AI 分别开发 `aihub`、`vision`、`doc`：

```powershell
# 为每个 AI 创建独立 worktree 与分支，物理隔离磁盘工作区
git worktree add ../mote-wt-aihub  -b feat/aihub-work
git worktree add ../mote-wt-vision -b feat/vision-work
git worktree add ../mote-wt-doc    -b feat/doc-work
```

每个 AI 在自己的 worktree 内只需遵循 4 步闭环：

1. **后端新增 RPC / Event / Trace / HTTP / CORS**：
   - 仅改 `backend/internal/feature/<id>/`（如 `rpc_module.go`、`trace_contract.go`）。
2. **定向同步前端强类型契约（不碰任何共享文件）**：
   ```powershell
   go -C backend run ./cmd/mote-cli arch gen-contracts --feature <id>
   ```
   仅更新 `web/packages/feature/<id>-ui/src/generated/rpcContract.ts` 与 `traceKeys.ts`。
3. **前端开发页面、子工具、命令面板项、拖拽规则、样式与单测**：
   - 仅改 `web/packages/feature/<id>-ui/`（路由/图标/命令/拖拽/暂存箱/嗅探规则全在 `src/manifest.tsx`，样式在包内 `*.css`，DTO 在包内 `types.ts`）。
4. **交付前执行单模块隔离验收（含物理越界拦截）**：
   ```powershell
   go -C backend run ./cmd/mote-cli arch test-feature <id>
   # 若需连同当前分支相对 main 的全部历史提交一起做越界审查：
   go -C backend run ./cmd/mote-cli arch check --scope <id> --base main
   ```

## 3. 新增全新业务工坊（Onboarding Checklist）

仅在**首次引入一个全新的顶层工坊 `<new>`** 时，由 `platform` 角色完成 3 行一次性挂接，之后该工坊即可完全独立交付给专属 AI 自治迭代：

1. 后端：创建 `backend/internal/feature/<new>/`（含 `Contract()` 与 `RegisterRPC()`），在 `backend/internal/app/background/feature_contracts.go` 与 `runtime_graph.go` 各追加 1 行注册。
2. 前端：创建 `web/packages/feature/<new>-ui/`（含 `package.json`、`tsconfig.json`、`src/manifest.tsx`、`src/index.ts`），在 `web/packages/desktop-app/src/featureRegistry.ts`、`web/tsconfig.json`、`web/vite.config.ts` 追加注册。
3. 运行 `go -C backend run ./cmd/mote-cli arch gen-contracts && go -C backend run ./cmd/mote-cli arch check` 确认零漂移。

## 4. AIHub 内部多 AI 细粒度并行子作用域（`--scope aihub:<subscope>`）

当多个 AI 需要同时协作迭代 `aihub` 内部不同子系统或不同平台驱动时，可使用子作用域物理隔离文件权限（详见 [backend/internal/feature/aihub/ARCHITECTURE.md](../../backend/internal/feature/aihub/ARCHITECTURE.md) 与 [web/packages/aihub/ARCHITECTURE.md](../../web/packages/aihub/ARCHITECTURE.md)）：

| Subscope | 独占后端路径 | 独占前端路径 |
| --- | --- | --- |
| `aihub:core` | `aihub/{model,hostenv,store,oauth}/` | `web/packages/aihub/core/` |
| `aihub:usage` | `aihub/usage/` | `web/packages/aihub/usage/` |
| `aihub:instances` | `aihub/instances/` | `web/packages/aihub/instances/` |
| `aihub:proxy` | `aihub/{proxy,fingerprint}/` | `web/packages/aihub/instances/` |
| `aihub:automation` | `aihub/automation/` | `web/packages/aihub/automation/` |
| `aihub:transfer` | `aihub/transfer/` | `web/packages/aihub/transfer/` |
| `aihub:tray` | `aihub/tray/` | — |
| `aihub:provider-<id>` | `aihub/providers/<id>/` | `web/packages/feature/<id>-ui/` |
| `aihub:facade` | `aihub/*.go`（仅根目录） | `web/packages/aihub/workbench/` + `web/packages/feature/ai-overview-ui/` |

验证命令示例：
```powershell
go -C backend run ./cmd/mote-cli arch check --scope aihub:provider-codex
go -C backend run ./cmd/mote-cli arch check --scope aihub:usage
```
