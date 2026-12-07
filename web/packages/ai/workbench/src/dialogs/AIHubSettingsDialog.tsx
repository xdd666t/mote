import React, { useEffect, useMemo, useRef, useState } from "react";
import {
  CalendarCheck2,
  FolderOpen,
  Link2,
  RotateCcw,
  Settings2,
  SlidersHorizontal,
  Trash2,
} from "lucide-react";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import {
  MoteBadge,
  MoteButton,
  MoteDialogFrame,
  MoteInput,
  MoteSegmentedTabs,
  MoteSwitch,
} from "@mote/core-design-system";
import {
  AITraceKeys,
  formatShortDateTime,
  getAIPlatformPlugin,
  getAllAIPlatformPlugins,
  type CheckinLogRecord,
  type ClientStatus,
  type GlobalAISettings,
  type PlatformDescriptor,
} from "@mote/ai-sdk";

interface AutoCheckinDraft {
  enabled: boolean;
  startTime: string;
  endTime: string;
}

function readAutoCheckinDraft(settings?: Record<string, unknown>): AutoCheckinDraft {
  const raw = settings?.autoCheckin as Partial<AutoCheckinDraft> | undefined;
  return {
    enabled: Boolean(raw?.enabled),
    startTime: typeof raw?.startTime === "string" && raw.startTime ? raw.startTime : "08:30",
    endTime: typeof raw?.endTime === "string" && raw.endTime ? raw.endTime : "10:30",
  };
}

export interface AIHubSettingsDialogProps {
  readonly open: boolean;
  readonly initialTab?: "general" | "linkage" | "checkin";
  readonly initialCheckinPlatform?: string;
  readonly traceManager?: AppEnvironment["traceManager"];
  readonly settings: GlobalAISettings;
  readonly catalog: readonly PlatformDescriptor[];
  readonly clients: readonly ClientStatus[];
  readonly platformSettingsByPlatform: Readonly<Record<string, Record<string, unknown>>>;
  readonly onClose: () => void;
  readonly onSaveGlobal: (next: GlobalAISettings) => Promise<void>;
  readonly onSavePlatformSettings: (
    platform: string,
    next: Record<string, unknown>,
  ) => Promise<void>;
  readonly onOpenRefreshStrategy?: () => void;
  readonly onPickClientExe: (label: string) => Promise<string | null>;
  readonly onPickDirectory: (title: string) => Promise<string | null>;
  readonly onCheckinAllPlatform: (platform: string) => Promise<void>;
  readonly onListCheckinLogs: (platform: string) => Promise<readonly CheckinLogRecord[]>;
  readonly onClearCheckinLogs: (platform: string) => Promise<boolean>;
}

