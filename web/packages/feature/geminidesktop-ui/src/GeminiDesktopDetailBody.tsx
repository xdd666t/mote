import React from "react";
import { MoteBadge, MoteProgressBar } from "@mote/core-design-system";
import {
  formatShortDateTime,
  maskIdentity,
  quotaTone,
  type PlatformDetailRenderContext,
} from "@mote/ai-sdk";
import { formatGeminiPlanBadge, type GeminiDesktopPayload, type GeminiDesktopQuota, type GeminiUsageWindow } from "./types";

const WindowDetailCard: React.FC<{
  readonly label: string;
  readonly win: GeminiUsageWindow;
}> = ({ label, win }) => {
  const pct = Math.max(0, Math.min(100, Math.round(win.remainingPct)));
  return (
    <div
      className="flex flex-col gap-1.5 rounded-[9px] p-2.5"
      style={{ backgroundColor: "var(--mote-surface-subtle)" }}
    >
      <div className="flex items-center justify-between gap-2">
        <span className="font-medium">{win.title || label}</span>
        <MoteBadge tone={quotaTone(pct)}>剩余 {pct}%</MoteBadge>
      </div>
      <MoteProgressBar percent={pct} tone={quotaTone(pct)} height={4} />
      <div className="flex flex-wrap items-center justify-between gap-2 font-mono text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
        <span>已用 {win.pctUsed.toFixed(1)}%</span>
        {win.remaining != null && win.cap != null ? (
          <span>
            {win.remaining} / {win.cap}
          </span>
        ) : null}
        {win.refreshesAtMs ? <span>重置：{formatShortDateTime(win.refreshesAtMs)}</span> : null}
      </div>
      {win.tooltip ? (
        <div className="text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
          {win.tooltip}
        </div>
      ) : null}
    </div>
  );
};

export const GeminiDesktopDetailBody: React.FC<{
  readonly ctx: PlatformDetailRenderContext<GeminiDesktopPayload, GeminiDesktopQuota>;
}> = ({ ctx }) => {
  const { account, privacyMode } = ctx;
  const p = account.payload ?? {};
  const q = account.quota;

  return (
    <div className="flex flex-col gap-3 text-xs">
      <div
        className="grid grid-cols-2 gap-2 rounded-[10px] p-3"
        style={{ backgroundColor: "var(--mote-surface-subtle)" }}
      >
        <div>
          <div className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
            Google 账号
          </div>
          <div className="mt-0.5 truncate font-mono">
            {maskIdentity(p.email || p.profileName || account.identity, privacyMode)}
          </div>
        </div>
        <div>
          <div className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
            订阅等级
          </div>
          <div className="mt-0.5 font-semibold">{formatGeminiPlanBadge(account.projection?.planLabel, q?.userTier, p.planType)}</div>
        </div>
        <div>
          <div className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
            macOS 槽位别名
          </div>
          <div className="mt-0.5 font-mono">{p.alias || "切号时自动分配"}</div>
        </div>
        <div>
          <div className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
            Workspace / 域
          </div>
          <div className="mt-0.5 truncate font-mono">
            {q?.isWorkspace || p.isWorkspace ? p.hostedDomain || "Workspace" : "个人账号"}
          </div>
        </div>
      </div>

      {q?.fiveHour ? <WindowDetailCard label="5 小时滑动窗口" win={q.fiveHour} /> : null}
      {q?.weekly ? <WindowDetailCard label="每周额度窗口" win={q.weekly} /> : null}

      {q?.overageCredits ? (
        <div
          className="flex flex-col gap-1 rounded-[9px] p-2.5"
          style={{ backgroundColor: "var(--mote-surface-subtle)" }}
        >
          <div className="flex items-center justify-between">
            <span className="font-medium">{q.overageCredits.title || "Overage AI Credits"}</span>
            <span className="font-mono font-semibold">{q.overageCredits.creditsRemaining}</span>
          </div>
          {q.overageCredits.description ? (
            <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              {q.overageCredits.description}
            </div>
          ) : null}
          {q.overageCredits.expiresAtMs ? (
            <div className="font-mono text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
              到期：{formatShortDateTime(q.overageCredits.expiresAtMs)}
            </div>
          ) : null}
        </div>
      ) : null}
    </div>
  );
};
