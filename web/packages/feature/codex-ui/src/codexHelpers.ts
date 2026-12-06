import {
  resolveEffectiveWindow,
  type EffectiveWindowQuota,
  type PublicAccountEnvelope,
} from "@mote/ai-sdk";
import type { CodexPayload, CodexQuota } from "./types";

export type CodexEnvelope = PublicAccountEnvelope<CodexPayload, CodexQuota>;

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
    ? resolveEffectiveWindow(
        q.hourlyPercentage,
        q.hourlyResetAt,
        nowMs,
        q.hourlyPercentage <= 0,
        q.hourlyLive,
      )
    : null;
  const weekly = q.weeklyPresent
    ? resolveEffectiveWindow(
        q.weeklyPercentage,
        q.weeklyResetAt,
        nowMs,
        q.weeklyPercentage <= 0,
        q.weeklyLive,
      )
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

export function isCodexDisabled(acc: CodexEnvelope): boolean {
  return Boolean(acc.payload?.disabled || acc.status === "disabled" || acc.status === "banned");
}

export function codexPlanLabel(acc: CodexEnvelope): string {
  const p = acc.payload ?? {};
  const isApiKey = p.authMode === "apikey";
  return (p.planType || (isApiKey ? "API KEY" : "CHATGPT")).toUpperCase();
}

export function codexPriorBudgetFallback(tier: string): number {
  const up = tier.trim().toUpperCase();
  if (up.includes("PRO")) return 200;
  if (up.includes("TEAM") || up.includes("ENTERPRISE")) return 60;
  if (up.includes("PLUS")) return 30;
  return 0;
}
