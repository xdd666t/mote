import React, { useCallback, useEffect, useRef, useState } from "react";
import {
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Clock,
  Edit3,
  File as FileIcon,
  Folder,
  FolderOpen,
  Lock,
  RefreshCw,
  Shield,
  ShieldAlert,
  ShieldCheck,
  Skull,
  Trash2,
  Unlock,
  X,
} from "lucide-react";
import { useAppEnvironment, useTraceBool } from "@mote/app-desktop-ipc";
import {
  MoteBadge,
  MoteButton,
  MoteConfirmDialog,
  MoteIconButton,
  MoteInput,
  showMoteToast,
} from "@mote/core-design-system";
import { extractBaseName, formatFileSize } from "../formatters";
import { SysToolsTraceKeys } from "../generated/traceKeys";
import type { LockingProcessInfo, UnlockerActionResult, UnlockerScanResult } from "../types";

export interface FileUnlockerCoreProps {
  readonly targetPath: string;
  readonly onTargetPathChange: (next: string) => void;
  readonly compact?: boolean;
  readonly autoScanOnMount?: boolean;
}

export const FileUnlockerCore: React.FC<FileUnlockerCoreProps> = ({
  targetPath,
  onTargetPathChange,
  compact = false,
  autoScanOnMount = true,
}) => {
  const env = useAppEnvironment();
  const [draftPath, setDraftPath] = useState(targetPath);
  const [scan, setScan] = useState<UnlockerScanResult | null>(null);
  const [scanning, setScanning] = useState(false);
  const [busyAction, setBusyAction] = useState<string | null>(null);
  const [showDetails, setShowDetails] = useTraceBool(SysToolsTraceKeys.systoolsUnlockerShowDetails);
  const [moreOpen, setMoreOpen] = useState(false);
  const [dragActive, setDragActive] = useState(false);
  const [renameOpen, setRenameOpen] = useState(false);
  const [renameDraft, setRenameDraft] = useState("");
  const [confirmPermanent, setConfirmPermanent] = useState(false);
  const [confirmKillProc, setConfirmKillProc] = useState<LockingProcessInfo | null>(null);
  const [lastActionResult, setLastActionResult] = useState<UnlockerActionResult | null>(null);

  const moreRef = useRef<HTMLDivElement | null>(null);
  const scanSeqRef = useRef(0);
  const lastScannedInputRef = useRef("");
  const [scannedInput, setScannedInput] = useState("");

  useEffect(() => {
    setDraftPath(targetPath);
  }, [targetPath]);

  const runScan = useCallback(
    async (pathToScan: string) => {
      const clean = pathToScan.trim();
      if (!clean) {
        lastScannedInputRef.current = "";
        setScannedInput("");
        setScan(null);
        return;
      }
      lastScannedInputRef.current = clean;
      const seq = ++scanSeqRef.current;
      setScanning(true);
      try {
        const res = (await env.backend.call("systools.unlockerScan", {
          targetPath: clean,
        })) as unknown as UnlockerScanResult;
        if (seq === scanSeqRef.current) {
          setScan(res);
          setScannedInput(clean);
        }
      } catch (err) {
        if (seq === scanSeqRef.current) {
          showMoteToast(err instanceof Error ? err.message : "扫描文件占用失败");
        }
      } finally {
        if (seq === scanSeqRef.current) {
          setScanning(false);
        }
      }
    },
    [env],
  );

  useEffect(() => {
    const clean = targetPath.trim();
    if (autoScanOnMount && clean && clean !== lastScannedInputRef.current) {
      void runScan(clean);
    }
  }, [autoScanOnMount, targetPath, runScan]);

  useEffect(() => {
    if (!moreOpen) return;
    const onDown = (e: MouseEvent) => {
      if (moreRef.current && !moreRef.current.contains(e.target as Node)) {
        setMoreOpen(false);
      }
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setMoreOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [moreOpen]);

  const applyTargetAndScan = useCallback(
    (nextPath: string) => {
      const clean = nextPath.trim();
      setDraftPath(clean);
      setLastActionResult(null);
      setRenameOpen(false);
      onTargetPathChange(clean);
      if (clean) {
        void runScan(clean);
      } else {
        setScan(null);
      }
    },
    [onTargetPathChange, runScan],
  );

  const pickFile = async () => {
    try {
      const res = await env.backend.call("host.pickFile", { title: "选择需要解除占用或删除的文件" });
      if (res.path) applyTargetAndScan(res.path);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "选择文件失败");
    }
  };

  const pickFolder = async () => {
    try {
      const res = await env.backend.call("host.pickDirectory", { title: "选择需要解除占用或删除的文件夹" });
      if (res.path) applyTargetAndScan(res.path);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "选择文件夹失败");
    }
  };

  const runAction = async (
    label: string,
    payload: Record<string, unknown>,
    elevated = false,
  ) => {
    setBusyAction(label);
    setMoreOpen(false);
    try {
      const method = elevated ? "systools.unlockerElevatedAction" : "systools.unlockerAction";
      const res = (await env.backend.call(method, payload)) as unknown as UnlockerActionResult;
      setLastActionResult(res);
      showMoteToast(res.message || (res.success ? "操作完成" : "操作未完全成功"));
      if (res.newPath) {
        applyTargetAndScan(res.newPath);
      } else if (draftPath.trim()) {
        await runScan(draftPath);
      }
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "执行操作失败");
    } finally {
      setBusyAction(null);
    }
  };

  const handleDrop = (e: React.DragEvent<HTMLDivElement>) => {
    e.preventDefault();
    setDragActive(false);
    const f = e.dataTransfer.files?.[0] as (File & { path?: string }) | undefined;
    if (f?.path) {
      applyTargetAndScan(f.path);
      return;
    }
    const text = e.dataTransfer.getData("text/plain")?.trim();
    if (text) {
      applyTargetAndScan(text.replace(/^"|"$/g, ""));
    }
  };

  const processes = scan?.processes ?? [];
  const trimmedDraft = draftPath.trim();
  const hasTarget = Boolean(trimmedDraft);
  const isDraftSynced = Boolean(scan) && Boolean(scannedInput) && trimmedDraft === scannedInput;
  const draftDirty = hasTarget && !scanning && !isDraftSynced;
  const actionTargetPath = isDraftSynced && scan?.targetPath ? scan.targetPath : trimmedDraft;
  const canDelete = isDraftSynced && Boolean(scan?.exists);
  const hasLocks = isDraftSynced && processes.length > 0;
  const needElevatedPrompt =
    isDraftSynced && !scan?.isElevated && (Boolean(scan?.hasProtectedLocks) || Boolean(lastActionResult?.needsAdminForResidual));

  return (
    <div
      className={`flex min-h-0 flex-1 flex-col gap-3 ${compact ? "p-3.5" : "p-0"}`}
      onDragOver={(e) => {
        e.preventDefault();
        if (!dragActive) setDragActive(true);
      }}
      onDragLeave={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget as Node | null)) {
          setDragActive(false);
        }
      }}
      onDrop={handleDrop}
    >
      {/* 目标路径输入与选择条 */}
      <div
        className="flex flex-col gap-2.5 rounded-[12px] p-3 transition-all"
        style={{
          backgroundColor: "var(--mote-surface)",
          border: dragActive ? "1.5px dashed var(--mote-accent)" : "1px solid var(--mote-border)",
        }}
      >
        <div className="flex items-center gap-2">
          <div
            className="flex h-9 w-9 shrink-0 items-center justify-center rounded-[9px]"
            style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-accent)" }}
          >
            {scan?.isDir ? <Folder size={16} /> : <FileIcon size={16} />}
          </div>

          <MoteInput
            value={draftPath}
            onChange={(e) => setDraftPath(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") applyTargetAndScan(draftPath);
            }}
            placeholder="拖入文件 / 文件夹，或粘贴本机路径后按 Enter 扫描..."
            className="h-9 flex-1 font-mono text-xs"
          />

          <MoteButton size="sm" variant="secondary" className="h-9 shrink-0" onClick={() => void pickFile()}>
            选文件
          </MoteButton>
          <MoteButton size="sm" variant="secondary" className="h-9 shrink-0" onClick={() => void pickFolder()}>
            选文件夹
          </MoteButton>
          <MoteIconButton
            title="重新扫描占用"
            disabled={!hasTarget || scanning}
            onClick={() => applyTargetAndScan(draftPath)}
            className="h-9 w-9 shrink-0"
          >
            <RefreshCw size={14} className={scanning ? "animate-spin" : ""} />
          </MoteIconButton>
        </div>

        {/* 核心操作栏（LockHunter 现代进化版：解除占用 / 移至回收站 / 更多操作） */}
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <MoteButton
              size="sm"
              variant="primary"
              className="h-8"
              icon={<Unlock size={13} />}
              disabled={!hasTarget || !hasLocks || busyAction !== null}
              onClick={() =>
                void runAction("unlock", {
                  targetPath: actionTargetPath,
                  action: "unlock",
                  terminateIfLocked: false,
                })
              }
            >
              {busyAction === "unlock" ? "解除中..." : "解除占用"}
            </MoteButton>

            <MoteButton
              size="sm"
              variant="danger"
              className="h-8"
              icon={<Trash2 size={13} />}
              disabled={!canDelete || busyAction !== null}
              onClick={() =>
                void runAction("delete-trash", {
                  targetPath: actionTargetPath,
                  action: "delete",
                  deleteMode: "trash",
                  terminateIfLocked: false,
                })
              }
            >
              {busyAction === "delete-trash" ? "删除中..." : "移至回收站"}
            </MoteButton>

            <div className="relative" ref={moreRef}>
              <MoteButton
                size="sm"
                variant="secondary"
                className="h-8"
                disabled={!hasTarget || busyAction !== null}
                onClick={() => setMoreOpen((v) => !v)}
              >
                <span>更多操作</span>
                <ChevronDown size={13} />
              </MoteButton>

              {moreOpen && (
                <div
                  className="absolute left-0 top-9 z-40 flex w-[236px] flex-col rounded-[11px] p-1.5 shadow-xl"
                  style={{
                    backgroundColor: "var(--mote-surface)",
                    border: "1px solid var(--mote-border)",
                  }}
                >
                  <button
                    type="button"
                    disabled={!canDelete}
                    onClick={() => {
                      setMoreOpen(false);
                      setConfirmPermanent(true);
                    }}
                    className="flex h-8 items-center gap-2 rounded-[8px] px-2.5 text-left text-xs font-medium cursor-pointer transition-colors hover:bg-[var(--mote-danger-soft)] disabled:opacity-40"
                    style={{ color: "var(--mote-danger)" }}
                  >
                    <Skull size={13} />
                    <span>彻底粉碎删除（绕过回收站）</span>
                  </button>
                  <button
                    type="button"
                    disabled={!canDelete}
                    onClick={() => {
                      setMoreOpen(false);
                      setRenameDraft(extractBaseName(draftPath));
                      setRenameOpen(true);
                    }}
                    className="flex h-8 items-center gap-2 rounded-[8px] px-2.5 text-left text-xs font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)] disabled:opacity-40"
                  >
                    <Edit3 size={13} />
                    <span>解除占用并重命名</span>
                  </button>
                  <button
                    type="button"
                    disabled={!canDelete}
                    onClick={() =>
                      void runAction("delete-reboot", {
                        targetPath: actionTargetPath,
                        action: "delete",
                        deleteMode: "reboot",
                      })
                    }
                    className="flex h-8 items-center gap-2 rounded-[8px] px-2.5 text-left text-xs font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)] disabled:opacity-40"
                  >
                    <Clock size={13} />
                    <span>登记为下次重启时删除</span>
                  </button>
                  <div className="my-1 h-px" style={{ backgroundColor: "var(--mote-border)" }} />
                  <button
                    type="button"
                    onClick={() => {
                      setMoreOpen(false);
                      void env.backend.call("systools.revealInExplorer", { targetPath: draftPath.trim() }).catch(() => {});
                    }}
                    className="flex h-8 items-center gap-2 rounded-[8px] px-2.5 text-left text-xs font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
                  >
                    <FolderOpen size={13} />
                    <span>在资源管理器中定位</span>
                  </button>
                </div>
              )}
            </div>
          </div>

          <div className="flex items-center gap-2 text-[11px]">
            {draftDirty && (
              <MoteBadge tone="warning">路径已变更 · 按 Enter 重新扫描</MoteBadge>
            )}
            {isDraftSynced && scan && (
              <>
                <MoteBadge tone={scan.isElevated ? "success" : "neutral"}>
                  {scan.isElevated ? "管理员增强态" : "普通用户模式"}
                </MoteBadge>
                {scan.exists && (
                  <span className="font-mono tabular-nums" style={{ color: "var(--mote-text-tertiary)" }}>
                    {scan.isDir ? "文件夹" : formatFileSize(scan.sizeBytes)}
                    {scan.isReadOnly ? " · 只读" : ""}
                    {` · ${scan.scanDurationMs}ms`}
                  </span>
                )}
              </>
            )}
          </div>
        </div>

        {/* 就地重命名行（条件 0px 显隐） */}
        {renameOpen && (
          <div
            className="flex items-center gap-2 rounded-[9px] p-2"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          >
            <MoteInput
              value={renameDraft}
              onChange={(e) => setRenameDraft(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter" && renameDraft.trim()) {
                  void runAction("rename", {
                    targetPath: draftPath.trim(),
                    action: "rename",
                    newName: renameDraft.trim(),
                  });
                }
              }}
              placeholder="输入新文件或文件夹名称..."
              className="h-8 flex-1 font-mono text-xs"
            />
            <MoteButton
              size="sm"
              variant="primary"
              className="h-8"
              disabled={!renameDraft.trim() || busyAction !== null}
              onClick={() =>
                void runAction("rename", {
                  targetPath: draftPath.trim(),
                  action: "rename",
                  newName: renameDraft.trim(),
                })
              }
            >
              确认重命名
            </MoteButton>
            <MoteIconButton size="sm" onClick={() => setRenameOpen(false)} title="取消">
              <X size={13} />
            </MoteIconButton>
          </div>
        )}
      </div>

      {/* 受高权限保护时的温和按需提权提示条（绝不强弹 UAC） */}
      {needElevatedPrompt && (
        <div
          className="flex flex-wrap items-center justify-between gap-2.5 rounded-[11px] px-3.5 py-2.5 text-xs"
          style={{
            backgroundColor: "rgba(217, 119, 6, 0.09)",
            border: "1px solid rgba(217, 119, 6, 0.28)",
          }}
        >
          <div className="flex min-w-0 items-center gap-2">
            <ShieldAlert size={15} className="shrink-0 text-amber-500" />
            <span style={{ color: "var(--mote-text-primary)" }}>
              部分锁定进程权限高于当前账户；普通权限占用已最大限度处理。若本机具备管理员权限，可按需单次提权处理：
            </span>
          </div>
          <div className="flex shrink-0 items-center gap-1.5">
            <MoteButton
              size="sm"
              variant="secondary"
              className="h-7"
              icon={<Shield size={12} />}
              disabled={busyAction !== null}
              onClick={() =>
                void runAction(
                  "elevated-unlock",
                  { targetPath: draftPath.trim(), action: "unlock", terminateIfLocked: false },
                  true,
                )
              }
            >
              按需提权解锁
            </MoteButton>
            {canDelete && (
              <MoteButton
                size="sm"
                variant="danger"
                className="h-7"
                disabled={busyAction !== null}
                onClick={() =>
                  void runAction(
                    "elevated-delete",
                    { targetPath: draftPath.trim(), action: "delete", deleteMode: "trash", terminateIfLocked: false },
                    true,
                  )
                }
              >
                提权移入回收站
              </MoteButton>
            )}
          </div>
        </div>
      )}

      {/* 占用进程列表 / 零占用状态主画布 */}
      <div
        className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-[12px]"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      >
        <div
          className="flex items-center justify-between px-3.5 py-2 text-xs"
          style={{ backgroundColor: "var(--mote-surface-subtle)", borderBottom: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-center gap-2 font-semibold">
            <Lock size={12} style={{ color: hasLocks ? "var(--mote-danger)" : "var(--mote-text-tertiary)" }} />
            <span>占用进程列表</span>
            <MoteBadge tone={hasLocks ? "danger" : "neutral"}>{processes.length}</MoteBadge>
          </div>

          {hasLocks && (
            <button
              type="button"
              onClick={() => setShowDetails((v) => !v)}
              className="inline-flex items-center gap-1 text-[11px] font-medium cursor-pointer transition-colors hover:opacity-80"
              style={{ color: "var(--mote-text-secondary)" }}
            >
              {showDetails ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
              <span>{showDetails ? "收起句柄详情" : "显示句柄与路径详情"}</span>
            </button>
          )}
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto p-3">
          {!hasTarget && (
            <div className="flex h-full min-h-[160px] flex-col items-center justify-center gap-2.5 text-center">
              <div
                className="flex h-11 w-11 items-center justify-center rounded-[12px]"
                style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
              >
                <Unlock size={20} />
              </div>
              <div className="text-xs font-semibold">拖入或选择无法删除的文件 / 文件夹</div>
              <div className="max-w-[360px] text-[11.5px] leading-5" style={{ color: "var(--mote-text-tertiary)" }}>
                普通用户权限即可扫描并温和释放本用户进程的文件句柄与终端工作目录占用，无需强制杀死整个应用。
              </div>
            </div>
          )}

          {draftDirty && (
            <div className="flex h-full min-h-[160px] flex-col items-center justify-center gap-2 text-center">
              <div className="text-xs font-semibold">路径已修改，尚未扫描</div>
              <div className="text-[11.5px]" style={{ color: "var(--mote-text-tertiary)" }}>
                请按 Enter 或点击右侧刷新按钮重新扫描目标占用，确认后再执行解锁或删除操作。
              </div>
              <MoteButton size="sm" variant="primary" onClick={() => applyTargetAndScan(draftPath)}>
                立即扫描当前路径
              </MoteButton>
            </div>
          )}

          {hasTarget && scanning && !isDraftSynced && (
            <div className="flex h-full min-h-[160px] items-center justify-center gap-2 text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
              <RefreshCw size={14} className="animate-spin" />
              <span>正在通过 Restart Manager 与 NT 句柄双引擎扫描占用进程...</span>
            </div>
          )}

          {isDraftSynced && scan && !scan.exists && (
            <div className="flex h-full min-h-[160px] flex-col items-center justify-center gap-2 text-center">
              <CheckCircle2 size={28} style={{ color: "var(--mote-success)" }} />
              <div className="text-xs font-semibold">目标文件或文件夹已不存在</div>
              <div className="text-[11.5px]" style={{ color: "var(--mote-text-tertiary)" }}>
                {scan.notice || "该目标可能已成功删除或移入回收站。"}
              </div>
            </div>
          )}

          {isDraftSynced && scan && scan.exists && !hasLocks && (
            <div className="flex h-full min-h-[160px] flex-col items-center justify-center gap-2.5 text-center">
              <div
                className="flex h-12 w-12 items-center justify-center rounded-full"
                style={{ backgroundColor: "rgba(16, 185, 129, 0.12)", color: "#10B981" }}
              >
                <ShieldCheck size={24} />
              </div>
              <div className="text-[13px] font-semibold">未发现任何进程占用此目标</div>
              <div className="max-w-[380px] text-[11.5px] leading-5" style={{ color: "var(--mote-text-tertiary)" }}>
                可直接点击上方「移至回收站」、重命名或彻底粉碎删除。
                {scan.isReadOnly ? "（检测到只读属性，执行删除时会自动清除只读标记）" : ""}
              </div>
            </div>
          )}

          {isDraftSynced && scan && hasLocks && (
            <div className="flex flex-col gap-2">
              {processes.map((proc) => (
                <div
                  key={proc.pid}
                  className="flex flex-col gap-2 rounded-[10px] p-3 transition-colors"
                  style={{
                    backgroundColor: "var(--mote-surface-subtle)",
                    border: "1px solid var(--mote-border)",
                  }}
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex min-w-0 items-center gap-2.5">
                      <div
                        className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[8px] font-mono text-[11px] font-bold"
                        style={{
                          backgroundColor: proc.isCriticalSystem
                            ? "var(--mote-surface)"
                            : "var(--mote-accent-soft)",
                          color: proc.isCriticalSystem ? "var(--mote-text-tertiary)" : "var(--mote-accent)",
                        }}
                      >
                        {(proc.name || "P").slice(0, 2).toUpperCase()}
                      </div>
                      <div className="flex min-w-0 flex-col">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span className="truncate text-xs font-semibold">{proc.name}</span>
                          <span
                            className="rounded px-1.5 py-0.5 font-mono text-[10px] tabular-nums"
                            style={{ backgroundColor: "var(--mote-surface)", color: "var(--mote-text-secondary)" }}
                          >
                            PID {proc.pid}
                          </span>
                          {proc.handleCount > 0 && (
                            <MoteBadge tone="accent">{proc.handleCount} 个句柄</MoteBadge>
                          )}
                          {proc.isCriticalSystem ? (
                            <MoteBadge tone="neutral">系统核心保护</MoteBadge>
                          ) : proc.requiresAdmin ? (
                            <MoteBadge tone="warning">需管理员权限</MoteBadge>
                          ) : (
                            <MoteBadge tone="success">可直接解锁</MoteBadge>
                          )}
                        </div>
                        {proc.displayName && proc.displayName !== proc.name && (
                          <span className="truncate text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                            {proc.displayName}
                          </span>
                        )}
                      </div>
                    </div>

                    <div className="flex shrink-0 items-center gap-1.5">
                      {!proc.isCriticalSystem && proc.handleCount > 0 && proc.canUnlockWithoutAdmin && (
                        <MoteButton
                          size="sm"
                          variant="soft"
                          className="h-7"
                          disabled={busyAction !== null}
                          onClick={() =>
                            void runAction(`unlock-${proc.pid}`, {
                              targetPath: draftPath.trim(),
                              action: "unlock",
                              pids: [proc.pid],
                            })
                          }
                        >
                          释放句柄
                        </MoteButton>
                      )}
                      {!proc.isCriticalSystem && (
                        <MoteButton
                          size="sm"
                          variant="danger"
                          className="h-7"
                          disabled={busyAction !== null}
                          onClick={() => setConfirmKillProc(proc)}
                        >
                          结束进程
                        </MoteButton>
                      )}
                      {proc.exePath && (
                        <MoteIconButton
                          size="sm"
                          title="定位程序所在目录"
                          onClick={() =>
                            void env.backend.call("systools.revealInExplorer", { targetPath: proc.exePath! }).catch(() => {})
                          }
                        >
                          <FolderOpen size={12} />
                        </MoteIconButton>
                      )}
                    </div>
                  </div>

                  {showDetails && (
                    <div
                      className="flex flex-col gap-1 rounded-[8px] px-2.5 py-2 font-mono text-[10.5px]"
                      style={{ backgroundColor: "var(--mote-surface)", color: "var(--mote-text-secondary)" }}
                    >
                      {proc.exePath && <div className="truncate">程序：{proc.exePath}</div>}
                      {(proc.handles ?? []).slice(0, 6).map((h) => (
                        <div key={`${proc.pid}-${h.handleValue}`} className="truncate">
                          句柄 0x{h.handleValue.toString(16).toUpperCase()} · {h.objectPath}
                        </div>
                      ))}
                      {(proc.handles ?? []).length > 6 && (
                        <div style={{ color: "var(--mote-text-tertiary)" }}>
                          ... 其余 {(proc.handles ?? []).length - 6} 个占用句柄
                        </div>
                      )}
                    </div>
                  )}
                </div>
              ))}
            </div>
          )}
        </div>
      </div>

      <MoteConfirmDialog
        open={confirmPermanent}
        danger
        title="确认彻底粉碎删除？"
        description={`将先解除占用并直接永久删除「${extractBaseName(draftPath) || draftPath}」，绕过系统回收站且不可恢复。`}
        confirmLabel="彻底删除"
        onCancel={() => setConfirmPermanent(false)}
        onConfirm={() => {
          setConfirmPermanent(false);
          void runAction("delete-permanent", {
            targetPath: actionTargetPath,
            action: "delete",
            deleteMode: "permanent",
            terminateIfLocked: false,
          });
        }}
      />

      <MoteConfirmDialog
        open={confirmKillProc !== null}
        danger
        title="确认强制结束占用进程？"
        description={
          confirmKillProc
            ? confirmKillProc.isExplorer
              ? `进程 explorer.exe (PID ${confirmKillProc.pid}) 是 Windows 桌面与资源管理器，终止会导致桌面短暂重启。建议优先使用「释放句柄」。仍要结束吗？`
              : `强制终止「${confirmKillProc.name}」(PID ${confirmKillProc.pid})，该程序未保存的工作可能会丢失。`
            : ""
        }
        confirmLabel="确认结束"
        onCancel={() => setConfirmKillProc(null)}
        onConfirm={() => {
          const target = confirmKillProc;
          setConfirmKillProc(null);
          if (!target) return;
          void runAction(
            `kill-${target.pid}`,
            {
              targetPath: draftPath.trim(),
              action: "terminate",
              pids: [target.pid],
            },
            target.requiresAdmin,
          );
        }}
      />

    </div>
  );
};
