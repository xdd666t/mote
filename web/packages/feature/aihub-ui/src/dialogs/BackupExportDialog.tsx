import React, { useEffect, useState } from "react";
import {
  AlertTriangle,
  Archive,
  Copy,
  Download,
  FolderOpen,
  Lock,
  RotateCcw,
  ShieldCheck,
  Sparkles,
  Trash2,
} from "lucide-react";
import type {
  AIPlatformScope,
  AutoBackupEntry,
  AutoBackupSettings,
  ExportDataResult,
  ImportCommitResult,
  ImportPreviewResult,
} from "../types";
import {
  MoteBadge,
  MoteButton,
  MoteDialogFrame,
  MoteIconButton,
  MoteInput,
  MoteSegmentedTabs,
  MoteSwitch,
} from "@mote/core-design-system";
import type { BackupDialogOptions, ExportMode } from "../AIHubState";
import type { CommitImportParams, ExportDataParams, PreviewImportParams } from "../AIHubTransferActions";
import type { SettingsUpdatePatch } from "../AIHubViewModel";
import { formatShortDateTime } from "../platformMeta";

export interface BackupExportDialogProps {
  readonly open: boolean;
  readonly options: BackupDialogOptions;
  readonly autoBackupSettings: AutoBackupSettings;
  readonly onClose: () => void;
  readonly onExportData: (params: ExportDataParams) => Promise<ExportDataResult>;
  readonly onPickSavePath: (title: string, defaultName: string, extensions: string[]) => Promise<string | null>;
  readonly onSaveSettings: (patch: SettingsUpdatePatch) => Promise<void>;
  readonly onListBackups: () => Promise<{ readonly dir: string; readonly entries: readonly AutoBackupEntry[] }>;
  readonly onCreateBackup: (format?: "vault" | "encrypted", passphrase?: string) => Promise<AutoBackupEntry | null>;
  readonly onDeleteBackup: (fileName: string) => Promise<boolean>;
  readonly onCleanupBackups: () => Promise<number>;
  readonly onOpenBackupDir: () => Promise<void>;
  readonly onPreviewImport: (params: PreviewImportParams) => Promise<ImportPreviewResult>;
  readonly onCommitImport: (params: CommitImportParams) => Promise<ImportCommitResult>;
}

interface ExportTrackMeta {
  readonly id: ExportMode;
  readonly title: string;
  readonly desc: string;
  readonly singleDesc: string;
  readonly badge: string;
  readonly tone: "accent" | "success" | "neutral";
}

const ExportTracks: readonly ExportTrackMeta[] = [
  {
    id: "cockpit_json",
    title: "cockpit-tools 兼容 JSON",
    desc: "兼容 jlcodes99/cockpit-tools 直接导入（单平台导出标准数组，全平台导出 data-transfer 迁移包）。",
    singleDesc: "兼容 jlcodes99/cockpit-tools 直接导入，仅含该账号登录凭据与基础标识（自动剥离个人分组、标签与备注）。",
    badge: "互通",
    tone: "accent",
  },
  {
    id: "mote_json",
    title: "Mote 最优结构 JSON",
    desc: "mote.aihub.portable.v1：剔除冗余原始报文，完整保留分组、标签、排序、结构化配额与凭据，Mote 100% 无损导入。",
    singleDesc: "mote.aihub.portable.v1：剔除冗余报文及个人分组、标签、备注与排序，仅保留凭据与结构化配额，方便分享给朋友无损导入。",
    badge: "Mote 原生",
    tone: "accent",
  },
  {
    id: "encrypted",
    title: "Mote 加密压缩备份",
    desc: "内置 Mote 最优结构 + gzip-9 压缩 + PBKDF2-SHA256 / AES-256-GCM 加密，体积小且零明文泄露。",
    singleDesc: "内置精简 Mote 结构（不含个人分组/标签/备注）+ gzip-9 压缩与 AES-256-GCM 主密码加密，适合安全传给朋友。",
    badge: "加密推荐",
    tone: "success",
  },
  {
    id: "sanitized",
    title: "零凭据脱敏清单",
    desc: "仅导出邮箱、套餐与配额统计，不含任何 Token 或 API Key，适合排障或对账分享。",
    singleDesc: "仅导出邮箱、套餐与配额统计（不含凭据、分组、标签与备注），适合对账或状态核对。",
    badge: "无凭据",
    tone: "neutral",
  },
];

