# CHANGELOG

本文件记录 Mote 变更与发布说明，遵循以下规则：
- 日常开发中的实质性仓库改动，交付前都必须同步追加到“下一个待发版本”章节（多 AI 并行 `--scope <id>` 隔离分支在合入 `main` 时统一补录）。
- **版本号唯一取值方式**：执行 `go -C backend run ./cmd/mote-cli changelog next-version` 获取目标版本号（算法 = `version.properties` 的 `version` 递增并跳过任何含数字 `4` 的版本，与发布脚本一致）。**禁止自行 +1 推算，禁止以本文件顶部版本号为基准**。
- **唯一写入通道（待发累积，不提前跳号）**：使用 `go -C backend run ./cmd/mote-cli changelog add "<条目1>" "<条目2>" ...` 写入；脚本负责自动定位或创建“下一个待发版本”章节并持续追加条目（**不修改 `version.properties`**），避免未发版时频繁跳号或把多次变更挤成一条。
- **结构校验**：提交或推送前执行 `go -C backend run ./cmd/mote-cli changelog check`（校验标题唯一、严格降序、顶部版本为当前版本或下一个待发版本、副版本文件与 `version.properties` 同步、章节非空且根文件不超过 10 节）。
- **自动归档**：根目录 `CHANGELOG.md` 仅保留最新 10 个版本记录；更早版本按 `v<major>.<minor>` 自动分卷归档在 `docs/changelog/` 目录。
- **发版联动**：`go -C backend run ./cmd/mote-cli release publish-release --bump-version`（或双击 `docs/installer/a_publish_release.bat`）会自动封版推进 `version.properties` / `mygo.config.ts` / `web/package.json`，并完整读取待发章节累积的全部条目作为 GitHub Release 与热更新弹窗说明；若走 GitHub Actions 手动发版（`--no-bump`），提交前先执行 `go -C backend run ./cmd/mote-cli changelog bump` 完成封版。
- **面向用户的写作规范**：更新日志直接展示给软件用户，必须用中文按功能点拆分为简洁短句（推荐 `新增：...` / `优化：...` / `修复：...`，每条 1 句话），严禁堆砌源码文件路径、内部符号名或长篇技术细节；禁止修改已有的历史版本标题。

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

## v0.1.66 (2026-12-07)
- 功能与交互升级：全面补齐软件内全部配置与操作路径的持久化及 WebDAV/本地加密同步闭环，并将任务栏 AI 额度默认样式改为「超紧凑微点」且置左显示。实现要点：1）核心 OperationTrace 引擎支持按命名空间声明动态前缀（DynamicPrefixes），修复 ai.tab_filter_* 写入 SQLite 被静默丢弃的问题，新增各平台子标签（ai.sub_tab_*）、用量窗口周期与标签、设置备份子页、性能浮窗排序及全局文件/保存对话框默认目录（shell.last_file_dir/shell.last_save_dir）持久化；2）WebDAV 云同步与本地加密备份统一覆盖任务栏监控配置、AI 代理池与绑定、设备指纹库与绑定、多开实例配置、每日签到计划、无界偏好与全量操作路径现场记忆，恢复时保留本机显式自定义路径并自动承接缺失路径，且通过 trace.updated 广播实现前端零重启实时刷新；3）将任务栏 AI 额度样式默认改为「超紧凑微点（compact）」并在设置页与原生右键菜单置左/置前。涉及文件：backend/internal/core/{contract,persistence}、backend/internal/ai/{spi,store,transfer,runtime}、backend/internal/feature/{systools,boundless,settings,webdav,codex}、backend/internal/app/background/{webdav_port.go,rpc_core.go}、backend/internal/desktophost/taskbar_overlay_menu_windows.go、web/packages/{core/persistence,domain,ai/sdk,ai/usage,ai/workbench,app/shell,desktop-app,feature/systools-ui,feature/settings-ui}。

