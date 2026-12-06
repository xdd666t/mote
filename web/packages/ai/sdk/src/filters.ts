import type { AccountHealth, AccountProjection, PublicAccountEnvelope } from "./types";

export interface AccountTabFilterState {
  readonly query: string;
  readonly groupId: string; // "" = all, "__ungrouped__" = ungrouped, else group id
  readonly partitionKey: string; // "" = all, else Descriptor.partitions[i].key
  readonly tierFilters: readonly string[];
  readonly healthFilters: readonly AccountHealth[];
  readonly tagFilters: readonly string[];
  readonly checkinFilter: "all" | "checked" | "unchecked";
  readonly sortBy: "priority" | "score_desc" | "score_asc" | "recent" | "title";
}

export const DefaultAccountTabFilterState: AccountTabFilterState = {
  query: "",
  groupId: "",
  partitionKey: "",
  tierFilters: [],
  healthFilters: [],
  tagFilters: [],
  checkinFilter: "all",
  sortBy: "priority",
};

export function tabFilterTraceKey(platform: string): string {
  return `ai.tab_filter_${platform.trim().toLowerCase()}`;
}

export function parseAccountTabFilter(raw: string | null | undefined): AccountTabFilterState {
  if (!raw || !raw.trim()) return DefaultAccountTabFilterState;
  try {
    const obj = JSON.parse(raw) as Partial<AccountTabFilterState>;
    if (!obj || typeof obj !== "object") return DefaultAccountTabFilterState;
    return {
      query: typeof obj.query === "string" ? obj.query : "",
      groupId: typeof obj.groupId === "string" ? obj.groupId : "",
      partitionKey: typeof obj.partitionKey === "string" ? obj.partitionKey : "",
      tierFilters: Array.isArray(obj.tierFilters) ? obj.tierFilters.map(String) : [],
      healthFilters: Array.isArray(obj.healthFilters)
        ? (obj.healthFilters.map(String) as AccountHealth[])
        : [],
      tagFilters: Array.isArray(obj.tagFilters) ? obj.tagFilters.map(String) : [],
      checkinFilter:
        obj.checkinFilter === "checked" || obj.checkinFilter === "unchecked"
          ? obj.checkinFilter
          : "all",
      sortBy:
        obj.sortBy === "score_desc" ||
        obj.sortBy === "score_asc" ||
        obj.sortBy === "recent" ||
        obj.sortBy === "title"
          ? obj.sortBy
          : "priority",
    };
  } catch {
    return DefaultAccountTabFilterState;
  }
}

export function serializeAccountTabFilter(state: AccountTabFilterState): string {
  if (!hasActiveAccountFilter(state) && state.sortBy === "priority") return "";
  return JSON.stringify(state);
}

export function hasActiveAccountFilter(state: AccountTabFilterState): boolean {
  return (
    state.query.trim() !== "" ||
    state.groupId !== "" ||
    state.partitionKey !== "" ||
    state.tierFilters.length > 0 ||
    state.healthFilters.length > 0 ||
    state.tagFilters.length > 0 ||
    state.checkinFilter !== "all"
  );
}

export function countActiveAccountFilters(state: AccountTabFilterState): number {
  let n = 0;
  if (state.groupId) n += 1;
  if (state.partitionKey) n += 1;
  n += state.tierFilters.length;
  n += state.healthFilters.length;
  n += state.tagFilters.length;
  if (state.checkinFilter !== "all") n += 1;
  return n;
}

function matchesProjection(
  proj: AccountProjection,
  filter: AccountTabFilterState,
  meta?: { readonly groupId?: string; readonly tags?: readonly string[] },
): boolean {
  const q = filter.query.trim().toLowerCase();
  if (q && !proj.searchHaystack.includes(q) && !proj.title.toLowerCase().includes(q)) {
    return false;
  }
  if (filter.partitionKey && proj.partitionKey !== filter.partitionKey) {
    return false;
  }
  if (filter.tierFilters.length > 0 && !filter.tierFilters.includes(proj.tierKey)) {
    return false;
  }
  if (filter.healthFilters.length > 0 && !filter.healthFilters.includes(proj.health)) {
    return false;
  }
  if (filter.checkinFilter === "checked" && !proj.checkedInToday) {
    return false;
  }
  if (filter.checkinFilter === "unchecked" && (!proj.canCheckin || proj.checkedInToday)) {
    return false;
  }
  if (meta) {
    if (filter.groupId === "__ungrouped__") {
      if (meta.groupId) return false;
    } else if (filter.groupId && meta.groupId !== filter.groupId) {
      return false;
    }
    if (filter.tagFilters.length > 0) {
      const tagSet = new Set(meta.tags ?? []);
      for (const want of filter.tagFilters) {
        if (!tagSet.has(want)) return false;
      }
    }
  }
  return true;
}

export function filterAccountProjections(
  list: readonly AccountProjection[],
  filter: AccountTabFilterState,
): AccountProjection[] {
  const out = list.filter((p) => matchesProjection(p, filter));
  if (filter.sortBy === "score_desc") return [...out].sort((a, b) => b.score - a.score);
  if (filter.sortBy === "score_asc") return [...out].sort((a, b) => a.score - b.score);
  if (filter.sortBy === "title") return [...out].sort((a, b) => a.title.localeCompare(b.title));
  return out;
}

export function filterAccountEnvelopes<TPayload, TQuota>(
  list: readonly PublicAccountEnvelope<TPayload, TQuota>[],
  filter: AccountTabFilterState,
): PublicAccountEnvelope<TPayload, TQuota>[] {
  const out = list.filter((acc) =>
    matchesProjection(acc.projection, filter, { groupId: acc.groupId, tags: acc.tags }),
  );
  switch (filter.sortBy) {
    case "score_desc":
      return [...out].sort((a, b) => b.projection.score - a.projection.score);
    case "score_asc":
      return [...out].sort((a, b) => a.projection.score - b.projection.score);
    case "recent":
      return [...out].sort((a, b) => (b.lastUsedAt || 0) - (a.lastUsedAt || 0));
    case "title":
      return [...out].sort((a, b) => a.projection.title.localeCompare(b.projection.title));
    default:
      return [...out].sort((a, b) => a.priority - b.priority);
  }
}
