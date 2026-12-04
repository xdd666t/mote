# Mote — 本地高权限全能硬核工具箱协作规范

## 架构分层（单向 DAG，由 `mote-cli arch check` 自动阻断）
- Go 后端：`core/*` ← `feature/*` ← `app/{desktopipc, background}` + `desktophost`
  - `core/` 严禁反向依赖 `feature/`、`app/`、`desktophost/`；
  - `feature/` 严禁引入 `github.com/egoist/mygo`，严禁横向互引，严禁绕过 `core/process` 直接调用 `exec.Command`；
  - `desktophost/` 为唯一 `mygo` 桌面壳入口，负责窗口卸载/唤醒、托盘与系统原生桥接。
- Web 前端：`core/*` ← `app/desktop-ipc` ← `domain` ← (`app/shell`, `feature/*-ui`) ← `desktop-app`
  - `domain/` 严禁引入 `react` / `react-dom` / `fe-smart-dialog`；
  - `feature/*-ui` 仅经各自 `index.ts` 暴露，严禁跨 `feature/*-ui` 直接导入；
  - Page / Dialog / Section 禁止通过 props 透传 `vm` / `viewModel`，统一经 `useAppEnvironment()` 与 `useScopedViewModel` 闭环管理。

## 验证命令
```powershell
go -C backend run ./cmd/mote-cli arch gen-rpc
go -C backend run ./cmd/mote-cli arch check
go -C backend test -race -count=1 ./...
pnpm --dir web typecheck
pnpm --dir web test
pnpm --dir web build
go -C backend run ./cmd/mote-cli windows build-exe
```
