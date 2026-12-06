import React, { useEffect, useState } from "react";
import { RefreshCw } from "lucide-react";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { MoteBadge, MoteButton } from "@mote/core-design-system";
import type { PricingState } from "@mote/ai-sdk";

export const UsagePricingTab: React.FC<{
  readonly env: AppEnvironment;
  readonly platform: string;
}> = ({ env, platform }) => {
  const [state, setState] = useState<PricingState | null>(null);
  const [refreshing, setRefreshing] = useState(false);

  useEffect(() => {
    let active = true;
    void env.backend.call("ai.getUsagePricing", { platform }).then((res) => {
      if (active) setState(res as unknown as PricingState);
    });
    return () => {
      active = false;
    };
  }, [env.backend, platform]);

  const handleRefresh = async () => {
    setRefreshing(true);
    try {
      const res = await env.backend.call("ai.refreshUsagePricing", { platform });
      setState(res as unknown as PricingState);
    } finally {
      setRefreshing(false);
    }
  };

  return (
    <div className="flex flex-col gap-3" data-testid="usage-pricing-tab">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
          <span>基准币种: {state?.currency ?? "USD"}</span>
          <MoteBadge tone="neutral">{state?.pricingMode === "promo" ? "促销价" : "标准价"}</MoteBadge>
          {state?.checkedAt && <span>校准于 {state.checkedAt}</span>}
        </div>
        <MoteButton
          size="sm"
          variant="secondary"
          disabled={refreshing}
          icon={<RefreshCw size={12} className={refreshing ? "animate-spin" : ""} />}
          onClick={() => void handleRefresh()}
        >
          刷新汇率与价目
        </MoteButton>
      </div>

      <div
        className="overflow-x-auto rounded-[12px]"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      >
        <table className="w-full border-collapse text-left text-xs">
          <thead>
            <tr style={{ borderBottom: "1px solid var(--mote-border)", color: "var(--mote-text-tertiary)" }}>
              <th className="px-3 py-2 font-medium">模型</th>
              <th className="px-3 py-2 text-right font-medium">输入 ($/1M)</th>
              <th className="px-3 py-2 text-right font-medium">缓存读取 ($/1M)</th>
              <th className="px-3 py-2 text-right font-medium">输出 ($/1M)</th>
              <th className="px-3 py-2 font-medium">来源</th>
            </tr>
          </thead>
          <tbody>
            {!state || state.rates.length === 0 ? (
              <tr>
                <td colSpan={5} className="px-3 py-8 text-center" style={{ color: "var(--mote-text-tertiary)" }}>
                  该平台暂未配置模型价目表
                </td>
              </tr>
            ) : (
              state.rates.map((r) => (
                <tr key={r.model} style={{ borderBottom: "1px solid var(--mote-border)" }}>
                  <td className="px-3 py-2 font-mono font-medium">{r.model}</td>
                  <td className="px-3 py-2 text-right font-mono tabular-nums">${r.input.toFixed(2)}</td>
                  <td className="px-3 py-2 text-right font-mono tabular-nums">${r.cache.toFixed(3)}</td>
                  <td className="px-3 py-2 text-right font-mono tabular-nums">${r.output.toFixed(2)}</td>
                  <td className="px-3 py-2 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    {r.source}
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
    </div>
  );
};
