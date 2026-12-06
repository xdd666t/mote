import React from "react";
import { Activity, ChevronRight, Zap } from "lucide-react";
import { MoteTooltip } from "@mote/core-design-system";
import {
  formatCompactNumber,
  formatCompactTokens,
  formatCurrencyAmount,
  type AccountUsageSummary,
} from "@mote/ai-sdk";

export interface PlatformUsageStripProps {
  readonly platform: string;
  readonly accountId: string;
  readonly summary?: AccountUsageSummary;
  readonly currency?: string;
  readonly fxRate?: number;
  readonly testId?: string;
  readonly onOpenUsage?: () => void;
}

function cacheHitColor(pct: number): string {
  if (pct >= 70) return "var(--mote-success)";
  if (pct >= 35) return "var(--mote-warning)";
  return "var(--mote-text-secondary)";
}

export const PlatformUsageStrip: React.FC<PlatformUsageStripProps> = ({
  platform,
  accountId,
  summary,
  currency = "USD",
  fxRate = 1,
  testId,
  onOpenUsage,
}) => {
  const resolvedTestId = testId || `${platform}-usage-strip-${accountId}`;
  const metricMode = summary?.metricMode || "usd_budget";
  const periodLabel = summary?.periodLabel || "周期";

  // 积分快照模式（由后端 metricMode === "credits_ledger" 声明，零平台硬编码）
  if (metricMode === "credits_ledger") {
    const hasCr = (summary?.creditsTotal ?? 0) > 0;
    const usedCr = summary?.creditsUsed ?? 0;
    const totalCr = summary?.creditsTotal ?? 0;
    const burn = summary?.dailyBurnCredits;
    const daysLeft = summary?.estDaysLeft;

    return (
      <MoteTooltip
        variant="card"
        content={
          <div className="flex min-w-[220px] flex-col gap-1.5 text-[11px]">
            <div className="font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              积分消耗快照
            </div>
            <div className="flex justify-between gap-3">
              <span style={{ color: "var(--mote-text-tertiary)" }}>本周期已耗</span>
              <span className="font-mono font-semibold">
                {hasCr ? `${formatCompactNumber(usedCr)} / ${formatCompactNumber(totalCr)} Cr` : "待刷新采集"}
              </span>
            </div>
            {burn != null && burn > 0 && (
              <div className="flex justify-between gap-3">
                <span style={{ color: "var(--mote-text-tertiary)" }}>估算日均</span>
                <span className="font-mono">
                  {burn.toFixed(1)} Cr/天{daysLeft ? ` · 约 ${Math.round(daysLeft)} 天` : ""}
                </span>
              </div>
            )}
          </div>
        }
      >
        <button
          type="button"
          data-testid={resolvedTestId}
          onPointerDown={(e) => e.stopPropagation()}
          onClick={(e) => {
            e.stopPropagation();
            onOpenUsage?.();
          }}
          className="group mote-focus-ring flex h-7 w-full items-center justify-between gap-2 rounded-[9px] border border-[var(--mote-border)] bg-[var(--mote-surface-subtle)] px-2.5 text-left transition-colors cursor-pointer hover:border-[var(--mote-border-strong)] hover:bg-[var(--mote-surface-hover)]"
        >
          <span className="flex min-w-0 items-center gap-1.5 overflow-hidden whitespace-nowrap">
            <Activity
              size={11}
              className="shrink-0"
              style={{ color: hasCr && usedCr > 0 ? "var(--mote-accent)" : "var(--mote-text-tertiary)" }}
            />
            <span className="truncate font-mono text-[10.5px] font-semibold tabular-nums">
              {hasCr
                ? `${formatCompactNumber(usedCr)} / ${formatCompactNumber(totalCr)} Cr`
                : "积分快照 · 点击查看账本"}
            </span>
          </span>
          <span className="flex shrink-0 items-center gap-1.5">
            {burn != null && burn > 0 && (
              <span className="font-mono text-[10px]" style={{ color: "var(--mote-text-secondary)" }}>
                日均 {burn.toFixed(1)}
              </span>
            )}
            <ChevronRight size={12} style={{ color: "var(--mote-text-secondary)" }} />
          </span>
        </button>
      </MoteTooltip>
    );
  }

  // 无本地日志降级条
  if (summary?.syncStatus === "no_local_logs" && (summary.totalTokens ?? 0) === 0) {
    return (
      <button
        type="button"
        data-testid={resolvedTestId}
        onPointerDown={(e) => e.stopPropagation()}
        onClick={(e) => {
          e.stopPropagation();
          onOpenUsage?.();
        }}
        className="group mote-focus-ring flex h-7 w-full items-center justify-between gap-2 rounded-[9px] border border-[var(--mote-border)] bg-[var(--mote-surface-subtle)] px-2.5 text-left transition-colors cursor-pointer hover:border-[var(--mote-border-strong)] hover:bg-[var(--mote-surface-hover)]"
      >
        <span className="flex min-w-0 items-center gap-1.5 overflow-hidden whitespace-nowrap">
          <Activity size={11} style={{ color: "var(--mote-text-tertiary)" }} />
          <span className="truncate font-mono text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
            {summary.creditsTotal && summary.creditsTotal > 0
              ? `已耗 ${formatCompactNumber(summary.creditsUsed)} / ${formatCompactNumber(summary.creditsTotal)} 积分`
              : "暂无本地用量日志"}
          </span>
        </span>
        <ChevronRight size={12} style={{ color: "var(--mote-text-secondary)" }} />
      </button>
    );
  }

  const spentOnly = metricMode === "usd_spent_only";
  const costUsd = summary?.officialCostUsd ?? summary?.costUsd ?? 0;
  const budgetUsd = summary?.officialLimitUsd ?? summary?.predictedWeeklyUsd ?? 0;
  const hasUsage = Boolean(summary && (summary.requestCount > 0 || costUsd > 0));
  const hitPct = summary?.cacheHitPercent;

  return (
    <MoteTooltip
      variant="card"
      content={
        <div className="flex min-w-[232px] flex-col gap-1.5 text-[11px]">
          <div className="flex items-center justify-between gap-2">
            <span className="font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              本轮{periodLabel}用量
            </span>
            {summary?.syncStatus && summary.syncStatus !== "ready" && (
              <span className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                {summary.syncStatus}
              </span>
            )}
          </div>
          <div className="flex justify-between gap-3">
            <span style={{ color: "var(--mote-text-tertiary)" }}>估算费用</span>
            <span className="font-mono font-semibold">
              {formatCurrencyAmount(costUsd, currency, fxRate)}
              {summary && summary.requestCount > 0
                ? ` · ${summary.requestCount} 次 · ${formatCompactTokens(summary.totalTokens)}`
                : ""}
            </span>
          </div>
          {hitPct != null && (
            <div className="flex justify-between gap-3">
              <span style={{ color: "var(--mote-text-tertiary)" }}>缓存命中</span>
              <span className="font-mono font-semibold" style={{ color: cacheHitColor(hitPct) }}>
                {hitPct.toFixed(1)}%
              </span>
            </div>
          )}
          {!spentOnly && budgetUsd > 0 && (
            <div className="flex justify-between gap-3">
              <span style={{ color: "var(--mote-text-tertiary)" }}>参考{periodLabel}</span>
              <span className="font-mono">
                {formatCurrencyAmount(budgetUsd, currency, fxRate)}
              </span>
            </div>
          )}
          {summary?.syncHint && (
            <div className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
              {summary.syncHint}
            </div>
          )}
        </div>
      }
    >
      <button
        type="button"
        data-testid={resolvedTestId}
        onPointerDown={(e) => e.stopPropagation()}
        onClick={(e) => {
          e.stopPropagation();
          onOpenUsage?.();
        }}
        className="group mote-focus-ring flex h-7 w-full items-center justify-between gap-2 rounded-[9px] border border-[var(--mote-border)] bg-[var(--mote-surface-subtle)] px-2.5 text-left transition-colors cursor-pointer hover:border-[var(--mote-border-strong)] hover:bg-[var(--mote-surface-hover)]"
      >
        <span className="flex min-w-0 items-center gap-1.5 overflow-hidden whitespace-nowrap">
          <Activity
            size={11}
            className="shrink-0"
            style={{ color: hasUsage ? "var(--mote-accent)" : "var(--mote-text-tertiary)" }}
          />
          <span
            className="font-mono text-[11px] font-semibold leading-none tabular-nums"
            style={{ color: hasUsage ? "var(--mote-text-primary)" : "var(--mote-text-tertiary)" }}
          >
            {formatCurrencyAmount(costUsd, currency, fxRate)}
          </span>
          {!spentOnly && budgetUsd > 0 && (
            <span
              className="truncate font-mono text-[10px] leading-none tabular-nums"
              style={{ color: "var(--mote-text-tertiary)" }}
            >
              / {formatCurrencyAmount(budgetUsd, currency, fxRate)}
            </span>
          )}
        </span>

        <span className="flex shrink-0 items-center gap-1.5 whitespace-nowrap">
          {hitPct != null && hasUsage && (
            <span
              className="inline-flex items-center gap-0.5 font-mono text-[10px] font-semibold leading-none tabular-nums"
              style={{ color: cacheHitColor(hitPct) }}
            >
              <Zap size={9.5} className="shrink-0" />
              {hitPct.toFixed(1)}%
            </span>
          )}
          {summary && summary.totalTokens > 0 && (
            <span
              className="font-mono text-[10px] leading-none tabular-nums"
              style={{ color: "var(--mote-text-tertiary)" }}
            >
              {formatCompactTokens(summary.totalTokens)}
            </span>
          )}
          <ChevronRight
            size={12}
            className="shrink-0 opacity-60 transition-transform duration-150 group-hover:translate-x-0.5 group-hover:opacity-100"
            style={{ color: "var(--mote-text-secondary)" }}
          />
        </span>
      </button>
    </MoteTooltip>
  );
};
