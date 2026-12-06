import React from "react";
import { ExternalLink, RefreshCw, X } from "lucide-react";

export interface PopoverPureHeaderProps {
  readonly icon: React.ReactNode;
  readonly title: string;
  readonly badge?: React.ReactNode;
  readonly refreshing?: boolean;
  readonly onRefresh: () => void;
  readonly onOpenMainWindow: () => void;
  readonly onClose: () => void;
  readonly testId?: string;
}

/**
 * 纯净独立任务栏浮窗顶栏：与 AI 快捷切号浮窗严守同一 44px 几何基线，仅呈现本分区标题、关键态与快捷工具按钮。
 */
export const PopoverPureHeader: React.FC<PopoverPureHeaderProps> = ({
  icon,
  title,
  badge,
  refreshing = false,
  onRefresh,
  onOpenMainWindow,
  onClose,
  testId = "systools-popover-header",
}) => (
  <div
    data-testid={testId}
    className="flex h-[44px] shrink-0 items-center justify-between gap-2 px-3"
    style={{
      backgroundColor: "var(--mote-surface)",
      borderBottom: "1px solid var(--mote-border)",
    }}
  >
    <div className="flex min-w-0 items-center gap-2">
      <span
        className="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-[7px]"
        style={{
          backgroundColor: "var(--mote-accent-soft)",
          color: "var(--mote-accent)",
        }}
      >
        {icon}
      </span>
      <span className="truncate text-[12.5px] font-semibold tracking-[-0.01em]">
        {title}
      </span>
      {badge}
    </div>

    <div className="flex shrink-0 items-center gap-0.5">
      <button
        type="button"
        title="立即刷新"
        aria-label="立即刷新"
        onClick={onRefresh}
        className="mote-focus-ring inline-flex h-7 w-7 items-center justify-center rounded-[7px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
        style={{ color: "var(--mote-text-secondary)" }}
      >
        <RefreshCw size={13} className={refreshing ? "animate-spin" : undefined} />
      </button>
      <button
        type="button"
        title="在主窗口中打开系统工具"
        aria-label="打开主窗口"
        onClick={onOpenMainWindow}
        className="mote-focus-ring inline-flex h-7 w-7 items-center justify-center rounded-[7px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
        style={{ color: "var(--mote-text-secondary)" }}
      >
        <ExternalLink size={13} />
      </button>
      <button
        type="button"
        title="关闭浮窗 (Esc)"
        aria-label="关闭浮窗"
        onClick={onClose}
        className="mote-focus-ring inline-flex h-7 w-7 items-center justify-center rounded-[7px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
        style={{ color: "var(--mote-text-secondary)" }}
      >
        <X size={13.5} />
      </button>
    </div>
  </div>
);

export const SysToolsPopoverSkeleton: React.FC = () => (
  <div className="flex min-h-0 flex-1 flex-col gap-2.5 p-3">
    <div
      className="flex flex-col gap-2 rounded-[12px] p-2.5"
      style={{
        backgroundColor: "var(--mote-surface)",
        border: "1px solid var(--mote-border)",
      }}
    >
      <div className="flex items-center justify-between">
        <span className="mote-shimmer h-5 w-24 rounded" />
        <span className="mote-shimmer h-5 w-20 rounded" />
      </div>
      <span className="mote-shimmer h-[66px] w-full rounded-[8px]" />
      <div className="flex items-center justify-between">
        <span className="mote-shimmer h-3.5 w-28 rounded" />
        <span className="mote-shimmer h-3.5 w-24 rounded" />
      </div>
    </div>
    <div
      className="flex flex-col gap-2 rounded-[12px] p-2.5"
      style={{
        backgroundColor: "var(--mote-surface)",
        border: "1px solid var(--mote-border)",
      }}
    >
      <span className="mote-shimmer h-4 w-28 rounded" />
      <span className="mote-shimmer h-8 w-full rounded-[8px]" />
      <span className="mote-shimmer h-8 w-full rounded-[8px]" />
      <span className="mote-shimmer h-8 w-full rounded-[8px]" />
    </div>
  </div>
);
