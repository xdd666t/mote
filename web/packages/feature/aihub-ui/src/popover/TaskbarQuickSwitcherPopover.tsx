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
import { resolvePlatformQuickView, useTraceSyncOnWindowActivate } from "../platformScopedSelection";
import {
  PlatformLogoIcon,
  PlatformMetaMap,
  planBadgeTone,
} from "../platformMeta";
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

  useTraceSyncOnWindowActivate(env.traceManager);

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
      if (typeof env.traceManager.hydrateFromBackend === "function") {
        void env.traceManager.hydrateFromBackend();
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

  const platformTabFilter = state.getTabFilterState(platform);
  const quickView = useMemo(
    () =>
      resolvePlatformQuickView(snap, platform, {
        tabFilter: platformTabFilter,
        currentFirst: state.currentFirst,
        privacyMode: privacy,
        nowMs,
      }),
    [snap, platform, platformTabFilter, state.currentFirst, privacy, nowMs],
  );
  const recInfo = quickView.recommended;
  const accountRows = quickView.accountRows;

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
          <MoteBadge tone="neutral">
            {quickView.filterScoped ? `${quickView.scopedCount}/${quickView.totalCount}` : `${quickView.totalCount}`} 账号
          </MoteBadge>
        </div>
        <div className="flex items-center gap-1">
          <button
            type="button"
            title="刷新当前平台配额（先按序刷新可见账号）"
            disabled={refreshing}
            onClick={() => void vm.refreshAll(platform, true, quickView.visibleKeys)}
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

        {/* 一键推荐切号条（与主窗总览 & 悬浮小窗完全同源） */}
        {recInfo ? (
          <div
            data-testid="popover-recommended-card"
            className="flex items-center justify-between gap-2 rounded-[10px] px-2.5 py-2"
            style={{
              backgroundColor: "var(--mote-accent-soft)",
              border: "1px solid var(--mote-accent-ring, var(--mote-accent))",
            }}
          >
            <div className="min-w-0 flex-1">
              <div className="flex items-center gap-1.5 text-[10px] font-semibold" style={{ color: "var(--mote-accent)" }}>
                <Sparkles size={10} />
                <span>推荐切换</span>
                {quickView.filterScoped && (
                  <span
                    className="rounded px-1 py-[1px] text-[9px] font-medium"
                    style={{ backgroundColor: "var(--mote-surface)", color: "var(--mote-accent)" }}
                  >
                    按筛选范围
                  </span>
                )}
              </div>
              <div className="mt-0.5 flex items-center gap-1.5">
                <span className="truncate text-[11.5px] font-semibold">{recInfo.label}</span>
                {recInfo.tier && <MoteBadge tone={planBadgeTone(recInfo.tier)}>{recInfo.tier}</MoteBadge>}
              </div>
              <div className="truncate font-mono text-[10px]" style={{ color: "var(--mote-text-secondary)" }}>
                {recInfo.reason}
              </div>
            </div>
            <MoteButton
              size="sm"
              variant="primary"
              data-testid="popover-switch-recommended"
              disabled={switchingRec}
              icon={switchingRec ? <Loader2 size={11} className="animate-spin" /> : <Play size={10} />}
              onClick={() => void vm.switchAccount(platform, recInfo.id, { trigger: "floating" })}
            >
              切号
            </MoteButton>
          </div>
        ) : quickView.totalCount > 0 ? (
          <div
            data-testid="popover-recommended-empty"
            className="rounded-[10px] px-2.5 py-1.5 text-center text-[10.5px]"
            style={{
              backgroundColor: "var(--mote-surface-subtle)",
              border: "1px dashed var(--mote-border)",
              color: "var(--mote-text-tertiary)",
            }}
          >
            {quickView.emptyRecommendationHint}
          </div>
        ) : null}

        {/* 快捷账号列表（单击直切，严格遵循主窗筛选与排序） */}
        <div className="flex flex-col gap-1">
          <div className="flex items-center justify-between px-0.5 text-[10.5px] font-medium" style={{ color: "var(--mote-text-tertiary)" }}>
            <span className="inline-flex items-center gap-1">
              <span>点击账号立即切换</span>
              {quickView.filterScoped && (
                <span
                  className="rounded px-1 py-[0.5px] text-[9.5px]"
                  style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
                >
                  已筛选
                </span>
              )}
            </span>
            <span className="font-mono tabular-nums">
              {quickView.filterScoped ? `${accountRows.length}/${quickView.totalCount} 个` : `${accountRows.length} 个`}
            </span>
          </div>
          {accountRows.length === 0 ? (
            <div
              className="rounded-[9px] py-4 text-center text-[11px]"
              style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-tertiary)" }}
            >
              {quickView.filterScoped ? "当前筛选范围内暂无匹配账号" : "尚未添加该平台账号"}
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
