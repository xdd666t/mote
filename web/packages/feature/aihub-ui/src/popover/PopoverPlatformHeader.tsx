import React, { useEffect, useMemo, useRef, useState } from "react";
import {
  Check,
  ExternalLink,
  Eye,
  EyeOff,
  LayoutGrid,
  Minus,
  Plus,
  RefreshCw,
  X,
} from "lucide-react";
import type { AIPlatformId } from "@mote/aihub-core";
import { AIHubPlatformIds } from "@mote/aihub-core";
import { PlatformLogoIcon, PlatformMetaMap } from "@mote/aihub-core";

export const POPOVER_PLATFORM_SHORT: Readonly<Record<AIPlatformId, string>> = {
  codex: "Codex",
  antigravity: "AG",
  workbuddy: "WB",
  trae: "Trae",
  qoder: "Qoder",
  kiro: "Kiro",
  cursor: "Cursor",
};

export interface PopoverPlatformHeaderProps {
  readonly activePlatform: AIPlatformId;
  readonly hiddenPlatforms: readonly AIPlatformId[];
  readonly platformCounts: Readonly<Record<AIPlatformId, number>>;
  readonly initialLoading?: boolean;
  readonly refreshing: boolean;
  readonly onSelectPlatform: (platform: AIPlatformId) => void;
  readonly onTogglePlatformHidden: (platform: AIPlatformId) => void;
  readonly onSetVisiblePlatformCount: (count: number) => void;
  readonly onShowAllPlatforms: () => void;
  readonly onRefresh: () => void;
  readonly onOpenMainWindow: () => void;
  readonly onClose: () => void;
}

