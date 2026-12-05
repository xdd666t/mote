import React, { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import {
  CalendarCheck2,
  Check,
  ChevronDown,
  Download,
  Edit3,
  Info,
  LayoutList,
  Loader2,
  MoreHorizontal,
  Play,
  RefreshCw,
  Trash2,
} from "lucide-react";
import { MoteButton, MoteIconButton } from "@mote/core-design-system";

export interface OverflowCheckinAction {
  readonly checkedInToday: boolean;
  readonly busy: boolean;
  readonly testId?: string;
  readonly onClick: () => void;
}

export interface AccountOverflowMenuProps {
  readonly moreButtonTestId?: string;
  readonly menuTestId?: string;
  readonly checkin?: OverflowCheckinAction;
  readonly modelsCount?: number;
  readonly modelsTestId?: string;
  readonly onOpenModels?: () => void;
  readonly detailLabel?: string;
  readonly detailTestId?: string;
  readonly onOpenDetail: () => void;
  readonly deleteTestId?: string;
  readonly onDelete?: () => void;
}

const MENU_WIDTH = 176;
const VIEWPORT_MARGIN = 8;
const MENU_OFFSET = 6;

interface FloatingMenuPosition {
  readonly left: number;
  readonly top?: number;
  readonly bottom?: number;
}

export const AccountOverflowMenu: React.FC<AccountOverflowMenuProps> = ({
  moreButtonTestId,
  menuTestId,
  checkin,
  modelsCount,
  modelsTestId,
  onOpenModels,
  detailLabel = "查看详情",
  detailTestId,
  onOpenDetail,
  deleteTestId,
  onDelete,
}) => {
  const [open, setOpen] = useState(false);
  const [pos, setPos] = useState<FloatingMenuPosition>({ left: VIEWPORT_MARGIN, top: VIEWPORT_MARGIN });
  const triggerRef = useRef<HTMLDivElement | null>(null);
  const menuRef = useRef<HTMLDivElement | null>(null);

  const itemCount =
    (checkin ? 1 : 0) +
    (onOpenModels ? 1 : 0) +
    1 +
    (onDelete ? 1 : 0);

  const updatePosition = useCallback(() => {
    const triggerEl = triggerRef.current;
    if (!triggerEl) return;
    const rect = triggerEl.getBoundingClientRect();
    const viewportW = window.innerWidth || 1024;
    const viewportH = window.innerHeight || 768;
    const estimatedHeight = itemCount * 34 + (onDelete ? 18 : 12);

    const rawLeft = rect.right - MENU_WIDTH;
    const left = Math.max(VIEWPORT_MARGIN, Math.min(rawLeft, viewportW - MENU_WIDTH - VIEWPORT_MARGIN));
    const spaceBelow = viewportH - rect.bottom;
    const openUpward = spaceBelow < estimatedHeight + MENU_OFFSET && rect.top > spaceBelow;

    if (openUpward) {
      setPos({
        left,
        bottom: Math.max(VIEWPORT_MARGIN, viewportH - rect.top + MENU_OFFSET),
      });
    } else {
      setPos({
        left,
        top: Math.max(VIEWPORT_MARGIN, rect.bottom + MENU_OFFSET),
      });
    }
  }, [itemCount, onDelete]);

  useLayoutEffect(() => {
    if (!open) return;
    updatePosition();
  }, [open, updatePosition]);

  useEffect(() => {
    if (!open) return;
    const onMouseDown = (e: MouseEvent) => {
      const target = e.target as Node | null;
      if (triggerRef.current?.contains(target) || menuRef.current?.contains(target)) {
        return;
      }
      setOpen(false);
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    const onScrollOrResize = (e: Event) => {
      const target = e.target as Node | null;
      if (target && menuRef.current?.contains(target)) return;
      setOpen(false);
    };
    document.addEventListener("mousedown", onMouseDown);
    document.addEventListener("keydown", onKeyDown);
    window.addEventListener("resize", onScrollOrResize);
    window.addEventListener("scroll", onScrollOrResize, true);
    return () => {
      document.removeEventListener("mousedown", onMouseDown);
      document.removeEventListener("keydown", onKeyDown);
      window.removeEventListener("resize", onScrollOrResize);
      window.removeEventListener("scroll", onScrollOrResize, true);
    };
  }, [open]);

  const runAction = (fn: () => void) => {
    setOpen(false);
    fn();
  };

  const menuContent = open ? (
    <div
      ref={menuRef}
      role="menu"
      aria-label="更多操作"
      data-testid={menuTestId}
      onPointerDown={(e) => e.stopPropagation()}
      className="mote-animate-panel fixed z-[90] flex flex-col gap-0.5 rounded-[12px] p-1.5"
      style={{
        width: `${MENU_WIDTH}px`,
        left: `${pos.left}px`,
        top: pos.top !== undefined ? `${pos.top}px` : undefined,
        bottom: pos.bottom !== undefined ? `${pos.bottom}px` : undefined,
        backgroundColor: "var(--mote-surface)",
        border: "1px solid var(--mote-border)",
        boxShadow: "var(--mote-shadow-float)",
      }}
    >
      {checkin && (
        <OverflowMenuItem
          icon={checkin.busy ? <Loader2 size={13} className="animate-spin" /> : <CalendarCheck2 size={13} />}
          label="每日签到"
          badge={checkin.checkedInToday ? "已签" : undefined}
          badgeTone="success"
          disabled={checkin.busy}
          testId={checkin.testId}
          onClick={() => runAction(checkin.onClick)}
        />
      )}
      {onOpenModels && (
        <OverflowMenuItem
          icon={<LayoutList size={13} />}
          label="查看模型列表"
          badge={modelsCount && modelsCount > 0 ? String(modelsCount) : undefined}
          testId={modelsTestId}
          onClick={() => runAction(onOpenModels)}
        />
      )}
      <OverflowMenuItem
        icon={<Info size={13} />}
        label={detailLabel}
        testId={detailTestId}
        onClick={() => runAction(onOpenDetail)}
      />
      {onDelete && (
        <>
          <div className="my-0.5" style={{ borderTop: "1px solid var(--mote-border)" }} />
          <OverflowMenuItem
            icon={<Trash2 size={13} />}
            label="移入回收站"
            danger
            testId={deleteTestId}
            onClick={() => runAction(onDelete)}
          />
        </>
      )}
    </div>
  ) : null;

  return (
    <div ref={triggerRef} className="relative inline-flex shrink-0" onPointerDown={(e) => e.stopPropagation()}>
      <MoteIconButton
        size="sm"
        title="更多操作"
        aria-label="更多操作"
        aria-haspopup="menu"
        aria-expanded={open}
        active={open}
        data-testid={moreButtonTestId}
        onClick={() => setOpen((v) => !v)}
      >
        <MoreHorizontal size={14} />
      </MoteIconButton>
      {menuContent && typeof document !== "undefined" ? createPortal(menuContent, document.body) : menuContent}
    </div>
  );
};

const OverflowMenuItem: React.FC<{
  readonly icon: React.ReactNode;
  readonly label: string;
  readonly badge?: string;
  readonly badgeTone?: "accent" | "success";
  readonly danger?: boolean;
  readonly disabled?: boolean;
  readonly testId?: string;
  readonly onClick: () => void;
}> = ({ icon, label, badge, badgeTone = "accent", danger = false, disabled = false, testId, onClick }) => (
  <button
    type="button"
    role="menuitem"
    disabled={disabled}
    data-testid={testId}
    onClick={onClick}
    className={`flex w-full items-center justify-between gap-2 rounded-[8px] px-2.5 py-1.5 text-left text-xs font-medium transition-colors ${
      disabled
        ? "opacity-45 cursor-not-allowed"
        : danger
          ? "cursor-pointer hover:bg-[var(--mote-danger-soft)]"
          : "cursor-pointer hover:bg-[var(--mote-surface-subtle)]"
    }`}
    style={{ color: danger ? "var(--mote-danger)" : "var(--mote-text-primary)" }}
  >
    <span className="flex min-w-0 items-center gap-2">
      <span className="shrink-0">{icon}</span>
      <span className="truncate">{label}</span>
    </span>
    {badge && (
      <span
        className="inline-flex h-4 shrink-0 items-center justify-center rounded-full px-1.5 text-[10px] font-semibold"
        style={{
          backgroundColor: badgeTone === "success" ? "var(--mote-success-soft)" : "var(--mote-accent-soft)",
          color: badgeTone === "success" ? "var(--mote-success)" : "var(--mote-accent)",
        }}
      >
        {badge}
      </span>
    )}
  </button>
);

export interface AccountCardFooterProps extends AccountOverflowMenuProps {
  readonly isActive: boolean;
  readonly isSwitching: boolean;
  readonly isRefreshing?: boolean;
  readonly switchTitle: string;
  readonly switchDisabled?: boolean;
  readonly onSwitch: () => void;
  readonly launchOptionsTitle?: string;
  readonly launchOptionsAriaLabel?: string;
  readonly launchOptionsDisabled?: boolean;
  readonly onOpenLaunchOptions?: () => void;
  readonly exportTestId?: string;
  readonly exportTitle?: string;
  readonly onExport?: () => void;
  readonly refreshTitle?: string;
  readonly refreshAriaLabel?: string;
  readonly onRefresh?: () => void;
  readonly editLabel?: string;
  readonly editTestId?: string;
  readonly onEdit?: () => void;
}

export const AccountCardFooter: React.FC<AccountCardFooterProps> = ({
  isActive,
  isSwitching,
  isRefreshing = false,
  switchTitle,
  switchDisabled = false,
  onSwitch,
  launchOptionsTitle = "切号与重启选项",
  launchOptionsAriaLabel = "切号与重启选项",
  launchOptionsDisabled,
  onOpenLaunchOptions,
  exportTestId,
  exportTitle = "导出此账号（cockpit-tools / Mote 格式）",
  onExport,
  refreshTitle = "刷新配额",
  refreshAriaLabel = "刷新配额",
  onRefresh,
  editLabel = "编辑备注与标签",
  editTestId,
  onEdit,
  ...overflowProps
}) => (
  <div
    className="flex items-center justify-between gap-2 pt-2"
    style={{ borderTop: "1px solid var(--mote-border)" }}
    onPointerDown={(e) => e.stopPropagation()}
  >
    <div className="flex min-w-0 items-center gap-1">
      <MoteButton
        size="sm"
        variant={isActive ? "soft" : "primary"}
        title={switchTitle}
        disabled={switchDisabled}
        icon={
          isSwitching ? (
            <Loader2 size={12} className="animate-spin" />
          ) : isActive ? (
            <Check size={12} />
          ) : (
            <Play size={12} />
          )
        }
        onClick={onSwitch}
      >
        切号
      </MoteButton>
      {onOpenLaunchOptions && (
        <MoteIconButton
          size="sm"
          title={launchOptionsTitle}
          aria-label={launchOptionsAriaLabel}
          disabled={launchOptionsDisabled ?? switchDisabled}
          onClick={onOpenLaunchOptions}
        >
          <ChevronDown size={13} />
        </MoteIconButton>
      )}
    </div>
    <div className="flex shrink-0 items-center gap-1">
      {onExport && (
        <MoteIconButton
          size="sm"
          data-testid={exportTestId}
          title={exportTitle}
          aria-label="导出账号"
          onClick={onExport}
        >
          <Download size={13} />
        </MoteIconButton>
      )}
      {onRefresh && (
        <MoteIconButton
          size="sm"
          title={refreshTitle}
          aria-label={refreshAriaLabel}
          disabled={isRefreshing}
          onClick={onRefresh}
        >
          <RefreshCw size={13} className={isRefreshing ? "animate-spin" : ""} />
        </MoteIconButton>
      )}
      {onEdit && (
        <MoteIconButton
          size="sm"
          data-testid={editTestId}
          title={editLabel}
          aria-label={editLabel}
          onClick={onEdit}
        >
          <Edit3 size={13} />
        </MoteIconButton>
      )}
      <AccountOverflowMenu {...overflowProps} />
    </div>
  </div>
);
