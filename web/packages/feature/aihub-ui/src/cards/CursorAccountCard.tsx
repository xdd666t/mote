import React from "react";
import {
  AlertTriangle,
  Ban,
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
  Wallet,
} from "lucide-react";
import { formatCentsUSD, type CursorAccountRecord } from "../types";
import { MoteBadge, MoteButton, MoteIconButton, MoteProgressBar } from "@mote/core-design-system";
import {
  formatRemainingDuration,
  maskIdentity,
  planBadgeTone,
  quotaTone,
} from "../platformMeta";
import { AccountCardHeader } from "./AccountCardHeader";
import { SortableCardShell } from "./SortableCardShell";

export interface CursorAccountCardProps {
  readonly account: CursorAccountRecord;
  readonly groupName?: string;
  readonly isActive: boolean;
  readonly selected: boolean;
  readonly isRefreshing: boolean;
  readonly isSwitching: boolean;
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
  readonly onReauth: () => void;
  readonly onExport?: () => void;
  readonly onEdit: () => void;
  readonly onDelete: () => void;
}

export const CursorAccountCard: React.FC<CursorAccountCardProps> = ({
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
  const displayTitle = maskIdentity(account.email || account.name || account.authId || account.id, privacyMode);
  const planBadge = (q?.planBadge || account.membershipType || "FREE").toUpperCase();
  const planLabel = q?.planLabel || planBadge;
  const periodLabel = q?.allowancePeriod === "weekly" ? "周窗口余量" : "月窗口余量";
  const subtitle = [
    q?.unifiedBilling ? "统一计费" : undefined,
    account.isEnterprise ? "Enterprise" : account.isTeamMember ? "Team" : undefined,
    account.notes,
  ]
    .filter(Boolean)
    .join(" · ");

  const pct = q?.isUnlimited ? 100 : q?.hasUsage ? q.remainingPercent : 0;
  const tone = account.isBanned ? "danger" : q?.isUnlimited ? "success" : quotaTone(pct);
  const hasWallet = q?.credits?.balanceCents !== undefined;
  const hasOnDemand = q?.onDemandUsedCents !== undefined || q?.teamOnDemandUsedCents !== undefined;
  const hasAutoOrApi = q?.autoPercentUsed !== undefined || q?.apiPercentUsed !== undefined;

  return (
    <SortableCardShell id={account.id} sortable={sortable} isActive={isActive} selected={selected} testId={`cursor-card-${account.id}`}>
      <AccountCardHeader
        platform="cursor"
        title={displayTitle}
        subtitle={subtitle || "Cursor"}
        copyLabel="复制账号标识"
        selected={selected}
        groupName={groupName}
        tags={account.tags}
        onToggleSelect={onToggleSelect}
        onCopyIdentity={onCopyIdentity}
        badges={
          <>
            {account.isBanned && <MoteBadge tone="danger">受限</MoteBadge>}
            <MoteBadge tone={planBadgeTone(planBadge)}>{planLabel}</MoteBadge>
            {isActive && <MoteBadge tone="success" dot>当前</MoteBadge>}
          </>
        }
      />

      {account.isBanned && (
        <div
          className="flex items-center gap-1.5 rounded-[9px] px-2.5 py-1.5 text-[11px] font-medium"
          style={{ backgroundColor: "var(--mote-danger-soft)", color: "var(--mote-danger)" }}
        >
          <Ban size={12} className="shrink-0" />
          <span className="truncate">{account.statusReason || "账号当前不可用或已封禁"}</span>
        </div>
      )}

      <div className="flex flex-col gap-2 rounded-[10px] px-3 py-2.5" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
        <div className="flex items-center justify-between gap-2 text-[11px]">
          <span style={{ color: "var(--mote-text-tertiary)" }}>{periodLabel}</span>
          <div className="flex items-center gap-1.5 font-mono tabular-nums">
            {q?.planLimitCents !== undefined && q.planLimitCents > 0 && (
              <span style={{ color: "var(--mote-text-secondary)" }}>
                {formatCentsUSD(q.planUsedCents)} / {formatCentsUSD(q.planLimitCents)}
              </span>
            )}
            <span
              className="font-bold"
              style={{
                color: !q?.hasUsage && !q?.isUnlimited
                  ? "var(--mote-text-tertiary)"
                  : tone === "danger"
                    ? "var(--mote-danger)"
                    : tone === "warning"
                      ? "var(--mote-warning)"
                      : "var(--mote-success)",
              }}
            >
              {q?.isUnlimited ? "无限制" : q?.hasUsage ? `${pct}%` : "待刷新"}
            </span>
          </div>
        </div>
        {(q?.hasUsage || q?.isUnlimited) && <MoteProgressBar percent={pct} tone={tone} height={5} />}

        {(hasAutoOrApi || hasWallet || hasOnDemand || q?.sandUsage) && (
          <div className="flex flex-wrap items-center gap-1.5 pt-0.5 text-[10px] font-mono tabular-nums">
            {q?.autoPercentUsed !== undefined && (
              <span className="rounded px-1.5 py-0.5" style={{ backgroundColor: "var(--mote-surface)", color: "var(--mote-text-secondary)" }}>
                Auto {Math.round(q.autoPercentUsed)}%
              </span>
            )}
            {q?.apiPercentUsed !== undefined && (
              <span className="rounded px-1.5 py-0.5" style={{ backgroundColor: "var(--mote-surface)", color: "var(--mote-text-secondary)" }}>
                API {Math.round(q.apiPercentUsed)}%
              </span>
            )}
            {hasWallet && (
              <span
                data-testid={`cursor-wallet-${account.id}`}
                className="inline-flex items-center gap-1 rounded px-1.5 py-0.5 font-semibold"
                style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
              >
                <Wallet size={9} />
                钱包 {formatCentsUSD(q?.credits?.balanceCents)}
              </span>
            )}
            {hasOnDemand && (
              <span className="rounded px-1.5 py-0.5" style={{ backgroundColor: "var(--mote-surface)", color: "var(--mote-text-secondary)" }}>
                按量 {formatCentsUSD(q?.onDemandUsedCents ?? q?.teamOnDemandUsedCents)}
                {(q?.onDemandLimitCents ?? q?.teamOnDemandLimitCents)
                  ? ` / ${formatCentsUSD(q?.onDemandLimitCents ?? q?.teamOnDemandLimitCents)}`
                  : ""}
              </span>
            )}
            {q?.sandUsage && (
              <span className="rounded px-1.5 py-0.5" style={{ backgroundColor: "var(--mote-surface)", color: "var(--mote-text-tertiary)" }}>
                Sand {Math.round(q.sandUsage.percentUsed)}%{q.sandUsage.stale ? " (旧)" : ""}
              </span>
            )}
          </div>
        )}

        {q?.allowanceResetAt && q.allowanceResetAt > nowMs ? (
          <div className="flex items-center justify-end gap-1 font-mono text-[10px] tabular-nums" style={{ color: "var(--mote-text-tertiary)" }}>
            <Clock size={9} />
            {formatRemainingDuration(q.allowanceResetAt, nowMs)}后重置
          </div>
        ) : null}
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

      <div
        className="flex items-center justify-between gap-2 pt-2"
        style={{ borderTop: "1px solid var(--mote-border)" }}
        onPointerDown={(e) => e.stopPropagation()}
      >
        <div className="flex items-center gap-1">
          <MoteButton
            size="sm"
            variant={isActive ? "soft" : "primary"}
            title={
              isActive
                ? restartOnSwitch
                  ? "当前已是此账号，点击可再次切号并重启 Cursor"
                  : "当前已是此账号，点击可重新写入 state.vscdb"
                : restartOnSwitch
                  ? "切到此账号并重启 Cursor"
                  : "切到此账号"
            }
            disabled={isSwitching || account.isBanned}
            icon={isSwitching ? <Loader2 size={12} className="animate-spin" /> : isActive ? <Check size={12} /> : <Play size={12} />}
            onClick={onSwitch}
          >
            切号
          </MoteButton>
          {onOpenLaunchOptions && (
            <MoteIconButton size="sm" title="切号与重启选项" aria-label="切号与重启选项" disabled={isSwitching || account.isBanned} onClick={onOpenLaunchOptions}>
              <ChevronDown size={13} />
            </MoteIconButton>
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
