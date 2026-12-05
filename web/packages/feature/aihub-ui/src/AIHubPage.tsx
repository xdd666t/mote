import React, { useEffect, useMemo, useState } from "react";
import { FolderInput, Globe, Upload } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { useObserveState, useScopedViewModel } from "@mote/core-foundation";
import type { AIHubSettings, AIPlatformId } from "@mote/domain";
import { MoteButton, MoteConfirmDialog } from "@mote/core-design-system";
import {
  collectScopedTags,
  collectScopedTiers,
  filterAndSortAntigravity,
  filterAndSortCodex,
  filterAndSortWorkBuddy,
} from "./accountFilters";
import { AccountFilterBar } from "./AccountFilterBar";
import { AccountGridSection } from "./AccountGridSection";
import { AIHubToolbar } from "./AIHubToolbar";
import { AIHubViewModel } from "./AIHubViewModel";
import { BatchActionBar } from "./BatchActionBar";
import { CompactAccountTable, buildUnifiedTableRows } from "./CompactAccountTable";
import { AccountDetailDialog, type ResolvedDetailAccount } from "./dialogs/AccountDetailDialog";
import { AccountMetaDialog } from "./dialogs/AccountMetaDialog";
import { AIHubSettingsDialog } from "./dialogs/AIHubSettingsDialog";
import { BackupExportDialog } from "./dialogs/BackupExportDialog";
import { GroupManagerDialog } from "./dialogs/GroupManagerDialog";
import { ImportWizardDialog } from "./dialogs/ImportWizardDialog";
import { RecycleBinDialog } from "./dialogs/RecycleBinDialog";
import { SwitchHistoryDialog } from "./dialogs/SwitchHistoryDialog";
import { PlatformOverviewStrip } from "./PlatformOverviewStrip";
import { PlatformMetaMap, maskIdentity } from "./platformMeta";
import { ProgressBanner } from "./ProgressBanner";

const DefaultSettings: AIHubSettings = {
  autoRefreshMinutes: 5,
  restartOnSwitch: false,
  privacyMode: false,
  codexSyncWsl: false,
  codexRestartAppOnSwitch: false,
  antigravitySyncIde: true,
  antigravitySyncCli: true,
  workbuddyAutoCheckin: { enabled: false, startTime: "08:30", endTime: "10:30" },
  autoBackup: { enabled: false, intervalHours: 24, retentionDays: 15, maxCount: 20, format: "vault" },
};

