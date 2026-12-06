import React from "react";
import { DndContext, PointerSensor, closestCenter, useSensor, useSensors, type DragEndEvent } from "@dnd-kit/core";
import { SortableContext, arrayMove, rectSortingStrategy } from "@dnd-kit/sortable";
import type {
  AIPlatformId,
  AntigravityAccountRecord,
  CodexAccountRecord,
  CursorAccountRecord,
  KiroAccountRecord,
  QoderAccountRecord,
  TraeAccountRecord,
  WorkBuddyAccountRecord,
} from "@mote/aihub-core";
import type { CheckinPlatformId } from "@mote/aihub-core";
import { AntigravityAccountCard } from "./antigravity/AntigravityAccountCard";
import type { AGAccountUsageSummary, PlatformAccountUsageSummary } from "@mote/aihub-core";
import { CodexAccountCard } from "./codex/CodexAccountCard";
import { CursorAccountCard } from "./cursor/CursorAccountCard";
import { KiroAccountCard } from "./kiro/KiroAccountCard";
import { QoderAccountCard } from "./qoder/QoderAccountCard";
import { TraeAccountCard } from "./trae/TraeAccountCard";
import { WorkBuddyAccountCard } from "./workbuddy/WorkBuddyAccountCard";

export interface AccountGridSectionProps {
  readonly singlePlatform: AIPlatformId | null;
  readonly canDragSort: boolean;
  readonly codexAccounts: readonly CodexAccountRecord[];
  readonly antigravityAccounts: readonly AntigravityAccountRecord[];
  readonly workBuddyAccounts: readonly WorkBuddyAccountRecord[];
  readonly traeAccounts?: readonly TraeAccountRecord[];
  readonly qoderAccounts?: readonly QoderAccountRecord[];
  readonly kiroAccounts?: readonly KiroAccountRecord[];
  readonly cursorAccounts?: readonly CursorAccountRecord[];
  readonly activeIds: Readonly<Record<string, string>>;
  readonly groupNameById: ReadonlyMap<string, string>;
  readonly selectedKeys: ReadonlySet<string>;
  readonly busyRefreshKey: string | null;
  readonly busySwitchKey: string | null;
  readonly busyCheckinId: string | null;
  readonly privacyMode: boolean;
  readonly restartOnSwitch?: boolean;
  readonly nowMs: number;
  readonly agyCliInstalling?: boolean;
  readonly agyCliReady?: boolean;
  readonly agUsageSummaries?: Readonly<Record<string, AGAccountUsageSummary>>;
  readonly agUsageCurrency?: string;
  readonly agUsageFxRate?: number;
  readonly onOpenAGUsage?: (accountEmail: string) => void;
  readonly usageByPlatform?: Readonly<
    Partial<Record<AIPlatformId, Readonly<Record<string, PlatformAccountUsageSummary>>>>
  >;
  readonly usageCurrency?: string;
  readonly usageFxRate?: number;
  readonly onOpenPlatformUsage?: (platform: AIPlatformId, accountKey: string) => void;
  readonly onReorder: (platform: AIPlatformId, orderedIds: string[]) => void;
  readonly onToggleSelect: (platform: AIPlatformId, id: string) => void;
  readonly onCopyIdentity: (identity: string) => void;
  readonly onOpenDetail: (platform: AIPlatformId, id: string) => void;
  readonly onOpenModels: (platform: AIPlatformId, id: string) => void;
  readonly onSwitch: (platform: AIPlatformId, id: string) => void;
  readonly onOpenLaunchOptions?: (platform: AIPlatformId, id: string, label: string) => void;
  readonly onRefresh: (platform: AIPlatformId, id: string) => void;
  readonly onReauth: (platform: AIPlatformId, id: string) => void;
  readonly onInstallAgyCli?: () => void;
  readonly onCheckin: (id: string) => void;
  readonly onCheckinPlatform?: (platform: CheckinPlatformId, id: string) => void;
  readonly onOpenValidation: (url: string) => void;
  readonly onCopyValidation?: (url: string) => void;
  readonly onExport?: (platform: AIPlatformId, id: string, label: string) => void;
  readonly onEditCodex: (acc: CodexAccountRecord) => void;
  readonly onEditAG: (acc: AntigravityAccountRecord) => void;
  readonly onEditWB: (acc: WorkBuddyAccountRecord) => void;
  readonly onEditAccount?: (platform: AIPlatformId, id: string) => void;
  readonly onDelete: (platform: AIPlatformId, id: string, label: string) => void;
}

