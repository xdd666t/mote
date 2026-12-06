import { useEffect } from "react";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import type {
  AIHubSnapshot,
  AIPlatformId,
  AntigravityAccountRecord,
  CodexAccountRecord,
  CursorAccountRecord,
  KiroAccountRecord,
  QoderAccountRecord,
  RegionFilterValue,
  TraeAccountRecord,
  WorkBuddyAccountRecord,
} from "./types";
import type { AIHubTabFilterState } from "./AIHubState";
import {
  filterAndSortAntigravity,
  filterAndSortCodex,
  filterAndSortCursor,
  filterAndSortKiro,
  filterAndSortQoder,
  filterAndSortTrae,
  filterAndSortWorkBuddy,
  type AccountFilterCriteria,
} from "./accountFilters";
import {
  pickRecommendedAntigravity,
  pickRecommendedCodex,
  pickRecommendedCursor,
  pickRecommendedKiro,
  pickRecommendedQoder,
  pickRecommendedTrae,
  pickRecommendedWorkBuddy,
} from "./accountRecommendations";
import { formatAntigravityTier, formatCredits, maskIdentity } from "./platformMeta";
import { getEffectiveAntigravityQuota, getEffectiveCodexQuota } from "./quotaEffective";

export interface UnifiedRecommendedAccount {
  readonly id: string;
  readonly label: string;
  readonly tier: string;
  readonly reason: string;
}

export interface QuickSwitcherAccountRow {
  readonly id: string;
  readonly label: string;
  readonly plan?: string;
  readonly quotaSummary: string;
  readonly pct: number | null;
  readonly active: boolean;
}

export interface PlatformQuickViewOptions {
  readonly tabFilter?: AIHubTabFilterState;
  readonly regionFilter?: RegionFilterValue;
  readonly currentFirst?: boolean;
  readonly privacyMode: boolean;
  readonly nowMs: number;
}

export interface PlatformQuickViewModel {
  readonly platform: AIPlatformId;
  readonly totalCount: number;
  readonly scopedCount: number;
  readonly filterScoped: boolean;
  readonly visibleKeys: readonly string[];
  readonly recommended: UnifiedRecommendedAccount | null;
  readonly emptyRecommendationHint: string;
  readonly accountRows: readonly QuickSwitcherAccountRow[];
}

export function hasActiveTabFilter(
  filter: AIHubTabFilterState | undefined,
  regionFilter: RegionFilterValue = "all",
): boolean {
  if (regionFilter !== "all") return true;
  if (!filter) return false;
  return Boolean(
    filter.searchQuery.trim() ||
      filter.groupFilters.length > 0 ||
      filter.tierFilters.length > 0 ||
      filter.healthFilters.length > 0 ||
      filter.tagFilters.length > 0,
  );
}

function buildFilterCriteria(
  tabFilter: AIHubTabFilterState | undefined,
  activeAccountId: string | undefined,
  currentFirst: boolean,
  nowMs: number,
): AccountFilterCriteria {
  return {
    keyword: tabFilter?.searchQuery ?? "",
    groupFilters: tabFilter?.groupFilters ?? [],
    tierFilters: tabFilter?.tierFilters ?? [],
    healthFilters: tabFilter?.healthFilters ?? [],
    tagFilters: tabFilter?.tagFilters ?? [],
    sortBy: tabFilter?.sortBy ?? "manual",
    currentFirst,
    activeAccountId,
    nowMs,
  };
}

function resolveEmptyHint(filterScoped: boolean, totalCount: number): string {
  if (filterScoped) return "当前筛选范围内暂无更优备用账号";
  if (totalCount <= 1) return "添加更多备用账号即可启用智能推荐";
  return "当前账号已是可用池内最优余量";
}

function buildCodexRows(
  accounts: readonly CodexAccountRecord[],
  activeId: string,
  privacy: boolean,
  nowMs: number,
): QuickSwitcherAccountRow[] {
  return accounts.map((a) => {
    const eff = getEffectiveCodexQuota(a.quota, nowMs);
    const summary =
      a.authMode === "apikey"
        ? "API Key"
        : eff
          ? [eff.hourly && `5h ${eff.hourly.percentage}%`, eff.weekly && `7d ${eff.weekly.percentage}%`]
              .filter(Boolean)
              .join(" · ")
          : "待刷新";
    return {
      id: a.id,
      label: maskIdentity(a.displayName || a.email, privacy),
      plan: (a.planType || (a.authMode === "apikey" ? "API" : "")).toUpperCase() || undefined,
      quotaSummary: summary,
      pct: eff?.hourly?.percentage ?? eff?.weekly?.percentage ?? null,
      active: a.id === activeId,
    };
  });
}

