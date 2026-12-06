import React, { useMemo } from "react";
import { MoteConfirmDialog } from "@mote/core-design-system";
import {
  buildFallbackTagsByPlatform,
  buildTagUsageCountsByPlatform,
  resolveDetailAccount,
} from "./aihubPageHelpers";
import { AccountDetailDialog, type ResolvedDetailAccount } from "./dialogs/AccountDetailDialog";
import { AccountLaunchDialog } from "./dialogs/AccountLaunchDialog";
import { AccountMetaDialog } from "./dialogs/AccountMetaDialog";
import { AIHubSettingsDialog } from "./dialogs/AIHubSettingsDialog";
import { BackupExportDialog } from "./dialogs/BackupExportDialog";
import { GroupManagerDialog } from "./dialogs/GroupManagerDialog";
import { ImportWizardDialog } from "./dialogs/ImportWizardDialog";
import { QuotaRefreshStrategyDialog } from "./dialogs/QuotaRefreshStrategyDialog";
import { RecycleBinDialog } from "./dialogs/RecycleBinDialog";
import { SwitchHistoryDialog } from "./dialogs/SwitchHistoryDialog";
import { TagManagerDialog } from "./dialogs/TagManagerDialog";
import { maskIdentity, PlatformMetaMap } from "./platformMeta";
import { ProgressBanner } from "./ProgressBanner";
import { AIHubStoreContext, resolveMetaEditTarget } from "./store";
import { DefaultAIHubSettings, type AIPlatformId } from "./types";

export const AIHubProgressBannerHost: React.FC = () => {
  const store = AIHubStoreContext.useStoreApi();
  const { progress, privacyMode } = AIHubStoreContext.useShallowSelector((s) => ({
    progress: s.progress,
    privacyMode: s.snapshot?.settings.privacyMode ?? false,
  }));

  return (
    <ProgressBanner
      progress={progress}
      privacyMode={privacyMode}
      onDismiss={() => store.getState().setProgress(null)}
    />
  );
};

