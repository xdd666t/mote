import React, { useMemo, useState } from "react";
import type { AGHeatmapCell, AGModelStat } from "@mote/aihub-core";
import { formatCycleShort, formatUsageMoney, formatUsageTokens } from "@mote/aihub-core";

const ChartPalette = [
  "var(--mote-accent)",
  "#10B981",
  "#F59E0B",
  "#8B5CF6",
  "#06B6D4",
  "#64748B",
] as const;

export function modelChartColor(index: number): string {
  return ChartPalette[index % ChartPalette.length];
}

export const UsageSparkline: React.FC<{
  readonly values: readonly number[];
  readonly strokeColor?: string;
  readonly idSuffix: string;
}> = ({ values, strokeColor = "var(--mote-accent)", idSuffix }) => {
  const width = 240;
  const height = 38;
  const padY = 4;

  const { linePath, areaPath, hasData } = useMemo(() => {
    if (values.length === 0) {
      return { linePath: "", areaPath: "", hasData: false };
    }
    const maxVal = Math.max(...values, 0);
    if (maxVal <= 0) {
      const y = height - padY;
      return {
        linePath: `M 0 ${y} L ${width} ${y}`,
        areaPath: "",
        hasData: false,
      };
    }
    const stepX = values.length > 1 ? width / (values.length - 1) : width;
    const pts = values.map((v, idx) => {
      const x = Number((idx * stepX).toFixed(2));
      const ratio = Math.max(0, Math.min(1, v / maxVal));
      const y = Number((height - padY - ratio * (height - padY * 2)).toFixed(2));
      return { x, y };
    });
    const line = pts.map((p, i) => `${i === 0 ? "M" : "L"} ${p.x} ${p.y}`).join(" ");
    const area = `${line} L ${pts[pts.length - 1].x} ${height} L ${pts[0].x} ${height} Z`;
    return { linePath: line, areaPath: area, hasData: true };
  }, [values]);

  const gradId = `mote-spark-${idSuffix}`;

  return (
    <svg
      viewBox={`0 0 ${width} ${height}`}
      preserveAspectRatio="none"
      className="h-9 w-full overflow-visible"
      aria-hidden="true"
    >
      <defs>
        <linearGradient id={gradId} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor={strokeColor} stopOpacity="0.22" />
          <stop offset="100%" stopColor={strokeColor} stopOpacity="0.01" />
        </linearGradient>
      </defs>
      {hasData && areaPath && <path d={areaPath} fill={`url(#${gradId})`} />}
      <path
        d={linePath}
        fill="none"
        stroke={strokeColor}
        strokeWidth={hasData ? 1.6 : 1}
        strokeOpacity={hasData ? 0.92 : 0.25}
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
};

export type HeatmapMetric = "tokens" | "requests" | "cost";

export const UsageHeatmapCard: React.FC<{
  readonly cells: readonly AGHeatmapCell[];
  readonly currency: string;
  readonly fxRate: number;
}> = ({ cells, currency, fxRate }) => {
  const [metric, setMetric] = useState<HeatmapMetric>("tokens");

  const { maxVal, ticks } = useMemo(() => {
    let max = 0;
    for (const c of cells) {
      const v = metric === "tokens" ? c.tokens : metric === "cost" ? c.costUsd : c.requests;
      if (v > max) max = v;
    }
    const len = cells.length;
    const tickIndices = len >= 5 ? [0, Math.floor(len * 0.25), Math.floor(len * 0.5), Math.floor(len * 0.75), len - 1] : [];
    const spanMs = len > 0 ? Math.max(0, cells[len - 1].endMs - cells[0].startMs) : 0;
    const shortTime = spanMs <= 48 * 3600 * 1000;
    const pad = (n: number) => String(n).padStart(2, "0");
    const fmtTick = (ms: number) => {
      const d = new Date(ms);
      return shortTime
        ? `${pad(d.getHours())}:${pad(d.getMinutes())}`
        : `${pad(d.getMonth() + 1)}/${pad(d.getDate())}`;
    };
    return {
      maxVal: max > 0 ? max : 1e-9,
      ticks: tickIndices.map((idx) => fmtTick(cells[idx].startMs)),
    };
  }, [cells, metric]);

  const fmtVal = (v: number) =>
    metric === "cost"
      ? formatUsageMoney(v, currency, fxRate)
      : metric === "tokens"
        ? `${formatUsageTokens(v)} Token`
        : `${v} 次请求`;

  return (
    <div
      className="flex flex-col gap-3 rounded-[12px] p-4"
      style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
    >
      <div className="flex items-center justify-between gap-2">
        <span className="text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
          用量热力图
        </span>
        <div
          className="inline-flex items-center gap-0.5 rounded-[8px] p-0.5"
          style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
        >
          {(
            [
              { id: "tokens", label: "Token" },
              { id: "requests", label: "请求" },
              { id: "cost", label: "费用" },
            ] as const
          ).map((item) => {
            const active = metric === item.id;
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => setMetric(item.id)}
                className="h-6 rounded-[6px] px-2.5 text-[11px] font-medium cursor-pointer transition-colors"
                style={{
                  backgroundColor: active ? "var(--mote-surface)" : "transparent",
                  color: active ? "var(--mote-text-primary)" : "var(--mote-text-secondary)",
                  boxShadow: active ? "var(--mote-shadow-pill)" : "none",
                }}
              >
                {item.label}
              </button>
            );
          })}
        </div>
      </div>

      <div
        data-testid="ag-usage-heatmap"
        className="grid gap-[3px]"
        style={{ gridTemplateColumns: "repeat(53, minmax(0, 1fr))", gridAutoFlow: "column", gridTemplateRows: "repeat(7, 10px)" }}
      >
        {cells.map((c, idx) => {
          const val = metric === "tokens" ? c.tokens : metric === "cost" ? c.costUsd : c.requests;
          const level = val > 0 ? Math.max(1, Math.min(4, Math.ceil((val / maxVal) * 4))) : 0;
          const opacity = level === 0 ? 1 : 0.22 + level * 0.195;
          const tip = `${formatCycleShort(c.startMs)} - ${formatCycleShort(c.endMs)}：${fmtVal(val)}`;
          return (
            <span
              key={idx}
              title={tip}
              className="block h-[10px] w-full rounded-[2px] transition-opacity"
              style={{
                backgroundColor: level > 0 ? "var(--mote-accent)" : "var(--mote-surface-subtle)",
                opacity,
              }}
            />
          );
        })}
      </div>

      {ticks.length > 0 && (
        <div
          className="flex items-center justify-between font-mono text-[10px] tabular-nums"
          style={{ color: "var(--mote-text-tertiary)" }}
        >
          {ticks.map((lbl, i) => (
            <span key={i}>{lbl}</span>
          ))}
        </div>
      )}
    </div>
  );
};

