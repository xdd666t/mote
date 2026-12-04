import React, { useEffect } from "react";
import { createPortal } from "react-dom";
import { CheckCircle2, FolderOpen, Loader2, Trash2, X, XCircle } from "lucide-react";
import type { JobRecord } from "@mote/domain";
import { MoteBadge, MoteButton, MoteProgressBar } from "@mote/core-design-system";

export const JobQueueDrawer: React.FC<{
  readonly open: boolean;
  readonly jobs: readonly JobRecord[];
  readonly onClose: () => void;
  readonly onCancel: (jobId: string) => void;
  readonly onClearCompleted: () => void;
  readonly onOpenPath: (path: string) => void;
}> = ({ open, jobs, onClose, onCancel, onClearCompleted, onOpenPath }) => {
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  if (!open || typeof document === "undefined") return null;

  const hasFinished = jobs.some((j) => j.status !== "queued" && j.status !== "running");

  return createPortal(
    <div
      role="dialog"
      aria-modal="true"
      aria-label="后台任务队列"
      data-testid="job-queue-drawer"
      className="mote-animate-fade fixed inset-0 z-[920] flex justify-end"
      style={{ backgroundColor: "rgba(14, 18, 27, 0.42)" }}
      onMouseDown={onClose}
    >
      <div
        className="mote-animate-drawer flex h-full w-full max-w-[420px] flex-col"
        style={{
          backgroundColor: "var(--mote-surface)",
          borderLeft: "1px solid var(--mote-border)",
          boxShadow: "var(--mote-shadow-float)",
        }}
        onMouseDown={(e) => e.stopPropagation()}
      >
        <div
          className="flex h-12 items-center justify-between px-4 shrink-0"
          style={{ borderBottom: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-center gap-2">
            <span className="text-[14px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              后台任务队列
            </span>
            <MoteBadge tone="neutral">{jobs.length}</MoteBadge>
          </div>
          <div className="flex items-center gap-1.5">
            {hasFinished && (
              <MoteButton size="sm" variant="ghost" icon={<Trash2 size={13} />} onClick={onClearCompleted}>
                清空已完成
              </MoteButton>
            )}
            <button
              type="button"
              aria-label="关闭任务抽屉"
              onClick={onClose}
              className="inline-flex h-8 w-8 items-center justify-center rounded-[8px] cursor-pointer hover:bg-[var(--mote-surface-subtle)]"
              style={{ color: "var(--mote-text-secondary)" }}
            >
              <X size={16} />
            </button>
          </div>
        </div>

        <div className="flex-1 overflow-y-auto p-3">
          {jobs.length === 0 ? (
            <div className="flex h-full flex-col items-center justify-center gap-2 text-center">
              <div className="text-[13px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                当前没有运行或历史任务
              </div>
              <div className="text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
                安装开源引擎或提交批量本地处理后，进度将在此实时流式呈现
              </div>
            </div>
          ) : (
            <div className="flex flex-col gap-2.5">
              {jobs.map((job) => {
                const running = job.status === "queued" || job.status === "running";
                const failed = job.status === "failed" || job.status === "cancelled";
                return (
                  <div
                    key={job.id}
                    className="rounded-[10px] p-3"
                    style={{
                      backgroundColor: "var(--mote-app-bg)",
                      border: "1px solid var(--mote-border)",
                    }}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex min-w-0 items-center gap-2">
                        {running ? (
                          <Loader2 size={14} className="shrink-0 animate-spin" style={{ color: "var(--mote-accent)" }} />
                        ) : job.status === "succeeded" ? (
                          <CheckCircle2 size={14} className="shrink-0" style={{ color: "var(--mote-success)" }} />
                        ) : (
                          <XCircle size={14} className="shrink-0" style={{ color: "var(--mote-danger)" }} />
                        )}
                        <span className="truncate text-[13px] font-medium" style={{ color: "var(--mote-text-primary)" }}>
                          {job.title}
                        </span>
                      </div>
                      {running ? (
                        <MoteButton size="sm" variant="danger" onClick={() => onCancel(job.id)}>
                          取消
                        </MoteButton>
                      ) : job.outputPath ? (
                        <MoteButton
                          size="sm"
                          variant="ghost"
                          icon={<FolderOpen size={13} />}
                          onClick={() => onOpenPath(job.outputPath)}
                        >
                          定位
                        </MoteButton>
                      ) : null}
                    </div>

                    <div className="mt-2">
                      <MoteProgressBar
                        percent={job.progress}
                        tone={job.status === "succeeded" ? "success" : failed ? "danger" : "accent"}
                        height={5}
                      />
                    </div>
                    <div
                      className="mt-1.5 flex items-center justify-between gap-2 text-[11px]"
                      style={{ color: failed ? "var(--mote-danger)" : "var(--mote-text-tertiary)" }}
                    >
                      <span className="truncate">{job.errorMessage || job.detail || job.stage}</span>
                      <span className="shrink-0 font-mono">{job.progress}%</span>
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </div>
    </div>,
    document.body,
  );
};
