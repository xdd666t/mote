import React from "react";
import { openPlatformUsageWindow } from "@mote/aihub-usage";
import { AccountGridSection } from "@mote/aihub-platforms";
import { AIHubEmptyState } from "./AIHubEmptyState";
import { AIHubLoadingSkeleton } from "./AIHubLoadingSkeleton";
import { AIHubAutomationHost, AIHubInstancesHost } from "./AIHubPanelHosts";
import { CompactAccountGrid } from "./CompactAccountGrid";
import { CompactAccountTable } from "./CompactAccountTable";
import { DashboardOverviewSection } from "./DashboardOverviewSection";
import { buildPlatformVisibleKeys } from "./aihubPageHelpers";
import type { AIHubWorkbenchState } from "./useAIHubWorkbench";

export const AIHubWorkbenchBody: React.FC<{ readonly wb: AIHubWorkbenchState }> = ({ wb }) => {
  const {
    env,
    store,
    snap,
    loading,
    showOverviewOnly,
    singlePlatform,
    platformSubTab,
    visibleCount,
    viewMode,
    canDragSort,
    unifiedRows,
    selectedKeys,
    activeRefreshKey,
    busySwitchKey,
    busyCheckinId,
    settings,
    privacy,
    nowMs,
    refreshingAll,
    importingPlatform,
    batchBusy,
    tabFilters,
    regionFilters,
    activeIds,
    currentFirst,
    hasActiveFilter,
    filtered,
    groupNameById,
    agyCli,
    platformUsage,
    visibleKeys,
    handleReorder,
    handleInstallAgyCli,
    openEditById,
  } = wb;

  const defaultPlatform = singlePlatform ?? "codex";

  if (loading && !snap) {
    return <AIHubLoadingSkeleton />;
  }
  if (showOverviewOnly && snap) {
    return (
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
    );
  }
  if (singlePlatform && platformSubTab === "instances" && snap) {
    return <AIHubInstancesHost platform={singlePlatform} />;
  }
  if (singlePlatform && platformSubTab === "automation" && snap) {
    return <AIHubAutomationHost platform={singlePlatform} />;
  }
  if (visibleCount === 0) {
    return (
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
    );
  }
  if (viewMode === "list") {
    return (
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
        onInstallAgyCli={handleInstallAgyCli}
        onDelete={(platform, id, label) =>
          store.getState().setDeleteTarget({ platform, ids: [id], label })
        }
      />
    );
  }
  if (viewMode === "compact") {
    return (
      <CompactAccountGrid
        singlePlatform={singlePlatform}
        canDragSort={canDragSort}
        codexAccounts={filtered.codex}
        antigravityAccounts={filtered.antigravity}
        workBuddyAccounts={filtered.workbuddy}
        traeAccounts={filtered.trae}
        qoderAccounts={filtered.qoder}
        kiroAccounts={filtered.kiro}
        cursorAccounts={filtered.cursor}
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
          store.getState().setLaunchDialogTarget({ platform: p, accountId: id, accountLabel: label })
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
    );
  }
  return (
    <AccountGridSection
      singlePlatform={singlePlatform}
      canDragSort={canDragSort}
      codexAccounts={filtered.codex}
      antigravityAccounts={filtered.antigravity}
      workBuddyAccounts={filtered.workbuddy}
      traeAccounts={filtered.trae}
      qoderAccounts={filtered.qoder}
      kiroAccounts={filtered.kiro}
      cursorAccounts={filtered.cursor}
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
      onOpenDetail={(p, id) => store.getState().setDetailTarget({ platform: p, id, section: "all" })}
      onOpenModels={(p, id) => store.getState().setDetailTarget({ platform: p, id, section: "models" })}
      onSwitch={(p, id) => void store.getState().switchAccount(p, id)}
      onOpenLaunchOptions={(p, id, label) =>
        store.getState().setLaunchDialogTarget({ platform: p, accountId: id, accountLabel: label })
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
  );
};
