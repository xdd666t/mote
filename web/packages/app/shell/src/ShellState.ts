import { ObservableStateBase, type LocalFileRef } from "@mote/core-foundation";
import {
  getDefaultHomeRouteId,
  getDefaultPinnedRouteIds,
  normalizePinnedRouteIds,
  type FileRelayPayload,
  type MainRouteId,
} from "@mote/core-navigation";
import type { JobRecord } from "@mote/domain";
import {
  buildSideNavItems,
  ShellSidebarModes,
  SideNavItemStatus,
  type MoteSideNavItem,
  type ShellSidebarMode,
} from "./ShellContracts";

export class ShellState extends ObservableStateBase {
  public activeRoute: MainRouteId = getDefaultHomeRouteId();
  public visitedRoutes: Set<MainRouteId> = new Set([getDefaultHomeRouteId()]);
  public sidebarMode: ShellSidebarMode = ShellSidebarModes.expanded;
  public sidebarWidth: number | null = null;
  public pinnedRouteIds: MainRouteId[] = [...getDefaultPinnedRouteIds()];
  public quickRemoveRouteId: MainRouteId | null = null;
  public toolboxSearchQuery = "";

  public commandPaletteOpen = false;
  public jobDrawerOpen = false;
  public fileTrayOpen = false;
  public highlightEngineId: string | null = null;
  public droppedFiles: LocalFileRef[] = [];
  public stagingDrop = false;
  public dragActive = false;

  public fileTray: LocalFileRef[] = [];
  public pendingRelay: FileRelayPayload | null = null;

  public jobs: JobRecord[] = [];
  public activeJobCount = 0;
  public appVersion = "0.1.0";
  public platformKey = "windows/amd64";

  public get sideNavItems(): MoteSideNavItem[] {
    return buildSideNavItems(this.pinnedRouteIds, this.activeRoute);
  }

  public get visiblePinnedRouteIds(): MainRouteId[] {
    return this.sideNavItems
      .filter((item) => item.status === SideNavItemStatus.Pinned)
      .map((item) => item.routeId);
  }

  public setRoute(route: MainRouteId, highlightEngineId?: string): void {
    this.activeRoute = route;
    this.visitedRoutes.add(route);
    if (highlightEngineId !== undefined) {
      this.highlightEngineId = highlightEngineId;
    }
    this.notify();
  }

  public clearHighlightEngine(): void {
    if (this.highlightEngineId !== null) {
      this.highlightEngineId = null;
      this.notify();
    }
  }

  public get sidebarHidden(): boolean {
    return this.sidebarMode === ShellSidebarModes.hidden;
  }

  public get sidebarRail(): boolean {
    return this.sidebarMode === ShellSidebarModes.rail;
  }

  public setSidebarMode(mode: ShellSidebarMode): void {
    if (this.sidebarMode !== mode) {
      this.sidebarMode = mode;
      this.notify();
    }
  }

  public setSidebarHidden(hidden: boolean): void {
    this.setSidebarMode(
      hidden
        ? ShellSidebarModes.hidden
        : this.sidebarMode === ShellSidebarModes.hidden
          ? ShellSidebarModes.expanded
          : this.sidebarMode,
    );
  }

  public setSidebarWidth(width: number | null): void {
    if (this.sidebarWidth !== width) {
      this.sidebarWidth = width;
      this.notify();
    }
  }

  public setPinnedRouteIds(routeIds: readonly MainRouteId[]): void {
    const normalized = normalizePinnedRouteIds(routeIds);
    const same =
      normalized.length === this.pinnedRouteIds.length &&
      normalized.every((id, idx) => id === this.pinnedRouteIds[idx]);
    if (same) return;
    this.pinnedRouteIds = normalized;
    if (this.quickRemoveRouteId && !normalized.includes(this.quickRemoveRouteId)) {
      this.quickRemoveRouteId = null;
    }
    this.notify();
  }

  public setQuickRemoveRouteId(routeId: MainRouteId | null): void {
    if (this.quickRemoveRouteId !== routeId) {
      this.quickRemoveRouteId = routeId;
      this.notify();
    }
  }

  public setToolboxSearchQuery(query: string): void {
    if (this.toolboxSearchQuery !== query) {
      this.toolboxSearchQuery = query;
      this.notify();
    }
  }

  public setCommandPaletteOpen(open: boolean): void {
    if (this.commandPaletteOpen !== open) {
      this.commandPaletteOpen = open;
      this.notify();
    }
  }

  public setJobDrawerOpen(open: boolean): void {
    if (this.jobDrawerOpen !== open) {
      this.jobDrawerOpen = open;
      this.notify();
    }
  }

  public setFileTrayOpen(open: boolean): void {
    if (this.fileTrayOpen !== open) {
      this.fileTrayOpen = open;
      this.notify();
    }
  }

  public setDragActive(active: boolean): void {
    if (this.dragActive !== active) {
      this.dragActive = active;
      this.notify();
    }
  }

  public setStagingDrop(staging: boolean): void {
    if (this.stagingDrop !== staging) {
      this.stagingDrop = staging;
      this.notify();
    }
  }

  public setDroppedFiles(files: LocalFileRef[]): void {
    this.droppedFiles = files;
    this.dragActive = false;
    this.stagingDrop = false;
    this.notify();
  }

  public addToFileTray(files: readonly LocalFileRef[], sourceLabel?: string): void {
    if (files.length === 0) return;
    const byToken = new Map<string, LocalFileRef>();
    for (const f of files) {
      byToken.set(f.token, sourceLabel && !f.sourceLabel ? { ...f, sourceLabel } : f);
    }
    for (const existing of this.fileTray) {
      if (!byToken.has(existing.token)) {
        byToken.set(existing.token, existing);
      }
    }
    this.fileTray = Array.from(byToken.values()).slice(0, 60);
    this.notify();
  }

  public removeFromFileTray(token: string): void {
    this.fileTray = this.fileTray.filter((f) => f.token !== token);
    this.notify();
  }

  public clearFileTray(): void {
    if (this.fileTray.length > 0) {
      this.fileTray = [];
      this.notify();
    }
  }

  public setPendingRelay(payload: FileRelayPayload | null): void {
    this.pendingRelay = payload;
    this.notify();
  }

  public setJobs(jobs: JobRecord[], activeCount: number): void {
    this.jobs = jobs;
    this.activeJobCount = activeCount;
    this.notify();
  }

  public upsertJob(job: JobRecord, activeCount: number): void {
    const idx = this.jobs.findIndex((item) => item.id === job.id);
    if (idx >= 0) {
      const next = [...this.jobs];
      next[idx] = job;
      this.jobs = next;
    } else {
      this.jobs = [job, ...this.jobs].slice(0, 100);
    }
    this.activeJobCount = activeCount;
    this.notify();
  }

  public setHostMeta(version: string, platformKey: string): void {
    this.appVersion = version;
    this.platformKey = platformKey;
    this.notify();
  }
}
