import {
  isQoderCNChannel,
  isTraeCNVariant,
  type AIHubSnapshot,
  type AIPlatformId,
  type AIPlatformScope,
  type AccountTag,
  type RegionFilterValue,
} from "@mote/aihub-core";
import {
  collectScopedCategoryCounts,
  filterAndSortAntigravity,
  filterAndSortCodex,
  filterAndSortCursor,
  filterAndSortKiro,
  filterAndSortQoder,
  filterAndSortTrae,
  filterAndSortWorkBuddy,
  type AccountFilterCriteria,
  type ExtraPlatformLists,
} from "@mote/aihub-core";
import type { AIHubTabFilterState, AccountDetailTarget } from "@mote/aihub-core";
import type { ResolvedDetailAccount } from "./dialogs/AccountDetailDialog";

export function extractExtraLists(snap: AIHubSnapshot | null): ExtraPlatformLists {
  return {
    trae: snap?.traeAccounts ?? [],
    qoder: snap?.qoderAccounts ?? [],
    kiro: snap?.kiroAccounts ?? [],
    cursor: snap?.cursorAccounts ?? [],
  };
}

export function getScopedTotalCount(snap: AIHubSnapshot | null, scope: AIPlatformScope): number {
  if (!snap) return 0;
  switch (scope) {
    case "codex":
      return snap.codexAccounts.length;
    case "antigravity":
      return snap.antigravityAccounts.length;
    case "workbuddy":
      return snap.workBuddyAccounts.length;
    case "trae":
      return (snap.traeAccounts ?? []).length;
    case "qoder":
      return (snap.qoderAccounts ?? []).length;
    case "kiro":
      return (snap.kiroAccounts ?? []).length;
    case "cursor":
      return (snap.cursorAccounts ?? []).length;
    default:
      return snap.summary.totalAccounts;
  }
}

export function getSortedAccountIds(snap: AIHubSnapshot, platform: AIPlatformId): string[] {
  const list: readonly { readonly id: string; readonly priority: number }[] =
    platform === "codex"
      ? snap.codexAccounts
      : platform === "antigravity"
        ? snap.antigravityAccounts
        : platform === "workbuddy"
          ? snap.workBuddyAccounts
          : platform === "trae"
            ? (snap.traeAccounts ?? [])
            : platform === "qoder"
              ? (snap.qoderAccounts ?? [])
              : platform === "kiro"
                ? (snap.kiroAccounts ?? [])
                : (snap.cursorAccounts ?? []);
  return list
    .slice()
    .sort((a, b) => a.priority - b.priority)
    .map((a) => a.id);
}

export function resolveDetailAccount(
  snap: AIHubSnapshot | null,
  target: AccountDetailTarget | null,
): ResolvedDetailAccount | null {
  if (!snap || !target) return null;
  if (target.platform === "codex") {
    const rec = snap.codexAccounts.find((a) => a.id === target.id);
    return rec ? { platform: "codex", record: rec } : null;
  }
  if (target.platform === "antigravity") {
    const rec = snap.antigravityAccounts.find((a) => a.id === target.id);
    return rec ? { platform: "antigravity", record: rec } : null;
  }
  if (target.platform === "workbuddy") {
    const rec = snap.workBuddyAccounts.find((a) => a.id === target.id);
    return rec ? { platform: "workbuddy", record: rec } : null;
  }
  if (target.platform === "trae") {
    const rec = (snap.traeAccounts ?? []).find((a) => a.id === target.id);
    return rec ? { platform: "trae", record: rec } : null;
  }
  if (target.platform === "qoder") {
    const rec = (snap.qoderAccounts ?? []).find((a) => a.id === target.id);
    return rec ? { platform: "qoder", record: rec } : null;
  }
  if (target.platform === "kiro") {
    const rec = (snap.kiroAccounts ?? []).find((a) => a.id === target.id);
    return rec ? { platform: "kiro", record: rec } : null;
  }
  const rec = (snap.cursorAccounts ?? []).find((a) => a.id === target.id);
  return rec ? { platform: "cursor", record: rec } : null;
}

