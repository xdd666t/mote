import React from "react";
import { ArrowUpRight, Coins, Layers, Repeat, X } from "lucide-react";
import { maskIdentity } from "@mote/aihub-core";
import type { AGUsageDashboardResult, AGUsageDatePreset, PlatformUsageDashboardResult } from "@mote/aihub-core";
import {
  cacheHitColor,
  formatCycleShort,
  formatTtftShort,
  formatUsageDateTime,
  formatUsageMoney,
  formatUsageTokens,
} from "@mote/aihub-core";
import {
  ModelDistributionPair,
  ModelHealthTimelineCard,
  UsageHeatmapCard,
  UsageSparkline,
  modelChartColor,
} from "./UsageCharts";

export interface UsageOverviewTabProps {
  readonly dashboard: AGUsageDashboardResult | PlatformUsageDashboardResult | null;
  readonly loading: boolean;
  readonly preset: AGUsageDatePreset;
  readonly accountEmail: string;
  readonly modelFilter: string;
  readonly privacyMode: boolean;
  readonly platformLabel?: string;
  readonly periodPresetLabel?: string;
  readonly hasErrorEvents?: boolean;
  readonly onChangePreset: (preset: AGUsageDatePreset) => void;
  readonly onChangeAccount: (email: string) => void;
  readonly onToggleModelFilter: (modelId: string) => void;
  readonly onDrillDown: (opts: { tab: "requests" | "errors"; modelGroup?: string }) => void;
}

const PresetOptions: readonly { readonly id: AGUsageDatePreset; readonly label: string }[] = [
  { id: "weeklyQuota", label: "本轮周限额内用量" },
  { id: "today", label: "今日" },
  { id: "24h", label: "近 24 小时" },
  { id: "yesterday", label: "昨日" },
  { id: "week", label: "本周" },
  { id: "30d", label: "近 30 天" },
  { id: "all", label: "全部记录" },
];

