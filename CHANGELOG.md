# CHANGELOG

本文件记录 Mote 变更与发布说明，遵循以下规则：
- 日常开发中的实质性仓库改动，交付前都必须同步追加到“下一个待发版本”章节（多 AI 并行 `--scope <id>` 隔离分支在合入 `main` 时统一补录）。
- **版本号唯一取值方式**：执行 `go -C backend run ./cmd/mote-cli changelog next-version` 获取目标版本号（算法 = `version.properties` 的 `version` 递增并跳过任何含数字 `4` 的版本，与发布脚本一致）。**禁止自行 +1 推算，禁止以本文件顶部版本号为基准**。
- **唯一写入通道（待发累积，不提前跳号）**：使用 `go -C backend run ./cmd/mote-cli changelog add "<条目1>" "<条目2>" ...` 写入；脚本负责自动定位或创建“下一个待发版本”章节并持续追加条目（**不修改 `version.properties`**），避免未发版时频繁跳号或把多次变更挤成一条。
- **结构校验**：提交或推送前执行 `go -C backend run ./cmd/mote-cli changelog check`（校验标题唯一、严格降序、顶部版本为当前版本或下一个待发版本、副版本文件与 `version.properties` 同步、章节非空且根文件不超过 10 节）。
- **自动归档**：根目录 `CHANGELOG.md` 仅保留最新 10 个版本记录；更早版本按 `v<major>.<minor>` 自动分卷归档在 `docs/changelog/` 目录。
- **发版联动**：`go -C backend run ./cmd/mote-cli release publish-release --bump-version`（或双击 `docs/installer/a_publish_release.bat`）会自动封版推进 `version.properties` / `mygo.config.ts` / `web/package.json`，并完整读取待发章节累积的全部条目作为 GitHub Release 与热更新弹窗说明；若走 GitHub Actions 手动发版（`--no-bump`），提交前先执行 `go -C backend run ./cmd/mote-cli changelog bump` 完成封版。
- **面向用户的写作规范**：更新日志直接展示给软件用户，必须用中文按功能点拆分为简洁短句（推荐 `新增：...` / `优化：...` / `修复：...`，每条 1 句话），严禁堆砌源码文件路径、内部符号名或长篇技术细节；禁止修改已有的历史版本标题。

## v0.1.77 (2026-12-07)
- 新增：CodeBuddy 切号支持联动同步至 CodeBuddy Code CLI、VS Code 扩展与 JetBrains IDE 插件，并支持从本机 CLI 读取登录态与一键唤起
- 新增：Codex、GitHub Copilot 与 Grok CLI 切号支持自动同步凭据至 OpenCode 与 OpenClaw，统一多工具登录态
- 优化：ZCode OAuth 授权升级为内置无痕窗口自动拦截回调并同步账号，保留外部浏览器手动粘贴兜底
- 新增：用户态 mote-cli 命令行（doctor / account）与零依赖本机 stdio MCP 服务，支持在常规设置页一键复制 MCP 配置接入各类 AI 工具
- 新增：支持 macOS 与 Linux 跨平台运行，内置系统密钥环保护、Electron SafeStorage 凭据加解密与跨平台进程树/终端控制
- 新增：全部 14 个 AI 平台补齐 macOS 与 Linux 客户端路径、凭据读写与多开目录适配
- 新增：macOS 顶部菜单栏实时额度监控与原生红绿灯窗口体验，Linux 托盘实时摘要与悬浮快捷切号卡，并按系统能力自动收敛专属工具页签
- 新增：macOS（.app / .dmg / Homebrew Cask）与 Linux（tar.gz / .deb / AppImage）零 CGO 打包命令及三端 CI 发布矩阵
- 新增：接入 T3 Code 平台管理，支持 Clerk 会话导入与切号、Codex 与 Antigravity Provider 一键绑定、只读本地用量快照及隔离多开
- 新增：接入 Gemini Desktop 平台管理，支持 macOS 原生加密容器切号及跨平台 5 小时窗口、周限与 AI Credits 实时额度监控
- 新增：WorkBuddy、CodeBuddy 与 Trae 切号支持可选保留历史会话与工作区上下文，CodeBuddy 新增终端账号跟随钩子与国内版微信开发者工具扫码登录
- 新增：Qoder 启用国内版 IDE 与终端 CLI 联动及便携数据目录识别，Codex、Copilot 与 Grok 支持 OpenCode V2 与 Hermes 凭据同步及 OpenClaw 异常配置自愈
- 优化：全面完善 macOS、Linux 与 Windows 三端原生适配，支持 macOS 标准菜单栏快捷键与隐藏 Dock 图标、Linux Wayland 窗口聚焦及多终端兼容、跨平台统一系统托盘、Windows 便携版压缩包与三端自动更新分发
- 修复：修正 macOS Keychain 精确读写与防重复弹窗冷却、Linux KDE 密钥库回退、Antigravity macOS 共享宿主切号及打包态前端资源路径识别问题

