import React, { useEffect, useState } from "react";
import { HexColorPicker } from "react-colorful";
import {
  Download,
  FolderOpen,
  Monitor,
  Moon,
  RefreshCw,
  Shield,
  Sun,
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
  MoteInput,
  MoteSwitch,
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
    <div className="mx-auto flex w-full max-w-[1000px] flex-col gap-4 p-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-[18px] font-bold" style={{ color: "var(--mote-text-primary)" }}>
            设置与偏好
          </h1>
          <p className="mt-0.5 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
            冷浅灰 / 冷夜通透单骨架 · 所有设置修改即时落盘，支持零 CDN 离线 HTML 逃生舱备份。
          </p>
        </div>

        <div
          className="inline-flex items-center gap-1 rounded-[10px] p-1"
          style={{
            backgroundColor: "var(--mote-surface)",
            border: "1px solid var(--mote-border)",
          }}
        >
          {(
            [
              { id: "appearance", label: "外观" },
              { id: "behavior", label: "托盘与引擎源" },
              { id: "backup", label: "数据主权与备份" },
              { id: "diagnostics", label: "诊断日志" },
            ] as const
          ).map((tab) => {
            const active = activeTab === tab.id;
            return (
              <button
                key={tab.id}
                type="button"
                data-testid={`settings-tab-${tab.id}`}
                onClick={() => setActiveTab(tab.id)}
                className="h-7 rounded-[7px] px-3 text-xs font-medium cursor-pointer transition-colors"
                style={{
                  backgroundColor: active ? "var(--mote-accent)" : "transparent",
                  color: active ? "var(--mote-on-accent)" : "var(--mote-text-secondary)",
                }}
              >
                {tab.label}
              </button>
            );
          })}
        </div>
      </div>

      {activeTab === "appearance" && (
        <div className="grid gap-4 md:grid-cols-2">
          {/* 360° WCAG 强调色轮（置于首位）+ 6 预设 */}
          <MoteCard className="flex flex-col gap-4 p-5">
            <div className="flex items-center justify-between">
              <div>
                <div className="text-[14px] font-semibold">360° WCAG 强调色</div>
                <div className="text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
                  自动计算文字反色与柔和底纹对比度
                </div>
              </div>
              <span className="font-mono text-xs font-semibold" style={{ color: "var(--mote-accent)" }}>
                {s.appearance.accentColor}
              </span>
            </div>

            <div className="flex flex-col gap-3">
              <HexColorPicker
                color={s.appearance.accentColor}
                onChange={(hex) =>
                  void saveSettings({
                    ...s,
                    appearance: { ...s.appearance, accentColor: hex.toUpperCase() },
                  })
                }
                style={{ width: "100%", height: "156px" }}
              />
              <div className="grid grid-cols-6 gap-2">
                {AccentPresets.map((preset) => {
                  const selected =
                    preset.hex.toUpperCase() === s.appearance.accentColor.toUpperCase();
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
                      className="h-7 rounded-[7px] cursor-pointer transition-transform hover:scale-105"
                      style={{
                        backgroundColor: preset.hex,
                        boxShadow: selected ? "inset 0 0 0 2px #fff, 0 0 0 2px var(--mote-text-primary)" : "none",
                      }}
                    />
                  );
                })}
              </div>
            </div>
          </MoteCard>

          {/* 主题模式 + 字号 + rem 缩放 */}
          <MoteCard className="flex flex-col gap-5 p-5">
            <div>
              <div className="text-[14px] font-semibold">明暗主题模式</div>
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
                      className="flex h-9 items-center justify-center gap-1.5 rounded-[8px] text-xs font-medium cursor-pointer transition-colors"
                      style={{
                        backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-app-bg)",
                        color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                        border: active
                          ? "1px solid var(--mote-accent)"
                          : "1px solid var(--mote-border)",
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
                      className="h-9 rounded-[8px] text-xs font-medium cursor-pointer"
                      style={{
                        backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-app-bg)",
                        color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                        border: active
                          ? "1px solid var(--mote-accent)"
                          : "1px solid var(--mote-border)",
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
                <span className="font-mono text-xs font-semibold" style={{ color: "var(--mote-accent)" }}>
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
                关闭主窗后自动销毁 WebView2 释放百兆内存，本地 AI 代理网关与后台任务队列继续无感保活。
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
                系统登录后静默驻留托盘不弹出主窗，随时为编程 CLI 提供本地多账号代理服务。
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
              默认直连官方 GitHub Release 并校验 SHA-256；若网络受限可填写可信加速前缀（失败时自动回退官方源）。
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
        <div className="flex flex-col gap-4">
          <MoteCard className="flex flex-col gap-3 p-5">
            <div className="text-[14px] font-semibold">本地数据目录</div>
            <div className="grid gap-2 text-xs sm:grid-cols-3">
              {[
                { label: "数据根目录", path: snapshot.dataDir },
                { label: "受管引擎目录", path: snapshot.enginesDir },
                { label: "安全快照与备份", path: snapshot.backupsDir },
              ].map((row) => (
                <div
                  key={row.label}
                  className="flex flex-col justify-between gap-2 rounded-[8px] p-3"
                  style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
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

          <MoteCard className="flex flex-col gap-3 p-5">
            <div className="flex items-center gap-2">
              <Shield size={16} style={{ color: "var(--mote-accent)" }} />
              <span className="text-[14px] font-semibold">
                导出本地快照与单文件离线 HTML 解密器
              </span>
            </div>
            <p className="text-xs leading-5" style={{ color: "var(--mote-text-secondary)" }}>
              输入主密码后使用 PBKDF2-SHA256 + AES-256-GCM 加密打包，并同目录生成零 CDN 单文件离线 `.html` 解密逃生舱——未来换机不装 Mote 也能双击浏览器脱机还原数据。
            </p>
            <div className="flex flex-wrap items-center gap-2">
              <div className="min-w-[240px] flex-1">
                <MoteInput
                  type="password"
                  value={backupPassphrase}
                  onChange={(e) => setBackupPassphrase(e.target.value)}
                  placeholder="设置加密主密码（留空可选择明文导出）"
                />
              </div>
              <MoteButton variant="primary" icon={<Download size={14} />} onClick={() => void handleExportBackup(true)}>
                加密导出 + 离线解密器
              </MoteButton>
              <MoteButton variant="secondary" onClick={() => void handleExportBackup(false)}>
                明文 JSON 导出
              </MoteButton>
            </div>
            {lastBackupResult && (
              <div
                className="rounded-[8px] p-3 text-xs"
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
              <span className="text-[14px] font-semibold">本地脱敏运行日志</span>
              <MoteBadge tone="neutral">{logs.length} 条</MoteBadge>
            </div>
            <div className="flex items-center gap-2">
              <MoteButton size="sm" variant="secondary" icon={<RefreshCw size={13} />} onClick={() => void loadLogs()}>
                刷新
              </MoteButton>
              <MoteButton
                size="sm"
                variant="danger"
                icon={<Trash2 size={13} />}
                onClick={async () => {
                  await env.backend.call("diagnostics.clearLogs", {});
                  setLogs([]);
                }}
              >
                清空
              </MoteButton>
            </div>
          </div>

          <div
            className="max-h-[420px] overflow-y-auto rounded-[8px] p-3 font-mono text-[12px] leading-6"
            style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
          >
            {logs.length === 0 ? (
              <div className="py-8 text-center" style={{ color: "var(--mote-text-tertiary)" }}>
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
