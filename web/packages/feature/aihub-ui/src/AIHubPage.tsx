import React, { useEffect, useMemo, useState } from "react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { useScopedStore } from "@mote/core-foundation";
import { showMoteToast } from "@mote/core-design-system";
import { DefaultAIHubSettings, type AIPlatformId } from "./types";
import { openPlatformUsageWindow } from "./usage/openUsageWindow";
import { usePlatformUsage } from "./usage/usePlatformUsage";
import { AIHubDialogsHost, AIHubProgressBannerHost } from "./AIHubDialogsHost";
import { AIHubEmptyState } from "./AIHubEmptyState";
import {
  collectScopedCategoryCounts,
  collectScopedTags,
  mergeVisibleReorder,
} from "./accountFilters";
import {
  buildFallbackTagsByPlatform,
  buildPlatformVisibleKeys,
  buildTagUsageCountsByPlatform,
  collectVisibleUsagePlatforms,
  computeFilteredPlatformAccounts,
  countPlatformRegions,
  extractExtraLists,
  getScopedTotalCount,
  getSortedAccountIds,
  resolveActiveUsageKey,
} from "./aihubPageHelpers";
import { AccountGridSection } from "./AccountGridSection";
import { AIHubLoadingSkeleton } from "./AIHubLoadingSkeleton";
import { QuotaRefreshModeBadges } from "./dialogs/QuotaRefreshStrategyDialog";
import { AIHubToolbar } from "./AIHubToolbar";
import { AntigravityCliFloatingCard } from "./AntigravityCliFloatingCard";
import { BatchActionBar } from "./BatchActionBar";
import { detectAntigravityCliIssue } from "./cards/antigravityErrorAction";
import { CompactAccountGrid } from "./CompactAccountGrid";
import { CompactAccountTable, buildUnifiedTableRows } from "./CompactAccountTable";
import { DashboardOverviewSection } from "./DashboardOverviewSection";
import { AIHubAutomationHost, AIHubInstancesHost } from "./AIHubPanelHosts";
import {
  AIHubStoreContext,
  createAIHubStore,
  resolveMetaEditTarget,
  selectActiveTabFilter,
} from "./store";
import { useAgyCliController } from "./useAgyCliInstaller";
import { useForegroundActiveRefresh } from "./useForegroundActiveRefresh";

