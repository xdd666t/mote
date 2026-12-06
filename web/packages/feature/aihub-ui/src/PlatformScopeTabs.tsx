import React, { useEffect, useMemo, useRef, useState } from "react";
import { Check, Eye, EyeOff, LayoutGrid, Minus, Plus } from "lucide-react";
import type { AIPlatformId, AIPlatformScope, QuotaSummary } from "./types";
import { AIHubPlatformIds } from "./AIHubState";
import { PlatformLogoIcon, PlatformMetaMap } from "./platformMeta";

export interface PlatformScopeTabsProps {
  readonly activePlatform: AIPlatformScope;
  readonly hiddenPlatforms?: readonly AIPlatformId[];
  readonly summary?: QuotaSummary;
  readonly onSelectPlatform: (scope: AIPlatformScope) => void;
  readonly onTogglePlatformHidden?: (platform: AIPlatformId) => void;
  readonly onSetVisiblePlatformCount?: (count: number) => void;
  readonly onShowAllPlatforms?: () => void;
}

function getPlatformCount(id: AIPlatformId, summary?: QuotaSummary): number | undefined {
  if (!summary) return undefined;
  if (id === "codex") return summary.codexCount;
  if (id === "antigravity") return summary.antigravityCount;
  if (id === "workbuddy") return summary.workBuddyCount;
  if (id === "trae") return summary.traeCount;
  if (id === "qoder") return summary.qoderCount;
  if (id === "kiro") return summary.kiroCount;
  if (id === "cursor") return summary.cursorCount;
  return undefined;
}

