import React, { useEffect, useMemo, useRef, useState } from "react";
import * as Tooltip from "@radix-ui/react-tooltip";
import {
  Activity,
  Cpu,
  FileText,
  Film,
  Image as ImageIcon,
  Inbox,
  Layers,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  Search,
  Settings,
  Sparkles,
  Sun,
  Terminal,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { useObserveState, useScopedViewModel, type LocalFileRef } from "@mote/core-foundation";
import {
  MainRouteIds,
  MoteRoutes,
  NavigationProvider,
  type DropActionSuggestion,
  type FileRelayPayload,
  type MainRouteId,
} from "@mote/core-navigation";
import { normalizeSettingsSnapshot } from "@mote/domain";
import { useMoteTheme, WindowControls } from "@mote/core-design-system";
import { CommandPaletteDialog } from "./CommandPaletteDialog";
import { FileTrayDrawer } from "./FileTrayDrawer";
import { GlobalDropOverlay } from "./GlobalDropOverlay";
import { HubOverviewPage } from "./HubOverviewPage";
import { JobQueueDrawer } from "./JobQueueDrawer";
import { getDefaultRouteMeta, ShellViewModel } from "./ShellViewModel";

export type RouteRendererMap = Partial<Record<MainRouteId, () => React.ReactNode>>;

const NavIcons: Record<MainRouteId, React.ReactNode> = {
  hub: <Layers size={18} strokeWidth={1.75} />,
  aihub: <Sparkles size={18} strokeWidth={1.75} />,
  vision: <ImageIcon size={18} strokeWidth={1.75} />,
  doc: <FileText size={18} strokeWidth={1.75} />,
  media: <Film size={18} strokeWidth={1.75} />,
  sysgeek: <Terminal size={18} strokeWidth={1.75} />,
  engines: <Cpu size={17} strokeWidth={1.75} />,
  settings: <Settings size={17} strokeWidth={1.75} />,
};

const RailTooltipButton: React.FC<{
  readonly label: string;
  readonly active?: boolean;
  readonly compact: boolean;
  readonly badge?: number;
  readonly dotColor?: string;
  readonly testId?: string;
  readonly onClick: () => void;
  readonly icon: React.ReactNode;
}> = ({ label, active = false, compact, badge, dotColor, testId, onClick, icon }) => {
  const btn = (
    <button
      type="button"
      data-testid={testId}
      aria-label={label}
      onClick={onClick}
      className="mote-focus-ring relative flex h-10 w-full items-center gap-2.5 rounded-[11px] px-2.5 text-[13px] font-medium cursor-pointer transition-all duration-150"
      style={{
        justifyContent: compact ? "center" : "flex-start",
        backgroundColor: active ? "var(--mote-accent-soft)" : "transparent",
        color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
      }}
    >
      {active && (
        <span
          className="pointer-events-none absolute left-0 top-1/2 h-4 w-[3px] -translate-y-1/2 rounded-r-full"
          style={{ backgroundColor: "var(--mote-accent)" }}
        />
      )}
      <span className="relative inline-flex shrink-0">
        {icon}
        {dotColor && (
          <span
            className="absolute -right-0.5 -top-0.5 h-2 w-2 rounded-full ring-2 ring-[var(--mote-rail-bg)]"
            style={{ backgroundColor: dotColor }}
          />
        )}
      </span>
      {!compact && <span className="flex-1 truncate text-left">{label}</span>}
      {badge !== undefined && badge > 0 && (
        <span
          className={
            compact
              ? "pointer-events-none absolute right-1 top-1 inline-flex h-4 min-w-[16px] items-center justify-center rounded-full px-1 font-mono text-[9px] font-bold"
              : "inline-flex h-4 min-w-[18px] items-center justify-center rounded-full px-1.5 font-mono text-[10px] font-semibold"
          }
          style={{
            backgroundColor: "var(--mote-accent)",
            color: "var(--mote-on-accent)",
          }}
        >
          {badge}
        </span>
      )}
    </button>
  );

  if (!compact) return btn;

  return (
    <Tooltip.Root delayDuration={240}>
      <Tooltip.Trigger asChild>{btn}</Tooltip.Trigger>
      <Tooltip.Portal>
        <Tooltip.Content
          side="right"
          sideOffset={10}
          className="mote-animate-fade z-[970] rounded-[8px] px-2.5 py-1.5 text-xs font-medium"
          style={{
            backgroundColor: "var(--mote-text-primary)",
            color: "var(--mote-surface)",
            boxShadow: "var(--mote-shadow-float)",
          }}
        >
          {label}
        </Tooltip.Content>
      </Tooltip.Portal>
    </Tooltip.Root>
  );
};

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

  const compactSidebar = state.sidebarCollapsed || viewportWidth < 960;
  const sidebarWidth = compactSidebar ? 60 : 182;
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
      openFileTray: () => state.setFileTrayOpen(true),
      fileTray: state.fileTray,
      addToFileTray: (files: readonly LocalFileRef[], sourceLabel?: string) => state.addToFileTray(files, sourceLabel),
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
    if (routeId === MainRouteIds.hub) {
      return (
        <HubOverviewPage
          enginesSnapshot={state.enginesSnapshot}
          quotaSummary={state.quotaSummary}
          activeJobCount={state.activeJobCount}
          fileTray={state.fileTray}
          onNavigate={(r) => vm.navigate(r)}
          onOpenJobs={() => state.setJobDrawerOpen(true)}
          onOpenFileTray={() => state.setFileTrayOpen(true)}
          onPickNativeFiles={() => void vm.pickNativeFiles(true)}
          onStageBrowserFiles={(files) => void vm.stageBrowserFiles(files, true)}
          onRelay={(payload) => vm.relayToWorkshop(payload)}
        />
      );
    }
    const customRenderer = routeRenderers[routeId];
    return customRenderer ? customRenderer() : null;
  };

  return (
    <Tooltip.Provider>
      <NavigationProvider value={navCtx}>
        <div
          className="flex h-screen w-screen flex-col overflow-hidden select-none"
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
          {/* 极薄 36px 原生风窗口标题栏：零冗余、把 96% 垂直空间归还画布 */}
          <header
            className="flex h-[36px] shrink-0 items-center justify-between px-3"
            style={{
              backgroundColor: "var(--mote-rail-bg)",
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
            <div className="flex min-w-0 items-center gap-2">
              <span
                className="inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-[5px] text-[10px] font-black"
                style={{ backgroundColor: "var(--mote-accent)", color: "var(--mote-on-accent)" }}
              >
                M
              </span>
              <span className="text-[12px] font-semibold tracking-tight" style={{ color: "var(--mote-text-primary)" }}>
                Mote
              </span>
              <span className="text-[11px]" style={{ color: "var(--mote-border-strong)" }}>/</span>
              <span className="truncate text-[12px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                {activeRouteMeta.label}
              </span>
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
                <Search size={13} />
                <span className="hidden md:inline font-mono text-[10px]">Ctrl+K</span>
              </button>

              {state.activeJobCount > 0 && (
                <button
                  type="button"
                  onClick={() => state.setJobDrawerOpen(true)}
                  className="inline-flex h-7 items-center gap-1.5 rounded-full px-2.5 text-[11px] font-medium cursor-pointer"
                  style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
                >
                  <Activity size={12} className="animate-pulse" />
                  <span className="font-mono tabular-nums">{state.activeJobCount}</span>
                </button>
              )}

              <button
                type="button"
                title={theme.resolvedDark ? "切换浅色外观" : "切换冷夜深色"}
                aria-label="切换明暗主题"
                onClick={toggleQuickTheme}
                className="mote-focus-ring inline-flex h-7 w-7 items-center justify-center rounded-[7px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
                style={{ color: "var(--mote-text-secondary)" }}
              >
                {theme.resolvedDark ? <Sun size={13} /> : <Moon size={13} />}
              </button>

              <div className="mx-0.5 h-3.5 w-px" style={{ backgroundColor: "var(--mote-border)" }} />

              <WindowControls
                onMinimize={() => vm.minimizeWindow()}
                onMaximize={() => vm.maximizeWindow()}
                onClose={() => vm.closeWindow()}
              />
            </div>
          </header>

          {/* 主体：左侧极简 60px 图标轨 + 右侧沉浸画布 */}
          <div className="flex min-h-0 flex-1 overflow-hidden">
            <aside
              data-testid="mote-sidebar"
              className="flex h-full shrink-0 flex-col justify-between py-3 transition-[width] duration-200"
              style={{
                width: `${sidebarWidth}px`,
                backgroundColor: "var(--mote-rail-bg)",
                borderRight: "1px solid var(--mote-border)",
              }}
            >
              {/* 顶部主工坊图标轨 */}
              <div className="flex flex-col gap-2 px-2">
                <button
                  type="button"
                  title="返回工作台总览"
                  onClick={() => vm.navigate(MainRouteIds.hub)}
                  className="mote-focus-ring mx-auto mb-1 flex h-10 w-full items-center gap-2.5 rounded-[12px] px-2 cursor-pointer transition-all hover:brightness-95"
                  style={{
                    justifyContent: compactSidebar ? "center" : "flex-start",
                    background: "linear-gradient(135deg, var(--mote-accent) 0%, var(--mote-accent-hover) 100%)",
                    color: "var(--mote-on-accent)",
                    boxShadow: "0 4px 12px -4px var(--mote-accent-ring)",
                  }}
                >
                  <svg width="20" height="20" viewBox="0 0 64 64" className="shrink-0" aria-hidden="true">
                    <path
                      d="M15 47V18l17 16 17-16v29"
                      fill="none"
                      stroke="currentColor"
                      strokeWidth="6.5"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                    <circle cx="32" cy="14" r="4" fill="#67E8F9" />
                  </svg>
                  {!compactSidebar && (
                    <span className="truncate text-[13px] font-bold tracking-tight">Mote Studio</span>
                  )}
                </button>

                <nav className="flex flex-col gap-1" aria-label="主工坊导航">
                  {primaryNavRoutes.map((route) => (
                    <RailTooltipButton
                      key={route.id}
                      label={route.shortLabel}
                      active={state.activeRoute === route.id}
                      compact={compactSidebar}
                      testId={`nav-${route.id}`}
                      onClick={() => vm.navigate(route.id)}
                      icon={NavIcons[route.id]}
                    />
                  ))}
                </nav>
              </div>

              {/* 底部系统功能微区 */}
              <div
                className="flex flex-col gap-1 px-2 pt-2.5"
                style={{ borderTop: "1px solid var(--mote-border)" }}
              >
                <RailTooltipButton
                  label="引擎中心"
                  active={state.activeRoute === MainRouteIds.engines}
                  compact={compactSidebar}
                  dotColor={
                    state.enginesSnapshot && state.enginesSnapshot.readyCount > 0
                      ? "var(--mote-success)"
                      : undefined
                  }
                  testId="nav-engines"
                  onClick={() => vm.navigate(MainRouteIds.engines)}
                  icon={NavIcons.engines}
                />
                <RailTooltipButton
                  label="文件暂存箱"
                  active={state.fileTrayOpen}
                  compact={compactSidebar}
                  badge={state.fileTray.length}
                  testId="footer-filetray-trigger"
                  onClick={() => state.setFileTrayOpen(true)}
                  icon={<Inbox size={17} strokeWidth={1.75} />}
                />
                <RailTooltipButton
                  label="任务队列"
                  active={state.jobDrawerOpen}
                  compact={compactSidebar}
                  badge={state.activeJobCount}
                  testId="footer-jobs-trigger"
                  onClick={() => state.setJobDrawerOpen(true)}
                  icon={<Activity size={17} strokeWidth={1.75} className={state.activeJobCount > 0 ? "animate-pulse" : ""} />}
                />
                <RailTooltipButton
                  label="设置"
                  active={state.activeRoute === MainRouteIds.settings}
                  compact={compactSidebar}
                  testId="nav-settings"
                  onClick={() => vm.navigate(MainRouteIds.settings)}
                  icon={NavIcons.settings}
                />
                {viewportWidth >= 960 && (
                  <RailTooltipButton
                    label={compactSidebar ? "展开侧栏" : "收起侧栏"}
                    compact={compactSidebar}
                    onClick={() => vm.toggleSidebar()}
                    icon={compactSidebar ? <PanelLeftOpen size={16} strokeWidth={1.75} /> : <PanelLeftClose size={16} strokeWidth={1.75} />}
                  />
                )}
              </div>
            </aside>

            {/* 主工作区（Keep-Alive 零闪烁切换，100% 纵滚独立） */}
            <main className="relative min-w-0 flex-1 overflow-hidden select-text">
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
            onNavigateDocSubTool={(toolId) =>
              vm.relayToWorkshop({
                targetRoute: MainRouteIds.doc,
                subTab: toolId,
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
