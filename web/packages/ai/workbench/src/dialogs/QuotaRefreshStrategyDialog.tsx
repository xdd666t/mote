import React, { useEffect, useMemo, useRef, useState } from "react";
import { Copy, Lock } from "lucide-react";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import {
  MoteBadge,
  MoteButton,
  MoteConfirmDialog,
  MoteDialogFrame,
  showMoteToast,
} from "@mote/core-design-system";
import {
  AITraceKeys,
  DefaultGlobalAISettings,
  getAIPlatformPlugin,
  type GlobalAISettings,
  type PlatformDescriptor,
  type QuotaRefreshStrategySettings,
} from "@mote/ai-sdk";
import { LocalCalcStrategySection } from "../panels/QuotaRefreshLocalSection";
import {
  GlobalRemoteSection,
  isPlatformAutoEnabled,
  PlatformSpecificSection,
  QuotaRefreshStrategyHeader,
} from "./QuotaRefreshStrategySections";
import {
  buildPresetStrategy,
  describePollingRisk,
  ModeMeta,
  normalizeStrategyTab,
  QuotaRefreshModeBadges,
  type PendingPollingRiskConfirm,
  type QuotaRefreshMode,
  type QuotaRefreshStrategyTab,
} from "./quotaRefreshStrategyMeta";

export { QuotaRefreshModeBadges, type QuotaRefreshMode };

export interface QuotaRefreshStrategyDialogProps {
  readonly open: boolean;
  readonly initialPlatform?: string;
  readonly initialTab?: QuotaRefreshStrategyTab;
  readonly traceManager?: AppEnvironment["traceManager"];
  readonly catalog: readonly PlatformDescriptor[];
  readonly settings: GlobalAISettings;
  readonly platformSettingsByPlatform?: Readonly<Record<string, Record<string, unknown>>>;
  readonly liveQuotaLogPath?: string;
  readonly onClose: () => void;
  readonly onSaveGlobal: (next: GlobalAISettings) => Promise<void>;
  readonly onSavePlatformSettings?: (platform: string, next: Record<string, unknown>) => Promise<void>;
  readonly onAfterSaveRecompute?: () => void;
  readonly onOpenPath?: (path: string) => void;
  readonly onCopyText?: (text: string, label?: string) => void;
}

