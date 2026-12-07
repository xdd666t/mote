import React from "react";
import { AlertTriangle, Clock, Sparkles } from "lucide-react";
import { MoteBadge, MoteProgressBar } from "@mote/core-design-system";
import {
  formatRemainingDuration,
  maskIdentity,
  planBadgeTone,
  quotaTone,
  type PlatformCardRenderContext,
} from "@mote/ai-sdk";
import { AccountCardFooter, AccountCardHeader, SortableCardShell } from "@mote/ai-workbench";
import type { GeminiDesktopPayload, GeminiDesktopQuota, GeminiUsageWindow } from "./types";

const WindowBar: React.FC<{
  readonly label: string;
  readonly win: GeminiUsageWindow;
  readonly nowMs: number;
}> = ({ label, win, nowMs }) => {
  const pct = Math.max(0, Math.min(100, Math.round(win.remainingPct)));
  const tone = quotaTone(pct);
  return (
    <div className="flex flex-col gap-1">
      <div className="flex items-center justify-between gap-2 text-[11px]">
        <span style={{ color: "var(--mote-text-tertiary)" }}>{label}</span>
        <div className="flex items-center gap-1.5 font-mono tabular-nums">
          {win.refreshesAtMs && win.refreshesAtMs > nowMs ? (
            <span className="flex items-center gap-0.5 text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
              <Clock size={9} />
              {formatRemainingDuration(win.refreshesAtMs, nowMs)}
            </span>
          ) : null}
          <span className="font-semibold" style={{ color: "var(--mote-text-primary)" }}>
            {pct}%
          </span>
        </div>
      </div>
      <MoteProgressBar percent={pct} tone={tone} height={4} />
    </div>
  );
};

export const GeminiDesktopAccountCard: React.FC<{
  readonly ctx: PlatformCardRenderContext<GeminiDesktopPayload, GeminiDesktopQuota>;
}> = ({ ctx }) => {
  const { account } = ctx;
  const p = account.payload ?? {};
  const q = account.quota;
  const nowMs = ctx.nowMs ?? Date.now();
  const rawIdentity = p.profileName || p.email || account.displayName || account.identity || account.id;
  const displayTitle = maskIdentity(rawIdentity, ctx.privacyMode);
  const planBadge = (account.projection?.planLabel || q?.userTier || p.planType || "FREE").toUpperCase();
  const isWorkspace = Boolean(q?.isWorkspace ?? p.isWorkspace);
  const subtitle = [
    p.email && p.email !== rawIdentity ? maskIdentity(p.email, ctx.privacyMode) : undefined,
    p.alias ? `macOS · ${p.alias}` : undefined,
    account.notes,
  ]
    .filter(Boolean)
    .join(" · ");

  const isRefreshing = Boolean(ctx.busyRefresh || ctx.isBusy);
  const isSwitching = Boolean(ctx.busySwitch);
  const restartOnSwitch = ctx.restartOnSwitch !== false;
  const hasReauthAction = Boolean(account.requiresReauth && ctx.onReauth);
  const alertMessage =
    account.requiresReauth || account.quotaError ? account.quotaError || account.reauthReason : undefined;

  return (
    <SortableCardShell
      id={account.id}
      sortable={Boolean(ctx.sortable)}
      isActive={ctx.isActive}
      selected={ctx.isSelected}
      testId={`geminidesktop-card-${account.id}`}
    >
      <AccountCardHeader
        platform="geminidesktop"
        title={displayTitle}
        subtitle={subtitle || "Gemini Desktop"}
        copyLabel="复制 Gemini Desktop 账号"
        selected={ctx.isSelected}
        errorReason={alertMessage && !hasReauthAction ? alertMessage : undefined}
        errorTestId={`geminidesktop-error-icon-${account.id}`}
        groupName={ctx.groupName}
        tags={account.tags}
        onToggleSelect={ctx.onToggleSelect}
        onCopyIdentity={() => ctx.onCopyIdentity?.(p.email || rawIdentity)}
        badges={
          <>
            <MoteBadge tone={planBadgeTone(planBadge)}>{planBadge}</MoteBadge>
            {isWorkspace && <MoteBadge tone="neutral">Workspace</MoteBadge>}
            {ctx.isActive && (
              <MoteBadge tone="success" dot>
                当前
              </MoteBadge>
            )}
          </>
        }
      />

      <div
        className="flex flex-col gap-2 rounded-[10px] px-3 py-2.5"
        style={{ backgroundColor: "var(--mote-surface-subtle)" }}
      >
        {q?.hasUsage ? (
          <>
            {q.fiveHour ? <WindowBar label="5 小时窗口" win={q.fiveHour} nowMs={nowMs} /> : null}
            {q.weekly ? <WindowBar label="每周额度" win={q.weekly} nowMs={nowMs} /> : null}
            {!q.fiveHour && !q.weekly ? (
              <div className="flex items-center justify-between text-[11px]">
                <span style={{ color: "var(--mote-text-tertiary)" }}>综合剩余</span>
                <span className="font-mono font-semibold">{q.remainingPercent ?? 100}%</span>
              </div>
            ) : null}
            {q.overageCredits ? (
              <div
                className="flex items-center justify-between gap-2 pt-0.5 text-[10px]"
                style={{ color: "var(--mote-text-tertiary)" }}
              >
                <span className="flex items-center gap-1">
                  <Sparkles size={10} />
                  {q.overageCredits.title || "Overage AI Credits"}
                </span>
                <span className="font-mono font-semibold" style={{ color: "var(--mote-text-secondary)" }}>
                  {q.overageCredits.creditsRemaining}
                </span>
              </div>
            ) : null}
          </>
        ) : (
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            待刷新 RobinService 额度（5h / 周限 / AI Credits）
          </div>
        )}
      </div>

      {alertMessage && hasReauthAction && (
        <div
          className="flex items-center justify-between gap-2 rounded-[9px] px-2.5 py-1.5 text-[11px]"
          style={{ backgroundColor: "var(--mote-danger-soft)", color: "var(--mote-danger)" }}
        >
          <span className="flex min-w-0 items-center gap-1.5 truncate">
            <AlertTriangle size={12} className="shrink-0" />
            <span className="truncate">{alertMessage}</span>
          </span>
          <button
            type="button"
            onPointerDown={(e) => e.stopPropagation()}
            onClick={ctx.onReauth}
            className="shrink-0 cursor-pointer font-semibold underline"
          >
            重新授权
          </button>
        </div>
      )}

      <AccountCardFooter
        isActive={ctx.isActive}
        isSwitching={isSwitching}
        isRefreshing={isRefreshing}
        switchTitle={
          restartOnSwitch
            ? "切换 macOS Gemini Desktop 原生容器并重启应用"
            : "写入 macOS Gemini Desktop 原生容器"
        }
        switchDisabled={isSwitching}
        onSwitch={ctx.onSwitch}
        onOpenLaunchOptions={() => ctx.onOpenLaunch(rawIdentity)}
        exportTestId={`geminidesktop-export-${account.id}`}
        onExport={ctx.onExport ? () => ctx.onExport?.(rawIdentity) : undefined}
        onRefresh={ctx.onRefresh}
        moreButtonTestId={`geminidesktop-more-${account.id}`}
        onOpenDetail={() => ctx.onOpenDetail("all")}
        onEdit={ctx.onOpenMeta}
        onDelete={() => ctx.onDelete(rawIdentity)}
      />
    </SortableCardShell>
  );
};
