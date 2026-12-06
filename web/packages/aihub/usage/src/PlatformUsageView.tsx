import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  BarChart3,
  Info,
  Minus,
  RefreshCw,
  Square,
  X,
} from "lucide-react";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { MoteBadge, MoteIconButton, showMoteToast } from "@mote/core-design-system";
import type { AIPlatformId } from "@mote/aihub-core";
import { PlatformMetaMap } from "@mote/aihub-core";
import type {
  AGPricingState,
  AGUsageDashboardResult,
  AGUsageDatePreset,
  AGUsageEvent,
  AGUsageEventsPage,
  AGUsageModalTab,
  AntigravitySmartRefreshSettings,
  PlatformUsageCapabilities,
  PlatformUsageDashboardResult,
} from "@mote/aihub-core";
import { UsageOverviewTab } from "./UsageOverviewTab";
import { UsageEventsTab } from "./UsageEventsTab";
import { UsageQuotaPricingTab } from "./UsageQuotaPricingTab";
import { KiroCreditsLedgerTab } from "./KiroCreditsLedgerTab";
import { UsageThemeStyle } from "./UsageSurfaceTokens";

const DragRegionStyle = { WebkitAppRegion: "drag" } as React.CSSProperties;
const NoDragStyle = { WebkitAppRegion: "no-drag" } as React.CSSProperties;

export interface PlatformUsageViewProps {
  readonly platform: AIPlatformId;
  readonly env: AppEnvironment;
  readonly initialAccountKey: string;
  readonly initialTab: AGUsageModalTab;
  readonly targetVersion?: number;
  readonly smartRefreshSettings: AntigravitySmartRefreshSettings;
  readonly privacyMode: boolean;
  readonly standaloneWindow?: boolean;
  readonly onClose: () => void;
  readonly onMinimize?: () => void;
  readonly onMaximize?: () => void;
  readonly onUpdateSmartRefresh: (next: AntigravitySmartRefreshSettings) => Promise<void>;
  readonly onOpenSettings: () => void;
  readonly onAfterManualScan?: (platform: AIPlatformId) => void;
}

const DEFAULT_CAPABILITIES: Readonly<Record<AIPlatformId, PlatformUsageCapabilities>> = {
  antigravity: {
    platform: "antigravity",
    mode: "token_full",
    sourceKind: "local",
    sourceLabel: "本地会话库",
    hasCacheMetrics: true,
    hasLatencyMetrics: true,
    hasErrorEvents: true,
    hasBucketPrediction: true,
    hasPricingTable: true,
    hasSmartRefresh: true,
    canManualSync: true,
    dataSourceHint: "读取 Antigravity 本地会话存储，零额外网络请求",
  },
  codex: {
    platform: "codex",
    mode: "token_full",
    sourceKind: "local",
    sourceLabel: "本地日志",
    hasCacheMetrics: true,
    hasLatencyMetrics: false,
    hasErrorEvents: true,
    hasBucketPrediction: true,
    hasPricingTable: true,
    hasSmartRefresh: false,
    canManualSync: true,
    dataSourceHint: "读取本机 Codex 会话日志（含 WSL 目录），零额外网络请求",
  },
  trae: {
    platform: "trae",
    mode: "token_session",
    sourceKind: "cloud",
    sourceLabel: "云端明细",
    hasCacheMetrics: true,
    hasLatencyMetrics: false,
    hasErrorEvents: false,
    hasBucketPrediction: true,
    hasPricingTable: true,
    hasSmartRefresh: false,
    canManualSync: true,
    dataSourceHint: "仅在刷新配额或手动点击同步时拉取 Trae 云端账单明细并本地归档",
  },
  qoder: {
    platform: "qoder",
    mode: "token_full",
    sourceKind: "local",
    sourceLabel: "本地数据库",
    hasCacheMetrics: true,
    hasLatencyMetrics: false,
    hasErrorEvents: false,
    hasBucketPrediction: true,
    hasPricingTable: true,
    hasSmartRefresh: false,
    canManualSync: true,
    dataSourceHint: "只读解析 Qoder / QoderCN 本地数据库与会话 JSONL，按渠道隔离归属",
  },
  cursor: {
    platform: "cursor",
    mode: "token_session",
    sourceKind: "cloud",
    sourceLabel: "云端账单",
    hasCacheMetrics: true,
    hasLatencyMetrics: false,
    hasErrorEvents: false,
    hasBucketPrediction: true,
    hasPricingTable: true,
    hasSmartRefresh: false,
    canManualSync: true,
    dataSourceHint: "仅在刷新配额或手动同步时调用 Cursor 官方账单接口（含 3 级降级与冷却）",
  },
  workbuddy: {
    platform: "workbuddy",
    mode: "token_conditional",
    sourceKind: "local",
    sourceLabel: "本地日志",
    hasCacheMetrics: true,
    hasLatencyMetrics: true,
    hasErrorEvents: true,
    hasBucketPrediction: true,
    hasPricingTable: true,
    hasSmartRefresh: false,
    canManualSync: true,
    dataSourceHint: "扫描 ~/.workbuddy/projects 会话 JSONL 与本地 429 限流日志",
  },
  kiro: {
    platform: "kiro",
    mode: "credits_snapshot",
    sourceKind: "cloud",
    sourceLabel: "Credits 快照",
    hasCacheMetrics: false,
    hasLatencyMetrics: false,
    hasErrorEvents: false,
    hasBucketPrediction: false,
    hasPricingTable: false,
    hasSmartRefresh: false,
    canManualSync: true,
    dataSourceHint: "基于 Get-Usage-Limits 刷新快照累计 Prompt Credits 扣减账本",
    limitationNotice:
      "Kiro 官方接口与 IDE 本地存储均未暴露单次请求的真实 Token 与缓存命中率；此处仅记录每次刷新观测到的真实 Prompt Credits 扣减快照，绝不虚构 Token 数据。",
  },
};

