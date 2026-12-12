import React from "react";
import { useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";

export const SortableCardShell: React.FC<{
  readonly id: string;
  readonly sortable: boolean;
  readonly isActive: boolean;
  readonly selected?: boolean;
  readonly testId?: string;
  readonly children: React.ReactNode;
}> = ({ id, sortable, isActive, selected, testId, children }) => {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id,
    disabled: !sortable,
  });

  const style: React.CSSProperties = {
    transform: CSS.Transform.toString(transform),
    transition,
  };

  const stateClass = [
    isActive ? "mote-account-card-active" : "",
    selected ? "mote-account-card-selected" : "",
  ]
    .filter(Boolean)
    .join(" ");

  return (
    <div
      ref={setNodeRef}
      data-testid={testId}
      data-active={isActive ? "true" : undefined}
      data-selected={selected ? "true" : undefined}
      style={style}
      className={`group/card mote-account-card ${stateClass} ${isDragging ? "mote-account-card-dragging" : ""} flex flex-col justify-between gap-3 rounded-[14px] p-4${sortable ? " cursor-grab active:cursor-grabbing" : ""}`}
      {...(sortable ? attributes : {})}
      {...(sortable ? listeners : {})}
    >
      {children}
    </div>
  );
};