export function buildTagUsageCountsByPlatform(
  snap: AIHubSnapshot | null,
  registeredTags: readonly AccountTag[],
): Record<AIPlatformId, Readonly<Record<string, number>>> {
  return {
    codex: collectScopedCategoryCounts("codex", snap?.codexAccounts ?? [], [], [], registeredTags).tagCounts,
    antigravity: collectScopedCategoryCounts("antigravity", [], snap?.antigravityAccounts ?? [], [], registeredTags).tagCounts,
    workbuddy: collectScopedCategoryCounts("workbuddy", [], [], snap?.workBuddyAccounts ?? [], registeredTags).tagCounts,
    trae: collectScopedCategoryCounts("trae", [], [], [], registeredTags, { trae: snap?.traeAccounts }).tagCounts,
    qoder: collectScopedCategoryCounts("qoder", [], [], [], registeredTags, { qoder: snap?.qoderAccounts }).tagCounts,
    kiro: collectScopedCategoryCounts("kiro", [], [], [], registeredTags, { kiro: snap?.kiroAccounts }).tagCounts,
    cursor: collectScopedCategoryCounts("cursor", [], [], [], registeredTags, { cursor: snap?.cursorAccounts }).tagCounts,
  };
}

export function buildFallbackTagsByPlatform(
  counts: Record<AIPlatformId, Readonly<Record<string, number>>>,
): Record<AIPlatformId, readonly string[]> {
  return {
    codex: Object.keys(counts.codex),
    antigravity: Object.keys(counts.antigravity),
    workbuddy: Object.keys(counts.workbuddy),
    trae: Object.keys(counts.trae),
    qoder: Object.keys(counts.qoder),
    kiro: Object.keys(counts.kiro),
    cursor: Object.keys(counts.cursor),
  };
}

export function countPlatformRegions(
  snap: AIHubSnapshot | null,
  platform: "trae" | "qoder",
): { readonly cnCount: number; readonly globalCount: number } {
  if (!snap) return { cnCount: 0, globalCount: 0 };
  if (platform === "trae") {
    const list = snap.traeAccounts ?? [];
    const cnCount = list.filter((a) => isTraeCNVariant(a.variant)).length;
    return { cnCount, globalCount: list.length - cnCount };
  }
  const list = snap.qoderAccounts ?? [];
  const cnCount = list.filter((a) => isQoderCNChannel(a.channel)).length;
  return { cnCount, globalCount: list.length - cnCount };
}

export function buildPlatformVisibleKeys(
  snap: AIHubSnapshot | null,
  platform: AIPlatformId,
  tabFilter: AIHubTabFilterState,
  regionFilter: RegionFilterValue,
  activeAccountId: string | undefined,
  currentFirst: boolean,
  nowMs: number,
): string[] {
  if (!snap) return [];
  const criteria = {
    keyword: tabFilter.searchQuery,
    groupFilters: tabFilter.groupFilters,
    tierFilters: tabFilter.tierFilters,
    healthFilters: tabFilter.healthFilters,
    tagFilters: tabFilter.tagFilters,
    sortBy: tabFilter.sortBy,
    currentFirst,
    activeAccountId,
    nowMs,
  };
  switch (platform) {
    case "codex":
      return filterAndSortCodex(snap.codexAccounts, criteria).map((a) => `codex:${a.id}`);
    case "antigravity":
      return filterAndSortAntigravity(snap.antigravityAccounts, criteria).map((a) => `antigravity:${a.id}`);
    case "workbuddy":
      return filterAndSortWorkBuddy(snap.workBuddyAccounts, criteria).map((a) => `workbuddy:${a.id}`);
    case "trae":
      return filterAndSortTrae(snap.traeAccounts ?? [], { ...criteria, regionFilter }).map((a) => `trae:${a.id}`);
    case "qoder":
      return filterAndSortQoder(snap.qoderAccounts ?? [], { ...criteria, regionFilter }).map((a) => `qoder:${a.id}`);
    case "kiro":
      return filterAndSortKiro(snap.kiroAccounts ?? [], criteria).map((a) => `kiro:${a.id}`);
    case "cursor":
      return filterAndSortCursor(snap.cursorAccounts ?? [], criteria).map((a) => `cursor:${a.id}`);
  }
}

export interface FilteredPlatformAccounts {
  readonly codex: ReturnType<typeof filterAndSortCodex>;
  readonly antigravity: ReturnType<typeof filterAndSortAntigravity>;
  readonly workbuddy: ReturnType<typeof filterAndSortWorkBuddy>;
  readonly trae: ReturnType<typeof filterAndSortTrae>;
  readonly qoder: ReturnType<typeof filterAndSortQoder>;
  readonly kiro: ReturnType<typeof filterAndSortKiro>;
  readonly cursor: ReturnType<typeof filterAndSortCursor>;
}

