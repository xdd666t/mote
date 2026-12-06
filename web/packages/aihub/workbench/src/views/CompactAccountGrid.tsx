import React from "react";
import {
  DndContext,
  PointerSensor,
  closestCenter,
  useSensor,
  useSensors,
  type DragEndEvent,
} from "@dnd-kit/core";
import { SortableContext, arrayMove, rectSortingStrategy, useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import {
  AlertTriangle,
  Check,
  ChevronDown,
  Copy,
  Download,
  Loader2,
  Play,
  RefreshCw,
} from "lucide-react";
import {
  PlatformLogoIcon,
  PlatformMetaMap,
  planBadgeTone,
  quotaTone,
  type AIPlatformId,
  type CheckinPlatformId,
} from "@mote/aihub-core";
import { MoteBadge, MoteIconButton, MoteProgressBar } from "@mote/core-design-system";
import { AccountOverflowMenu } from "../cards/AccountCardFooter";

export interface CompactQuotaChip {
  readonly label: string;
  readonly pct: number;
  readonly hint?: string;
  readonly tooltip?: string;
}

export interface CompactAccountItem {
  readonly platform: AIPlatformId;
  readonly id: string;
  readonly title: string;
  readonly rawIdentity: string;
  readonly planLabel: string;
  readonly isActive: boolean;
  readonly chips: readonly CompactQuotaChip[];
  readonly creditsText?: string;
  readonly warning?: string;
  readonly alertAction?: React.ReactNode;
  readonly canRefresh: boolean;
  readonly canCheckin?: boolean;
  readonly checkedInToday?: boolean;
}

export interface CompactAccountGridProps {
  readonly items: readonly CompactAccountItem[];
  readonly singlePlatform: AIPlatformId | null;
  readonly canDragSort?: boolean;
  readonly selectedKeys: ReadonlySet<string>;
  readonly busyRefreshKey: string | null;
  readonly busySwitchKey: string | null;
  readonly busyCheckinId: string | null;
  readonly restartOnSwitch?: boolean;
  readonly onReorder?: (platform: AIPlatformId, orderedIds: string[]) => void;
  readonly onToggleSelect: (platform: AIPlatformId, id: string) => void;
  readonly onCopyIdentity: (identity: string) => void;
  readonly onOpenDetail: (platform: AIPlatformId, id: string) => void;
  readonly onSwitch: (platform: AIPlatformId, id: string) => void;
  readonly onOpenLaunchOptions: (platform: AIPlatformId, id: string, label: string) => void;
  readonly onRefresh: (platform: AIPlatformId, id: string) => void;
  readonly onCheckin: (id: string) => void;
  readonly onCheckinPlatform?: (platform: CheckinPlatformId, id: string) => void;
  readonly onExport?: (platform: AIPlatformId, id: string, label: string) => void;
}

export const CompactAccountGrid: React.FC<CompactAccountGridProps> = ({
  items,
  singlePlatform,
  canDragSort = false,
  selectedKeys,
  busyRefreshKey,
  busySwitchKey,
  busyCheckinId,
  restartOnSwitch = true,
  onReorder,
  onToggleSelect,
  onCopyIdentity,
  onOpenDetail,
  onSwitch,
  onOpenLaunchOptions,
  onRefresh,
  onCheckin,
  onCheckinPlatform,
  onExport,
}) => {
  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 6 } }));
  const sortableEnabled = Boolean(canDragSort && singlePlatform && onReorder && items.length > 1);

  const gridBody = (
    <div
      data-testid="aihub-compact-grid"
      className="grid gap-2.5"
      style={{ gridTemplateColumns: "repeat(auto-fill, minmax(238px, 1fr))" }}
    >
      {items.map((item) => {
        const meta = PlatformMetaMap[item.platform];
        const key = `${item.platform}:${item.id}`;
        const checked = selectedKeys.has(key);
        const switching = busySwitchKey === key;
        const refreshing = busyRefreshKey === key;
        const checkingIn =
          busyCheckinId === `${item.platform}:${item.id}` ||
          (item.platform === "workbuddy" && busyCheckinId === item.id);

        return (
          <SortableCompactCard
            key={key}
            id={item.id}
            sortable={sortableEnabled}
            testId={`compact-card-${item.platform}-${item.id}`}
            isActive={item.isActive}
            checked={checked}
          >
            <div className="flex items-center justify-between gap-1.5">
              <div className="flex min-w-0 items-center gap-1.5" onPointerDown={(e) => e.stopPropagation()}>
                <input
                  type="checkbox"
                  checked={checked}
                  aria-label={`选择 ${item.title}`}
                  onChange={() => onToggleSelect(item.platform, item.id)}
                  className="h-3.5 w-3.5 shrink-0 cursor-pointer accent-[var(--mote-accent)]"
                />
                <span
                  className="flex h-5 w-5 shrink-0 items-center justify-center rounded-[6px]"
                  style={{ backgroundColor: meta.softBg, color: meta.accent }}
                >
                  <PlatformLogoIcon platform={item.platform} size={11} />
                </span>
                <span className="truncate text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                  {item.title}
                </span>
                <button
                  type="button"
                  title="复制账号"
                  aria-label="复制账号"
                  onClick={() => onCopyIdentity(item.rawIdentity)}
                  className="shrink-0 rounded p-0.5 opacity-55 cursor-pointer hover:opacity-100"
                  style={{ color: "var(--mote-text-tertiary)" }}
                >
                  <Copy size={10} />
                </button>
              </div>
              <div className="flex shrink-0 items-center gap-1">
                {item.isActive && (
                  <span
                    className="h-2 w-2 rounded-full"
                    title="当前生效账号"
                    style={{ backgroundColor: "var(--mote-success)" }}
                  />
                )}
                <MoteBadge tone={planBadgeTone(item.planLabel)}>{item.planLabel}</MoteBadge>
              </div>
            </div>

            {item.chips.length > 0 ? (
              <div className="grid grid-cols-2 gap-1.5">
                {item.chips.map((c) => {
                  const tone = quotaTone(c.pct);
                  return (
                    <div
                      key={c.label}
                      title={
                        c.tooltip
                          ? `${c.label}: ${c.pct}% · ${c.tooltip}`
                          : c.hint
                            ? `${c.label}: ${c.pct}% (${c.hint})`
                            : `${c.label}: ${c.pct}%`
                      }
                      className="flex flex-col gap-1 rounded-[7px] px-2 py-1"
                      style={{ backgroundColor: "var(--mote-surface-subtle)" }}
                    >
                      <div className="flex items-center justify-between gap-1 text-[10px]">
                        <span className="truncate" style={{ color: "var(--mote-text-secondary)" }}>
                          {c.label}
                        </span>
                        <span
                          className="font-mono font-bold tabular-nums"
                          style={{
                            color:
                              tone === "danger"
                                ? "var(--mote-danger)"
                                : tone === "warning"
                                  ? "var(--mote-warning)"
                                  : "var(--mote-text-primary)",
                          }}
                        >
                          {c.pct}%
                        </span>
                      </div>
                      <MoteProgressBar percent={c.pct} tone={tone} height={3} />
                    </div>
                  );
                })}
              </div>
            ) : (
              <div
                className="truncate rounded-[7px] px-2 py-1.5 font-mono text-[11px] tabular-nums"
                style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}
              >
                {item.creditsText || "待拉取真实配额"}
              </div>
            )}

            {item.warning && (
              <div
                className="flex items-center justify-between gap-1.5 text-[10px]"
                style={{ color: "var(--mote-danger)" }}
                title={item.warning}
              >
                <span className="flex min-w-0 items-center gap-1 truncate">
                  <AlertTriangle size={10} className="shrink-0" />
                  <span className="truncate">{item.warning}</span>
                </span>
                {item.alertAction}
              </div>
            )}

            <div
              className="flex items-center justify-between gap-1 pt-1"
              style={{ borderTop: "1px solid var(--mote-border)" }}
              onPointerDown={(e) => e.stopPropagation()}
            >
              <div className="inline-flex items-center">
                <button
                  type="button"
                  title={
                    item.isActive
                      ? restartOnSwitch
                        ? "当前已是此账号，点击可再次切号并重启客户端"
                        : "当前已是此账号，点击可重新写入凭据"
                      : restartOnSwitch
                        ? "切到此账号并重启客户端"
                        : "切到此账号"
                  }
                  disabled={switching}
                  onClick={() => onSwitch(item.platform, item.id)}
                  className={`mote-focus-ring inline-flex h-6 items-center gap-1 rounded-l-[7px] px-2 text-[11px] font-medium transition-colors ${
                    switching ? "opacity-45 cursor-not-allowed" : "cursor-pointer hover:opacity-90"
                  }`}
                  style={{
                    backgroundColor: item.isActive ? "var(--mote-accent-soft)" : "var(--mote-accent)",
                    color: item.isActive ? "var(--mote-accent)" : "var(--mote-on-accent, #fff)",
                  }}
                >
                  {switching ? <Loader2 size={10} className="animate-spin" /> : item.isActive ? <Check size={10} /> : <Play size={10} />}
                  切号
                </button>
                <button
                  type="button"
                  title="切换目标与启动选项"
                  aria-label="切换目标与启动选项"
                  disabled={switching}
                  onClick={() => onOpenLaunchOptions(item.platform, item.id, item.title)}
                  className="mote-focus-ring inline-flex h-6 w-5 items-center justify-center rounded-r-[7px] cursor-pointer transition-opacity hover:opacity-90 disabled:opacity-50"
                  style={{
                    backgroundColor: item.isActive ? "var(--mote-accent-soft)" : "var(--mote-accent)",
                    color: item.isActive ? "var(--mote-accent)" : "var(--mote-on-accent, #fff)",
                    borderLeft: item.isActive
                      ? "1px solid var(--mote-accent-ring)"
                      : "1px solid rgba(255,255,255,0.22)",
                  }}
                >
                  <ChevronDown size={11} />
                </button>
              </div>

              <div className="flex shrink-0 items-center gap-0.5">
                {onExport && (
                  <MoteIconButton
                    size="sm"
                    title="导出账号（cockpit-tools / Mote 格式）"
                    aria-label="导出账号"
                    onClick={() => onExport(item.platform, item.id, item.rawIdentity)}
                  >
                    <Download size={12} />
                  </MoteIconButton>
                )}
                {item.canRefresh && (
                  <MoteIconButton
                    size="sm"
                    title="刷新配额"
                    aria-label="刷新配额"
                    disabled={refreshing}
                    onClick={() => onRefresh(item.platform, item.id)}
                  >
                    <RefreshCw size={12} className={refreshing ? "animate-spin" : ""} />
                  </MoteIconButton>
                )}
                <AccountOverflowMenu
                  moreButtonTestId={`compact-more-${item.platform}-${item.id}`}
                  checkin={
                    item.canCheckin
                      ? {
                          checkedInToday: Boolean(item.checkedInToday),
                          busy: checkingIn,
                          onClick: () => {
                            if (
                              onCheckinPlatform &&
                              (item.platform === "workbuddy" ||
                                item.platform === "trae" ||
                                item.platform === "qoder")
                            ) {
                              onCheckinPlatform(item.platform, item.id);
                            } else if (item.platform === "workbuddy") {
                              onCheckin(item.id);
                            }
                          },
                        }
                      : undefined
                  }
                  onOpenDetail={() => onOpenDetail(item.platform, item.id)}
                />
              </div>
            </div>
          </SortableCompactCard>
        );
      })}
    </div>
  );

  if (!sortableEnabled || !singlePlatform || !onReorder) {
    return gridBody;
  }

  const ids = items.map((i) => i.id);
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
        {gridBody}
      </SortableContext>
    </DndContext>
  );
};

