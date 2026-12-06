import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Minus, RefreshCw, Settings2, Square, X } from "lucide-react";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { MoteButton, MoteSelect } from "@mote/core-design-system";
import {
  PlatformBrandIcon,
  maskEmailOrIdentity,
  useAIPlatformPlugin,
  type UsageDashboardResult,
} from "@mote/ai-sdk";
import { UsageOverviewTab } from "./UsageOverviewTab";
import { UsageEventsTab } from "./UsageEventsTab";
import { UsagePricingTab } from "./UsagePricingTab";
import type { UsageModalTab } from "./openUsageWindow";

export interface PlatformUsageViewProps {
  readonly platform: string;
  readonly env: AppEnvironment;
  readonly initialAccountKey?: string;
  readonly initialTab?: UsageModalTab;
  readonly targetVersion?: number;
  readonly privacyMode?: boolean;
  readonly standaloneWindow?: boolean;
  readonly onClose?: () => void;
  readonly onMinimize?: () => void;
  readonly onMaximize?: () => void;
  readonly onOpenSettings?: () => void;
}

const PRESETS = [
  { value: "24h", label: "近 24 小时" },
  { value: "7d", label: "近 7 天" },
  { value: "30d", label: "近 30 天" },
  { value: "cycle", label: "当前周期" },
] as const;

