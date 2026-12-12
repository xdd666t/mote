# Changelog Archive (v0.1)

## v0.1.100 (2026-12-10)
- 修复：Antigravity 刷新账号卡片时因身份校验日志缺失导致订阅套餐仍停留在 FREE、无法同步更新为 PRO 或 ULTRA 的问题

## v0.1.99 (2026-12-10)
- 修复：Antigravity 刷新账号卡片时通过官方 agy CLI 同步最新订阅等级与可用模型列表，解决账号升级后右上角仍显示旧套餐标签的问题
- 修复：刷新单张账号卡片与本地会话落盘时同步清除用量缓存并强制重算，解决卡片底栏本轮费用、Token 与预测周额延迟不刷新或与明细不一致的问题

## v0.1.98 (2026-12-09)
- 修复：Antigravity CLI 登录报错时错误显示账号验证操作。
- 优化：Antigravity 账号异常时精简卡片状态提示。
- 优化：Antigravity 账号错误提示显示 CLI 返回的原始信息。

## v0.1.97 (2026-12-09)
- 修复：Antigravity 账号因 agy CLI 需重新登录或配额刷新失败时统一归类为「异常」状态，并直接提供「重新授权」操作入口

## v0.1.96 (2026-12-09)
- 修复：Gemini Desktop Google OAuth 登录与本机导入账号刷新时优先匹配桌面端内置客户端凭据，解决误匹配内部客户端导致 403 restricted_client 与缺少 client_secret 报错的问题。
- 优化：移除 Antigravity 自动切号与定时唤醒功能，保留手动切号及状态栏推荐
- 优化：Antigravity 配额查询强制锁定仅通过官方 agy CLI 执行，移除内部接口直连与回退

## v0.1.95 (2026-12-09)
- 优化：点击应用升级弹窗外部遮罩时不再误关弹窗
- 修复：macOS 端 Gemini Desktop 本机扫描导入或刷新时自动从应用包体及 Spotlight 定位探测 OAuth 客户端凭据，避免提示未配置凭据而无法拉取额度。
- 修复：Gemini Desktop 账号未拉取到配额或订阅等级为空时不再误标为 FREE，改为展示「未知」，并统一套餐等级映射与 PLUS 筛选匹配。

## v0.1.93 (2026-12-09)
- 优化：移除账号工具栏「配置」按钮上的数字角标展示，保持界面简洁。
- 优化：将配置面板「自定义标签」筛选改版为已选「含 / 不含」胶囊 + 加号按钮，并将「包含 / 排除」切换收拢至点击加号弹出的标签选择弹窗中。
- 优化：Codex 降智检测单账号总超时放宽至 15 分钟并新增 5 分钟无输出卡死保护，避免高推理强度生成长内容被误杀。
- 优化：Codex 降智检测超时失败时保留并展示卡死阶段与最后状态诊断，同时约束沙盒仅直出目标正文、不调用外部工具或搜索。
- 修复：通过 Mote 切号或重启 Antigravity 客户端时，若本机已启用 Agy Powertools 插件会自动补齐调试端口参数，避免每次启动误弹升级重启提示

## v0.1.92 (2026-12-09)
- 新增：Codex 账号页配置按钮左侧新增「降智检测」入口，支持弹窗配置题库与多账号对比，关闭弹窗后自动收起为左下角悬浮进度胶囊
- 新增：集成官方 Codex CLI 只读沙盒隔离的降智基准题库（含鹈鹕 SVG 动画沙盒预览、ModelTrace 三轮数字指纹、遗传推理及逻辑代码评测）
- 新增：支持降智检测结果沙盒隔离预览、单条失败重测与本地 7 天历史记录管理（支持自定义保留天数与手动清理）
- 新增：Codex 降智检测结果支持单账号一键打标或清除「降智」标签，并支持对客观异常项或全批次一键打标与清理
- 优化：各 AI 平台工具栏「配置」弹窗改版为固定顶底栏与分层卡片布局，新增标签「包含 / 排除」双模式筛选、工具栏生效计数徽标与底部一键移除条件条（同步作用于总览与托盘推荐）
- 优化：AI 平台配置弹窗中的账号状态筛选（全部 / 健康 / 异常）显示对应账号数量

## v0.1.91 (2026-12-09)
- 修复：macOS 端应用内自动更新点击立即重启后暂存更新目录被提前清理导致仍回到旧版本的问题。

## v0.1.90 (2026-12-09)
- 修复：导入与添加弹窗在 macOS 端点击本机导入按钮时按钮重排触发重影重叠的样式问题。

## v0.1.89 (2026-12-09)
- 优化：自动切号候选账号池弹窗按 ULTRA → PRO → FREE 排序并默认不自动勾选 FREE 账号，支持按套餐、分组（含未分组）与标签组合筛选。
- 修复：候选账号池弹窗在后台刷新时意外重置分组筛选的问题，并修复 Gemini Desktop 本机一键导入时因代理未生效或包内 OAuth 发现失败导致账号状态显示为 FREE 待刷新的问题。

## v0.1.88 (2026-12-09)
- 修复：macOS 端 WorkBuddy 加密密钥解析、多开实例安全存储密钥查找及 Keychain 多行/UTF-8 凭据解码与写入异常
- 修复：macOS 顶部菜单栏左键点击无法唤起 AI 快捷切号浮窗的问题，右键或 Control+点击仍可呼出完整菜单
- 修复：macOS / Linux 端 Electron 与 VS Code 系 AI 客户端及多开实例的运行态检测、安全停机与重启兼容，保护多开窗口不被主端切号误关
- 修复：macOS 热更新残留目录清理层级与防误删保护，并补齐 Linux / macOS 打包元数据、可执行权限与更准确的自更新状态提示
- 修复：Codex 跨机同步不再将本机 WSL 或客户端绝对路径同步到 macOS / Linux，避免异机切号报错
- 优化：增强 macOS GUI 环境下的 CLI 路径探测、Gemini Desktop 授权自动发现与系统代理读取，并统一三端文件定位及跨平台界面文案
- 新增：自动切号支持点击「可用候补」或「候选账号范围」打开详细候选账号选择弹窗，按分桶配额、套餐、分组、标签与健康状态搜索筛选并精准自定义接力账号池
- 优化：自动切号总开关默认关闭但下方完整接力顺位与策略配置布局始终展开，便于开启前先完成配置与预览
- 优化：自动切号新增切出防乒乓冷却、25 秒客户端重启保护与短时高频重启风暴熔断，并为 Antigravity / Codex 候选筛选补齐阈值防抖安全余量与实时推算校验
- 修复：Antigravity 切号重启保留动态调试端口参数消除外部插件重启冲突，修复会话增量监听重复上报历史限流错误及关闭紧急旁路冷却未生效的问题

## v0.1.87 (2026-12-09)
- 修复：解决 macOS 端热更新归档缺少顶层应用包导致安装报错的问题，恢复应用内原地自动更新
- 修复：补全 macOS / Linux 端 Antigravity 客户端 OAuth 自动发现、本机登录态与 CLI 凭据检测及运行状态识别，修复无法导入本机账号的问题

## v0.1.86 (2026-12-09)
- 优化：全面收敛为统一重启切号模型，移除免重启热切、仅写盘切号及切号重启开关等易引发串号或状态回刷的冗余模式，后台自动切号在客户端未运行时静默同步凭据而不弹窗
- 优化：重构自动切号耗尽前预测与本地增量感知引擎，新增 3 分钟滑窗短时燃速、高速消耗动态提前安全垫、8 秒单步边界极速重启（低额紧急抢切）与 Antigravity 非严格 CLI 模式下的极速直连预核验，避免额度撞 0% 打断原生续跑
- 优化：升级 Windows 客户端停启为真进程树递归清零并自动保护多开隔离实例，同步实现 Antigravity 凭据并发写盘、后台自动切号不抢占前台焦点，以及 Windsurf / Copilot / CodeBuddy / Qoder 的键级轻量快照
- 优化：切号后任务续跑升级为原生续跑实证观测闭环，优先核验客户端原生续跑推进，仅在确认停滞时触发 CLI 兜底接力
- 修复：修复 Antigravity 与 Codex 对账漂移校验失效、1% 封底导致归零紧急核验不触发、冷启动 Claude 预算先验偏高、备用号预热提前量不足及重启后就绪探测命中旧缓存卡顿的问题

