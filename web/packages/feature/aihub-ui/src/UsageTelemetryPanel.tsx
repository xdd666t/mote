import React, { useEffect, useState } from "react";
import { Activity, BarChart3, Clock, DollarSign, FileSearch, RefreshCw } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { MoteBadge, MoteButton, showMoteToast } from "@mote/core-design-system";

interface DailyPoint {
  date: string;
  tokens: number;
  costUsd: number;
  requests: number;
}

interface ModelSummary {
  model: string;
  source: string;
  inputTokens: number;
  outputTokens: number;
  cacheReadTokens: number;
  totalTokens: number;
  costUsd: number;
  requests: number;
}

interface SourceSummary {
  source: string;
  tokens: number;
  costUsd: number;
  requests: number;
}

interface UsageReport {
  window5hTokens: number;
  window5hCostUsd: number;
  window5hRequests: number;
  last7dTokens: number;
  last7dCostUsd: number;
  last30dTokens: number;
  last30dCostUsd: number;
  dailySeries: DailyPoint[];
  byModel: ModelSummary[];
  bySource: SourceSummary[];
  scannedFiles: number;
  scannedAt: number;
}

function fmtTokens(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(2)}M`;
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}K`;
  return String(n);
}

export const UsageTelemetryPanel: React.FC = () => {
  const env = useAppEnvironment();
  const [report, setReport] = useState<UsageReport | null>(null);
  const [loading, setLoading] = useState(false);

  const loadUsage = async () => {
    setLoading(true);
    try {
      const res = (await env.backend.call("aihub.usageStats", {})) as unknown as UsageReport;
      setReport(res);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "扫描本地 AI 会话日志失败");
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void loadUsage();
  }, []);

  const maxDaily = Math.max(1, ...(report?.dailySeries.map((d) => d.tokens) ?? [1]));

  return (
    <div className="flex flex-col gap-4 p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-xs">
          <Activity size={14} style={{ color: "var(--mote-accent)" }} />
          <span className="font-semibold">本机真实 AI 会话日志遥测</span>
          <span style={{ color: "var(--mote-text-tertiary)" }}>
            直接增量解析 ~/.claude/projects · ~/.codex/sessions · ~/.gemini/tmp（零云端上报）
          </span>
        </div>
        <MoteButton
          size="sm"
          variant="secondary"
          icon={<RefreshCw size={12} className={loading ? "animate-spin" : ""} />}
          disabled={loading}
          onClick={() => void loadUsage()}
        >
          重新扫描日志
        </MoteButton>
      </div>

      {/* 4 枚真实指标卡 */}
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        {[
          {
            label: "近 5 小时窗口实耗",
            value: fmtTokens(report?.window5hTokens ?? 0),
            sub: `${report?.window5hRequests ?? 0} 次请求 · 约 $${(report?.window5hCostUsd ?? 0).toFixed(3)}`,
            icon: <Clock size={14} />,
          },
          {
            label: "近 7 天累计消耗",
            value: fmtTokens(report?.last7dTokens ?? 0),
            sub: `折算标准 API 约 $${(report?.last7dCostUsd ?? 0).toFixed(2)}`,
            icon: <BarChart3 size={14} />,
          },
          {
            label: "近 30 天累计成本",
            value: `$${(report?.last30dCostUsd ?? 0).toFixed(2)}`,
            sub: `总计 ${fmtTokens(report?.last30dTokens ?? 0)} Tokens`,
            icon: <DollarSign size={14} />,
          },
          {
            label: "已扫描本地会话日志",
            value: `${report?.scannedFiles ?? 0} 份`,
            sub: "基于 mtime+size 增量缓存，毫秒级重扫",
            icon: <FileSearch size={14} />,
          },
        ].map((card) => (
          <div
            key={card.label}
            className="flex flex-col gap-1 rounded-[12px] p-3.5"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <div className="flex items-center justify-between text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              <span>{card.label}</span>
              <span>{card.icon}</span>
            </div>
            <div className="font-mono text-xl font-bold tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
              {card.value}
            </div>
            <div className="text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
              {card.sub}
            </div>
          </div>
        ))}
      </div>

      {/* 14 天每日柱状图 + 来源汇总 */}
      <div className="grid gap-4 lg:grid-cols-12">
        <div
          className="flex flex-col gap-3 rounded-[12px] p-4 lg:col-span-8"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <span className="text-xs font-semibold">近 14 天每日 Token 消耗趋势</span>
          <div className="flex h-44 items-end gap-1.5 pt-4">
            {(report?.dailySeries ?? []).map((pt) => {
              const hPct = Math.max(4, Math.round((pt.tokens / maxDaily) * 100));
              return (
                <div
                  key={pt.date}
                  title={`${pt.date}: ${fmtTokens(pt.tokens)} tokens · $${pt.costUsd.toFixed(3)} (${pt.requests} 次)`}
                  className="group flex flex-1 flex-col items-center gap-1"
                >
                  <div className="flex h-36 w-full items-end justify-center">
                    <div
                      className="w-full max-w-[26px] rounded-t-[5px] transition-all"
                      style={{
                        height: `${pt.tokens > 0 ? hPct : 3}%`,
                        backgroundColor: pt.tokens > 0 ? "var(--mote-accent)" : "var(--mote-surface-subtle)",
                        opacity: pt.tokens > 0 ? 0.88 : 0.6,
                      }}
                    />
                  </div>
                  <span className="font-mono text-[9px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    {pt.date.slice(5)}
                  </span>
                </div>
              );
            })}
          </div>
        </div>

        <div
          className="flex flex-col gap-2.5 rounded-[12px] p-4 lg:col-span-4"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <span className="text-xs font-semibold">各 CLI 工具来源占比 (30d)</span>
          {!report || report.bySource.length === 0 ? (
            <div className="py-12 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
              近 30 天未检测到本地 CLI 会话日志
            </div>
          ) : (
            report.bySource.map((src) => {
              const pct = Math.round((src.tokens / Math.max(1, report.last30dTokens)) * 100);
              return (
                <div key={src.source} className="flex flex-col gap-1 text-xs">
                  <div className="flex items-center justify-between">
                    <span className="font-semibold uppercase">{src.source}</span>
                    <span className="font-mono tabular-nums">
                      {fmtTokens(src.tokens)} ({pct}%) · ${src.costUsd.toFixed(2)}
                    </span>
                  </div>
                  <div className="h-2 w-full overflow-hidden rounded-full" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
                    <div className="h-full rounded-full" style={{ width: `${pct}%`, backgroundColor: "var(--mote-accent)" }} />
                  </div>
                </div>
              );
            })
          )}
        </div>
      </div>

      {/* 按模型明细表 */}
      <div
        className="overflow-hidden rounded-[12px]"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      >
        <div className="flex items-center justify-between px-4 py-2.5 text-xs font-semibold" style={{ borderBottom: "1px solid var(--mote-border)" }}>
          <span>按模型真实 Token 与折算费用明细 (近 30 天)</span>
          <MoteBadge tone="neutral">{report?.byModel.length ?? 0} 个模型</MoteBadge>
        </div>
        {!report || report.byModel.length === 0 ? (
          <div className="py-10 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            在本机使用 Claude Code / Codex / Gemini CLI 对话后，此处将自动呈现真实模型账单
          </div>
        ) : (
          <table className="w-full border-collapse text-left text-xs">
            <thead>
              <tr style={{ backgroundColor: "var(--mote-surface-subtle)", borderBottom: "1px solid var(--mote-border)" }}>
                <th className="px-4 py-2">模型</th>
                <th className="px-3 py-2">来源</th>
                <th className="px-3 py-2 text-right">请求次数</th>
                <th className="px-3 py-2 text-right">输入</th>
                <th className="px-3 py-2 text-right">输出</th>
                <th className="px-3 py-2 text-right">缓存命中</th>
                <th className="px-4 py-2 text-right">折算 USD</th>
              </tr>
            </thead>
            <tbody>
              {report.byModel.map((m) => (
                <tr key={m.source + m.model} style={{ borderBottom: "1px solid var(--mote-border)" }}>
                  <td className="px-4 py-2 font-mono font-medium">{m.model}</td>
                  <td className="px-3 py-2 uppercase"><MoteBadge tone="neutral">{m.source}</MoteBadge></td>
                  <td className="px-3 py-2 text-right font-mono tabular-nums">{m.requests}</td>
                  <td className="px-3 py-2 text-right font-mono tabular-nums">{fmtTokens(m.inputTokens)}</td>
                  <td className="px-3 py-2 text-right font-mono tabular-nums">{fmtTokens(m.outputTokens)}</td>
                  <td className="px-3 py-2 text-right font-mono tabular-nums">{fmtTokens(m.cacheReadTokens)}</td>
                  <td className="px-4 py-2 text-right font-mono font-semibold tabular-nums">${m.costUsd.toFixed(3)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
};
