import type {
  AIPlatformScope,
  AccountTag,
  AntigravityAccountRecord,
  CodexAccountRecord,
  WorkBuddyAccountRecord,
} from "./types";
import type { AIHubHealthFilter, AIHubSortBy } from "./AIHubState";
import { getEffectiveAntigravityQuota, getEffectiveCodexQuota } from "./quotaEffective";
import type { ExtraPlatformLists } from "./accountFiltersPlatforms";

export * from "./accountFiltersPlatforms";

export interface AccountFilterCriteria {
  readonly keyword: string;
  readonly groupFilters: readonly string[];
  readonly tierFilters: readonly string[];
  readonly healthFilters: readonly AIHubHealthFilter[];
  readonly tagFilters: readonly string[];
  readonly sortBy: AIHubSortBy;
  readonly activeAccountId?: string;
  readonly currentFirst?: boolean;
  readonly nowMs?: number;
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

export function normalizeTier(raw: string | undefined): string {
  const u = (raw ?? "").toUpperCase();
  if (!u) return "FREE";
  if (u.includes("API")) return "API_KEY";
  if (u.includes("ULTRA") && u.includes("LITE")) return "ULTRA_LITE";
  if (u.includes("ULTRA") || u.includes("FLAGSHIP")) return "ULTRA";
  if (u.includes("ENTERPRISE") || u.includes("TEAM")) return "ENTERPRISE";
  if (u.includes("PRO") || u.includes("PLUS")) return "PRO";
  if (u.includes("TRIAL")) return "TRIAL";
  if (u.includes("FREE")) return "FREE";
  return u;
}

export function codexQuotaScore(a: CodexAccountRecord, nowMs = 0): number {
  if (a.authMode === "apikey") return 100;
  if (!a.quota) return -1;
  if (nowMs > 0) {
    const eff = getEffectiveCodexQuota(a.quota, nowMs);
    return eff ? eff.minPercentage : -1;
  }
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
    if (!matchGroups(a.groupId, c.groupFilters)) return false;
    if (!matchTags(a.tags, c.tagFilters)) return false;
    const tier = normalizeTier(a.authMode === "apikey" ? "API_KEY" : a.planType || "FREE");
    if (!matchTiers(tier, c.tierFilters)) return false;
    if (c.healthFilters.length > 0) {
      const needsReauth = a.requiresReauth || Boolean(a.disabled) || Boolean(a.deviceRestricted);
      const abnormal = needsReauth || Boolean(a.quotaError?.trim());
      const score = codexQuotaScore(a, c.nowMs ?? 0);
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
      const hay = `${a.email} ${a.displayName ?? ""} ${a.accountName ?? ""} ${a.planType ?? ""} ${a.notes ?? ""} ${(a.tags ?? []).join(" ")}`.toLowerCase();
      if (!hay.includes(kw)) return false;
    }
    return true;
  });
  return sortList(
    out,
    c.sortBy,
    (a) => codexQuotaScore(a, c.nowMs ?? 0),
    codexEarliestReset,
    (a) => Math.max(a.lastSwitchedAt ?? 0, a.lastUsedAt),
    c.currentFirst ? c.activeAccountId : undefined,
  );
}

