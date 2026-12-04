import React from "react";
import { clsx } from "clsx";
import { Minus, Square, X } from "lucide-react";

export type ButtonVariant = "primary" | "secondary" | "ghost" | "danger";
export type ButtonSize = "sm" | "md";

export interface MoteButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  readonly variant?: ButtonVariant;
  readonly size?: ButtonSize;
  readonly icon?: React.ReactNode;
}

export const MoteButton: React.FC<MoteButtonProps> = ({
  variant = "secondary",
  size = "md",
  icon,
  className,
  children,
  style,
  disabled,
  ...rest
}) => {
  const heightCls = size === "sm" ? "h-8 px-2.5 text-xs gap-1.5" : "h-9 px-3.5 text-[13px] gap-2";
  const variantStyle: React.CSSProperties =
    variant === "primary"
      ? {
          backgroundColor: "var(--mote-accent)",
          color: "var(--mote-on-accent)",
          border: "1px solid transparent",
        }
      : variant === "danger"
        ? {
            backgroundColor: "var(--mote-danger-soft)",
            color: "var(--mote-danger)",
            border: "1px solid transparent",
          }
        : variant === "ghost"
          ? {
              backgroundColor: "transparent",
              color: "var(--mote-text-secondary)",
              border: "1px solid transparent",
            }
          : {
              backgroundColor: "var(--mote-surface)",
              color: "var(--mote-text-primary)",
              border: "1px solid var(--mote-border)",
            };

  return (
    <button
      type="button"
      disabled={disabled}
      className={clsx(
        "mote-focus-ring inline-flex items-center justify-center rounded-[8px] font-medium transition-opacity duration-150 select-none shrink-0",
        heightCls,
        disabled ? "opacity-45 cursor-not-allowed" : "cursor-pointer hover:opacity-90 active:opacity-80",
        className,
      )}
      style={{ ...variantStyle, ...style }}
      {...rest}
    >
      {icon && <span className="inline-flex shrink-0">{icon}</span>}
      {children}
    </button>
  );
};

export type BadgeTone = "neutral" | "accent" | "success" | "warning" | "danger";

export const MoteBadge: React.FC<{
  readonly tone?: BadgeTone;
  readonly dot?: boolean;
  readonly className?: string;
  readonly children: React.ReactNode;
}> = ({ tone = "neutral", dot = false, className, children }) => {
  const palette: Record<BadgeTone, { bg: string; fg: string; dotColor: string }> = {
    neutral: {
      bg: "var(--mote-surface-subtle)",
      fg: "var(--mote-text-secondary)",
      dotColor: "var(--mote-text-tertiary)",
    },
    accent: {
      bg: "var(--mote-accent-soft)",
      fg: "var(--mote-accent)",
      dotColor: "var(--mote-accent)",
    },
    success: {
      bg: "var(--mote-success-soft)",
      fg: "var(--mote-success)",
      dotColor: "var(--mote-success)",
    },
    warning: {
      bg: "var(--mote-warning-soft)",
      fg: "var(--mote-warning)",
      dotColor: "var(--mote-warning)",
    },
    danger: {
      bg: "var(--mote-danger-soft)",
      fg: "var(--mote-danger)",
      dotColor: "var(--mote-danger)",
    },
  };
  const colors = palette[tone];
  return (
    <span
      className={clsx(
        "inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-[11px] font-medium leading-4 whitespace-nowrap shrink-0",
        className,
      )}
      style={{ backgroundColor: colors.bg, color: colors.fg }}
    >
      {dot && (
        <span
          className="w-1.5 h-1.5 rounded-full shrink-0"
          style={{ backgroundColor: colors.dotColor }}
        />
      )}
      {children}
    </span>
  );
};

export const MoteCard: React.FC<{
  readonly className?: string;
  readonly style?: React.CSSProperties;
  readonly children: React.ReactNode;
}> = ({ className, style, children }) => (
  <div
    className={clsx("rounded-[12px] transition-colors duration-150", className)}
    style={{
      backgroundColor: "var(--mote-surface)",
      border: "1px solid var(--mote-border)",
      ...style,
    }}
  >
    {children}
  </div>
);

