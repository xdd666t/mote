<div align="center">

<p><a href="./README.md">简体中文</a> · <strong>English</strong></p>

<img src="./docs/assets/readme/01-hero-cockpit.png" alt="Mote — Pin Major AI Coding Quotas to Your OS Status Bar" width="100%" />

<br /><br />

# Mote

**Pin major AI coding platforms directly to your OS status bar: glance at live quotas, switch full accounts in 0ms, track local token costs with zero proxy, powered by a pure Go zero-CGO core.**

<p>
  <a href="https://github.com/xdd666t/mote/releases"><img src="https://img.shields.io/github/v/release/xdd666t/mote?style=flat-square&color=2563EB&label=Release" alt="Latest Release" /></a>
  <a href="https://github.com/xdd666t/mote/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/xdd666t/mote/ci.yml?style=flat-square&label=CI" alt="CI" /></a>
  <img src="https://img.shields.io/badge/OS-Windows%20%7C%20macOS%20%7C%20Linux-0EA5E9?style=flat-square" alt="Windows macOS Linux" />
  <img src="https://img.shields.io/badge/Core-Go%20Zero--CGO-10B981?style=flat-square" alt="Go Zero-CGO" />
  <img src="https://img.shields.io/badge/Vault-OS%20Keyring%20%2B%20AES--256--GCM-8B5CF6?style=flat-square" alt="OS Keyring + AES-256-GCM" />
  <a href="./LICENSE"><img src="https://img.shields.io/github/license/xdd666t/mote?style=flat-square&color=475569&label=License" alt="MIT License" /></a>
</p>

<p>
  <a href="#native-status-bar-fusion">Status Bar Switcher</a> ·
  <a href="#zero-proxy-local-quota-engine">Local Quota Engine</a> ·
  <a href="#ai-platforms--toolchain-sync">AI Platforms</a> ·
  <a href="#freebies-radar--systools">Freebies &amp; SysTools</a> ·
  <a href="#engineered-restraint">Restraint</a> ·
  <a href="#install--verify">Install &amp; Verify</a>
</p>

</div>

---

## Native Status Bar Fusion

Stay inside your editor. Live network throughput, CPU/RAM, and your active AI `5h / 7d` quotas live natively on your OS bar.

<img src="./docs/assets/readme/02-taskbar-fusion.png" alt="Native Windows 11 Taskbar, macOS Menu Bar, and Linux Tray Integration" width="100%" />

- **Cross-OS Native Presence**: Flicker-free Win32 taskbar triple-capsule on Windows 10/11 (resilient to OS updates), live macOS Menu Bar meters, and Linux tray summary with a floating quick switcher.
- **One WebView2, Three Instant Popovers**: Click throughput for **Network Radar** (60s sparkline, proxy/TUN detection, port killer), CPU/RAM for **Performance & Processes**, or AI quota for a **0ms zero-flash switcher** with automatic full-quota recommendations.
- **Scroll-to-Switch & Persistence**: Scroll across connected AI platforms with persistent state restoration, one-click email privacy masking, and automatic fullscreen hide.

---

## Zero-Proxy Local Quota Engine

No MITM proxy, no API interception, no aggressive polling that triggers 429 bans—real-time quota tracking directly from read-only local session logs.

<img src="./docs/assets/readme/03-local-quota-engine.png" alt="Zero-Proxy Local Telemetry, Cache Savings, and Remote-Gap Calibration" width="100%" />

- **Prompt Cache & Cost Telemetry**: Standalone native analytics window featuring a 371-cell heatmap, per-model health timeline, TTFT/TPS percentiles, cache hit rate & exact dollar savings, plus 3-minute cache-drop anomaly detection.
- **Local Extrapolation + Hard Reconcile**: Scans local conversations every 20s to project live `5h / 7d` depletion; low-frequency remote refreshes unconditionally hard-reconcile, auto-continue past reset boundaries, and apply a 1% safety floor.
- **Cross-Device Remote-Gap Isolation**: Separates local usage from cross-machine gaps (`RemoteGap`) and cross-validates `Δ5h / Δ7d` depletion ratios so concurrent multi-device usage never poisons EWMA budget calibration.