const SortableCompactCard: React.FC<{
  readonly id: string;
  readonly sortable: boolean;
  readonly testId: string;
  readonly isActive: boolean;
  readonly checked: boolean;
  readonly children: React.ReactNode;
}> = ({ id, sortable, testId, isActive, checked, children }) => {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id,
    disabled: !sortable,
  });
  return (
    <div
      ref={setNodeRef}
      data-testid={testId}
      className={`flex flex-col justify-between gap-2 rounded-[11px] p-2.5 transition-colors ${
        sortable ? "cursor-grab active:cursor-grabbing" : ""
      }`}
      style={{
        transform: CSS.Transform.toString(transform),
        transition,
        opacity: isDragging ? 0.65 : 1,
        zIndex: isDragging ? 30 : undefined,
        backgroundColor: "var(--mote-surface)",
        border: isActive
          ? "1.5px solid var(--mote-accent)"
          : checked
            ? "1.5px solid var(--mote-accent-ring, var(--mote-accent))"
            : "1px solid var(--mote-border)",
        boxShadow: isDragging
          ? "var(--mote-shadow-float)"
          : isActive
            ? "0 0 0 2px var(--mote-accent-soft)"
            : "var(--mote-shadow-card)",
      }}
      {...(sortable ? attributes : {})}
      {...(sortable ? listeners : {})}
    >
      {children}
    </div>
  );
};
