<div align="center">

<p><strong>简体中文</strong> · <a href="./README_EN.md">English</a></p>

<img src="./docs/assets/readme/01-hero-cockpit.png" alt="Mote — 把主流 AI 平台额度钉在状态栏，抬眼秒切" width="100%" />

<br /><br />

# Mote

**把主流 AI 编程平台额度焊进系统状态栏：抬眼看额、0ms 秒切满血号、零反代本地算账、纯 Go 零 CGO 轻量常驻。**

<p>
  <a href="https://github.com/xdd666t/mote/releases"><img src="https://img.shields.io/github/v/release/xdd666t/mote?style=flat-square&color=2563EB&label=Release" alt="Latest Release" /></a>
  <a href="https://github.com/xdd666t/mote/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/xdd666t/mote/ci.yml?style=flat-square&label=CI" alt="CI" /></a>
  <img src="https://img.shields.io/badge/OS-Windows%20%7C%20macOS%20%7C%20Linux-0EA5E9?style=flat-square" alt="Windows macOS Linux" />
  <img src="https://img.shields.io/badge/Core-Go%20Zero--CGO-10B981?style=flat-square" alt="Go Zero-CGO" />
  <img src="https://img.shields.io/badge/Vault-OS%20Keyring%20%2B%20AES--256--GCM-8B5CF6?style=flat-square" alt="OS Keyring + AES-256-GCM" />
  <a href="./LICENSE"><img src="https://img.shields.io/github/license/xdd666t/mote?style=flat-square&color=475569&label=License" alt="MIT License" /></a>
</p>

<p>
  <a href="#状态栏原生融合">状态栏秒切</a> ·
  <a href="#零反代本地实时算额">本地算额引擎</a> ·
  <a href="#主流-ai-平台与工具链联动">主流 AI 平台</a> ·
  <a href="#羊毛雷达与系统底座">羊毛雷达 &amp; 系统工具</a> ·
  <a href="#为什么-mote-足够克制">工程克制</a> ·
  <a href="#下载与验证">下载与验签</a>
</p>

</div>

---

## 状态栏原生融合

写代码不用切出编辑器，直接把实时网速、CPU/内存与当前 AI `5h / 7d` 额度融合到系统状态栏。

<img src="./docs/assets/readme/02-taskbar-fusion.png" alt="Win11 任务栏原生融合、macOS 菜单栏与 Linux 托盘三浮窗" width="100%" />

- **三端原生常驻**：Windows 10/11 无闪烁 Win32 任务栏三联胶囊（防系统更新失效）、macOS 顶部菜单栏实时额度、Linux 托盘摘要与悬浮切号卡。
- **单 WebView2 三浮窗秒弹**：点网速开**网络雷达**（60s 波形 / 代理 & TUN / 端口速杀）、点 CPU 开**性能进程**、点 AI 额度 **0ms 零白屏秒弹快捷切号**，智能推荐满血备号一键原子接棒。
- **滚轮快切与现场记忆**：滚轮直接切换已接入的主流 AI 平台并持久化复现，支持一键隐私打码脱敏邮箱与全屏自动避让。

---

## 零反代本地实时算额

不做反代网关、不截胡流量、不狂刷接口触发 429——只读本机对话与日志即可秒级外推真实消费。

<img src="./docs/assets/readme/03-local-quota-engine.png" alt="零反代本地实时算额、缓存省钱透视与跨端断层校准引擎" width="100%" />

- **缓存省钱与成本透视**：独立原生用量窗口直出 371 格热力图、模型健康时间线、TTFT/TPS、Prompt 缓存命中率与缓存实省金额，并自动告警 3 分钟缓存骤降。
- **本地外推 + 远端硬矫正**：默认 20s 静默扫描外推 `5h / 7d` 余量；远端低频刷新到达即无条件硬矫正，跨重置点自动续算并设 1% 安全封底。
- **跨端断层隔离（RemoteGap）**：拆解「本机实测 vs 他机断层」消费，用双窗跌幅比（`Δ5h / Δ7d`）交叉校验，阻断并发他机用量污染 EWMA 预算记忆。

---

