import React from "react";
import { CheckCircle2, Loader2, X } from "lucide-react";
import type { AIHubProgressEvent } from "./types";
import { MoteProgressBar } from "@mote/core-design-system";

const KindLabel: Record<AIHubProgressEvent["kind"], string> = {
  import_refresh: "导入后后台配额同步",
  refresh_all: "批量配额刷新",
  batch_checkin: "WorkBuddy 批量签到",
  switch_account: "安全切号与客户端重启",
  install_agy_cli: "安装官方 agy CLI",
};

export const ProgressBanner: React.FC<{
  readonly progress: AIHubProgressEvent | null;
  readonly onDismiss: () => void;
}> = ({ progress, onDismiss }) => {
  if (!progress || progress.kind === "install_agy_cli") return null;
  const pct = progress.total > 0 ? Math.min(100, Math.round((progress.completed / progress.total) * 100)) : 0;
  const done = progress.status === "completed" || progress.status === "failed";

  return (
    <div
      data-testid="aihub-progress-banner"
      role="status"
      aria-live="polite"
      className="mote-animate-panel pointer-events-auto flex w-[296px] max-w-[calc(100vw-32px)] flex-col gap-1.5 rounded-[12px] px-3 py-2.5 backdrop-blur-md"
      style={{
        backgroundColor: "var(--mote-surface)",
        border: "1px solid var(--mote-border-strong)",
        boxShadow: "var(--mote-shadow-float)",
      }}
    >
      <div className="flex items-center justify-between gap-2 text-xs">
        <div className="flex min-w-0 items-center gap-1.5">
          {done ? (
            <CheckCircle2 size={13} style={{ color: "var(--mote-success)" }} className="shrink-0" />
          ) : (
            <Loader2 size={13} className="shrink-0 animate-spin" style={{ color: "var(--mote-accent)" }} />
          )}
          <span className="truncate font-semibold" style={{ color: "var(--mote-text-primary)" }}>
            {KindLabel[progress.kind] ?? "后台任务"}
          </span>
          <span className="shrink-0 font-mono text-[11px] tabular-nums" style={{ color: "var(--mote-text-secondary)" }}>
            {progress.completed}/{progress.total}
          </span>
        </div>
        <div className="flex shrink-0 items-center gap-1.5 font-mono text-[11px] tabular-nums">
          <span style={{ color: "var(--mote-success)" }}>{progress.succeeded}</span>
          {progress.failed > 0 && <span style={{ color: "var(--mote-danger)" }}>/{progress.failed}失败</span>}
          <button
            type="button"
            aria-label="关闭进度提示"
            onClick={onDismiss}
            className="rounded p-0.5 cursor-pointer hover:bg-[var(--mote-surface-subtle)]"
            style={{ color: "var(--mote-text-tertiary)" }}
          >
            <X size={12} />
          </button>
        </div>
      </div>
      {progress.currentLabel && !done && (
        <div className="truncate text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
          {progress.currentLabel}
        </div>
      )}
      <MoteProgressBar percent={pct} tone={progress.failed > 0 && done ? "warning" : "accent"} height={3} />
    </div>
  );
};