export function computeFilteredPlatformAccounts(
  snap: AIHubSnapshot | null,
  activePlatform: AIPlatformScope,
  baseCriteria: Omit<AccountFilterCriteria, "activeAccountId">,
  activeIds: Readonly<Record<string, string>>,
  regionFilters: Readonly<{ trae: RegionFilterValue; qoder: RegionFilterValue }>,
): FilteredPlatformAccounts {
  const show = (p: AIPlatformId) => activePlatform === "all" || activePlatform === p;
  return {
    codex: show("codex")
      ? filterAndSortCodex(snap?.codexAccounts ?? [], { ...baseCriteria, activeAccountId: activeIds.codex })
      : [],
    antigravity: show("antigravity")
      ? filterAndSortAntigravity(snap?.antigravityAccounts ?? [], { ...baseCriteria, activeAccountId: activeIds.antigravity })
      : [],
    workbuddy: show("workbuddy")
      ? filterAndSortWorkBuddy(snap?.workBuddyAccounts ?? [], { ...baseCriteria, activeAccountId: activeIds.workbuddy })
      : [],
    trae: show("trae")
      ? filterAndSortTrae(snap?.traeAccounts ?? [], {
          ...baseCriteria,
          activeAccountId: activeIds.trae,
          regionFilter: activePlatform === "trae" ? regionFilters.trae : "all",
        })
      : [],
    qoder: show("qoder")
      ? filterAndSortQoder(snap?.qoderAccounts ?? [], {
          ...baseCriteria,
          activeAccountId: activeIds.qoder,
          regionFilter: activePlatform === "qoder" ? regionFilters.qoder : "all",
        })
      : [],
    kiro: show("kiro")
      ? filterAndSortKiro(snap?.kiroAccounts ?? [], { ...baseCriteria, activeAccountId: activeIds.kiro })
      : [],
    cursor: show("cursor")
      ? filterAndSortCursor(snap?.cursorAccounts ?? [], { ...baseCriteria, activeAccountId: activeIds.cursor })
      : [],
  };
}

export function collectVisibleUsagePlatforms(
  snap: AIHubSnapshot | null,
  activePlatform: AIPlatformScope,
  filtered: FilteredPlatformAccounts,
): AIPlatformId[] {
  if (!snap) return [];
  if (activePlatform !== "all") return [activePlatform];
  const out: AIPlatformId[] = [];
  if (filtered.codex.length > 0) out.push("codex");
  if (filtered.antigravity.length > 0) out.push("antigravity");
  if (filtered.workbuddy.length > 0) out.push("workbuddy");
  if (filtered.trae.length > 0) out.push("trae");
  if (filtered.qoder.length > 0) out.push("qoder");
  if (filtered.kiro.length > 0) out.push("kiro");
  if (filtered.cursor.length > 0) out.push("cursor");
  return out;
}

export function resolveActiveUsageKey(
  snap: AIHubSnapshot | null,
  platform: AIPlatformId,
  activeIds: Readonly<Record<string, string>>,
): string {
  if (!snap) return "all";
  const activeId = activeIds[platform];
  if (!activeId) return "all";
  switch (platform) {
    case "antigravity": {
      const a = snap.antigravityAccounts.find((x) => x.id === activeId);
      return (a?.email || "all").trim().toLowerCase();
    }
    case "codex": {
      const a = snap.codexAccounts.find((x) => x.id === activeId);
      return (a?.email || a?.displayName || a?.id || "all").trim().toLowerCase();
    }
    case "trae": {
      const a = (snap.traeAccounts ?? []).find((x) => x.id === activeId);
      return (a?.email || a?.userId || a?.id || "all").trim().toLowerCase();
    }
    case "qoder": {
      const a = (snap.qoderAccounts ?? []).find((x) => x.id === activeId);
      return (a?.email || a?.displayName || a?.userId || a?.id || "all").trim().toLowerCase();
    }
    case "cursor": {
      const a = (snap.cursorAccounts ?? []).find((x) => x.id === activeId);
      return (a?.email || a?.name || a?.authId || a?.id || "all").trim().toLowerCase();
    }
    case "workbuddy": {
      const a = snap.workBuddyAccounts.find((x) => x.id === activeId);
      return (a?.email || a?.uid || a?.nickname || a?.id || "all").trim().toLowerCase();
    }
    case "kiro": {
      const a = (snap.kiroAccounts ?? []).find((x) => x.id === activeId);
      return (a?.email || a?.userId || a?.id || "all").trim().toLowerCase();
    }
  }
}
