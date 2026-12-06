import React, { useMemo, useState } from "react";
import {
  formatCompactTokens,
  formatCurrencyAmount,
  type HeatmapCell,
  type ModelStat,
} from "@mote/ai-sdk";

const PALETTE = [
  "var(--mote-accent)",
  "var(--mote-success)",
  "#d98a2b",
  "#7c6ee6",
  "#2f9cb0",
  "var(--mote-text-tertiary)",
] as const;

export const UsageSparkline: React.FC<{
  readonly values: readonly number[];
  readonly strokeColor?: string;
  readonly idSuffix: string;
}> = ({ values, strokeColor = "var(--mote-accent)", idSuffix }) => {
  const width = 300;
  const height = 34;

  const { linePath, areaPath, hasData } = useMemo(() => {
    if (values.length === 0) return { linePath: "", areaPath: "", hasData: false };
    const maxVal = Math.max(...values, 0);
    if (maxVal <= 0) {
      return { linePath: `M 0 ${height - 2} L ${width} ${height - 2}`, areaPath: "", hasData: false };
    }
    const ptsInput = values.length > 1 ? values : [values[0], values[0]];
    const stepX = width / (ptsInput.length - 1);
    const pts = ptsInput.map((v, idx) => ({
      x: Number((idx * stepX).toFixed(2)),
      y: Number((height - 2 - (Math.max(0, v) / maxVal) * (height - 6)).toFixed(2)),
    }));
    const line = pts.map((p, i) => `${i === 0 ? "M" : "L"} ${p.x} ${p.y}`).join(" ");
    return {
      linePath: line,
      areaPath: `${line} L ${pts[pts.length - 1].x} ${height} L ${pts[0].x} ${height} Z`,
      hasData: true,
    };
  }, [values]);

  const gradId = `mote-ai-spark-${idSuffix}`;
  return (
    <svg viewBox={`0 0 ${width} ${height}`} preserveAspectRatio="none" className="block h-[32px] w-full">
      <defs>
        <linearGradient id={gradId} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor={strokeColor} stopOpacity="0.14" />
          <stop offset="100%" stopColor={strokeColor} stopOpacity="0.01" />
        </linearGradient>
      </defs>
      {hasData && areaPath && <path d={areaPath} fill={`url(#${gradId})`} />}
      <path
        d={linePath}
        fill="none"
        stroke={strokeColor}
        strokeWidth={hasData ? 1.5 : 1}
        strokeOpacity={hasData ? 0.9 : 0.25}
        strokeLinecap="round"
        vectorEffect="non-scaling-stroke"
      />
    </svg>
  );
};

export const UsageHeatmapCard: React.FC<{
  readonly cells: readonly HeatmapCell[];
  readonly currency: string;
  readonly fxRate: number;
}> = ({ cells, currency, fxRate }) => {
  const [metric, setMetric] = useState<"tokens" | "requests" | "cost">("tokens");

  const maxVal = useMemo(() => {
    let m = 0;
    for (const c of cells) {
      const v = metric === "tokens" ? c.tokens : metric === "cost" ? c.costUsd : c.requests;
      if (v > m) m = v;
    }
    return m > 0 ? m : 1;
  }, [cells, metric]);

  return (
    <section
      className="flex flex-col gap-3 rounded-[14px] p-4"
      style={{
        backgroundColor: "var(--mote-surface)",
        border: "1px solid var(--mote-border)",
      }}
    >
      <div className="flex items-center justify-between gap-3">
        <h3 className="text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
          用量分布热力图
        </h3>
        <div
          className="inline-flex items-center gap-0.5 rounded-full p-0.5 text-[11px]"
          style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
        >
          {(
            [
              { id: "tokens", label: "Token" },
              { id: "requests", label: "请求" },
              { id: "cost", label: "费用" },
            ] as const
          ).map((item) => (
            <button
              key={item.id}
              type="button"
              onClick={() => setMetric(item.id)}
              className="rounded-full px-2.5 py-0.5 font-medium transition-colors cursor-pointer"
              style={{
                backgroundColor: metric === item.id ? "var(--mote-surface)" : "transparent",
                color: metric === item.id ? "var(--mote-text-primary)" : "var(--mote-text-tertiary)",
              }}
            >
              {item.label}
            </button>
          ))}
        </div>
      </div>

      {cells.length === 0 ? (
        <div className="py-6 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
          当前时间区间暂无调用记录
        </div>
      ) : (
        <div className="grid gap-1" style={{ gridTemplateColumns: `repeat(${Math.min(cells.length, 48)}, minmax(0, 1fr))` }}>
          {cells.map((cell, idx) => {
            const val = metric === "tokens" ? cell.tokens : metric === "cost" ? cell.costUsd : cell.requests;
            const ratio = Math.min(1, val / maxVal);
            const title = `${new Date(cell.startMs).toLocaleString()} · ${cell.requests} 次 · ${formatCompactTokens(cell.tokens)} · ${formatCurrencyAmount(cell.costUsd, currency, fxRate)}`;
            return (
              <div
                key={idx}
                title={title}
                className="h-6 rounded-[4px] transition-opacity"
                style={{
                  backgroundColor: val > 0 ? "var(--mote-accent)" : "var(--mote-surface-subtle)",
                  opacity: val > 0 ? 0.22 + ratio * 0.78 : 1,
                }}
              />
            );
          })}
        </div>
      )}
    </section>
  );
};

export const UsageModelBreakdownCard: React.FC<{
  readonly models: readonly ModelStat[];
  readonly currency: string;
  readonly fxRate: number;
}> = ({ models, currency, fxRate }) => {
  const totalTokens = useMemo(() => models.reduce((sum, m) => sum + m.tokens, 0), [models]);

  return (
    <section
      className="flex flex-col gap-3 rounded-[14px] p-4"
      style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
    >
      <h3 className="text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
        模型分布 ({models.length})
      </h3>
      {models.length === 0 ? (
        <div className="py-4 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
          暂无模型消耗数据
        </div>
      ) : (
        <div className="flex flex-col gap-2.5">
          {models.slice(0, 12).map((m, idx) => {
            const share = totalTokens > 0 ? Math.round((m.tokens / totalTokens) * 100) : 0;
            const color = PALETTE[idx % PALETTE.length];
            return (
              <div key={m.id} className="flex flex-col gap-1">
                <div className="flex items-center justify-between gap-2 text-xs">
                  <span className="truncate font-mono font-medium" style={{ color: "var(--mote-text-primary)" }}>
                    {m.id}
                  </span>
                  <span className="shrink-0 font-mono text-[11px] tabular-nums" style={{ color: "var(--mote-text-secondary)" }}>
                    {m.requests} 次 · {formatCompactTokens(m.tokens)}
                    {m.cacheHitPercent != null ? ` · 缓存 ${m.cacheHitPercent.toFixed(0)}%` : ""}
                    {m.costUsd != null ? ` · ${formatCurrencyAmount(m.costUsd, currency, fxRate)}` : ""}
                  </span>
                </div>
                <div className="h-1.5 overflow-hidden rounded-full" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
                  <div className="h-full rounded-full" style={{ width: `${Math.max(2, share)}%`, backgroundColor: color }} />
                </div>
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
};
