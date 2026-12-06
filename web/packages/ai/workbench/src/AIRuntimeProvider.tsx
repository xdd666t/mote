import React, { useEffect, useMemo } from "react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { showMoteToast } from "@mote/core-design-system";
import { AIStoreContext, createAIStore, useAIStore } from "@mote/ai-sdk";
import { AccountDetailDialog } from "./dialogs/AccountDetailDialog";
import { AccountLaunchDialog } from "./dialogs/AccountLaunchDialog";
import { AccountMetaDialog } from "./dialogs/AccountMetaDialog";
import { BackupExportDialog } from "./dialogs/BackupExportDialog";
import {
  FingerprintVaultDialog,
  InstanceEditorDialog,
  ProxyPoolDialog,
} from "./dialogs/InfraDialogs";
import { ImportWizardDialog } from "./dialogs/ImportWizardDialog";
import { RecycleBinDialog, SwitchHistoryDialog } from "./dialogs/RecycleAndHistoryDialogs";
import {
  AISettingsDialog,
  QuotaRefreshStrategyDialog,
} from "./dialogs/SettingsAndStrategyDialogs";
import { TaxonomyManagerDialog } from "./dialogs/TaxonomyManagerDialog";

export const AIWorkbenchDialogsHost: React.FC = () => {
  const activeDialog = useAIStore((s) => s.activeDialog);
  const closeDialog = useAIStore((s) => s.closeDialog);
  const openDialog = useAIStore((s) => s.openDialog);
  const overview = useAIStore((s) => s.overview);
  const platforms = useAIStore((s) => s.platforms);
  const switchAccount = useAIStore((s) => s.switchAccount);
  const refreshAccount = useAIStore((s) => s.refreshAccount);

  if (!activeDialog) return null;

  const platformId = "platform" in activeDialog ? activeDialog.platform : undefined;
  const snapshot = platformId ? platforms[platformId] : undefined;
  const accountId = "accountId" in activeDialog ? activeDialog.accountId : undefined;
  const account = snapshot && accountId ? snapshot.accounts.find((a) => a.id === accountId) : undefined;

  switch (activeDialog.kind) {
    case "import":
      return (
        <ImportWizardDialog
          open
          platform={activeDialog.platform}
          initialTab={activeDialog.initialTab}
          snapshot={snapshot}
          onClose={closeDialog}
        />
      );
    case "export":
      return (
        <BackupExportDialog
          open
          platform={activeDialog.platform}
          accountIds={activeDialog.accountIds}
          onClose={closeDialog}
        />
      );
    case "detail":
      return (
        <AccountDetailDialog
          open
          snapshot={snapshot}
          account={account}
          onSwitch={() => {
            if (!account) return;
            void switchAccount({
              platform: account.platform,
              id: account.id,
              restartClient: snapshot?.globalSettings.restartOnSwitch,
            })
              .then((res) => showMoteToast(res.message || `已切换至 ${res.accountLabel}`))
              .catch((err) => showMoteToast(err instanceof Error ? err.message : "切号失败"));
          }}
          onRefresh={() => {
            if (!account) return;
            void refreshAccount(account.platform, account.id, true)
              .then(() => showMoteToast("配额已刷新"))
              .catch((err) => showMoteToast(err instanceof Error ? err.message : "刷新失败"));
          }}
          onEditMeta={() => {
            if (!account) return;
            openDialog({ kind: "meta", platform: account.platform, accountId: account.id });
          }}
          onClose={closeDialog}
        />
      );
    case "meta":
      return <AccountMetaDialog open snapshot={snapshot} account={account} onClose={closeDialog} />;
    case "launch":
      return (
        <AccountLaunchDialog
          open
          snapshot={snapshot}
          account={account}
          onCreateInstance={() =>
            openDialog({ kind: "instance_editor", platform: activeDialog.platform })
          }
          onClose={closeDialog}
        />
      );
    case "groups":
      return <TaxonomyManagerDialog open mode="groups" snapshot={snapshot} onClose={closeDialog} />;
    case "tags":
      return <TaxonomyManagerDialog open mode="tags" snapshot={snapshot} onClose={closeDialog} />;
    case "recycle":
      return <RecycleBinDialog open platform={activeDialog.platform} onClose={closeDialog} />;
    case "history":
      return <SwitchHistoryDialog open platform={activeDialog.platform} onClose={closeDialog} />;
    case "settings":
      return (
        <AISettingsDialog
          open
          platform={activeDialog.platform}
          overview={overview}
          snapshot={snapshot}
          onClose={closeDialog}
        />
      );
    case "refresh_strategy":
      return <QuotaRefreshStrategyDialog open overview={overview} onClose={closeDialog} />;
    case "proxies":
      return <ProxyPoolDialog open onClose={closeDialog} />;
    case "fingerprints":
      return <FingerprintVaultDialog open onClose={closeDialog} />;
    case "instance_editor":
      return (
        <InstanceEditorDialog
          open
          snapshot={snapshot}
          instanceId={activeDialog.instanceId}
          onClose={closeDialog}
        />
      );
    default:
      return null;
  }
};

/**
 * 挂载在 desktop-app 根部的 AI 运行时容器：
 * 持有作用域化的 AIStore（Zustand Vanilla Store + SSE 订阅生命周期），并统一托管通用工作台弹窗。
 */
export const AIRuntimeProvider: React.FC<{ readonly children: React.ReactNode }> = ({ children }) => {
  const env = useAppEnvironment();
  const store = useMemo(() => createAIStore(env.backend), [env.backend]);

  useEffect(() => {
    void store.getState().loadOverview();
    return () => {
      store.dispose?.();
    };
  }, [store]);

  return (
    <AIStoreContext.Provider store={store}>
      {children}
      <AIWorkbenchDialogsHost />
    </AIStoreContext.Provider>
  );
};
