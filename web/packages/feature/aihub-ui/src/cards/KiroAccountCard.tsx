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
} from "lucide-react";
import type { KiroAccountRecord } from "../types";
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
                  ? "当前已是此账号，点击可再次切号并重启 Kiro"
                  : "当前已是此账号，点击可重新写入凭据"
                : restartOnSwitch
                  ? "切到此账号并重启 Kiro"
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
