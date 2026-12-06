import React, { useEffect, useRef, useState } from "react";
import { Calculator, Cloud, Copy, Layers, Lock, X } from "lucide-react";
import {
  MoteBadge,
  MoteButton,
  MoteDialogFrame,
  MoteSegmentedTabs,
  showMoteToast,
} from "@mote/core-design-system";
import {
  DefaultAntigravitySmartRefreshSettings,
  DefaultQuotaRefreshStrategySettings,
  type AIHubSettings,
  type AIPlatformId,
  type AIPlatformScope,
  type AntigravitySmartRefreshSettings,
  type QuotaRefreshCustomProfile,
  type QuotaRefreshMode,
  type QuotaRefreshStrategySettings,
} from "@mote/aihub-core";
import type { SettingsUpdatePatch } from "@mote/aihub-core";
import { LocalCalcStrategySection } from "./QuotaRefreshLocalSection";
import {
  AllPlatformRefreshProfiles,
  GlobalRemoteSection,
  isPlatformAutoEnabled,
  PlatformSpecificSection,
} from "./QuotaRefreshStrategySections";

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
    hint: "智能混合（推荐）：全平台前台安全刷新 + 30m 串行巡检 + 本地消费实时推算 + AG 消费达标校验。",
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
    hint: "远端优先（高频对齐）：开启前台刷新、15m 活跃刷新与 AG/Codex 消费驱动触发，并叠加本地外推。",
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

export interface QuotaRefreshProfileState {
  readonly activeInterval: number;
  readonly autoInterval: number;
  readonly codexPlanFilter: readonly string[];
  readonly agStrictCli: boolean;
  readonly liveMaster: boolean;
  readonly agSmart: AntigravitySmartRefreshSettings;
  readonly strategy: QuotaRefreshStrategySettings;
}

/**
 * 四档固定只读预设模板（严禁运行时修改，切至「自定义」以外档位时直接展示对应固定配置）。
 */
export const QuotaRefreshPresetProfiles: Readonly<
  Record<Exclude<QuotaRefreshMode, "custom">, QuotaRefreshProfileState>
> = {
  hybrid: {
    activeInterval: 0,
    autoInterval: 30,
    codexPlanFilter: [],
    agStrictCli: false,
    liveMaster: true,
    agSmart: {
      ...DefaultAntigravitySmartRefreshSettings,
      enabled: true,
      profile: "balanced",
      minCooldownSeconds: 90,
      maxHourlyRefreshes: 20,
    },
    strategy: {
      ...DefaultQuotaRefreshStrategySettings,
      mode: "hybrid",
    },
  },
  local_first: {
    activeInterval: 0,
    autoInterval: 0,
    codexPlanFilter: [],
    agStrictCli: false,
    liveMaster: true,
    agSmart: {
      ...DefaultAntigravitySmartRefreshSettings,
      enabled: false,
    },
    strategy: {
      ...DefaultQuotaRefreshStrategySettings,
      mode: "local_first",
      foregroundRefreshEnabled: false,
      resetDueAutoVerify: true,
      localProjectAntigravity: true,
      localProjectCodex: true,
      localPollSeconds: 10,
      codexSmartRefreshEnabled: false,
    },
  },
  remote_first: {
    activeInterval: 15,
    autoInterval: 30,
    codexPlanFilter: [],
    agStrictCli: false,
    liveMaster: true,
    agSmart: {
      ...DefaultAntigravitySmartRefreshSettings,
      enabled: true,
      profile: "sensitive",
      minCooldownSeconds: 60,
      maxHourlyRefreshes: 24,
      pro5hDropPct: 6,
      proWeeklyDropPct: 2,
    },
    strategy: {
      ...DefaultQuotaRefreshStrategySettings,
      mode: "remote_first",
      foregroundRefreshEnabled: true,
      resetDueAutoVerify: true,
      localProjectAntigravity: true,
      localProjectCodex: true,
      localPollSeconds: 20,
      codexSmartRefreshEnabled: true,
      codexDrop5hPct: 8,
      codexDropWeeklyPct: 2,
      codexMinCooldownSeconds: 90,
      codexMaxHourlyRefreshes: 20,
    },
  },
  manual_only: {
    activeInterval: 0,
    autoInterval: 0,
    codexPlanFilter: [],
    agStrictCli: false,
    liveMaster: false,
    agSmart: {
      ...DefaultAntigravitySmartRefreshSettings,
      enabled: false,
    },
    strategy: {
      ...DefaultQuotaRefreshStrategySettings,
      mode: "manual_only",
      foregroundRefreshEnabled: false,
      resetDueAutoVerify: false,
      localProjectAntigravity: false,
      localProjectCodex: false,
      lowQuotaPreGuardVerify: false,
      codexSmartRefreshEnabled: false,
    },
  },
};