function buildAGRows(
  accounts: readonly AntigravityAccountRecord[],
  activeId: string,
  privacy: boolean,
  nowMs: number,
): QuickSwitcherAccountRow[] {
  return accounts.map((a) => {
    const eff = getEffectiveAntigravityQuota(a.quota?.buckets, nowMs);
    let min5h: number | null = null;
    let minWk: number | null = null;
    for (const b of eff.buckets) {
      const k = `${b.bucket.key} ${b.bucket.label}`.toLowerCase();
      if (k.includes("5h")) {
        min5h = min5h === null ? b.effective.percentage : Math.min(min5h, b.effective.percentage);
      } else if (k.includes("weekly") || k.includes("7d")) {
        minWk = minWk === null ? b.effective.percentage : Math.min(minWk, b.effective.percentage);
      }
    }
    const minPct = eff.buckets.length > 0 ? Math.min(...eff.buckets.map((b) => b.effective.percentage)) : null;
    const summary =
      min5h !== null || minWk !== null
        ? [min5h !== null && `5h ${min5h}%`, minWk !== null && `7d ${minWk}%`].filter(Boolean).join(" · ")
        : minPct !== null
          ? `余 ${minPct}%`
          : "待刷新";
    return {
      id: a.id,
      label: maskIdentity(a.email || a.displayName, privacy),
      plan: a.quota?.subscriptionTier ? formatAntigravityTier(a.quota.subscriptionTier) : undefined,
      quotaSummary: summary,
      pct: min5h ?? minPct,
      active: a.id === activeId,
    };
  });
}

function buildWorkBuddyRows(
  accounts: readonly WorkBuddyAccountRecord[],
  activeId: string,
  privacy: boolean,
): QuickSwitcherAccountRow[] {
  return accounts.map((a) => {
    const q = a.quota;
    return {
      id: a.id,
      label: maskIdentity(a.nickname || a.email || a.uid, privacy),
      plan: q?.planLabel,
      quotaSummary: q?.unlimited ? "无限" : q?.hasTotalLeft ? `${formatCredits(q.totalLeft)} 积分` : "待刷新",
      pct: q?.unlimited ? 100 : q?.hasTotalLeft ? (q.totalLeft < 50 ? 15 : 85) : null,
      active: a.id === activeId,
    };
  });
}

function buildTraeRows(
  accounts: readonly TraeAccountRecord[],
  activeId: string,
  privacy: boolean,
): QuickSwitcherAccountRow[] {
  return accounts.map((a) => {
    const q = a.quota;
    return {
      id: a.id,
      label: maskIdentity(a.nickname || a.email || a.userId, privacy),
      plan: (q?.planLabel || a.planType || "").toUpperCase() || undefined,
      quotaSummary: q?.creditsUnlimited ? "无限" : q?.hasUsage ? `余 ${q.remainingPercent}%` : "待刷新",
      pct: q?.creditsUnlimited ? 100 : q?.hasUsage ? q.remainingPercent : null,
      active: a.id === activeId,
    };
  });
}

function buildQoderRows(
  accounts: readonly QoderAccountRecord[],
  activeId: string,
  privacy: boolean,
): QuickSwitcherAccountRow[] {
  return accounts.map((a) => {
    const q = a.quota;
    return {
      id: a.id,
      label: maskIdentity(a.displayName || a.email || a.userId, privacy),
      plan: (q?.planTag || a.planType || "").toUpperCase() || undefined,
      quotaSummary: q?.hasUsage ? `余 ${q.remainingPercent}%` : "待刷新",
      pct: q?.hasUsage ? q.remainingPercent : null,
      active: a.id === activeId,
    };
  });
}

function buildKiroRows(
  accounts: readonly KiroAccountRecord[],
  activeId: string,
  privacy: boolean,
): QuickSwitcherAccountRow[] {
  return accounts.map((a) => {
    const q = a.quota;
    return {
      id: a.id,
      label: maskIdentity(a.email || a.userId, privacy),
      quotaSummary: q?.hasCredits ? `余 ${q.remainingPercent}%` : "待刷新",
      pct: q?.hasCredits ? q.remainingPercent : null,
      active: a.id === activeId,
    };
  });
}

