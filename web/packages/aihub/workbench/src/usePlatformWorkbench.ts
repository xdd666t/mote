import { useEffect, useMemo, useState } from "react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { showMoteToast } from "@mote/core-design-system";
import { useOptionalMoteNavigation } from "@mote/core-navigation";
import {
  AIHubStoreContext,
  DefaultAIHubSettings,
  collectScopedCategoryCounts,
  collectScopedTags,
  mergeVisibleReorder,
  resolveMetaEditTarget,
  type AIPlatformId,
  type AccountFilterCriteria,
  type PlatformSubTab,
} from "@mote/aihub-core";
import { usePlatformUsage } from "@mote/aihub-usage";
import {
  buildFallbackTagsByPlatform,
  buildTagUsageCountsByPlatform,
  extractExtraLists,
  getScopedTotalCount,
  getSortedAccountIds,
} from "./workbenchHelpers";

export function usePlatformWorkbench(platform: AIPlatformId) {
  const env = useAppEnvironment();
  const nav = useOptionalMoteNavigation();
  const store = AIHubStoreContext.useStoreApi();
  const state = AIHubStoreContext.useShallowSelector((s) => ({
    snapshot: s.snapshot,
    loading: s.loading,
    refreshingAll: s.refreshingAll,
    reconciling: s.reconciling,
    batchBusy: s.batchBusy,
    platformSubTab: s.platformSubTabs[platform],
    viewMode: s.viewMode,
    currentFirst: s.currentFirst,
    tabFilter: s.tabFilters[platform],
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
    platformSubTab,
    currentFirst,
    tabFilter,
    regionFilters,
    selectedKeys,
  } = state;

  const [nowMs, setNowMs] = useState(() => Date.now());
  useEffect(() => {
    const timer = setInterval(() => setNowMs(Date.now()), 30_000);
    return () => clearInterval(timer);
  }, []);

  // 响应命令面板或外部跳转携带的 subTab（accounts / instances / automation）
  const pendingRelayId = nav?.pendingRelay?.targetRoute === platform ? nav.pendingRelay.id : null;
  useEffect(() => {
    if (!pendingRelayId || !nav) return;
    const relay = nav.consumeRelay(platform);
    const sub = relay?.subTab;
    if (sub === "accounts" || sub === "instances" || sub === "automation") {
      store.getState().setPlatformSubTab(platform, sub as PlatformSubTab);
    }
  }, [pendingRelayId, nav, platform, store]);

  const { searchQuery, groupFilters, tierFilters, healthFilters, tagFilters, sortBy } = tabFilter;
  const configPresets = tabFilter.presets ?? [];
  const activePresetId = tabFilter.activePresetId ?? "";

  const settings = snap?.settings ?? DefaultAIHubSettings;
  const privacy = settings.privacyMode;
  const activeIds = snap?.activeAccountIds ?? {};
  const activeAccountId = activeIds[platform];
  const groups = snap?.groups ?? [];
  const registeredTags = snap?.tags ?? [];
  const groupNameById = useMemo(() => new Map(groups.map((g) => [g.id, g.name])), [groups]);

  const filterCriteria = useMemo<AccountFilterCriteria>(
    () => ({
      keyword: searchQuery,
      groupFilters,
      tierFilters,
      healthFilters,
      tagFilters,
      sortBy,
      currentFirst,
      activeAccountId,
      nowMs,
    }),
    [searchQuery, groupFilters, tierFilters, healthFilters, tagFilters, sortBy, currentFirst, activeAccountId, nowMs],
  );

  const usagePlatforms = useMemo<readonly AIPlatformId[]>(
    () => (snap && platformSubTab === "accounts" ? [platform] : []),
    [snap, platformSubTab, platform],
  );
  const platformUsage = usePlatformUsage(env, usagePlatforms);
  const extraLists = useMemo(() => extractExtraLists(snap), [snap]);

  const scopedTags = useMemo(
    () =>
      collectScopedTags(
        platform,
        snap?.codexAccounts ?? [],
        snap?.antigravityAccounts ?? [],
        snap?.workBuddyAccounts ?? [],
        registeredTags,
        extraLists,
      ),
    [
      platform,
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
        platform,
        snap?.codexAccounts ?? [],
        snap?.antigravityAccounts ?? [],
        snap?.workBuddyAccounts ?? [],
        registeredTags,
        extraLists,
      ),
    [
      platform,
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

  const scopedTotalCount = getScopedTotalCount(snap, platform);
  const scopedInstancesCount = (snap?.instances ?? []).filter((i) => i.platform === platform).length;
  const scopedWakeupCount = (snap?.wakeupTasks ?? []).filter((t) => t.platform === platform).length;
  const focusedClient = snap?.clients.find((c) => c.platform === platform);

  const selectedIdsForPlatform = useMemo(() => {
    const prefix = `${platform}:`;
    return Array.from(selectedKeys)
      .filter((k) => k.startsWith(prefix))
      .map((k) => k.slice(prefix.length));
  }, [platform, selectedKeys]);

  const handleReorder = (reorderedVisibleIds: string[]) => {
    if (!snap) return;
    const allSortedIds = getSortedAccountIds(snap, platform);
    if (
      currentFirst &&
      activeAccountId &&
      reorderedVisibleIds.includes(activeAccountId) &&
      reorderedVisibleIds[0] !== activeAccountId
    ) {
      store.getState().setCurrentFirst(false);
      showMoteToast("已取消当前号置顶以应用手动排序");
    }
    void store
      .getState()
      .reorderAccounts(platform, mergeVisibleReorder(allSortedIds, reorderedVisibleIds));
  };

  const openEditById = (id: string) => {
    const target = resolveMetaEditTarget(snap ?? null, platform, id);
    if (target) store.getState().setMetaEditTarget(target);
  };

  const regionFilter =
    platform === "trae"
      ? regionFilters.trae
      : platform === "qoder"
        ? regionFilters.qoder
        : ("all" as const);

  return {
    platform,
    env,
    store,
    ...state,
    snap,
    nowMs,
    activeFilter: tabFilter,
    configPresets,
    activePresetId,
    settings,
    privacy,
    activeIds,
    activeAccountId,
    groups,
    groupNameById,
    filterCriteria,
    regionFilter,
    platformUsage,
    scopedTags,
    categoryCounts,
    fallbackTagsByPlatform,
    scopedTiers,
    scopedTotalCount,
    scopedInstancesCount,
    scopedWakeupCount,
    focusedClient,
    selectedIdsForPlatform,
    handleReorder,
    openEditById,
  };
}

export type PlatformWorkbenchState = ReturnType<typeof usePlatformWorkbench>;
