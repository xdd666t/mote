import type {
  AntigravityAccountRecord,
  CodexAccountRecord,
  WorkBuddyAccountRecord,
} from "@mote/domain";
import type { AIHubHealthFilter, AIHubSortBy } from "./AIHubState";

export interface AccountFilterCriteria {
  readonly keyword: string;
  readonly groupFilter: string;
  readonly tierFilter: string;
  readonly healthFilter: AIHubHealthFilter;
  readonly tagFilter: string;
  readonly sortBy: AIHubSortBy;
}

function matchGroup(groupId: string | undefined, groupFilter: string): boolean {
  if (!groupFilter) return true;
  if (groupFilter === "__ungrouped__") return !groupId;
  return groupId === groupFilter;
}

function matchTag(tags: readonly string[] | undefined, tagFilter: string): boolean {
  if (!tagFilter) return true;
  if (!tags || tags.length === 0) return false;
  const target = tagFilter.toLowerCase();
  return tags.some((t) => t.toLowerCase() === target);
}

function normalizeTier(raw: string | undefined): string {
  const u = (raw ?? "").toUpperCase();
  if (!u) return "FREE";
  if (u.includes("API")) return "API_KEY";
  if (u.includes("ULTRA") || u.includes("FLAGSHIP")) return "ULTRA";
  if (u.includes("ENTERPRISE") || u.includes("TEAM")) return "ENTERPRISE";
  if (u.includes("PRO") || u.includes("PLUS")) return "PRO";
  if (u.includes("TRIAL")) return "TRIAL";
  if (u.includes("FREE")) return "FREE";
  return u;
}

export function codexQuotaScore(a: CodexAccountRecord): number {
  if (a.authMode === "apikey") return 100;
  if (!a.quota) return -1;
  const vals: number[] = [];
  if (a.quota.hourlyPresent) vals.push(a.quota.hourlyPercentage);
  if (a.quota.weeklyPresent) vals.push(a.quota.weeklyPercentage);
  return vals.length > 0 ? Math.min(...vals) : -1;
}

export function codexEarliestReset(a: CodexAccountRecord): number {
  if (!a.quota) return Number.MAX_SAFE_INTEGER;
  const times = [a.quota.hourlyResetAt ?? 0, a.quota.weeklyResetAt ?? 0].filter((t) => t > 0);
  return times.length > 0 ? Math.min(...times) : Number.MAX_SAFE_INTEGER;
}

export function filterAndSortCodex(
  list: readonly CodexAccountRecord[],
  c: AccountFilterCriteria,
): CodexAccountRecord[] {
  const kw = c.keyword.trim().toLowerCase();
  const out = list.filter((a) => {
    if (!matchGroup(a.groupId, c.groupFilter)) return false;
    if (!matchTag(a.tags, c.tagFilter)) return false;
    if (c.tierFilter) {
      const tier = normalizeTier(a.authMode === "apikey" ? "API_KEY" : a.planType || "FREE");
      if (tier !== c.tierFilter) return false;
    }
    if (c.healthFilter !== "all") {
      const needsReauth = a.requiresReauth || Boolean(a.disabled);
      const score = codexQuotaScore(a);
      const low = score >= 0 && score <= 20;
      if (c.healthFilter === "reauth" && !needsReauth) return false;
      if (c.healthFilter === "low" && !low) return false;
      if (c.healthFilter === "healthy" && (needsReauth || low)) return false;
      if (c.healthFilter === "expiring") return false;
    }
    if (kw) {
      const hay = `${a.email} ${a.displayName ?? ""} ${a.accountName ?? ""} ${a.planType ?? ""} ${a.notes ?? ""} ${(a.tags ?? []).join(" ")}`.toLowerCase();
      if (!hay.includes(kw)) return false;
    }
    return true;
  });
  return sortList(out, c.sortBy, codexQuotaScore, codexEarliestReset, (a) => Math.max(a.lastSwitchedAt ?? 0, a.lastUsedAt));
}

export function antigravityQuotaScore(a: AntigravityAccountRecord): number {
  const buckets = a.quota?.buckets ?? [];
  if (buckets.length === 0) return -1;
  return Math.min(...buckets.map((b) => b.percentage));
}

export function antigravityEarliestReset(a: AntigravityAccountRecord): number {
  const times = (a.quota?.buckets ?? []).map((b) => b.resetAt ?? 0).filter((t) => t > 0);
  return times.length > 0 ? Math.min(...times) : Number.MAX_SAFE_INTEGER;
}

