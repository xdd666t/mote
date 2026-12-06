import type {
  AIHubSnapshot,
  AIPlatformId,
  AntigravityQuotaBucket,
  CodexQuota,
  LiveQuotaWindowMeta,
} from "./types";
import { formatRemainingDuration } from "./platformMeta";
import { formatUsageMoney, predictionSourceLabel } from "./usage/formatters";

export interface EffectiveWindowQuota {
  readonly percentage: number;
  readonly rawPercentage: number;
  readonly expiredReset: boolean;
  readonly predictedRestored: boolean;
  readonly resetLabel: string;
  readonly live?: LiveQuotaWindowMeta;
}

export function resolveEffectiveWindow(
  rawPct: number,
  resetAt: number | undefined,
  nowMs: number,
  exhausted = false,
  live?: LiveQuotaWindowMeta,
): EffectiveWindowQuota {
  const clamped = Math.max(0, Math.min(100, Math.round(rawPct)));
  if (resetAt && resetAt > 0 && nowMs > 0 && resetAt <= nowMs) {
    // 若后端已基于重置点开启新周期虚拟满血起点并扣减本地新消耗，保留实时扣减结果而非拽回 100%
    if (live?.anchorFromReset && live.projected) {
      return {
        percentage: clamped,
        rawPercentage: clamped,
        expiredReset: true,
        predictedRestored: false,
        resetLabel: "新周期估算 · 待同步",
        live,
      };
    }
    // 重置时间已过：前端即时预测窗口已恢复，避免继续误标 0% 红色“已耗尽”
    return {
      percentage: clamped < 100 ? 100 : clamped,
      rawPercentage: clamped,
      expiredReset: true,
      predictedRestored: clamped < 100,
      resetLabel: "已到重置点 · 待同步",
      live,
    };
  }
  if (resetAt && resetAt > nowMs) {
    return {
      percentage: clamped,
      rawPercentage: clamped,
      expiredReset: false,
      predictedRestored: false,
      resetLabel: `${formatRemainingDuration(resetAt, nowMs)}后重置`,
      live,
    };
  }
  return {
    percentage: clamped,
    rawPercentage: clamped,
    expiredReset: false,
    predictedRestored: false,
    resetLabel: exhausted || clamped <= 0 ? "已耗尽" : "正常",
    live,
  };
}

function formatClockHHMM(tsMs: number | undefined): string {
  if (!tsMs || tsMs <= 0) return "";
  const d = new Date(tsMs);
  if (Number.isNaN(d.getTime())) return "";
  const hh = String(d.getHours()).padStart(2, "0");
  const mm = String(d.getMinutes()).padStart(2, "0");
  return `${hh}:${mm}`;
}

export function formatLiveReconcileBrief(live: LiveQuotaWindowMeta | undefined): string | null {
  if (!live || !live.lastReconciledAtMs || !live.lastReconcileKind) return null;
  const delta = live.lastCorrectionDeltaPct ?? 0;
  const sign = delta > 0 ? "+" : "";
  const deltaText = `${sign}${delta.toFixed(1)}%`;
  switch (live.lastReconcileKind) {
    case "remote_gap":
      return `上次校验：对齐跨端消耗 (${deltaText})`;
    case "suspected_remote_gap":
      return `上次校验：发现并发跨端消耗 (${deltaText})，已隔离防污染`;
    case "reset_aligned":
      return "上次校验：新周期已对齐";
    case "aligned":
      return Math.abs(delta) < 0.2 ? "上次校验：与远端精确一致" : `上次校验：偏差 ${deltaText} 已对齐`;
    default:
      return null;
  }
}

