import React from "react";
import { CheckCircle2, FolderOpen, Loader2, Trash2, XCircle } from "lucide-react";
import type { JobRecord } from "@mote/domain";
import { MoteBadge, MoteButton, MoteDrawer, MoteProgressBar } from "@mote/core-design-system";

export const JobQueueDrawer: React.FC<{
  readonly open: boolean;
  readonly jobs: readonly JobRecord[];
  readonly onClose: () => void;
  readonly onCancel: (jobId: string) => void;
  readonly onClearCompleted: () => void;
  readonly onOpenPath: (path: string) => void;
}> = ({ open, jobs, onClose, onCancel, onClearCompleted, onOpenPath }) => {
  const hasFinished = jobs.some((j) => j.status !== "queued" && j.status !== "running");

  return (
    <MoteDrawer
      open={open}
      onClose={onClose}
      title="后台任务队列"
      badge={<MoteBadge tone="neutral">{jobs.length}</MoteBadge>}
      width="420px"
      testId="job-queue-drawer"
      headerActions={
        hasFinished ? (
          <MoteButton size="sm" variant="ghost" icon={<Trash2 size={13} />} onClick={onClearCompleted}>
            清空已完成
          </MoteButton>
        ) : undefined
      }
    >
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
    </MoteDrawer>
  );
};
