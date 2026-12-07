import React from "react";
import { AlertTriangle, CalendarCheck2, Clock } from "lucide-react";
import { MoteBadge, MoteProgressBar } from "@mote/core-design-system";
import {
  formatRemainingDuration,
  maskIdentity,
  planBadgeTone,
  quotaTone,
  type PlatformCardRenderContext,
} from "@mote/ai-sdk";
import { AccountCardFooter, AccountCardHeader, SortableCardShell } from "@mote/ai-workbench";
import {
  formatCodeBuddyPartitionLabel,
  isCodeBuddyCN,
  type CodeBuddyPayload,
  type CodeBuddyQuota,
} from "./types";

export const CodeBuddyAccountCard: React.FC<{
  readonly ctx: PlatformCardRenderContext<CodeBuddyPayload, CodeBuddyQuota>;
}> = ({ ctx }) => {
  const { account } = ctx;
  const p = account.payload ?? { partition: account.partitionKey || "codebuddy_cn" };
  const q = account.quota;
  const nowMs = ctx.nowMs ?? Date.now();
  const part = p.partition || account.partitionKey || "codebuddy_cn";
  const isCN = isCodeBuddyCN(part);
  const partLabel = formatCodeBuddyPartitionLabel(part);

  const rawIdentity = p.nickname || p.email || account.identity || account.id;
  const displayTitle = maskIdentity(rawIdentity, ctx.privacyMode);
  const planBadge = (account.projection?.planLabel || q?.plan || p.planType || "FREE").toUpperCase();
  const subtitle = [
    p.email && p.email !== rawIdentity ? maskIdentity(p.email, ctx.privacyMode) : undefined,
    p.enterpriseName,
    account.notes,
  ]
    .filter(Boolean)
    .join(" · ");

  const pct = q?.isUnlimited ? 100 : q?.hasUsage ? q.remainingPercent : 0;
  const tone = q?.isUnlimited ? "success" : quotaTone(pct);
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
      testId={`codebuddy-card-${account.id}`}
    >
      <AccountCardHeader
        platform="codebuddy"
        title={displayTitle}
        subtitle={subtitle || (isCN ? "CodeBuddy CN" : "CodeBuddy Global")}
        copyLabel="复制 CodeBuddy 账号"
        selected={ctx.isSelected}
        errorReason={alertMessage && !hasReauthAction ? alertMessage : undefined}
        errorTestId={`codebuddy-error-icon-${account.id}`}
        groupName={ctx.groupName}
        tags={account.tags}
        onToggleSelect={ctx.onToggleSelect}
        onCopyIdentity={() => ctx.onCopyIdentity?.(p.email || rawIdentity)}
        badges={
          <>
            <MoteBadge tone="neutral">{partLabel}</MoteBadge>
            <MoteBadge tone={planBadgeTone(planBadge)}>{planBadge}</MoteBadge>
            {q?.expiring24h && q.expiring24h > 0 ? (
              <MoteBadge tone="warning">24h临期 {Math.round(q.expiring24h)}</MoteBadge>
            ) : null}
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
        <div className="flex items-center justify-between gap-2 text-[11px]">
          <span style={{ color: "var(--mote-text-tertiary)" }}>
            {q?.isEnterprise ? "企业周期积分" : "资源包积分"}
          </span>
          <span className="font-mono font-semibold tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
            {q?.isUnlimited
              ? "无限制"
              : q?.hasUsage
                ? `${Math.round(q.remainingCredits)} / ${Math.round(q.totalCredits)} (${pct}%)`
                : "待刷新"}
          </span>
        </div>
        {q?.hasUsage || q?.isUnlimited ? <MoteProgressBar percent={pct} tone={tone} height={5} /> : null}
        <div className="flex items-center justify-between gap-2 text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
          {isCN ? (
            <span className="flex items-center gap-1">
              <CalendarCheck2 size={10} />
              {p.checkin?.checkedInToday
                ? `今日已签${p.checkin.streakDays ? ` · 连签 ${p.checkin.streakDays} 天` : ""}`
                : "CN 今日未签"}
            </span>
          ) : (
            <span>国际版独立隔离</span>
          )}
          {q?.resetAtMs && q.resetAtMs > nowMs ? (
            <span className="flex items-center gap-1 font-mono tabular-nums">
              <Clock size={9} />
              {formatRemainingDuration(q.resetAtMs, nowMs)}后重置
            </span>
          ) : null}
        </div>
      </div>

      {q && q.dosageNormal === false && q.dosageMessage && !(alertMessage && hasReauthAction) ? (
        <div
          className="flex items-center gap-1.5 rounded-[9px] px-2.5 py-1.5 text-[11px]"
          style={{ backgroundColor: "var(--mote-warning-soft)", color: "var(--mote-warning)" }}
        >
          <AlertTriangle size={12} className="shrink-0" />
          <span className="truncate">{q.dosageMessage}</span>
        </div>
      ) : null}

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
          restartOnSwitch
            ? `切到此 ${partLabel} 账号并重启客户端`
            : `切到此 ${partLabel} 账号`
        }
        switchDisabled={isSwitching}
        onSwitch={ctx.onSwitch}
        onOpenLaunchOptions={() => ctx.onOpenLaunch(rawIdentity)}
        exportTestId={`codebuddy-export-${account.id}`}
        onExport={ctx.onExport ? () => ctx.onExport?.(rawIdentity) : undefined}
        onRefresh={ctx.onRefresh}
        moreButtonTestId={`codebuddy-more-${account.id}`}
        checkin={
          isCN && ctx.onCheckin
            ? {
                checkedInToday: Boolean(p.checkin?.checkedInToday),
                busy: Boolean(ctx.busyCheckin),
                testId: `codebuddy-checkin-${account.id}`,
                onClick: ctx.onCheckin,
              }
            : undefined
        }
        onOpenDetail={() => ctx.onOpenDetail("all")}
        onEdit={ctx.onOpenMeta}
        onDelete={() => ctx.onDelete(rawIdentity)}
      />
    </SortableCardShell>
  );
};
