import React from "react";
import { Activity, ChevronRight, Zap } from "lucide-react";
import { MoteTooltip } from "@mote/core-design-system";
import type { AIPlatformId } from "@mote/aihub-core";
import type { PlatformAccountUsageSummary } from "@mote/aihub-core";
import {
  cacheHitColor,
  formatCycleShort,
  formatUsageMoney,
  formatUsageTokens,
  predictionSourceLabel,
} from "@mote/aihub-core";

export interface PlatformUsageStripProps {
  readonly platform: AIPlatformId;
  readonly accountId: string;
  readonly tier?: string;
  readonly summary?: PlatformAccountUsageSummary;
  readonly currency?: string;
  readonly fxRate?: number;
  readonly testId?: string;
  readonly onOpenUsage?: () => void;
}

function priorBudgetFallback(platform: AIPlatformId, tier: string): number {
  const u = (tier || "").toUpperCase();
  if (platform === "antigravity") {
    if (u.includes("ULTRA") && u.includes("LITE")) return 600;
    if (u.includes("ULTRA")) return 2400;
    if (u.includes("PRO")) return 120;
    return 30;
  }
  if (platform === "codex") {
    if (u.includes("PRO")) return 1200;
    if (u.includes("TEAM") || u.includes("BUSINESS")) return 240;
    if (u.includes("PLUS") || u.includes("EDU")) return 120;
    return 25;
  }
  if (platform === "cursor") {
    if (u.includes("ULTRA")) return 200;
    if (u.includes("PRO_PLUS") || u.includes("PRO+")) return 60;
    if (u.includes("PRO")) return 20;
    return 10;
  }
  if (platform === "qoder") {
    if (u.includes("ULTRA") || u.includes("MAX")) return 150;
    if (u.includes("PRO")) return 60;
    return 15;
  }
  if (platform === "trae") {
    if (u.includes("ULTRA")) return 120;
    if (u.includes("PRO") || u.includes("SOLO")) return 40;
    return 10;
  }
  if (platform === "workbuddy") {
    if (u.includes("ENTERPRISE") || u.includes("FLAGSHIP")) return 120;
    if (u.includes("PRO")) return 45;
    return 15;
  }
  return 30;
}

function defaultPeriodLabel(platform: AIPlatformId): string {
  if (platform === "antigravity" || platform === "codex") return "周额";
  if (platform === "cursor") return "月额";
  if (platform === "kiro") return "积分";
  return "周期";
}

function formatCrShort(v: number | null | undefined): string {
  if (v == null || !Number.isFinite(v)) return "0";
  if (Math.abs(v) >= 1000) return `${(v / 1000).toFixed(1)}K`;
  if (Math.abs(v - Math.round(v)) < 0.05) return String(Math.round(v));
  return v.toFixed(1);
}

function TooltipMetricRow({
  label,
  value,
  sub,
  valueColor,
}: {
  readonly label: string;
  readonly value: React.ReactNode;
  readonly sub?: React.ReactNode;
  readonly valueColor?: string;
}) {
  return (
    <div className="flex items-baseline justify-between gap-3">
      <span className="shrink-0 text-[10.5px]" style={{ color: "var(--mote-text-tertiary)" }}>
        {label}
      </span>
      <span className="flex min-w-0 items-baseline justify-end gap-1.5 text-right font-mono tabular-nums">
        <span
          className="text-[11px] font-semibold"
          style={{ color: valueColor ?? "var(--mote-text-primary)" }}
        >
          {value}
        </span>
        {sub ? (
          <span className="truncate text-[10px]" style={{ color: "var(--mote-text-secondary)" }}>
            {sub}
          </span>
        ) : null}
      </span>
    </div>
  );
}

function TooltipCardFooter({
  hint,
  cta = "详情",
}: {
  readonly hint: string;
  readonly cta?: string;
}) {
  return (
    <div
      className="mt-0.5 flex items-center justify-between gap-2 pt-1.5 text-[10px]"
      style={{ borderTop: "1px solid var(--mote-border)" }}
    >
      <span className="truncate" style={{ color: "var(--mote-text-tertiary)" }}>
        {hint}
      </span>
      <span
        className="inline-flex shrink-0 items-center gap-0.5 font-medium"
        style={{ color: "var(--mote-accent)" }}
      >
        <span>{cta}</span>
        <ChevronRight size={10} />
      </span>
    </div>
  );
}

