import React from "react";
import {
  AlertTriangle,
  ArrowRight,
  CalendarCheck2,
  FolderInput,
  Loader2,
  Play,
  Plus,
  RefreshCw,
  RotateCw,
  Sparkles,
} from "lucide-react";
import {
  isQoderCNChannel,
  isTraeCNVariant,
  type AIHubSnapshot,
  type AIPlatformId,
  type PlatformClientStatus,
} from "./types";
import { MoteBadge, MoteButton, MoteIconButton } from "@mote/core-design-system";
import {
  filterAndSortAntigravity,
  filterAndSortCodex,
  filterAndSortCursor,
  filterAndSortKiro,
  filterAndSortQoder,
  filterAndSortTrae,
  filterAndSortWorkBuddy,
} from "./accountFilters";
import {
  pickRecommendedAntigravity,
  pickRecommendedCodex,
  pickRecommendedCursor,
  pickRecommendedKiro,
  pickRecommendedQoder,
  pickRecommendedTrae,
  pickRecommendedWorkBuddy,
} from "./accountRecommendations";
import type { CheckinPlatformId } from "./AIHubCheckinActions";
import type { AIHubTabFilterState } from "./AIHubState";
import {
  ActiveAntigravitySummary,
  ActiveCodexSummary,
  ActiveCursorSummary,
  ActiveKiroSummary,
  ActiveQoderSummary,
  ActiveTraeSummary,
  ActiveWorkBuddySummary,
} from "./DashboardOverviewActiveBodies";
import {
  PlatformLogoIcon,
  PlatformMetaMap,
  formatCredits,
  maskIdentity,
  planBadgeTone,
} from "./platformMeta";

export interface DashboardOverviewSectionProps {
  readonly snapshot: AIHubSnapshot;
  readonly privacyMode: boolean;
  readonly nowMs: number;
  readonly refreshingAll: boolean;
  readonly busySwitchKey: string | null;
  readonly importingPlatform: AIPlatformId | null;
  readonly batchBusy: boolean;
  readonly tabFilters?: Partial<Readonly<Record<AIPlatformId, AIHubTabFilterState>>>;
  readonly onSelectPlatform: (platform: AIPlatformId) => void;
  readonly onSwitchAccount: (platform: AIPlatformId, accountId: string) => void;
  readonly onRefreshPlatform: (platform: AIPlatformId) => void;
  readonly onRestartClient: (platform: AIPlatformId) => void;
  readonly onImportLocal: (platform: AIPlatformId) => void;
  readonly onOpenImport: (platform: AIPlatformId) => void;
  readonly onCheckinAllWorkBuddy: () => void;
  readonly onCheckinAllPlatform?: (platform: CheckinPlatformId) => void;
}

function clientStatusBadge(client: PlatformClientStatus | undefined): {
  readonly text: string;
  readonly tone: "success" | "warning" | "neutral";
  readonly detail: string;
} {
  if (!client) {
    return { text: "未检出", tone: "neutral", detail: "本机未检测到对应客户端" };
  }
  const versionSuffix =
    client.installKind === "msix"
      ? `Store MSIX${client.installedVersion ? ` v${client.installedVersion}` : ""}`
      : client.clientExePath
        ? client.clientExePath
        : "";
  if (client.syncWarning) {
    return { text: "需同步", tone: "warning", detail: client.syncWarning };
  }
  if (client.running) {
    return {
      text: client.installKind === "msix" ? "MSIX 运行中" : "运行中",
      tone: "success",
      detail: versionSuffix || "客户端运行中",
    };
  }
  if (client.diskMatched || client.detected) {
    return {
      text: client.installKind === "msix" ? "MSIX 就绪" : "已对账",
      tone: "success",
      detail: versionSuffix || "本机凭据已就绪",
    };
  }
  return { text: "未登录", tone: "neutral", detail: versionSuffix || "未检测到本机登录态" };
}

