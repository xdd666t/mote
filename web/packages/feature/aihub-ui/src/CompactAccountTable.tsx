import React from "react";
import { DndContext, PointerSensor, closestCenter, useSensor, useSensors, type DragEndEvent } from "@dnd-kit/core";
import { SortableContext, arrayMove, useSortable, verticalListSortingStrategy } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { CalendarCheck2, Check, ChevronDown, Copy, Edit3, GripVertical, Info, Loader2, Play, RefreshCw, Trash2 } from "lucide-react";
import type {
  AIPlatformId,
  AntigravityAccountRecord,
  CodexAccountRecord,
  WorkBuddyAccountRecord,
} from "./types";
import { MoteBadge, MoteButton, MoteIconButton, MoteProgressBar } from "@mote/core-design-system";
import {
  PlatformLogoIcon,
  PlatformMetaMap,
  formatCredits,
  maskIdentity,
  planBadgeTone,
  quotaTone,
} from "./platformMeta";
import { getEffectiveAntigravityQuota, getEffectiveCodexQuota } from "./quotaEffective";

export interface UnifiedTableRow {
  readonly platform: AIPlatformId;
  readonly id: string;
  readonly title: string;
  readonly rawIdentity: string;
  readonly groupName?: string;
  readonly tags?: readonly string[];
  readonly planLabel: string;
  readonly quotaSummary: string;
  readonly quotaPercent?: number;
  readonly resetHint?: string;
  readonly statusWarn?: string;
  readonly isActive: boolean;
  readonly canRefresh: boolean;
  readonly canCheckin?: boolean;
  readonly checkedInToday?: boolean;
}

export function buildUnifiedTableRows(
  codex: readonly CodexAccountRecord[],
  ag: readonly AntigravityAccountRecord[],
  wb: readonly WorkBuddyAccountRecord[],
  activeIds: Readonly<Record<string, string>>,
  privacyMode: boolean,
  groupNameById?: ReadonlyMap<string, string>,
  nowMs = 0,
): UnifiedTableRow[] {
  const rows: UnifiedTableRow[] = [];
  for (const a of codex) {
    const q = a.quota;
    const eff = getEffectiveCodexQuota(q, nowMs);
    const summary =
      a.authMode === "apikey"
        ? `API Key ${a.apiKeyMasked || ""}`
        : eff
          ? `5h ${eff.hourly?.percentage ?? q?.hourlyPercentage ?? 0}% · 7d ${eff.weekly?.percentage ?? q?.weeklyPercentage ?? 0}%`
          : "待刷新";
    rows.push({
      platform: "codex",
      id: a.id,
      title: maskIdentity(a.displayName || a.email, privacyMode),
      rawIdentity: a.email || a.displayName || a.id,
      groupName: a.groupId ? groupNameById?.get(a.groupId) : undefined,
      tags: a.tags,
      planLabel: (a.planType || (a.authMode === "apikey" ? "API KEY" : "CHATGPT")).toUpperCase(),
      quotaSummary: summary,
      quotaPercent: a.authMode === "apikey" ? undefined : eff && eff.minPercentage >= 0 ? eff.minPercentage : undefined,
      resetHint: eff?.hourly?.resetLabel || eff?.weekly?.resetLabel,
      statusWarn: a.disabled ? a.disabledReason || "已失效" : a.requiresReauth ? a.reauthReason || "需重新授权" : a.quotaError,
      isActive: activeIds.codex === a.id,
      canRefresh: a.authMode !== "apikey",
    });
  }
  for (const a of ag) {
    const q = a.quota;
    const eff = getEffectiveAntigravityQuota(q?.buckets, nowMs);
    const summary =
      eff.buckets.length > 0
        ? eff.buckets
            .slice(0, 2)
            .map(({ bucket, effective }) => `${bucket.label} ${effective.percentage}%`)
            .join(" · ")
        : a.pendingOAuth
          ? "待 OAuth 授权"
          : q?.isForbidden
            ? "需账号验证"
            : "待刷新";
    rows.push({
      platform: "antigravity",
      id: a.id,
      title: maskIdentity(a.email || a.displayName, privacyMode),
      rawIdentity: a.email || a.displayName || a.id,
      groupName: a.groupId ? groupNameById?.get(a.groupId) : undefined,
      tags: a.tags,
      planLabel: (q?.subscriptionTier || "FREE").toUpperCase(),
      quotaSummary: summary,
      quotaPercent: eff.minPercentage >= 0 ? eff.minPercentage : undefined,
      resetHint: eff.buckets[0]?.effective.resetLabel,
      statusWarn: a.disabled ? a.disabledReason || "已失效" : a.requiresReauth || q?.isForbidden ? a.quotaError || "需验证" : a.quotaError,
      isActive: activeIds.antigravity === a.id,
      canRefresh: !a.pendingOAuth,
    });
  }
  for (const a of wb) {
    const q = a.quota;
    const baseText = q?.unlimited ? "无限制" : q?.hasTotalLeft ? `剩余 ${formatCredits(q.totalLeft)} 积分` : "待刷新";
    const expText = q && q.expiring24h > 0 ? ` · 24h到期 ${formatCredits(q.expiring24h)}` : "";
    rows.push({
      platform: "workbuddy",
      id: a.id,
      title: maskIdentity(a.nickname || a.email || a.uid, privacyMode),
      rawIdentity: a.email || a.uid || a.nickname || a.id,
      groupName: a.groupId ? groupNameById?.get(a.groupId) : undefined,
      tags: a.tags,
      planLabel: q?.planLabel || "待刷新",
      quotaSummary: baseText + expText,
      statusWarn: a.requiresReauth ? a.reauthReason || "需重登" : a.quotaError,
      isActive: activeIds.workbuddy === a.id,
      canRefresh: true,
      canCheckin: true,
      checkedInToday: a.checkin?.checkedInToday,
    });
  }
  return rows;
}

