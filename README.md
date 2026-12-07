<div align="center">

<img src="./docs/assets/readme/hero-banner.png" alt="Mote — 把主流 AI 编程平台额度钉在任务栏上，抬眼秒切" width="100%" />

<br /><br />

# Mote

**面向 AI 编程重度用户的本地桌面工作台：主流 AI 平台额度常驻任务栏、抬眼秒切满血号、本地实时外推扣减、多开防关联隔离，数据全程本地加密。**

<p>
  <a href="https://github.com/xdd666t/mote/releases"><img src="https://img.shields.io/github/v/release/xdd666t/mote?style=flat-square&color=2563EB&label=Release" alt="Latest Release" /></a>
  <a href="https://github.com/xdd666t/mote/actions/workflows/ci.yml"><img src="https://github.com/xdd666t/mote/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <img src="https://img.shields.io/badge/Platform-Windows%2010%2F11-0EA5E9?style=flat-square" alt="Windows 10/11" />
  <img src="https://img.shields.io/badge/Core-Go%20Zero--CGO%20%2B%20MyGo-10A37F?style=flat-square" alt="Go Zero-CGO" />
  <img src="https://img.shields.io/badge/Security-Windows%20DPAPI%20%2B%20AES--256--GCM-7C3AED?style=flat-square" alt="Windows DPAPI + AES-256-GCM" />
  <a href="./LICENSE"><img src="https://img.shields.io/github/license/xdd666t/mote?style=flat-square&color=475569&label=License" alt="MIT License" /></a>
</p>

<p>
  <a href="#任务栏原生胶囊与秒弹切号">任务栏秒切</a> ·
  <a href="#主流-ai-编程平台支持矩阵">主流 AI 平台</a> ·
  <a href="#本地消费实时外推与远端硬矫正">实时外推引擎</a> ·
  <a href="#独立用量统计与多开深度隔离">用量与多开隔离</a> ·
  <a href="#自动守护反风控与无损迁入">自动守护与风控</a> ·
  <a href="#本地加密保护公开透明构建与原生架构">加密与透明构建</a> ·
  <a href="#内置系统工具-systools">系统工具</a> ·
  <a href="#安装与源码构建">安装与构建</a>
</p>

</div>

---

## 任务栏原生胶囊与秒弹切号

写代码时频繁切出编辑器查余额、找备号、手动改配置，极易打断心流。Mote 直接将 AI 额度与系统状态嵌入 Windows 任务栏，把看额度与切号压进一次点击。

<p align="center">
  <img src="./docs/assets/readme/feature-taskbar-switcher.png" alt="Windows 任务栏原生三联胶囊与 AI 快捷切号浮窗" width="100%" />
</p>

- **任务栏三联常驻胶囊**：原生绘制在 Windows 任务栏上（防系统更新失效），抬头即可看到实时网速（↑↓）、CPU / 内存与当前 AI 平台的 `5h / 7d` 剩余额度，无需切回主窗口。
- **0ms 零白屏秒弹切号浮窗**：单击任务栏 AI 额度区立即弹出快捷浮窗，首帧注入双主题自适应流光骨架，消除传统桌面端冷启白屏。
- **一行快切与智能推荐接棒**：顶栏一行胶囊快切多平台（点 `[⊞]` 自由定制常驻外露项，与主窗实时同步）；中部直显当前号四维进度条、重置倒计时与本轮 / 周额估值条（点击直开独立用量窗口）；下方按筛选范围自动推荐满血最优备号，点一下即可完成本机原子切号。
- **三类浮窗共用单个轻量 WebView2**：单击任务栏网速区弹出**网络雷达**（60s 双轨波形、Windows 系统代理快切 & TUN 识别、活跃连接与监听端口速杀、刷 DNS / 延迟测速与 Hosts 快切），单击 CPU/RAM 区弹出**性能与进程**（分核心实时微柱、按应用聚合 Top 进程榜、一键用户态内存瘦身与磁盘余量），三类浮窗复用同一渲染实例，低占用常驻。

---

## 主流 AI 编程平台支持矩阵

Mote **不做第三方反代网关**，不截胡 API 流量，也不魔改官方通信协议；所有切号与额度管理均基于本机受保护凭据库与官方客户端存储事务化直连完成，并持续扩展适配更多平台。

