import React from "react";
import { Coins, Flame, Info } from "lucide-react";
import { formatRelativeTime, type PlatformUsageExtraTabsContext } from "@mote/ai-sdk";
import { UsageSparkline } from "@mote/ai-usage";

/**
 * Kiro 专属 Prompt Credits 扣减账本（通过 plugin.renderUsageExtraTabs 动态注入 @mote/ai-usage）。
 */
export const KiroCreditsLedgerTab: React.FC<{ readonly ctx: PlatformUsageExtraTabsContext }> = ({ ctx }) => {
  const dash = ctx.dashboard;
  if (!dash) {
    return (
      <div className="py-10 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
        正在加载 Kiro Credits 账本...
      </div>
    );
  }

  const ledger = dash.creditsLedger ?? [];
  const usedCr = dash.creditsUsed ?? 0;
  const totalCr = dash.creditsTotal ?? 0;

  return (
    <div className="flex flex-col gap-3.5 text-xs" data-testid="kiro-credits-ledger-view">
      <div
        className="flex items-start gap-2 rounded-[12px] px-3.5 py-2.5"
        style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)", color: "var(--mote-text-secondary)" }}
      >
        <Info size={14} className="mt-0.5 shrink-0" style={{ color: "var(--mote-accent)" }} />
        <span>
          {dash.capabilities.limitationNotice ||
            "Kiro 官方接口仅暴露 Prompt Credits 余额快照；此处真实记录每次刷新观测到的 Credits 扣减差额，绝不虚构 Token。"}
        </span>
      </div>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <div className="flex flex-col gap-1.5 rounded-[12px] p-3.5" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
          <div className="flex items-center justify-between" style={{ color: "var(--mote-text-tertiary)" }}>
            <span>本周期已耗 Credits</span>
            <Coins size={14} />
          </div>
          <div className="text-xl font-semibold tabular-nums">{usedCr.toFixed(1)} Cr</div>
          <div className="text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
            总配额 {totalCr > 0 ? totalCr.toFixed(0) : "-"} · 剩余 {totalCr > 0 ? Math.max(0, totalCr - usedCr).toFixed(1) : "-"}
          </div>
          <UsageSparkline values={(dash.series ?? []).map((p) => p.costUsd)} idSuffix="kiro-credits" />
        </div>

        <div className="flex flex-col gap-1.5 rounded-[12px] p-3.5" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
          <div className="flex items-center justify-between" style={{ color: "var(--mote-text-tertiary)" }}>
            <span>日均燃尽速率</span>
            <Flame size={14} />
          </div>
          <div className="text-xl font-semibold tabular-nums">
            {dash.dailyBurnCredits ? `${dash.dailyBurnCredits.toFixed(1)} Cr/日` : "-"}
          </div>
          <div className="text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
            {dash.estDaysLeft ? `预计可用约 ${Math.round(dash.estDaysLeft)} 天` : "刷新多次后自动估算"}
          </div>
        </div>

        <div className="flex flex-col gap-1.5 rounded-[12px] p-3.5" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
          <span style={{ color: "var(--mote-text-tertiary)" }}>快照观测条数</span>
          <div className="text-xl font-semibold tabular-nums">{ledger.length}</div>
          <div className="text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>真实扣减差分记录</div>
        </div>
      </div>

      {ledger.length === 0 ? (
        <div className="py-8 text-center" style={{ color: "var(--mote-text-tertiary)" }}>
          暂无 Credits 扣减快照，刷新 Kiro 配额后将自动追加观测点。
        </div>
      ) : (
        <div className="overflow-x-auto rounded-[12px]" style={{ border: "1px solid var(--mote-border)" }}>
          <table className="w-full border-collapse text-left text-xs">
            <thead>
              <tr style={{ borderBottom: "1px solid var(--mote-border)", color: "var(--mote-text-tertiary)" }}>
                <th className="px-3 py-2">时间</th>
                <th className="px-3 py-2">账号</th>
                <th className="px-3 py-2 text-right">扣减</th>
                <th className="px-3 py-2 text-right">剩余 / 总额</th>
              </tr>
            </thead>
            <tbody>
              {ledger.slice(0, 50).map((row) => (
                <tr key={row.id} style={{ borderBottom: "1px solid var(--mote-border)" }}>
                  <td className="px-3 py-2">{formatRelativeTime(row.timestampMs)}</td>
                  <td className="px-3 py-2 font-mono">{row.accountLabel}</td>
                  <td className="px-3 py-2 text-right font-mono">{row.deltaCredits > 0 ? `-${row.deltaCredits.toFixed(1)}` : "0"}</td>
                  <td className="px-3 py-2 text-right font-mono">{Math.max(0, row.creditsTotal - row.creditsUsed).toFixed(1)} / {row.creditsTotal.toFixed(0)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
};
