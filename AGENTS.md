# Mote — 本地高权限全能硬核工具箱协作规范

## 架构分层（单向 DAG，由 `mote-cli arch check` 自动阻断）
- Go 后端：`core/*` ← `feature/*` ← `app/{desktopipc, background}` ← `desktophost`
  - `core/` 严禁反向依赖 `feature/`、`app/`、`desktophost/`、`mygo`，且 `core/persistence` 严禁硬编码业务工坊轨迹键；
  - `feature/<id>/` 严禁引入 `github.com/egoist/mygo`、`desktophost`、`internal/app/*`，严禁横向互引，严禁绕过 `core/process` 直接调用 `os/exec`，单文件硬上限 `<= 600` 行；
  - 各自治业务工坊（`aihub` / `systools` / `boundless`）在自身包内自声明 `Contract()`（RPC 契约、SSE 事件、OperationTrace 命名空间、自定义 CORS 头）与 `RegisterRPC()`；原非 AI 重型工坊（`vision` / `doc` / `media` / `sysgeek` / `engines`）已拆出至独立无界仓库（Boundless），由 `boundless` 宿主模块运行期动态挂载与卸载；
  - `aihub` 内部进一步执行子包单向 DAG（详见 [backend/internal/feature/aihub/ARCHITECTURE.md](./backend/internal/feature/aihub/ARCHITECTURE.md) 与 [web/packages/aihub/ARCHITECTURE.md](./web/packages/aihub/ARCHITECTURE.md)）：后端 `model ← hostenv ← store ← {oauth, proxy, fingerprint, usage, providers} ← providers/<id> ← providers/registry ← {instances, transfer, automation, tray} ← aihub` 根门面，7 平台驱动严禁横向互引；前端 `web/packages/aihub/{core,usage,instances,automation,transfer} ← web/packages/aihub/workbench ← web/packages/feature/{ai-overview,codex,antigravity,workbuddy,trae,qoder,kiro,cursor}-ui`（一侧边栏 Tab 一独立 Feature 包，严禁横向互引，非 AI 体系模块严禁直连 `@mote/aihub-*`）；
  - `app/desktopipc/` 严禁导入 `feature/*` 或 `desktophost`；`app/background/` 严禁导入 `desktophost` 或 `mygo`；
  - `desktophost/` 为唯一 `mygo` 桌面壳入口，负责窗口卸载/唤醒、托盘与系统原生桥接，严禁直接导入 `feature/*`（托盘贡献与自动更新统一经 `core/contract` 倒置接口交互）。
- Web 前端：`core/*` ← `app/desktop-ipc` ← `domain` ← (`app/shell`, `feature/*-ui`) ← `desktop-app`
  - `core/*` 严禁向上依赖 `app/*`、`domain`、`feature/*-ui`、`desktop-app`；
  - `domain/` 严禁含 `.tsx`，严禁引入 `react` / `react-dom` / `fe-smart-dialog` / `sonner` / `@radix-ui/*` / `@tanstack/react-query`（允许无头 `zustand/vanilla`），严禁向上依赖，且严禁堆放单工坊私有 DTO；
  - 浮层与提示原语统一由 `@mote/core-design-system` 封装暴露（基于 Radix Primitives + `sonner` + `cva` + `tailwind-merge`），严禁全仓引入 `fe-smart-dialog`，严禁在 `@mote/core-design-system` 之外直接导入 `@radix-ui/*` 或 `sonner`；
  - `app/shell` 严禁直接依赖 `feature/*-ui` 或 `desktop-app`，所有导航、图标、命令面板、拖拽投放与文件暂存箱路由均通过 `@mote/core-navigation` 的声明式 `FeatureManifest` 聚合；
  - `feature/*-ui` 仅经各自 `index.ts` 暴露，严禁跨 `feature/*-ui` 直接导入，严禁反向依赖 `@mote/app-shell` / `@mote/desktop-app`，严禁深层穿透 `@mote/<pkg>/...` 或相对路径 `../` 越狱跨包，严禁私调其他业务工坊的 RPC/事件；
  - Web 非测试单文件执行 **800 行硬上限 + `.arch-line-baseline.json` 存量只减不增（`delta <= 0`）真棘轮**；
  - 状态与数据获取遵循混合分层：Go 后端推送快照与客户端交互态统一由 `@mote/core-foundation` 的 Zustand Vanilla Store（`createStore` + `useScopedStore` + `createScopedStoreContext`）闭环管理（禁止全局可变单例与 props 透传 `vm`/`viewModel`）；按需拉取/轮询/远端网络读查询经 `@mote/app-desktop-ipc` 的 `useRpcQuery` / `useAvailabilityQuery`（TanStack Query v5）缓存并由后端事件驱动失效。

