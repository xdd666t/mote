import React from "react";
import {
  AlertTriangle,
  Ban,
  Clock,
} from "lucide-react";
import type { KiroAccountRecord } from "@mote/aihub-core";
import { MoteBadge, MoteProgressBar } from "@mote/core-design-system";
import {
  formatCredits,
  formatRemainingDuration,
  maskIdentity,
  planBadgeTone,
  quotaTone,
} from "@mote/aihub-core";
import { AccountCardFooter } from "../shared/AccountCardFooter";
import { AccountCardHeader } from "../shared/AccountCardHeader";
import { SortableCardShell } from "../shared/SortableCardShell";
import { PlatformUsageStrip } from "@mote/aihub-usage";
import type { PlatformAccountUsageSummary } from "@mote/aihub-core";

export interface KiroAccountCardProps {
  readonly account: KiroAccountRecord;
  readonly groupName?: string;
  readonly isActive: boolean;
  readonly selected: boolean;
  readonly isRefreshing: boolean;
  readonly isSwitching: boolean;
  readonly privacyMode: boolean;
  readonly restartOnSwitch?: boolean;
  readonly sortable: boolean;
  readonly nowMs: number;
  readonly usageSummary?: PlatformAccountUsageSummary;
  readonly usageCurrency?: string;
  readonly usageFxRate?: number;
  readonly onOpenUsage?: () => void;
  readonly onToggleSelect: () => void;
  readonly onCopyIdentity: () => void;
  readonly onOpenDetail: () => void;
  readonly onSwitch: () => void;
  readonly onOpenLaunchOptions?: () => void;
  readonly onRefresh: () => void;
  readonly onReauth: () => void;
  readonly onExport?: () => void;
  readonly onEdit: () => void;
  readonly onDelete: () => void;
}

