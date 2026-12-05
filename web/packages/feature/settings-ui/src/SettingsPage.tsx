import React, { useEffect, useState } from "react";
import { HexColorPicker } from "react-colorful";
import {
  Check,
  Database,
  Download,
  FolderOpen,
  Monitor,
  Moon,
  Palette,
  RefreshCw,
  Shield,
  SlidersHorizontal,
  Sparkles,
  Sun,
  Terminal,
  Trash2,
  Upload,
} from "lucide-react";
import { useAppEnvironment, useTraceBool, useTraceState } from "@mote/app-desktop-ipc";
import { OperationTraceKeys } from "@mote/core-persistence";
import {
  DefaultAppSettings,
  dispatchUpdaterPrompt,
  normalizeSettingsSnapshot,
  normalizeUpdaterStatus,
  type AppSettings,
  type BackupPreviewResult,
  type LogEntry,
  type SettingsSnapshot,
  type ThemeMode,
  type UpdaterStatus,
} from "@mote/domain";
import { formatBytes, formatTimeShort } from "@mote/core-foundation";
import {
  AccentPresets,
  MoteBadge,
  MoteButton,
  MoteCard,
  MoteIconButton,
  MoteInput,
  MoteSegmentedTabs,
  MoteSwitch,
  MoteToolbar,
  showMoteToast,
  useMoteTheme,
} from "@mote/core-design-system";
import { WebdavSyncSection } from "./webdav/WebdavSyncSection";

type SettingsTab = "appearance" | "behavior" | "backup" | "diagnostics";

const normalizeSettingsTab = (raw: string): SettingsTab =>
  raw === "behavior" || raw === "backup" || raw === "diagnostics" ? raw : "appearance";