function normalizeStrategyWithMode(
  raw: QuotaRefreshStrategySettings | undefined,
  mode: QuotaRefreshMode,
): QuotaRefreshStrategySettings {
  return {
    ...DefaultQuotaRefreshStrategySettings,
    ...(raw ?? {}),
    mode,
    platformAutoRefresh: {
      ...(DefaultQuotaRefreshStrategySettings.platformAutoRefresh ?? {}),
      ...(raw?.platformAutoRefresh ?? {}),
    },
  };
}

function buildCustomProfileFromRaw(
  raw: QuotaRefreshCustomProfile | undefined,
  fallbackSettings: AIHubSettings,
): QuotaRefreshProfileState {
  if (raw) {
    return {
      activeInterval: raw.activeRefreshMinutes ?? 0,
      autoInterval: raw.autoRefreshMinutes ?? 30,
      codexPlanFilter: [...(raw.codexRefreshPlanFilter ?? [])],
      agStrictCli: Boolean(raw.antigravityStrictCliMode),
      liveMaster: raw.liveQuotaProjectionEnabled ?? true,
      agSmart: {
        ...DefaultAntigravitySmartRefreshSettings,
        ...(raw.antigravitySmartRefresh ?? {}),
      },
      strategy: normalizeStrategyWithMode(raw.quotaRefreshStrategy, "custom"),
    };
  }
  return {
    activeInterval: fallbackSettings.activeRefreshMinutes ?? 0,
    autoInterval: fallbackSettings.autoRefreshMinutes,
    codexPlanFilter: [...(fallbackSettings.codexRefreshPlanFilter ?? [])],
    agStrictCli: Boolean(fallbackSettings.antigravityStrictCliMode),
    liveMaster: fallbackSettings.liveQuotaProjectionEnabled ?? true,
    agSmart: {
      ...DefaultAntigravitySmartRefreshSettings,
      ...(fallbackSettings.antigravitySmartRefresh ?? {}),
    },
    strategy: normalizeStrategyWithMode(fallbackSettings.quotaRefreshStrategy, "custom"),
  };
}

function cloneProfileAsCustom(profile: QuotaRefreshProfileState): QuotaRefreshProfileState {
  return {
    activeInterval: profile.activeInterval,
    autoInterval: profile.autoInterval,
    codexPlanFilter: [...profile.codexPlanFilter],
    agStrictCli: profile.agStrictCli,
    liveMaster: profile.liveMaster,
    agSmart: { ...profile.agSmart },
    strategy: normalizeStrategyWithMode(profile.strategy, "custom"),
  };
}

function toCustomProfilePayload(profile: QuotaRefreshProfileState): QuotaRefreshCustomProfile {
  return {
    activeRefreshMinutes: profile.activeInterval,
    autoRefreshMinutes: profile.autoInterval,
    codexRefreshPlanFilter: [...profile.codexPlanFilter],
    antigravityStrictCliMode: profile.agStrictCli,
    antigravitySmartRefresh: { ...profile.agSmart },
    liveQuotaProjectionEnabled: profile.liveMaster,
    quotaRefreshStrategy: {
      ...profile.strategy,
      mode: "custom",
      quietHoursStart: profile.strategy.quietHoursStart.trim() || "00:00",
      quietHoursEnd: profile.strategy.quietHoursEnd.trim() || "07:00",
    },
  };
}