export const MoteSwitch: React.FC<{
  readonly checked: boolean;
  readonly onChange: (next: boolean) => void;
  readonly disabled?: boolean;
  readonly ariaLabel: string;
}> = ({ checked, onChange, disabled = false, ariaLabel }) => (
  <button
    type="button"
    role="switch"
    aria-checked={checked}
    aria-label={ariaLabel}
    disabled={disabled}
    onClick={() => onChange(!checked)}
    className={clsx(
      "mote-focus-ring relative inline-flex h-5 w-9 shrink-0 items-center rounded-full transition-colors duration-200",
      disabled ? "opacity-45 cursor-not-allowed" : "cursor-pointer",
    )}
    style={{
      backgroundColor: checked ? "var(--mote-accent)" : "var(--mote-border-strong)",
    }}
  >
    <span
      className="inline-block h-3.5 w-3.5 rounded-full bg-white shadow-sm transition-transform duration-200"
      style={{ transform: checked ? "translateX(18px)" : "translateX(3px)" }}
    />
  </button>
);

export const MoteInput: React.FC<React.InputHTMLAttributes<HTMLInputElement>> = ({
  className,
  style,
  ...rest
}) => (
  <input
    className={clsx(
      "mote-focus-ring h-9 w-full rounded-[8px] px-3 text-[13px] transition-colors",
      className,
    )}
    style={{
      backgroundColor: "var(--mote-app-bg)",
      color: "var(--mote-text-primary)",
      border: "1px solid var(--mote-border)",
      ...style,
    }}
    {...rest}
  />
);

export const MoteProgressBar: React.FC<{
  readonly percent: number;
  readonly tone?: "accent" | "success" | "warning" | "danger";
  readonly height?: number;
}> = ({ percent, tone = "accent", height = 6 }) => {
  const clamped = Math.max(0, Math.min(100, percent));
  const colorVar =
    tone === "success"
      ? "var(--mote-success)"
      : tone === "warning"
        ? "var(--mote-warning)"
        : tone === "danger"
          ? "var(--mote-danger)"
          : "var(--mote-accent)";
  return (
    <div
      className="w-full overflow-hidden rounded-full"
      style={{ height, backgroundColor: "var(--mote-surface-subtle)" }}
    >
      <div
        className="h-full rounded-full transition-all duration-300"
        style={{ width: `${clamped}%`, backgroundColor: colorVar }}
      />
    </div>
  );
};

export const WindowControls: React.FC<{
  readonly onMinimize: () => void;
  readonly onMaximize: () => void;
  readonly onClose: () => void;
}> = ({ onMinimize, onMaximize, onClose }) => (
  <div
    className="flex items-center shrink-0"
    style={{ WebkitAppRegion: "no-drag" } as React.CSSProperties}
  >
    <button
      type="button"
      aria-label="最小化"
      onClick={onMinimize}
      className="h-8 w-9 inline-flex items-center justify-center rounded-[6px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
      style={{ color: "var(--mote-text-secondary)" }}
    >
      <Minus size={14} strokeWidth={1.8} />
    </button>
    <button
      type="button"
      aria-label="最大化或还原"
      onClick={onMaximize}
      className="h-8 w-9 inline-flex items-center justify-center rounded-[6px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
      style={{ color: "var(--mote-text-secondary)" }}
    >
      <Square size={12} strokeWidth={1.8} />
    </button>
    <button
      type="button"
      aria-label="关闭窗口"
      onClick={onClose}
      className="h-8 w-9 inline-flex items-center justify-center rounded-[6px] cursor-pointer transition-colors hover:bg-[var(--mote-danger)] hover:text-white"
      style={{ color: "var(--mote-text-secondary)" }}
    >
      <X size={15} strokeWidth={1.8} />
    </button>
  </div>
);