| 平台 | 接入与凭据方式 | 额度监控维度 | 用量统计数据源 | 深度专项能力 |
| :--- | :--- | :--- | :--- | :--- |
| **Antigravity** | OAuth / 本机捕获 / `agy` CLI | Gemini & Claude `5h / Weekly` 多模型组、`5X / 20X ULTRA` 等级 | 本地会话存储（零额外网络请求） | 本地消费实时外推、`agy` CLI 一键安装与双模式刷新、IDE & Desktop 双目标 |
| **Codex** | ChatGPT OAuth / API Key | `5h / 7d` 双窗口剩余与套餐识别 | 本地会话日志（自动兼容 WSL 目录） | 本地消费实时外推、消费驱动主动刷新、账号级独立代理绑定 |
| **Cursor** | OAuth / 本机捕获 | 订阅周期窗口、Auto / API 配额与统一计费钱包 | 三路云端账单自动回退本地归档 | 统一费用口径透视、独立 Profile 多开隔离 |
| **Kiro** | AWS Social / IdC 登录 | Prompt Credits 余额与刷新周期 | Credits 刷新快照账本 | 专属 Kiro Credits 账本标签页与消耗流水追踪 |
| **WorkBuddy** | 本机捕获 / 凭据同步 | 国内版 & 国际版（WorkBuddy AI）个人 / 企业资源包积分与到期时间 | 本地 JSONL 日志（429 诚实降级） | 国内 / 国际双区严格隔离、5.6+ 官方字段级加密回写校验、CN 每日自动签到 |
| **Trae** | OAuth / 本机捕获 | 套餐窗口与剩余配额 | 云端会话账单本地归档 | 完整区分 **国内 / 国际 / SOLO / SOLO CN** 四变体、CN 每日签到 |
| **Qoder** | OAuth / 本机捕获 | 国内 / 国际双渠道配额 | 只读解析 `local.db` + 会话 JSONL | **国内 / 国际严格渠道隔离**、CN 活动签到、多开实例一键初始化 |
| **GitHub Copilot** | GitHub Device Flow / 本机捕获 | Premium Interactions / Chat / Completions 月度配额与重置日期 | 官方 Copilot Internal API | VS Code SecretStorage 加密写入、多开实例一键隔离 |
| **Windsurf** | Devin Auth 邮密 / 令牌 / 本机捕获 | Plan / Prompt / Flex Credits 余量与套餐周期 | Devin Auth / Windsurf API | 兼容 Devin Auth 2026-04+ 新协议与旧版 Firebase 令牌、加密切号与多开 |
| **Zed** | RSA-2048 回环 OAuth / 本机凭据库 | Spend / 请求限额与套餐状态 | Zed Cloud Client API | 系统凭据库（Windows Credential Manager）原生读写、无损切号 |
| **Grok CLI** | xAI OIDC 设备码 / API Key / 本机捕获 | 账单周期剩余额度与任务配额 | xAI CLI Billing API | 支持 xAI 官方 OIDC 与第三方 OpenAI 兼容端点、`GROK_HOME` 终端隔离多开 |
| **CodeBuddy** | OAuth / 本机捕获 | 国内版（CN）& 国际版个人资源包与企业周期积分 | CodeBuddy Billing API | **国内 / 国际双区严格隔离**、加密 SecretStorage 切号与多开、CN 每日签到 |
| **ZCode** | OAuth / API Key / 本机捕获 | BigModel（国内）& Z.ai（国际）个人账单余额与 Team MCP 用量 | ZCode Billing / MCP API | 兼容 `enc:v1:` / `enc:v2:` AES-256-GCM 凭据加密、`ZCODE_*` 环境变量隔离多开 |
| **MiniMax Code** | PKCE 设备码 / 本机捕获 | 国内（CN）& 国际（EN）工作区套餐与积分包明细 | MiniMax Cloud API | `auth.json` + `auth-state.json` 代次同步切号、每日自动签到与 `MINIMAX_DATA_DIR` 多开 |

---

## 本地消费实时外推与远端硬矫正

高频轮询官方配额接口容易触发限流，刷新间隔拉长又看不准实时剩余。Mote 为 **Antigravity 与 Codex** 构建了本地消费实时外推与远端矫正引擎，在低请求频次下保持秒级可观测。

<p align="center">
  <img src="./docs/assets/readme/feature-aihub-cockpit.png" alt="多平台统一配额驾驶舱与本地消费实时外推引擎" width="100%" />
</p>