export function antigravityQuotaScore(a: AntigravityAccountRecord, nowMs = 0): number {
  const buckets = a.quota?.buckets ?? [];
  if (buckets.length === 0) return -1;
  if (nowMs > 0) {
    return getEffectiveAntigravityQuota(buckets, nowMs).minPercentage;
  }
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
    if (!matchGroups(a.groupId, c.groupFilters)) return false;
    if (!matchTags(a.tags, c.tagFilters)) return false;
    const tier = normalizeTier(a.quota?.subscriptionTier || "FREE");
    if (!matchTiers(tier, c.tierFilters)) return false;
    if (c.healthFilters.length > 0) {
      const needsReauth = a.requiresReauth || Boolean(a.disabled) || Boolean(a.quota?.isForbidden) || Boolean(a.pendingOAuth);
      const abnormal =
        needsReauth ||
        Boolean(a.quotaError?.trim()) ||
        Boolean(a.errorReason?.trim()) ||
        Boolean(a.validationUrl?.trim()) ||
        Boolean(a.quotaErrorCode && a.quotaErrorCode >= 400);
      const score = antigravityQuotaScore(a, c.nowMs ?? 0);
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
      const hay = `${a.email} ${a.displayName ?? ""} ${a.projectId ?? ""} ${a.quota?.subscriptionTier ?? ""} ${a.notes ?? ""} ${(a.tags ?? []).join(" ")}`.toLowerCase();
      if (!hay.includes(kw)) return false;
    }
    return true;
  });
  return sortList(
    out,
    c.sortBy,
    (a) => antigravityQuotaScore(a, c.nowMs ?? 0),
    antigravityEarliestReset,
    (a) => Math.max(a.lastSwitchedAt ?? 0, a.lastUsedAt),
    c.currentFirst ? c.activeAccountId : undefined,
  );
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
    if (!matchGroups(a.groupId, c.groupFilters)) return false;
    if (!matchTags(a.tags, c.tagFilters)) return false;
    const tier = normalizeTier(a.quota?.planBadge || a.planType || "FREE");
    if (!matchTiers(tier, c.tierFilters)) return false;
    if (c.healthFilters.length > 0) {
      const needsReauth = a.requiresReauth;
      const abnormal = needsReauth || Boolean(a.quotaError?.trim());
      const expiring = (a.quota?.expiring24h ?? 0) > 0;
      const low = Boolean(a.quota && !a.quota.unlimited && (!a.quota.dosageNormal || (a.quota.hasTotalLeft && a.quota.totalLeft <= 10)));
      const matched = c.healthFilters.some((h) => {
        if (h === "reauth") return needsReauth;
        if (h === "abnormal") return abnormal;
        if (h === "low") return low;
        if (h === "expiring") return expiring;
        if (h === "healthy") return !abnormal;
        return false;
      });
      if (!matched) return false;
    }
    if (kw) {
      const hay = `${a.nickname ?? ""} ${a.email} ${a.uid ?? ""} ${a.enterpriseName ?? ""} ${a.quota?.planLabel ?? ""} ${a.notes ?? ""} ${(a.tags ?? []).join(" ")}`.toLowerCase();
      if (!hay.includes(kw)) return false;
    }
    return true;
  });
  return sortList(
    out,
    c.sortBy,
    workbuddyQuotaScore,
    workbuddyEarliestExpiry,
    (a) => Math.max(a.lastSwitchedAt ?? 0, a.lastUsedAt),
    c.currentFirst ? c.activeAccountId : undefined,
  );
}

