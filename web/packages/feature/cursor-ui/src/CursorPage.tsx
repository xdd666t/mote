import React from "react";
import {
  filterAndSortCursor,
  formatCentsUSD,
  maskIdentity,
  type CursorAccountRecord,
} from "@mote/aihub-core";
import {
  PlatformWorkbenchPage,
  type CompactAccountItem,
  type PlatformRowAdapterContext,
  type UnifiedTableRow,
} from "@mote/aihub-workbench";
import { CursorAccountCard } from "./CursorAccountCard";
import "./CursorDetailBody";

function toCursorCompactItem(
  a: CursorAccountRecord,
  { wb, isActive }: PlatformRowAdapterContext,
): CompactAccountItem {
  const q = a.quota;
  const chips = q?.hasUsage
    ? [{ label: q.allowancePeriod === "weekly" ? "周额度" : "月额度", pct: q.isUnlimited ? 100 : q.remainingPercent }]
    : [];
  const walletStr =
    q?.credits?.balanceCents !== undefined ? `钱包 ${formatCentsUSD(q.credits.balanceCents)}` : undefined;
  return {
    platform: "cursor",
    id: a.id,
    title: maskIdentity(a.email || a.name || a.authId, wb.privacy),
    rawIdentity: a.email || a.name || a.authId || a.id,
    planLabel: (q?.planLabel || q?.planBadge || a.membershipType || "FREE").toUpperCase(),
    isActive,
    chips,
    creditsText: q?.isUnlimited ? walletStr || "无限制" : walletStr || "待刷新",
    warning: a.isBanned ? a.statusReason || "账号受限" : a.requiresReauth ? a.reauthReason || "需重登" : a.quotaError,
    canRefresh: true,
  };
}

function toCursorTableRow(
  a: CursorAccountRecord,
  { wb, isActive, groupName }: PlatformRowAdapterContext,
): UnifiedTableRow {
  const q = a.quota;
  const walletStr =
    q?.credits?.balanceCents !== undefined ? ` · 钱包 ${formatCentsUSD(q.credits.balanceCents)}` : "";
  const summary = q?.isUnlimited
    ? `无限制${walletStr}`
    : q?.hasUsage
      ? `剩余 ${q.remainingPercent}%${walletStr}`
      : `待刷新${walletStr}`;
  return {
    platform: "cursor",
    id: a.id,
    title: maskIdentity(a.email || a.name || a.authId, wb.privacy),
    rawIdentity: a.email || a.name || a.authId || a.id,
    groupName,
    tags: a.tags,
    planLabel: (q?.planLabel || q?.planBadge || a.membershipType || "FREE").toUpperCase(),
    quotaSummary: summary,
    quotaPercent: q?.hasUsage ? (q.isUnlimited ? 100 : q.remainingPercent) : undefined,
    statusWarn: a.isBanned ? a.statusReason || "账号受限" : a.requiresReauth ? a.reauthReason || "需重登" : a.quotaError,
    isActive,
    canRefresh: true,
  };
}

export const CursorPage: React.FC = () => (
  <PlatformWorkbenchPage<CursorAccountRecord>
    platform="cursor"
    selectFilteredAccounts={(snap, criteria) =>
      filterAndSortCursor(snap.cursorAccounts ?? [], criteria)
    }
    toCompactItem={toCursorCompactItem}
    toTableRow={toCursorTableRow}
    renderCard={(acc, ctx) => (
      <CursorAccountCard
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
          ctx.onOpenUsage(ctx.usageSummary?.accountKey || acc.email || acc.name || acc.authId || acc.id)
        }
        onToggleSelect={ctx.onToggleSelect}
        onCopyIdentity={() => ctx.onCopyIdentity(acc.email || acc.name || acc.authId || acc.id)}
        onOpenDetail={() => ctx.onOpenDetail("all")}
        onSwitch={ctx.onSwitch}
        onOpenLaunchOptions={() => ctx.onOpenLaunchOptions(acc.email || acc.name || acc.authId || acc.id)}
        onRefresh={ctx.onRefresh}
        onReauth={ctx.onReauth}
        onExport={() => ctx.onExport(acc.email || acc.name || acc.authId || acc.id)}
        onEdit={ctx.onEdit}
        onDelete={() => ctx.onDelete(acc.email || acc.name || acc.authId || acc.id)}
      />
    )}
  />
);
