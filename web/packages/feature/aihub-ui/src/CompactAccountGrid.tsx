import React from "react";
import { DndContext, PointerSensor, closestCenter, useSensor, useSensors, type DragEndEvent } from "@dnd-kit/core";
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
  formatCentsUSD,
  formatQoderChannelLabel,
  formatTraeVariantLabel,
  isQoderCNChannel,
  isTraeCNVariant,
  type AIPlatformId,
  type AntigravityAccountRecord,
  type CodexAccountRecord,
  type CursorAccountRecord,
  type KiroAccountRecord,
  type QoderAccountRecord,
  type TraeAccountRecord,
  type WorkBuddyAccountRecord,
} from "./types";
import type { CheckinPlatformId } from "./store";
import { MoteBadge, MoteIconButton, MoteProgressBar } from "@mote/core-design-system";
import {
  PlatformLogoIcon,
  PlatformMetaMap,
  formatAntigravityTier,
  formatCredits,
  maskIdentity,
  planBadgeTone,
  quotaTone,
} from "./platformMeta";
import { formatLiveQuotaTooltip, getEffectiveAntigravityQuota, getEffectiveCodexQuota } from "./quotaEffective";
import { AccountOverflowMenu } from "./cards/AccountCardFooter";
import { AntigravityCliActionButton } from "./cards/AntigravityCliActionButton";
import { resolveAntigravityAlertAction, type AntigravityAlertAction } from "./cards/antigravityErrorAction";

interface CompactItem {
  readonly platform: AIPlatformId;
  readonly id: string;
  readonly title: string;
  readonly rawIdentity: string;
  readonly planLabel: string;
  readonly isActive: boolean;
  readonly chips: readonly { readonly label: string; readonly pct: number; readonly hint?: string; readonly tooltip?: string }[];
  readonly creditsText?: string;
  readonly warning?: string;
  readonly cliAction?: Extract<AntigravityAlertAction, { readonly kind: "install_cli" | "refresh" }> | null;
  readonly canRefresh: boolean;
  readonly canCheckin?: boolean;
  readonly checkedInToday?: boolean;
}

export interface CompactAccountGridProps {
  readonly singlePlatform: AIPlatformId | null;
  readonly canDragSort?: boolean;
  readonly codexAccounts: readonly CodexAccountRecord[];
  readonly antigravityAccounts: readonly AntigravityAccountRecord[];
  readonly workBuddyAccounts: readonly WorkBuddyAccountRecord[];
  readonly traeAccounts?: readonly TraeAccountRecord[];
  readonly qoderAccounts?: readonly QoderAccountRecord[];
  readonly kiroAccounts?: readonly KiroAccountRecord[];
  readonly cursorAccounts?: readonly CursorAccountRecord[];
  readonly activeIds: Readonly<Record<string, string>>;
  readonly selectedKeys: ReadonlySet<string>;
  readonly busyRefreshKey: string | null;
  readonly busySwitchKey: string | null;
  readonly busyCheckinId: string | null;
  readonly privacyMode: boolean;
  readonly restartOnSwitch?: boolean;
  readonly nowMs: number;
  readonly agyCliInstalling?: boolean;
  readonly agyCliReady?: boolean;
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
  readonly onInstallAgyCli?: () => void;
}

