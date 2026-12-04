import React from "react";
import { useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { Check, Clock, Edit3, Loader2, Play, RefreshCw, Trash2 } from "lucide-react";
import { formatCountdown } from "@mote/core-foundation";
import type { AccountProfile } from "@mote/domain";
import { MoteBadge, MoteIconButton, MoteProgressBar } from "@mote/core-design-system";
import { getProviderBrand, planBadgeTone, quotaTone } from "./providerMeta";

const SwitchableTargets = new Set(["claude", "codex", "gemini", "opencode"]);

function formatBalanceNumber(amount: number): string {
  const isInt = Math.abs(amount - Math.round(amount)) < 1e-6;
  return amount.toLocaleString(undefined, {
    minimumFractionDigits: isInt ? 0 : 2,
    maximumFractionDigits: 2,
  });
}

const QuotaSubTile: React.FC<{
  readonly label: string;
  readonly pct: number;
  readonly resetAt: number;
  readonly nowMs: number;
}> = ({ label, pct, resetAt, nowMs }) => {
  const clamped = Math.max(0, Math.min(100, Math.round(pct)));
  const tone = quotaTone(clamped);
  const isDanger = tone === "danger";
  const pctColor =
    tone === "danger"
      ? "var(--mote-danger)"
      : tone === "warning"
        ? "var(--mote-warning)"
        : "var(--mote-text-primary)";

  return (
    <div
      className="flex flex-col gap-1.5 rounded-[11px] px-3 py-2.5 transition-colors"
      style={{ backgroundColor: isDanger ? "var(--mote-danger-soft)" : "var(--mote-surface-subtle)" }}
    >
      <div className="flex items-center justify-between gap-2">
        <span
          className="truncate text-[11px] font-medium"
          style={{ color: isDanger ? "var(--mote-danger)" : "var(--mote-text-secondary)" }}
        >
          {label}
        </span>
        <span className="font-mono text-[13px] font-bold leading-none tabular-nums" style={{ color: pctColor }}>
          {clamped}%
        </span>
      </div>
      <MoteProgressBar percent={clamped} tone={tone} height={4} />
      <div
        className="flex items-center gap-1 truncate font-mono text-[10px] leading-3.5 tabular-nums"
        style={{ color: isDanger ? "var(--mote-danger)" : "var(--mote-text-tertiary)" }}
      >
        <Clock size={10} className="shrink-0 opacity-75" />
        <span className="truncate">{resetAt > nowMs ? formatCountdown(resetAt, nowMs) : "已重置"}</span>
      </div>
    </div>
  );
};

const BalanceQuotaBody: React.FC<{ readonly account: AccountProfile }> = ({ account }) => {
  const curSymbol = account.balanceCurrency === "CNY" ? "¥" : "$";
  const balancePct =
    account.balanceTotal > 0
      ? Math.max(0, Math.min(100, (account.balanceAmount / account.balanceTotal) * 100))
      : account.balanceAmount > 0
        ? 100
        : 0;
  const balTone = quotaTone(balancePct);
  const statusColor =
    balTone === "danger"
      ? "var(--mote-danger)"
      : balTone === "warning"
        ? "var(--mote-warning)"
        : "var(--mote-success)";

  return (
    <div className="flex flex-col gap-2.5">
      <div className="flex items-center justify-between text-xs">
        <span style={{ color: "var(--mote-text-tertiary)" }}>可用余额</span>
        <span className="font-semibold" style={{ color: statusColor }}>
          {balTone === "danger" ? "偏低" : balTone === "warning" ? "注意" : "正常"}
        </span>
      </div>

      <div className="flex items-baseline justify-between gap-2">
        <span
          className="font-mono text-[26px] font-bold leading-none tracking-tight tabular-nums"
          style={{ color: "var(--mote-text-primary)" }}
        >
          {curSymbol}
          {formatBalanceNumber(account.balanceAmount)}
        </span>
        {account.balanceTotal > 0 && (
          <span
            className="rounded-full px-2 py-0.5 font-mono text-[11px] font-semibold tabular-nums"
            style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}
          >
            剩余 {Math.round(balancePct)}%
          </span>
        )}
      </div>

      <div className="flex flex-col gap-1.5 rounded-[10px] px-3 py-2" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
        <div className="flex items-center justify-between text-[11px]">
          <span style={{ color: "var(--mote-text-secondary)" }}>预算水位</span>
          <span className="font-mono tabular-nums" style={{ color: "var(--mote-text-tertiary)" }}>
            {curSymbol}
            {formatBalanceNumber(account.balanceAmount)} / {curSymbol}
            {formatBalanceNumber(account.balanceTotal)}
          </span>
        </div>
        <MoteProgressBar percent={balancePct} tone={balTone} height={4} />
      </div>
    </div>
  );
};

