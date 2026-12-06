import React from "react";
import {
  DndContext,
  PointerSensor,
  closestCenter,
  useSensor,
  useSensors,
  type DragEndEvent,
} from "@dnd-kit/core";
import { SortableContext, arrayMove, rectSortingStrategy } from "@dnd-kit/sortable";

export interface SortableAccountGridProps<T extends { readonly id: string }> {
  readonly items: readonly T[];
  readonly canDragSort: boolean;
  readonly onReorder: (orderedIds: string[]) => void;
  readonly renderCard: (item: T, sortable: boolean) => React.ReactNode;
}

/**
 * 单平台泛型卡片网格容器：原生内置 PointerSensor 拖拽排序，
 * 由各平台独立 Feature 包注入自身账号卡片渲染函数，彻底消除 7 平台合体渲染器。
 */
export function SortableAccountGrid<T extends { readonly id: string }>({
  items,
  canDragSort,
  onReorder,
  renderCard,
}: SortableAccountGridProps<T>): React.ReactElement {
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 6 } }),
  );
  const sortable = canDragSort && items.length > 1;
  const ids = items.map((item) => item.id);

  const grid = (
    <div
      className="grid gap-3"
      style={{ gridTemplateColumns: "repeat(auto-fill, minmax(292px, 1fr))" }}
    >
      {items.map((item) => (
        <React.Fragment key={item.id}>{renderCard(item, sortable)}</React.Fragment>
      ))}
    </div>
  );

  if (!sortable) {
    return grid;
  }

  const handleDragEnd = (event: DragEndEvent) => {
    const { active, over } = event;
    if (!over || active.id === over.id) return;
    const oldIdx = ids.indexOf(String(active.id));
    const newIdx = ids.indexOf(String(over.id));
    if (oldIdx < 0 || newIdx < 0) return;
    onReorder(arrayMove([...ids], oldIdx, newIdx));
  };

  return (
    <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={handleDragEnd}>
      <SortableContext items={ids} strategy={rectSortingStrategy}>
        {grid}
      </SortableContext>
    </DndContext>
  );
}