export const AccountGridSection: React.FC<AccountGridSectionProps> = ({
  singlePlatform,
  canDragSort,
  codexAccounts,
  antigravityAccounts,
  workBuddyAccounts,
  traeAccounts = [],
  qoderAccounts = [],
  kiroAccounts = [],
  cursorAccounts = [],
  activeIds,
  groupNameById,
  selectedKeys,
  busyRefreshKey,
  busySwitchKey,
  busyCheckinId,
  privacyMode,
  restartOnSwitch = true,
  nowMs,
  agyCliInstalling = false,
  agyCliReady = false,
  agUsageSummaries,
  agUsageCurrency = "USD",
  agUsageFxRate = 1,
  onOpenAGUsage,
  usageByPlatform,
  usageCurrency,
  usageFxRate,
  onOpenPlatformUsage,
  onReorder,
  onToggleSelect,
  onCopyIdentity,
  onOpenDetail,
  onOpenModels,
  onSwitch,
  onOpenLaunchOptions,
  onRefresh,
  onReauth,
  onInstallAgyCli,
  onCheckin,
  onCheckinPlatform,
  onOpenValidation,
  onCopyValidation,
  onExport,
  onEditCodex,
  onEditAG,
  onEditWB,
  onEditAccount,
  onDelete,
}) => {
  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 6 } }));
  const isCheckingIn = (p: CheckinPlatformId, id: string) =>
    busyCheckinId === `${p}:${id}` || (p === "workbuddy" && busyCheckinId === id);
  const triggerCheckin = (p: CheckinPlatformId, id: string) => {
    if (onCheckinPlatform) onCheckinPlatform(p, id);
    else if (p === "workbuddy") onCheckin(id);
  };

  const effectiveCurrency = usageCurrency ?? agUsageCurrency;
  const effectiveFxRate = usageFxRate ?? agUsageFxRate;
  const resolveSummary = (
    platform: AIPlatformId,
    accountId: string,
  ): PlatformAccountUsageSummary | undefined => {
    const fromUnified = usageByPlatform?.[platform]?.[accountId];
    if (fromUnified) return fromUnified;
    if (platform === "antigravity") return agUsageSummaries?.[accountId];
    return undefined;
  };
  const openUsageHandler = (platform: AIPlatformId, accountId: string, fallbackKey: string) => {
    const sum = resolveSummary(platform, accountId);
    const key = sum?.accountKey || fallbackKey;
    if (onOpenPlatformUsage) return () => onOpenPlatformUsage(platform, key);
    if (platform === "antigravity" && onOpenAGUsage) return () => onOpenAGUsage(key);
    return undefined;
  };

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
          usageSummary={resolveSummary("codex", acc.id)}
          usageCurrency={effectiveCurrency}
          usageFxRate={effectiveFxRate}
          onOpenUsage={openUsageHandler("codex", acc.id, acc.email || acc.displayName || acc.id)}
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
          onExport={onExport ? () => onExport("codex", acc.id, acc.displayName || acc.email || acc.id) : undefined}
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
          agyCliInstalling={agyCliInstalling}
          agyCliReady={agyCliReady}
          usageSummary={resolveSummary("antigravity", acc.id)}
          usageCurrency={effectiveCurrency}
          usageFxRate={effectiveFxRate}
          onOpenUsage={openUsageHandler("antigravity", acc.id, acc.email || "")}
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
          onInstallAgyCli={onInstallAgyCli}
          onOpenValidation={onOpenValidation}
          onCopyValidation={onCopyValidation}
          onExport={onExport ? () => onExport("antigravity", acc.id, acc.email || acc.displayName || acc.id) : undefined}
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
          isCheckingIn={isCheckingIn("workbuddy", acc.id)}
          privacyMode={privacyMode}
          restartOnSwitch={restartOnSwitch}
          sortable={sortable}
          nowMs={nowMs}
          usageSummary={resolveSummary("workbuddy", acc.id)}
          usageCurrency={effectiveCurrency}
          usageFxRate={effectiveFxRate}
          onOpenUsage={openUsageHandler("workbuddy", acc.id, acc.email || acc.uid || acc.nickname || acc.id)}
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
          onCheckin={() => triggerCheckin("workbuddy", acc.id)}
          onReauth={() => onReauth("workbuddy", acc.id)}
          onExport={onExport ? () => onExport("workbuddy", acc.id, acc.nickname || acc.email || acc.uid || acc.id) : undefined}
          onEdit={() => onEditWB(acc)}
          onDelete={() => onDelete("workbuddy", acc.id, acc.nickname || acc.email || acc.uid || acc.id)}
        />
      ))}
      {traeAccounts.map((acc) => {
        const label = acc.nickname || acc.email || acc.userId || acc.id;
        return (
          <TraeAccountCard
            key={acc.id}
            account={acc}
            groupName={acc.groupId ? groupNameById.get(acc.groupId) : undefined}
            isActive={activeIds.trae === acc.id}
            selected={selectedKeys.has(`trae:${acc.id}`)}
            isRefreshing={busyRefreshKey === `trae:${acc.id}`}
            isSwitching={busySwitchKey === `trae:${acc.id}`}
            isCheckingIn={isCheckingIn("trae", acc.id)}
            privacyMode={privacyMode}
            restartOnSwitch={restartOnSwitch}
            sortable={sortable}
            nowMs={nowMs}
            usageSummary={resolveSummary("trae", acc.id)}
            usageCurrency={effectiveCurrency}
            usageFxRate={effectiveFxRate}
            onOpenUsage={openUsageHandler("trae", acc.id, acc.email || acc.userId || acc.id)}
            onToggleSelect={() => onToggleSelect("trae", acc.id)}
            onCopyIdentity={() => onCopyIdentity(acc.email || acc.userId || label)}
            onOpenDetail={() => onOpenDetail("trae", acc.id)}
            onSwitch={() => onSwitch("trae", acc.id)}
            onOpenLaunchOptions={onOpenLaunchOptions ? () => onOpenLaunchOptions("trae", acc.id, label) : undefined}
            onRefresh={() => onRefresh("trae", acc.id)}
            onCheckin={() => triggerCheckin("trae", acc.id)}
            onReauth={() => onReauth("trae", acc.id)}
            onExport={onExport ? () => onExport("trae", acc.id, label) : undefined}
            onEdit={() => onEditAccount?.("trae", acc.id)}
            onDelete={() => onDelete("trae", acc.id, label)}
          />
        );
      })}
      {qoderAccounts.map((acc) => {
        const label = acc.displayName || acc.email || acc.userId || acc.id;
        return (
          <QoderAccountCard
            key={acc.id}
            account={acc}
            groupName={acc.groupId ? groupNameById.get(acc.groupId) : undefined}
            isActive={activeIds.qoder === acc.id}
            selected={selectedKeys.has(`qoder:${acc.id}`)}
            isRefreshing={busyRefreshKey === `qoder:${acc.id}`}
            isSwitching={busySwitchKey === `qoder:${acc.id}`}
            isCheckingIn={isCheckingIn("qoder", acc.id)}
            privacyMode={privacyMode}
            restartOnSwitch={restartOnSwitch}
            sortable={sortable}
            nowMs={nowMs}
            usageSummary={resolveSummary("qoder", acc.id)}
            usageCurrency={effectiveCurrency}
            usageFxRate={effectiveFxRate}
            onOpenUsage={openUsageHandler("qoder", acc.id, acc.email || acc.displayName || acc.userId || acc.id)}
            onToggleSelect={() => onToggleSelect("qoder", acc.id)}
            onCopyIdentity={() => onCopyIdentity(acc.email || acc.userId || label)}
            onOpenDetail={() => onOpenDetail("qoder", acc.id)}
            onSwitch={() => onSwitch("qoder", acc.id)}
            onOpenLaunchOptions={onOpenLaunchOptions ? () => onOpenLaunchOptions("qoder", acc.id, label) : undefined}
            onRefresh={() => onRefresh("qoder", acc.id)}
            onCheckin={() => triggerCheckin("qoder", acc.id)}
            onReauth={() => onReauth("qoder", acc.id)}
            onExport={onExport ? () => onExport("qoder", acc.id, label) : undefined}
            onEdit={() => onEditAccount?.("qoder", acc.id)}
            onDelete={() => onDelete("qoder", acc.id, label)}
          />
        );
      })}
      {kiroAccounts.map((acc) => {
        const label = acc.email || acc.userId || acc.id;
        return (
          <KiroAccountCard
            key={acc.id}
            account={acc}
            groupName={acc.groupId ? groupNameById.get(acc.groupId) : undefined}
            isActive={activeIds.kiro === acc.id}
            selected={selectedKeys.has(`kiro:${acc.id}`)}
            isRefreshing={busyRefreshKey === `kiro:${acc.id}`}
            isSwitching={busySwitchKey === `kiro:${acc.id}`}
            privacyMode={privacyMode}
            restartOnSwitch={restartOnSwitch}
            sortable={sortable}
            nowMs={nowMs}
            usageSummary={resolveSummary("kiro", acc.id)}
            usageCurrency={effectiveCurrency}
            usageFxRate={effectiveFxRate}
            onOpenUsage={openUsageHandler("kiro", acc.id, acc.email || acc.userId || acc.id)}
            onToggleSelect={() => onToggleSelect("kiro", acc.id)}
            onCopyIdentity={() => onCopyIdentity(label)}
            onOpenDetail={() => onOpenDetail("kiro", acc.id)}
            onSwitch={() => onSwitch("kiro", acc.id)}
            onOpenLaunchOptions={onOpenLaunchOptions ? () => onOpenLaunchOptions("kiro", acc.id, label) : undefined}
            onRefresh={() => onRefresh("kiro", acc.id)}
            onReauth={() => onReauth("kiro", acc.id)}
            onExport={onExport ? () => onExport("kiro", acc.id, label) : undefined}
            onEdit={() => onEditAccount?.("kiro", acc.id)}
            onDelete={() => onDelete("kiro", acc.id, label)}
          />
        );
      })}
      {cursorAccounts.map((acc) => {
        const label = acc.email || acc.name || acc.authId || acc.id;
        return (
          <CursorAccountCard
            key={acc.id}
            account={acc}
            groupName={acc.groupId ? groupNameById.get(acc.groupId) : undefined}
            isActive={activeIds.cursor === acc.id}
            selected={selectedKeys.has(`cursor:${acc.id}`)}
            isRefreshing={busyRefreshKey === `cursor:${acc.id}`}
            isSwitching={busySwitchKey === `cursor:${acc.id}`}
            privacyMode={privacyMode}
            restartOnSwitch={restartOnSwitch}
            sortable={sortable}
            nowMs={nowMs}
            usageSummary={resolveSummary("cursor", acc.id)}
            usageCurrency={effectiveCurrency}
            usageFxRate={effectiveFxRate}
            onOpenUsage={openUsageHandler("cursor", acc.id, acc.email || acc.name || acc.authId || acc.id)}
            onToggleSelect={() => onToggleSelect("cursor", acc.id)}
            onCopyIdentity={() => onCopyIdentity(label)}
            onOpenDetail={() => onOpenDetail("cursor", acc.id)}
            onSwitch={() => onSwitch("cursor", acc.id)}
            onOpenLaunchOptions={onOpenLaunchOptions ? () => onOpenLaunchOptions("cursor", acc.id, label) : undefined}
            onRefresh={() => onRefresh("cursor", acc.id)}
            onReauth={() => onReauth("cursor", acc.id)}
            onExport={onExport ? () => onExport("cursor", acc.id, label) : undefined}
            onEdit={() => onEditAccount?.("cursor", acc.id)}
            onDelete={() => onDelete("cursor", acc.id, label)}
          />
        );
      })}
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
        : singlePlatform === "workbuddy"
          ? workBuddyAccounts.map((a) => a.id)
          : singlePlatform === "trae"
            ? traeAccounts.map((a) => a.id)
            : singlePlatform === "qoder"
              ? qoderAccounts.map((a) => a.id)
              : singlePlatform === "kiro"
                ? kiroAccounts.map((a) => a.id)
                : cursorAccounts.map((a) => a.id);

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