export const DashboardOverviewSection: React.FC<DashboardOverviewSectionProps> = ({
  snapshot,
  privacyMode,
  nowMs,
  refreshingAll,
  busySwitchKey,
  importingPlatform,
  batchBusy,
  tabFilters,
  onSelectPlatform,
  onSwitchAccount,
  onRefreshPlatform,
  onRestartClient,
  onImportLocal,
  onOpenImport,
  onCheckinAllWorkBuddy,
  onCheckinAllPlatform,
}) => {
  const activeIds = snapshot.activeAccountIds ?? {};
  const clientsByPlatform = new Map(snapshot.clients.map((c) => [c.platform, c]));

  const traeAccounts = snapshot.traeAccounts ?? [];
  const qoderAccounts = snapshot.qoderAccounts ?? [];
  const kiroAccounts = snapshot.kiroAccounts ?? [];
  const cursorAccounts = snapshot.cursorAccounts ?? [];

  const activeCodex = snapshot.codexAccounts.find((a) => a.id === activeIds.codex);
  const activeAG = snapshot.antigravityAccounts.find((a) => a.id === activeIds.antigravity);
  const activeWB = snapshot.workBuddyAccounts.find((a) => a.id === activeIds.workbuddy);
  const activeTrae = traeAccounts.find((a) => a.id === activeIds.trae);
  const activeQoder = qoderAccounts.find((a) => a.id === activeIds.qoder);
  const activeKiro = kiroAccounts.find((a) => a.id === activeIds.kiro);
  const activeCursor = cursorAccounts.find((a) => a.id === activeIds.cursor);

  const hasTabFilter = (f: AIHubTabFilterState | undefined): boolean =>
    Boolean(
      f &&
        (f.searchQuery.trim() ||
          f.groupFilters.length > 0 ||
          f.tierFilters.length > 0 ||
          f.healthFilters.length > 0 ||
          f.tagFilters.length > 0),
    );

  const codexFilter = tabFilters?.codex;
  const agFilter = tabFilters?.antigravity;
  const wbFilter = tabFilters?.workbuddy;
  const traeFilter = tabFilters?.trae;
  const qoderFilter = tabFilters?.qoder;
  const kiroFilter = tabFilters?.kiro;
  const cursorFilter = tabFilters?.cursor;

  const toCriteria = (f: AIHubTabFilterState, activeId?: string) => ({
    keyword: f.searchQuery,
    groupFilters: f.groupFilters,
    tierFilters: f.tierFilters,
    healthFilters: f.healthFilters,
    tagFilters: f.tagFilters,
    sortBy: f.sortBy,
    activeAccountId: activeId,
    nowMs,
  });

  const codexRecPool = codexFilter && hasTabFilter(codexFilter) ? filterAndSortCodex(snapshot.codexAccounts, toCriteria(codexFilter, activeCodex?.id)) : snapshot.codexAccounts;
  const agRecPool = agFilter && hasTabFilter(agFilter) ? filterAndSortAntigravity(snapshot.antigravityAccounts, toCriteria(agFilter, activeAG?.id)) : snapshot.antigravityAccounts;
  const wbRecPool = wbFilter && hasTabFilter(wbFilter) ? filterAndSortWorkBuddy(snapshot.workBuddyAccounts, toCriteria(wbFilter, activeWB?.id)) : snapshot.workBuddyAccounts;
  const traeRecPool = traeFilter && hasTabFilter(traeFilter) ? filterAndSortTrae(traeAccounts, toCriteria(traeFilter, activeTrae?.id)) : traeAccounts;
  const qoderRecPool = qoderFilter && hasTabFilter(qoderFilter) ? filterAndSortQoder(qoderAccounts, toCriteria(qoderFilter, activeQoder?.id)) : qoderAccounts;
  const kiroRecPool = kiroFilter && hasTabFilter(kiroFilter) ? filterAndSortKiro(kiroAccounts, toCriteria(kiroFilter, activeKiro?.id)) : kiroAccounts;
  const cursorRecPool = cursorFilter && hasTabFilter(cursorFilter) ? filterAndSortCursor(cursorAccounts, toCriteria(cursorFilter, activeCursor?.id)) : cursorAccounts;

  const recCodex = pickRecommendedCodex(codexRecPool, activeCodex?.id, nowMs);
  const recAG = pickRecommendedAntigravity(agRecPool, activeAG?.id, nowMs);
  const recWB = pickRecommendedWorkBuddy(wbRecPool, activeWB?.id);
  const recTrae = pickRecommendedTrae(traeRecPool, activeTrae?.id);
  const recQoder = pickRecommendedQoder(qoderRecPool, activeQoder?.id);
  const recKiro = pickRecommendedKiro(kiroRecPool, activeKiro?.id);
  const recCursor = pickRecommendedCursor(cursorRecPool, activeCursor?.id);

  const summary = snapshot.summary;
  const traeCNCount = traeAccounts.filter((a) => isTraeCNVariant(a.variant)).length;
  const qoderCNCount = qoderAccounts.filter((a) => isQoderCNChannel(a.channel)).length;

  return (
    <div className="flex flex-col gap-3" data-testid="aihub-dashboard-overview">
      {/* 顶部紧凑健康态势条 */}
      <div
        className="flex flex-wrap items-center justify-between gap-2 rounded-[12px] px-3 py-2 text-xs"
        style={{
          backgroundColor: "var(--mote-surface)",
          border: "1px solid var(--mote-border)",
        }}
      >
        <div className="flex flex-wrap items-center gap-3">
          <StatPill label="纳管账号" value={String(summary.totalAccounts)} />
          <StatPill label="健康" value={String(summary.healthyAccounts)} tone="success" />
          {summary.lowQuotaAccounts > 0 && (
            <StatPill label="低额预警" value={String(summary.lowQuotaAccounts)} tone="warning" />
          )}
          {summary.needsReauthAccounts > 0 && (
            <StatPill label="待处理" value={String(summary.needsReauthAccounts)} tone="danger" />
          )}
          {summary.workBuddyCount > 0 && (
            <StatPill
              label="WB 积分"
              value={formatCredits(summary.workBuddyTotalLeft)}
              extra={summary.workBuddyExpiring > 0 ? `24h到期 ${formatCredits(summary.workBuddyExpiring)}` : undefined}
              tone={summary.workBuddyExpiring > 0 ? "warning" : "neutral"}
            />
          )}
        </div>

        {(summary.workBuddyCount > 0 || traeCNCount > 0 || qoderCNCount > 0) && (
          <div className="flex flex-wrap items-center gap-1.5">
            {summary.workBuddyCount > 0 && (
              <MoteButton size="sm" variant="secondary" disabled={batchBusy} icon={<CalendarCheck2 size={12} />} onClick={onCheckinAllWorkBuddy}>
                WB 全签 ({summary.workBuddyCheckedIn}/{summary.workBuddyCount})
              </MoteButton>
            )}
            {traeCNCount > 0 && onCheckinAllPlatform && (
              <MoteButton size="sm" variant="secondary" disabled={batchBusy} icon={<CalendarCheck2 size={12} />} onClick={() => onCheckinAllPlatform("trae")}>
                Trae CN 全签 ({summary.traeCheckedIn ?? 0}/{traeCNCount})
              </MoteButton>
            )}
            {qoderCNCount > 0 && onCheckinAllPlatform && (
              <MoteButton size="sm" variant="secondary" disabled={batchBusy} icon={<CalendarCheck2 size={12} />} onClick={() => onCheckinAllPlatform("qoder")}>
                Qoder CN 全签 ({summary.qoderCheckedIn ?? 0}/{qoderCNCount})
              </MoteButton>
            )}
          </div>
        )}
      </div>

      {/* 三平台双半区仪表盘卡片 */}
      <div
        className="grid gap-3"
        style={{ gridTemplateColumns: "repeat(auto-fit, minmax(308px, 1fr))" }}
      >
        <PlatformSplitCard
          platform="codex"
          totalCount={snapshot.codexAccounts.length}
          filterScoped={hasTabFilter(codexFilter)}
          client={clientsByPlatform.get("codex")}
          refreshing={refreshingAll}
          importing={importingPlatform === "codex"}
          onOpenAll={() => onSelectPlatform("codex")}
          onRefresh={() => onRefreshPlatform("codex")}
          onRestart={() => onRestartClient("codex")}
          onImportLocal={() => onImportLocal("codex")}
          onOpenImport={() => onOpenImport("codex")}
          currentBody={
            activeCodex ? (
              <ActiveCodexSummary account={activeCodex} privacyMode={privacyMode} nowMs={nowMs} />
            ) : null
          }
          recommended={
            recCodex
              ? {
                  id: recCodex.account.id,
                  label: maskIdentity(recCodex.account.displayName || recCodex.account.email, privacyMode),
                  tier: (recCodex.account.planType || (recCodex.account.authMode === "apikey" ? "API KEY" : "CHATGPT")).toUpperCase(),
                  reason: recCodex.reason,
                  switching: busySwitchKey === `codex:${recCodex.account.id}`,
                  onSwitch: () => onSwitchAccount("codex", recCodex.account.id),
                }
              : null
          }
        />

        <PlatformSplitCard
          platform="antigravity"
          totalCount={snapshot.antigravityAccounts.length}
          filterScoped={hasTabFilter(agFilter)}
          client={clientsByPlatform.get("antigravity")}
          refreshing={refreshingAll}
          importing={importingPlatform === "antigravity"}
          onOpenAll={() => onSelectPlatform("antigravity")}
          onRefresh={() => onRefreshPlatform("antigravity")}
          onRestart={() => onRestartClient("antigravity")}
          onImportLocal={() => onImportLocal("antigravity")}
          onOpenImport={() => onOpenImport("antigravity")}
          currentBody={
            activeAG ? (
              <ActiveAntigravitySummary account={activeAG} privacyMode={privacyMode} nowMs={nowMs} />
            ) : null
          }
          recommended={
            recAG
              ? {
                  id: recAG.account.id,
                  label: maskIdentity(recAG.account.email || recAG.account.displayName, privacyMode),
                  tier: (recAG.account.quota?.subscriptionTier || "FREE").toUpperCase(),
                  reason: recAG.reason,
                  switching: busySwitchKey === `antigravity:${recAG.account.id}`,
                  onSwitch: () => onSwitchAccount("antigravity", recAG.account.id),
                }
              : null
          }
        />

        <PlatformSplitCard
          platform="workbuddy"
          totalCount={snapshot.workBuddyAccounts.length}
          filterScoped={hasTabFilter(wbFilter)}
          client={clientsByPlatform.get("workbuddy")}
          refreshing={refreshingAll}
          importing={importingPlatform === "workbuddy"}
          onOpenAll={() => onSelectPlatform("workbuddy")}
          onRefresh={() => onRefreshPlatform("workbuddy")}
          onRestart={() => onRestartClient("workbuddy")}
          onImportLocal={() => onImportLocal("workbuddy")}
          onOpenImport={() => onOpenImport("workbuddy")}
          currentBody={
            activeWB ? (
              <ActiveWorkBuddySummary account={activeWB} privacyMode={privacyMode} />
            ) : null
          }
          recommended={
            recWB
              ? {
                  id: recWB.account.id,
                  label: maskIdentity(recWB.account.nickname || recWB.account.email || recWB.account.uid, privacyMode),
                  tier: recWB.account.quota?.planLabel || "待刷新",
                  reason: recWB.reason,
                  switching: busySwitchKey === `workbuddy:${recWB.account.id}`,
                  onSwitch: () => onSwitchAccount("workbuddy", recWB.account.id),
                }
              : null
          }
        />

        <PlatformSplitCard
          platform="trae"
          totalCount={traeAccounts.length}
          filterScoped={hasTabFilter(traeFilter)}
          client={clientsByPlatform.get("trae")}
          refreshing={refreshingAll}
          importing={importingPlatform === "trae"}
          onOpenAll={() => onSelectPlatform("trae")}
          onRefresh={() => onRefreshPlatform("trae")}
          onRestart={() => onRestartClient("trae")}
          onImportLocal={() => onImportLocal("trae")}
          onOpenImport={() => onOpenImport("trae")}
          currentBody={activeTrae ? <ActiveTraeSummary account={activeTrae} privacyMode={privacyMode} nowMs={nowMs} /> : null}
          recommended={
            recTrae
              ? {
                  id: recTrae.account.id,
                  label: maskIdentity(recTrae.account.nickname || recTrae.account.email || recTrae.account.userId, privacyMode),
                  tier: (recTrae.account.quota?.planLabel || recTrae.account.planType || "FREE").toUpperCase(),
                  reason: recTrae.reason,
                  switching: busySwitchKey === `trae:${recTrae.account.id}`,
                  onSwitch: () => onSwitchAccount("trae", recTrae.account.id),
                }
              : null
          }
        />

        <PlatformSplitCard
          platform="qoder"
          totalCount={qoderAccounts.length}
          filterScoped={hasTabFilter(qoderFilter)}
          client={clientsByPlatform.get("qoder")}
          refreshing={refreshingAll}
          importing={importingPlatform === "qoder"}
          onOpenAll={() => onSelectPlatform("qoder")}
          onRefresh={() => onRefreshPlatform("qoder")}
          onRestart={() => onRestartClient("qoder")}
          onImportLocal={() => onImportLocal("qoder")}
          onOpenImport={() => onOpenImport("qoder")}
          currentBody={activeQoder ? <ActiveQoderSummary account={activeQoder} privacyMode={privacyMode} nowMs={nowMs} /> : null}
          recommended={
            recQoder
              ? {
                  id: recQoder.account.id,
                  label: maskIdentity(recQoder.account.displayName || recQoder.account.email || recQoder.account.userId, privacyMode),
                  tier: (recQoder.account.quota?.planTag || recQoder.account.planType || "FREE").toUpperCase(),
                  reason: recQoder.reason,
                  switching: busySwitchKey === `qoder:${recQoder.account.id}`,
                  onSwitch: () => onSwitchAccount("qoder", recQoder.account.id),
                }
              : null
          }
        />

        <PlatformSplitCard
          platform="kiro"
          totalCount={kiroAccounts.length}
          filterScoped={hasTabFilter(kiroFilter)}
          client={clientsByPlatform.get("kiro")}
          refreshing={refreshingAll}
          importing={importingPlatform === "kiro"}
          onOpenAll={() => onSelectPlatform("kiro")}
          onRefresh={() => onRefreshPlatform("kiro")}
          onRestart={() => onRestartClient("kiro")}
          onImportLocal={() => onImportLocal("kiro")}
          onOpenImport={() => onOpenImport("kiro")}
          currentBody={activeKiro ? <ActiveKiroSummary account={activeKiro} privacyMode={privacyMode} nowMs={nowMs} /> : null}
          recommended={
            recKiro
              ? {
                  id: recKiro.account.id,
                  label: maskIdentity(recKiro.account.email || recKiro.account.userId, privacyMode),
                  tier: (recKiro.account.quota?.planName || recKiro.account.quota?.planTier || "FREE").toUpperCase(),
                  reason: recKiro.reason,
                  switching: busySwitchKey === `kiro:${recKiro.account.id}`,
                  onSwitch: () => onSwitchAccount("kiro", recKiro.account.id),
                }
              : null
          }
        />

        <PlatformSplitCard
          platform="cursor"
          totalCount={cursorAccounts.length}
          filterScoped={hasTabFilter(cursorFilter)}
          client={clientsByPlatform.get("cursor")}
          refreshing={refreshingAll}
          importing={importingPlatform === "cursor"}
          onOpenAll={() => onSelectPlatform("cursor")}
          onRefresh={() => onRefreshPlatform("cursor")}
          onRestart={() => onRestartClient("cursor")}
          onImportLocal={() => onImportLocal("cursor")}
          onOpenImport={() => onOpenImport("cursor")}
          currentBody={activeCursor ? <ActiveCursorSummary account={activeCursor} privacyMode={privacyMode} nowMs={nowMs} /> : null}
          recommended={
            recCursor
              ? {
                  id: recCursor.account.id,
                  label: maskIdentity(recCursor.account.email || recCursor.account.name || recCursor.account.authId, privacyMode),
                  tier: (recCursor.account.quota?.planLabel || recCursor.account.quota?.planBadge || "FREE").toUpperCase(),
                  reason: recCursor.reason,
                  switching: busySwitchKey === `cursor:${recCursor.account.id}`,
                  onSwitch: () => onSwitchAccount("cursor", recCursor.account.id),
                }
              : null
          }
        />
      </div>
    </div>
  );
};

