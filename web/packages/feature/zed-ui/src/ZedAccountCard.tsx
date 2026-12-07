import React from "react";
import { AlertTriangle, Clock } from "lucide-react";
import { MoteBadge, MoteProgressBar } from "@mote/core-design-system";
import {
  formatRemainingDuration,
  maskIdentity,
  planBadgeTone,
  quotaTone,
  type PlatformCardRenderContext,
} from "@mote/ai-sdk";
import { AccountCardFooter, AccountCardHeader, SortableCardShell } from "@mote/ai-workbench";
import type { ZedPayload, ZedQuota } from "./types";

function formatCents(cents?: number): string {
  return `$${((cents ?? 0) / 100).toFixed(2)}`;
}

export const ZedAccountCard: React.FC<{
  readonly ctx: PlatformCardRenderContext<ZedPayload, ZedQuota>;
}> = ({ ctx }) => {
  const { account } = ctx;
  const p = account.payload ?? {};
  const q = account.quota;
  const nowMs = ctx.nowMs ?? Date.now();
  const rawIdentity = p.githubLogin || account.identity || account.id;
  const displayTitle = maskIdentity(rawIdentity, ctx.privacyMode);
  const planBadge = (account.projection?.planLabel || q?.plan || p.planRaw || "FREE").toUpperCase();
  const subtitle = [
    p.displayName && p.displayName !== rawIdentity ? maskIdentity(p.displayName, ctx.privacyMode) : undefined,
    p.hasOverdueInvoices ? "存在逾期账单" : undefined,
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
      testId={`zed-card-${account.id}`}
    >
      <AccountCardHeader
        platform="zed"
        title={displayTitle}
        subtitle={subtitle || "Zed IDE"}
        copyLabel="复制 Zed 账号"
        selected={ctx.isSelected}
        errorReason={alertMessage && !hasReauthAction ? alertMessage : undefined}
        errorTestId={`zed-error-icon-${account.id}`}
        groupName={ctx.groupName}
        tags={account.tags}
        onToggleSelect={ctx.onToggleSelect}
        onCopyIdentity={() => ctx.onCopyIdentity?.(rawIdentity)}
        badges={
          <>
            <MoteBadge tone={planBadgeTone(planBadge)}>{planBadge}</MoteBadge>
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
        {q?.hasTokenSpend ? (
          <div className="flex flex-col gap-1">
            <div className="flex items-center justify-between gap-2 text-[11px]">
              <span style={{ color: "var(--mote-text-tertiary)" }}>Token Spend</span>
              <span className="font-mono font-semibold tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
                {formatCents(q.tokenSpendUsedCents)} / {formatCents(q.tokenSpendLimitCents)} ({q.tokenSpendPercent}%)
              </span>
            </div>
            <MoteProgressBar percent={q.tokenSpendPercent} tone={quotaTone(q.tokenSpendPercent)} height={4} />
          </div>
        ) : null}

        {q?.hasEditPredictions ? (
          <div className="flex flex-col gap-1">
            <div className="flex items-center justify-between gap-2 text-[11px]">
              <span style={{ color: "var(--mote-text-tertiary)" }}>Edit Predictions</span>
              <span className="font-mono font-semibold tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
                {q.editPredictionsUnlimited
                  ? `已用 ${q.editPredictionsUsed ?? 0} / 无限`
                  : `${q.editPredictionsUsed ?? 0} / ${q.editPredictionsLimitRaw || "--"} (${q.editPredictionsPercent}%)`}
              </span>
            </div>
            <MoteProgressBar
              percent={q.editPredictionsUnlimited ? 100 : q.editPredictionsPercent}
              tone={q.editPredictionsUnlimited ? "success" : quotaTone(q.editPredictionsPercent)}
              height={4}
            />
          </div>
        ) : null}

        {!q?.hasTokenSpend && !q?.hasEditPredictions ? (
          <div className="flex items-center justify-between gap-2 text-[11px]">
            <span style={{ color: "var(--mote-text-tertiary)" }}>Zed 配额</span>
            <span className="font-mono font-semibold tabular-nums" style={{ color: "var(--mote-text-secondary)" }}>
              {q?.isUnlimited ? "无限制" : q?.hasUsage ? `${q.remainingPercent}%` : "待刷新"}
            </span>
          </div>
        ) : null}

        {q?.billingPeriodEndMs && q.billingPeriodEndMs > nowMs ? (
          <div
            className="flex items-center justify-end gap-1 font-mono text-[10px] tabular-nums"
            style={{ color: "var(--mote-text-tertiary)" }}
          >
            <Clock size={9} />
            {formatRemainingDuration(q.billingPeriodEndMs, nowMs)}后周期结束
          </div>
        ) : null}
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
            className="shrink-0 font-semibold underline cursor-pointer"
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
          ctx.isActive
            ? restartOnSwitch
              ? "当前已是此账号，点击可重写系统凭据并重启 Zed"
              : "当前已是此账号，点击可重写系统凭据"
            : restartOnSwitch
              ? "切到此账号并重启 Zed"
              : "切到此账号"
        }
        switchDisabled={isSwitching}
        onSwitch={ctx.onSwitch}
        onOpenLaunchOptions={() => ctx.onOpenLaunch(rawIdentity)}
        exportTestId={`zed-export-${account.id}`}
        onExport={ctx.onExport ? () => ctx.onExport?.(rawIdentity) : undefined}
        onRefresh={ctx.onRefresh}
        moreButtonTestId={`zed-more-${account.id}`}
        onOpenDetail={() => ctx.onOpenDetail("all")}
        onEdit={ctx.onOpenMeta}
        onDelete={() => ctx.onDelete(rawIdentity)}
      />
    </SortableCardShell>
  );
};
