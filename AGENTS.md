# Mote — 本地高权限全能硬核工具箱协作规范

## 架构分层（单向 DAG，由 `mote-cli arch check` 自动阻断）
- Go 后端：`core/*` ← `feature/*` ← `app/{desktopipc, background}` ← `desktophost`
  - `core/` 严禁反向依赖 `feature/`、`app/`、`desktophost/`、`mygo`，且 `core/persistence` 严禁硬编码业务工坊轨迹键；
  - `feature/<id>/` 严禁引入 `github.com/egoist/mygo`、`desktophost`、`internal/app/*`，严禁横向互引，严禁绕过 `core/process` 直接调用 `os/exec`，单文件硬上限 `<= 600` 行；
  - 各自治业务工坊（`aihub` / `vision` / `doc` / `media` / `sysgeek`）在自身包内自声明 `Contract()`（RPC 契约、SSE 事件、OperationTrace 命名空间、自定义 CORS 头）与 `RegisterRPC()`；
  - `app/desktopipc/` 严禁导入 `feature/*` 或 `desktophost`；`app/background/` 严禁导入 `desktophost` 或 `mygo`；
  - `desktophost/` 为唯一 `mygo` 桌面壳入口，负责窗口卸载/唤醒、托盘与系统原生桥接，严禁直接导入 `feature/*`（托盘贡献与自动更新统一经 `core/contract` 倒置接口交互）。
- Web 前端：`core/*` ← `app/desktop-ipc` ← `domain` ← (`app/shell`, `feature/*-ui`) ← `desktop-app`
  - `core/*` 严禁向上依赖 `app/*`、`domain`、`feature/*-ui`、`desktop-app`；
  - `domain/` 严禁含 `.tsx`，严禁引入 `react` / `react-dom` / `fe-smart-dialog`，严禁向上依赖，且严禁堆放单工坊私有 DTO；
  - `app/shell` 严禁直接依赖 `feature/*-ui` 或 `desktop-app`，所有导航、图标、命令面板、拖拽投放与文件暂存箱路由均通过 `@mote/core-navigation` 的声明式 `FeatureManifest` 聚合；
  - `feature/*-ui` 仅经各自 `index.ts` 暴露，严禁跨 `feature/*-ui` 直接导入，严禁反向依赖 `@mote/app-shell` / `@mote/desktop-app`，严禁深层穿透 `@mote/<pkg>/...` 或相对路径 `../` 越狱跨包，严禁私调其他业务工坊的 RPC/事件；
  - Web 非测试单文件执行 **800 行硬上限 + `.arch-line-baseline.json` 存量只减不增（`delta <= 0`）真棘轮**；
  - Page / Dialog / Section 禁止通过 props 透传 `vm` / `viewModel`，统一经 `useAppEnvironment()` 与 `useScopedViewModel` 闭环管理。

## 多 AI 并行开发铁律（详见 [multi-ai-parallel-workflow.md](./docs/architecture/multi-ai-parallel-workflow.md)）
1. **一 AI 一工坊 + 独立 Git Worktree**：每个并行 AI 认领唯一工坊 ID（`aihub` / `vision` / `doc` / `media` / `sysgeek`），在独立分支/worktree 开发，只允许编辑 `backend/internal/feature/<id>/` 与 `web/packages/feature/<id>-ui/`。
2. **定向生成契约（零共享冲突）**：新增/修改本工坊 RPC、事件或 OperationTrace 键后，执行 `go -C backend run ./cmd/mote-cli arch gen-contracts --feature <id>`，仅更新本工坊 `src/generated/` 文件，绝不触碰共享文件。
3. **强制作用域越界门禁**：交付前必须运行 `go -C backend run ./cmd/mote-cli arch test-feature <id>`（自动执行本模块 Go 竞态单测 + 前端单包单测 + `arch check --scope <id>` 越界阻断）。
4. **底座/壳层变更走独立 Platform 通道**：业务 AI 若发现确实需要修改 `core/*`、`app/*`、`desktophost/*` 或根配置，必须暂停当前任务并单独走 `--scope platform` 变更合入，严禁在业务分支夹带底座改动。

## 验证命令
```powershell
# 单模块快速隔离闭环（推荐多 AI 并行日常使用）
go -C backend run ./cmd/mote-cli arch gen-contracts --feature <id>
go -C backend run ./cmd/mote-cli arch test-feature <id>

# 全仓集成与发版验证
go -C backend run ./cmd/mote-cli arch gen-contracts
go -C backend run ./cmd/mote-cli arch check
go -C backend test -race -count=1 ./...
pnpm --dir web typecheck
pnpm --dir web test
pnpm --dir web build
go -C backend run ./cmd/mote-cli windows build-exe
```
