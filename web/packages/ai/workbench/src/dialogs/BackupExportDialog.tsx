import React, { useEffect, useState } from "react";
import { Archive, FolderOpen, KeyRound, Plus, ShieldCheck, Trash2, Upload } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import {
  MoteBadge,
  MoteButton,
  MoteDialogFrame,
  MoteInput,
  MoteSwitch,
  showMoteToast,
} from "@mote/core-design-system";
import { formatRelativeTime, type AutoBackupEntry, type ExportResult } from "@mote/ai-sdk";

export interface BackupExportDialogProps {
  readonly open: boolean;
  readonly platform?: string;
  readonly accountIds?: readonly string[];
  readonly onClose: () => void;
}

export const BackupExportDialog: React.FC<BackupExportDialogProps> = ({
  open,
  platform,
  accountIds,
  onClose,
}) => {
  const env = useAppEnvironment();
  const [mode, setMode] = useState<"encrypted" | "sanitized">("encrypted");
  const [passphrase, setPassphrase] = useState("");
  const [stripPersonalMeta, setStripPersonalMeta] = useState(false);
  const [busy, setBusy] = useState(false);
  const [lastExport, setLastExport] = useState<ExportResult | null>(null);
  const [backupDir, setBackupDir] = useState("");
  const [backups, setBackups] = useState<readonly AutoBackupEntry[]>([]);

  const loadBackups = async () => {
    try {
      const res = await env.backend.call("ai.listBackups", {});
      setBackupDir(res.backupDir || "");
      setBackups((res.items as unknown as AutoBackupEntry[]) ?? []);
    } catch {
      // ignore
    }
  };

  useEffect(() => {
    if (!open) return;
    setLastExport(null);
    void loadBackups();
  }, [open]);

  const handleExport = async () => {
    if (mode === "encrypted" && passphrase.trim().length < 4) {
      showMoteToast("加密导出请设置至少 4 位口令");
      return;
    }
    setBusy(true);
    try {
      const res = (await env.backend.call("ai.exportData", {
        mode,
        platform: platform || undefined,
        accountIds: accountIds && accountIds.length > 0 ? [...accountIds] : undefined,
        passphrase: mode === "encrypted" ? passphrase.trim() : undefined,
        stripPersonalMeta,
      })) as unknown as ExportResult;
      setLastExport(res);
      showMoteToast(`已导出 ${res.accountCount} 个账号 (${res.format})`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "导出失败");
    } finally {
      setBusy(false);
    }
  };

  const handleCreateSnapshot = async () => {
    setBusy(true);
    try {
      await env.backend.call("ai.createBackup", { format: "vault" });
      await loadBackups();
      showMoteToast("本地快照备份已创建");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "创建备份失败");
    } finally {
      setBusy(false);
    }
  };

  const handleDeleteBackup = async (fileName: string) => {
    try {
      await env.backend.call("ai.deleteBackup", { fileName });
      await loadBackups();
      showMoteToast("已删除备份文件");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "删除失败");
    }
  };

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title="导出与本地备份"
      subtitle="全新 mote.ai.bundle.v2 跨平台加密包与本地快照备份"
      size="lg"
      testId="ai-backup-export-dialog"
    >
      <div className="flex flex-col gap-4 text-xs">
        <section
          className="flex flex-col gap-3 rounded-[14px] p-4"
          style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-center justify-between gap-2">
            <span className="font-semibold">
              导出范围：{accountIds?.length ? `已选 ${accountIds.length} 个账号` : platform ? `仅当前平台 (${platform})` : "全部 AI 平台"}
            </span>
            <div className="flex gap-1.5">
              <MoteButton
                size="sm"
                variant={mode === "encrypted" ? "primary" : "secondary"}
                icon={<ShieldCheck size={12} />}
                onClick={() => setMode("encrypted")}
              >
                加密完整包
              </MoteButton>
              <MoteButton
                size="sm"
                variant={mode === "sanitized" ? "primary" : "secondary"}
                onClick={() => setMode("sanitized")}
              >
                脱敏清单
              </MoteButton>
            </div>
          </div>

          {mode === "encrypted" && (
            <div className="flex items-center gap-2">
              <KeyRound size={14} style={{ color: "var(--mote-text-tertiary)" }} />
              <div className="flex-1">
                <MoteInput
                  type="password"
                  value={passphrase}
                  onChange={(e) => setPassphrase(e.target.value)}
                  placeholder="设置加密口令（AES-GCM 加密，同时生成离线 HTML 解密器）"
                />
              </div>
            </div>
          )}

          <label className="flex items-center justify-between">
            <span style={{ color: "var(--mote-text-secondary)" }}>去除个人备注与自定义分组标签</span>
            <MoteSwitch checked={stripPersonalMeta} onChange={setStripPersonalMeta} ariaLabel="去除个人备注与自定义分组标签" />
          </label>

          <div className="flex justify-end">
            <MoteButton
              size="sm"
              variant="primary"
              disabled={busy}
              icon={<Upload size={12} />}
              onClick={() => void handleExport()}
            >
              {busy ? "导出中..." : "立即导出"}
            </MoteButton>
          </div>

          {lastExport && (
            <div
              className="flex flex-wrap items-center justify-between gap-2 rounded-[10px] px-3 py-2"
              style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
            >
              <span className="truncate font-mono text-[11px]">
                {lastExport.savedPath || "导出内容已生成"}
              </span>
              {lastExport.savedPath && (
                <MoteButton
                  size="sm"
                  variant="ghost"
                  icon={<FolderOpen size={12} />}
                  onClick={() => void env.backend.call("host.showInFolder", { path: lastExport.savedPath! })}
                >
                  打开目录
                </MoteButton>
              )}
            </div>
          )}
        </section>

        <section
          className="flex flex-col gap-2.5 rounded-[14px] p-4"
          style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <Archive size={14} />
              <span className="font-semibold">本地自动与手动备份 ({backups.length})</span>
            </div>
            <div className="flex items-center gap-1.5">
              {backupDir && (
                <MoteButton
                  size="sm"
                  variant="ghost"
                  icon={<FolderOpen size={12} />}
                  onClick={() => void env.backend.call("host.openPath", { path: backupDir })}
                >
                  备份目录
                </MoteButton>
              )}
              <MoteButton
                size="sm"
                variant="secondary"
                disabled={busy}
                icon={<Plus size={12} />}
                onClick={() => void handleCreateSnapshot()}
              >
                立即备份
              </MoteButton>
            </div>
          </div>

          {backups.length === 0 ? (
            <p style={{ color: "var(--mote-text-tertiary)" }}>暂无本地备份文件。</p>
          ) : (
            <div className="flex max-h-56 flex-col gap-1.5 overflow-y-auto">
              {backups.map((b) => (
                <div
                  key={b.fileName}
                  className="flex items-center justify-between gap-2 rounded-[10px] px-3 py-2"
                  style={{ backgroundColor: "var(--mote-surface)" }}
                >
                  <div className="min-w-0">
                    <div className="truncate font-mono text-[11.5px] font-medium">{b.fileName}</div>
                    <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                      {b.accountCount} 账号 · {(b.sizeBytes / 1024).toFixed(1)} KB · {formatRelativeTime(b.createdAt)}
                    </div>
                  </div>
                  <div className="flex items-center gap-1">
                    <MoteBadge tone="neutral">{b.format}</MoteBadge>
                    <MoteButton
                      size="sm"
                      variant="ghost"
                      icon={<Trash2 size={12} />}
                      onClick={() => void handleDeleteBackup(b.fileName)}
                    />
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>
      </div>
    </MoteDialogFrame>
  );
};
