import React from "react";
import { DndContext, PointerSensor, closestCenter, useSensor, useSensors, type DragEndEvent } from "@dnd-kit/core";
import { SortableContext, arrayMove, rectSortingStrategy } from "@dnd-kit/sortable";
import type {
  AIPlatformId,
  AntigravityAccountRecord,
  CodexAccountRecord,
  WorkBuddyAccountRecord,
} from "@mote/domain";
import { AntigravityAccountCard } from "./cards/AntigravityAccountCard";
import { CodexAccountCard } from "./cards/CodexAccountCard";
import { WorkBuddyAccountCard } from "./cards/WorkBuddyAccountCard";

export interface AccountGridSectionProps {
  readonly singlePlatform: AIPlatformId | null;
  readonly canDragSort: boolean;
  readonly codexAccounts: readonly CodexAccountRecord[];
  readonly antigravityAccounts: readonly AntigravityAccountRecord[];
  readonly workBuddyAccounts: readonly WorkBuddyAccountRecord[];
  readonly activeIds: Readonly<Record<string, string>>;
  readonly groupNameById: ReadonlyMap<string, string>;
  readonly selectedKeys: ReadonlySet<string>;
  readonly busyRefreshKey: string | null;
  readonly busySwitchKey: string | null;
  readonly busyCheckinId: string | null;
  readonly privacyMode: boolean;
  readonly restartOnSwitch?: boolean;
  readonly nowMs: number;
  readonly onReorder: (platform: AIPlatformId, orderedIds: string[]) => void;
  readonly onToggleSelect: (platform: AIPlatformId, id: string) => void;
  readonly onCopyIdentity: (identity: string) => void;
  readonly onOpenDetail: (platform: AIPlatformId, id: string) => void;
  readonly onOpenModels: (platform: AIPlatformId, id: string) => void;
  readonly onSwitch: (platform: AIPlatformId, id: string) => void;
  readonly onOpenLaunchOptions?: (platform: AIPlatformId, id: string, label: string) => void;
  readonly onRefresh: (platform: AIPlatformId, id: string) => void;
  readonly onReauth: (platform: AIPlatformId, id: string) => void;
  readonly onCheckin: (id: string) => void;
  readonly onOpenValidation: (url: string) => void;
  readonly onCopyValidation?: (url: string) => void;
  readonly onEditCodex: (acc: CodexAccountRecord) => void;
  readonly onEditAG: (acc: AntigravityAccountRecord) => void;
  readonly onEditWB: (acc: WorkBuddyAccountRecord) => void;
  readonly onDelete: (platform: AIPlatformId, id: string, label: string) => void;
}

