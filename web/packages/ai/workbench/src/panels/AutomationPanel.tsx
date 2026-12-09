import React, { useEffect, useMemo, useRef, useState } from "react";
import {
  Activity,
  CalendarCheck2,
  FlaskConical,
  History,
  Loader2,
  Repeat,
  SlidersHorizontal,
  X,
} from "lucide-react";
import { MoteBadge, MoteButton, MoteSwitch, showMoteToast } from "@mote/core-design-system";
import { useTraceBool } from "@mote/app-desktop-ipc";
import {
  AITraceKeys,
  maskIdentity,
  useAIPlatformPlugin,
  useAIStore,
  type AutoSwitchDryRunResult,
  type AutoSwitchExecutionMode,
  type AutoSwitchGuardTunables,
  type AutoSwitchSelectionStrategy,
  type PercentAutoSwitchConfig,
  type PlatformSnapshot,
} from "@mote/ai-sdk";
import {
  AutoGuardAdvancedSection,
  AutoGuardExecutionModeSelector,
  AutoGuardNumberField,
  AutoGuardScopeSelector,
  AutoGuardSettingCard,
  AutoGuardStrategySelector,
  DefaultPercentAutoSwitchConfig,
  type AutoCheckinBrief,
} from "./PlatformAutoGuardSection";
import { AutoSwitchRelayQueue, AutoSwitchTaskResumeCard } from "./AutoSwitchRelayPreview";
import { AutoSwitchCandidatePickerModal } from "./AutoSwitchCandidatePickerModal";

export interface AutomationPanelProps {
  readonly platform: string;
  readonly snapshot: PlatformSnapshot;
  readonly onOpenSettings?: () => void;
}

const EMPTY_CANDIDATE_IDS: readonly string[] = [];

function resolveSettingsSectionKey(settings: Record<string, unknown>): "autoSwitch" | "autoGuard" | "alert" {
  if ("alert" in settings && !("autoSwitch" in settings)) return "alert";
  if ("autoGuard" in settings && !("autoSwitch" in settings)) return "autoGuard";
  return "autoSwitch";
}

function readAutoSwitchRaw(settings: Record<string, unknown>): Record<string, unknown> {
  const key = resolveSettingsSectionKey(settings);
  const raw = settings[key];
  if (raw && typeof raw === "object") {
    return raw as Record<string, unknown>;
  }
  return {};
}

function resolveExecutionMode(raw: Record<string, unknown>): AutoSwitchExecutionMode {
  return raw.executionMode === "immediate_restart" ? "immediate_restart" : "turn_boundary";
}

function readAutoSwitchConfig(settings: Record<string, unknown>): PercentAutoSwitchConfig {
  const raw = readAutoSwitchRaw(settings) as Partial<PercentAutoSwitchConfig>;
  return {
    ...DefaultPercentAutoSwitchConfig,
    ...raw,
    executionMode: resolveExecutionMode(raw as Record<string, unknown>),
  };
}

function readAutoCheckin(settings: Record<string, unknown>): AutoCheckinBrief | undefined {
  const raw = settings.autoCheckin as Partial<AutoCheckinBrief> | undefined;
  if (!raw || typeof raw !== "object") return undefined;
  return {
    enabled: Boolean(raw.enabled),
    startTime: typeof raw.startTime === "string" && raw.startTime ? raw.startTime : "08:30",
    endTime: typeof raw.endTime === "string" && raw.endTime ? raw.endTime : "10:30",
  };
}

function formatEtaLabel(etaSeconds?: number): string {
  if (!etaSeconds || etaSeconds <= 0) return "";
  if (etaSeconds < 60) return `预计 <1m 触阈`;
  const mins = Math.round(etaSeconds / 60);
  if (mins < 60) return `预计 ${mins}m 触阈`;
  const hrs = Math.floor(mins / 60);
  const rem = mins % 60;
  return rem > 0 ? `预计 ${hrs}h${rem}m 触阈` : `预计 ${hrs}h 触阈`;
}

function formatPlannedAction(action: string): string {
  if (action === "sync_idle_credentials") return "客户端未运行 · 静默同步凭据不弹窗";
  if (action === "turn_boundary_wait") return "单步边界极速重启（≤8s，低额紧急抢切）";
  if (action === "immediate_restart") return "立即极速重启客户端";
  return "不执行切号";
}