function buildCursorRows(
  accounts: readonly CursorAccountRecord[],
  activeId: string,
  privacy: boolean,
): QuickSwitcherAccountRow[] {
  return accounts.map((a) => {
    const q = a.quota;
    return {
      id: a.id,
      label: maskIdentity(a.email || a.name || a.authId, privacy),
      quotaSummary: q?.isUnlimited ? "无限" : q?.hasUsage ? `余 ${q.remainingPercent}%` : "待刷新",
      pct: q?.isUnlimited ? 100 : q?.hasUsage ? q.remainingPercent : null,
      active: a.id === activeId,
    };
  });
}

/**
 * 软件主窗（总览页）、任务栏网速/额度快捷弹窗与独立悬浮小窗三端共用的单源解析器：
 * 统一按当前平台持久化筛选与排序条件收敛可见账号池、推荐切换账号与展示行。
 */
export function resolvePlatformQuickView(
  snapshot: AIHubSnapshot | null,
  platform: AIPlatformId,
  opts: PlatformQuickViewOptions,
): PlatformQuickViewModel {
  const regionFilter = platform === "trae" || platform === "qoder" ? (opts.regionFilter ?? "all") : "all";
  const filterScoped = hasActiveTabFilter(opts.tabFilter, regionFilter);
  if (!snapshot) {
    return {
      platform,
      totalCount: 0,
      scopedCount: 0,
      filterScoped,
      visibleKeys: [],
      recommended: null,
      emptyRecommendationHint: resolveEmptyHint(filterScoped, 0),
      accountRows: [],
    };
  }

  const activeId = snapshot.activeAccountIds?.[platform] ?? "";
  const criteria = buildFilterCriteria(opts.tabFilter, activeId || undefined, opts.currentFirst ?? true, opts.nowMs);
  const privacy = opts.privacyMode;

  switch (platform) {
    case "codex": {
      const all = snapshot.codexAccounts;
      const scoped = filterAndSortCodex(all, criteria);
      const rec = pickRecommendedCodex(scoped, activeId || undefined, opts.nowMs);
      return {
        platform,
        totalCount: all.length,
        scopedCount: scoped.length,
        filterScoped,
        visibleKeys: scoped.map((a) => `codex:${a.id}`),
        recommended: rec
          ? {
              id: rec.account.id,
              label: maskIdentity(rec.account.displayName || rec.account.email, privacy),
              tier: (rec.account.planType || (rec.account.authMode === "apikey" ? "API KEY" : "CHATGPT")).toUpperCase(),
              reason: rec.reason,
            }
          : null,
        emptyRecommendationHint: resolveEmptyHint(filterScoped, all.length),
        accountRows: buildCodexRows(scoped, activeId, privacy, opts.nowMs),
      };
    }
    case "antigravity": {
      const all = snapshot.antigravityAccounts;
      const scoped = filterAndSortAntigravity(all, criteria);
      const rec = pickRecommendedAntigravity(scoped, activeId || undefined, opts.nowMs);
      return {
        platform,
        totalCount: all.length,
        scopedCount: scoped.length,
        filterScoped,
        visibleKeys: scoped.map((a) => `antigravity:${a.id}`),
        recommended: rec
          ? {
              id: rec.account.id,
              label: maskIdentity(rec.account.email || rec.account.displayName, privacy),
              tier: formatAntigravityTier(rec.account.quota?.subscriptionTier),
              reason: rec.reason,
            }
          : null,
        emptyRecommendationHint: resolveEmptyHint(filterScoped, all.length),
        accountRows: buildAGRows(scoped, activeId, privacy, opts.nowMs),
      };
    }
    case "workbuddy": {
      const all = snapshot.workBuddyAccounts;
      const scoped = filterAndSortWorkBuddy(all, criteria);
      const rec = pickRecommendedWorkBuddy(scoped, activeId || undefined);
      return {
        platform,
        totalCount: all.length,
        scopedCount: scoped.length,
        filterScoped,
        visibleKeys: scoped.map((a) => `workbuddy:${a.id}`),
        recommended: rec
          ? {
              id: rec.account.id,
              label: maskIdentity(rec.account.nickname || rec.account.email || rec.account.uid, privacy),
              tier: rec.account.quota?.planLabel || "待刷新",
              reason: rec.reason,
            }
          : null,
        emptyRecommendationHint: resolveEmptyHint(filterScoped, all.length),
        accountRows: buildWorkBuddyRows(scoped, activeId, privacy),
      };
    }
    case "trae": {
      const all = snapshot.traeAccounts ?? [];
      const scoped = filterAndSortTrae(all, { ...criteria, regionFilter });
      const rec = pickRecommendedTrae(scoped, activeId || undefined);
      return {
        platform,
        totalCount: all.length,
        scopedCount: scoped.length,
        filterScoped,
        visibleKeys: scoped.map((a) => `trae:${a.id}`),
        recommended: rec
          ? {
              id: rec.account.id,
              label: maskIdentity(rec.account.nickname || rec.account.email || rec.account.userId, privacy),
              tier: (rec.account.quota?.planLabel || rec.account.planType || "FREE").toUpperCase(),
              reason: rec.reason,
            }
          : null,
        emptyRecommendationHint: resolveEmptyHint(filterScoped, all.length),
        accountRows: buildTraeRows(scoped, activeId, privacy),
      };
    }
    case "qoder": {
      const all = snapshot.qoderAccounts ?? [];
      const scoped = filterAndSortQoder(all, { ...criteria, regionFilter });
      const rec = pickRecommendedQoder(scoped, activeId || undefined);
      return {
        platform,
        totalCount: all.length,
        scopedCount: scoped.length,
        filterScoped,
        visibleKeys: scoped.map((a) => `qoder:${a.id}`),
        recommended: rec
          ? {
              id: rec.account.id,
              label: maskIdentity(rec.account.displayName || rec.account.email || rec.account.userId, privacy),
              tier: (rec.account.quota?.planTag || rec.account.planType || "FREE").toUpperCase(),
              reason: rec.reason,
            }
          : null,
        emptyRecommendationHint: resolveEmptyHint(filterScoped, all.length),
        accountRows: buildQoderRows(scoped, activeId, privacy),
      };
    }
    case "kiro": {
      const all = snapshot.kiroAccounts ?? [];
      const scoped = filterAndSortKiro(all, criteria);
      const rec = pickRecommendedKiro(scoped, activeId || undefined);
      return {
        platform,
        totalCount: all.length,
        scopedCount: scoped.length,
        filterScoped,
        visibleKeys: scoped.map((a) => `kiro:${a.id}`),
        recommended: rec
          ? {
              id: rec.account.id,
              label: maskIdentity(rec.account.email || rec.account.userId, privacy),
              tier: (rec.account.quota?.planName || rec.account.quota?.planTier || "FREE").toUpperCase(),
              reason: rec.reason,
            }
          : null,
        emptyRecommendationHint: resolveEmptyHint(filterScoped, all.length),
        accountRows: buildKiroRows(scoped, activeId, privacy),
      };
    }
    case "cursor": {
      const all = snapshot.cursorAccounts ?? [];
      const scoped = filterAndSortCursor(all, criteria);
      const rec = pickRecommendedCursor(scoped, activeId || undefined);
      return {
        platform,
        totalCount: all.length,
        scopedCount: scoped.length,
        filterScoped,
        visibleKeys: scoped.map((a) => `cursor:${a.id}`),
        recommended: rec
          ? {
              id: rec.account.id,
              label: maskIdentity(rec.account.email || rec.account.name || rec.account.authId, privacy),
              tier: (rec.account.quota?.planLabel || rec.account.quota?.planBadge || "FREE").toUpperCase(),
              reason: rec.reason,
            }
          : null,
        emptyRecommendationHint: resolveEmptyHint(filterScoped, all.length),
        accountRows: buildCursorRows(scoped, activeId, privacy),
      };
    }
  }
}

/**
 * 独立子窗口（任务栏快捷弹窗 / 悬浮小窗）在重新聚焦、显隐切换或跨窗写入 localStorage 时
 * 主动向后端回拉最新 OperationTrace，保证主窗修改筛选或排序后即时生效。
 */
export function useTraceSyncOnWindowActivate(traceManager: AppEnvironment["traceManager"]): void {
  useEffect(() => {
    const sync = () => {
      if (typeof traceManager.hydrateFromBackend === "function") {
        void traceManager.hydrateFromBackend();
      }
    };
    const onVisibility = () => {
      if (typeof document !== "undefined" && document.visibilityState === "visible") {
        sync();
      }
    };
    window.addEventListener("focus", sync);
    window.addEventListener("storage", sync);
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      window.removeEventListener("focus", sync);
      window.removeEventListener("storage", sync);
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [traceManager]);
}
