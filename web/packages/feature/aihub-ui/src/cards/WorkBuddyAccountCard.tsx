import React from "react";
import {
  AlertTriangle,
  CalendarCheck2,
  Check,
  Clock,
  Coins,
  Copy,
  Edit3,
  Info,
  Loader2,
  Play,
  RefreshCw,
  Trash2,
} from "lucide-react";
import type { WorkBuddyAccountRecord } from "@mote/domain";
import { MoteBadge, MoteButton, MoteIconButton, MoteProgressBar } from "@mote/core-design-system";
import {
  PlatformLogoIcon,
  PlatformMetaMap,
  formatCredits,
  formatRemainingDuration,
  maskIdentity,
  planBadgeTone,
  quotaTone,
} from "../platformMeta";
import { SortableCardShell } from "./SortableCardShell";

export interface WorkBuddyAccountCardProps {
  readonly account: WorkBuddyAccountRecord;
  readonly groupName?: string;
  readonly isActive: boolean;
  readonly selected: boolean;
  readonly isRefreshing: boolean;
  readonly isSwitching: boolean;
  readonly isCheckingIn: boolean;
  readonly privacyMode: boolean;
  readonly sortable: boolean;
  readonly nowMs: number;
  readonly onToggleSelect: () => void;
  readonly onCopyIdentity: () => void;
  readonly onOpenDetail: () => void;
  readonly onSwitch: () => void;
  readonly onRefresh: () => void;
  readonly onCheckin: () => void;
  readonly onReauth: () => void;
  readonly onEdit: () => void;
  readonly onDelete: () => void;
}

