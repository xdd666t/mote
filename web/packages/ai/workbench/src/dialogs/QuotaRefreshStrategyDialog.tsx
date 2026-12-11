import React, { useEffect, useMemo, useRef, useState } from "react";
import { Calculator, Cloud, Copy, Layers, Lock, X } from "lucide-react";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import {
  MoteBadge,
  MoteButton,
  MoteDialogFrame,
  MoteSegmentedTabs,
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
} from "./QuotaRefreshStrategySections";

export type QuotaRefreshMode = QuotaRefreshStrategySettings["mode"];

export const QuotaRefreshModeBadges: Readonly<Record<QuotaRefreshMode, string>> = {
  hybrid: "混合",
  local_first: "本地",
  remote_first: "远端",
  manual_only: "手动",
  custom: "自定义",
};

const ModeMeta: readonly {
  readonly id: QuotaRefreshMode;
  readonly label: string;
  readonly shortLabel: string;
  readonly hint: string;
}[] = [
  {
    id: "hybrid",
    label: "智能混合",
    shortLabel: "混合",
    hint: "智能混合（推荐）：全平台前台安全刷新 + 30m 串行巡检 + 本地消费实时推算 + 消费达标校验。",
  },
  {
    id: "local_first",
    label: "极致本地",
    shortLabel: "本地",
    hint: "极致本地（最低请求）：关闭前台与后台定时轮询，仅靠 10s 本地消费推算 + 窗口重置到期核验。",
  },
  {
    id: "remote_first",
    label: "远端优先",
    shortLabel: "远端",
    hint: "远端优先（高频对齐）：开启前台刷新、15m 活跃刷新与消费驱动触发，并叠加本地外推。",
  },
  {
    id: "manual_only",
    label: "纯手动",
    shortLabel: "手动",
    hint: "纯手动（零后台请求）：关闭后台自动拉取与本地推算，所有平台额度仅在手动刷新时更新。",
  },
  {
    id: "custom",
    label: "自定义",
    shortLabel: "自定义",
    hint: "自定义组合：独立可编辑并持久化保存你的全平台远端调度、分平台规则、本地推算与调试日志配置。",
  },
];

function buildPresetStrategy(
  mode: Exclude<QuotaRefreshMode, "custom">,
  catalog: readonly PlatformDescriptor[],
): QuotaRefreshStrategySettings {
  const defaultOn: Record<string, boolean> = {};
  const allOn: Record<string, boolean> = {};
  const allOff: Record<string, boolean> = {};
  for (const p of catalog) {
    defaultOn[p.id] = !p.defaultAutoRefreshDisabled;
    allOn[p.id] = true;
    allOff[p.id] = false;
  }
  const base = DefaultGlobalAISettings.refreshStrategy;
  if (mode === "hybrid") {
    return { ...base, mode: "hybrid", platformAutoRefresh: defaultOn, platformLiveProjection: allOn };
  }
  if (mode === "local_first") {
    return {
      ...base,
      mode: "local_first",
      activeRefreshMinutes: 0,
      autoRefreshMinutes: 0,
      foregroundRefreshEnabled: false,
      resetDueAutoVerify: true,
      localPollSeconds: 10,
      platformAutoRefresh: defaultOn,
      platformLiveProjection: allOn,
    };
  }
  if (mode === "remote_first") {
    return {
      ...base,
      mode: "remote_first",
      activeRefreshMinutes: 15,
      autoRefreshMinutes: 30,
      foregroundRefreshEnabled: true,
      resetDueAutoVerify: true,
      localPollSeconds: 20,
      platformAutoRefresh: allOn,
      platformLiveProjection: allOn,
    };
  }
  return {
    ...base,
    mode: "manual_only",
    activeRefreshMinutes: 0,
    autoRefreshMinutes: 0,
    foregroundRefreshEnabled: false,
    resetDueAutoVerify: false,
    lowQuotaPreGuardVerify: false,
    platformAutoRefresh: allOff,
    platformLiveProjection: allOff,
  };
}

export interface QuotaRefreshStrategyDialogProps {
  readonly open: boolean;
  readonly initialPlatform?: string;
  readonly initialTab?: "global" | "platforms" | "local";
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
  const normalizeStrategyTab = (raw: string | undefined): "global" | "platforms" | "local" =>
    raw === "platforms" || raw === "local" ? raw : "global";

