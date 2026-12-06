import React, { useEffect, useMemo, useState } from "react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { useObserveState, useScopedViewModel } from "@mote/core-foundation";
import { DefaultAIHubSettings, DefaultAntigravitySmartRefreshSettings, type AIPlatformId } from "./types";
import { MoteConfirmDialog, showMoteToast } from "@mote/core-design-system";
import { PlatformUsageModal } from "./usage/PlatformUsageModal";
import { usePlatformUsage } from "./usage/usePlatformUsage";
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
  resolveDetailAccount,
} from "./aihubPageHelpers";
import { AccountGridSection } from "./AccountGridSection";
import { AIHubLoadingSkeleton } from "./AIHubLoadingSkeleton";
import { AIHubToolbar } from "./AIHubToolbar";
import { resolveMetaEditTarget } from "./AIHubState";
import { AIHubViewModel } from "./AIHubViewModel";
import { detectAntigravityCliIssue } from "./cards/antigravityErrorAction";
import { useAgyCliController } from "./useAgyCliInstaller";
import { BatchActionBar } from "./BatchActionBar";
import { CompactAccountGrid } from "./CompactAccountGrid";
import { CompactAccountTable, buildUnifiedTableRows } from "./CompactAccountTable";
import { DashboardOverviewSection } from "./DashboardOverviewSection";
import { AccountDetailDialog, type ResolvedDetailAccount } from "./dialogs/AccountDetailDialog";
import { AccountLaunchDialog } from "./dialogs/AccountLaunchDialog";
import { AccountMetaDialog } from "./dialogs/AccountMetaDialog";
import { AIHubSettingsDialog } from "./dialogs/AIHubSettingsDialog";
import { BackupExportDialog } from "./dialogs/BackupExportDialog";
import { GroupManagerDialog } from "./dialogs/GroupManagerDialog";
import { ImportWizardDialog } from "./dialogs/ImportWizardDialog";
import { RecycleBinDialog } from "./dialogs/RecycleBinDialog";
import { SwitchHistoryDialog } from "./dialogs/SwitchHistoryDialog";
import { TagManagerDialog } from "./dialogs/TagManagerDialog";
import { AutomationPanel } from "./panels/AutomationPanel";
import { InstancesPanel } from "./panels/InstancesPanel";
import { AntigravityCliFloatingCard } from "./AntigravityCliFloatingCard";
import { PlatformMetaMap, maskIdentity } from "./platformMeta";
import { ProgressBanner } from "./ProgressBanner";
import { useForegroundActiveRefresh } from "./useForegroundActiveRefresh";

