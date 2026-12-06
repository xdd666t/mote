import React from "react";
import { Copy } from "lucide-react";
import { PlatformBrandIcon, getAIPlatformPlugin } from "@mote/ai-sdk";

export interface AccountCardHeaderProps {
  readonly platform: string;
  readonly title: string;
  readonly subtitle: string;
  readonly copyLabel: string;
  readonly selected: boolean;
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
          className="h-3.5 w-3.5 shrink-0 cursor-pointer accent-[var(--mote-accent)]"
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
          <div className="flex shrink-0 items-center gap-1">{badges}</div>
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