export const QuotaRefreshStrategyDialog: React.FC<QuotaRefreshStrategyDialogProps> = ({
  open,
  initialPlatform,
  initialTab,
  traceManager,
  catalog,
  settings,
  platformSettingsByPlatform = {},
  liveQuotaLogPath,
  onClose,
  onSaveGlobal,
  onSavePlatformSettings,
  onAfterSaveRecompute,
  onOpenPath,
  onCopyText,
}) => {
  const firstPlatId = catalog[0]?.id ?? "";
  const [tab, setTabState] = useState<QuotaRefreshStrategyTab>(() =>
    initialTab ?? normalizeStrategyTab(traceManager?.get(AITraceKeys.aiRefreshStrategyActiveTab)),
  );
  const setTab = (next: QuotaRefreshStrategyTab) => {
    setTabState(next);
    traceManager?.set(AITraceKeys.aiRefreshStrategyActiveTab, next);
  };
  const resolveInitialStrategyPlatform = (): string => {
    if (initialPlatform && initialPlatform !== "all" && catalog.some((c) => c.id === initialPlatform)) {
      return initialPlatform;
    }
    const saved = traceManager?.get(AITraceKeys.aiRefreshStrategyPlatform)?.trim().toLowerCase() ?? "";
    if (saved && catalog.some((c) => c.id === saved)) {
      return saved;
    }
    return firstPlatId;
  };
  // @ephemeral-state: synced with OperationTrace(ai.refresh_strategy_platform)
  const [selectedPlatform, setSelectedPlatformState] = useState<string>(resolveInitialStrategyPlatform);
  const setSelectedPlatform = (next: string) => {
    setSelectedPlatformState(next);
    if (next) traceManager?.set(AITraceKeys.aiRefreshStrategyPlatform, next);
  };
  const [saving, setSaving] = useState(false);
  const [justSaved, setJustSaved] = useState(false);
  // @ephemeral-state: 危险操作二次确认弹窗状态，严禁持久化
  const [pendingRiskConfirm, setPendingRiskConfirm] = useState<PendingPollingRiskConfirm | null>(
    null,
  );

  const [selectedMode, setSelectedMode] = useState<QuotaRefreshMode>(
    settings.refreshStrategy?.mode ?? "hybrid",
  );
  const [customStrategy, setCustomStrategy] = useState<QuotaRefreshStrategySettings>(() => {
    const saved =
      settings.quotaRefreshCustomProfile ??
      (settings.refreshStrategy?.mode === "custom"
        ? settings.refreshStrategy
        : DefaultGlobalAISettings.refreshStrategy);
    return { ...saved, mode: "custom" };
  });
  const [pricingMode, setPricingMode] = useState<"standard" | "promo">(
    settings.pricingMode === "promo" ? "promo" : "standard",
  );
  const [dirtyPlatformSettings, setDirtyPlatformSettings] = useState<Record<string, Record<string, unknown>>>({});

  const savedTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(() => () => {
    if (savedTimerRef.current !== null) clearTimeout(savedTimerRef.current);
  }, []);

  const wasOpenRef = useRef(false);
  useEffect(() => {
    const justOpened = open && !wasOpenRef.current;
    wasOpenRef.current = open;
    if (!open) {
      setPendingRiskConfirm(null);
      return;
    }
    if (!justOpened) return;
    setTabState(initialTab ?? normalizeStrategyTab(traceManager?.get(AITraceKeys.aiRefreshStrategyActiveTab)));
    setSelectedPlatformState(resolveInitialStrategyPlatform());
    setSelectedMode(settings.refreshStrategy?.mode ?? "hybrid");
    const savedCustom =
      settings.quotaRefreshCustomProfile ??
      (settings.refreshStrategy?.mode === "custom"
        ? settings.refreshStrategy
        : DefaultGlobalAISettings.refreshStrategy);
    setCustomStrategy({ ...savedCustom, mode: "custom" });
    setPricingMode(settings.pricingMode === "promo" ? "promo" : "standard");
    setDirtyPlatformSettings({});
    setPendingRiskConfirm(null);
    setJustSaved(false);
  }, [open, initialPlatform, initialTab, firstPlatId, settings]);

  useEffect(() => {
    if (open && !selectedPlatform && firstPlatId) {
      setSelectedPlatform(firstPlatId);
    }
  }, [open, selectedPlatform, firstPlatId]);

  const isPresetLocked = selectedMode !== "custom";
  const activeStrategy = useMemo(
    () => (selectedMode === "custom" ? customStrategy : buildPresetStrategy(selectedMode, catalog)),
    [catalog, customStrategy, selectedMode],
  );
  const resolvedPresetPlatformSettings = useMemo<Record<string, Record<string, unknown>>>(() => {
    if (selectedMode === "custom") return {};
    const out: Record<string, Record<string, unknown>> = {};
    for (const desc of catalog) {
      const plugin = getAIPlatformPlugin(desc.id);
      if (!plugin?.resolveRefreshPresetPatch) continue;
      const cur = platformSettingsByPlatform[desc.id] ?? {};
      const patched = plugin.resolveRefreshPresetPatch(selectedMode, cur);
      if (patched) out[desc.id] = patched;
    }
    return out;
  }, [catalog, platformSettingsByPlatform, selectedMode]);
  const livePlatforms = useMemo(() => catalog.filter((d) => d.supportsLive), [catalog]);

  const patchCustomStrategy = (patch: Partial<QuotaRefreshStrategySettings>) => {
    if (isPresetLocked) return;
    if (
      patch.activeRefreshMinutes !== undefined &&
      (customStrategy.activeRefreshMinutes ?? 0) === 0 &&
      patch.activeRefreshMinutes > 0
    ) {
      setPendingRiskConfirm({ kind: "active_refresh", minutes: patch.activeRefreshMinutes });
      return;
    }
    if (
      patch.autoRefreshMinutes !== undefined &&
      (customStrategy.autoRefreshMinutes ?? 0) === 0 &&
      patch.autoRefreshMinutes > 0
    ) {
      setPendingRiskConfirm({ kind: "auto_refresh", minutes: patch.autoRefreshMinutes });
      return;
    }
    setCustomStrategy((prev) => ({ ...prev, ...patch, mode: "custom" }));
  };

  const handleSelectMode = (nextMode: QuotaRefreshMode) => {
    if (nextMode === "remote_first" && selectedMode !== "remote_first") {
      setPendingRiskConfirm({ kind: "remote_first_preset" });
      return;
    }
    setSelectedMode(nextMode);
  };

  const confirmPendingRisk = () => {
    const pending = pendingRiskConfirm;
    setPendingRiskConfirm(null);
    if (!pending) return;
    if (pending.kind === "active_refresh") {
      setCustomStrategy((prev) => ({ ...prev, activeRefreshMinutes: pending.minutes, mode: "custom" }));
    } else if (pending.kind === "auto_refresh") {
      setCustomStrategy((prev) => ({ ...prev, autoRefreshMinutes: pending.minutes, mode: "custom" }));
    } else if (pending.kind === "remote_first_preset") {
      setSelectedMode("remote_first");
    }
  };

  const togglePlatformAuto = (platformId: string, enabled: boolean) => {
    patchCustomStrategy({
      platformAutoRefresh: { ...(customStrategy.platformAutoRefresh ?? {}), [platformId]: enabled },
    });
  };
  const togglePlatformLive = (platformId: string, enabled: boolean) => {
    patchCustomStrategy({
      platformLiveProjection: { ...(customStrategy.platformLiveProjection ?? {}), [platformId]: enabled },
    });
  };
  const changeAllLive = (enabled: boolean) => {
    const nextMap: Record<string, boolean> = { ...(customStrategy.platformLiveProjection ?? {}) };
    for (const p of livePlatforms) nextMap[p.id] = enabled;
    patchCustomStrategy({ platformLiveProjection: nextMap });
  };

  const clonePresetToCustom = () => {
    if (selectedMode === "custom") return;
    setCustomStrategy({ ...activeStrategy, mode: "custom" });
    if (Object.keys(resolvedPresetPlatformSettings).length > 0) {
      setDirtyPlatformSettings((prev) => ({ ...prev, ...resolvedPresetPlatformSettings }));
    }
    setSelectedMode("custom");
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      const normalizedCustom: QuotaRefreshStrategySettings = {
        ...customStrategy,
        mode: "custom",
        quietHoursStart: customStrategy.quietHoursStart.trim() || "00:00",
        quietHoursEnd: customStrategy.quietHoursEnd.trim() || "07:00",
      };
      await onSaveGlobal({
        ...settings,
        pricingMode,
        refreshStrategy: {
          ...activeStrategy,
          mode: selectedMode,
          quietHoursStart: activeStrategy.quietHoursStart.trim() || "00:00",
          quietHoursEnd: activeStrategy.quietHoursEnd.trim() || "07:00",
        },
        quotaRefreshCustomProfile: normalizedCustom,
      });
      if (onSavePlatformSettings) {
        const toSave =
          selectedMode === "custom" ? dirtyPlatformSettings : resolvedPresetPlatformSettings;
        for (const [platId, nextPlatSettings] of Object.entries(toSave)) {
          await onSavePlatformSettings(platId, nextPlatSettings);
        }
      }
      onAfterSaveRecompute?.();
      showMoteToast("已保存刷新与本地计算策略");
      setJustSaved(true);
      if (savedTimerRef.current !== null) clearTimeout(savedTimerRef.current);
      savedTimerRef.current = setTimeout(() => {
        savedTimerRef.current = null;
        setJustSaved(false);
      }, 1800);
    } finally {
      setSaving(false);
    }
  };

  const activeModeInfo = ModeMeta.find((m) => m.id === selectedMode) ?? ModeMeta[0]!;
  const enabledPlatCount = catalog.filter((p) => isPlatformAutoEnabled(activeStrategy, p)).length;
  const currentPlatSettings =
    selectedMode === "custom"
      ? (dirtyPlatformSettings[selectedPlatform] ?? platformSettingsByPlatform[selectedPlatform] ?? {})
      : (resolvedPresetPlatformSettings[selectedPlatform] ?? platformSettingsByPlatform[selectedPlatform] ?? {});
  const riskModalCopy = describePollingRisk(pendingRiskConfirm);

  return (
    <>
      <MoteDialogFrame
        open={open}
        onClose={onClose}
        title="额度刷新与本地计算策略"
        size="lg"
        fixedHeight="660px"
        scrollResetKey={tab}
        bodyClassName="!pt-3.5 !pb-3.5"
        customHeader={
          <QuotaRefreshStrategyHeader
            tab={tab}
            selectedMode={selectedMode}
            activeHint={activeModeInfo.hint}
            onChangeTab={setTab}
            onSelectMode={handleSelectMode}
            onClose={onClose}
          />
        }
        footer={
          <div className="flex w-full items-center justify-between gap-2">
            <div
              className="flex flex-wrap items-center gap-1.5 text-[11px]"
              style={{ color: "var(--mote-text-tertiary)" }}
            >
              <span title={activeModeInfo.hint}>
                <MoteBadge tone="accent">{QuotaRefreshModeBadges[selectedMode]}模式</MoteBadge>
              </span>
              <span>自动刷新：{enabledPlatCount}/{catalog.length} 平台</span>
              <span>·</span>
              <span>调试日志：{activeStrategy.localCalcDebugLog ? "已开启" : "已关闭"}</span>
            </div>
            <div className="flex items-center gap-2">
              <MoteButton variant="secondary" onClick={onClose}>
                关闭
              </MoteButton>
              <MoteButton
                variant="primary"
                data-testid="qrs-save-btn"
                disabled={saving}
                onClick={() => void handleSave()}
              >
                {saving ? "保存中..." : justSaved ? "已保存" : "保存策略配置"}
              </MoteButton>
            </div>
          </div>
        }
      >
        <div className="flex flex-col gap-2.5" data-testid="quota-refresh-strategy-dialog">
          {isPresetLocked && (
            <div
              data-testid="qrs-preset-locked-banner"
              className="flex flex-wrap items-center justify-between gap-2 rounded-[10px] px-3 py-2 text-[11px]"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
            >
              <div className="flex min-w-0 flex-1 items-center gap-1.5" style={{ color: "var(--mote-text-secondary)" }}>
                <Lock size={12} className="shrink-0" style={{ color: "var(--mote-accent)" }} />
                <span className="truncate" title={activeModeInfo.hint}>
                  当前为固定预设「{activeModeInfo.label}」（只读展示）；切换「自定义」可独立修改且互不覆盖
                </span>
              </div>
              <MoteButton
                size="sm"
                variant="secondary"
                data-testid="qrs-clone-preset-to-custom"
                icon={<Copy size={11} />}
                onClick={clonePresetToCustom}
              >
                复制为自定义
              </MoteButton>
            </div>
          )}

          {tab === "global" && (
            <GlobalRemoteSection
              catalog={catalog}
              strategy={activeStrategy}
              disabled={isPresetLocked}
              onPatchStrategy={patchCustomStrategy}
              onTogglePlatformAuto={togglePlatformAuto}
              onInspectPlatform={(p) => {
                setSelectedPlatform(p);
                setTab("platforms");
              }}
            />
          )}

          {tab === "platforms" && (
            <PlatformSpecificSection
              catalog={catalog}
              selectedPlatform={selectedPlatform}
              onSelectPlatform={setSelectedPlatform}
              strategy={activeStrategy}
              platformSettings={currentPlatSettings}
              disabled={isPresetLocked}
              onTogglePlatformAuto={togglePlatformAuto}
              onTogglePlatformLive={togglePlatformLive}
              onChangePlatformSettings={(platId, next) =>
                setDirtyPlatformSettings((prev) => ({ ...prev, [platId]: next }))
              }
            />
          )}

          {tab === "local" && (
            <LocalCalcStrategySection
              strategy={activeStrategy}
              livePlatforms={livePlatforms}
              pricingMode={pricingMode}
              disabled={isPresetLocked}
              liveQuotaLogPath={liveQuotaLogPath}
              onTogglePlatformLive={togglePlatformLive}
              onChangeAllLive={changeAllLive}
              onChangePricingMode={setPricingMode}
              onPatchStrategy={patchCustomStrategy}
              onOpenPath={onOpenPath}
              onCopyText={onCopyText}
            />
          )}
        </div>
      </MoteDialogFrame>

      <MoteConfirmDialog
        open={Boolean(pendingRiskConfirm)}
        danger
        title={riskModalCopy.title}
        description={riskModalCopy.description}
        confirmLabel={riskModalCopy.confirmLabel}
        cancelLabel={pendingRiskConfirm?.kind === "remote_first_preset" ? "取消" : "保持关闭"}
        onCancel={() => setPendingRiskConfirm(null)}
        onConfirm={confirmPendingRisk}
      />
    </>
  );
};
