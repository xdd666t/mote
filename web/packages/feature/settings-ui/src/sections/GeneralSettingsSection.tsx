import React from "react";
import {
  AlertTriangle,
  ExternalLink,
  Globe,
  Power,
  RefreshCw,
  Sparkles,
  Wrench,
  X,
} from "lucide-react";
import type { AppSettings, SettingsSnapshot, StartupStatus, UpdaterStatus } from "@mote/domain";
import {
  MoteBadge,
  MoteButton,
  MoteCard,
  MoteInput,
  MoteProgressBar,
  MoteSwitch,
} from "@mote/core-design-system";
import { McpAutomationCard } from "./McpAutomationCard";

export interface GeneralSettingsSectionProps {
  readonly snapshot: SettingsSnapshot;
  readonly updaterStatus: UpdaterStatus;
  readonly checkingUpdate: boolean;
  readonly autoCheckUpdate: boolean;
  readonly mirrorDraft: string;
  readonly onChangeMirrorDraft: (val: string) => void;
  readonly onSaveSettings: (next: AppSettings, toastMsg?: string) => Promise<void> | void;
  readonly onToggleAutoCheckUpdate: (next: boolean) => void;
  readonly onManualCheckUpdate: () => Promise<void> | void;
  readonly onOpenUpdaterModal: (status: UpdaterStatus) => void;
  readonly onInstallUpdate: () => void;
  readonly onOpenSystemStartupSettings: () => void;
}

function resolveStartupBadge(startup: StartupStatus): {
  tone: "success" | "neutral" | "warning" | "danger";
  label: string;
  dot?: boolean;
} {
  switch (startup.state) {
    case "enabled":
      return { tone: "success", label: "已生效", dot: true };
    case "stale_path":
      return { tone: "warning", label: "路径已变更", dot: true };
    case "blocked_by_system":
      return { tone: "danger", label: "已被系统禁用", dot: true };
    case "unsupported":
      return { tone: "neutral", label: "仅安装版可用" };
    default:
      return { tone: "neutral", label: "未开启" };
  }
}