export function formatHealthSuccessRate(success: number, errors: number): string {
  const completed = success + errors;
  if (completed <= 0) return "-";
  if (errors <= 0) return "100%";
  if (success <= 0) return "0%";
  const pct = (success / completed) * 100;
  if (pct >= 99.5) {
    const capped = Math.min(99.9, Math.round(pct * 10) / 10);
    return `${capped.toFixed(1)}%`;
  }
  return `${Math.round(pct)}%`;
}

export const ModelHealthTimelineCard: React.FC<{
  readonly models: readonly AGModelStat[];
  readonly totalSuccess: number;
  readonly totalErrors: number;
}> = ({ models, totalSuccess, totalErrors }) => {
  const activeModels = models.filter((m) => m.requests > 0).slice(0, 8);
  const completed = totalSuccess + totalErrors;
  const overallRate = completed > 0 ? `${formatHealthSuccessRate(totalSuccess, totalErrors)} 成功` : "-";

  return (
    <div
      className="flex flex-col gap-3 rounded-[12px] p-4"
      style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
    >
      <div className="flex items-center justify-between gap-2">
        <span className="text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
          模型健康时间线
        </span>
        <span className="font-mono text-[11px] tabular-nums" style={{ color: "var(--mote-text-tertiary)" }}>
          {overallRate}
        </span>
      </div>

      {activeModels.length === 0 ? (
        <div className="py-4 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
          此时间范围内暂无模型请求记录
        </div>
      ) : (
        <div className="flex flex-col gap-2">
          {activeModels.map((m) => {
            const rate = formatHealthSuccessRate(m.success, m.errors);
            return (
              <div
                key={m.id || "__unknown__"}
                className="grid items-center gap-2.5 text-[11px]"
                style={{ gridTemplateColumns: "150px minmax(0, 1fr) 48px" }}
              >
                <span className="truncate font-mono" style={{ color: "var(--mote-text-secondary)" }} title={m.id || "未知模型"}>
                  {m.id || "未知模型"}
                </span>
                <div className="grid gap-[3px]" style={{ gridTemplateColumns: "repeat(32, minmax(0, 1fr))" }}>
                  {Array.from({ length: 32 }, (_, idx) => {
                    const b = m.healthBuckets[idx];
                    const bg =
                      b && b.errors > 0
                        ? "var(--mote-danger)"
                        : b && b.good > 0
                          ? "var(--mote-success)"
                          : b && b.recorded > 0
                            ? "var(--mote-accent-soft)"
                            : "var(--mote-surface-subtle)";
                    const tip =
                      b && (b.good > 0 || b.errors > 0 || b.recorded > 0)
                        ? `${b.good} 成功 / ${b.errors} 错误${b.retryErrorCount > 0 ? ` / ${b.retryErrorCount} 重试错误` : ""}`
                        : "无请求";
                    return (
                      <span
                        key={idx}
                        title={tip}
                        className="block h-3.5 rounded-[3px]"
                        style={{ backgroundColor: bg, opacity: b && b.good > 0 && b.errors === 0 ? 0.82 : 1 }}
                      />
                    );
                  })}
                </div>
                <span className="text-right font-mono tabular-nums" style={{ color: "var(--mote-text-secondary)" }}>
                  {rate}
                </span>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};

export const ModelDistributionPair: React.FC<{
  readonly models: readonly AGModelStat[];
  readonly totalTokens: number;
  readonly totalCostUsd: number | null;
  readonly currency: string;
  readonly fxRate: number;
  readonly selectedModel: string;
  readonly onSelectModel: (modelId: string) => void;
}> = ({ models, totalTokens, totalCostUsd, currency, fxRate, selectedModel, onSelectModel }) => {
  const top = useMemo(() => {
    const active = models.filter((m) => m.tokens > 0 || (m.costUsd ?? 0) > 0);
    const head = active.slice(0, 5).map((m) => ({
      id: m.id || "__unknown__",
      label: m.id || "未知模型",
      tokens: m.tokens,
      costUsd: m.costUsd ?? 0,
      clickable: true,
    }));
    const rest = active.slice(5);
    if (rest.length > 0) {
      head.push({
        id: "__other__",
        label: "其他模型",
        tokens: rest.reduce((s, m) => s + m.tokens, 0),
        costUsd: rest.reduce((s, m) => s + (m.costUsd ?? 0), 0),
        clickable: false,
      });
    }
    return head;
  }, [models]);

  const renderDonut = (mode: "tokens" | "cost", title: string) => {
    const total = mode === "cost" ? (totalCostUsd ?? 0) : totalTokens;
    const r = 46;
    const circ = 2 * Math.PI * r;
    let offset = 0;

    return (
      <div
        className="flex flex-col gap-3 rounded-[12px] p-4"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      >
        <span className="text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
          {title}
        </span>
        {top.length === 0 || total <= 0 ? (
          <div className="py-6 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            暂无分布数据
          </div>
        ) : (
          <div className="flex items-center gap-4">
            <div className="relative h-[116px] w-[116px] shrink-0">
              <svg viewBox="0 0 120 120" className="h-full w-full">
                <circle cx="60" cy="60" r={r} fill="none" stroke="var(--mote-surface-subtle)" strokeWidth="11" />
                {top.map((item, idx) => {
                  const v = mode === "cost" ? item.costUsd : item.tokens;
                  if (v <= 0) return null;
                  const share = v / total;
                  const segLen = share * circ;
                  const gap = top.length > 1 ? Math.min(2.5, segLen * 0.2) : 0;
                  const dash = Math.max(0, segLen - gap);
                  const start = offset + gap / 2;
                  offset += segLen;
                  return (
                    <circle
                      key={item.id}
                      cx="60"
                      cy="60"
                      r={r}
                      fill="none"
                      stroke={modelChartColor(idx)}
                      strokeWidth="11"
                      strokeDasharray={`${dash} ${Math.max(0, circ - dash)}`}
                      strokeDashoffset={-start}
                      transform="rotate(-90 60 60)"
                      className={item.clickable ? "cursor-pointer transition-opacity hover:opacity-80" : undefined}
                      onClick={() => item.clickable && onSelectModel(item.id)}
                    />
                  );
                })}
              </svg>
              <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center text-center">
                <span className="font-mono text-[13px] font-bold leading-tight tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
                  {mode === "cost" ? formatUsageMoney(total, currency, fxRate) : formatUsageTokens(total)}
                </span>
                <span className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  {mode === "cost" ? currency : "Token"}
                </span>
              </div>
            </div>

            <div className="flex min-w-0 flex-1 flex-col gap-1.5">
              {top.map((item, idx) => {
                const v = mode === "cost" ? item.costUsd : item.tokens;
                const sharePct = total > 0 ? ((v / total) * 100).toFixed(1) : "0.0";
                const active = selectedModel === item.id;
                return (
                  <button
                    key={item.id}
                    type="button"
                    disabled={!item.clickable}
                    onClick={() => item.clickable && onSelectModel(item.id)}
                    className="flex items-center justify-between gap-2 rounded-[7px] px-2 py-1 text-left text-[11px] transition-colors cursor-pointer disabled:cursor-default"
                    style={{
                      backgroundColor: active ? "var(--mote-accent-soft)" : "transparent",
                    }}
                  >
                    <span className="flex min-w-0 items-center gap-1.5">
                      <span className="h-2 w-2 shrink-0 rounded-full" style={{ backgroundColor: modelChartColor(idx) }} />
                      <span className="truncate font-mono" style={{ color: "var(--mote-text-primary)" }}>
                        {item.label}
                      </span>
                    </span>
                    <span className="flex shrink-0 items-center gap-2 font-mono tabular-nums">
                      <span style={{ color: "var(--mote-text-secondary)" }}>
                        {mode === "cost" ? formatUsageMoney(v, currency, fxRate) : formatUsageTokens(v)}
                      </span>
                      <span className="w-10 text-right text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                        {sharePct}%
                      </span>
                    </span>
                  </button>
                );
              })}
            </div>
          </div>
        )}
      </div>
    );
  };

  return (
    <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
      {renderDonut("tokens", "各模型 Token 占比")}
      {renderDonut("cost", "各模型参考费用占比")}
    </div>
  );
};