## 多 AI 并行开发铁律（详见 [multi-ai-parallel-workflow.md](./docs/architecture/multi-ai-parallel-workflow.md)）
1. **一 AI 一工坊 + 独立 Git Worktree**：每个并行 AI 认领唯一工坊 ID（`aihub` / `systools` / `boundless`），在独立分支/worktree 开发，只允许编辑 `backend/internal/feature/<id>/` 与 `web/packages/feature/<id>-ui/`（`aihub` 支持细粒度子作用域 `--scope aihub:<subscope>`，覆盖 `core` / `usage` / `instances` / `proxy` / `automation` / `transfer` / `tray` / `facade` / `provider-<id>`）。
2. **定向生成契约（零共享冲突）**：新增/修改本工坊 RPC、事件或 OperationTrace 键后，执行 `go -C backend run ./cmd/mote-cli arch gen-contracts --feature <id>`，仅更新本工坊 `src/generated/` 文件，绝不触碰共享文件。
3. **强制作用域越界门禁**：交付前必须运行 `go -C backend run ./cmd/mote-cli arch test-feature <id>`（自动执行本模块 Go 竞态单测 + 前端单包单测 + `arch check --scope <id>` 越界阻断）。
4. **底座/壳层变更走独立 Platform 通道**：业务 AI 若发现确实需要修改 `core/*`、`app/*`、`desktophost/*` 或根配置，必须暂停当前任务并单独走 `--scope platform` 变更合入，严禁在业务分支夹带底座改动。

## 版本与 CHANGELOG 交付闭环
1. **`version.properties` 为版本唯一真相源**：严禁手工修改 `version.properties` / `mygo.config.ts` / `web/package.json` 版本号，严禁手算下一版本或手工新建 `CHANGELOG.md` 版本章节。
2. **日常改动必记闭环**：每次完成实质性功能新增、缺陷修复、重构或配置变更交付前（常规单分支开发），**必须**按序执行：
   - `go -C backend run ./cmd/mote-cli changelog next-version`：获取目标版本号（自动跳过含数字 `4` 的版本）；
   - `go -C backend run ./cmd/mote-cli changelog add "<中文条目>"`：自动递增版本、同步更新 `version.properties` / `mygo.config.ts` / `web/package.json`、写入 `CHANGELOG.md` 并在超过 10 个版本章节时归档旧版本至 `docs/changelog/`；条目须用中文书写，推荐包含「功能或现象 / 实现或根因 / 改动文件清单」；
   - `go -C backend run ./cmd/mote-cli changelog check`：校验顶部版本一致、标题唯一、降序排列、章节非空、副版本文件同步及 10 节上限。
3. **多 AI 并行例外**：处于独立工坊 worktree（`--scope <id>`）开发时，因根共享文件受越界门禁拦截，分支内不触碰 `CHANGELOG.md`，统一在合入 `main` 时补录。
4. **完成条件**：仅当目标行为、回归测试、适用门禁与 `CHANGELOG` 校验全部真实通过后，才可宣布任务完成。

## 验证命令
```powershell
# 单模块快速隔离闭环（推荐多 AI 并行日常使用）
go -C backend run ./cmd/mote-cli arch gen-contracts --feature <id>
go -C backend run ./cmd/mote-cli arch test-feature <id>

# 全仓集成与发版验证
go -C backend run ./cmd/mote-cli arch gen-contracts
go -C backend run ./cmd/mote-cli arch check
go -C backend run ./cmd/mote-cli changelog check
go -C backend test -race -count=1 ./...
pnpm --dir web typecheck
pnpm --dir web test
pnpm --dir web build
go -C backend run ./cmd/mote-cli windows build-exe
```
