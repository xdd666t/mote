import React from "react";
import {
  formatCompactNumber,
  formatCompactTokens,
  formatCurrencyAmount,
  type UsageDashboardResult,
} from "@mote/ai-sdk";
import { UsageHeatmapCard, UsageModelBreakdownCard, UsageSparkline } from "./UsageCharts";

export const UsageOverviewTab: React.FC<{
  readonly dashboard: UsageDashboardResult;
}> = ({ dashboard }) => {
  const { currency, fxRate } = dashboard;
  const reqSeries = dashboard.series.map((p) => p.requests);
  const tokSeries = dashboard.series.map((p) => p.tokens);
  const costSeries = dashboard.series.map((p) => p.costUsd);

  return (
    <div className="flex flex-col gap-4" data-testid="usage-overview-tab">
      {dashboard.capabilities.limitationNotice && (
        <div
          className="rounded-[12px] px-3.5 py-2.5 text-xs leading-5"
          style={{
            backgroundColor: "var(--mote-surface-subtle)",
            border: "1px solid var(--mote-border)",
            color: "var(--mote-text-secondary)",
          }}
        >
          {dashboard.capabilities.limitationNotice}
        </div>
      )}

      {/* 核心指标卡片 */}
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <div
          className="flex flex-col justify-between gap-2 rounded-[14px] p-3.5"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            总请求数
          </span>
          <div className="font-mono text-xl font-semibold tabular-nums">
            {dashboard.totalRequests.toLocaleString()}
          </div>
          <UsageSparkline values={reqSeries} idSuffix="req" />
        </div>

        <div
          className="flex flex-col justify-between gap-2 rounded-[14px] p-3.5"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            总 Token 消耗
          </span>
          <div className="font-mono text-xl font-semibold tabular-nums">
            {formatCompactTokens(dashboard.totalTokens)}
          </div>
          <UsageSparkline values={tokSeries} strokeColor="var(--mote-success)" idSuffix="tok" />
        </div>

        <div
          className="flex flex-col justify-between gap-2 rounded-[14px] p-3.5"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            估算费用 ({currency})
          </span>
          <div className="font-mono text-xl font-semibold tabular-nums">
            {formatCurrencyAmount(dashboard.costUsd ?? 0, currency, fxRate)}
          </div>
          <UsageSparkline values={costSeries} strokeColor="#d98a2b" idSuffix="cost" />
        </div>

        <div
          className="flex flex-col justify-between gap-2 rounded-[14px] p-3.5"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            {dashboard.creditsTotal != null && dashboard.creditsTotal > 0 ? "积分周期消耗" : "缓存命中率"}
          </span>
          {dashboard.creditsTotal != null && dashboard.creditsTotal > 0 ? (
            <div className="flex flex-col gap-0.5">
              <div className="font-mono text-xl font-semibold tabular-nums">
                {formatCompactNumber(dashboard.creditsUsed)} / {formatCompactNumber(dashboard.creditsTotal)}
              </div>
              {dashboard.dailyBurnCredits != null && dashboard.dailyBurnCredits > 0 && (
                <span className="font-mono text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                  日均 {dashboard.dailyBurnCredits.toFixed(1)}
                  {dashboard.estDaysLeft ? ` · 续航 ~${Math.round(dashboard.estDaysLeft)}天` : ""}
                </span>
              )}
            </div>
          ) : (
            <div className="flex flex-col gap-0.5">
              <div className="font-mono text-xl font-semibold tabular-nums">
                {dashboard.cacheHitPercent != null ? `${dashboard.cacheHitPercent.toFixed(1)}%` : "--"}
              </div>
              {dashboard.cacheSavingsUsd > 0 && (
                <span className="font-mono text-[11px]" style={{ color: "var(--mote-success)" }}>
                  省 {formatCurrencyAmount(dashboard.cacheSavingsUsd, currency, fxRate)}
                </span>
              )}
            </div>
          )}
        </div>
      </div>

      {/* 周期桶预算预测（由支持 BucketPrediction 的平台动态返回） */}
      {dashboard.bucketEstimates && dashboard.bucketEstimates.length > 0 && (
        <section
          className="flex flex-col gap-2.5 rounded-[14px] p-4"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <h3 className="text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
            配额窗口预算推算
          </h3>
          <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-3">
            {dashboard.bucketEstimates.map((b) => (
              <div
                key={b.bucketKey}
                className="flex flex-col gap-1 rounded-[10px] p-3 text-xs"
                style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="font-semibold">{b.label}</span>
                  <span className="font-mono text-[11px]" style={{ color: "var(--mote-accent)" }}>
                    余 {Math.round(b.remainingFraction * 100)}%
                  </span>
                </div>
                <div className="flex justify-between font-mono text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                  <span>本轮已耗 {formatCurrencyAmount(b.observedCostUsd, currency, fxRate)}</span>
                  <span>预测总额 {formatCurrencyAmount(b.predictedTotalUsd, currency, fxRate)}</span>
                </div>
              </div>
            ))}
          </div>
        </section>
      )}

      <UsageHeatmapCard cells={dashboard.heatmap} currency={currency} fxRate={fxRate} />
      <UsageModelBreakdownCard models={dashboard.models} currency={currency} fxRate={fxRate} />
    </div>
  );
};
