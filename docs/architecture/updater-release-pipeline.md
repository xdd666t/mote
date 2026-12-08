# Mote Windows 一键打包、发布与免 Token 自更新说明

## 1. 核心架构设计

Mote 为公开 GitHub 仓库（`xdd666t/mote`），桌面端自动更新完全基于 `github.com/egoist/mygo` 原生更新引擎（`mygo.Updater`）结合 Mote 自绘 React 更新弹窗实现：

- **客户端零 GitHub Token**：`Mote.exe` 直接经公开 HTTPS 访问 `https://github.com/xdd666t/mote/releases/latest/download/update-windows-amd64.json`，自动走 Windows 系统代理（`mygo/netproxy`）；若用户在「设置 → 托盘与源」配置了下载镜像前缀，则优先尝试镜像并在失败时自动回退至 GitHub 官方源。
- **Ed25519 防篡改验签**：构建时通过 `-ldflags` 将 `mygo.config.ts` 中的 `updates.publicKey` 与公开清单地址注入 `Mote.exe`；即使经过第三方镜像下载，任何字节篡改均会被 `mygo.Updater` 直接拦截。
- **支持 `forceUpdate` 强制更新**：清单 `update-windows-amd64.json` 同步携带 `forceUpdate` 字段（源自 `version.properties` 或 `--force-update` 参数），客户端自绘弹窗据此控制是否锁定关闭/跳过按钮。

## 2. 首次初始化签名密钥（只需一次）

```powershell
go -C backend run ./cmd/mote-cli release keygen
```

- 公钥自动回写至仓根 `mygo.config.ts`（随代码提交）。
- 私钥保存在 `config/update-keys/mygo-update.key`（已被 `.gitignore` 忽略，**严禁提交到公开仓库**，请立即离线备份至密码管理器；也可通过环境变量 `MYGO_UPDATER_PRIVATE_KEY` 提供）。

## 3. GitHub Actions 公开透明构建与发布（推荐默认通道）

仓库已内置两条公开流水线，让用户在安装会接触 OAuth Token 的桌面端前能够独立验证二进制来源：

- **持续集成（`.github/workflows/ci.yml`）**：每次向 `main` 推送或提交 PR 自动在 `windows-latest` 执行 `arch check`、`changelog check`、Go `-race` 全量单测（含 Windows DPAPI 实测）、前端 `typecheck` / `test`、零 CGO `Mote.exe` 编译、`--smoke-verify`（硬校验 `vault.key` 为 `dpapi:v1:`）与 Inno Setup 安装包验证，并上传 `SHA256SUMS.txt` 供审计。
- **透明发版（`.github/workflows/release.yml`）**：支持**推送 `v<version>` Tag 自动触发**或**手动运行 `Release`（`workflow_dispatch`）**，并行在 Windows / macOS（`arm64` + `amd64`）/ Linux（`amd64` + `arm64`）云端构建全平台安装包（`.exe` / 便携 `.zip` / `.dmg` / `.deb` / `.rpm` / `.AppImage`）、使用 Repository Secret `MYGO_UPDATER_PRIVATE_KEY` 签发三端 Ed25519 热更新归档、签发 **GitHub Artifact Attestations（SLSA Build Provenance）**，最后统一汇总三端 `SHA256SUMS.txt` 与真实哈希的 Homebrew Cask `mote.rb` 并发布至 GitHub Release。

### 首次在仓库启用 CI 发版（只需一次）

1. 在 GitHub 仓库进入 **Settings → Secrets and variables → Actions → New repository secret**。
2. 新建名为 `MYGO_UPDATER_PRIVATE_KEY` 的 Secret，值填本机 `config/update-keys/mygo-update.key` 中的单行 Base64 Ed25519 私钥（可选配 `APPLE_SIGN_IDENTITY` / `APPLE_NOTARY_PROFILE` 以启用 macOS Apple 公证）。
3. 日常三端发版流程（任选其一）：
   - **一键封版并云端发布三端包**：先通过 `mote-cli changelog add` 累积条目并提交代码，再执行 `docs/installer/a_publish_cloud_release.bat -Bump`（或直接双击 `docs/installer/a_publish_cloud_release.bat` 为当前版本触发云端三端打包）。
   - **标准 Git Tag 触发**：
     ```powershell
     # 1. 日常开发向待发版本累积面向用户的更新说明（不提前递增版本号）
     go -C backend run ./cmd/mote-cli changelog add "新增：某项用户可见能力" "修复：某项交互异常"

     # 2. 封版推进版本号（自动同步 version.properties / mygo.config.ts / web/package.json）
     go -C backend run ./cmd/mote-cli changelog bump

     # 3. 提交并推送对应 v<version> 标签即可自动触发三端打包发布
     git commit -am "chore(release): bump version to v<version>"
     git tag v<version>
     git push origin main --tags
     ```
4. 用户侧验签命令：
   ```powershell
   gh attestation verify Mote-Setup-<version>.exe --repo xdd666t/mote
   ```

## 4. 本地构建与应急发布通道

### 一键打本地测试安装包
双击 `docs/installer/a_build_desktop.bat`，或命令行执行：
```powershell
go -C backend run ./cmd/mote-cli windows build-installer
```
输出：
- `dist/installer/Mote-Setup-<version>.exe`
- `docs/installer/Mote_setup_<version>.exe`（已被 `.gitignore` 忽略，方便直接双击安装测试，不会污染公开 Git 仓库）

### 本机应急发布（仅在无法使用 GitHub Actions 时回退）
双击 `docs/installer/a_publish_release.bat`，或命令行执行：
```powershell
# 预演（不修改版本号与线上 Release）
go -C backend run ./cmd/mote-cli release publish-release --dry-run

# 正式一键封版递增版本（自动复用待发章节累积的全部条目）、构建安装包 + MyGo 签名更新包并上传 GitHub Release
go -C backend run ./cmd/mote-cli release publish-release --bump-version

# 若无待发章节或需临时补充一条说明，可附加 --notes
go -C backend run ./cmd/mote-cli release publish-release --bump-version --notes "优化：补充本次更新说明"

# 中断续传或沿用当前已封版版本发布（不递增版本）
go -C backend run ./cmd/mote-cli release publish-release --no-bump
```

发布上传顺序严格为：`Mote-Setup-<version>.exe` → `Mote-<version>-windows-amd64.tar.gz` → `SHA256SUMS.txt` → `update-windows-amd64.json`（清单最后上传，避免运行中的客户端拉取到尚未传完的归档）。

> 发布者本机上传 GitHub Release 所需的写权限凭据按以下顺序自动解析：`--token` → `GITHUB_TOKEN` / `GH_TOKEN` / `MOTE_GITHUB_TOKEN` → `local.properties`（已 gitignore）→ `gh auth token` → `git credential fill`。该凭据仅在开发机发布时使用，绝不进入客户端产物。
