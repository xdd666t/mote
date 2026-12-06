import React from "react";
import { Activity, ChevronRight, Zap } from "lucide-react";
import type { AGAccountUsageSummary } from "./types";
import {
  cacheHitColor,
  formatCycleShort,
  formatUsageMoney,
  formatUsageTokens,
  predictionSourceLabel,
} from "./formatters";

export interface AntigravityUsageStripProps {
  readonly accountId: string;
  readonly tier: string;
  readonly summary?: AGAccountUsageSummary;
  readonly currency?: string;
  readonly fxRate?: number;
  readonly onOpenUsage?: () => void;
}

function priorWeeklyUsdFallback(tier: string): number {
  const u = tier.toUpperCase();
  if (u.includes("ULTRA") && u.includes("LITE")) return 600;
  if (u.includes("ULTRA")) return 2400;
  if (u.includes("PRO")) return 120;
  return 30;
}

export const AntigravityUsageStrip: React.FC<AntigravityUsageStripProps> = ({
  accountId,
  tier,
  summary,
  currency = "USD",
  fxRate = 1,
  onOpenUsage,
}) => {
  const hasUsage = Boolean(summary && summary.requestCount > 0);
  const costUsd = summary?.costUsd ?? 0;
  const predictedWeekly = summary?.predictedWeeklyUsd ?? priorWeeklyUsdFallback(tier);
  const remainingWeekly = summary?.remainingWeeklyUsd ?? predictedWeekly;
  const hitPct = summary?.cacheHitPercent;
  const predPrefix = summary?.predictionSource === "calibrated" ? "≈" : "~";
  const sourceDesc = summary
    ? predictionSourceLabel(summary.predictionSource, summary.predictionConfidence)
    : "套餐先验参考";

  const tooltipLines: string[] = [
    summary?.windowStatus === "active" && summary.windowResetMs
      ? `本轮周限额周期：${formatCycleShort(summary.windowStartMs)} - 现在（${formatCycleShort(summary.windowResetMs)} 重置）`
      : "统计口径：本轮周限额周期（未激活时按近 7 天）",
  ];
  if (hasUsage && summary) {
    tooltipLines.push(
      `本轮费用：${formatUsageMoney(costUsd, currency, fxRate)}（${summary.requestCount} 次请求 · ${formatUsageTokens(summary.totalTokens)} Token）`,
    );
    if (hitPct != null) {
      const saveText =
        summary.cacheSavingsUsd > 0
          ? ` · 缓存节省 ${formatUsageMoney(summary.cacheSavingsUsd, currency, fxRate)}`
          : "";
      tooltipLines.push(
        `缓存命中：${hitPct.toFixed(1)}%（缓存读取 ${formatUsageTokens(summary.cacheReadTokens)}${saveText}）`,
      );
    }
  } else {
    tooltipLines.push("本轮周限额周期暂无本地记录消耗");
  }
  tooltipLines.push(
    `预测周额度：${predPrefix}${formatUsageMoney(predictedWeekly, currency, fxRate, true)}（预估剩余 ${formatUsageMoney(remainingWeekly, currency, fxRate, true)} · ${sourceDesc}）`,
  );
  tooltipLines.push("点击打开统计详情浮窗（概览、请求明细、缓存分析与价格校准）");

  return (
    <button
      type="button"
      data-testid={`ag-usage-strip-${accountId}`}
      title={tooltipLines.join("\n")}
      onPointerDown={(e) => e.stopPropagation()}
      onClick={(e) => {
        e.stopPropagation();
        onOpenUsage?.();
      }}
      className="group mote-focus-ring flex h-7 w-full items-center justify-between gap-2 rounded-[9px] px-2.5 text-left transition-colors cursor-pointer"
      style={{
        backgroundColor: "var(--mote-surface-subtle)",
        border: "1px solid var(--mote-border)",
      }}
    >
      <span className="flex min-w-0 items-center gap-1.5 overflow-hidden whitespace-nowrap">
        <Activity
          size={11}
          className="shrink-0 transition-colors"
          style={{ color: hasUsage ? "var(--mote-accent)" : "var(--mote-text-tertiary)" }}
        />
        {hasUsage ? (
          <>
            <span
              className="font-mono text-[11px] font-semibold leading-none tabular-nums"
              style={{ color: "var(--mote-text-primary)" }}
            >
              {formatUsageMoney(costUsd, currency, fxRate)}
            </span>
            <span
              className="truncate font-mono text-[10px] leading-none tabular-nums"
              style={{ color: "var(--mote-text-tertiary)" }}
            >
              / {predPrefix}
              {formatUsageMoney(predictedWeekly, currency, fxRate, true)}
            </span>
          </>
        ) : (
          <span
            className="truncate font-mono text-[10px] leading-none tabular-nums"
            style={{ color: "var(--mote-text-tertiary)" }}
          >
            本轮 {formatUsageMoney(0, currency, fxRate)} · 周额 {predPrefix}
            {formatUsageMoney(predictedWeekly, currency, fxRate, true)}
          </span>
        )}
      </span>

      <span className="flex shrink-0 items-center gap-1.5 whitespace-nowrap">
        {hasUsage && hitPct != null && (
          <span
            className="inline-flex items-center gap-0.5 font-mono text-[10px] font-semibold leading-none tabular-nums"
            style={{ color: cacheHitColor(hitPct) }}
          >
            <Zap size={9.5} className="shrink-0" />
            {hitPct.toFixed(1)}%
          </span>
        )}
        {hasUsage && summary && summary.totalTokens > 0 && (
          <span
            className="hidden font-mono text-[10px] leading-none tabular-nums sm:inline"
            style={{ color: "var(--mote-text-tertiary)" }}
          >
            {formatUsageTokens(summary.totalTokens)}
          </span>
        )}
        <ChevronRight
          size={12}
          className="shrink-0 opacity-60 transition-transform duration-150 group-hover:translate-x-0.5 group-hover:opacity-100"
          style={{ color: "var(--mote-text-secondary)" }}
        />
      </span>
    </button>
  );
};