const StatPill: React.FC<{
  readonly label: string;
  readonly value: string;
  readonly extra?: string;
  readonly tone?: "neutral" | "success" | "warning" | "danger";
}> = ({ label, value, extra, tone = "neutral" }) => {
  const color =
    tone === "success"
      ? "var(--mote-success)"
      : tone === "warning"
        ? "var(--mote-warning)"
        : tone === "danger"
          ? "var(--mote-danger)"
          : "var(--mote-text-primary)";
  return (
    <div className="inline-flex items-baseline gap-1.5">
      <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
        {label}
      </span>
      <span className="font-mono text-[13px] font-bold tabular-nums" style={{ color }}>
        {value}
      </span>
      {extra && (
        <span className="font-mono text-[10px] tabular-nums" style={{ color: "var(--mote-warning)" }}>
          ({extra})
        </span>
      )}
    </div>
  );
};

interface RecommendedCardModel {
  readonly id: string;
  readonly label: string;
  readonly tier: string;
  readonly reason: string;
  readonly switching: boolean;
  readonly onSwitch: () => void;
}

const PlatformSplitCard: React.FC<{
  readonly platform: AIPlatformId;
  readonly totalCount: number;
  readonly filterScoped?: boolean;
  readonly client: PlatformClientStatus | undefined;
  readonly refreshing: boolean;
  readonly importing: boolean;
  readonly currentBody: React.ReactNode | null;
  readonly recommended: RecommendedCardModel | null;
  readonly onOpenAll: () => void;
  readonly onRefresh: () => void;
  readonly onRestart: () => void;
  readonly onImportLocal: () => void;
  readonly onOpenImport: () => void;
}> = ({
  platform,
  totalCount,
  filterScoped = false,
  client,
  refreshing,
  importing,
  currentBody,
  recommended,
  onOpenAll,
  onRefresh,
  onRestart,
  onImportLocal,
  onOpenImport,
}) => {
  const meta = PlatformMetaMap[platform];
  const badge = clientStatusBadge(client);
  const canRestart = Boolean(client && (client.clientExeExists || client.installKind === "msix"));

  return (
    <section
      data-testid={`overview-card-${platform}`}
      className="flex flex-col justify-between gap-3 rounded-[15px] p-4"
      style={{
        backgroundColor: "var(--mote-surface)",
        border: "1px solid var(--mote-border)",
        boxShadow: "var(--mote-shadow-card)",
      }}
    >
      {/* 头部：品牌 + 状态胶囊 + 平台快捷动作 */}
      <div className="flex items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2.5">
          <span
            className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[10px]"
            style={{ backgroundColor: meta.softBg, color: meta.accent }}
          >
            <PlatformLogoIcon platform={platform} size={16} />
          </span>
          <div className="min-w-0">
            <div className="flex items-center gap-1.5">
              <h3 className="truncate text-[14px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                {meta.label}
              </h3>
            </div>
            <div className="mt-0.5 flex items-center gap-1.5" title={badge.detail}>
              <MoteBadge tone={badge.tone} dot>
                {badge.text}
              </MoteBadge>
            </div>
          </div>
        </div>

        <div className="flex shrink-0 items-center gap-1">
          {totalCount > 0 && (
            <MoteIconButton
              size="sm"
              title={`刷新全部 ${meta.label} 配额`}
              aria-label={`刷新 ${meta.label} 配额`}
              disabled={refreshing}
              onClick={onRefresh}
            >
              <RefreshCw size={13} className={refreshing ? "animate-spin" : ""} />
            </MoteIconButton>
          )}
          {canRestart && (
            <MoteIconButton
              size="sm"
              title={`安全重启 ${meta.label} 客户端`}
              aria-label={`重启 ${meta.label}`}
              onClick={onRestart}
            >
              <RotateCw size={13} />
            </MoteIconButton>
          )}
        </div>
      </div>

      {/* 上半区：当前生效账号 */}
      <div
        className="flex flex-1 flex-col gap-2 rounded-[12px] p-3"
        style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
      >
        <div className="flex items-center justify-between gap-2 text-[10px] font-semibold uppercase tracking-wide" style={{ color: "var(--mote-text-tertiary)" }}>
          <span>当前本机账号</span>
          {client?.syncWarning && (
            <span className="inline-flex items-center gap-1 normal-case" style={{ color: "var(--mote-warning)" }}>
              <AlertTriangle size={10} />
              存在同步差异
            </span>
          )}
        </div>
        {currentBody ? (
          currentBody
        ) : (
          <div className="flex flex-1 flex-col items-start justify-center gap-2 py-2">
            <div className="text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
              {totalCount === 0
                ? `尚未导入 ${meta.label} 账号`
                : "本机当前登录态尚未匹配已纳管账号"}
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
              {client?.detected && (
                <MoteButton
                  size="sm"
                  variant="secondary"
                  disabled={importing}
                  icon={importing ? <Loader2 size={12} className="animate-spin" /> : <FolderInput size={12} />}
                  onClick={onImportLocal}
                >
                  读取本机登录态
                </MoteButton>
              )}
              <MoteButton size="sm" variant="ghost" icon={<Plus size={12} />} onClick={onOpenImport}>
                导入 / 添加
              </MoteButton>
            </div>
          </div>
        )}
      </div>

      {/* 下半区：推荐切换最佳备用账号 */}
      <div
        className="flex flex-col gap-2 rounded-[12px] p-3"
        style={{
          backgroundColor: recommended ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
          border: recommended ? "1px solid var(--mote-accent-ring, var(--mote-border))" : "1px dashed var(--mote-border)",
        }}
      >
        <div className="flex items-center justify-between gap-2">
          <span
            className="inline-flex items-center gap-1 text-[10px] font-semibold uppercase tracking-wide"
            style={{ color: recommended ? "var(--mote-accent)" : "var(--mote-text-tertiary)" }}
          >
            <Sparkles size={11} />
            推荐切换
            {filterScoped && (
              <span
                className="rounded px-1 py-0.5 text-[9px] font-medium normal-case"
                style={{ backgroundColor: "var(--mote-surface)", color: "var(--mote-accent)" }}
              >
                按筛选范围
              </span>
            )}
          </span>
          {recommended && <MoteBadge tone={planBadgeTone(recommended.tier)}>{recommended.tier}</MoteBadge>}
        </div>

        {recommended ? (
          <div className="flex items-center justify-between gap-2">
            <div className="min-w-0 flex-1">
              <div className="truncate text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                {recommended.label}
              </div>
              <div className="mt-0.5 truncate font-mono text-[11px] tabular-nums" style={{ color: "var(--mote-text-secondary)" }}>
                {recommended.reason}
              </div>
            </div>
            <MoteButton
              size="sm"
              variant="primary"
              disabled={recommended.switching}
              data-testid={`overview-quick-switch-${platform}`}
              icon={recommended.switching ? <Loader2 size={12} className="animate-spin" /> : <Play size={11} />}
              onClick={recommended.onSwitch}
            >
              一键切换
            </MoteButton>
          </div>
        ) : (
          <div className="flex items-center justify-between gap-2 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            <span>
              {filterScoped
                ? "当前筛选范围内暂无更优备用账号"
                : totalCount <= 1
                  ? "添加更多备用账号即可启用智能推荐"
                  : "当前账号已是可用池内最优余量"}
            </span>
            <button
              type="button"
              onClick={onOpenImport}
              className="shrink-0 font-medium cursor-pointer hover:underline"
              style={{ color: "var(--mote-accent)" }}
            >
              + 添加
            </button>
          </div>
        )}
      </div>

      {/* 底栏：进入完整平台视图 */}
      <button
        type="button"
        data-testid={`overview-enter-${platform}`}
        onClick={onOpenAll}
        className="mote-focus-ring flex items-center justify-between rounded-[9px] px-2.5 py-1.5 text-xs font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
        style={{ color: "var(--mote-text-secondary)" }}
      >
        <span>查看全部账号、多开与守护</span>
        <ArrowRight size={13} style={{ color: "var(--mote-accent)" }} />
      </button>
    </section>
  );
};
