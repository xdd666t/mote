import React, { useEffect, useMemo, useState } from "react";
import {
  Check,
  Loader2,
  Play,
  RefreshCw,
  Sparkles,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { useScopedStore, useShallow, useStore } from "@mote/core-foundation";
import { MoteBadge, MoteButton } from "@mote/core-design-system";
import type { AIPlatformId } from "../types";
import { AIHubPlatformIds, createAIHubStore } from "../store";
import { resolvePlatformQuickView, useTraceSyncOnWindowActivate } from "../platformScopedSelection";
import {
  formatAntigravityTier,
  planBadgeTone,
} from "../platformMeta";
import { PlatformUsageStrip } from "../usage/PlatformUsageStrip";
import { usePlatformUsage } from "../usage/usePlatformUsage";
import { openPlatformUsageWindow } from "../usage/openUsageWindow";
import {
  EmptyFloatingBody,
  FloatingAGBody,
  FloatingCodexBody,
  FloatingCursorBody,
  FloatingKiroBody,
  FloatingQoderBody,
  FloatingTraeBody,
  FloatingWBBody,
} from "../floating/FloatingCardBody";
import { PopoverPlatformHeader } from "./PopoverPlatformHeader";
import { TaskbarPopoverSkeleton } from "./TaskbarPopoverSkeleton";

function readInitialPlatform(): AIPlatformId {
  if (typeof window === "undefined") return "codex";
  const raw = new URLSearchParams(window.location.search).get("platform")?.toLowerCase();
  if (raw && (AIHubPlatformIds as readonly string[]).includes(raw)) {
    return raw as AIPlatformId;
  }
  return "codex";
}

function quotaToneColor(pct: number | null): string {
  if (pct === null) return "var(--mote-text-secondary)";
  if (pct < 20) return "#DC2626";
  if (pct < 45) return "#D97706";
  return "#059669";
}

export const TaskbarQuickSwitcherPopover: React.FC = () => {
  const env = useAppEnvironment();
  const store = useScopedStore(() => createAIHubStore(env));
  const {
    snapshot: snap,
    loading,
    refreshingAll,
    busySwitchKey,
    hiddenPlatforms,
    currentFirst,
    tabFilters,
  } = useStore(
    store,
    useShallow((s) => ({
      snapshot: s.snapshot,
      loading: s.loading,
      refreshingAll: s.refreshingAll,
      busySwitchKey: s.busySwitchKey,
      hiddenPlatforms: s.hiddenPlatforms,
      currentFirst: s.currentFirst,
      tabFilters: s.tabFilters,
    })),
  );
  const [platform, setPlatform] = useState<AIPlatformId>(readInitialPlatform);
  const [nowMs, setNowMs] = useState(() => Date.now());
  const [userPickedPlatform, setUserPickedPlatform] = useState(false);

  useTraceSyncOnWindowActivate(env.traceManager);

  useEffect(() => {
    const timer = setInterval(() => setNowMs(Date.now()), 30_000);
    const onKeyDown = (ev: KeyboardEvent) => {
      if (ev.key === "Escape" && !ev.defaultPrevented) {
        if (document.querySelector('[data-testid="popover-platform-overflow-panel"]')) return;
        window.close();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    const unsubPlatform = env.backend.subscribe("aihub.popoverPlatform", (raw) => {
      const p = (raw as { platform?: string } | null)?.platform?.toLowerCase();
      if (p && (AIHubPlatformIds as readonly string[]).includes(p)) {
        setUserPickedPlatform(true);
        setPlatform(p as AIPlatformId);
      }
      if (typeof env.traceManager.hydrateFromBackend === "function") {
        void env.traceManager.hydrateFromBackend();
      }
    });
    return () => {
      clearInterval(timer);
      window.removeEventListener("keydown", onKeyDown);
      unsubPlatform();
    };
  }, [env]);

  const privacy = snap?.settings.privacyMode ?? false;
  const activeIds = snap?.activeAccountIds ?? {};

  const platformCounts = useMemo<Record<AIPlatformId, number>>(
    () => ({
      codex: snap?.codexAccounts.length ?? 0,
      antigravity: snap?.antigravityAccounts.length ?? 0,
      workbuddy: snap?.workBuddyAccounts.length ?? 0,
      trae: snap?.traeAccounts?.length ?? 0,
      qoder: snap?.qoderAccounts?.length ?? 0,
      kiro: snap?.kiroAccounts?.length ?? 0,
      cursor: snap?.cursorAccounts?.length ?? 0,
    }),
    [snap],
  );

  // 若初始默认平台无账号，自动定位到第一个有账号的平台
  useEffect(() => {
    if (!snap || userPickedPlatform) return;
    if (platformCounts[platform] > 0) return;
    const firstNonEmpty = AIHubPlatformIds.find((id) => platformCounts[id] > 0);
    if (firstNonEmpty) {
      setPlatform(firstNonEmpty);
    }
  }, [snap, platform, platformCounts, userPickedPlatform]);

  const activeCodex = snap?.codexAccounts.find((a) => a.id === activeIds.codex);
  const activeAG = snap?.antigravityAccounts.find((a) => a.id === activeIds.antigravity);
  const activeWB = snap?.workBuddyAccounts.find((a) => a.id === activeIds.workbuddy);
  const activeTrae = (snap?.traeAccounts ?? []).find((a) => a.id === activeIds.trae);
  const activeQoder = (snap?.qoderAccounts ?? []).find((a) => a.id === activeIds.qoder);
  const activeKiro = (snap?.kiroAccounts ?? []).find((a) => a.id === activeIds.kiro);
  const activeCursor = (snap?.cursorAccounts ?? []).find((a) => a.id === activeIds.cursor);

  const usagePlatforms = useMemo<readonly AIPlatformId[]>(() => [platform], [platform]);
  const platformUsage = usePlatformUsage(env, usagePlatforms);

  const activeUsageMeta = useMemo<{
    readonly accountId: string;
    readonly tier: string;
    readonly fallbackKey: string;
  } | null>(() => {
    switch (platform) {
      case "antigravity":
        if (!activeAG) return null;
        return {
          accountId: activeAG.id,
          tier: formatAntigravityTier(activeAG.quota?.subscriptionTier),
          fallbackKey: activeAG.email || activeAG.id,
        };
      case "codex":
        if (!activeCodex) return null;
        return {
          accountId: activeCodex.id,
          tier: (activeCodex.planType || (activeCodex.authMode === "apikey" ? "API KEY" : "FREE")).toUpperCase(),
          fallbackKey: activeCodex.email || activeCodex.displayName || activeCodex.id,
        };
      case "workbuddy":
        if (!activeWB) return null;
        return {
          accountId: activeWB.id,
          tier: activeWB.quota?.planLabel || "FREE",
          fallbackKey: activeWB.email || activeWB.uid || activeWB.nickname || activeWB.id,
        };
      case "trae":
        if (!activeTrae) return null;
        return {
          accountId: activeTrae.id,
          tier: activeTrae.quota?.planLabel || activeTrae.planType || "FREE",
          fallbackKey: activeTrae.email || activeTrae.userId || activeTrae.id,
        };
      case "qoder":
        if (!activeQoder) return null;
        return {
          accountId: activeQoder.id,
          tier: activeQoder.quota?.planTag || activeQoder.planType || "FREE",
          fallbackKey: activeQoder.email || activeQoder.displayName || activeQoder.userId || activeQoder.id,
        };
      case "kiro":
        if (!activeKiro) return null;
        return {
          accountId: activeKiro.id,
          tier: activeKiro.quota?.planName || activeKiro.quota?.planTier || "FREE",
          fallbackKey: activeKiro.email || activeKiro.userId || activeKiro.id,
        };
      case "cursor":
        if (!activeCursor) return null;
        return {
          accountId: activeCursor.id,
          tier: activeCursor.quota?.planLabel || activeCursor.quota?.planBadge || activeCursor.membershipType || "FREE",
          fallbackKey: activeCursor.email || activeCursor.name || activeCursor.authId || activeCursor.id,
        };
    }
  }, [platform, activeAG, activeCodex, activeWB, activeTrae, activeQoder, activeKiro, activeCursor]);

  const activeUsageSummary = activeUsageMeta
    ? platformUsage.summariesByPlatform[platform]?.[activeUsageMeta.accountId]
    : undefined;

  const platformTabFilter = tabFilters[platform];
  const quickView = useMemo(
    () =>
      resolvePlatformQuickView(snap, platform, {
        tabFilter: platformTabFilter,
        currentFirst,
        privacyMode: privacy,
        nowMs,
      }),
    [snap, platform, platformTabFilter, currentFirst, privacy, nowMs],
  );
  const recInfo = quickView.recommended;
  const accountRows = quickView.accountRows;

  const switchingRec = recInfo ? busySwitchKey === `${platform}:${recInfo.id}` : false;
  const refreshing = Boolean(refreshingAll);
  const initialLoading = !snap && loading;
  const loadFailed = !snap && !loading;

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
      {/* 一行式胶囊平台切换 + [⊞] 平台外露管理 + 工具图标组 */}
      <PopoverPlatformHeader
        activePlatform={platform}
        hiddenPlatforms={hiddenPlatforms}
        platformCounts={platformCounts}
        initialLoading={initialLoading}
        refreshing={refreshing}
        onSelectPlatform={(pid) => {
          setUserPickedPlatform(true);
          setPlatform(pid);
          void env.backend.call("aihub.selectTaskbarPlatform", { platform: pid }).catch(() => {});
        }}
        onTogglePlatformHidden={(pid) => store.getState().togglePlatformHidden(pid)}
        onSetVisiblePlatformCount={(count) => store.getState().setVisiblePlatformCount(count)}
        onShowAllPlatforms={() => store.getState().setHiddenPlatforms([])}
        onRefresh={() => {
          void store.getState().refreshAll(platform, true, quickView.visibleKeys);
          void platformUsage.refreshPlatform(platform, true);
        }}
        onOpenMainWindow={() => void env.backend.call("aihub.focusMainWindow", {}).catch(() => {})}
        onClose={() => window.close()}
      />

      {/* 主体：首屏骨架 / 失败重试 / 真实配额与账号列表 */}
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
            onClick={() => void store.getState().load()}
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
          {platform === "codex" &&
            (activeCodex ? (
              <FloatingCodexBody account={activeCodex} privacy={privacy} nowMs={nowMs} />
            ) : (
              <EmptyFloatingBody label="暂无激活的 Codex 账号" />
            ))}
          {platform === "antigravity" &&
            (activeAG ? (
              <FloatingAGBody account={activeAG} privacy={privacy} nowMs={nowMs} />
            ) : (
              <EmptyFloatingBody label="暂无激活的 Antigravity 账号" />
            ))}
          {platform === "workbuddy" &&
            (activeWB ? (
              <FloatingWBBody account={activeWB} privacy={privacy} />
            ) : (
              <EmptyFloatingBody label="暂无激活的 WorkBuddy 账号" />
            ))}
          {platform === "trae" &&
            (activeTrae ? (
              <FloatingTraeBody account={activeTrae} privacy={privacy} nowMs={nowMs} />
            ) : (
              <EmptyFloatingBody label="暂无激活的 Trae 账号" />
            ))}
          {platform === "qoder" &&
            (activeQoder ? (
              <FloatingQoderBody account={activeQoder} privacy={privacy} nowMs={nowMs} />
            ) : (
              <EmptyFloatingBody label="暂无激活的 Qoder 账号" />
            ))}
          {platform === "kiro" &&
            (activeKiro ? (
              <FloatingKiroBody account={activeKiro} privacy={privacy} nowMs={nowMs} />
            ) : (
              <EmptyFloatingBody label="暂无激活的 Kiro 账号" />
            ))}
          {platform === "cursor" &&
            (activeCursor ? (
              <FloatingCursorBody account={activeCursor} privacy={privacy} nowMs={nowMs} />
            ) : (
              <EmptyFloatingBody label="暂无激活的 Cursor 账号" />
            ))}
          {activeUsageMeta && (
            <PlatformUsageStrip
              platform={platform}
              accountId={activeUsageMeta.accountId}
              tier={activeUsageMeta.tier}
              summary={activeUsageSummary}
              currency={platformUsage.currency}
              fxRate={platformUsage.fxRate}
              testId={`popover-usage-strip-${platform}-${activeUsageMeta.accountId}`}
              onOpenUsage={() =>
                void openPlatformUsageWindow(
                  env,
                  platform,
                  activeUsageSummary?.accountKey || activeUsageMeta.fallbackKey,
                  "overview",
                )
              }
            />
          )}
        </div>

        {/* 一键推荐切号条（与主窗总览 & 悬浮小窗完全同源） */}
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
              <div className="flex items-center gap-1.5 text-[10px] font-semibold" style={{ color: "var(--mote-accent)" }}>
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
                {recInfo.tier && <MoteBadge tone={planBadgeTone(recInfo.tier)}>{recInfo.tier}</MoteBadge>}
              </div>
              <div className="truncate font-mono text-[10px]" style={{ color: "var(--mote-text-secondary)" }}>
                {recInfo.reason}
              </div>
            </div>
            <MoteButton
              size="sm"
              variant="primary"
              data-testid="popover-switch-recommended"
              disabled={switchingRec}
              icon={switchingRec ? <Loader2 size={11} className="animate-spin" /> : <Play size={10} />}
              onClick={() => void store.getState().switchAccount(platform, recInfo.id, { trigger: "floating" })}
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

        {/* 快捷账号列表（单击直切，严格遵循主窗筛选与排序） */}
        <div className="flex flex-col gap-1">
          <div className="flex items-center justify-between px-0.5 text-[10.5px] font-medium" style={{ color: "var(--mote-text-tertiary)" }}>
            <span className="inline-flex items-center gap-1">
              <span>点击账号立即切换</span>
              {quickView.filterScoped && (
                <span
                  className="rounded px-1 py-[0.5px] text-[9.5px]"
                  style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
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
              style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-tertiary)" }}
            >
              {quickView.filterScoped ? "当前筛选范围内暂无匹配账号" : "尚未添加该平台账号"}
            </div>
          ) : (
            accountRows.map((row) => {
              const busy = busySwitchKey === `${platform}:${row.id}`;
              return (
                <button
                  key={row.id}
                  type="button"
                  data-testid={`popover-account-${row.id}`}
                  disabled={busy || row.active}
                  onClick={() => void store.getState().switchAccount(platform, row.id, { trigger: "floating" })}
                  className="flex w-full items-center justify-between gap-2 rounded-[9px] px-2.5 py-2 text-left cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)] disabled:cursor-default"
                  style={{
                    backgroundColor: row.active ? "var(--mote-surface-subtle)" : "transparent",
                    border: row.active ? "1px solid var(--mote-border)" : "1px solid transparent",
                  }}
                >
                  <div className="flex min-w-0 items-center gap-2">
                    <span
                      className="inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-full"
                      style={{
                        backgroundColor: row.active ? "rgba(16,185,129,0.16)" : "var(--mote-surface-subtle)",
                        color: row.active ? "#059669" : "var(--mote-text-tertiary)",
                      }}
                    >
                      {busy ? <Loader2 size={10} className="animate-spin" /> : row.active ? <Check size={10} strokeWidth={2.8} /> : <Play size={8} />}
                    </span>
                    <div className="min-w-0">
                      <div className="flex items-center gap-1.5">
                        <span className="truncate text-[11.5px] font-medium">{row.label}</span>
                        {row.plan && <MoteBadge tone={planBadgeTone(row.plan)}>{row.plan}</MoteBadge>}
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
