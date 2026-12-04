# Mote

**Mote** 是一款 100% 本地优先、数据绝不上云、权限拉满的桌面端全能硬核工具箱。核心功能全部封装权威开源引擎（纯 Go 零 CGO 内置 + 引擎中心按需拉取 SHA-256 校验），外围提供冷浅灰 / 冷夜通透单骨架与桌面级丝滑交互体验。

## 技术架构

- **Go 无头本地后端（零 CGO）**：`backend/internal/core/*`（跨平台进程树监督器、SQLite WAL、AES-256-GCM 凭据库、SHA-256 与 Zip-Slip 防爆下载器、有界异步任务队列）+ `backend/internal/feature/*`（引擎中心、AI 额度调度中心、设置与离线 HTML 解密器）。
- **原生桌面壳**：基于 `github.com/egoist/mygo`（Windows WebView2 无边框窗），关窗自动卸载渲染进程释放百兆内存、常驻托盘保活本地 AI 网关与后台任务队列。
- **前端 Workspace**：`web/packages/*`（React 19 + TypeScript + Tailwind CSS + `fe-smart-dialog` + `@dnd-kit` + `@tanstack/react-virtual` + `react-colorful` + `pinyin-pro`）。

## 已完成核心模块（Phase 0 + Phase 1）

1. **桌面底座与极致单骨架外壳**：无边框拖拽标题栏、自适应折叠侧栏、万能文件投递台、`Ctrl+K` 拼音检索命令面板、后台任务队列抽屉、冷浅灰 / 冷夜主题与 360° WCAG 色轮 + `rem` 缩放、PBKDF2+AES-256-GCM 加密备份与零 CDN 单文件离线 `.html` 解密逃生舱。
2. **开源引擎中心（Engine Hub）**：统一托管并自动探测本机 PATH / 常见目录的权威开源内核（`CLIProxyAPI`、`Real-ESRGAN / Upscayl NCNN`、`ExifTool`、`pdfcpu`、`PaddleOCR-json`、`Pandoc`、`Typst`、`LibreOffice`、`FFmpeg`、`yt-dlp`、`Sherpa-ONNX`、`age`、`7-Zip`、`Czkawka`、`ripgrep`），支持一键拉取校验、自定义路径绑定与受管目录安全卸载。
3. **AI 额度切换与多通道调度中心（AI Hub）**：
   - 本地统一 AI 代理网关（内置纯 Go 429 自动故障转移网关 + 一键切换托管 `CLIProxyAPI`）；
   - `@dnd-kit` 拖拽排序多账号额度池、5 小时/周双窗口余量与重置倒计时、限流冷却解除；
   - Claude Code / Codex CLI / Gemini CLI / OpenCode 配置原子切换与一键接入本地代理池、统一 MCP Servers 同步、写入前自动快照与一键无损回滚；
   - 基于 `@tanstack/react-virtual` 的虚拟滚动实时请求与自动切号监视器。

## 开发、门禁与打包命令

```powershell
# 1. 从 Go RPC 契约同步生成前端强类型 RpcContractMap.ts
go -C backend run ./cmd/mote-cli arch gen-rpc

# 2. 全仓架构分层、行数预算、RPC 零漂移与 OperationTrace 1:1 门禁
go -C backend run ./cmd/mote-cli arch check

# 3. Go 后端单测
go -C backend test -count=1 ./...

# 4. 前端依赖、类型检查、单测与生产构建
pnpm --dir web install
pnpm --dir web typecheck
pnpm --dir web test
pnpm --dir web build

# 5. 一键打包零 CGO Windows 桌面端 EXE 并跑 --smoke-verify 自检
go -C backend run ./cmd/mote-cli windows build-exe
```
