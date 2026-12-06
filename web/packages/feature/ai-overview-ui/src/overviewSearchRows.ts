import {
  filterAndSortAntigravity,
  filterAndSortCodex,
  filterAndSortCursor,
  filterAndSortKiro,
  filterAndSortQoder,
  filterAndSortTrae,
  filterAndSortWorkBuddy,
  formatAntigravityTier,
  formatCentsUSD,
  formatCredits,
  formatLiveQuotaTooltip,
  formatQoderChannelLabel,
  formatTraeVariantLabel,
  getEffectiveAntigravityQuota,
  getEffectiveCodexQuota,
  isQoderCNChannel,
  isTraeCNVariant,
  maskIdentity,
  type AIHubSnapshot,
  type AccountFilterCriteria,
} from "@mote/aihub-core";
import type { UnifiedTableRow } from "@mote/aihub-workbench";

export function buildOverviewSearchRows(
  snap: AIHubSnapshot,
  keyword: string,
  activeIds: Readonly<Record<string, string>>,
  groupNameById: ReadonlyMap<string, string>,
  privacyMode: boolean,
  currentFirst: boolean,
  nowMs: number,
): UnifiedTableRow[] {
  const baseCriteria: Omit<AccountFilterCriteria, "activeAccountId"> = {
    keyword,
    groupFilters: [],
    tierFilters: [],
    healthFilters: [],
    tagFilters: [],
    sortBy: "manual",
    currentFirst,
    nowMs,
  };

  const rows: UnifiedTableRow[] = [];

  for (const a of filterAndSortCodex(snap.codexAccounts, { ...baseCriteria, activeAccountId: activeIds.codex })) {
    const eff = getEffectiveCodexQuota(a.quota, nowMs);
    const summary =
      a.authMode === "apikey"
        ? `API Key ${a.apiKeyMasked || ""}`
        : eff
          ? `5h ${eff.hourly?.percentage ?? a.quota?.hourlyPercentage ?? 0}% · 7d ${eff.weekly?.percentage ?? a.quota?.weeklyPercentage ?? 0}%`
          : "待刷新";
    const tips = [
      eff?.hourly?.live ? `5h: ${formatLiveQuotaTooltip(eff.hourly.live) ?? ""}` : "",
      eff?.weekly?.live ? `7d: ${formatLiveQuotaTooltip(eff.weekly.live) ?? ""}` : "",
    ]
      .filter((s) => s.length > 4)
      .join("\n");
    rows.push({
      platform: "codex",
      id: a.id,
      title: maskIdentity(a.displayName || a.email, privacyMode),
      rawIdentity: a.email || a.displayName || a.id,
      groupName: a.groupId ? groupNameById.get(a.groupId) : undefined,
      tags: a.tags,
      planLabel: (a.planType || (a.authMode === "apikey" ? "API KEY" : "CHATGPT")).toUpperCase(),
      quotaSummary: summary,
      quotaTooltip: tips || undefined,
      quotaPercent: a.authMode === "apikey" ? undefined : eff && eff.minPercentage >= 0 ? eff.minPercentage : undefined,
      resetHint: eff?.hourly?.resetLabel || eff?.weekly?.resetLabel,
      statusWarn: a.disabled ? a.disabledReason || "已失效" : a.requiresReauth ? a.reauthReason || "需重新授权" : a.quotaError,
      isActive: activeIds.codex === a.id,
      canRefresh: a.authMode !== "apikey",
    });
  }

  for (const a of filterAndSortAntigravity(snap.antigravityAccounts, { ...baseCriteria, activeAccountId: activeIds.antigravity })) {
    const q = a.quota;
    const eff = getEffectiveAntigravityQuota(q?.buckets, nowMs);
    const summary =
      eff.buckets.length > 0
        ? eff.buckets.slice(0, 2).map(({ bucket, effective }) => `${bucket.label} ${effective.percentage}%`).join(" · ")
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
      groupName: a.groupId ? groupNameById.get(a.groupId) : undefined,
      tags: a.tags,
      planLabel: formatAntigravityTier(q?.subscriptionTier),
      quotaSummary: summary,
      quotaPercent: eff.minPercentage >= 0 ? eff.minPercentage : undefined,
      resetHint: eff.buckets[0]?.effective.resetLabel,
      statusWarn: a.disabled ? a.disabledReason || "已失效" : a.requiresReauth || q?.isForbidden ? a.quotaError || "需验证" : a.quotaError,
      isActive: activeIds.antigravity === a.id,
      canRefresh: !a.pendingOAuth,
    });
  }

  for (const a of filterAndSortWorkBuddy(snap.workBuddyAccounts, { ...baseCriteria, activeAccountId: activeIds.workbuddy })) {
    const q = a.quota;
    const baseText = q?.unlimited ? "无限制" : q?.hasTotalLeft ? `剩余 ${formatCredits(q.totalLeft)} 积分` : "待刷新";
    const expText = q && q.expiring24h > 0 ? ` · 24h到期 ${formatCredits(q.expiring24h)}` : "";
    rows.push({
      platform: "workbuddy",
      id: a.id,
      title: maskIdentity(a.nickname || a.email || a.uid, privacyMode),
      rawIdentity: a.email || a.uid || a.nickname || a.id,
      groupName: a.groupId ? groupNameById.get(a.groupId) : undefined,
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

  for (const a of filterAndSortTrae(snap.traeAccounts ?? [], { ...baseCriteria, activeAccountId: activeIds.trae, regionFilter: "all" })) {
    const q = a.quota;
    const vLabel = formatTraeVariantLabel(a.variant);
    rows.push({
      platform: "trae",
      id: a.id,
      title: maskIdentity(a.nickname || a.email || a.userId, privacyMode),
      rawIdentity: a.email || a.userId || a.nickname || a.id,
      groupName: a.groupId ? groupNameById.get(a.groupId) : undefined,
      tags: a.tags,
      planLabel: (q?.planLabel || a.planType || vLabel).toUpperCase(),
      quotaSummary: q?.creditsUnlimited ? `${vLabel} · 无限制` : q?.hasUsage ? `${vLabel} · 剩余 ${q.remainingPercent}%` : `${vLabel} · 待刷新`,
      quotaPercent: q?.hasUsage ? (q.creditsUnlimited ? 100 : q.remainingPercent) : undefined,
      statusWarn: a.requiresReauth ? a.reauthReason || "需重登" : a.quotaError,
      isActive: activeIds.trae === a.id,
      canRefresh: true,
      canCheckin: isTraeCNVariant(a.variant),
      checkedInToday: a.checkin?.checkedInToday,
    });
  }

  for (const a of filterAndSortQoder(snap.qoderAccounts ?? [], { ...baseCriteria, activeAccountId: activeIds.qoder, regionFilter: "all" })) {
    const q = a.quota;
    const chLabel = formatQoderChannelLabel(a.channel);
    rows.push({
      platform: "qoder",
      id: a.id,
      title: maskIdentity(a.displayName || a.email || a.userId, privacyMode),
      rawIdentity: a.email || a.userId || a.displayName || a.id,
      groupName: a.groupId ? groupNameById.get(a.groupId) : undefined,
      tags: a.tags,
      planLabel: (q?.planTag || a.planType || chLabel).toUpperCase(),
      quotaSummary: q?.hasUsage ? `${chLabel} · 剩余 ${q.remainingPercent}%` : `${chLabel} · 待刷新`,
      quotaPercent: q?.hasUsage ? q.remainingPercent : undefined,
      statusWarn: a.requiresReauth ? a.reauthReason || "需重登" : a.quotaError,
      isActive: activeIds.qoder === a.id,
      canRefresh: true,
      canCheckin: isQoderCNChannel(a.channel),
      checkedInToday: a.checkin?.checkedInToday,
    });
  }

  for (const a of filterAndSortKiro(snap.kiroAccounts ?? [], { ...baseCriteria, activeAccountId: activeIds.kiro })) {
    const q = a.quota;
    rows.push({
      platform: "kiro",
      id: a.id,
      title: maskIdentity(a.email || a.userId, privacyMode),
      rawIdentity: a.email || a.userId || a.id,
      groupName: a.groupId ? groupNameById.get(a.groupId) : undefined,
      tags: a.tags,
      planLabel: (q?.planName || q?.planTier || "FREE").toUpperCase(),
      quotaSummary: a.isBanned
        ? "账号已暂停"
        : q?.hasCredits
          ? `${formatCredits(q.creditsRemaining)} / ${formatCredits(q.creditsTotal)} Credits (${q.remainingPercent}%)`
          : "待刷新",
      quotaPercent: q?.hasCredits ? q.remainingPercent : undefined,
      statusWarn: a.isBanned ? a.statusReason || "账号已暂停" : a.requiresReauth ? a.reauthReason || "需重登" : a.quotaError,
      isActive: activeIds.kiro === a.id,
      canRefresh: true,
    });
  }

  for (const a of filterAndSortCursor(snap.cursorAccounts ?? [], { ...baseCriteria, activeAccountId: activeIds.cursor })) {
    const q = a.quota;
    const walletStr = q?.credits?.balanceCents !== undefined ? ` · 钱包 ${formatCentsUSD(q.credits.balanceCents)}` : "";
    rows.push({
      platform: "cursor",
      id: a.id,
      title: maskIdentity(a.email || a.name || a.authId, privacyMode),
      rawIdentity: a.email || a.name || a.authId || a.id,
      groupName: a.groupId ? groupNameById.get(a.groupId) : undefined,
      tags: a.tags,
      planLabel: (q?.planLabel || q?.planBadge || a.membershipType || "FREE").toUpperCase(),
      quotaSummary: q?.isUnlimited ? `无限制${walletStr}` : q?.hasUsage ? `剩余 ${q.remainingPercent}%${walletStr}` : `待刷新${walletStr}`,
      quotaPercent: q?.hasUsage ? (q.isUnlimited ? 100 : q.remainingPercent) : undefined,
      statusWarn: a.isBanned ? a.statusReason || "账号受限" : a.requiresReauth ? a.reauthReason || "需重登" : a.quotaError,
      isActive: activeIds.cursor === a.id,
      canRefresh: true,
    });
  }

  return rows;
}
