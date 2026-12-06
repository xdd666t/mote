// 侧边栏主导航区：上方为可 Pointer 拖拽排序与右键快速移除的固定工坊列表，下方紧接固定「百宝箱」入口（无分割线）。

import React, { useEffect, useRef, useState } from "react";
import type { MainRouteId } from "@mote/core-navigation";
import { FixedToolboxNavItem, type MoteSideNavItem } from "./ShellContracts";
import { SideNavPixelSpec, sideNavItemTranslationY } from "./ShellSpecs";
import { SideNavItemButton } from "./SideNavItemButton";

export interface SideNavProps {
  readonly items: readonly MoteSideNavItem[];
  readonly selectedRouteId: MainRouteId;
  readonly compactSidebar: boolean;
  readonly iconOnly?: boolean;
  readonly quickRemoveRouteId: MainRouteId | null;
  readonly onQuickRemoveRequested: (routeId: MainRouteId) => void;
  readonly onQuickRemoveDismissed: (routeId?: MainRouteId) => void;
  readonly onSelect: (routeId: MainRouteId) => void;
  readonly onRemove: (routeId: MainRouteId) => void;
  readonly onMoveItem: (oldIndex: number, newIndex: number) => void;
}

interface PointerDragState {
  readonly routeId: MainRouteId;
  readonly startIndex: number;
  readonly startClientY: number;
  readonly currentOffsetPx: number;
  readonly targetIndex: number;
}