export function filterAndSortAntigravity(
  list: readonly AntigravityAccountRecord[],
  c: AccountFilterCriteria,
): AntigravityAccountRecord[] {
  const kw = c.keyword.trim().toLowerCase();
  const out = list.filter((a) => {
    if (!matchGroup(a.groupId, c.groupFilter)) return false;
    if (!matchTag(a.tags, c.tagFilter)) return false;
    if (c.tierFilter) {
      const tier = normalizeTier(a.quota?.subscriptionTier || "FREE");
      if (tier !== c.tierFilter) return false;
    }
    if (c.healthFilter !== "all") {
      const needsReauth = a.requiresReauth || Boolean(a.disabled) || Boolean(a.quota?.isForbidden) || Boolean(a.pendingOAuth);
      const score = antigravityQuotaScore(a);
      const low = score >= 0 && score <= 20;
      if (c.healthFilter === "reauth" && !needsReauth) return false;
      if (c.healthFilter === "low" && !low) return false;
      if (c.healthFilter === "healthy" && (needsReauth || low)) return false;
      if (c.healthFilter === "expiring") return false;
    }
    if (kw) {
      const hay = `${a.email} ${a.displayName ?? ""} ${a.projectId ?? ""} ${a.quota?.subscriptionTier ?? ""} ${a.notes ?? ""} ${(a.tags ?? []).join(" ")}`.toLowerCase();
      if (!hay.includes(kw)) return false;
    }
    return true;
  });
  return sortList(out, c.sortBy, antigravityQuotaScore, antigravityEarliestReset, (a) => Math.max(a.lastSwitchedAt ?? 0, a.lastUsedAt));
}

export function workbuddyQuotaScore(a: WorkBuddyAccountRecord): number {
  if (!a.quota) return -1;
  if (a.quota.unlimited) return 9999999;
  return a.quota.hasTotalLeft ? a.quota.totalLeft : -1;
}

export function workbuddyEarliestExpiry(a: WorkBuddyAccountRecord): number {
  return a.quota?.nextExpiryAt && a.quota.nextExpiryAt > 0 ? a.quota.nextExpiryAt : Number.MAX_SAFE_INTEGER;
}

export function filterAndSortWorkBuddy(
  list: readonly WorkBuddyAccountRecord[],
  c: AccountFilterCriteria,
): WorkBuddyAccountRecord[] {
  const kw = c.keyword.trim().toLowerCase();
  const out = list.filter((a) => {
    if (!matchGroup(a.groupId, c.groupFilter)) return false;
    if (!matchTag(a.tags, c.tagFilter)) return false;
    if (c.tierFilter) {
      const tier = normalizeTier(a.quota?.planBadge || a.planType || "FREE");
      if (tier !== c.tierFilter) return false;
    }
    if (c.healthFilter !== "all") {
      const needsReauth = a.requiresReauth;
      const expiring = (a.quota?.expiring24h ?? 0) > 0;
      const low = Boolean(a.quota && !a.quota.unlimited && (!a.quota.dosageNormal || (a.quota.hasTotalLeft && a.quota.totalLeft <= 10)));
      if (c.healthFilter === "reauth" && !needsReauth) return false;
      if (c.healthFilter === "low" && !low) return false;
      if (c.healthFilter === "expiring" && !expiring) return false;
      if (c.healthFilter === "healthy" && (needsReauth || low)) return false;
    }
    if (kw) {
      const hay = `${a.nickname ?? ""} ${a.email} ${a.uid ?? ""} ${a.enterpriseName ?? ""} ${a.quota?.planLabel ?? ""} ${a.notes ?? ""} ${(a.tags ?? []).join(" ")}`.toLowerCase();
      if (!hay.includes(kw)) return false;
    }
    return true;
  });
  return sortList(out, c.sortBy, workbuddyQuotaScore, workbuddyEarliestExpiry, (a) => Math.max(a.lastSwitchedAt ?? 0, a.lastUsedAt));
}

function sortList<T extends { readonly priority: number }>(
  items: T[],
  sortBy: AIHubSortBy,
  scoreFn: (item: T) => number,
  resetFn: (item: T) => number,
  recentFn: (item: T) => number,
): T[] {
  if (sortBy === "manual") {
    return items.sort((a, b) => a.priority - b.priority);
  }
  return items.sort((a, b) => {
    if (sortBy === "quota_desc") return scoreFn(b) - scoreFn(a);
    if (sortBy === "quota_asc") return scoreFn(a) - scoreFn(b);
    if (sortBy === "reset_asc") return resetFn(a) - resetFn(b);
    return recentFn(b) - recentFn(a);
  });
}

export function collectAllTags(
  codex: readonly CodexAccountRecord[],
  ag: readonly AntigravityAccountRecord[],
  wb: readonly WorkBuddyAccountRecord[],
): string[] {
  const set = new Set<string>();
  for (const a of codex) for (const t of a.tags ?? []) set.add(t);
  for (const a of ag) for (const t of a.tags ?? []) set.add(t);
  for (const a of wb) for (const t of a.tags ?? []) set.add(t);
  return Array.from(set).sort();
}
