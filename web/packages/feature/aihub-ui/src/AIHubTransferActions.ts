import type { AppEnvironment } from "@mote/app-desktop-ipc";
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
} from "./types";
import { showMoteToast } from "@mote/core-design-system";
import type { AIHubState, ExportMode } from "./AIHubState";

export interface PreviewImportParams {
  readonly filePaths?: string[];
  readonly rawText?: string;
  readonly fileName?: string;
  readonly fileBytesBase64?: string;
  readonly platformHint?: string;
  readonly passphrase?: string;
}

export interface CommitImportParams {
  readonly previewId: string;
  readonly platforms?: AIPlatformId[];
  readonly importGroups?: boolean;
  readonly refreshAfter?: boolean;
}

export interface ExportDataParams {
  readonly mode: ExportMode;
  readonly platform?: AIPlatformScope;
  readonly accountIds?: readonly string[];
  readonly passphrase?: string;
  readonly savePath?: string;
  readonly stripPersonalMeta?: boolean;
}

export class AIHubTransferActions {
  private readonly applySnapshot: (snap: AIHubSnapshot) => void;
  private readonly persistScopes?: (scopes: readonly AIPlatformScope[]) => void;

  public constructor(
    private readonly env: AppEnvironment,
    private readonly state: AIHubState,
    onApplySnapshot?: (snap: AIHubSnapshot) => void,
    onPersistScopes?: (scopes: readonly AIPlatformScope[]) => void,
  ) {
    this.applySnapshot = onApplySnapshot ?? ((snap) => this.state.setSnapshot(snap));
    this.persistScopes = onPersistScopes;
  }

  public async pickImportFiles(): Promise<string[]> {
    try {
      const res = await this.env.backend.call("host.pickFiles", {
        title: "选择 cockpit-tools 备份 (.zip / .json) 或 Mote 加密备份",
        extensions: ["zip", "json", "txt"],
      });
      return res.paths ?? [];
    } catch {
      return [];
    }
  }

  public async pickSavePath(title: string, defaultName: string, extensions: string[]): Promise<string | null> {
    try {
      const res = await this.env.backend.call("aihub.pickSavePath", { title, defaultName, extensions });
      return res.path;
    } catch {
      return null;
    }
  }

  public async pickDirectory(title: string): Promise<string | null> {
    try {
      const res = await this.env.backend.call("host.pickDirectory", { title });
      return res.path;
    } catch {
      return null;
    }
  }

  public async previewImport(params: PreviewImportParams): Promise<ImportPreviewResult> {
    return (await this.env.backend.call("aihub.previewImport", params)) as unknown as ImportPreviewResult;
  }

  public async commitImport(params: CommitImportParams): Promise<ImportCommitResult> {
    const res = (await this.env.backend.call("aihub.commitImport", params)) as unknown as ImportCommitResult;
    if (res.snapshot) {
      this.applySnapshot(res.snapshot);
    }
    const parts = [`新增 ${res.importedCount}`, `更新 ${res.updatedCount}`];
    if (res.importedGroups > 0) parts.push(`分组 ${res.importedGroups}`);
    showMoteToast(`导入完成：${parts.join("，")}${res.refreshTaskId ? "，后台正在同步最新配额" : ""}`);
    return res;
  }

  public async exportData(params: ExportDataParams): Promise<ExportDataResult> {
    const res = (await this.env.backend.call("aihub.exportData", {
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
      await this.env.backend.call("host.writeClipboard", { text: res.content }).catch(() => {});
      showMoteToast(`已复制 ${res.accountCount} 个账号导出内容到剪贴板`);
    }
    return res;
  }

  public async listBackups(): Promise<{ readonly dir: string; readonly entries: readonly AutoBackupEntry[] }> {
    const res = await this.env.backend.call("aihub.listBackups", {});
    return {
      dir: res.dir,
      entries: (res.entries ?? []) as unknown as AutoBackupEntry[],
    };
  }

  public async createBackup(format?: "vault" | "encrypted", passphrase?: string): Promise<AutoBackupEntry | null> {
    try {
      const entry = (await this.env.backend.call("aihub.createBackup", {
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
  }

  public async deleteBackup(fileName: string): Promise<boolean> {
    try {
      await this.env.backend.call("aihub.deleteBackup", { fileName });
      showMoteToast("已删除备份文件");
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "删除备份失败");
      return false;
    }
  }

  public async cleanupBackups(): Promise<number> {
    try {
      const res = await this.env.backend.call("aihub.cleanupBackups", {});
      showMoteToast(res.removed > 0 ? `已清理 ${res.removed} 份过期备份` : "当前无需清理的过期备份");
      return res.removed;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "清理备份失败");
      return 0;
    }
  }

  public async openBackupDir(): Promise<void> {
    try {
      await this.env.backend.call("aihub.openBackupDir", {});
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "无法打开备份目录");
    }
  }

  public async listRecycled(platform: AIPlatformScope = "all"): Promise<readonly RecycledAccountView[]> {
    const res = await this.env.backend.call("aihub.listRecycled", { platform });
    return (res.entries ?? []) as unknown as RecycledAccountView[];
  }

  public async restoreRecycled(recycleId: string): Promise<boolean> {
    try {
      const snap = (await this.env.backend.call("aihub.restoreRecycled", { recycleId })) as unknown as AIHubSnapshot;
      this.applySnapshot(snap);
      showMoteToast("已从回收站恢复该账号");
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "恢复账号失败");
      return false;
    }
  }

  public async exportRecycled(recycleIds?: string[], passphrase?: string): Promise<boolean> {
    try {
      const res = await this.env.backend.call("aihub.exportRecycled", { recycleIds, passphrase });
      await this.env.backend.call("host.writeClipboard", { text: res.content });
      showMoteToast(res.encrypted ? "已复制回收站加密备份至剪贴板" : "已复制回收站零凭据脱敏清单至剪贴板");
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "导出回收站账号失败");
      return false;
    }
  }

  public async purgeRecycled(recycleIds: string[]): Promise<boolean> {
    try {
      const snap = (await this.env.backend.call("aihub.purgeRecycled", { recycleIds })) as unknown as AIHubSnapshot;
      this.applySnapshot(snap);
      showMoteToast("已永久销毁所选回收站记录");
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "永久删除失败");
      return false;
    }
  }

