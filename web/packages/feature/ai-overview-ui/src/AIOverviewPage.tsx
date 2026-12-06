import React, { useEffect, useMemo, useState } from "react";
import { QuotaRefreshModeBadges } from "@mote/aihub-automation";
import {
  AIHubStoreContext,
  DefaultAIHubSettings,
  isQoderCNChannel,
  isTraeCNVariant,
  resolveMetaEditTarget,
  type AIPlatformId,
} from "@mote/aihub-core";
import {
  AIHubEmptyState,
  AIHubLoadingSkeleton,
  AIHubStoreBoundary,
  CompactAccountTable,
  buildPlatformVisibleKeys,
} from "@mote/aihub-workbench";
import { useOptionalMoteNavigation } from "@mote/core-navigation";
import { AIOverviewToolbar } from "./AIOverviewToolbar";
import { DashboardOverviewSection } from "./DashboardOverviewSection";
import { buildOverviewSearchRows } from "./overviewSearchRows";

const AIOverviewPageContent: React.FC = () => {
  const nav = useOptionalMoteNavigation();
  const store = AIHubStoreContext.useStoreApi();
  const {
    snapshot: snap,
    loading,
    refreshingAll,
    reconciling,
    batchBusy,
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

  const settings = snap?.settings ?? DefaultAIHubSettings;
  const privacy = settings.privacyMode;
  const activeIds = snap?.activeAccountIds ?? {};
  const groups = snap?.groups ?? [];
  const groupNameById = useMemo(() => new Map(groups.map((g) => [g.id, g.name])), [groups]);
  const searchQuery = tabFilters.all.searchQuery;
  const isSearching = Boolean(searchQuery.trim());

  const traeCNCount = useMemo(
    () => (snap?.traeAccounts ?? []).filter((a) => isTraeCNVariant(a.variant)).length,
    [snap?.traeAccounts],
  );
  const qoderCNCount = useMemo(
    () => (snap?.qoderAccounts ?? []).filter((a) => isQoderCNChannel(a.channel)).length,
    [snap?.qoderAccounts],
  );

  const searchRows = useMemo(() => {
    if (!snap || !isSearching) return [];
    return buildOverviewSearchRows(
      snap,
      searchQuery,
      activeIds,
      groupNameById,
      privacy,
      currentFirst,
      nowMs,
    );
  }, [snap, isSearching, searchQuery, activeIds, groupNameById, privacy, currentFirst, nowMs]);

  const navigateToPlatform = (platform: AIPlatformId) => {
    nav?.navigate(platform);
  };

  const openEditById = (platform: AIPlatformId, id: string) => {
    const target = resolveMetaEditTarget(snap ?? null, platform, id);
    if (target) store.getState().setMetaEditTarget(target);
  };

  return (
    <div className="flex h-full min-h-0 flex-col overflow-hidden" data-testid="ai-overview-page">
      <div className="flex shrink-0 flex-col gap-2.5 px-4 pt-3.5 pb-2">
        <AIOverviewToolbar
          summary={snap?.summary}
          traeCNCount={traeCNCount}
          qoderCNCount={qoderCNCount}
          privacyMode={privacy}
          refreshingAll={refreshingAll}
          reconciling={reconciling}
          batchBusy={batchBusy}
          searchQuery={searchQuery}
          refreshStrategyBadge={
            QuotaRefreshModeBadges[settings.quotaRefreshStrategy?.mode ?? "hybrid"] ?? "混合"
          }
          onSearchChange={(q) => store.getState().setSearchQuery("all", q)}
          onTogglePrivacy={() => void store.getState().togglePrivacyMode()}
          onRefreshAll={() => void store.getState().refreshAll("all", true)}
          onOpenImport={() => store.getState().openImportDialog("codex", "file")}
          onImportAllLocal={() => void store.getState().importAllDetectedLocal()}
          onOpenBackupExport={() =>
            store.getState().openBackupDialog({ initialTab: "export", platform: "all" })
          }
          onOpenRecycleBin={() => store.getState().setRecycleBinOpen(true)}
          onOpenSwitchHistory={() => store.getState().setSwitchHistoryOpen(true)}
          onReconcileLocal={() => void store.getState().reconcileLocal()}
          onOpenGroupManager={() => store.getState().openGroupManager("codex")}
          onOpenTagManager={() => store.getState().openTagManager("codex")}
          onOpenRefreshStrategy={() => store.getState().openRefreshStrategy("all")}
          onOpenSettings={() => store.getState().setSettingsDialogOpen(true)}
          onCheckinAllWorkBuddy={() => void store.getState().performWorkBuddyCheckinAll()}
          onCheckinAllPlatform={(p) => void store.getState().performPlatformCheckinAll(p)}
        />
      </div>

      <div className="flex flex-1 min-h-0 flex-col gap-3 overflow-y-auto px-4 pb-4 pt-1">
        {loading && !snap ? (
          <AIHubLoadingSkeleton />
        ) : !snap ? null : !isSearching ? (
          <DashboardOverviewSection
            snapshot={snap}
            privacyMode={privacy}
            nowMs={nowMs}
            refreshingAll={refreshingAll}
            busySwitchKey={busySwitchKey}
            importingPlatform={importingPlatform}
            batchBusy={batchBusy}
            hideSummaryBar
            tabFilters={{
              codex: tabFilters.codex,
              antigravity: tabFilters.antigravity,
              workbuddy: tabFilters.workbuddy,
              trae: tabFilters.trae,
              qoder: tabFilters.qoder,
              kiro: tabFilters.kiro,
              cursor: tabFilters.cursor,
            }}
            onSelectPlatform={navigateToPlatform}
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
        ) : searchRows.length === 0 ? (
          <AIHubEmptyState
            singlePlatform={null}
            defaultPlatform="codex"
            hasActiveFilter
            onResetFilters={() => store.getState().resetFilters("all")}
            onOpenImportFile={(p) => store.getState().openImportDialog(p, "file")}
            onOpenImportOAuth={(p) => store.getState().openImportDialog(p, "oauth")}
            onImportLocal={() => void store.getState().importAllDetectedLocal()}
          />
        ) : (
          <CompactAccountTable
            singlePlatform={null}
            hideSelection
            rows={searchRows}
            selectedKeys={selectedKeys}
            busyRefreshKey={activeRefreshKey}
            busySwitchKey={busySwitchKey}
            busyCheckinId={busyCheckinId}
            restartOnSwitch={settings.restartOnSwitch}
            onToggleSelect={(p, id) => store.getState().toggleSelect(p, id)}
            onToggleSelectAll={() => {}}
            onCopyIdentity={(id) => void store.getState().copyText(id, "账号标识")}
            onOpenDetail={(p, id) => store.getState().setDetailTarget({ platform: p, id })}
            onOpenPlatformTab={navigateToPlatform}
            onSwitch={(p, id) => void store.getState().switchAccount(p, id)}
            onOpenLaunchOptions={(p, id, label) =>
              store.getState().setLaunchDialogTarget({ platform: p, accountId: id, accountLabel: label })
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
            onDelete={(platform, id, label) =>
              store.getState().setDeleteTarget({ platform, ids: [id], label })
            }
          />
        )}
      </div>
    </div>
  );
};

export const AIOverviewPage: React.FC = () => (
  <AIHubStoreBoundary fallbackScope="all">
    <AIOverviewPageContent />
  </AIHubStoreBoundary>
);