export interface AccountCardProps {
  readonly account: AccountProfile;
  readonly isActive: boolean;
  readonly isProbing: boolean;
  readonly isActivating: boolean;
  readonly sortable?: boolean;
  readonly nowMs: number;
  readonly onActivate: () => void;
  readonly onProbe: () => void;
  readonly onEdit: () => void;
  readonly onDelete: () => void;
}

export const AccountQuotaCard: React.FC<AccountCardProps> = ({
  account,
  isActive,
  isProbing,
  isActivating,
  sortable = true,
  nowMs,
  onActivate,
  onProbe,
  onEdit,
  onDelete,
}) => {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id: account.id,
    disabled: !sortable,
  });

  const brand = getProviderBrand(account.provider);
  const canSwitchDisk = SwitchableTargets.has(account.target);
  const curSymbol = account.balanceCurrency === "CNY" ? "¥" : "$";

  return (
    <div
      ref={setNodeRef}
      style={{
        transform: CSS.Transform.toString(transform),
        transition,
        opacity: isDragging ? 0.65 : 1,
        zIndex: isDragging ? 40 : "auto",
        backgroundColor: "var(--mote-surface)",
        border: isActive ? "1.5px solid var(--mote-accent)" : "1px solid var(--mote-border)",
        boxShadow: isActive
          ? "0 0 0 3px var(--mote-accent-soft), var(--mote-shadow-card)"
          : "var(--mote-shadow-card)",
      }}
      {...(sortable ? attributes : {})}
      {...(sortable ? listeners : {})}
      data-testid={`ai-account-card-${account.id}`}
      className={`mote-card-interactive group flex flex-col justify-between gap-3 rounded-[16px] p-4 ${
        sortable ? "cursor-grab active:cursor-grabbing" : ""
      }`}
    >
      <div className="flex flex-col gap-3">
        {/* 头部：品牌徽标 + 账号名 + 生效绿标 & 套餐徽章 */}
        <div className="flex items-center justify-between gap-2">
          <div className="flex min-w-0 items-center gap-2">
            <span
              className="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-[7px] font-mono text-[10px] font-bold"
              style={{ backgroundColor: brand.softBg, color: brand.color }}
            >
              {brand.shortCode}
            </span>
            <h3 className="truncate text-[14px] font-semibold tracking-tight" title={account.name} style={{ color: "var(--mote-text-primary)" }}>
              {account.name}
            </h3>
          </div>
          <div className="flex items-center gap-1.5 shrink-0">
            {isActive && (
              <span className="inline-flex h-5 items-center rounded-full px-2 text-[10px] font-bold" style={{ backgroundColor: "var(--mote-success)", color: "#ffffff" }}>
                当前
              </span>
            )}
            {account.planLabel && (
              <MoteBadge tone={planBadgeTone(account.planLabel)} className="px-2 text-[10px]">
                {account.planLabel}
              </MoteBadge>
            )}
          </div>
        </div>

        {/* 主指标体 */}
        {account.quotaMode === "balance" ? (
          <BalanceQuotaBody account={account} />
        ) : (
          <div className="flex flex-col gap-2">
            <div className="grid grid-cols-2 gap-2">
              <QuotaSubTile label="5h 窗口" pct={account.quota5hPct} resetAt={account.reset5hAt} nowMs={nowMs} />
              <QuotaSubTile label="7天 周期" pct={account.quotaWeeklyPct} resetAt={account.resetWeeklyAt} nowMs={nowMs} />
            </div>
            {account.quotaMode === "both" && (
              <div className="flex items-center justify-between rounded-[10px] px-3 py-1.5 text-xs" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
                <span style={{ color: "var(--mote-text-secondary)" }}>账户余额</span>
                <span className="font-mono font-semibold tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
                  {curSymbol}
                  {formatBalanceNumber(account.balanceAmount)}
                </span>
              </div>
            )}
          </div>
        )}

        {/* 元信息微行 */}
        <div className="flex items-center justify-between gap-2 text-[11px]">
          <div className="flex min-w-0 items-center gap-1.5">
            <span className="rounded-[5px] px-1.5 py-0.5 font-mono text-[10px] font-semibold uppercase shrink-0" style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}>
              {account.target}
            </span>
            <span className="truncate font-mono" title={account.model || account.baseUrl} style={{ color: "var(--mote-text-tertiary)" }}>
              {account.model || account.baseUrl || "官方默认端点"}
            </span>
          </div>
          {account.probeMessage && (
            <span
              className="max-w-[140px] truncate rounded-full px-2 py-0.5 text-[10px] font-medium shrink-0"
              title={account.probeMessage}
              style={{
                backgroundColor: account.probeStatus === "error" ? "var(--mote-danger-soft)" : "var(--mote-surface-subtle)",
                color: account.probeStatus === "error" ? "var(--mote-danger)" : "var(--mote-text-tertiary)",
              }}
            >
              {account.probeMessage}
            </span>
          )}
        </div>
      </div>

      {/* 底部动作栏 */}
      <div className="flex items-center justify-between gap-2 pt-2.5" style={{ borderTop: "1px solid var(--mote-border)" }} onPointerDown={(e) => e.stopPropagation()}>
        {isActive ? (
          <span className="inline-flex h-7 items-center gap-1 rounded-[8px] px-2.5 text-[11px] font-semibold" style={{ backgroundColor: "var(--mote-success-soft)", color: "var(--mote-success)" }}>
            <Check size={12} strokeWidth={2.5} />
            生效中
          </span>
        ) : canSwitchDisk ? (
          <button
            type="button"
            disabled={isActivating}
            onClick={onActivate}
            data-testid={`activate-account-${account.id}`}
            className="mote-focus-ring inline-flex h-7 items-center gap-1.5 rounded-[8px] px-2.5 text-[11px] font-semibold cursor-pointer transition-all hover:brightness-95 active:scale-[0.98]"
            style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
          >
            {isActivating ? <Loader2 size={12} className="animate-spin" /> : <Play size={11} />}
            <span>切换生效</span>
          </button>
        ) : (
          <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            API 余额追踪
          </span>
        )}

        <div className="flex items-center gap-1">
          <MoteIconButton size="sm" title="探测实时余额与连通性" aria-label="探测余额" disabled={isProbing} onClick={onProbe}>
            <RefreshCw size={13} className={isProbing ? "animate-spin" : ""} />
          </MoteIconButton>
          <MoteIconButton size="sm" title="编辑档案与校准额度" aria-label="编辑账号" onClick={onEdit}>
            <Edit3 size={13} />
          </MoteIconButton>
          <MoteIconButton size="sm" variant="danger" title="移除账号档案" aria-label="移除账号" onClick={onDelete}>
            <Trash2 size={13} />
          </MoteIconButton>
        </div>
      </div>
    </div>
  );
};