export const PopoverPlatformHeader: React.FC<PopoverPlatformHeaderProps> = ({
  activePlatform,
  hiddenPlatforms,
  platformCounts,
  initialLoading = false,
  refreshing,
  onSelectPlatform,
  onTogglePlatformHidden,
  onSetVisiblePlatformCount,
  onShowAllPlatforms,
  onRefresh,
  onOpenMainWindow,
  onClose,
}) => {
  const [menuOpen, setMenuOpen] = useState(false);
  const triggerRef = useRef<HTMLButtonElement | null>(null);
  const panelRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!menuOpen) return;
    const onDocDown = (e: MouseEvent) => {
      const target = e.target as Node | null;
      if (!target) return;
      if (panelRef.current?.contains(target) || triggerRef.current?.contains(target)) {
        return;
      }
      setMenuOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        setMenuOpen(false);
      }
    };
    document.addEventListener("mousedown", onDocDown, true);
    document.addEventListener("keydown", onKey, true);
    return () => {
      document.removeEventListener("mousedown", onDocDown, true);
      document.removeEventListener("keydown", onKey, true);
    };
  }, [menuOpen]);

  const hiddenSet = useMemo(() => new Set<AIPlatformId>(hiddenPlatforms), [hiddenPlatforms]);

  // 与主窗同步：若用户已配置外露/收纳清单，严格按清单外露；否则默认优先展示已有账号的平台
  const visibleTabs = useMemo<readonly AIPlatformId[]>(() => {
    if (hiddenSet.size > 0) {
      return AIHubPlatformIds.filter((id) => !hiddenSet.has(id));
    }
    const populated = AIHubPlatformIds.filter((id) => (platformCounts[id] ?? 0) > 0);
    return populated.length > 0 ? populated : AIHubPlatformIds.slice(0, 3);
  }, [hiddenSet, platformCounts]);

  const activeInOverflow = !visibleTabs.includes(activePlatform);
  const totalCount = AIHubPlatformIds.length;
  const visibleManagedCount = AIHubPlatformIds.length - hiddenSet.size;

  return (
    <div
      data-testid="popover-header"
      className="relative flex h-[44px] shrink-0 items-center justify-between gap-1.5 px-2.5"
      style={{
        backgroundColor: "var(--mote-surface)",
        borderBottom: "1px solid var(--mote-border)",
      }}
    >
      {/* 左侧：融合式胶囊平台切换轨道 + 末尾常驻 [⊞] 外露管理/收纳切换入口 */}
      {initialLoading ? (
        <div
          data-testid="popover-header-skeleton-tabs"
          className="inline-flex h-[30px] items-center gap-1 rounded-full p-[3px]"
          style={{
            backgroundColor: "var(--mote-surface-subtle)",
            border: "1px solid var(--mote-border)",
          }}
        >
          <span className="mote-shimmer h-[22px] w-[52px] rounded-full" />
          <span className="mote-shimmer-accent h-[22px] w-[42px] rounded-full" />
          <span className="mote-shimmer h-[22px] w-[42px] rounded-full" />
          <span className="mote-shimmer h-[22px] w-[22px] rounded-full" />
        </div>
      ) : (
        <div
          className="inline-flex h-[30px] min-w-0 max-w-full items-center gap-0.5 rounded-full p-[3px]"
          style={{
            backgroundColor: "var(--mote-surface-subtle)",
            border: "1px solid var(--mote-border)",
          }}
        >
          <div
            role="tablist"
            aria-label="快捷切号平台切换"
            className="flex min-w-0 flex-nowrap items-center gap-0.5 overflow-x-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
          >
            {visibleTabs.map((pid) => {
              const active = pid === activePlatform;
              const count = platformCounts[pid] ?? 0;
              return (
                <button
                  key={pid}
                  type="button"
                  role="tab"
                  aria-selected={active}
                  data-testid={`popover-tab-${pid}`}
                  title={`${PlatformMetaMap[pid].label} · ${count} 账号`}
                  onClick={() => onSelectPlatform(pid)}
                  className="mote-focus-ring inline-flex h-[24px] shrink-0 items-center gap-1 rounded-full px-2 text-[11px] whitespace-nowrap cursor-pointer transition-all"
                  style={{
                    backgroundColor: active ? "var(--mote-surface)" : "transparent",
                    color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                    fontWeight: active ? 600 : 500,
                    boxShadow: active ? "var(--mote-shadow-pill)" : "none",
                  }}
                >
                  <PlatformLogoIcon platform={pid} size={11.5} />
                  <span>{POPOVER_PLATFORM_SHORT[pid]}</span>
                </button>
              );
            })}
          </div>

          <button
            ref={triggerRef}
            type="button"
            data-testid="popover-platform-overflow-trigger"
            aria-expanded={menuOpen}
            aria-haspopup="dialog"
            aria-label="管理平台显示与切换其他平台"
            title={
              hiddenSet.size > 0
                ? `管理外露平台与切换已收纳平台（已收纳 ${hiddenSet.size} 个）`
                : "管理外露平台与切换全部平台"
            }
            onClick={() => setMenuOpen((v) => !v)}
            className={`mote-focus-ring inline-flex h-[24px] shrink-0 items-center justify-center gap-1 rounded-full text-[11px] whitespace-nowrap cursor-pointer transition-all ${
              activeInOverflow ? "px-2 font-semibold" : "w-[24px]"
            }`}
            style={{
              backgroundColor: activeInOverflow || menuOpen ? "var(--mote-surface)" : "transparent",
              color:
                activeInOverflow || menuOpen
                  ? "var(--mote-accent)"
                  : "var(--mote-text-tertiary)",
              boxShadow: activeInOverflow || menuOpen ? "var(--mote-shadow-pill)" : "none",
            }}
          >
            <LayoutGrid size={11.5} className="shrink-0" />
            {activeInOverflow && (
              <span data-testid="popover-platform-overflow-active-label">
                {POPOVER_PLATFORM_SHORT[activePlatform]}
              </span>
            )}
          </button>
        </div>
      )}

      {/* 右侧：紧凑工具图标组（刷新 / 打开主窗 / 关闭） */}
      <div className="flex shrink-0 items-center gap-0.5">
        <button
          type="button"
          title={`刷新 ${PlatformMetaMap[activePlatform].label} 配额与用量`}
          aria-label="刷新当前平台配额"
          disabled={refreshing || initialLoading}
          onClick={onRefresh}
          className="mote-focus-ring inline-flex h-[26px] w-[26px] items-center justify-center rounded-[7px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)] disabled:opacity-45"
          style={{ color: "var(--mote-text-secondary)" }}
        >
          <RefreshCw size={12.5} className={refreshing || initialLoading ? "animate-spin" : ""} />
        </button>
        <button
          type="button"
          title="打开 AIHub 主界面"
          aria-label="打开 AIHub 主界面"
          onClick={onOpenMainWindow}
          className="mote-focus-ring inline-flex h-[26px] w-[26px] items-center justify-center rounded-[7px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
          style={{ color: "var(--mote-text-secondary)" }}
        >
          <ExternalLink size={12.5} />
        </button>
        <button
          type="button"
          title="收起 (Esc)"
          aria-label="收起快捷切号浮层"
          onClick={onClose}
          className="mote-focus-ring inline-flex h-[26px] w-[26px] items-center justify-center rounded-[7px] cursor-pointer transition-colors hover:bg-[var(--mote-danger-soft)] hover:text-[var(--mote-danger)]"
          style={{ color: "var(--mote-text-secondary)" }}
        >
          <X size={13} />
        </button>
      </div>

      {/* 平台外露管理与折叠切换面板（与主窗 PlatformScopeTabs 同源同步） */}
      {menuOpen && (
        <div
          ref={panelRef}
          role="dialog"
          aria-label="管理外露平台与切换"
          data-testid="popover-platform-overflow-panel"
          className="mote-animate-panel absolute left-2.5 right-2.5 top-[42px] z-50 flex flex-col gap-2 rounded-[12px] p-2.5"
          style={{
            backgroundColor: "var(--mote-surface)",
            border: "1px solid var(--mote-border)",
            boxShadow: "var(--mote-shadow-float)",
          }}
        >
          <div className="flex items-center justify-between gap-2 px-1">
            <span className="text-[11px] font-semibold" style={{ color: "var(--mote-text-secondary)" }}>
              平台外露显示
            </span>
            <div
              className="inline-flex items-center gap-1 rounded-[7px] px-1 py-0.5"
              style={{
                backgroundColor: "var(--mote-surface-subtle)",
                border: "1px solid var(--mote-border)",
              }}
            >
              <button
                type="button"
                data-testid="popover-platform-count-dec"
                title="减少外露平台数"
                aria-label="减少外露平台数"
                disabled={visibleManagedCount <= 1}
                onClick={() => onSetVisiblePlatformCount(visibleManagedCount - 1)}
                className="mote-focus-ring inline-flex h-4 w-4 items-center justify-center rounded cursor-pointer transition-colors hover:bg-black/5 disabled:cursor-not-allowed disabled:opacity-35"
                style={{ color: "var(--mote-text-secondary)" }}
              >
                <Minus size={10} />
              </button>
              <span
                data-testid="popover-platform-count-label"
                className="min-w-[28px] text-center font-mono text-[10px] font-semibold tabular-nums"
                style={{ color: "var(--mote-text-primary)" }}
              >
                {visibleManagedCount}/{totalCount}
              </span>
              <button
                type="button"
                data-testid="popover-platform-count-inc"
                title="增加外露平台数"
                aria-label="增加外露平台数"
                disabled={visibleManagedCount >= totalCount}
                onClick={() => onSetVisiblePlatformCount(visibleManagedCount + 1)}
                className="mote-focus-ring inline-flex h-4 w-4 items-center justify-center rounded cursor-pointer transition-colors hover:bg-black/5 disabled:cursor-not-allowed disabled:opacity-35"
                style={{ color: "var(--mote-text-secondary)" }}
              >
                <Plus size={10} />
              </button>
            </div>
          </div>

          <div className="flex max-h-[248px] flex-col gap-0.5 overflow-y-auto">
            {AIHubPlatformIds.map((pid) => {
              const meta = PlatformMetaMap[pid];
              const active = pid === activePlatform;
              const hidden = hiddenSet.has(pid);
              const count = platformCounts[pid] ?? 0;
              return (
                <div
                  key={pid}
                  data-testid={`popover-platform-menu-row-${pid}`}
                  className="flex items-center justify-between gap-1 rounded-[8px] px-1.5 py-1 transition-colors hover:bg-[var(--mote-surface-subtle)]"
                  style={{
                    backgroundColor: active ? "var(--mote-accent-soft)" : undefined,
                  }}
                >
                  <button
                    type="button"
                    data-testid={`popover-platform-menu-switch-${pid}`}
                    onClick={() => {
                      onSelectPlatform(pid);
                      setMenuOpen(false);
                    }}
                    className="mote-focus-ring flex min-w-0 flex-1 items-center gap-2 rounded-[6px] py-0.5 text-left text-xs font-medium cursor-pointer"
                    style={{ color: active ? "var(--mote-accent)" : "var(--mote-text-primary)" }}
                  >
                    <span
                      className="flex h-5 w-5 shrink-0 items-center justify-center rounded-[6px]"
                      style={{ backgroundColor: meta.softBg, color: meta.accent }}
                    >
                      <PlatformLogoIcon platform={pid} size={12} />
                    </span>
                    <span className="truncate">{meta.label}</span>
                    <span
                      className="shrink-0 font-mono text-[10px] tabular-nums"
                      style={{ color: "var(--mote-text-tertiary)" }}
                    >
                      {count}
                    </span>
                    {hidden && (
                      <span
                        className="shrink-0 rounded px-1 py-0.5 text-[9px] leading-none font-medium"
                        style={{
                          backgroundColor: "var(--mote-surface-subtle)",
                          color: "var(--mote-text-tertiary)",
                          border: "1px solid var(--mote-border)",
                        }}
                      >
                        已收纳
                      </span>
                    )}
                    {active && <Check size={12} className="ml-auto shrink-0" />}
                  </button>

                  <button
                    type="button"
                    data-testid={`popover-platform-pin-${pid}`}
                    title={hidden ? `在顶栏显示 ${meta.label}` : `收纳 ${meta.label} 到此处`}
                    aria-label={hidden ? `在顶栏显示 ${meta.label}` : `收纳 ${meta.label} 到此处`}
                    onClick={() => onTogglePlatformHidden(pid)}
                    className="mote-focus-ring inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-[6px] cursor-pointer transition-colors hover:bg-black/5"
                    style={{
                      color: hidden ? "var(--mote-text-tertiary)" : "var(--mote-accent)",
                    }}
                  >
                    {hidden ? <EyeOff size={12} /> : <Eye size={12} />}
                  </button>
                </div>
              );
            })}
          </div>

          <div
            className="flex items-center justify-between gap-2 pt-1.5 text-[10px]"
            style={{ borderTop: "1px solid var(--mote-border)", color: "var(--mote-text-tertiary)" }}
          >
            <span>点击切换 · 眼睛控制外露（与主窗同步）</span>
            {hiddenSet.size > 0 && (
              <button
                type="button"
                data-testid="popover-platform-show-all"
                onClick={onShowAllPlatforms}
                className="shrink-0 font-medium cursor-pointer hover:underline"
                style={{ color: "var(--mote-accent)" }}
              >
                全部显示
              </button>
            )}
          </div>
        </div>
      )}
    </div>
  );
};
