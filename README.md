# Mote

**Mote** 是一款 100% 本地优先、数据绝不上云、权限拉满的桌面端全能硬核工具箱。核心能力全部封装权威开源内核（纯 Go 零 CGO 内置 `pdfcpu` / `filippo.io/age` / `modernc.org/sqlite` + 引擎中心按需拉取并 SHA-256 校验外置引擎），外围打造冷浅灰 / 冷夜通透单骨架与桌面级丝滑交互体验。

## 技术架构

- **Go 无头本地后端（零 CGO）**：`backend/internal/core/*`（跨平台进程树监督器、SQLite WAL、AES-256-GCM + PBKDF2 凭据库、SHA-256 与 Zip-Slip 防爆下载器、有界异步任务队列）+ `backend/internal/feature/*`（`engines`、`aihub`、`vision`、`doc`、`media`、`sysgeek`、`settings`）。
- **原生桌面壳**：基于 `github.com/egoist/mygo`（Windows WebView2 无边框窗），关窗自动卸载渲染进程释放百兆内存、托盘常驻保活后台任务队列；核心包 `dist/windows/Mote.exe` 约 **23.8 MB**。
- **前端 Workspace**：`web/packages/*`（React 19 + TypeScript + Tailwind CSS + `fe-smart-dialog` + `@dnd-kit` + `diff` + `qrcode` + `yaml` + `cronstrue` + `jsonrepair` + `pinyin-pro`）。

## 五大本地硬核工坊（全部上线）

1. **AI 额度与配置切换（零反代纯净版）**：
   - 专注可视化额度遥测与本机配置文件秒切（彻底移除反代网关）：双环 SVG 径向仪表盘实时呈现 5 小时 / 周窗口剩余百分比与秒级倒计时，支持 OpenRouter / DeepSeek / Moonshot / SiliconFlow 余额直探与延迟测活；
   - `@dnd-kit` 拖拽排序多账号卡片，一键原子写入 Claude Code / Codex CLI / Gemini CLI / OpenCode 本机配置、反向捕获磁盘已有配置、统一 MCP Servers 同步与写入前自动留存快照一键回滚。
2. **视觉 AI 与图像处理工坊**：
   - 纯 Go Catmull-Rom 批量缩放转码与 EXIF 隐私抹除、摄影级 `ExifTool` 元数据检视清洗、Vulkan GPU `Real-ESRGAN / Upscayl NCNN` 2×/4× 无损 AI 超分，搭配实时分屏卷帘画质对比画布。
3. **文档与 PDF 硬核工坊**：
   - 内置纯 Go `pdfcpu` 毫秒离线执行合并、拆分、抽页、旋转、文字水印、AES-256 加解密、结构优化压缩、图片合成 PDF 与原图提取；
   - 纯 Go OOXML（`.docx/.xlsx/.pptx`）作者隐私清洗、双栏文本差异 Diff、`PaddleOCR-json` 离线高精度识别及 `Pandoc / Typst / LibreOffice` 格式互转。
4. **音视频与离线转写工坊**：
   - `ffprobe` 媒体探针、`FFmpeg` 毫秒无损快剪（`-c copy`）、智能压制与 EBU R128 响度标准化、双通道调色板高画质 GIF；
   - `yt-dlp` 本地视频信息解析与离线下载队列、`Sherpa-ONNX` 100% 本地音频离线转文字。
5. **系统与极客安全套件**：
   - 实时本机 TCP/UDP 监听端口与进程透视（支持安全保护与二次确认终止进程）；
   - Hosts 方案库管理（自动留存备份 + Windows 按需一次性 UAC 提权写入）；
   - 本机 `PATH` 死链诊断与一键清洗备份、环境变量检索；
   - `filippo.io/age` 现代流式加解密、批量正则重命名预览与一键撤销、两阶段 SHA-256 闪电查重、自动规避虚拟网卡的 6 位 PIN 局域网扫码快传；
   - 纯本地零上传极客开发工具（`jsonrepair` 容错修复 & YAML 互转、JWT 离线解码、Cron 中文语义解析、正则实时匹配、离线二维码与 SHA-256）。
6. **开源引擎中心（Engine Hub）与零信任设置**：
   - 统一托管并自动探测本机 `PATH` 中的 14 款开源内核，支持 SHA-256 校验拉取、自定义路径绑定与安全卸载；
   - 冷浅灰 / 冷夜主题、360° WCAG 对比度色轮、`rem` 全局缩放、PBKDF2 + AES-256-GCM 加密备份与零 CDN 单文件 `.html` 离线解密逃生舱。

## 开发、门禁与打包命令

```powershell
# 1. 从 Go RPC 契约同步生成前端强类型 RpcContractMap.ts
go -C backend run ./cmd/mote-cli arch gen-rpc

# 2. 全仓架构分层、行数预算、RPC 零漂移与 OperationTrace 1:1 门禁
go -C backend run ./cmd/mote-cli arch check

# 3. Go 后端全量单测（10 个测试包）
go -C backend test -count=1 ./...

# 4. 前端依赖、类型检查、单测与生产构建
pnpm --dir web install
pnpm --dir web typecheck
pnpm --dir web test
pnpm --dir web build

# 5. 一键打包零 CGO Windows 桌面端 EXE 并执行 --smoke-verify 自检
go -C backend run ./cmd/mote-cli windows build-exe
```

## 开源协议

本项目基于 [MIT License](./LICENSE) 开源（Copyright (c) 2026 xdd666t），允许自由使用、复制、修改、合并、发布、分发与商用，仅需保留版权与许可声明。
