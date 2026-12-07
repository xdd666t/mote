import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  Check,
  ChevronLeft,
  ChevronRight,
  ExternalLink,
  LayoutGrid,
  Pin,
  PinOff,
  RefreshCw,
  X,
} from "lucide-react";
import {
  PlatformBrandIcon,
  getAIPlatformPlugin,
  type PlatformDescriptor,
} from "@mote/ai-sdk";

export interface PopoverPlatformHeaderProps {
  readonly catalog: readonly PlatformDescriptor[];
  readonly activePlatform: string;
  readonly pinnedPlatforms: readonly string[];
  readonly platformCounts: Readonly<Record<string, number>>;
  readonly initialLoading?: boolean;
  readonly refreshing: boolean;
  readonly onSelectPlatform: (platform: string) => void;
  readonly onTogglePlatformPinned: (platform: string) => void;
  readonly onPinAllPlatforms: () => void;
  readonly onRefresh: () => void;
  readonly onOpenMainWindow: () => void;
  readonly onClose: () => void;
}

export const PopoverPlatformHeader: React.FC<PopoverPlatformHeaderProps> = ({
  catalog,
  activePlatform,
  pinnedPlatforms,
  platformCounts,
  initialLoading = false,
  refreshing,
  onSelectPlatform,
  onTogglePlatformPinned,
  onPinAllPlatforms,
  onRefresh,
  onOpenMainWindow,
  onClose,
}) => {
  const [menuOpen, setMenuOpen] = useState(false);
  const [scrollOverflow, setScrollOverflow] = useState<{ left: boolean; right: boolean }>({
    left: false,
    right: false,
  });
  const triggerRef = useRef<HTMLButtonElement | null>(null);
  const panelRef = useRef<HTMLDivElement | null>(null);
  const tablistRef = useRef<HTMLDivElement | null>(null);
  const tabBtnRefs = useRef<Map<string, HTMLButtonElement>>(new Map());
  const hasCenteredRef = useRef(false);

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

  const descById = useMemo(
    () => new Map(catalog.map((d) => [d.id, d])),
    [catalog],
  );
  const allPlatformIds = useMemo(() => catalog.map((d) => d.id), [catalog]);
  const pinnedSet = useMemo(() => new Set<string>(pinnedPlatforms), [pinnedPlatforms]);

  // 与主窗侧边栏固定 AI 平台及排序单一真相源同步；若侧栏未固定任何 AI 平台则兜底展示已有账号的平台
  const visibleTabs = useMemo<readonly string[]>(() => {
    if (pinnedPlatforms.length > 0) {
      return pinnedPlatforms;
    }
    const populated = allPlatformIds.filter((id) => (platformCounts[id] ?? 0) > 0);
    return populated.length > 0 ? populated : allPlatformIds.slice(0, 3);
  }, [pinnedPlatforms, platformCounts, allPlatformIds]);

  const activeInOverflow = Boolean(activePlatform && !visibleTabs.includes(activePlatform));
  const unpinnedCount = Math.max(0, allPlatformIds.length - pinnedSet.size);
  const visibleTabsKey = visibleTabs.join("|");

  const updateScrollOverflow = useCallback(() => {
    const el = tablistRef.current;
    if (!el) {
      setScrollOverflow((prev) => (prev.left || prev.right ? { left: false, right: false } : prev));
      return;
    }
    const maxScroll = Math.max(0, el.scrollWidth - el.clientWidth);
    const left = el.scrollLeft > 2;
    const right = maxScroll > 2 && el.scrollLeft < maxScroll - 2;
    setScrollOverflow((prev) => (prev.left === left && prev.right === right ? prev : { left, right }));
  }, []);

  // 选中平台变化或可见平台列表挂载后，自动将选中胶囊居中显示在可视轨道内
  useEffect(() => {
    if (initialLoading) return;
    const listEl = tablistRef.current;
    if (!listEl) return;

    const centerActiveTab = () => {
      const activeBtn = tabBtnRefs.current.get(activePlatform);
      if (activeBtn) {
        const maxScroll = Math.max(0, listEl.scrollWidth - listEl.clientWidth);
        if (maxScroll > 0) {
          const listRect = listEl.getBoundingClientRect();
          const tabRect = activeBtn.getBoundingClientRect();
          let targetLeft: number;
          if (listRect.width > 0 && tabRect.width > 0) {
            const delta = tabRect.left + tabRect.width / 2 - (listRect.left + listRect.width / 2);
            targetLeft = listEl.scrollLeft + delta;
          } else {
            targetLeft = activeBtn.offsetLeft + activeBtn.offsetWidth / 2 - listEl.clientWidth / 2;
          }
          const clampedLeft = Math.max(0, Math.min(maxScroll, Math.round(targetLeft)));
          const behavior: ScrollBehavior = hasCenteredRef.current ? "smooth" : "auto";
          if (typeof listEl.scrollTo === "function") {
            listEl.scrollTo({ left: clampedLeft, behavior });
          } else {
            listEl.scrollLeft = clampedLeft;
          }
          hasCenteredRef.current = true;
        } else {
          hasCenteredRef.current = true;
        }
      }
      updateScrollOverflow();
    };

    centerActiveTab();
    const rafId =
      typeof requestAnimationFrame === "function" ? requestAnimationFrame(centerActiveTab) : 0;
    return () => {
      if (rafId && typeof cancelAnimationFrame === "function") {
        cancelAnimationFrame(rafId);
      }
    };
  }, [activePlatform, visibleTabsKey, initialLoading, updateScrollOverflow]);

  // 支持鼠标滚轮直接横向滚动隐藏 Tab，并在容器尺寸变化时刷新左右溢出提示箭头
  useEffect(() => {
    if (initialLoading) return;
    const listEl = tablistRef.current;
    if (!listEl) return;

    const onWheel = (e: WheelEvent) => {
      if (listEl.scrollWidth <= listEl.clientWidth) return;
      const delta = Math.abs(e.deltaX) > Math.abs(e.deltaY) ? e.deltaX : e.deltaY;
      if (delta === 0) return;
      e.preventDefault();
      listEl.scrollLeft += delta;
      updateScrollOverflow();
    };

    listEl.addEventListener("wheel", onWheel, { passive: false });
    const ro =
      typeof ResizeObserver !== "undefined"
        ? new ResizeObserver(() => updateScrollOverflow())
        : null;
    ro?.observe(listEl);

    return () => {
      listEl.removeEventListener("wheel", onWheel);
      ro?.disconnect();
    };
  }, [initialLoading, visibleTabsKey, updateScrollOverflow]);

  const scrollTabsBy = (direction: -1 | 1) => {
    const listEl = tablistRef.current;
    if (!listEl) return;
    const step = Math.max(88, Math.round(listEl.clientWidth * 0.65));
    const maxScroll = Math.max(0, listEl.scrollWidth - listEl.clientWidth);
    const nextLeft = Math.max(0, Math.min(maxScroll, listEl.scrollLeft + direction * step));
    if (typeof listEl.scrollTo === "function") {
      listEl.scrollTo({ left: nextLeft, behavior: "smooth" });
    } else {
      listEl.scrollLeft = nextLeft;
    }
    updateScrollOverflow();
  };

  const resolveLabel = (pid: string) =>
    getAIPlatformPlugin(pid)?.displayName ?? descById.get(pid)?.displayName ?? pid;
  const resolveShort = (pid: string) =>
    getAIPlatformPlugin(pid)?.shortName ?? descById.get(pid)?.shortName ?? pid;
  const resolveSoftBg = (pid: string) =>
    getAIPlatformPlugin(pid)?.brandSoftBg ??
    descById.get(pid)?.brandSoftBg ??
    "var(--mote-accent-soft)";
  const resolveAccent = (pid: string) =>
    getAIPlatformPlugin(pid)?.brandColorLight ??
    descById.get(pid)?.brandColorLight ??
    "var(--mote-accent)";

  const activeLabel = resolveLabel(activePlatform);

  return (
    <div
      data-testid="popover-header"
      className="relative flex h-[44px] shrink-0 items-center justify-between gap-1.5 px-2.5"
      style={{
        backgroundColor: "var(--mote-surface)",
        borderBottom: "1px solid var(--mote-border)",
      }}
    >
      {/* 左侧：与侧边栏同步的胶囊平台切换轨道 + 末尾 [⊞] 全部平台切换与侧栏固定开关 */}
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
          <div className="relative flex min-w-0 flex-1 items-center overflow-hidden rounded-full">
            {scrollOverflow.left && (
              <button
                type="button"
                data-testid="popover-tabs-scroll-left"
                aria-label="向左滚动平台标签"
                title="向左查看更多平台"
                onClick={() => scrollTabsBy(-1)}
                className="mote-focus-ring absolute left-0 top-0 bottom-0 z-10 inline-flex w-[22px] items-center justify-start rounded-l-full pl-0.5 cursor-pointer transition-opacity"
                style={{
                  background:
                    "linear-gradient(90deg, var(--mote-surface-subtle) 62%, transparent 100%)",
                  color: "var(--mote-text-secondary)",
                }}
              >
                <ChevronLeft size={12} className="shrink-0" />
              </button>
            )}
            <div
              ref={tablistRef}
              role="tablist"
              aria-label="快捷切号平台切换"
              onScroll={updateScrollOverflow}
              className="flex w-full min-w-0 flex-nowrap items-center gap-0.5 overflow-x-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
            >
              {visibleTabs.map((pid) => {
                const active = pid === activePlatform;
                const count = platformCounts[pid] ?? 0;
                const desc = descById.get(pid);
                return (
                  <button
                    key={pid}
                    ref={(node) => {
                      if (node) {
                        tabBtnRefs.current.set(pid, node);
                      } else {
                        tabBtnRefs.current.delete(pid);
                      }
                    }}
                    type="button"
                    role="tab"
                    aria-selected={active}
                    data-testid={`popover-tab-${pid}`}
                    title={`${resolveLabel(pid)} · ${count} 账号`}
                    onClick={() => onSelectPlatform(pid)}
                    className="mote-focus-ring inline-flex h-[24px] shrink-0 items-center gap-1 rounded-full px-2 text-[11px] whitespace-nowrap cursor-pointer transition-all"
                    style={{
                      backgroundColor: active ? "var(--mote-surface)" : "transparent",
                      color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                      fontWeight: active ? 600 : 500,
                      boxShadow: active ? "var(--mote-shadow-pill)" : "none",
                    }}
                  >
                    <PlatformBrandIcon platformId={pid} descriptor={desc} size={11.5} />
                    <span>{resolveShort(pid)}</span>
                  </button>
                );
              })}
            </div>
            {scrollOverflow.right && (
              <button
                type="button"
                data-testid="popover-tabs-scroll-right"
                aria-label="向右滚动平台标签"
                title="向右查看更多平台"
                onClick={() => scrollTabsBy(1)}
                className="mote-focus-ring absolute right-0 top-0 bottom-0 z-10 inline-flex w-[22px] items-center justify-end rounded-r-full pr-0.5 cursor-pointer transition-opacity"
                style={{
                  background:
                    "linear-gradient(270deg, var(--mote-surface-subtle) 62%, transparent 100%)",
                  color: "var(--mote-text-secondary)",
                }}
              >
                <ChevronRight size={12} className="shrink-0" />
              </button>
            )}
          </div>

          <button
            ref={triggerRef}
            type="button"
            data-testid="popover-platform-overflow-trigger"
            aria-expanded={menuOpen}
            aria-haspopup="dialog"
            aria-label="切换全部平台与管理侧边栏固定"
            title={
              unpinnedCount > 0
                ? `切换其他平台或固定到侧边栏（${unpinnedCount} 个未固定）`
                : "切换平台或管理侧边栏固定"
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
                {resolveShort(activePlatform)}
              </span>
            )}
          </button>
        </div>
      )}

      {/* 右侧：刷新 / 直达主窗对应平台 Tab / 关闭 */}
      <div className="flex shrink-0 items-center gap-0.5">
        <button
          type="button"
          data-testid="popover-refresh-btn"
          title={`刷新 ${activeLabel} 配额与用量`}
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
          data-testid="popover-open-main-window"
          title={`在主窗打开 ${activeLabel}`}
          aria-label="打开主界面"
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

      {/* 全部平台切换与侧边栏固定管理面板（与主窗侧边栏双向同步） */}
      {menuOpen && (
        <div
          ref={panelRef}
          role="dialog"
          aria-label="切换平台与侧边栏固定管理"
          data-testid="popover-platform-overflow-panel"
          className="mote-animate-panel absolute left-2.5 right-2.5 top-[42px] z-50 flex flex-col gap-2 rounded-[12px] p-2.5"
          style={{
            backgroundColor: "var(--mote-surface)",
            border: "1px solid var(--mote-border)",
            boxShadow: "var(--mote-shadow-float)",
          }}
        >
          <div className="flex items-center justify-between gap-2 px-1">
            <span
              className="text-[11px] font-semibold"
              style={{ color: "var(--mote-text-secondary)" }}
            >
              侧栏与浮窗固定平台
            </span>
            <span
              data-testid="popover-platform-count-label"
              className="font-mono text-[10px] font-semibold tabular-nums"
              style={{ color: "var(--mote-text-tertiary)" }}
            >
              {pinnedSet.size}/{allPlatformIds.length}
            </span>
          </div>

          <div className="flex max-h-[248px] flex-col gap-0.5 overflow-y-auto">
            {allPlatformIds.map((pid) => {
              const desc = descById.get(pid);
              const label = resolveLabel(pid);
              const active = pid === activePlatform;
              const pinned = pinnedSet.has(pid);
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
                      style={{ backgroundColor: resolveSoftBg(pid), color: resolveAccent(pid) }}
                    >
                      <PlatformBrandIcon platformId={pid} descriptor={desc} size={12} />
                    </span>
                    <span className="truncate">{label}</span>
                    <span
                      className="shrink-0 font-mono text-[10px] tabular-nums"
                      style={{ color: "var(--mote-text-tertiary)" }}
                    >
                      {count}
                    </span>
                    {!pinned && (
                      <span
                        className="shrink-0 rounded px-1 py-0.5 text-[9px] leading-none font-medium"
                        style={{
                          backgroundColor: "var(--mote-surface-subtle)",
                          color: "var(--mote-text-tertiary)",
                          border: "1px solid var(--mote-border)",
                        }}
                      >
                        未固定
                      </span>
                    )}
                    {active && <Check size={12} className="ml-auto shrink-0" />}
                  </button>

                  <button
                    type="button"
                    data-testid={`popover-platform-pin-${pid}`}
                    title={
                      pinned
                        ? `从侧边栏与浮窗移除 ${label}`
                        : `固定 ${label} 到侧边栏与浮窗`
                    }
                    aria-label={pinned ? `从侧边栏移除 ${label}` : `固定 ${label} 到侧边栏`}
                    onClick={() => onTogglePlatformPinned(pid)}
                    className="mote-focus-ring inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-[6px] cursor-pointer transition-colors hover:bg-black/5"
                    style={{
                      color: pinned ? "var(--mote-accent)" : "var(--mote-text-tertiary)",
                    }}
                  >
                    {pinned ? <Pin size={12} /> : <PinOff size={12} />}
                  </button>
                </div>
              );
            })}
          </div>

          <div
            className="flex items-center justify-between gap-2 pt-1.5 text-[10px]"
            style={{
              borderTop: "1px solid var(--mote-border)",
              color: "var(--mote-text-tertiary)",
            }}
          >
            <span>点击切换 · 图钉同步主窗侧边栏</span>
            {unpinnedCount > 0 && (
              <button
                type="button"
                data-testid="popover-platform-show-all"
                onClick={onPinAllPlatforms}
                className="shrink-0 font-medium cursor-pointer hover:underline"
                style={{ color: "var(--mote-accent)" }}
              >
                全部固定
              </button>
            )}
          </div>
        </div>
      )}
    </div>
  );
};
