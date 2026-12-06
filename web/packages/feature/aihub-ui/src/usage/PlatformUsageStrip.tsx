import React from "react";
import { Activity, ChevronRight, Zap } from "lucide-react";
import type { AIPlatformId } from "../types";
import type { PlatformAccountUsageSummary } from "./types";
import {
  cacheHitColor,
  formatCycleShort,
  formatUsageMoney,
  formatUsageTokens,
  predictionSourceLabel,
} from "./formatters";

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

    const tipLines = [
      "Kiro 积分消耗快照（官方接口未暴露单次 Token 与缓存明细）",
      hasCr
        ? `当前周期已耗：${formatCrShort(usedCr)} / ${formatCrShort(totalCr)} Credits`
        : "尚未采集到 Kiro Credits 快照，请先刷新账号",
    ];
    if (burn != null && burn > 0) {
      tipLines.push(
        `估算日均消耗：${burn.toFixed(1)} Cr/天${daysLeft != null && daysLeft > 0 ? ` · 预计可用约 ${daysLeft.toFixed(0)} 天` : ""}`,
      );
    }
    tipLines.push("点击查看 Credits 燃尽趋势与每次刷新扣减流水");

    return (
      <button
        type="button"
        data-testid={resolvedTestId}
        title={tipLines.join("\n")}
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
              className="hidden font-mono text-[10px] leading-none tabular-nums sm:inline"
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
    );
  }

  // WorkBuddy 本地无 JSONL 日志时的诚实降级条
  const isNoLocalLogs = summary?.syncStatus === "no_local_logs" && (summary?.totalTokens ?? 0) === 0;
  if (isNoLocalLogs) {
    const usedCr = summary?.creditsUsed;
    const totCr = summary?.creditsTotal;
    const tipLines = [
      summary?.syncHint || "未在本机检测到含 usage 的本地 JSONL 会话日志",
      usedCr != null && totCr != null && totCr > 0
        ? `当前积分包累计已耗：${formatCrShort(usedCr)} / ${formatCrShort(totCr)} 积分`
        : "若后续产生本地会话 JSONL，将自动展示参考费用与缓存命中率",
      "点击打开用量统计与 429 日志诊断",
    ];
    return (
      <button
        type="button"
        data-testid={resolvedTestId}
        title={tipLines.join("\n")}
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

  const tooltipLines: string[] = [
    summary?.windowStatus === "active" && summary.windowResetMs
      ? `统计周期：${formatCycleShort(summary.windowStartMs)} - 现在（${formatCycleShort(summary.windowResetMs)} 重置）`
      : spentOnly
        ? "统计口径：近 7 天 API Key 本地会话消耗"
        : `统计口径：本轮${periodLabel}周期（未激活时按最近周期）`,
  ];
  if (hasUsage && summary) {
    const reqPart =
      summary.requestCount > 0
        ? `（${summary.requestCount} 次 · ${formatUsageTokens(summary.totalTokens)} Token）`
        : "（官方账单统计，点击可同步明细）";
    tooltipLines.push(`本轮费用：${formatUsageMoney(costUsd, currency, fxRate)}${reqPart}`);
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
    tooltipLines.push(`本轮暂无已记录消耗`);
  }
  if (!spentOnly) {
    tooltipLines.push(
      `${summary?.predictionSource === "official" ? "套餐总额" : `预测${periodLabel}`}：${predPrefix}${formatUsageMoney(predictedBudget, currency, fxRate, true)}（预估剩余 ${formatUsageMoney(remainingBudget, currency, fxRate, true)} · ${sourceDesc}）`,
    );
  }
  if (summary?.syncHint) {
    tooltipLines.push(summary.syncHint);
  }
  tooltipLines.push("点击打开统计详情浮窗（概览、请求明细、缓存分析与价格校准）");

  const needsCloudSyncBadge =
    !hasTokenUsage && (summary?.syncStatus === "cloud_unfetched" || summary?.syncStatus === "cloud_unavailable");

  return (
    <button
      type="button"
      data-testid={resolvedTestId}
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
            className="hidden font-mono text-[10px] leading-none tabular-nums sm:inline"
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
  );
};
