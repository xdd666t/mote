import React, { useState } from "react";
import * as Tooltip from "@radix-ui/react-tooltip";
import { GripVertical, X } from "lucide-react";
import { RouteGlyph } from "./NavIcons";
import {
  ShellTestTags,
  SideNavItemStatus,
  type MoteSideNavItem,
} from "./ShellContracts";
import { SideNavPixelSpec, SideNavQuickRemovePixelSpec } from "./ShellSpecs";

export interface SideNavItemButtonProps {
  readonly item: MoteSideNavItem;
  readonly selected: boolean;
  readonly iconOnly?: boolean;
  readonly dragging?: boolean;
  readonly translationY?: number;
  readonly quickRemoveVisible?: boolean;
  readonly onSelect: () => void;
  readonly onRemove?: () => void;
  readonly onQuickRemoveRequested?: () => void;
  readonly onQuickRemoveDismissed?: () => void;
  readonly onDragHandlePointerDown?: (e: React.PointerEvent<HTMLSpanElement>) => void;
  readonly draggable?: boolean;
  readonly onDragStart?: (e: React.DragEvent<HTMLDivElement>) => void;
  readonly onDragOver?: (e: React.DragEvent<HTMLDivElement>) => void;
  readonly onDrop?: (e: React.DragEvent<HTMLDivElement>) => void;
  readonly onDragEnd?: (e: React.DragEvent<HTMLDivElement>) => void;
}