## v0.1.76 (2026-12-07)
- 新增：适配 GitHub Copilot、Windsurf（含 Devin Auth 2026-04+）、Zed、Grok CLI（含 API Key 与终端多开）、CodeBuddy（国内/国际双区与 CN 签到）、ZCode（BigModel/Z.ai 双区与 AES-256-GCM 凭据加密）和 MiniMax Code（CN/EN 双区与每日签到）七大独立 AI 平台，默认收录于工具箱按需固定。
- 优化：WorkBuddy 新增国际版（WorkBuddy AI）独立分区支持，保持国内/国际数据目录、加密切号、自动守护与 CN 签到严格隔离。
- 优化：任务栏 AI 监控配置与 cockpit-tools 多平台备份导入全面数据驱动化，支持全部 14 个 AI 平台动态图标展示与一键无损迁入。

## v0.1.75 (2026-12-07)
- 新增：Codex 工具栏新增「一键唤醒」入口与双引擎唤醒弹窗，首选本机官方 Codex CLI 沙盒真机唤醒（未安装时支持免 Node.js 一键自动下载校验安装），备选 API 直连模式，支持按 5h 额度排序筛选并自动刷新配额
- 修复：Codex 账号卡片、紧凑/列表视图与概览浮窗主标题优先显示账号邮箱，避免与下方工作区名称重复显示
- 移除：彻底移除无界扩展（Boundless）模块及相关配置同步项，精简应用体积与后台运行态

## v0.1.73 (2026-12-07)
- 优化：移除高风险、不稳定的第三方网页模拟自动签到与隔离登录窗口，羊毛雷达聚焦已内置明确协议的 AI 平台每日签到聚合（如 WorkBuddy、Trae、Qoder）、全网羊毛情报追踪、DPAPI 加密免费 Key 保险箱与独立代理池
- 优化：升级保留原有情报收藏、免费 API Key 保险箱与代理池数据，旧版「自动签到工坊」入口记忆自动平滑回落至今日总览页
- 新增：Codex 账号卡片、AI 总览与任务栏快捷浮窗新增订阅有效期剩余天数展示，按有效、临期与已到期分色高亮并支持悬停查看精确到期时间与剩余时长
- 优化：升级 Codex 工作区订阅到期时间同步逻辑，优先读取工作区订阅记录并兼容从登录凭据直接提取，降级为免费套餐时自动清理过期日期
- 修复：任务栏 AI 额度胶囊与快捷切号浮窗的平台切换支持持久化记忆，彻底解决重启后总是重置回 Codex 的问题（点击切换与滚轮切换均自动复现）
- 优化：全量补齐网络雷达与性能浮窗、AI 总览搜索、用量事件搜索、切号历史/回收站/分组/标签/刷新策略/备份导出/启动配置弹窗、自动唤醒历史、羊毛雷达及设置诊断与 WebDAV 的操作痕迹持久化与重启复现
- 优化：WebDAV 云同步与本地加密备份全面支持操作现场记忆的增量合并与完整覆盖还原，并自动剥离本机路径、本机网卡名与悬浮坐标以防跨机同步污染
- 新增：构建期架构门禁强制校验用户操作痕迹持久化、禁止绕过数据库直写浏览器存储、自动隔离本机路径项并拦截未消费的废弃记忆键
- 优化：本地用量记录扫描与额度校准改为启动及导入账号后在后台静默自动执行，不再自动弹窗打扰，仍可在工具栏「...」更多菜单中随时手动触发与归并记录