---

## AI Platforms & Toolchain Sync

A zero-hardcoded SPI microkernel governing major AI coding platforms with plugin-level extensibility, isolated multi-instance profiles, and automatic credential sync.

<img src="./docs/assets/readme/04-platforms-ecosystem.png" alt="Autonomous AI Platforms Icon Matrix and Codex Workspace Isolation" width="100%" />

- **Deep Multi-Instance Isolation**: Per-instance `UserDataDir`, sticky device fingerprints written strictly inside isolated profiles (zero host registry tampering), and a pure-Go local proxy bridge (HTTP/SOCKS5H with Fail-Closed exit country checks).
- **Automatic Ecosystem Sync**: Switching accounts syncs credentials seamlessly to **OpenCode V2, OpenClaw, Hermes, VS Code, JetBrains, and CLIs**; AutoGuard hands off to full backups strictly on verified remote snapshots, backed by rollback snapshots and scheduled wakeups.
- **User CLI & Local MCP**: Ships with `mote-cli` and a zero-dependency local `stdio MCP` server so your AI agents can inspect and coordinate managed accounts directly.

<details>
<summary><strong>Expand supported AI platform matrix</strong></summary>

<br />

| Platform | Auth & Capture | Quota Dimensions | Deep Capabilities |
| :--- | :--- | :--- | :--- |
| **Antigravity** | OAuth / Local Capture / `agy` CLI | Gemini & Claude `5h / Weekly`, `5X / 20X ULTRA` | Local live extrapolation, one-click `agy` CLI install, IDE & Desktop dual targets |
| **Codex** | ChatGPT OAuth / API Key | `5h / 7d` windows, subscription expiry countdown | Local live extrapolation, one-click wakeup (CLI sandbox / API), syncs OpenCode / OpenClaw / Hermes |
| **Cursor** | OAuth / Local Capture | Billing cycle, Auto / API quota & wallet | Triple-path billing fallback to local archive, isolated multi-instance profiles |
| **GitHub Copilot** | Device Flow / Local Capture | Premium Interactions / Chat / Completions | Encrypted VS Code SecretStorage writes, syncs OpenCode / OpenClaw / Hermes |
| **Windsurf** | Devin Auth / Token / Capture | Plan / Prompt / Flex Credits | Supports Devin Auth 2026-04+ & legacy tokens, encrypted switching & multi-instance |
| **Kiro** | AWS Social / IdC | Prompt Credits balance & refresh cycle | Dedicated Kiro Credits ledger & consumption log |
| **Zed** | RSA-2048 OAuth / OS Keyring | Spend / request caps & plan status | Native OS credential store read/write, lossless switching |
| **Grok CLI** | xAI OIDC / API Key / Capture | Billing cycle & product-level quotas | Third-party OpenAI-compatible endpoints, `GROK_HOME` multi-instance, OpenCode / OpenClaw sync |
| **WorkBuddy** | Local Capture / Credential Sync | CN & Global personal/enterprise credits | Strict CN/Global isolation, v5.6+ field-level encryption, context retention, CN protocol check-in |
| **Trae** | OAuth / Local Capture | Plan windows & remaining quotas | Distinguishes CN / Global / SOLO / SOLO CN variants, session transfer, CN check-in |
| **Qoder** | OAuth / Local Capture | CN / Global dual-channel quotas | Strict channel isolation, IDE + CLI linkage, CN event check-in, multi-instance bootstrap |
| **CodeBuddy** | OAuth / WeChat QR / Capture | v5.9 CN/Global categorized packs & expiry alerts | Syncs CLI / VS Code / JetBrains, terminal follow hook, CN check-in |
| **ZCode** | Built-in Private OAuth / API Key | BigModel (CN) & Z.ai (Global) balance & MCP | `enc:v1/v2` AES-256-GCM credential encryption, env-isolated multi-instance |
| **MiniMax Code** | PKCE Device Flow / Capture | CN / EN workspace plans & credit packs | Generational `auth.json` + `auth-state.json` sync switching, daily auto check-in |
| **T3 Code** | Clerk Session / Local Capture | Read-only local usage snapshots | One-click Codex / Antigravity provider binding, isolated multi-instance |
| **Gemini Desktop** | OAuth / Local Capture | `5h` window, weekly cap & AI Credits | Encrypted container switching, gRPC protocol fallback, cross-OS live quota tracking |