export const AIHubSettingsDialog: React.FC<AIHubSettingsDialogProps> = ({
  open,
  initialTab,
  initialCheckinPlatform,
  traceManager,
  settings,
  catalog,
  clients,
  platformSettingsByPlatform,
  onClose,
  onSaveGlobal,
  onSavePlatformSettings,
  onOpenRefreshStrategy,
  onPickClientExe,
  onPickDirectory,
  onCheckinAllPlatform,
  onListCheckinLogs,
  onClearCheckinLogs,
}) => {
  const plugins = getAllAIPlatformPlugins();

  const pathEntries = useMemo(() => {
    const out: { key: string; label: string; platformId: string }[] = [];
    const seen = new Set<string>();
    const orderedIds =
      catalog.length > 0 ? catalog.map((c) => c.id) : plugins.map((p) => p.id);
    for (const pid of orderedIds) {
      const plugin = getAIPlatformPlugin(pid);
      const desc = catalog.find((c) => c.id === pid);
      const entries = plugin?.clientPathEntries ?? [
        { key: pid, label: plugin?.displayName ?? desc?.displayName ?? pid },
      ];
      for (const e of entries) {
        if (seen.has(e.key)) continue;
        seen.add(e.key);
        out.push({ key: e.key, label: e.label, platformId: pid });
      }
    }
    return out;
  }, [catalog, plugins]);

  const linkagePlugins = useMemo(
    () => plugins.filter((p) => Boolean(p.renderLinkageSettingsSection)),
    [plugins],
  );

  const checkinPlatforms = useMemo(() => {
    const list: { id: string; label: string }[] = [];
    for (const d of catalog) {
      if (!d.supportsCheckin) continue;
      const plugin = getAIPlatformPlugin(d.id);
      list.push({ id: d.id, label: plugin?.checkinTabLabel ?? plugin?.displayName ?? d.displayName });
    }
    return list;
  }, [catalog]);

  const firstCheckinId = checkinPlatforms[0]?.id ?? "";

  const normalizeSettingsTab = (raw: string | undefined): "general" | "linkage" | "checkin" =>
    raw === "linkage" || raw === "checkin" ? raw : "general";

  const [tab, setTabState] = useState<"general" | "linkage" | "checkin">(() =>
    initialTab ?? normalizeSettingsTab(traceManager?.get(AITraceKeys.aiSettingsActiveTab)),
  );
  const [checkinPlatform, setCheckinPlatformState] = useState<string>(firstCheckinId);
  const setTab = (next: "general" | "linkage" | "checkin") => {
    setTabState(next);
    traceManager?.set(AITraceKeys.aiSettingsActiveTab, next);
  };
  const setCheckinPlatform = (next: string) => {
    setCheckinPlatformState(next);
    if (next) traceManager?.set(AITraceKeys.aiSettingsCheckinPlatform, next);
  };
  const [restartOnSwitch, setRestartOnSwitch] = useState(settings.restartOnSwitch);
  const [privacyMode, setPrivacyMode] = useState(settings.privacyMode);
  const [paths, setPaths] = useState<Record<string, string>>({});
  const [draftPlatformSettings, setDraftPlatformSettings] = useState<
    Record<string, Record<string, unknown>>
  >({});
  const [dirtyPlatforms, setDirtyPlatforms] = useState<Record<string, boolean>>({});
  const [checkinDrafts, setCheckinDrafts] = useState<Record<string, AutoCheckinDraft>>({});
  const [checkinLogs, setCheckinLogs] = useState<readonly CheckinLogRecord[]>([]);
  const [saving, setSaving] = useState(false);

  const reloadLogs = async (plat: string = checkinPlatform) => {
    if (!plat) {
      setCheckinLogs([]);
      return;
    }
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
    setTabState(initialTab ?? normalizeSettingsTab(traceManager?.get(AITraceKeys.aiSettingsActiveTab)));
    const savedCheckin = traceManager?.get(AITraceKeys.aiSettingsCheckinPlatform)?.trim();
    const targetCheckin =
      initialCheckinPlatform && checkinPlatforms.some((p) => p.id === initialCheckinPlatform)
        ? initialCheckinPlatform
        : savedCheckin && checkinPlatforms.some((p) => p.id === savedCheckin)
          ? savedCheckin
          : firstCheckinId;
    setCheckinPlatformState(targetCheckin);
    setRestartOnSwitch(settings.restartOnSwitch);
    setPrivacyMode(settings.privacyMode);
    setPaths({ ...(settings.customClientPaths ?? {}) });
    const nextDrafts: Record<string, Record<string, unknown>> = {};
    for (const [pid, ps] of Object.entries(platformSettingsByPlatform)) {
      nextDrafts[pid] = { ...(ps ?? {}) };
    }
    setDraftPlatformSettings(nextDrafts);
    setDirtyPlatforms({});
    const nextCheckins: Record<string, AutoCheckinDraft> = {};
    for (const cp of checkinPlatforms) {
      nextCheckins[cp.id] = readAutoCheckinDraft(platformSettingsByPlatform[cp.id]);
    }
    setCheckinDrafts(nextCheckins);
    if (targetCheckin) {
      void reloadLogs(targetCheckin);
    }
  }, [open, initialTab, initialCheckinPlatform, settings, platformSettingsByPlatform, firstCheckinId]);

  useEffect(() => {
    if (!open) return;
    if (!checkinPlatform && firstCheckinId) {
      setCheckinPlatform(firstCheckinId);
      void reloadLogs(firstCheckinId);
    }
    setDraftPlatformSettings((prev) => {
      let changed = false;
      const next = { ...prev };
      for (const [pid, ps] of Object.entries(platformSettingsByPlatform)) {
        if (dirtyPlatforms[pid] || !ps) continue;
        if (!prev[pid] || JSON.stringify(prev[pid]) !== JSON.stringify(ps)) {
          next[pid] = { ...ps };
          changed = true;
        }
      }
      return changed ? next : prev;
    });
    setCheckinDrafts((prev) => {
      let changed = false;
      const next = { ...prev };
      for (const cp of checkinPlatforms) {
        if (dirtyPlatforms[cp.id]) continue;
        const ps = platformSettingsByPlatform[cp.id];
        if (!ps) continue;
        const parsed = readAutoCheckinDraft(ps);
        const cur = prev[cp.id];
        if (
          !cur ||
          cur.enabled !== parsed.enabled ||
          cur.startTime !== parsed.startTime ||
          cur.endTime !== parsed.endTime
        ) {
          next[cp.id] = parsed;
          changed = true;
        }
      }
      return changed ? next : prev;
    });
  }, [open, platformSettingsByPlatform, checkinPlatforms, dirtyPlatforms, checkinPlatform, firstCheckinId]);

  useEffect(() => {
    if (!open || tab !== "checkin" || !checkinPlatform) return;
    void reloadLogs(checkinPlatform);
  }, [open, tab, checkinPlatform]);

  const updatePlatformDraft = (pid: string, next: Record<string, unknown>) => {
    setDraftPlatformSettings((prev) => ({ ...prev, [pid]: next }));
    setDirtyPlatforms((prev) => ({ ...prev, [pid]: true }));
  };

  const updateCheckinDraft = (pid: string, patch: Partial<AutoCheckinDraft>) => {
    setCheckinDrafts((prev) => {
      const cur = prev[pid] ?? { enabled: false, startTime: "08:30", endTime: "10:30" };
      const next = { ...cur, ...patch };
      return { ...prev, [pid]: next };
    });
    setDirtyPlatforms((prev) => ({ ...prev, [pid]: true }));
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      await onSaveGlobal({
        ...settings,
        restartOnSwitch,
        privacyMode,
        customClientPaths: paths,
      });

      const changedPids = Object.keys(dirtyPlatforms).filter((k) => dirtyPlatforms[k]);
      for (const pid of changedPids) {
        const base = draftPlatformSettings[pid] ?? platformSettingsByPlatform[pid] ?? {};
        const next: Record<string, unknown> = { ...base };
        if (checkinDrafts[pid]) {
          const cd = checkinDrafts[pid];
          next.autoCheckin = {
            enabled: cd.enabled,
            startTime: cd.startTime.trim() || "08:30",
            endTime: cd.endTime.trim() || "10:30",
          };
        }
        await onSavePlatformSettings(pid, next);
      }
      onClose();
    } finally {
      setSaving(false);
    }
  };

  const checkinNames = checkinPlatforms.map((p) => p.label).join(" / ");
  const subtitleText = checkinNames
    ? `配置切号行为、客户端路径、三端联动、WSL 同步与 ${checkinNames} 错峰自动签到`
    : "配置切号行为、客户端路径、多端联动与错峰自动签到";

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title="AI 额度中心设置"
      subtitle={subtitleText}
      size="md"
      fixedHeight="580px"
      footer={
        <>
          <MoteButton variant="secondary" onClick={onClose}>
            取消
          </MoteButton>
          <MoteButton
            variant="primary"
            disabled={saving}
            data-testid="aihub-settings-save"
            onClick={() => void handleSave()}
          >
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
                style={{
                  backgroundColor: "var(--mote-accent-soft)",
                  border: "1px solid var(--mote-border)",
                }}
              >
                <div className="flex items-start gap-2">
                  <SlidersHorizontal
                    size={14}
                    className="mt-0.5 shrink-0"
                    style={{ color: "var(--mote-accent)" }}
                  />
                  <div>
                    <div
                      className="text-xs font-semibold"
                      style={{ color: "var(--mote-text-primary)" }}
                    >
                      全平台额度刷新与本地计算策略已统一收纳
                    </div>
                    <div className="text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                      后台巡检、静默时段、全平台独立刷新开关、本地消费实时推算、调试日志与消费触发刷新均在专属策略弹窗内配置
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

            <div
              className="flex flex-col gap-3 rounded-[12px] p-3.5"
              style={{
                backgroundColor: "var(--mote-surface-subtle)",
                border: "1px solid var(--mote-border)",
              }}
            >
              <div className="flex items-center justify-between gap-3">
                <div>
                  <div
                    className="text-xs font-semibold"
                    style={{ color: "var(--mote-text-primary)" }}
                  >
                    切号时自动重启对应客户端
                  </div>
                  <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    开启后将优雅关闭并重新拉起桌面端，防止旧登录态回刷
                  </div>
                </div>
                <MoteSwitch
                  checked={restartOnSwitch}
                  onChange={setRestartOnSwitch}
                  ariaLabel="切号时自动重启对应客户端"
                />
              </div>

              <div
                className="flex items-center justify-between gap-3 pt-2"
                style={{ borderTop: "1px solid var(--mote-border)" }}
              >
                <div>
                  <div
                    className="text-xs font-semibold"
                    style={{ color: "var(--mote-text-primary)" }}
                  >
                    隐私脱敏模式
                  </div>
                  <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    隐藏卡片和列表中的完整邮箱与账号 UID
                  </div>
                </div>
                <MoteSwitch
                  checked={privacyMode}
                  onChange={setPrivacyMode}
                  ariaLabel="隐私脱敏模式"
                />
              </div>
            </div>

            <div className="flex flex-col gap-2">
              <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                客户端可执行文件路径（留空自动探测）
              </div>
              {pathEntries.map((item) => {
                const matchedClient =
                  item.key === item.platformId
                    ? clients.find((c) => c.platform === item.platformId)
                    : undefined;
                const detectedExe =
                  matchedClient?.installKind === "msix"
                    ? `已自动识别 Store MSIX (${matchedClient.storeAppId || "WindowsApps"})`
                    : matchedClient?.clientExePath || "";
                const val = paths[item.key] ?? "";
                return (
                  <div key={item.key} className="flex items-center gap-1.5">
                    <span
                      className="w-[116px] shrink-0 text-[11px] font-medium"
                      style={{ color: "var(--mote-text-secondary)" }}
                    >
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
                      <MoteButton
                        size="sm"
                        variant="ghost"
                        icon={<RotateCcw size={12} />}
                        onClick={() => setPaths((prev) => ({ ...prev, [item.key]: "" }))}
                      />
                    )}
                  </div>
                );
              })}
            </div>
          </div>
        )}

        {tab === "linkage" && (
          <div className="flex flex-col gap-3.5">
            {linkagePlugins.length === 0 ? (
              <div
                className="py-10 text-center text-xs"
                style={{ color: "var(--mote-text-tertiary)" }}
              >
                当前已注册平台暂无额外的多端联动设置项
              </div>
            ) : (
              linkagePlugins.map((p) => (
                <React.Fragment key={p.id}>
                  {p.renderLinkageSettingsSection?.({
                    platform: p.id,
                    settings: draftPlatformSettings[p.id] ?? platformSettingsByPlatform[p.id] ?? {},
                    onChange: (next) =>
                      updatePlatformDraft(p.id, next as Record<string, unknown>),
                    onPickClientExe,
                    onPickDirectory,
                  })}
                </React.Fragment>
              ))
            )}
          </div>
        )}

        {tab === "checkin" && (
          <div className="flex flex-col gap-3">
            {checkinPlatforms.length === 0 ? (
              <div
                className="py-10 text-center text-xs"
                style={{ color: "var(--mote-text-tertiary)" }}
              >
                暂无支持每日签到的平台
              </div>
            ) : (
              <>
                <div className="flex items-center gap-1.5">
                  {checkinPlatforms.map((p) => (
                    <button
                      key={p.id}
                      type="button"
                      data-testid={`settings-checkin-tab-${p.id}`}
                      onClick={() => setCheckinPlatform(p.id)}
                      className="h-7 rounded-full px-3 text-xs font-medium cursor-pointer transition-colors"
                      style={{
                        backgroundColor:
                          checkinPlatform === p.id
                            ? "var(--mote-accent-soft)"
                            : "var(--mote-surface-subtle)",
                        color:
                          checkinPlatform === p.id
                            ? "var(--mote-accent)"
                            : "var(--mote-text-secondary)",
                        border:
                          checkinPlatform === p.id
                            ? "1px solid var(--mote-accent)"
                            : "1px solid var(--mote-border)",
                      }}
                    >
                      {p.label}
                    </button>
                  ))}
                </div>

                {(() => {
                  const activePlat =
                    checkinPlatforms.find((p) => p.id === checkinPlatform) ?? checkinPlatforms[0];
                  const draft = checkinDrafts[activePlat.id] ?? {
                    enabled: false,
                    startTime: "08:30",
                    endTime: "10:30",
                  };
                  return (
                    <div
                      className="flex flex-col gap-2.5 rounded-[12px] p-3.5"
                      style={{
                        backgroundColor: "var(--mote-surface-subtle)",
                        border: "1px solid var(--mote-border)",
                      }}
                    >
                      <div className="flex items-center justify-between gap-3">
                        <div>
                          <div
                            className="text-xs font-semibold"
                            style={{ color: "var(--mote-text-primary)" }}
                          >
                            {activePlat.label} 每日错峰自动签到
                          </div>
                          <div
                            className="text-[11px]"
                            style={{ color: "var(--mote-text-tertiary)" }}
                          >
                            在时间窗口内为每个账号随机分配独立分钟执行签到，避免集中请求
                          </div>
                        </div>
                        <MoteSwitch
                          checked={draft.enabled}
                          onChange={(checked) => updateCheckinDraft(activePlat.id, { enabled: checked })}
                          ariaLabel={`开启 ${activePlat.label} 错峰自动签到`}
                        />
                      </div>
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex items-center gap-2 text-xs">
                          <span style={{ color: "var(--mote-text-secondary)" }}>窗口：</span>
                          <div className="w-[96px]">
                            <MoteInput
                              type="time"
                              value={draft.startTime}
                              onChange={(e) =>
                                updateCheckinDraft(activePlat.id, { startTime: e.target.value })
                              }
                            />
                          </div>
                          <span style={{ color: "var(--mote-text-tertiary)" }}>至</span>
                          <div className="w-[96px]">
                            <MoteInput
                              type="time"
                              value={draft.endTime}
                              onChange={(e) =>
                                updateCheckinDraft(activePlat.id, { endTime: e.target.value })
                              }
                            />
                          </div>
                        </div>
                        <div className="flex items-center gap-1.5">
                          <MoteButton
                            size="sm"
                            variant="secondary"
                            icon={<CalendarCheck2 size={12} />}
                            onClick={() =>
                              void onCheckinAllPlatform(activePlat.id).then(() =>
                                reloadLogs(activePlat.id),
                              )
                            }
                          >
                            立即全签
                          </MoteButton>
                          {checkinLogs.length > 0 && (
                            <MoteButton
                              size="sm"
                              variant="ghost"
                              icon={<Trash2 size={12} />}
                              onClick={() =>
                                void onClearCheckinLogs(activePlat.id).then(() =>
                                  reloadLogs(activePlat.id),
                                )
                              }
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
                    <div
                      className="py-8 text-center text-xs"
                      style={{ color: "var(--mote-text-tertiary)" }}
                    >
                      暂无签到日志
                    </div>
                  ) : (
                    checkinLogs.map((log, idx) => {
                      const ts = log.createdAt || 0;
                      const dateStr = ts
                        ? (() => {
                            const d = new Date(ts);
                            return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
                          })()
                        : "—";
                      const totalCount =
                        log.entries?.length ??
                        log.successCount + log.alreadyCheckedCount + log.failedCount;
                      return (
                        <div
                          key={`${log.id || ts}-${idx}`}
                          className="flex flex-col gap-1 rounded-[10px] px-3 py-2 text-xs"
                          style={{
                            backgroundColor: "var(--mote-surface-subtle)",
                            border: "1px solid var(--mote-border)",
                          }}
                        >
                          <div className="flex items-center justify-between gap-2">
                            <div className="flex items-center gap-1.5">
                              <span className="font-mono font-semibold">{dateStr}</span>
                              <MoteBadge tone={log.trigger === "auto" ? "accent" : "neutral"}>
                                {log.trigger === "auto" ? "自动" : "手动"}
                              </MoteBadge>
                            </div>
                            <span
                              className="font-mono text-[11px] tabular-nums"
                              style={{ color: "var(--mote-text-secondary)" }}
                            >
                              新签 {log.successCount} · 已签 {log.alreadyCheckedCount} · 失败{" "}
                              {log.failedCount}
                            </span>
                          </div>
                          <div
                            className="text-[10px] font-mono"
                            style={{ color: "var(--mote-text-tertiary)" }}
                          >
                            执行于 {formatShortDateTime(ts)} · 共 {totalCount} 个账号
                          </div>
                        </div>
                      );
                    })
                  )}
                </div>
              </>
            )}
          </div>
        )}
      </div>
    </MoteDialogFrame>
  );
};
