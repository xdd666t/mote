import React, { useEffect, useMemo, useState } from "react";
import { Check, Loader2, Play, RefreshCw, Sparkles } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { useScopedStore, useShallow, useStore } from "@mote/core-foundation";
import { MoteBadge, MoteButton, showMoteToast } from "@mote/core-design-system";
import { OperationTraceKeys } from "@mote/core-persistence";
import {
  AI_CURRENT_FIRST_TRACE_KEY,
  AITraceKeys,
  createAIStore,
  derivePinnedAIPlatformsFromTrace,
  getAIPlatformPlugin,
  getAllAIPlatformPlugins,
  maskIdentity,
  parseAICurrentFirst,
  parseAccountTabFilter,
  planBadgeTone,
  resolvePlatformQuickView,
  setAllAIPlatformsPinnedInTrace,
  tabFilterTraceKey,
  togglePinnedAIPlatformInTrace,
  useTraceSyncOnWindowActivate,
  type AccountProjection,
  type PlatformDescriptor,
} from "@mote/ai-sdk";
import { PlatformUsageStrip, openPlatformUsageWindow, usePlatformUsage } from "@mote/ai-usage";
import { PopoverPlatformHeader } from "./PopoverPlatformHeader";
import { TaskbarPopoverSkeleton } from "./TaskbarPopoverSkeleton";

function readQueryPlatform(): string {
  if (typeof window === "undefined") return "";
  return (new URLSearchParams(window.location.search).get("platform") ?? "").trim().toLowerCase();
}

function normalizeAccountKey(key: string | null | undefined): string | null {
  if (!key) return null;
  const idx = key.indexOf(":");
  if (idx <= 0) return null;
  const plat = key.slice(0, idx).trim().toLowerCase();
  const id = key.slice(idx + 1).trim();
  return plat && id ? `${plat}:${id}` : null;
}

function isAccountRefreshProgressKind(kind: string | undefined): boolean {
  return !kind || kind === "refresh_all" || kind === "batch_refresh" || kind === "import_refresh";
}

function quotaToneColor(pct: number | null): string {
  if (pct === null) return "var(--mote-text-secondary)";
  if (pct < 20) return "#DC2626";
  if (pct < 45) return "#D97706";
  return "#059669";
}

const EmptyFloatingBody: React.FC<{ readonly label: string }> = ({ label }) => (
  <div className="py-3 text-center text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
    {label}
  </div>
);

const FallbackFloatingProjectionBody: React.FC<{
  readonly projection: AccountProjection;
  readonly privacy: boolean;
  readonly refreshing?: boolean;
}> = ({ projection, privacy, refreshing = false }) => {
  const chips = projection.quotaChips ?? [];
  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-1.5">
          <span className="truncate text-[12.5px] font-semibold">
            {maskIdentity(projection.title, privacy)}
          </span>
          {refreshing && (
            <span
              role="status"
              title="正在刷新配额"
              aria-label="正在刷新配额"
              data-testid="popover-active-refresh-spinner"
              className="inline-flex shrink-0 items-center"
            >
              <Loader2 size={12} className="animate-spin" style={{ color: "var(--mote-accent)" }} />
            </span>
          )}
        </div>
        {projection.planLabel && (
          <MoteBadge tone={planBadgeTone(projection.planLabel)}>{projection.planLabel}</MoteBadge>
        )}
      </div>
      {chips.length > 0 ? (
        <div className="grid grid-cols-2 gap-1.5">
          {chips.slice(0, 4).map((c, idx) => (
            <div
              key={c.key ?? `${c.label}-${idx}`}
              className="flex flex-col gap-1 rounded-[7px] px-2 py-1.5"
              style={{ backgroundColor: "var(--mote-surface-subtle)" }}
              title={c.tooltip}
            >
              <div className="flex items-center justify-between gap-1 text-[10px]">
                <span className="truncate" style={{ color: "var(--mote-text-secondary)" }}>
                  {c.label}
                </span>
                <span
                  className="font-mono font-bold tabular-nums"
                  style={{ color: quotaToneColor(c.percentage) }}
                >
                  {c.valueText || `${Math.round(c.percentage)}%`}
                </span>
              </div>
              <div
                className="h-1 w-full overflow-hidden rounded-full"
                style={{ backgroundColor: "var(--mote-border)" }}
              >
                <div
                  className="h-full rounded-full"
                  style={{
                    width: `${Math.max(0, Math.min(100, c.percentage))}%`,
                    backgroundColor: quotaToneColor(c.percentage),
                  }}
                />
              </div>
              {c.resetHint && (
                <div
                  className="truncate font-mono text-[9px]"
                  style={{ color: "var(--mote-text-tertiary)" }}
                >
                  {c.resetHint}
                </div>
              )}
            </div>
          ))}
        </div>
      ) : (
        <div
          className="font-mono text-[11px] font-semibold"
          style={{ color: "var(--mote-text-secondary)" }}
        >
          {projection.primaryMetric || "待刷新"}
        </div>
      )}
    </div>
  );
};

