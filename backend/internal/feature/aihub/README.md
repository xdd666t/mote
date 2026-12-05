# AI 额度看板与三平台切号模块 (`aihub`) 开发注意事项

本目录负责 Codex、Antigravity 与国内版 WorkBuddy 的本地账号管理、配额刷新、安全切号及加密备份恢复。由于本模块直接涉及本机客户端登录态与 OAuth 凭据，任何开发、测试或重构都必须严格遵守以下红线：

## 1. 严禁测试或冒烟脚本污染本机真实凭据与宿主目录

- **系统凭据必须经可注入抽象访问**：本包内严禁直接调用全局 `platform.ReadGenericCredential` / `WriteGenericCredential` / `DeleteGenericCredential`，必须统一走 `Runtime` 上的 `r.readWinCred` / `r.writeWinCred` / `r.deleteWinCred`（底层经 `genericCredentialStore` 抽象，生产使用 `osCredentialStore`，隔离环境使用 `memoryCredentialStore`）。
  - 历史事故教训：单测曾直接调用 `platform.WriteGenericCredential("gemini:antigravity", ...)`，每次执行 `go test ./...` 都会用测试假 Token 覆盖开发者真实 Windows 凭据管理器中的 `gemini:antigravity`，导致本机 Antigravity 立即 `invalid_grant` 并被强行退出登录。
- **测试运行时必须完全隔离宿主环境变量**：单测统一使用 `NewRuntimeWithHome`（已内置 `isolatedHost = true`、内存凭据库，且 `appDataDir` / `localAppDir` / `codexHomeDir` 全部从隔离 `homeDir` 派生），绝不读取宿主 `APPDATA`、`LOCALAPPDATA`、`CODEX_HOME`、`PROGRAMFILES` 或探测真实宿主进程。
- **打包冒烟必须使用临时数据目录**：`mote-cli windows build-exe` 执行 `Mote.exe --smoke-verify` 时必须传入临时 `--data-dir` 并在退出后清理，严禁挂载本机真实 `%LOCALAPPDATA%\Mote`。

## 2. 源码与 Git 历史严禁硬编码 OAuth 密钥或真实凭据

- Antigravity 与 Codex 的 OAuth 客户端参数绝不可明文写死在 Go/TS 源码或提交历史中，统一在运行期按以下优先级从外部来源读取：
  1. 环境变量：`MOTE_ANTIGRAVITY_OAUTH_CLIENT_ID`、`MOTE_ANTIGRAVITY_OAUTH_CLIENT_SECRET`、`MOTE_CODEX_OAUTH_CLIENT_ID`；
  2. 本地数据目录外部配置文件：`<DataDir>/oauth_clients.json`（不入仓）；
  3. 本机已安装官方客户端只读自动发现（Antigravity 的 `resources/app.asar` + `language_server`，Codex 的 `id_token` `aud` 声明或本机 `codex.exe`），发现并配对验证后经 `SecretVault` 密文缓存于 SQLite（按源文件大小/修改时间指纹失效）。
- 单测仅允许在内存字段（如 `rt.agOAuthClientID`）或隔离临时目录的模拟外部文件中注入明显无害的占位值，且必须覆盖「无环境变量、无外部文件且无本机客户端时明确报错、不回退硬编码值」的回归断言。

## 3. 全链路禁止明文授权信息落盘

- **静态落库**：SQLite `hub_state_v4` 中所有 Access Token、Refresh Token、ID Token、API Key 与原始会话 JSON 必须经 `SecretVault`（AES-256-GCM）密文存储；公开 `HubSnapshot` 结构体严禁包含任何凭据字段。
- **切号回滚快照 (`aihub_switch_snapshots/`)**：切号前留存的本机凭据文件备份与系统凭据副本必须统一通过 `r.vault.Seal` 加密后落盘（`file_*.enc` 与 `blobSealed`），严禁写入明文 `.bak` 或裸 Base64（`blobB64` 仅保留只读兼容以回滚历史旧快照）。
- **导出与本地托管备份 (`backups/aihub/`)**：
  - 手动导出仅允许主密码加密格式（`encrypted`，PBKDF2-SHA256 + AES-256-GCM）与零凭据脱敏清单（`sanitized`），禁止新增任何明文凭据导出格式。
  - 定时自动备份与一键托管备份默认使用本机密钥库加密格式（`vault` / `mote-aihub-vault-v1`）或主密码加密格式（`encrypted`），无主密码时严禁静默降级为明文 ZIP/JSON。
  - 回收站导出未提供主密码时仅输出零凭据脱敏清单；提供主密码时输出 `mote-aihub-encrypted-v1` 密文。
  - 导入链路保留对用户既有 `cockpit-tools` ZIP/JSON 备份的只读解析兼容，方便一次性迁入加密库。
- **Antigravity 切号落盘策略**：与官方 `compositeTokenStorage` 及 `cockpit-tools` 保持一致，同步原子写入操作系统受保护凭据库（Windows Credential Manager `gemini:antigravity`）与桌面回退文件（`~/.gemini/jetski-standalone-oauth-token`），防止旧回退文件在 Keyring 超时时复活上一个账号。

## 4. 切号并发与一致性约束

- 修改 Antigravity IDE 的 `state.vscdb` 必须使用显式 `BEGIN IMMEDIATE` 排他事务，且检测到客户端运行时提示重启以防内存旧登录态回刷覆盖。
- 修改 WorkBuddy 5.6+ 的 `workbuddy-desktop.info` 必须保持官方字段级加密封装并在写回后做回读校验，发现未知加密路径或并发修改立即中止写入。
- 账号刷新与切号统一按 `platform:accountID` 获取细粒度互斥锁，避免并发刷新覆盖最新 OAuth 凭据。