export const SettingsPage: React.FC = () => {
  const env = useAppEnvironment();
  const theme = useMoteTheme();
  const [activeTab, setActiveTab] = useTraceState<SettingsTab>(
    OperationTraceKeys.settingsActiveTab,
    normalizeSettingsTab,
  );
  const [snapshot, setSnapshot] = useState<SettingsSnapshot>(() =>
    normalizeSettingsSnapshot({ settings: DefaultAppSettings }),
  );
  const [mirrorDraft, setMirrorDraft] = useState("");
  const [backupPassphrase, setBackupPassphrase] = useState("");
  const [lastBackupResult, setLastBackupResult] = useState<{
    backupPath: string;
    decryptorHtmlPath?: string;
  } | null>(null);
  const [importPath, setImportPath] = useState("");
  const [importPass, setImportPass] = useState("");
  const [importPreview, setImportPreview] = useState<BackupPreviewResult | null>(null);
  const [importBusy, setImportBusy] = useState(false);
  const [logs, setLogs] = useState<LogEntry[]>([]);
  const [updaterStatus, setUpdaterStatus] = useState<UpdaterStatus>(() => normalizeUpdaterStatus({}));
  const [checkingUpdate, setCheckingUpdate] = useState(false);
  const [autoCheckUpdate, setAutoCheckUpdate] = useTraceBool(OperationTraceKeys.updaterAutoCheck);

  const loadSettings = async () => {
    try {
      const raw = await env.backend.call("settings.snapshot", {});
      const norm = normalizeSettingsSnapshot(raw);
      setSnapshot(norm);
      setMirrorDraft(norm.settings.behavior.downloadMirrorPrefix);
      theme.applyAppearance(norm.settings.appearance);
    } catch {
      // 忽略离线首帧异常
    }
  };

  const loadLogs = async () => {
    try {
      const res = await env.backend.call("diagnostics.queryLogs", { limit: 200 });
      setLogs((res.entries as LogEntry[]) ?? []);
    } catch {
      // 忽略异常
    }
  };

  useEffect(() => {
    void loadSettings();
    let cancelled = false;
    void env.backend
      .call("updater.status", {})
      .then((raw) => {
        if (!cancelled) setUpdaterStatus(normalizeUpdaterStatus(raw));
      })
      .catch(() => {});
    const unsubStatus = env.backend.subscribe("updater.status", (raw) => {
      setUpdaterStatus(normalizeUpdaterStatus(raw));
    });
    const unsubProgress = env.backend.subscribe("updater.progress", (raw) => {
      setUpdaterStatus(normalizeUpdaterStatus(raw));
    });
    return () => {
      cancelled = true;
      unsubStatus();
      unsubProgress();
    };
  }, [env]);

  const openUpdaterModal = (st: UpdaterStatus) => {
    dispatchUpdaterPrompt(
      st,
      () => {
        void env.backend.call("updater.install", {}).catch(() => {});
      },
      {
        onRetry: () => {
          void handleManualCheckUpdate();
        },
        onSkipVersion: (ver) => {
          void env.backend.call("updater.skipVersion", { version: ver }).catch(() => {});
        },
      },
    );
  };

  const handleManualCheckUpdate = async () => {
    if (checkingUpdate) return;
    setCheckingUpdate(true);
    try {
      const raw = await env.backend.call("updater.check", { manual: true });
      const st = normalizeUpdaterStatus(raw);
      setUpdaterStatus(st);
      if (st.hasUpdate || st.readyToInstall) {
        openUpdaterModal(st);
      } else if (st.phase === "Unsupported") {
        showMoteToast(st.message || "当前为开发或未打包模式，自更新未启用");
      } else if (st.phase === "Failed") {
        showMoteToast(st.message || "检查更新失败，请检查网络或代理设置");
      } else {
        showMoteToast(`当前已是最新版本 v${st.currentVersion}`);
      }
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "检查更新失败");
    } finally {
      setCheckingUpdate(false);
    }
  };

  useEffect(() => {
    if (activeTab === "diagnostics") {
      void loadLogs();
    }
  }, [activeTab]);

  const saveSettings = async (next: AppSettings, toastMsg?: string) => {
    setSnapshot((prev) => ({ ...prev, settings: next }));
    theme.applyAppearance(next.appearance);
    try {
      const raw = await env.backend.call("settings.update", next as unknown as Record<string, unknown>);
      const norm = normalizeSettingsSnapshot(raw);
      setSnapshot(norm);
      if (toastMsg) showMoteToast(toastMsg);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存设置失败");
    }
  };

  const handleExportBackup = async (encrypted: boolean) => {
    if (encrypted && !backupPassphrase.trim()) {
      showMoteToast("请先输入加密主密码");
      return;
    }
    try {
      const res = await env.backend.call("settings.exportBackup", {
        passphrase: encrypted ? backupPassphrase.trim() : "",
      });
      setLastBackupResult(res);
      setBackupPassphrase("");
      showMoteToast(encrypted ? "已导出加密快照及离线单 HTML 解密器" : "已导出明文 JSON 备份");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "导出备份失败");
    }
  };

  const handlePreviewBackup = async (targetPath?: string) => {
    const clean = (targetPath ?? importPath).trim();
    if (!clean) {
      showMoteToast("请先选择或输入备份文件路径");
      return;
    }
    setImportBusy(true);
    try {
      const prev = (await env.backend.call("settings.previewBackup", {
        path: clean,
        passphrase: importPass.trim() || undefined,
      })) as unknown as BackupPreviewResult;
      setImportPreview(prev);
      if (prev.needsPassword) {
        showMoteToast("检测到加密备份，请输入主密码后点击「验证解密」");
      }
    } catch (err) {
      setImportPreview(null);
      showMoteToast(err instanceof Error ? err.message : "解析备份失败");
    } finally {
      setImportBusy(false);
    }
  };

  const handleConfirmImport = async () => {
    if (!importPreview || importPreview.needsPassword) return;
    setImportBusy(true);
    try {
      const res = await env.backend.call("settings.importBackup", {
        path: importPreview.path,
        passphrase: importPass.trim() || undefined,
        restoreSettings: true,
        restoreAIHub: true,
      });
      setImportPreview(null);
      setImportPass("");
      await loadSettings();
      showMoteToast(`恢复成功：已合并 ${res.restoredAccounts} 个 AI 账号与 ${res.restoredMcps} 个 MCP 配置`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "恢复备份失败");
    } finally {
      setImportBusy(false);
    }
  };

  const s = snapshot.settings;

  return (
    <div className="flex w-full flex-col gap-3.5 p-4">
      {/* 单行极简顶栏 */}
      <MoteToolbar>
        <MoteSegmentedTabs
          variant="subtle"
          value={activeTab}
          onChange={setActiveTab}
          items={[
            { id: "appearance", label: "外观", icon: <Palette size={13} />, testId: "settings-tab-appearance" },
            { id: "behavior", label: "托盘与源", icon: <SlidersHorizontal size={13} />, testId: "settings-tab-behavior" },
            { id: "backup", label: "数据备份", icon: <Database size={13} />, testId: "settings-tab-backup" },
            { id: "diagnostics", label: "诊断日志", icon: <Terminal size={13} />, testId: "settings-tab-diagnostics" },
          ]}
        />
        <span className="hidden text-[11px] sm:inline" style={{ color: "var(--mote-text-tertiary)" }}>
          修改自动落盘 · 本地零上传
        </span>
      </MoteToolbar>

      {activeTab === "appearance" && (
        <div className="grid gap-3.5 md:grid-cols-2">
          <MoteCard className="flex flex-col gap-4 p-5">
            <div className="flex items-center justify-between">
              <div>
                <div className="text-[14px] font-semibold">360° 强调色</div>
                <div className="text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
                  自动匹配 WCAG 文字对比与柔和底纹
                </div>
              </div>
              <span
                className="rounded-full px-2.5 py-0.5 font-mono text-xs font-semibold"
                style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
              >
                {s.appearance.accentColor}
              </span>
            </div>

            <HexColorPicker
              color={s.appearance.accentColor}
              onChange={(hex) =>
                void saveSettings({
                  ...s,
                  appearance: { ...s.appearance, accentColor: hex.toUpperCase() },
                })
              }
              style={{ width: "100%", height: "160px" }}
            />

            <div className="grid grid-cols-6 gap-2">
              {AccentPresets.map((preset) => {
                const selected = preset.hex.toUpperCase() === s.appearance.accentColor.toUpperCase();
                return (
                  <button
                    key={preset.id}
                    type="button"
                    title={preset.label}
                    aria-label={preset.label}
                    onClick={() =>
                      void saveSettings({
                        ...s,
                        appearance: { ...s.appearance, accentColor: preset.hex },
                      })
                    }
                    className="flex h-8 items-center justify-center rounded-[9px] cursor-pointer transition-transform hover:scale-105"
                    style={{
                      backgroundColor: preset.hex,
                      boxShadow: selected ? "0 0 0 2px var(--mote-surface), 0 0 0 4px var(--mote-text-primary)" : "none",
                    }}
                  >
                    {selected && <Check size={14} strokeWidth={2.8} color="#ffffff" />}
                  </button>
                );
              })}
            </div>
          </MoteCard>

          <MoteCard className="flex flex-col gap-5 p-5">
            <div>
              <div className="text-[14px] font-semibold">明暗主题</div>
              <div className="mt-2.5 grid grid-cols-3 gap-2">
                {(
                  [
                    { id: "system", label: "跟随系统", icon: <Monitor size={14} /> },
                    { id: "light", label: "冷浅灰", icon: <Sun size={14} /> },
                    { id: "dark", label: "冷夜深色", icon: <Moon size={14} /> },
                  ] as const
                ).map((item) => {
                  const active = s.appearance.themeMode === item.id;
                  return (
                    <button
                      key={item.id}
                      type="button"
                      data-testid={`theme-mode-${item.id}`}
                      onClick={() =>
                        void saveSettings({
                          ...s,
                          appearance: { ...s.appearance, themeMode: item.id as ThemeMode },
                        })
                      }
                      className="mote-focus-ring flex h-10 items-center justify-center gap-1.5 rounded-[11px] text-xs font-medium cursor-pointer transition-all"
                      style={{
                        backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                        color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                        border: active ? "1px solid var(--mote-accent-ring)" : "1px solid transparent",
                      }}
                    >
                      {item.icon}
                      {item.label}
                    </button>
                  );
                })}
              </div>
            </div>

            <div>
              <div className="flex items-center justify-between">
                <span className="text-[14px] font-semibold">正文基准字号</span>
                <span className="font-mono text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
                  {s.appearance.fontSize}px
                </span>
              </div>
              <div className="mt-2.5 grid grid-cols-3 gap-2">
                {([14, 16, 18] as const).map((sz) => {
                  const active = s.appearance.fontSize === sz;
                  return (
                    <button
                      key={sz}
                      type="button"
                      onClick={() =>
                        void saveSettings({
                          ...s,
                          appearance: { ...s.appearance, fontSize: sz },
                        })
                      }
                      className="mote-focus-ring h-9 rounded-[10px] text-xs font-medium cursor-pointer transition-all"
                      style={{
                        backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                        color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                        border: active ? "1px solid var(--mote-accent-ring)" : "1px solid transparent",
                      }}
                    >
                      {sz === 14 ? "紧凑 14px" : sz === 16 ? "舒适 16px" : "大字 18px"}
                    </button>
                  );
                })}
              </div>
            </div>

            <div>
              <div className="flex items-center justify-between">
                <span className="text-[14px] font-semibold">界面比例缩放 (rem)</span>
                <span className="font-mono text-xs font-semibold tabular-nums" style={{ color: "var(--mote-accent)" }}>
                  {s.appearance.uiScale}%
                </span>
              </div>
              <input
                type="range"
                min={90}
                max={125}
                step={5}
                value={s.appearance.uiScale}
                onChange={(e) =>
                  void saveSettings({
                    ...s,
                    appearance: { ...s.appearance, uiScale: Number(e.target.value) },
                  })
                }
                className="mt-3 w-full cursor-pointer"
              />
              <div className="mt-1 flex justify-between text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                <span>90%</span>
                <span>100% 标准</span>
                <span>125%</span>
              </div>
            </div>
          </MoteCard>
        </div>
      )}

      {activeTab === "behavior" && (
        <div className="flex flex-col gap-3.5">
          <MoteCard className="flex flex-col gap-4 p-5" data-testid="settings-updater-card">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex flex-col gap-1">
                <div className="flex flex-wrap items-center gap-2">
                  <Sparkles size={15} style={{ color: "var(--mote-accent)" }} />
                  <span className="text-[14px] font-semibold">应用版本与自动更新</span>
                  <MoteBadge tone="neutral">v{updaterStatus.currentVersion || snapshot.appVersion}</MoteBadge>
                  {updaterStatus.readyToInstall ? (
                    <MoteBadge tone="success">已就绪 v{updaterStatus.latestVersion}</MoteBadge>
                  ) : updaterStatus.phase === "Downloading" ? (
                    <MoteBadge tone="accent">下载中 {updaterStatus.progressPercent}%</MoteBadge>
                  ) : updaterStatus.phase === "Failed" ? (
                    <MoteBadge tone="danger">更新失败</MoteBadge>
                  ) : !updaterStatus.updateEnabled ? (
                    <MoteBadge tone="neutral">开发模式</MoteBadge>
                  ) : (
                    <MoteBadge tone="neutral">已是最新</MoteBadge>
                  )}
                </div>
                <div className="text-xs" style={{ color: "var(--mote-text-secondary)" }}>
                  基于 MyGo 公开 GitHub Release 免 Token 直连与 Ed25519 防篡改签名验签，自动复用系统代理与下方镜像加速源。
                </div>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                {updaterStatus.readyToInstall ? (
                  <>
                    <MoteButton size="sm" variant="secondary" onClick={() => openUpdaterModal(updaterStatus)}>
                      查看更新内容
                    </MoteButton>
                    <MoteButton
                      size="sm"
                      variant="primary"
                      data-testid="settings-relaunch-update-btn"
                      onClick={() => void env.backend.call("updater.install", {}).catch(() => {})}
                    >
                      立即重启更新
                    </MoteButton>
                  </>
                ) : (
                  <MoteButton
                    size="sm"
                    variant="primary"
                    disabled={checkingUpdate || updaterStatus.phase === "Downloading"}
                    data-testid="settings-check-update-btn"
                    icon={<RefreshCw size={13} className={checkingUpdate ? "animate-spin" : ""} />}
                    onClick={() => void handleManualCheckUpdate()}
                  >
                    {checkingUpdate
                      ? "检查中..."
                      : updaterStatus.phase === "Downloading"
                        ? `下载中 ${updaterStatus.progressPercent}%`
                        : "检查更新"}
                  </MoteButton>
                )}
              </div>
            </div>

            <div
              className="flex items-center justify-between gap-4 pt-4"
              style={{ borderTop: "1px solid var(--mote-border)" }}
            >
              <div>
                <div className="text-[13px] font-semibold">启动及回到前台时自动检查更新</div>
                <div className="mt-0.5 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
                  发现新版本后自动静默下载并完成本地验签替换，重启即可无缝升级。
                </div>
              </div>
              <MoteSwitch
                checked={autoCheckUpdate}
                ariaLabel="启动及回到前台时自动检查更新"
                onChange={(v) => {
                  setAutoCheckUpdate(v);
                  showMoteToast(v ? "已开启自动检查更新" : "已关闭自动检查更新");
                }}
              />
            </div>
          </MoteCard>

          <MoteCard className="flex flex-col gap-4 p-5">
          <div className="flex items-center justify-between gap-4">
            <div>
              <div className="text-[14px] font-semibold">关闭窗口退入托盘并卸载渲染进程</div>
              <div className="mt-0.5 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
                关闭主窗后自动释放 WebView2 百兆内存，后台任务队列与本机调度继续静默保活。
              </div>
            </div>
            <MoteSwitch
              checked={s.behavior.closeToTray}
              ariaLabel="关闭窗口退入托盘"
              onChange={(v) =>
                void saveSettings({ ...s, behavior: { ...s.behavior, closeToTray: v } }, "已更新窗口关闭策略")
              }
            />
          </div>

          <div
            className="flex items-center justify-between gap-4 pt-4"
            style={{ borderTop: "1px solid var(--mote-border)" }}
          >
            <div>
              <div className="text-[14px] font-semibold">开机静默自启到托盘</div>
              <div className="mt-0.5 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
                系统登录后静默驻留托盘不打扰桌面，随时响应唤起与本地批处理任务。
              </div>
            </div>
            <MoteSwitch
              checked={s.behavior.openAtLogin}
              ariaLabel="开机静默自启"
              onChange={(v) =>
                void saveSettings({ ...s, behavior: { ...s.behavior, openAtLogin: v } }, "已同步开机自启配置")
              }
            />
          </div>

          <div
            className="flex flex-col gap-2 pt-4"
            style={{ borderTop: "1px solid var(--mote-border)" }}
          >
            <div className="text-[14px] font-semibold">引擎下载加速镜像前缀（可选）</div>
            <div className="text-xs" style={{ color: "var(--mote-text-secondary)" }}>
              默认直连 GitHub Release 并校验 SHA-256；受限网络可填加速前缀，失败自动回退官方源。
            </div>
            <div className="mt-1 flex items-center gap-2">
              <MoteInput
                value={mirrorDraft}
                onChange={(e) => setMirrorDraft(e.target.value)}
                placeholder="例如 https://ghfast.top（留空直连官方源）"
              />
              <MoteButton
                variant="primary"
                onClick={() =>
                  void saveSettings(
                    { ...s, behavior: { ...s.behavior, downloadMirrorPrefix: mirrorDraft.trim() } },
                    "已保存下载镜像配置",
                  )
                }
              >
                保存
              </MoteButton>
            </div>
          </div>
          </MoteCard>
        </div>
      )}

      {activeTab === "backup" && (
        <div className="flex flex-col gap-3.5">
          <MoteCard className="flex flex-col gap-3 p-5">
            <div className="text-[14px] font-semibold">本地数据目录</div>
            <div className="grid gap-2.5 text-xs sm:grid-cols-3">
              {[
                { label: "数据根目录", path: snapshot.dataDir },
                { label: "受管引擎目录", path: snapshot.enginesDir },
                { label: "安全快照与备份", path: snapshot.backupsDir },
              ].map((row) => (
                <div
                  key={row.label}
                  className="flex flex-col justify-between gap-2.5 rounded-[12px] p-3.5"
                  style={{ backgroundColor: "var(--mote-surface-subtle)" }}
                >
                  <span style={{ color: "var(--mote-text-tertiary)" }}>{row.label}</span>
                  <span className="truncate font-mono text-[11px]" title={row.path}>
                    {row.path || "--"}
                  </span>
                  <MoteButton
                    size="sm"
                    variant="secondary"
                    icon={<FolderOpen size={12} />}
                    onClick={() =>
                      void env.backend.call("host.openPath", { path: row.path }).catch(() => {})
                    }
                  >
                    打开目录
                  </MoteButton>
                </div>
              ))}
            </div>
          </MoteCard>

          <WebdavSyncSection onRestored={loadSettings} />

          <MoteCard className="flex flex-col gap-3.5 p-5">
            <div className="flex items-center gap-2">
              <Shield size={16} style={{ color: "var(--mote-accent)" }} />
              <span className="text-[14px] font-semibold">
                加密备份与单文件离线 HTML 解密器
              </span>
            </div>
            <p className="text-xs leading-5" style={{ color: "var(--mote-text-secondary)" }}>
              使用 PBKDF2-SHA256 + AES-256-GCM 加密导出，并同目录生成零 CDN 单文件 `.html` 解密逃生舱，换机脱机即可还原。
            </p>
            <div className="flex flex-wrap items-center gap-2">
              <div className="min-w-[240px] flex-1">
                <MoteInput
                  type="password"
                  value={backupPassphrase}
                  onChange={(e) => setBackupPassphrase(e.target.value)}
                  placeholder="设置加密主密码（留空可明文导出）"
                />
              </div>
              <MoteButton variant="primary" icon={<Download size={14} />} onClick={() => void handleExportBackup(true)}>
                加密导出 + 解密器
              </MoteButton>
              <MoteButton variant="secondary" onClick={() => void handleExportBackup(false)}>
                明文 JSON
              </MoteButton>
            </div>
            {lastBackupResult && (
              <div
                className="rounded-[11px] p-3 text-xs"
                style={{ backgroundColor: "var(--mote-success-soft)", color: "var(--mote-success)" }}
              >
                <div>备份文件：{lastBackupResult.backupPath}</div>
                {lastBackupResult.decryptorHtmlPath && (
                  <div className="mt-1">离线解密器：{lastBackupResult.decryptorHtmlPath}</div>
                )}
              </div>
            )}
          </MoteCard>

          <MoteCard className="flex flex-col gap-3.5 p-5">
            <div className="flex items-center gap-2">
              <Upload size={16} style={{ color: "var(--mote-accent)" }} />
              <span className="text-[14px] font-semibold">导入与恢复备份（恢复前强制校验预览）</span>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <div className="min-w-[240px] flex-1">
                <MoteInput
                  value={importPath}
                  onChange={(e) => {
                    setImportPath(e.target.value);
                    setImportPreview(null);
                  }}
                  placeholder="选择 .json 或 .mote.enc.json 备份文件路径..."
                />
              </div>
              <MoteButton
                variant="secondary"
                icon={<FolderOpen size={13} />}
                onClick={async () => {
                  const res = await env.backend.call("host.pickFile", { title: "选择 Mote 备份文件" });
                  if (res.path) {
                    setImportPath(res.path);
                    void handlePreviewBackup(res.path);
                  }
                }}
              >
                选择备份
              </MoteButton>
              <MoteButton variant="secondary" disabled={importBusy || !importPath.trim()} onClick={() => void handlePreviewBackup()}>
                校验预览
              </MoteButton>
            </div>

            {importPreview?.needsPassword && (
              <div className="flex flex-wrap items-center gap-2">
                <div className="min-w-[220px] flex-1">
                  <MoteInput
                    type="password"
                    value={importPass}
                    onChange={(e) => setImportPass(e.target.value)}
                    placeholder="输入该加密备份的主密码进行解密预览..."
                  />
                </div>
                <MoteButton variant="primary" disabled={importBusy || !importPass.trim()} onClick={() => void handlePreviewBackup()}>
                  验证解密
                </MoteButton>
              </div>
            )}

            {importPreview && !importPreview.needsPassword && (
              <div
                className="flex flex-wrap items-center justify-between gap-3 rounded-[11px] p-3.5 text-xs"
                style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
              >
                <div className="flex flex-col gap-1">
                  <div className="flex items-center gap-2 font-semibold">
                    <span>{importPreview.fileName}</span>
                    <MoteBadge tone={importPreview.encrypted ? "accent" : "neutral"}>
                      {importPreview.encrypted ? "已解密验证" : "明文备份"}
                    </MoteBadge>
                    <span className="font-mono text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                      {formatBytes(importPreview.sizeBytes)}
                    </span>
                  </div>
                  <div style={{ color: "var(--mote-text-secondary)" }}>
                    导出时间：{importPreview.exportedAt || "--"} · 包含设置：{importPreview.hasSettings ? "是" : "否"} · AI 账号：{importPreview.accountCount} 个 · MCP：{importPreview.mcpCount} 个
                  </div>
                </div>
                <MoteButton variant="primary" size="sm" disabled={importBusy} onClick={() => void handleConfirmImport()}>
                  确认合并恢复
                </MoteButton>
              </div>
            )}
          </MoteCard>
        </div>
      )}

      {activeTab === "diagnostics" && (
        <MoteCard className="flex flex-col gap-3 p-4">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2">
              <span className="text-[13px] font-semibold">本地脱敏运行日志</span>
              <MoteBadge tone="neutral">{logs.length} 条</MoteBadge>
            </div>
            <div className="flex items-center gap-1.5">
              <MoteIconButton title="刷新日志" onClick={() => void loadLogs()}>
                <RefreshCw size={13} />
              </MoteIconButton>
              <MoteIconButton
                variant="danger"
                title="清空日志"
                onClick={async () => {
                  await env.backend.call("diagnostics.clearLogs", {});
                  setLogs([]);
                }}
              >
                <Trash2 size={13} />
              </MoteIconButton>
            </div>
          </div>

          <div
            className="max-h-[460px] overflow-y-auto rounded-[11px] p-3.5 font-mono text-[12px] leading-6"
            style={{ backgroundColor: "var(--mote-surface-subtle)" }}
          >
            {logs.length === 0 ? (
              <div className="py-10 text-center" style={{ color: "var(--mote-text-tertiary)" }}>
                暂无运行日志
              </div>
            ) : (
              logs.map((entry) => (
                <div key={entry.id} className="flex gap-2">
                  <span style={{ color: "var(--mote-text-tertiary)" }}>
                    {formatTimeShort(entry.timestamp)}
                  </span>
                  <span
                    className="font-semibold"
                    style={{
                      color:
                        entry.level === "ERROR"
                          ? "var(--mote-danger)"
                          : entry.level === "WARN"
                            ? "var(--mote-warning)"
                            : "var(--mote-accent)",
                    }}
                  >
                    [{entry.level}]
                  </span>
                  <span style={{ color: "var(--mote-text-secondary)" }}>({entry.scope})</span>
                  <span className="break-all" style={{ color: "var(--mote-text-primary)" }}>
                    {entry.message}
                  </span>
                </div>
              ))
            )}
          </div>
        </MoteCard>
      )}
    </div>
  );
};
