import {
  isQoderCNChannel,
  isTraeCNVariant,
  type CursorAccountRecord,
  type KiroAccountRecord,
  type QoderAccountRecord,
  type RegionFilterValue,
  type TraeAccountRecord,
} from "./types";
import type { AccountFilterCriteria } from "./accountFilters";
import { normalizeTier } from "./accountFilters";
import type { AIHubSortBy } from "./AIHubState";

export interface ExtraPlatformLists {
  readonly trae?: readonly TraeAccountRecord[];
  readonly qoder?: readonly QoderAccountRecord[];
  readonly kiro?: readonly KiroAccountRecord[];
  readonly cursor?: readonly CursorAccountRecord[];
}

export interface RegionalFilterCriteria extends AccountFilterCriteria {
  readonly regionFilter?: RegionFilterValue;
}

function matchGroups(groupId: string | undefined, groupFilters: readonly string[]): boolean {
  if (groupFilters.length === 0) return true;
  return groupFilters.some((g) => (g === "__ungrouped__" ? !groupId : groupId === g));
}

function matchTags(tags: readonly string[] | undefined, tagFilters: readonly string[]): boolean {
  if (tagFilters.length === 0) return true;
  if (!tags || tags.length === 0) return false;
  const lowerSet = new Set(tags.map((t) => t.toLowerCase()));
  return tagFilters.some((tf) => lowerSet.has(tf.toLowerCase()));
}

function matchTiers(tier: string, tierFilters: readonly string[]): boolean {
  if (tierFilters.length === 0) return true;
  return tierFilters.includes(tier);
}

function sortRecords<T extends { readonly id: string; readonly priority: number }>(
  items: T[],
  sortBy: AIHubSortBy,
  scoreFn: (item: T) => number,
  resetFn: (item: T) => number,
  recentFn: (item: T) => number,
  pinFirstId?: string,
): T[] {
  return items.sort((a, b) => {
    if (pinFirstId) {
      const aPin = a.id === pinFirstId ? 1 : 0;
      const bPin = b.id === pinFirstId ? 1 : 0;
      if (aPin !== bPin) return bPin - aPin;
    }
    if (sortBy === "manual") return a.priority - b.priority;
    if (sortBy === "quota_desc") return scoreFn(b) - scoreFn(a);
    if (sortBy === "quota_asc") return scoreFn(a) - scoreFn(b);
    if (sortBy === "reset_asc") return resetFn(a) - resetFn(b);
    return recentFn(b) - recentFn(a);
  });
}

export function traeQuotaScore(a: TraeAccountRecord): number {
  if (!a.quota) return -1;
  if (a.quota.creditsUnlimited) return 100;
  return a.quota.hasUsage ? a.quota.remainingPercent : -1;
}

export function traeEarliestReset(a: TraeAccountRecord): number {
  const t = a.quota?.resetAt || a.quota?.nextBillingAt || a.planResetAt || 0;
  return t > 0 ? t : Number.MAX_SAFE_INTEGER;
}

