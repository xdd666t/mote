import React, { useEffect, useMemo, useState } from "react";
import {
  Check,
  ExternalLink,
  Loader2,
  Play,
  RefreshCw,
  Sparkles,
  X,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { useObserveState, useScopedViewModel } from "@mote/core-foundation";
import { MoteBadge, MoteButton } from "@mote/core-design-system";
import type { AIPlatformId } from "../types";
import { AIHubViewModel } from "../AIHubViewModel";
import {
  pickRecommendedAntigravity,
  pickRecommendedCodex,
  pickRecommendedCursor,
  pickRecommendedKiro,
  pickRecommendedQoder,
  pickRecommendedTrae,
  pickRecommendedWorkBuddy,
} from "../accountRecommendations";
import {
  PlatformLogoIcon,
  PlatformMetaMap,
  formatCredits,
  maskIdentity,
  planBadgeTone,
} from "../platformMeta";
import { getEffectiveAntigravityQuota, getEffectiveCodexQuota } from "../quotaEffective";
import {
  EmptyFloatingBody,
  FloatingAGBody,
  FloatingCodexBody,
  FloatingCursorBody,
  FloatingKiroBody,
  FloatingQoderBody,
  FloatingTraeBody,
  FloatingWBBody,
} from "../floating/FloatingCardBody";

interface PopoverAccountRow {
  readonly id: string;
  readonly label: string;
  readonly plan?: string;
  readonly quotaSummary: string;
  readonly pct: number | null;
  readonly active: boolean;
}

const ALL_PLATFORMS: readonly { readonly id: AIPlatformId; readonly short: string }[] = [
  { id: "codex", short: "Codex" },
  { id: "antigravity", short: "AG" },
  { id: "workbuddy", short: "WB" },
  { id: "trae", short: "Trae" },
  { id: "qoder", short: "Qoder" },
  { id: "kiro", short: "Kiro" },
  { id: "cursor", short: "Cursor" },
];

function readInitialPlatform(): AIPlatformId {
  if (typeof window === "undefined") return "codex";
  const raw = new URLSearchParams(window.location.search).get("platform")?.toLowerCase();
  if (raw && ALL_PLATFORMS.some((p) => p.id === raw)) {
    return raw as AIPlatformId;
  }
  return "codex";
}

function quotaToneColor(pct: number | null): string {
  if (pct === null) return "var(--mote-text-secondary)";
  if (pct < 20) return "#DC2626";
  if (pct < 45) return "#D97706";
  return "#059669";
}

export const TaskbarQuickSwitcherPopover: React.FC = () => {
  const env = useAppEnvironment();
  const vm = useScopedViewModel(() => new AIHubViewModel(env));
  const state = useObserveState(vm.state);
  const [platform, setPlatform] = useState<AIPlatformId>(readInitialPlatform);
  const [nowMs, setNowMs] = useState(() => Date.now());
  const [userPickedPlatform, setUserPickedPlatform] = useState(false);

  useEffect(() => {
    const timer = setInterval(() => setNowMs(Date.now()), 30_000);
    const onKeyDown = (ev: KeyboardEvent) => {
      if (ev.key === "Escape") {
        window.close();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    const unsubPlatform = env.backend.subscribe("aihub.popoverPlatform", (raw) => {
      const p = (raw as { platform?: string } | null)?.platform?.toLowerCase();
      if (p && ALL_PLATFORMS.some((item) => item.id === p)) {
        setUserPickedPlatform(true);
        setPlatform(p as AIPlatformId);
      }
    });
    return () => {
      clearInterval(timer);
      window.removeEventListener("keydown", onKeyDown);
      unsubPlatform();
    };
  }, [env]);

  const snap = state.snapshot;
  const privacy = snap?.settings.privacyMode ?? false;
  const activeIds = snap?.activeAccountIds ?? {};

  const platformCounts = useMemo<Record<AIPlatformId, number>>(
    () => ({
      codex: snap?.codexAccounts.length ?? 0,
      antigravity: snap?.antigravityAccounts.length ?? 0,
      workbuddy: snap?.workBuddyAccounts.length ?? 0,
      trae: snap?.traeAccounts?.length ?? 0,
      qoder: snap?.qoderAccounts?.length ?? 0,
      kiro: snap?.kiroAccounts?.length ?? 0,
      cursor: snap?.cursorAccounts?.length ?? 0,
    }),
    [snap],
  );

  // 若初始默认平台无账号，自动定位到第一个有账号的平台
  useEffect(() => {
    if (!snap || userPickedPlatform) return;
    if (platformCounts[platform] > 0) return;
    const firstNonEmpty = ALL_PLATFORMS.find((p) => platformCounts[p.id] > 0);
    if (firstNonEmpty) {
      setPlatform(firstNonEmpty.id);
    }
  }, [snap, platform, platformCounts, userPickedPlatform]);

  const visibleTabs = useMemo(() => {
    const populated = ALL_PLATFORMS.filter((p) => platformCounts[p.id] > 0);
    return populated.length > 0 ? populated : ALL_PLATFORMS.slice(0, 4);
  }, [platformCounts]);

  const meta = PlatformMetaMap[platform];
  const activeCodex = snap?.codexAccounts.find((a) => a.id === activeIds.codex);
  const activeAG = snap?.antigravityAccounts.find((a) => a.id === activeIds.antigravity);
  const activeWB = snap?.workBuddyAccounts.find((a) => a.id === activeIds.workbuddy);
  const activeTrae = (snap?.traeAccounts ?? []).find((a) => a.id === activeIds.trae);
  const activeQoder = (snap?.qoderAccounts ?? []).find((a) => a.id === activeIds.qoder);
  const activeKiro = (snap?.kiroAccounts ?? []).find((a) => a.id === activeIds.kiro);
  const activeCursor = (snap?.cursorAccounts ?? []).find((a) => a.id === activeIds.cursor);

  const recInfo = useMemo(() => {
    if (!snap) return null;
    switch (platform) {
      case "codex": {
        const rec = pickRecommendedCodex(snap.codexAccounts, activeCodex?.id, nowMs);
        return rec && { id: rec.account.id, label: maskIdentity(rec.account.displayName || rec.account.email, privacy), reason: rec.reason };
      }
      case "antigravity": {
        const rec = pickRecommendedAntigravity(snap.antigravityAccounts, activeAG?.id, nowMs);
        return rec && { id: rec.account.id, label: maskIdentity(rec.account.email || rec.account.displayName, privacy), reason: rec.reason };
      }
      case "workbuddy": {
        const rec = pickRecommendedWorkBuddy(snap.workBuddyAccounts, activeWB?.id);
        return rec && { id: rec.account.id, label: maskIdentity(rec.account.nickname || rec.account.email || rec.account.uid, privacy), reason: rec.reason };
      }
      case "trae": {
        const rec = pickRecommendedTrae(snap.traeAccounts ?? [], activeTrae?.id);
        return rec && { id: rec.account.id, label: maskIdentity(rec.account.nickname || rec.account.email || rec.account.userId, privacy), reason: rec.reason };
      }
      case "qoder": {
        const rec = pickRecommendedQoder(snap.qoderAccounts ?? [], activeQoder?.id);
        return rec && { id: rec.account.id, label: maskIdentity(rec.account.displayName || rec.account.email || rec.account.userId, privacy), reason: rec.reason };
      }
      case "kiro": {
        const rec = pickRecommendedKiro(snap.kiroAccounts ?? [], activeKiro?.id);
        return rec && { id: rec.account.id, label: maskIdentity(rec.account.email || rec.account.userId, privacy), reason: rec.reason };
      }
      case "cursor": {
        const rec = pickRecommendedCursor(snap.cursorAccounts ?? [], activeCursor?.id);
        return rec && { id: rec.account.id, label: maskIdentity(rec.account.email || rec.account.name || rec.account.authId, privacy), reason: rec.reason };
      }
    }
  }, [snap, platform, activeCodex, activeAG, activeWB, activeTrae, activeQoder, activeKiro, activeCursor, nowMs, privacy]);

  const accountRows = useMemo<PopoverAccountRow[]>(() => {
    if (!snap) return [];
    const curId = activeIds[platform] ?? "";
    const rows: PopoverAccountRow[] = [];
    switch (platform) {
      case "codex":
        for (const a of snap.codexAccounts) {
          const eff = getEffectiveCodexQuota(a.quota, nowMs);
          const summary =
            a.authMode === "apikey"
              ? "API Key"
              : eff
                ? [eff.hourly && `5h ${eff.hourly.percentage}%`, eff.weekly && `7d ${eff.weekly.percentage}%`]
                    .filter(Boolean)
                    .join(" · ")
                : "待刷新";
          rows.push({
            id: a.id,
            label: maskIdentity(a.displayName || a.email, privacy),
            plan: (a.planType || (a.authMode === "apikey" ? "API" : "")).toUpperCase(),
            quotaSummary: summary,
            pct: eff?.hourly?.percentage ?? eff?.weekly?.percentage ?? null,
            active: a.id === curId,
          });
        }
        break;
      case "antigravity":
        for (const a of snap.antigravityAccounts) {
          const eff = getEffectiveAntigravityQuota(a.quota?.buckets, nowMs);
          let min5h: number | null = null;
          let minWk: number | null = null;
          for (const b of eff.buckets) {
            const k = `${b.bucket.key} ${b.bucket.label}`.toLowerCase();
            if (k.includes("5h")) {
              min5h = min5h === null ? b.effective.percentage : Math.min(min5h, b.effective.percentage);
            } else if (k.includes("weekly") || k.includes("7d")) {
              minWk = minWk === null ? b.effective.percentage : Math.min(minWk, b.effective.percentage);
            }
          }
          const minPct = eff.buckets.length > 0 ? Math.min(...eff.buckets.map((b) => b.effective.percentage)) : null;
          const summary =
            min5h !== null || minWk !== null
              ? [min5h !== null && `5h ${min5h}%`, minWk !== null && `7d ${minWk}%`].filter(Boolean).join(" · ")
              : minPct !== null
                ? `余 ${minPct}%`
                : "待刷新";
          rows.push({
            id: a.id,
            label: maskIdentity(a.email || a.displayName, privacy),
            plan: (a.quota?.subscriptionTier || "").toUpperCase(),
            quotaSummary: summary,
            pct: min5h ?? minPct,
            active: a.id === curId,
          });
        }
        break;
      case "workbuddy":
        for (const a of snap.workBuddyAccounts) {
          const q = a.quota;
          rows.push({
            id: a.id,
            label: maskIdentity(a.nickname || a.email || a.uid, privacy),
            plan: q?.planLabel,
            quotaSummary: q?.unlimited ? "无限" : q?.hasTotalLeft ? `${formatCredits(q.totalLeft)} 积分` : "待刷新",
            pct: q?.unlimited ? 100 : q?.hasTotalLeft ? (q.totalLeft < 50 ? 15 : 85) : null,
            active: a.id === curId,
          });
        }
        break;
      case "trae":
        for (const a of snap.traeAccounts ?? []) {
          const q = a.quota;
          rows.push({
            id: a.id,
            label: maskIdentity(a.nickname || a.email || a.userId, privacy),
            plan: (q?.planLabel || a.planType || "").toUpperCase(),
            quotaSummary: q?.creditsUnlimited ? "无限" : q?.hasUsage ? `余 ${q.remainingPercent}%` : "待刷新",
            pct: q?.creditsUnlimited ? 100 : q?.hasUsage ? q.remainingPercent : null,
            active: a.id === curId,
          });
        }
        break;
      case "qoder":
        for (const a of snap.qoderAccounts ?? []) {
          const q = a.quota;
          rows.push({
            id: a.id,
            label: maskIdentity(a.displayName || a.email || a.userId, privacy),
            plan: (q?.planTag || a.planType || "").toUpperCase(),
            quotaSummary: q?.hasUsage ? `余 ${q.remainingPercent}%` : "待刷新",
            pct: q?.hasUsage ? q.remainingPercent : null,
            active: a.id === curId,
          });
        }
        break;
      case "kiro":
        for (const a of snap.kiroAccounts ?? []) {
          const q = a.quota;
          rows.push({
            id: a.id,
            label: maskIdentity(a.email || a.userId, privacy),
            quotaSummary: q?.hasCredits ? `余 ${q.remainingPercent}%` : "待刷新",
            pct: q?.hasCredits ? q.remainingPercent : null,
            active: a.id === curId,
          });
        }
        break;
      case "cursor":
        for (const a of snap.cursorAccounts ?? []) {
          const q = a.quota;
          rows.push({
            id: a.id,
            label: maskIdentity(a.email || a.name || a.authId, privacy),
            quotaSummary: q?.isUnlimited ? "无限" : q?.hasUsage ? `余 ${q.remainingPercent}%` : "待刷新",
            pct: q?.isUnlimited ? 100 : q?.hasUsage ? q.remainingPercent : null,
            active: a.id === curId,
          });
        }
        break;
    }
    return rows.sort((a, b) => Number(b.active) - Number(a.active) || (b.pct ?? -1) - (a.pct ?? -1));
  }, [snap, platform, activeIds, nowMs, privacy]);

  const switchingRec = recInfo ? state.busySwitchKey === `${platform}:${recInfo.id}` : false;
  const refreshing = Boolean(state.refreshingAll);

  return (
    <div
      data-testid="taskbar-quick-switcher-popover"
      className="flex h-screen w-screen flex-col overflow-hidden select-none"
      style={{
        backgroundColor: "var(--mote-bg-canvas)",
        color: "var(--mote-text-primary)",
        border: "1px solid var(--mote-border)",
      }}
    >
      {/* 顶栏：品牌标识 + 刷新 / 打开主窗 / 关闭 */}
      <div
        className="flex shrink-0 items-center justify-between px-3 py-2"
        style={{ borderBottom: "1px solid var(--mote-border)" }}
      >
        <div className="flex items-center gap-2">
          <PlatformLogoIcon platform={platform} size={15} />
          <span className="text-[12.5px] font-semibold">{meta.label}</span>
          <MoteBadge tone="neutral">{platformCounts[platform]} 账号</MoteBadge>
        </div>
        <div className="flex items-center gap-1">
          <button
            type="button"
            title="刷新当前平台配额"
            disabled={refreshing}
            onClick={() => void vm.refreshAll(platform)}
            className="inline-flex h-6 w-6 items-center justify-center rounded-[6px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)] disabled:opacity-45"
            style={{ color: "var(--mote-text-secondary)" }}
          >
            <RefreshCw size={12} className={refreshing ? "animate-spin" : ""} />
          </button>
          <button
            type="button"
            title="打开 AIHub 主界面"
            onClick={() => void env.backend.call("aihub.focusMainWindow", {}).catch(() => {})}
            className="inline-flex h-6 w-6 items-center justify-center rounded-[6px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
            style={{ color: "var(--mote-text-secondary)" }}
          >
            <ExternalLink size={12} />
          </button>
          <button
            type="button"
            title="收起 (Esc)"
            onClick={() => window.close()}
            className="inline-flex h-6 w-6 items-center justify-center rounded-[6px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
            style={{ color: "var(--mote-text-secondary)" }}
          >
            <X size={12} />
          </button>
        </div>
      </div>

      {/* 平台胶囊切换条 */}
      <div
        className="flex shrink-0 items-center gap-1 overflow-x-auto px-2.5 py-2"
        style={{ borderBottom: "1px solid var(--mote-border)" }}
      >
        {visibleTabs.map((tab) => {
          const active = tab.id === platform;
          return (
            <button
              key={tab.id}
              type="button"
              data-testid={`popover-tab-${tab.id}`}
              onClick={() => {
                setUserPickedPlatform(true);
                setPlatform(tab.id);
                void env.backend.call("aihub.selectTaskbarPlatform", { platform: tab.id }).catch(() => {});
              }}
              className="inline-flex shrink-0 items-center gap-1 rounded-[7px] px-2 py-1 text-[11px] font-medium cursor-pointer transition-all"
              style={{
                backgroundColor: active ? "var(--mote-accent-soft)" : "transparent",
                color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                border: active ? "1px solid var(--mote-accent)" : "1px solid transparent",
              }}
            >
              <PlatformLogoIcon platform={tab.id} size={11} />
              <span>{tab.short}</span>
            </button>
          );
        })}
      </div>

      {/* 主体：当前活跃配额大卡 + 一键推荐切号 + 全账号单击切换列表 */}
      <div className="flex min-h-0 flex-1 flex-col gap-2.5 overflow-y-auto p-3">
        <div
          className="flex flex-col gap-2 rounded-[11px] p-2.5"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          {platform === "codex" &&
            (activeCodex ? (
              <FloatingCodexBody account={activeCodex} privacy={privacy} nowMs={nowMs} />
            ) : (
              <EmptyFloatingBody label="暂无激活的 Codex 账号" />
            ))}
          {platform === "antigravity" &&
            (activeAG ? (
              <FloatingAGBody account={activeAG} privacy={privacy} nowMs={nowMs} />
            ) : (
              <EmptyFloatingBody label="暂无激活的 Antigravity 账号" />
            ))}
          {platform === "workbuddy" &&
            (activeWB ? (
              <FloatingWBBody account={activeWB} privacy={privacy} />
            ) : (
              <EmptyFloatingBody label="暂无激活的 WorkBuddy 账号" />
            ))}
          {platform === "trae" &&
            (activeTrae ? (
              <FloatingTraeBody account={activeTrae} privacy={privacy} nowMs={nowMs} />
            ) : (
              <EmptyFloatingBody label="暂无激活的 Trae 账号" />
            ))}
          {platform === "qoder" &&
            (activeQoder ? (
              <FloatingQoderBody account={activeQoder} privacy={privacy} nowMs={nowMs} />
            ) : (
              <EmptyFloatingBody label="暂无激活的 Qoder 账号" />
            ))}
          {platform === "kiro" &&
            (activeKiro ? (
              <FloatingKiroBody account={activeKiro} privacy={privacy} nowMs={nowMs} />
            ) : (
              <EmptyFloatingBody label="暂无激活的 Kiro 账号" />
            ))}
          {platform === "cursor" &&
            (activeCursor ? (
              <FloatingCursorBody account={activeCursor} privacy={privacy} nowMs={nowMs} />
            ) : (
              <EmptyFloatingBody label="暂无激活的 Cursor 账号" />
            ))}
        </div>

        {/* 一键推荐切号条 */}
        {recInfo && (
          <div
            className="flex items-center justify-between gap-2 rounded-[10px] px-2.5 py-2"
            style={{
              backgroundColor: "var(--mote-accent-soft)",
              border: "1px solid var(--mote-accent)",
            }}
          >
            <div className="min-w-0 flex-1">
              <div className="flex items-center gap-1 text-[10px] font-semibold" style={{ color: "var(--mote-accent)" }}>
                <Sparkles size={10} />
                <span>一键切换推荐账号</span>
              </div>
              <div className="truncate text-[11.5px] font-semibold">{recInfo.label}</div>
              <div className="truncate font-mono text-[10px]" style={{ color: "var(--mote-text-secondary)" }}>
                {recInfo.reason}
              </div>
            </div>
            <MoteButton
              size="sm"
              variant="primary"
              disabled={switchingRec}
              icon={switchingRec ? <Loader2 size={11} className="animate-spin" /> : <Play size={10} />}
              onClick={() => void vm.switchAccount(platform, recInfo.id, { trigger: "floating" })}
            >
              切号
            </MoteButton>
          </div>
        )}

        {/* 快捷账号列表（单击直切） */}
        <div className="flex flex-col gap-1">
          <div className="flex items-center justify-between px-0.5 text-[10.5px] font-medium" style={{ color: "var(--mote-text-tertiary)" }}>
            <span>点击账号立即切换</span>
            <span>{accountRows.length} 个</span>
          </div>
          {accountRows.length === 0 ? (
            <div
              className="rounded-[9px] py-4 text-center text-[11px]"
              style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-tertiary)" }}
            >
              尚未添加该平台账号
            </div>
          ) : (
            accountRows.map((row) => {
              const busy = state.busySwitchKey === `${platform}:${row.id}`;
              return (
                <button
                  key={row.id}
                  type="button"
                  data-testid={`popover-account-${row.id}`}
                  disabled={busy || row.active}
                  onClick={() => void vm.switchAccount(platform, row.id, { trigger: "floating" })}
                  className="flex w-full items-center justify-between gap-2 rounded-[9px] px-2.5 py-2 text-left cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)] disabled:cursor-default"
                  style={{
                    backgroundColor: row.active ? "var(--mote-surface-subtle)" : "transparent",
                    border: row.active ? "1px solid var(--mote-border)" : "1px solid transparent",
                  }}
                >
                  <div className="flex min-w-0 items-center gap-2">
                    <span
                      className="inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-full"
                      style={{
                        backgroundColor: row.active ? "rgba(16,185,129,0.16)" : "var(--mote-surface-subtle)",
                        color: row.active ? "#059669" : "var(--mote-text-tertiary)",
                      }}
                    >
                      {busy ? <Loader2 size={10} className="animate-spin" /> : row.active ? <Check size={10} strokeWidth={2.8} /> : <Play size={8} />}
                    </span>
                    <div className="min-w-0">
                      <div className="flex items-center gap-1.5">
                        <span className="truncate text-[11.5px] font-medium">{row.label}</span>
                        {row.plan && <MoteBadge tone={planBadgeTone(row.plan)}>{row.plan}</MoteBadge>}
                      </div>
                    </div>
                  </div>
                  <span
                    className="shrink-0 font-mono text-[10.5px] font-semibold tabular-nums"
                    style={{ color: quotaToneColor(row.pct) }}
                  >
                    {row.quotaSummary}
                  </span>
                </button>
              );
            })
          )}
        </div>
      </div>
    </div>
  );
};