</details>

---

## Freebies Radar & SysTools

High-frequency utilities packed into a lightweight native workbench—tucked away in the toolbox until you pin what you want.

<img src="./docs/assets/readme/05-freebies-and-systools.png" alt="Freebies Radar Protocol Check-in and Zero-Admin SysTools" width="100%" />

- **Freebies Radar**: Drops fragile browser scraping in favor of native protocol daily check-ins, curated free AI credit intelligence, and one-click saving into an encrypted API Key vault.
- **SysTools**: Zero-admin right-click file unlocker & forced delete, TCP/UDP port inspector, multi-profile Hosts switcher (auto-backup + on-demand UAC), and HKCU/HKLM `PATH` dead-link diagnostics.

---

## Engineered Restraint

<img src="./docs/assets/readme/06-engineered-restraint.png" alt="Engineered Restraint: Zero-Bloat Daemon, Zero-Proxy Anti-Risk, OS Keyring Vault, and SLSA CI" width="100%" />

- **Zero-Bloat Daemon**: Pure Go zero-CGO core. The UI renders on demand and unloads cleanly when closed, leaving only the native status bar and background scheduler active.
- **Protocol Restraint**: Zero proxy, zero traffic hijacking, zero telemetry; `singleflight` deduplication + exponential 429 backoff throughout, with lossless `cockpit-tools` import and one-click switch rollback.
- **Zero-Trust Local Vault**: Master key sealed by native OS keyrings (Windows DPAPI / macOS Keychain / Linux Secret Service), `AES-256-GCM` SQLite WAL storage, WebDAV sync (stripping machine-local paths), and a **zero-CDN single-file `.html` offline decryptor**.
- **Public Transparent Builds**: Every Windows, macOS, and Linux release is compiled from public source on GitHub Actions with `SHA256SUMS.txt`, Ed25519 update signatures, and **SLSA Build Provenance**.

---

## Install & Verify

Download native binaries from [GitHub Releases](https://github.com/xdd666t/mote/releases):
- **Windows 10 / 11**: `Mote-Setup-*.exe` installer or `portable.zip`
- **macOS (Apple Silicon / Intel)**: `Mote-*-darwin-*.dmg` or Homebrew Cask (`mote.rb` in Release assets)
- **Linux (amd64 / arm64)**: `.AppImage`, `.deb`, `.rpm`, or `.tar.gz`

```powershell
# Verify build provenance directly against public GitHub Actions source
gh attestation verify Mote-Setup-<version>.exe --repo xdd666t/mote

# Start the zero-dependency local stdio MCP server (or copy client JSON from Settings)
mote-cli mcp
```

<details>
<summary><strong>Expand build-from-source & architecture gate commands</strong></summary>

<br />

**Stack**: Pure Go Zero-CGO + MyGo native host + React 19 / TypeScript / Tailwind CSS / Zustand Vanilla / TanStack Query v5.

```powershell
go -C backend run ./cmd/mote-cli arch gen-contracts   # Sync Go → TS RPC & OperationTrace contracts
go -C backend run ./cmd/mote-cli arch check           # Enforce DAG layers, zero-platform-leak AST & line ratchet
go -C backend test -race -count=1 ./...               # Go race-detector test suite
pnpm --dir web install && pnpm --dir web typecheck && pnpm --dir web test && pnpm --dir web build
go -C backend run ./cmd/mote-cli windows build-exe    # Zero-CGO desktop package (also supports macos / linux)
```

</details>

---

[MIT License](./LICENSE) © 2026 xdd666t