1. **远端权威锚定**：锁定最新一次远端刷新的 `5h / 7d` 基准点与时间戳，屏蔽旧桶回退覆盖。
2. **本地无感实时扣减**：两次远端刷新之间按可调周期（默认 20 秒，支持 10~120 秒）轻量扫描本机对话与日志，无状态实时外推扣减剩余百分比，并同步推送至主窗卡片、任务栏浮窗与任务栏胶囊。
3. **跨重置点续算与安全封底**：窗口越过 `ResetAt` 后自动切至 `100%` 虚拟起点继续推算；远端非零时启用安全封底（默认 `1%`），避免估算偏差误报归零。
4. **远端硬矫正与跨端防污染**：远端刷新到达即无条件硬矫正；利用物理不对称性识别其他设备消耗（`remote_gap`）与并发大跳水，自动阻断污染 EWMA 容量校准记忆。
5. **全平台统一刷新策略面板**：内置**多档策略预设**（混合 / 本地优先 / 远端优先 / 仅手动 / 自定义）、各平台独立自动刷新开关、支持跨午夜的静默时段，以及默认关闭的轮转 JSONL 算法调试日志。

---

## 独立用量统计与多开深度隔离

<p align="center">
  <img src="./docs/assets/readme/feature-usage-and-isolation.png" alt="全平台独立用量统计窗口与多平台多开深度隔离工作台" width="100%" />
</p>

### 全平台独立原生用量与成本窗口
- **双端直开**：可从主窗口工具栏或任务栏浮窗中的用量摘要条直接拉起独立原生窗口，覆盖已适配的各主流平台。
- **多维核算**：提供周期成本与 Token 趋势图、多模型 / 多账号分组统计、缓存命中率、耗时与错误事件流水检索、多厂商实时定价表、外推误差校准透视，以及 Kiro Credits 独立账本。
- **卡片内联摘要**：每个账号卡片底部直挂精简用量条，悬停弹出结构化用量明细卡，无需反复跳转。

### 多平台多开深度隔离工作台
- **同平台多账号并发运行**：每个实例拥有独立用户数据目录（Profile），支持启动前预检（含网络出口探测）、一键克隆、重置、窗口聚焦，以及停机时的权威 Token 自动回采。
- **加密代理池 + 纯 Go 本地回环代理桥**：支持 `HTTP / HTTPS / SOCKS5 / SOCKS5H`（远端 DNS），凭据零明文注入子进程；各平台后台查额、刷新、签到、`agy` CLI 与多开实例统一走同源代理池，支持 **Fail-Closed 出口国家门禁**。
- **粘性设备指纹与防泄露**：支持独立生成或捕获 `machineId / devDeviceId / sqmId` 等标识，**仅写入实例隔离目录，绝不篡改宿主系统注册表**；同步启用 Chromium WebRTC / DNS 防泄露与陈旧锁自动清理。

---

## 自动守护、反风控与无损迁入

- **AutoGuard 自动切号守护**：严守远端权威快照零误切；当本地推算跌破阈值时，仅触发受冷却与风控保护的远端核验刷新，确认耗尽后按分组 / 标签范围自动切往最高余量备号。
- **多层反风控工程护栏**：全链路内置 429 指数退避、随机请求抖动、单飞去重（`singleflight`）、设备限流识别、每小时刷新上限，以及按 `platform:accountID` 隔离的细粒度互斥锁。
- **定时唤醒与每日签到**：支持按固定时间点或窗口重置后自动唤醒（提前激活 5h 额度周期）；支持 WorkBuddy CN、Trae CN、Qoder CN、CodeBuddy CN 与 MiniMax Code 每日自动签到与执行日志归档。
- **切号回滚、回收站与平滑迁移**：每次切号前自动加密留存本机凭据与系统凭据库快照，支持一键无损回滚；误删账号进入回收站可随时恢复；内置隐私模式一键脱敏邮箱；原生支持 **`cockpit-tools` ZIP/JSON 备份无损迁入**与本机已有客户端反向捕获。

---

## 本地加密保护、公开透明构建与原生架构

<p align="center">
  <img src="./docs/assets/readme/feature-zero-trust-arch.png" alt="Mote Windows DPAPI 主密钥加密与纯 Go 零 CGO 轻量化桌面架构" width="100%" />
</p>