export const AutomationPanel: React.FC<AutomationPanelProps> = ({
  platform,
  snapshot,
  onOpenSettings,
}) => {
  const plugin = useAIPlatformPlugin(platform);
  const updatePlatformSettings = useAIStore((s) => s.updatePlatformSettings);
  const dryRunAutoSwitch = useAIStore((s) => s.dryRunAutoSwitch);
  const openDialog = useAIStore((s) => s.openDialog);
  const [advancedOpen, setAdvancedOpen] = useTraceBool(AITraceKeys.aiAutomationAdvancedOpen);

  const initialSettings = (snapshot.platformSettings ?? {}) as Record<string, unknown>;
  // @ephemeral-state: 表单防抖草稿，每次修改自动落盘同步至后端
  const [draftSettings, setDraftSettings] = useState<Record<string, unknown>>(initialSettings);
  // @ephemeral-state: 异步保存进行中微指示
  const [savingGuard, setSavingGuard] = useState(false);
  // @ephemeral-state: 演练测试结果横幅，关闭页面即释放
  const [dryRunResult, setDryRunResult] = useState<AutoSwitchDryRunResult | null>(null);
  // @ephemeral-state: 演练 RPC 执行中标记
  const [dryRunning, setDryRunning] = useState(false);
  // @ephemeral-state: 自定义候选账号选择弹窗开关，关闭即释放
  const [candidatePickerOpen, setCandidatePickerOpen] = useState(false);

  const dirtyRef = useRef(false);
  const debounceTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const latestRef = useRef<Record<string, unknown>>(initialSettings);

  useEffect(() => {
    if (!dirtyRef.current) {
      const next = (snapshot.platformSettings ?? {}) as Record<string, unknown>;
      setDraftSettings(next);
      latestRef.current = next;
    }
  }, [snapshot.platformSettings]);

  useEffect(() => {
    setDryRunResult(null);
    setCandidatePickerOpen(false);
  }, [platform]);

  useEffect(() => {
    return () => {
      if (debounceTimerRef.current) clearTimeout(debounceTimerRef.current);
    };
  }, []);

  const persistPlatformSettings = async (next: Record<string, unknown>) => {
    latestRef.current = next;
    dirtyRef.current = true;
    setSavingGuard(true);
    try {
      await updatePlatformSettings(platform, next);
      dirtyRef.current = false;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存自动切号策略失败");
    } finally {
      setSavingGuard(false);
    }
  };

  const mergeSection = (
    prev: Record<string, unknown>,
    patch: Record<string, unknown>,
  ): Record<string, unknown> => {
    const key = resolveSettingsSectionKey(prev);
    const base =
      key === "alert"
        ? { ...readAutoSwitchRaw(prev) }
        : { ...readAutoSwitchConfig(prev), ...readAutoSwitchRaw(prev) };
    return { ...prev, [key]: { ...base, ...patch } };
  };

  const patchSectionImmediate = (patch: Record<string, unknown>) => {
    if (debounceTimerRef.current) {
      clearTimeout(debounceTimerRef.current);
      debounceTimerRef.current = null;
    }
    const next = mergeSection(latestRef.current, patch);
    setDraftSettings(next);
    void persistPlatformSettings(next);
  };

  const patchSectionDebounced = (patch: Record<string, unknown>) => {
    const next = mergeSection(latestRef.current, patch);
    latestRef.current = next;
    dirtyRef.current = true;
    setDraftSettings(next);
    if (debounceTimerRef.current) clearTimeout(debounceTimerRef.current);
    debounceTimerRef.current = setTimeout(() => {
      debounceTimerRef.current = null;
      void persistPlatformSettings(latestRef.current);
    }, 400);
  };

  const autoSwitchUnsupported = Boolean(snapshot.descriptor.autoSwitchUnsupported);
  const supportsTaskResume = Boolean(snapshot.descriptor.supportsTaskResume);
  const displayName = plugin?.displayName ?? snapshot.descriptor.displayName ?? platform;
  const accent = plugin?.brandColorLight ?? snapshot.descriptor.brandColorLight ?? "var(--mote-accent)";
  const privacy = snapshot.globalSettings.privacyMode;
  const scopedGroups = useMemo(
    () =>
      snapshot.groups.filter(
        (g) => g.platform.trim().toLowerCase() === platform.trim().toLowerCase(),
      ),
    [platform, snapshot.groups],
  );
  const scopedTags = useMemo(
    () =>
      snapshot.tags.filter(
        (t) => t.platform.trim().toLowerCase() === platform.trim().toLowerCase(),
      ),
    [platform, snapshot.tags],
  );

  const rawSection = readAutoSwitchRaw(draftSettings);
  const config = readAutoSwitchConfig(draftSettings);
  const enabled = Boolean(rawSection.autoSwitchEnabled);
  const execMode = resolveExecutionMode(rawSection);
  const selectionStrategy: AutoSwitchSelectionStrategy =
    rawSection.selectionStrategy === "max_quota" || rawSection.selectionStrategy === "priority"
      ? rawSection.selectionStrategy
      : "fefo";
  const scopeMode: "all" | "group" | "selected" =
    rawSection.scopeMode === "group" || rawSection.scopeMode === "selected" ? rawSection.scopeMode : "all";
  const candidateGroupId = typeof rawSection.candidateGroupId === "string" ? rawSection.candidateGroupId : "";
  const candidateAccountIds = useMemo(
    () =>
      Array.isArray(rawSection.candidateAccountIds)
        ? (rawSection.candidateAccountIds as string[])
        : EMPTY_CANDIDATE_IDS,
    [rawSection.candidateAccountIds],
  );

  const tunables = useMemo<AutoSwitchGuardTunables>(() => {
    const raw = rawSection as AutoSwitchGuardTunables;
    return {
      selectionStrategy,
      executionMode: execMode,
      cooldownSeconds: raw.cooldownSeconds,
      urgentBypassCooldown: raw.urgentBypassCooldown,
      minCandidateRemaining: raw.minCandidateRemaining,
      failQuarantineMinutes: raw.failQuarantineMinutes,
      autoResumeEnabled: raw.autoResumeEnabled,
      autoResumeMode: raw.autoResumeMode,
      autoResumePrompt: raw.autoResumePrompt,
      autoResumeMaxRelays: raw.autoResumeMaxRelays,
      autoResumeIncludeGit: raw.autoResumeIncludeGit,
    };
  }, [rawSection, selectionStrategy, execMode]);

  const view = snapshot.autoSwitchView;
  const isRealtimeWatcher = view?.detectionMode === "realtime_watcher";
  const candidateCount = view ? (view.candidates?.length ?? 0) : Math.max(0, snapshot.summary.healthy - 1);
  const etaLabel = formatEtaLabel(view?.etaSeconds);
  const autoCheckin = snapshot.descriptor.supportsCheckin ? readAutoCheckin(draftSettings) : undefined;

  const statusBadge = (() => {
    if (!enabled) return { tone: "neutral" as const, text: "未开启" };
    if (view?.state === "waiting_turn_end") {
      return {
        tone: "warning" as const,
        text: `等待本轮结束 · ${view.pendingTurnWaitSec ?? 0}s`,
      };
    }
    if (view?.state === "cooldown") {
      return { tone: "neutral" as const, text: `冷却中 · ${view.cooldownRemainingSec ?? 0}s` };
    }
    if (candidateCount === 0) {
      return { tone: "warning" as const, text: "已开启 · 待补健康号" };
    }
    return {
      tone: "success" as const,
      text: isRealtimeWatcher ? "运行中 · 实时监听" : "运行中 · 自适应监测",
    };
  })();

  const handleOpenSettings = () => {
    if (onOpenSettings) onOpenSettings();
    else openDialog({ kind: "settings", platform, initialTab: "checkin" });
  };

  const handleDryRun = async () => {
    setDryRunning(true);
    try {
      const res = await dryRunAutoSwitch(platform);
      setDryRunResult(res);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "演练检测失败");
    } finally {
      setDryRunning(false);
    }
  };

  return (
    <div className="flex flex-col gap-3" data-testid={`automation-panel-${platform}`}>
      <section
        className="flex flex-col gap-3 rounded-[12px] p-4"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      >
        {/* 顶栏唯一控制条：总开关置顶，去掉冗余蓝色「保存策略」按钮 */}
        <div className="flex flex-wrap items-center justify-between gap-2.5">
          <div className="flex min-w-0 items-center gap-2.5">
            {!autoSwitchUnsupported && (
              <MoteSwitch
                checked={enabled}
                ariaLabel={`开启 ${displayName} 自动切号`}
                onChange={(v) => patchSectionImmediate({ autoSwitchEnabled: v })}
              />
            )}
            <span
              className="flex h-7 w-7 shrink-0 items-center justify-center rounded-[8px]"
              style={{ backgroundColor: "var(--mote-accent-soft)", color: accent }}
            >
              <Repeat size={14} />
            </span>
            <div className="flex min-w-0 flex-wrap items-center gap-2">
              <h3 className="text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                {displayName} 自动切号
              </h3>
              {!autoSwitchUnsupported && (
                <MoteBadge tone={statusBadge.tone}>{statusBadge.text}</MoteBadge>
              )}
              {enabled && etaLabel && (
                <span className="font-mono text-[11px] tabular-nums" style={{ color: "var(--mote-text-tertiary)" }}>
                  {etaLabel}
                </span>
              )}
              {savingGuard && (
                <span className="inline-flex items-center gap-1 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  <Loader2 size={11} className="animate-spin" />
                  同步中
                </span>
              )}
            </div>
          </div>

          {!autoSwitchUnsupported && (
            <div className="flex items-center gap-1.5">
              <MoteButton
                size="sm"
                variant="secondary"
                disabled={dryRunning}
                data-testid="guard-dryrun-btn"
                icon={dryRunning ? <Loader2 size={12} className="animate-spin" /> : <FlaskConical size={12} />}
                onClick={() => void handleDryRun()}
              >
                演练
              </MoteButton>
              <MoteButton
                size="sm"
                variant="secondary"
                icon={<History size={12} />}
                onClick={() => openDialog({ kind: "history", platform })}
              >
                记录
              </MoteButton>
              <MoteButton
                size="sm"
                variant="secondary"
                icon={<SlidersHorizontal size={12} />}
                onClick={() => openDialog({ kind: "refresh_strategy", scope: platform })}
              >
                刷新策略
              </MoteButton>
            </div>
          )}
        </div>

        {autoSwitchUnsupported ? (
          <div
            data-testid="autoguard-unsupported-notice"
            className="rounded-[12px] px-4 py-6 text-center text-xs"
            style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-tertiary)" }}
          >
            {displayName} 账号不直接持有可评估的配额余额，请在账号列表中手动切换或前往关联平台配置自动切号。
          </div>
        ) : (
          <>
            {/* 演练结果内联横幅（仅点击演练后显示） */}
            {dryRunResult && (
              <div
                data-testid="guard-dryrun-result"
                className="flex flex-wrap items-center justify-between gap-2 rounded-[8px] px-3 py-2 text-xs"
                style={{
                  backgroundColor: "var(--mote-accent-soft)",
                  border: "1px solid var(--mote-accent)",
                  color: "var(--mote-text-primary)",
                }}
              >
                <div className="flex min-w-0 flex-wrap items-center gap-2">
                  <FlaskConical size={13} style={{ color: "var(--mote-accent)" }} className="shrink-0" />
                  <span>
                    {dryRunResult.wouldTriggerNow
                      ? `当前已命中触发条件（${dryRunResult.triggerReason || "低额"}）`
                      : "当前未触阈（监控正常）"}
                    {dryRunResult.blockedReason ? ` · ${dryRunResult.blockedReason}` : ""}
                    {dryRunResult.nextCandidate
                      ? ` · 下一棒：${maskIdentity(dryRunResult.nextCandidate.title, privacy)}（${dryRunResult.nextCandidate.primaryMetric}${dryRunResult.nextCandidate.prewarmed ? " · 已预热" : ""}）`
                      : ""}
                    {` · 执行方式：${formatPlannedAction(dryRunResult.plannedAction)}`}
                  </span>
                </div>
                <button
                  type="button"
                  aria-label="关闭演练结果"
                  onClick={() => setDryRunResult(null)}
                  className="cursor-pointer p-0.5"
                  style={{ color: "var(--mote-text-secondary)" }}
                >
                  <X size={13} />
                </button>
              </div>
            )}

            {/* Zone 1：后端单一真相接力管线（默认开关关闭时同样常显，支持点击「可用候补」打开自定义候选弹窗） */}
            <AutoSwitchRelayQueue
              snapshot={snapshot}
              onOpenCandidatePicker={() => setCandidatePickerOpen(true)}
            />

            {/* Zone 2：全平台完全一致的两栏扁平配置区 */}
            <div className="grid gap-3 lg:grid-cols-2">
              <AutoGuardSettingCard>
                {plugin?.renderAutoGuardSection ? (
                  plugin.renderAutoGuardSection({
                    platform,
                    settings: draftSettings,
                    groups: scopedGroups,
                    accounts: snapshot.accounts,
                    privacyMode: privacy,
                    saving: savingGuard,
                    onSave: async (next) => {
                      const merged = next as Record<string, unknown>;
                      setDraftSettings(merged);
                      await persistPlatformSettings(merged);
                    },
                    onPatchImmediate: patchSectionImmediate,
                    onPatchDebounced: patchSectionDebounced,
                  })
                ) : (
                  <AutoGuardNumberField
                    label="剩余配额触发阈值 (%)"
                    value={config.threshold}
                    min={1}
                    max={90}
                    onChange={(threshold) => patchSectionDebounced({ threshold })}
                  />
                )}

                <AutoGuardScopeSelector
                  scopeMode={scopeMode}
                  groupId={candidateGroupId}
                  selectedAccountIds={candidateAccountIds}
                  groups={scopedGroups}
                  accounts={snapshot.accounts}
                  privacyMode={privacy}
                  onOpenCandidatePicker={() => setCandidatePickerOpen(true)}
                  onChange={(nextScope, nextGroupId, nextIds) =>
                    patchSectionImmediate({
                      scopeMode: nextScope,
                      candidateGroupId: nextGroupId,
                      ...(nextIds ? { candidateAccountIds: nextIds } : {}),
                    })
                  }
                />

                <AutoGuardStrategySelector
                  value={selectionStrategy}
                  onChange={(nextStrategy) => patchSectionImmediate({ selectionStrategy: nextStrategy })}
                />
              </AutoGuardSettingCard>

              <AutoGuardSettingCard>
                <AutoGuardExecutionModeSelector
                  value={execMode}
                  onChange={(nextMode) =>
                    patchSectionImmediate({
                      executionMode: nextMode,
                    })
                  }
                />

                {supportsTaskResume && (
                  <AutoSwitchTaskResumeCard
                    displayName={displayName}
                    tunables={tunables}
                    lastResume={snapshot.lastTaskResume}
                    onPatchImmediate={(p) => patchSectionImmediate(p as Record<string, unknown>)}
                    onPatchDebounced={(p) => patchSectionDebounced(p as Record<string, unknown>)}
                  />
                )}

                <div
                  className="mt-auto flex flex-col gap-2 pt-2.5 text-xs"
                  style={{ borderTop: "1px solid var(--mote-border)" }}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="inline-flex items-center gap-1.5" style={{ color: "var(--mote-text-secondary)" }}>
                      <Activity size={12} style={{ color: isRealtimeWatcher ? "var(--mote-success)" : "var(--mote-text-tertiary)" }} />
                      监测通道：{isRealtimeWatcher ? "内核文件实时监听 (<50ms)" : "自适应频率轮询"}
                    </span>
                    <button
                      type="button"
                      onClick={() => openDialog({ kind: "refresh_strategy", scope: platform })}
                      className="text-[11px] font-medium cursor-pointer hover:underline"
                      style={{ color: "var(--mote-accent)" }}
                    >
                      调整频率 ›
                    </button>
                  </div>

                  {autoCheckin && (
                    <div className="flex items-center justify-between gap-2">
                      <span className="inline-flex items-center gap-1.5" style={{ color: "var(--mote-text-secondary)" }}>
                        <CalendarCheck2 size={12} />
                        错峰签到：{autoCheckin.enabled ? `${autoCheckin.startTime} - ${autoCheckin.endTime}` : "未开启"}
                      </span>
                      <button
                        type="button"
                        onClick={handleOpenSettings}
                        className="text-[11px] font-medium cursor-pointer hover:underline"
                        style={{ color: "var(--mote-accent)" }}
                      >
                        配置窗口 ›
                      </button>
                    </div>
                  )}
                </div>
              </AutoGuardSettingCard>
            </div>

            {/* Zone 3：默认折叠的高级护栏手风琴（OperationTrace 持久化） */}
            <AutoGuardAdvancedSection
              tunables={tunables}
              open={advancedOpen}
              onToggle={setAdvancedOpen}
              onPatch={(p) => patchSectionImmediate(p as Record<string, unknown>)}
            />
          </>
        )}
      </section>

      {!autoSwitchUnsupported && (
        <AutoSwitchCandidatePickerModal
          open={candidatePickerOpen}
          onClose={() => setCandidatePickerOpen(false)}
          displayName={displayName}
          accounts={snapshot.accounts}
          groups={scopedGroups}
          tags={scopedTags}
          tierFilterOptions={plugin?.tierFilterOptions}
          activeAccountId={view?.activeAccountId || snapshot.activeAccountId}
          runtimeView={view}
          scopeMode={scopeMode}
          candidateGroupId={candidateGroupId}
          selectedAccountIds={candidateAccountIds}
          privacyMode={privacy}
          onApplySelected={(ids) =>
            patchSectionImmediate({
              scopeMode: "selected",
              candidateGroupId,
              candidateAccountIds: [...ids],
            })
          }
          onResetAll={() =>
            patchSectionImmediate({
              scopeMode: "all",
              candidateGroupId: "",
            })
          }
        />
      )}
    </div>
  );
};