export const AccountGridSection: React.FC<AccountGridSectionProps> = ({
  singlePlatform,
  canDragSort,
  codexAccounts,
  antigravityAccounts,
  workBuddyAccounts,
  activeIds,
  groupNameById,
  selectedKeys,
  busyRefreshKey,
  busySwitchKey,
  busyCheckinId,
  privacyMode,
  restartOnSwitch = true,
  nowMs,
  onReorder,
  onToggleSelect,
  onCopyIdentity,
  onOpenDetail,
  onOpenModels,
  onSwitch,
  onOpenLaunchOptions,
  onRefresh,
  onReauth,
  onCheckin,
  onOpenValidation,
  onCopyValidation,
  onEditCodex,
  onEditAG,
  onEditWB,
  onDelete,
}) => {
  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 6 } }));

  const renderCards = (sortable: boolean) => (
    <div className="grid gap-3" style={{ gridTemplateColumns: "repeat(auto-fill, minmax(312px, 1fr))" }}>
      {codexAccounts.map((acc) => (
        <CodexAccountCard
          key={acc.id}
          account={acc}
          groupName={acc.groupId ? groupNameById.get(acc.groupId) : undefined}
          isActive={activeIds.codex === acc.id}
          selected={selectedKeys.has(`codex:${acc.id}`)}
          isRefreshing={busyRefreshKey === `codex:${acc.id}`}
          isSwitching={busySwitchKey === `codex:${acc.id}`}
          privacyMode={privacyMode}
          restartOnSwitch={restartOnSwitch}
          sortable={sortable}
          nowMs={nowMs}
          onToggleSelect={() => onToggleSelect("codex", acc.id)}
          onCopyIdentity={() => onCopyIdentity(acc.email || acc.displayName || acc.id)}
          onOpenDetail={() => onOpenDetail("codex", acc.id)}
          onSwitch={() => onSwitch("codex", acc.id)}
          onOpenLaunchOptions={
            onOpenLaunchOptions
              ? () => onOpenLaunchOptions("codex", acc.id, acc.displayName || acc.email)
              : undefined
          }
          onRefresh={() => onRefresh("codex", acc.id)}
          onReauth={() => onReauth("codex", acc.id)}
          onEdit={() => onEditCodex(acc)}
          onDelete={() => onDelete("codex", acc.id, acc.displayName || acc.email)}
        />
      ))}
      {antigravityAccounts.map((acc) => (
        <AntigravityAccountCard
          key={acc.id}
          account={acc}
          groupName={acc.groupId ? groupNameById.get(acc.groupId) : undefined}
          isActive={activeIds.antigravity === acc.id}
          selected={selectedKeys.has(`antigravity:${acc.id}`)}
          isRefreshing={busyRefreshKey === `antigravity:${acc.id}`}
          isSwitching={busySwitchKey === `antigravity:${acc.id}`}
          privacyMode={privacyMode}
          restartOnSwitch={restartOnSwitch}
          sortable={sortable}
          nowMs={nowMs}
          onToggleSelect={() => onToggleSelect("antigravity", acc.id)}
          onCopyIdentity={() => onCopyIdentity(acc.email || acc.displayName || acc.id)}
          onOpenDetail={() => onOpenDetail("antigravity", acc.id)}
          onOpenModels={() => onOpenModels("antigravity", acc.id)}
          onSwitch={() => onSwitch("antigravity", acc.id)}
          onOpenLaunchOptions={
            onOpenLaunchOptions
              ? () => onOpenLaunchOptions("antigravity", acc.id, acc.email || acc.displayName || acc.id)
              : undefined
          }
          onRefresh={() => onRefresh("antigravity", acc.id)}
          onReauth={() => onReauth("antigravity", acc.id)}
          onOpenValidation={onOpenValidation}
          onCopyValidation={onCopyValidation}
          onEdit={() => onEditAG(acc)}
          onDelete={() => onDelete("antigravity", acc.id, acc.email || acc.displayName || acc.id)}
        />
      ))}
      {workBuddyAccounts.map((acc) => (
        <WorkBuddyAccountCard
          key={acc.id}
          account={acc}
          groupName={acc.groupId ? groupNameById.get(acc.groupId) : undefined}
          isActive={activeIds.workbuddy === acc.id}
          selected={selectedKeys.has(`workbuddy:${acc.id}`)}
          isRefreshing={busyRefreshKey === `workbuddy:${acc.id}`}
          isSwitching={busySwitchKey === `workbuddy:${acc.id}`}
          isCheckingIn={busyCheckinId === acc.id}
          privacyMode={privacyMode}
          restartOnSwitch={restartOnSwitch}
          sortable={sortable}
          nowMs={nowMs}
          onToggleSelect={() => onToggleSelect("workbuddy", acc.id)}
          onCopyIdentity={() => onCopyIdentity(acc.email || acc.uid || acc.nickname || acc.id)}
          onOpenDetail={() => onOpenDetail("workbuddy", acc.id)}
          onSwitch={() => onSwitch("workbuddy", acc.id)}
          onOpenLaunchOptions={
            onOpenLaunchOptions
              ? () => onOpenLaunchOptions("workbuddy", acc.id, acc.nickname || acc.email || acc.uid || acc.id)
              : undefined
          }
          onRefresh={() => onRefresh("workbuddy", acc.id)}
          onCheckin={() => onCheckin(acc.id)}
          onReauth={() => onReauth("workbuddy", acc.id)}
          onEdit={() => onEditWB(acc)}
          onDelete={() => onDelete("workbuddy", acc.id, acc.nickname || acc.email || acc.uid || acc.id)}
        />
      ))}
    </div>
  );

  if (!canDragSort || !singlePlatform) {
    return renderCards(false);
  }

  const ids =
    singlePlatform === "codex"
      ? codexAccounts.map((a) => a.id)
      : singlePlatform === "antigravity"
        ? antigravityAccounts.map((a) => a.id)
        : workBuddyAccounts.map((a) => a.id);

  const handleDragEnd = (event: DragEndEvent) => {
    const { active, over } = event;
    if (!over || active.id === over.id) return;
    const oldIdx = ids.indexOf(String(active.id));
    const newIdx = ids.indexOf(String(over.id));
    if (oldIdx < 0 || newIdx < 0) return;
    onReorder(singlePlatform, arrayMove([...ids], oldIdx, newIdx));
  };

  return (
    <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={handleDragEnd}>
      <SortableContext items={ids} strategy={rectSortingStrategy}>
        {renderCards(true)}
      </SortableContext>
    </DndContext>
  );
};