export const PlatformUsageStrip: React.FC<PlatformUsageStripProps> = ({
  platform,
  accountId,
  tier = "FREE",
  summary,
  currency = "USD",
  fxRate = 1,
  testId,
  onOpenUsage,
}) => {
  const metricMode = summary?.metricMode || (platform === "kiro" ? "credits_ledger" : "usd_budget");
  const periodLabel = summary?.periodLabel || defaultPeriodLabel(platform);
  const resolvedTestId = testId || `${platform}-usage-strip-${accountId}`;

  // Kiro 诚实模式：Credits 快照燃尽趋势条
  if (metricMode === "credits_ledger") {
    const hasCr = summary?.creditsTotal != null && summary.creditsTotal > 0;
    const usedCr = summary?.creditsUsed ?? 0;
    const totalCr = summary?.creditsTotal ?? 0;
    const burn = summary?.dailyBurnCredits;
    const daysLeft = summary?.estDaysLeft;

    const tooltipContent = (
      <div className="flex min-w-[236px] flex-col gap-1.5">
        <div className="flex items-center justify-between gap-2">
          <span className="text-[11px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
            Kiro 积分消耗快照
          </span>
          <span
            className="rounded-[5px] px-1.5 py-[1px] font-mono text-[9.5px] font-medium"
            style={{
              backgroundColor: "var(--mote-surface-subtle)",
              color: "var(--mote-text-secondary)",
              border: "1px solid var(--mote-border)",
            }}
          >
            Credits
          </span>
        </div>
        <div className="flex flex-col gap-1">
          <TooltipMetricRow
            label="当前周期已耗"
            value={hasCr ? `${formatCrShort(usedCr)} / ${formatCrShort(totalCr)} Cr` : "待刷新采集"}
            valueColor={hasCr ? "var(--mote-text-primary)" : "var(--mote-text-tertiary)"}
          />
          {burn != null && burn > 0 && (
            <TooltipMetricRow
              label="估算日均消耗"
              value={`${burn.toFixed(1)} Cr/天`}
              sub={daysLeft != null && daysLeft > 0 ? `约可用 ${Math.round(daysLeft)} 天` : undefined}
            />
          )}
        </div>
        <div className="text-[10px] leading-[1.4]" style={{ color: "var(--mote-text-tertiary)" }}>
          官方接口未暴露单次 Token 与缓存明细
        </div>
        <TooltipCardFooter hint="查看 Credits 燃尽趋势与扣减流水" />
      </div>
    );

    return (
      <MoteTooltip
        variant="card"
        content={tooltipContent}
        maxWidth="min(296px, calc(100vw - 16px))"
        testId={`${resolvedTestId}-tooltip`}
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
              className="shrink-0 transition-colors"
              style={{ color: hasCr && usedCr > 0 ? "var(--mote-accent)" : "var(--mote-text-tertiary)" }}
            />
            {hasCr ? (
              <>
                <span
                  className="font-mono text-[11px] font-semibold leading-none tabular-nums"
                  style={{ color: "var(--mote-text-primary)" }}
                >
                  {formatCrShort(usedCr)} Cr
                </span>
                <span
                  className="truncate font-mono text-[10px] leading-none tabular-nums"
                  style={{ color: "var(--mote-text-tertiary)" }}
                >
                  / {formatCrShort(totalCr)}
                </span>
              </>
            ) : (
              <span
                className="truncate font-mono text-[10px] leading-none tabular-nums"
                style={{ color: "var(--mote-text-tertiary)" }}
              >
                积分快照 · 待刷新记录
              </span>
            )}
          </span>

          <span className="flex shrink-0 items-center gap-1.5 whitespace-nowrap">
            {burn != null && burn > 0 && (
              <span
                className="font-mono text-[10px] font-medium leading-none tabular-nums"
                style={{ color: "var(--mote-text-secondary)" }}
              >
                日均 {burn.toFixed(1)}
              </span>
            )}
            {daysLeft != null && daysLeft > 0 && (
              <span
                className="font-mono text-[10px] leading-none tabular-nums"
                style={{ color: "var(--mote-text-tertiary)" }}
              >
                ~{Math.round(daysLeft)}天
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
  }

  // WorkBuddy 本地无 JSONL 日志时的诚实降级条
  const isNoLocalLogs = summary?.syncStatus === "no_local_logs" && (summary?.totalTokens ?? 0) === 0;
  if (isNoLocalLogs) {
    const usedCr = summary?.creditsUsed;
    const totCr = summary?.creditsTotal;
    const tooltipContent = (
      <div className="flex min-w-[236px] flex-col gap-1.5">
        <div className="flex items-center justify-between gap-2">
          <span className="text-[11px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
            本地用量状态
          </span>
          <span
            className="rounded-[5px] px-1.5 py-[1px] text-[9.5px] font-medium"
            style={{
              backgroundColor: "var(--mote-surface-subtle)",
              color: "var(--mote-text-tertiary)",
              border: "1px solid var(--mote-border)",
            }}
          >
            暂无日志
          </span>
        </div>
        {usedCr != null && totCr != null && totCr > 0 && (
          <TooltipMetricRow
            label="积分包累计已耗"
            value={`${formatCrShort(usedCr)} / ${formatCrShort(totCr)} 积分`}
          />
        )}
        <div className="text-[10.5px] leading-[1.45]" style={{ color: "var(--mote-text-secondary)" }}>
          {summary?.syncHint || "未在本机检测到含 usage 的本地 JSONL 会话日志"}
        </div>
        <TooltipCardFooter hint="打开用量统计与 429 日志诊断" cta="诊断" />
      </div>
    );
    return (
      <MoteTooltip
        variant="card"
        content={tooltipContent}
        maxWidth="min(296px, calc(100vw - 16px))"
        testId={`${resolvedTestId}-tooltip`}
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
            <Activity size={11} className="shrink-0" style={{ color: "var(--mote-text-tertiary)" }} />
            <span
              className="truncate font-mono text-[10px] leading-none tabular-nums"
              style={{ color: "var(--mote-text-tertiary)" }}
            >
              {usedCr != null && totCr != null && totCr > 0
                ? `已耗 ${formatCrShort(usedCr)} / ${formatCrShort(totCr)} 积分`
                : "暂无本地 Token 日志"}
            </span>
          </span>
          <span className="flex shrink-0 items-center gap-1 whitespace-nowrap">
            <span className="font-mono text-[10px] leading-none" style={{ color: "var(--mote-text-tertiary)" }}>
              查看诊断
            </span>
            <ChevronRight
              size={12}
              className="shrink-0 opacity-60 transition-transform duration-150 group-hover:translate-x-0.5 group-hover:opacity-100"
              style={{ color: "var(--mote-text-secondary)" }}
            />
          </span>
        </button>
      </MoteTooltip>
    );
  }

  // 标准费用 + 周期预测（Antigravity / Codex / Trae / Qoder / Cursor / WorkBuddy 有日志）
  const spentOnly = metricMode === "usd_spent_only";
  const costUsd = summary?.costUsd ?? 0;
  const hasTokenUsage = Boolean(summary && summary.requestCount > 0);
  const hasOfficialSpend = summary?.officialCostUsd != null && summary.officialCostUsd > 0;
  const hasUsage = hasTokenUsage || hasOfficialSpend;
  const predictedBudget = summary?.predictedWeeklyUsd ?? priorBudgetFallback(platform, tier);
  const remainingBudget = summary?.remainingWeeklyUsd ?? predictedBudget;
  const hitPct = summary?.cacheHitPercent;
  const predPrefix =
    summary?.predictionSource === "official"
      ? ""
      : summary?.predictionSource === "calibrated"
        ? "≈"
        : "~";
  const sourceDesc =
    summary?.predictionSource === "official"
      ? "官方账单额度"
      : summary
        ? predictionSourceLabel(summary.predictionSource, summary.predictionConfidence)
        : "套餐先验参考";

  const hasActiveWindow = Boolean(summary?.windowStatus === "active" && summary.windowResetMs);
  const periodTitle = hasActiveWindow
    ? `本轮${periodLabel}统计`
    : spentOnly
      ? "近 7 天本地消耗"
      : `本轮${periodLabel}参考`;

  const tooltipContent = (
    <div className="flex min-w-[248px] flex-col gap-1.5">
      <div className="flex items-center justify-between gap-2">
        <span className="text-[11px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
          {periodTitle}
        </span>
        {hasActiveWindow && summary?.windowResetMs ? (
          <span
            className="shrink-0 rounded-[5px] px-1.5 py-[1px] font-mono text-[9.5px] font-medium tabular-nums"
            style={{
              backgroundColor: "var(--mote-surface-subtle)",
              color: "var(--mote-text-secondary)",
              border: "1px solid var(--mote-border)",
            }}
          >
            {formatCycleShort(summary.windowResetMs)} 重置
          </span>
        ) : (
          <span
            className="shrink-0 rounded-[5px] px-1.5 py-[1px] text-[9.5px] font-medium"
            style={{
              backgroundColor: "var(--mote-surface-subtle)",
              color: "var(--mote-text-tertiary)",
              border: "1px solid var(--mote-border)",
            }}
          >
            {sourceDesc}
          </span>
        )}
      </div>

      {hasActiveWindow && summary?.windowStartMs ? (
        <div
          className="-mt-0.5 font-mono text-[10px] tabular-nums"
          style={{ color: "var(--mote-text-tertiary)" }}
        >
          {formatCycleShort(summary.windowStartMs)} — 现在
        </div>
      ) : null}

      <div className="flex flex-col gap-1">
        {hasUsage && summary ? (
          <TooltipMetricRow
            label="本轮费用"
            value={formatUsageMoney(costUsd, currency, fxRate)}
            sub={
              summary.requestCount > 0
                ? `${summary.requestCount} 次 · ${formatUsageTokens(summary.totalTokens)}`
                : "官方账单"
            }
          />
        ) : (
          <TooltipMetricRow
            label="本轮费用"
            value="暂无消耗"
            valueColor="var(--mote-text-tertiary)"
          />
        )}

        {hasUsage && summary && hitPct != null && (
          <TooltipMetricRow
            label="缓存命中"
            value={`${hitPct.toFixed(1)}%`}
            valueColor={cacheHitColor(hitPct)}
            sub={
              summary.cacheSavingsUsd > 0
                ? `读 ${formatUsageTokens(summary.cacheReadTokens)} · 省 ${formatUsageMoney(summary.cacheSavingsUsd, currency, fxRate)}`
                : `读 ${formatUsageTokens(summary.cacheReadTokens)}`
            }
          />
        )}

        {!spentOnly && (
          <TooltipMetricRow
            label={summary?.predictionSource === "official" ? "套餐总额" : `预测${periodLabel}`}
            value={`${predPrefix}${formatUsageMoney(predictedBudget, currency, fxRate, true)}`}
            sub={`余 ${formatUsageMoney(remainingBudget, currency, fxRate, true)}${hasActiveWindow ? ` · ${sourceDesc}` : ""}`}
          />
        )}
      </div>

      {summary?.syncHint ? (
        <div className="text-[10px] leading-[1.4]" style={{ color: "var(--mote-text-tertiary)" }}>
          {summary.syncHint}
        </div>
      ) : null}

      <TooltipCardFooter hint="概览、请求明细、缓存分析与价格校准" />
    </div>
  );

  const needsCloudSyncBadge =
    !hasTokenUsage && (summary?.syncStatus === "cloud_unfetched" || summary?.syncStatus === "cloud_unavailable");

  return (
    <MoteTooltip
      variant="card"
      content={tooltipContent}
      maxWidth="min(312px, calc(100vw - 16px))"
      testId={`${resolvedTestId}-tooltip`}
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
              {!spentOnly ? (
                <span
                  className="truncate font-mono text-[10px] leading-none tabular-nums"
                  style={{ color: "var(--mote-text-tertiary)" }}
                >
                  / {predPrefix}
                  {formatUsageMoney(predictedBudget, currency, fxRate, true)}
                </span>
              ) : (
                <span
                  className="truncate font-mono text-[10px] leading-none"
                  style={{ color: "var(--mote-text-tertiary)" }}
                >
                  · {periodLabel}
                </span>
              )}
            </>
          ) : (
            <span
              className="truncate font-mono text-[10px] leading-none tabular-nums"
              style={{ color: "var(--mote-text-tertiary)" }}
            >
              {spentOnly
                ? `${periodLabel} ${formatUsageMoney(0, currency, fxRate)}`
                : `本轮 ${formatUsageMoney(0, currency, fxRate)} · ${periodLabel} ${predPrefix}${formatUsageMoney(predictedBudget, currency, fxRate, true)}`}
            </span>
          )}
        </span>

        <span className="flex shrink-0 items-center gap-1.5 whitespace-nowrap">
          {hasTokenUsage && hitPct != null && (
            <span
              className="inline-flex items-center gap-0.5 font-mono text-[10px] font-semibold leading-none tabular-nums"
              style={{ color: cacheHitColor(hitPct) }}
            >
              <Zap size={9.5} className="shrink-0" />
              {hitPct.toFixed(1)}%
            </span>
          )}
          {hasTokenUsage && summary && summary.totalTokens > 0 && (
            <span
              className="font-mono text-[10px] leading-none tabular-nums"
              style={{ color: "var(--mote-text-tertiary)" }}
            >
              {formatUsageTokens(summary.totalTokens)}
            </span>
          )}
          {needsCloudSyncBadge && (
            <span
              className="font-mono text-[10px] leading-none"
              style={{ color: "var(--mote-text-tertiary)" }}
            >
              同步明细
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