export const WorkBuddyAccountCard: React.FC<WorkBuddyAccountCardProps> = ({
  account,
  groupName,
  isActive,
  selected,
  isRefreshing,
  isSwitching,
  isCheckingIn,
  privacyMode,
  sortable,
  nowMs,
  onToggleSelect,
  onCopyIdentity,
  onOpenDetail,
  onSwitch,
  onRefresh,
  onCheckin,
  onReauth,
  onEdit,
  onDelete,
}) => {
  const brand = PlatformMetaMap.workbuddy;
  const q = account.quota;
  const chk = account.checkin;
  const displayTitle = maskIdentity(account.nickname || account.email || account.uid, privacyMode);
  const groups = q?.groups ?? [];
  const hasExpiring24h = (q?.expiring24h ?? 0) > 0;

  return (
    <SortableCardShell id={account.id} sortable={sortable} isActive={isActive} selected={selected} testId={`wb-card-${account.id}`}>
      {/* 头部 */}
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <input
            type="checkbox"
            checked={selected}
            aria-label={`选择 ${displayTitle}`}
            onPointerDown={(e) => e.stopPropagation()}
            onChange={onToggleSelect}
            className="h-3.5 w-3.5 shrink-0 cursor-pointer accent-[var(--mote-accent)]"
          />
          <span
            className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[9px]"
            style={{ backgroundColor: brand.softBg, color: brand.accent }}
          >
            <PlatformLogoIcon platform="workbuddy" size={16} />
          </span>
          <div className="min-w-0">
            <div className="flex items-center gap-1">
              <span className="truncate text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                {displayTitle}
              </span>
              <button
                type="button"
                title="复制账号标识"
                aria-label="复制账号标识"
                onPointerDown={(e) => e.stopPropagation()}
                onClick={onCopyIdentity}
                className="shrink-0 rounded p-0.5 opacity-60 cursor-pointer hover:opacity-100"
                style={{ color: "var(--mote-text-tertiary)" }}
              >
                <Copy size={11} />
              </button>
            </div>
            <div className="mt-0.5 truncate text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              {["WorkBuddy 国内版", account.enterpriseName, account.notes].filter(Boolean).join(" · ")}
            </div>
          </div>
        </div>
        <div className="flex shrink-0 items-center gap-1">
          <MoteBadge tone={planBadgeTone(q?.planBadge)}>{q?.planLabel || "待刷新"}</MoteBadge>
          {isActive && <MoteBadge tone="success" dot>当前</MoteBadge>}
        </div>
      </div>

      {/* 总积分主视觉 + 24h 临期预警 */}
      <div
        className="flex items-center justify-between gap-2 rounded-[10px] px-3 py-2"
        style={{ backgroundColor: "var(--mote-surface-subtle)" }}
      >
        <div className="min-w-0">
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            可用总积分
          </div>
          <div className="mt-0.5 flex items-baseline gap-2">
            <span className="font-mono text-[20px] font-bold leading-none tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
              {q?.unlimited ? "无限制" : q?.hasTotalLeft ? formatCredits(q.totalLeft) : "--"}
            </span>
            {q && !q.dosageNormal && q.dosageMessage && (
              <span className="truncate text-[11px] font-medium" style={{ color: "var(--mote-warning)" }}>
                {q.dosageMessage}
              </span>
            )}
          </div>
        </div>
        <div className="flex shrink-0 flex-col items-end gap-1">
          {hasExpiring24h && <MoteBadge tone="warning">24h 到期 {formatCredits(q?.expiring24h)}</MoteBadge>}
          {q?.packages && q.packages.length > 0 && (
            <button
              type="button"
              onPointerDown={(e) => e.stopPropagation()}
              onClick={onOpenDetail}
              className="inline-flex items-center gap-1 text-[11px] font-medium cursor-pointer hover:underline"
              style={{ color: "var(--mote-accent)" }}
            >
              <Coins size={11} />
              查看 {q.packages.length} 个积分包
            </button>
          )}
        </div>
      </div>

      {/* 四分组积分明细条 */}
      {groups.length > 0 && (
        <div className="flex flex-col gap-1.5">
          {groups.map((g) => {
            const tone = g.unlimited ? "success" : quotaTone(g.remainPct);
            return (
              <div key={g.kind} className="flex flex-col gap-1">
                <div className="flex items-center justify-between gap-2 text-[11px]">
                  <span className="flex min-w-0 items-center gap-1.5" style={{ color: "var(--mote-text-secondary)" }}>
                    <span className="font-medium">{g.label}</span>
                    {g.expiring && (
                      <span
                        className="rounded px-1 text-[10px] font-semibold"
                        style={{ backgroundColor: "var(--mote-warning-soft)", color: "var(--mote-warning)" }}
                      >
                        临期
                      </span>
                    )}
                  </span>
                  <div className="flex shrink-0 items-center gap-2 font-mono tabular-nums">
                    <span style={{ color: "var(--mote-text-primary)" }}>
                      {g.unlimited ? "无限" : `${formatCredits(g.left)} / ${formatCredits(g.total)}`}
                    </span>
                    {g.timeMs && g.timeMs > nowMs && (
                      <span className="inline-flex items-center gap-0.5 text-[10px]" style={{ color: g.expiring ? "var(--mote-warning)" : "var(--mote-text-tertiary)" }}>
                        <Clock size={9} />
                        {formatRemainingDuration(g.timeMs, nowMs)}
                      </span>
                    )}
                  </div>
                </div>
                <MoteProgressBar percent={g.unlimited ? 100 : g.remainPct} tone={tone} height={4} />
              </div>
            );
          })}
        </div>
      )}

      {/* 异常 / 重授权提示 */}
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

      {/* 分组与标签 */}
      {(groupName || (account.tags && account.tags.length > 0)) && (
        <div className="flex flex-wrap gap-1">
          {groupName && (
            <span
              className="rounded-md px-1.5 py-0.5 text-[10px] font-semibold"
              style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
            >
              {groupName}
            </span>
          )}
          {(account.tags ?? []).map((t) => (
            <span
              key={t}
              className="rounded-md px-1.5 py-0.5 text-[10px] font-medium"
              style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}
            >
              #{t}
            </span>
          ))}
        </div>
      )}

      {/* 底栏动作 */}
      <div
        className="flex items-center justify-between gap-2 pt-2"
        style={{ borderTop: "1px solid var(--mote-border)" }}
        onPointerDown={(e) => e.stopPropagation()}
      >
        <div className="flex items-center gap-1.5">
          <MoteButton
            size="sm"
            variant={isActive ? "soft" : "primary"}
            disabled={isSwitching}
            icon={isSwitching ? <Loader2 size={12} className="animate-spin" /> : isActive ? <Check size={12} /> : <Play size={12} />}
            onClick={onSwitch}
          >
            {isActive ? "重写" : "切号"}
          </MoteButton>
          <MoteButton
            size="sm"
            variant={chk?.checkedInToday ? "ghost" : "secondary"}
            disabled={isCheckingIn}
            icon={isCheckingIn ? <Loader2 size={12} className="animate-spin" /> : <CalendarCheck2 size={12} />}
            onClick={onCheckin}
          >
            {chk?.checkedInToday ? `已签 ${chk.streakDays || 1}天` : "每日签到"}
          </MoteButton>
        </div>
        <div className="flex items-center gap-1">
          <MoteIconButton size="sm" title="查看积分包与详情" aria-label="查看详情" onClick={onOpenDetail}>
            <Info size={13} />
          </MoteIconButton>
          <MoteIconButton size="sm" title="刷新积分与签到状态" aria-label="刷新积分与签到状态" disabled={isRefreshing} onClick={onRefresh}>
            <RefreshCw size={13} className={isRefreshing ? "animate-spin" : ""} />
          </MoteIconButton>
          <MoteIconButton size="sm" title="编辑备注、标签与分组" aria-label="编辑备注与标签" onClick={onEdit}>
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
