import React from "react";
import { useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { clsx } from "clsx";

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

  const borderColor = isActive
    ? "1.5px solid var(--mote-accent)"
    : selected
      ? "1.5px solid var(--mote-accent-ring)"
      : "1px solid var(--mote-border)";
  const boxShadow = isActive
    ? "0 0 0 3px var(--mote-accent-soft), var(--mote-shadow-card)"
    : selected
      ? "0 0 0 2px var(--mote-accent-soft), var(--mote-shadow-card)"
      : "var(--mote-shadow-card)";

  const style: React.CSSProperties = {
    transform: CSS.Transform.toString(transform),
    transition,
    opacity: isDragging ? 0.65 : 1,
    zIndex: isDragging ? 30 : undefined,
    backgroundColor: "var(--mote-surface)",
    border: borderColor,
    boxShadow: isDragging ? "var(--mote-shadow-float)" : boxShadow,
  };

  return (
    <div
      ref={setNodeRef}
      data-testid={testId}
      style={style}
      className={clsx(
        "flex flex-col justify-between gap-3 rounded-[14px] p-4 transition-colors duration-150",
        sortable && "cursor-grab active:cursor-grabbing",
      )}
      {...(sortable ? attributes : {})}
      {...(sortable ? listeners : {})}
    >
      {children}
    </div>
  );
};