export const CompactAccountTable: React.FC<{
  readonly singlePlatform?: AIPlatformId | null;
  readonly canDragSort?: boolean;
  readonly rows: readonly UnifiedTableRow[];
  readonly selectedKeys: ReadonlySet<string>;
  readonly busyRefreshKey: string | null;
  readonly busySwitchKey: string | null;
  readonly busyCheckinId: string | null;
  readonly onReorder?: (platform: AIPlatformId, orderedIds: string[]) => void;
  readonly onToggleSelect: (platform: AIPlatformId, id: string) => void;
  readonly onToggleSelectAll: () => void;
  readonly onCopyIdentity: (identity: string) => void;
  readonly onOpenDetail: (platform: AIPlatformId, id: string) => void;
  readonly onSwitch: (platform: AIPlatformId, id: string) => void;
  readonly onOpenLaunchOptions?: (platform: AIPlatformId, id: string, label: string) => void;
  readonly onEdit?: (platform: AIPlatformId, id: string) => void;
  readonly onRefresh: (platform: AIPlatformId, id: string) => void;
  readonly onCheckin: (id: string) => void;
  readonly onDelete: (platform: AIPlatformId, id: string, label: string) => void;
}> = ({
  singlePlatform = null,
  canDragSort = false,
  rows,
  selectedKeys,
  busyRefreshKey,
  busySwitchKey,
  busyCheckinId,
  onReorder,
  onToggleSelect,
  onToggleSelectAll,
  onCopyIdentity,
  onOpenDetail,
  onSwitch,
  onOpenLaunchOptions,
  onEdit,
  onRefresh,
  onCheckin,
  onDelete,
}) => {
  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 6 } }));
  const sortableEnabled = Boolean(canDragSort && singlePlatform && onReorder);
  const allSelected = rows.length > 0 && rows.every((r) => selectedKeys.has(`${r.platform}:${r.id}`));

  const tableBody = (
    <div
      className="overflow-x-auto rounded-[14px]"
      style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
    >
      <table className="w-full min-w-[660px] border-collapse text-left text-xs">
        <thead>
          <tr style={{ borderBottom: "1px solid var(--mote-border)", color: "var(--mote-text-tertiary)" }}>
            <th className={sortableEnabled ? "w-14 px-3 py-2.5" : "w-9 px-3 py-2.5"}>
              <input
                type="checkbox"
                checked={allSelected}
                aria-label="全选列表"
                onChange={onToggleSelectAll}
                className="h-3.5 w-3.5 cursor-pointer accent-[var(--mote-accent)]"
              />
            </th>
            <th className="px-3 py-2.5 font-medium">平台 / 账号</th>
            <th className="px-3 py-2.5 font-medium">套餐 / 分组</th>
            <th className="px-3 py-2.5 font-medium">真实配额 / 积分</th>
            <th className="px-4 py-2.5 text-right font-medium">操作</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => {
            const meta = PlatformMetaMap[row.platform];
            const key = `${row.platform}:${row.id}`;
            const switching = busySwitchKey === key;
            const refreshing = busyRefreshKey === key;
            const checkingIn = row.platform === "workbuddy" && busyCheckinId === row.id;
            const checked = selectedKeys.has(key);

            return (
              <SortableTableRow key={key} id={row.id} sortable={sortableEnabled} checked={checked}>
                <td className="px-3 py-2.5">
                  <div className="flex items-center gap-1.5">
                    {sortableEnabled && (
                      <GripVertical size={13} className="shrink-0 opacity-45" style={{ color: "var(--mote-text-tertiary)" }} />
                    )}
                    <input
                      type="checkbox"
                      checked={checked}
                      aria-label={`选择 ${row.title}`}
                      onChange={() => onToggleSelect(row.platform, row.id)}
                      className="h-3.5 w-3.5 cursor-pointer accent-[var(--mote-accent)]"
                    />
                  </div>
                </td>
                <td className="px-3 py-2.5">
                  <div className="flex items-center gap-2.5">
                    <span
                      className="flex h-7 w-7 shrink-0 items-center justify-center rounded-[8px]"
                      style={{ backgroundColor: meta.softBg, color: meta.accent }}
                    >
                      <PlatformLogoIcon platform={row.platform} size={14} />
                    </span>
                    <div className="min-w-0">
                      <div className="flex items-center gap-1.5">
                        <span className="max-w-[190px] truncate font-medium" style={{ color: "var(--mote-text-primary)" }}>
                          {row.title}
                        </span>
                        <button
                          type="button"
                          title="复制账号"
                          aria-label="复制账号"
                          onClick={() => onCopyIdentity(row.rawIdentity)}
                          className="rounded p-0.5 opacity-55 cursor-pointer hover:opacity-100"
                          style={{ color: "var(--mote-text-tertiary)" }}
                        >
                          <Copy size={11} />
                        </button>
                        {row.isActive && <MoteBadge tone="success" dot>当前</MoteBadge>}
                      </div>
                      <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                        {meta.label}
                      </div>
                    </div>
                  </div>
                </td>
                <td className="px-3 py-2.5">
                  <div className="flex flex-wrap items-center gap-1">
                    <MoteBadge tone={planBadgeTone(row.planLabel)}>{row.planLabel}</MoteBadge>
                    {row.groupName && <MoteBadge tone="neutral">{row.groupName}</MoteBadge>}
                    {(row.tags ?? []).slice(0, 2).map((t) => (
                      <span
                        key={t}
                        className="rounded px-1.5 py-0.5 text-[10px]"
                        style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}
                      >
                        #{t}
                      </span>
                    ))}
                  </div>
                </td>
                <td className="px-3 py-2.5 font-mono tabular-nums">
                  <div className="flex items-center gap-2">
                    <span style={{ color: "var(--mote-text-primary)" }}>{row.quotaSummary}</span>
                    {row.quotaPercent !== undefined && (
                      <div className="hidden w-16 sm:block">
                        <MoteProgressBar percent={row.quotaPercent} tone={quotaTone(row.quotaPercent)} height={4} />
                      </div>
                    )}
                  </div>
                  {row.resetHint && !row.statusWarn && (
                    <div className="mt-0.5 text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                      {row.resetHint}
                    </div>
                  )}
                  {row.statusWarn && (
                    <div className="mt-0.5 max-w-[240px] truncate text-[10px]" style={{ color: "var(--mote-danger)" }}>
                      {row.statusWarn}
                    </div>
                  )}
                </td>
                <td className="px-4 py-2.5">
                  <div className="flex items-center justify-end gap-1">
                    <MoteButton
                      size="sm"
                      variant={row.isActive ? "soft" : "primary"}
                      title={row.isActive ? "当前已是此账号" : "切到此账号"}
                      disabled={row.isActive || switching}
                      icon={switching ? <Loader2 size={11} className="animate-spin" /> : row.isActive ? <Check size={11} /> : <Play size={11} />}
                      onClick={row.isActive ? undefined : () => onSwitch(row.platform, row.id)}
                    >
                      切号
                    </MoteButton>
                    {onOpenLaunchOptions && (
                      <MoteIconButton
                        size="sm"
                        title="切号与启动选项"
                        aria-label="切号与启动选项"
                        disabled={switching}
                        onClick={() => onOpenLaunchOptions(row.platform, row.id, row.title)}
                      >
                        <ChevronDown size={13} />
                      </MoteIconButton>
                    )}
                    <MoteIconButton size="sm" title="查看详情" aria-label="查看详情" onClick={() => onOpenDetail(row.platform, row.id)}>
                      <Info size={13} />
                    </MoteIconButton>
                    {onEdit && (
                      <MoteIconButton size="sm" title="编辑资料" aria-label="编辑资料" onClick={() => onEdit(row.platform, row.id)}>
                        <Edit3 size={13} />
                      </MoteIconButton>
                    )}
                    {row.canCheckin && (
                      <MoteIconButton
                        size="sm"
                        title={row.checkedInToday ? "今日已签到" : "执行每日签到"}
                        aria-label="每日签到"
                        disabled={checkingIn}
                        onClick={() => onCheckin(row.id)}
                      >
                        <CalendarCheck2 size={13} />
                      </MoteIconButton>
                    )}
                    {row.canRefresh && (
                      <MoteIconButton
                        size="sm"
                        title="刷新配额"
                        aria-label="刷新配额"
                        disabled={refreshing}
                        onClick={() => onRefresh(row.platform, row.id)}
                      >
                        <RefreshCw size={13} className={refreshing ? "animate-spin" : ""} />
                      </MoteIconButton>
                    )}
                    <MoteIconButton
                      size="sm"
                      variant="danger"
                      title="移入回收站"
                      aria-label="移入回收站"
                      onClick={() => onDelete(row.platform, row.id, row.title)}
                    >
                      <Trash2 size={13} />
                    </MoteIconButton>
                  </div>
                </td>
              </SortableTableRow>
            );
          })}
        </tbody>
      </table>
    </div>
  );

  if (!sortableEnabled || !singlePlatform || !onReorder) {
    return tableBody;
  }

  const ids = rows.map((r) => r.id);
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
      <SortableContext items={ids} strategy={verticalListSortingStrategy}>
        {tableBody}
      </SortableContext>
    </DndContext>
  );
};

const SortableTableRow: React.FC<{
  readonly id: string;
  readonly sortable: boolean;
  readonly checked: boolean;
  readonly children: React.ReactNode;
}> = ({ id, sortable, checked, children }) => {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id,
    disabled: !sortable,
  });
  return (
    <tr
      ref={setNodeRef}
      className={`transition-colors hover:bg-[var(--mote-surface-subtle)] ${
        sortable ? "cursor-grab active:cursor-grabbing" : ""
      }`}
      style={{
        transform: CSS.Transform.toString(transform),
        transition,
        opacity: isDragging ? 0.65 : 1,
        position: isDragging ? "relative" : undefined,
        zIndex: isDragging ? 20 : undefined,
        borderBottom: "1px solid var(--mote-border)",
        backgroundColor: isDragging
          ? "var(--mote-surface-subtle)"
          : checked
            ? "var(--mote-accent-soft)"
            : undefined,
      }}
      {...(sortable ? attributes : {})}
      {...(sortable ? listeners : {})}
    >
      {children}
    </tr>
  );
};
