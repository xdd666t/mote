# AIHub 后端子包架构速查表

> 本文档面向 AI 协作者与维护者：修改任何 AIHub 后端功能前，先定位对应子包，只加载该子包上下文，绝不破坏单向 DAG（由 `go -C backend run ./cmd/mote-cli arch check` 自动硬阻断）。

## 1. 严格单向分层 DAG

```text
model (纯零凭据 DTO / 持久化 Schema / 刷新策略常量)
  ↑
hostenv (宿主机目录、AES-256-GCM 凭据库、ClientLauncher、单飞与风控状态)
  ↑
store (唯一状态持有者 Repository、hub_state_v4 读写锁与落盘、账号/分组/标签 CRUD、摘要聚合)
  ↑
┌────────────┬──────────────┬─────────────────┬──────────────┬────────────┐
│   oauth    │    proxy     │   fingerprint   │    usage     │ providers  │
│ (OAuth会话 │ (代理池/桥接 │ (设备指纹库/    │ (用量扫描/   │ (Driver接口 │
│  与发现)   │  与传输解析) │  VSCode注入)    │  定价/看板)  │  与共享工具)│
└────────────┴──────────────┴─────────────────┴──────────────┴────────────┘
                                                                   ↑
                                                      providers/{codex,antigravity,
                                                       workbuddy,trae,qoder,kiro,cursor}
                                                        (7 平台自治驱动，严禁横向互引)
                                                                   ↑
                                                          providers/registry
                                                        (唯一横向聚合 7 平台装配点)
                                                                   ↑
                   ┌──────────────┬──────────────┬─────────────────┴──────────────┐
                   │  instances   │   transfer   │   automation   │     tray      │
                   │ (多开生命周期 │ (导入导出/   │ (自动切号/     │ (托盘菜单与    │
                   │  与预检)     │  备份/回收站)│  唤醒/安全回滚)│  任务栏挂件)   │
                   └──────────────┴──────────────┴────────────────┴───────────────┘
                                                   ↑
                         aihub 根门面 (Runtime 装配 + RPC 契约/路由 + 薄 Facade)
```

## 2. AI 修改速查表（按需求定位目录）

| 需求类型 | 独占目录 | 子作用域门禁 `--scope` |
| --- | --- | --- |
| 持久化 Schema / DTO / 默认策略 | `backend/internal/feature/aihub/model/` | `aihub:core` |
| 账号/分组/标签/设置读写与迁移 | `backend/internal/feature/aihub/store/` | `aihub:core` |
| OAuth 会话生命周期 / 客户端发现 | `backend/internal/feature/aihub/oauth/` | `aihub:core` |
| 代理池 / 本地透明代理桥接 | `backend/internal/feature/aihub/proxy/` | `aihub:proxy` |
| 设备指纹库 / 编辑器安全同步 | `backend/internal/feature/aihub/fingerprint/` | `aihub:proxy` |
| 全平台用量扫描 / 校准 / 定价 | `backend/internal/feature/aihub/usage/` | `aihub:usage` |
| 多开实例启停 / 预检 / 克隆重置 | `backend/internal/feature/aihub/instances/` | `aihub:instances` |
| 导入向导 / 备份 / 回收站 / WebDAV 同步 | `backend/internal/feature/aihub/transfer/` | `aihub:transfer` |
| 定时刷新 / 自动切号 / 定时唤醒 / 快照回滚 | `backend/internal/feature/aihub/automation/` | `aihub:automation` |
| 系统托盘贡献 / 任务栏配额小窗 | `backend/internal/feature/aihub/tray/` | `aihub:tray` |
| 单平台认证、配额、切号、签到、多开准备 | `backend/internal/feature/aihub/providers/<id>/` | `aihub:provider-<id>` |
| 根装配 / RPC 契约注册 / 跨子系统桥接 | `backend/internal/feature/aihub/*.go` | `aihub:facade` |

## 3. 新增第 8 平台后端 4 步清单（零触碰 Mote 底座）

1. 在 `model/` 中追加新平台 ID、账号与配额 DTO 及 `PersistedHubStateV4` 字段。
2. 新建 `providers/<new>/` 包实现 `providers.PlatformDriver`（含 `PrepareInstanceDir` / `ReconcileInstanceWriteback` 及独立单测 `<new>_test.go`），严禁导入其他 `providers/<other>`。
3. 在 `providers/registry/registry.go` 注册新驱动，并在 `store/`、`transfer/`、`tray/`、`usage/` 按需补齐映射。
4. 运行 `go -C backend run ./cmd/mote-cli arch gen-contracts --feature aihub` 与 `go -C backend run ./cmd/mote-cli arch check`，随后跑 `go -C backend test -race -count=1 ./internal/feature/aihub/...`。

## 4. 关键红线

- **零横向耦合**：`providers/<A>` 严禁导入 `providers/<B>`；公共逻辑一律上提至 `providers/helpers.go`、`store/` 或 `model/`。
- **零明文泄漏**：`HubSnapshot` 与前端 RPC 响应绝不暴露明文 Token / Key，所有凭据经 `hostenv.Env.SealSecret`（AES-256-GCM）落库。
- **单文件硬上限**：所有非测试 `.go` 文件严格 `<= 600` 行。
