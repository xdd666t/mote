import React, { useEffect, useMemo, useRef, useState } from "react";
import {
  Activity,
  Cpu,
  FileText,
  Film,
  Image as ImageIcon,
  Layers,
  PanelLeftClose,
  PanelLeftOpen,
  Search,
  Settings,
  Sparkles,
  Terminal,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { useObserveState, useScopedViewModel } from "@mote/core-foundation";
import {
  MainRouteIds,
  MoteRoutes,
  NavigationProvider,
  type DropActionSuggestion,
  type MainRouteId,
} from "@mote/core-navigation";
import { WindowControls } from "@mote/core-design-system";
import { CommandPaletteDialog } from "./CommandPaletteDialog";
import { GlobalDropOverlay } from "./GlobalDropOverlay";
import { HubOverviewPage } from "./HubOverviewPage";
import { JobQueueDrawer } from "./JobQueueDrawer";
import { getDefaultRouteMeta, ShellViewModel } from "./ShellViewModel";
import { WorkshopPreviewPage } from "./WorkshopPreviewPage";

export type RouteRendererMap = Partial<Record<MainRouteId, () => React.ReactNode>>;

const NavIcons: Record<MainRouteId, React.ReactNode> = {
  hub: <Layers size={16} strokeWidth={1.8} />,
  aihub: <Sparkles size={16} strokeWidth={1.8} />,
  vision: <ImageIcon size={16} strokeWidth={1.8} />,
  doc: <FileText size={16} strokeWidth={1.8} />,
  media: <Film size={16} strokeWidth={1.8} />,
  sysgeek: <Terminal size={16} strokeWidth={1.8} />,
  engines: <Cpu size={16} strokeWidth={1.8} />,
  settings: <Settings size={16} strokeWidth={1.8} />,
};

export const ShellPage: React.FC<{
  readonly routeRenderers: RouteRendererMap;
}> = ({ routeRenderers }) => {
  const env = useAppEnvironment();
  const vm = useScopedViewModel(() => new ShellViewModel(env));
  const state = useObserveState(vm.state);

  const [viewportWidth, setViewportWidth] = useState<number>(() =>
    typeof window !== "undefined" ? window.innerWidth : 1280,
  );
  const dragDepthRef = useRef(0);

  useEffect(() => {
    const onResize = () => setViewportWidth(window.innerWidth);
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, []);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        state.setCommandPaletteOpen(!state.commandPaletteOpen);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [state]);

  const compactSidebar = state.sidebarCollapsed || viewportWidth < 880;
  const sidebarWidth = compactSidebar ? 58 : 196;
  const activeRouteMeta = getDefaultRouteMeta(state.activeRoute);
  const primaryNavRoutes = MoteRoutes.filter(
    (r) => r.id !== MainRouteIds.engines && r.id !== MainRouteIds.settings,
  );

  const navCtx = useMemo(
    () => ({
      activeRoute: state.activeRoute,
      navigate: (route: MainRouteId, opts?: { highlightEngineId?: string }) => vm.navigate(route, opts),
      highlightEngineId: state.highlightEngineId,
      clearHighlightEngine: () => state.clearHighlightEngine(),
      openJobDrawer: () => state.setJobDrawerOpen(true),
      openCommandPalette: () => state.setCommandPaletteOpen(true),
    }),
    [state, state.activeRoute, state.highlightEngineId, vm],
  );

  const handleDropAction = (action: DropActionSuggestion) => {
    state.setDroppedFiles([]);
    if (action.engineId) {
      vm.navigate(action.targetRoute, { highlightEngineId: action.engineId });
      return;
    }
    vm.navigate(action.targetRoute);
  };

  const renderRouteBody = (routeId: MainRouteId): React.ReactNode => {
    if (routeId === MainRouteIds.hub) {
      return (
        <HubOverviewPage
          enginesSnapshot={state.enginesSnapshot}
          proxyStatus={state.proxyStatus}
          activeJobCount={state.activeJobCount}
          onNavigate={(r) => vm.navigate(r)}
          onToggleProxy={() => void vm.toggleProxyQuick()}
          onOpenJobs={() => state.setJobDrawerOpen(true)}
          onFilesPicked={(names) => state.setDroppedFiles(names)}
        />
      );
    }
    const customRenderer = routeRenderers[routeId];
    if (customRenderer) {
      return customRenderer();
    }
    const meta = getDefaultRouteMeta(routeId);
    return (
      <WorkshopPreviewPage
        route={meta}
        enginesSnapshot={state.enginesSnapshot}
        onInstallEngine={(id) => void vm.installEngineQuick(id)}
        onOpenEngines={(r, opts) => vm.navigate(r, opts)}
      />
    );
  };

  return (
    <NavigationProvider value={navCtx}>
      <div
        className="flex h-screen w-screen overflow-hidden select-none"
        style={{ backgroundColor: "var(--mote-app-bg)", color: "var(--mote-text-primary)" }}
        onDragEnter={(e) => {
          if (!e.dataTransfer?.types?.includes("Files")) return;
          e.preventDefault();
          dragDepthRef.current += 1;
          state.setDragActive(true);
        }}
        onDragOver={(e) => {
          if (!e.dataTransfer?.types?.includes("Files")) return;
          e.preventDefault();
        }}
        onDragLeave={(e) => {
          if (!e.dataTransfer?.types?.includes("Files")) return;
          e.preventDefault();
          dragDepthRef.current = Math.max(0, dragDepthRef.current - 1);
          if (dragDepthRef.current === 0) state.setDragActive(false);
        }}
        onDrop={(e) => {
          if (!e.dataTransfer?.files?.length) return;
          e.preventDefault();
          dragDepthRef.current = 0;
          const names = Array.from(e.dataTransfer.files).map((f) => f.name);
          state.setDroppedFiles(names);
        }}
      >
        {/* 左侧自适应紧凑导航栏 */}
        <aside
          data-testid="mote-sidebar"
          className="flex h-full shrink-0 flex-col transition-[width] duration-200"
          style={{
            width: `${sidebarWidth}px`,
            backgroundColor: "var(--mote-app-bg)",
            borderRight: "1px solid var(--mote-border)",
          }}
        >
          {/* 品牌顶栏（与右侧标题栏精确 46px 等高齐平） */}
          <div
            className="flex h-[46px] shrink-0 items-center justify-between px-3"
            style={{ WebkitAppRegion: "drag" } as React.CSSProperties}
            onMouseDown={() => vm.startWindowDrag()}
          >
            <div className="flex min-w-0 items-center gap-2.5">
              <div
                className="flex h-7 w-7 shrink-0 items-center justify-center rounded-[8px] text-xs font-extrabold tracking-tight shadow-sm"
                style={{
                  backgroundColor: "var(--mote-accent)",
                  color: "var(--mote-on-accent)",
                }}
              >
                M
              </div>
              {!compactSidebar && (
                <div className="min-w-0">
                  <div className="truncate text-[14px] font-bold leading-tight">Mote</div>
                  <div className="truncate text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    v{state.appVersion} · 本地优先
                  </div>
                </div>
              )}
            </div>
          </div>

          {/* 主工坊导航 */}
          <nav className="flex-1 overflow-y-auto px-2 py-2" aria-label="主工坊导航">
            <div className="flex flex-col gap-1">
              {primaryNavRoutes.map((route) => {
                const active = state.activeRoute === route.id;
                return (
                  <button
                    key={route.id}
                    type="button"
                    title={route.label}
                    data-testid={`nav-${route.id}`}
                    onClick={() => vm.navigate(route.id)}
                    className="mote-focus-ring flex h-9 w-full items-center gap-2.5 rounded-[8px] px-2.5 text-[13px] font-medium cursor-pointer transition-colors"
                    style={{
                      justifyContent: compactSidebar ? "center" : "flex-start",
                      backgroundColor: active ? "var(--mote-surface)" : "transparent",
                      color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                      boxShadow: active ? "0 1px 2px rgba(15, 23, 42, 0.06)" : "none",
                      border: active ? "1px solid var(--mote-border)" : "1px solid transparent",
                    }}
                  >
                    <span className="shrink-0">{NavIcons[route.id]}</span>
                    {!compactSidebar && (
                      <span className="flex-1 truncate text-left">{route.shortLabel}</span>
                    )}
                  </button>
                );
              })}
            </div>
          </nav>

          {/* 底部齐平微 Dock（精确 44px 高度与右侧底栏齐平） */}
          <div
            className="flex h-[44px] shrink-0 items-center justify-between gap-1 px-2"
            style={{ borderTop: "1px solid var(--mote-border)" }}
          >
            <button
              type="button"
              title="引擎中心"
              data-testid="nav-engines"
              onClick={() => vm.navigate(MainRouteIds.engines)}
              className="mote-focus-ring flex h-8 flex-1 items-center justify-center gap-1.5 rounded-[7px] px-2 text-xs font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface)]"
              style={{
                backgroundColor: state.activeRoute === MainRouteIds.engines ? "var(--mote-surface)" : "transparent",
                color: state.activeRoute === MainRouteIds.engines ? "var(--mote-accent)" : "var(--mote-text-secondary)",
              }}
            >
              <Cpu size={15} />
              {!compactSidebar && <span className="truncate">引擎</span>}
            </button>
            {!compactSidebar && (
              <button
                type="button"
                title="设置与外观"
                data-testid="nav-settings"
                onClick={() => vm.navigate(MainRouteIds.settings)}
                className="mote-focus-ring flex h-8 flex-1 items-center justify-center gap-1.5 rounded-[7px] px-2 text-xs font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface)]"
                style={{
                  backgroundColor: state.activeRoute === MainRouteIds.settings ? "var(--mote-surface)" : "transparent",
                  color: state.activeRoute === MainRouteIds.settings ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                }}
              >
                <Settings size={15} />
                <span className="truncate">设置</span>
              </button>
            )}
          </div>
        </aside>

        {/* 右侧主画布区（始终占 ≥75% 有效视口） */}
        <div className="flex min-w-0 flex-1 flex-col overflow-hidden">
          {/* 无边框沉浸顶栏（严格单行 ≤4 组，46px 定高） */}
          <header
            className="flex h-[46px] shrink-0 items-center justify-between gap-3 px-3"
            style={{
              backgroundColor: "var(--mote-surface)",
              borderBottom: "1px solid var(--mote-border)",
              WebkitAppRegion: "drag",
            } as React.CSSProperties}
            onMouseDown={(e) => {
              if ((e.target as HTMLElement).closest("button, input")) return;
              vm.startWindowDrag();
            }}
            onDoubleClick={(e) => {
              if ((e.target as HTMLElement).closest("button, input")) return;
              vm.maximizeWindow();
            }}
          >
            {/* 组 1：侧栏折叠 + 当前工坊极简标题 */}
            <div
              className="flex min-w-0 items-center gap-2 shrink-0"
              style={{ WebkitAppRegion: "no-drag" } as React.CSSProperties}
            >
              <button
                type="button"
                aria-label={compactSidebar ? "展开侧边栏" : "收起侧边栏"}
                onClick={() => vm.toggleSidebar()}
                className="inline-flex h-8 w-8 items-center justify-center rounded-[7px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
                style={{ color: "var(--mote-text-secondary)" }}
              >
                {compactSidebar ? <PanelLeftOpen size={15} /> : <PanelLeftClose size={15} />}
              </button>
              <span className="truncate text-[14px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                {activeRouteMeta.label}
              </span>
            </div>

            {/* 组 2：唯一全局检索入口 (Ctrl+K)，聚焦零伸缩 */}
            <button
              type="button"
              data-testid="topbar-command-trigger"
              onClick={() => state.setCommandPaletteOpen(true)}
              className="mote-focus-ring flex h-8 min-w-[160px] max-w-[360px] flex-1 items-center justify-between gap-2 rounded-[8px] px-3 text-xs cursor-pointer transition-colors hover:border-[var(--mote-border-strong)]"
              style={{
                WebkitAppRegion: "no-drag",
                backgroundColor: "var(--mote-app-bg)",
                border: "1px solid var(--mote-border)",
                color: "var(--mote-text-tertiary)",
              } as React.CSSProperties}
            >
              <span className="flex min-w-0 items-center gap-2">
                <Search size={13} className="shrink-0" />
                <span className="truncate">搜索工坊、引擎或快捷动作...</span>
              </span>
              <kbd
                className="shrink-0 rounded px-1.5 py-0.5 font-mono text-[10px]"
                style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
              >
                Ctrl+K
              </kbd>
            </button>

            {/* 组 3：持续运行态（AI 代理状态胶囊） + 组 4：原生窗口三键 */}
            <div
              className="flex items-center gap-2 shrink-0"
              style={{ WebkitAppRegion: "no-drag" } as React.CSSProperties}
            >
              <button
                type="button"
                onClick={() => vm.navigate(MainRouteIds.aihub)}
                className="inline-flex h-8 items-center gap-1.5 rounded-[8px] px-2.5 text-xs font-medium cursor-pointer transition-colors hover:opacity-90"
                style={{
                  backgroundColor: state.proxyStatus?.running
                    ? "var(--mote-success-soft)"
                    : "var(--mote-surface-subtle)",
                  color: state.proxyStatus?.running
                    ? "var(--mote-success)"
                    : "var(--mote-text-secondary)",
                }}
              >
                <span
                  className="h-2 w-2 rounded-full"
                  style={{
                    backgroundColor: state.proxyStatus?.running
                      ? "var(--mote-success)"
                      : "var(--mote-text-tertiary)",
                  }}
                />
                <span className="hidden sm:inline">
                  {state.proxyStatus?.running ? "AI 代理在线" : "AI 代理待机"}
                </span>
              </button>

              {compactSidebar && (
                <button
                  type="button"
                  aria-label="设置"
                  onClick={() => vm.navigate(MainRouteIds.settings)}
                  className="inline-flex h-8 w-8 items-center justify-center rounded-[7px] cursor-pointer hover:bg-[var(--mote-surface-subtle)]"
                  style={{ color: "var(--mote-text-secondary)" }}
                >
                  <Settings size={15} />
                </button>
              )}

              <WindowControls
                onMinimize={() => vm.minimizeWindow()}
                onMaximize={() => vm.maximizeWindow()}
                onClose={() => vm.closeWindow()}
              />
            </div>
          </header>

          {/* 主内容画布（Keep-Alive 保活切换，独立纵滚） */}
          <main className="relative flex-1 overflow-hidden select-text">
            {Array.from(state.visitedRoutes).map((routeId) => {
              const visible = routeId === state.activeRoute;
              return (
                <div
                  key={routeId}
                  style={{ display: visible ? "block" : "none" }}
                  className="h-full w-full overflow-y-auto"
                >
                  {renderRouteBody(routeId)}
                </div>
              );
            })}
          </main>

          {/* 右侧底栏（与左侧微 Dock 精确 44px 齐平） */}
          <footer
            className="flex h-[44px] shrink-0 items-center justify-between px-4 text-xs"
            style={{
              backgroundColor: "var(--mote-surface)",
              borderTop: "1px solid var(--mote-border)",
              color: "var(--mote-text-tertiary)",
            }}
          >
            <div className="flex min-w-0 items-center gap-3">
              <span className="truncate">
                运行平台：<strong style={{ color: "var(--mote-text-secondary)" }}>{state.platformKey}</strong>
              </span>
              {state.enginesSnapshot && (
                <span className="hidden sm:inline truncate">
                  开源引擎就绪 {state.enginesSnapshot.readyCount}/{state.enginesSnapshot.totalCount}
                </span>
              )}
            </div>

            <button
              type="button"
              data-testid="footer-jobs-trigger"
              onClick={() => state.setJobDrawerOpen(true)}
              className="inline-flex h-7 items-center gap-1.5 rounded-[7px] px-2.5 text-xs font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
              style={{
                color: state.activeJobCount > 0 ? "var(--mote-accent)" : "var(--mote-text-secondary)",
              }}
            >
              <Activity size={13} className={state.activeJobCount > 0 ? "animate-pulse" : ""} />
              <span>
                {state.activeJobCount > 0
                  ? `${state.activeJobCount} 项后台任务执行中`
                  : `任务队列 (${state.jobs.length})`}
              </span>
            </button>
          </footer>
        </div>

        {/* 顶层全局交互层 */}
        <CommandPaletteDialog
          open={state.commandPaletteOpen}
          proxyRunning={state.proxyStatus?.running ?? false}
          onClose={() => state.setCommandPaletteOpen(false)}
          onNavigate={(r) => vm.navigate(r)}
          onToggleProxy={() => void vm.toggleProxyQuick()}
          onOpenJobs={() => state.setJobDrawerOpen(true)}
        />
        <JobQueueDrawer
          open={state.jobDrawerOpen}
          jobs={state.jobs}
          onClose={() => state.setJobDrawerOpen(false)}
          onCancel={(id) => void vm.cancelJob(id)}
          onClearCompleted={() => void vm.clearCompletedJobs()}
          onOpenPath={(p) => vm.openPath(p)}
        />
        <GlobalDropOverlay
          dragActive={state.dragActive}
          droppedFiles={state.droppedFileNames}
          onClear={() => state.setDroppedFiles([])}
          onPickAction={handleDropAction}
        />
      </div>
    </NavigationProvider>
  );
};
