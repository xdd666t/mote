import React from "react";
import {
  filterAndSortKiro,
  formatCredits,
  maskIdentity,
  type KiroAccountRecord,
} from "@mote/aihub-core";
import {
  PlatformWorkbenchPage,
  type CompactAccountItem,
  type PlatformRowAdapterContext,
  type UnifiedTableRow,
} from "@mote/aihub-workbench";
import { KiroAccountCard } from "./KiroAccountCard";
import "./KiroDetailBody";

function toKiroCompactItem(
  a: KiroAccountRecord,
  { wb, isActive }: PlatformRowAdapterContext,
): CompactAccountItem {
  const q = a.quota;
  const chips = q?.hasCredits
    ? [{ label: "Credits", pct: q.remainingPercent, hint: `${formatCredits(q.creditsRemaining)}/${formatCredits(q.creditsTotal)}` }]
    : [];
  return {
    platform: "kiro",
    id: a.id,
    title: maskIdentity(a.email || a.userId, wb.privacy),
    rawIdentity: a.email || a.userId || a.id,
    planLabel: (q?.planName || q?.planTier || "FREE").toUpperCase(),
    isActive,
    chips,
    creditsText: a.isBanned ? "已暂停" : "待刷新",
    warning: a.isBanned ? a.statusReason || "账号已暂停" : a.requiresReauth ? a.reauthReason || "需重登" : a.quotaError,
    canRefresh: true,
  };
}

function toKiroTableRow(
  a: KiroAccountRecord,
  { wb, isActive, groupName }: PlatformRowAdapterContext,
): UnifiedTableRow {
  const q = a.quota;
  const summary = a.isBanned
    ? "账号已暂停"
    : q?.hasCredits
      ? `${formatCredits(q.creditsRemaining)} / ${formatCredits(q.creditsTotal)} Credits (${q.remainingPercent}%)`
      : "待刷新";
  return {
    platform: "kiro",
    id: a.id,
    title: maskIdentity(a.email || a.userId, wb.privacy),
    rawIdentity: a.email || a.userId || a.id,
    groupName,
    tags: a.tags,
    planLabel: (q?.planName || q?.planTier || "FREE").toUpperCase(),
    quotaSummary: summary,
    quotaPercent: q?.hasCredits ? q.remainingPercent : undefined,
    statusWarn: a.isBanned ? a.statusReason || "账号已暂停" : a.requiresReauth ? a.reauthReason || "需重登" : a.quotaError,
    isActive,
    canRefresh: true,
  };
}

export const KiroPage: React.FC = () => (
  <PlatformWorkbenchPage<KiroAccountRecord>
    platform="kiro"
    usageMenuLabel="Kiro Credits 扣减账本"
    selectFilteredAccounts={(snap, criteria) => filterAndSortKiro(snap.kiroAccounts ?? [], criteria)}
    toCompactItem={toKiroCompactItem}
    toTableRow={toKiroTableRow}
    renderCard={(acc, ctx) => (
      <KiroAccountCard
        account={acc}
        groupName={ctx.groupName}
        isActive={ctx.isActive}
        selected={ctx.selected}
        isRefreshing={ctx.busyRefresh}
        isSwitching={ctx.busySwitch}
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
        onCopyIdentity={() => ctx.onCopyIdentity(acc.email || acc.userId || acc.id)}
        onOpenDetail={() => ctx.onOpenDetail("all")}
        onSwitch={ctx.onSwitch}
        onOpenLaunchOptions={() => ctx.onOpenLaunchOptions(acc.email || acc.userId || acc.id)}
        onRefresh={ctx.onRefresh}
        onReauth={ctx.onReauth}
        onExport={() => ctx.onExport(acc.email || acc.userId || acc.id)}
        onEdit={ctx.onEdit}
        onDelete={() => ctx.onDelete(acc.email || acc.userId || acc.id)}
      />
    )}
  />
);