## v0.1.85 (2026-12-09)
- 新增：自动切号引擎升级为系统内核级实时文件监听与本地限流信号嗅探，支持黄区提前预热备用号令牌与高置信度零等待直切。
- 新增：自动切号支持「回合结束切（默认） / 免重启热切 / 立即重启」三档执行模式，活跃生成回合不再被中途腰斩，未启动桌面端时自动走毫秒级热切。
- 新增：自动切号面板接入后端权威接力顺位、备用号预热就绪标记与「演练」检测能力，并默认开启切号后任务自动续跑。
- 优化：重构自动切号 Tab 界面布局，主开关置顶、移除冗余保存按钮、关闭时彻底折叠、默认收起高级护栏，统一全平台操作结构。
- 优化：切号前快照升级为键级 SQLite 增量快照并改用原生进程优雅退出与外设并发同步，显著降低磁盘读写与切换黑屏耗时。
- 修复：解决部分平台切号面板覆盖高级护栏配置、Antigravity 失效阈值项与默认开关错配、活跃号异常或归零未及时接管、任务续跑误判与隐私脱敏遗漏等问题。

## v0.1.83 (2026-12-08)
- 优化：移除自动更新弹窗下载阶段进度条，避免状态切换时弹窗高度跳动
- 新增：平台子页签「守护」更名为「自动切号」，并将 Codex 与 Antigravity 的「定时唤醒」拆分为独立子页签
- 新增：自动切号支持实时下一棒接替队列推演、防浪费优先（FEFO）/满血续航/列表顺序三种选号策略、指定账号池范围及切号防抖与最低起跳余量等高级护栏
- 新增：Codex 与 Antigravity 支持自动切号后任务自动续跑，可优先续跑原会话或在跨号隔离时自动无损交接并附带 Git 变更清单，内置连续接力熔断保护
- 优化：自动切号引擎升级为多候选顺位 Failover 与失败候选临时隔离，切号冷却默认降至 30 秒且仅在切号成功后生效，配额归零支持紧急旁路
- 优化：为未开启本地实时推算的平台补齐进程感知自适应监测，客户端休眠零请求、运行中按余量动态提频，并加速 Windows 客户端关停与切前快照落盘
- 优化：补齐 WorkBuddy 自动切号策略界面配置，自动隐藏不支持配额切号平台的无效入口
- 修复：Antigravity 低额预核验被缓存拦截及冗余 CLI 查询拖慢决策的问题，以及 Codex 候选账号跨重置点未恢复满血与临界阈值漏触发的问题
- 修复：云端自动发版与持续集成流水线因测试环境缺少提交身份配置而失败的问题
- 优化：重构三端云端自动发版为并发交叉编译与草稿原子发布架构，消除残缺版本与更新清单短暂不可用窗口并大幅缩短发布耗时
- 优化：云端与本机发版流程升级为原子标签推送与并发重试上传，提升发版稳定性
- 新增：切号后任务自动续跑的连续接力熔断上限支持自定义次数（1~100 次）

## v0.1.82 (2026-12-08)
- 修复：本机一键发版会先推送版本提交再创建发布，避免云端发版流水线因版本号不一致而失败
- 修复：后台热更新完成但尚未重启应用时，切换页面偶发出现动态模块加载失败异常的问题
- 优化：禁止桌面端缓存陈旧入口页面并在静态模块加载异常时支持自动重载恢复，修复异常卡片重试按钮失效的问题
- 优化：重塑多账号卡片画布景深、描边投影与当前激活卡高亮层次，并将卡片「切号」按钮降噪为中性描边悬停高亮，大幅提升多账号场景下的扫读清晰度

## v0.1.81 (2026-12-08)
- 优化：账号状态统一为「健康」与「异常」两种，移除低额、待处理、临期状态及对应筛选项
- 优化：总览摘要与命令行统计同步改为健康/异常口径
- 修复：账号筛选中多选标签改为命中任一即可，不再要求同时包含
- 优化：README 移除羊毛雷达多余措辞，只描述功能
- 优化：Codex 一键唤醒弹窗宽度增加四分之一
- 修复：批量签到把「今日已签」误判为失败的问题，签到结果统一区分新签、已签、失败
- 优化：批量签到进度条分别显示新签、已签、失败数量，并修复进度计数始终为 0 的问题
- 新增：批量配额刷新进度条左侧图标改为「终止」按钮，点击即可中止当前刷新，已刷新的账号保留结果
- 优化：批量签到进度提示固定显示在批量刷新进度上方，两者互不覆盖、互不挤占
- 新增：批量签到进度条支持终止；一键补签、全部探活、同步情报、全部检测代理、本地记录扫描与归属重建都新增「终止」按钮
- 优化：弹窗顶部仅有单个分段标签时，标签组在标题与关闭按钮之间水平居中
- 修复：用量悬浮提示中「实测高置信校准」等校准来源文字被挤压换行的问题
- 优化：用量悬浮提示移除冗余的校准来源文字，仅保留校准依据说明

## v0.1.80 (2026-12-08)
- 优化：完善 Windows、macOS 与 Linux 三大平台云端自动发版流程，支持标签自动触发、一键云端触发及三端热更新说明同步

## v0.1.79 (2026-12-08)
- 优化：完善 T3 Code Provider 绑定与本地用量查询的强类型接口契约，并同步更新 16 平台架构协作文档
- 修复：修正 Linux 与 macOS 启动独立客户端及子进程时大小写代理环境变量残留问题
- 修复：支持无图形界面 Linux 环境下正常执行桌面端冒烟自检
- 优化：大幅提升桌面冷启动与 AI 总览首屏加载速度，改用原生系统接口探测商店版客户端并共享进程快照。
- 优化：全面加速 AI 用量统计、实时配额推算与本地会话日志扫描，消除活跃会话整库临时拷贝与高频重复写盘。
- 优化：降低后台静默驻留与任务栏网速状态胶囊的 CPU 及内存开销，关闭窗口后停止无效广播并启用分层脏区绘制。
- 优化：加速系统工具性能雷达、网络雷达、端口透视与单文件解除占用扫描响应。
- 优化：按窗口、页面与弹窗粒度拆分前端资源并暂停隐藏态浮窗轮询，显著加快任务栏浮窗与主界面唤醒速度。