export const UsageOverviewTab: React.FC<UsageOverviewTabProps> = ({
  dashboard,
  loading,
  preset,
  accountEmail,
  modelFilter,
  privacyMode,
  platformLabel = "Antigravity",
  periodPresetLabel = "本轮周限额内用量",
  hasErrorEvents = true,
  onChangePreset,
  onChangeAccount,
  onToggleModelFilter,
  onDrillDown,
}) => {
  if (loading && !dashboard) {
    return (
      <div className="flex flex-col gap-3">
        <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
          {[0, 1, 2].map((i) => (
            <div
              key={i}
              className="h-[138px] animate-pulse rounded-[12px]"
              style={{ backgroundColor: "var(--mote-surface-subtle)" }}
            />
          ))}
        </div>
        <div className="h-[154px] animate-pulse rounded-[12px]" style={{ backgroundColor: "var(--mote-surface-subtle)" }} />
      </div>
    );
  }

  if (!dashboard || !Array.isArray(dashboard.models)) {
    return (
      <div className="py-12 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
        尚未加载到 {platformLabel} 用量记录
      </div>
    );
  }

  const currency = dashboard.currency || "USD";
  const fxRate = dashboard.fxRate || 1;
  const totalIn = dashboard.inputTokens + dashboard.cacheReadTokens;
  const accounts = dashboard.availableAccounts ?? [];

  const rangeHint = (() => {
    if (preset === "weeklyQuota") {
      if (dashboard.rangeStatus === "active" && dashboard.rangeResetMs) {
        return `${formatUsageDateTime(dashboard.rangeStartMs, false)} - 现在 (${formatCycleShort(dashboard.rangeResetMs)} 重置)`;
      }
      if (dashboard.rangeStatus === "unstarted") return "本轮周限额尚未开始消耗（剩余 100%）";
      if (dashboard.rangeStatus === "expired") return "本轮周限额已到重置时间，等待最新刷新";
      return "最近 7 天（未读取到周限额重置时间）";
    }
    if (preset === "all") return "全部历史记录";
    return `${formatUsageDateTime(dashboard.rangeStartMs, false)} - ${formatUsageDateTime(dashboard.rangeEndMs, false)}`;
  })();

  const activeModels = dashboard.models.filter((m) => m.requests > 0);

  return (
    <div className="flex flex-col gap-3.5">
      {/* 顶部时间与账号筛选栏 */}
      <div className="flex flex-wrap items-center gap-2">
        <select
          aria-label="时间范围"
          data-testid="ag-usage-preset-select"
          value={preset}
          onChange={(e) => onChangePreset(e.target.value as AGUsageDatePreset)}
          className="mote-focus-ring h-8 rounded-[9px] px-2.5 text-xs font-medium cursor-pointer"
          style={{
            backgroundColor: "var(--mote-surface)",
            color: "var(--mote-text-primary)",
            border: "1px solid var(--mote-border)",
          }}
        >
          {PresetOptions.map((opt) => (
            <option key={opt.id} value={opt.id}>
              {opt.id === "weeklyQuota" ? periodPresetLabel : opt.label}
            </option>
          ))}
        </select>

        <select
          aria-label="筛选账号"
          data-testid="ag-usage-account-select"
          value={accountEmail || dashboard.selectedAccount || "all"}
          onChange={(e) => onChangeAccount(e.target.value)}
          className="mote-focus-ring h-8 max-w-[240px] rounded-[9px] px-2.5 text-xs font-medium cursor-pointer"
          style={{
            backgroundColor: "var(--mote-surface)",
            color: "var(--mote-text-primary)",
            border: "1px solid var(--mote-border)",
          }}
        >
          <option value="all">全部账号</option>
          {accounts.map((email) => (
            <option key={email} value={email}>
              {maskIdentity(email, privacyMode)}
            </option>
          ))}
          {dashboard.hasUnattributed && <option value="__unattributed__">历史未归属</option>}
        </select>

        <span className="font-mono text-[11px] tabular-nums" style={{ color: "var(--mote-text-tertiary)" }}>
          {rangeHint}
        </span>

        {modelFilter && (
          <span
            className="inline-flex h-7 items-center gap-1.5 rounded-full px-2.5 text-[11px] font-medium"
            style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
          >
            <span>模型：{modelFilter}</span>
            <button
              type="button"
              onClick={() => onToggleModelFilter(modelFilter)}
              className="inline-flex h-4 w-4 items-center justify-center rounded-full cursor-pointer hover:bg-black/10"
              aria-label="清除模型筛选"
            >
              <X size={10} />
            </button>
          </span>
        )}
      </div>

      {/* 三大核心 KPI 卡片（图二风格精修） */}
      <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
        <div
          data-testid="ag-usage-kpi-requests"
          className="flex flex-col justify-between gap-2 rounded-[12px] p-4"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-start justify-between gap-2">
            <div>
              <div className="text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                请求次数
              </div>
              <div className="mt-1 font-mono text-[26px] font-bold leading-none tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
                {dashboard.totalRequests.toLocaleString("en-US")}
              </div>
            </div>
            <span
              className="inline-flex h-7 w-7 items-center justify-center rounded-[8px]"
              style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
            >
              <Repeat size={14} />
            </span>
          </div>
          <div className="flex flex-wrap items-center gap-2.5 text-[11px]">
            <span className="inline-flex items-center gap-1" style={{ color: "var(--mote-success)" }}>
              <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: "var(--mote-success)" }} />
              {dashboard.successCount} 成功
            </span>
            {dashboard.errorCount > 0 ? (
              hasErrorEvents ? (
                <button
                  type="button"
                  onClick={() => onDrillDown({ tab: "errors" })}
                  className="inline-flex items-center gap-1 underline-offset-2 hover:underline cursor-pointer"
                  style={{ color: "var(--mote-danger)" }}
                >
                  <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: "var(--mote-danger)" }} />
                  {dashboard.errorCount} 错误
                </button>
              ) : (
                <span className="inline-flex items-center gap-1" style={{ color: "var(--mote-danger)" }}>
                  <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: "var(--mote-danger)" }} />
                  {dashboard.errorCount} 错误
                </span>
              )
            ) : (
              <span className="inline-flex items-center gap-1" style={{ color: "var(--mote-text-tertiary)" }}>
                0 错误
              </span>
            )}
            {dashboard.retryErrorCount > 0 && (
              <span style={{ color: "var(--mote-warning)" }}>{dashboard.retryErrorCount} 重试错误</span>
            )}
          </div>
          <UsageSparkline values={dashboard.series.map((p) => p.requests)} idSuffix="req" />
        </div>

        <div
          data-testid="ag-usage-kpi-tokens"
          className="flex flex-col justify-between gap-2 rounded-[12px] p-4"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-start justify-between gap-2">
            <div>
              <div className="text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                累计 Token
              </div>
              <div className="mt-1 font-mono text-[26px] font-bold leading-none tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
                {formatUsageTokens(dashboard.totalTokens)}
              </div>
            </div>
            <span
              className="inline-flex h-7 w-7 items-center justify-center rounded-[8px]"
              style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
            >
              <Layers size={14} />
            </span>
          </div>
          <div className="flex flex-col gap-0.5 text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
            <span className="font-mono tabular-nums">
              {formatUsageTokens(totalIn)} 输入 / {formatUsageTokens(dashboard.outputTokens)} 输出
            </span>
            {dashboard.cacheHitPercent != null && (
              <span>
                缓存命中{" "}
                <strong className="font-mono tabular-nums" style={{ color: cacheHitColor(dashboard.cacheHitPercent) }}>
                  {dashboard.cacheHitPercent.toFixed(1)}%
                </strong>{" "}
                <span className="font-mono tabular-nums" style={{ color: "var(--mote-text-tertiary)" }}>
                  ({formatUsageTokens(dashboard.cacheReadTokens)})
                </span>
              </span>
            )}
          </div>
          <UsageSparkline values={dashboard.series.map((p) => p.tokens)} strokeColor="#10B981" idSuffix="tok" />
        </div>

        <div
          data-testid="ag-usage-kpi-cost"
          className="flex flex-col justify-between gap-2 rounded-[12px] p-4"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-start justify-between gap-2">
            <div>
              <div className="text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                参考费用
              </div>
              <div className="mt-1 font-mono text-[26px] font-bold leading-none tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
                {formatUsageMoney(dashboard.costUsd ?? 0, currency, fxRate)}
              </div>
            </div>
            <span
              className="inline-flex h-7 w-7 items-center justify-center rounded-[8px]"
              style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
            >
              <Coins size={14} />
            </span>
          </div>
          <div className="flex flex-col gap-0.5 text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
            <span className="font-mono tabular-nums">
              单次均价 {dashboard.avgCostUsd != null ? formatUsageMoney(dashboard.avgCostUsd, currency, fxRate) : "-"}
            </span>
            {dashboard.cacheSavingsUsd > 0 && (
              <span className="font-mono tabular-nums" style={{ color: "var(--mote-success)" }}>
                缓存约省 {formatUsageMoney(dashboard.cacheSavingsUsd, currency, fxRate)}
              </span>
            )}
          </div>
          <UsageSparkline values={dashboard.series.map((p) => p.costUsd)} strokeColor="#8B5CF6" idSuffix="cost" />
        </div>
      </div>

      {/* 371 格用量热力图 */}
      <UsageHeatmapCard cells={dashboard.heatmap} currency={currency} fxRate={fxRate} />

      {/* 32 格模型健康时间线 */}
      <ModelHealthTimelineCard
        models={dashboard.models}
        totalSuccess={dashboard.successCount}
        totalErrors={dashboard.errorCount}
      />

      {/* 模型分布双环图 */}
      <ModelDistributionPair
        models={dashboard.models}
        totalTokens={dashboard.totalTokens}
        totalCostUsd={dashboard.costUsd ?? null}
        currency={currency}
        fxRate={fxRate}
        selectedModel={modelFilter}
        onSelectModel={onToggleModelFilter}
      />

      {/* 模型明细统计表 */}
      <div
        className="overflow-hidden rounded-[12px]"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      >
        <div
          className="flex items-center justify-between px-4 py-2.5"
          style={{ borderBottom: "1px solid var(--mote-border)" }}
        >
          <span className="text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
            模型数据明细
          </span>
          <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            点击任意行可下钻筛选请求事件
          </span>
        </div>
        {activeModels.length === 0 ? (
          <div className="py-6 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            此时间范围内暂无模型明细
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full border-collapse text-left text-xs">
              <thead>
                <tr
                  className="h-9 text-[11px] font-medium"
                  style={{ color: "var(--mote-text-tertiary)", borderBottom: "1px solid var(--mote-border)" }}
                >
                  <th className="px-4 font-medium">模型</th>
                  <th className="px-3 text-right font-medium">请求</th>
                  <th className="px-3 text-right font-medium">Token</th>
                  <th className="px-3 text-right font-medium">缓存命中</th>
                  <th className="px-3 text-right font-medium">费用</th>
                  <th className="px-3 text-right font-medium">平均首字</th>
                  <th className="px-3 text-right font-medium">平均速度</th>
                  <th className="px-4 text-right font-medium">峰值速度</th>
                </tr>
              </thead>
              <tbody>
                {activeModels.map((m, idx) => (
                  <tr
                    key={m.id || idx}
                    onClick={() => onDrillDown({ tab: "requests", modelGroup: m.id })}
                    className="h-10 cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
                    style={{ borderBottom: "1px solid var(--mote-border)" }}
                  >
                    <td className="px-4 font-mono font-medium" style={{ color: "var(--mote-text-primary)" }}>
                      <span className="inline-flex items-center gap-2">
                        <span className="h-2 w-2 rounded-full" style={{ backgroundColor: modelChartColor(idx) }} />
                        <span>{m.id || "未知模型"}</span>
                        <ArrowUpRight size={11} className="opacity-45" />
                      </span>
                    </td>
                    <td className="px-3 text-right font-mono tabular-nums" style={{ color: "var(--mote-text-secondary)" }}>
                      {m.requests}
                    </td>
                    <td className="px-3 text-right font-mono tabular-nums" style={{ color: "var(--mote-text-secondary)" }}>
                      {formatUsageTokens(m.tokens)}
                    </td>
                    <td className="px-3 text-right font-mono font-semibold tabular-nums" style={{ color: cacheHitColor(m.cacheHitPercent) }}>
                      {m.cacheHitPercent != null ? `${m.cacheHitPercent.toFixed(1)}%` : "-"}
                    </td>
                    <td className="px-3 text-right font-mono font-medium tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
                      {m.costUsd != null ? formatUsageMoney(m.costUsd, currency, fxRate) : "-"}
                    </td>
                    <td className="px-3 text-right font-mono tabular-nums" style={{ color: "var(--mote-text-secondary)" }}>
                      {formatTtftShort(m.avgTtftMs)}
                    </td>
                    <td className="px-3 text-right font-mono tabular-nums" style={{ color: "var(--mote-text-secondary)" }}>
                      {m.avgTps != null ? `${m.avgTps.toFixed(1)} tok/s` : "-"}
                    </td>
                    <td className="px-4 text-right font-mono tabular-nums" style={{ color: "var(--mote-text-tertiary)" }}>
                      {m.peakTps != null ? `${m.peakTps.toFixed(1)} tok/s` : "-"}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </div>
  );
};
