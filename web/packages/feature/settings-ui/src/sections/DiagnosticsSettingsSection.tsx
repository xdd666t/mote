import React, { useMemo } from "react";
import { Copy, RefreshCw, Trash2 } from "lucide-react";
import { useTraceState, useTraceString } from "@mote/app-desktop-ipc";
import { formatTimeShort } from "@mote/core-foundation";
import { OperationTraceKeys } from "@mote/core-persistence";
import type { LogEntry } from "@mote/domain";
import {
  MoteBadge,
  MoteCard,
  MoteIconButton,
  MoteInput,
  showMoteToast,
} from "@mote/core-design-system";

export interface DiagnosticsSettingsSectionProps {
  readonly logs: readonly LogEntry[];
  readonly refreshing?: boolean;
  readonly onRefresh: () => void;
  readonly onClear: () => Promise<void> | void;
  readonly onCopyText: (text: string) => Promise<void> | void;
}

type LogLevelFilter = "ALL" | "INFO" | "WARN" | "ERROR";

const LEVEL_FILTERS: readonly { id: LogLevelFilter; label: string }[] = [
  { id: "ALL", label: "全部" },
  { id: "INFO", label: "INFO" },
  { id: "WARN", label: "WARN" },
  { id: "ERROR", label: "ERROR" },
];

const normalizeLogLevelFilter = (raw: string): LogLevelFilter =>
  raw === "INFO" || raw === "WARN" || raw === "ERROR" ? raw : "ALL";

export const DiagnosticsSettingsSection: React.FC<DiagnosticsSettingsSectionProps> = ({
  logs,
  refreshing = false,
  onRefresh,
  onClear,
  onCopyText,
}) => {
  const [levelFilter, setLevelFilter] = useTraceState<LogLevelFilter>(
    OperationTraceKeys.settingsDiagnosticsLevel,
    normalizeLogLevelFilter,
  );
  const [keyword, setKeyword] = useTraceString(OperationTraceKeys.settingsDiagnosticsQuery);

  const filteredLogs = useMemo(() => {
    const kw = keyword.trim().toLowerCase();
    return logs.filter((entry) => {
      if (levelFilter !== "ALL" && entry.level.toUpperCase() !== levelFilter) {
        return false;
      }
      if (!kw) return true;
      return (
        entry.message.toLowerCase().includes(kw) ||
        entry.scope.toLowerCase().includes(kw) ||
        entry.level.toLowerCase().includes(kw)
      );
    });
  }, [logs, levelFilter, keyword]);

  const handleCopyLogs = async () => {
    if (filteredLogs.length === 0) {
      showMoteToast("当前没有可复制的日志");
      return;
    }
    const text = filteredLogs
      .map((entry) => `${formatTimeShort(entry.timestamp)} [${entry.level}] (${entry.scope}) ${entry.message}`)
      .join("\n");
    await onCopyText(text);
  };

  return (
    <MoteCard className="flex flex-col gap-3 p-4" data-testid="settings-diagnostics-section">
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="flex flex-wrap items-center gap-1.5">
          {LEVEL_FILTERS.map((item) => {
            const active = levelFilter === item.id;
            return (
              <button
                key={item.id}
                type="button"
                data-testid={`diagnostics-level-${item.id.toLowerCase()}`}
                onClick={() => setLevelFilter(item.id)}
                className="mote-focus-ring h-8 rounded-[9px] px-2.5 text-xs font-medium cursor-pointer transition-all"
                style={{
                  backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                  color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                  border: active ? "1px solid var(--mote-accent-ring)" : "1px solid transparent",
                }}
              >
                {item.label}
              </button>
            );
          })}
          <MoteBadge tone="neutral">{filteredLogs.length} 条</MoteBadge>
        </div>

        <div className="flex items-center gap-1.5">
          <div className="w-44 sm:w-52">
            <MoteInput
              className="h-8 text-xs"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              placeholder="筛选模块或关键字..."
            />
          </div>
          <MoteIconButton title="复制当前日志" onClick={() => void handleCopyLogs()}>
            <Copy size={13} />
          </MoteIconButton>
          <MoteIconButton title="刷新日志" onClick={onRefresh}>
            <RefreshCw size={13} className={refreshing ? "animate-spin" : ""} />
          </MoteIconButton>
          <MoteIconButton variant="danger" title="清空日志" onClick={() => void onClear()}>
            <Trash2 size={13} />
          </MoteIconButton>
        </div>
      </div>

      <div
        className="max-h-[480px] select-text overflow-y-auto rounded-[11px] p-3.5 font-mono text-[12px] leading-6"
        style={{ backgroundColor: "var(--mote-surface-subtle)" }}
      >
        {filteredLogs.length === 0 ? (
          <div className="py-10 text-center" style={{ color: "var(--mote-text-tertiary)" }}>
            {logs.length === 0 ? "暂无运行日志" : "没有匹配的日志记录"}
          </div>
        ) : (
          filteredLogs.map((entry) => (
            <div key={entry.id} className="flex gap-2">
              <span className="shrink-0 tabular-nums" style={{ color: "var(--mote-text-tertiary)" }}>
                {formatTimeShort(entry.timestamp)}
              </span>
              <span
                className="shrink-0 font-semibold"
                style={{
                  color:
                    entry.level === "ERROR"
                      ? "var(--mote-danger)"
                      : entry.level === "WARN"
                        ? "var(--mote-warning)"
                        : "var(--mote-accent)",
                }}
              >
                [{entry.level}]
              </span>
              <span className="shrink-0" style={{ color: "var(--mote-text-secondary)" }}>
                ({entry.scope})
              </span>
              <span className="break-all" style={{ color: "var(--mote-text-primary)" }}>
                {entry.message}
              </span>
            </div>
          ))
        )}
      </div>
    </MoteCard>
  );
};
