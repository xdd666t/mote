import React from "react";
import {
  AlertTriangle,
  CalendarCheck2,
  Check,
  ChevronDown,
  Clock,
  Download,
  Edit3,
  Info,
  Loader2,
  Play,
  RefreshCw,
  Trash2,
} from "lucide-react";
import {
  formatQoderChannelLabel,
  isQoderCNChannel,
  type QoderAccountRecord,
} from "../types";
import { MoteBadge, MoteButton, MoteIconButton, MoteProgressBar } from "@mote/core-design-system";
import {
  formatCredits,
  formatRemainingDuration,
  maskIdentity,
  planBadgeTone,
  quotaTone,
} from "../platformMeta";
import { AccountCardHeader } from "./AccountCardHeader";
import { SortableCardShell } from "./SortableCardShell";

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

      <div
        className="flex items-center justify-between gap-2 pt-2"
        style={{ borderTop: "1px solid var(--mote-border)" }}
        onPointerDown={(e) => e.stopPropagation()}
      >
        <div className="flex items-center gap-1.5">
          <div className="flex items-center gap-1">
            <MoteButton
              size="sm"
              variant={isActive ? "soft" : "primary"}
              title={
                isActive
                  ? restartOnSwitch
                    ? `当前已是此账号，点击可再次切号并重启 Qoder ${channelLabel}`
                    : "当前已是此账号，点击可重新写入凭据"
                  : restartOnSwitch
                    ? `切到此账号并重启 Qoder ${channelLabel}`
                    : "切到此账号"
              }
              disabled={isSwitching}
              icon={isSwitching ? <Loader2 size={12} className="animate-spin" /> : isActive ? <Check size={12} /> : <Play size={12} />}
              onClick={onSwitch}
            >
              切号
            </MoteButton>
            {onOpenLaunchOptions && (
              <MoteIconButton size="sm" title="切号与重启选项" aria-label="切号与重启选项" disabled={isSwitching} onClick={onOpenLaunchOptions}>
                <ChevronDown size={13} />
              </MoteIconButton>
            )}
          </div>
          {isCN && (
            <MoteButton
              size="sm"
              variant={chk?.checkedInToday ? "ghost" : "secondary"}
              disabled={isCheckingIn}
              data-testid={`qoder-checkin-${account.id}`}
              icon={isCheckingIn ? <Loader2 size={12} className="animate-spin" /> : <CalendarCheck2 size={12} />}
              onClick={onCheckin}
            >
              {chk?.checkedInToday ? "已签到" : "每日签到"}
            </MoteButton>
          )}
        </div>
        <div className="flex items-center gap-1">
          {onExport && (
            <MoteIconButton size="sm" title="导出账号（cockpit-tools / Mote 格式）" aria-label="导出账号" onClick={onExport}>
              <Download size={13} />
            </MoteIconButton>
          )}
          <MoteIconButton size="sm" title="查看详情" aria-label="查看详情" onClick={onOpenDetail}>
            <Info size={13} />
          </MoteIconButton>
          <MoteIconButton size="sm" title="刷新配额" aria-label="刷新配额" disabled={isRefreshing} onClick={onRefresh}>
            <RefreshCw size={13} className={isRefreshing ? "animate-spin" : ""} />
          </MoteIconButton>
          <MoteIconButton size="sm" title="编辑备注、标签与分组" aria-label="编辑资料" onClick={onEdit}>
            <Edit3 size={13} />
          </MoteIconButton>
          <MoteIconButton size="sm" variant="danger" title="移入回收站" aria-label="移入回收站" onClick={onDelete}>
            <Trash2 size={13} />
          </MoteIconButton>
        </div>
      </div>
    </SortableCardShell>
  );
};
