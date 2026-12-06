import React, { useMemo } from "react";
import { QuotaRefreshModeBadges } from "@mote/aihub-automation";
import type {
  AIHubSnapshot,
  AIPlatformId,
  AccountFilterCriteria,
  PlatformAccountUsageSummary,
  RegionFilterValue,
} from "@mote/aihub-core";
import { openPlatformUsageWindow } from "@mote/aihub-usage";
import { AIHubEmptyState } from "./AIHubEmptyState";
import { AIHubLoadingSkeleton } from "./AIHubLoadingSkeleton";
import { AIHubAutomationHost, AIHubInstancesHost } from "./AIHubPanelHosts";
import { AIHubStoreBoundary } from "./AIHubRuntimeProvider";
import { BatchActionBar } from "./BatchActionBar";
import { PlatformToolbar } from "./PlatformToolbar";
import { usePlatformWorkbench, type PlatformWorkbenchState } from "./usePlatformWorkbench";
import { CompactAccountGrid, type CompactAccountItem } from "./views/CompactAccountGrid";
import { CompactAccountTable, type UnifiedTableRow } from "./views/CompactAccountTable";
import { SortableAccountGrid } from "./views/SortableAccountGrid";
import { resolveActiveUsageKey } from "./workbenchHelpers";

export interface PlatformCardRenderContext {
  readonly wb: PlatformWorkbenchState;
  readonly sortable: boolean;
  readonly isActive: boolean;
  readonly selected: boolean;
  readonly groupName?: string;
  readonly busyRefresh: boolean;
  readonly busySwitch: boolean;
  readonly busyCheckin: boolean;
  readonly usageSummary?: PlatformAccountUsageSummary;
  readonly usageCurrency: string;
  readonly usageFxRate: number;
  readonly onOpenUsage: (accountKey: string) => void;
  readonly onToggleSelect: () => void;
  readonly onCopyIdentity: (identity: string) => void;
  readonly onOpenDetail: (section?: "all" | "models") => void;
  readonly onSwitch: () => void;
  readonly onOpenLaunchOptions: (label: string) => void;
  readonly onRefresh: () => void;
  readonly onReauth: () => void;
  readonly onExport: (label: string) => void;
  readonly onEdit: () => void;
  readonly onDelete: (label: string) => void;
  readonly onOpenExternal: (url: string) => void;
  readonly onCopyText: (text: string, label?: string) => void;
  readonly onCheckin: () => void;
}

export interface PlatformRowAdapterContext {
  readonly wb: PlatformWorkbenchState;
  readonly isActive: boolean;
  readonly groupName?: string;
  readonly refreshing: boolean;
}

export interface PlatformWorkbenchPageProps<T extends { readonly id: string; readonly groupId?: string }> {
  readonly platform: AIPlatformId;
  readonly selectFilteredAccounts: (
    snap: AIHubSnapshot,
    criteria: AccountFilterCriteria,
    regionFilter: RegionFilterValue,
  ) => readonly T[];
  readonly renderCard: (account: T, ctx: PlatformCardRenderContext) => React.ReactNode;
  readonly toCompactItem: (account: T, ctx: PlatformRowAdapterContext) => CompactAccountItem;
  readonly toTableRow: (account: T, ctx: PlatformRowAdapterContext) => UnifiedTableRow;
  readonly renderToolbarRightExtra?: (wb: PlatformWorkbenchState) => React.ReactNode;
  readonly renderToolbarAfterFilterExtra?: (wb: PlatformWorkbenchState) => React.ReactNode;
  readonly renderFloatingExtra?: (wb: PlatformWorkbenchState, visibleAccounts: readonly T[]) => React.ReactNode;
  readonly usageMenuLabel?: string;
  readonly hasExtraActiveFilter?: (wb: PlatformWorkbenchState) => boolean;
  readonly onResetExtraFilters?: (wb: PlatformWorkbenchState) => void;
}