## v0.1.78 (2026-12-07)
- 修复：全面排查并移除微信开发者工具扫码授权中的硬编码应用标识，改为动态发现并消除密钥扫描告警
- 修复：修正 AI 切号、实例启动与签到场景下账号代理未透传、刷新报错覆盖旧额度以及自动切号阈值边界误判问题
- 修复：修复 Windsurf 积分倍率、Trae 隐藏配额包、Qoder/Kiro/Zed/Grok/ZCode/Gemini 403 误标失效与 T3 Code 回采反转等多平台缺陷
- 优化：打磨 Antigravity 周限额联动门控、ULTRA 5X/20X 套餐标识、agy CLI 环境隔离与错误诊断及最新模型计费表
- 优化：升级 CodeBuddy v5.9 分类资源包与 24h 临期提醒、WorkBuddy 跨账号工作区重绑、Codex/MiniMax 单次刷新令牌并发保护
- 优化：补齐 Grok 产品维度配额、Kiro 多项资源明细、Gemini Desktop gRPC 协议回退及全平台 429 限流退避与跨平台进程识别
- 优化：重构中英双语项目首页文档与 6 张通透亮色纯矢量视觉展板，突出三端状态栏融合、零反代本地算额、多平台生态、羊毛雷达及工程克制架构
- 优化：AI 工作台更多菜单合并「管理账号分组」与「管理自定义标签」为单一入口，打开「分组与标签」弹窗即可在顶栏 Tab 间切换并记住上次页签与平台
- 优化：将「一键读取本机全部客户端」收纳至「导入与添加」弹窗的「本机读取」页签，并精简更多菜单分组与行距
- 优化：AI 中心设置、导入与添加、备份与导出、多开实例编辑及分组标签弹窗均将 Tab 上移至顶栏同行显示，并移除多余说明副标题以扩展有效内容区域
- 修复：修正 Trae 地区与主机路由失效、Windsurf 登录态刷新重试与邮箱未注册提示、Qoder 国内版企业与个人额度隔离写入、Kiro 按区域路由与主积分独立统计及 Cursor 统一计费识别问题
- 修复：修正 WorkBuddy 与 CodeBuddy 资源包分页校验和终端凭据跟随同步、Codex 异常百分比误报、Grok 失效订阅覆盖与 OIDC 端点校验、Antigravity 诊断脱敏及 Gemini Desktop 仅超额积分误判零额度问题
- 优化：增强 MiniMax Code 签到前临期令牌预刷新与异常状态校验、T3 Code 并发绑定隔离与默认槽位清理，并升级全 16 个 AI 平台的端到端回归测试与构建期测试质量门禁
- 优化：收紧任务栏 AI 额度槽位标签与百分比数值间距，布局更紧凑清晰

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

## v0.1.60 (2026-12-07)
- 精简 AI 账号导出与本地托管备份体积，修复新架构导出文件较旧版明显膨胀问题；原因系重构后各平台凭据块内冗余原始计费/配额响应报文未在导出时剥离且加密前使用带缩进 JSON 与默认 6 级 gzip，现新增 hostenv.StripJSONKeys 并在 WorkBuddy/Trae/Qoder/Kiro/Cursor 插件 SanitizeExportAccount 中剥离 quotaRaw、usageRaw 等缓存字段，加密导出与回收站导出改用紧凑 JSON、gzip.BestCompression（9 级）与紧凑信封，同时为本机托管备份新增向后兼容的 gzip 压缩；涉及 hostenv/env.go、spi/types_infra.go、transfer/{crypto,service,import,transfer_test}.go 及 5 平台 plugin.go 与单测