- **Windows DPAPI 主密钥封装 + AES-256-GCM 密文落盘**：SQLite WAL 中的 Access / Refresh Token、API Key、原始会话 JSON、切号回滚快照与定时托管备份全部经 `SecretVault`（`AES-256-GCM`）密文落盘；256-bit 随机主密钥 `vault.key` 在 Windows 下由原生 **Windows DPAPI（`CryptProtectData` CurrentUser + 独立应用熵，`dpapi:v1:`）** 密封保护（存量旧版明文 `vault.key` 启动时自动无损升级，跨用户/跨机器无法解密且严禁静默覆盖），公开前端快照结构体严禁携带任何凭据字段。*安全边界说明：DPAPI 防范离线拷盘、网盘误同步与跨账户窃取；与所有本机桌面软件一致，同 Windows 登录会话下的恶意高权限进程仍与当前用户同权。*
- **GitHub Actions 公开透明构建与 SLSA 溯源验签**：正式版本由公开流水线 [`.github/workflows/release.yml`](./.github/workflows/release.yml) 在 GitHub 托管 `windows-latest` Runner 直接从公开源码编译，通过全量架构门禁、Go 竞态单测、前端测试及 DPAPI 冒烟自检，同步发布 `SHA256SUMS.txt`、Ed25519 热更新签名与 **SLSA Build Provenance（Sigstore OIDC）** 证明，安装前可一键验明源码出处，无需盲信本地私有编译包。
- **加密备份、WebDAV 同步与离线逃生舱**：手动导出仅允许主密码加密格式（`PBKDF2-SHA256 + AES-256-GCM`）或零凭据脱敏清单，支持 **WebDAV 加密云同步**，并随附**零 CDN 单文件 `.html` 离线解密逃生舱**，脱离 Mote 也能在任意浏览器离线找回数据。
- **源码零硬编码 OAuth 密钥**：运行期按环境变量、本地外部配置与本机已装官方客户端只读发现的顺序解析参数，并经 `SecretVault` 密文缓存。
- **极致内存克制**：后端为纯 Go 零 CGO 单进程守护，桌面壳基于 `MyGo`（Windows 原生 WebView2 无边框窗）；**关闭主窗口即自动卸载渲染进程释放百兆内存**，后台队列、自动签到、定时唤醒与任务栏状态胶囊低占用持续运行。

---

## 内置系统工具 (SysTools)

除核心 AI 体系外，Mote 内置紧密耦合任务栏与系统底层的 **系统工具（SysTools）**：

- **任务栏网络雷达 & 性能进程浮窗**：60s 双轨网速波形、Windows 系统代理快切 & TUN 识别、分核心 CPU 微柱与按应用聚合 Top 进程榜。
- **文件与网络运维**：零管理员右键文件解除占用与强制删除、本机 TCP/UDP 端口透视、Hosts 组合方案（自动备份 + 按需 UAC）、HKCU/HKLM 双轨 `PATH` 死链诊断。

---

## 安装与源码构建

### 直接使用与安装前验签（Windows 10 / 11）

前往 [GitHub Releases](https://github.com/xdd666t/mote/releases) 下载最新 `Mote-Setup-*.exe` 安装包即可使用，内置 Ed25519 验签与增量热更新弹窗。

正式发布包均由 GitHub Actions 公开构建并附带 SLSA 构建来源证明与 `SHA256SUMS.txt`，安装前可任选以下方式核验：

```powershell
# 1. 验证安装包确实由 GitHub Actions 从本公开仓库源码构建（推荐，需 GitHub CLI）
gh attestation verify Mote-Setup-<version>.exe --repo xdd666t/mote

# 2. 核对本地文件 SHA-256 与 Release 中的 SHA256SUMS.txt 一致
(Get-FileHash .\Mote-Setup-<version>.exe -Algorithm SHA256).Hash.ToLower()
```

### 本地开发与全仓门禁

**技术栈**：纯 Go 零 CGO 本地后端 + `MyGo` WebView2 桌面壳 + React 19 / TypeScript / Tailwind CSS / Zustand Vanilla Store / Radix Primitives & Sonner / TanStack Query v5。

```powershell
# 1. 从 Go 自治模块契约同步生成前端强类型 RPC / Trace 定义
go -C backend run ./cmd/mote-cli arch gen-contracts

# 2. 全仓单向 DAG 分层、行数棘轮与契约零漂移门禁
go -C backend run ./cmd/mote-cli arch check

# 3. Go 后端全量竞态单测
go -C backend test -race -count=1 ./...

# 4. 前端依赖安装、类型检查、单测与生产构建
pnpm --dir web install
pnpm --dir web typecheck
pnpm --dir web test
pnpm --dir web build

# 5. 一键打包零 CGO Windows 桌面端 EXE 并执行隔离目录自检
go -C backend run ./cmd/mote-cli windows build-exe
```

---

## 开源协议

本项目基于 [MIT License](./LICENSE) 开源（Copyright (c) 2026 xdd666t），允许自由使用、复制、修改、合并、发布、分发与商用，仅需保留版权与许可声明。
