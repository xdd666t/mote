import type {
  AntigravityAccountRecord,
  CodexAccountRecord,
  WorkBuddyAccountRecord,
} from "@mote/domain";
import { normalizeTier } from "./accountFilters";
import { formatCredits } from "./platformMeta";
import { getEffectiveAntigravityQuota, getEffectiveCodexQuota } from "./quotaEffective";

export interface RecommendedCandidate<T> {
  readonly account: T;
  readonly reason: string;
  readonly score: number;
}

function tierRank(raw: string | undefined): number {
  switch (normalizeTier(raw)) {
    case "ULTRA":
      return 5;
    case "ENTERPRISE":
      return 4;
    case "PRO":
      return 3;
    case "TRIAL":
      return 2;
    case "API_KEY":
      return 1;
    default:
      return 0;
  }
}

export function pickRecommendedCodex(
  accounts: readonly CodexAccountRecord[],
  activeId: string | undefined,
  nowMs: number,
): RecommendedCandidate<CodexAccountRecord> | null {
  const eligible = accounts.filter(
    (a) => a.id !== activeId && !a.disabled && !a.requiresReauth,
  );
  if (eligible.length === 0) return null;

  const ranked = eligible
    .map((account) => {
      if (account.authMode === "apikey") {
        return {
          account,
          score: 75,
          weekly: 75,
          tier: tierRank("API_KEY"),
          reason: "API Key 备用直连",
        };
      }
      const eff = getEffectiveCodexQuota(account.quota, nowMs);
      const score = eff ? eff.minPercentage : 0;
      const weekly = eff?.weekly?.percentage ?? score;
      const hourly = eff?.hourly?.percentage ?? score;
      const parts: string[] = [];
      if (eff?.hourly) parts.push(`5h ${hourly}%`);
      if (eff?.weekly) parts.push(`7d ${weekly}%`);
      const reason =
        parts.length > 0
          ? eff?.anyExpired
            ? `${parts.join(" · ")}（窗口已刷新）`
            : parts.join(" · ")
          : "待拉取最新配额";
      return {
        account,
        score,
        weekly,
        tier: tierRank(account.planType),
        reason,
      };
    })
    .sort((a, b) => {
      if (b.score !== a.score) return b.score - a.score;
      if (b.weekly !== a.weekly) return b.weekly - a.weekly;
      if (b.tier !== a.tier) return b.tier - a.tier;
      return a.account.priority - b.account.priority;
    });

  const best = ranked[0];
  if (!best) return null;
  return { account: best.account, reason: best.reason, score: best.score };
}

export function pickRecommendedAntigravity(
  accounts: readonly AntigravityAccountRecord[],
  activeId: string | undefined,
  nowMs: number,
): RecommendedCandidate<AntigravityAccountRecord> | null {
  const eligible = accounts.filter(
    (a) =>
      a.id !== activeId &&
      !a.disabled &&
      !a.requiresReauth &&
      !a.pendingOAuth &&
      !a.quota?.isForbidden,
  );
  if (eligible.length === 0) return null;

  const ranked = eligible
    .map((account) => {
      const eff = getEffectiveAntigravityQuota(account.quota?.buckets, nowMs);
      const score = eff.minPercentage >= 0 ? eff.minPercentage : 0;
      const claudeBuckets = eff.buckets.filter((b) => b.bucket.group.toLowerCase().includes("claude"));
      const claudeMin =
        claudeBuckets.length > 0 ? Math.min(...claudeBuckets.map((b) => b.effective.percentage)) : score;
      const summaryParts = eff.buckets
        .slice(0, 2)
        .map((b) => `${b.bucket.label} ${b.effective.percentage}%`);
      const reason =
        summaryParts.length > 0
          ? eff.anyExpired
            ? `${summaryParts.join(" · ")}（已重置）`
            : summaryParts.join(" · ")
          : `${(account.quota?.subscriptionTier || "FREE").toUpperCase()} 待刷新`;
      return {
        account,
        score,
        claudeMin,
        tier: tierRank(account.quota?.subscriptionTier),
        reason,
      };
    })
    .sort((a, b) => {
      if (b.score !== a.score) return b.score - a.score;
      if (b.claudeMin !== a.claudeMin) return b.claudeMin - a.claudeMin;
      if (b.tier !== a.tier) return b.tier - a.tier;
      return a.account.priority - b.account.priority;
    });

  const best = ranked[0];
  if (!best) return null;
  return { account: best.account, reason: best.reason, score: best.score };
}

export function pickRecommendedWorkBuddy(
  accounts: readonly WorkBuddyAccountRecord[],
  activeId: string | undefined,
): RecommendedCandidate<WorkBuddyAccountRecord> | null {
  const eligible = accounts.filter((a) => a.id !== activeId && !a.requiresReauth);
  if (eligible.length === 0) return null;

  const ranked = eligible
    .map((account) => {
      const q = account.quota;
      const unlimited = Boolean(q?.unlimited);
      const normal = q ? q.dosageNormal : true;
      const left = unlimited ? 9_999_999 : q?.hasTotalLeft ? q.totalLeft : -1;
      const score = !normal ? -100 : left;
      const expHint = q && q.expiring24h > 0 ? ` · 24h到期 ${formatCredits(q.expiring24h)}` : "";
      const reason = unlimited
        ? "无限制套餐"
        : q?.hasTotalLeft
          ? `剩余 ${formatCredits(q.totalLeft)} 积分${expHint}`
          : "待刷新积分";
      return {
        account,
        score,
        expiring: q?.expiring24h ?? 0,
        tier: tierRank(q?.planBadge || account.planType),
        reason,
      };
    })
    .sort((a, b) => {
      if (b.score !== a.score) return b.score - a.score;
      if (b.tier !== a.tier) return b.tier - a.tier;
      return a.account.priority - b.account.priority;
    });

  const best = ranked[0];
  if (!best) return null;
  return { account: best.account, reason: best.reason, score: best.score };
}
