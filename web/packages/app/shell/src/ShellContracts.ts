import {
  BuiltInToolboxRouteMeta,
  getRegisteredRoutes,
  getRouteMetaById,
  MainRouteIds,
  normalizePinnedRouteIds,
  type MainRouteId,
  type RouteMeta,
} from "@mote/core-navigation";

export const ShellSidebarModes = {
  expanded: "expanded",
  rail: "rail",
  hidden: "hidden",
} as const;

export type ShellSidebarMode =
  (typeof ShellSidebarModes)[keyof typeof ShellSidebarModes];

export function normalizeShellSidebarMode(
  raw: string | null | undefined,
  legacyHidden = false,
): ShellSidebarMode {
  const trimmed = (raw ?? "").trim();
  if (trimmed === ShellSidebarModes.rail) return ShellSidebarModes.rail;
  if (trimmed === ShellSidebarModes.hidden) return ShellSidebarModes.hidden;
  if (trimmed === ShellSidebarModes.expanded) {
    return legacyHidden ? ShellSidebarModes.hidden : ShellSidebarModes.expanded;
  }
  return legacyHidden ? ShellSidebarModes.hidden : ShellSidebarModes.expanded;
}

export function nextShellSidebarMode(current: ShellSidebarMode): ShellSidebarMode {
  if (current === ShellSidebarModes.expanded) return ShellSidebarModes.rail;
  if (current === ShellSidebarModes.rail) return ShellSidebarModes.hidden;
  return ShellSidebarModes.expanded;
}

export const SideNavItemStatus = {
  Fixed: "Fixed",
  Pinned: "Pinned",
  TransientSelected: "TransientSelected",
} as const;

export type SideNavItemStatusType =
  (typeof SideNavItemStatus)[keyof typeof SideNavItemStatus];

export interface MoteSideNavItem {
  readonly routeId: MainRouteId;
  readonly label: string;
  readonly fullLabel: string;
  readonly status: SideNavItemStatusType;
  readonly removable: boolean;
  readonly showDragHandle: boolean;
}

export const ShellTestTags = {
  sidebar: "mote-sidebar",
  sidebarResizeHandle: "mote-sidebar-resize-handle",
  sidebarToggle: "topbar-sidebar-toggle",
  footer: "mote-sidebar-footer",
  settingsButton: "nav-settings",
  toolbox: "mote-toolbox-page",
  toolboxSearch: "toolbox-search-input",
  item: (routeId: string) => `nav-${routeId}`,
  dragHandle: (routeId: string) => `side-nav-drag-handle-${routeId}`,
  quickRemove: (routeId: string) => `side-nav-quick-remove-${routeId}`,
  toolboxCard: (routeId: string) => `toolbox-card-${routeId}`,
  toolboxPinAction: (routeId: string) => `toolbox-pin-action-${routeId}`,
} as const;

export function getToolboxRouteMetas(): readonly RouteMeta[] {
  return getRegisteredRoutes().filter((route) => route.visibleInToolbox);
}

export const FixedToolboxNavItem: MoteSideNavItem = {
  routeId: MainRouteIds.toolbox,
  label: BuiltInToolboxRouteMeta.shortLabel,
  fullLabel: BuiltInToolboxRouteMeta.label,
  status: SideNavItemStatus.Fixed,
  removable: false,
  showDragHandle: false,
};

/**
 * 构建侧边栏主导航列表：所有已固定工坊（可拖拽排序、右键快速移除）+
 * 若当前激活的是一个未固定工坊，则在末尾附加临时选中项（不污染已固定列表）。
 */
export function buildSideNavItems(
  pinnedRouteIds: readonly MainRouteId[],
  activeRoute: MainRouteId,
): MoteSideNavItem[] {
  const normalizedPinned = normalizePinnedRouteIds(pinnedRouteIds);
  const items: MoteSideNavItem[] = [];

  for (const id of normalizedPinned) {
    const meta = getRouteMetaById(id);
    if (!meta) continue;
    items.push({
      routeId: meta.id,
      label: meta.shortLabel,
      fullLabel: meta.label,
      status: SideNavItemStatus.Pinned,
      removable: true,
      showDragHandle: true,
    });
  }

  if (
    activeRoute !== MainRouteIds.toolbox &&
    activeRoute !== MainRouteIds.settings &&
    !normalizedPinned.includes(activeRoute)
  ) {
    const meta = getRouteMetaById(activeRoute);
    if (meta && meta.pinEligible) {
      items.push({
        routeId: meta.id,
        label: meta.shortLabel,
        fullLabel: meta.label,
        status: SideNavItemStatus.TransientSelected,
        removable: false,
        showDragHandle: false,
      });
    }
  }

  return items;
}

/**
 * 按可见固定项索引重排完整固定路由列表（与 easy_kit 一致，支持 oldIndex -> newIndex 插入语义）。
 */
export function reorderVisiblePinnedRoutes(
  pinnedRouteIds: readonly MainRouteId[],
  visiblePinnedIds: readonly MainRouteId[],
  oldIndex: number,
  newIndex: number,
): MainRouteId[] {
  if (
    oldIndex < 0 ||
    oldIndex >= visiblePinnedIds.length ||
    newIndex < 0 ||
    newIndex > visiblePinnedIds.length
  ) {
    return normalizePinnedRouteIds(pinnedRouteIds);
  }
  const adjustedTarget = newIndex > oldIndex ? newIndex - 1 : newIndex;
  if (adjustedTarget === oldIndex) {
    return normalizePinnedRouteIds(pinnedRouteIds);
  }

  const nextVisible = [...visiblePinnedIds];
  const [moved] = nextVisible.splice(oldIndex, 1);
  if (!moved) {
    return normalizePinnedRouteIds(pinnedRouteIds);
  }
  nextVisible.splice(adjustedTarget, 0, moved);

  const visibleSet = new Set<MainRouteId>(visiblePinnedIds);
  const merged: MainRouteId[] = [];
  let cursor = 0;
  for (const id of normalizePinnedRouteIds(pinnedRouteIds)) {
    if (visibleSet.has(id)) {
      const replacement = nextVisible[cursor++];
      if (replacement) merged.push(replacement);
    } else {
      merged.push(id);
    }
  }
  return normalizePinnedRouteIds(merged);
}
