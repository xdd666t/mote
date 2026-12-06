import React, { useEffect, useMemo, useRef, useState } from "react";
import * as Tooltip from "@radix-ui/react-tooltip";
import {
  Activity,
  Inbox,
  Moon,
  PanelLeftClose,
  PanelLeftDashed,
  PanelLeftOpen,
  Search,
  Sun,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { useObserveState, useScopedViewModel, type LocalFileRef } from "@mote/core-foundation";
import {
  MainRouteIds,
  NavigationProvider,
  type DropActionSuggestion,
  type FileRelayPayload,
  type MainRouteId,
} from "@mote/core-navigation";
import { normalizeSettingsSnapshot } from "@mote/domain";
import { notifyMoteRouteChange, useMoteTheme, WindowControls } from "@mote/core-design-system";
import { CommandPaletteDialog } from "./CommandPaletteDialog";
import { FileTrayDrawer } from "./FileTrayDrawer";
import { GlobalDropOverlay } from "./GlobalDropOverlay";
import { JobQueueDrawer } from "./JobQueueDrawer";
import { ShellSidebarModes, ShellTestTags } from "./ShellContracts";
import { ShellFooter } from "./ShellFooter";
import { ShellLayoutSpec } from "./ShellSpecs";
import { getDefaultRouteMeta, ShellViewModel } from "./ShellViewModel";
import { SidebarHeader } from "./SidebarHeader";
import { SidebarResizeHandle } from "./SidebarResizeHandle";
import { SideNav } from "./SideNav";
import { ToolboxPage } from "./ToolboxPage";

export type RouteRendererMap = Partial<Record<MainRouteId, () => React.ReactNode>>;

export const ShellPage: React.FC<{
  readonly routeRenderers: RouteRendererMap;
}> = ({ routeRenderers }) => {
  const env = useAppEnvironment();
  const theme = useMoteTheme();
  const vm = useScopedViewModel(() => new ShellViewModel(env));
  const state = useObserveState(vm.state);

  const [viewportWidth, setViewportWidth] = useState<number>(() =>
    typeof window !== "undefined" ? window.innerWidth : 1280,
  );
  const [resizingSidebar, setResizingSidebar] = useState(false);
  const dragDepthRef = useRef(0);
  const prevRouteRef = useRef<string | undefined>(undefined);

  useEffect(() => {
    notifyMoteRouteChange(state.activeRoute, prevRouteRef.current);
    prevRouteRef.current = state.activeRoute;
  }, [state.activeRoute]);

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

  const shellLayout = ShellLayoutSpec.forWidth(
    viewportWidth,
    state.sidebarWidth,
    state.sidebarMode,
  );
  const maxSidebarWidth = ShellLayoutSpec.maxSidebarWidthForViewport(viewportWidth);
  const activeRouteMeta = getDefaultRouteMeta(state.activeRoute);
  const isRailSidebar = state.sidebarMode === ShellSidebarModes.rail;
  const isHiddenSidebar = state.sidebarMode === ShellSidebarModes.hidden;
  const sidebarToggleMeta =
    state.sidebarMode === ShellSidebarModes.expanded
      ? { label: "切换为单图标侧边栏", title: "切换为单图标侧边栏（展开 → 单图标 → 隐藏）" }
      : state.sidebarMode === ShellSidebarModes.rail
        ? { label: "隐藏侧边栏", title: "隐藏侧边栏（全幅画布）" }
        : { label: "展开侧边栏", title: "展开侧边栏" };

  const navCtx = useMemo(
    () => ({
      activeRoute: state.activeRoute,
      navigate: (route: MainRouteId, opts?: { highlightEngineId?: string }) =>
        vm.navigate(route, opts),
      highlightEngineId: state.highlightEngineId,
      clearHighlightEngine: () => state.clearHighlightEngine(),
      openJobDrawer: () => state.setJobDrawerOpen(true),
      openCommandPalette: () => state.setCommandPaletteOpen(true),
      openFileTray: () => state.setFileTrayOpen(true),
      fileTray: state.fileTray,
      addToFileTray: (files: readonly LocalFileRef[], sourceLabel?: string) =>
        state.addToFileTray(files, sourceLabel),
      removeFromFileTray: (token: string) => state.removeFromFileTray(token),
      clearFileTray: () => state.clearFileTray(),
      pendingRelay: state.pendingRelay,
      relayToWorkshop: (payload: Omit<FileRelayPayload, "id">) => vm.relayToWorkshop(payload),
      consumeRelay: (route: MainRouteId) => vm.consumeRelay(route),
    }),
    [state, state.activeRoute, state.highlightEngineId, state.fileTray, state.pendingRelay, vm],
  );

  const handleDropAction = (action: DropActionSuggestion, files: readonly LocalFileRef[]) => {
    state.setDroppedFiles([]);
    vm.relayToWorkshop({
      targetRoute: action.targetRoute,
      subTab: action.subTab,
      files,
      sourceLabel: "全局投递",
    });
  };

  const toggleQuickTheme = () => {
    const nextMode = theme.resolvedDark ? "light" : "dark";
    theme.applyAppearance({ themeMode: nextMode });
    env.traceManager.set("settings.theme_mode", nextMode);
    void env.backend
      .call("settings.snapshot", {})
      .then((raw) => {
        const norm = normalizeSettingsSnapshot(raw);
        return env.backend.call("settings.update", {
          ...norm.settings,
          appearance: { ...norm.settings.appearance, themeMode: nextMode },
        } as unknown as Record<string, unknown>);
      })
      .catch(() => {});
  };

  const renderRouteBody = (routeId: MainRouteId): React.ReactNode => {
    if (routeId === MainRouteIds.toolbox) {
      return (
        <ToolboxPage
          pinnedRouteIds={state.pinnedRouteIds}
          searchQuery={state.toolboxSearchQuery}
          onSearchQueryChange={(query) => vm.setToolboxSearchQuery(query)}
          onTogglePin={(id) => vm.togglePinRoute(id)}
          onOpenRoute={(id) => vm.navigate(id)}
        />
      );
    }
    const customRenderer = routeRenderers[routeId];
    return customRenderer ? customRenderer() : null;
  };

  return (
    <Tooltip.Provider delayDuration={200}>
      <NavigationProvider value={navCtx}>
      <div
        className="flex h-screen w-screen flex-row overflow-hidden select-none"
        style={{ backgroundColor: "var(--mote-app-bg)", color: "var(--mote-text-primary)" }}
        onDragEnter={(e) => {
          if (e.defaultPrevented || !e.dataTransfer?.types?.includes("Files")) return;
          if ((e.target as HTMLElement | null)?.closest?.('[data-mote-local-drop-zone="true"]')) return;
          e.preventDefault();
          dragDepthRef.current += 1;
          state.setDragActive(true);
        }}
        onDragOver={(e) => {
          if (e.defaultPrevented || !e.dataTransfer?.types?.includes("Files")) return;
          if ((e.target as HTMLElement | null)?.closest?.('[data-mote-local-drop-zone="true"]')) return;
          e.preventDefault();
        }}
        onDragLeave={(e) => {
          if (e.defaultPrevented || !e.dataTransfer?.types?.includes("Files")) return;
          if ((e.target as HTMLElement | null)?.closest?.('[data-mote-local-drop-zone="true"]')) return;
          e.preventDefault();
          dragDepthRef.current = Math.max(0, dragDepthRef.current - 1);
          if (dragDepthRef.current === 0) state.setDragActive(false);
        }}
        onDrop={(e) => {
          if (e.defaultPrevented || !e.dataTransfer?.files?.length) return;
          if ((e.target as HTMLElement | null)?.closest?.('[data-mote-local-drop-zone="true"]')) {
            dragDepthRef.current = 0;
            state.setDragActive(false);
            return;
          }
          e.preventDefault();
          dragDepthRef.current = 0;
          void vm.stageBrowserFiles(e.dataTransfer.files, true);
        }}
      >
        {/* 左侧 100vh 全高侧边栏（支持图文展开 / 60px 单图标轨 / 完全隐藏三态） */}
        {!isHiddenSidebar && (
          <>
            <aside
              data-testid={ShellTestTags.sidebar}
              data-sidebar-mode={state.sidebarMode}
              className="flex h-full shrink-0 flex-col overflow-hidden"
              style={{
                width: `${shellLayout.sidebarWidth}px`,
                backgroundColor: "var(--mote-rail-bg)",
                borderRight: `${shellLayout.borderWidth}px solid var(--mote-border)`,
                transition: resizingSidebar ? "none" : "width 140ms ease",
              }}
            >
              <SidebarHeader
                compactSidebar={shellLayout.compactSidebar}
                iconOnly={shellLayout.iconOnly}
                onStartDrag={() => vm.startWindowDrag()}
                onMaximize={() => vm.maximizeWindow()}
              />

              <div style={{ height: `${shellLayout.headerBottomSpacing}px`, flexShrink: 0 }} />

              <SideNav
                items={state.sideNavItems}
                selectedRouteId={state.activeRoute}
                compactSidebar={shellLayout.compactSidebar}
                iconOnly={shellLayout.iconOnly}
                quickRemoveRouteId={state.quickRemoveRouteId}
                onQuickRemoveRequested={(id) => vm.requestQuickRemove(id)}
                onQuickRemoveDismissed={(id) => vm.dismissQuickRemove(id)}
                onSelect={(id) => vm.navigate(id)}
                onRemove={(id) => vm.unpinRoute(id)}
                onMoveItem={(oldIndex, newIndex) =>
                  vm.moveVisiblePinnedRoute(oldIndex, newIndex)
                }
              />

              <ShellFooter
                version={state.appVersion}
                settingsSelected={state.activeRoute === MainRouteIds.settings}
                compactSidebar={shellLayout.compactSidebar}
                iconOnly={shellLayout.iconOnly}
                onSelectSettings={() => vm.navigate(MainRouteIds.settings)}
              />
            </aside>

            {!isRailSidebar && (
              <SidebarResizeHandle
                currentWidth={shellLayout.sidebarWidth}
                minWidth={ShellLayoutSpec.minSidebarWidth}
                maxWidth={maxSidebarWidth}
                onPreviewWidth={(w) => vm.previewSidebarWidth(w, viewportWidth)}
                onCommitWidth={(w) => vm.commitSidebarWidth(w, viewportWidth)}
                onResetWidth={() => vm.resetSidebarWidth()}
                onDraggingChange={setResizingSidebar}
              />
            )}
          </>
        )}

        {/* 右侧主栏：极薄 36px 顶栏 + Keep-Alive 沉浸主画布 */}
        <div className="flex h-full min-w-0 flex-1 flex-col overflow-hidden">
          <header
            className="flex h-[36px] shrink-0 items-center justify-between gap-2 px-2.5"
            style={
              {
                backgroundColor: "var(--mote-surface)",
                borderBottom: "1px solid var(--mote-border)",
                WebkitAppRegion: "drag",
              } as React.CSSProperties
            }
            onMouseDown={(e) => {
              if (e.button !== 0 || (e.target as HTMLElement).closest("button, input")) return;
              vm.startWindowDrag();
            }}
            onDoubleClick={(e) => {
              if (e.button !== 0 || (e.target as HTMLElement).closest("button, input")) return;
              vm.maximizeWindow();
            }}
          >
            <div className="flex min-w-0 items-center gap-1.5">
              <button
                type="button"
                data-testid={ShellTestTags.sidebarToggle}
                aria-label={sidebarToggleMeta.label}
                title={sidebarToggleMeta.title}
                onClick={() => vm.cycleSidebarMode()}
                className="mote-focus-ring inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-[7px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
                style={
                  {
                    color: "var(--mote-text-secondary)",
                    WebkitAppRegion: "no-drag",
                  } as React.CSSProperties
                }
              >
                {isHiddenSidebar ? (
                  <PanelLeftOpen size={15} strokeWidth={1.75} />
                ) : isRailSidebar ? (
                  <PanelLeftDashed size={15} strokeWidth={1.75} />
                ) : (
                  <PanelLeftClose size={15} strokeWidth={1.75} />
                )}
              </button>

              {isHiddenSidebar && (
                <>
                  <span
                    className="inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-[5px] text-[10px] font-black"
                    style={{
                      backgroundColor: "var(--mote-accent)",
                      color: "var(--mote-on-accent)",
                    }}
                  >
                    M
                  </span>
                  <span
                    className="text-[12px] font-semibold tracking-tight shrink-0"
                    style={{ color: "var(--mote-text-primary)" }}
                  >
                    Mote
                  </span>
                  <span className="text-[11px] shrink-0" style={{ color: "var(--mote-border-strong)" }}>
                    /
                  </span>
                </>
              )}

              <span
                className="truncate text-[12px] font-semibold"
                style={{ color: "var(--mote-text-primary)" }}
              >
                {activeRouteMeta.label}
              </span>
              {state.activeRoute === MainRouteIds.settings && (
                <span
                  data-testid="topbar-settings-version"
                  className="shrink-0 rounded-full px-2 py-0.5 font-mono text-[10.5px] font-medium"
                  style={{
                    backgroundColor: "var(--mote-surface-subtle)",
                    color: "var(--mote-text-tertiary)",
                  }}
                >
                  v{state.appVersion.trim().replace(/^[vV]/, "") || "0.1.0"}
                </span>
              )}
            </div>

            <div
              className="flex items-center gap-1 shrink-0"
              style={{ WebkitAppRegion: "no-drag" } as React.CSSProperties}
            >
              <button
                type="button"
                data-testid="topbar-command-trigger"
                title="快速搜索 (Ctrl+K)"
                aria-label="全局命令搜索"
                onClick={() => state.setCommandPaletteOpen(true)}
                className="mote-focus-ring inline-flex h-7 items-center gap-1.5 rounded-[7px] px-2 text-[11px] font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
                style={{ color: "var(--mote-text-tertiary)" }}
              >
                <Search size={13} strokeWidth={1.8} />
                <span className="hidden md:inline font-mono text-[10px]">Ctrl+K</span>
              </button>

              <button
                type="button"
                data-testid="topbar-filetray-trigger"
                title="文件暂存箱"
                aria-label="文件暂存箱"
                aria-pressed={state.fileTrayOpen}
                onClick={() => state.setFileTrayOpen(true)}
                className="mote-focus-ring inline-flex h-7 items-center gap-1.5 rounded-[7px] px-2 text-[11px] font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
                style={{
                  backgroundColor: state.fileTrayOpen ? "var(--mote-accent-soft)" : "transparent",
                  color: state.fileTrayOpen ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                }}
              >
                <Inbox size={14} strokeWidth={1.75} />
                {state.fileTray.length > 0 && (
                  <span
                    className="inline-flex h-4 min-w-[16px] items-center justify-center rounded-full px-1 font-mono text-[10px] font-semibold tabular-nums"
                    style={{
                      backgroundColor: "var(--mote-accent-soft)",
                      color: "var(--mote-accent)",
                    }}
                  >
                    {state.fileTray.length}
                  </span>
                )}
              </button>

              <button
                type="button"
                data-testid="topbar-jobs-trigger"
                title="后台任务队列"
                aria-label="后台任务队列"
                aria-pressed={state.jobDrawerOpen}
                onClick={() => state.setJobDrawerOpen(true)}
                className="mote-focus-ring inline-flex h-7 items-center gap-1.5 rounded-[7px] px-2 text-[11px] font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
                style={{
                  backgroundColor:
                    state.activeJobCount > 0 || state.jobDrawerOpen
                      ? "var(--mote-accent-soft)"
                      : "transparent",
                  color:
                    state.activeJobCount > 0 || state.jobDrawerOpen
                      ? "var(--mote-accent)"
                      : "var(--mote-text-secondary)",
                }}
              >
                <Activity
                  size={14}
                  strokeWidth={1.75}
                  className={state.activeJobCount > 0 ? "animate-pulse" : ""}
                />
                {state.activeJobCount > 0 && (
                  <span className="font-mono text-[10px] font-semibold tabular-nums">
                    {state.activeJobCount}
                  </span>
                )}
              </button>

              <button
                type="button"
                data-testid="topbar-theme-toggle"
                title={theme.resolvedDark ? "切换浅色外观" : "切换冷夜深色"}
                aria-label="切换明暗主题"
                onClick={toggleQuickTheme}
                className="mote-focus-ring inline-flex h-7 w-7 items-center justify-center rounded-[7px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
                style={{ color: "var(--mote-text-secondary)" }}
              >
                {theme.resolvedDark ? (
                  <Sun size={14} strokeWidth={1.75} />
                ) : (
                  <Moon size={14} strokeWidth={1.75} />
                )}
              </button>

              <div className="mx-0.5 h-3.5 w-px" style={{ backgroundColor: "var(--mote-border)" }} />

              <WindowControls
                onMinimize={() => vm.minimizeWindow()}
                onMaximize={() => vm.maximizeWindow()}
                onClose={() => vm.closeWindow()}
              />
            </div>
          </header>

          {/* 主工作区（Keep-Alive 零闪烁切换，100% 独立纵滚） */}
          <main className="relative min-h-0 min-w-0 flex-1 overflow-hidden select-text">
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
        </div>

        <CommandPaletteDialog
          open={state.commandPaletteOpen}
          onClose={() => state.setCommandPaletteOpen(false)}
          onNavigate={(r) => vm.navigate(r)}
          onRunCommandEntry={(targetRoute, subTab) =>
            vm.relayToWorkshop({
              targetRoute,
              subTab,
              files: [],
              sourceLabel: "命令面板",
            })
          }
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
        <FileTrayDrawer
          open={state.fileTrayOpen}
          files={state.fileTray}
          onClose={() => state.setFileTrayOpen(false)}
          onPickFiles={() => void vm.pickNativeFiles(false)}
          onRemove={(token) => state.removeFromFileTray(token)}
          onClear={() => state.clearFileTray()}
          onOpenPath={(p) => vm.openPath(p)}
          onRelay={(targetRoute, files, subTab) =>
            vm.relayToWorkshop({ targetRoute, subTab, files, sourceLabel: "文件暂存箱" })
          }
        />
        <GlobalDropOverlay
          dragActive={state.dragActive}
          staging={state.stagingDrop}
          droppedFiles={state.droppedFiles}
          onClear={() => state.setDroppedFiles([])}
          onPickAction={handleDropAction}
        />
      </div>
    </NavigationProvider>
    </Tooltip.Provider>
  );
};
