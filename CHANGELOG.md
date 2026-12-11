# CHANGELOG

本文件记录 Mote 变更与发布说明，遵循以下规则：
- 日常开发中的实质性仓库改动，交付前都必须同步追加到“下一个待发版本”章节（多 AI 并行 `--scope <id>` 隔离分支在合入 `main` 时统一补录）。
- **版本号唯一取值方式**：执行 `go -C backend run ./cmd/mote-cli changelog next-version` 获取目标版本号（算法 = `version.properties` 的 `version` 递增并跳过任何含数字 `4` 的版本，与发布脚本一致）。**禁止自行 +1 推算，禁止以本文件顶部版本号为基准**。
- **唯一写入通道（待发累积，不提前跳号）**：使用 `go -C backend run ./cmd/mote-cli changelog add "<条目1>" "<条目2>" ...` 写入；脚本负责自动定位或创建“下一个待发版本”章节并持续追加条目（**不修改 `version.properties`**），避免未发版时频繁跳号或把多次变更挤成一条。
- **结构校验**：提交或推送前执行 `go -C backend run ./cmd/mote-cli changelog check`（校验标题唯一、严格降序、顶部版本为当前版本或下一个待发版本、副版本文件与 `version.properties` 同步、章节非空且根文件不超过 10 节）。
- **自动归档**：根目录 `CHANGELOG.md` 仅保留最新 10 个版本记录；更早版本按 `v<major>.<minor>` 自动分卷归档在 `docs/changelog/` 目录。
- **发版联动**：`go -C backend run ./cmd/mote-cli release ship --bump`（或双击 `docs/installer/a_publish_cloud_release.bat`）会自动封版推进 `version.properties` / `mygo.config.ts` / `web/package.json`、推送分支与 `v*` 标签并触发 GitHub Actions 全平台构建发布，完整读取待发章节累积的全部条目作为 GitHub Release 与热更新弹窗说明；若走 GitHub Actions 手动发版（`workflow_dispatch`），提交前先执行 `go -C backend run ./cmd/mote-cli changelog bump` 完成封版。
- **面向用户的写作规范**：更新日志直接展示给软件用户，必须用中文按功能点拆分为简洁短句（推荐 `新增：...` / `优化：...` / `修复：...`，每条 1 句话），严禁堆砌源码文件路径、内部符号名或长篇技术细节；禁止修改已有的历史版本标题。

## v0.2.3 (2026-12-11)
- 移除：彻底下线并移除 Gemini Desktop 平台管理模块，避免直连非公开内部接口引发 Google 账号风控隐患

## v0.2.2 (2026-12-11)
- 优化：Antigravity 后台、前台、智能与全量刷新严格仅执行官方只读配额查询，移除非单卡手动强刷外的模型列表与 Credits 附加会话探测，并按账号复用稳定隔离目录以降低风控风险
- 优化：Antigravity 与 Gemini Desktop 默认关闭后台全池定时巡检与切回前台自动刷新，开启后也强制单路串行、拉大随机间隔并自动跳过已满额闲置账号

## v0.2.1 (2026-12-11)
- 修复：AI 平台账号页与总览搜索的列表视图在账号数量超过一屏时无法纵向滚动的问题

## v0.2.0 (2026-12-10)
- 优化：将 AI 账号总览与各平台工具栏的搜索入口调整为左侧常驻适中宽度输入框，移除原有搜索弹窗，直接输入即可实时过滤账号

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