export function filterAndSortTrae(
  list: readonly TraeAccountRecord[],
  c: RegionalFilterCriteria,
): TraeAccountRecord[] {
  const kw = c.keyword.trim().toLowerCase();
  const reg = c.regionFilter ?? "all";
  const out = list.filter((a) => {
    if (reg === "cn" && !isTraeCNVariant(a.variant)) return false;
    if (reg === "global" && isTraeCNVariant(a.variant)) return false;
    if (!matchGroups(a.groupId, c.groupFilters)) return false;
    if (!matchTags(a.tags, c.tagFilters)) return false;
    const tier = normalizeTier(a.quota?.planLabel || a.planType || "FREE");
    if (!matchTiers(tier, c.tierFilters)) return false;
    if (c.healthFilters.length > 0) {
      const needsReauth = a.requiresReauth;
      const abnormal = needsReauth || Boolean(a.quotaError?.trim());
      const score = traeQuotaScore(a);
      const low = Boolean(a.quota?.usageExhausted) || (score >= 0 && score <= 20);
      const matched = c.healthFilters.some((h) => {
        if (h === "reauth") return needsReauth;
        if (h === "abnormal") return abnormal;
        if (h === "low") return low;
        if (h === "healthy") return !abnormal;
        return false;
      });
      if (!matched) return false;
    }
    if (kw) {
      const hay = `${a.nickname ?? ""} ${a.email} ${a.userId ?? ""} ${a.variant} ${a.quota?.planLabel ?? ""} ${a.planType ?? ""} ${a.notes ?? ""} ${(a.tags ?? []).join(" ")}`.toLowerCase();
      if (!hay.includes(kw)) return false;
    }
    return true;
  });
  return sortRecords(
    out,
    c.sortBy,
    traeQuotaScore,
    traeEarliestReset,
    (a) => Math.max(a.lastSwitchedAt ?? 0, a.lastUsedAt),
    c.currentFirst ? c.activeAccountId : undefined,
  );
}

export function qoderQuotaScore(a: QoderAccountRecord): number {
  if (!a.quota || !a.quota.hasUsage) return -1;
  return a.quota.remainingPercent;
}

export function qoderEarliestReset(a: QoderAccountRecord): number {
  return a.quota?.expiresAt && a.quota.expiresAt > 0 ? a.quota.expiresAt : Number.MAX_SAFE_INTEGER;
}

export function filterAndSortQoder(
  list: readonly QoderAccountRecord[],
  c: RegionalFilterCriteria,
): QoderAccountRecord[] {
  const kw = c.keyword.trim().toLowerCase();
  const reg = c.regionFilter ?? "all";
  const out = list.filter((a) => {
    if (reg === "cn" && !isQoderCNChannel(a.channel)) return false;
    if (reg === "global" && isQoderCNChannel(a.channel)) return false;
    if (!matchGroups(a.groupId, c.groupFilters)) return false;
    if (!matchTags(a.tags, c.tagFilters)) return false;
    const tier = normalizeTier(a.quota?.planTag || a.planType || "FREE");
    if (!matchTiers(tier, c.tierFilters)) return false;
    if (c.healthFilters.length > 0) {
      const needsReauth = a.requiresReauth;
      const abnormal = needsReauth || Boolean(a.quotaError?.trim());
      const score = qoderQuotaScore(a);
      const low = score >= 0 && score <= 20;
      const matched = c.healthFilters.some((h) => {
        if (h === "reauth") return needsReauth;
        if (h === "abnormal") return abnormal;
        if (h === "low") return low;
        if (h === "healthy") return !abnormal;
        return false;
      });
      if (!matched) return false;
    }
    if (kw) {
      const hay = `${a.displayName ?? ""} ${a.email} ${a.userId ?? ""} ${a.channel} ${a.quota?.planTag ?? ""} ${a.planType ?? ""} ${a.notes ?? ""} ${(a.tags ?? []).join(" ")}`.toLowerCase();
      if (!hay.includes(kw)) return false;
    }
    return true;
  });
  return sortRecords(
    out,
    c.sortBy,
    qoderQuotaScore,
    qoderEarliestReset,
    (a) => Math.max(a.lastSwitchedAt ?? 0, a.lastUsedAt),
    c.currentFirst ? c.activeAccountId : undefined,
  );
}

export function kiroQuotaScore(a: KiroAccountRecord): number {
  if (a.isBanned) return -2;
  if (!a.quota || !a.quota.hasCredits) return -1;
  return a.quota.remainingPercent;
}

export function kiroEarliestReset(a: KiroAccountRecord): number {
  return a.quota?.usageResetAt && a.quota.usageResetAt > 0 ? a.quota.usageResetAt : Number.MAX_SAFE_INTEGER;
}