export interface QuotaRefreshStrategyDialogProps {
  readonly open: boolean;
  readonly initialPlatform?: AIPlatformScope;
  readonly settings: AIHubSettings;
  readonly liveQuotaLogPath?: string;
  readonly onClose: () => void;
  readonly onSave: (patch: SettingsUpdatePatch) => Promise<void>;
  readonly onOpenPath?: (path: string) => void;
  readonly onCopyText?: (text: string, label?: string) => void;
}

export const QuotaRefreshStrategyDialog: React.FC<QuotaRefreshStrategyDialogProps> = ({
  open,
  initialPlatform = "antigravity",
  settings,
  liveQuotaLogPath,
  onClose,
  onSave,
  onOpenPath,
  onCopyText,
}) => {
  const [tab, setTab] = useState<"global" | "platforms" | "local">("global");
  const [selectedPlatform, setSelectedPlatform] = useState<AIPlatformId>(
    initialPlatform === "all" ? "antigravity" : initialPlatform,
  );
  const [saving, setSaving] = useState(false);
  const [justSaved, setJustSaved] = useState(false);

  const [selectedMode, setSelectedMode] = useState<QuotaRefreshMode>(
    settings.quotaRefreshStrategy?.mode ?? "hybrid",
  );
  const [customProfile, setCustomProfile] = useState<QuotaRefreshProfileState>(() =>
    buildCustomProfileFromRaw(
      settings.quotaRefreshStrategy?.mode === "custom" ? undefined : settings.quotaRefreshCustomProfile,
      settings,
    ),
  );

  const savedTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(() => () => {
    if (savedTimerRef.current !== null) {
      clearTimeout(savedTimerRef.current);
      savedTimerRef.current = null;
    }
  }, []);

  const wasOpenRef = useRef(false);
  useEffect(() => {
    const justOpened = open && !wasOpenRef.current;
    wasOpenRef.current = open;
    if (!justOpened) return;
    const initMode = settings.quotaRefreshStrategy?.mode ?? "hybrid";
    setTab("global");
    setSelectedPlatform(initialPlatform === "all" ? "antigravity" : initialPlatform);
    setSelectedMode(initMode);
    setJustSaved(false);
    setCustomProfile(
      buildCustomProfileFromRaw(
        initMode === "custom" ? undefined : settings.quotaRefreshCustomProfile,
        settings,
      ),
    );
  }, [open, initialPlatform, settings]);

  const isPresetLocked = selectedMode !== "custom";
  const activeProfile =
    selectedMode === "custom" ? customProfile : QuotaRefreshPresetProfiles[selectedMode];

  const updateCustomProfile = (
    updater: (prev: QuotaRefreshProfileState) => QuotaRefreshProfileState,
  ) => {
    if (isPresetLocked) return;
    setCustomProfile((prev) => updater(prev));
  };

  const patchCustomStrategy = (patch: Partial<QuotaRefreshStrategySettings>) => {
    updateCustomProfile((prev) => ({
      ...prev,
      strategy: { ...prev.strategy, ...patch, mode: "custom" },
    }));
  };

  const toggleCustomPlatformAuto = (platform: AIPlatformId, enabled: boolean) => {
    updateCustomProfile((prev) => ({
      ...prev,
      strategy: {
        ...prev.strategy,
        mode: "custom",
        platformAutoRefresh: {
          ...(DefaultQuotaRefreshStrategySettings.platformAutoRefresh ?? {}),
          ...(prev.strategy.platformAutoRefresh ?? {}),
          [platform]: enabled,
        },
      },
    }));
  };

  const clonePresetToCustom = () => {
    if (selectedMode === "custom") return;
    setCustomProfile(cloneProfileAsCustom(QuotaRefreshPresetProfiles[selectedMode]));
    setSelectedMode("custom");
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      const target = activeProfile;
      await onSave({
        activeRefreshMinutes: target.activeInterval,
        autoRefreshMinutes: target.autoInterval,
        codexRefreshPlanFilter: [...target.codexPlanFilter],
        antigravityStrictCliMode: target.agStrictCli,
        liveQuotaProjectionEnabled: target.liveMaster,
        antigravitySmartRefresh: { ...target.agSmart },
        quotaRefreshStrategy: {
          ...target.strategy,
          mode: selectedMode,
          quietHoursStart: target.strategy.quietHoursStart.trim() || "00:00",
          quietHoursEnd: target.strategy.quietHoursEnd.trim() || "07:00",
        },
        quotaRefreshCustomProfile: toCustomProfilePayload(customProfile),
      });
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
  const enabledPlatCount = AllPlatformRefreshProfiles.filter((p) =>
    isPlatformAutoEnabled(activeProfile.strategy, p.id),
  ).length;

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
            <span>自动刷新：{enabledPlatCount}/7 平台</span>
            <span>·</span>
            <span>调试日志：{activeProfile.strategy.localCalcDebugLog ? "已开启" : "已关闭"}</span>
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
            strategy={activeProfile.strategy}
            activeInterval={activeProfile.activeInterval}
            autoInterval={activeProfile.autoInterval}
            disabled={isPresetLocked}
            onPatchStrategy={patchCustomStrategy}
            onTogglePlatformAuto={toggleCustomPlatformAuto}
            onInspectPlatform={(p) => {
              setSelectedPlatform(p);
              setTab("platforms");
            }}
            onChangeActiveInterval={(v) =>
              updateCustomProfile((prev) => ({ ...prev, activeInterval: v }))
            }
            onChangeAutoInterval={(v) =>
              updateCustomProfile((prev) => ({ ...prev, autoInterval: v }))
            }
          />
        )}

        {tab === "platforms" && (
          <PlatformSpecificSection
            selectedPlatform={selectedPlatform}
            onSelectPlatform={setSelectedPlatform}
            strategy={activeProfile.strategy}
            liveMaster={activeProfile.liveMaster}
            agSmart={activeProfile.agSmart}
            agStrictCli={activeProfile.agStrictCli}
            codexPlanFilter={activeProfile.codexPlanFilter}
            disabled={isPresetLocked}
            onTogglePlatformAuto={toggleCustomPlatformAuto}
            onPatchStrategy={patchCustomStrategy}
            onChangeAgSmart={(next) =>
              updateCustomProfile((prev) => ({ ...prev, agSmart: next }))
            }
            onChangeAgStrictCli={(v) =>
              updateCustomProfile((prev) => ({ ...prev, agStrictCli: v }))
            }
            onToggleCodexPlan={(plan) =>
              updateCustomProfile((prev) => ({
                ...prev,
                codexPlanFilter: prev.codexPlanFilter.includes(plan)
                  ? prev.codexPlanFilter.filter((p) => p !== plan)
                  : [...prev.codexPlanFilter, plan],
              }))
            }
          />
        )}

        {tab === "local" && (
          <LocalCalcStrategySection
            strategy={activeProfile.strategy}
            liveMaster={activeProfile.liveMaster}
            pricingMode={activeProfile.agSmart.pricingMode === "promo" ? "promo" : "standard"}
            disabled={isPresetLocked}
            liveQuotaLogPath={liveQuotaLogPath}
            onChangeLiveMaster={(v) =>
              updateCustomProfile((prev) => ({ ...prev, liveMaster: v }))
            }
            onChangePricingMode={(v) =>
              updateCustomProfile((prev) => ({
                ...prev,
                agSmart: { ...prev.agSmart, pricingMode: v },
              }))
            }
            onPatchStrategy={patchCustomStrategy}
            onOpenPath={onOpenPath}
            onCopyText={onCopyText}
          />
        )}
      </div>
    </MoteDialogFrame>
  );
};