export const SideNavItemButton: React.FC<SideNavItemButtonProps> = ({
  item,
  selected,
  iconOnly = false,
  dragging = false,
  translationY = 0,
  quickRemoveVisible = false,
  onSelect,
  onRemove,
  onQuickRemoveRequested,
  onQuickRemoveDismissed,
  onDragHandlePointerDown,
  draggable,
  onDragStart,
  onDragOver,
  onDrop,
  onDragEnd,
}) => {
  const [hovered, setHovered] = useState(false);
  const [focused, setFocused] = useState(false);
  const [quickRemoveHovered, setQuickRemoveHovered] = useState(false);
  const [dragHandleHovered, setDragHandleHovered] = useState(false);

  const active = hovered || focused;
  const scale = dragging ? SideNavPixelSpec.draggingScale : 1;

  const backgroundColor = selected
    ? "var(--mote-sidebar-item-selected)"
    : active || dragging
      ? "var(--mote-sidebar-item-hover)"
      : "transparent";

  const borderColor = selected
    ? "var(--mote-sidebar-item-selected-border)"
    : "transparent";

  const labelColor = selected
    ? "var(--mote-accent)"
    : active
      ? "var(--mote-text-primary)"
      : "var(--mote-text-secondary)";

  const boxShadow = dragging
    ? `0 ${SideNavPixelSpec.draggingElevation}px 20px rgba(15, 23, 42, 0.18)`
    : selected
      ? "var(--mote-sidebar-item-selected-shadow)"
      : "none";

  const itemHeight = iconOnly
    ? SideNavPixelSpec.railItemHeight
    : SideNavPixelSpec.itemHeight;
  const itemRadius = iconOnly
    ? SideNavPixelSpec.railItemRadius
    : SideNavPixelSpec.itemRadius;
  const indicatorInset = iconOnly
    ? SideNavPixelSpec.railSelectedIndicatorVerticalInset
    : SideNavPixelSpec.selectedIndicatorVerticalInset;
  const iconSize = iconOnly
    ? SideNavPixelSpec.railIconSize
    : SideNavPixelSpec.iconSize;

  const buttonNode = (
    <div
      data-testid={ShellTestTags.item(item.routeId)}
      role="button"
      tabIndex={0}
      aria-current={selected ? "page" : undefined}
      aria-label={item.fullLabel}
      title={iconOnly ? undefined : item.fullLabel}
      draggable={draggable}
      onDragStart={onDragStart}
      onDragOver={onDragOver}
      onDrop={onDrop}
      onDragEnd={onDragEnd}
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={() => {
        setHovered(false);
        onQuickRemoveDismissed?.();
      }}
      onFocus={() => setFocused(true)}
      onBlur={() => setFocused(false)}
      onContextMenu={(e) => {
        if (item.removable) {
          e.preventDefault();
          onQuickRemoveRequested?.();
        }
      }}
      onKeyDown={(e) => {
        if (e.key === "Enter" || e.key === " ") {
          e.preventDefault();
          onQuickRemoveDismissed?.();
          onSelect();
        }
      }}
      onClick={() => {
        onQuickRemoveDismissed?.();
        onSelect();
      }}
      className="mote-focus-ring"
      style={{
        position: "relative",
        width: "100%",
        height: `${itemHeight}px`,
        borderRadius: `${itemRadius}px`,
        border: `1px solid ${borderColor}`,
        backgroundColor,
        display: "flex",
        alignItems: "center",
        justifyContent: iconOnly ? "center" : "flex-start",
        padding: iconOnly ? "0" : `0 ${SideNavPixelSpec.itemHorizontalPadding}px`,
        cursor: "pointer",
        userSelect: "none",
        boxSizing: "border-box",
        transform: `translateY(${translationY}px) scale(${scale})`,
        zIndex: dragging ? 10 : 1,
        boxShadow,
        transition: dragging
          ? "background-color 120ms ease, box-shadow 120ms ease"
          : "transform 140ms cubic-bezier(0.2, 0.8, 0.2, 1), background-color 120ms ease, border-color 120ms ease, box-shadow 120ms ease",
      }}
    >
      {/* 左侧边缘 3.5px 品牌选中指示条 */}
      <span
        aria-hidden="true"
        style={{
          position: "absolute",
          left: "-1px",
          top: `${indicatorInset}px`,
          bottom: `${indicatorInset}px`,
          width: `${SideNavPixelSpec.selectedIndicatorWidth}px`,
          borderTopRightRadius: `${SideNavPixelSpec.indicatorRadius}px`,
          borderBottomRightRadius: `${SideNavPixelSpec.indicatorRadius}px`,
          backgroundColor: selected ? "var(--mote-accent)" : "transparent",
          transition: "background-color 140ms ease",
          pointerEvents: "none",
        }}
      />

      {iconOnly ? (
        quickRemoveVisible && item.removable ? (
          <button
            type="button"
            data-testid={ShellTestTags.quickRemove(item.routeId)}
            aria-label={`从侧边栏移除 ${item.label}`}
            title="从侧边栏移除"
            onMouseEnter={() => setQuickRemoveHovered(true)}
            onMouseLeave={() => setQuickRemoveHovered(false)}
            onClick={(e) => {
              e.stopPropagation();
              onRemove?.();
            }}
            style={{
              width: "26px",
              height: "26px",
              borderRadius: `${SideNavQuickRemovePixelSpec.buttonRadius}px`,
              border: "none",
              backgroundColor: quickRemoveHovered ? "var(--mote-danger-soft)" : "transparent",
              color: "var(--mote-danger)",
              display: "inline-flex",
              alignItems: "center",
              justifyContent: "center",
              padding: 0,
              cursor: "pointer",
              transition: "background-color 120ms ease, color 120ms ease",
            }}
          >
            <X size={SideNavQuickRemovePixelSpec.iconSize} strokeWidth={2} />
          </button>
        ) : (
          <span
            style={{
              display: "inline-flex",
              alignItems: "center",
              justifyContent: "center",
              color: labelColor,
              flexShrink: 0,
              transition: "color 120ms ease",
            }}
          >
            <RouteGlyph routeId={item.routeId} size={iconSize} strokeWidth={1.75} />
          </span>
        )
      ) : (
        <>
          <span
            style={{
              display: "inline-flex",
              alignItems: "center",
              justifyContent: "center",
              color: labelColor,
              flexShrink: 0,
              transition: "color 120ms ease",
            }}
          >
            <RouteGlyph routeId={item.routeId} size={iconSize} strokeWidth={1.75} />
          </span>

          <span style={{ width: `${SideNavPixelSpec.labelStartGap}px`, flexShrink: 0 }} />

          <span
            style={{
              flex: 1,
              minWidth: 0,
              fontSize: "13px",
              lineHeight: "18px",
              fontWeight: selected ? 600 : 500,
              color: labelColor,
              whiteSpace: "nowrap",
              overflow: "hidden",
              textOverflow: "ellipsis",
              transition: "color 120ms ease",
            }}
          >
            {item.label}
          </span>

          {quickRemoveVisible && item.removable ? (
            <button
              type="button"
              data-testid={ShellTestTags.quickRemove(item.routeId)}
              aria-label={`从侧边栏移除 ${item.label}`}
              title="从侧边栏移除"
              onMouseEnter={() => setQuickRemoveHovered(true)}
              onMouseLeave={() => setQuickRemoveHovered(false)}
              onClick={(e) => {
                e.stopPropagation();
                onRemove?.();
              }}
              style={{
                width: `${SideNavQuickRemovePixelSpec.buttonSize}px`,
                height: `${SideNavQuickRemovePixelSpec.buttonSize}px`,
                borderRadius: `${SideNavQuickRemovePixelSpec.buttonRadius}px`,
                border: "none",
                backgroundColor: quickRemoveHovered ? "var(--mote-danger-soft)" : "transparent",
                color: quickRemoveHovered ? "var(--mote-danger)" : "var(--mote-text-secondary)",
                display: "inline-flex",
                alignItems: "center",
                justifyContent: "center",
                padding: 0,
                cursor: "pointer",
                flexShrink: 0,
                transition: "background-color 120ms ease, color 120ms ease",
              }}
            >
              <X size={SideNavQuickRemovePixelSpec.iconSize} strokeWidth={2} />
            </button>
          ) : item.showDragHandle ? (
            <span
              data-testid={ShellTestTags.dragHandle(item.routeId)}
              role="button"
              aria-label={`拖动排序 ${item.label}`}
              title={`拖动排序 ${item.label}（右键可快速移除）`}
              onMouseEnter={() => setDragHandleHovered(true)}
              onMouseLeave={() => setDragHandleHovered(false)}
              onPointerDown={onDragHandlePointerDown}
              onClick={(e) => e.stopPropagation()}
              style={{
                width: `${SideNavPixelSpec.dragHandleWidth}px`,
                height: `${SideNavPixelSpec.dragHandleHeight}px`,
                borderRadius: `${SideNavPixelSpec.dragHandleRadius}px`,
                backgroundColor: dragHandleHovered ? "var(--mote-surface-hover)" : "transparent",
                color: "var(--mote-text-tertiary)",
                opacity: dragging || dragHandleHovered ? 1 : active ? 0.85 : 0.42,
                display: "inline-flex",
                alignItems: "center",
                justifyContent: "center",
                boxSizing: "border-box",
                cursor: dragging ? "grabbing" : "grab",
                flexShrink: 0,
                touchAction: "none",
                transition: "opacity 120ms ease, background-color 120ms ease",
              }}
            >
              <GripVertical size={SideNavPixelSpec.dragHandleIconSize} strokeWidth={1.75} />
            </span>
          ) : item.status === SideNavItemStatus.TransientSelected ? (
            <span
              style={{
                fontSize: "10px",
                lineHeight: "14px",
                fontWeight: 500,
                padding: "1px 5px",
                borderRadius: "5px",
                backgroundColor: "var(--mote-surface-subtle)",
                color: "var(--mote-text-tertiary)",
                flexShrink: 0,
              }}
            >
              临时
            </span>
          ) : null}
        </>
      )}
    </div>
  );

  if (!iconOnly || dragging || quickRemoveVisible) {
    return buttonNode;
  }

  return (
    <Tooltip.Root delayDuration={200}>
      <Tooltip.Trigger asChild>{buttonNode}</Tooltip.Trigger>
      <Tooltip.Portal>
        <Tooltip.Content
          side="right"
          sideOffset={10}
          className="mote-animate-fade z-[970] rounded-[8px] px-2.5 py-1.5 text-xs font-medium"
          style={{
            backgroundColor: "var(--mote-text-primary)",
            color: "var(--mote-surface)",
            boxShadow: "var(--mote-shadow-float)",
          }}
        >
          {item.label}
        </Tooltip.Content>
      </Tooltip.Portal>
    </Tooltip.Root>
  );
};