## 主流 AI 平台与工具链联动

零平台硬编码 SPI 微内核统一纳管主流 AI 编程工具（持续插件化扩展），切号与多开全链路隔离。

<img src="./docs/assets/readme/04-platforms-ecosystem.png" alt="主流 AI 编程平台矢量图标生态墙与 Codex 多工作区隔离" width="100%" />

- **多开深度隔离**：独立 Profile 数据目录、仅写入实例目录的粘性设备指纹（零注册表篡改）、纯 Go 本地加密代理桥（支持 SOCKS5H 与 Fail-Closed 出口国家门禁）。
- **工具链自动联动**：切号同步至 **OpenCode V2 / OpenClaw / Hermes / VS Code / JetBrains / CLI**；AutoGuard 严守远端权威快照低额自动接棒，支持定时唤醒与回滚快照。
- **CLI 与本机 MCP**：内置用户态 `mote-cli` 与零依赖本地 `stdio MCP` 服务，AI Agent 可直接查询与调度托管账号。

<details>
<summary><strong>展开查看主流 AI 平台支持明细</strong></summary>

<br />

| 平台 | 接入方式 | 额度监控维度 | 深度专项能力 |
| :--- | :--- | :--- | :--- |
| **Antigravity** | OAuth / 本机捕获 / `agy` CLI | Gemini & Claude `5h / Weekly`、`5X / 20X ULTRA` | 本地实时外推、`agy` CLI 一键安装、IDE & Desktop 双目标 |
| **Codex** | ChatGPT OAuth / API Key | `5h / 7d` 双窗口、订阅有效期倒计时 | 本地实时外推、一键唤醒（CLI 沙盒/API）、自动同步 OpenCode / OpenClaw / Hermes |
| **Cursor** | OAuth / 本机捕获 | 订阅周期、Auto / API 配额与钱包 | 三路云端账单自动回退本地归档、独立 Profile 多开 |
| **GitHub Copilot** | Device Flow / 本机捕获 | Premium Interactions / Chat / Completions | VS Code SecretStorage 加密写入、同步 OpenCode / OpenClaw / Hermes |
| **Windsurf** | Devin Auth / 令牌 / 本机捕获 | Plan / Prompt / Flex Credits | 兼容 Devin Auth 2026-04+ 新协议与旧版令牌、加密切号与多开 |
| **Kiro** | AWS Social / IdC | Prompt Credits 余额与刷新周期 | 专属 Kiro Credits 账本与消耗流水追踪 |
| **Zed** | RSA-2048 OAuth / 系统凭据库 | Spend / 请求限额与套餐状态 | 原生读写系统凭据库、无损切号 |
| **Grok CLI** | xAI OIDC / API Key / 本机捕获 | 账单周期剩余与产品维度配额 | 支持第三方 OpenAI 兼容端点、`GROK_HOME` 多开、同步 OpenCode / OpenClaw |
| **WorkBuddy** | 本机捕获 / 凭据同步 | 国内版 & 国际版个人/企业积分 | 双区严格隔离、5.6+ 字段级加密回写、保留会话上下文、CN 每日协议签到 |
| **Trae** | OAuth / 本机捕获 | 套餐窗口与剩余配额 | 完整区分国内 / 国际 / SOLO / SOLO CN 四变体、会话保留、CN 每日签到 |
| **Qoder** | OAuth / 本机捕获 | 国内 / 国际双渠道配额 | 严格渠道隔离、IDE 与终端 CLI 联动、CN 活动签到、多开初始化 |
| **CodeBuddy** | OAuth / 微信扫码 / 本机捕获 | v5.9 国内/国际分类资源包与临期提醒 | 切号联动 CLI / VS Code / JetBrains、终端跟随钩子、CN 每日签到 |
| **ZCode** | 内置无痕 OAuth / API Key | BigModel（国内）& Z.ai（国际）余额与 MCP | 兼容 `enc:v1/v2` AES-256-GCM 凭据加密、环境变量多开 |
| **MiniMax Code** | PKCE 设备码 / 本机捕获 | 国内（CN）& 国际（EN）套餐与积分包 | `auth.json` + `auth-state.json` 代次同步切号、每日自动签到 |
| **T3 Code** | Clerk 会话导入 / 本机捕获 | 本地只读用量快照 | Codex / Antigravity Provider 一键绑定、独立隔离多开 |
| **Gemini Desktop** | OAuth / 本机捕获 | `5h` 窗口、周限与 AI Credits | 加密容器切号、gRPC 协议回退、跨平台实时配额监控 |