  public async emptyRecycleBin(platform: AIPlatformScope = "all"): Promise<boolean> {
    try {
      const snap = (await this.env.backend.call("aihub.emptyRecycleBin", { platform })) as unknown as AIHubSnapshot;
      this.applySnapshot(snap);
      showMoteToast("已清空回收站");
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "清空回收站失败");
      return false;
    }
  }

  public async listSwitchHistory(platform: AIPlatformScope = "all"): Promise<readonly SwitchHistoryEntry[]> {
    const res = await this.env.backend.call("aihub.listSwitchHistory", { platform });
    return (res.entries ?? []) as unknown as SwitchHistoryEntry[];
  }

  public async rollbackSwitch(snapshotId: string): Promise<boolean> {
    try {
      const snap = (await this.env.backend.call("aihub.rollbackSwitch", { snapshotId })) as unknown as AIHubSnapshot;
      this.applySnapshot(snap);
      showMoteToast("已原子回滚至切号前本机状态");
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "回滚快照失败");
      return false;
    }
  }

  public async listCheckinLogs(platform: "workbuddy" | "trae" | "qoder" = "workbuddy"): Promise<readonly WorkBuddyCheckinLogRecord[]> {
    const res =
      platform === "workbuddy"
        ? await this.env.backend.call("aihub.workbuddyCheckinLogs", {})
        : await this.env.backend.call("aihub.platformCheckinLogs", { platform });
    return (res.logs ?? []) as unknown as WorkBuddyCheckinLogRecord[];
  }

  public async clearCheckinLogs(platform: "workbuddy" | "trae" | "qoder" = "workbuddy"): Promise<boolean> {
    try {
      if (platform === "workbuddy") {
        await this.env.backend.call("aihub.clearWorkbuddyCheckinLogs", {});
      } else {
        await this.env.backend.call("aihub.clearPlatformCheckinLogs", { platform });
      }
      showMoteToast("已清空历史签到日志");
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "清空签到日志失败");
      return false;
    }
  }

  public async upsertTag(platform: AIPlatformId, name: string, id = ""): Promise<string | null> {
    const clean = name.trim().replace(/^#+/, "").trim();
    if (!clean) return null;
    const prevTag = id ? this.state.snapshot?.tags?.find((t) => t.id === id) : undefined;
    try {
      const res = await this.env.backend.call("aihub.upsertTag", { platform, id, name: clean });
      const savedTag = res.tag as { readonly name?: string } | undefined;
      const savedName = savedTag?.name?.trim() || clean;
      if (prevTag && prevTag.name !== savedName) {
        const affected = this.state.renameTagInFilters(prevTag.platform, prevTag.name, savedName);
        if (affected.length > 0) this.persistScopes?.(affected);
      }
      if (res.snapshot) {
        this.applySnapshot(res.snapshot as unknown as AIHubSnapshot);
      }
      showMoteToast(id ? `标签已重命名为 #${savedName}` : `已新建标签 #${savedName}`);
      return savedName;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存标签失败");
      return null;
    }
  }

  public async deleteTag(id: string): Promise<void> {
    try {
      const snap = (await this.env.backend.call("aihub.deleteTag", { id })) as unknown as AIHubSnapshot;
      this.applySnapshot(snap);
      showMoteToast("已删除标签并同步从所有账号移除");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "删除标签失败");
    }
  }
}
