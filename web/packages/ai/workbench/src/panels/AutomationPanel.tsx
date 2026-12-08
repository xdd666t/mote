import React, { useEffect, useMemo, useRef, useState } from "react";
import { History, Loader2, Repeat, Save } from "lucide-react";
import { MoteBadge, MoteButton, showMoteToast } from "@mote/core-design-system";
import {
  useAIPlatformPlugin,
  useAIStore,
  type AutoSwitchGuardTunables,
  type AutoSwitchSelectionStrategy,
  type PercentAutoSwitchConfig,
  type PlatformSnapshot,
} from "@mote/ai-sdk";
import {
  AutoGuardAdvancedSection,
  DefaultPercentAutoSwitchConfig,
  PlatformAutoGuardSection,
  type AutoCheckinBrief,
} from "./PlatformAutoGuardSection";
import {
  AutoSwitchRelayQueue,
  AutoSwitchTaskResumeCard,
  simulateAutoSwitchRelay,
  type AutoSwitchPreviewFilter,
} from "./AutoSwitchRelayPreview";

export interface AutomationPanelProps {
  readonly platform: string;
  readonly snapshot: PlatformSnapshot;
  readonly onOpenSettings?: () => void;
}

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

function readAutoSwitchConfig(settings: Record<string, unknown>): PercentAutoSwitchConfig {
  const raw = readAutoSwitchRaw(settings) as Partial<PercentAutoSwitchConfig>;
  return {
    ...DefaultPercentAutoSwitchConfig,
    ...raw,
  };
}