export const GeneralSettingsSection: React.FC<GeneralSettingsSectionProps> = ({
  snapshot,
  updaterStatus,
  checkingUpdate,
  autoCheckUpdate,
  mirrorDraft,
  onChangeMirrorDraft,
  onSaveSettings,
  onToggleAutoCheckUpdate,
  onManualCheckUpdate,
  onOpenUpdaterModal,
  onInstallUpdate,
  onOpenSystemStartupSettings,
}) => {
  const s = snapshot.settings;
  const startup = snapshot.startup;
  const startupBadge = resolveStartupBadge(startup);
  const startupUnsupported = startup.state === "unsupported";
  const trimmedDraft = mirrorDraft.trim().replace(/\/+$/, "");
  const savedMirror = s.behavior.downloadMirrorPrefix.trim().replace(/\/+$/, "");
  const mirrorDirty = trimmedDraft !== savedMirror;

  const commitMirror = (nextPrefix: string, toastMsg: string) => {
    void onSaveSettings(
      { ...s, behavior: { ...s.behavior, downloadMirrorPrefix: nextPrefix } },
      toastMsg,
    );
  };

  return (
    <div className="flex flex-col gap-3.5" data-testid="settings-general-section">
      {/* 1. 启动与驻留 */}
      <MoteCard className="flex flex-col p-5" data-testid="settings-startup-card">
        <div className="mb-3 flex items-center gap-2">
          <Power size={15} style={{ color: "var(--mote-accent)" }} />
          <span className="text-[13px] font-semibold tracking-tight">启动与驻留</span>
        </div>

        {/* 开机自启总开关 */}
        <div className="flex items-center justify-between gap-4 py-1">
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-[14px] font-semibold">开机自启</span>
              <span data-testid="startup-status-badge" className="inline-flex">
                <MoteBadge tone={startupBadge.tone} dot={startupBadge.dot}>
                  {startupBadge.label}
                </MoteBadge>
              </span>
            </div>
            <div className="mt-0.5 text-xs leading-5" style={{ color: "var(--mote-text-secondary)" }}>
              系统登录后自动启动 Mote，持续提供任务栏监控与后台守护。
            </div>
          </div>
          <MoteSwitch
            checked={s.behavior.openAtLogin}
            disabled={startupUnsupported}
            ariaLabel="开机自启"
            onChange={(v) =>
              void onSaveSettings(
                { ...s, behavior: { ...s.behavior, openAtLogin: v } },
                v ? "已开启开机自启" : "已关闭开机自启",
              )
            }
          />
        </div>

        {/* 异常自启状态诊断条（仅 stale_path / blocked_by_system 渲染，正常态 0px 隐藏） */}
        {startup.state === "stale_path" && (
          <div
            data-testid="startup-stale-banner"
            className="mt-3 flex flex-wrap items-center justify-between gap-2.5 rounded-[10px] px-3.5 py-2.5 text-xs"
            style={{
              backgroundColor: "var(--mote-warning-soft)",
              color: "var(--mote-text-primary)",
            }}
          >
            <div className="flex min-w-0 flex-1 items-start gap-2">
              <AlertTriangle size={14} className="mt-0.5 shrink-0" style={{ color: "var(--mote-warning)" }} />
              <div className="min-w-0">
                <div className="font-medium">系统自启项仍指向旧安装路径</div>
                {startup.registeredPath && (
                  <div className="mt-0.5 truncate font-mono text-[11px]" style={{ color: "var(--mote-text-secondary)" }} title={startup.registeredPath}>
                    旧路径：{startup.registeredPath}
                  </div>
                )}
              </div>
            </div>
            <MoteButton
              size="sm"
              variant="primary"
              data-testid="startup-repair-btn"
              icon={<Wrench size={12} />}
              onClick={() =>
                void onSaveSettings(
                  { ...s, behavior: { ...s.behavior, openAtLogin: true } },
                  "已修复系统开机自启路径",
                )
              }
            >
              修复路径
            </MoteButton>
          </div>
        )}

        {startup.state === "blocked_by_system" && (
          <div
            data-testid="startup-blocked-banner"
            className="mt-3 flex flex-wrap items-center justify-between gap-2.5 rounded-[10px] px-3.5 py-2.5 text-xs"
            style={{
              backgroundColor: "var(--mote-danger-soft)",
              color: "var(--mote-text-primary)",
            }}
          >
            <div className="flex min-w-0 flex-1 items-center gap-2">
              <AlertTriangle size={14} className="shrink-0" style={{ color: "var(--mote-danger)" }} />
              <span>
                {snapshot.hostOs === "darwin"
                  ? "开机自启已在 macOS 系统设置「登录项」中被禁用。"
                  : snapshot.hostOs === "linux"
                    ? "开机自启已在系统自启动设置中被禁用。"
                    : "开机自启已在 Windows 任务管理器或系统启动设置中被禁用。"}
              </span>
            </div>
            <div className="flex shrink-0 items-center gap-1.5">
              <MoteButton
                size="sm"
                variant="secondary"
                data-testid="startup-open-system-btn"
                icon={<ExternalLink size={12} />}
                onClick={onOpenSystemStartupSettings}
              >
                系统启动设置
              </MoteButton>
              <MoteButton
                size="sm"
                variant="primary"
                data-testid="startup-reenable-btn"
                onClick={() =>
                  void onSaveSettings(
                    { ...s, behavior: { ...s.behavior, openAtLogin: true } },
                    "已重新启用开机自启",
                  )
                }
              >
                重新启用
              </MoteButton>
            </div>
          </div>
        )}

        {/* 条件显隐：仅开机自启开启时展示静默驻留托盘子选项，关闭时 0px 收起 */}
        {s.behavior.openAtLogin && (
          <div
            data-testid="startup-silent-row"
            className="mt-3.5 flex items-center justify-between gap-4 rounded-[10px] px-3.5 py-3"
            style={{
              backgroundColor: "var(--mote-surface-subtle)",
              border: "1px solid var(--mote-border)",
            }}
          >
            <div className="min-w-0 flex-1">
              <div className="text-[13px] font-semibold">启动后静默驻留托盘</div>
              <div className="mt-0.5 text-xs leading-5" style={{ color: "var(--mote-text-secondary)" }}>
                {snapshot.hostOs === "darwin"
                  ? "开机直接驻留顶部菜单栏不弹出主窗口，随时可从菜单栏图标唤起；关闭后开机直接打开主界面。"
                  : "开机直接进入系统托盘不弹出主窗口，随时可从系统托盘图标唤起；关闭后开机直接打开主界面。"}
              </div>
            </div>
            <MoteSwitch
              checked={s.behavior.startMinimizedToTray}
              ariaLabel="启动后静默驻留托盘"
              onChange={(v) =>
                void onSaveSettings(
                  { ...s, behavior: { ...s.behavior, startMinimizedToTray: v } },
                  v ? "已设为开机静默驻留托盘" : "已设为开机显示主窗口",
                )
              }
            />
          </div>
        )}

        {/* 关闭窗口行为 */}
        <div
          className="mt-4 flex items-center justify-between gap-4 pt-4"
          style={{ borderTop: "1px solid var(--mote-border)" }}
        >
          <div className="min-w-0 flex-1">
            <div className="text-[14px] font-semibold">关闭窗口时驻留后台</div>
            <div className="mt-0.5 text-xs leading-5" style={{ color: "var(--mote-text-secondary)" }}>
              {snapshot.hostOs === "darwin"
                ? "点击关闭按钮时收进菜单栏并释放界面内存，菜单栏监控与后台任务持续运行。"
                : "点击关闭按钮时收进系统托盘并释放界面内存，状态监控与后台任务持续运行。"}
            </div>
          </div>
          <MoteSwitch
            checked={s.behavior.closeToTray}
            ariaLabel="关闭窗口时驻留后台"
            onChange={(v) =>
              void onSaveSettings({ ...s, behavior: { ...s.behavior, closeToTray: v } }, "已更新窗口关闭方式")
            }
          />
        </div>

        {snapshot.hostOs === "darwin" && (
          <div
            data-testid="settings-hide-dock-row"
            className="mt-4 flex items-center justify-between gap-4 pt-4"
            style={{ borderTop: "1px solid var(--mote-border)" }}
          >
            <div className="min-w-0 flex-1">
              <div className="text-[14px] font-semibold">隐藏 macOS Dock 图标</div>
              <div className="mt-0.5 text-xs leading-5" style={{ color: "var(--mote-text-secondary)" }}>
                开启后应用仅驻留顶部菜单栏，不占用程序坞空间；随时可通过顶部菜单栏图标重新打开主窗口。
              </div>
            </div>
            <MoteSwitch
              checked={Boolean(s.behavior.hideDockIcon)}
              ariaLabel="隐藏 macOS Dock 图标"
              onChange={(v) =>
                void onSaveSettings(
                  { ...s, behavior: { ...s.behavior, hideDockIcon: v } },
                  v ? "已切换为仅菜单栏模式" : "已恢复显示 macOS Dock 图标",
                )
              }
            />
          </div>
        )}
      </MoteCard>

      {/* 2. 应用更新 */}
      <MoteCard className="flex flex-col gap-4 p-5" data-testid="settings-updater-card">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
              <Sparkles size={15} style={{ color: "var(--mote-accent)" }} />
              <span className="text-[14px] font-semibold">应用更新</span>
              <MoteBadge tone="neutral">v{updaterStatus.currentVersion || snapshot.appVersion}</MoteBadge>
              {updaterStatus.readyToInstall ? (
                <MoteBadge tone="success" dot>
                  已就绪 v{updaterStatus.latestVersion}
                </MoteBadge>
              ) : updaterStatus.phase === "Downloading" ? (
                <MoteBadge tone="accent" dot>
                  下载中 {updaterStatus.progressPercent}%
                </MoteBadge>
              ) : updaterStatus.phase === "Failed" ? (
                <MoteBadge tone="danger">检查失败</MoteBadge>
              ) : !updaterStatus.updateEnabled ? (
                <MoteBadge tone="neutral">开发模式</MoteBadge>
              ) : (
                <MoteBadge tone="neutral">已是最新</MoteBadge>
              )}
            </div>
            <div className="mt-1 text-xs leading-5" style={{ color: "var(--mote-text-secondary)" }}>
              自动校验更新签名并复用系统代理与下方下载加速源，安全完成原地升级。
            </div>
          </div>
          <div className="flex shrink-0 flex-wrap items-center gap-2">
            {updaterStatus.readyToInstall ? (
              <>
                <MoteButton size="sm" variant="secondary" onClick={() => onOpenUpdaterModal(updaterStatus)}>
                  查看更新内容
                </MoteButton>
                <MoteButton
                  size="sm"
                  variant="primary"
                  data-testid="settings-relaunch-update-btn"
                  onClick={onInstallUpdate}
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
                onClick={() => void onManualCheckUpdate()}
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

        {updaterStatus.phase === "Downloading" && (
          <MoteProgressBar percent={updaterStatus.progressPercent} tone="accent" height={5} />
        )}

        <div
          className="flex items-center justify-between gap-4 pt-4"
          style={{ borderTop: "1px solid var(--mote-border)" }}
        >
          <div className="min-w-0 flex-1">
            <div className="text-[13px] font-semibold">自动检查更新</div>
            <div className="mt-0.5 text-xs leading-5" style={{ color: "var(--mote-text-secondary)" }}>
              启动或回到前台时后台静默检查并预下载新版本，重启即可无缝升级。
            </div>
          </div>
          <MoteSwitch
            checked={autoCheckUpdate}
            ariaLabel="自动检查更新"
            onChange={onToggleAutoCheckUpdate}
          />
        </div>
      </MoteCard>

      {/* 3. 网络与下载加速 */}
      <MoteCard className="flex flex-col gap-3 p-5" data-testid="settings-mirror-card">
        <div className="flex items-center gap-2">
          <Globe size={15} style={{ color: "var(--mote-accent)" }} />
          <span className="text-[14px] font-semibold">GitHub 下载加速镜像（可选）</span>
        </div>
        <div className="text-xs leading-5" style={{ color: "var(--mote-text-secondary)" }}>
          仅用于加速应用更新与组件下载；留空默认直连 GitHub 官方源，加速失败时自动回退。
        </div>
        <div className="flex items-center gap-2">
          <MoteInput
            value={mirrorDraft}
            onChange={(e) => onChangeMirrorDraft(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && mirrorDirty) {
                e.preventDefault();
                commitMirror(trimmedDraft, "已保存下载镜像配置");
              }
            }}
            placeholder="例如 https://ghfast.top（留空直连官方源）"
          />
          {(savedMirror !== "" || mirrorDraft.trim() !== "") && (
            <MoteButton
              variant="secondary"
              icon={<X size={13} />}
              onClick={() => {
                onChangeMirrorDraft("");
                if (savedMirror !== "") {
                  commitMirror("", "已清除加速镜像，恢复直连官方源");
                }
              }}
            >
              清空
            </MoteButton>
          )}
          <MoteButton
            variant="primary"
            disabled={!mirrorDirty}
            onClick={() => commitMirror(trimmedDraft, "已保存下载镜像配置")}
          >
            保存
          </MoteButton>
        </div>
      </MoteCard>

      {/* 4. CLI 与本机 MCP 接入 */}
      <McpAutomationCard />
    </div>
  );
};
