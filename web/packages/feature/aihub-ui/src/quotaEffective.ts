import type {
  AIHubSnapshot,
  AIPlatformId,
  AntigravityQuotaBucket,
  CodexQuota,
} from "@mote/domain";
import { formatRemainingDuration } from "./platformMeta";

export interface EffectiveWindowQuota {
  readonly percentage: number;
  readonly rawPercentage: number;
  readonly expiredReset: boolean;
  readonly predictedRestored: boolean;
  readonly resetLabel: string;
}

export function resolveEffectiveWindow(
  rawPct: number,
  resetAt: number | undefined,
  nowMs: number,
  exhausted = false,
): EffectiveWindowQuota {
  const clamped = Math.max(0, Math.min(100, Math.round(rawPct)));
  if (resetAt && resetAt > 0 && nowMs > 0 && resetAt <= nowMs) {
    // 重置时间已过：前端即时预测窗口已恢复，避免继续误标 0% 红色“已耗尽”
    return {
      percentage: clamped < 100 ? 100 : clamped,
      rawPercentage: clamped,
      expiredReset: true,
      predictedRestored: clamped < 100,
      resetLabel: "已到重置点 · 待同步",
    };
  }
  if (resetAt && resetAt > nowMs) {
    return {
      percentage: clamped,
      rawPercentage: clamped,
      expiredReset: false,
      predictedRestored: false,
      resetLabel: `${formatRemainingDuration(resetAt, nowMs)}后重置`,
    };
  }
  return {
    percentage: clamped,
    rawPercentage: clamped,
    expiredReset: false,
    predictedRestored: false,
    resetLabel: exhausted || clamped <= 0 ? "已耗尽" : "正常",
  };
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
    ? resolveEffectiveWindow(q.hourlyPercentage, q.hourlyResetAt, nowMs, q.hourlyPercentage <= 0)
    : null;
  const weekly = q.weeklyPresent
    ? resolveEffectiveWindow(q.weeklyPercentage, q.weeklyResetAt, nowMs, q.weeklyPercentage <= 0)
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
    effective: resolveEffectiveWindow(bucket.percentage, bucket.resetAt, nowMs, bucket.exhausted),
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
