import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { showMoteToast } from "@mote/core-design-system";
import type {
  AIHubSnapshot,
  AIPlatformId,
  AIPlatformScope,
  AutoBackupEntry,
  ExportDataResult,
  ImportCommitResult,
  ImportPreviewResult,
  RecycledAccountView,
  SwitchHistoryEntry,
  WorkBuddyCheckinLogRecord,
} from "../types";
import type { CommitImportParams, ExportDataParams, PreviewImportParams } from "./types";

export interface AIHubTransferSlice {
  readonly pickImportFiles: () => Promise<string[]>;
  readonly pickSavePath: (
    title: string,
    defaultName: string,
    extensions: string[],
  ) => Promise<string | null>;
  readonly pickDirectory: (title: string) => Promise<string | null>;
  readonly previewImport: (params: PreviewImportParams) => Promise<ImportPreviewResult>;
  readonly commitImport: (params: CommitImportParams) => Promise<ImportCommitResult>;
  readonly exportData: (params: ExportDataParams) => Promise<ExportDataResult>;
  readonly listBackups: () => Promise<{
    readonly dir: string;
    readonly entries: readonly AutoBackupEntry[];
  }>;
  readonly createBackup: (
    format?: "vault" | "encrypted",
    passphrase?: string,
  ) => Promise<AutoBackupEntry | null>;
  readonly deleteBackup: (fileName: string) => Promise<boolean>;
  readonly cleanupBackups: () => Promise<number>;
  readonly openBackupDir: () => Promise<void>;
  readonly listRecycled: (platform?: AIPlatformScope) => Promise<readonly RecycledAccountView[]>;
  readonly restoreRecycled: (recycleId: string) => Promise<boolean>;
  readonly exportRecycled: (recycleIds?: string[], passphrase?: string) => Promise<boolean>;
  readonly purgeRecycled: (recycleIds: string[]) => Promise<boolean>;
  readonly emptyRecycleBin: (platform?: AIPlatformScope) => Promise<boolean>;
  readonly listSwitchHistory: (platform?: AIPlatformScope) => Promise<readonly SwitchHistoryEntry[]>;
  readonly rollbackSwitch: (snapshotId: string) => Promise<boolean>;
  readonly listCheckinLogs: (
    platform?: "workbuddy" | "trae" | "qoder",
  ) => Promise<readonly WorkBuddyCheckinLogRecord[]>;
  readonly clearCheckinLogs: (platform?: "workbuddy" | "trae" | "qoder") => Promise<boolean>;
  readonly upsertTag: (platform: AIPlatformId, name: string, id?: string) => Promise<string | null>;
  readonly deleteTag: (id: string) => Promise<void>;
}

interface TransferHostState {
  readonly snapshot: AIHubSnapshot | null;
  readonly applySnapshot: (snap: AIHubSnapshot) => void;
  readonly renameTagInFilters: (platform: AIPlatformId, oldName: string, newName: string) => void;
}