export const KiroAccountCard: React.FC<KiroAccountCardProps> = ({
  account,
  groupName,
  isActive,
  selected,
  isRefreshing,
  isSwitching,
  privacyMode,
  restartOnSwitch = true,
  sortable,
  nowMs,
  usageSummary,
  usageCurrency = "USD",
  usageFxRate = 1,
  onOpenUsage,
  onToggleSelect,
  onCopyIdentity,
  onOpenDetail,
  onSwitch,
  onOpenLaunchOptions,
  onRefresh,
  onReauth,
  onExport,
  onEdit,
  onDelete,
}) => {
  const q = account.quota;
  const displayTitle = maskIdentity(account.email || account.userId || account.id, privacyMode);
  const providerLabel = account.loginProvider || (account.authMethod === "IdC" ? "AWS IdC" : "Social");
  const planLabel = (q?.planName || q?.planTier || "FREE").toUpperCase();
  const subtitle = [providerLabel, account.idcRegion, account.notes].filter(Boolean).join(" · ");
  const pct = q?.hasCredits ? q.remainingPercent : 0;
  const tone = account.isBanned ? "danger" : quotaTone(pct);
  const bonusPct =
    q?.hasBonus && q.bonusTotal && q.bonusTotal > 0
      ? Math.max(0, Math.min(100, Math.round(((q.bonusRemaining ?? 0) / q.bonusTotal) * 100)))
      : 0;

  return (
    <SortableCardShell id={account.id} sortable={sortable} isActive={isActive} selected={selected} testId={`kiro-card-${account.id}`}>
      <AccountCardHeader
        platform="kiro"
        title={displayTitle}
        subtitle={subtitle}
        copyLabel="复制账号标识"
        selected={selected}
        groupName={groupName}
        tags={account.tags}
        onToggleSelect={onToggleSelect}
        onCopyIdentity={onCopyIdentity}
        badges={
          <>
            {account.isBanned && <MoteBadge tone="danger">已暂停</MoteBadge>}
            <MoteBadge tone={planBadgeTone(planLabel)}>{planLabel}</MoteBadge>
            {isActive && <MoteBadge tone="success" dot>当前</MoteBadge>}
          </>
        }
      />

      {account.isBanned && (
        <div
          data-testid={`kiro-banned-${account.id}`}
          className="flex items-center gap-1.5 rounded-[9px] px-2.5 py-1.5 text-[11px] font-medium"
          style={{ backgroundColor: "var(--mote-danger-soft)", color: "var(--mote-danger)" }}
        >
          <Ban size={12} className="shrink-0" />
          <span className="truncate">{account.statusReason || "账号已被上游暂停 (TemporarilySuspended)"}</span>
        </div>
      )}

      <div className="flex flex-col gap-2 rounded-[10px] px-3 py-2.5" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
        <div className="flex items-center justify-between gap-2 text-[11px]">
          <span style={{ color: "var(--mote-text-tertiary)" }}>Prompt Credits</span>
          <div className="flex items-center gap-1.5 font-mono tabular-nums">
            <span className="font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              {q?.hasCredits ? `${formatCredits(q.creditsRemaining)} / ${formatCredits(q.creditsTotal)}` : "待刷新"}
            </span>
            {q?.hasCredits && (
              <span
                className="font-bold"
                style={{
                  color:
                    tone === "danger"
                      ? "var(--mote-danger)"
                      : tone === "warning"
                        ? "var(--mote-warning)"
                        : "var(--mote-success)",
                }}
              >
                {pct}%
              </span>
            )}
          </div>
        </div>
        {q?.hasCredits && <MoteProgressBar percent={pct} tone={tone} height={5} />}

        {q?.hasBonus && (
          <div className="flex flex-col gap-1 pt-1" style={{ borderTop: "1px dashed var(--mote-border)" }}>
            <div className="flex items-center justify-between gap-2 text-[10px] font-mono tabular-nums">
              <span style={{ color: "var(--mote-text-secondary)" }}>
                Bonus / Trial{q.bonusExpireDays ? ` (${q.bonusExpireDays}天)` : ""}
              </span>
              <span style={{ color: "var(--mote-text-primary)" }}>
                {formatCredits(q.bonusRemaining)} / {formatCredits(q.bonusTotal)}
              </span>
            </div>
            <MoteProgressBar percent={bonusPct} tone={quotaTone(bonusPct)} height={3} />
          </div>
        )}

        <div className="flex items-center justify-between gap-2 text-[10px] font-mono" style={{ color: "var(--mote-text-tertiary)" }}>
          <span>{q?.hasCredits ? `已消耗 ${formatCredits(q.creditsUsed)}` : providerLabel}</span>
          {q?.usageResetAt && q.usageResetAt > nowMs ? (
            <span className="inline-flex items-center gap-0.5 tabular-nums">
              <Clock size={9} />
              {formatRemainingDuration(q.usageResetAt, nowMs)}后重置
            </span>
          ) : null}
        </div>
      </div>

      {!account.isBanned && (account.requiresReauth || account.quotaError) && (
        <div
          className="flex items-center justify-between gap-2 rounded-[9px] px-2.5 py-1.5 text-[11px]"
          style={{ backgroundColor: "var(--mote-danger-soft)", color: "var(--mote-danger)" }}
        >
          <span className="flex min-w-0 items-center gap-1.5 truncate">
            <AlertTriangle size={12} className="shrink-0" />
            <span className="truncate">{account.quotaError || account.reauthReason}</span>
          </span>
          {account.requiresReauth && (
            <button
              type="button"
              onPointerDown={(e) => e.stopPropagation()}
              onClick={onReauth}
              className="shrink-0 font-semibold underline cursor-pointer"
            >
              重新授权
            </button>
          )}
        </div>
      )}

      <PlatformUsageStrip
        platform="kiro"
        accountId={account.id}
        tier={planLabel}
        summary={usageSummary}
        currency={usageCurrency}
        fxRate={usageFxRate}
        onOpenUsage={onOpenUsage}
      />

      <AccountCardFooter
        isActive={isActive}
        isSwitching={isSwitching}
        isRefreshing={isRefreshing}
        switchTitle={
          isActive
            ? restartOnSwitch
              ? "当前已是此账号，点击可再次切号并重启 Kiro"
              : "当前已是此账号，点击可重新写入凭据"
            : restartOnSwitch
              ? "切到此账号并重启 Kiro"
              : "切到此账号"
        }
        switchDisabled={isSwitching || account.isBanned}
        onSwitch={onSwitch}
        onOpenLaunchOptions={onOpenLaunchOptions}
        exportTestId={`kiro-export-${account.id}`}
        onExport={onExport}
        onRefresh={onRefresh}
        moreButtonTestId={`kiro-more-${account.id}`}
        onOpenDetail={onOpenDetail}
        onEdit={onEdit}
        onDelete={onDelete}
      />
    </SortableCardShell>
  );
};