## v0.1.72 (2026-12-07)
- 修复：羊毛雷达切换到自动签到工坊或重启应用时因状态订阅死循环导致整窗白屏且重装无法恢复的问题
- 增强：主窗口与各业务模块统一接入渲染异常隔离边界，单页异常可就地重试或返回工具箱，不再击穿整窗

## v0.1.71 (2026-12-07)
- 优化：任务栏快捷切号浮窗顶栏切换平台时自动将选中项居中显示，并新增左右溢出滚动箭头与鼠标滚轮横向滚动，方便快速浏览和切换隐藏的平台标签
- 优化：账号卡片仅展示报错信息且无内联操作时，改为在卡片右上角显示圆形红色感叹号图标并在悬停时展示具体异常原因，保持卡片布局整齐
- 优化：WebDAV 云端快照恢复确认弹窗切换「完整覆盖」时，将风险提示移至底部操作栏左侧，避免弹窗正文跳变与高度变化
- 修复：右键系统托盘彻底退出时，托盘图标残留及后台服务串行等待导致退出缓慢的问题，现已实现图标与窗口即刻消失并并行有界收口
- 优化：全面提速 AI 用量统计弹窗与本地日志扫描，支持增量缓存平滑迁移、静态数据库零拷贝直读、多核并发解析与秒开预索引，消除长时间骨架屏等待。
- 优化：Go 后端数据库引入 WAL 读写分离连接池，跨平台刷新、客户端对账、多开实例探测、系统端口扫描、文件占用排查与羊毛雷达均升级为并发调度，整体页面加载与操作响应大幅提速。
- 优化：独立用量统计弹窗启动不再阻塞拉取全平台总览并去重在途请求，切换账号与币种时界面更跟手流畅。

## v0.1.70 (2026-12-07)
- 优化：更新日志改为按待发版本多条累积展示，发版时完整呈现本轮全部改动，不再只剩最后一条
- 优化：规范更新内容为简洁分点短句，去除开发者源码路径与冗余实现细节，提升更新弹窗可读性
- 优化：羊毛雷达自动签到工坊改为零表单极速托管，粘贴网址或点击热门站点即可自动识别站点协议与签到配置，仅需在安全窗口登录一次即自动接管并试跑签到
- 新增：免费 Key 保险箱支持单框智能粘贴收纳，自动识别主流平台与可用免费模型，并支持从已登录公益站一键同步 API Key
- 优化：全网羊毛雷达的一键托管与领并存 Key 流程改为轻量一步引导，高级参数与手动配置统一收进更多菜单
- 优化：任务栏快捷切号浮窗点击刷新后，在当前正在刷新的账号卡片及列表对应行实时显示小型加载状态，该账号刷新完成后自动结束
- 修复：本地 5 小时实时额度推算将刷新后新增消费混入预算分母导致扣减偏慢或与远端偏差过大的问题
- 修复：多账号空闲刷新占满校准记录挤掉活跃 5 小时检查点，以及未归属历史截断误拉低 5 小时预算记忆的问题
- 修复：多模型池账号卡片周额预估被未使用池先验覆盖导致分子分母口径不一致的问题，改为优先展示活跃池或合并多活跃池总额
- 优化：额度校准在实测样本充足后显著弱化先验约束并引入 5 小时与周额同步跌幅比例互校验，悬浮卡片与配额详情同步展示实测采样段数与反推依据
- 修复：开机自启实时核验 Windows 启动项状态并支持路径漂移自动修复、系统禁用提示、登录早期托盘重试补挂与卸载清理
- 新增：开机自启支持自由切换「启动后静默驻留托盘」或开机直接显示主窗口
- 优化：重新设计设置页，将原「托盘与源」更名为「常规」并调整为默认首屏，升级外观实时预览与诊断日志筛选复制体验

