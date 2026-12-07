import React, { useCallback, useEffect, useRef, useState } from "react";
import { HexColorPicker } from "react-colorful";
import {
  Check,
  Cloud,
  Database,
  HardDrive,
  Monitor,
  Moon,
  Palette,
  RefreshCw,
  SlidersHorizontal,
  Sparkles,
  Sun,
  Terminal,
  Trash2,
} from "lucide-react";
import {
  MoteQueryKeys,
  useAppEnvironment,
  useQueryClient,
  useRpcQuery,
  useTraceBool,
  useTraceState,
} from "@mote/app-desktop-ipc";
import { OperationTraceKeys } from "@mote/core-persistence";
import {
  DefaultAppSettings,
  dispatchUpdaterPrompt,
  normalizeSettingsSnapshot,
  normalizeUpdaterStatus,
  type AppSettings,
  type LogEntry,
  type SettingsSnapshot,
  type ThemeMode,
  type UpdaterStatus,
} from "@mote/domain";
import { formatTimeShort } from "@mote/core-foundation";
import {
  AccentPresets,
  MoteBadge,
  MoteButton,
  MoteCard,
  MoteIconButton,
  MoteInput,
  MoteSegmentedTabs,
  MoteSwitch,
  showMoteToast,
  useMoteTheme,
} from "@mote/core-design-system";
import { BackupLocalSection } from "./BackupLocalSection";
import { WebdavSyncSection } from "./webdav/WebdavSyncSection";

type SettingsTab = "appearance" | "behavior" | "backup" | "diagnostics";
type BackupSubTab = "webdav" | "local";

const normalizeSettingsTab = (raw: string): SettingsTab =>
  raw === "behavior" || raw === "backup" || raw === "diagnostics" ? raw : "appearance";

const normalizeBackupSubTab = (raw: string): BackupSubTab =>
  raw === "local" ? "local" : "webdav";

const EMPTY_LOGS: LogEntry[] = [];
const DIAGNOSTICS_LOG_PARAMS = { limit: 200 } as const;

