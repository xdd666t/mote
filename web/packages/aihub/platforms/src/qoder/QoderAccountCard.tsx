import React from "react";
import {
  AlertTriangle,
  Clock,
} from "lucide-react";
import {
  formatQoderChannelLabel,
  isQoderCNChannel,
  type QoderAccountRecord,
} from "@mote/aihub-core";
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

export interface QoderAccountCardProps {
  readonly account: QoderAccountRecord;
  readonly groupName?: string;
  readonly isActive: boolean;
  readonly selected: boolean;
  readonly isRefreshing: boolean;
  readonly isSwitching: boolean;
  readonly isCheckingIn: boolean;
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
  readonly onCheckin: () => void;
  readonly onReauth: () => void;
  readonly onExport?: () => void;
  readonly onEdit: () => void;
  readonly onDelete: () => void;
}

export const QoderAccountCard: React.FC<QoderAccountCardProps> = ({
  account,
  groupName,
  isActive,
  selected,
  isRefreshing,
  isSwitching,
  isCheckingIn,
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
  onCheckin,
  onReauth,
  onExport,
  onEdit,
  onDelete,
}) => {
  const q = account.quota;
  const chk = account.checkin;
  const isCN = isQoderCNChannel(account.channel);
  const channelLabel = formatQoderChannelLabel(account.channel);
  const displayTitle = maskIdentity(account.displayName || account.email || account.userId || account.id, privacyMode);
  const planTag = (q?.planTag || account.planType || "FREE").toUpperCase();
  const subtitle = [`Qoder ${channelLabel}`, q?.isEnterpriseManaged ? "企业托管" : undefined, account.notes]
    .filter(Boolean)
    .join(" · ");
  const pct = q?.hasUsage ? q.remainingPercent : 0;
  const tone = quotaTone(pct);

  return (
    <SortableCardShell id={account.id} sortable={sortable} isActive={isActive} selected={selected} testId={`qoder-card-${account.id}`}>
      <AccountCardHeader
        platform="qoder"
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
            <MoteBadge tone={isCN ? "warning" : "neutral"}>{channelLabel}</MoteBadge>
            <MoteBadge tone={planBadgeTone(planTag)}>{planTag}</MoteBadge>
            {isActive && <MoteBadge tone="success" dot>当前</MoteBadge>}
          </>
        }
      />

      <div className="flex flex-col gap-2 rounded-[10px] px-3 py-2.5" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
        <div className="flex items-center justify-between gap-2 text-[11px]">
          <span style={{ color: "var(--mote-text-tertiary)" }}>
            {q?.isEnterpriseManaged ? "企业配额余量" : "综合配额余量"}
          </span>
          <span
            className="font-mono font-bold tabular-nums"
            style={{
              color: !q?.hasUsage
                ? "var(--mote-text-tertiary)"
                : tone === "danger"
                  ? "var(--mote-danger)"
                  : tone === "warning"
                    ? "var(--mote-warning)"
                    : "var(--mote-text-primary)",
            }}
          >
            {q?.hasUsage ? `${pct}%` : "待刷新"}
          </span>
        </div>
        {q?.hasUsage && <MoteProgressBar percent={pct} tone={tone} height={5} />}

        {q?.userQuota.present && (
          <div className="flex items-center justify-between gap-2 text-[11px] font-mono tabular-nums">
            <span style={{ color: "var(--mote-text-secondary)" }}>套餐额度</span>
            <span style={{ color: "var(--mote-text-primary)" }}>
              剩 {formatCredits(q.userQuota.remaining)} / {formatCredits(q.userQuota.total)}
            </span>
          </div>
        )}
        {q?.addOnQuota.present && (
          <div className="flex items-center justify-between gap-2 text-[11px] font-mono tabular-nums">
            <span style={{ color: "var(--mote-text-secondary)" }}>加量包</span>
            <span style={{ color: "var(--mote-text-primary)" }}>
              剩 {formatCredits(q.addOnQuota.remaining)} / {formatCredits(q.addOnQuota.total)}
            </span>
          </div>
        )}
        <div className="flex flex-wrap items-center justify-between gap-2 text-[10px] font-mono" style={{ color: "var(--mote-text-tertiary)" }}>
          <span>
            {q?.sharedCreditPackageUsed
              ? `共享积分已用 ${formatCredits(q.sharedCreditPackageUsed)}`
              : isCN
                ? "渠道隔离：仅作用于国内端"
                : "渠道隔离：仅作用于国际端"}
          </span>
          {q?.expiresAt && q.expiresAt > nowMs ? (
            <span className="inline-flex items-center gap-0.5 tabular-nums">
              <Clock size={9} />
              {formatRemainingDuration(q.expiresAt, nowMs)}后到期
            </span>
          ) : null}
        </div>
      </div>

      {(account.requiresReauth || account.quotaError) && (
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
              重新登录
            </button>
          )}
        </div>
      )}

      <PlatformUsageStrip
        platform="qoder"
        accountId={account.id}
        tier={planTag}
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
              ? `当前已是此账号，点击可再次切号并重启 Qoder ${channelLabel}`
              : "当前已是此账号，点击可重新写入凭据"
            : restartOnSwitch
              ? `切到此账号并重启 Qoder ${channelLabel}`
              : "切到此账号"
        }
        switchDisabled={isSwitching}
        onSwitch={onSwitch}
        onOpenLaunchOptions={onOpenLaunchOptions}
        exportTestId={`qoder-export-${account.id}`}
        onExport={onExport}
        onRefresh={onRefresh}
        moreButtonTestId={`qoder-more-${account.id}`}
        checkin={
          isCN
            ? {
                checkedInToday: Boolean(chk?.checkedInToday),
                busy: isCheckingIn,
                testId: `qoder-checkin-${account.id}`,
                onClick: onCheckin,
              }
            : undefined
        }
        onOpenDetail={onOpenDetail}
        onEdit={onEdit}
        onDelete={onDelete}
      />
    </SortableCardShell>
  );
};