const ALL_TABS: readonly {
  readonly id: AGUsageModalTab;
  readonly label: string;
}[] = [
  { id: "overview", label: "概览" },
  { id: "requests", label: "请求事件" },
  { id: "errors", label: "错误事件" },
  { id: "quota", label: "额度与价格" },
];

function periodPresetLabelFor(platform: AIPlatformId): string {
  if (platform === "antigravity" || platform === "codex") return "本轮周限额内用量";
  if (platform === "cursor") return "本轮月额周期用量";
  return "当前配额周期用量";
}

function resolveSafeTab(platform: AIPlatformId, desired: AGUsageModalTab): AGUsageModalTab {
  if (platform === "kiro") return "overview";
  const defCap = DEFAULT_CAPABILITIES[platform];
  if (desired === "errors" && !defCap.hasErrorEvents) return "overview";
  return desired;
}

export const PlatformUsageView: React.FC<PlatformUsageViewProps> = ({
  platform,
  env,
  initialAccountKey,
  initialTab,
  targetVersion = 0,
  smartRefreshSettings,
  privacyMode,
  standaloneWindow = false,
  onClose,
  onMinimize,
  onMaximize,
  onUpdateSmartRefresh,
  onOpenSettings,
  onAfterManualScan,
}) => {
  const isAG = platform === "antigravity";
  const isKiro = platform === "kiro";
  const prefix = isAG ? "ag" : "platform";
  const platformLabel = PlatformMetaMap[platform]?.label ?? platform;

  const dashSeqRef = useRef(0);
  const evSeqRef = useRef(0);
  const scrollBodyRef = useRef<HTMLDivElement | null>(null);

  const [tab, setTab] = useState<AGUsageModalTab>(() => resolveSafeTab(platform, initialTab));
  const [preset, setPreset] = useState<AGUsageDatePreset>("weeklyQuota");
  const [accountKey, setAccountKey] = useState(initialAccountKey || "all");
  const [modelFilter, setModelFilter] = useState("");
  const [query, setQuery] = useState("");
  const [eventModel, setEventModel] = useState("all");
  const [eventModelGroup, setEventModelGroup] = useState("");
  const [eventStatus, setEventStatus] = useState("all");

  const [dashboard, setDashboard] = useState<PlatformUsageDashboardResult | null>(null);
  const [dashLoading, setDashLoading] = useState(false);
  const [eventsPage, setEventsPage] = useState<AGUsageEventsPage | null>(null);
  const [eventsItems, setEventsItems] = useState<readonly AGUsageEvent[]>([]);
  const [eventsLoading, setEventsLoading] = useState(false);
  const [pricing, setPricing] = useState<AGPricingState | null>(null);
  const [refreshingPricing, setRefreshingPricing] = useState(false);
  const [scanning, setScanning] = useState(false);
  const [optimisticCurrency, setOptimisticCurrency] = useState<string | null>(null);
  const [optimisticPricingMode, setOptimisticPricingMode] = useState<"standard" | "promo" | null>(null);
  const [isScrolled, setIsScrolled] = useState(false);

  const capabilities = dashboard?.capabilities ?? DEFAULT_CAPABILITIES[platform];
  const visibleTabs = useMemo(() => {
    if (isKiro || capabilities.mode === "credits_snapshot") {
      return [];
    }
    return ALL_TABS.filter((t) => {
      if (t.id === "errors") return capabilities.hasErrorEvents;
      if (t.id === "quota") return capabilities.hasBucketPrediction || capabilities.hasPricingTable;
      return true;
    });
  }, [isKiro, capabilities]);

  const propCurrency = smartRefreshSettings.displayCurrency || "USD";
  const propPricingMode = smartRefreshSettings.pricingMode || "standard";
  const currency = optimisticCurrency ?? propCurrency;
  const pricingMode = optimisticPricingMode ?? propPricingMode;

  useEffect(() => {
    setOptimisticCurrency(null);
  }, [propCurrency, targetVersion]);

  useEffect(() => {
    setOptimisticPricingMode(null);
  }, [propPricingMode, targetVersion]);

  useEffect(() => {
    setTab(resolveSafeTab(platform, initialTab));
    setPreset("weeklyQuota");
    setAccountKey(initialAccountKey || "all");
    setModelFilter("");
    setEventModel("all");
    setEventModelGroup("");
    setEventStatus("all");
    setQuery("");
    setDashboard(null);
    setEventsPage(null);
    setEventsItems([]);
    setPricing(null);
  }, [platform, initialAccountKey, initialTab, targetVersion]);

  useEffect(() => {
    if (scrollBodyRef.current) {
      scrollBodyRef.current.scrollTop = 0;
    }
    setIsScrolled(false);
  }, [platform, tab]);

  const loadDashboard = useCallback(
    async (forceScan = false) => {
      const seq = ++dashSeqRef.current;
      setDashLoading(true);
      try {
        if (isAG) {
          const res = (await env.backend.call("aihub.antigravityUsageDashboard", {
            preset,
            accountEmail: accountKey || "all",
            modelFilter,
            forceScan,
          })) as unknown as AGUsageDashboardResult;
          if (seq === dashSeqRef.current && res) {
            setDashboard({
              ...res,
              platform: "antigravity",
              capabilities: DEFAULT_CAPABILITIES.antigravity,
            });
          }
        } else {
          const res = (await env.backend.call("aihub.platformUsageDashboard", {
            platform,
            preset,
            accountEmail: accountKey || "all",
            accountKey: accountKey || "all",
            modelFilter,
            forceScan,
          })) as unknown as PlatformUsageDashboardResult;
          if (seq === dashSeqRef.current && res) {
            setDashboard({
              ...res,
              platform: res.platform || platform,
              capabilities: res.capabilities ?? DEFAULT_CAPABILITIES[platform],
            });
          }
        }
      } catch {
        // ignore transient error
      } finally {
        if (seq === dashSeqRef.current) setDashLoading(false);
      }
    },
    [env, isAG, platform, preset, accountKey, modelFilter],
  );

  const loadEvents = useCallback(
    async (opts: { errorsOnly: boolean; offset: number; append: boolean; forceScan?: boolean }) => {
      if (isKiro) return;
      const seq = ++evSeqRef.current;
      setEventsLoading(true);
      try {
        const res = isAG
          ? ((await env.backend.call("aihub.antigravityUsageEvents", {
              errorsOnly: opts.errorsOnly,
              query,
              accountEmail: accountKey || "all",
              model: eventModel,
              modelGroup: eventModelGroup,
              status: opts.errorsOnly ? "all" : eventStatus,
              offset: opts.offset,
              limit: 50,
              forceScan: Boolean(opts.forceScan),
            })) as unknown as AGUsageEventsPage)
          : ((await env.backend.call("aihub.platformUsageEvents", {
              platform,
              errorsOnly: opts.errorsOnly,
              query,
              accountEmail: accountKey || "all",
              accountKey: accountKey || "all",
              model: eventModel,
              modelGroup: eventModelGroup,
              status: opts.errorsOnly ? "all" : eventStatus,
              offset: opts.offset,
              limit: 50,
              forceScan: Boolean(opts.forceScan),
            })) as unknown as AGUsageEventsPage);
        if (seq === evSeqRef.current && res) {
          setEventsPage(res);
          setEventsItems((prev) =>
            opts.append ? [...prev, ...(res.items ?? [])] : (res.items ?? []),
          );
        }
      } catch {
        // ignore
      } finally {
        if (seq === evSeqRef.current) setEventsLoading(false);
      }
    },
    [env, isAG, isKiro, platform, query, accountKey, eventModel, eventModelGroup, eventStatus],
  );

  const loadPricing = useCallback(async () => {
    if (isKiro) return;
    try {
      const res = isAG
        ? ((await env.backend.call("aihub.antigravityUsagePricing", {})) as unknown as AGPricingState)
        : ((await env.backend.call("aihub.platformUsagePricing", { platform })) as unknown as AGPricingState);
      if (res) setPricing(res);
    } catch {
      // ignore
    }
  }, [env, isAG, isKiro, platform]);

  useEffect(() => {
    if (tab === "overview" || tab === "quota" || isKiro) {
      void loadDashboard(false);
    }
    if (tab === "quota" && !isKiro) {
      void loadPricing();
    }
  }, [tab, isKiro, loadDashboard, loadPricing, propCurrency, propPricingMode, targetVersion]);

  useEffect(() => {
    if (isKiro || (tab !== "requests" && tab !== "errors")) return;
    void loadEvents({ errorsOnly: tab === "errors", offset: 0, append: false });
  }, [isKiro, tab, loadEvents, propCurrency, propPricingMode, targetVersion]);

  const handleManualScan = async () => {
    setScanning(true);
    try {
      if (isAG) {
        await env.backend.call("aihub.triggerAntigravityUsageScan", {});
      } else {
        await env.backend.call("aihub.triggerPlatformUsageScan", { platform });
      }
      if (tab === "overview" || tab === "quota" || isKiro) {
        await loadDashboard(true);
      } else {
        await loadEvents({
          errorsOnly: tab === "errors",
          offset: 0,
          append: false,
          forceScan: true,
        });
      }
      onAfterManualScan?.(platform);
    } finally {
      setScanning(false);
    }
  };

  const handleToggleCurrency = async () => {
    const nextCurrency = currency === "USD" ? "CNY" : "USD";
    setOptimisticCurrency(nextCurrency);
    try {
      await onUpdateSmartRefresh({ ...smartRefreshSettings, displayCurrency: nextCurrency });
      if (tab === "overview" || tab === "quota") {
        await loadDashboard(false);
      } else {
        await loadEvents({ errorsOnly: tab === "errors", offset: 0, append: false });
      }
      if (tab === "quota") {
        await loadPricing();
      }
    } catch {
      setOptimisticCurrency(null);
    }
  };

  const handleChangePricingMode = async (mode: "standard" | "promo") => {
    setOptimisticPricingMode(mode);
    try {
      await onUpdateSmartRefresh({ ...smartRefreshSettings, pricingMode: mode });
      if (tab === "overview" || tab === "quota") {
        await loadDashboard(false);
      } else {
        await loadEvents({ errorsOnly: tab === "errors", offset: 0, append: false });
      }
      if (tab === "quota") {
        await loadPricing();
      }
    } catch {
      setOptimisticPricingMode(null);
    }
  };

  const handleRefreshPricing = async () => {
    setRefreshingPricing(true);
    try {
      const res = isAG
        ? ((await env.backend.call("aihub.refreshAntigravityUsagePricing", {})) as unknown as AGPricingState)
        : ((await env.backend.call("aihub.refreshPlatformUsagePricing", { platform })) as unknown as AGPricingState);
      if (res) setPricing(res);
      showMoteToast("已同步最新模型参考价与汇率");
    } catch (e) {
      showMoteToast(`同步失败，已保持内置基准：${e instanceof Error ? e.message : String(e)}`);
    } finally {
      setRefreshingPricing(false);
    }
  };

  const scanTitle =
    capabilities.sourceKind === "cloud"
      ? `拉取 ${platformLabel} 云端用量明细并刷新统计（带冷却保护）`
      : `重新扫描本机 ${platformLabel} 会话日志并刷新统计`;

  const showNoticeBanner = !isAG && !isKiro && (capabilities.limitationNotice || dashboard?.syncHint);

  return (
    <div
      data-testid={isAG ? "ag-usage-modal" : "platform-usage-modal"}
      className="flex h-full w-full flex-col overflow-hidden"
      style={{
        ...UsageThemeStyle,
        backgroundColor: "var(--usage-canvas)",
        color: "var(--mote-text-primary)",
        border: standaloneWindow ? "1px solid var(--mote-border)" : undefined,
      }}
    >
      <header
        onDoubleClick={
          standaloneWindow && onMaximize
            ? (e) => {
                if (e.target === e.currentTarget) {
                  onMaximize();
                }
              }
            : undefined
        }
        className="grid shrink-0 grid-cols-[1fr_auto_1fr] items-center gap-3 px-6 pt-3.5 pb-3 select-none transition-[border-color] duration-150"
        style={{
          ...(standaloneWindow ? DragRegionStyle : undefined),
          backgroundColor: "var(--usage-canvas)",
          borderBottom: isScrolled
            ? "1px solid var(--usage-card-border)"
            : "1px solid transparent",
        }}
      >
        <div className="flex min-w-0 items-center gap-2">
          <BarChart3 size={16} className="shrink-0" style={{ color: "var(--usage-primary)" }} />
          <h2
            className="truncate text-[15px] font-semibold tracking-[-0.02em]"
            style={{ color: "var(--mote-text-primary)" }}
          >
            {platformLabel} 用量统计
          </h2>
          {!isAG && (
            <MoteBadge tone={capabilities.sourceKind === "cloud" ? "accent" : "neutral"}>
              {capabilities.sourceLabel}
            </MoteBadge>
          )}
        </div>

        <div className="flex justify-center">
          {visibleTabs.length > 0 && (
            <div
              role="tablist"
              aria-label="统计视图切换"
              style={{
                ...(standaloneWindow ? NoDragStyle : undefined),
                backgroundColor: "var(--usage-pill-track)",
                border: "1px solid var(--usage-card-border)",
              }}
              className="inline-flex items-center gap-0.5 rounded-full p-[3px]"
            >
              {visibleTabs.map((t) => {
                const active = tab === t.id;
                return (
                  <button
                    key={t.id}
                    type="button"
                    role="tab"
                    aria-selected={active}
                    data-testid={`${prefix}-usage-tab-${t.id}`}
                    onClick={() => setTab(t.id)}
                    className="mote-focus-ring inline-flex h-[28px] items-center justify-center rounded-full px-3.5 text-[13px] whitespace-nowrap cursor-pointer transition-colors"
                    style={{
                      fontWeight: active ? 500 : 400,
                      backgroundColor: active ? "var(--usage-pill-active)" : "transparent",
                      color: active ? "var(--mote-text-primary)" : "var(--mote-text-secondary)",
                      boxShadow: active ? "var(--mote-shadow-pill)" : "none",
                    }}
                  >
                    {t.label}
                  </button>
                );
              })}
            </div>
          )}
        </div>

        <div className="flex items-center justify-end gap-1.5" style={standaloneWindow ? NoDragStyle : undefined}>
          {!isKiro && (
            <button
              type="button"
              data-testid={`${prefix}-usage-toggle-currency`}
              title="切换参考费用显示币种 (USD / CNY)"
              onClick={() => void handleToggleCurrency()}
              className="mote-focus-ring inline-flex h-8 items-center rounded-full px-3 text-[12px] font-medium tabular-nums cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
              style={{
                backgroundColor: "var(--usage-card-bg)",
                color: "var(--mote-text-secondary)",
                border: "1px solid var(--usage-card-border)",
              }}
            >
              {currency === "USD" ? "USD $" : "CNY ¥"}
            </button>
          )}
          <MoteIconButton
            title={scanTitle}
            aria-label="刷新用量统计"
            data-testid={`${prefix}-usage-rescan`}
            disabled={scanning}
            onClick={() => void handleManualScan()}
            className="rounded-full"
          >
            <RefreshCw size={14} className={scanning ? "animate-spin" : ""} />
          </MoteIconButton>

          {standaloneWindow && (onMinimize || onMaximize) && (
            <span
              className="mx-0.5 h-4 w-px shrink-0"
              style={{ backgroundColor: "var(--usage-card-border)" }}
            />
          )}

          {standaloneWindow && onMinimize && (
            <button
              type="button"
              aria-label="最小化统计窗口"
              title="最小化"
              data-testid={`${prefix}-usage-minimize`}
              onClick={onMinimize}
              className="mote-focus-ring inline-flex h-8 w-8 items-center justify-center rounded-full cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
              style={{ color: "var(--mote-text-secondary)" }}
            >
              <Minus size={14} />
            </button>
          )}
          {standaloneWindow && onMaximize && (
            <button
              type="button"
              aria-label="最大化或还原统计窗口"
              title="最大化 / 还原"
              data-testid={`${prefix}-usage-maximize`}
              onClick={onMaximize}
              className="mote-focus-ring inline-flex h-8 w-8 items-center justify-center rounded-full cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
              style={{ color: "var(--mote-text-secondary)" }}
            >
              <Square size={12} />
            </button>
          )}

          <button
            type="button"
            aria-label="关闭统计窗口"
            title="关闭窗口 (Esc)"
            data-testid={`${prefix}-usage-close`}
            onClick={onClose}
            className={`mote-focus-ring inline-flex h-8 w-8 items-center justify-center rounded-full cursor-pointer transition-colors ${
              standaloneWindow
                ? "hover:bg-[var(--mote-danger-soft)] hover:text-[var(--mote-danger)]"
                : "hover:bg-[var(--mote-surface-subtle)]"
            }`}
            style={{ color: "var(--mote-text-secondary)" }}
          >
            <X size={16} />
          </button>
        </div>
      </header>

      <div
        ref={scrollBodyRef}
        onScroll={(e) => {
          const next = e.currentTarget.scrollTop > 4;
          setIsScrolled((prev) => (prev === next ? prev : next));
        }}
        className="min-h-0 flex-1 overflow-y-auto px-6 pt-2 pb-7"
      >
        <div
          className="mx-auto w-full"
          style={{
            maxWidth: tab === "requests" || tab === "errors" ? 1040 : 900,
          }}
        >
        {isKiro ? (
          <KiroCreditsLedgerTab
            dashboard={dashboard}
            loading={dashLoading}
            preset={preset}
            accountKey={accountKey}
            privacyMode={privacyMode}
            onChangePreset={setPreset}
            onChangeAccount={setAccountKey}
          />
        ) : (
          <div className="flex flex-col gap-4">
            {showNoticeBanner && (
              <div
                data-testid="platform-usage-notice"
                className="flex flex-wrap items-center justify-between gap-2 rounded-[12px] px-3.5 py-2.5 text-xs"
                style={{
                  backgroundColor: "var(--mote-surface-subtle)",
                  border: "1px solid var(--usage-card-border)",
                  color: "var(--mote-text-secondary)",
                }}
              >
                <span className="flex min-w-0 items-start gap-2">
                  <Info size={14} className="mt-0.5 shrink-0" style={{ color: "var(--usage-primary)" }} />
                  <span>{dashboard?.syncHint || capabilities.limitationNotice}</span>
                </span>
                {capabilities.sourceKind === "cloud" && (
                  <button
                    type="button"
                    disabled={scanning}
                    onClick={() => void handleManualScan()}
                    className="shrink-0 font-medium underline cursor-pointer disabled:opacity-50"
                    style={{ color: "var(--usage-primary)" }}
                  >
                    {scanning ? "同步中..." : "立即同步云端明细"}
                  </button>
                )}
              </div>
            )}

            {tab === "overview" && (
              <UsageOverviewTab
                dashboard={dashboard}
                loading={dashLoading}
                preset={preset}
                accountEmail={accountKey}
                modelFilter={modelFilter}
                privacyMode={privacyMode}
                platformLabel={platformLabel}
                periodPresetLabel={periodPresetLabelFor(platform)}
                hasErrorEvents={capabilities.hasErrorEvents}
                onChangePreset={setPreset}
                onChangeAccount={(email) => setAccountKey(email)}
                onToggleModelFilter={(mid) => setModelFilter((prev) => (prev === mid ? "" : mid))}
                onDrillDown={({ tab: nextTab, modelGroup }) => {
                  if (nextTab === "errors" && !capabilities.hasErrorEvents) return;
                  if (modelGroup) {
                    setEventModelGroup(modelGroup);
                    setEventModel("all");
                  }
                  setTab(nextTab);
                }}
              />
            )}

            {(tab === "requests" || tab === "errors") && (
              <UsageEventsTab
                errorsOnly={tab === "errors"}
                page={eventsPage}
                items={eventsItems}
                loading={eventsLoading}
                query={query}
                accountEmail={accountKey}
                model={eventModel}
                modelGroup={eventModelGroup}
                status={eventStatus}
                privacyMode={privacyMode}
                onChangeQuery={setQuery}
                onChangeAccount={setAccountKey}
                onChangeModel={(m) => {
                  setEventModel(m);
                  setEventModelGroup("");
                }}
                onClearModelGroup={() => setEventModelGroup("")}
                onChangeStatus={setEventStatus}
                onLoadMore={() =>
                  void loadEvents({
                    errorsOnly: tab === "errors",
                    offset: eventsItems.length,
                    append: true,
                  })
                }
                onResetFilters={() => {
                  setQuery("");
                  setEventModel("all");
                  setEventModelGroup("");
                  setEventStatus("all");
                  setAccountKey("all");
                }}
              />
            )}

            {tab === "quota" && (
              <UsageQuotaPricingTab
                buckets={dashboard?.bucketEstimates ?? []}
                smartRefresh={capabilities.hasSmartRefresh ? (dashboard?.smartRefresh ?? null) : null}
                pricing={pricing}
                refreshingPricing={refreshingPricing}
                currency={currency}
                fxRate={
                  dashboard?.currency === currency
                    ? dashboard.fxRate
                    : (pricing?.fxRates?.[currency] ?? dashboard?.fxRate ?? 1)
                }
                pricingMode={pricingMode}
                privacyMode={privacyMode}
                showPromoToggle={isAG}
                sectionTitle={
                  isAG || platform === "codex"
                    ? "预测周额度与 5 小时窗口校准"
                    : "当前配额周期与额度校准"
                }
                onRefreshPricing={() => void handleRefreshPricing()}
                onChangePricingMode={(m) => void handleChangePricingMode(m)}
                onOpenSettings={onOpenSettings}
              />
            )}
          </div>
        )}
        </div>
      </div>
    </div>
  );
};