  const firstPlatId = catalog[0]?.id ?? "";
  const [tab, setTabState] = useState<"global" | "platforms" | "local">(() =>
    initialTab ?? normalizeStrategyTab(traceManager?.get(AITraceKeys.aiRefreshStrategyActiveTab)),
  );
  const setTab = (next: "global" | "platforms" | "local") => {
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
    setJustSaved(false);
  }, [open, initialPlatform, initialTab, firstPlatId, settings]);

  useEffect(() => {
    if (open && !selectedPlatform && firstPlatId) {
      setSelectedPlatform(firstPlatId);
    }
  }, [open, selectedPlatform, firstPlatId]);

  const isPresetLocked = selectedMode !== "custom";
  const activeStrategy = useMemo(
    () =>
      selectedMode === "custom"
        ? customStrategy
        : buildPresetStrategy(selectedMode, catalog),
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
      if (patched) {
        out[desc.id] = patched;
      }
    }
    return out;
  }, [catalog, platformSettingsByPlatform, selectedMode]);
  const livePlatforms = useMemo(() => catalog.filter((d) => d.supportsLive), [catalog]);

  const patchCustomStrategy = (patch: Partial<QuotaRefreshStrategySettings>) => {
    if (isPresetLocked) return;
    setCustomStrategy((prev) => ({ ...prev, ...patch, mode: "custom" }));
  };

  const togglePlatformAuto = (platformId: string, enabled: boolean) => {
    patchCustomStrategy({
      platformAutoRefresh: {
        ...(customStrategy.platformAutoRefresh ?? {}),
        [platformId]: enabled,
      },
    });
  };

  const togglePlatformLive = (platformId: string, enabled: boolean) => {
    patchCustomStrategy({
      platformLiveProjection: {
        ...(customStrategy.platformLiveProjection ?? {}),
        [platformId]: enabled,
      },
    });
  };

  const changeAllLive = (enabled: boolean) => {
    const nextMap: Record<string, boolean> = { ...(customStrategy.platformLiveProjection ?? {}) };
    for (const p of livePlatforms) {
      nextMap[p.id] = enabled;
    }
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

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title="额度刷新与本地计算策略"
      size="lg"
      fixedHeight="660px"
      scrollResetKey={tab}
      bodyClassName="!pt-3.5 !pb-3.5"
      customHeader={
        <div
          data-testid="qrs-dialog-header"
          className="flex flex-wrap items-center justify-between gap-3 px-5 py-3"
          style={{ borderBottom: "1px solid var(--mote-border)" }}
        >
          <MoteSegmentedTabs
            variant="subtle"
            value={tab}
            onChange={setTab}
            items={[
              { id: "global", label: "全局调度", icon: <Cloud size={13} /> },
              { id: "platforms", label: "分平台配置", icon: <Layers size={13} /> },
              { id: "local", label: "本地计算与日志", icon: <Calculator size={13} /> },
            ]}
          />
          <div className="ml-auto flex shrink-0 items-center gap-1.5">
            <div
              role="radiogroup"
              aria-label="刷新与推算综合策略模式"
              title={activeModeInfo.hint}
              className="inline-flex items-center gap-0.5 rounded-full p-0.5"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
            >
              {ModeMeta.map((m) => (
                <button
                  key={m.id}
                  type="button"
                  role="radio"
                  title={m.hint}
                  aria-checked={selectedMode === m.id}
                  data-testid={`qrs-mode-${m.id}`}
                  onClick={() => setSelectedMode(m.id)}
                  className="mote-focus-ring h-6 rounded-full px-2 text-[11px] font-medium cursor-pointer transition-colors"
                  style={{
                    backgroundColor: selectedMode === m.id ? "var(--mote-accent-soft)" : "transparent",
                    color: selectedMode === m.id ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                  }}
                >
                  {m.shortLabel}
                </button>
              ))}
            </div>
            <button
              type="button"
              aria-label="关闭弹窗"
              onClick={onClose}
              className="mote-focus-ring inline-flex h-8 w-8 shrink-0 cursor-pointer items-center justify-center rounded-[8px] transition-colors hover:bg-[var(--mote-surface-subtle)]"
              style={{ color: "var(--mote-text-secondary)" }}
            >
              <X size={16} />
            </button>
          </div>
        </div>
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
  );
};