function PlatformWorkbenchInner<T extends { readonly id: string; readonly groupId?: string }>({
  platform,
  selectFilteredAccounts,
  renderCard,
  toCompactItem,
  toTableRow,
  renderToolbarRightExtra,
  renderToolbarAfterFilterExtra,
  renderFloatingExtra,
  usageMenuLabel,
  hasExtraActiveFilter,
  onResetExtraFilters,
}: PlatformWorkbenchPageProps<T>): React.ReactElement {
  const wb = usePlatformWorkbench(platform);
  const {
    env,
    store,
    snap,
    loading,
    refreshingAll,
    reconciling,
    batchBusy,
    platformSubTab,
    viewMode,
    currentFirst,
    selectedKeys,
    activeFilter,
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
    activeRefreshKey,
    busySwitchKey,
    busyCheckinId,
    handleReorder,
    openEditById,
  } = wb;

  const { searchQuery, groupFilters, tierFilters, healthFilters, tagFilters, sortBy } = activeFilter;

  const visibleAccounts = useMemo(
    () => (snap ? selectFilteredAccounts(snap, filterCriteria, regionFilter) : []),
    [snap, selectFilteredAccounts, filterCriteria, regionFilter],
  );

  const visibleKeys = useMemo(
    () => visibleAccounts.map((acc) => `${platform}:${acc.id}`),
    [visibleAccounts, platform],
  );

  const hasActiveFilter = Boolean(
    searchQuery.trim() ||
      groupFilters.length > 0 ||
      tierFilters.length > 0 ||
      healthFilters.length > 0 ||
      tagFilters.length > 0 ||
      hasExtraActiveFilter?.(wb),
  );

  const canDragSort =
    platformSubTab === "accounts" && sortBy === "manual" && visibleAccounts.length > 1;

  const showFilterPopover =
    Boolean(snap) &&
    platformSubTab === "accounts" &&
    (scopedTotalCount > 0 || hasActiveFilter);

  const compactItems = useMemo(
    () =>
      viewMode === "compact"
        ? visibleAccounts.map((acc) =>
            toCompactItem(acc, {
              wb,
              isActive: activeAccountId === acc.id,
              groupName: acc.groupId ? groupNameById.get(acc.groupId) : undefined,
              refreshing: activeRefreshKey === `${platform}:${acc.id}`,
            }),
          )
        : [],
    [viewMode, visibleAccounts, toCompactItem, wb, activeAccountId, groupNameById, activeRefreshKey, platform],
  );

  const tableRows = useMemo(
    () =>
      viewMode === "list"
        ? visibleAccounts.map((acc) =>
            toTableRow(acc, {
              wb,
              isActive: activeAccountId === acc.id,
              groupName: acc.groupId ? groupNameById.get(acc.groupId) : undefined,
              refreshing: activeRefreshKey === `${platform}:${acc.id}`,
            }),
          )
        : [],
    [viewMode, visibleAccounts, toTableRow, wb, activeAccountId, groupNameById, activeRefreshKey, platform],
  );

  const usageSummaries = platformUsage.summariesByPlatform[platform];

  return (
    <div
      className="flex h-full min-h-0 flex-col overflow-hidden"
      data-testid={`ai-platform-page-${platform}`}
    >
      <div className="flex shrink-0 flex-col gap-2.5 px-4 pt-3.5 pb-2">
        <PlatformToolbar
          platform={platform}
          viewMode={viewMode}
          privacyMode={privacy}
          refreshingAll={refreshingAll}
          reconciling={reconciling}
          searchQuery={searchQuery}
          summary={snap?.summary}
          usageMenuLabel={usageMenuLabel}
          subTabContext={{
            activeSubTab: platformSubTab,
            accountsCount: scopedTotalCount,
            instancesCount: scopedInstancesCount,
            wakeupCount: scopedWakeupCount,
            onChangeSubTab: (tab) => store.getState().setPlatformSubTab(platform, tab),
          }}
          rightExtra={renderToolbarRightExtra?.(wb)}
          afterFilterExtra={renderToolbarAfterFilterExtra?.(wb)}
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
            onToggleGroup: (gid) => store.getState().toggleGroupFilter(platform, gid),
            onToggleTier: (t) => store.getState().toggleTierFilter(platform, t),
            onToggleHealth: (h) => store.getState().toggleHealthFilter(platform, h),
            onToggleTag: (t) => store.getState().toggleTagFilter(platform, t),
            onClearGroups: () => store.getState().setGroupFilters(platform, []),
            onClearTiers: () => store.getState().setTierFilters(platform, []),
            onClearHealth: () => store.getState().setHealthFilters(platform, []),
            onClearTags: () => store.getState().setTagFilters(platform, []),
            onSortChange: (s) => store.getState().setSortBy(platform, s),
            onToggleCurrentFirst: () => store.getState().setCurrentFirst(!currentFirst),
            onSelectPreset: (pid) => store.getState().selectConfigPreset(platform, pid),
            onSavePreset: (name, overwriteId) =>
              store.getState().saveConfigPreset(platform, name, overwriteId),
            onDeletePreset: (pid) => store.getState().deleteConfigPreset(platform, pid),
            onResetFilters: () => {
              store.getState().resetFilters(platform);
              onResetExtraFilters?.(wb);
            },
            onOpenGroupManager: () => store.getState().openGroupManager(platform),
            onOpenTagManager: () => store.getState().openTagManager(platform),
          }}
          onSearchChange={(q) => store.getState().setSearchQuery(platform, q)}
          onToggleViewMode={() => store.getState().cycleViewMode()}
          onTogglePrivacy={() => void store.getState().togglePrivacyMode()}
          onRefreshAll={() => void store.getState().refreshAll(platform, true, visibleKeys)}
          onOpenImport={() => store.getState().openImportDialog(platform, "file")}
          onImportLocal={() => void store.getState().importLocal(platform)}
          onImportAllLocal={() => void store.getState().importAllDetectedLocal()}
          onOpenBackupExport={() =>
            store.getState().openBackupDialog({ initialTab: "export", platform })
          }
          onOpenRecycleBin={() => store.getState().setRecycleBinOpen(true)}
          onOpenSwitchHistory={() => store.getState().setSwitchHistoryOpen(true)}
          onReconcileLocal={() => void store.getState().reconcileLocal()}
          onOpenGroupManager={() => store.getState().openGroupManager(platform)}
          onOpenTagManager={() => store.getState().openTagManager(platform)}
          canRestartClient={Boolean(
            focusedClient && (focusedClient.clientExeExists || focusedClient.installKind === "msix"),
          )}
          onRestartClient={() => void store.getState().restartClient(platform)}
          onOpenPlatformUsage={() =>
            void openPlatformUsageWindow(
              env,
              platform,
              resolveActiveUsageKey(snap, platform, activeIds),
              "overview",
            )
          }
          refreshStrategyBadge={
            QuotaRefreshModeBadges[settings.quotaRefreshStrategy?.mode ?? "hybrid"] ?? "混合"
          }
          onOpenRefreshStrategy={() => store.getState().openRefreshStrategy(platform)}
          onOpenSettings={() => store.getState().setSettingsDialogOpen(true)}
        />

        {platformSubTab === "accounts" && (
          <BatchActionBar
            selectedCount={selectedIdsForPlatform.length}
            totalVisibleCount={visibleAccounts.length}
            singlePlatform={platform}
            groups={groups}
            availableTags={fallbackTagsByPlatform[platform]}
            busy={batchBusy}
            onSelectAllVisible={() => store.getState().selectMany(visibleKeys)}
            onClearSelection={() => store.getState().clearSelectionForPlatform(platform)}
            onBatchRefresh={() =>
              void store.getState().batchRefresh(platform, selectedIdsForPlatform)
            }
            onBatchUpdateTags={(m, tags) =>
              void store.getState().batchUpdateTags(platform, selectedIdsForPlatform, m, tags)
            }
            onCreateTag={(name) => store.getState().upsertTag(platform, name)}
            onOpenTagManager={() => store.getState().openTagManager(platform)}
            onBatchAssignGroup={(gid) =>
              void store.getState().batchAssignGroup(platform, selectedIdsForPlatform, gid)
            }
            onBatchExport={() =>
              store.getState().openBackupDialog({
                initialTab: "export",
                platform,
                accountIds: selectedIdsForPlatform,
              })
            }
            onBatchDelete={() =>
              selectedIdsForPlatform.length > 0 &&
              store.getState().setDeleteTarget({
                platform,
                ids: selectedIdsForPlatform,
                label: `${selectedIdsForPlatform.length} 个已勾选账号`,
              })
            }
          />
        )}
      </div>

      <div className="flex flex-1 min-h-0 flex-col gap-3 overflow-y-auto px-4 pb-4 pt-1">
        {loading && !snap ? (
          <AIHubLoadingSkeleton />
        ) : platformSubTab === "instances" && snap ? (
          <AIHubInstancesHost platform={platform} />
        ) : platformSubTab === "automation" && snap ? (
          <AIHubAutomationHost platform={platform} />
        ) : visibleAccounts.length === 0 ? (
          <AIHubEmptyState
            singlePlatform={platform}
            defaultPlatform={platform}
            hasActiveFilter={hasActiveFilter}
            onResetFilters={() => {
              store.getState().resetFilters(platform);
              onResetExtraFilters?.(wb);
            }}
            onOpenImportFile={(p) => store.getState().openImportDialog(p, "file")}
            onOpenImportOAuth={(p) => store.getState().openImportDialog(p, "oauth")}
            onImportLocal={() => void store.getState().importLocal(platform)}
          />
        ) : viewMode === "list" ? (
          <CompactAccountTable
            singlePlatform={platform}
            canDragSort={canDragSort}
            rows={tableRows}
            selectedKeys={selectedKeys}
            busyRefreshKey={activeRefreshKey}
            busySwitchKey={busySwitchKey}
            busyCheckinId={busyCheckinId}
            restartOnSwitch={settings.restartOnSwitch}
            onReorder={(_p, orderedIds) => handleReorder(orderedIds)}
            onToggleSelect={(p, id) => store.getState().toggleSelect(p, id)}
            onToggleSelectAll={() =>
              selectedIdsForPlatform.length === visibleKeys.length
                ? store.getState().clearSelectionForPlatform(platform)
                : store.getState().selectMany(visibleKeys)
            }
            onCopyIdentity={(id) => void store.getState().copyText(id, "账号标识")}
            onOpenDetail={(p, id) => store.getState().setDetailTarget({ platform: p, id })}
            onSwitch={(p, id) => void store.getState().switchAccount(p, id)}
            onOpenLaunchOptions={(p, id, label) =>
              store.getState().setLaunchDialogTarget({ platform: p, accountId: id, accountLabel: label })
            }
            onExport={(p, id, label) =>
              store.getState().openBackupDialog({
                initialTab: "export",
                initialMode: "cockpit_json",
                platform: p,
                accountIds: [id],
                singleAccountLabel: label,
              })
            }
            onEdit={(_p, id) => openEditById(id)}
            onRefresh={(p, id) => void store.getState().refreshAccount(p, id, true)}
            onCheckin={(id) => void store.getState().performWorkBuddyCheckin(id)}
            onCheckinPlatform={(p, id) => void store.getState().performPlatformCheckin(p, id)}
            onDelete={(p, id, label) =>
              store.getState().setDeleteTarget({ platform: p, ids: [id], label })
            }
          />
        ) : viewMode === "compact" ? (
          <CompactAccountGrid
            singlePlatform={platform}
            canDragSort={canDragSort}
            items={compactItems}
            selectedKeys={selectedKeys}
            busyRefreshKey={activeRefreshKey}
            busySwitchKey={busySwitchKey}
            busyCheckinId={busyCheckinId}
            restartOnSwitch={settings.restartOnSwitch}
            onReorder={(_p, orderedIds) => handleReorder(orderedIds)}
            onToggleSelect={(p, id) => store.getState().toggleSelect(p, id)}
            onCopyIdentity={(id) => void store.getState().copyText(id, "账号标识")}
            onOpenDetail={(p, id) => store.getState().setDetailTarget({ platform: p, id })}
            onSwitch={(p, id) => void store.getState().switchAccount(p, id)}
            onOpenLaunchOptions={(p, id, label) =>
              store.getState().setLaunchDialogTarget({ platform: p, accountId: id, accountLabel: label })
            }
            onRefresh={(p, id) => void store.getState().refreshAccount(p, id, true)}
            onCheckin={(id) => void store.getState().performWorkBuddyCheckin(id)}
            onCheckinPlatform={(p, id) => void store.getState().performPlatformCheckin(p, id)}
            onExport={(p, id, label) =>
              store.getState().openBackupDialog({
                initialTab: "export",
                initialMode: "cockpit_json",
                platform: p,
                accountIds: [id],
                singleAccountLabel: label,
              })
            }
          />
        ) : (
          <SortableAccountGrid
            items={visibleAccounts}
            canDragSort={canDragSort}
            onReorder={handleReorder}
            renderCard={(acc, sortable) => {
              const key = `${platform}:${acc.id}`;
              return renderCard(acc, {
                wb,
                sortable,
                isActive: activeAccountId === acc.id,
                selected: selectedKeys.has(key),
                groupName: acc.groupId ? groupNameById.get(acc.groupId) : undefined,
                busyRefresh: activeRefreshKey === key,
                busySwitch: busySwitchKey === key,
                busyCheckin:
                  busyCheckinId === key || (platform === "workbuddy" && busyCheckinId === acc.id),
                usageSummary: usageSummaries?.[acc.id],
                usageCurrency: platformUsage.currency,
                usageFxRate: platformUsage.fxRate,
                onOpenUsage: (accountKey) =>
                  void openPlatformUsageWindow(env, platform, accountKey, "overview"),
                onToggleSelect: () => store.getState().toggleSelect(platform, acc.id),
                onCopyIdentity: (identity) => void store.getState().copyText(identity, "账号标识"),
                onOpenDetail: (section = "all") =>
                  store.getState().setDetailTarget({ platform, id: acc.id, section }),
                onSwitch: () => void store.getState().switchAccount(platform, acc.id),
                onOpenLaunchOptions: (label) =>
                  store
                    .getState()
                    .setLaunchDialogTarget({ platform, accountId: acc.id, accountLabel: label }),
                onRefresh: () => void store.getState().refreshAccount(platform, acc.id, true),
                onReauth: () => {
                  store.getState().openImportDialog(platform, "oauth");
                  void store.getState().startOAuth(platform, "browser", acc.id);
                },
                onExport: (label) =>
                  store.getState().openBackupDialog({
                    initialTab: "export",
                    initialMode: "cockpit_json",
                    platform,
                    accountIds: [acc.id],
                    singleAccountLabel: label,
                  }),
                onEdit: () => openEditById(acc.id),
                onDelete: (label) =>
                  store.getState().setDeleteTarget({ platform, ids: [acc.id], label }),
                onOpenExternal: (url) => void store.getState().openExternal(url),
                onCopyText: (text, lbl) => void store.getState().copyText(text, lbl),
                onCheckin: () => {
                  if (platform === "workbuddy") {
                    void store.getState().performWorkBuddyCheckin(acc.id);
                  } else if (platform === "trae" || platform === "qoder") {
                    void store.getState().performPlatformCheckin(platform, acc.id);
                  }
                },
              });
            }}
          />
        )}
      </div>

      {renderFloatingExtra && (
        <div className="pointer-events-none fixed bottom-16 right-4 z-40 flex flex-col items-end gap-2">
          {renderFloatingExtra(wb, visibleAccounts)}
        </div>
      )}
    </div>
  );
}

export function PlatformWorkbenchPage<T extends { readonly id: string; readonly groupId?: string }>(
  props: PlatformWorkbenchPageProps<T>,
): React.ReactElement {
  return (
    <AIHubStoreBoundary fallbackScope={props.platform}>
      <PlatformWorkbenchInner {...props} />
    </AIHubStoreBoundary>
  );
}
