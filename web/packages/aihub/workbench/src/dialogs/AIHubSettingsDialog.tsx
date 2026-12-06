import React, { useEffect, useRef, useState } from "react";
import { CalendarCheck2, FolderOpen, Link2, RotateCcw, Settings2, SlidersHorizontal, Trash2 } from "lucide-react";
import type { AIHubSettings, PlatformClientStatus, WorkBuddyCheckinLogRecord } from "@mote/aihub-core";
import { MoteBadge, MoteButton, MoteDialogFrame, MoteInput, MoteSegmentedTabs, MoteSwitch } from "@mote/core-design-system";
import type { CheckinPlatformId, SettingsUpdatePatch } from "@mote/aihub-core";
import { PlatformMetaMap, formatShortDateTime } from "@mote/aihub-core";

export interface AIHubSettingsDialogProps {
  readonly open: boolean;
  readonly settings: AIHubSettings;
  readonly clients: readonly PlatformClientStatus[];
  readonly onClose: () => void;
  readonly onSave: (patch: SettingsUpdatePatch) => Promise<void>;
  readonly onOpenRefreshStrategy?: () => void;
  readonly onPickClientExe: (label: string) => Promise<string | null>;
  readonly onPickDirectory: (title: string) => Promise<string | null>;
  readonly onCheckinAllWorkBuddy: () => Promise<void>;
  readonly onCheckinAllPlatform?: (platform: CheckinPlatformId) => Promise<void>;
  readonly onListCheckinLogs: (platform?: CheckinPlatformId) => Promise<readonly WorkBuddyCheckinLogRecord[]>;
  readonly onClearCheckinLogs: (platform?: CheckinPlatformId) => Promise<boolean>;
}

const PathKeys: readonly { readonly key: string; readonly label: string }[] = [
  { key: "codex", label: "Codex" },
  { key: "antigravity", label: "Antigravity Desktop" },
  { key: "antigravity_ide", label: "Antigravity IDE" },
  { key: "antigravity_cli", label: "Antigravity CLI (agy)" },
  { key: "workbuddy", label: "WorkBuddy" },
  { key: "trae", label: "Trae" },
  { key: "qoder", label: "Qoder" },
  { key: "kiro", label: "Kiro" },
  { key: "cursor", label: "Cursor" },
];

