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
  formatTraeVariantLabel,
  formatUSD,
  isTraeCNVariant,
  type TraeAccountRecord,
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

export interface TraeAccountCardProps {
  readonly account: TraeAccountRecord;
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

export const TraeAccountCard: React.FC<TraeAccountCardProps> = ({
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
  const isCN = isTraeCNVariant(account.variant);
  const variantLabel = formatTraeVariantLabel(account.variant);
  const displayTitle = maskIdentity(account.nickname || account.email || account.userId || account.id, privacyMode);
  const planLabel = (q?.planLabel || account.planType || "FREE").toUpperCase();
  const subtitle = [`Trae ${variantLabel}`, account.region, account.notes].filter(Boolean).join(" · ");
  const resetAt = q?.resetAt || q?.nextBillingAt || account.planResetAt;

  const pct = q?.creditsUnlimited ? 100 : q?.hasUsage ? q.remainingPercent : 0;
  const tone = q?.creditsUnlimited ? "success" : q?.usageExhausted ? "danger" : quotaTone(pct);

  const primaryMetric = (() => {
    if (!q) return { label: "配额状态", value: "待刷新", detail: "" };
    if (q.creditsUnlimited) return { label: "积分额度", value: "无限制", detail: "CN 无限权益" };
    if (q.usageModel === "credits") {
      return {
        label: "可用积分",
        value: `${formatCredits(q.creditsRemaining)} / ${formatCredits(q.creditsLimit)}`,
        detail: `已用 ${formatCredits(q.creditsUsed)}`,
      };
    }
    if (q.usageModel === "fast_request") {
      return {
        label: "Fast 请求余量",
        value: `${formatCredits(q.fastRequestAvailable)} / ${formatCredits(q.fastRequestLimit)}`,
        detail: `已用 ${formatCredits(q.fastRequestUsed)}`,
      };
    }
    if (q.usageModel === "usd") {
      return {
        label: "USD 配额用量",
        value: `${formatUSD(q.spentUsd)} / ${formatUSD(q.totalUsd)}`,
        detail: q.payAsYouGoOpen ? `按量已开 · ${formatUSD(q.payAsYouGoUsd)}` : "",
      };
    }
    return { label: "剩余配额", value: q.hasUsage ? `${pct}%` : "待刷新", detail: "" };
  })();

  return (
    <SortableCardShell id={account.id} sortable={sortable} isActive={isActive} selected={selected} testId={`trae-card-${account.id}`}>
      <AccountCardHeader
        platform="trae"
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
            <MoteBadge tone={isCN ? "warning" : "neutral"}>{variantLabel}</MoteBadge>
            <MoteBadge tone={planBadgeTone(planLabel)}>{planLabel}</MoteBadge>
            {isActive && <MoteBadge tone="success" dot>当前</MoteBadge>}
          </>
        }
      />

      <div
        className="flex flex-col gap-2 rounded-[10px] px-3 py-2.5"
        style={{ backgroundColor: "var(--mote-surface-subtle)" }}
      >
        <div className="flex items-center justify-between gap-2 text-[11px]">
          <span style={{ color: "var(--mote-text-tertiary)" }}>{primaryMetric.label}</span>
          <div className="flex items-center gap-1.5 font-mono tabular-nums">
            <span className="font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              {primaryMetric.value}
            </span>
            {q?.hasUsage && !q.creditsUnlimited && (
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
        {(q?.hasUsage || q?.creditsUnlimited) && (
          <MoteProgressBar percent={pct} tone={tone} height={5} />
        )}
        <div className="flex flex-wrap items-center justify-between gap-2 text-[10px] font-mono" style={{ color: "var(--mote-text-tertiary)" }}>
          <span>{primaryMetric.detail || (q?.isCanceled ? "订阅已取消" : q?.usageExhausted ? "额度已耗尽" : "正常")}</span>
          {resetAt && resetAt > nowMs ? (
            <span className="inline-flex items-center gap-0.5 tabular-nums">
              <Clock size={9} />
              {formatRemainingDuration(resetAt, nowMs)}后重置
            </span>
          ) : null}
        </div>
      </div>

      {(account.requiresReauth || account.quotaError || account.statusReason) && (
        <div
          className="flex items-center justify-between gap-2 rounded-[9px] px-2.5 py-1.5 text-[11px]"
          style={{ backgroundColor: "var(--mote-danger-soft)", color: "var(--mote-danger)" }}
        >
          <span className="flex min-w-0 items-center gap-1.5 truncate">
            <AlertTriangle size={12} className="shrink-0" />
            <span className="truncate">{account.quotaError || account.reauthReason || account.statusReason}</span>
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
                    ? "当前已是此账号，点击可再次切号并重启 Trae"
                    : "当前已是此账号，点击可重新写入凭据"
                  : restartOnSwitch
                    ? "切到此账号并重启 Trae"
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
              data-testid={`trae-checkin-${account.id}`}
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