export const TaskbarQuickSwitcherPopover: React.FC = () => {
  const env = useAppEnvironment();
  const store = useScopedStore(() => createAIStore(env.backend));
  const { overview, loadingOverview, refreshingAll, busySwitchKey, busyRefreshKey, progress } =
    useStore(
      store,
      useShallow((s) => ({
        overview: s.overview,
        loadingOverview: s.loadingOverview,
        refreshingAll: s.refreshingAll,
        busySwitchKey: s.busySwitchKey,
        busyRefreshKey: s.busyRefreshKey,
        progress: s.progress,
      })),
    );

  const plugins = getAllAIPlatformPlugins();
  const catalog = useMemo<readonly PlatformDescriptor[]>(() => {
    if (overview?.catalog && overview.catalog.length > 0) return overview.catalog;
    return plugins.map((p) => ({
      id: p.id,
      displayName: p.displayName,
      shortName: p.shortName,
      microCode: p.shortName.slice(0, 2).toUpperCase(),
      brandColorLight: p.brandColorLight,
      brandColorDark: p.brandColorDark,
      brandSoftBg: p.brandSoftBg,
      glyphKind: p.id,
      subtitle: "",
      order: p.order,
      defaultPinned: p.defaultPinned !== false,
      supportsOAuth: false,
      supportsCheckin: false,
      supportsUsage: false,
      supportsLive: false,
      supportsMulti: false,
      supportsWakeup: false,
    }));
  }, [overview?.catalog, plugins]);

  const readPersistedPlatform = () =>
    (env.traceManager.get(AITraceKeys.aiTaskbarActivePlatform) ?? "").trim().toLowerCase();

  // @ephemeral-state: synced bidirectionally with OperationTrace(ai.taskbar_active_platform) and URL query
  const [platform, setPlatform] = useState<string>(
    () => readQueryPlatform() || readPersistedPlatform() || plugins[0]?.id || "",
  );
  const [nowMs, setNowMs] = useState(() => Date.now());
  const [userPickedPlatform, setUserPickedPlatform] = useState<boolean>(() =>
    Boolean(readQueryPlatform() || readPersistedPlatform()),
  );
  const [traceTick, setTraceTick] = useState(0);
  const [rawPinnedRoutes, setRawPinnedRoutes] = useState<string>(() =>
    env.traceManager.get(OperationTraceKeys.shellPinnedRoutes),
  );
  const [currentFirst, setCurrentFirst] = useState<boolean>(() =>
    parseAICurrentFirst(env.traceManager.get(AI_CURRENT_FIRST_TRACE_KEY as never)),
  );

  useEffect(() => {
    void store.getState().loadOverview();
    if (typeof env.traceManager.hydrateFromBackend === "function") {
      void env.traceManager.hydrateFromBackend().then(() => {
        setRawPinnedRoutes(env.traceManager.get(OperationTraceKeys.shellPinnedRoutes));
        setCurrentFirst(
          parseAICurrentFirst(env.traceManager.get(AI_CURRENT_FIRST_TRACE_KEY as never)),
        );
        const savedPlat = readPersistedPlatform();
        if (savedPlat && !readQueryPlatform()) {
          setUserPickedPlatform(true);
          setPlatform(savedPlat);
        }
        setTraceTick((n) => n + 1);
      });
    }
    return () => {
      store.dispose?.();
    };
  }, [env.traceManager, store]);

  useTraceSyncOnWindowActivate(env, () => {
    setRawPinnedRoutes(env.traceManager.get(OperationTraceKeys.shellPinnedRoutes));
    setCurrentFirst(
      parseAICurrentFirst(env.traceManager.get(AI_CURRENT_FIRST_TRACE_KEY as never)),
    );
    const savedPlat = readPersistedPlatform();
    if (savedPlat) {
      setUserPickedPlatform(true);
      setPlatform(savedPlat);
    }
    setTraceTick((n) => n + 1);
  });

  useEffect(() => {
    const syncFromTrace = () => {
      setRawPinnedRoutes(env.traceManager.get(OperationTraceKeys.shellPinnedRoutes));
      setCurrentFirst(
        parseAICurrentFirst(env.traceManager.get(AI_CURRENT_FIRST_TRACE_KEY as never)),
      );
      const savedPlat = readPersistedPlatform();
      if (savedPlat) {
        setUserPickedPlatform(true);
        setPlatform(savedPlat);
      }
      setTraceTick((n) => n + 1);
    };
    const unsubTrace =
      typeof env.traceManager.subscribe === "function"
        ? env.traceManager.subscribe(syncFromTrace)
        : () => {};
    const unsubRemoteTrace = env.backend.subscribe("trace.updated", (payload) => {
      const updates = (payload as { updates?: Record<string, string> } | null)?.updates;
      if (!updates) return;
      if (typeof updates[OperationTraceKeys.shellPinnedRoutes] === "string") {
        setRawPinnedRoutes(updates[OperationTraceKeys.shellPinnedRoutes]);
        if (typeof env.traceManager.hydrateFromBackend === "function") {
          void env.traceManager.hydrateFromBackend();
        }
      }
      if (typeof updates[AI_CURRENT_FIRST_TRACE_KEY] === "string") {
        setCurrentFirst(parseAICurrentFirst(updates[AI_CURRENT_FIRST_TRACE_KEY]));
      }
      if (typeof updates[AITraceKeys.aiTaskbarActivePlatform] === "string") {
        const nextPlat = updates[AITraceKeys.aiTaskbarActivePlatform].trim().toLowerCase();
        if (nextPlat) {
          setUserPickedPlatform(true);
          setPlatform(nextPlat);
        }
      }
      setTraceTick((n) => n + 1);
    });
    const timer = setInterval(() => setNowMs(Date.now()), 30_000);
    const onKeyDown = (ev: KeyboardEvent) => {
      if (ev.key === "Escape" && !ev.defaultPrevented) {
        if (document.querySelector('[data-testid="popover-platform-overflow-panel"]')) return;
        window.close();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    const unsubPlatform = env.backend.subscribe("ai.popoverPlatform", (raw) => {
      const p = (raw as { platform?: string } | null)?.platform?.toLowerCase();
      if (p) {
        setUserPickedPlatform(true);
        setPlatform(p);
      }
      if (typeof env.traceManager.hydrateFromBackend === "function") {
        void env.traceManager.hydrateFromBackend();
      }
    });
    return () => {
      unsubTrace();
      unsubRemoteTrace();
      clearInterval(timer);
      window.removeEventListener("keydown", onKeyDown);
      unsubPlatform();
    };
  }, [env]);

  const pinnedPlatforms = useMemo(
    () => derivePinnedAIPlatformsFromTrace(rawPinnedRoutes, catalog),
    [rawPinnedRoutes, catalog],
  );

  const effectivePlatform = useMemo(() => {
    if (platform && catalog.some((c) => c.id === platform)) return platform;
    return pinnedPlatforms[0] ?? catalog[0]?.id ?? "";
  }, [platform, catalog, pinnedPlatforms]);

  const platformCounts = useMemo<Record<string, number>>(() => {
    const out: Record<string, number> = {};
    for (const c of catalog) out[c.id] = 0;
    for (const card of overview?.platforms ?? []) {
      out[card.descriptor.id] = card.accounts.length;
    }
    return out;
  }, [catalog, overview?.platforms]);

  useEffect(() => {
    if (!overview || userPickedPlatform) return;
    if ((platformCounts[effectivePlatform] ?? 0) > 0) return;
    const firstNonEmpty = catalog.find((c) => (platformCounts[c.id] ?? 0) > 0)?.id;
    if (firstNonEmpty) {
      setPlatform(firstNonEmpty);
    }
  }, [overview, effectivePlatform, platformCounts, userPickedPlatform, catalog]);

  const privacy = overview?.globalSettings.privacyMode ?? false;
  const activeCard = useMemo(
    () => overview?.platforms.find((c) => c.descriptor.id === effectivePlatform),
    [overview?.platforms, effectivePlatform],
  );
  const activePlugin = getAIPlatformPlugin(effectivePlatform);

  const usagePlatforms = useMemo<readonly string[]>(
    () => (effectivePlatform && activeCard?.descriptor.supportsUsage ? [effectivePlatform] : []),
    [effectivePlatform, activeCard?.descriptor.supportsUsage],
  );
  const platformUsage = usePlatformUsage(env, usagePlatforms);

  const activeEnvelope = activeCard?.activeEnvelope;
  const activeProjection = useMemo(() => {
    if (!activeCard) return undefined;
    return (
      activeCard.summary.activeAccount ??
      activeCard.accounts.find((a) => a.id === activeCard.activeAccountId)
    );
  }, [activeCard]);

  const activeUsageMeta = useMemo(() => {
    if (!activeCard?.descriptor.supportsUsage) return null;
    if (activeEnvelope) {
      return {
        accountId: activeEnvelope.id,
        tier: activeEnvelope.projection.planLabel || "FREE",
        fallbackKey: activeEnvelope.identity || activeEnvelope.projection.title || activeEnvelope.id,
      };
    }
    if (activeProjection) {
      return {
        accountId: activeProjection.id,
        tier: activeProjection.planLabel || "FREE",
        fallbackKey: activeProjection.title || activeProjection.id,
      };
    }
    return null;
  }, [activeCard?.descriptor.supportsUsage, activeEnvelope, activeProjection]);

  const activeUsageSummary = activeUsageMeta
    ? platformUsage.summariesByPlatform[effectivePlatform]?.[activeUsageMeta.accountId] ??
      platformUsage.summariesByPlatform[effectivePlatform]?.[activeUsageMeta.fallbackKey]
    : undefined;

  const platformTabFilter = useMemo(() => {
    if (!effectivePlatform) return undefined;
    const raw = env.traceManager.get(tabFilterTraceKey(effectivePlatform) as never);
    return raw ? parseAccountTabFilter(raw) : undefined;
  }, [env.traceManager, effectivePlatform, traceTick]);

  const quickView = useMemo(() => {
    if (!activeCard) {
      return {
        platform: effectivePlatform,
        totalCount: 0,
        scopedCount: 0,
        filterScoped: false,
        visibleKeys: [] as readonly string[],
        recommended: null,
        emptyRecommendationHint: "",
        accountRows: [] as const,
      };
    }
    return resolvePlatformQuickView(activeCard, {
      tabFilter: platformTabFilter,
      currentFirst,
      privacyMode: privacy,
    });
  }, [activeCard, effectivePlatform, platformTabFilter, currentFirst, privacy]);

  const recInfo = quickView.recommended;
  const accountRows = quickView.accountRows;
  const switchingRec = recInfo ? busySwitchKey === `${effectivePlatform}:${recInfo.id}` : false;
  const activeRefreshKey = useMemo(() => {
    if (busyRefreshKey) return normalizeAccountKey(busyRefreshKey);
    if (
      progress?.status === "running" &&
      isAccountRefreshProgressKind(progress.kind) &&
      progress.currentKey
    ) {
      return normalizeAccountKey(progress.currentKey);
    }
    return null;
  }, [busyRefreshKey, progress]);
  const activeAccountId = activeEnvelope?.id ?? activeProjection?.id ?? "";
  const activeCardRefreshing = Boolean(
    activeAccountId &&
      activeRefreshKey === normalizeAccountKey(`${effectivePlatform}:${activeAccountId}`),
  );
  const refreshing = Boolean(
    refreshingAll ||
      (progress?.status === "running" && isAccountRefreshProgressKind(progress.kind)),
  );
  const initialLoading = !overview && loadingOverview;
  const loadFailed = !overview && !loadingOverview;

  const handleTogglePin = (pid: string) => {
    const next = togglePinnedAIPlatformInTrace(rawPinnedRoutes, pid, catalog);
    setRawPinnedRoutes(next);
    env.traceManager.set(OperationTraceKeys.shellPinnedRoutes, next);
  };

  const handlePinAll = () => {
    const next = setAllAIPlatformsPinnedInTrace(rawPinnedRoutes, catalog);
    setRawPinnedRoutes(next);
    env.traceManager.set(OperationTraceKeys.shellPinnedRoutes, next);
  };

  const handleSwitch = async (accountId: string) => {
    try {
      const res = await store.getState().switchAccount({
        platform: effectivePlatform,
        id: accountId,
        restartClient: overview?.globalSettings.restartOnSwitch,
        trigger: "floating",
      });
      showMoteToast(res.message || `已切换至 ${res.accountLabel}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "切号失败");
    }
  };

  const activePlatformLabel =
    activePlugin?.displayName ?? activeCard?.descriptor.displayName ?? effectivePlatform;

  return (
    <div
      data-testid="taskbar-quick-switcher-popover"
      className="flex h-screen w-screen flex-col overflow-hidden select-none"
      style={{
        backgroundColor: "var(--mote-app-bg)",
        color: "var(--mote-text-primary)",
        border: "1px solid var(--mote-border)",
      }}
    >
      <PopoverPlatformHeader
        catalog={catalog}
        activePlatform={effectivePlatform}
        pinnedPlatforms={pinnedPlatforms}
        platformCounts={platformCounts}
        initialLoading={initialLoading}
        refreshing={refreshing}
        onSelectPlatform={(pid) => {
          setUserPickedPlatform(true);
          setPlatform(pid);
          env.traceManager.set(AITraceKeys.aiTaskbarActivePlatform, pid);
          env.traceManager.flush?.({ keepalive: true });
          void env.backend.call("ai.setTaskbarPopoverPlatform", { platform: pid }).catch(() => {});
        }}
        onTogglePlatformPinned={handleTogglePin}
        onPinAllPlatforms={handlePinAll}
        onRefresh={() => {
          void store
            .getState()
            .refreshAll(effectivePlatform, quickView.visibleKeys)
            .catch((err) => {
              showMoteToast(err instanceof Error ? err.message : "刷新失败");
            });
          void platformUsage.refreshPlatform(effectivePlatform, true);
        }}
        onOpenMainWindow={() =>
          void env.backend
            .call("ai.focusMainWindow", { platform: effectivePlatform })
            .catch(() => {})
        }
        onClose={() => window.close()}
      />

      {initialLoading ? (
        <TaskbarPopoverSkeleton />
      ) : loadFailed ? (
        <div
          data-testid="popover-load-error"
          className="mote-animate-fade flex min-h-0 flex-1 flex-col items-center justify-center gap-2.5 p-5 text-center"
        >
          <p className="text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
            未能加载账号配额信息
          </p>
          <MoteButton
            size="sm"
            variant="secondary"
            data-testid="popover-retry-load"
            icon={<RefreshCw size={12} />}
            onClick={() => void store.getState().loadOverview()}
          >
            重新加载
          </MoteButton>
        </div>
      ) : (
        <div className="mote-animate-fade flex min-h-0 flex-1 flex-col gap-2.5 overflow-y-auto p-3">
          <div
            className="flex flex-col gap-2 rounded-[12px] p-2.5"
            style={{
              backgroundColor: "var(--mote-surface)",
              border: "1px solid var(--mote-border)",
              boxShadow: "var(--mote-shadow-card)",
            }}
          >
            {activeEnvelope && activePlugin?.renderTaskbarFloatingBody ? (
              activePlugin.renderTaskbarFloatingBody({
                account: activeEnvelope,
                privacyMode: privacy,
                nowMs,
                refreshing: activeCardRefreshing,
              })
            ) : activeProjection ? (
              <FallbackFloatingProjectionBody
                projection={activeProjection}
                privacy={privacy}
                refreshing={activeCardRefreshing}
              />
            ) : (
              <EmptyFloatingBody label={`暂无激活的 ${activePlatformLabel} 账号`} />
            )}

            {activeUsageMeta && (
              <PlatformUsageStrip
                platform={effectivePlatform}
                accountId={activeUsageMeta.accountId}
                tier={activeUsageMeta.tier}
                summary={activeUsageSummary}
                currency={platformUsage.currency}
                fxRate={platformUsage.fxRate}
                testId={`popover-usage-strip-${effectivePlatform}-${activeUsageMeta.accountId}`}
                onOpenUsage={() =>
                  void openPlatformUsageWindow(
                    env,
                    effectivePlatform,
                    activeUsageSummary?.accountKey || activeUsageMeta.fallbackKey,
                  )
                }
              />
            )}
          </div>

          {recInfo ? (
            <div
              data-testid="popover-recommended-card"
              className="flex items-center justify-between gap-2 rounded-[10px] px-2.5 py-2"
              style={{
                backgroundColor: "var(--mote-accent-soft)",
                border: "1px solid var(--mote-accent-ring, var(--mote-accent))",
              }}
            >
              <div className="min-w-0 flex-1">
                <div
                  className="flex items-center gap-1.5 text-[10px] font-semibold"
                  style={{ color: "var(--mote-accent)" }}
                >
                  <Sparkles size={10} />
                  <span>推荐切换</span>
                  {quickView.filterScoped && (
                    <span
                      className="rounded px-1 py-[1px] text-[9px] font-medium"
                      style={{ backgroundColor: "var(--mote-surface)", color: "var(--mote-accent)" }}
                    >
                      按筛选范围
                    </span>
                  )}
                </div>
                <div className="mt-0.5 flex items-center gap-1.5">
                  <span className="truncate text-[11.5px] font-semibold">{recInfo.label}</span>
                  {recInfo.tier && (
                    <MoteBadge tone={planBadgeTone(recInfo.tier)}>{recInfo.tier}</MoteBadge>
                  )}
                </div>
                <div
                  className="truncate font-mono text-[10px]"
                  style={{ color: "var(--mote-text-secondary)" }}
                >
                  {recInfo.reason}
                </div>
              </div>
              <MoteButton
                size="sm"
                variant="primary"
                data-testid="popover-switch-recommended"
                disabled={switchingRec}
                icon={
                  switchingRec ? <Loader2 size={11} className="animate-spin" /> : <Play size={10} />
                }
                onClick={() => void handleSwitch(recInfo.id)}
              >
                切号
              </MoteButton>
            </div>
          ) : quickView.totalCount > 0 ? (
            <div
              data-testid="popover-recommended-empty"
              className="rounded-[10px] px-2.5 py-1.5 text-center text-[10.5px]"
              style={{
                backgroundColor: "var(--mote-surface-subtle)",
                border: "1px dashed var(--mote-border)",
                color: "var(--mote-text-tertiary)",
              }}
            >
              {quickView.emptyRecommendationHint}
            </div>
          ) : null}

          <div className="flex flex-col gap-1">
            <div
              className="flex items-center justify-between px-0.5 text-[10.5px] font-medium"
              style={{ color: "var(--mote-text-tertiary)" }}
            >
              <span className="inline-flex items-center gap-1">
                <span>点击账号立即切换</span>
                {quickView.filterScoped && (
                  <span
                    className="rounded px-1 py-[0.5px] text-[9.5px]"
                    style={{
                      backgroundColor: "var(--mote-accent-soft)",
                      color: "var(--mote-accent)",
                    }}
                  >
                    已筛选
                  </span>
                )}
              </span>
              <span className="font-mono tabular-nums">{accountRows.length} 个</span>
            </div>
            {accountRows.length === 0 ? (
              <div
                className="rounded-[9px] py-4 text-center text-[11px]"
                style={{
                  backgroundColor: "var(--mote-surface-subtle)",
                  color: "var(--mote-text-tertiary)",
                }}
              >
                {quickView.filterScoped ? "当前筛选范围内暂无匹配账号" : "尚未添加该平台账号"}
              </div>
            ) : (
              accountRows.map((row) => {
                const rowKey = normalizeAccountKey(`${effectivePlatform}:${row.id}`);
                const busy = busySwitchKey === `${effectivePlatform}:${row.id}`;
                const rowRefreshing = Boolean(rowKey && activeRefreshKey === rowKey);
                return (
                  <button
                    key={row.id}
                    type="button"
                    data-testid={`popover-account-${row.id}`}
                    aria-busy={rowRefreshing || busy || undefined}
                    disabled={busy || row.active}
                    onClick={() => void handleSwitch(row.id)}
                    className="flex w-full items-center justify-between gap-2 rounded-[9px] px-2.5 py-2 text-left cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)] disabled:cursor-default"
                    style={{
                      backgroundColor: row.active ? "var(--mote-surface-subtle)" : "transparent",
                      border: row.active ? "1px solid var(--mote-border)" : "1px solid transparent",
                    }}
                  >
                    <div className="flex min-w-0 flex-1 items-center gap-2">
                      <span
                        className="inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-full"
                        style={{
                          backgroundColor: row.active
                            ? "rgba(16,185,129,0.16)"
                            : "var(--mote-surface-subtle)",
                          color: row.active ? "#059669" : "var(--mote-text-tertiary)",
                        }}
                      >
                        {busy ? (
                          <Loader2 size={10} className="animate-spin" />
                        ) : row.active ? (
                          <Check size={10} strokeWidth={2.8} />
                        ) : (
                          <Play size={8} />
                        )}
                      </span>
                      <div className="min-w-0 flex-1">
                        <div className="flex min-w-0 items-center gap-1.5">
                          <span className="truncate text-[11.5px] font-medium">{row.label}</span>
                          {row.plan && (
                            <MoteBadge tone={planBadgeTone(row.plan)}>{row.plan}</MoteBadge>
                          )}
                          {rowRefreshing && (
                            <span
                              role="status"
                              title="正在刷新配额"
                              aria-label="正在刷新配额"
                              data-testid={`popover-account-refreshing-${row.id}`}
                              className="inline-flex shrink-0 items-center"
                            >
                              <Loader2
                                size={11}
                                className="animate-spin"
                                style={{ color: "var(--mote-accent)" }}
                              />
                            </span>
                          )}
                        </div>
                      </div>
                    </div>
                    <span
                      className="shrink-0 font-mono text-[10.5px] font-semibold tabular-nums"
                      style={{ color: quotaToneColor(row.pct) }}
                    >
                      {row.quotaSummary}
                    </span>
                  </button>
                );
              })
            )}
          </div>
        </div>
      )}
    </div>
  );
};