export const AIHubSettingsDialog: React.FC<AIHubSettingsDialogProps> = ({
  open,
  settings,
  clients,
  onClose,
  onSave,
  onOpenRefreshStrategy,
  onPickClientExe,
  onPickDirectory,
  onCheckinAllWorkBuddy,
  onCheckinAllPlatform,
  onListCheckinLogs,
  onClearCheckinLogs,
}) => {
  const [tab, setTab] = useState<"general" | "linkage" | "checkin">("general");
  const [checkinPlatform, setCheckinPlatform] = useState<CheckinPlatformId>("workbuddy");
  const [restartOnSwitch, setRestartOnSwitch] = useState(settings.restartOnSwitch);
  const [privacyMode, setPrivacyMode] = useState(settings.privacyMode);
  const [paths, setPaths] = useState<Record<string, string>>({});

  const [agSyncIde, setAgSyncIde] = useState(settings.antigravitySyncIde);
  const [agSyncCli, setAgSyncCli] = useState(settings.antigravitySyncCli);
  const [codexSyncWsl, setCodexSyncWsl] = useState(settings.codexSyncWsl);
  const [codexWslDir, setCodexWslDir] = useState(settings.codexWslConfigDir ?? "");
  const [codexRestartApp, setCodexRestartApp] = useState(settings.codexRestartAppOnSwitch);
  const [codexAppPath, setCodexAppPath] = useState(settings.codexSpecifiedAppPath ?? "");

  const [wbAutoEnabled, setWbAutoEnabled] = useState(settings.workbuddyAutoCheckin?.enabled ?? false);
  const [wbStart, setWbStart] = useState(settings.workbuddyAutoCheckin?.startTime || "08:30");
  const [wbEnd, setWbEnd] = useState(settings.workbuddyAutoCheckin?.endTime || "10:30");
  const [traeAutoEnabled, setTraeAutoEnabled] = useState(settings.traeAutoCheckin?.enabled ?? false);
  const [traeStart, setTraeStart] = useState(settings.traeAutoCheckin?.startTime || "08:30");
  const [traeEnd, setTraeEnd] = useState(settings.traeAutoCheckin?.endTime || "10:30");
  const [qoderAutoEnabled, setQoderAutoEnabled] = useState(settings.qoderAutoCheckin?.enabled ?? false);
  const [qoderStart, setQoderStart] = useState(settings.qoderAutoCheckin?.startTime || "08:30");
  const [qoderEnd, setQoderEnd] = useState(settings.qoderAutoCheckin?.endTime || "10:30");
  const [checkinLogs, setCheckinLogs] = useState<readonly WorkBuddyCheckinLogRecord[]>([]);

  const reloadLogs = async (plat: CheckinPlatformId = checkinPlatform) => {
    try {
      setCheckinLogs(await onListCheckinLogs(plat));
    } catch {
      // ignore
    }
  };

  const wasOpenRef = useRef(false);
  useEffect(() => {
    const justOpened = open && !wasOpenRef.current;
    wasOpenRef.current = open;
    if (!justOpened) return;
    setTab("general");
    setCheckinPlatform("workbuddy");
    setRestartOnSwitch(settings.restartOnSwitch);
    setPrivacyMode(settings.privacyMode);
    setPaths({ ...(settings.customClientPaths ?? {}) });
    setAgSyncIde(settings.antigravitySyncIde);
    setAgSyncCli(settings.antigravitySyncCli);
    setCodexSyncWsl(settings.codexSyncWsl);
    setCodexWslDir(settings.codexWslConfigDir ?? "");
    setCodexRestartApp(settings.codexRestartAppOnSwitch);
    setCodexAppPath(settings.codexSpecifiedAppPath ?? "");
    setWbAutoEnabled(settings.workbuddyAutoCheckin.enabled);
    setWbStart(settings.workbuddyAutoCheckin.startTime || "08:30");
    setWbEnd(settings.workbuddyAutoCheckin.endTime || "10:30");
    setTraeAutoEnabled(settings.traeAutoCheckin?.enabled ?? false);
    setTraeStart(settings.traeAutoCheckin?.startTime || "08:30");
    setTraeEnd(settings.traeAutoCheckin?.endTime || "10:30");
    setQoderAutoEnabled(settings.qoderAutoCheckin?.enabled ?? false);
    setQoderStart(settings.qoderAutoCheckin?.startTime || "08:30");
    setQoderEnd(settings.qoderAutoCheckin?.endTime || "10:30");
    void reloadLogs("workbuddy");
  }, [open, settings]);

  useEffect(() => {
    if (!open || tab !== "checkin") return;
    void reloadLogs(checkinPlatform);
  }, [open, tab, checkinPlatform]);

  const handleSave = async () => {
    await onSave({
      restartOnSwitch,
      privacyMode,
      customClientPaths: paths,
      antigravitySyncIde: agSyncIde,
      antigravitySyncCli: agSyncCli,
      codexSyncWsl,
      codexWslConfigDir: codexWslDir.trim(),
      codexRestartAppOnSwitch: codexRestartApp,
      codexSpecifiedAppPath: codexAppPath.trim(),
      workbuddyAutoCheckin: {
        enabled: wbAutoEnabled,
        startTime: wbStart.trim() || "08:30",
        endTime: wbEnd.trim() || "10:30",
      },
      traeAutoCheckin: {
        enabled: traeAutoEnabled,
        startTime: traeStart.trim() || "08:30",
        endTime: traeEnd.trim() || "10:30",
      },
      qoderAutoCheckin: {
        enabled: qoderAutoEnabled,
        startTime: qoderStart.trim() || "08:30",
        endTime: qoderEnd.trim() || "10:30",
      },
    });
    onClose();
  };

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title="AI 额度中心设置"
      subtitle="配置切号行为、客户端路径、三端联动、WSL 同步与 WorkBuddy / Trae CN / Qoder CN 错峰自动签到"
      size="md"
      fixedHeight="580px"
      footer={
        <>
          <MoteButton variant="secondary" onClick={onClose}>取消</MoteButton>
          <MoteButton variant="primary" data-testid="aihub-settings-save" onClick={() => void handleSave()}>
            保存设置
          </MoteButton>
        </>
      }
    >
      <div className="flex flex-col gap-3.5">
        <MoteSegmentedTabs
          variant="subtle"
          value={tab}
          onChange={setTab}
          items={[
            { id: "general", label: "常规与路径", icon: <Settings2 size={13} /> },
            { id: "linkage", label: "三端与 WSL 联动", icon: <Link2 size={13} /> },
            { id: "checkin", label: "自动签到与日志", icon: <CalendarCheck2 size={13} /> },
          ]}
        />

        {tab === "general" && (
          <div className="flex flex-col gap-3.5">
            {onOpenRefreshStrategy && (
              <div
                className="flex items-center justify-between gap-3 rounded-[12px] px-3.5 py-2.5"
                style={{ backgroundColor: "var(--mote-accent-soft)", border: "1px solid var(--mote-border)" }}
              >
                <div className="flex items-start gap-2">
                  <SlidersHorizontal size={14} className="mt-0.5 shrink-0" style={{ color: "var(--mote-accent)" }} />
                  <div>
                    <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                      全平台额度刷新与本地计算策略已统一收纳
                    </div>
                    <div className="text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                      后台巡检、静默时段、七平台独立刷新开关、本地消费实时推算、调试日志与消费触发刷新均在专属策略弹窗内配置
                    </div>
                  </div>
                </div>
                <MoteButton
                  size="sm"
                  variant="secondary"
                  data-testid="settings-open-refresh-strategy"
                  onClick={onOpenRefreshStrategy}
                >
                  打开刷新策略
                </MoteButton>
              </div>
            )}

            <div className="flex flex-col gap-3 rounded-[12px] p-3.5" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
              <div className="flex items-center justify-between gap-3">
                <div>
                  <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>切号时自动重启对应客户端</div>
                  <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>开启后将优雅关闭并重新拉起桌面端，防止旧登录态回刷</div>
                </div>
                <MoteSwitch checked={restartOnSwitch} onChange={setRestartOnSwitch} ariaLabel="切号时自动重启对应客户端" />
              </div>

              <div className="flex items-center justify-between gap-3 pt-2" style={{ borderTop: "1px solid var(--mote-border)" }}>
                <div>
                  <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>隐私脱敏模式</div>
                  <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>隐藏卡片和列表中的完整邮箱与账号 UID</div>
                </div>
                <MoteSwitch checked={privacyMode} onChange={setPrivacyMode} ariaLabel="隐私脱敏模式" />
              </div>
            </div>

            <div className="flex flex-col gap-2">
              <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>客户端可执行文件路径（留空自动探测）</div>
              {PathKeys.map((item) => {
                const matchedClient = item.key !== "antigravity_ide" ? clients.find((c) => c.platform === item.key) : undefined;
                const detectedExe =
                  matchedClient?.installKind === "msix"
                    ? `已自动识别 Store MSIX (${matchedClient.storeAppId || "WindowsApps"})`
                    : matchedClient?.clientExePath || "";
                const val = paths[item.key] ?? "";
                return (
                  <div key={item.key} className="flex items-center gap-1.5">
                    <span className="w-[116px] shrink-0 text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                      {item.label}
                    </span>
                    <MoteInput
                      value={val}
                      onChange={(e) => setPaths((prev) => ({ ...prev, [item.key]: e.target.value }))}
                      placeholder={detectedExe || `自动探测 ${item.label}`}
                    />
                    <MoteButton
                      size="sm"
                      variant="secondary"
                      icon={<FolderOpen size={12} />}
                      onClick={() =>
                        void onPickClientExe(item.label).then((p) => {
                          if (p) setPaths((prev) => ({ ...prev, [item.key]: p }));
                        })
                      }
                    >
                      选择
                    </MoteButton>
                    {val && (
                      <MoteButton size="sm" variant="ghost" icon={<RotateCcw size={12} />} onClick={() => setPaths((prev) => ({ ...prev, [item.key]: "" }))} />
                    )}
                  </div>
                );
              })}
            </div>
          </div>
        )}

        {tab === "linkage" && (
          <div className="flex flex-col gap-3.5">
            <div className="flex flex-col gap-2.5 rounded-[12px] p-3.5" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
              <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                {PlatformMetaMap.antigravity.label} 三端同步（Desktop + IDE + CLI）
              </div>
              <div className="flex items-center justify-between gap-3">
                <div>
                  <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>同步写入 IDE `state.vscdb`</div>
                  <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>使用 SQLite BEGIN IMMEDIATE 排他事务原子更新 Antigravity IDE</div>
                </div>
                <MoteSwitch checked={agSyncIde} onChange={setAgSyncIde} ariaLabel="同步写入 Antigravity IDE" />
              </div>
              <div className="flex items-center justify-between gap-3 pt-2" style={{ borderTop: "1px solid var(--mote-border)" }}>
                <div>
                  <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>同步写入 agy CLI 会话文件</div>
                  <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>若已初始化 ~/.gemini/antigravity-cli，切号时同步刷新令牌</div>
                </div>
                <MoteSwitch checked={agSyncCli} onChange={setAgSyncCli} ariaLabel="同步写入 agy CLI" />
              </div>
            </div>

            <div className="flex flex-col gap-2.5 rounded-[12px] p-3.5" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
              <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                {PlatformMetaMap.codex.label} WSL 同步与切号指定重启
              </div>
              <div className="flex items-center justify-between gap-3">
                <div>
                  <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>切号同步写入 WSL 配置目录</div>
                  <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>例如 \\wsl$\Ubuntu\home\user\.codex</div>
                </div>
                <MoteSwitch checked={codexSyncWsl} onChange={setCodexSyncWsl} ariaLabel="同步 WSL Codex 配置目录" />
              </div>
              <div className="flex items-center gap-1.5">
                <MoteInput value={codexWslDir} onChange={(e) => setCodexWslDir(e.target.value)} placeholder="\\wsl$\Ubuntu\home\yourname\.codex" />
                <MoteButton
                  size="sm"
                  variant="secondary"
                  icon={<FolderOpen size={12} />}
                  onClick={() => void onPickDirectory("选择 WSL .codex 配置目录").then((p) => p && setCodexWslDir(p))}
                >
                  目录
                </MoteButton>
              </div>

              <div className="flex items-center justify-between gap-3 pt-2" style={{ borderTop: "1px solid var(--mote-border)" }}>
                <div>
                  <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>切号后重启指定应用</div>
                  <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>可指定 VS Code / Cursor / Codex Desktop 的 .exe 路径</div>
                </div>
                <MoteSwitch checked={codexRestartApp} onChange={setCodexRestartApp} ariaLabel="切号后重启指定应用" />
              </div>
              <div className="flex items-center gap-1.5">
                <MoteInput value={codexAppPath} onChange={(e) => setCodexAppPath(e.target.value)} placeholder="指定切号重启的应用可执行文件路径" />
                <MoteButton
                  size="sm"
                  variant="secondary"
                  icon={<FolderOpen size={12} />}
                  onClick={() => void onPickClientExe("Codex 联动应用").then((p) => p && setCodexAppPath(p))}
                >
                  选择
                </MoteButton>
              </div>
            </div>
          </div>
        )}

        {tab === "checkin" && (
          <div className="flex flex-col gap-3">
            <div className="flex items-center gap-1.5">
              {(
                [
                  { id: "workbuddy", label: "WorkBuddy" },
                  { id: "trae", label: "Trae CN" },
                  { id: "qoder", label: "Qoder CN" },
                ] as readonly { id: CheckinPlatformId; label: string }[]
              ).map((p) => (
                <button
                  key={p.id}
                  type="button"
                  data-testid={`settings-checkin-tab-${p.id}`}
                  onClick={() => setCheckinPlatform(p.id)}
                  className="h-7 rounded-full px-3 text-xs font-medium cursor-pointer transition-colors"
                  style={{
                    backgroundColor: checkinPlatform === p.id ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                    color: checkinPlatform === p.id ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                    border: checkinPlatform === p.id ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                  }}
                >
                  {p.label}
                </button>
              ))}
            </div>

            {(() => {
              const isWB = checkinPlatform === "workbuddy";
              const isTrae = checkinPlatform === "trae";
              const enabled = isWB ? wbAutoEnabled : isTrae ? traeAutoEnabled : qoderAutoEnabled;
              const setEnabled = isWB ? setWbAutoEnabled : isTrae ? setTraeAutoEnabled : setQoderAutoEnabled;
              const start = isWB ? wbStart : isTrae ? traeStart : qoderStart;
              const setStart = isWB ? setWbStart : isTrae ? setTraeStart : setQoderStart;
              const end = isWB ? wbEnd : isTrae ? traeEnd : qoderEnd;
              const setEnd = isWB ? setWbEnd : isTrae ? setTraeEnd : setQoderEnd;
              const label = isWB ? "WorkBuddy" : isTrae ? "Trae CN" : "Qoder CN";
              return (
                <div className="flex flex-col gap-2.5 rounded-[12px] p-3.5" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
                  <div className="flex items-center justify-between gap-3">
                    <div>
                      <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                        {label} 每日错峰自动签到
                      </div>
                      <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                        在时间窗口内为每个账号随机分配独立分钟执行签到，避免集中请求
                      </div>
                    </div>
                    <MoteSwitch checked={enabled} onChange={setEnabled} ariaLabel={`开启 ${label} 错峰自动签到`} />
                  </div>
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2 text-xs">
                      <span style={{ color: "var(--mote-text-secondary)" }}>窗口：</span>
                      <div className="w-[96px]">
                        <MoteInput type="time" value={start} onChange={(e) => setStart(e.target.value)} />
                      </div>
                      <span style={{ color: "var(--mote-text-tertiary)" }}>至</span>
                      <div className="w-[96px]">
                        <MoteInput type="time" value={end} onChange={(e) => setEnd(e.target.value)} />
                      </div>
                    </div>
                    <div className="flex items-center gap-1.5">
                      <MoteButton
                        size="sm"
                        variant="secondary"
                        icon={<CalendarCheck2 size={12} />}
                        onClick={() =>
                          void (isWB
                            ? onCheckinAllWorkBuddy()
                            : onCheckinAllPlatform
                              ? onCheckinAllPlatform(checkinPlatform)
                              : Promise.resolve()
                          ).then(() => reloadLogs(checkinPlatform))
                        }
                      >
                        立即全签
                      </MoteButton>
                      {checkinLogs.length > 0 && (
                        <MoteButton
                          size="sm"
                          variant="ghost"
                          icon={<Trash2 size={12} />}
                          onClick={() => void onClearCheckinLogs(checkinPlatform).then(() => reloadLogs(checkinPlatform))}
                        >
                          清空日志
                        </MoteButton>
                      )}
                    </div>
                  </div>
                </div>
              );
            })()}

            <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              近 30 天签到执行记录 ({checkinLogs.length})
            </div>
            <div className="flex max-h-[210px] flex-col gap-1.5 overflow-y-auto pr-1">
              {checkinLogs.length === 0 ? (
                <div className="py-8 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
                  暂无签到日志
                </div>
              ) : (
                checkinLogs.map((log, idx) => (
                  <div
                    key={`${log.timestamp}-${idx}`}
                    className="flex flex-col gap-1 rounded-[10px] px-3 py-2 text-xs"
                    style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex items-center gap-1.5">
                        <span className="font-mono font-semibold">{log.date}</span>
                        <MoteBadge tone={log.trigger === "auto" ? "accent" : "neutral"}>{log.trigger === "auto" ? "自动" : "手动"}</MoteBadge>
                      </div>
                      <span className="font-mono text-[11px] tabular-nums" style={{ color: "var(--mote-text-secondary)" }}>
                        新签 {log.successCount} · 已签 {log.alreadyCheckedCount} · 失败 {log.failedCount}
                      </span>
                    </div>
                    <div className="text-[10px] font-mono" style={{ color: "var(--mote-text-tertiary)" }}>
                      执行于 {formatShortDateTime(log.timestamp)} · 共 {log.totalAccounts} 个账号
                    </div>
                  </div>
                ))
              )}
            </div>
          </div>
        )}
      </div>
    </MoteDialogFrame>
  );
};