</details>

---

## 羊毛雷达与系统底座

把高频实用能力做成零臃肿的原生面板，默认收纳于工具箱按需固定。

<img src="./docs/assets/readme/05-freebies-and-systools.png" alt="羊毛雷达原生协议签到与零管理员系统工具工作台" width="100%" />

- **羊毛雷达**：砍掉高风险脆皮网页模拟，专注原生协议自动签到、全网 AI 免费额度追踪与一键「领并存 Key」入加密保险箱。
- **SysTools 系统底座**：零管理员右键文件解除占用与强删、TCP/UDP 端口透视、Hosts 组合方案（自动备份 + 按需 UAC）、HKCU/HKLM 双轨 PATH 死链诊断。

---

## 为什么 Mote 足够克制

<img src="./docs/assets/readme/06-engineered-restraint.png" alt="Mote 工程克制蓝图：轻量驻留、零反代防风控、零信任加密与 SLSA 透明构建" width="100%" />

- **轻量驻留**：纯 Go 零 CGO 单核守护，主窗按需渲染、关闭即自动休眠卸载前台渲染层，仅留状态栏与后台调度静默运行。
- **协议克制**：不做反代、不劫持流量、零遥测；全链路 `singleflight` 单飞防重 + 429 指数退避，支持 `cockpit-tools` 无损迁入与切号秒回滚。
- **安全克制**：主密钥由 OS 原生密钥环密封（Windows DPAPI / macOS Keychain / Linux Secret Service），凭据 `AES-256-GCM` 密文落盘，支持 WebDAV 跨机同步（自动剥离本机路径）与**零 CDN 单文件 `.html` 离线解密逃生舱**。
- **公开透明**：三端安装包均由 GitHub Actions 从公开源码编译，附带 `SHA256SUMS.txt`、Ed25519 热更新验签与 **SLSA Build Provenance** 溯源证明。

---

## 下载与验证

前往 [GitHub Releases](https://github.com/xdd666t/mote/releases) 获取三端原生安装包：
- **Windows 10 / 11**：`Mote-Setup-*.exe` 安装包 / `portable.zip` 便携版
- **macOS (Apple Silicon / Intel)**：`Mote-*-darwin-*.dmg` / Release 附带 Homebrew Cask (`mote.rb`)
- **Linux (amd64 / arm64)**：`.AppImage` / `.deb` / `.rpm` / `.tar.gz`

```powershell
# 安装前一键验明 GitHub Actions 公开源码构建来源（SLSA Provenance）
gh attestation verify Mote-Setup-<version>.exe --repo xdd666t/mote

# 接入本机零依赖 stdio MCP（亦可在 Mote 常规设置页一键复制客户端配置）
mote-cli mcp
```

<details>
<summary><strong>展开查看本地源码构建与全仓架构门禁命令</strong></summary>

<br />

**技术栈**：Pure Go Zero-CGO + MyGo 原生桌面壳 + React 19 / TypeScript / Tailwind CSS / Zustand Vanilla / TanStack Query v5。

```powershell
go -C backend run ./cmd/mote-cli arch gen-contracts   # 同步 Go → TS 强类型 RPC / Trace 契约
go -C backend run ./cmd/mote-cli arch check           # 单向 DAG、零平台硬编码、行数棘轮门禁
go -C backend test -race -count=1 ./...               # Go 竞态单测
pnpm --dir web install && pnpm --dir web typecheck && pnpm --dir web test && pnpm --dir web build
go -C backend run ./cmd/mote-cli windows build-exe    # 零 CGO 打包桌面端（亦支持 macos / linux 子命令）
```

</details>

---

[MIT License](./LICENSE) © 2026 xdd666t