function readPreviewFilter(settings: Record<string, unknown>): AutoSwitchPreviewFilter {
  const raw = readAutoSwitchRaw(settings);
  const enabled = Boolean(raw.autoSwitchEnabled);
  const scopeRaw = typeof raw.scopeMode === "string" ? raw.scopeMode : "all";
  const scopeMode: "all" | "group" | "selected" =
    scopeRaw === "group" || scopeRaw === "selected" ? scopeRaw : "all";
  const stratRaw = typeof raw.selectionStrategy === "string" ? raw.selectionStrategy : "fefo";
  const selectionStrategy: AutoSwitchSelectionStrategy =
    stratRaw === "max_quota" || stratRaw === "priority" ? stratRaw : "fefo";
  const threshold =
    typeof raw.threshold === "number"
      ? raw.threshold
      : typeof raw.primaryThreshold === "number"
        ? raw.primaryThreshold
        : typeof raw.fiveHourThreshold === "number"
          ? raw.fiveHourThreshold
          : 15;
  const minCandidateRemaining =
    typeof raw.minCandidateRemaining === "number" && raw.minCandidateRemaining > 0
      ? raw.minCandidateRemaining
      : 0;
  return {
    enabled,
    threshold,
    scopeMode,
    candidateGroupId: typeof raw.candidateGroupId === "string" ? raw.candidateGroupId : "",
    candidateAccountIds: Array.isArray(raw.candidateAccountIds)
      ? (raw.candidateAccountIds as string[])
      : [],
    selectionStrategy,
    minCandidateRemaining,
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

export const AutomationPanel: React.FC<AutomationPanelProps> = ({
  platform,
  snapshot,
  onOpenSettings,
}) => {
  const plugin = useAIPlatformPlugin(platform);
  const updatePlatformSettings = useAIStore((s) => s.updatePlatformSettings);
  const openDialog = useAIStore((s) => s.openDialog);

  const initialSettings = (snapshot.platformSettings ?? {}) as Record<string, unknown>;
  const [draftSettings, setDraftSettings] = useState<Record<string, unknown>>(initialSettings);
  const [savingGuard, setSavingGuard] = useState(false);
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

  const patchAutoSwitchImmediate = (patch: Partial<PercentAutoSwitchConfig>) => {
    if (debounceTimerRef.current) {
      clearTimeout(debounceTimerRef.current);
      debounceTimerRef.current = null;
    }
    const next = mergeSection(latestRef.current, patch as Record<string, unknown>);
    setDraftSettings(next);
    void persistPlatformSettings(next);
  };

  const patchAutoSwitchDebounced = (patch: Partial<PercentAutoSwitchConfig>) => {
    const next = mergeSection(latestRef.current, patch as Record<string, unknown>);
    latestRef.current = next;
    dirtyRef.current = true;
    setDraftSettings(next);
    if (debounceTimerRef.current) clearTimeout(debounceTimerRef.current);
    debounceTimerRef.current = setTimeout(() => {
      debounceTimerRef.current = null;
      void persistPlatformSettings(latestRef.current);
    }, 450);
  };

  const patchTunablesImmediate = (patch: Partial<AutoSwitchGuardTunables>) => {
    if (debounceTimerRef.current) {
      clearTimeout(debounceTimerRef.current);
      debounceTimerRef.current = null;
    }
    const next = mergeSection(latestRef.current, patch as Record<string, unknown>);
    setDraftSettings(next);
    void persistPlatformSettings(next);
  };

  const patchTunablesDebounced = (patch: Partial<AutoSwitchGuardTunables>) => {
    const next = mergeSection(latestRef.current, patch as Record<string, unknown>);
    latestRef.current = next;
    dirtyRef.current = true;
    setDraftSettings(next);
    if (debounceTimerRef.current) clearTimeout(debounceTimerRef.current);
    debounceTimerRef.current = setTimeout(() => {
      debounceTimerRef.current = null;
      void persistPlatformSettings(latestRef.current);
    }, 450);
  };

  const autoSwitchUnsupported = Boolean(snapshot.descriptor.autoSwitchUnsupported);
  const supportsTaskResume = Boolean(snapshot.descriptor.supportsTaskResume);
  const displayName = plugin?.displayName ?? snapshot.descriptor.displayName ?? platform;
  const accent = plugin?.brandColorLight ?? snapshot.descriptor.brandColorLight ?? "var(--mote-accent)";
  const scopedGroups = useMemo(
    () => snapshot.groups.filter((g) => g.platform === platform),
    [platform, snapshot.groups],
  );
  const nowMs = snapshot.updatedAtMs > 0 ? snapshot.updatedAtMs : Date.now();
  const previewFilter = useMemo(() => readPreviewFilter(draftSettings), [draftSettings]);
  const relaySim = useMemo(
    () => simulateAutoSwitchRelay(snapshot, previewFilter, nowMs),
    [snapshot, previewFilter, nowMs],
  );
  const tunables = useMemo(() => {
    const raw = readAutoSwitchRaw(draftSettings) as AutoSwitchGuardTunables;
    return {
      selectionStrategy: previewFilter.selectionStrategy,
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
  }, [draftSettings, previewFilter.selectionStrategy]);

  const handleOpenSettings = () => {
    if (onOpenSettings) onOpenSettings();
    else openDialog({ kind: "settings", platform });
  };

  return (
    <div className="flex flex-col gap-3.5" data-testid={`automation-panel-${platform}`}>
      <section
        className="flex flex-col gap-3.5 rounded-[14px] p-4"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2.5">
            <span
              className="flex h-7 w-7 shrink-0 items-center justify-center rounded-[8px]"
              style={{ backgroundColor: "var(--mote-accent-soft)", color: accent }}
            >
              <Repeat size={15} />
            </span>
            <div>
              <div className="flex flex-wrap items-center gap-2">
                <h3 className="text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                  {displayName} 自动切号引擎
                </h3>
                {!autoSwitchUnsupported && (
                  <MoteBadge
                    tone={
                      !previewFilter.enabled
                        ? "neutral"
                        : relaySim.ranked.length > 0
                          ? "success"
                          : "warning"
                    }
                  >
                    {!previewFilter.enabled
                      ? "待命（未开启）"
                      : relaySim.ranked.length > 0
                        ? "运行中 · 自动接管"
                        : "已开启 · 待补健康号"}
                  </MoteBadge>
                )}
              </div>
              <p className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                {autoSwitchUnsupported
                  ? `${displayName} 当前仅用于客户端会话登录态管理，不提供按配额自动切号。`
                  : "零反代直写官方凭据，结合 FEFO 防浪费调度、Top-5 顺位 Failover 与切前加密快照，让多号池接力像反代一样稳。"}
              </p>
            </div>
          </div>

          {!autoSwitchUnsupported && (
            <div className="flex items-center gap-1.5">
              <MoteButton
                size="sm"
                variant="secondary"
                icon={<History size={12} />}
                onClick={() => openDialog({ kind: "history", platform })}
              >
                切号记录
              </MoteButton>
              <MoteButton
                size="sm"
                variant="primary"
                disabled={savingGuard}
                data-testid="guard-save-btn"
                icon={savingGuard ? <Loader2 size={12} className="animate-spin" /> : <Save size={12} />}
                onClick={() => {
                  if (debounceTimerRef.current) {
                    clearTimeout(debounceTimerRef.current);
                    debounceTimerRef.current = null;
                  }
                  void persistPlatformSettings(latestRef.current);
                }}
              >
                保存策略
              </MoteButton>
            </div>
          )}
        </div>

        {autoSwitchUnsupported ? (
          <div
            data-testid="autoguard-unsupported-notice"
            className="rounded-[11px] px-4 py-6 text-center text-xs"
            style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-tertiary)" }}
          >
            {displayName} 账号不直接持有可评估的配额余额，请在账号列表中手动切换或前往已绑定的底层平台配置自动切号。
          </div>
        ) : (
          <>
            <AutoSwitchRelayQueue snapshot={snapshot} filter={previewFilter} nowMs={nowMs} />

            {supportsTaskResume && (
              <AutoSwitchTaskResumeCard
                displayName={displayName}
                tunables={tunables}
                lastResume={snapshot.lastTaskResume}
                onPatchImmediate={patchTunablesImmediate}
                onPatchDebounced={patchTunablesDebounced}
              />
            )}

            {plugin?.renderAutoGuardSection ? (
              plugin.renderAutoGuardSection({
                platform,
                settings: draftSettings,
                groups: scopedGroups,
                accounts: snapshot.accounts,
                saving: savingGuard,
                onSave: async (next) => {
                  const merged = next as Record<string, unknown>;
                  setDraftSettings(merged);
                  await persistPlatformSettings(merged);
                },
              })
            ) : (
              <PlatformAutoGuardSection
                platform={platform}
                config={readAutoSwitchConfig(draftSettings)}
                autoCheckin={snapshot.descriptor.supportsCheckin ? readAutoCheckin(draftSettings) : undefined}
                scopedGroups={scopedGroups}
                accounts={snapshot.accounts}
                privacyMode={snapshot.globalSettings.privacyMode}
                onPatchImmediate={patchAutoSwitchImmediate}
                onPatchDebounced={patchAutoSwitchDebounced}
                onOpenSettings={handleOpenSettings}
              />
            )}

            <AutoGuardAdvancedSection tunables={tunables} onPatch={patchTunablesImmediate} />
          </>
        )}
      </section>
    </div>
  );
};