export const SettingsPage: React.FC = () => {
  const env = useAppEnvironment();
  const queryClient = useQueryClient();
  const theme = useMoteTheme();
  const [activeTab, setActiveTab] = useTraceState<SettingsTab>(
    OperationTraceKeys.settingsActiveTab,
    normalizeSettingsTab,
  );
  const [snapshot, setSnapshot] = useState<SettingsSnapshot>(() =>
    normalizeSettingsSnapshot({ settings: DefaultAppSettings }),
  );
  const [mirrorDraft, setMirrorDraft] = useState("");
  const [backupSubTab, setBackupSubTab] = useTraceState<BackupSubTab>(
    OperationTraceKeys.settingsBackupSubTab,
    normalizeBackupSubTab,
  );
  const [updaterStatus, setUpdaterStatus] = useState<UpdaterStatus>(() => normalizeUpdaterStatus({}));
  const [checkingUpdate, setCheckingUpdate] = useState(false);
  const [autoCheckUpdate, setAutoCheckUpdate] = useTraceBool(OperationTraceKeys.updaterAutoCheck);
  const settingsRef = useRef<AppSettings>(DefaultAppSettings);
  const saveSeqRef = useRef(0);
  const debounceTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  settingsRef.current = snapshot.settings;

  const logsQuery = useRpcQuery("diagnostics.queryLogs", DIAGNOSTICS_LOG_PARAMS, {
    enabled: activeTab === "diagnostics",
    staleTime: 0,
    select: (res) => (res.entries as LogEntry[]) ?? [],
  });
  const logs = logsQuery.data ?? EMPTY_LOGS;

  const loadSettings = useCallback(async () => {
    try {
      const raw = await env.backend.call("settings.snapshot", {});
      const norm = normalizeSettingsSnapshot(raw);
      settingsRef.current = norm.settings;
      setSnapshot(norm);
      setMirrorDraft(norm.settings.behavior.downloadMirrorPrefix);
      theme.applyAppearance(norm.settings.appearance);
    } catch {
      // 忽略离线首帧异常
    }
  }, [env, theme]);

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
    const unsubSettings = env.backend.subscribe("settings.updated", (raw) => {
      const norm = normalizeSettingsSnapshot(raw);
      settingsRef.current = norm.settings;
      setSnapshot(norm);
      setMirrorDraft(norm.settings.behavior.downloadMirrorPrefix);
      theme.applyAppearance(norm.settings.appearance);
    });
    return () => {
      cancelled = true;
      if (debounceTimerRef.current) {
        clearTimeout(debounceTimerRef.current);
        debounceTimerRef.current = null;
      }
      unsubStatus();
      unsubProgress();
      unsubSettings();
    };
  }, [env, loadSettings, theme]);

  const handleRestored = useCallback(async () => {
    await env.traceManager.hydrateFromBackend();
    await loadSettings();
  }, [env.traceManager, loadSettings]);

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

  const saveSettings = async (next: AppSettings, toastMsg?: string) => {
    if (debounceTimerRef.current) {
      clearTimeout(debounceTimerRef.current);
      debounceTimerRef.current = null;
    }
    const prevSettings = settingsRef.current;
    settingsRef.current = next;
    const seq = ++saveSeqRef.current;
    setSnapshot((prev) => ({ ...prev, settings: next }));
    theme.applyAppearance(next.appearance);
    try {
      const raw = await env.backend.call("settings.update", next as unknown as Record<string, unknown>);
      if (seq === saveSeqRef.current) {
        const norm = normalizeSettingsSnapshot(raw);
        settingsRef.current = norm.settings;
        setSnapshot(norm);
      }
      if (toastMsg) showMoteToast(toastMsg);
    } catch (err) {
      if (seq === saveSeqRef.current) {
        settingsRef.current = prevSettings;
        setSnapshot((prev) => ({ ...prev, settings: prevSettings }));
        theme.applyAppearance(prevSettings.appearance);
      }
      showMoteToast(err instanceof Error ? err.message : "保存设置失败");
    }
  };

  const scheduleSaveSettings = (next: AppSettings) => {
    settingsRef.current = next;
    setSnapshot((prev) => ({ ...prev, settings: next }));
    theme.applyAppearance(next.appearance);
    if (debounceTimerRef.current) {
      clearTimeout(debounceTimerRef.current);
    }
    debounceTimerRef.current = setTimeout(() => {
      debounceTimerRef.current = null;
      void saveSettings(settingsRef.current);
    }, 120);
  };

  const s = snapshot.settings;

  return (
    <div className="flex w-full flex-col gap-2.5 px-3.5 pt-2 pb-3.5">
      {/* 紧凑单行顶栏：去冗余白框，数据备份页右侧直接内嵌双图标子切换 */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <MoteSegmentedTabs
          variant="surface"
          value={activeTab}
          onChange={setActiveTab}
          items={[
            { id: "appearance", label: "外观", icon: <Palette size={13} />, testId: "settings-tab-appearance" },
            { id: "behavior", label: "托盘与源", icon: <SlidersHorizontal size={13} />, testId: "settings-tab-behavior" },
            { id: "backup", label: "数据备份", icon: <Database size={13} />, testId: "settings-tab-backup" },
            { id: "diagnostics", label: "诊断日志", icon: <Terminal size={13} />, testId: "settings-tab-diagnostics" },
          ]}
        />
        {activeTab === "backup" ? (
          <MoteSegmentedTabs
            variant="surface"
            value={backupSubTab}
            onChange={setBackupSubTab}
            items={[
              {
                id: "webdav",
                label: "WebDAV",
                icon: <Cloud size={14} />,
                testId: "backup-subtab-webdav",
              },
              {
                id: "local",
                label: "本地备份",
                icon: <HardDrive size={14} />,
                testId: "backup-subtab-local",
              },
            ]}
          />
        ) : (
          <span className="hidden pr-1 text-[11px] sm:inline" style={{ color: "var(--mote-text-tertiary)" }}>
            修改自动落盘 · 本地零上传
          </span>
        )}
      </div>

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
                scheduleSaveSettings({
                  ...settingsRef.current,
                  appearance: { ...settingsRef.current.appearance, accentColor: hex.toUpperCase() },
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
                  scheduleSaveSettings({
                    ...settingsRef.current,
                    appearance: { ...settingsRef.current.appearance, uiScale: Number(e.target.value) },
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
                关闭主窗后自动释放 WebView2 百兆内存，后台守护与本机调度继续静默保活。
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
            <div className="text-[14px] font-semibold">GitHub 下载加速镜像前缀（可选）</div>
            <div className="text-xs" style={{ color: "var(--mote-text-secondary)" }}>
              默认直连 GitHub Release 并校验 SHA-256；受限网络可填加速前缀，失败自动回退官方源。
            </div>
            <div className="mt-1 flex items-center gap-2">
              <MoteInput
                value={mirrorDraft}
                onChange={(e) => setMirrorDraft(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") {
                    e.preventDefault();
                    void saveSettings(
                      { ...settingsRef.current, behavior: { ...settingsRef.current.behavior, downloadMirrorPrefix: mirrorDraft.trim() } },
                      "已保存下载镜像配置",
                    );
                  }
                }}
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

      {activeTab === "backup" &&
        (backupSubTab === "webdav" ? (
          <WebdavSyncSection onRestored={handleRestored} />
        ) : (
          <BackupLocalSection
            dataDir={snapshot.dataDir}
            enginesDir={snapshot.enginesDir}
            backupsDir={snapshot.backupsDir}
            onRestored={handleRestored}
          />
        ))}

      {activeTab === "diagnostics" && (
        <MoteCard className="flex flex-col gap-3 p-4">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2">
              <span className="text-[13px] font-semibold">本地脱敏运行日志</span>
              <MoteBadge tone="neutral">{logs.length} 条</MoteBadge>
            </div>
            <div className="flex items-center gap-1.5">
              <MoteIconButton title="刷新日志" onClick={() => void logsQuery.refetch()}>
                <RefreshCw size={13} />
              </MoteIconButton>
              <MoteIconButton
                variant="danger"
                title="清空日志"
                onClick={async () => {
                  try {
                    await env.backend.call("diagnostics.clearLogs", {});
                    queryClient.setQueryData(
                      MoteQueryKeys.rpc("diagnostics.queryLogs", DIAGNOSTICS_LOG_PARAMS),
                      { entries: [] },
                    );
                    showMoteToast("已清空运行日志");
                  } catch (err) {
                    showMoteToast(err instanceof Error ? err.message : "清空日志失败");
                  }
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