export function createAIHubTransferSlice(
  env: AppEnvironment,
  get: () => TransferHostState,
): AIHubTransferSlice {
  return {
    pickImportFiles: async () => {
      try {
        const res = await env.backend.call("host.pickFiles", {
          title: "选择 cockpit-tools 备份 (.zip / .json) 或 Mote 加密备份",
          extensions: ["zip", "json", "txt"],
        });
        return res.paths ?? [];
      } catch {
        return [];
      }
    },

    pickSavePath: async (title, defaultName, extensions) => {
      try {
        const res = await env.backend.call("aihub.pickSavePath", {
          title,
          defaultName,
          extensions,
        });
        return res.path;
      } catch {
        return null;
      }
    },

    pickDirectory: async (title) => {
      try {
        const res = await env.backend.call("host.pickDirectory", { title });
        return res.path;
      } catch {
        return null;
      }
    },

    previewImport: async (params) => {
      return (await env.backend.call(
        "aihub.previewImport",
        params,
      )) as unknown as ImportPreviewResult;
    },

    commitImport: async (params) => {
      const res = (await env.backend.call(
        "aihub.commitImport",
        params,
      )) as unknown as ImportCommitResult;
      if (res.snapshot) {
        get().applySnapshot(res.snapshot);
      }
      const parts = [`新增 ${res.importedCount}`, `更新 ${res.updatedCount}`];
      if (res.importedGroups > 0) parts.push(`分组 ${res.importedGroups}`);
      showMoteToast(
        `导入完成：${parts.join("，")}${res.refreshTaskId ? "，后台正在同步最新配额" : ""}`,
      );
      return res;
    },

    exportData: async (params) => {
      const res = (await env.backend.call("aihub.exportData", {
        mode: params.mode,
        platform: params.platform ?? "all",
        accountIds: params.accountIds ? [...params.accountIds] : undefined,
        passphrase: params.passphrase,
        savePath: params.savePath,
        stripPersonalMeta: params.stripPersonalMeta,
      })) as unknown as ExportDataResult;
      if (res.savedPath) {
        showMoteToast(`已导出 ${res.accountCount} 个账号至 ${res.fileName}`);
      } else if (res.content) {
        await env.backend.call("host.writeClipboard", { text: res.content }).catch(() => {});
        showMoteToast(`已复制 ${res.accountCount} 个账号导出内容到剪贴板`);
      }
      return res;
    },

    listBackups: async () => {
      const res = await env.backend.call("aihub.listBackups", {});
      return {
        dir: res.dir,
        entries: (res.entries ?? []) as unknown as AutoBackupEntry[],
      };
    },

    createBackup: async (format, passphrase) => {
      try {
        const entry = (await env.backend.call("aihub.createBackup", {
          trigger: "manual",
          format,
          passphrase,
        })) as unknown as AutoBackupEntry;
        showMoteToast(`已创建本地加密备份：${entry.fileName}`);
        return entry;
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "创建本地备份失败");
        return null;
      }
    },

    deleteBackup: async (fileName) => {
      try {
        await env.backend.call("aihub.deleteBackup", { fileName });
        showMoteToast("已删除备份文件");
        return true;
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "删除备份失败");
        return false;
      }
    },

    cleanupBackups: async () => {
      try {
        const res = await env.backend.call("aihub.cleanupBackups", {});
        showMoteToast(
          res.removed > 0 ? `已清理 ${res.removed} 份过期备份` : "当前无需清理的过期备份",
        );
        return res.removed;
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "清理备份失败");
        return 0;
      }
    },

    openBackupDir: async () => {
      try {
        await env.backend.call("aihub.openBackupDir", {});
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "无法打开备份目录");
      }
    },

    listRecycled: async (platform = "all") => {
      const res = await env.backend.call("aihub.listRecycled", { platform });
      return (res.entries ?? []) as unknown as RecycledAccountView[];
    },

    restoreRecycled: async (recycleId) => {
      try {
        const snap = (await env.backend.call("aihub.restoreRecycled", {
          recycleId,
        })) as unknown as AIHubSnapshot;
        get().applySnapshot(snap);
        showMoteToast("已从回收站恢复该账号");
        return true;
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "恢复账号失败");
        return false;
      }
    },

    exportRecycled: async (recycleIds, passphrase) => {
      try {
        const res = await env.backend.call("aihub.exportRecycled", { recycleIds, passphrase });
        await env.backend.call("host.writeClipboard", { text: res.content });
        showMoteToast(
          res.encrypted
            ? "已复制回收站加密备份至剪贴板"
            : "已复制回收站零凭据脱敏清单至剪贴板",
        );
        return true;
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "导出回收站账号失败");
        return false;
      }
    },

    purgeRecycled: async (recycleIds) => {
      try {
        const snap = (await env.backend.call("aihub.purgeRecycled", {
          recycleIds,
        })) as unknown as AIHubSnapshot;
        get().applySnapshot(snap);
        showMoteToast("已永久销毁所选回收站记录");
        return true;
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "永久删除失败");
        return false;
      }
    },

    emptyRecycleBin: async (platform = "all") => {
      try {
        const snap = (await env.backend.call("aihub.emptyRecycleBin", {
          platform,
        })) as unknown as AIHubSnapshot;
        get().applySnapshot(snap);
        showMoteToast("已清空回收站");
        return true;
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "清空回收站失败");
        return false;
      }
    },

    listSwitchHistory: async (platform = "all") => {
      const res = await env.backend.call("aihub.listSwitchHistory", { platform });
      return (res.entries ?? []) as unknown as SwitchHistoryEntry[];
    },

    rollbackSwitch: async (snapshotId) => {
      try {
        const snap = (await env.backend.call("aihub.rollbackSwitch", {
          snapshotId,
        })) as unknown as AIHubSnapshot;
        get().applySnapshot(snap);
        showMoteToast("已原子回滚至切号前本机状态");
        return true;
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "回滚快照失败");
        return false;
      }
    },

    listCheckinLogs: async (platform = "workbuddy") => {
      const res =
        platform === "workbuddy"
          ? await env.backend.call("aihub.workbuddyCheckinLogs", {})
          : await env.backend.call("aihub.platformCheckinLogs", { platform });
      return (res.logs ?? []) as unknown as WorkBuddyCheckinLogRecord[];
    },

    clearCheckinLogs: async (platform = "workbuddy") => {
      try {
        if (platform === "workbuddy") {
          await env.backend.call("aihub.clearWorkbuddyCheckinLogs", {});
        } else {
          await env.backend.call("aihub.clearPlatformCheckinLogs", { platform });
        }
        showMoteToast("已清空历史签到日志");
        return true;
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "清空签到日志失败");
        return false;
      }
    },

    upsertTag: async (platform, name, id = "") => {
      const clean = name.trim().replace(/^#+/, "").trim();
      if (!clean) return null;
      const prevTag = id ? get().snapshot?.tags?.find((t) => t.id === id) : undefined;
      try {
        const res = await env.backend.call("aihub.upsertTag", { platform, id, name: clean });
        const savedTag = res.tag as { readonly name?: string } | undefined;
        const savedName = savedTag?.name?.trim() || clean;
        if (prevTag && prevTag.name !== savedName) {
          get().renameTagInFilters(prevTag.platform, prevTag.name, savedName);
        }
        if (res.snapshot) {
          get().applySnapshot(res.snapshot as unknown as AIHubSnapshot);
        }
        showMoteToast(id ? `标签已重命名为 #${savedName}` : `已新建标签 #${savedName}`);
        return savedName;
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "保存标签失败");
        return null;
      }
    },

    deleteTag: async (id) => {
      try {
        const snap = (await env.backend.call("aihub.deleteTag", {
          id,
        })) as unknown as AIHubSnapshot;
        get().applySnapshot(snap);
        showMoteToast("已删除标签并同步从所有账号移除");
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "删除标签失败");
      }
    },
  };
}
