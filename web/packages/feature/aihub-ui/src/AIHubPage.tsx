import React from "react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { useScopedStore } from "@mote/core-foundation";
import { AIHubStoreContext, createAIHubStore, type AIPlatformId } from "@mote/aihub-core";
import { openPlatformUsageWindow } from "@mote/aihub-usage";
import { QuotaRefreshModeBadges } from "@mote/aihub-automation";
import { AntigravityCliFloatingCard } from "@mote/aihub-platforms";
import { AIHubDialogsHost, AIHubProgressBannerHost } from "./AIHubDialogsHost";
import { AIHubToolbar } from "./AIHubToolbar";
import { AIHubWorkbenchBody } from "./AIHubWorkbenchBody";
import { BatchActionBar } from "./BatchActionBar";
import { resolveActiveUsageKey } from "./aihubPageHelpers";
import { useAIHubWorkbench } from "./useAIHubWorkbench";

const AIHubPageContent: React.FC = () => {
  const wb = useAIHubWorkbench();
  const {
    env,
    store,
    snap,
    nowMs,
    refreshingAll,
    reconciling,
    batchBusy,
    activePlatform,
    hiddenPlatforms,
    platformSubTab,
    viewMode,
    currentFirst,
    regionFilters,
    selectedKeys,
    activeFilter,
    configPresets,
    activePresetId,
    settings,
    privacy,
    activeIds,
    groups,
    agyCli,
    scopedTags,
    categoryCounts,
    fallbackTagsByPlatform,
    scopedTiers,
    visibleCount,
    scopedTotalCount,
    singlePlatform,
    regionFilterCounts,
    hasActiveFilter,
    visibleKeys,
    selectedIdsForPlatform,
  } = wb;

  const { searchQuery, groupFilters, tierFilters, healthFilters, tagFilters, sortBy } = activeFilter;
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
  const showFilterPopover =
    Boolean(snap) &&
    (singlePlatform !== null || (activePlatform === "all" && Boolean(searchQuery.trim()))) &&
    platformSubTab === "accounts" &&
    (scopedTotalCount > 0 || hasActiveFilter);

  return (
    <div className="flex h-full min-h-0 flex-col overflow-hidden" data-testid="aihub-page">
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

      <div className="flex flex-1 min-h-0 flex-col gap-3 overflow-y-auto px-4 pb-4 pt-1">
        <AIHubWorkbenchBody wb={wb} />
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
