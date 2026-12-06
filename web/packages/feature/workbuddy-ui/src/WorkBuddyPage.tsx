import React from "react";
import {
  filterAndSortWorkBuddy,
  formatCredits,
  maskIdentity,
  type WorkBuddyAccountRecord,
} from "@mote/aihub-core";
import {
  PlatformWorkbenchPage,
  WorkBuddyCheckinAllButton,
  type CompactAccountItem,
  type PlatformRowAdapterContext,
  type UnifiedTableRow,
} from "@mote/aihub-workbench";
import { WorkBuddyAccountCard } from "./WorkBuddyAccountCard";
import "./WorkBuddyDetailBody";

function toWorkBuddyCompactItem(
  a: WorkBuddyAccountRecord,
  { wb, isActive }: PlatformRowAdapterContext,
): CompactAccountItem {
  const q = a.quota;
  const creditsText = q?.unlimited
    ? "无限制"
    : q?.hasTotalLeft
      ? `${formatCredits(q.totalLeft)} 积分${q.expiring24h > 0 ? ` · 临期 ${formatCredits(q.expiring24h)}` : ""}`
      : "待刷新";
  return {
    platform: "workbuddy",
    id: a.id,
    title: maskIdentity(a.nickname || a.email || a.uid, wb.privacy),
    rawIdentity: a.email || a.uid || a.nickname || a.id,
    planLabel: q?.planLabel || "待刷新",
    isActive,
    chips: [],
    creditsText,
    warning: a.requiresReauth ? a.reauthReason || "需重登" : a.quotaError,
    canRefresh: true,
    canCheckin: true,
    checkedInToday: a.checkin?.checkedInToday,
  };
}

function toWorkBuddyTableRow(
  a: WorkBuddyAccountRecord,
  { wb, isActive, groupName }: PlatformRowAdapterContext,
): UnifiedTableRow {
  const q = a.quota;
  const baseText = q?.unlimited
    ? "无限制"
    : q?.hasTotalLeft
      ? `剩余 ${formatCredits(q.totalLeft)} 积分`
      : "待刷新";
  const expText = q && q.expiring24h > 0 ? ` · 24h到期 ${formatCredits(q.expiring24h)}` : "";
  return {
    platform: "workbuddy",
    id: a.id,
    title: maskIdentity(a.nickname || a.email || a.uid, wb.privacy),
    rawIdentity: a.email || a.uid || a.nickname || a.id,
    groupName,
    tags: a.tags,
    planLabel: q?.planLabel || "待刷新",
    quotaSummary: baseText + expText,
    statusWarn: a.requiresReauth ? a.reauthReason || "需重登" : a.quotaError,
    isActive,
    canRefresh: true,
    canCheckin: true,
    checkedInToday: a.checkin?.checkedInToday,
  };
}

export const WorkBuddyPage: React.FC = () => (
  <PlatformWorkbenchPage<WorkBuddyAccountRecord>
    platform="workbuddy"
    selectFilteredAccounts={(snap, criteria) =>
      filterAndSortWorkBuddy(snap.workBuddyAccounts, criteria)
    }
    toCompactItem={toWorkBuddyCompactItem}
    toTableRow={toWorkBuddyTableRow}
    renderToolbarRightExtra={(wb) =>
      wb.snap && wb.snap.summary.workBuddyCount > 0 ? (
        <WorkBuddyCheckinAllButton
          context={{
            busy: wb.batchBusy,
            onCheckinAll: () => void wb.store.getState().performWorkBuddyCheckinAll(),
          }}
        />
      ) : null
    }
    renderCard={(acc, ctx) => (
      <WorkBuddyAccountCard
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
          ctx.onOpenUsage(ctx.usageSummary?.accountKey || acc.email || acc.uid || acc.nickname || acc.id)
        }
        onToggleSelect={ctx.onToggleSelect}
        onCopyIdentity={() => ctx.onCopyIdentity(acc.email || acc.uid || acc.nickname || acc.id)}
        onOpenDetail={() => ctx.onOpenDetail("all")}
        onSwitch={ctx.onSwitch}
        onOpenLaunchOptions={() => ctx.onOpenLaunchOptions(acc.nickname || acc.email || acc.uid || acc.id)}
        onRefresh={ctx.onRefresh}
        onCheckin={ctx.onCheckin}
        onReauth={ctx.onReauth}
        onExport={() => ctx.onExport(acc.nickname || acc.email || acc.uid || acc.id)}
        onEdit={ctx.onEdit}
        onDelete={() => ctx.onDelete(acc.nickname || acc.email || acc.uid || acc.id)}
      />
    )}
  />
);