export const PlatformUsageView: React.FC<PlatformUsageViewProps> = ({
  platform,
  env,
  initialAccountKey = "all",
  initialTab = "overview",
  targetVersion = 0,
  privacyMode = false,
  standaloneWindow = false,
  onClose,
  onMinimize,
  onMaximize,
  onOpenSettings,
}) => {
  const cleanPlatform = platform.trim().toLowerCase();
  const plugin = useAIPlatformPlugin(cleanPlatform);
  const [accountKey, setAccountKey] = useState(initialAccountKey || "all");
  const [preset, setPreset] = useState<string>("7d");
  const [activeTab, setActiveTab] = useState<string>(initialTab || "overview");
  const [dashboard, setDashboard] = useState<UsageDashboardResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [reloadTick, setReloadTick] = useState(0);

  useEffect(() => {
    setAccountKey(initialAccountKey || "all");
    setActiveTab(initialTab || "overview");
  }, [cleanPlatform, initialAccountKey, initialTab, targetVersion]);

  const loadDashboard = useCallback(
    async (forceScan = false) => {
      setLoading(true);
      try {
        const res = (await env.backend.call("ai.getUsageDashboard", {
          platform: cleanPlatform,
          preset,
          accountKey: accountKey === "all" ? "" : accountKey,
          forceScan,
        })) as unknown as UsageDashboardResult;
        setDashboard(res);
      } finally {
        setLoading(false);
      }
    },
    [accountKey, cleanPlatform, env.backend, preset],
  );

  useEffect(() => {
    void loadDashboard(false);
  }, [loadDashboard, reloadTick]);

  const extraTabs = useMemo(() => {
    if (!plugin?.renderUsageExtraTabs) return [];
    return plugin.renderUsageExtraTabs({
      platform: cleanPlatform,
      dashboard,
      accountKey,
      currency: dashboard?.currency ?? "USD",
      fxRate: dashboard?.fxRate ?? 1,
    });
  }, [accountKey, cleanPlatform, dashboard, plugin]);

  const tabs = useMemo(() => {
    const base: Array<{ readonly id: string; readonly label: string }> = [
      { id: "overview", label: "用量总览" },
      { id: "requests", label: "请求明细" },
    ];
    if (dashboard?.capabilities.hasErrorEvents) {
      base.push({ id: "errors", label: "错误诊断" });
    }
    if (dashboard?.capabilities.hasPricingTable) {
      base.push({ id: "pricing", label: "模型价目" });
    }
    for (const ext of extraTabs) {
      base.push({ id: ext.id, label: ext.label });
    }
    return base;
  }, [dashboard?.capabilities.hasErrorEvents, dashboard?.capabilities.hasPricingTable, extraTabs]);

  const handleManualSync = async () => {
    setLoading(true);
    try {
      await env.backend.call("ai.triggerUsageScan", { platform: cleanPlatform, forceReparse: true });
      setReloadTick((t) => t + 1);
    } finally {
      setLoading(false);
    }
  };

  const title = plugin?.displayName ?? cleanPlatform.toUpperCase();
  const accountOptions = useMemo(() => {
    const opts = [{ value: "all", label: "全部账号" }];
    for (const acc of dashboard?.availableAccounts ?? []) {
      opts.push({ value: acc, label: maskEmailOrIdentity(acc, privacyMode) });
    }
    return opts;
  }, [dashboard?.availableAccounts, privacyMode]);

  const activeExtraTab = extraTabs.find((t) => t.id === activeTab);

  return (
    <div
      className="flex h-full w-full flex-col overflow-hidden"
      style={{ backgroundColor: "var(--mote-app-bg)", color: "var(--mote-text-primary)" }}
      data-testid="platform-usage-view"
    >
      {/* 顶部标题栏与筛选控件 */}
      <header
        className="flex shrink-0 flex-wrap items-center justify-between gap-2 px-4 py-3"
        style={{ backgroundColor: "var(--mote-surface)", borderBottom: "1px solid var(--mote-border)" }}
      >
        <div className="flex items-center gap-2.5">
          <span style={{ color: plugin?.brandColorLight ?? "var(--mote-accent)" }}>
            <PlatformBrandIcon platformId={cleanPlatform} size={18} />
          </span>
          <div className="flex flex-col">
            <span className="text-[14px] font-semibold leading-tight">{title} 用量统计</span>
            {dashboard?.capabilities.sourceLabel && (
              <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                {dashboard.capabilities.sourceLabel}
              </span>
            )}
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div className="w-40">
            <MoteSelect value={accountKey} options={accountOptions} onValueChange={setAccountKey} />
          </div>
          <div className="w-28">
            <MoteSelect
              value={preset}
              options={PRESETS.map((p) => ({ value: p.value, label: p.label }))}
              onValueChange={setPreset}
            />
          </div>
          <MoteButton
            size="sm"
            variant="secondary"
            disabled={loading}
            icon={<RefreshCw size={12} className={loading ? "animate-spin" : ""} />}
            onClick={() => void handleManualSync()}
          >
            重新扫描
          </MoteButton>
          {onOpenSettings && (
            <MoteButton size="sm" variant="ghost" icon={<Settings2 size={13} />} onClick={onOpenSettings} />
          )}
          {standaloneWindow && (
            <div className="ml-1 flex items-center gap-1 pl-2" style={{ borderLeft: "1px solid var(--mote-border)" }}>
              {onMinimize && (
                <MoteButton size="sm" variant="ghost" icon={<Minus size={13} />} onClick={onMinimize} />
              )}
              {onMaximize && (
                <MoteButton size="sm" variant="ghost" icon={<Square size={11} />} onClick={onMaximize} />
              )}
              {onClose && (
                <MoteButton size="sm" variant="ghost" icon={<X size={13} />} onClick={onClose} />
              )}
            </div>
          )}
        </div>
      </header>

      {/* 标签导航 */}
      <nav
        className="flex shrink-0 items-center gap-1 px-4 py-2"
        style={{ backgroundColor: "var(--mote-surface)", borderBottom: "1px solid var(--mote-border)" }}
      >
        {tabs.map((tab) => {
          const active = tab.id === activeTab;
          return (
            <button
              key={tab.id}
              type="button"
              onClick={() => setActiveTab(tab.id)}
              className="rounded-[8px] px-3 py-1.5 text-xs font-medium transition-colors cursor-pointer"
              style={{
                backgroundColor: active ? "var(--mote-accent-soft)" : "transparent",
                color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
              }}
            >
              {tab.label}
            </button>
          );
        })}
      </nav>

      {/* 主内容区 */}
      <main className="flex-1 overflow-y-auto p-4">
        {activeExtraTab ? (
          activeExtraTab.render()
        ) : activeTab === "requests" ? (
          <UsageEventsTab
            env={env}
            platform={cleanPlatform}
            accountKey={accountKey}
            errorsOnly={false}
            privacyMode={privacyMode}
            reloadTick={reloadTick}
          />
        ) : activeTab === "errors" ? (
          <UsageEventsTab
            env={env}
            platform={cleanPlatform}
            accountKey={accountKey}
            errorsOnly
            privacyMode={privacyMode}
            reloadTick={reloadTick}
          />
        ) : activeTab === "pricing" ? (
          <UsagePricingTab env={env} platform={cleanPlatform} />
        ) : dashboard ? (
          <UsageOverviewTab dashboard={dashboard} />
        ) : (
          <div className="py-16 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            正在加载用量仪表盘...
          </div>
        )}
      </main>
    </div>
  );
};