const PlatformDisplayLabel: Readonly<Record<AIPlatformScope, string>> = {
  all: "全部七平台",
  codex: "Codex",
  antigravity: "Antigravity",
  workbuddy: "WorkBuddy",
  trae: "Trae",
  qoder: "Qoder",
  kiro: "Kiro",
  cursor: "Cursor",
};

function normalizeBackupFormat(fmt: string | undefined): "vault" | "encrypted" {
  return fmt === "encrypted" ? "encrypted" : "vault";
}

export const BackupExportDialog: React.FC<BackupExportDialogProps> = ({
  open,
  options,
  autoBackupSettings,
  onClose,
  onExportData,
  onPickSavePath,
  onSaveSettings,
  onListBackups,
  onCreateBackup,
  onDeleteBackup,
  onCleanupBackups,
  onOpenBackupDir,
  onPreviewImport,
  onCommitImport,
}) => {
  const [tab, setTab] = useState<"export" | "backups">(options.initialTab ?? "export");
  const [mode, setMode] = useState<ExportMode>(options.initialMode ?? "encrypted");
  const [platform, setPlatform] = useState<AIPlatformScope>(options.platform ?? "all");
  const [passphrase, setPassphrase] = useState("");
  const [passConfirm, setPassConfirm] = useState("");
  const [backupPassphrase, setBackupPassphrase] = useState("");
  const [busy, setBusy] = useState(false);
  const [errorText, setErrorText] = useState("");

  const [backupDir, setBackupDir] = useState("");
  const [backups, setBackups] = useState<readonly AutoBackupEntry[]>([]);
  const [abEnabled, setAbEnabled] = useState(autoBackupSettings.enabled);
  const [abInterval, setAbInterval] = useState(autoBackupSettings.intervalHours);
  const [abRetDays, setAbRetDays] = useState(autoBackupSettings.retentionDays);
  const [abMaxCount, setAbMaxCount] = useState(autoBackupSettings.maxCount);
  const [abFormat, setAbFormat] = useState<"vault" | "encrypted">(normalizeBackupFormat(autoBackupSettings.format));
  const [restoreConfirm, setRestoreConfirm] = useState<AutoBackupEntry | null>(null);

  const loadBackups = async () => {
    try {
      const res = await onListBackups();
      setBackupDir(res.dir);
      setBackups(res.entries);
    } catch {
      // ignore
    }
  };

  useEffect(() => {
    if (!open) return;
    setTab(options.initialTab ?? "export");
    setMode(options.initialMode ?? "encrypted");
    setPlatform(options.platform ?? "all");
    setPassphrase("");
    setPassConfirm("");
    setBackupPassphrase("");
    setErrorText("");
    setRestoreConfirm(null);
    setAbEnabled(autoBackupSettings.enabled);
    setAbInterval(autoBackupSettings.intervalHours);
    setAbRetDays(autoBackupSettings.retentionDays);
    setAbMaxCount(autoBackupSettings.maxCount);
    setAbFormat(normalizeBackupFormat(autoBackupSettings.format));
    void loadBackups();
  }, [open, options, autoBackupSettings]);

  const scopedIds = options.accountIds && options.accountIds.length > 0 ? options.accountIds : undefined;
  const isSingleAccount = Boolean(options.singleAccountLabel && scopedIds?.length === 1);
  const isPlaintextSecretMode = mode === "cockpit_json" || mode === "mote_json";

  const validateExport = (): string | null => {
    if (mode === "encrypted") {
      if (passphrase.trim().length < 4) return "请设置至少 4 位主密码用于 AES-256-GCM 加密";
      if (passphrase !== passConfirm) return "两次输入的主密码不一致";
    }
    return null;
  };

  const handleExport = async (toFile: boolean) => {
    const err = validateExport();
    if (err) {
      setErrorText(err);
      return;
    }
    setErrorText("");
    setBusy(true);
    try {
      let savePath: string | undefined;
      if (toFile) {
        const stamp = new Date().toISOString().replace(/[:T]/g, "-").slice(0, 19);
        const defName =
          mode === "cockpit_json"
            ? `cockpit_${platform}_${stamp}.json`
            : mode === "mote_json"
              ? `mote_aihub_${platform}_${stamp}.json`
              : mode === "encrypted"
                ? `mote_aihub_encrypted_${stamp}.json`
                : `mote_aihub_sanitized_${stamp}.json`;
        const picked = await onPickSavePath("选择导出保存位置", defName, ["json"]);
        if (!picked) {
          setBusy(false);
          return;
        }
        savePath = picked;
      }
      await onExportData({
        mode,
        platform,
        accountIds: scopedIds,
        passphrase: mode === "encrypted" ? passphrase : undefined,
        savePath,
        stripPersonalMeta: isSingleAccount,
      });
    } catch (e) {
      setErrorText(e instanceof Error ? e.message : "导出失败");
    } finally {
      setBusy(false);
    }
  };

  const handleCreateManagedBackup = async () => {
    if (abFormat === "encrypted" && backupPassphrase.trim().length < 4) {
      setErrorText("主密码加密备份需输入至少 4 位主密码（或切换为本机密钥库加密）");
      return;
    }
    setErrorText("");
    setBusy(true);
    try {
      await onCreateBackup(abFormat, abFormat === "encrypted" ? backupPassphrase.trim() : undefined);
      await loadBackups();
    } finally {
      setBusy(false);
    }
  };

  const handleRestoreEntry = async (entry: AutoBackupEntry) => {
    setBusy(true);
    try {
      const prev = await onPreviewImport({ filePaths: [entry.filePath] });
      if (prev.needsPassphrase) {
        setErrorText("该备份为加密格式，请通过「导入备份文件」向导输入主密码还原");
        return;
      }
      await onCommitImport({ previewId: prev.previewId, importGroups: true, refreshAfter: true });
      setRestoreConfirm(null);
      onClose();
    } catch (e) {
      setErrorText(e instanceof Error ? e.message : "还原备份失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title={isSingleAccount ? "导出账号" : "备份管理与账号导出"}
      subtitle={
        isSingleAccount
          ? "单账号分享导出：已自动剥离个人分组、标签、备注与排序，方便直接分享给朋友使用"
          : "支持 cockpit-tools 互通导出、Mote 最优结构、gzip 加密导出与本机密钥库托管备份"
      }
      size="lg"
      fixedHeight={isSingleAccount ? undefined : "590px"}
    >
      <div className="flex flex-col gap-3.5">
        {!isSingleAccount && (
          <MoteSegmentedTabs
            variant="subtle"
            value={tab}
            onChange={setTab}
            items={[
              { id: "export", label: "账号导出", icon: <ShieldCheck size={13} />, testId: "backup-tab-export" },
              { id: "backups", label: `加密托管备份 (${backups.length})`, icon: <Archive size={13} />, testId: "backup-tab-list" },
            ]}
          />
        )}

        {errorText && (
          <div
            className="flex items-center gap-1.5 rounded-[9px] px-3 py-2 text-xs"
            style={{ backgroundColor: "var(--mote-danger-soft)", color: "var(--mote-danger)" }}
          >
            <AlertTriangle size={13} className="shrink-0" />
            <span>{errorText}</span>
          </div>
        )}

        {(isSingleAccount || tab === "export") && (
          <div className="flex flex-col gap-3">
            <div className="flex items-center justify-between gap-2 text-xs">
              <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>导出范围</span>
              {isSingleAccount ? (
                <MoteBadge tone="accent">
                  {options.singleAccountLabel} · {PlatformDisplayLabel[platform]}
                </MoteBadge>
              ) : scopedIds ? (
                <MoteBadge tone="accent">已锁定勾选的 {scopedIds.length} 个账号</MoteBadge>
              ) : (
                <select
                  value={platform}
                  onChange={(e) => setPlatform(e.target.value as AIPlatformScope)}
                  className="h-7 rounded-[8px] px-2.5 text-xs outline-none cursor-pointer"
                  style={{
                    backgroundColor: "var(--mote-surface-subtle)",
                    color: "var(--mote-text-primary)",
                    border: "1px solid var(--mote-border)",
                  }}
                >
                  <option value="all">全部平台（7 大 AI 平台）</option>
                  <option value="codex">仅 Codex</option>
                  <option value="antigravity">仅 Antigravity</option>
                  <option value="workbuddy">仅 WorkBuddy</option>
                  <option value="trae">仅 Trae</option>
                  <option value="qoder">仅 Qoder</option>
                  <option value="kiro">仅 Kiro</option>
                  <option value="cursor">仅 Cursor</option>
                </select>
              )}
            </div>

            <div className="grid grid-cols-2 gap-2">
              {ExportTracks.map((tr) => {
                const selected = mode === tr.id;
                return (
                  <button
                    key={tr.id}
                    type="button"
                    data-testid={`export-mode-${tr.id}`}
                    onClick={() => {
                      setMode(tr.id);
                      setErrorText("");
                    }}
                    className="mote-focus-ring flex flex-col gap-1 rounded-[11px] p-3 text-left cursor-pointer transition-colors"
                    style={{
                      backgroundColor: selected ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                      border: selected ? "1.5px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                    }}
                  >
                    <div className="flex items-center justify-between gap-1.5">
                      <span className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                        {tr.title}
                      </span>
                      <MoteBadge tone={tr.tone}>{tr.badge}</MoteBadge>
                    </div>
                    <p className="text-[11px] leading-4" style={{ color: "var(--mote-text-secondary)" }}>
                      {isSingleAccount ? tr.singleDesc : tr.desc}
                    </p>
                  </button>
                );
              })}
            </div>

            {isPlaintextSecretMode && (
              <div
                className="flex items-center gap-2 rounded-[10px] px-3 py-2 text-[11px]"
                style={{
                  backgroundColor: "var(--mote-warning-soft)",
                  color: "var(--mote-warning)",
                  border: "1px solid var(--mote-warning)",
                }}
              >
                <AlertTriangle size={13} className="shrink-0" />
                <span>
                  此格式包含明文登录凭据（Token / Key），仅用于受信任设备或 cockpit-tools 导入，请妥善保管、切勿公开分享。
                </span>
              </div>
            )}

            {mode === "encrypted" && (
              <div className="grid grid-cols-2 gap-2.5 rounded-[11px] p-3" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
                <div>
                  <label className="mb-1 flex items-center gap-1 text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                    <Lock size={11} />
                    主密码 *
                  </label>
                  <MoteInput type="password" value={passphrase} onChange={(e) => setPassphrase(e.target.value)} placeholder="至少 4 位加密口令" />
                </div>
                <div>
                  <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>确认主密码 *</label>
                  <MoteInput type="password" value={passConfirm} onChange={(e) => setPassConfirm(e.target.value)} placeholder="再次输入主密码" />
                </div>
              </div>
            )}

            <div className="flex flex-wrap items-center gap-2 pt-1">
              <MoteButton
                variant="primary"
                data-testid="export-save-file-btn"
                disabled={busy}
                icon={<Download size={13} />}
                onClick={() => void handleExport(true)}
              >
                导出保存到文件
              </MoteButton>
              <MoteButton
                variant="secondary"
                data-testid="export-copy-btn"
                disabled={busy}
                icon={<Copy size={13} />}
                onClick={() => void handleExport(false)}
              >
                复制到剪贴板
              </MoteButton>
            </div>
          </div>
        )}

        {!isSingleAccount && tab === "backups" && (
          <div className="flex flex-col gap-3">
            {/* 自动备份策略 */}
            <div className="flex flex-col gap-2.5 rounded-[11px] p-3" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
              <div className="flex items-center justify-between gap-2">
                <div>
                  <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>后台定时自动备份</div>
                  <div className="truncate font-mono text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    目录：{backupDir || "backups/aihub"}
                  </div>
                </div>
                <MoteSwitch checked={abEnabled} onChange={setAbEnabled} ariaLabel="开启定时自动备份" />
              </div>

              <div className="grid grid-cols-4 gap-2 text-[11px]">
                <label className="flex flex-col gap-1" style={{ color: "var(--mote-text-secondary)" }}>
                  周期 (小时)
                  <MoteInput type="number" value={String(abInterval)} onChange={(e) => setAbInterval(Math.max(1, Number(e.target.value) || 24))} />
                </label>
                <label className="flex flex-col gap-1" style={{ color: "var(--mote-text-secondary)" }}>
                  保留天数
                  <MoteInput type="number" value={String(abRetDays)} onChange={(e) => setAbRetDays(Math.max(1, Number(e.target.value) || 15))} />
                </label>
                <label className="flex flex-col gap-1" style={{ color: "var(--mote-text-secondary)" }}>
                  最多保留份数
                  <MoteInput type="number" value={String(abMaxCount)} onChange={(e) => setAbMaxCount(Math.max(1, Number(e.target.value) || 20))} />
                </label>
                <label className="flex flex-col gap-1" style={{ color: "var(--mote-text-secondary)" }}>
                  加密方式
                  <select
                    value={abFormat}
                    onChange={(e) => setAbFormat(normalizeBackupFormat(e.target.value))}
                    className="h-8 rounded-[8px] px-2 text-xs outline-none"
                    style={{ backgroundColor: "var(--mote-surface)", color: "var(--mote-text-primary)", border: "1px solid var(--mote-border)" }}
                  >
                    <option value="vault">本机密钥库</option>
                    <option value="encrypted">主密码加密</option>
                  </select>
                </label>
              </div>

              {abFormat === "encrypted" && (
                <div>
                  <label className="mb-1 flex items-center gap-1 text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                    <Lock size={11} />
                    手动加密备份主密码（定时自动备份默认使用本机密钥库加密）
                  </label>
                  <MoteInput
                    type="password"
                    value={backupPassphrase}
                    onChange={(e) => setBackupPassphrase(e.target.value)}
                    placeholder="至少 4 位加密口令"
                  />
                </div>
              )}

              <div className="flex flex-wrap items-center justify-between gap-2 pt-0.5">
                <div className="flex flex-wrap items-center gap-1.5">
                  <MoteButton
                    size="sm"
                    variant="primary"
                    disabled={busy}
                    icon={<Archive size={12} />}
                    onClick={() => void handleCreateManagedBackup()}
                  >
                    立即加密备份
                  </MoteButton>
                  <MoteButton size="sm" variant="secondary" icon={<Sparkles size={12} />} onClick={() => void onCleanupBackups().then(() => loadBackups())}>
                    清理过期
                  </MoteButton>
                  <MoteButton size="sm" variant="ghost" icon={<FolderOpen size={12} />} onClick={() => void onOpenBackupDir()}>
                    打开目录
                  </MoteButton>
                </div>
                <MoteButton
                  size="sm"
                  variant="soft"
                  onClick={() =>
                    void onSaveSettings({
                      autoBackup: {
                        enabled: abEnabled,
                        intervalHours: abInterval,
                        retentionDays: abRetDays,
                        maxCount: abMaxCount,
                        format: abFormat,
                      },
                    })
                  }
                >
                  保存策略
                </MoteButton>
              </div>
            </div>

            {/* 历史备份列表 */}
            <div className="flex max-h-[210px] flex-col gap-1.5 overflow-y-auto pr-1">
              {backups.length === 0 ? (
                <div className="py-8 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
                  尚无本地托管备份，点击「立即加密备份」生成首份 AES-256-GCM 密文快照。
                </div>
              ) : (
                backups.map((b) => (
                  <div
                    key={b.fileName}
                    className="flex items-center justify-between gap-2 rounded-[10px] px-3 py-2 text-xs"
                    style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
                  >
                    <div className="min-w-0">
                      <div className="flex items-center gap-1.5">
                        <span className="truncate font-mono text-[11px] font-medium" style={{ color: "var(--mote-text-primary)" }}>
                          {b.fileName}
                        </span>
                        <MoteBadge tone={b.trigger === "auto" ? "accent" : "neutral"}>{b.trigger === "auto" ? "自动" : "手动"}</MoteBadge>
                        <MoteBadge tone={b.format === "vault" || b.format === "encrypted" ? "success" : "warning"}>
                          {b.format === "vault" ? "本机加密" : b.format === "encrypted" ? "口令加密" : "旧版文件"}
                        </MoteBadge>
                      </div>
                      <div className="mt-0.5 font-mono text-[10px] tabular-nums" style={{ color: "var(--mote-text-tertiary)" }}>
                        {formatShortDateTime(b.createdAt)} · {b.accountCount} 账号 · {(b.sizeBytes / 1024).toFixed(1)} KB
                      </div>
                    </div>
                    <div className="flex shrink-0 items-center gap-1">
                      {restoreConfirm?.fileName === b.fileName ? (
                        <>
                          <MoteButton size="sm" variant="primary" disabled={busy} onClick={() => void handleRestoreEntry(b)}>
                            确认还原
                          </MoteButton>
                          <MoteButton size="sm" variant="ghost" onClick={() => setRestoreConfirm(null)}>
                            取消
                          </MoteButton>
                        </>
                      ) : (
                        <>
                          <MoteButton size="sm" variant="secondary" icon={<RotateCcw size={11} />} onClick={() => setRestoreConfirm(b)}>
                            还原
                          </MoteButton>
                          <MoteIconButton
                            size="sm"
                            variant="danger"
                            title="删除备份"
                            aria-label="删除备份"
                            onClick={() => void onDeleteBackup(b.fileName).then(() => loadBackups())}
                          >
                            <Trash2 size={12} />
                          </MoteIconButton>
                        </>
                      )}
                    </div>
                  </div>
                ))
              )}
            </div>
          </div>
        )}
      </div>
    </MoteDialogFrame>
  );
};
