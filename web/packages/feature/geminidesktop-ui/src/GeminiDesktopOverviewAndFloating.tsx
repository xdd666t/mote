import React from "react";
import { Clock, Loader2 } from "lucide-react";
import { MoteBadge, MoteProgressBar } from "@mote/core-design-system";
import {
  formatRemainingDuration,
  maskIdentity,
  planBadgeTone,
  quotaTone,
  type PlatformOverviewBodyContext,
} from "@mote/ai-sdk";
import { formatGeminiPlanBadge, type GeminiDesktopPayload, type GeminiDesktopQuota } from "./types";

const MiniCell: React.FC<{
  readonly label: string;
  readonly pct: number;
  readonly hint: string;
  readonly compact?: boolean;
}> = ({ label, pct, hint, compact }) => {
  const tone = quotaTone(pct);
  const color =
    tone === "danger"
      ? "var(--mote-danger)"
      : tone === "warning"
        ? "var(--mote-warning)"
        : "var(--mote-text-primary)";
  return (
    <div
      className={compact ? "flex flex-col gap-1 rounded-[7px] px-2 py-1" : "flex flex-col gap-1 rounded-[8px] px-2.5 py-1.5"}
      style={{ backgroundColor: compact ? "var(--mote-surface-subtle)" : "var(--mote-surface)" }}
    >
      <div className={`flex items-center justify-between gap-1 ${compact ? "text-[10px]" : "text-[11px]"}`}>
        <span className="truncate" style={{ color: "var(--mote-text-secondary)" }}>
          {label}
        </span>
        <span className="font-mono font-bold tabular-nums" style={{ color }}>
          {pct}%
        </span>
      </div>
      <MoteProgressBar percent={pct} tone={tone} height={3} />
      <div
        className={`flex items-center gap-0.5 truncate font-mono ${compact ? "text-[9px]" : "text-[10px]"}`}
        style={{ color: "var(--mote-text-tertiary)" }}
      >
        <Clock size={compact ? 8 : 9} className="shrink-0 opacity-75" />
        <span className="truncate">{hint}</span>
      </div>
    </div>
  );
};

export const ActiveGeminiDesktopSummary: React.FC<{
  readonly ctx: PlatformOverviewBodyContext<GeminiDesktopPayload, GeminiDesktopQuota>;
}> = ({ ctx }) => {
  const { account, privacyMode, nowMs } = ctx;
  const p = account.payload ?? {};
  const q = account.quota;
  const plan = formatGeminiPlanBadge(account.projection?.planLabel, q?.userTier, p.planType);

  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center justify-between gap-2">
        <span className="truncate text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
          {maskIdentity(p.profileName || p.email || account.identity, privacyMode)}
        </span>
        <MoteBadge tone={planBadgeTone(plan)}>{plan}</MoteBadge>
      </div>
      {q?.hasUsage ? (
        <div className="grid grid-cols-2 gap-1.5">
          {q.fiveHour ? (
            <MiniCell
              label="5h 窗口"
              pct={q.fiveHour.remainingPct}
              hint={
                q.fiveHour.refreshesAtMs && q.fiveHour.refreshesAtMs > nowMs
                  ? `${formatRemainingDuration(q.fiveHour.refreshesAtMs, nowMs)}后重置`
                  : "正常"
              }
            />
          ) : null}
          {q.weekly ? (
            <MiniCell
              label="周限额度"
              pct={q.weekly.remainingPct}
              hint={
                q.weekly.refreshesAtMs && q.weekly.refreshesAtMs > nowMs
                  ? `${formatRemainingDuration(q.weekly.refreshesAtMs, nowMs)}后重置`
                  : "正常"
              }
            />
          ) : null}
        </div>
      ) : (
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
          尚未拉取 RobinService 配额，点击右上角刷新
        </div>
      )}
    </div>
  );
};

export const FloatingGeminiDesktopBody: React.FC<{
  readonly ctx: PlatformOverviewBodyContext<GeminiDesktopPayload, GeminiDesktopQuota>;
}> = ({ ctx }) => {
  const { account, privacyMode, nowMs, refreshing } = ctx;
  const p = account.payload ?? {};
  const q = account.quota;
  const plan = formatGeminiPlanBadge(account.projection?.planLabel, q?.userTier, p.planType);

  return (
    <>
      <div className="flex items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-1.5">
          <span className="truncate text-xs font-semibold">
            {maskIdentity(p.profileName || p.email || account.identity, privacyMode)}
          </span>
          {refreshing && (
            <Loader2 size={12} className="shrink-0 animate-spin" style={{ color: "var(--mote-accent)" }} />
          )}
        </div>
        <MoteBadge tone={planBadgeTone(plan)}>{plan}</MoteBadge>
      </div>
      {q?.hasUsage && q.fiveHour ? (
        <MiniCell
          label="5h 窗口"
          pct={q.fiveHour.remainingPct}
          hint={
            q.fiveHour.refreshesAtMs && q.fiveHour.refreshesAtMs > nowMs
              ? `${formatRemainingDuration(q.fiveHour.refreshesAtMs, nowMs)}后重置`
              : "正常"
          }
          compact
        />
      ) : (
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
          待刷新配额
        </div>
      )}
    </>
  );
};
