import React, { useEffect, useState } from "react";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { MoteBadge, MoteButton, MoteInput } from "@mote/core-design-system";
import {
  formatCompactTokens,
  formatCurrencyAmount,
  maskEmailOrIdentity,
  type UsageEventsPage,
} from "@mote/ai-sdk";

export const UsageEventsTab: React.FC<{
  readonly env: AppEnvironment;
  readonly platform: string;
  readonly accountKey: string;
  readonly errorsOnly: boolean;
  readonly privacyMode?: boolean;
  readonly reloadTick?: number;
}> = ({ env, platform, accountKey, errorsOnly, privacyMode = false, reloadTick = 0 }) => {
  const [query, setQuery] = useState("");
  const [offset, setOffset] = useState(0);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState<UsageEventsPage | null>(null);
  const limit = 50;

  useEffect(() => {
    setOffset(0);
  }, [platform, accountKey, errorsOnly, query]);

  useEffect(() => {
    let active = true;
    setLoading(true);
    void env.backend
      .call("ai.getUsageEvents", {
        platform,
        accountKey: accountKey === "all" ? "" : accountKey,
        errorsOnly,
        query: query.trim() || undefined,
        offset,
        limit,
      })
      .then((res) => {
        if (active) setPage(res as unknown as UsageEventsPage);
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [accountKey, env.backend, errorsOnly, offset, platform, query, reloadTick]);

  const currency = page?.currency ?? "USD";
  const fxRate = page?.fxRate ?? 1;

  return (
    <div className="flex flex-col gap-3" data-testid={errorsOnly ? "usage-errors-tab" : "usage-events-tab"}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="w-full max-w-xs">
          <MoteInput
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="搜索模型、会话、项目或错误..."
          />
        </div>
        <div className="flex items-center gap-2 text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
          <span>共 {page?.total ?? 0} 条记录</span>
          {offset > 0 && (
            <MoteButton size="sm" variant="secondary" onClick={() => setOffset(Math.max(0, offset - limit))}>
              上一页
            </MoteButton>
          )}
          {page?.hasMore && (
            <MoteButton size="sm" variant="secondary" onClick={() => setOffset(offset + limit)}>
              下一页
            </MoteButton>
          )}
        </div>
      </div>

      <div
        className="overflow-x-auto rounded-[12px]"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      >
        <table className="w-full border-collapse text-left text-xs">
          <thead>
            <tr style={{ borderBottom: "1px solid var(--mote-border)", color: "var(--mote-text-tertiary)" }}>
              <th className="px-3 py-2 font-medium">时间</th>
              <th className="px-3 py-2 font-medium">模型</th>
              <th className="px-3 py-2 font-medium">账号</th>
              <th className="px-3 py-2 text-right font-medium">输入 / 缓存 / 输出</th>
              <th className="px-3 py-2 text-right font-medium">费用</th>
              <th className="px-3 py-2 font-medium">状态</th>
            </tr>
          </thead>
          <tbody>
            {loading && !page ? (
              <tr>
                <td colSpan={6} className="px-3 py-8 text-center" style={{ color: "var(--mote-text-tertiary)" }}>
                  正在加载请求明细...
                </td>
              </tr>
            ) : !page || page.items.length === 0 ? (
              <tr>
                <td colSpan={6} className="px-3 py-8 text-center" style={{ color: "var(--mote-text-tertiary)" }}>
                  {errorsOnly ? "暂无错误事件记录" : "暂无符合条件的请求记录"}
                </td>
              </tr>
            ) : (
              page.items.map((ev) => (
                <tr key={ev.id} style={{ borderBottom: "1px solid var(--mote-border)" }}>
                  <td className="whitespace-nowrap px-3 py-2 font-mono text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                    {new Date(ev.timestampMs).toLocaleString()}
                  </td>
                  <td className="max-w-[200px] truncate px-3 py-2 font-mono font-medium" title={ev.model}>
                    {ev.model}
                  </td>
                  <td className="max-w-[160px] truncate px-3 py-2 text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                    {ev.accountEmail ? maskEmailOrIdentity(ev.accountEmail, privacyMode) : "--"}
                  </td>
                  <td className="whitespace-nowrap px-3 py-2 text-right font-mono text-[11px] tabular-nums">
                    {formatCompactTokens(ev.inputTokens)} / {formatCompactTokens(ev.cacheReadTokens)} / {formatCompactTokens(ev.outputTokens)}
                  </td>
                  <td className="whitespace-nowrap px-3 py-2 text-right font-mono text-[11px] tabular-nums">
                    {ev.costUsd != null ? formatCurrencyAmount(ev.costUsd, currency, fxRate) : "--"}
                  </td>
                  <td className="px-3 py-2">
                    <MoteBadge tone={ev.status === "error" ? "danger" : "success"}>
                      {ev.status === "error" ? ev.error || "错误" : "正常"}
                    </MoteBadge>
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
