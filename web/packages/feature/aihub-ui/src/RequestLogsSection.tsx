import React, { useRef } from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import { ArrowRightLeft, Trash2 } from "lucide-react";
import { formatTimeShort } from "@mote/core-foundation";
import type { ProxyRequestLog } from "@mote/domain";
import { MoteBadge, MoteButton, MoteCard } from "@mote/core-design-system";

export const RequestLogsSection: React.FC<{
  readonly logs: readonly ProxyRequestLog[];
  readonly onClear: () => void;
}> = ({ logs, onClear }) => {
  const scrollRef = useRef<HTMLDivElement | null>(null);
  const virtualizer = useVirtualizer({
    count: logs.length,
    getScrollElement: () => scrollRef.current,
    estimateSize: () => 44,
    overscan: 8,
  });

  return (
    <MoteCard className="flex flex-col overflow-hidden">
      <div
        className="flex items-center justify-between px-4 py-3"
        style={{ borderBottom: "1px solid var(--mote-border)" }}
      >
        <div className="flex items-center gap-2">
          <span className="text-[14px] font-semibold">实时网关请求与故障转移监视器</span>
          <MoteBadge tone="neutral">{logs.length} 条</MoteBadge>
        </div>
        {logs.length > 0 && (
          <MoteButton size="sm" variant="ghost" icon={<Trash2 size={13} />} onClick={onClear}>
            清空记录
          </MoteButton>
        )}
      </div>

      {logs.length === 0 ? (
        <div className="py-14 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
          启动本地代理并将 AI 编程工具接入后，每次模型调用、耗时与 429 自动切号轨迹将实时显示在此
        </div>
      ) : (
        <div ref={scrollRef} className="h-[420px] overflow-y-auto px-2 py-1">
          <div
            style={{
              height: `${virtualizer.getTotalSize()}px`,
              width: "100%",
              position: "relative",
            }}
          >
            {virtualizer.getVirtualItems().map((vRow) => {
              const item = logs[vRow.index]!;
              const ok = item.statusCode >= 200 && item.statusCode < 300;
              return (
                <div
                  key={item.id}
                  style={{
                    position: "absolute",
                    top: 0,
                    left: 0,
                    width: "100%",
                    height: `${vRow.size}px`,
                    transform: `translateY(${vRow.start}px)`,
                    borderBottom: "1px solid var(--mote-border)",
                  }}
                  className="flex items-center justify-between gap-3 px-2.5 text-xs"
                >
                  <div className="flex min-w-0 items-center gap-2.5">
                    <span className="shrink-0 font-mono text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                      {formatTimeShort(item.timestamp)}
                    </span>
                    <MoteBadge tone={ok ? "success" : item.statusCode === 429 ? "warning" : "danger"}>
                      {item.statusCode}
                    </MoteBadge>
                    <span className="truncate font-medium" style={{ color: "var(--mote-text-primary)" }}>
                      {item.accountName || item.provider}
                    </span>
                    {item.model && (
                      <span className="hidden truncate font-mono text-[11px] sm:inline" style={{ color: "var(--mote-text-secondary)" }}>
                        {item.model}
                      </span>
                    )}
                    {item.failoverFrom && (
                      <MoteBadge tone="warning">
                        <ArrowRightLeft size={10} /> 自 {item.failoverFrom} 切换
                      </MoteBadge>
                    )}
                  </div>
                  <span className="shrink-0 font-mono text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    {item.latencyMs} ms
                  </span>
                </div>
              );
            })}
          </div>
        </div>
      )}
    </MoteCard>
  );
};
