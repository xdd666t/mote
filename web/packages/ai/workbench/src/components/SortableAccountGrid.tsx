import React from "react";
import {
  DndContext,
  PointerSensor,
  closestCenter,
  useSensor,
  useSensors,
  type DragEndEvent,
} from "@dnd-kit/core";
import {
  SortableContext,
  arrayMove,
  rectSortingStrategy,
  useSortable,
} from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { ArrowRightLeft, RefreshCw } from "lucide-react";
import { MoteBadge, MoteButton } from "@mote/core-design-system";
import {
  healthLabel,
  healthTone,
  maskEmailOrIdentity,
  type PublicAccountEnvelope,
} from "@mote/ai-sdk";

const SortableItem: React.FC<{
  readonly id: string;
  readonly disabled?: boolean;
  readonly children: React.ReactNode;
}> = ({ id, disabled, children }) => {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id,
    disabled,
  });
  return (
    <div
      ref={setNodeRef}
      style={{
        transform: CSS.Transform.toString(transform),
        transition,
        opacity: isDragging ? 0.65 : 1,
        zIndex: isDragging ? 20 : undefined,
      }}
      {...attributes}
      {...listeners}
    >
      {children}
    </div>
  );
};

export interface SortableAccountGridProps<TPayload = Record<string, unknown>, TQuota = Record<string, unknown>> {
  readonly accounts: readonly PublicAccountEnvelope<TPayload, TQuota>[];
  readonly dragEnabled?: boolean;
  readonly compact?: boolean;
  readonly onReorder?: (orderedIds: string[]) => void;
  readonly renderCard: (acc: PublicAccountEnvelope<TPayload, TQuota>) => React.ReactNode;
}

export function SortableAccountGrid<TPayload = Record<string, unknown>, TQuota = Record<string, unknown>>({
  accounts,
  dragEnabled = true,
  compact = false,
  onReorder,
  renderCard,
}: SortableAccountGridProps<TPayload, TQuota>) {
  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 6 } }));
  const ids = accounts.map((a) => a.id);

  const handleDragEnd = (ev: DragEndEvent) => {
    const { active, over } = ev;
    if (!over || active.id === over.id || !onReorder) return;
    const oldIdx = ids.indexOf(String(active.id));
    const newIdx = ids.indexOf(String(over.id));
    if (oldIdx < 0 || newIdx < 0) return;
    onReorder(arrayMove(ids, oldIdx, newIdx));
  };

  const gridClass = compact
    ? "grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4"
    : "grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3";

  if (!dragEnabled || !onReorder) {
    return (
      <div className={gridClass} data-testid="ai-account-grid">
        {accounts.map((acc) => (
          <React.Fragment key={acc.id}>{renderCard(acc)}</React.Fragment>
        ))}
      </div>
    );
  }

  return (
    <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={handleDragEnd}>
      <SortableContext items={ids} strategy={rectSortingStrategy}>
        <div className={gridClass} data-testid="ai-account-grid">
          {accounts.map((acc) => (
            <SortableItem key={acc.id} id={acc.id}>
              {renderCard(acc)}
            </SortableItem>
          ))}
        </div>
      </SortableContext>
    </DndContext>
  );
}

export const CompactAccountTable: React.FC<{
  readonly accounts: readonly PublicAccountEnvelope[];
  readonly activeAccountId?: string;
  readonly privacyMode: boolean;
  readonly busyIds: Readonly<Record<string, boolean>>;
  readonly onSwitch: (id: string) => void;
  readonly onRefresh: (id: string) => void;
  readonly onOpenDetail: (id: string) => void;
}> = ({ accounts, activeAccountId, privacyMode, busyIds, onSwitch, onRefresh, onOpenDetail }) => (
  <div
    data-testid="ai-account-table"
    className="overflow-x-auto rounded-[14px]"
    style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
  >
    <table className="w-full border-collapse text-left text-xs">
      <thead>
        <tr style={{ borderBottom: "1px solid var(--mote-border)", color: "var(--mote-text-tertiary)" }}>
          <th className="px-3.5 py-2.5 font-medium">账号</th>
          <th className="px-3 py-2.5 font-medium">套餐 / 分区</th>
          <th className="px-3 py-2.5 font-medium">主力指标</th>
          <th className="px-3 py-2.5 font-medium">健康度</th>
          <th className="px-3.5 py-2.5 text-right font-medium">操作</th>
        </tr>
      </thead>
      <tbody>
        {accounts.map((acc) => {
          const p = acc.projection;
          const isActive = acc.id === activeAccountId;
          const busy = Boolean(busyIds[acc.id]);
          return (
            <tr
              key={acc.id}
              onClick={() => onOpenDetail(acc.id)}
              className="cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
              style={{ borderBottom: "1px solid var(--mote-border)" }}
            >
              <td className="px-3.5 py-2.5">
                <div className="flex items-center gap-1.5">
                  <span className="font-medium">{maskEmailOrIdentity(p.title, privacyMode)}</span>
                  {isActive && <MoteBadge tone="accent">当前</MoteBadge>}
                </div>
              </td>
              <td className="px-3 py-2.5">
                <div className="flex items-center gap-1">
                  <MoteBadge tone="neutral">{p.planLabel}</MoteBadge>
                  {p.partitionLabel && <MoteBadge tone="neutral">{p.partitionLabel}</MoteBadge>}
                </div>
              </td>
              <td className="px-3 py-2.5 font-mono font-semibold tabular-nums">
                {p.primaryMetric}
                {p.resetHint ? (
                  <span className="ml-1.5 text-[11px] font-normal" style={{ color: "var(--mote-text-tertiary)" }}>
                    ({p.resetHint})
                  </span>
                ) : null}
              </td>
              <td className="px-3 py-2.5">
                <MoteBadge tone={healthTone(p.health)}>{healthLabel(p.health)}</MoteBadge>
              </td>
              <td className="px-3.5 py-2.5 text-right" onClick={(e) => e.stopPropagation()}>
                <div className="inline-flex items-center gap-1">
                  <MoteButton
                    size="sm"
                    variant={isActive ? "secondary" : "primary"}
                    disabled={busy || !p.canSwitch}
                    icon={<ArrowRightLeft size={11} />}
                    onClick={() => onSwitch(acc.id)}
                  >
                    切换
                  </MoteButton>
                  <MoteButton
                    size="sm"
                    variant="ghost"
                    disabled={busy}
                    icon={<RefreshCw size={12} className={busy ? "animate-spin" : ""} />}
                    onClick={() => onRefresh(acc.id)}
                  />
                </div>
              </td>
            </tr>
          );
        })}
      </tbody>
    </table>
  </div>
);
