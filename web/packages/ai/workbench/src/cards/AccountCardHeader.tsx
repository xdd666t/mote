import React from "react";
import { Copy } from "lucide-react";
import { MoteTooltip } from "@mote/core-design-system";
import { PlatformBrandIcon, getAIPlatformPlugin } from "@mote/ai-sdk";

export interface AccountCardErrorIconProps {
  readonly reason: string;
  readonly testId?: string;
}

/**
 * 账号卡片顶栏圆形红色感叹号异常指示器：悬停展示完整异常原因。
 */
export const AccountCardErrorIcon: React.FC<AccountCardErrorIconProps> = ({ reason, testId }) => {
  const tooltipContent = (
    <div className="flex max-w-[260px] flex-col gap-1">
      <div
        className="flex items-center gap-1.5 text-[11px] font-semibold leading-4"
        style={{ color: "var(--mote-danger)" }}
      >
        <span
          className="h-1.5 w-1.5 shrink-0 rounded-full"
          style={{ backgroundColor: "var(--mote-danger)" }}
        />
        <span>异常原因</span>
      </div>
      <div
        className="text-[11.5px] leading-[1.45] break-words"
        style={{ color: "var(--mote-text-primary)" }}
      >
        {reason}
      </div>
    </div>
  );

  return (
    <MoteTooltip
      variant="card"
      side="top"
      delayMs={120}
      maxWidth="min(280px, calc(100vw - 16px))"
      testId={testId ? `${testId}-tooltip` : undefined}
      content={tooltipContent}
    >
      <button
        type="button"
        data-testid={testId}
        aria-label={`异常原因：${reason}`}
        onPointerDown={(e) => e.stopPropagation()}
        className="mote-focus-ring inline-flex h-5 w-5 shrink-0 items-center justify-center rounded-full cursor-help transition-transform duration-150 hover:scale-105"
        style={{
          backgroundColor: "var(--mote-danger-soft)",
          border: "1px solid color-mix(in srgb, var(--mote-danger) 30%, transparent)",
          color: "var(--mote-danger)",
          boxShadow: "0 1px 2px color-mix(in srgb, var(--mote-danger) 10%, transparent)",
        }}
      >
        <svg width="12" height="12" viewBox="0 0 16 16" fill="none" aria-hidden="true">
          <path d="M8 3.6v5.2" stroke="currentColor" strokeWidth="2.1" strokeLinecap="round" />
          <circle cx="8" cy="11.9" r="1.2" fill="currentColor" />
        </svg>
      </button>
    </MoteTooltip>
  );
};

export interface AccountCardHeaderProps {
  readonly platform: string;
  readonly title: string;
  readonly subtitle: string;
  readonly copyLabel: string;
  readonly selected: boolean;
  readonly errorReason?: string;
  readonly errorTestId?: string;
  readonly badges: React.ReactNode;
  readonly subtitleRight?: React.ReactNode;
  readonly groupName?: string;
  readonly tags?: readonly string[];
  readonly onToggleSelect: () => void;
  readonly onCopyIdentity: () => void;
}

export const AccountCardHeader: React.FC<AccountCardHeaderProps> = ({
  platform,
  title,
  subtitle,
  copyLabel,
  selected,
  errorReason,
  errorTestId,
  badges,
  subtitleRight,
  groupName,
  tags,
  onToggleSelect,
  onCopyIdentity,
}) => {
  const plugin = getAIPlatformPlugin(platform);
  const softBg = plugin?.brandSoftBg ?? "var(--mote-accent-soft)";
  const accent = plugin?.brandColorLight ?? "var(--mote-accent)";
  const hasTags = Boolean(subtitleRight || groupName || (tags && tags.length > 0));

  return (
    <div className="flex items-start gap-2">
      <div className="flex shrink-0 items-center gap-2 pt-0.5">
        <input
          type="checkbox"
          checked={selected}
          aria-label={`选择 ${title}`}
          onPointerDown={(e) => e.stopPropagation()}
          onChange={onToggleSelect}
          className={`h-3.5 w-3.5 shrink-0 cursor-pointer accent-[var(--mote-accent)] transition-opacity duration-150 ${
            selected ? "opacity-100" : "opacity-55 group-hover/card:opacity-100 focus-visible:opacity-100"
          }`}
        />
        <span
          className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[9px]"
          style={{ backgroundColor: softBg, color: accent }}
        >
          <PlatformBrandIcon platformId={platform} size={16} />
        </span>
      </div>

      <div className="min-w-0 flex-1">
        <div className="flex items-center justify-between gap-2">
          <div className="flex min-w-0 items-center gap-1">
            <span className="truncate text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              {title}
            </span>
            <button
              type="button"
              title={copyLabel}
              aria-label={copyLabel}
              onPointerDown={(e) => e.stopPropagation()}
              onClick={onCopyIdentity}
              className="shrink-0 rounded p-0.5 opacity-60 cursor-pointer hover:opacity-100"
              style={{ color: "var(--mote-text-tertiary)" }}
            >
              <Copy size={11} />
            </button>
          </div>
          <div className="flex shrink-0 items-center gap-1">
            {errorReason && <AccountCardErrorIcon reason={errorReason} testId={errorTestId} />}
            {badges}
          </div>
        </div>

        <div className="mt-1 flex items-start justify-between gap-2">
          <div className="min-w-[64px] flex-1 truncate text-[11px] leading-4" style={{ color: "var(--mote-text-tertiary)" }}>
            {subtitle}
          </div>
          {hasTags && (
            <div className="flex min-w-0 flex-wrap items-center justify-end gap-1" data-testid="account-card-tags">
              {subtitleRight}
              {groupName && (
                <span
                  className="rounded-md px-1.5 py-0.5 text-[10px] leading-3 font-semibold"
                  style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
                >
                  {groupName}
                </span>
              )}
              {(tags ?? []).map((t) => (
                <span
                  key={t}
                  className="rounded-md px-1.5 py-0.5 text-[10px] leading-3 font-medium"
                  style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}
                >
                  #{t}
                </span>
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
