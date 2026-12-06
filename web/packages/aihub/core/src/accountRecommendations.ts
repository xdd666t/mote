import {
  formatCentsUSD,
  formatQoderChannelLabel,
  formatTraeVariantLabel,
  type AntigravityAccountRecord,
  type CodexAccountRecord,
  type CursorAccountRecord,
  type KiroAccountRecord,
  type QoderAccountRecord,
  type TraeAccountRecord,
  type WorkBuddyAccountRecord,
} from "./types";
import { normalizeTier } from "./accountFilters";
import { formatAntigravityTier, formatCredits } from "./platformMeta";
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
        .map((b) => `${b.bucket.period || b.bucket.label.replace(/^Gemini\s*·\s*/i, "")} ${b.effective.percentage}%`);
      const reason =
        summaryParts.length > 0
          ? eff.anyExpired
            ? `${summaryParts.join(" · ")}（已重置）`
            : summaryParts.join(" · ")
          : `${formatAntigravityTier(account.quota?.subscriptionTier)} 待刷新`;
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

export function pickRecommendedTrae(
  accounts: readonly TraeAccountRecord[],
  activeId: string | undefined,
): RecommendedCandidate<TraeAccountRecord> | null {
  const eligible = accounts.filter((a) => a.id !== activeId && !a.requiresReauth);
  if (eligible.length === 0) return null;
  const ranked = eligible
    .map((account) => {
      const q = account.quota;
      const score = q?.creditsUnlimited ? 100 : q?.hasUsage ? q.remainingPercent : 0;
      const variantLabel = formatTraeVariantLabel(account.variant);
      const reason = q?.creditsUnlimited
        ? `${variantLabel} · 无限积分`
        : q?.hasUsage
          ? `${variantLabel} · 剩余 ${q.remainingPercent}%`
          : `${variantLabel} · 待刷新`;
      return { account, score, tier: tierRank(q?.planLabel || account.planType), reason };
    })
    .sort((a, b) => b.score - a.score || b.tier - a.tier || a.account.priority - b.account.priority);
  const best = ranked[0];
  return best ? { account: best.account, reason: best.reason, score: best.score } : null;
}

export function pickRecommendedQoder(
  accounts: readonly QoderAccountRecord[],
  activeId: string | undefined,
): RecommendedCandidate<QoderAccountRecord> | null {
  const eligible = accounts.filter((a) => a.id !== activeId && !a.requiresReauth);
  if (eligible.length === 0) return null;
  const ranked = eligible
    .map((account) => {
      const q = account.quota;
      const score = q?.hasUsage ? q.remainingPercent : 0;
      const chLabel = formatQoderChannelLabel(account.channel);
      const reason = q?.hasUsage ? `${chLabel} · 剩余 ${q.remainingPercent}%` : `${chLabel} · 待刷新`;
      return { account, score, tier: tierRank(q?.planTag || account.planType), reason };
    })
    .sort((a, b) => b.score - a.score || b.tier - a.tier || a.account.priority - b.account.priority);
  const best = ranked[0];
  return best ? { account: best.account, reason: best.reason, score: best.score } : null;
}

export function pickRecommendedKiro(
  accounts: readonly KiroAccountRecord[],
  activeId: string | undefined,
): RecommendedCandidate<KiroAccountRecord> | null {
  const eligible = accounts.filter((a) => a.id !== activeId && !a.requiresReauth && !a.isBanned);
  if (eligible.length === 0) return null;
  const ranked = eligible
    .map((account) => {
      const q = account.quota;
      const score = q?.hasCredits ? q.remainingPercent : 0;
      const reason = q?.hasCredits
        ? `剩余 ${formatCredits(q.creditsRemaining)} Credits (${q.remainingPercent}%)`
        : "待刷新 Credits";
      return { account, score, tier: tierRank(q?.planName || q?.planTier), reason };
    })
    .sort((a, b) => b.score - a.score || b.tier - a.tier || a.account.priority - b.account.priority);
  const best = ranked[0];
  return best ? { account: best.account, reason: best.reason, score: best.score } : null;
}

export function pickRecommendedCursor(
  accounts: readonly CursorAccountRecord[],
  activeId: string | undefined,
): RecommendedCandidate<CursorAccountRecord> | null {
  const eligible = accounts.filter((a) => a.id !== activeId && !a.requiresReauth && !a.isBanned);
  if (eligible.length === 0) return null;
  const ranked = eligible
    .map((account) => {
      const q = account.quota;
      const score = q?.isUnlimited ? 100 : q?.hasUsage ? q.remainingPercent : 0;
      const walletHint =
        q?.credits?.balanceCents !== undefined ? ` · 钱包 ${formatCentsUSD(q.credits.balanceCents)}` : "";
      const reason = q?.isUnlimited
        ? `无限制${walletHint}`
        : q?.hasUsage
          ? `剩余 ${q.remainingPercent}%${walletHint}`
          : `待刷新${walletHint}`;
      return { account, score, tier: tierRank(q?.planBadge || account.membershipType), reason };
    })
    .sort((a, b) => b.score - a.score || b.tier - a.tier || a.account.priority - b.account.priority);
  const best = ranked[0];
  return best ? { account: best.account, reason: best.reason, score: best.score } : null;
}