## v0.1.69 (2026-12-07)
- 移除侧边栏导航项右键快速移除的提示文案与交互逻辑，侧边栏项的固定与移除统一由百宝箱工作台管理；清理 SideNavItemButton、SideNav、ShellPage、ShellContracts、ShellSpecs、shellStore、index.ts 中的右键移除状态与样式定义并更新 SideNav 单测（涉及 web/packages/app/shell/src/{SideNavItemButton,SideNav,ShellPage,ShellContracts,ShellSpecs,shellStore,index}.ts* 及 __tests__/SideNav.test.tsx）

## v0.1.68 (2026-12-07)
- 重构本地额度扫描恢复、跨端断层周额校准与按账号独立配置持久化：修复彻底卸载重装后多账号切号时间线丢失及误锁导致本地额度归零、跨设备断层拉偏周额预测，以及统计窗切换时间范围/Tab未按账号独立联动外层卡片与未持久化的问题；新增冷启动后台轻量探针与确认弹窗、总览与单平台顶部三点常驻扫描校准入口、四级强证据历史归属回溯（多开隔离目录/客户端日志/窗口起点指纹/凭据时间戳+手动一键归并）、防并发跨端污染的经验贝叶斯四级层次周额校准与断层费用补算、Codex字节偏移增量解析、SQLite按账号独立用量配置表与卡片/任务栏实时联动、全工作台弹窗Tab痕迹持久化及备份/WebDAV跨机同步（涉及 backend/internal/ai/{spi,store,usage,runtime,transfer}、backend/internal/desktophost/usage_window.go、backend/internal/feature/{antigravity,codex,qoder,workbuddy,trae}、web/packages/ai/{sdk,usage,workbench}、web/packages/feature/ai-overview-ui）

## v0.1.67 (2026-12-07)
- 新增独立自治业务模块「羊毛雷达（freebies）」，划归侧边栏底部「系统工具」分组（系统工具下方、百宝箱上方），打通全网免费额度情报发现、纯 Go + 隔离 WebView2 双引擎安全自动签到、免费 API Key 加密保险箱与全站签到/托盘/WebDAV 同步闭环。实现要点：1）核心与宿主层新增 core/contract/freebies_ports.go 倒置契约、desktophost/freebies_session_{window,probe}.go（基于 mygo.NewSession 实现单站点多账号物理隔离 WebView2 会话与 Untrusted 强沙盒，支持捕获含 HttpOnly 在内的 Cookie 与 localStorage，遇 Turnstile/CAPTCHA 或登录失效立即暂停交人工绝不绕过）及 ai/runtime/checkin_summary.go 零平台硬编码签到聚合；2）后端新增 feature/freebies（SQLite 专属 8 表、DPAPI+AES-256-GCM 密文存储、aihot.news/free-tokens.md 与自定义订阅源 gzip+ETag 304 解析与 Diff、Chrome/Edge cURL bash/cmd 一键导入、NewAPI/OneAPI/WebView2 预设模板、独立代理池 HTTP/SOCKS5H、后台随机错峰时间窗与连续鉴权失败熔断、免费 API Key 轻量探活与接入片段复制、系统托盘进度贡献及本地加密备份/WebDAV 跨机重封同步）；3）前端新增 @mote/feature-freebies-ui（SplitWorkbenchLayout 5 大工作台与弹窗、Scoped Zustand Store + SSE 实时同步、OperationTrace 现场记忆与 Ctrl+K 快捷命令），并完成 desktop-app、settings-ui、domain 与 mote-cli 架构门禁注册。涉及文件：backend/internal/core/{contract/freebies_ports.go,persistence/operation_trace.go}、backend/internal/desktophost/freebies_session_*.go、backend/internal/ai/runtime/checkin_summary.go、backend/internal/feature/freebies/**、backend/internal/app/background/{feature_contracts.go,runtime_graph.go,webdav_port.go,rpc_core.go}、backend/internal/feature/{webdav/types.go,settings/backup_import.go}、backend/cmd/mote-desktop/main.go、backend/internal/cli/{arch_web_check.go,arch_scope_check.go}、web/packages/feature/freebies-ui/**、web/packages/{core/persistence,domain,desktop-app,feature/settings-ui}/** 及 tsconfig/package 配置。