export const PlatformScopeTabs: React.FC<PlatformScopeTabsProps> = ({
  activePlatform,
  hiddenPlatforms = [],
  summary,
  onSelectPlatform,
  onTogglePlatformHidden,
  onSetVisiblePlatformCount,
  onShowAllPlatforms,
}) => {
  const [open, setOpen] = useState(false);
  const triggerRef = useRef<HTMLButtonElement | null>(null);
  const panelRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!open) return;
    const onDocDown = (e: MouseEvent) => {
      const target = e.target as Node | null;
      if (!target) return;
      if (panelRef.current?.contains(target) || triggerRef.current?.contains(target)) {
        return;
      }
      setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    document.addEventListener("mousedown", onDocDown, true);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDocDown, true);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  const hiddenSet = useMemo(() => new Set<AIPlatformId>(hiddenPlatforms), [hiddenPlatforms]);
  const visiblePlatforms = useMemo(
    () => AIHubPlatformIds.filter((id) => !hiddenSet.has(id)),
    [hiddenSet],
  );
  const hiddenList = useMemo(
    () => AIHubPlatformIds.filter((id) => hiddenSet.has(id)),
    [hiddenSet],
  );
  const totalCount = AIHubPlatformIds.length;
  const visibleCount = visiblePlatforms.length;
  const activeHiddenPlatform =
    activePlatform !== "all" && hiddenSet.has(activePlatform) ? activePlatform : null;

  return (
    <div className="relative inline-flex max-w-full shrink-0 items-center">
      <div
        role="tablist"
        aria-label="AI 平台切换"
        className="inline-flex h-8 max-w-full shrink-0 flex-nowrap items-center gap-0.5 overflow-x-auto rounded-full p-0.5 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
        style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
      >
        {/* 总览常驻首位 */}
        <button
          type="button"
          role="tab"
          aria-selected={activePlatform === "all"}
          data-testid="ai-tab-all"
          onClick={() => onSelectPlatform("all")}
          className="mote-focus-ring inline-flex h-[26px] shrink-0 items-center rounded-full px-2.5 text-xs font-medium whitespace-nowrap cursor-pointer transition-colors"
          style={{
            backgroundColor: activePlatform === "all" ? "var(--mote-surface)" : "transparent",
            color: activePlatform === "all" ? "var(--mote-accent)" : "var(--mote-text-secondary)",
            boxShadow: activePlatform === "all" ? "var(--mote-shadow-pill)" : "none",
          }}
        >
          <span>总览</span>
        </button>

        {/* 外露展示的平台 */}
        {visiblePlatforms.map((pid) => {
          const active = activePlatform === pid;
          return (
            <button
              key={pid}
              type="button"
              role="tab"
              aria-selected={active}
              data-testid={`ai-tab-${pid}`}
              onClick={() => onSelectPlatform(pid)}
              className="mote-focus-ring inline-flex h-[26px] shrink-0 items-center rounded-full px-2.5 text-xs font-medium whitespace-nowrap cursor-pointer transition-colors"
              style={{
                backgroundColor: active ? "var(--mote-surface)" : "transparent",
                color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                boxShadow: active ? "var(--mote-shadow-pill)" : "none",
              }}
            >
              <span>{PlatformMetaMap[pid].label}</span>
            </button>
          );
        })}

        {/* 末尾管理与折叠平台入口图标 */}
        <button
          ref={triggerRef}
          type="button"
          data-testid="ai-platform-overflow-trigger"
          aria-expanded={open}
          aria-haspopup="dialog"
          title={
            hiddenList.length > 0
              ? `管理外露平台与切换已收纳平台（已收纳 ${hiddenList.length} 个）`
              : "管理外露平台数量与折叠切换"
          }
          aria-label="管理平台显示与切换隐藏平台"
          onClick={() => setOpen((v) => !v)}
          className={`mote-focus-ring inline-flex h-[26px] shrink-0 items-center justify-center gap-1 rounded-full text-xs font-medium whitespace-nowrap cursor-pointer transition-colors ${
            activeHiddenPlatform ? "px-2" : "w-[26px]"
          }`}
          style={{
            backgroundColor: activeHiddenPlatform || open ? "var(--mote-surface)" : "transparent",
            color:
              activeHiddenPlatform || open
                ? "var(--mote-accent)"
                : "var(--mote-text-tertiary)",
            boxShadow: activeHiddenPlatform || open ? "var(--mote-shadow-pill)" : "none",
          }}
        >
          <LayoutGrid size={12} className="shrink-0" />
          {activeHiddenPlatform && (
            <span data-testid="ai-platform-overflow-active-label">
              {PlatformMetaMap[activeHiddenPlatform].label}
            </span>
          )}
        </button>
      </div>

      {open && (
        <div
          ref={panelRef}
          role="dialog"
          aria-label="管理外露平台与切换"
          data-testid="ai-platform-overflow-panel"
          className="mote-animate-panel absolute left-0 top-10 z-50 flex w-[256px] max-w-[90vw] flex-col gap-2 rounded-[13px] p-2.5"
          style={{
            backgroundColor: "var(--mote-surface)",
            border: "1px solid var(--mote-border)",
            boxShadow: "var(--mote-shadow-float)",
          }}
        >
          {/* 顶栏：外露数量管理 */}
          <div className="flex items-center justify-between gap-2 px-1">
            <span className="text-[11px] font-semibold" style={{ color: "var(--mote-text-secondary)" }}>
              平台外露显示
            </span>
            {onSetVisiblePlatformCount && (
              <div
                className="inline-flex items-center gap-1 rounded-[7px] px-1 py-0.5"
                style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
              >
                <button
                  type="button"
                  data-testid="ai-platform-count-dec"
                  title="减少外露平台数"
                  aria-label="减少外露平台数"
                  disabled={visibleCount <= 0}
                  onClick={() => onSetVisiblePlatformCount(visibleCount - 1)}
                  className="mote-focus-ring inline-flex h-4 w-4 items-center justify-center rounded cursor-pointer transition-colors hover:bg-black/5 disabled:cursor-not-allowed disabled:opacity-35"
                  style={{ color: "var(--mote-text-secondary)" }}
                >
                  <Minus size={10} />
                </button>
                <span
                  data-testid="ai-platform-count-label"
                  className="min-w-[28px] text-center font-mono text-[10px] font-semibold tabular-nums"
                  style={{ color: "var(--mote-text-primary)" }}
                >
                  {visibleCount}/{totalCount}
                </span>
                <button
                  type="button"
                  data-testid="ai-platform-count-inc"
                  title="增加外露平台数"
                  aria-label="增加外露平台数"
                  disabled={visibleCount >= totalCount}
                  onClick={() => onSetVisiblePlatformCount(visibleCount + 1)}
                  className="mote-focus-ring inline-flex h-4 w-4 items-center justify-center rounded cursor-pointer transition-colors hover:bg-black/5 disabled:cursor-not-allowed disabled:opacity-35"
                  style={{ color: "var(--mote-text-secondary)" }}
                >
                  <Plus size={10} />
                </button>
              </div>
            )}
          </div>

          {/* 平台列表：支持任意扩展数量，点击行直接切换（含已隐藏平台），右侧眼睛切换外露/收纳 */}
          <div className="flex max-h-[280px] flex-col gap-0.5 overflow-y-auto">
            {AIHubPlatformIds.map((pid) => {
              const meta = PlatformMetaMap[pid];
              const active = activePlatform === pid;
              const hidden = hiddenSet.has(pid);
              const count = getPlatformCount(pid, summary);
              return (
                <div
                  key={pid}
                  data-testid={`ai-platform-menu-row-${pid}`}
                  className="flex items-center justify-between gap-1 rounded-[8px] px-1.5 py-1 transition-colors hover:bg-[var(--mote-surface-subtle)]"
                  style={{
                    backgroundColor: active ? "var(--mote-accent-soft)" : undefined,
                  }}
                >
                  <button
                    type="button"
                    data-testid={`ai-platform-menu-switch-${pid}`}
                    onClick={() => {
                      onSelectPlatform(pid);
                      setOpen(false);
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
                    {count !== undefined && (
                      <span
                        className="shrink-0 font-mono text-[10px] tabular-nums"
                        style={{ color: "var(--mote-text-tertiary)" }}
                      >
                        {count}
                      </span>
                    )}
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

                  {onTogglePlatformHidden && (
                    <button
                      type="button"
                      data-testid={`ai-platform-pin-${pid}`}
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
                  )}
                </div>
              );
            })}
          </div>

          {/* 底部提示与恢复全部外露 */}
          <div
            className="flex items-center justify-between gap-2 pt-1.5 text-[10px]"
            style={{ borderTop: "1px solid var(--mote-border)", color: "var(--mote-text-tertiary)" }}
          >
            <span>点击平台切换 · 眼睛控制外露</span>
            {hiddenList.length > 0 && onShowAllPlatforms && (
              <button
                type="button"
                data-testid="ai-platform-show-all"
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
