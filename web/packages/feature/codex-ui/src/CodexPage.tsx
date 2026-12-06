import React from "react";
import {
  filterAndSortCodex,
  formatLiveQuotaTooltip,
  getEffectiveCodexQuota,
  maskIdentity,
  type CodexAccountRecord,
} from "@mote/aihub-core";
import {
  PlatformWorkbenchPage,
  type CompactAccountItem,
  type CompactQuotaChip,
  type PlatformRowAdapterContext,
  type UnifiedTableRow,
} from "@mote/aihub-workbench";
import { CodexAccountCard } from "./CodexAccountCard";
import "./CodexDetailBody";

function toCodexCompactItem(
  a: CodexAccountRecord,
  { wb, isActive }: PlatformRowAdapterContext,
): CompactAccountItem {
  const eff = getEffectiveCodexQuota(a.quota, wb.nowMs);
  const chips: CompactQuotaChip[] = [];
  if (eff?.hourly) {
    chips.push({
      label: "5h",
      pct: eff.hourly.percentage,
      hint: eff.hourly.resetLabel,
      tooltip: formatLiveQuotaTooltip(eff.hourly.live),
    });
  }
  if (eff?.weekly) {
    chips.push({
      label: "7d",
      pct: eff.weekly.percentage,
      hint: eff.weekly.resetLabel,
      tooltip: formatLiveQuotaTooltip(eff.weekly.live),
    });
  }
  return {
    platform: "codex",
    id: a.id,
    title: maskIdentity(a.displayName || a.email, wb.privacy),
    rawIdentity: a.email || a.displayName || a.id,
    planLabel: (a.planType || (a.authMode === "apikey" ? "API KEY" : "CHATGPT")).toUpperCase(),
    isActive,
    chips,
    creditsText: a.authMode === "apikey" ? `API Key ${a.apiKeyMasked || ""}` : undefined,
    warning: a.disabled ? a.disabledReason || "已失效" : a.requiresReauth ? a.reauthReason || "需授权" : a.quotaError,
    canRefresh: a.authMode !== "apikey",
  };
}

function toCodexTableRow(
  a: CodexAccountRecord,
  { wb, isActive, groupName }: PlatformRowAdapterContext,
): UnifiedTableRow {
  const q = a.quota;
  const eff = getEffectiveCodexQuota(q, wb.nowMs);
  const summary =
    a.authMode === "apikey"
      ? `API Key ${a.apiKeyMasked || ""}`
      : eff
        ? `5h ${eff.hourly?.percentage ?? q?.hourlyPercentage ?? 0}% · 7d ${eff.weekly?.percentage ?? q?.weeklyPercentage ?? 0}%`
        : "待刷新";
  const codexTips = [
    eff?.hourly?.live ? `5h: ${formatLiveQuotaTooltip(eff.hourly.live) ?? ""}` : "",
    eff?.weekly?.live ? `7d: ${formatLiveQuotaTooltip(eff.weekly.live) ?? ""}` : "",
  ]
    .filter((s) => s.length > 4)
    .join("\n");
  return {
    platform: "codex",
    id: a.id,
    title: maskIdentity(a.displayName || a.email, wb.privacy),
    rawIdentity: a.email || a.displayName || a.id,
    groupName,
    tags: a.tags,
    planLabel: (a.planType || (a.authMode === "apikey" ? "API KEY" : "CHATGPT")).toUpperCase(),
    quotaSummary: summary,
    quotaTooltip: codexTips || undefined,
    quotaPercent: a.authMode === "apikey" ? undefined : eff && eff.minPercentage >= 0 ? eff.minPercentage : undefined,
    resetHint: eff?.hourly?.resetLabel || eff?.weekly?.resetLabel,
    statusWarn: a.disabled ? a.disabledReason || "已失效" : a.requiresReauth ? a.reauthReason || "需重新授权" : a.quotaError,
    isActive,
    canRefresh: a.authMode !== "apikey",
  };
}

export const CodexPage: React.FC = () => (
  <PlatformWorkbenchPage<CodexAccountRecord>
    platform="codex"
    selectFilteredAccounts={(snap, criteria) => filterAndSortCodex(snap.codexAccounts, criteria)}
    toCompactItem={toCodexCompactItem}
    toTableRow={toCodexTableRow}
    renderCard={(acc, ctx) => (
      <CodexAccountCard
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
          ctx.onOpenUsage(ctx.usageSummary?.accountKey || acc.email || acc.displayName || acc.id)
        }
        onToggleSelect={ctx.onToggleSelect}
        onCopyIdentity={() => ctx.onCopyIdentity(acc.email || acc.displayName || acc.id)}
        onOpenDetail={() => ctx.onOpenDetail("all")}
        onSwitch={ctx.onSwitch}
        onOpenLaunchOptions={() => ctx.onOpenLaunchOptions(acc.displayName || acc.email || acc.id)}
        onRefresh={ctx.onRefresh}
        onReauth={ctx.onReauth}
        onExport={() => ctx.onExport(acc.displayName || acc.email || acc.id)}
        onEdit={ctx.onEdit}
        onDelete={() => ctx.onDelete(acc.displayName || acc.email || acc.id)}
      />
    )}
  />
);