export const CompactAccountGrid: React.FC<CompactAccountGridProps> = ({
  singlePlatform,
  canDragSort = false,
  codexAccounts,
  antigravityAccounts,
  workBuddyAccounts,
  traeAccounts = [],
  qoderAccounts = [],
  kiroAccounts = [],
  cursorAccounts = [],
  activeIds,
  selectedKeys,
  busyRefreshKey,
  busySwitchKey,
  busyCheckinId,
  privacyMode,
  restartOnSwitch = true,
  nowMs,
  agyCliInstalling = false,
  agyCliReady = false,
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
  onInstallAgyCli,
}) => {
  const items: CompactItem[] = [];

  for (const a of codexAccounts) {
    const eff = getEffectiveCodexQuota(a.quota, nowMs);
    const chips: { label: string; pct: number; hint?: string; tooltip?: string }[] = [];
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
    items.push({
      platform: "codex",
      id: a.id,
      title: maskIdentity(a.displayName || a.email, privacyMode),
      rawIdentity: a.email || a.displayName || a.id,
      planLabel: (a.planType || (a.authMode === "apikey" ? "API KEY" : "CHATGPT")).toUpperCase(),
      isActive: activeIds.codex === a.id,
      chips,
      creditsText: a.authMode === "apikey" ? `API Key ${a.apiKeyMasked || ""}` : undefined,
      warning: a.disabled ? a.disabledReason || "已失效" : a.requiresReauth ? a.reauthReason || "需授权" : a.quotaError,
      canRefresh: a.authMode !== "apikey",
    });
  }

  for (const a of antigravityAccounts) {
    const eff = getEffectiveAntigravityQuota(a.quota?.buckets, nowMs);
    const chips = eff.buckets.slice(0, 3).map(({ bucket, effective }) => ({
      label: bucket.label.replace(/\s*·\s*/g, " "),
      pct: effective.percentage,
      hint: effective.resetLabel,
      tooltip: formatLiveQuotaTooltip(effective.live),
    }));
    const rawAction = resolveAntigravityAlertAction(a, {
      agyCliReady,
      agyCliInstalling,
      hasInstallHandler: Boolean(onInstallAgyCli),
    });
    items.push({
      platform: "antigravity",
      id: a.id,
      title: maskIdentity(a.email || a.displayName, privacyMode),
      rawIdentity: a.email || a.displayName || a.id,
      planLabel: formatAntigravityTier(a.quota?.subscriptionTier),
      isActive: activeIds.antigravity === a.id,
      chips,
      warning: a.disabled
        ? a.disabledReason || "已失效"
        : a.requiresReauth || a.quota?.isForbidden
          ? a.quotaError || "需验证"
          : a.quotaError,
      cliAction: rawAction && rawAction.kind !== "reauth" ? rawAction : null,
      canRefresh: !a.pendingOAuth,
    });
  }

  for (const a of workBuddyAccounts) {
    const q = a.quota;
    const creditsText = q?.unlimited
      ? "无限制"
      : q?.hasTotalLeft
        ? `${formatCredits(q.totalLeft)} 积分${q.expiring24h > 0 ? ` · 临期 ${formatCredits(q.expiring24h)}` : ""}`
        : "待刷新";
    items.push({
      platform: "workbuddy",
      id: a.id,
      title: maskIdentity(a.nickname || a.email || a.uid, privacyMode),
      rawIdentity: a.email || a.uid || a.nickname || a.id,
      planLabel: q?.planLabel || "待刷新",
      isActive: activeIds.workbuddy === a.id,
      chips: [],
      creditsText,
      warning: a.requiresReauth ? a.reauthReason || "需重登" : a.quotaError,
      canRefresh: true,
      canCheckin: true,
      checkedInToday: a.checkin?.checkedInToday,
    });
  }

  for (const a of traeAccounts) {
    const q = a.quota;
    const vLabel = formatTraeVariantLabel(a.variant);
    const chips = q?.hasUsage ? [{ label: vLabel, pct: q.creditsUnlimited ? 100 : q.remainingPercent }] : [];
    items.push({
      platform: "trae",
      id: a.id,
      title: maskIdentity(a.nickname || a.email || a.userId, privacyMode),
      rawIdentity: a.email || a.userId || a.nickname || a.id,
      planLabel: (q?.planLabel || a.planType || vLabel).toUpperCase(),
      isActive: activeIds.trae === a.id,
      chips,
      creditsText: q?.creditsUnlimited ? `${vLabel} · 无限制` : `${vLabel} · 待刷新`,
      warning: a.requiresReauth ? a.reauthReason || "需重登" : a.quotaError,
      canRefresh: true,
      canCheckin: isTraeCNVariant(a.variant),
      checkedInToday: a.checkin?.checkedInToday,
    });
  }

  for (const a of qoderAccounts) {
    const q = a.quota;
    const chLabel = formatQoderChannelLabel(a.channel);
    const chips = q?.hasUsage ? [{ label: chLabel, pct: q.remainingPercent }] : [];
    items.push({
      platform: "qoder",
      id: a.id,
      title: maskIdentity(a.displayName || a.email || a.userId, privacyMode),
      rawIdentity: a.email || a.userId || a.displayName || a.id,
      planLabel: (q?.planTag || a.planType || chLabel).toUpperCase(),
      isActive: activeIds.qoder === a.id,
      chips,
      creditsText: `${chLabel} · 待刷新`,
      warning: a.requiresReauth ? a.reauthReason || "需重登" : a.quotaError,
      canRefresh: true,
      canCheckin: isQoderCNChannel(a.channel),
      checkedInToday: a.checkin?.checkedInToday,
    });
  }

  for (const a of kiroAccounts) {
    const q = a.quota;
    const chips = q?.hasCredits
      ? [{ label: "Credits", pct: q.remainingPercent, hint: `${formatCredits(q.creditsRemaining)}/${formatCredits(q.creditsTotal)}` }]
      : [];
    items.push({
      platform: "kiro",
      id: a.id,
      title: maskIdentity(a.email || a.userId, privacyMode),
      rawIdentity: a.email || a.userId || a.id,
      planLabel: (q?.planName || q?.planTier || "FREE").toUpperCase(),
      isActive: activeIds.kiro === a.id,
      chips,
      creditsText: a.isBanned ? "已暂停" : "待刷新",
      warning: a.isBanned ? a.statusReason || "账号已暂停" : a.requiresReauth ? a.reauthReason || "需重登" : a.quotaError,
      canRefresh: true,
    });
  }

  for (const a of cursorAccounts) {
    const q = a.quota;
    const chips = q?.hasUsage
      ? [{ label: q.allowancePeriod === "weekly" ? "周额度" : "月额度", pct: q.isUnlimited ? 100 : q.remainingPercent }]
      : [];
    const walletStr = q?.credits?.balanceCents !== undefined ? `钱包 ${formatCentsUSD(q.credits.balanceCents)}` : undefined;
    items.push({
      platform: "cursor",
      id: a.id,
      title: maskIdentity(a.email || a.name || a.authId, privacyMode),
      rawIdentity: a.email || a.name || a.authId || a.id,
      planLabel: (q?.planLabel || q?.planBadge || a.membershipType || "FREE").toUpperCase(),
      isActive: activeIds.cursor === a.id,
      chips,
      creditsText: q?.isUnlimited ? walletStr || "无限制" : walletStr || "待刷新",
      warning: a.isBanned ? a.statusReason || "账号受限" : a.requiresReauth ? a.reauthReason || "需重登" : a.quotaError,
      canRefresh: true,
    });
  }

  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 6 } }));
  const sortableEnabled = Boolean(canDragSort && singlePlatform && onReorder);

  const gridBody = (
    <div
      data-testid="aihub-compact-grid"
      className="grid gap-2"
      style={{ gridTemplateColumns: "repeat(auto-fill, minmax(238px, 1fr))" }}
    >
      {items.map((item) => {
        const key = `${item.platform}:${item.id}`;
        const meta = PlatformMetaMap[item.platform];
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
            {/* 头部：勾选 + 标识 + 等级 */}
            <div className="flex items-center justify-between gap-1.5">
              <div className="flex min-w-0 items-center gap-1.5">
                <input
                  type="checkbox"
                  checked={checked}
                  aria-label={`选择 ${item.title}`}
                  onChange={() => onToggleSelect(item.platform, item.id)}
                  className="h-3.5 w-3.5 shrink-0 cursor-pointer accent-[var(--mote-accent)]"
                />
                {!singlePlatform && (
                  <span
                    className="flex h-4 w-4 shrink-0 items-center justify-center rounded-[5px]"
                    style={{ backgroundColor: meta.softBg, color: meta.accent }}
                  >
                    <PlatformLogoIcon platform={item.platform} size={10} />
                  </span>
                )}
                <span
                  title={item.title}
                  className="truncate text-[12px] font-semibold select-text"
                  style={{ color: "var(--mote-text-primary)" }}
                >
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

            {/* 配额芯片区 */}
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
                {item.cliAction && (
                  <AntigravityCliActionButton
                    action={item.cliAction}
                    testIdPrefix="compact"
                    accountId={item.id}
                    isRefreshing={refreshing}
                    onInstall={onInstallAgyCli}
                    onRefresh={() => onRefresh(item.platform, item.id)}
                  />
                )}
              </div>
            )}

            {/* 紧凑底栏操作 */}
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
                    borderLeft: item.isActive ? "1px solid var(--mote-accent-ring)" : "1px solid rgba(255,255,255,0.22)",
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
                            if (onCheckinPlatform && (item.platform === "workbuddy" || item.platform === "trae" || item.platform === "qoder")) {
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
