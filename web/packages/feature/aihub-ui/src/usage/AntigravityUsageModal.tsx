import React, { useCallback, useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import {
  AlertOctagon,
  BarChart3,
  Coins,
  ListTree,
  RefreshCw,
  X,
} from "lucide-react";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { MoteIconButton, showMoteToast } from "@mote/core-design-system";
import type {
  AGPricingState,
  AGUsageDashboardResult,
  AGUsageDatePreset,
  AGUsageEvent,
  AGUsageEventsPage,
  AGUsageModalTab,
  AntigravitySmartRefreshSettings,
} from "./types";
import { UsageOverviewTab } from "./UsageOverviewTab";
import { UsageEventsTab } from "./UsageEventsTab";
import { UsageQuotaPricingTab } from "./UsageQuotaPricingTab";

export interface AntigravityUsageModalProps {
  readonly open: boolean;
  readonly env: AppEnvironment;
  readonly initialAccountEmail: string;
  readonly initialTab: AGUsageModalTab;
  readonly smartRefreshSettings: AntigravitySmartRefreshSettings;
  readonly privacyMode: boolean;
  readonly onClose: () => void;
  readonly onUpdateSmartRefresh: (next: AntigravitySmartRefreshSettings) => Promise<void>;
  readonly onOpenSettings: () => void;
  readonly onAfterManualScan: () => void;
}

const ModalTabs: readonly {
  readonly id: AGUsageModalTab;
  readonly label: string;
  readonly icon: React.ReactNode;
}[] = [
  { id: "overview", label: "概览", icon: <BarChart3 size={13} /> },
  { id: "requests", label: "请求事件", icon: <ListTree size={13} /> },
  { id: "errors", label: "错误事件", icon: <AlertOctagon size={13} /> },
  { id: "quota", label: "额度与价格", icon: <Coins size={13} /> },
];

export const AntigravityUsageModal: React.FC<AntigravityUsageModalProps> = ({
  open,
  env,
  initialAccountEmail,
  initialTab,
  smartRefreshSettings,
  privacyMode,
  onClose,
  onUpdateSmartRefresh,
  onOpenSettings,
  onAfterManualScan,
}) => {
  const layerRef = useRef<HTMLDivElement | null>(null);
  const openedAtRef = useRef(0);
  const dashSeqRef = useRef(0);
  const evSeqRef = useRef(0);

  const [tab, setTab] = useState<AGUsageModalTab>(initialTab);
  const [preset, setPreset] = useState<AGUsageDatePreset>("weeklyQuota");
  const [accountEmail, setAccountEmail] = useState(initialAccountEmail || "all");
  const [modelFilter, setModelFilter] = useState("");
  const [query, setQuery] = useState("");
  const [eventModel, setEventModel] = useState("all");
  const [eventModelGroup, setEventModelGroup] = useState("");
  const [eventStatus, setEventStatus] = useState("all");

  const [dashboard, setDashboard] = useState<AGUsageDashboardResult | null>(null);
  const [dashLoading, setDashLoading] = useState(false);
  const [eventsPage, setEventsPage] = useState<AGUsageEventsPage | null>(null);
  const [eventsItems, setEventsItems] = useState<readonly AGUsageEvent[]>([]);
  const [eventsLoading, setEventsLoading] = useState(false);
  const [pricing, setPricing] = useState<AGPricingState | null>(null);
  const [refreshingPricing, setRefreshingPricing] = useState(false);
  const [scanning, setScanning] = useState(false);
  const [optimisticCurrency, setOptimisticCurrency] = useState<string | null>(null);
  const [optimisticPricingMode, setOptimisticPricingMode] = useState<"standard" | "promo" | null>(null);

  const propCurrency = smartRefreshSettings.displayCurrency || "USD";
  const propPricingMode = smartRefreshSettings.pricingMode || "standard";
  const currency = optimisticCurrency ?? propCurrency;
  const pricingMode = optimisticPricingMode ?? propPricingMode;

  useEffect(() => {
    setOptimisticCurrency(null);
  }, [propCurrency, open]);

  useEffect(() => {
    setOptimisticPricingMode(null);
  }, [propPricingMode, open]);

  useEffect(() => {
    if (!open) return;
    openedAtRef.current = Date.now();
    setTab(initialTab);
    setAccountEmail(initialAccountEmail || "all");
    setModelFilter("");
    setEventModel("all");
    setEventModelGroup("");
    setEventStatus("all");
    setQuery("");
  }, [open, initialAccountEmail, initialTab]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        onClose();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  const loadDashboard = useCallback(
    async (forceScan = false) => {
      const seq = ++dashSeqRef.current;
      setDashLoading(true);
      try {
        const res = (await env.backend.call("aihub.antigravityUsageDashboard", {
          preset,
          accountEmail: accountEmail || "all",
          modelFilter,
          forceScan,
        })) as unknown as AGUsageDashboardResult;
        if (seq === dashSeqRef.current && res) {
          setDashboard(res);
        }
      } catch {
        // ignore transient error
      } finally {
        if (seq === dashSeqRef.current) setDashLoading(false);
      }
    },
    [env, preset, accountEmail, modelFilter],
  );

  const loadEvents = useCallback(
    async (opts: { errorsOnly: boolean; offset: number; append: boolean; forceScan?: boolean }) => {
      const seq = ++evSeqRef.current;
      setEventsLoading(true);
      try {
        const res = (await env.backend.call("aihub.antigravityUsageEvents", {
          errorsOnly: opts.errorsOnly,
          query,
          accountEmail: accountEmail || "all",
          model: eventModel,
          modelGroup: eventModelGroup,
          status: opts.errorsOnly ? "all" : eventStatus,
          offset: opts.offset,
          limit: 50,
          forceScan: Boolean(opts.forceScan),
        })) as unknown as AGUsageEventsPage;
        if (seq === evSeqRef.current && res) {
          setEventsPage(res);
          setEventsItems((prev) => (opts.append ? [...prev, ...(res.items ?? [])] : (res.items ?? [])));
        }
      } catch {
        // ignore
      } finally {
        if (seq === evSeqRef.current) setEventsLoading(false);
      }
    },
    [env, query, accountEmail, eventModel, eventModelGroup, eventStatus],
  );

  const loadPricing = useCallback(async () => {
    try {
      const res = (await env.backend.call("aihub.antigravityUsagePricing", {})) as unknown as AGPricingState;
      if (res) setPricing(res);
    } catch {
      // ignore
    }
  }, [env]);

  useEffect(() => {
    if (!open) return;
    if (tab === "overview" || tab === "quota") {
      void loadDashboard(false);
    }
    if (tab === "quota") {
      void loadPricing();
    }
  }, [open, tab, loadDashboard, loadPricing, propCurrency, propPricingMode]);

  useEffect(() => {
    if (!open || (tab !== "requests" && tab !== "errors")) return;
    void loadEvents({ errorsOnly: tab === "errors", offset: 0, append: false });
  }, [open, tab, loadEvents, propCurrency, propPricingMode]);

  const handleManualScan = async () => {
    setScanning(true);
    try {
      await env.backend.call("aihub.triggerAntigravityUsageScan", {});
      if (tab === "overview" || tab === "quota") {
        await loadDashboard(true);
      } else {
        await loadEvents({ errorsOnly: tab === "errors", offset: 0, append: false, forceScan: true });
      }
      onAfterManualScan();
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
      const res = (await env.backend.call("aihub.refreshAntigravityUsagePricing", {})) as unknown as AGPricingState;
      if (res) setPricing(res);
      showMoteToast("已同步最新模型参考价与汇率");
    } catch (e) {
      showMoteToast(`同步失败，已保持内置基准：${e instanceof Error ? e.message : String(e)}`);
    } finally {
      setRefreshingPricing(false);
    }
  };

  if (!open || typeof document === "undefined") return null;

  return createPortal(
    <div
      ref={layerRef}
      role="dialog"
      aria-modal="true"
      aria-label="Antigravity 用量与请求统计"
      data-testid="ag-usage-modal"
      className="mote-animate-fade fixed inset-0 z-[900] flex items-center justify-center p-3 sm:p-5"
      style={{ backgroundColor: "rgba(14, 18, 27, 0.54)" }}
      onMouseDown={(e) => {
        if (e.target !== layerRef.current) return;
        if (Date.now() - openedAtRef.current < 200) return;
        e.stopPropagation();
        onClose();
      }}
    >
      <div
        className="mote-animate-panel flex w-full flex-col overflow-hidden rounded-[16px]"
        style={{
          maxWidth: "min(1080px, 95vw)",
          height: "min(740px, 88vh)",
          backgroundColor: "var(--mote-app-bg)",
          border: "1px solid var(--mote-border-strong)",
          boxShadow: "var(--mote-shadow-float)",
        }}
        onMouseDown={(e) => e.stopPropagation()}
      >
        {/* 顶栏：标题 + 4 Tab 分段胶囊 + 币种切换/重扫/关闭 */}
        <div
          className="flex shrink-0 flex-wrap items-center justify-between gap-2 px-5 py-3"
          style={{ backgroundColor: "var(--mote-surface)", borderBottom: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-center gap-2">
            <span
              className="inline-flex h-7 w-7 items-center justify-center rounded-[8px]"
              style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
            >
              <BarChart3 size={15} />
            </span>
            <h2 className="text-[14px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              Antigravity 用量统计
            </h2>
          </div>

          <div
            role="tablist"
            aria-label="统计视图切换"
            className="inline-flex items-center gap-0.5 rounded-[10px] p-0.5"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          >
            {ModalTabs.map((t) => {
              const active = tab === t.id;
              return (
                <button
                  key={t.id}
                  type="button"
                  role="tab"
                  aria-selected={active}
                  data-testid={`ag-usage-tab-${t.id}`}
                  onClick={() => setTab(t.id)}
                  className="mote-focus-ring inline-flex h-7 items-center gap-1.5 rounded-[8px] px-3 text-xs font-medium cursor-pointer transition-colors"
                  style={{
                    backgroundColor: active ? "var(--mote-surface)" : "transparent",
                    color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                    boxShadow: active ? "var(--mote-shadow-pill)" : "none",
                  }}
                >
                  {t.icon}
                  <span>{t.label}</span>
                </button>
              );
            })}
          </div>

          <div className="flex items-center gap-1.5">
            <button
              type="button"
              data-testid="ag-usage-toggle-currency"
              title="切换参考费用显示币种 (USD / CNY)"
              onClick={() => void handleToggleCurrency()}
              className="mote-focus-ring inline-flex h-8 items-center rounded-[8px] px-2.5 font-mono text-[11px] font-semibold cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
              style={{
                backgroundColor: "var(--mote-surface-subtle)",
                color: "var(--mote-text-primary)",
                border: "1px solid var(--mote-border)",
              }}
            >
              {currency === "USD" ? "USD $" : "CNY ¥"}
            </button>
            <MoteIconButton
              title="重新扫描本地会话库并刷新统计"
              aria-label="刷新用量统计"
              data-testid="ag-usage-rescan"
              disabled={scanning}
              onClick={() => void handleManualScan()}
            >
              <RefreshCw size={14} className={scanning ? "animate-spin" : ""} />
            </MoteIconButton>
            <button
              type="button"
              aria-label="关闭统计浮窗"
              data-testid="ag-usage-close"
              onClick={onClose}
              className="inline-flex h-8 w-8 items-center justify-center rounded-[8px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
              style={{ color: "var(--mote-text-secondary)" }}
            >
              <X size={16} />
            </button>
          </div>
        </div>

        {/* 内部独立滚动主内容 */}
        <div className="flex-1 overflow-y-auto px-5 py-4">
          {tab === "overview" && (
            <UsageOverviewTab
              dashboard={dashboard}
              loading={dashLoading}
              preset={preset}
              accountEmail={accountEmail}
              modelFilter={modelFilter}
              privacyMode={privacyMode}
              onChangePreset={setPreset}
              onChangeAccount={(email) => setAccountEmail(email)}
              onToggleModelFilter={(mid) => setModelFilter((prev) => (prev === mid ? "" : mid))}
              onDrillDown={({ tab: nextTab, modelGroup }) => {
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
              accountEmail={accountEmail}
              model={eventModel}
              modelGroup={eventModelGroup}
              status={eventStatus}
              privacyMode={privacyMode}
              onChangeQuery={setQuery}
              onChangeAccount={setAccountEmail}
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
                setAccountEmail("all");
              }}
            />
          )}

          {tab === "quota" && (
            <UsageQuotaPricingTab
              buckets={dashboard?.bucketEstimates ?? []}
              smartRefresh={dashboard?.smartRefresh ?? null}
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
              onRefreshPricing={() => void handleRefreshPricing()}
              onChangePricingMode={(m) => void handleChangePricingMode(m)}
              onOpenSettings={() => {
                onClose();
                onOpenSettings();
              }}
            />
          )}
        </div>
      </div>
    </div>,
    document.body,
  );
};