const AIHubPageContent: React.FC = () => {
  const env = useAppEnvironment();
  const store = AIHubStoreContext.useStoreApi();
  const {
    snapshot: snap,
    loading,
    refreshingAll,
    reconciling,
    batchBusy,
    activePlatform,
    hiddenPlatforms,
    platformSubTab,
    viewMode,
    currentFirst,
    tabFilters,
    regionFilters,
    selectedKeys,
    busySwitchKey,
    busyCheckinId,
    importingPlatform,
    activeRefreshKey,
  } = AIHubStoreContext.useShallowSelector((s) => ({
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

  const [nowMs, setNowMs] = useState(() => Date.now());

  useEffect(() => {
    const timer = setInterval(() => setNowMs(Date.now()), 30_000);
    return () => clearInterval(timer);
  }, []);

  useForegroundActiveRefresh(() => {
    void store.getState().refreshActiveOnForeground(store.getState().activePlatform);
  });

  const activeFilter = selectActiveTabFilter({ tabFilters, activePlatform });
  const searchQuery = activeFilter.searchQuery;
  const groupFilters = activeFilter.groupFilters;
  const tierFilters = activeFilter.tierFilters;
  const healthFilters = activeFilter.healthFilters;
  const tagFilters = activeFilter.tagFilters;
  const sortBy = activeFilter.sortBy;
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
  const {
    codex: filteredCodex,
    antigravity: filteredAG,
    workbuddy: filteredWB,
    trae: filteredTrae,
    qoder: filteredQoder,
    kiro: filteredKiro,
    cursor: filteredCursor,
  } = filtered;
  const agyCli = useAgyCliController(env, {
    enabled:
      activePlatform === "antigravity" ||
      filteredAG.some((a) => detectAntigravityCliIssue(a) !== null),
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
    filteredCodex.length +
    filteredAG.length +
    filteredWB.length +
    filteredTrae.length +
    filteredQoder.length +
    filteredKiro.length +
    filteredCursor.length;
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
        filteredCodex,
        filteredAG,
        filteredWB,
        activeIds,
        privacy,
        groupNameById,
        nowMs,
        { agyCliInstalling: agyCli.busy, agyCliReady: agyCli.ready, hasInstallHandler: true },
        { trae: filteredTrae, qoder: filteredQoder, kiro: filteredKiro, cursor: filteredCursor },
      ),
    [
      filteredCodex,
      filteredAG,
      filteredWB,
      filteredTrae,
      filteredQoder,
      filteredKiro,
      filteredCursor,
      activeIds,
      privacy,
      groupNameById,
      nowMs,
      agyCli.busy,
      agyCli.ready,
    ],
  );

  const visibleKeys = useMemo(() => unifiedRows.map((r) => `${r.platform}:${r.id}`), [unifiedRows]);

  const selectedIdsForPlatform = useMemo(() => {
    if (!singlePlatform) return [];
    const prefix = `${singlePlatform}:`;
    return Array.from(selectedKeys)
      .filter((k) => k.startsWith(prefix))
      .map((k) => k.slice(prefix.length));
  }, [singlePlatform, selectedKeys]);

  const focusedClient = singlePlatform
    ? snap?.clients.find((c) => c.platform === singlePlatform)
    : undefined;
  const defaultPlatform: AIPlatformId = singlePlatform ?? "codex";

  const scopedInstancesCount = singlePlatform
    ? (snap?.instances ?? []).filter((i) => i.platform === singlePlatform).length
    : 0;
  const scopedWakeupCount = singlePlatform
    ? (snap?.wakeupTasks ?? []).filter((t) => t.platform === singlePlatform).length
    : 0;

  const openEditById = (platform: AIPlatformId, id: string) => {
    const target = resolveMetaEditTarget(snap ?? null, platform, id);
    if (target) store.getState().setMetaEditTarget(target);
  };

  const showFilterPopover =
    Boolean(snap) &&
    (singlePlatform !== null || (activePlatform === "all" && Boolean(searchQuery.trim()))) &&
    platformSubTab === "accounts" &&
    (scopedTotalCount > 0 || hasActiveFilter);

  return (
    <div className="flex h-full min-h-0 flex-col overflow-hidden" data-testid="aihub-page">
      {/* 固定顶部区：单行融合顶栏 + 批量操作条 */}
      <div className="flex shrink-0 flex-col gap-2.5 px-4 pt-3.5 pb-2">
        <AIHubToolbar
          activePlatform={activePlatform}
          hiddenPlatforms={hiddenPlatforms}
          viewMode={viewMode}
          privacyMode={privacy}
          refreshingAll={refreshingAll}
          reconciling={reconciling}
          searchQuery={searchQuery}
          summary={snap?.summary}
          subTabContext={
            snap && singlePlatform
              ? {
                  activeSubTab: platformSubTab,
                  accountsCount: scopedTotalCount,
                  instancesCount: scopedInstancesCount,
                  wakeupCount: scopedWakeupCount,
                  onChangeSubTab: (tab) => store.getState().setPlatformSubTab(tab),
                }
              : undefined
          }
          regionFilter={
            snap &&
            platformSubTab === "accounts" &&
            (singlePlatform === "trae" || singlePlatform === "qoder") &&
            regionFilterCounts
              ? {
                  value: regionFilters[singlePlatform],
                  cnCount: regionFilterCounts.cnCount,
                  globalCount: regionFilterCounts.globalCount,
                  onChange: (val) => store.getState().setRegionFilter(singlePlatform, val),
                }
              : undefined
          }
          workBuddyCheckin={
            snap && singlePlatform === "workbuddy" && snap.summary.workBuddyCount > 0
              ? {
                  busy: batchBusy,
                  onCheckinAll: () => void store.getState().performWorkBuddyCheckinAll(),
                }
              : snap && singlePlatform === "trae" && (regionFilterCounts?.cnCount ?? 0) > 0
                ? {
                    busy: batchBusy,
                    label: "CN 全签",
                    testId: "ai-checkin-all-trae",
                    onCheckinAll: () => void store.getState().performPlatformCheckinAll("trae"),
                  }
                : snap && singlePlatform === "qoder" && (regionFilterCounts?.cnCount ?? 0) > 0
                  ? {
                      busy: batchBusy,
                      label: "CN 全签",
                      testId: "ai-checkin-all-qoder",
                      onCheckinAll: () => void store.getState().performPlatformCheckinAll("qoder"),
                    }
                  : undefined
          }
          filterConfig={{
            visible: showFilterPopover,
            groups,
            allTags: scopedTags,
            availableTiers: scopedTiers,
            tierCounts: categoryCounts.tierCounts,
            groupCounts: categoryCounts.groupCounts,
            tagCounts: categoryCounts.tagCounts,
            groupFilters,
            tierFilters,
            healthFilters,
            tagFilters,
            sortBy,
            currentFirst,
            presets: configPresets,
            activePresetId,
            onToggleGroup: (gid) => store.getState().toggleGroupFilter(gid),
            onToggleTier: (t) => store.getState().toggleTierFilter(t),
            onToggleHealth: (h) => store.getState().toggleHealthFilter(h),
            onToggleTag: (t) => store.getState().toggleTagFilter(t),
            onClearGroups: () => store.getState().setGroupFilters([]),
            onClearTiers: () => store.getState().setTierFilters([]),
            onClearHealth: () => store.getState().setHealthFilters([]),
            onClearTags: () => store.getState().setTagFilters([]),
            onSortChange: (s) => store.getState().setSortBy(s),
            onToggleCurrentFirst: () => store.getState().setCurrentFirst(!currentFirst),
            onSelectPreset: (pid) => store.getState().selectConfigPreset(pid),
            onSavePreset: (name, overwriteId) =>
              store.getState().saveConfigPreset(name, overwriteId),
            onDeletePreset: (pid) => store.getState().deleteConfigPreset(pid),
            onResetFilters: () => store.getState().resetFilters(),
            onOpenGroupManager: () => store.getState().setGroupManagerOpen(true),
            onOpenTagManager: () => store.getState().setTagManagerOpen(true),
          }}
          onSelectPlatform={(p) => store.getState().setActivePlatform(p)}
          onTogglePlatformHidden={(p) => store.getState().togglePlatformHidden(p)}
          onSetVisiblePlatformCount={(count) => store.getState().setVisiblePlatformCount(count)}
          onShowAllPlatforms={() => store.getState().setHiddenPlatforms([])}
          onSearchChange={(q) => store.getState().setSearchQuery(q)}
          onToggleViewMode={() => store.getState().cycleViewMode()}
          onTogglePrivacy={() => void store.getState().togglePrivacyMode()}
          onRefreshAll={() => void store.getState().refreshAll(activePlatform, true, visibleKeys)}
          onOpenImport={() => store.getState().openImportDialog(defaultPlatform, "file")}
          onImportAllLocal={() => void store.getState().importAllDetectedLocal()}
          onOpenBackupExport={() =>
            store.getState().openBackupDialog({ initialTab: "export", platform: activePlatform })
          }
          onOpenRecycleBin={() => store.getState().setRecycleBinOpen(true)}
          onOpenSwitchHistory={() => store.getState().setSwitchHistoryOpen(true)}
          onReconcileLocal={() => void store.getState().reconcileLocal()}
          onOpenGroupManager={() => store.getState().setGroupManagerOpen(true)}
          onOpenTagManager={() => store.getState().setTagManagerOpen(true)}
          canRestartClient={Boolean(
            focusedClient && (focusedClient.clientExeExists || focusedClient.installKind === "msix"),
          )}
          onRestartClient={
            singlePlatform ? () => void store.getState().restartClient(singlePlatform) : undefined
          }
          onOpenPlatformUsage={(p) =>
            void openPlatformUsageWindow(env, p, resolveActiveUsageKey(snap, p, activeIds), "overview")
          }
          refreshStrategyBadge={
            QuotaRefreshModeBadges[settings.quotaRefreshStrategy?.mode ?? "hybrid"] ?? "混合"
          }
          onOpenRefreshStrategy={() => store.getState().setRefreshStrategyDialogOpen(true)}
          onOpenSettings={() => store.getState().setSettingsDialogOpen(true)}
        />

        {platformSubTab === "accounts" && (
          <BatchActionBar
            selectedCount={selectedKeys.size}
            totalVisibleCount={visibleCount}
            singlePlatform={singlePlatform}
            groups={groups}
            availableTags={singlePlatform ? fallbackTagsByPlatform[singlePlatform] : []}
            busy={batchBusy}
            onSelectAllVisible={() => store.getState().selectMany(visibleKeys)}
            onClearSelection={() => store.getState().clearSelection()}
            onBatchRefresh={() =>
              singlePlatform &&
              void store.getState().batchRefresh(singlePlatform, selectedIdsForPlatform)
            }
            onBatchUpdateTags={(m, tags) =>
              singlePlatform &&
              void store.getState().batchUpdateTags(singlePlatform, selectedIdsForPlatform, m, tags)
            }
            onCreateTag={
              singlePlatform
                ? (name) => store.getState().upsertTag(singlePlatform, name)
                : undefined
            }
            onOpenTagManager={() => store.getState().setTagManagerOpen(true)}
            onBatchAssignGroup={(gid) =>
              singlePlatform &&
              void store.getState().batchAssignGroup(singlePlatform, selectedIdsForPlatform, gid)
            }
            onBatchExport={() =>
              singlePlatform &&
              store.getState().openBackupDialog({
                initialTab: "export",
                platform: singlePlatform,
                accountIds: selectedIdsForPlatform,
              })
            }
            onBatchDelete={() =>
              singlePlatform &&
              selectedIdsForPlatform.length > 0 &&
              store.getState().setDeleteTarget({
                platform: singlePlatform,
                ids: selectedIdsForPlatform,
                label: `${selectedIdsForPlatform.length} 个已勾选账号`,
              })
            }
          />
        )}
      </div>

      {/* 独立滚动主内容区 */}
      <div className="flex flex-1 min-h-0 flex-col gap-3 overflow-y-auto px-4 pb-4 pt-1">
        {loading && !snap ? (
          <AIHubLoadingSkeleton />
        ) : showOverviewOnly && snap ? (
          <DashboardOverviewSection
            snapshot={snap}
            privacyMode={privacy}
            nowMs={nowMs}
            refreshingAll={refreshingAll}
            busySwitchKey={busySwitchKey}
            importingPlatform={importingPlatform}
            batchBusy={batchBusy}
            tabFilters={{
              codex: tabFilters.codex,
              antigravity: tabFilters.antigravity,
              workbuddy: tabFilters.workbuddy,
              trae: tabFilters.trae,
              qoder: tabFilters.qoder,
              kiro: tabFilters.kiro,
              cursor: tabFilters.cursor,
            }}
            onSelectPlatform={(p) => store.getState().setActivePlatform(p)}
            onSwitchAccount={(p, id) => void store.getState().switchAccount(p, id)}
            onRefreshPlatform={(p) =>
              void store.getState().refreshAll(
                p,
                true,
                buildPlatformVisibleKeys(
                  snap,
                  p,
                  tabFilters[p],
                  p === "trae" || p === "qoder" ? regionFilters[p] : "all",
                  activeIds[p],
                  currentFirst,
                  nowMs,
                ),
              )
            }
            onRestartClient={(p) => void store.getState().restartClient(p)}
            onImportLocal={(p) => void store.getState().importLocal(p)}
            onOpenImport={(p) => store.getState().openImportDialog(p, "file")}
            onCheckinAllWorkBuddy={() => void store.getState().performWorkBuddyCheckinAll()}
            onCheckinAllPlatform={(p) => void store.getState().performPlatformCheckinAll(p)}
          />
        ) : singlePlatform && platformSubTab === "instances" && snap ? (
          <AIHubInstancesHost platform={singlePlatform} />
        ) : singlePlatform && platformSubTab === "automation" && snap ? (
          <AIHubAutomationHost platform={singlePlatform} />
        ) : visibleCount === 0 ? (
          <AIHubEmptyState
            singlePlatform={singlePlatform}
            defaultPlatform={defaultPlatform}
            hasActiveFilter={hasActiveFilter}
            onResetFilters={() => {
              store.getState().resetFilters();
              if (singlePlatform === "trae" || singlePlatform === "qoder") {
                store.getState().setRegionFilter(singlePlatform, "all");
              }
            }}
            onOpenImportFile={(p) => store.getState().openImportDialog(p, "file")}
            onOpenImportOAuth={(p) => store.getState().openImportDialog(p, "oauth")}
            onImportLocal={() =>
              singlePlatform
                ? void store.getState().importLocal(singlePlatform)
                : void store.getState().importAllDetectedLocal()
            }
          />
        ) : viewMode === "list" ? (
          <CompactAccountTable
            singlePlatform={singlePlatform}
            canDragSort={canDragSort}
            rows={unifiedRows}
            selectedKeys={selectedKeys}
            busyRefreshKey={activeRefreshKey}
            busySwitchKey={busySwitchKey}
            busyCheckinId={busyCheckinId}
            restartOnSwitch={settings.restartOnSwitch}
            onReorder={handleReorder}
            onToggleSelect={(p, id) => store.getState().toggleSelect(p, id)}
            onToggleSelectAll={() =>
              selectedKeys.size === visibleKeys.length
                ? store.getState().clearSelection()
                : store.getState().selectMany(visibleKeys)
            }
            onCopyIdentity={(id) => void store.getState().copyText(id, "账号标识")}
            onOpenDetail={(p, id) => store.getState().setDetailTarget({ platform: p, id })}
            onSwitch={(p, id) => void store.getState().switchAccount(p, id)}
            onOpenLaunchOptions={(p, id, label) =>
              store.getState().setLaunchDialogTarget({
                platform: p,
                accountId: id,
                accountLabel: label,
              })
            }
            onExport={(platform, id, label) =>
              store.getState().openBackupDialog({
                initialTab: "export",
                initialMode: "cockpit_json",
                platform,
                accountIds: [id],
                singleAccountLabel: label,
              })
            }
            onEdit={(p, id) => openEditById(p, id)}
            onRefresh={(p, id) => void store.getState().refreshAccount(p, id, true)}
            onCheckin={(id) => void store.getState().performWorkBuddyCheckin(id)}
            onCheckinPlatform={(p, id) => void store.getState().performPlatformCheckin(p, id)}
            onInstallAgyCli={handleInstallAgyCli}
            onDelete={(platform, id, label) =>
              store.getState().setDeleteTarget({ platform, ids: [id], label })
            }
          />
        ) : viewMode === "compact" ? (
          <CompactAccountGrid
            singlePlatform={singlePlatform}
            canDragSort={canDragSort}
            codexAccounts={filteredCodex}
            antigravityAccounts={filteredAG}
            workBuddyAccounts={filteredWB}
            traeAccounts={filteredTrae}
            qoderAccounts={filteredQoder}
            kiroAccounts={filteredKiro}
            cursorAccounts={filteredCursor}
            activeIds={activeIds}
            selectedKeys={selectedKeys}
            busyRefreshKey={activeRefreshKey}
            busySwitchKey={busySwitchKey}
            busyCheckinId={busyCheckinId}
            privacyMode={privacy}
            restartOnSwitch={settings.restartOnSwitch}
            nowMs={nowMs}
            agyCliInstalling={agyCli.busy}
            agyCliReady={agyCli.ready}
            onReorder={handleReorder}
            onToggleSelect={(p, id) => store.getState().toggleSelect(p, id)}
            onCopyIdentity={(id) => void store.getState().copyText(id, "账号标识")}
            onOpenDetail={(p, id) => store.getState().setDetailTarget({ platform: p, id })}
            onSwitch={(p, id) => void store.getState().switchAccount(p, id)}
            onOpenLaunchOptions={(p, id, label) =>
              store.getState().setLaunchDialogTarget({
                platform: p,
                accountId: id,
                accountLabel: label,
              })
            }
            onRefresh={(p, id) => void store.getState().refreshAccount(p, id, true)}
            onCheckin={(id) => void store.getState().performWorkBuddyCheckin(id)}
            onCheckinPlatform={(p, id) => void store.getState().performPlatformCheckin(p, id)}
            onExport={(platform, id, label) =>
              store.getState().openBackupDialog({
                initialTab: "export",
                initialMode: "cockpit_json",
                platform,
                accountIds: [id],
                singleAccountLabel: label,
              })
            }
            onInstallAgyCli={handleInstallAgyCli}
          />
        ) : (
          <AccountGridSection
            singlePlatform={singlePlatform}
            canDragSort={canDragSort}
            codexAccounts={filteredCodex}
            antigravityAccounts={filteredAG}
            workBuddyAccounts={filteredWB}
            traeAccounts={filteredTrae}
            qoderAccounts={filteredQoder}
            kiroAccounts={filteredKiro}
            cursorAccounts={filteredCursor}
            activeIds={activeIds}
            groupNameById={groupNameById}
            selectedKeys={selectedKeys}
            busyRefreshKey={activeRefreshKey}
            busySwitchKey={busySwitchKey}
            busyCheckinId={busyCheckinId}
            privacyMode={privacy}
            restartOnSwitch={settings.restartOnSwitch}
            nowMs={nowMs}
            agyCliInstalling={agyCli.busy}
            agyCliReady={agyCli.ready}
            usageByPlatform={platformUsage.summariesByPlatform}
            usageCurrency={platformUsage.currency}
            usageFxRate={platformUsage.fxRate}
            onOpenPlatformUsage={(p, key) => void openPlatformUsageWindow(env, p, key, "overview")}
            onReorder={handleReorder}
            onToggleSelect={(p, id) => store.getState().toggleSelect(p, id)}
            onCopyIdentity={(id) => void store.getState().copyText(id, "账号标识")}
            onOpenDetail={(p, id) =>
              store.getState().setDetailTarget({ platform: p, id, section: "all" })
            }
            onOpenModels={(p, id) =>
              store.getState().setDetailTarget({ platform: p, id, section: "models" })
            }
            onSwitch={(p, id) => void store.getState().switchAccount(p, id)}
            onOpenLaunchOptions={(p, id, label) =>
              store.getState().setLaunchDialogTarget({
                platform: p,
                accountId: id,
                accountLabel: label,
              })
            }
            onRefresh={(p, id) => void store.getState().refreshAccount(p, id, true)}
            onReauth={(p, id) => {
              store.getState().openImportDialog(p, "oauth");
              void store.getState().startOAuth(p, "browser", id);
            }}
            onInstallAgyCli={handleInstallAgyCli}
            onCheckin={(id) => void store.getState().performWorkBuddyCheckin(id)}
            onCheckinPlatform={(p, id) => void store.getState().performPlatformCheckin(p, id)}
            onOpenValidation={(url) => void store.getState().openExternal(url)}
            onCopyValidation={(url) =>
              void store.getState().copyText(url, "验证链接（可粘贴到其他浏览器打开）")
            }
            onExport={(platform, id, label) =>
              store.getState().openBackupDialog({
                initialTab: "export",
                initialMode: "cockpit_json",
                platform,
                accountIds: [id],
                singleAccountLabel: label,
              })
            }
            onEditCodex={(acc) => openEditById("codex", acc.id)}
            onEditAG={(acc) => openEditById("antigravity", acc.id)}
            onEditWB={(acc) => openEditById("workbuddy", acc.id)}
            onEditAccount={(p, id) => openEditById(p, id)}
            onDelete={(platform, id, label) =>
              store.getState().setDeleteTarget({ platform, ids: [id], label })
            }
          />
        )}
      </div>

      <div className="pointer-events-none fixed bottom-4 right-4 z-40 flex flex-col items-end gap-2">
        <AIHubProgressBannerHost />
        <AntigravityCliFloatingCard
          visible={activePlatform === "antigravity" || agyCli.forceVisible}
          controller={agyCli}
          onPickManualPath={() => store.getState().pickClientExecutable("Antigravity CLI (agy)")}
          onSaveManualPath={async (exePath) => {
            await store.getState().updateSettings({
              customClientPaths: { ...(settings.customClientPaths ?? {}), antigravity_cli: exePath },
            });
          }}
          onCopyText={(text, lbl) => store.getState().copyText(text, lbl)}
          onRefreshAfterInstall={async () => {
            await (activeIds.antigravity
              ? store.getState().refreshAccount("antigravity", activeIds.antigravity, true)
              : store.getState().refreshAll("antigravity", false));
          }}
        />
      </div>

      <AIHubDialogsHost nowMs={nowMs} />
    </div>
  );
};

export const AIHubPage: React.FC = () => {
  const env = useAppEnvironment();
  const store = useScopedStore(() => createAIHubStore(env));

  return (
    <AIHubStoreContext.Provider store={store}>
      <AIHubPageContent />
    </AIHubStoreContext.Provider>
  );
};
