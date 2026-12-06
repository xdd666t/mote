import { useEffect, useMemo, useState } from "react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { showMoteToast } from "@mote/core-design-system";
import {
  AIHubStoreContext,
  DefaultAIHubSettings,
  collectScopedCategoryCounts,
  collectScopedTags,
  detectAntigravityCliIssue,
  mergeVisibleReorder,
  resolveMetaEditTarget,
  selectActiveTabFilter,
  useForegroundActiveRefresh,
  type AIPlatformId,
} from "@mote/aihub-core";
import { usePlatformUsage } from "@mote/aihub-usage";
import { useAgyCliController } from "@mote/aihub-platforms";
import {
  buildFallbackTagsByPlatform,
  buildTagUsageCountsByPlatform,
  collectVisibleUsagePlatforms,
  computeFilteredPlatformAccounts,
  countPlatformRegions,
  extractExtraLists,
  getScopedTotalCount,
  getSortedAccountIds,
} from "./aihubPageHelpers";
import { buildUnifiedTableRows } from "./CompactAccountTable";

export function useAIHubWorkbench() {
  const env = useAppEnvironment();
  const store = AIHubStoreContext.useStoreApi();
  const state = AIHubStoreContext.useShallowSelector((s) => ({
    snapshot: s.snapshot,
    loading: s.loading,
    refreshingAll: s.refreshingAll,
    reconciling: s.reconciling,
    batchBusy: s.batchBusy,
    activePlatform: s.activePlatform,
    hiddenPlatforms: s.hiddenPlatforms,
    platformSubTab: s.platformSubTab,
    viewMode: s.viewMode,
    currentFirst: s.currentFirst,
    tabFilters: s.tabFilters,
    regionFilters: s.regionFilters,
    selectedKeys: s.selectedKeys,
    busySwitchKey: s.busySwitchKey,
    busyCheckinId: s.busyCheckinId,
    importingPlatform: s.importingPlatform,
    activeRefreshKey:
      s.busyRefreshKey ??
      (s.progress?.status === "running" && s.progress.currentKey ? s.progress.currentKey : null),
  }));

  const {
    snapshot: snap,
    activePlatform,
    platformSubTab,
    currentFirst,
    tabFilters,
    regionFilters,
    selectedKeys,
  } = state;

  const [nowMs, setNowMs] = useState(() => Date.now());
  useEffect(() => {
    const timer = setInterval(() => setNowMs(Date.now()), 30_000);
    return () => clearInterval(timer);
  }, []);

  useForegroundActiveRefresh(() => {
    void store.getState().refreshActiveOnForeground(store.getState().activePlatform);
  });

  const activeFilter = selectActiveTabFilter({ tabFilters, activePlatform });
  const { searchQuery, groupFilters, tierFilters, healthFilters, tagFilters, sortBy } = activeFilter;
  const configPresets = activeFilter.presets ?? [];
  const activePresetId = activeFilter.activePresetId ?? "";

  const settings = snap?.settings ?? DefaultAIHubSettings;
  const privacy = settings.privacyMode;
  const activeIds = snap?.activeAccountIds ?? {};
  const groups = snap?.groups ?? [];
  const registeredTags = snap?.tags ?? [];
  const groupNameById = useMemo(() => new Map(groups.map((g) => [g.id, g.name])), [groups]);

  const baseCriteria = useMemo(
    () => ({
      keyword: searchQuery,
      groupFilters,
      tierFilters,
      healthFilters,
      tagFilters,
      sortBy,
      currentFirst,
      nowMs,
    }),
    [searchQuery, groupFilters, tierFilters, healthFilters, tagFilters, sortBy, currentFirst, nowMs],
  );

  const filtered = useMemo(
    () =>
      computeFilteredPlatformAccounts(snap, activePlatform, baseCriteria, activeIds, regionFilters),
    [snap, activePlatform, baseCriteria, activeIds, regionFilters],
  );

  const agyCli = useAgyCliController(env, {
    enabled:
      activePlatform === "antigravity" ||
      filtered.antigravity.some((a) => detectAntigravityCliIssue(a) !== null),
  });
  const visibleUsagePlatforms = useMemo(
    () => collectVisibleUsagePlatforms(snap, activePlatform, filtered),
    [snap, activePlatform, filtered],
  );
  const platformUsage = usePlatformUsage(env, visibleUsagePlatforms);
  const handleInstallAgyCli = () => void agyCli.installOrReveal();
  const extraLists = useMemo(() => extractExtraLists(snap), [snap]);

  const scopedTags = useMemo(
    () =>
      collectScopedTags(
        activePlatform,
        snap?.codexAccounts ?? [],
        snap?.antigravityAccounts ?? [],
        snap?.workBuddyAccounts ?? [],
        registeredTags,
        extraLists,
      ),
    [
      activePlatform,
      snap?.codexAccounts,
      snap?.antigravityAccounts,
      snap?.workBuddyAccounts,
      registeredTags,
      extraLists,
    ],
  );
  const categoryCounts = useMemo(
    () =>
      collectScopedCategoryCounts(
        activePlatform,
        snap?.codexAccounts ?? [],
        snap?.antigravityAccounts ?? [],
        snap?.workBuddyAccounts ?? [],
        registeredTags,
        extraLists,
      ),
    [
      activePlatform,
      snap?.codexAccounts,
      snap?.antigravityAccounts,
      snap?.workBuddyAccounts,
      registeredTags,
      extraLists,
    ],
  );
  const tagUsageCountsByPlatform = useMemo(
    () => buildTagUsageCountsByPlatform(snap, registeredTags),
    [snap, registeredTags],
  );
  const fallbackTagsByPlatform = useMemo(
    () => buildFallbackTagsByPlatform(tagUsageCountsByPlatform),
    [tagUsageCountsByPlatform],
  );
  const scopedTiers = useMemo(
    () => Object.keys(categoryCounts.tierCounts),
    [categoryCounts.tierCounts],
  );

  const visibleCount =
    filtered.codex.length +
    filtered.antigravity.length +
    filtered.workbuddy.length +
    filtered.trae.length +
    filtered.qoder.length +
    filtered.kiro.length +
    filtered.cursor.length;
  const scopedTotalCount = getScopedTotalCount(snap, activePlatform);
  const singlePlatform: AIPlatformId | null = activePlatform === "all" ? null : activePlatform;
  const regionFilterCounts =
    singlePlatform === "trae" || singlePlatform === "qoder"
      ? countPlatformRegions(snap, singlePlatform)
      : null;
  const hasActiveFilter = Boolean(
    searchQuery.trim() ||
      groupFilters.length > 0 ||
      tierFilters.length > 0 ||
      healthFilters.length > 0 ||
      tagFilters.length > 0 ||
      (singlePlatform === "trae" && regionFilters.trae !== "all") ||
      (singlePlatform === "qoder" && regionFilters.qoder !== "all"),
  );
  const showOverviewOnly = activePlatform === "all" && !searchQuery.trim();
  const canDragSort =
    singlePlatform !== null &&
    platformSubTab === "accounts" &&
    sortBy === "manual" &&
    visibleCount > 1;

  const handleReorder = (platform: AIPlatformId, reorderedVisibleIds: string[]) => {
    if (!snap) return;
    const allSortedIds = getSortedAccountIds(snap, platform);
    const activeId = activeIds[platform];
    if (
      currentFirst &&
      activeId &&
      reorderedVisibleIds.includes(activeId) &&
      reorderedVisibleIds[0] !== activeId
    ) {
      store.getState().setCurrentFirst(false);
      showMoteToast("已取消当前号置顶以应用手动排序");
    }
    void store
      .getState()
      .reorderAccounts(platform, mergeVisibleReorder(allSortedIds, reorderedVisibleIds));
  };

  const unifiedRows = useMemo(
    () =>
      buildUnifiedTableRows(
        filtered.codex,
        filtered.antigravity,
        filtered.workbuddy,
        activeIds,
        privacy,
        groupNameById,
        nowMs,
        { agyCliInstalling: agyCli.busy, agyCliReady: agyCli.ready, hasInstallHandler: true },
        {
          trae: filtered.trae,
          qoder: filtered.qoder,
          kiro: filtered.kiro,
          cursor: filtered.cursor,
        },
      ),
    [filtered, activeIds, privacy, groupNameById, nowMs, agyCli.busy, agyCli.ready],
  );

  const visibleKeys = useMemo(() => unifiedRows.map((r) => `${r.platform}:${r.id}`), [unifiedRows]);

  const selectedIdsForPlatform = useMemo(() => {
    if (!singlePlatform) return [];
    const prefix = `${singlePlatform}:`;
    return Array.from(selectedKeys)
      .filter((k) => k.startsWith(prefix))
      .map((k) => k.slice(prefix.length));
  }, [singlePlatform, selectedKeys]);

  const openEditById = (platform: AIPlatformId, id: string) => {
    const target = resolveMetaEditTarget(snap ?? null, platform, id);
    if (target) store.getState().setMetaEditTarget(target);
  };

  return {
    env,
    store,
    ...state,
    snap,
    nowMs,
    activeFilter,
    configPresets,
    activePresetId,
    settings,
    privacy,
    activeIds,
    groups,
    groupNameById,
    filtered,
    agyCli,
    platformUsage,
    handleInstallAgyCli,
    scopedTags,
    categoryCounts,
    fallbackTagsByPlatform,
    scopedTiers,
    visibleCount,
    scopedTotalCount,
    singlePlatform,
    regionFilterCounts,
    hasActiveFilter,
    showOverviewOnly,
    canDragSort,
    handleReorder,
    unifiedRows,
    visibleKeys,
    selectedIdsForPlatform,
    openEditById,
  };
}

export type AIHubWorkbenchState = ReturnType<typeof useAIHubWorkbench>;
