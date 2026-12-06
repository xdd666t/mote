import type { AIPlatformId, AIPlatformScope } from "../types";
import type {
  AccountDetailTarget,
  BackupDialogOptions,
  DeleteConfirmTarget,
  ImportWizardTab,
  LaunchDialogTarget,
  MetaEditTarget,
} from "./types";

export interface AIHubDialogSlice {
  readonly importDialogOpen: boolean;
  readonly importDialogPlatform: AIPlatformId;
  readonly importDialogTab: ImportWizardTab;

  readonly backupDialogOpen: boolean;
  readonly backupDialogOptions: BackupDialogOptions;

  readonly recycleBinOpen: boolean;
  readonly switchHistoryOpen: boolean;
  readonly groupManagerOpen: boolean;
  readonly groupManagerPlatform: AIPlatformId;
  readonly tagManagerOpen: boolean;
  readonly tagManagerPlatform: AIPlatformId;
  readonly settingsDialogOpen: boolean;
  readonly refreshStrategyDialogOpen: boolean;
  readonly refreshStrategyScope: AIPlatformScope;

  readonly detailTarget: AccountDetailTarget | null;
  readonly metaEditTarget: MetaEditTarget | null;
  readonly deleteTarget: DeleteConfirmTarget | null;
  readonly launchDialogTarget: LaunchDialogTarget | null;

  readonly openImportDialog: (platform?: AIPlatformId, tab?: ImportWizardTab) => void;
  readonly closeImportDialog: () => void;
  readonly openBackupDialog: (opts?: BackupDialogOptions) => void;
  readonly closeBackupDialog: () => void;
  readonly setRecycleBinOpen: (open: boolean) => void;
  readonly setSwitchHistoryOpen: (open: boolean) => void;
  readonly openGroupManager: (platform?: AIPlatformId) => void;
  readonly setGroupManagerOpen: (open: boolean) => void;
  readonly openTagManager: (platform?: AIPlatformId) => void;
  readonly setTagManagerOpen: (open: boolean) => void;
  readonly setSettingsDialogOpen: (open: boolean) => void;
  readonly openRefreshStrategy: (scope?: AIPlatformScope) => void;
  readonly setRefreshStrategyDialogOpen: (open: boolean) => void;
  readonly setDetailTarget: (target: AccountDetailTarget | null) => void;
  readonly setMetaEditTarget: (target: MetaEditTarget | null) => void;
  readonly setDeleteTarget: (target: DeleteConfirmTarget | null) => void;
  readonly setLaunchDialogTarget: (target: LaunchDialogTarget | null) => void;
}

export function createAIHubDialogSlice(
  set: (partial: Partial<AIHubDialogSlice>) => void,
): AIHubDialogSlice {
  return {
    importDialogOpen: false,
    importDialogPlatform: "codex",
    importDialogTab: "file",

    backupDialogOpen: false,
    backupDialogOptions: {},

    recycleBinOpen: false,
    switchHistoryOpen: false,
    groupManagerOpen: false,
    groupManagerPlatform: "codex",
    tagManagerOpen: false,
    tagManagerPlatform: "codex",
    settingsDialogOpen: false,
    refreshStrategyDialogOpen: false,
    refreshStrategyScope: "all",

    detailTarget: null,
    metaEditTarget: null,
    deleteTarget: null,
    launchDialogTarget: null,

    openImportDialog: (platform = "codex", tab = "file") => {
      set({
        importDialogPlatform: platform,
        importDialogTab: tab,
        importDialogOpen: true,
      });
    },
    closeImportDialog: () => set({ importDialogOpen: false }),
    openBackupDialog: (opts = {}) => {
      set({
        backupDialogOptions: opts,
        backupDialogOpen: true,
      });
    },
    closeBackupDialog: () => set({ backupDialogOpen: false }),
    setRecycleBinOpen: (open) => set({ recycleBinOpen: open }),
    setSwitchHistoryOpen: (open) => set({ switchHistoryOpen: open }),
    openGroupManager: (platform = "codex") =>
      set({ groupManagerPlatform: platform, groupManagerOpen: true }),
    setGroupManagerOpen: (open) => set({ groupManagerOpen: open }),
    openTagManager: (platform = "codex") =>
      set({ tagManagerPlatform: platform, tagManagerOpen: true }),
    setTagManagerOpen: (open) => set({ tagManagerOpen: open }),
    setSettingsDialogOpen: (open) => set({ settingsDialogOpen: open }),
    openRefreshStrategy: (scope = "all") =>
      set({ refreshStrategyScope: scope, refreshStrategyDialogOpen: true }),
    setRefreshStrategyDialogOpen: (open) => set({ refreshStrategyDialogOpen: open }),
    setDetailTarget: (target) => set({ detailTarget: target }),
    setMetaEditTarget: (target) => set({ metaEditTarget: target }),
    setDeleteTarget: (target) => set({ deleteTarget: target }),
    setLaunchDialogTarget: (target) => set({ launchDialogTarget: target }),
  };
}
