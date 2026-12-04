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
  Sun,
  Terminal,
  Trash2,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import {
  DefaultAppSettings,
  normalizeSettingsSnapshot,
  type AppSettings,
  type LogEntry,
  type SettingsSnapshot,
  type ThemeMode,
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
  MoteToolbar,
  showMoteToast,
  useMoteTheme,
} from "@mote/core-design-system";

type SettingsTab = "appearance" | "behavior" | "backup" | "diagnostics";

export const SettingsPage: React.FC = () => {
  const env = useAppEnvironment();
  const theme = useMoteTheme();
  const [activeTab, setActiveTab] = useState<SettingsTab>("appearance");
  const [snapshot, setSnapshot] = useState<SettingsSnapshot>(() =>
    normalizeSettingsSnapshot({ settings: DefaultAppSettings }),
  );
  const [mirrorDraft, setMirrorDraft] = useState("");
  const [backupPassphrase, setBackupPassphrase] = useState("");
  const [lastBackupResult, setLastBackupResult] = useState<{
    backupPath: string;
    decryptorHtmlPath?: string;
  } | null>(null);
  const [logs, setLogs] = useState<LogEntry[]>([]);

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
  }, []);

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

  const s = snapshot.settings;

  return (
    <div className="mx-auto flex w-full max-w-[1060px] flex-col gap-3.5 p-5">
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