export const AIHubPage: React.FC = () => {
  const env = useAppEnvironment();
  const vm = useScopedViewModel(() => new AIHubViewModel(env));
  const state = useObserveState(vm.state);
  const [nowMs, setNowMs] = useState(() => Date.now());

  useEffect(() => {
    const timer = setInterval(() => setNowMs(Date.now()), 30000);
    return () => clearInterval(timer);
  }, []);

  const snap = state.snapshot;
  const settings = snap?.settings ?? DefaultSettings;
  const privacy = settings.privacyMode;
  const activeIds = snap?.activeAccountIds ?? {};
  const groups = snap?.groups ?? [];
  const groupNameById = useMemo(() => new Map(groups.map((g) => [g.id, g.name])), [groups]);

  const criteria = useMemo(
    () => ({
      keyword: state.searchQuery,
      groupFilter: state.groupFilter,
      tierFilter: state.tierFilter,
      healthFilter: state.healthFilter,
      tagFilter: state.tagFilter,
      sortBy: state.sortBy,
    }),
    [state.searchQuery, state.groupFilter, state.tierFilter, state.healthFilter, state.tagFilter, state.sortBy],
  );

  const filteredCodex = useMemo(
    () => (state.activePlatform === "all" || state.activePlatform === "codex" ? filterAndSortCodex(snap?.codexAccounts ?? [], criteria) : []),
    [snap?.codexAccounts, state.activePlatform, criteria],
  );
  const filteredAG = useMemo(
    () => (state.activePlatform === "all" || state.activePlatform === "antigravity" ? filterAndSortAntigravity(snap?.antigravityAccounts ?? [], criteria) : []),
    [snap?.antigravityAccounts, state.activePlatform, criteria],
  );
  const filteredWB = useMemo(
    () => (state.activePlatform === "all" || state.activePlatform === "workbuddy" ? filterAndSortWorkBuddy(snap?.workBuddyAccounts ?? [], criteria) : []),
    [snap?.workBuddyAccounts, state.activePlatform, criteria],
  );

  const scopedTags = useMemo(
    () =>
      collectScopedTags(
        state.activePlatform,
        snap?.codexAccounts ?? [],
        snap?.antigravityAccounts ?? [],
        snap?.workBuddyAccounts ?? [],
      ),
    [state.activePlatform, snap?.codexAccounts, snap?.antigravityAccounts, snap?.workBuddyAccounts],
  );

  const scopedTiers = useMemo(
    () =>
      collectScopedTiers(
        state.activePlatform,
        snap?.codexAccounts ?? [],
        snap?.antigravityAccounts ?? [],
        snap?.workBuddyAccounts ?? [],
      ),
    [state.activePlatform, snap?.codexAccounts, snap?.antigravityAccounts, snap?.workBuddyAccounts],
  );

  const visibleCount = filteredCodex.length + filteredAG.length + filteredWB.length;
  const scopedTotalCount =
    state.activePlatform === "codex"
      ? (snap?.codexAccounts.length ?? 0)
      : state.activePlatform === "antigravity"
        ? (snap?.antigravityAccounts.length ?? 0)
        : state.activePlatform === "workbuddy"
          ? (snap?.workBuddyAccounts.length ?? 0)
          : (snap?.summary.totalAccounts ?? 0);
  const singlePlatform: AIPlatformId | null = state.activePlatform === "all" ? null : state.activePlatform;
  const hasActiveFilter = Boolean(state.searchQuery.trim() || state.groupFilter || state.tierFilter || state.healthFilter !== "all" || state.tagFilter);
  const canDragSort = singlePlatform !== null && !hasActiveFilter && state.sortBy === "manual" && state.viewMode === "grid";

  const unifiedRows = useMemo(
    () => buildUnifiedTableRows(filteredCodex, filteredAG, filteredWB, activeIds, privacy, groupNameById),
    [filteredCodex, filteredAG, filteredWB, activeIds, privacy, groupNameById],
  );

  const visibleKeys = useMemo(() => unifiedRows.map((r) => `${r.platform}:${r.id}`), [unifiedRows]);

  const selectedIdsForPlatform = useMemo(() => {
    if (!singlePlatform) return [];
    const prefix = `${singlePlatform}:`;
    return Array.from(state.selectedKeys)
      .filter((k) => k.startsWith(prefix))
      .map((k) => k.slice(prefix.length));
  }, [singlePlatform, state.selectedKeys]);

  const resolvedDetail: ResolvedDetailAccount | null = useMemo(() => {
    if (!state.detailTarget || !snap) return null;
    if (state.detailTarget.platform === "codex") {
      const rec = snap.codexAccounts.find((a) => a.id === state.detailTarget?.id);
      return rec ? { platform: "codex", record: rec } : null;
    }
    if (state.detailTarget.platform === "antigravity") {
      const rec = snap.antigravityAccounts.find((a) => a.id === state.detailTarget?.id);
      return rec ? { platform: "antigravity", record: rec } : null;
    }
    const rec = snap.workBuddyAccounts.find((a) => a.id === state.detailTarget?.id);
    return rec ? { platform: "workbuddy", record: rec } : null;
  }, [state.detailTarget, snap]);

  const focusedClient = singlePlatform ? snap?.clients.find((c) => c.platform === singlePlatform) : undefined;
  const defaultPlatform: AIPlatformId = singlePlatform ?? "codex";

  return (
    <div className="flex h-full min-h-0 flex-col gap-3 overflow-y-auto px-4 py-3.5" data-testid="aihub-page">
      <AIHubToolbar
        activePlatform={state.activePlatform}
        viewMode={state.viewMode}
        privacyMode={privacy}
        refreshingAll={state.refreshingAll}
        reconciling={state.reconciling}
        searchQuery={state.searchQuery}
        summary={snap?.summary}
        onSelectPlatform={(p) => vm.setActivePlatform(p)}
        onSearchChange={(q) => vm.setSearchQuery(q)}
        onToggleViewMode={() => vm.setViewMode(state.viewMode === "grid" ? "list" : "grid")}
        onTogglePrivacy={() => void vm.togglePrivacyMode()}
        onRefreshAll={() => void vm.refreshAll()}
        onOpenImport={() => vm.state.openImportDialog(defaultPlatform, "file")}
        onImportAllLocal={() => void vm.importAllDetectedLocal()}
        onOpenBackupExport={() => vm.state.openBackupDialog({ initialTab: "export", platform: state.activePlatform })}
        onOpenRecycleBin={() => vm.state.setRecycleBinOpen(true)}
        onOpenSwitchHistory={() => vm.state.setSwitchHistoryOpen(true)}
        onReconcileLocal={() => void vm.reconcileLocal()}
        onOpenSettings={() => vm.state.setSettingsDialogOpen(true)}
      />

      <ProgressBanner progress={state.progress} onDismiss={() => vm.state.setProgress(null)} />

      {snap && state.activePlatform === "all" && (
        <PlatformOverviewStrip
          snapshot={snap}
          importingPlatform={state.importingPlatform}
          batchBusy={state.batchBusy}
          onSelectPlatform={(p) => vm.setActivePlatform(p)}
          onImportLocal={(p) => void vm.importLocal(p)}
          onCheckinAllWorkBuddy={() => void vm.performWorkBuddyCheckinAll()}
        />
      )}

      {(Boolean(snap && singlePlatform && focusedClient) || scopedTotalCount > 0 || hasActiveFilter) && (
        <AccountFilterBar
          activePlatform={state.activePlatform}
          groups={groups}
          allTags={scopedTags}
          availableTiers={scopedTiers}
          groupFilter={state.groupFilter}
          tierFilter={state.tierFilter}
          healthFilter={state.healthFilter}
          tagFilter={state.tagFilter}
          sortBy={state.sortBy}
          hasActiveFilter={hasActiveFilter}
          showFilters={scopedTotalCount > 0 || hasActiveFilter}
          clientContext={
            snap && singlePlatform && focusedClient
              ? {
                  platform: singlePlatform,
                  client: focusedClient,
                  privacyMode: privacy,
                  reconciling: state.reconciling,
                  batchBusy: state.batchBusy,
                  wbCount: snap.summary.workBuddyCount,
                  onReconcile: () => void vm.reconcileLocal(),
                  onRestartClient: (t) => void vm.restartClient(singlePlatform, t),
                  onImportLocal: () => void vm.importLocal(singlePlatform),
                  onOpenOAuth: () => vm.state.openImportDialog(singlePlatform, "oauth"),
                  onCheckinAllWorkBuddy: () => void vm.performWorkBuddyCheckinAll(),
                }
              : undefined
          }
          onGroupChange={(gid) => vm.setGroupFilter(gid)}
          onTierChange={(t) => vm.setTierFilter(t)}
          onHealthChange={(h) => vm.setHealthFilter(h)}
          onTagChange={(t) => vm.setTagFilter(t)}
          onSortChange={(s) => vm.setSortBy(s)}
          onResetFilters={() => vm.resetFilters()}
          onOpenGroupManager={() => vm.state.setGroupManagerOpen(true)}
        />
      )}

      <BatchActionBar
        selectedCount={state.selectedKeys.size}
        totalVisibleCount={visibleCount}
        singlePlatform={singlePlatform}
        groups={groups}
        busy={state.batchBusy}
        onSelectAllVisible={() => vm.state.selectMany(visibleKeys)}
        onClearSelection={() => vm.state.clearSelection()}
        onBatchRefresh={() => singlePlatform && void vm.batchRefresh(singlePlatform, selectedIdsForPlatform)}
        onBatchUpdateTags={(m, tags) => singlePlatform && void vm.batchUpdateTags(singlePlatform, selectedIdsForPlatform, m, tags)}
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

      {visibleCount === 0 ? (
        <div
          data-testid="aihub-empty"
          className="flex flex-1 flex-col items-center justify-center gap-3 rounded-[16px] px-6 py-12 text-center"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px dashed var(--mote-border-strong)" }}
        >
          <div className="text-[14px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
            {hasActiveFilter ? "未找到符合筛选条件的账号" : singlePlatform ? `尚未添加 ${PlatformMetaMap[singlePlatform].label} 账号` : "尚未导入 AI 平台账号"}
          </div>
          <p className="max-w-[420px] text-xs leading-5" style={{ color: "var(--mote-text-tertiary)" }}>
            {hasActiveFilter
              ? "尝试清空搜索关键字或重置筛选条件。"
              : "支持直接导入 cockpit-tools 全量 ZIP/JSON 备份、读取本机客户端登录态，或通过浏览器 OAuth 同步 Codex / Antigravity / WorkBuddy 真实配额。"}
          </p>
          <div className="flex flex-wrap items-center justify-center gap-2 pt-1">
            {hasActiveFilter ? (
              <MoteButton variant="secondary" onClick={() => vm.resetFilters()}>
                重置筛选条件
              </MoteButton>
            ) : (
              <>
                <MoteButton variant="primary" icon={<Upload size={14} />} onClick={() => vm.state.openImportDialog(defaultPlatform, "file")}>
                  导入 cockpit-tools 备份 (.zip / .json)
                </MoteButton>
                <MoteButton
                  variant="secondary"
                  icon={<FolderInput size={14} />}
                  onClick={() => (singlePlatform ? void vm.importLocal(singlePlatform) : void vm.importAllDetectedLocal())}
                >
                  {singlePlatform ? `读取本机 ${PlatformMetaMap[singlePlatform].label}` : "一键读取本机客户端"}
                </MoteButton>
                <MoteButton variant="ghost" icon={<Globe size={14} />} onClick={() => vm.state.openImportDialog(defaultPlatform, "oauth")}>
                  OAuth 登录
                </MoteButton>
              </>
            )}
          </div>
        </div>
      ) : state.viewMode === "list" ? (
        <CompactAccountTable
          rows={unifiedRows}
          selectedKeys={state.selectedKeys}
          busyRefreshKey={state.busyRefreshKey}
          busySwitchKey={state.busySwitchKey}
          busyCheckinId={state.busyCheckinId}
          onToggleSelect={(p, id) => vm.state.toggleSelect(p, id)}
          onToggleSelectAll={() =>
            state.selectedKeys.size === visibleKeys.length ? vm.state.clearSelection() : vm.state.selectMany(visibleKeys)
          }
          onCopyIdentity={(id) => void vm.copyText(id, "账号标识")}
          onOpenDetail={(p, id) => vm.state.setDetailTarget({ platform: p, id })}
          onSwitch={(p, id) => void vm.switchAccount(p, id)}
          onRefresh={(p, id) => void vm.refreshAccount(p, id, true)}
          onCheckin={(id) => void vm.performWorkBuddyCheckin(id)}
          onDelete={(platform, id, label) => vm.state.setDeleteTarget({ platform, ids: [id], label })}
        />
      ) : (
        <AccountGridSection
          singlePlatform={singlePlatform}
          canDragSort={canDragSort}
          codexAccounts={filteredCodex}
          antigravityAccounts={filteredAG}
          workBuddyAccounts={filteredWB}
          activeIds={activeIds}
          groupNameById={groupNameById}
          selectedKeys={state.selectedKeys}
          busyRefreshKey={state.busyRefreshKey}
          busySwitchKey={state.busySwitchKey}
          busyCheckinId={state.busyCheckinId}
          privacyMode={privacy}
          nowMs={nowMs}
          onReorder={(p, ids) => void vm.reorderAccounts(p, ids)}
          onToggleSelect={(p, id) => vm.state.toggleSelect(p, id)}
          onCopyIdentity={(id) => void vm.copyText(id, "账号标识")}
          onOpenDetail={(p, id) => vm.state.setDetailTarget({ platform: p, id, section: "all" })}
          onOpenModels={(p, id) => vm.state.setDetailTarget({ platform: p, id, section: "models" })}
          onSwitch={(p, id) => void vm.switchAccount(p, id)}
          onRefresh={(p, id) => void vm.refreshAccount(p, id, true)}
          onReauth={(p, id) => {
            vm.state.openImportDialog(p, "oauth");
            void vm.startOAuth(p, "browser", id);
          }}
          onCheckin={(id) => void vm.performWorkBuddyCheckin(id)}
          onOpenValidation={(url) => void vm.openExternal(url)}
          onEditCodex={(acc) =>
            vm.state.setMetaEditTarget({
              platform: "codex",
              id: acc.id,
              label: acc.displayName || acc.email,
              notes: acc.notes ?? "",
              tags: acc.tags ?? [],
              groupId: acc.groupId ?? "",
              codexApiKeyRecord: acc.authMode === "apikey" ? acc : undefined,
            })
          }
          onEditAG={(acc) =>
            vm.state.setMetaEditTarget({
              platform: "antigravity",
              id: acc.id,
              label: acc.email || acc.displayName || acc.id,
              notes: acc.notes ?? "",
              tags: acc.tags ?? [],
              groupId: acc.groupId ?? "",
            })
          }
          onEditWB={(acc) =>
            vm.state.setMetaEditTarget({
              platform: "workbuddy",
              id: acc.id,
              label: acc.nickname || acc.email || acc.uid || acc.id,
              notes: acc.notes ?? "",
              tags: acc.tags ?? [],
              groupId: acc.groupId ?? "",
            })
          }
          onDelete={(platform, id, label) => vm.state.setDeleteTarget({ platform, ids: [id], label })}
        />
      )}

      {/* 弹窗矩阵（全部独立定高 MoteDialogFrame） */}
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
        onImportLocal={(p) => vm.importLocal(p)}
        onImportTokens={(p, raw) => vm.importTokens(p, raw)}
        onStartOAuth={(p, mode) => vm.startOAuth(p, mode)}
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
          vm.state.setDetailTarget(null);
          if (resolvedDetail.platform === "codex") {
            const a = resolvedDetail.record;
            vm.state.setMetaEditTarget({
              platform: "codex",
              id: a.id,
              label: a.displayName || a.email,
              notes: a.notes ?? "",
              tags: a.tags ?? [],
              groupId: a.groupId ?? "",
              codexApiKeyRecord: a.authMode === "apikey" ? a : undefined,
            });
          } else if (resolvedDetail.platform === "antigravity") {
            const a = resolvedDetail.record;
            vm.state.setMetaEditTarget({
              platform: "antigravity",
              id: a.id,
              label: a.email || a.displayName || a.id,
              notes: a.notes ?? "",
              tags: a.tags ?? [],
              groupId: a.groupId ?? "",
            });
          } else {
            const a = resolvedDetail.record;
            vm.state.setMetaEditTarget({
              platform: "workbuddy",
              id: a.id,
              label: a.nickname || a.email || a.uid || a.id,
              notes: a.notes ?? "",
              tags: a.tags ?? [],
              groupId: a.groupId ?? "",
            });
          }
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

      <GroupManagerDialog
        open={state.groupManagerOpen}
        initialPlatform={defaultPlatform}
        groups={groups}
        onClose={() => vm.state.setGroupManagerOpen(false)}
        onUpsertGroup={(p, name, id) => vm.upsertGroup(p, name, id)}
        onDeleteGroup={(id) => vm.deleteGroup(id)}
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
        onListCheckinLogs={() => vm.transfer.listCheckinLogs()}
        onClearCheckinLogs={() => vm.transfer.clearCheckinLogs()}
      />

      <AccountMetaDialog
        target={state.metaEditTarget}
        groups={groups}
        onClose={() => vm.state.setMetaEditTarget(null)}
        onSaveMeta={(notes, tags, groupId) =>
          state.metaEditTarget
            ? vm.updateAccountMeta(state.metaEditTarget.platform, state.metaEditTarget.id, notes, tags, groupId)
            : Promise.resolve(false)
        }
        onSaveCodexApiKey={(form) => vm.upsertCodexApiKey(form)}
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
