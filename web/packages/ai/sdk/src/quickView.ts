import { useEffect } from "react";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import {
  filterAccountProjections,
  hasActiveAccountFilter,
  type AccountTabFilterState,
} from "./filters";
import { maskIdentity } from "./formatters";
import type { GlobalAISettings, OverviewPlatformCard } from "./types";

export const DefaultGlobalAISettings: GlobalAISettings = {
  restartOnSwitch: true,
  privacyMode: false,
  customClientPaths: {},
  displayCurrency: "USD",
  pricingMode: "standard",
  refreshStrategy: {
    mode: "hybrid",
    activeRefreshMinutes: 0,
    autoRefreshMinutes: 30,
    autoRefreshSeconds: 0,
    foregroundRefreshEnabled: true,
    quietHoursEnabled: false,
    quietHoursStart: "00:00",
    quietHoursEnd: "07:00",
    resetDueAutoVerify: true,
    localPollSeconds: 20,
    budgetSourceMode: "auto",
    floorClampPct: 1,
    crossResetVirtualAnchor: true,
    remoteGapAntiPollution: true,
    lowQuotaPreGuardVerify: true,
    localCalcDebugLog: false,
    platformAutoRefresh: {},
    platformLiveProjection: {},
  },
  autoBackup: {
    enabled: false,
    intervalHours: 24,
    retentionDays: 15,
    maxCount: 20,
    format: "vault",
  },
  wakeupRiskAccepted: false,
};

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
  readonly tabFilter?: AccountTabFilterState;
  readonly currentFirst?: boolean;
  readonly privacyMode: boolean;
}

export interface PlatformQuickViewModel {
  readonly platform: string;
  readonly totalCount: number;
  readonly scopedCount: number;
  readonly filterScoped: boolean;
  readonly visibleKeys: readonly string[];
  readonly recommended: UnifiedRecommendedAccount | null;
  readonly emptyRecommendationHint: string;
  readonly accountRows: readonly QuickSwitcherAccountRow[];
}

function resolveEmptyHint(filterScoped: boolean, totalCount: number): string {
  if (filterScoped) return "当前筛选范围内暂无更优备用账号";
  if (totalCount <= 1) return "添加更多备用账号即可启用智能推荐";
  return "当前账号已是可用池内最优余量";
}

export function resolvePlatformQuickView(
  card: OverviewPlatformCard,
  opts: PlatformQuickViewOptions,
): PlatformQuickViewModel {
  const { tabFilter, currentFirst = false, privacyMode } = opts;
  const filterScoped = Boolean(tabFilter && hasActiveAccountFilter(tabFilter));
  const scoped = tabFilter
    ? filterAccountProjections(card.accounts, tabFilter, {
        activeAccountId: card.activeAccountId,
        currentFirst,
      })
    : [...card.accounts];

  const activeId = card.activeAccountId ?? "";
  const activeProj = card.accounts.find((a) => a.id === activeId);
  const activeScore = activeProj?.score ?? -1;

  // 在筛选范围内挑选最优推荐备号（优先高于当前号得分的可用健康号）
  const candidates = scoped.filter((a) => a.id !== activeId && a.canSwitch && a.health !== "reauth" && a.health !== "abnormal");
  const sortedCandidates = [...candidates].sort((a, b) => b.score - a.score);
  const best = sortedCandidates[0];
  let recommended: UnifiedRecommendedAccount | null = null;
  if (best && (best.score > activeScore || !activeProj || activeProj.health === "low" || activeProj.health === "reauth")) {
    recommended = {
      id: best.id,
      label: maskIdentity(best.title, privacyMode),
      tier: best.planLabel,
      reason: best.recommendReason || best.primaryMetric || "余量最优",
    };
  } else if (!filterScoped && card.summary.recommended && card.summary.recommended.id !== activeId) {
    const rec = card.summary.recommended;
    recommended = {
      id: rec.id,
      label: maskIdentity(rec.title, privacyMode),
      tier: rec.planLabel,
      reason: rec.recommendReason || rec.primaryMetric || "余量最优",
    };
  }

  const accountRows: QuickSwitcherAccountRow[] = scoped.map((a) => ({
    id: a.id,
    label: maskIdentity(a.title, privacyMode),
    plan: a.planLabel || undefined,
    quotaSummary: a.primaryMetric || a.secondaryMetric || "待刷新",
    pct: typeof a.remainingPct === "number" ? a.remainingPct : null,
    active: a.id === activeId,
  }));

  return {
    platform: card.descriptor.id,
    totalCount: card.accounts.length,
    scopedCount: scoped.length,
    filterScoped,
    visibleKeys: scoped.map((a) => `${card.descriptor.id}:${a.id}`),
    recommended,
    emptyRecommendationHint: resolveEmptyHint(filterScoped, card.accounts.length),
    accountRows,
  };
}

/**
 * 窗口重新获得焦点或回到前台时，从后端同步 OperationTrace 持久化键（保障主窗口与任务栏浮窗实时一致）。
 */
export function useTraceSyncOnWindowActivate(
  env: AppEnvironment,
  onSynced?: () => void,
): void {
  useEffect(() => {
    const sync = () => {
      void env.traceManager
        .hydrateFromBackend()
        .then(() => onSynced?.())
        .catch(() => {});
    };
    const onVis = () => {
      if (document.visibilityState === "visible") sync();
    };
    window.addEventListener("focus", sync);
    document.addEventListener("visibilitychange", onVis);
    return () => {
      window.removeEventListener("focus", sync);
      document.removeEventListener("visibilitychange", onVis);
    };
  }, [env.traceManager, onSynced]);
}
