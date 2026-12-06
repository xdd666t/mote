import React, { useEffect, useRef, useState } from "react";
import { Calculator, Cloud, Layers } from "lucide-react";
import {
  MoteBadge,
  MoteButton,
  MoteDialogFrame,
  MoteSegmentedTabs,
} from "@mote/core-design-system";
import {
  DefaultAntigravitySmartRefreshSettings,
  DefaultQuotaRefreshStrategySettings,
  type AIHubSettings,
  type AIPlatformId,
  type AIPlatformScope,
  type AntigravitySmartRefreshSettings,
  type QuotaRefreshMode,
  type QuotaRefreshStrategySettings,
} from "../types";
import type { SettingsUpdatePatch } from "../store";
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
    hint: "自定义组合：按你当前的精细配置执行全平台远端调度、分平台规则、本地推算与调试日志。",
  },
];

export interface QuotaRefreshStrategyDialogProps {
  readonly open: boolean;
  readonly initialPlatform?: AIPlatformScope;
  readonly settings: AIHubSettings;
  readonly liveQuotaLogPath?: string;
  readonly onClose: () => void;
  readonly onSave: (patch: SettingsUpdatePatch) => Promise<void>;
  readonly onRecomputeLiveQuota: () => Promise<void>;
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
  onRecomputeLiveQuota,
  onOpenPath,
  onCopyText,
}) => {
  const [tab, setTab] = useState<"global" | "platforms" | "local">("global");
  const [selectedPlatform, setSelectedPlatform] = useState<AIPlatformId>(
    initialPlatform === "all" ? "antigravity" : initialPlatform,
  );
  const [recomputing, setRecomputing] = useState(false);
  const [saving, setSaving] = useState(false);

  const [strategy, setStrategy] = useState<QuotaRefreshStrategySettings>(
    settings.quotaRefreshStrategy ?? DefaultQuotaRefreshStrategySettings,
  );
  const [activeInterval, setActiveInterval] = useState(settings.activeRefreshMinutes ?? 0);
  const [autoInterval, setAutoInterval] = useState(settings.autoRefreshMinutes);
  const [codexPlanFilter, setCodexPlanFilter] = useState<string[]>([...(settings.codexRefreshPlanFilter ?? [])]);
  const [agStrictCli, setAgStrictCli] = useState(Boolean(settings.antigravityStrictCliMode));
  const [liveMaster, setLiveMaster] = useState(settings.liveQuotaProjectionEnabled ?? true);
  const [agSmart, setAgSmart] = useState<AntigravitySmartRefreshSettings>(
    settings.antigravitySmartRefresh ?? DefaultAntigravitySmartRefreshSettings,
  );

  const wasOpenRef = useRef(false);
  useEffect(() => {
    const justOpened = open && !wasOpenRef.current;
    wasOpenRef.current = open;
    if (!justOpened) return;
    setTab("global");
    setSelectedPlatform(initialPlatform === "all" ? "antigravity" : initialPlatform);
    setStrategy({
      ...DefaultQuotaRefreshStrategySettings,
      ...(settings.quotaRefreshStrategy ?? {}),
      platformAutoRefresh: {
        ...(DefaultQuotaRefreshStrategySettings.platformAutoRefresh ?? {}),
        ...(settings.quotaRefreshStrategy?.platformAutoRefresh ?? {}),
      },
    });
    setActiveInterval(settings.activeRefreshMinutes ?? 0);
    setAutoInterval(settings.autoRefreshMinutes);
    setCodexPlanFilter([...(settings.codexRefreshPlanFilter ?? [])]);
    setAgStrictCli(Boolean(settings.antigravityStrictCliMode));
    setLiveMaster(settings.liveQuotaProjectionEnabled ?? true);
    setAgSmart({
      ...DefaultAntigravitySmartRefreshSettings,
      ...(settings.antigravitySmartRefresh ?? {}),
    });
  }, [open, initialPlatform, settings]);

  const patchStrategy = (patch: Partial<QuotaRefreshStrategySettings>, markCustom = true) => {
    setStrategy((prev) => ({
      ...prev,
      ...patch,
      mode: markCustom ? "custom" : (patch.mode ?? prev.mode),
    }));
  };

  const togglePlatformAuto = (platform: AIPlatformId, enabled: boolean) => {
    setStrategy((prev) => ({
      ...prev,
      mode: "custom",
      platformAutoRefresh: {
        ...(DefaultQuotaRefreshStrategySettings.platformAutoRefresh ?? {}),
        ...(prev.platformAutoRefresh ?? {}),
        [platform]: enabled,
      },
    }));
  };

  const applyPresetMode = (mode: QuotaRefreshMode) => {
    if (mode === "custom") {
      setStrategy((prev) => ({ ...prev, mode: "custom" }));
      return;
    }
    const keepAux = {
      quietHoursEnabled: strategy.quietHoursEnabled,
      quietHoursStart: strategy.quietHoursStart,
      quietHoursEnd: strategy.quietHoursEnd,
      localCalcDebugLog: strategy.localCalcDebugLog,
      platformAutoRefresh: {
        ...(DefaultQuotaRefreshStrategySettings.platformAutoRefresh ?? {}),
        ...(strategy.platformAutoRefresh ?? {}),
      },
    };
    if (mode === "hybrid") {
      setActiveInterval(0);
      setAutoInterval(30);
      setLiveMaster(true);
      setAgSmart((prev) => ({
        ...prev,
        enabled: true,
        profile: "balanced",
        minCooldownSeconds: 90,
        maxHourlyRefreshes: 20,
      }));
      setStrategy({ ...DefaultQuotaRefreshStrategySettings, ...keepAux, mode: "hybrid" });
      return;
    }
    if (mode === "local_first") {
      setActiveInterval(0);
      setAutoInterval(0);
      setLiveMaster(true);
      setAgSmart((prev) => ({ ...prev, enabled: false }));
      setStrategy({
        ...DefaultQuotaRefreshStrategySettings,
        ...keepAux,
        mode: "local_first",
        foregroundRefreshEnabled: false,
        resetDueAutoVerify: true,
        localProjectAntigravity: true,
        localProjectCodex: true,
        localPollSeconds: 10,
        codexSmartRefreshEnabled: false,
      });
      return;
    }
    if (mode === "remote_first") {
      setActiveInterval(15);
      setAutoInterval(30);
      setLiveMaster(true);
      setAgSmart((prev) => ({
        ...prev,
        enabled: true,
        profile: "sensitive",
        minCooldownSeconds: 60,
        maxHourlyRefreshes: 24,
        pro5hDropPct: 6,
        proWeeklyDropPct: 2,
      }));
      setStrategy({
        ...DefaultQuotaRefreshStrategySettings,
        ...keepAux,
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
      });
      return;
    }
    // manual_only
    setActiveInterval(0);
    setAutoInterval(0);
    setLiveMaster(false);
    setAgSmart((prev) => ({ ...prev, enabled: false }));
    setStrategy({
      ...DefaultQuotaRefreshStrategySettings,
      ...keepAux,
      mode: "manual_only",
      foregroundRefreshEnabled: false,
      resetDueAutoVerify: false,
      localProjectAntigravity: false,
      localProjectCodex: false,
      lowQuotaPreGuardVerify: false,
      codexSmartRefreshEnabled: false,
    });
  };

  const handleRecompute = async () => {
    setRecomputing(true);
    try {
      await onRecomputeLiveQuota();
    } finally {
      setRecomputing(false);
    }
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      await onSave({
        activeRefreshMinutes: activeInterval,
        autoRefreshMinutes: autoInterval,
        codexRefreshPlanFilter: codexPlanFilter,
        antigravityStrictCliMode: agStrictCli,
        liveQuotaProjectionEnabled: liveMaster,
        antigravitySmartRefresh: agSmart,
        quotaRefreshStrategy: {
          ...strategy,
          quietHoursStart: strategy.quietHoursStart.trim() || "00:00",
          quietHoursEnd: strategy.quietHoursEnd.trim() || "07:00",
        },
      });
      onClose();
    } finally {
      setSaving(false);
    }
  };

  const activeModeInfo = ModeMeta.find((m) => m.id === strategy.mode) ?? ModeMeta[0]!;
  const enabledPlatCount = AllPlatformRefreshProfiles.filter((p) =>
    isPlatformAutoEnabled(strategy, p.id),
  ).length;

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title="额度刷新与本地计算策略"
      subtitle={activeModeInfo.hint}
      size="lg"
      fixedHeight="660px"
      bodyClassName="!pt-2.5 !pb-3.5"
      headerExtra={
        <div
          role="radiogroup"
          aria-label="刷新与推算综合策略模式"
          className="inline-flex items-center gap-0.5 rounded-full p-0.5"
          style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
        >
          {ModeMeta.map((m) => (
            <button
              key={m.id}
              type="button"
              role="radio"
              title={m.hint}
              aria-checked={strategy.mode === m.id}
              data-testid={`qrs-mode-${m.id}`}
              onClick={() => applyPresetMode(m.id)}
              className="mote-focus-ring h-6 rounded-full px-2 text-[11px] font-medium cursor-pointer transition-colors"
              style={{
                backgroundColor: strategy.mode === m.id ? "var(--mote-accent-soft)" : "transparent",
                color: strategy.mode === m.id ? "var(--mote-accent)" : "var(--mote-text-secondary)",
              }}
            >
              {m.shortLabel}
            </button>
          ))}
        </div>
      }
      footer={
        <div className="flex w-full items-center justify-between gap-2">
          <div
            className="flex flex-wrap items-center gap-1.5 text-[11px]"
            style={{ color: "var(--mote-text-tertiary)" }}
          >
            <MoteBadge tone="accent">{QuotaRefreshModeBadges[strategy.mode]}模式</MoteBadge>
            <span>自动刷新：{enabledPlatCount}/7 平台</span>
            <span>·</span>
            <span>调试日志：{strategy.localCalcDebugLog ? "已开启" : "已关闭"}</span>
          </div>
          <div className="flex items-center gap-2">
            <MoteButton variant="secondary" onClick={onClose}>
              取消
            </MoteButton>
            <MoteButton
              variant="primary"
              data-testid="qrs-save-btn"
              disabled={saving}
              onClick={() => void handleSave()}
            >
              {saving ? "保存中..." : "保存策略配置"}
            </MoteButton>
          </div>
        </div>
      }
    >
      <div className="flex flex-col gap-2.5" data-testid="quota-refresh-strategy-dialog">
        <MoteSegmentedTabs
          variant="subtle"
          value={tab}
          onChange={setTab}
          className="self-start"
          items={[
            { id: "global", label: "全局调度", icon: <Cloud size={13} /> },
            { id: "platforms", label: "分平台配置", icon: <Layers size={13} /> },
            { id: "local", label: "本地计算与日志", icon: <Calculator size={13} /> },
          ]}
        />

        {tab === "global" && (
          <GlobalRemoteSection
            strategy={strategy}
            activeInterval={activeInterval}
            autoInterval={autoInterval}
            onPatchStrategy={patchStrategy}
            onTogglePlatformAuto={togglePlatformAuto}
            onInspectPlatform={(p) => {
              setSelectedPlatform(p);
              setTab("platforms");
            }}
            onChangeActiveInterval={(v) => {
              setActiveInterval(v);
              patchStrategy({});
            }}
            onChangeAutoInterval={(v) => {
              setAutoInterval(v);
              patchStrategy({});
            }}
          />
        )}

        {tab === "platforms" && (
          <PlatformSpecificSection
            selectedPlatform={selectedPlatform}
            onSelectPlatform={setSelectedPlatform}
            strategy={strategy}
            liveMaster={liveMaster}
            agSmart={agSmart}
            agStrictCli={agStrictCli}
            codexPlanFilter={codexPlanFilter}
            onTogglePlatformAuto={togglePlatformAuto}
            onPatchStrategy={patchStrategy}
            onChangeAgSmart={(next) => {
              setAgSmart(next);
              patchStrategy({});
            }}
            onChangeAgStrictCli={setAgStrictCli}
            onToggleCodexPlan={(plan) =>
              setCodexPlanFilter((prev) =>
                prev.includes(plan) ? prev.filter((p) => p !== plan) : [...prev, plan],
              )
            }
          />
        )}

        {tab === "local" && (
          <LocalCalcStrategySection
            strategy={strategy}
            liveMaster={liveMaster}
            pricingMode={agSmart.pricingMode === "promo" ? "promo" : "standard"}
            recomputing={recomputing}
            liveQuotaLogPath={liveQuotaLogPath}
            onChangeLiveMaster={(v) => {
              setLiveMaster(v);
              patchStrategy({});
            }}
            onChangePricingMode={(v) => setAgSmart((prev) => ({ ...prev, pricingMode: v }))}
            onPatchStrategy={patchStrategy}
            onRecompute={() => void handleRecompute()}
            onOpenPath={onOpenPath}
            onCopyText={onCopyText}
          />
        )}
      </div>
    </MoteDialogFrame>
  );
};
