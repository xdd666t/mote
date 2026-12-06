import React from "react";
import {
  filterAndSortQoder,
  formatQoderChannelLabel,
  isQoderCNChannel,
  maskIdentity,
  type QoderAccountRecord,
} from "@mote/aihub-core";
import {
  PlatformWorkbenchPage,
  RegionFilterPill,
  WorkBuddyCheckinAllButton,
  countPlatformRegions,
  type CompactAccountItem,
  type PlatformRowAdapterContext,
  type UnifiedTableRow,
} from "@mote/aihub-workbench";
import { QoderAccountCard } from "./QoderAccountCard";
import "./QoderDetailBody";

function toQoderCompactItem(
  a: QoderAccountRecord,
  { wb, isActive }: PlatformRowAdapterContext,
): CompactAccountItem {
  const q = a.quota;
  const chLabel = formatQoderChannelLabel(a.channel);
  const chips = q?.hasUsage ? [{ label: chLabel, pct: q.remainingPercent }] : [];
  return {
    platform: "qoder",
    id: a.id,
    title: maskIdentity(a.displayName || a.email || a.userId, wb.privacy),
    rawIdentity: a.email || a.userId || a.displayName || a.id,
    planLabel: (q?.planTag || a.planType || chLabel).toUpperCase(),
    isActive,
    chips,
    creditsText: `${chLabel} · 待刷新`,
    warning: a.requiresReauth ? a.reauthReason || "需重登" : a.quotaError,
    canRefresh: true,
    canCheckin: isQoderCNChannel(a.channel),
    checkedInToday: a.checkin?.checkedInToday,
  };
}

function toQoderTableRow(
  a: QoderAccountRecord,
  { wb, isActive, groupName }: PlatformRowAdapterContext,
): UnifiedTableRow {
  const q = a.quota;
  const chLabel = formatQoderChannelLabel(a.channel);
  const summary = q?.hasUsage ? `${chLabel} · 剩余 ${q.remainingPercent}%` : `${chLabel} · 待刷新`;
  return {
    platform: "qoder",
    id: a.id,
    title: maskIdentity(a.displayName || a.email || a.userId, wb.privacy),
    rawIdentity: a.email || a.userId || a.displayName || a.id,
    groupName,
    tags: a.tags,
    planLabel: (q?.planTag || a.planType || chLabel).toUpperCase(),
    quotaSummary: summary,
    quotaPercent: q?.hasUsage ? q.remainingPercent : undefined,
    statusWarn: a.requiresReauth ? a.reauthReason || "需重登" : a.quotaError,
    isActive,
    canRefresh: true,
    canCheckin: isQoderCNChannel(a.channel),
    checkedInToday: a.checkin?.checkedInToday,
  };
}

export const QoderPage: React.FC = () => (
  <PlatformWorkbenchPage<QoderAccountRecord>
    platform="qoder"
    selectFilteredAccounts={(snap, criteria, regionFilter) =>
      filterAndSortQoder(snap.qoderAccounts ?? [], { ...criteria, regionFilter })
    }
    toCompactItem={toQoderCompactItem}
    toTableRow={toQoderTableRow}
    hasExtraActiveFilter={(wb) => wb.regionFilters.qoder !== "all"}
    onResetExtraFilters={(wb) => wb.store.getState().setRegionFilter("qoder", "all")}
    renderToolbarAfterFilterExtra={(wb) => {
      if (!wb.snap || wb.platformSubTab !== "accounts") return null;
      const counts = countPlatformRegions(wb.snap, "qoder");
      return (
        <RegionFilterPill
          context={{
            value: wb.regionFilters.qoder,
            cnCount: counts.cnCount,
            globalCount: counts.globalCount,
            onChange: (val) => wb.store.getState().setRegionFilter("qoder", val),
          }}
        />
      );
    }}
    renderToolbarRightExtra={(wb) => {
      if (!wb.snap) return null;
      const counts = countPlatformRegions(wb.snap, "qoder");
      if (counts.cnCount <= 0) return null;
      return (
        <WorkBuddyCheckinAllButton
          context={{
            busy: wb.batchBusy,
            label: "CN 全签",
            testId: "ai-checkin-all-qoder",
            onCheckinAll: () => void wb.store.getState().performPlatformCheckinAll("qoder"),
          }}
        />
      );
    }}
    renderCard={(acc, ctx) => (
      <QoderAccountCard
        account={acc}
        groupName={ctx.groupName}
        isActive={ctx.isActive}
        selected={ctx.selected}
        isRefreshing={ctx.busyRefresh}
        isSwitching={ctx.busySwitch}
        isCheckingIn={ctx.busyCheckin}
        privacyMode={ctx.wb.privacy}
        restartOnSwitch={ctx.wb.settings.restartOnSwitch}
        sortable={ctx.sortable}
        nowMs={ctx.wb.nowMs}
        usageSummary={ctx.usageSummary}
        usageCurrency={ctx.usageCurrency}
        usageFxRate={ctx.usageFxRate}
        onOpenUsage={() =>
          ctx.onOpenUsage(ctx.usageSummary?.accountKey || acc.email || acc.displayName || acc.userId || acc.id)
        }
        onToggleSelect={ctx.onToggleSelect}
        onCopyIdentity={() => ctx.onCopyIdentity(acc.email || acc.userId || acc.displayName || acc.id)}
        onOpenDetail={() => ctx.onOpenDetail("all")}
        onSwitch={ctx.onSwitch}
        onOpenLaunchOptions={() => ctx.onOpenLaunchOptions(acc.displayName || acc.email || acc.userId || acc.id)}
        onRefresh={ctx.onRefresh}
        onCheckin={ctx.onCheckin}
        onReauth={ctx.onReauth}
        onExport={() => ctx.onExport(acc.displayName || acc.email || acc.userId || acc.id)}
        onEdit={ctx.onEdit}
        onDelete={() => ctx.onDelete(acc.displayName || acc.email || acc.userId || acc.id)}
      />
    )}
  />
);