export const AIHubDialogsHost: React.FC<{
  readonly nowMs: number;
}> = ({ nowMs }) => {
  const store = AIHubStoreContext.useStoreApi();
  const {
    snapshot: snap,
    activePlatform,
    busySwitchKey,
    importingPlatform,
    launchDialogTarget,
    importDialogOpen,
    importDialogPlatform,
    importDialogTab,
    backupDialogOpen,
    backupDialogOptions,
    detailTarget,
    recycleBinOpen,
    switchHistoryOpen,
    groupManagerOpen,
    tagManagerOpen,
    settingsDialogOpen,
    refreshStrategyDialogOpen,
    metaEditTarget,
    deleteTarget,
  } = AIHubStoreContext.useShallowSelector((s) => ({
    snapshot: s.snapshot,
    activePlatform: s.activePlatform,
    busySwitchKey: s.busySwitchKey,
    importingPlatform: s.importingPlatform,
    launchDialogTarget: s.launchDialogTarget,
    importDialogOpen: s.importDialogOpen,
    importDialogPlatform: s.importDialogPlatform,
    importDialogTab: s.importDialogTab,
    backupDialogOpen: s.backupDialogOpen,
    backupDialogOptions: s.backupDialogOptions,
    detailTarget: s.detailTarget,
    recycleBinOpen: s.recycleBinOpen,
    switchHistoryOpen: s.switchHistoryOpen,
    groupManagerOpen: s.groupManagerOpen,
    tagManagerOpen: s.tagManagerOpen,
    settingsDialogOpen: s.settingsDialogOpen,
    refreshStrategyDialogOpen: s.refreshStrategyDialogOpen,
    metaEditTarget: s.metaEditTarget,
    deleteTarget: s.deleteTarget,
  }));

  const settings = snap?.settings ?? DefaultAIHubSettings;
  const privacy = settings.privacyMode;
  const groups = snap?.groups ?? [];
  const registeredTags = snap?.tags ?? [];
  const groupNameById = useMemo(() => new Map(groups.map((g) => [g.id, g.name])), [groups]);
  const tagUsageCountsByPlatform = useMemo(
    () => buildTagUsageCountsByPlatform(snap, registeredTags),
    [snap, registeredTags],
  );
  const fallbackTagsByPlatform = useMemo(
    () => buildFallbackTagsByPlatform(tagUsageCountsByPlatform),
    [tagUsageCountsByPlatform],
  );

  const resolvedDetail: ResolvedDetailAccount | null = useMemo(
    () => resolveDetailAccount(snap, detailTarget),
    [detailTarget, snap],
  );

  const launchClient = launchDialogTarget
    ? snap?.clients.find((c) => c.platform === launchDialogTarget.platform)
    : undefined;
  const defaultPlatform: AIPlatformId = activePlatform === "all" ? "codex" : activePlatform;

  const openEditById = (platform: AIPlatformId, id: string) => {
    const target = resolveMetaEditTarget(store.getState().snapshot, platform, id);
    if (target) store.getState().setMetaEditTarget(target);
  };

  return (
    <>
      <AccountLaunchDialog
        target={launchDialogTarget}
        client={launchClient}
        settings={settings}
        busy={
          launchDialogTarget
            ? busySwitchKey === `${launchDialogTarget.platform}:${launchDialogTarget.accountId}`
            : false
        }
        onClose={() => store.getState().setLaunchDialogTarget(null)}
        onExecuteSwitch={(p, id, opts) => store.getState().switchAccount(p, id, opts)}
        onPickClientExe={(lbl) => store.getState().pickClientExecutable(lbl)}
        onPickDirectory={(t) => store.getState().pickDirectory(t)}
        onSaveCustomPath={(key, exePath) =>
          store.getState().updateSettings({
            customClientPaths: { ...(settings.customClientPaths ?? {}), [key]: exePath },
          })
        }
        onCopyText={(t, lbl) => void store.getState().copyText(t, lbl)}
      />

      <ImportWizardDialog
        open={importDialogOpen}
        initialPlatform={importDialogPlatform}
        initialTab={importDialogTab}
        clients={snap?.clients ?? []}
        oauthSession={snap?.oauthSession}
        importingPlatform={importingPlatform}
        onClose={() => store.getState().closeImportDialog()}
        onPickImportFiles={() => store.getState().pickImportFiles()}
        onPreviewImport={(p) => store.getState().previewImport(p)}
        onCommitImport={(p) => store.getState().commitImport(p)}
        onImportLocal={(p, target) => store.getState().importLocal(p, target)}
        onImportTokens={(p, raw, opts) => store.getState().importTokens(p, raw, opts)}
        onStartOAuth={(p, mode, opts) => store.getState().startOAuth(p, mode, "", opts)}
        onSubmitOAuthCallback={(p, lid, url) => store.getState().submitOAuthCallback(p, lid, url)}
        onCancelOAuth={(lid) => store.getState().cancelOAuth(lid)}
        onSaveCodexApiKey={(form) => store.getState().upsertCodexApiKey(form)}
        onOpenExternal={(url) => void store.getState().openExternal(url)}
        onCopyText={(t, lbl) => void store.getState().copyText(t, lbl)}
      />

      <BackupExportDialog
        open={backupDialogOpen}
        options={backupDialogOptions}
        autoBackupSettings={settings.autoBackup}
        onClose={() => store.getState().closeBackupDialog()}
        onExportData={(p) => store.getState().exportData(p)}
        onPickSavePath={(t, d, exts) => store.getState().pickSavePath(t, d, exts)}
        onSaveSettings={(patch) => store.getState().updateSettings(patch)}
        onListBackups={() => store.getState().listBackups()}
        onCreateBackup={(fmt, pass) => store.getState().createBackup(fmt, pass)}
        onDeleteBackup={(fn) => store.getState().deleteBackup(fn)}
        onCleanupBackups={() => store.getState().cleanupBackups()}
        onOpenBackupDir={() => store.getState().openBackupDir()}
        onPreviewImport={(p) => store.getState().previewImport(p)}
        onCommitImport={(p) => store.getState().commitImport(p)}
      />

      <AccountDetailDialog
        detail={resolvedDetail}
        section={detailTarget?.section ?? "all"}
        groupName={
          resolvedDetail?.record.groupId ? groupNameById.get(resolvedDetail.record.groupId) : undefined
        }
        privacyMode={privacy}
        nowMs={nowMs}
        onClose={() => store.getState().setDetailTarget(null)}
        onCopyText={(t, lbl) => void store.getState().copyText(t, lbl)}
        onOpenExternal={(url) => void store.getState().openExternal(url)}
        onOpenEdit={() => {
          if (!resolvedDetail) return;
          const plat = resolvedDetail.platform;
          const id = resolvedDetail.record.id;
          store.getState().setDetailTarget(null);
          openEditById(plat, id);
        }}
      />

      <RecycleBinDialog
        open={recycleBinOpen}
        privacyMode={privacy}
        onClose={() => store.getState().setRecycleBinOpen(false)}
        onListRecycled={(p) => store.getState().listRecycled(p)}
        onRestore={(rid) => store.getState().restoreRecycled(rid)}
        onExportRecycled={(ids) => store.getState().exportRecycled(ids)}
        onPurge={(ids) => store.getState().purgeRecycled(ids)}
        onEmpty={(p) => store.getState().emptyRecycleBin(p)}
      />

      <SwitchHistoryDialog
        open={switchHistoryOpen}
        privacyMode={privacy}
        onClose={() => store.getState().setSwitchHistoryOpen(false)}
        onListHistory={(p) => store.getState().listSwitchHistory(p)}
        onRollback={(sid) => store.getState().rollbackSwitch(sid)}
      />

      <GroupManagerDialog
        open={groupManagerOpen}
        initialPlatform={defaultPlatform}
        groups={groups}
        onClose={() => store.getState().setGroupManagerOpen(false)}
        onUpsertGroup={(p, name, id) => store.getState().upsertGroup(p, name, id)}
        onDeleteGroup={(id) => store.getState().deleteGroup(id)}
      />
      <TagManagerDialog
        open={tagManagerOpen}
        initialPlatform={defaultPlatform}
        tags={registeredTags}
        tagUsageCountsByPlatform={tagUsageCountsByPlatform}
        onClose={() => store.getState().setTagManagerOpen(false)}
        onUpsertTag={(p, name, id) => store.getState().upsertTag(p, name, id)}
        onDeleteTag={(id) => store.getState().deleteTag(id)}
      />

      <AIHubSettingsDialog
        open={settingsDialogOpen}
        settings={settings}
        clients={snap?.clients ?? []}
        onClose={() => store.getState().setSettingsDialogOpen(false)}
        onSave={(patch) => store.getState().updateSettings(patch)}
        onOpenRefreshStrategy={() => {
          store.getState().setSettingsDialogOpen(false);
          store.getState().setRefreshStrategyDialogOpen(true);
        }}
        onPickClientExe={(lbl) => store.getState().pickClientExecutable(lbl)}
        onPickDirectory={(t) => store.getState().pickDirectory(t)}
        onCheckinAllWorkBuddy={() => store.getState().performWorkBuddyCheckinAll()}
        onCheckinAllPlatform={(p) => store.getState().performPlatformCheckinAll(p)}
        onListCheckinLogs={(p) => store.getState().listCheckinLogs(p)}
        onClearCheckinLogs={(p) => store.getState().clearCheckinLogs(p)}
      />

      <QuotaRefreshStrategyDialog
        open={refreshStrategyDialogOpen}
        initialPlatform={activePlatform}
        settings={settings}
        liveQuotaLogPath={snap?.liveQuotaLogPath}
        onClose={() => store.getState().setRefreshStrategyDialogOpen(false)}
        onSave={(patch) => store.getState().updateSettings(patch)}
        onRecomputeLiveQuota={() => store.getState().recomputeLiveQuota()}
        onOpenPath={(p) => void store.getState().openPath(p)}
        onCopyText={(t, lbl) => void store.getState().copyText(t, lbl)}
      />

      <AccountMetaDialog
        target={metaEditTarget}
        groups={groups}
        tags={registeredTags}
        fallbackTagsByPlatform={fallbackTagsByPlatform}
        proxyProfiles={snap?.proxyProfiles}
        fingerprintProfiles={snap?.fingerprintProfiles}
        accountProxy={
          metaEditTarget
            ? snap?.accountProxyBindings?.[`${metaEditTarget.platform}:${metaEditTarget.id}`]
            : undefined
        }
        accountFingerprintId={
          metaEditTarget
            ? snap?.accountFingerprints?.[`${metaEditTarget.platform}:${metaEditTarget.id}`]
            : undefined
        }
        onClose={() => store.getState().setMetaEditTarget(null)}
        onSaveMeta={(notes, tags, groupId) =>
          metaEditTarget
            ? store.getState().updateAccountMeta(
                metaEditTarget.platform,
                metaEditTarget.id,
                notes,
                tags,
                groupId,
              )
            : Promise.resolve(false)
        }
        onSaveCodexApiKey={(form) => store.getState().upsertCodexApiKey(form)}
        onSaveAccountProxy={(p, id, cfg) => store.getState().setAccountProxy(p, id, cfg)}
        onSaveAccountFingerprint={(p, id, fpId) => store.getState().setAccountFingerprint(p, id, fpId)}
        onCreateTag={(p, name) => store.getState().upsertTag(p, name)}
        onOpenTagManager={() => store.getState().setTagManagerOpen(true)}
      />

      <MoteConfirmDialog
        open={Boolean(deleteTarget)}
        title="移入加密回收站"
        description={
          deleteTarget
            ? `确定将 ${PlatformMetaMap[deleteTarget.platform].label}「${maskIdentity(deleteTarget.label, privacy)}」移入加密回收站吗？凭据副本将被保留，可随时在回收站无损恢复，不会影响本机官方客户端登录文件。`
            : ""
        }
        confirmLabel="移入回收站"
        danger
        onCancel={() => store.getState().setDeleteTarget(null)}
        onConfirm={() => {
          if (deleteTarget) {
            void store.getState().deleteAccounts(deleteTarget.platform, deleteTarget.ids);
          }
        }}
      />
    </>
  );
};
