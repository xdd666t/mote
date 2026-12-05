import React from "react";
import { CheckCircle2, Loader2, X } from "lucide-react";
import type { AIHubProgressEvent } from "@mote/domain";
import { MoteProgressBar } from "@mote/core-design-system";

const KindLabel: Record<AIHubProgressEvent["kind"], string> = {
  import_refresh: "导入后后台配额同步",
  refresh_all: "批量配额刷新",
  batch_checkin: "WorkBuddy 批量签到",
};

export const ProgressBanner: React.FC<{
  readonly progress: AIHubProgressEvent | null;
  readonly onDismiss: () => void;
}> = ({ progress, onDismiss }) => {
  if (!progress) return null;
  const pct = progress.total > 0 ? Math.min(100, Math.round((progress.completed / progress.total) * 100)) : 0;
  const done = progress.status === "completed" || progress.status === "failed";

  return (
    <div
      data-testid="aihub-progress-banner"
      className="flex shrink-0 flex-col gap-1.5 rounded-[12px] px-3.5 py-2.5"
      style={{
        backgroundColor: "var(--mote-surface)",
        border: "1px solid var(--mote-border)",
        boxShadow: "var(--mote-shadow-card)",
      }}
    >
      <div className="flex items-center justify-between gap-2 text-xs">
        <div className="flex min-w-0 items-center gap-2">
          {done ? (
            <CheckCircle2 size={14} style={{ color: "var(--mote-success)" }} className="shrink-0" />
          ) : (
            <Loader2 size={14} className="shrink-0 animate-spin" style={{ color: "var(--mote-accent)" }} />
          )}
          <span className="font-semibold" style={{ color: "var(--mote-text-primary)" }}>
            {KindLabel[progress.kind] ?? "后台任务"}
          </span>
          <span className="font-mono text-[11px] tabular-nums" style={{ color: "var(--mote-text-secondary)" }}>
            {progress.completed} / {progress.total}
          </span>
          {progress.currentLabel && !done && (
            <span className="max-w-[200px] truncate text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              · {progress.currentLabel}
            </span>
          )}
        </div>
        <div className="flex shrink-0 items-center gap-2 font-mono text-[11px] tabular-nums">
          <span style={{ color: "var(--mote-success)" }}>成功 {progress.succeeded}</span>
          {progress.failed > 0 && <span style={{ color: "var(--mote-danger)" }}>失败 {progress.failed}</span>}
          {done && (
            <button
              type="button"
              aria-label="关闭进度条"
              onClick={onDismiss}
              className="rounded p-0.5 cursor-pointer hover:bg-[var(--mote-surface-subtle)]"
              style={{ color: "var(--mote-text-tertiary)" }}
            >
              <X size={13} />
            </button>
          )}
        </div>
      </div>
      <MoteProgressBar percent={pct} tone={progress.failed > 0 && done ? "warning" : "accent"} height={4} />
    </div>
  );
};