export const SideNav: React.FC<SideNavProps> = ({
  items,
  selectedRouteId,
  compactSidebar,
  iconOnly = false,
  quickRemoveRouteId,
  onQuickRemoveRequested,
  onQuickRemoveDismissed,
  onSelect,
  onRemove,
  onMoveItem,
}) => {
  const [htmlDragIndex, setHtmlDragIndex] = useState<number | null>(null);
  const [pointerDrag, setPointerDrag] = useState<PointerDragState | null>(null);
  const pointerDragRef = useRef<PointerDragState | null>(null);
  pointerDragRef.current = pointerDrag;
  const onMoveItemRef = useRef(onMoveItem);
  onMoveItemRef.current = onMoveItem;

  const draggableItems = items.filter((item) => item.showDragHandle);
  const stepPx =
    (iconOnly ? SideNavPixelSpec.railItemHeight : SideNavPixelSpec.itemHeight) +
    SideNavPixelSpec.customItemSpacing;
  const horizontalPadding = iconOnly
    ? SideNavPixelSpec.railContainerHorizontalPadding
    : compactSidebar
      ? SideNavPixelSpec.compactContainerHorizontalPadding
      : SideNavPixelSpec.containerHorizontalPadding;

  const isPointerDragging = pointerDrag !== null;

  useEffect(() => {
    if (!isPointerDragging) return;

    const previousCursor = document.body.style.cursor;
    const previousUserSelect = document.body.style.userSelect;
    document.body.style.cursor = "grabbing";
    document.body.style.userSelect = "none";

    const handlePointerMove = (e: PointerEvent) => {
      const current = pointerDragRef.current;
      if (!current) return;
      const rawDelta = e.clientY - current.startClientY;
      const minDelta = -current.startIndex * stepPx;
      const maxDelta = Math.max(0, (draggableItems.length - 1 - current.startIndex) * stepPx);
      const clampedDelta = Math.max(minDelta, Math.min(maxDelta, rawDelta));
      const deltaSteps = Math.round(clampedDelta / stepPx);
      const targetIndex = Math.max(
        0,
        Math.min(draggableItems.length - 1, current.startIndex + deltaSteps),
      );
      setPointerDrag({
        ...current,
        currentOffsetPx: clampedDelta,
        targetIndex,
      });
    };

    const finishPointerDrag = () => {
      const current = pointerDragRef.current;
      pointerDragRef.current = null;
      setPointerDrag(null);
      if (!current) return;
      if (current.targetIndex !== current.startIndex) {
        const newIndex =
          current.targetIndex > current.startIndex
            ? current.targetIndex + 1
            : current.targetIndex;
        onMoveItemRef.current(current.startIndex, newIndex);
      }
    };

    const cancelPointerDrag = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      pointerDragRef.current = null;
      setPointerDrag(null);
    };

    window.addEventListener("pointermove", handlePointerMove);
    window.addEventListener("pointerup", finishPointerDrag);
    window.addEventListener("pointercancel", finishPointerDrag);
    window.addEventListener("blur", finishPointerDrag);
    window.addEventListener("keydown", cancelPointerDrag);
    return () => {
      document.body.style.cursor = previousCursor;
      document.body.style.userSelect = previousUserSelect;
      window.removeEventListener("pointermove", handlePointerMove);
      window.removeEventListener("pointerup", finishPointerDrag);
      window.removeEventListener("pointercancel", finishPointerDrag);
      window.removeEventListener("blur", finishPointerDrag);
      window.removeEventListener("keydown", cancelPointerDrag);
    };
  }, [isPointerDragging, draggableItems.length, stepPx]);

  return (
    <nav
      aria-label="主工坊导航"
      onClick={() => {
        if (quickRemoveRouteId !== null) {
          onQuickRemoveDismissed();
        }
      }}
      style={{
        flex: 1,
        minHeight: 0,
        overflowY: "auto",
        overflowX: "hidden",
        display: "flex",
        flexDirection: "column",
        padding: `${SideNavPixelSpec.containerVerticalPadding}px ${horizontalPadding}px`,
        boxSizing: "border-box",
      }}
    >
      {items.length === 0 ? (
        !iconOnly && (
          <div
            style={{
              padding: `${SideNavPixelSpec.emptyTopPadding}px ${SideNavPixelSpec.emptyHorizontalPadding}px 2px ${SideNavPixelSpec.emptyHorizontalPadding}px`,
              fontSize: "11px",
              lineHeight: "15px",
              fontWeight: 600,
              color: "var(--mote-text-tertiary)",
            }}
          >
            未固定工坊
          </div>
        )
      ) : (
        <div
          style={{
            display: "flex",
            flexDirection: "column",
            gap: `${SideNavPixelSpec.customItemSpacing}px`,
            flexShrink: 0,
          }}
        >
          {items.map((item, idx) => {
            const isDragging = pointerDrag?.routeId === item.routeId;
            const translationY = pointerDrag
              ? sideNavItemTranslationY(
                  item.routeId,
                  pointerDrag.routeId,
                  pointerDrag.startIndex,
                  pointerDrag.targetIndex,
                  pointerDrag.currentOffsetPx,
                  stepPx,
                  idx,
                )
              : 0;

            return (
              <SideNavItemButton
                key={item.routeId}
                item={item}
                selected={selectedRouteId === item.routeId}
                iconOnly={iconOnly}
                dragging={isDragging}
                translationY={translationY}
                quickRemoveVisible={quickRemoveRouteId === item.routeId}
                onSelect={() => {
                  onQuickRemoveDismissed();
                  onSelect(item.routeId);
                }}
                onRemove={() => {
                  onQuickRemoveDismissed();
                  onRemove(item.routeId);
                }}
                onQuickRemoveRequested={() => onQuickRemoveRequested(item.routeId)}
                onQuickRemoveDismissed={() => onQuickRemoveDismissed(item.routeId)}
                onDragHandlePointerDown={
                  item.showDragHandle
                    ? (e) => {
                        if (e.button !== 0) return;
                        e.preventDefault();
                        e.stopPropagation();
                        onQuickRemoveDismissed();
                        setPointerDrag({
                          routeId: item.routeId,
                          startIndex: idx,
                          startClientY: e.clientY,
                          currentOffsetPx: 0,
                          targetIndex: idx,
                        });
                      }
                    : undefined
                }
                draggable={item.showDragHandle}
                onDragStart={() => setHtmlDragIndex(idx)}
                onDragOver={(e) => {
                  if (item.showDragHandle) {
                    e.preventDefault();
                  }
                }}
                onDrop={() => {
                  if (htmlDragIndex !== null && htmlDragIndex !== idx && item.showDragHandle) {
                    const targetNewIndex = idx > htmlDragIndex ? idx + 1 : idx;
                    onMoveItem(htmlDragIndex, targetNewIndex);
                  }
                  setHtmlDragIndex(null);
                }}
                onDragEnd={() => setHtmlDragIndex(null)}
              />
            );
          })}
        </div>
      )}

      {/* 4px 间距（空列表 6px）后紧接固定「百宝箱」入口，无多余分割线 */}
      <div
        style={{
          height: `${
            items.length === 0
              ? SideNavPixelSpec.emptyFixedTopSpacing
              : SideNavPixelSpec.fixedTopSpacing
          }px`,
          flexShrink: 0,
        }}
      />

      <SideNavItemButton
        item={FixedToolboxNavItem}
        selected={selectedRouteId === FixedToolboxNavItem.routeId}
        iconOnly={iconOnly}
        quickRemoveVisible={false}
        onSelect={() => {
          onQuickRemoveDismissed();
          onSelect(FixedToolboxNavItem.routeId);
        }}
      />
    </nav>
  );
};
