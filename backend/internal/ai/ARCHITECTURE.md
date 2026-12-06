# Backend AI Microkernel (`backend/internal/ai`)

## 核心设计原则：微内核 SPI + 严格开闭原则（OCP）

本目录是**零平台硬编码**的 AI 账号管理微内核，受 `mote-cli arch check` 的 Go AST 零平台泄露门禁物理约束：严禁出现任何具体 AI 平台名称或平台特判分支。

## 子包单向 DAG

```text
spi
 └─► hostenv
      └─► store  (16 张规范化 ai_* SQLite 表，凭据 AES-256-GCM 封装，零旧表兼容包袱)
           ├─► oauth
           ├─► proxy
           ├─► fingerprint
           ├─► usage
           ├─► instances   (依赖 proxy, fingerprint)
           ├─► transfer    (mote.ai.bundle.v2 加密导入导出、本地备份与 WebDAV 同步)
           ├─► tray        (托盘菜单与任务栏浮窗贡献)
           ├─► automation  (定时刷新、自动切号、错峰签到、唤醒调度；依赖 usage)
           └─► runtime     (组合所有通用服务，注册 ai.* 公共 RPC + 各插件专属 RPC)
```

## 可选能力 SPI（`internal/ai/spi`）

每个独立 AI 平台包位于 `backend/internal/feature/<id>/`，必须实现核心 `spi.PlatformPlugin`，并按需实现以下可选接口：

- `spi.OAuthCapable`：浏览器 OAuth / Device Flow 登录
- `spi.CheckinCapable`：每日签到与状态查询
- `spi.MultiInstanceCapable`：隔离 UserDataDir 多开实例启动
- `spi.UsageCapable`：本地/云端用量扫描与明细统计
- `spi.WakeupCapable`：定时保活唤醒
- `spi.AutoGuardCapable`：低额告警与自动接棒策略评估
- `spi.LiveProjectionCapable`：基于本地用量的实时配额估算
- `spi.ExtraRPCCapable`：挂载 `<platform>.*` 专属 RPC 与独立前端类型契约生成

## 如何新增第 8 个 AI 平台（0 改动共享核心）

1. 新建 `backend/internal/feature/<id>/` 实现 `spi.PlatformPlugin` 及所需可选能力接口。
2. 在唯一组合根 `backend/internal/app/background/feature_contracts.go` 的 `defaultAIPlugins()` 中追加 1 行实例化。
3. 运行 `go -C backend run ./cmd/mote-cli arch gen-contracts --feature <id>` 与 `arch test-feature <id>`。
