import React from "react";
import {
  filterAndSortTrae,
  formatTraeVariantLabel,
  isTraeCNVariant,
  maskIdentity,
  type TraeAccountRecord,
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
import { TraeAccountCard } from "./TraeAccountCard";
import "./TraeDetailBody";

function toTraeCompactItem(
  a: TraeAccountRecord,
  { wb, isActive }: PlatformRowAdapterContext,
): CompactAccountItem {
  const q = a.quota;
  const vLabel = formatTraeVariantLabel(a.variant);
  const chips = q?.hasUsage ? [{ label: vLabel, pct: q.creditsUnlimited ? 100 : q.remainingPercent }] : [];
  return {
    platform: "trae",
    id: a.id,
    title: maskIdentity(a.nickname || a.email || a.userId, wb.privacy),
    rawIdentity: a.email || a.userId || a.nickname || a.id,
    planLabel: (q?.planLabel || a.planType || vLabel).toUpperCase(),
    isActive,
    chips,
    creditsText: q?.creditsUnlimited ? `${vLabel} · 无限制` : `${vLabel} · 待刷新`,
    warning: a.requiresReauth ? a.reauthReason || "需重登" : a.quotaError,
    canRefresh: true,
    canCheckin: isTraeCNVariant(a.variant),
    checkedInToday: a.checkin?.checkedInToday,
  };
}

function toTraeTableRow(
  a: TraeAccountRecord,
  { wb, isActive, groupName }: PlatformRowAdapterContext,
): UnifiedTableRow {
  const q = a.quota;
  const vLabel = formatTraeVariantLabel(a.variant);
  const summary = q?.creditsUnlimited
    ? `${vLabel} · 无限制`
    : q?.hasUsage
      ? `${vLabel} · 剩余 ${q.remainingPercent}%`
      : `${vLabel} · 待刷新`;
  return {
    platform: "trae",
    id: a.id,
    title: maskIdentity(a.nickname || a.email || a.userId, wb.privacy),
    rawIdentity: a.email || a.userId || a.nickname || a.id,
    groupName,
    tags: a.tags,
    planLabel: (q?.planLabel || a.planType || vLabel).toUpperCase(),
    quotaSummary: summary,
    quotaPercent: q?.hasUsage ? (q.creditsUnlimited ? 100 : q.remainingPercent) : undefined,
    statusWarn: a.requiresReauth ? a.reauthReason || "需重登" : a.quotaError,
    isActive,
    canRefresh: true,
    canCheckin: isTraeCNVariant(a.variant),
    checkedInToday: a.checkin?.checkedInToday,
  };
}

export const TraePage: React.FC = () => (
  <PlatformWorkbenchPage<TraeAccountRecord>
    platform="trae"
    selectFilteredAccounts={(snap, criteria, regionFilter) =>
      filterAndSortTrae(snap.traeAccounts ?? [], { ...criteria, regionFilter })
    }
    toCompactItem={toTraeCompactItem}
    toTableRow={toTraeTableRow}
    hasExtraActiveFilter={(wb) => wb.regionFilters.trae !== "all"}
    onResetExtraFilters={(wb) => wb.store.getState().setRegionFilter("trae", "all")}
    renderToolbarAfterFilterExtra={(wb) => {
      if (!wb.snap || wb.platformSubTab !== "accounts") return null;
      const counts = countPlatformRegions(wb.snap, "trae");
      return (
        <RegionFilterPill
          context={{
            value: wb.regionFilters.trae,
            cnCount: counts.cnCount,
            globalCount: counts.globalCount,
            onChange: (val) => wb.store.getState().setRegionFilter("trae", val),
          }}
        />
      );
    }}
    renderToolbarRightExtra={(wb) => {
      if (!wb.snap) return null;
      const counts = countPlatformRegions(wb.snap, "trae");
      if (counts.cnCount <= 0) return null;
      return (
        <WorkBuddyCheckinAllButton
          context={{
            busy: wb.batchBusy,
            label: "CN 全签",
            testId: "ai-checkin-all-trae",
            onCheckinAll: () => void wb.store.getState().performPlatformCheckinAll("trae"),
          }}
        />
      );
    }}
    renderCard={(acc, ctx) => (
      <TraeAccountCard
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
          ctx.onOpenUsage(ctx.usageSummary?.accountKey || acc.email || acc.userId || acc.id)
        }
        onToggleSelect={ctx.onToggleSelect}
        onCopyIdentity={() => ctx.onCopyIdentity(acc.email || acc.userId || acc.nickname || acc.id)}
        onOpenDetail={() => ctx.onOpenDetail("all")}
        onSwitch={ctx.onSwitch}
        onOpenLaunchOptions={() => ctx.onOpenLaunchOptions(acc.nickname || acc.email || acc.userId || acc.id)}
        onRefresh={ctx.onRefresh}
        onCheckin={ctx.onCheckin}
        onReauth={ctx.onReauth}
        onExport={() => ctx.onExport(acc.nickname || acc.email || acc.userId || acc.id)}
        onEdit={ctx.onEdit}
        onDelete={() => ctx.onDelete(acc.nickname || acc.email || acc.userId || acc.id)}
      />
    )}
  />
);