export function filterAndSortKiro(
  list: readonly KiroAccountRecord[],
  c: AccountFilterCriteria,
): KiroAccountRecord[] {
  const kw = c.keyword.trim().toLowerCase();
  const out = list.filter((a) => {
    if (!matchGroups(a.groupId, c.groupFilters)) return false;
    if (!matchTags(a.tags, c.tagFilters)) return false;
    const tier = normalizeTier(a.quota?.planName || a.quota?.planTier || "FREE");
    if (!matchTiers(tier, c.tierFilters)) return false;
    if (c.healthFilters.length > 0) {
      const needsReauth = a.requiresReauth || a.isBanned;
      const abnormal = needsReauth || Boolean(a.quotaError?.trim());
      const score = kiroQuotaScore(a);
      const low = !a.isBanned && score >= 0 && score <= 20;
      const matched = c.healthFilters.some((h) => {
        if (h === "reauth") return needsReauth;
        if (h === "abnormal") return abnormal;
        if (h === "low") return low;
        if (h === "healthy") return !abnormal;
        return false;
      });
      if (!matched) return false;
    }
    if (kw) {
      const hay = `${a.email} ${a.userId ?? ""} ${a.loginProvider ?? ""} ${a.authMethod ?? ""} ${a.quota?.planName ?? ""} ${a.notes ?? ""} ${(a.tags ?? []).join(" ")}`.toLowerCase();
      if (!hay.includes(kw)) return false;
    }
    return true;
  });
  return sortRecords(
    out,
    c.sortBy,
    kiroQuotaScore,
    kiroEarliestReset,
    (a) => Math.max(a.lastSwitchedAt ?? 0, a.lastUsedAt),
    c.currentFirst ? c.activeAccountId : undefined,
  );
}

export function cursorQuotaScore(a: CursorAccountRecord): number {
  if (a.isBanned) return -2;
  if (!a.quota) return -1;
  if (a.quota.isUnlimited) return 100;
  return a.quota.hasUsage ? a.quota.remainingPercent : -1;
}

export function cursorEarliestReset(a: CursorAccountRecord): number {
  return a.quota?.allowanceResetAt && a.quota.allowanceResetAt > 0
    ? a.quota.allowanceResetAt
    : Number.MAX_SAFE_INTEGER;
}

export function filterAndSortCursor(
  list: readonly CursorAccountRecord[],
  c: AccountFilterCriteria,
): CursorAccountRecord[] {
  const kw = c.keyword.trim().toLowerCase();
  const out = list.filter((a) => {
    if (!matchGroups(a.groupId, c.groupFilters)) return false;
    if (!matchTags(a.tags, c.tagFilters)) return false;
    const tier = normalizeTier(a.quota?.planBadge || a.membershipType || "FREE");
    if (!matchTiers(tier, c.tierFilters)) return false;
    if (c.healthFilters.length > 0) {
      const needsReauth = a.requiresReauth || a.isBanned;
      const abnormal = needsReauth || Boolean(a.quotaError?.trim());
      const score = cursorQuotaScore(a);
      const low = !a.isBanned && score >= 0 && score <= 20;
      const matched = c.healthFilters.some((h) => {
        if (h === "reauth") return needsReauth;
        if (h === "abnormal") return abnormal;
        if (h === "low") return low;
        if (h === "healthy") return !abnormal;
        return false;
      });
      if (!matched) return false;
    }
    if (kw) {
      const hay = `${a.email} ${a.name ?? ""} ${a.membershipType ?? ""} ${a.quota?.planLabel ?? ""} ${a.notes ?? ""} ${(a.tags ?? []).join(" ")}`.toLowerCase();
      if (!hay.includes(kw)) return false;
    }
    return true;
  });
  return sortRecords(
    out,
    c.sortBy,
    cursorQuotaScore,
    cursorEarliestReset,
    (a) => Math.max(a.lastSwitchedAt ?? 0, a.lastUsedAt),
    c.currentFirst ? c.activeAccountId : undefined,
  );
}
