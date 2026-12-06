import React from "react";
import { CheckCircle2, Loader2, X, XCircle } from "lucide-react";
import { MoteProgressBar } from "@mote/core-design-system";
import type { ProgressEvent } from "@mote/ai-sdk";

export const ProgressBanner: React.FC<{
  readonly progress: ProgressEvent | null;
  readonly onDismiss?: () => void;
}> = ({ progress, onDismiss }) => {
  if (!progress) return null;
  const pct = progress.total > 0 ? Math.min(100, Math.round((progress.done / progress.total) * 100)) : 0;
  const isDone = progress.status === "completed";
  const isFail = progress.status === "failed";

  return (
    <div
      data-testid="ai-progress-banner"
      className="flex flex-col gap-1.5 rounded-[12px] px-3.5 py-2.5 text-xs"
      style={{
        backgroundColor: "var(--mote-surface)",
        border: "1px solid var(--mote-border)",
      }}
    >
      <div className="flex items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          {isFail ? (
            <XCircle size={14} style={{ color: "var(--mote-danger)" }} />
          ) : isDone ? (
            <CheckCircle2 size={14} style={{ color: "var(--mote-success)" }} />
          ) : (
            <Loader2 size={14} className="animate-spin" style={{ color: "var(--mote-accent)" }} />
          )}
          <span className="truncate font-medium" style={{ color: "var(--mote-text-primary)" }}>
            {progress.message || progress.label || `正在处理 (${progress.done}/${progress.total})`}
          </span>
        </div>
        <div className="flex shrink-0 items-center gap-2">
          <span className="font-mono text-[11px] tabular-nums" style={{ color: "var(--mote-text-secondary)" }}>
            {progress.done}/{progress.total}
            {progress.failed > 0 ? ` · 失败 ${progress.failed}` : ""}
          </span>
          {onDismiss && (
            <button
              type="button"
              onClick={onDismiss}
              aria-label="关闭进度条"
              className="rounded p-0.5 cursor-pointer hover:opacity-80"
              style={{ color: "var(--mote-text-tertiary)" }}
            >
              <X size={13} />
            </button>
          )}
        </div>
      </div>
      <MoteProgressBar percent={pct} />
    </div>
  );
};