export function formatLiveQuotaTooltip(
  live: LiveQuotaWindowMeta | undefined,
  currency = "USD",
  fxRate = 1,
): string | undefined {
  if (!live) return undefined;
  const parts: string[] = [];
  if (live.projected) {
    const anchorClock = formatClockHHMM(live.anchorAtMs);
    const baseLabel = live.anchorFromReset
      ? `重置点满血起算 ${live.anchorPercentage}%${anchorClock ? ` (${anchorClock})` : ""}`
      : `远端基准 ${live.anchorPercentage}%${anchorClock ? ` (${anchorClock})` : ""}`;
    parts.push(baseLabel);
    parts.push(
      `本机新增 -${live.estimatedDropPct.toFixed(1)}% (${formatUsageMoney(live.deltaCostUsd, currency, fxRate)} / ${live.deltaRequests}次)`,
    );
    if (live.budgetUsd > 0) {
      parts.push(
        `容量基准 ${formatUsageMoney(live.budgetUsd, currency, fxRate, true)} (${predictionSourceLabel(live.budgetSource, live.budgetConfidence)})`,
      );
    }
    if (live.floorClamped) {
      parts.push("已达本地估算 1% 封底，待远端核验");
    }
  }
  const rec = formatLiveReconcileBrief(live);
  if (rec) {
    parts.push(rec);
  }
  return parts.length > 0 ? parts.join(" · ") : undefined;
}

export interface EffectiveCodexQuota {
  readonly hourly: EffectiveWindowQuota | null;
  readonly weekly: EffectiveWindowQuota | null;
  readonly minPercentage: number;
  readonly anyExpired: boolean;
}

export function getEffectiveCodexQuota(
  q: CodexQuota | undefined,
  nowMs: number,
): EffectiveCodexQuota | null {
  if (!q || (!q.hourlyPresent && !q.weeklyPresent)) return null;
  const hourly = q.hourlyPresent
    ? resolveEffectiveWindow(q.hourlyPercentage, q.hourlyResetAt, nowMs, q.hourlyPercentage <= 0, q.hourlyLive)
    : null;
  const weekly = q.weeklyPresent
    ? resolveEffectiveWindow(q.weeklyPercentage, q.weeklyResetAt, nowMs, q.weeklyPercentage <= 0, q.weeklyLive)
    : null;
  const vals: number[] = [];
  if (hourly) vals.push(hourly.percentage);
  if (weekly) vals.push(weekly.percentage);
  return {
    hourly,
    weekly,
    minPercentage: vals.length > 0 ? Math.min(...vals) : -1,
    anyExpired: Boolean(hourly?.expiredReset || weekly?.expiredReset),
  };
}

export interface EffectiveAntigravityBucket {
  readonly bucket: AntigravityQuotaBucket;
  readonly effective: EffectiveWindowQuota;
}

export interface EffectiveAntigravityQuota {
  readonly buckets: readonly EffectiveAntigravityBucket[];
  readonly minPercentage: number;
  readonly anyExpired: boolean;
}

export function getEffectiveAntigravityQuota(
  buckets: readonly AntigravityQuotaBucket[] | undefined,
  nowMs: number,
): EffectiveAntigravityQuota {
  if (!buckets || buckets.length === 0) {
    return { buckets: [], minPercentage: -1, anyExpired: false };
  }
  const items = buckets.map((bucket) => ({
    bucket,
    effective: resolveEffectiveWindow(bucket.percentage, bucket.resetAt, nowMs, bucket.exhausted, bucket.live),
  }));
  return {
    buckets: items,
    minPercentage: Math.min(...items.map((x) => x.effective.percentage)),
    anyExpired: items.some((x) => x.effective.expiredReset),
  };
}

export interface ResetExpiredTarget {
  readonly platform: AIPlatformId;
  readonly id: string;
}

/**
 * 收集重置倒计时已经归零、需要静默向远端补刷真实配额的账号。
 */
export function collectResetExpiredTargets(
  snap: AIHubSnapshot | null,
  nowMs: number,
): ResetExpiredTarget[] {
  if (!snap || nowMs <= 0) return [];
  const targets: ResetExpiredTarget[] = [];
  for (const a of snap.codexAccounts) {
    if (a.authMode === "apikey" || a.disabled || a.requiresReauth || a.deviceRestricted) continue;
    const eff = getEffectiveCodexQuota(a.quota, nowMs);
    if (eff?.anyExpired) {
      targets.push({ platform: "codex", id: a.id });
    }
  }
  for (const a of snap.antigravityAccounts) {
    if (a.disabled || a.requiresReauth || a.pendingOAuth || a.quota?.isForbidden) continue;
    const eff = getEffectiveAntigravityQuota(a.quota?.buckets, nowMs);
    if (eff.anyExpired) {
      targets.push({ platform: "antigravity", id: a.id });
    }
  }
  return targets;
}