function sortList<T extends { readonly id: string; readonly priority: number }>(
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

export function collectAllTags(
  codex: readonly CodexAccountRecord[],
  ag: readonly AntigravityAccountRecord[],
  wb: readonly WorkBuddyAccountRecord[],
  registeredTags?: readonly AccountTag[],
  extras?: ExtraPlatformLists,
): string[] {
  const ordered: string[] = [];
  const seenLower = new Set<string>();
  const addOne = (raw: string) => {
    const clean = raw.trim().replace(/^#+/, "").trim();
    if (!clean) return;
    const key = clean.toLowerCase();
    if (seenLower.has(key)) return;
    seenLower.add(key);
    ordered.push(clean);
  };
  if (registeredTags && registeredTags.length > 0) {
    const sortedReg = [...registeredTags].sort((a, b) => a.order - b.order || a.createdAt - b.createdAt);
    for (const t of sortedReg) addOne(t.name);
  }
  const discovered: string[] = [];
  const collectAccountTags = (tags?: readonly string[]) => {
    for (const raw of tags ?? []) {
      const clean = raw.trim().replace(/^#+/, "").trim();
      if (clean && !seenLower.has(clean.toLowerCase())) discovered.push(clean);
    }
  };
  for (const a of codex) collectAccountTags(a.tags);
  for (const a of ag) collectAccountTags(a.tags);
  for (const a of wb) collectAccountTags(a.tags);
  for (const a of extras?.trae ?? []) collectAccountTags(a.tags);
  for (const a of extras?.qoder ?? []) collectAccountTags(a.tags);
  for (const a of extras?.kiro ?? []) collectAccountTags(a.tags);
  for (const a of extras?.cursor ?? []) collectAccountTags(a.tags);
  discovered.sort();
  for (const d of discovered) addOne(d);
  return ordered;
}

export function collectScopedTags(
  scope: AIPlatformScope,
  codex: readonly CodexAccountRecord[],
  ag: readonly AntigravityAccountRecord[],
  wb: readonly WorkBuddyAccountRecord[],
  registeredTags?: readonly AccountTag[],
  extras?: ExtraPlatformLists,
): string[] {
  const scopedReg =
    scope === "all"
      ? registeredTags
      : registeredTags?.filter((t) => t.platform === scope);
  if (scope === "codex") return collectAllTags(codex, [], [], scopedReg);
  if (scope === "antigravity") return collectAllTags([], ag, [], scopedReg);
  if (scope === "workbuddy") return collectAllTags([], [], wb, scopedReg);
  if (scope === "trae") return collectAllTags([], [], [], scopedReg, { trae: extras?.trae });
  if (scope === "qoder") return collectAllTags([], [], [], scopedReg, { qoder: extras?.qoder });
  if (scope === "kiro") return collectAllTags([], [], [], scopedReg, { kiro: extras?.kiro });
  if (scope === "cursor") return collectAllTags([], [], [], scopedReg, { cursor: extras?.cursor });
  return collectAllTags(codex, ag, wb, scopedReg, extras);
}

export interface ScopedCategoryCounts {
  readonly tierCounts: Readonly<Record<string, number>>;
  readonly groupCounts: Readonly<Record<string, number>>;
  readonly tagCounts: Readonly<Record<string, number>>;
}

export function collectScopedCategoryCounts(
  scope: AIPlatformScope,
  codex: readonly CodexAccountRecord[],
  ag: readonly AntigravityAccountRecord[],
  wb: readonly WorkBuddyAccountRecord[],
  registeredTags?: readonly AccountTag[],
  extras?: ExtraPlatformLists,
): ScopedCategoryCounts {
  const tierCounts: Record<string, number> = {};
  const groupCounts: Record<string, number> = {};
  const tagCounts: Record<string, number> = {};
  const canonicalByLower = new Map<string, string>();
  const scopedTags = collectScopedTags(scope, codex, ag, wb, registeredTags, extras);
  for (const t of scopedTags) {
    tagCounts[t] = 0;
    canonicalByLower.set(t.toLowerCase(), t);
  }
  const bump = (tier: string, groupId: string | undefined, tags?: readonly string[]) => {
    tierCounts[tier] = (tierCounts[tier] ?? 0) + 1;
    const gKey = groupId || "__ungrouped__";
    groupCounts[gKey] = (groupCounts[gKey] ?? 0) + 1;
    if (!tags || tags.length === 0) return;
    const seenOnAccount = new Set<string>();
    for (const raw of tags) {
      const clean = raw.trim().replace(/^#+/, "").trim();
      if (!clean) continue;
      const lower = clean.toLowerCase();
      if (seenOnAccount.has(lower)) continue;
      seenOnAccount.add(lower);
      const canonical = canonicalByLower.get(lower) ?? clean;
      tagCounts[canonical] = (tagCounts[canonical] ?? 0) + 1;
    }
  };
  if (scope === "all" || scope === "codex") {
    for (const a of codex) {
      bump(normalizeTier(a.authMode === "apikey" ? "API_KEY" : a.planType || "FREE"), a.groupId, a.tags);
    }
  }
  if (scope === "all" || scope === "antigravity") {
    for (const a of ag) {
      bump(normalizeTier(a.quota?.subscriptionTier || "FREE"), a.groupId, a.tags);
    }
  }
  if (scope === "all" || scope === "workbuddy") {
    for (const a of wb) {
      bump(normalizeTier(a.quota?.planBadge || a.planType || "FREE"), a.groupId, a.tags);
    }
  }
  if (scope === "all" || scope === "trae") {
    for (const a of extras?.trae ?? []) {
      bump(normalizeTier(a.quota?.planLabel || a.planType || "FREE"), a.groupId, a.tags);
    }
  }
  if (scope === "all" || scope === "qoder") {
    for (const a of extras?.qoder ?? []) {
      bump(normalizeTier(a.quota?.planTag || a.planType || "FREE"), a.groupId, a.tags);
    }
  }
  if (scope === "all" || scope === "kiro") {
    for (const a of extras?.kiro ?? []) {
      bump(normalizeTier(a.quota?.planName || a.quota?.planTier || "FREE"), a.groupId, a.tags);
    }
  }
  if (scope === "all" || scope === "cursor") {
    for (const a of extras?.cursor ?? []) {
      bump(normalizeTier(a.quota?.planBadge || a.membershipType || "FREE"), a.groupId, a.tags);
    }
  }
  return { tierCounts, groupCounts, tagCounts };
}

export function mergeVisibleReorder(
  allOrderedIds: readonly string[],
  reorderedVisibleIds: readonly string[],
): string[] {
  if (reorderedVisibleIds.length === 0) return [...allOrderedIds];
  const visibleSet = new Set(reorderedVisibleIds);
  const out: string[] = [];
  let cursor = 0;
  for (const id of allOrderedIds) {
    if (visibleSet.has(id) && cursor < reorderedVisibleIds.length) {
      out.push(reorderedVisibleIds[cursor]!);
      cursor += 1;
    } else {
      out.push(id);
    }
  }
  while (cursor < reorderedVisibleIds.length) {
    const id = reorderedVisibleIds[cursor]!;
    if (!out.includes(id)) out.push(id);
    cursor += 1;
  }
  return out;
}

export function collectScopedTiers(
  scope: AIPlatformScope,
  codex: readonly CodexAccountRecord[],
  ag: readonly AntigravityAccountRecord[],
  wb: readonly WorkBuddyAccountRecord[],
): string[] {
  return Object.keys(collectScopedCategoryCounts(scope, codex, ag, wb).tierCounts);
}