## v0.1.65 (2026-12-07)
- 大重构后全量功能与 UI 细节深度还原（保持微内核 SPI 零平台泄露与 1:1 自治分包架构不变）：补齐用量引擎未归因哨兵/cache-drop/ErrorsOnly+重试展开/促销价到期自动切回与 Frankfurter 备用汇率、7 平台用量校准与 AG 在线 Markdown 价目刷新；恢复全平台切号历史落盘、AutoGuard 权威锚点与 <= 阈值/180s 冷却、Codex/Trae 账号级代理隔离与防降级托管备份及 Cockpit 通用迁移明文导出（带强制风险确认门禁）；还原多开实例命令行存活探测、扩展目录隔离、全量合规预检、ResetProfile 保留快捷键并清理旧出口元数据及启动异常回环桥防泄漏；恢复 1 分钟自动签到巡检、Codex 定时唤醒、智能刷新漂移退避、Antigravity 三端对账/CLI 自动建目录、Codex 指定重启路径/Rollout 磁盘缓存与 WorkBuddy 冷启动解密对账；通过 TaskbarQuotaCapable SPI 还原 7 平台对称双行任务栏配额胶囊与托盘推荐二级排序，并完成刷新策略预设分平台联动与 12 项前端 UI/交互还原（OAuth 重授权直跳外部浏览器、AutoGuard 输入防抖、弹窗重开草稿刷新、代理默认绑定透传、WorkBuddy 临期预警与签到直达、过期窗口前端即时恢复、独立窗口 Store 释放等）。改动目录：backend/internal/ai/{spi,store,usage,runtime,automation,instances,transfer,tray}、backend/internal/feature/{antigravity,codex,workbuddy,trae,qoder,kiro,cursor}、web/packages/ai/{sdk,usage,workbench}、web/packages/feature/{ai-overview-ui,antigravity-ui,codex-ui,workbuddy-ui}。

## v0.1.63 (2026-12-07)
- 将 GitHub Actions Release 工作流调整为仅 `workflow_dispatch` 手动触发，移除 `push tags: v*` 自动触发，避免本机执行 `mote-cli release publish-release` 创建发布标签后误触发云端校验失败（tag 版本错配 / 未配置 `MYGO_UPDATER_PRIVATE_KEY`），并同步提交 `v0.1.63` 版本清单；改动文件：`.github/workflows/release.yml`、`version.properties`、`mygo.config.ts`、`web/package.json`、`CHANGELOG.md`、`docs/changelog/CHANGELOG-v0.1.md`

## v0.1.62 (2026-12-07)
- 移除全量账号池后台串行巡检（全平台）的 10s 档位及相关秒级配置、风控最小间隔参数与 Antigravity 缓存缩减逻辑，恢复为关闭 / 30m / 60m / 120m（autoRefreshMinutes），保留手动指定账号立即刷新优化；改动文件：backend/internal/ai/spi/types_settings.go、backend/internal/ai/hostenv/risk_guard.go、backend/internal/ai/automation/{coordinator,phased_refresh_test}.go、backend/internal/feature/antigravity/{quota,antigravity_test}.go、web/packages/ai/sdk/src/{types/infra,quickView}.ts、web/packages/ai/workbench/src/dialogs/{QuotaRefreshStrategyDialog,QuotaRefreshStrategySections}.tsx 及相关单测

## v0.1.61 (2026-12-07)
- 为全量账号池后台串行巡检（全平台）新增 10s 高频巡检档位，并消除手动刷新指定账号的额外延迟；实现：在 QuotaRefreshStrategySettings 新增向后兼容的 autoRefreshSeconds 字段与 AutoRefreshInterval 解析，在 RiskGuard 与 Antigravity 缓存 TTL 中按配置动态适配 10s 巡检节拍（429 风控退避仍严格生效），同时取消手动批量指定账号刷新（batch_refresh）的抖动等待、隔离强制刷新单飞键防止被后台非强制刷新吞并，并将手动单账号刷新后的次级用量同步与全平台总览广播异步化且单次构建返回平台快照；改动文件：backend/internal/ai/spi/types_settings.go、backend/internal/ai/hostenv/risk_guard.go、backend/internal/ai/automation/{coordinator,phased_refresh_test}.go、backend/internal/ai/runtime/{runtime,snapshots,rpc_handlers,runtime_test}.go、backend/internal/feature/antigravity/{quota,antigravity_test}.go、web/packages/ai/sdk/src/{types/infra,quickView}.ts、web/packages/ai/workbench/src/dialogs/{QuotaRefreshStrategyDialog,QuotaRefreshStrategySections}.tsx 及 web/packages/ai/workbench/src/__tests__/ai-workbench.test.tsx