## v0.1.59 (2026-12-07)
- 在严格保持 v0.1.51 微内核 SPI 与 1:1 自治分包零平台泄露架构不变的前提下，全量还原大重构后退化的 P0/P1/P2 UI 细节与核心业务逻辑：恢复右下角双层分阶段批量刷新进度条（当前筛选可见 + 已筛选隐藏双轨、真实账号名与零目标即时完成）、修复加密/脱敏导出为文件原生保存路径对话框与同目录离线解密器生成、对齐系统托盘筛选 JSON 字段与 ai.current_first 置顶排序、补齐 7 平台套餐筛选（Codex PRO/PLUS 与 Team/企业版、WorkBuddy 24h 临期与中文套餐映射、5 平台先验预算与默认变体项）、消除总览进设置/刷新策略/搜索与独立用量窗策略桥异步竞态并保留自定义策略独立存档、完整还原 Codex 后台巡检套餐过滤/消费驱动刷新卡片与双平台防叠加实时外推引擎（含 10MB 轮转 JSONL 调试日志、跨重置虚拟起点、安全封底与跨端反污染）、恢复前台切回智能刷新与视图/置顶/筛选跨窗 Trace 持久化、恢复 Antigravity 紧凑与列表视图内联操作按钮及实例编辑器内联指纹预览，并补齐前后端全量回归单测；改动文件：backend/internal/ai/{spi,usage,tray,automation,runtime}/**、backend/internal/app/{desktopipc,background}/**、backend/internal/feature/{antigravity,codex,workbuddy,trae,qoder,kiro,cursor}/**、web/packages/ai/{sdk,usage,workbench}/** 及 web/packages/feature/{ai-overview-ui,antigravity-ui,codex-ui,workbuddy-ui,trae-ui,qoder-ui,kiro-ui,cursor-ui}/**。

## v0.1.58 (2026-12-07)
- 常规体验优化与问题修复

## v0.1.57 (2026-12-07)
- 1:1 还原 2f31a4b 精调 AI 全套界面样式与布局并恢复 cockpit-tools 数据导入：保留 v0.1.51 微内核 SPI 与 1:1 自治包零平台泄露架构，完整恢复单行 PlatformToolbar（账号/多开/守护三标签、筛选预设浮层、视图切换）、7 平台卡片/紧凑/列表与详情/守护/联动视图、AI 总览双栏卡片与任务栏浮窗（含固定同步）、独立用量窗口与 Kiro Credits 账本、全套弹窗（含 BackupExportDialog 双标签与 Mote v2 加密脱敏），后端新增 cockpit-tools ZIP/JSON 多平台无损导入与分组同步（cockpit.go、7 平台 SPI 声明及 cockpit_import_test.go），改动覆盖 backend/internal/ai/**、backend/internal/feature/{antigravity,codex,workbuddy,trae,qoder,kiro,cursor}/**、web/packages/ai/{sdk,usage,workbench}/** 及 web/packages/feature/{ai-overview-ui,antigravity-ui,codex-ui,workbuddy-ui,trae-ui,qoder-ui,kiro-ui,cursor-ui}/**。

## v0.1.56 (2026-12-07)
- 修复 Antigravity 账号经 agy CLI 查额后套餐等级全部显示 FREE 的问题：因微内核重构后 DailyURL 误指向 sandbox 且 agy CLI usage --json 不返回套餐字段、CLI 成功路径又未补调 loadCodeAssist，导致新入库或重导账号缺失 subscriptionTier 并连带误判预算与智能刷新阈值；现将 DailyURL 恢复为 daily-cloudcode-pa.googleapis.com，在非严格模式下缺套餐或手动强刷时复用新鲜令牌轻量调用 loadCodeAssist 补齐 SubscriptionTier/TierID/ProjectID（失败不阻断 CLI 查额），同步补全导入层顶层 tier_id 识别归一化与投影 5X/20X ULTRA 展示（改动：backend/internal/feature/antigravity/{plugin.go,quota.go,types.go,antigravity_test.go}）

## v0.1.55 (2026-12-06)
- 全局清理「工坊」命名并移除 README 未收录的遗留功能与死代码：将百宝箱、侧边栏、命令面板、全局投递及后端/文档中的通用「工坊」统一替换为「功能」或「模块」，将「无界工坊」统一更名为「无界扩展」，同步清理已退场的文件暂存箱残留文案与 OutputActionBar、未使用的文本智能嗅探（smartSniff）、MCP 导入导出空字段、useAvailabilityQuery 及 host.moveToTrash 死 RPC，并更新设置页过时描述（改动：web/packages/{app/shell,app/desktop-ipc,core/*,domain,desktop-app,feature/{boundless-ui,settings-ui,updater-ui}}/**、backend/internal/{app,cli,core,desktophost,feature/{boundless,settings,systools}}/**、README.md、AGENTS.md、docs/architecture/multi-ai-parallel-workflow.md、.agents/skills/mote-change-delivery/SKILL.md）

## v0.1.53 (2026-12-06)
- 恢复迁移后独立用量统计窗口的顶栏拖拽与默认窗宽撑满并移除标题栏数据源徽标：在迁移后的 @mote/ai-usage/PlatformUsageView.tsx 中移除 sourceLabel 徽标以消除标题截断，补回顶栏左右空白区 startWindowDrag 原生拖拽与双击最大化，并将正文容器恢复为 max-w-[1280px] 齐平默认弹窗宽度（改动：web/packages/ai/usage/src/PlatformUsageView.tsx、web/packages/ai/usage/src/__tests__/ai-usage.test.tsx）

## v0.1.52 (2026-12-06)
- 优化 AI 托盘/任务栏快照热路径并并行化多平台客户端对账，修复 Windows CI 竞态单测超时：原 trace.writeBatch 刷新托盘时同步串行探测全部 7 平台客户端导致慢速 runner 超过 3s 超时，现新增零进程探测的 BuildOverviewFast 供托盘/任务栏热路径消费、并行化 BuildOverview 客户端对账，并加固 background 关停与单测超时（改动：backend/internal/ai/runtime/{snapshots.go,runtime.go}、backend/internal/ai/tray/service.go、backend/internal/app/background/tray_filter_sync_test.go）

## v0.1.51 (2026-12-06)
- 重构 AI 平台全栈微内核 SPI 与 1:1 自治包架构：彻底清退遗留 feature/aihub 与 web/packages/aihub 兼容包袱，建立零平台硬编码 Go 微内核（backend/internal/ai/{spi,hostenv,store,oauth,proxy,fingerprint,instances,transfer,tray,automation,usage,runtime}）与 16 张规范化 ai_* SQLite 表及 mote.ai.bundle.v2 导出格式，将 7 大 AI 平台后端（codex/antigravity/workbuddy/trae/qoder/kiro/cursor）拆分为完全平级自治 feature 包；前端建立 @mote/ai-{sdk,usage,workbench} 可组合积木层，将 AI 总览与 7 大平台迁移为数据驱动自治 Tab 包，升级 mote-cli arch check 静态零平台泄露门禁并清除 desktophost 硬编码残留（改动：backend/internal/ai/**、backend/internal/feature/{codex,antigravity,workbuddy,trae,qoder,kiro,cursor,webdav,settings}/**、backend/internal/{app,cli,desktophost}/**、web/packages/ai/**、web/packages/feature/{ai-overview,codex,antigravity,workbuddy,trae,qoder,kiro,cursor,settings}-ui/**、web/packages/{desktop-app,domain}/**、web/{pnpm-workspace.yaml,tsconfig.json,vite.config.ts,tailwind.config.ts}、AGENTS.md）

## v0.1.50 (2026-12-06)
- 重设计 Antigravity 消费驱动智能主动刷新三档预设与安全硬冷却底线并移除旧版兼容字段：原灵敏/均衡/保守档阈值偏低且硬冷却下限仅 60s（保守 180s/12次h、5X 8%/2%），高强度编码下仍易高频触发 agy CLI 刷新；现以稳健克制方案直接重构前后端规范字段与预设矩阵（硬冷却底线提至 >=180s；灵敏 180s/10次h、5X 10%/3%·20X 6%/2%·PRO 15%/5%·FREE 20%/8%；均衡 300s/6次h、5X 15%/5%·20X 10%/3%·PRO 20%/8%·FREE 25%/10%；保守 600s/4次h、5X 25%/8%·20X 15%/5%·PRO 30%/12%·FREE 35%/15% 且默认关闭低额自动加速），移除旧版 CooldownSec/Threshold5hPct/ThresholdWeeklyPct/responsive 兼容字段并在 Antigravity 设置区接入完整分套餐阈值矩阵卡片与单测（改动：backend/internal/feature/antigravity/{types.go,usage.go,antigravity_test.go}、web/packages/feature/antigravity-ui/src/{types.ts,AntigravitySmartRefreshCard.tsx,AntigravityAccountCard.tsx,__tests__/AntigravityFeature.test.tsx}）

## v0.1.39 (2026-12-06)
- 修复任务栏监控条 AI 平台品牌图标退化为纯色圆点的问题：由于任务栏渲染器已解耦为消费 TaskbarAIPlatformQuota.GlyphLayers/GlyphScale 矢量字段而 aihub 平台描述符未下发对应 SVG 路径与缩放比，现已为内建 7 大平台补齐 GlyphLayers 与 GlyphScale 并在任务栏配额装饰链路透传（改动：backend/internal/feature/aihub/model/platform_glyphs.go、backend/internal/feature/aihub/model/platform_descriptor.go、backend/internal/feature/aihub/tray/taskbar_quota.go、backend/internal/feature/aihub/model/model_test.go、backend/internal/feature/aihub/tray/taskbar_quota_test.go）

## v0.1.38 (2026-12-06)
- 修复独立用量统计窗口顶部空白区域无法拖动及主体内容未撑满默认窗宽问题：放宽正文最大宽度至 1280px 使其在 1080px 默认弹窗下与顶栏左右精准对齐，在顶栏接入 startWindowDrag 原生拖拽与双击最大化并将 no-drag 严格收窄至导航胶囊与右侧按钮组（改动：PlatformUsageView.tsx、PlatformUsageWindow.test.tsx）

## v0.1.37 (2026-12-06)
- 优化任务栏性能与网络浮窗反馈提示：在 PopoverChrome 新增不占位的悬浮胶囊轻提示 PopoverFloatingNotice，替换 TaskbarPerfPopover 与 TaskbarNetPopover 的内联横幅，消除内存瘦身等操作引起的布局抖动

## v0.1.36 (2026-12-06)
- 精修独立用量统计窗口视觉与交互体验：全页去除生硬等宽字体改用无衬线 tabular-nums 排版与紧凑计数，统一低饱和单主色与 155° 微渐变 KPI 卡片，修复热力图 53/7 方形比例、迷你折线 non-scaling-stroke 线宽与纤细双环图，新增零延迟自定义悬浮 Tooltip、居中无割裂胶囊顶栏并修复时间筛选框文案截断（改动：UsageSurfaceTokens.tsx、UsageCharts.tsx、UsageOverviewTab.tsx、PlatformUsageView.tsx、UsageEventsTab.tsx、UsageQuotaPricingTab.tsx、KiroCreditsLedgerTab.tsx、aihub-usage.test.tsx）

## v0.1.35 (2026-12-06)
- 移除顶栏文件暂存箱与后台任务队列功能（删除 FileTrayDrawer、JobQueueDrawer、backend/internal/core/jobs 及相关 RPC/事件契约与测试，同步清理 navigation/shell/domain/boundless-ui/systools-ui 引用）

## v0.1.33 (2026-12-06)
- 界面调整：将「系统工具 → 任务栏监控」预览背景切换栏的「冷浅栏」调整至最左侧并设为浅色任务栏默认选中项（顺序：冷浅栏 / 暖米栏 / 深色栏）。改动文件：web/packages/feature/systools-ui/src/studios/TaskbarPreviewStage.tsx、web/packages/feature/systools-ui/src/studios/TaskbarMonitorStudio.tsx、web/packages/feature/systools-ui/src/__tests__/SysToolsStudio.test.tsx。

## v0.1.32 (2026-12-06)
- 交互统一：将「系统工具 → 任务栏监控」预览胶囊（TaskbarPreviewStage）的鼠标悬停效果与底部真实 Win11 任务栏原生叠加层对齐，移除外框整体高亮，改为网速、CPU/内存与各 AI 额度槽三类交互分区各自独立呈现一致的 Fluent 半透明渐变高亮底板（slotHover）。改动文件：web/packages/feature/systools-ui/src/studios/TaskbarPreviewStage.tsx、web/packages/feature/systools-ui/src/__tests__/SysToolsStudio.test.tsx。

## v0.1.31 (2026-12-06)
- 视觉与交互微调：移除百宝箱无界工坊卡片底部多余水平进度条（保留文字与按钮百分比展示），并全面升级 AI 总览、系统工具（含任务栏/解除占用/端口/Hosts/环境变量子图标及任务栏预览胶囊）、百宝箱、无界工坊及 Go 桌面端任务栏悬浮窗矢量 SVG 图标渲染（新增纯 Go SVG 路径光栅化与单测）。改动文件：backend/internal/desktophost/{taskbar_overlay_glyphs.go,taskbar_overlay_svg.go,taskbar_overlay_glyphs_test.go}、web/packages/app/shell/src/NavIcons.tsx、web/packages/feature/ai-overview-ui/src/{AIOverviewIcon.tsx,manifest.tsx}、web/packages/feature/boundless-ui/src/{BoundlessIcon.tsx,BoundlessToolboxSection.tsx,__tests__/boundlessHost.test.tsx}、web/packages/feature/systools-ui/src/{SysToolsIcons.tsx,SysToolsPage.tsx,manifest.tsx,studios/TaskbarPlatformGlyph.tsx,studios/TaskbarPreviewStage.tsx}。

## v0.1.30 (2026-12-06)
- 界面优化：升级 7 大 AI 平台图标为独立官方品牌矢量 SVG（platformIcons.tsx），并在左侧边栏主工坊区与底部工具区之间新增水平分割线，将「系统工具」固定锚定于「百宝箱」正上方且支持右键/百宝箱移除与临时选中。改动文件：web/packages/aihub/core/src/{platformIcons.tsx,platformMeta.tsx,__tests__/platformIcons.test.tsx}、web/packages/core/navigation/src/{FeatureManifest.ts,index.ts}、web/packages/feature/systools-ui/src/manifest.tsx、web/packages/app/shell/src/{ShellContracts.ts,ShellPage.tsx,ShellSpecs.ts,SideNav.tsx,SideNavItemButton.tsx,index.ts,shellStore.ts,__tests__/shellSidebar.test.ts,__tests__/SideNav.test.tsx}。

## v0.1.29 (2026-12-06)
- 交互微调：将 Trae 与 Qoder 平台页顶栏的区域渠道筛选胶囊（全部 / 国内 / 国际）从「账号 / 多开 / 守护」子页签旁移至「配置」筛选按钮右侧（搜索按钮之前），保持左侧导航精简并聚焦右侧筛选控件组。改动文件：web/packages/aihub/workbench/src/{PlatformToolbar.tsx,PlatformWorkbenchPage.tsx,__tests__/PlatformToolbar.test.tsx}、web/packages/feature/trae-ui/src/TraePage.tsx、web/packages/feature/qoder-ui/src/QoderPage.tsx。

## v0.1.28 (2026-12-06)
- 完善无界（Boundless）融合模块的完整升级与生命周期能力。实现：后端新增语义化版本比对、GitHub Releases 发行说明解析（兼容下载镜像前缀与 API 限流重定向回退）、冷启延迟静默检更、跳过指定版本、活跃任务防中断守卫（支持强制确认）、零停机下载与实时进度广播、staging 安全解压与 --smoke-verify 切换前冒烟自检、受管目录 .backup 事务切换与启动失败自动回滚/崩溃自愈，并在升级时完整保留侧栏固定（InstallID）与用户工坊开关（同时自动纳入新增工坊），启动 boundlessd 时同步透传全局下载镜像前缀；新增 boundless.checkUpdate / boundless.upgrade / boundless.skipUpdate RPC 契约；前端百宝箱单行无界卡片新增更新角标按钮、更新详情弹窗（版本对比/体积/发行说明/跳过/切换托管模式）、实时下载进度条、更多菜单「检查更新 / 导入 .zip 升级」、活跃任务强制升级二次确认及同端点版本变更自动重载。改动文件：backend/internal/feature/boundless/{types.go,semver.go,release_feed.go,installer.go,mount.go,upgrade.go,runtime.go,rpc_module.go,boundless_test.go}、backend/internal/app/background/runtime_graph.go、web/packages/feature/boundless-ui/src/{fusionBridge.ts,registrySync.tsx,BoundlessWorkshopHost.tsx,BoundlessUpgradeDialog.tsx,BoundlessToolboxSection.tsx,index.ts,generated/rpcContract.ts,__tests__/boundlessHost.test.tsx}。

## v0.1.27 (2026-12-06)
- 安全与供应链加固：将 SecretVault 主密钥文件 vault.key 真正接入 Windows DPAPI 保护并补齐 GitHub Actions 公开透明构建与 SLSA 溯源验签。实现：在 core/platform 新增 DPAPIProtect/DPAPIProtectWithEntropy/DPAPIUnprotectWithEntropy（CurrentUser + CRYPTPROTECT_UI_FORBIDDEN + 应用独立熵 + 解密缓冲清零），core/persistence 将 Windows 下的 vault.key 升级为 dpapi:v1: 密封落盘、支持存量旧版明文 Base64 vault.key 启动时自动无损升级并对损坏或跨机器密钥严格 Fail-Closed 绝不静默覆盖；在 --smoke-verify 与 windows build-exe 增设 Windows DPAPI 实测硬门禁；在 mote-cli release 流水线补齐 SHA256SUMS.txt 校验清单与 GitHub Actions 公开构建溯源块；新增 .github/workflows/ci.yml 与 .github/workflows/release.yml（托管 windows-latest 公开编译、全量门禁单测、Inno Setup 打包、Ed25519 热更新签名与 actions/attest-build-provenance SLSA 证明）并同步修正 README 与发布文档中的安全边界说明。改动文件：backend/internal/core/platform/{wincred_windows.go,wincred_other.go,wincred_windows_test.go}、backend/internal/core/persistence/{crypto.go,persistence_test.go}、backend/internal/app/background/runtime_graph.go、backend/internal/cli/{windows_tasks.go,release_tasks.go,cli_release_test.go}、.github/workflows/{ci.yml,release.yml}、README.md、docs/architecture/{updater-release-pipeline.md,adr/ADR-001-unsigned-windows-desktop.md}。

## v0.1.26 (2026-12-06)
- 按侧边栏一级 Tab 彻底重构 AI 平台前端架构与顶栏交互：将 AI 总览与 Codex/Antigravity/WorkBuddy/Trae/Qoder/Kiro/Cursor 拆分为 8 个独立 Feature 包并接入共享工作台底座 @mote/aihub-workbench，物理移除旧单包 feature/aihub-ui 与 aihub/platforms；各平台页顶栏将「账号 / 多开 / 守护」子页签置于最左侧并实现按平台独立记忆；任务栏快捷切号浮窗与主窗侧边栏通过 shell.pinned_routes 与 trace.updated SSE 双向实时同步，支持点击打开主窗直达对应平台 Tab；同步升级 Go 后端 trace/RPC 契约与 mote-cli 架构门禁。改动涉及 backend/internal/{core/persistence,app/{desktopipc,background},feature/aihub,cli}、web/packages/{core/{foundation,navigation},app/shell,aihub/{core,workbench,usage},feature/{ai-overview,codex,antigravity,workbuddy,trae,qoder,kiro,cursor}-ui,desktop-app}、web/{tsconfig*.json,vite.config.ts} 及架构文档。

## v0.1.25 (2026-12-06)
- 体验优化：百宝箱无界工坊安装条精简为单行紧凑样式（45px 高度），移除表单输入并新增 boundless.install 零表单一键安装 RPC（优先复用本机包，否则自动拉取 GitHub Releases 对应平台扩展包及 SHA-256 校验）；右侧放置紧凑小尺寸安装/管理/卸载按钮并将高级选项与工坊开关收纳进更多菜单。改动涉及 backend/internal/feature/boundless/{installer.go,runtime.go,rpc_module.go,boundless_test.go}、web/packages/feature/boundless-ui/src/{BoundlessToolboxSection.tsx,generated/rpcContract.ts}、web/packages/app/shell/src/ToolboxPage.tsx。

## v0.1.23 (2026-12-06)
- 架构重构：彻底拆分非 AI 重型工坊（视觉、文档 Office、音视频、系统极客、引擎中心）至独立无界仓库（Boundless），并在 Mote 内新增无界融合宿主模块（boundless / feature-boundless-ui）。实现运行期热挂载本机无界包、导入 .zip 扩展包、连接远程/纯 Web 服务、动态注册侧栏与百宝箱节点（含主题实时同步、全局拖放与命令面板联动）及一键彻底卸载与进程清理；移除 367 个重型前端依赖与 5 个旧工坊前后端包。改动涉及 backend/internal/feature/boundless/、backend/internal/app/{background,desktopipc}/、backend/internal/core/persistence/、backend/internal/cli/、web/packages/feature/boundless-ui/、web/packages/{core/foundation,core/navigation,app/shell,app/desktop-ipc,domain,desktop-app}/、web/{package.json,vite.config.ts,tsconfig*.json}、AGENTS.md、README.md。

## v0.1.22 (2026-12-06)
- 修复 v0.1.21 AIHub 前端拆包后 Tailwind 样式大面积丢失及用量统计界面细节缺陷：在 web/tailwind.config.ts 补齐 packages/aihub/*/src 扫描并在 arch check 新增 Tailwind 覆盖率硬门禁，防止拆包丢样式复发；将用量窗口筛选下拉统一迁移为 MoteSelect 消除原生箭头与文字重叠及深色白底，修正模型健康时间线存在错误时四舍五入误显 100% 的问题，并修复全仓残余无效 Tailwind v3 类名（改动：web/tailwind.config.ts、backend/internal/cli/arch_web_check.go、backend/internal/cli/arch_check_test.go、web/packages/aihub/usage/*、web/packages/aihub/automation/*、web/packages/aihub/platforms/*、web/packages/feature/doc-ui/*、web/packages/feature/vision-ui/*）
- 移除用量摘要条悬停浮窗底部不可点击的「详情 >」/「诊断 >」假入口：MoteTooltip 为 pointer-events-none 纯信息浮窗，鼠标无法移入点击，清理 TooltipCardFooter 右侧强调 CTA 与箭头图标并补充单测断言（改动：web/packages/aihub/usage/src/PlatformUsageStrip.tsx、web/packages/feature/aihub-ui/src/__tests__/PlatformUsage.test.tsx）

## v0.1.21 (2026-12-06)
- 架构重构：将 AIHub 前后端深度模块化拆分为严格单向 DAG 子包与插件化驱动，显著降低 AI 维护上下文与耦合度（100% 保持单 Mote.exe、100 个 aihub.* RPC 与 SQLite hub_state_v4 数据兼容）。实现：升级 mote-cli arch check 增加 AIHub 内部 Go/Web 单向 DAG 与 --scope aihub:<subscope> 细粒度门禁并新增兼容金丝雀测试；解耦 webdav/systools_ports/desktophost/runtime_graph 中全部 7 平台硬编码；将 backend/internal/feature/aihub/ 由 140+ 平铺文件拆分为 20 个自治子包（model/hostenv/store/oauth/proxy/fingerprint/usage/instances/transfer/automation/tray/providers/{codex,antigravity,workbuddy,trae,qoder,kiro,cursor}/providers/registry）并使 store.Repository 成为唯一状态持有者、物理清零旧平铺文件与过渡转发壳；将 web/packages/feature/aihub-ui 拆分为 web/packages/aihub/{core,usage,instances,automation,transfer,platforms} 6 个 pnpm Workspace 子包 + 瘦身壳层，AIHubPage.tsx 瘦身至 283 行并清零 .arch-line-baseline.json 存量白名单，PlatformUsageWindowApp 改为 renderSettingsDialog 插槽解耦；补齐前后端 ARCHITECTURE.md 与 AGENTS.md 协作规范。改动范围：backend/internal/cli/arch_*.go、backend/internal/core/contract/*、backend/internal/app/background/*、backend/internal/desktophost/*、backend/internal/feature/webdav/*、backend/internal/feature/aihub/**、web/packages/aihub/**、web/packages/feature/aihub-ui/**、web/{pnpm-workspace.yaml,tsconfig*.json,vite.config.ts}、.arch-line-baseline.json、AGENTS.md、docs/architecture/multi-ai-parallel-workflow.md。

## v0.1.20 (2026-12-06)
- 全面升级中文 README 门面并新增 5 张 2x 高清功能视觉渲染图：围绕 Mote 的 AI 核心优势重构仓库首页，重点展示 Windows 任务栏原生三联胶囊与 0ms 秒弹 AI 快捷切号浮窗、主流 AI 编程平台支持矩阵、Antigravity/Codex 本地消费实时外推与远端硬矫正引擎、独立用量统计窗口与多平台多开深度隔离、零信任本地加密及纯 Go 零 CGO 轻量化架构，精炼收束其余内置工坊并同步更新为当前最新开发与门禁命令（改动文件：README.md、docs/assets/readme/{hero-banner,feature-taskbar-switcher,feature-aihub-cockpit,feature-usage-and-isolation,feature-zero-trust-arch}.png）

## v0.1.19 (2026-12-06)
- 移除全仓 Windows 系统原生通知弹窗：删除 desktophost.ShowDesktopNotification、AIHub 自动守护/临期提醒（含 WorkBuddy 24h 积分临期提醒）及托盘操作后的系统 Toast 弹窗，并同步清理前端自动化面板中对应的无效通知开关（backend/cmd/mote-desktop/main.go, backend/internal/desktophost/tray_renderer.go, backend/internal/core/contract/desktop_ports.go, backend/internal/app/background/runtime_graph.go, backend/internal/feature/aihub/*, backend/internal/feature/systools/runtime.go, web/packages/feature/aihub-ui/src/panels/PlatformAutoGuardSection.tsx）。

## v0.1.18 (2026-12-06)
- 修复 Windows 受限终端（RedirectionGuard）下前端打包、类型检查与 git push 报 Cannot find module .../typescript/bin/tsc 及 os error 448 的问题：根因为 pnpm 默认 isolated 布局与工作区去重链接在 web/node_modules 中生成大量 NTFS Junction，在启用重定向信任策略的子进程中无法遍历；在 web/pnpm-workspace.yaml 启用 nodeLinker=hoisted、injectWorkspacePackages=true 与 dedupeInjectedDeps=false 彻底消除所有目录联接点，并在 web/tsconfig.base.json 补齐 @mote/* paths 源码映射同步更新锁文件（改动文件：web/pnpm-workspace.yaml、web/tsconfig.base.json、web/pnpm-lock.yaml）

## v0.1.17 (2026-12-06)
- 新增任务栏「网络雷达」与「性能与进程」双专属浮窗并升级三区独立悬停/单 WebView2 复用架构：点击任务栏网速区弹出 60s 双轨波形、会话流量与峰值、网卡/单位快切、局域网 IP 复制、Windows 系统代理开关与 TUN 识别、纯 Win32 活跃连接与监听端口速杀、一键刷 DNS/三点 TCP 延迟测速及 Hosts 方案快切；点击 CPU/RAM 区弹出双轨波形、分核心实时负载微柱、按应用聚合 Top 进程榜（支持展开单 PID、定位目录与安全结束）、一键用户态内存瘦身（K32EmptyWorkingSet）、本地磁盘余量条及解除占用/任务管理器直通；三类浮窗共用单个轻量 WebView2 并保持纯净独立顶栏（改动文件：backend/internal/core/contract/systools_ports.go、backend/internal/app/{desktopipc/rpc_catalog.go,background/runtime_graph.go}、backend/internal/desktophost/{taskbar_overlay_*,taskbar_popover.go}、backend/internal/feature/systools/{metrics_windows.go,network_radar_*,perf_radar_*,radar_runtime.go,radar_test.go,rpc_module.go,runtime.go}、web/packages/app/desktop-ipc/src/RpcContractMap.ts、web/packages/desktop-app/src/App.tsx、web/packages/feature/systools-ui/src/{types.ts,formatters.ts,manifest.tsx,generated/rpcContract.ts,popover/*,__tests__/TaskbarPopovers.test.tsx}）

## v0.1.16 (2026-12-06)
- AI 额度中心统一重构全平台额度刷新与本地计算策略弹窗及算法调试日志：在三点菜单中「用量统计」正下方新增「额度刷新与本地计算」独立入口并从常规设置弹窗剥离重复刷新项；新弹窗整合 5 档策略预设、全局前台/定时/静默时段与七平台独立自动刷新开关、分平台差异化配置（Antigravity agy CLI 严格模式与消费触发、Codex 套餐过滤与消费驱动刷新、WorkBuddy/Trae/Qoder/Kiro/Cursor 机制与开关）、本地实时推算参数（扫描周期/容量基准口径/安全封底/跨重置续算/跨端防污染/低额预检/立即重算）及默认关闭的结构化 JSONL 调试日志（含 10MB 轮转、隐含容量与误差 Δ% 便于离线优化算法），全部配置均在 Go 后端真实接线生效并持久化（改动文件：backend/internal/feature/aihub/{quota_refresh_strategy.go,live_quota_debug_log.go,live_quota_projection.go,live_quota_monitor.go,antigravity_smart_refresh.go,antigravity_usage_estimate.go,platform_usage_calibration.go,platform_usage_queries.go,refresh_singleflight.go,scheduler.go,scheduler_platforms.go,runtime.go,runtime_store.go,storage_types.go,types.go,rpc_contract.go,rpc_advanced_handlers.go,quota_refresh_strategy_test.go}；web/packages/feature/aihub-ui/src/{AIHubToolbar.tsx,AIHubPage.tsx,AIHubDialogsHost.tsx,types.ts,store/*,dialogs/AIHubSettingsDialog.tsx,dialogs/QuotaRefreshStrategyDialog.tsx,dialogs/QuotaRefreshStrategySections.tsx,dialogs/QuotaRefreshLocalSection.tsx,generated/rpcContract.ts,__tests__/QuotaRefreshStrategyDialog.test.tsx}）。

## v0.1.15 (2026-12-06)
- AI 额度中心新增 Antigravity 与 Codex 双平台「本地消费实时外推扣减 + 远端刷新校验矫正」引擎：在两次远端刷新之间基于最新远端权威锚点（修复旧桶回退覆写 UpdatedAt 隐患）与 20 秒轻量磁盘扫描（支持 ctx 取消中断），无状态实时扣减 5h 与周（7d）剩余百分比并同步推送主界面卡片、悬浮窗、任务栏快捷弹窗与 Windows 任务栏小组件（无感直显、远端非 0 时安全封底 1%、跨 ResetAt 自动切至虚拟 100% 起点续算）；远端刷新到达即无条件硬矫正，利用物理不对称性识别纯跨端消耗（remote_gap）与并发双端大跳水（suspected_remote_gap）并阻断污染 EWMA 校准记忆；AutoGuard 严守远端权威快照零误切，推算跌破阈值时仅触发受冷却与风控保护的远端核验刷新；前端同步补齐悬停明细、账号详情与「额度与价格」校准透视及设置开关（改动：backend/internal/feature/aihub/{live_quota_projection.go,live_quota_monitor.go,live_quota_projection_test.go,types.go,types_antigravity_usage.go,storage_types.go,runtime.go,runtime_store.go,antigravity_quota.go,antigravity_quota_parse.go,antigravity_smart_refresh.go,antigravity_usage_*.go,codex_quota.go,codex_usage_scanner.go,platform_usage_*.go,auto_switch.go,tray_filter.go}，web/packages/feature/aihub-ui/src/{types.ts,quotaEffective.ts,CompactAccountGrid.tsx,CompactAccountTable.tsx,DashboardOverviewActiveBodies.tsx,cards/*AccountCard.tsx,floating/FloatingCardBody.tsx,dialogs/{AIHubSettingsDialog,AccountDetailDialog}.tsx,store/types.ts,usage/{types,UsageQuotaPricingTab}.ts*,__tests__/LiveQuotaProjection.test.tsx}）

## v0.1.13 (2026-12-06)
- 更新弹窗支持 Markdown 富文本渲染：为 @mote/feature-updater-ui 接入 marked + DOMPurify 安全渲染器（支持 GFM 标题、列表、粗体、行内代码/代码块、表格、引用与安全外链），并在 web/src/index.css 补充适配浅深双主题的 .mote-markdown 排版样式，同步补齐安全渲染单测（改动：web/packages/feature/updater-ui/package.json、src/{releaseNotesMarkdown.ts,UpdatePromptStore.ts,UpdatePromptModal.tsx,__tests__/update_prompt_dialog.test.tsx}、web/src/index.css、web/vite.config.ts、web/pnpm-lock.yaml）

## v0.1.12 (2026-12-06)
- 修复 Windows 桌面端图片工坊在线原图拉取与加入队列报 Failed to fetch 的双根因：mygo 嵌入式 WebView2 页面源为 http://mygo.localhost 被本地回环 CORS 拦截，且生产桌面端 RequireToken=true 时二进制 HTTP 接口未携带 X-Mote-Token 鉴权头；补齐 *.mygo.localhost 合法回环源放行、host.windowStatus 下发会话令牌、BackendClient 单飞水合与自动鉴权头注入、Vision 桥接错误中文化及前后端回归测试（涉及 backend/internal/app/desktopipc/server.go、file_stream.go、rpc_catalog.go、file_stream_test.go、backend/internal/app/background/runtime_graph.go、backend/internal/feature/vision/rpc_module.go、web/packages/app/desktop-ipc/src/BackendClient.ts、RpcContractMap.ts、backendClient.test.ts、web/packages/app/shell/src/shellStore.ts、web/packages/feature/vision-ui/src/shared/platform/moteBridge.ts、visionCore.test.ts、web/packages/core/foundation/src/scopedStore.tsx）

## v0.1.11 (2026-12-06)
- 完成前端架构全面升级至 Zustand Vanilla Store + 统一 Radix/Sonner 设计系统 + 按需 TanStack Query v5：彻底清退 fe-smart-dialog 与手写 ObservableStateBase/ViewModel 及重复浮层实现，在 @mote/core-foundation 提供 useScopedStore/createScopedStoreContext 作用域状态底座，在 @mote/core-design-system 统一封装 Sonner Toast、Radix Popover/Select/Switch/DropdownMenu/ContextMenu/Tooltip 与 cva+tailwind-merge 原语，将 updater-ui、engines-ui、app/shell、aihub-ui（6 切片拆分并消除 AIHubViewModel.ts 行数白名单）、doc-ui 与 vision-ui 全部规范化至作用域 Zustand Vanilla Store，在 @mote/app-desktop-ipc 落地 useRpcQuery/useAvailabilityQuery 及 engines.updated 自动缓存失效桥接并迁移各工坊可用性、日志、WebDAV 列表、端口轮询与多平台用量摘要读查询，同步在 arch check 固化全仓架构门禁（改动：.arch-line-baseline.json、AGENTS.md、backend/internal/cli/arch_web_check.go、arch_check_test.go、web/packages/core/foundation/src/{scopedStore.tsx,index.ts}、web/packages/core/design-system/src/{cn.ts,controls.tsx,MoteSelect.tsx,primitives.tsx,dialog.tsx,theme.tsx,overlay/*}、web/packages/app/desktop-ipc/src/{queryClient.ts,useRpcQuery.ts,AppEnvironmentProvider.tsx,index.ts}、web/packages/app/shell/src/{shellStore.ts,ShellPage.tsx,ShellFooter.tsx,SideNavItemButton.tsx}、web/packages/desktop-app/src/App.tsx 及 feature/{aihub,doc,engines,media,settings,sysgeek,systools,updater,vision}-ui 相关文件与回归测试）

## v0.1.10 (2026-12-06)
- 优化任务栏 AI 快捷切号弹窗首开空白页体验：在 web/index.html 注入 0ms 双主题自适应流光骨架屏（主窗口同步补充极简品牌启动态），新增 TaskbarPopoverSkeleton 在快照拉取期间替代空态闪现并补齐加载失败重试态，修复未定义画布背景变量并同步原生弹窗底色（改动：web/index.html、web/src/index.css、web/packages/feature/aihub-ui/src/popover/TaskbarPopoverSkeleton.tsx、PopoverPlatformHeader.tsx、TaskbarQuickSwitcherPopover.tsx、TaskbarQuickSwitcherPopover.test.tsx、backend/internal/desktophost/taskbar_popover.go）

## v0.1.9 (2026-12-06)
- 优化 AIHub 顶栏平台显隐弹窗关闭体验并统一升级全站悬浮提示样式：将任务栏快捷切号浮层 PopoverPlatformHeader 与主窗 PlatformScopeTabs 的外部点击判定收窄为仅豁免触发按钮与面板自身，点击顶部区域空白、平台胶囊或右侧工具按钮均可直接关闭显隐弹窗；在 @mote/core-design-system 新增 MoteTooltip 声明式悬浮提示（支持紧凑暗色胶囊与结构化卡片双形态、顶层 Portal 避让防遮挡、浅深双主题与动效）与挂载在 MoteOverlayProvider 的全局原生 [title] 视觉托管宿主，同时将各平台账号卡与任务栏浮层的 PlatformUsageStrip 多行原生 title 升级为结构化用量明细悬浮卡；改动 web/src/index.css、web/packages/core/design-system/src/overlay/{MoteTooltip.tsx,index.ts,overlayStack.ts,smartDialogFacade.tsx}、web/packages/feature/aihub-ui/src/{PlatformScopeTabs.tsx,popover/PopoverPlatformHeader.tsx,usage/PlatformUsageStrip.tsx} 及对应单测。

## v0.1.8 (2026-12-06)
- 任务栏 AI 快捷切号浮层新增当前账号用量摘要条与一行式胶囊平台管理顶栏，并将全平台用量统计升级为独立原生弹窗：后端新增 PlatformUsageWindowHost 契约、UsageWindowManager 独立窗口宿主（/?view=platform-usage）及 aihub.openUsageWindow/closeUsageWindow/minimizeUsageWindow/maximizeUsageWindow RPC 与 aihub.usageWindowTarget 实时切换事件；前端将原内嵌用量弹窗重构为 PlatformUsageView + PlatformUsageWindowApp（主窗与任务栏浮层双端直开复用），删除旧内嵌弹窗壳，并新增 PopoverPlatformHeader 合并顶栏与 [⊞] 平台外露管理面板（与主窗同步）；改动 backend/internal/core/contract/desktop_ports.go、backend/internal/desktophost/usage_window*.go、taskbar_popover.go、backend/internal/feature/aihub/rpc_*.go、platform_usage_queries.go、backend/internal/app/background/runtime_graph.go、backend/cmd/mote-desktop/main.go 与 web/packages/feature/aihub-ui/src/popover/*、usage/*、AIHubPage.tsx、manifest.tsx 及相关单测。

## v0.1.7 (2026-12-06)
- 修复 WorkBuddy 个人账号配额刷新报 BUDDY_RESOURCE_HTTP 404 错误：根因为将个人资源包三路接口误拼为 /v2/billing/meter/*（腾讯网关实际仅暴露 /billing/meter/get-user-resource-{summary,paid-packages,free-packages}，企业用量/用量通知/付费类型/签到接口继续保留 /v2），同步将空字符串/纯空白 EnterpriseID 归一化为个人账号并持久化；改动文件：backend/internal/feature/aihub/workbuddy_resource_api.go、workbuddy_quota.go、workbuddy_local.go 及回归测试 aihub_antiban_hardening_test.go、aihub_safety_test.go、aihub_test.go。

## v0.1.6 (2026-12-06)
- AI 额度与切号 7 平台多开深度隔离完善：新增底层进程原语（环境变量精确剔除、NtQueryInformationProcess 命令行匹配与窗口聚焦）、加密代理池与纯 Go 本地回环代理桥（支持 HTTP/HTTPS/SOCKS5/SOCKS5H 远端 DNS、零明文凭据注入、7 平台后台查额/刷新/签到/agy CLI 同源代理池与 Fail-Closed 出口国家门禁）、粘性设备指纹库（仅作用于实例隔离目录、绝不修改系统注册表）、Chromium WebRTC/DNS 防泄露与陈旧锁清理、停机权威 Token 回采、克隆/重置/预检/Qoder 一键初始化及前端多开隔离工作台与 3-Tab 配置弹窗。改动：backend/internal/core/process/*、backend/internal/feature/aihub/{proxy_*,fingerprint_*,instances_*,rpc_*,*_quota.go,*_checkin.go,runtime.go,types*.go,storage_types.go}、web/packages/feature/aihub-ui/src/{typesInstances.ts,AIHubInstanceActions.ts,AIHubViewModel.ts,AIHubPage.tsx,panels/InstancesPanel.tsx,dialogs/{ProxyPoolDialog,FingerprintVaultDialog,InstanceEditorDialog,AccountMetaDialog}.tsx,__tests__/AIHubMultiInstance.test.tsx}

## v0.1.5 (2026-12-06)
- 扩展 AIHub 账号卡片底部用量摘要条与多平台统计浮窗至 Codex、Trae、Qoder、Cursor、WorkBuddy、Kiro 全平台：后端新增统一多平台用量服务、多厂商定价目录、切号时间线与分段校准器及六大平台采集引擎（Codex 本地/WSL JSONL、Trae 云端会话账单归档、Qoder 只读 local.db + CLI 渠道隔离、Cursor 三路云端账单回退、WorkBuddy 本地 JSONL 与 429 日志诚实降级、Kiro Credits 刷新快照账本）并暴露 6 个统一 platformUsage RPC，同时修复 arch check 误扫 gitignored .tsbuild 目录；前端新增 PlatformUsageStrip、PlatformUsageModal、KiroCreditsLedgerTab 与 usePlatformUsage 并接入六大平台卡片与工具栏；改动 backend/internal/feature/aihub/*platform_usage*、*_usage_*.go、platform_usage_test.go、rpc_contract.go、rpc_advanced_handlers.go、runtime.go、backend/internal/cli/arch_web_check.go，以及 web/packages/feature/aihub-ui/src/usage/*、cards/*AccountCard.tsx、AccountGridSection.tsx、AIHubToolbar.tsx、AIHubPage.tsx、aihubPageHelpers.ts 与 PlatformUsage.test.tsx

## v0.1.3 (2026-12-06)
- 移除已由系统工具任务栏弹窗替代的独立置顶悬浮额度卡前后端逻辑，清理 FloatingCardHost/FloatingCardManager、托盘菜单入口、AIHub 浮窗 RPC 契约及 FloatingCardApp 组件与测试

## v0.1.2 (2026-12-06)
- 接入对齐 easy_kit 的更新日志交付闭环与推送门禁：在 AGENTS.md、CHANGELOG.md 与新建项目交付 Skill 中明确日常改动必走 mote-cli changelog next-version/add/check，增强 changelog check 校验标题唯一、严格降序、章节非空与副版本文件同步，并新增 .githooks/pre-push 推送前自动门禁；改动 AGENTS.md、CHANGELOG.md、.agents/skills/mote-change-delivery/SKILL.md、.githooks/pre-push、backend/internal/cli/versioning.go 与 cli_release_test.go

## v0.1.1 (2026-12-06)
- 新增任务栏 AI 额度快捷切号弹窗与 Antigravity 用量统计/智能刷新，优化多平台账号卡片与侧边栏默认展示

## v0.1.0 (2026-12-05)
- 初始桌面端版本发布，包含本地全能工坊、开源引擎中心与基于 MyGo 的 Windows 一键安装及自动更新闭环