export const AIHubPage: React.FC = () => {
  const env = useAppEnvironment();
  const vm = useScopedViewModel(() => new AIHubViewModel(env));
  const state = useObserveState(vm.state);
  const [nowMs, setNowMs] = useState(() => Date.now());

  useEffect(() => {
    const timer = setInterval(() => setNowMs(Date.now()), 30_000);
    return () => clearInterval(timer);
  }, []);

  useForegroundActiveRefresh(() => {
    void vm.refreshActiveOnForeground(state.activePlatform);
  });

  const snap = state.snapshot;
  const settings = snap?.settings ?? DefaultAIHubSettings;
  const privacy = settings.privacyMode;
  const activeIds = snap?.activeAccountIds ?? {};
  const groups = snap?.groups ?? [];
  const registeredTags = snap?.tags ?? [];
  const groupNameById = useMemo(() => new Map(groups.map((g) => [g.id, g.name])), [groups]);

  const baseCriteria = useMemo(
    () => ({
      keyword: state.searchQuery,
      groupFilters: state.groupFilters,
      tierFilters: state.tierFilters,
      healthFilters: state.healthFilters,
      tagFilters: state.tagFilters,
      sortBy: state.sortBy,
      currentFirst: state.currentFirst,
      nowMs,
    }),
    [
      state.searchQuery,
      state.groupFilters,
      state.tierFilters,
      state.healthFilters,
      state.tagFilters,
      state.sortBy,
      state.currentFirst,
      nowMs,
    ],
  );

  const filtered = useMemo(
    () =>
      computeFilteredPlatformAccounts(snap, state.activePlatform, baseCriteria, activeIds, state.regionFilters),
    [snap, state.activePlatform, baseCriteria, activeIds, state.regionFilters],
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
    enabled: state.activePlatform === "antigravity" || filteredAG.some((a) => detectAntigravityCliIssue(a) !== null),
  });
  const visibleUsagePlatforms = useMemo(
    () => collectVisibleUsagePlatforms(snap, state.activePlatform, filtered),
    [snap, state.activePlatform, filtered],
  );
  const platformUsage = usePlatformUsage(env, visibleUsagePlatforms);
  const handleInstallAgyCli = () => void agyCli.installOrReveal();
  const extraLists = useMemo(() => extractExtraLists(snap), [snap]);

  const scopedTags = useMemo(
    () => collectScopedTags(state.activePlatform, snap?.codexAccounts ?? [], snap?.antigravityAccounts ?? [], snap?.workBuddyAccounts ?? [], registeredTags, extraLists),
    [state.activePlatform, snap?.codexAccounts, snap?.antigravityAccounts, snap?.workBuddyAccounts, registeredTags, extraLists],
  );
  const categoryCounts = useMemo(
    () => collectScopedCategoryCounts(state.activePlatform, snap?.codexAccounts ?? [], snap?.antigravityAccounts ?? [], snap?.workBuddyAccounts ?? [], registeredTags, extraLists),
    [state.activePlatform, snap?.codexAccounts, snap?.antigravityAccounts, snap?.workBuddyAccounts, registeredTags, extraLists],
  );
  const tagUsageCountsByPlatform = useMemo(() => buildTagUsageCountsByPlatform(snap, registeredTags), [snap, registeredTags]);
  const fallbackTagsByPlatform = useMemo(() => buildFallbackTagsByPlatform(tagUsageCountsByPlatform), [tagUsageCountsByPlatform]);
  const scopedTiers = useMemo(() => Object.keys(categoryCounts.tierCounts), [categoryCounts.tierCounts]);

  const visibleCount =
    filteredCodex.length + filteredAG.length + filteredWB.length + filteredTrae.length + filteredQoder.length + filteredKiro.length + filteredCursor.length;
  const scopedTotalCount = getScopedTotalCount(snap, state.activePlatform);
  const singlePlatform: AIPlatformId | null = state.activePlatform === "all" ? null : state.activePlatform;
  const regionFilterCounts = singlePlatform === "trae" || singlePlatform === "qoder" ? countPlatformRegions(snap, singlePlatform) : null;
  const hasActiveFilter = Boolean(
    state.searchQuery.trim() ||
      state.groupFilters.length > 0 ||
      state.tierFilters.length > 0 ||
      state.healthFilters.length > 0 ||
      state.tagFilters.length > 0 ||
      (singlePlatform === "trae" && state.regionFilters.trae !== "all") ||
      (singlePlatform === "qoder" && state.regionFilters.qoder !== "all"),
  );
  const showOverviewOnly = state.activePlatform === "all" && !state.searchQuery.trim();
  const canDragSort =
    singlePlatform !== null &&
    state.platformSubTab === "accounts" &&
    state.sortBy === "manual" &&
    visibleCount > 1;

  const handleReorder = (platform: AIPlatformId, reorderedVisibleIds: string[]) => {
    if (!snap) return;
    const allSortedIds = getSortedAccountIds(snap, platform);
    const activeId = activeIds[platform];
    if (state.currentFirst && activeId && reorderedVisibleIds.includes(activeId) && reorderedVisibleIds[0] !== activeId) {
      vm.state.setCurrentFirst(false);
      showMoteToast("已取消当前号置顶以应用手动排序");
    }
    void vm.reorderAccounts(platform, mergeVisibleReorder(allSortedIds, reorderedVisibleIds));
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
    [filteredCodex, filteredAG, filteredWB, filteredTrae, filteredQoder, filteredKiro, filteredCursor, activeIds, privacy, groupNameById, nowMs, agyCli.busy, agyCli.ready],
  );

  const visibleKeys = useMemo(() => unifiedRows.map((r) => `${r.platform}:${r.id}`), [unifiedRows]);
  const activeRefreshKey = state.busyRefreshKey ?? (state.progress?.status === "running" && state.progress.currentKey ? state.progress.currentKey : null);

  const selectedIdsForPlatform = useMemo(() => {
    if (!singlePlatform) return [];
    const prefix = `${singlePlatform}:`;
    return Array.from(state.selectedKeys)
      .filter((k) => k.startsWith(prefix))
      .map((k) => k.slice(prefix.length));
  }, [singlePlatform, state.selectedKeys]);

  const resolvedDetail: ResolvedDetailAccount | null = useMemo(
    () => resolveDetailAccount(snap, state.detailTarget),
    [state.detailTarget, snap],
  );

  const focusedClient = singlePlatform ? snap?.clients.find((c) => c.platform === singlePlatform) : undefined;
  const launchClient = state.launchDialogTarget
    ? snap?.clients.find((c) => c.platform === state.launchDialogTarget?.platform)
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
    if (target) vm.state.setMetaEditTarget(target);
  };

  const showFilterPopover =
    Boolean(snap) &&
    (singlePlatform !== null || (state.activePlatform === "all" && Boolean(state.searchQuery.trim()))) &&
    state.platformSubTab === "accounts" &&
    (scopedTotalCount > 0 || hasActiveFilter);

  return (
    <div className="flex h-full min-h-0 flex-col overflow-hidden" data-testid="aihub-page">
      {/* 固定顶部区：单行融合顶栏 + 批量操作条 */}
      <div className="flex shrink-0 flex-col gap-2.5 px-4 pt-3.5 pb-2">
        <AIHubToolbar
          activePlatform={state.activePlatform}
          hiddenPlatforms={state.hiddenPlatforms}
          viewMode={state.viewMode}
          privacyMode={privacy}
          refreshingAll={state.refreshingAll}
          reconciling={state.reconciling}
          searchQuery={state.searchQuery}
          summary={snap?.summary}
          subTabContext={
            snap && singlePlatform
              ? {
                  activeSubTab: state.platformSubTab,
                  accountsCount: scopedTotalCount,
                  instancesCount: scopedInstancesCount,
                  wakeupCount: scopedWakeupCount,
                  onChangeSubTab: (tab) => vm.state.setPlatformSubTab(tab),
                }
              : undefined
          }
          regionFilter={
            snap &&
            state.platformSubTab === "accounts" &&
            (singlePlatform === "trae" || singlePlatform === "qoder") &&
            regionFilterCounts
              ? {
                  value: state.regionFilters[singlePlatform],
                  cnCount: regionFilterCounts.cnCount,
                  globalCount: regionFilterCounts.globalCount,
                  onChange: (val) => vm.state.setRegionFilter(singlePlatform, val),
                }
              : undefined
          }
          workBuddyCheckin={
            snap && singlePlatform === "workbuddy" && snap.summary.workBuddyCount > 0
              ? { busy: state.batchBusy, onCheckinAll: () => void vm.performWorkBuddyCheckinAll() }
              : snap && singlePlatform === "trae" && (regionFilterCounts?.cnCount ?? 0) > 0
                ? { busy: state.batchBusy, label: "CN 全签", testId: "ai-checkin-all-trae", onCheckinAll: () => void vm.performPlatformCheckinAll("trae") }
                : snap && singlePlatform === "qoder" && (regionFilterCounts?.cnCount ?? 0) > 0
                  ? { busy: state.batchBusy, label: "CN 全签", testId: "ai-checkin-all-qoder", onCheckinAll: () => void vm.performPlatformCheckinAll("qoder") }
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
            groupFilters: state.groupFilters,
            tierFilters: state.tierFilters,
            healthFilters: state.healthFilters,
            tagFilters: state.tagFilters,
            sortBy: state.sortBy,
            currentFirst: state.currentFirst,
            presets: state.configPresets,
            activePresetId: state.activePresetId,
            onToggleGroup: (gid) => vm.toggleGroupFilter(gid),
            onToggleTier: (t) => vm.toggleTierFilter(t),
            onToggleHealth: (h) => vm.toggleHealthFilter(h),
            onToggleTag: (t) => vm.toggleTagFilter(t),
            onClearGroups: () => vm.setGroupFilters([]),
            onClearTiers: () => vm.setTierFilters([]),
            onClearHealth: () => vm.setHealthFilters([]),
            onClearTags: () => vm.setTagFilters([]),
            onSortChange: (s) => vm.setSortBy(s),
            onToggleCurrentFirst: () => vm.state.setCurrentFirst(!state.currentFirst),
            onSelectPreset: (pid) => vm.selectConfigPreset(pid),
            onSavePreset: (name, overwriteId) => vm.saveConfigPreset(name, overwriteId),
            onDeletePreset: (pid) => vm.deleteConfigPreset(pid),
            onResetFilters: () => vm.resetFilters(),
            onOpenGroupManager: () => vm.state.setGroupManagerOpen(true),
            onOpenTagManager: () => vm.state.setTagManagerOpen(true),
          }}
          onSelectPlatform={(p) => vm.setActivePlatform(p)}
          onTogglePlatformHidden={(p) => vm.togglePlatformHidden(p)}
          onSetVisiblePlatformCount={(count) => vm.setVisiblePlatformCount(count)}
          onShowAllPlatforms={() => vm.setHiddenPlatforms([])}
          onSearchChange={(q) => vm.setSearchQuery(q)}
          onToggleViewMode={() => vm.cycleViewMode()}
          onTogglePrivacy={() => void vm.togglePrivacyMode()}
          onRefreshAll={() => void vm.refreshAll(state.activePlatform, true, visibleKeys)}
          onOpenImport={() => vm.state.openImportDialog(defaultPlatform, "file")}
          onImportAllLocal={() => void vm.importAllDetectedLocal()}
          onOpenBackupExport={() => vm.state.openBackupDialog({ initialTab: "export", platform: state.activePlatform })}
          onOpenRecycleBin={() => vm.state.setRecycleBinOpen(true)}
          onOpenSwitchHistory={() => vm.state.setSwitchHistoryOpen(true)}
          onReconcileLocal={() => void vm.reconcileLocal()}
          onOpenGroupManager={() => vm.state.setGroupManagerOpen(true)}
          onOpenTagManager={() => vm.state.setTagManagerOpen(true)}
          canRestartClient={Boolean(focusedClient && (focusedClient.clientExeExists || focusedClient.installKind === "msix"))}
          onRestartClient={singlePlatform ? () => void vm.restartClient(singlePlatform) : undefined}
          onOpenPlatformUsage={(p) =>
            platformUsage.openModal(p, resolveActiveUsageKey(snap, p, activeIds), "overview")
          }
          onOpenSettings={() => vm.state.setSettingsDialogOpen(true)}
        />

        {state.platformSubTab === "accounts" && (
          <BatchActionBar
            selectedCount={state.selectedKeys.size}
            totalVisibleCount={visibleCount}
            singlePlatform={singlePlatform}
            groups={groups}
            availableTags={singlePlatform ? fallbackTagsByPlatform[singlePlatform] : []}
            busy={state.batchBusy}
            onSelectAllVisible={() => vm.state.selectMany(visibleKeys)}
            onClearSelection={() => vm.state.clearSelection()}
            onBatchRefresh={() => singlePlatform && void vm.batchRefresh(singlePlatform, selectedIdsForPlatform)}
            onBatchUpdateTags={(m, tags) => singlePlatform && void vm.batchUpdateTags(singlePlatform, selectedIdsForPlatform, m, tags)}
            onCreateTag={singlePlatform ? (name) => vm.transfer.upsertTag(singlePlatform, name) : undefined}
            onOpenTagManager={() => vm.state.setTagManagerOpen(true)}
            onBatchAssignGroup={(gid) => singlePlatform && void vm.batchAssignGroup(singlePlatform, selectedIdsForPlatform, gid)}
            onBatchExport={() =>
              singlePlatform &&
              vm.state.openBackupDialog({
                initialTab: "export",
                platform: singlePlatform,
                accountIds: selectedIdsForPlatform,
              })
            }
            onBatchDelete={() =>
              singlePlatform &&
              selectedIdsForPlatform.length > 0 &&
              vm.state.setDeleteTarget({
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
        {state.loading && !snap ? (
          <AIHubLoadingSkeleton />
        ) : showOverviewOnly && snap ? (
          <DashboardOverviewSection
            snapshot={snap}
            privacyMode={privacy}
            nowMs={nowMs}
            refreshingAll={state.refreshingAll}
            busySwitchKey={state.busySwitchKey}
            importingPlatform={state.importingPlatform}
            batchBusy={state.batchBusy}
            tabFilters={{
              codex: state.getTabFilterState("codex"),
              antigravity: state.getTabFilterState("antigravity"),
              workbuddy: state.getTabFilterState("workbuddy"),
              trae: state.getTabFilterState("trae"),
              qoder: state.getTabFilterState("qoder"),
              kiro: state.getTabFilterState("kiro"),
              cursor: state.getTabFilterState("cursor"),
            }}
            onSelectPlatform={(p) => vm.setActivePlatform(p)}
            onSwitchAccount={(p, id) => void vm.switchAccount(p, id)}
            onRefreshPlatform={(p) =>
              void vm.refreshAll(
                p,
                true,
                buildPlatformVisibleKeys(snap, p, state.getTabFilterState(p), p === "trae" || p === "qoder" ? state.regionFilters[p] : "all", activeIds[p], state.currentFirst, nowMs),
              )
            }
            onRestartClient={(p) => void vm.restartClient(p)}
            onImportLocal={(p) => void vm.importLocal(p)}
            onOpenImport={(p) => vm.state.openImportDialog(p, "file")}
            onCheckinAllWorkBuddy={() => void vm.performWorkBuddyCheckinAll()}
            onCheckinAllPlatform={(p) => void vm.performPlatformCheckinAll(p)}
          />
        ) : singlePlatform && state.platformSubTab === "instances" && snap ? (
          <InstancesPanel
            platform={singlePlatform}
            instances={snap.instances ?? []}
            proxyProfiles={snap.proxyProfiles}
            fingerprintProfiles={snap.fingerprintProfiles}
            platformDefaultProxy={snap.platformDefaultProxies?.[singlePlatform]}
            codexAccounts={snap.codexAccounts}
            antigravityAccounts={snap.antigravityAccounts}
            workBuddyAccounts={snap.workBuddyAccounts}
            traeAccounts={snap.traeAccounts}
            qoderAccounts={snap.qoderAccounts}
            kiroAccounts={snap.kiroAccounts}
            cursorAccounts={snap.cursorAccounts}
            privacyMode={privacy}
            busyInstanceId={state.busyInstanceId}
            batchBusy={state.batchBusy}
            onUpsertInstance={(form) => vm.instances.upsertInstance(form)}
            onDeleteInstance={(id) => vm.instances.deleteInstance(id)}
            onStartInstance={(id) => vm.instances.startInstance(id)}
            onStopInstance={(id, force) => vm.instances.stopInstance(id, force)}
            onStopAll={(p, force) => vm.instances.stopAllInstances(p, force)}
            onPreflightInstance={(id, probe) => vm.instances.preflightInstance(id, probe)}
            onCloneInstance={(id, n) => vm.instances.cloneInstance(id, n)}
            onResetInstanceProfile={(id, keep) => vm.instances.resetInstanceProfile(id, keep)}
            onFocusInstanceWindow={(id) => vm.instances.focusInstanceWindow(id)}
            onBootstrapQoderInstance={(id) => vm.instances.bootstrapQoderInstance(id)}
            onUpsertProxyProfile={(inP) => vm.instances.upsertProxyProfile(inP)}
            onDeleteProxyProfile={(id) => vm.instances.deleteProxyProfile(id)}
            onProbeProxyProfile={(id) => vm.instances.probeProxyProfile(id)}
            onProbeAllProxies={() => vm.instances.probeAllProxies()}
            onProbeProxyBinding={(p, acc, cfg) => vm.instances.probeProxyBinding(p, acc, cfg)}
            onSetPlatformDefaultProxy={(p, cfg) => vm.instances.setPlatformDefaultProxy(p, cfg)}
            onUpsertFingerprintProfile={(inF) => vm.instances.upsertFingerprintProfile(inF)}
            onGenerateFingerprintProfile={(n, h) => vm.instances.generateFingerprintProfile(n, h)}
            onCaptureHostFingerprint={(p, n) => vm.instances.captureHostFingerprint(p, n)}
            onDeleteFingerprintProfile={(id) => vm.instances.deleteFingerprintProfile(id)}
            onOpenDir={(path) => void vm.openPath(path)}
            onPickDirectory={(t) => vm.transfer.pickDirectory(t)}
            onCopyText={(t, lbl) => void vm.copyText(t, lbl)}
          />
        ) : singlePlatform && state.platformSubTab === "automation" && snap ? (
          <AutomationPanel
            platform={singlePlatform}
            settings={settings}
            groups={groups}
            codexAccounts={snap.codexAccounts}
            antigravityAccounts={snap.antigravityAccounts}
            wakeupTasks={snap.wakeupTasks ?? []}
            privacyMode={privacy}
            busyWakeupId={state.busyWakeupId}
            onSaveSettings={(patch) => vm.updateSettings(patch)}
            onUpsertWakeupTask={(form) => vm.upsertWakeupTask(form)}
            onDeleteWakeupTask={(id) => vm.deleteWakeupTask(id)}
            onRunWakeupTaskNow={(id) => vm.runWakeupTaskNow(id)}
            onListWakeupHistory={(p) => vm.listWakeupHistory(p)}
            onOpenSettings={() => vm.state.setSettingsDialogOpen(true)}
          />
        ) : visibleCount === 0 ? (
          <AIHubEmptyState
            singlePlatform={singlePlatform}
            defaultPlatform={defaultPlatform}
            hasActiveFilter={hasActiveFilter}
            onResetFilters={() => {
              vm.resetFilters();
              if (singlePlatform === "trae" || singlePlatform === "qoder") vm.state.setRegionFilter(singlePlatform, "all");
            }}
            onOpenImportFile={(p) => vm.state.openImportDialog(p, "file")}
            onOpenImportOAuth={(p) => vm.state.openImportDialog(p, "oauth")}
            onImportLocal={() => (singlePlatform ? void vm.importLocal(singlePlatform) : void vm.importAllDetectedLocal())}
          />
        ) : state.viewMode === "list" ? (
          <CompactAccountTable
            singlePlatform={singlePlatform}
            canDragSort={canDragSort}
            rows={unifiedRows}
            selectedKeys={state.selectedKeys}
            busyRefreshKey={activeRefreshKey}
            busySwitchKey={state.busySwitchKey}
            busyCheckinId={state.busyCheckinId}
            restartOnSwitch={settings.restartOnSwitch}
            onReorder={handleReorder}
            onToggleSelect={(p, id) => vm.state.toggleSelect(p, id)}
            onToggleSelectAll={() =>
              state.selectedKeys.size === visibleKeys.length ? vm.state.clearSelection() : vm.state.selectMany(visibleKeys)
            }
            onCopyIdentity={(id) => void vm.copyText(id, "账号标识")}
            onOpenDetail={(p, id) => vm.state.setDetailTarget({ platform: p, id })}
            onSwitch={(p, id) => void vm.switchAccount(p, id)}
            onOpenLaunchOptions={(p, id, label) => vm.state.setLaunchDialogTarget({ platform: p, accountId: id, accountLabel: label })}
            onExport={(platform, id, label) =>
              vm.state.openBackupDialog({ initialTab: "export", initialMode: "cockpit_json", platform, accountIds: [id], singleAccountLabel: label })
            }
            onEdit={(p, id) => openEditById(p, id)}
            onRefresh={(p, id) => void vm.refreshAccount(p, id, true)}
            onCheckin={(id) => void vm.performWorkBuddyCheckin(id)}
            onCheckinPlatform={(p, id) => void vm.performPlatformCheckin(p, id)}
            onInstallAgyCli={handleInstallAgyCli}
            onDelete={(platform, id, label) => vm.state.setDeleteTarget({ platform, ids: [id], label })}
          />
        ) : state.viewMode === "compact" ? (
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
            selectedKeys={state.selectedKeys}
            busyRefreshKey={activeRefreshKey}
            busySwitchKey={state.busySwitchKey}
            busyCheckinId={state.busyCheckinId}
            privacyMode={privacy}
            restartOnSwitch={settings.restartOnSwitch}
            nowMs={nowMs}
            agyCliInstalling={agyCli.busy}
            agyCliReady={agyCli.ready}
            onReorder={handleReorder}
            onToggleSelect={(p, id) => vm.state.toggleSelect(p, id)}
            onCopyIdentity={(id) => void vm.copyText(id, "账号标识")}
            onOpenDetail={(p, id) => vm.state.setDetailTarget({ platform: p, id })}
            onSwitch={(p, id) => void vm.switchAccount(p, id)}
            onOpenLaunchOptions={(p, id, label) => vm.state.setLaunchDialogTarget({ platform: p, accountId: id, accountLabel: label })}
            onRefresh={(p, id) => void vm.refreshAccount(p, id, true)}
            onCheckin={(id) => void vm.performWorkBuddyCheckin(id)}
            onCheckinPlatform={(p, id) => void vm.performPlatformCheckin(p, id)}
            onExport={(platform, id, label) =>
              vm.state.openBackupDialog({ initialTab: "export", initialMode: "cockpit_json", platform, accountIds: [id], singleAccountLabel: label })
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
            selectedKeys={state.selectedKeys}
            busyRefreshKey={activeRefreshKey}
            busySwitchKey={state.busySwitchKey}
            busyCheckinId={state.busyCheckinId}
            privacyMode={privacy}
            restartOnSwitch={settings.restartOnSwitch}
            nowMs={nowMs}
            agyCliInstalling={agyCli.busy}
            agyCliReady={agyCli.ready}
            usageByPlatform={platformUsage.summariesByPlatform}
            usageCurrency={platformUsage.currency}
            usageFxRate={platformUsage.fxRate}
            onOpenPlatformUsage={(p, key) => platformUsage.openModal(p, key, "overview")}
            onReorder={handleReorder}
            onToggleSelect={(p, id) => vm.state.toggleSelect(p, id)}
            onCopyIdentity={(id) => void vm.copyText(id, "账号标识")}
            onOpenDetail={(p, id) => vm.state.setDetailTarget({ platform: p, id, section: "all" })}
            onOpenModels={(p, id) => vm.state.setDetailTarget({ platform: p, id, section: "models" })}
            onSwitch={(p, id) => void vm.switchAccount(p, id)}
            onOpenLaunchOptions={(p, id, label) => vm.state.setLaunchDialogTarget({ platform: p, accountId: id, accountLabel: label })}
            onRefresh={(p, id) => void vm.refreshAccount(p, id, true)}
            onReauth={(p, id) => {
              vm.state.openImportDialog(p, "oauth");
              void vm.startOAuth(p, "browser", id);
            }}
            onInstallAgyCli={handleInstallAgyCli}
            onCheckin={(id) => void vm.performWorkBuddyCheckin(id)}
            onCheckinPlatform={(p, id) => void vm.performPlatformCheckin(p, id)}
            onOpenValidation={(url) => void vm.openExternal(url)}
            onCopyValidation={(url) => void vm.copyText(url, "验证链接（可粘贴到其他浏览器打开）")}
            onExport={(platform, id, label) =>
              vm.state.openBackupDialog({ initialTab: "export", initialMode: "cockpit_json", platform, accountIds: [id], singleAccountLabel: label })
            }
            onEditCodex={(acc) => openEditById("codex", acc.id)}
            onEditAG={(acc) => openEditById("antigravity", acc.id)}
            onEditWB={(acc) => openEditById("workbuddy", acc.id)}
            onEditAccount={(p, id) => openEditById(p, id)}
            onDelete={(platform, id, label) => vm.state.setDeleteTarget({ platform, ids: [id], label })}
          />
        )}
      </div>

      <div className="pointer-events-none fixed bottom-4 right-4 z-40 flex flex-col items-end gap-2">
        <ProgressBanner progress={state.progress} privacyMode={privacy} onDismiss={() => vm.state.setProgress(null)} />
        <AntigravityCliFloatingCard
          visible={state.activePlatform === "antigravity" || agyCli.forceVisible}
          controller={agyCli}
          onPickManualPath={() => vm.pickClientExecutable("Antigravity CLI (agy)")}
          onSaveManualPath={async (exePath) => {
            await vm.updateSettings({
              customClientPaths: { ...(settings.customClientPaths ?? {}), antigravity_cli: exePath },
            });
          }}
          onCopyText={(text, lbl) => vm.copyText(text, lbl)}
          onRefreshAfterInstall={async () => {
            await (activeIds.antigravity ? vm.refreshAccount("antigravity", activeIds.antigravity, true) : vm.refreshAll("antigravity", false));
          }}
        />
      </div>

      {/* 弹窗矩阵（全部独立定高 MoteDialogFrame） */}
      <AccountLaunchDialog
        target={state.launchDialogTarget}
        client={launchClient}
        settings={settings}
        busy={
          state.launchDialogTarget
            ? state.busySwitchKey === `${state.launchDialogTarget.platform}:${state.launchDialogTarget.accountId}`
            : false
        }
        onClose={() => vm.state.setLaunchDialogTarget(null)}
        onExecuteSwitch={(p, id, opts) => vm.switchAccount(p, id, opts)}
        onPickClientExe={(lbl) => vm.pickClientExecutable(lbl)}
        onPickDirectory={(t) => vm.transfer.pickDirectory(t)}
        onSaveCustomPath={(key, exePath) =>
          vm.updateSettings({ customClientPaths: { ...(settings.customClientPaths ?? {}), [key]: exePath } })
        }
        onCopyText={(t, lbl) => void vm.copyText(t, lbl)}
      />

      <ImportWizardDialog
        open={state.importDialogOpen}
        initialPlatform={state.importDialogPlatform}
        initialTab={state.importDialogTab}
        clients={snap?.clients ?? []}
        oauthSession={snap?.oauthSession}
        importingPlatform={state.importingPlatform}
        onClose={() => vm.state.closeImportDialog()}
        onPickImportFiles={() => vm.transfer.pickImportFiles()}
        onPreviewImport={(p) => vm.transfer.previewImport(p)}
        onCommitImport={(p) => vm.transfer.commitImport(p)}
        onImportLocal={(p, target) => vm.importLocal(p, target)}
        onImportTokens={(p, raw, opts) => vm.importTokens(p, raw, opts)}
        onStartOAuth={(p, mode, opts) => vm.startOAuth(p, mode, "", opts)}
        onSubmitOAuthCallback={(p, lid, url) => vm.submitOAuthCallback(p, lid, url)}
        onCancelOAuth={(lid) => vm.cancelOAuth(lid)}
        onSaveCodexApiKey={(form) => vm.upsertCodexApiKey(form)}
        onOpenExternal={(url) => void vm.openExternal(url)}
        onCopyText={(t, lbl) => void vm.copyText(t, lbl)}
      />

      <BackupExportDialog
        open={state.backupDialogOpen}
        options={state.backupDialogOptions}
        autoBackupSettings={settings.autoBackup}
        onClose={() => vm.state.closeBackupDialog()}
        onExportData={(p) => vm.transfer.exportData(p)}
        onPickSavePath={(t, d, exts) => vm.transfer.pickSavePath(t, d, exts)}
        onSaveSettings={(patch) => vm.updateSettings(patch)}
        onListBackups={() => vm.transfer.listBackups()}
        onCreateBackup={(fmt, pass) => vm.transfer.createBackup(fmt, pass)}
        onDeleteBackup={(fn) => vm.transfer.deleteBackup(fn)}
        onCleanupBackups={() => vm.transfer.cleanupBackups()}
        onOpenBackupDir={() => vm.transfer.openBackupDir()}
        onPreviewImport={(p) => vm.transfer.previewImport(p)}
        onCommitImport={(p) => vm.transfer.commitImport(p)}
      />

      <AccountDetailDialog
        detail={resolvedDetail}
        section={state.detailTarget?.section ?? "all"}
        groupName={resolvedDetail?.record.groupId ? groupNameById.get(resolvedDetail.record.groupId) : undefined}
        privacyMode={privacy}
        nowMs={nowMs}
        onClose={() => vm.state.setDetailTarget(null)}
        onCopyText={(t, lbl) => void vm.copyText(t, lbl)}
        onOpenExternal={(url) => void vm.openExternal(url)}
        onOpenEdit={() => {
          if (!resolvedDetail) return;
          const plat = resolvedDetail.platform;
          const id = resolvedDetail.record.id;
          vm.state.setDetailTarget(null);
          openEditById(plat, id);
        }}
      />

      <RecycleBinDialog
        open={state.recycleBinOpen}
        privacyMode={privacy}
        onClose={() => vm.state.setRecycleBinOpen(false)}
        onListRecycled={(p) => vm.transfer.listRecycled(p)}
        onRestore={(rid) => vm.transfer.restoreRecycled(rid)}
        onExportRecycled={(ids) => vm.transfer.exportRecycled(ids)}
        onPurge={(ids) => vm.transfer.purgeRecycled(ids)}
        onEmpty={(p) => vm.transfer.emptyRecycleBin(p)}
      />

      <SwitchHistoryDialog
        open={state.switchHistoryOpen}
        privacyMode={privacy}
        onClose={() => vm.state.setSwitchHistoryOpen(false)}
        onListHistory={(p) => vm.transfer.listSwitchHistory(p)}
        onRollback={(sid) => vm.transfer.rollbackSwitch(sid)}
      />

      <GroupManagerDialog open={state.groupManagerOpen} initialPlatform={defaultPlatform} groups={groups} onClose={() => vm.state.setGroupManagerOpen(false)} onUpsertGroup={(p, name, id) => vm.upsertGroup(p, name, id)} onDeleteGroup={(id) => vm.deleteGroup(id)} />
      <TagManagerDialog open={state.tagManagerOpen} initialPlatform={defaultPlatform} tags={registeredTags} tagUsageCountsByPlatform={tagUsageCountsByPlatform} onClose={() => vm.state.setTagManagerOpen(false)} onUpsertTag={(p, name, id) => vm.transfer.upsertTag(p, name, id)} onDeleteTag={(id) => vm.transfer.deleteTag(id)} />
      <PlatformUsageModal
        open={platformUsage.modal.open}
        platform={platformUsage.modal.platform}
        env={env}
        initialAccountKey={platformUsage.modal.accountKey}
        initialTab={platformUsage.modal.initialTab}
        smartRefreshSettings={settings.antigravitySmartRefresh ?? DefaultAntigravitySmartRefreshSettings}
        privacyMode={privacy}
        onClose={platformUsage.closeModal}
        onUpdateSmartRefresh={async (next) => {
          await vm.updateSettings({ antigravitySmartRefresh: next });
          void platformUsage.refreshPlatforms(undefined, false);
        }}
        onOpenSettings={() => vm.state.setSettingsDialogOpen(true)}
        onAfterManualScan={(p) => void platformUsage.refreshPlatform(p, false)}
      />

      <AIHubSettingsDialog
        open={state.settingsDialogOpen}
        settings={settings}
        clients={snap?.clients ?? []}
        onClose={() => vm.state.setSettingsDialogOpen(false)}
        onSave={(patch) => vm.updateSettings(patch)}
        onPickClientExe={(lbl) => vm.pickClientExecutable(lbl)}
        onPickDirectory={(t) => vm.transfer.pickDirectory(t)}
        onCheckinAllWorkBuddy={() => vm.performWorkBuddyCheckinAll()}
        onCheckinAllPlatform={(p) => vm.performPlatformCheckinAll(p)}
        onListCheckinLogs={(p) => vm.transfer.listCheckinLogs(p)}
        onClearCheckinLogs={(p) => vm.transfer.clearCheckinLogs(p)}
      />

      <AccountMetaDialog
        target={state.metaEditTarget}
        groups={groups}
        tags={registeredTags}
        fallbackTagsByPlatform={fallbackTagsByPlatform}
        proxyProfiles={snap?.proxyProfiles}
        fingerprintProfiles={snap?.fingerprintProfiles}
        accountProxy={
          state.metaEditTarget
            ? snap?.accountProxyBindings?.[`${state.metaEditTarget.platform}:${state.metaEditTarget.id}`]
            : undefined
        }
        accountFingerprintId={
          state.metaEditTarget
            ? snap?.accountFingerprints?.[`${state.metaEditTarget.platform}:${state.metaEditTarget.id}`]
            : undefined
        }
        onClose={() => vm.state.setMetaEditTarget(null)}
        onSaveMeta={(notes, tags, groupId) =>
          state.metaEditTarget
            ? vm.updateAccountMeta(state.metaEditTarget.platform, state.metaEditTarget.id, notes, tags, groupId)
            : Promise.resolve(false)
        }
        onSaveCodexApiKey={(form) => vm.upsertCodexApiKey(form)}
        onSaveAccountProxy={(p, id, cfg) => vm.instances.setAccountProxy(p, id, cfg)}
        onSaveAccountFingerprint={(p, id, fpId) => vm.instances.setAccountFingerprint(p, id, fpId)}
        onCreateTag={(p, name) => vm.transfer.upsertTag(p, name)}
        onOpenTagManager={() => vm.state.setTagManagerOpen(true)}
      />

      <MoteConfirmDialog
        open={Boolean(state.deleteTarget)}
        title="移入加密回收站"
        description={
          state.deleteTarget
            ? `确定将 ${PlatformMetaMap[state.deleteTarget.platform].label}「${maskIdentity(state.deleteTarget.label, privacy)}」移入加密回收站吗？凭据副本将被保留，可随时在回收站无损恢复，不会影响本机官方客户端登录文件。`
            : ""
        }
        confirmLabel="移入回收站"
        danger
        onCancel={() => vm.state.setDeleteTarget(null)}
        onConfirm={() => {
          if (state.deleteTarget) {
            void vm.deleteAccounts(state.deleteTarget.platform, state.deleteTarget.ids);
          }
        }}
      />
    </div>
  );
};
